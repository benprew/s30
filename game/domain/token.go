package domain

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"log"

	"github.com/benprew/s30/assets"
)

// TOKENS holds printings for the tokens the rules engine puts onto the
// battlefield, so the duel screen can draw their art. They are kept out of
// CARDS because a token is never owned, traded or sold. Tokens that were never
// printed leave BorderCropURL empty and are drawn as a blank card labeled with
// their name.
var TOKENS = loadTokenCards()

func loadTokenCards() []*Card {
	tokens, err := loadTokenCardsFromFS(assets.FS(), cardNameToTier)
	if err != nil {
		log.Printf("Error loading token card data: %v", err)
		return nil
	}
	return tokens
}

func loadTokenCardsFromFS(fsys fs.FS, tiers map[string]CardTier) ([]*Card, error) {
	data, err := fs.ReadFile(fsys, assets.PathTokenCardsJSON)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", assets.PathTokenCardsJSON, err)
	}
	var tokenJSON []*CardJSON
	if err := json.Unmarshal(data, &tokenJSON); err != nil {
		return nil, fmt.Errorf("decode %s: %w", assets.PathTokenCardsJSON, err)
	}

	tokens := make([]*Card, 0, len(tokenJSON))
	for _, cardJSON := range tokenJSON {
		tokens = append(tokens, cardJSON.toCardWithTiers(tiers))
	}
	return tokens, nil
}

// FindTokenByName returns the token printing with the given name, or nil when
// no printing is known for it.
func FindTokenByName(name string) *Card {
	for _, token := range TOKENS {
		if token.CardName == name {
			return token
		}
	}
	return nil
}
