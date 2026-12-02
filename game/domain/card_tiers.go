package domain

import (
	"fmt"
	"io/fs"
	"math/rand"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/benprew/s30/assets"
)

// CardTier ranks a card's competitive strength in Old School 93/94,
// from Tier S (0) down to Tier F (5).
type CardTier int

const (
	TierS CardTier = iota
	TierA
	TierB
	TierC
	TierD
	TierF
)

// cardTiersRaw mirrors the TOML layout in assets/configs/card_tiers.toml.
type cardTiersRaw struct {
	S []string `toml:"s"`
	A []string `toml:"a"`
	B []string `toml:"b"`
	C []string `toml:"c"`
	D []string `toml:"d"`
	F []string `toml:"f"`
}

var cardNameToTier = loadCardNameToTier()

func loadCardNameToTier() map[string]CardTier {
	out, err := loadCardNameToTierFromFS(assets.FS())
	if err != nil {
		panic(err)
	}
	return out
}

func loadCardNameToTierFromFS(fsys fs.FS) (map[string]CardTier, error) {
	data, err := fs.ReadFile(fsys, assets.PathCardTiersTOML)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", assets.PathCardTiersTOML, err)
	}
	var raw cardTiersRaw
	if _, err := toml.Decode(string(data), &raw); err != nil {
		return nil, fmt.Errorf("decode %s: %w", assets.PathCardTiersTOML, err)
	}

	tiers := map[CardTier][]string{
		TierS: raw.S,
		TierA: raw.A,
		TierB: raw.B,
		TierC: raw.C,
		TierD: raw.D,
		TierF: raw.F,
	}

	out := make(map[string]CardTier, 500)
	for tier, names := range tiers {
		for _, name := range names {
			out[name] = tier
		}
	}
	return out, nil
}

// CardTierForName returns the power tier for a card name and whether it was found.
func CardTierForName(name string) (CardTier, bool) {
	t, ok := cardNameToTier[name]
	return t, ok
}

// BasePriceForTier returns the baseline gold cost for cards in the given tier.
func BasePriceForTier(tier CardTier) int {
	switch tier {
	case TierS:
		return 5600
	case TierA:
		return 350
	case TierB:
		return 175
	case TierC:
		return 100
	case TierD:
		return 50
	case TierF:
		return 15
	default:
		return 25
	}
}

// CardsByTier holds the cards for each power tier, resolved to *Card pointers.
var CardsByTier = loadCardTiers()

// fallbackTierForCard assigns a default tier when a card is not listed in card_tiers.toml.
func fallbackTierForCard(rarity string, vintageRestricted bool) CardTier {
	if vintageRestricted {
		return TierS
	}
	switch strings.ToLower(rarity) {
	case "mythic", "rare":
		return TierB
	case "uncommon":
		return TierC
	default:
		return TierD
	}
}

func loadCardTiers() map[CardTier][]*Card {
	out, err := loadCardTiersFromFS(assets.FS(), CARDS, cardNameToTier)
	if err != nil {
		panic(err)
	}
	return out
}

func loadCardTiersFromFS(fsys fs.FS, cards []*Card, nameToTier map[string]CardTier) (map[CardTier][]*Card, error) {
	data, err := fs.ReadFile(fsys, assets.PathCardTiersTOML)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", assets.PathCardTiersTOML, err)
	}
	var raw cardTiersRaw
	if _, err := toml.Decode(string(data), &raw); err != nil {
		return nil, fmt.Errorf("decode %s: %w", assets.PathCardTiersTOML, err)
	}

	tiers := map[CardTier][]string{
		TierS: raw.S,
		TierA: raw.A,
		TierB: raw.B,
		TierC: raw.C,
		TierD: raw.D,
		TierF: raw.F,
	}

	out := make(map[CardTier][]*Card, len(tiers))
	tieredNames := make(map[string]bool)
	for tier, names := range tiers {
		for _, name := range names {
			card := findCardByNameIn(cards, name)
			if card == nil {
				continue
			}
			out[tier] = append(out[tier], card)
			tieredNames[card.CardName] = true
		}
	}

	seen := make(map[string]bool)
	for _, card := range cards {
		if card.CardType == CardTypeLand {
			continue
		}
		if seen[card.CardName] || tieredNames[card.CardName] {
			continue
		}
		seen[card.CardName] = true
		tier := fallbackTierForCard(card.Rarity, card.VintageRestricted)
		out[tier] = append(out[tier], card)
		if nameToTier != nil {
			nameToTier[card.CardName] = tier
		}
	}
	return out, nil
}

// CardsInTiers returns every card in the listed tiers.
func CardsInTiers(tiers ...CardTier) []*Card {
	var cards []*Card
	for _, t := range tiers {
		cards = append(cards, CardsByTier[t]...)
	}
	return cards
}

