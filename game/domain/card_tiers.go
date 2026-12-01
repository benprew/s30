package domain

import (
	"fmt"
	"log"
	"math/rand"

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
	data, err := assets.ReadFile(assets.PathCardTiersTOML)
	if err != nil {
		panic(fmt.Errorf("error reading card_tiers.toml: %w", err))
	}
	var raw cardTiersRaw
	if _, err := toml.Decode(string(data), &raw); err != nil {
		panic(fmt.Errorf("error decoding card_tiers.toml: %w", err))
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
	return out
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

func loadCardTiers() map[CardTier][]*Card {
	data, err := assets.ReadFile(assets.PathCardTiersTOML)
	if err != nil {
		panic(fmt.Errorf("error reading card_tiers.toml: %w", err))
	}
	var raw cardTiersRaw
	if _, err := toml.Decode(string(data), &raw); err != nil {
		panic(fmt.Errorf("error decoding card_tiers.toml: %w", err))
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
			// card_tiers.toml holds the full Old School 93/94 list, including
			// cards from sets the game hasn't imported yet. Silently skip
			// unresolved names so new sets can be added without touching the
			// tier file.
			card := FindCardByName(name)
			if card == nil {
				continue
			}
			out[tier] = append(out[tier], card)
			tieredNames[card.CardName] = true
		}
	}

	// Surface cards that the game loads but the tier file doesn't rank.
	// These cards won't show up in tier-filtered pools (e.g. starting decks),
	// so someone needs to slot them into the appropriate tier. Dedupe by
	// card name since CARDS holds multiple printings per card.
	seen := make(map[string]bool)
	for _, card := range CARDS {
		if card.CardType == CardTypeLand {
			continue
		}
		if seen[card.CardName] || tieredNames[card.CardName] {
			continue
		}
		seen[card.CardName] = true
		log.Printf("card_tiers: %q is in the card database but not in any tier", card.CardName)
	}
	return out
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
	return randomCardsForColorInTiersWithRestrictedChance(color, count, 1.0, TierA)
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
	pool := CardsInTiers(tiers...)
	seen := make(map[string]bool)
	var unrestricted, restricted []*Card

	for _, c := range pool {
		if c.CardType == CardTypeLand || seen[c.CardName] {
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
