package imageutil

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
	"testing/fstest"

	"github.com/benprew/s30/assets"
)

func encodeTestPNG(t *testing.T, w, h int, clr color.Color) []byte {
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

func TestLoadAssetImage(t *testing.T) {
	t.Cleanup(assets.Reset)

	img, err := LoadAssetImage(assets.PathMenuSquare)
	if err != nil {
		t.Fatalf("LoadAssetImage(%q) error: %v", assets.PathMenuSquare, err)
	}
	if img.Bounds().Empty() {
		t.Fatal("expected non-empty image")
	}

	if _, missingErr := LoadAssetImage("art/does-not-exist.png"); missingErr == nil {
		t.Fatal("expected error for missing asset")
	}

	override := fstest.MapFS{
		assets.PathMenuSquare: {Data: encodeTestPNG(t, 12, 14, color.RGBA{R: 255, A: 255})},
	}
	assets.SetActiveFS(assets.NewLayeredFS(assets.Layer{FS: override}, assets.Layer{FS: assets.BaseFS()}))

	modImg, err := LoadAssetImage(assets.PathMenuSquare)
	if err != nil {
		t.Fatalf("LoadAssetImage override error: %v", err)
	}
	if modImg.Bounds().Dx() != 12 || modImg.Bounds().Dy() != 14 {
		t.Fatalf("override bounds = %v, want 12x14", modImg.Bounds())
	}
}

func TestLoadAssetSpriteSheet(t *testing.T) {
	sheet, err := LoadAssetSpriteSheet(3, 1, assets.PathTradbut1)
	if err != nil {
		t.Fatalf("LoadAssetSpriteSheet error: %v", err)
	}
	if len(sheet) != 1 || len(sheet[0]) != 3 {
		t.Fatalf("sheet shape = %dx%d, want 1x3", len(sheet), len(sheet[0]))
	}

	if _, err := LoadAssetSpriteSheet(3, 1, "art/missing.png"); err == nil {
		t.Fatal("expected error for missing sprite sheet")
	}
}

func TestLoadAssetMappedSprite(t *testing.T) {
	sprites, err := LoadAssetMappedSprite(assets.PathMiniMapFrameSprite, assets.PathMiniMapFrameSpriteMap)
	if err != nil {
		t.Fatalf("LoadAssetMappedSprite error: %v", err)
	}
	if len(sprites) == 0 {
		t.Fatal("expected non-empty mapped sprites")
	}

	if _, err := LoadAssetMappedSprite("art/missing.png", assets.PathMiniMapFrameSpriteMap); err == nil {
		t.Fatal("expected error for missing sprite image")
	}
	if _, err := LoadAssetMappedSprite(assets.PathMiniMapFrameSprite, "art/missing.json"); err == nil {
		t.Fatal("expected error for missing sprite map")
	}
}

func TestLoadAssetVariableRowSpriteSheet(t *testing.T) {
	rowSpecs := []RowSpec{
		{Count: 48, Width: 13, Height: 13},
		{Count: 6, Width: 13, Height: 20},
	}
	rows, err := LoadAssetVariableRowSpriteSheet(rowSpecs, assets.PathMiniMapTerrSpr)
	if err != nil {
		t.Fatalf("LoadAssetVariableRowSpriteSheet error: %v", err)
	}
	if len(rows) != 2 || len(rows[0]) != 48 || len(rows[1]) != 6 {
		t.Fatalf("unexpected row counts: %d", len(rows))
	}

	if _, err := LoadAssetVariableRowSpriteSheet(rowSpecs, "art/missing.png"); err == nil {
		t.Fatal("expected error for missing variable row sprite sheet")
	}
}

func TestLoadAssetButtonMap(t *testing.T) {
	sprites, err := LoadAssetButtonMap(assets.PathBuyCardsSprite, assets.PathBuyCardsSpriteMap)
	if err != nil {
		t.Fatalf("LoadAssetButtonMap error: %v", err)
	}
	if len(sprites) == 0 {
		t.Fatal("expected non-empty button map")
	}

	if _, err := LoadAssetButtonMap("art/missing.png", assets.PathBuyCardsSpriteMap); err == nil {
		t.Fatal("expected error for missing button sprite image")
	}
	if _, err := LoadAssetButtonMap(assets.PathBuyCardsSprite, "art/missing.json"); err == nil {
		t.Fatal("expected error for missing button sprite map")
	}
}

func TestDecodeMaskedImageUsesLuminance(t *testing.T) {
	raw := encodeTestPNG(t, 2, 1, color.RGBA{G: 255, A: 255})
	img, err := decodeMaskedImage(raw)
	if err != nil {
		t.Fatal(err)
	}
	want := color.NRGBA{G: 255, A: 150}
	if got := img.NRGBAAt(0, 0); got != want {
		t.Errorf("green mask gave %v, want %v", got, want)
	}
}

func TestLoadAssetMaskedImage(t *testing.T) {
	t.Cleanup(assets.Reset)
	t.Cleanup(ResetRegistry)

	summonPath := assets.DirDuel + "/Summon.pic.png"
	raw, err := assets.ReadFile(summonPath)
	if err != nil {
		t.Fatalf("ReadFile(%q) error: %v", summonPath, err)
	}
	nrgba, err := decodeMaskedImage(raw)
	if err != nil {
		t.Fatalf("decodeMaskedImage(%q) error: %v", summonPath, err)
	}
	if nrgba.Bounds().Dx() != 97 || nrgba.Bounds().Dy() != 97 {
		t.Fatalf("decoded bounds = %v, want 97x97", nrgba.Bounds())
	}
	if got := nrgba.NRGBAAt(0, 0).A; got != 0 {
		t.Fatalf("corner alpha = %d, want 0 (transparent background)", got)
	}
	opaqueCount := 0
	for y := range 97 {
		for x := range 97 {
			if nrgba.NRGBAAt(x, y).A == 255 {
				opaqueCount++
			}
		}
	}
	if opaqueCount != 1788 {
		t.Fatalf("opaque pixel count = %d, want 1788", opaqueCount)
	}

	img, err := LoadAssetMaskedImage(summonPath)
	if err != nil {
		t.Fatalf("LoadAssetMaskedImage(%q) error: %v", summonPath, err)
	}
	if img.Bounds().Dx() != 97 || img.Bounds().Dy() != 97 {
		t.Fatalf("sprite bounds = %v, want 97x97", img.Bounds())
	}

	if _, widthErr := LoadMaskedImage(encodeTestPNG(t, 5, 4, color.RGBA{R: 255, A: 255})); widthErr == nil {
		t.Fatal("expected error for odd-width masked image")
	}
	if _, missingErr := LoadAssetMaskedImage("art/does-not-exist.png"); missingErr == nil {
		t.Fatal("expected error for missing masked asset")
	}

	override := fstest.MapFS{
		summonPath: {Data: encodeTestPNG(t, 20, 10, color.RGBA{R: 255, G: 255, B: 255, A: 255})},
	}
	assets.SetActiveFS(assets.NewLayeredFS(assets.Layer{FS: override}, assets.Layer{FS: assets.BaseFS()}))

	modImg, err := LoadAssetMaskedImage(summonPath)
	if err != nil {
		t.Fatalf("LoadAssetMaskedImage override error: %v", err)
	}
	if modImg.Bounds().Dx() != 10 || modImg.Bounds().Dy() != 10 {
		t.Fatalf("override bounds = %v, want 10x10", modImg.Bounds())
	}
}