// RestrictedRewardChance is the probability that a duel reward card is eligible
// to be chosen from the Vintage-restricted card list (e.g. Power 9, Sol Ring, Demonic Tutor).
const RestrictedRewardChance = 0.03

// RandomPowerfulCardsForColor picks up to count unique high-tier cards whose
// color identity matches the requested color or are colorless (artifacts).
// Vintage-restricted cards are eligible. Lands are excluded so the reward is
// always a playable spell. Returns fewer than count if the eligible pool is
// smaller.
// Used for wizard castle rewards (and similar) since it includes restricted cards.
func RandomPowerfulCardsForColor(color ColorMask, count int) []*Card {
	return randomCardsForColorInTiersWithRestrictedChance(color, count, 1.0, TierS, TierA)
}

// RandomQuestCardsForColor picks up to count unique cards to hand out as a quest
// reward: high-tier ones, but never Tier S, which the dungeons keep for
// themselves.
func RandomQuestCardsForColor(color ColorMask, count int) []*Card {
	return randomCardsForColorInTiersFiltered(color, count, 1.0, (*Card).CanAppearInChoiceReward, TierA)
}

// RandomHighCardsForColor picks up to count unique high-tier cards whose color
// identity matches the requested color or are colorless. Vintage-restricted cards
// only appear very rarely.
func RandomHighCardsForColor(color ColorMask, count int) []*Card {
	return randomCardsForColorInTiers(color, count, TierS, TierA)
}

// RandomMidCardsForColor picks up to count unique medium-tier cards whose color
// identity matches the requested color or are colorless.
func RandomMidCardsForColor(color ColorMask, count int) []*Card {
	return randomCardsForColorInTiers(color, count, TierB, TierC)
}

// RandomLowMidCardsForColor picks up to count unique cards of low-to-medium
// power whose color identity matches the requested color or are colorless. It
// draws from the mid tiers, avoiding both top-tier staples and meme-tier
// unplayables, so it suits a modest duel reward.
func RandomLowMidCardsForColor(color ColorMask, count int) []*Card {
	return randomCardsForColorInTiers(color, count, TierC, TierD)
}

// RandomLowCardsForColor picks up to count unique low-power cards whose color
// identity matches the requested color or are colorless.
func RandomLowCardsForColor(color ColorMask, count int) []*Card {
	return randomCardsForColorInTiers(color, count, TierD, TierF)
}

func randomCardsForColorInTiers(color ColorMask, count int, tiers ...CardTier) []*Card {
	return randomCardsForColorInTiersWithRestrictedChance(color, count, RestrictedRewardChance, tiers...)
}

func randomCardsForColorInTiersWithRestrictedChance(color ColorMask, count int, restrictedChance float64, tiers ...CardTier) []*Card {
	return randomCardsForColorInTiersFiltered(color, count, restrictedChance, (*Card).CanAppearInRandomReward, tiers...)
}

func randomCardsForColorInTiersFiltered(color ColorMask, count int, restrictedChance float64, allow func(*Card) bool, tiers ...CardTier) []*Card {
	pool := CardsInTiers(tiers...)
	seen := make(map[string]bool)
	var unrestricted, restricted []*Card

	for _, c := range pool {
		if c.CardType == CardTypeLand || seen[c.CardName] || !allow(c) {
			continue
		}
		if !cardMatchesColorOrColorless(c, color) {
			continue
		}
		seen[c.CardName] = true
		if c.VintageRestricted {
			restricted = append(restricted, c)
		} else {
			unrestricted = append(unrestricted, c)
		}
	}

	rand.Shuffle(len(unrestricted), func(i, j int) { unrestricted[i], unrestricted[j] = unrestricted[j], unrestricted[i] })
	rand.Shuffle(len(restricted), func(i, j int) { restricted[i], restricted[j] = restricted[j], restricted[i] })

	var result []*Card
	for len(result) < count && (len(unrestricted) > 0 || (len(restricted) > 0 && restrictedChance > 0)) {
		if len(restricted) > 0 && restrictedChance > 0 && (len(unrestricted) == 0 || rand.Float64() < restrictedChance) {
			result = append(result, restricted[0])
			restricted = restricted[1:]
		} else if len(unrestricted) > 0 {
			result = append(result, unrestricted[0])
			unrestricted = unrestricted[1:]
		}
	}

	return result
}

func cardMatchesColorOrColorless(c *Card, color ColorMask) bool {
	if len(c.ColorIdentity) == 0 {
		return true
	}
	for _, s := range c.ColorIdentity {
		if m, ok := colorStringToMask[s]; ok && color&m != 0 {
			return true
		}
	}
	return false
}
