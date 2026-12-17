package domain

import "testing"

// Tokens without a printing still show their name, so a Tetravite reads as a
// Tetravite rather than as a blank card.
func TestFetchAndCacheCardImageWithoutURLKeepsTheName(t *testing.T) {
	ClearCardImageCache()
	t.Cleanup(ClearCardImageCache)

	card := &Card{CardName: "Tetravite"}
	fetchAndCacheArtwork(card.DefaultArtwork())

	if !card.ImageLoaded() {
		t.Fatal("card without a URL was not marked unavailable")
	}
	if _, blanks := CardImageCacheStats(); blanks != 0 {
		t.Fatalf("worker generated %d labeled placeholders, want 0", blanks)
	}
	img, err := card.CardImage(CardViewFull)
	if err != nil {
		t.Fatalf("CardImage() error = %v", err)
	}
	if _, blanks := CardImageCacheStats(); img == nil || blanks != 1 {
		t.Error("card without a URL returned an unlabeled blank instead of a labeled one")
	}
}

func TestEveryArtlessPoolTokenIsKnown(t *testing.T) {
	for _, name := range []string{"Bird", "Djinn", "Tetravite", "Spawn of Azar"} {
		if FindTokenByName(name) == nil {
			t.Errorf("FindTokenByName(%q) = nil, want a token entry so it gets a labeled card", name)
		}
	}
}

func TestFindTokenByNameWasp(t *testing.T) {
	wasp := FindTokenByName("Wasp")
	if wasp == nil {
		t.Fatal("FindTokenByName(\"Wasp\") = nil, want the token created by The Hive")
	}
	if wasp.Power != 1 || wasp.Toughness != 1 {
		t.Errorf("Wasp = %d/%d, want 1/1", wasp.Power, wasp.Toughness)
	}
	if wasp.DefaultArtwork().BorderCropURL == "" {
		t.Error("Wasp has no BorderCropURL, so no art can be fetched for it")
	}
}

func TestFindTokenByNameUnknown(t *testing.T) {
	if got := FindTokenByName("Not A Token"); got != nil {
		t.Errorf("FindTokenByName(\"Not A Token\") = %v, want nil", got)
	}
}

// Tokens are never owned, traded or sold, so they must stay out of CARDS, or
// they would show up in shops, the collection and deck lists.
func TestTokensAreNotInCardDatabase(t *testing.T) {
	for _, token := range TOKENS {
		if card := FindCardByName(token.CardName); card != nil {
			t.Errorf("token %q is also in CARDS", token.CardName)
		}
	}
}

// Tokens and playable cards must use separate artwork cache entries.
func TestTokensHaveUniqueArtworkIDs(t *testing.T) {
	seen := make(map[string]string, len(TOKENS))
	for _, token := range TOKENS {
		if other, ok := seen[token.DefaultArtwork().ID]; ok {
			t.Errorf("tokens %q and %q share artwork ID %q", other, token.CardName, token.DefaultArtwork().ID)
		}
		seen[token.DefaultArtwork().ID] = token.CardName
	}
	for _, card := range CARDS {
		if name, ok := seen[card.DefaultArtwork().ID]; ok {
			t.Errorf("token %q shares artwork ID %q with card %q", name, card.DefaultArtwork().ID, card.CardName)
		}
	}
}
