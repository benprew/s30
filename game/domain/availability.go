package domain

import (
	"strings"

	mage "github.com/benprew/mage-go/pkg/mage"
)

// CardAvailability controls which player acquisition pools a card can appear in.
type CardAvailability int

const (
	// AvailabilityEnabled allows the card in shops, starting decks, and rewards.
	AvailabilityEnabled CardAvailability = iota
	// AvailabilityNoSale keeps the card out of shops and starting decks.
	AvailabilityNoSale
	// AvailabilityNoChoose keeps the card out of shops, starting decks, and choice rewards.
	AvailabilityNoChoose
	// AvailabilityDungeonOnly reserves the card for dungeon and castle treasure chests.
	AvailabilityDungeonOnly
	// AvailabilityDisabled excludes the card from all player acquisition while keeping it valid for enemy decks.
	AvailabilityDisabled
)

// CanAppearInShop reports whether cities can sell this card.
func (c *Card) CanAppearInShop() bool {
	return c != nil && c.Availability == AvailabilityEnabled && !c.VintageRestricted
}

// CanAppearInStartingDeck reports whether starting deck generation can pick this card.
func (c *Card) CanAppearInStartingDeck() bool {
	return c != nil && c.Availability == AvailabilityEnabled && !c.VintageRestricted
}

// CanAppearInRandomReward reports whether random duel and encounter rewards can drop this card.
func (c *Card) CanAppearInRandomReward() bool {
	if c == nil {
		return false
	}
	return c.Availability == AvailabilityEnabled ||
		c.Availability == AvailabilityNoSale ||
		c.Availability == AvailabilityNoChoose
}

// CanAppearInChoiceReward reports whether card-picker rewards and quest rewards can offer this card.
func (c *Card) CanAppearInChoiceReward() bool {
	if c == nil {
		return false
	}
	return c.Availability == AvailabilityEnabled || c.Availability == AvailabilityNoSale
}

// IsDungeonTreasure reports whether this card is explicitly reserved for dungeon chests.
func (c *Card) IsDungeonTreasure() bool {
	return c != nil && c.Availability == AvailabilityDungeonOnly
}

// DungeonTreasurePool returns the cards eligible for dungeon treasure chests.
// When any card is marked AvailabilityDungeonOnly, only those cards are returned;
// otherwise non-disabled VintageRestricted cards are used.
func DungeonTreasurePool() []*Card {
	var explicit []*Card
	var restricted []*Card
	seen := make(map[string]bool)
	for _, c := range CARDS {
		if seen[c.CardName] {
			continue
		}
		seen[c.CardName] = true
		if c.Availability == AvailabilityDungeonOnly {
			explicit = append(explicit, c)
		} else if c.VintageRestricted && c.Availability != AvailabilityDisabled {
			restricted = append(restricted, c)
		}
	}
	if len(explicit) > 0 {
		return explicit
	}
	return restricted
}

// CardFilterOptions sets card availability and artwork filters for a campaign.
type CardFilterOptions struct {
	IncludeSets       []string
	ExcludeSets       []string
	IncludeRarities   []string
	ExcludeRestricted bool
	KeepBasicLands    *bool

	Enable              []string
	NoSale              []string
	NoChoose            []string
	Disable             []string
	DungeonTreasure     []string
	Ban                 []string
	DisableUnregistered bool
}

func makeLowerSet(values []string) map[string]bool {
	if len(values) == 0 {
		return nil
	}
	out := make(map[string]bool, len(values))
	for _, v := range values {
		out[strings.ToLower(strings.TrimSpace(v))] = true
	}
	return out
}

func makeNameSet(values []string) map[string]bool {
	if len(values) == 0 {
		return nil
	}
	out := make(map[string]bool, len(values))
	for _, v := range values {
		out[strings.TrimSpace(v)] = true
	}
	return out
}

func applyCardFilters(cards []*Card, opts CardFilterOptions) []*Card {
	includeSets := makeLowerSet(opts.IncludeSets)
	excludeSets := makeLowerSet(opts.ExcludeSets)
	includeRarities := makeLowerSet(opts.IncludeRarities)

	enableSet := makeNameSet(opts.Enable)
	noSaleSet := makeNameSet(opts.NoSale)
	noChooseSet := makeNameSet(opts.NoChoose)
	disableSet := makeNameSet(opts.Disable)
	dungeonSet := makeNameSet(opts.DungeonTreasure)
	banSet := makeNameSet(opts.Ban)

	keepBasic := opts.KeepBasicLands == nil || *opts.KeepBasicLands

	out := make([]*Card, 0, len(cards))
	for _, c := range cards {
		if banSet[c.CardName] {
			continue
		}

		avail := AvailabilityEnabled
		if includeSets != nil || excludeSets != nil {
			artworks := filterArtworks(c.Artworks, includeSets, excludeSets)
			// Keep fallback artwork for fixed decks and mod overrides.
			if len(artworks) > 0 {
				c.Artworks = artworks
			} else if includeSets != nil || len(c.Artworks) > 0 {
				avail = AvailabilityDisabled
			}
		}
		if len(includeRarities) > 0 && !includeRarities[strings.ToLower(c.Rarity)] {
			avail = AvailabilityDisabled
		}
		if opts.ExcludeRestricted && c.VintageRestricted {
			avail = AvailabilityDisabled
		}

		if enableSet[c.CardName] {
			avail = AvailabilityEnabled
		}
		if noSaleSet[c.CardName] {
			avail = AvailabilityNoSale
		}
		if noChooseSet[c.CardName] {
			avail = AvailabilityNoChoose
		}
		if disableSet[c.CardName] {
			avail = AvailabilityDisabled
		}
		if dungeonSet[c.CardName] {
			avail = AvailabilityDungeonOnly
		}
		if keepBasic && isBasicLandName(c.CardName) {
			avail = AvailabilityEnabled
		}
		if opts.DisableUnregistered && !mage.CardRegistered(c.CardName) {
			avail = AvailabilityDisabled
		}

		c.Availability = avail
		out = append(out, c)
	}
	return out
}

func isBasicLandName(name string) bool {
	_, ok := basicLands[name]
	return ok
}

func filterArtworks(artworks []Artwork, includeSets, excludeSets map[string]bool) []Artwork {
	var allowed []Artwork
	for _, art := range artworks {
		setID := strings.ToLower(art.SetID)
		if (includeSets == nil || includeSets[setID]) && !excludeSets[setID] {
			allowed = append(allowed, art)
		}
	}
	return allowed
}
