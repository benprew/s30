package domain

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strings"

	"github.com/benprew/s30/assets"
)

// ReloadOptions configures transactional domain reloading from the active asset
// filesystem.
type ReloadOptions struct {
	LoadCardImages    bool
	Cards             CardFilterOptions
	ValidateCard      func(name string) error
	ValidateRogueCard func(name string) error
}

// Reload loads and validates all domain data from the active asset filesystem.
// Existing globals remain unchanged if any step fails.
func Reload(opts ReloadOptions) error {
	fsys := assets.FS()

	worldCfg, err := loadWorldConfig(fsys)
	if err != nil {
		return fmt.Errorf("reload world config: %w", err)
	}

	nameToTier, err := loadCardNameToTierFromFS(fsys)
	if err != nil {
		return fmt.Errorf("reload card tiers: %w", err)
	}

	cards, err := loadCardsFromFS(fsys, nameToTier)
	if err != nil {
		return fmt.Errorf("reload cards: %w", err)
	}
	effectiveCards := worldCfg.EffectiveCardFilters(opts.Cards)
	if opts.ValidateCard == nil {
		effectiveCards.DisableUnregistered = true
	}
	cards = applyCardFilters(cards, effectiveCards)
	sort.Slice(cards, func(i, j int) bool {
		return cards[i].CardName < cards[j].CardName
	})

	cardsByTier, err := loadCardTiersFromFS(fsys, cards, nameToTier)
	if err != nil {
		return fmt.Errorf("reload card tier pools: %w", err)
	}

	tokens, err := loadTokenCardsFromFS(fsys, nameToTier)
	if err != nil {
		return fmt.Errorf("reload tokens: %w", err)
	}

	rogues, err := loadRoguesFromFS(fsys, cards)
	if err != nil {
		return fmt.Errorf("reload rogues: %w", err)
	}

	quests, err := loadQuestDefsFromFS(fsys)
	if err != nil {
		return fmt.Errorf("reload quests: %w", err)
	}

	if err := validateWorldRogues(worldCfg, rogues); err != nil {
		return err
	}

	if opts.ValidateCard != nil || opts.ValidateRogueCard != nil {
		if err := validateActiveCards(cards, rogues, opts.ValidateCard, opts.ValidateRogueCard); err != nil {
			return err
		}
	}

	if opts.LoadCardImages {
		if _, err := defaultCardImageCache.installSources(cards, true); err != nil {
			return fmt.Errorf("reload card images: %w", err)
		}
	}
	cardNameToTier = nameToTier
	CARDS = cards
	CardsByTier = cardsByTier
	TOKENS = tokens
	Rogues = rogues
	QuestDefs = quests
	WorldCfg = worldCfg
	return nil
}

func loadCardsFromFS(fsys fs.FS, nameToTier map[string]CardTier) ([]*Card, error) {
	if data, err := fs.ReadFile(fsys, assets.PathCardsPlainJSON); err == nil {
		return decodeCardDatabase(bytes.NewReader(data), false, nameToTier)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("read %s: %w", assets.PathCardsPlainJSON, err)
	}

	data, err := fs.ReadFile(fsys, assets.PathCardsJSON)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", assets.PathCardsJSON, err)
	}
	return decodeCardDatabase(bytes.NewReader(data), true, nameToTier)
}

func findCardByNameIn(cards []*Card, name string) *Card {
	idx := sort.Search(len(cards), func(i int) bool {
		return cards[i].CardName >= name
	})
	if idx < len(cards) && cards[idx].CardName == name {
		return cards[idx]
	}
	return nil
}

func validateActiveCards(cards []*Card, rogues map[string]*Character, validateCard, validateRogueCard func(string) error) error {
	checked := make(map[string]bool, len(cards))
	var invalid []string

	check := func(name string, fn func(string) error) {
		if fn == nil || checked[name] {
			return
		}
		checked[name] = true
		if err := fn(name); err != nil {
			invalid = append(invalid, fmt.Sprintf("%s (%v)", name, err))
		}
	}

	if validateCard != nil {
		for _, c := range cards {
			if c.Availability != AvailabilityDisabled {
				check(c.CardName, validateCard)
			}
		}
	}
	rogueValidator := validateRogueCard
	if rogueValidator == nil {
		rogueValidator = validateCard
	}
	if rogueValidator != nil {
		for _, r := range rogues {
			for printing := range r.CardCollection {
				if c := printing.Card(); c != nil {
					check(c.CardName, rogueValidator)
				}
			}
		}
	}

	if len(invalid) > 0 {
		sort.Strings(invalid)
		if len(invalid) > 10 {
			invalid = append(invalid[:10], fmt.Sprintf("... and %d more", len(invalid)-10))
		}
		return fmt.Errorf("unimplemented cards: %s", strings.Join(invalid, ", "))
	}
	return nil
}
