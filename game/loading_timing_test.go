package game

import (
	"archive/zip"
	"bytes"
	"testing"
	"testing/synctest"

	"github.com/benprew/s30/assets"
	gameaudio "github.com/benprew/s30/game/audio"
	"github.com/benprew/s30/game/domain"
	"github.com/benprew/s30/game/world"
)

func TestLoadingDotsAdvanceOncePerSecond(t *testing.T) {
	loading := &LoadingGame{}

	for range loadingDotInterval - 1 {
		if err := loading.Update(); err != nil {
			t.Fatal(err)
		}
	}
	if loading.dots != 0 {
		t.Fatalf("dots = %d before one second, want 0", loading.dots)
	}

	if err := loading.Update(); err != nil {
		t.Fatal(err)
	}
	if loading.dots != 1 {
		t.Fatalf("dots = %d after one second, want 1", loading.dots)
	}
}

func TestLoadingGameSaveBeforeInitializationIsSafe(t *testing.T) {
	loading := &LoadingGame{}
	if err := loading.SaveGame(); err != nil {
		t.Fatalf("SaveGame before initialization: %v", err)
	}
}

func TestGamePreloadsCollectionPrintings(t *testing.T) {
	art, readErr := assets.ReadFile(assets.PathCardBlank)
	if readErr != nil {
		t.Fatal(readErr)
	}
	var archive bytes.Buffer
	writer := zip.NewWriter(&archive)
	for _, name := range []string{"tst-1-200-test-card.png", "tst-2-200-test-card.png", "tst-3-200-other-card.png"} {
		entry, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write(art); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	previousArchive := assets.CardImagesZip
	assets.CardImagesZip = archive.Bytes()
	domain.ClearCardImageCache()
	t.Cleanup(func() {
		assets.CardImagesZip = previousArchive
		if _, err := domain.IndexEmbeddedCardImages(); err != nil {
			t.Error(err)
		}
		domain.ClearCardImageCache()
	})

	g, err := NewGame()
	if err != nil {
		t.Fatal(err)
	}
	if cards, _ := domain.CardImageCacheStats(); cards != 0 {
		t.Fatalf("decoded %d card images at the title screen, want 0", cards)
	}
	g.audio.StopBGM()
	g.audio = &gameaudio.AudioManager{}

	defaultArt := domain.Artwork{ID: "tst-1-test-card", CardName: "Test Card"}
	ownedArt := domain.Artwork{ID: "tst-2-test-card", CardName: "Test Card"}
	card := &domain.Card{CardName: ownedArt.CardName, Artworks: []domain.Artwork{defaultArt, ownedArt}}
	collection := domain.NewCardCollection()
	collection.AddPrinting(card.Printing(ownedArt.ID), 1)
	player := &domain.Player{Character: domain.Character{CardCollection: collection}}

	synctest.Test(t, func(t *testing.T) {
		defer domain.ClearCardImageCache()
		if err := g.initWorld(&world.Level{Player: player}); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		domain.UpdateCardImages()
		if cards, _ := domain.CardImageCacheStats(); !ownedArt.ImageLoaded() || cards != 1 {
			t.Fatalf("preloaded %d card images, want only %q", cards, ownedArt.ID)
		}

		if _, err := card.CardImage(domain.CardViewFull); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		domain.UpdateCardImages()
		if cards, _ := domain.CardImageCacheStats(); !defaultArt.ImageLoaded() || cards != 2 {
			t.Fatalf("after requesting %q: cached %d card images, want 2", defaultArt.ID, cards)
		}
	})
}
