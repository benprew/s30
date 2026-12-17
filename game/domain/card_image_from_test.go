package domain

import (
	"image/color"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

func TestCardImagePreservesLiveViewsAcrossReplacement(t *testing.T) {
	ClearCardImageCache()
	t.Cleanup(ClearCardImageCache)
	art := Artwork{ID: "pending", CardName: "Test"}
	var held [len(cardViewSizes)]*ebiten.Image
	for view, size := range cardViewSizes {
		img, err := art.CardImage(CardView(view))
		if err != nil || img.Bounds().Size() != size {
			t.Fatalf("view %d size or error: %v", view, err)
		}
		held[view] = img
	}
	CacheCardImage(art.ID, solidCardImage(color.White))
	for view, img := range held {
		current, _ := art.CardImage(CardView(view))
		if current != img {
			t.Errorf("view %d replaced", view)
		}
	}
	if n, blanks := CardImageCacheStats(); n != 1 || blanks != 0 {
		t.Fatalf("art=%d blanks=%d", n, blanks)
	}
}
