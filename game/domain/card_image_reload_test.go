package domain

import (
	"archive/zip"
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
	"testing/fstest"

	"github.com/benprew/s30/assets"
)

func makeCardPNG(t *testing.T, w, h int, clr color.Color) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, clr)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func makeCardZip(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, data := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create %q: %v", name, err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatalf("zip write %q: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return buf.Bytes()
}

func TestReloadCardImagesFromDirAndZip(t *testing.T) {
	t.Cleanup(func() {
		assets.Reset()
		_, _ = ReloadCardImages()
		ClearCardImageCache()
	})

	bolt := FindCardByName("Lightning Bolt")
	if bolt == nil {
		t.Fatal("Lightning Bolt not found in CARDS")
	}
	bear := FindCardByName("Grizzly Bears")
	if bear == nil {
		t.Fatal("Grizzly Bears not found in CARDS")
	}

	zipBytes := makeCardZip(t, map[string][]byte{
		bear.DefaultArtwork().ID + ".png": makeCardPNG(t, 245, 342, color.RGBA{G: 200, A: 255}),
	})
	modFS := fstest.MapFS{
		assets.PathCardImagesZip:                     {Data: zipBytes},
		assets.DirCardImages + "/lightning-bolt.png": {Data: makeCardPNG(t, 245, 342, color.RGBA{R: 220, A: 255})},
	}
	assets.SetActiveFS(assets.NewLayeredFS(assets.Layer{FS: modFS}, assets.Layer{FS: assets.BaseFS()}))

	loaded, err := ReloadCardImages()
	if err != nil {
		t.Fatalf("ReloadCardImages error: %v", err)
	}
	if loaded < 2 {
		t.Fatalf("loaded = %d, want at least 2", loaded)
	}
	if n, _ := CardImageCacheStats(); n != 0 {
		t.Fatalf("decoded %d images before first request", n)
	}
	fetchAndCacheArtwork(bolt.DefaultArtwork())
	if n, _ := CardImageCacheStats(); !bolt.ImageLoaded() || n != 1 {
		t.Fatalf("alias should load one printing, got %d", n)
	}
	ClearCardImageCache()
	fetchAndCacheArtwork(bolt.DefaultArtwork())
	if !bolt.ImageLoaded() {
		t.Fatal("lost loose image source after clear")
	}
	if bear.ImageLoaded() {
		t.Fatal("expected Grizzly Bears image in mod art/cardimages.zip to decode lazily, not eagerly")
	}
	fetchAndCacheArtwork(bear.DefaultArtwork())
	if !bear.ImageLoaded() {
		t.Fatal("expected Grizzly Bears image to decode on demand from mod art/cardimages.zip")
	}

	// Clearing resets all caches including labeled blanks and blankCardImage.
	_, _ = (Artwork{ID: "token", CardName: "Test Token"}).CardImage(CardViewFull)
	ClearCardImageCache()
	cards, blanks := CardImageCacheStats()
	if cards != 0 || blanks != 0 {
		t.Fatalf("after ClearCardImageCache: cards=%d blanks=%d, want 0, 0", cards, blanks)
	}
}

