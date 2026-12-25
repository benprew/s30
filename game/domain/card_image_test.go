package domain

import (
	"image"
	"strconv"
	"testing"
	"time"
)

func TestCardImageSharesVariantsAndRefreshesArt(t *testing.T) {
	ClearCardImageCache()
	t.Cleanup(ClearCardImageCache)
	card := &Card{CardName: "Test", Artworks: []Artwork{{ID: "variant-test", CardName: "Test"}}}
	placeholder, err := card.CardImage(CardViewArtMini)
	if err != nil {
		t.Fatal(err)
	}
	copyCard := *card
	repeated, _ := copyCard.CardImage(CardViewArtMini)
	if repeated != placeholder {
		t.Fatal("placeholder was resized again")
	}
	CacheCardImage(card.DefaultArtwork().ID, image.NewRGBA(image.Rect(0, 0, CardFullWidth, 342)))
	loaded, _ := card.CardImage(CardViewArtMini)
	if loaded != placeholder {
		t.Fatal("art arrival invalidated a live view")
	}
	if loaded.Bounds().Dx() != 110 || loaded.Bounds().Dy() != 96 {
		t.Fatalf("unexpected bounds: %v", loaded.Bounds())
	}
	repeated, _ = copyCard.CardImage(CardViewArtMini)
	if repeated != loaded {
		t.Fatal("card copies do not share images")
	}
	full, _ := card.CardImage(CardViewFullMini)
	if full == loaded || full.Bounds().Dy() != 256 {
		t.Fatal("full view was not kept separate")
	}
	CacheCardImage(card.DefaultArtwork().ID, image.NewRGBA(image.Rect(0, 0, CardFullWidth, 342)))
	replaced, _ := card.CardImage(CardViewArtMini)
	if replaced != loaded {
		t.Fatal("replacement invalidated a live view")
	}
	ClearCardImageCache()
	cleared, _ := card.CardImage(CardViewArtMini)
	if cleared == replaced {
		t.Fatal("cleared art was retained")
	}
}

func TestCardImageSeparatesPrintings(t *testing.T) {
	t.Cleanup(ClearCardImageCache)
	first := &Card{CardName: "Same name", Artworks: []Artwork{{ID: "printing-one", CardName: "Same name"}}}
	second := &Card{CardName: "Same name", Artworks: []Artwork{{ID: "printing-two", CardName: "Same name"}}}
	for _, card := range []*Card{first, second} {
		CacheCardImage(card.DefaultArtwork().ID, image.NewRGBA(image.Rect(0, 0, CardFullWidth, 342)))
	}
	a, _ := first.CardImage(CardViewArtMini)
	b, _ := second.CardImage(CardViewArtMini)
	if a == b {
		t.Fatal("different printings share an image")
	}
	if _, err := first.CardImage(CardView(-1)); err == nil {
		t.Fatal("invalid view was accepted")
	}
}

func TestCardArtworkLRULimits(t *testing.T) {
	c := NewCardImageCache()
	g := c.active.Load()
	defer g.cancel()
	if cardImageLimit != 512 {
		t.Fatalf("image limit = %d", cardImageLimit)
	}
	g.full.limit, g.variants.limit, g.placeholders.limit = 2, 2, 2
	arts := []Artwork{{ID: "a"}, {ID: "b"}, {ID: "c"}}
	held, _ := g.view(arts[0], CardViewArtMini)
	for _, art := range arts[1:] {
		_, _ = g.view(art, CardViewFull)
	}
	if _, blanks := c.Stats(); blanks != 2 {
		t.Fatalf("placeholders=%d", blanks)
	}
	src := image.NewRGBA(image.Rect(0, 0, CardFullWidth, CardFullHeight))
	for _, art := range arts[:2] {
		c.Cache(art.ID, src)
		_, _ = g.view(art, CardViewArtMini)
	}
	if got, _ := g.view(arts[0], CardViewArtMini); got != held {
		t.Fatal("eviction orphaned a pending view")
	}
	if _, ok := c.Get("a"); !ok {
		t.Fatal("first source missing")
	}
	c.Cache("c", src)
	_, _ = g.view(arts[2], CardViewArtMini)
	if n, blanks := c.Stats(); n != 2 || blanks != 0 || g.variants.Len() != 2 {
		t.Fatalf("full=%d blank=%d variant=%d", n, blanks, g.variants.Len())
	}
	if _, ok := c.Get("b"); ok {
		t.Fatal("oldest full image survived eviction")
	}
	if g.entries["a"].views[CardViewArtMini].element == nil {
		t.Fatal("recently used variant evicted")
	}
	c.Cache("d", src)
	if _, ok := c.Get("a"); ok {
		t.Fatal("variant pinned its source")
	}
	if got, _ := g.view(arts[0], CardViewArtMini); got != held {
		t.Fatal("lost variant after source eviction")
	}
	if g.entries["a"].pending != nil {
		t.Fatal("variant hit fetched source")
	}
}

