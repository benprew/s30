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
		assets.PathCardImagesZip:                  {Data: zipBytes},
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
	if !bolt.ImageLoaded() {
		t.Fatal("expected Lightning Bolt image to be loaded via sanitized name alias")
	}
	if !bear.ImageLoaded() {
		t.Fatal("expected Grizzly Bears image to be loaded from art/cardimages.zip")
	}

	// Clearing resets all caches including labeled blanks and blankCardImage.
	_ = labeledBlankCard("Test Token")
	ClearCardImageCache()
	cards, blanks := CardImageCacheStats()
	if cards != 0 || blanks != 0 {
		t.Fatalf("after ClearCardImageCache: cards=%d blanks=%d, want 0, 0", cards, blanks)
	}
}

func TestCardImageCacheGenerationDropsStaleStore(t *testing.T) {
	t.Cleanup(ClearCardImageCache)
	ClearCardImageCache()

	staleGen := cardImageCacheGen.Load()
	ClearCardImageCache()

	img := image.NewRGBA(image.Rect(0, 0, CardFullWidth, CardFullHeight))
	cacheCardImageForGen(staleGen, "stale-card-id", img)

	if _, ok := cardImages.Load("stale-card-id"); ok {
		t.Fatal("stale generation image must not be stored after cache clear")
	}

	curGen := cardImageCacheGen.Load()
	cacheCardImageForGen(curGen, "fresh-card-id", img)
	if _, ok := cardImages.Load("fresh-card-id"); !ok {
		t.Fatal("current generation image should be stored")
	}
}