func TestReloadCardImagesModZipPrecedenceAndRemoval(t *testing.T) {
	prevEmbedded := assets.CardImagesZip
	t.Cleanup(func() {
		assets.CardImagesZip = prevEmbedded
		assets.Reset()
		_, _ = ReloadCardImages()
		ClearCardImageCache()
	})

	art := Artwork{ID: "tst-1-shared", CardName: "Shared Card"}
	embeddedZip := makeCardZip(t, map[string][]byte{
		art.ID + ".png": makeCardPNG(t, 245, 342, color.RGBA{R: 255, A: 255}),
	})
	modZip := makeCardZip(t, map[string][]byte{
		art.ID + ".png": makeCardPNG(t, 245, 342, color.RGBA{G: 255, A: 255}),
	})
	assets.CardImagesZip = embeddedZip

	// Mod with its own art/cardimages.zip overrides embedded art lazily.
	modFS := fstest.MapFS{
		assets.PathCardImagesZip: {Data: modZip},
	}
	assets.SetActiveFS(assets.NewLayeredFS(assets.Layer{FS: modFS}, assets.Layer{FS: assets.BaseFS()}))
	if _, err := ReloadCardImages(); err != nil {
		t.Fatalf("ReloadCardImages() with mod zip: %v", err)
	}
	if art.ImageLoaded() {
		t.Fatal("mod zip image was decoded eagerly during ReloadCardImages")
	}
	decoded, ok := defaultCardImageCache.active.Load().sources.decode(art.ID)
	if !ok {
		t.Fatal("mod zip image was not indexed")
	}
	if r, g, _, _ := decoded.At(0, 0).RGBA(); g == 0 || r != 0 {
		t.Fatalf("decoded color = (%d, %d), want green from mod zip rather than red from embedded zip", r, g)
	}
	fetchAndCacheArtwork(art)
	if !art.ImageLoaded() {
		t.Fatal("mod zip image was not decoded on demand")
	}

	// Switching back to vanilla drops the mod zip index and restores embedded art.
	assets.Reset()
	if _, err := ReloadCardImages(); err != nil {
		t.Fatalf("ReloadCardImages() vanilla: %v", err)
	}
	decoded, ok = defaultCardImageCache.active.Load().sources.decode(art.ID)
	if !ok {
		t.Fatal("embedded zip image was not restored after switching to vanilla")
	}
	if r, g, _, _ := decoded.At(0, 0).RGBA(); r == 0 || g != 0 {
		t.Fatalf("decoded color = (%d, %d), want red from embedded zip after vanilla reset", r, g)
	}

	// Switching to a mod that removes art/cardimages.zip hides embedded art.
	assets.SetActiveFS(assets.NewLayeredFS(
		assets.Layer{
			FS:          fstest.MapFS{},
			RemoveFiles: map[string]bool{assets.PathCardImagesZip: true},
		},
		assets.Layer{FS: assets.BaseFS()},
	))
	if _, err := ReloadCardImages(); err != nil {
		t.Fatalf("ReloadCardImages() with removed zip: %v", err)
	}
	fetchAndCacheArtwork(art)
	if _, ok := defaultCardImageCache.Get(art.ID); ok {
		t.Fatal("embedded card image archive leaked through RemoveFiles")
	}
	if !art.ImageLoaded() {
		t.Fatal("expected unavailable fallback when embedded zip is hidden and URL is empty")
	}
	img, err := art.CardImage(CardViewFull)
	if err != nil {
		t.Fatalf("CardImage() error = %v", err)
	}
	if _, blanks := CardImageCacheStats(); img == nil || blanks != 1 {
		t.Fatal("expected labeled blank fallback when embedded zip is hidden and URL is empty")
	}
}

func TestCardImageCacheSessionDropsStaleStore(t *testing.T) {
	t.Cleanup(ClearCardImageCache)
	ClearCardImageCache()

	staleSession := defaultCardImageCache.active.Load()
	ClearCardImageCache()

	img := image.NewRGBA(image.Rect(0, 0, CardFullWidth, CardFullHeight))
	staleSession.cache("stale-card-id", img)

	if _, ok := defaultCardImageCache.Get("stale-card-id"); ok {
		t.Fatal("stale session image must not be stored after cache clear")
	}

	curSession := defaultCardImageCache.active.Load()
	curSession.cache("fresh-card-id", img)
	UpdateCardImages()
	if _, ok := defaultCardImageCache.Get("fresh-card-id"); !ok {
		t.Fatal("current session image should be stored")
	}
}

func TestMissingOrInvalidBlankStillDisplaysCards(t *testing.T) {
	for _, fsys := range []fstest.MapFS{{}, {assets.PathCardBlank: {Data: []byte("bad image")}}} {
		assets.SetActiveFS(fsys)
		t.Cleanup(assets.Reset)
		c := NewCardImageCache()
		g := c.active.Load()
		defer g.cancel()
		for view, size := range cardViewSizes {
			img, err := g.view(Artwork{ID: "unprinted:Token", CardName: "Token"}, CardView(view))
			if err != nil || img.Bounds().Size() != size {
				t.Fatalf("bad placeholder for view %d: %v", view, err)
			}
		}
	}
}

func TestLoosePrintingOverridesSlugAndArchive(t *testing.T) {
	art := FindCardByName("Lightning Bolt").DefaultArtwork()
	red := makeCardPNG(t, 245, 342, color.RGBA{R: 255, A: 255})
	green := makeCardPNG(t, 245, 342, color.RGBA{G: 255, A: 255})
	files := fstest.MapFS{
		assets.PathCardImagesZip:                     {Data: makeCardZip(t, map[string][]byte{art.ID + ".png": red})},
		assets.DirCardImages + "/lightning-bolt.png": {Data: red},
		assets.DirCardImages + "/" + art.ID + ".png": {Data: green},
	}
	assets.SetActiveFS(files)
	t.Cleanup(assets.Reset)
	cache := NewCardImageCache()
	if _, err := cache.Reload(); err != nil {
		t.Fatal(err)
	}
	g := cache.active.Load()
	defer g.cancel()
	decoded, ok := g.sources.decode(art.ID)
	if !ok {
		t.Fatal("missing source")
	}
	if r, g, _, _ := decoded.At(0, 0).RGBA(); r != 0 || g == 0 {
		t.Fatal("expected the loose printing to override the name and archive")
	}
}