func TestCardImageCacheIsolation(t *testing.T) {
	c := NewCardImageCache()
	g := c.active.Load()
	defer g.cancel()
	art := Artwork{ID: "isolated"}
	c.Cache(art.ID, image.NewRGBA(image.Rect(0, 0, 245, 342)))
	first, _ := g.view(art, CardViewArtOnly)
	NewCardImageCache().Clear()
	if again, _ := g.view(art, CardViewArtOnly); again != first || g.variants.Len() != 1 {
		t.Fatal("a different cache removed a live variant")
	}
}

func TestCardImagePresets(t *testing.T) {
	ClearCardImageCache()
	t.Cleanup(ClearCardImageCache)
	card := &Card{CardName: "Presets", Artworks: []Artwork{{ID: "presets", CardName: "Presets"}}}
	CacheCardImage(card.DefaultArtwork().ID, image.NewRGBA(image.Rect(0, 0, CardFullWidth, 342)))
	for _, tc := range []struct {
		view CardView
		size image.Point
	}{
		{CardViewFull, image.Pt(245, 342)},
		{CardViewFullMini, image.Pt(183, 256)},
		{CardViewArtOnly, image.Pt(147, 129)},
		{CardViewArtMini, image.Pt(110, 96)},
	} {
		img, err := card.CardImage(tc.view)
		if err != nil {
			t.Fatal(err)
		}
		if img.Bounds().Size() != tc.size {
			t.Fatalf("view %d size = %v, want %v", tc.view, img.Bounds().Size(), tc.size)
		}
		again, _ := card.CardImage(tc.view)
		if img != again {
			t.Fatalf("view %d was not shared", tc.view)
		}
	}
}

func TestEvictedArtworkReleasesIdleEntries(t *testing.T) {
	c := NewCardImageCache()
	g := c.active.Load()
	defer g.cancel()
	g.full.limit = 2
	src := image.NewRGBA(image.Rect(0, 0, 1, 1))
	for i := range cardImageLimit + 3 {
		g.publish(g.entry(strconv.Itoa(i)), src, nil)
	}
	if n := len(g.entries); n > 2+cardImageLimit {
		t.Fatalf("cache kept %d entries for two images", n)
	}
}

func TestEvictedSourceCanBeLoadedAgain(t *testing.T) {
	c := NewCardImageCache()
	g := c.active.Load()
	defer g.cancel()
	g.full.limit = 1
	src := image.NewRGBA(image.Rect(0, 0, 245, 342))
	art := Artwork{ID: "reload"}
	g.sources = cardImageIndex{art.ID: {func() (image.Image, error) { return src, nil }}}
	c.Cache(art.ID, src)
	c.Cache("other", src)
	c.Enqueue(art)
	select {
	case result := <-g.completed:
		g.mu.Lock()
		g.finish(result)
		g.mu.Unlock()
	case <-time.After(2 * time.Second):
		t.Fatal("evicted source was not requested")
	}
	if _, ok := c.Get(art.ID); !ok {
		t.Fatal("evicted image was not restored")
	}
}

func TestLargePreviewCacheIsIndependent(t *testing.T) {
	c := NewCardImageCache()
	g := c.active.Load()
	defer g.cancel()
	g.large.limit = 2
	g.variants.limit = 1
	src := image.NewRGBA(image.Rect(0, 0, CardFullWidth, CardFullHeight))
	c.Cache("small", src)
	mini, _ := g.view(Artwork{ID: "small"}, CardViewArtMini)
	for _, id := range []string{"a", "b", "c"} {
		art := Artwork{ID: id}
		held, err := g.view(art, CardViewLarge)
		if err != nil || held.Bounds().Size() != image.Pt(CardLargeWidth, CardLargeHeight) {
			t.Fatalf("large preview: %v, %v", held, err)
		}
		c.Cache(id, src)
		if g.entries[id].views[CardViewLarge].live.Value() != held || !g.entries[id].views[CardViewLarge].ready {
			t.Fatal("direct replacement lost the large preview")
		}
	}
	if g.large.Len() != 2 || g.entries["a"].views[CardViewLarge].element != nil {
		t.Fatal("oldest large preview should be evicted")
	}
	if g.variants.Len() != 1 || g.variants.Front().Value.(retainedView).image != mini {
		t.Fatal("previews evicted a small image")
	}
}
