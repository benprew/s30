package fonts

import (
	"bytes"
	"fmt"
	"image/color"

	"github.com/benprew/s30/assets"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

var MtgFont = mkFont(assets.PathMagicTTF)
var MtgSymFont = mkFont(assets.PathMagicSymTTF)

func loadFont(assetPath string) (*text.GoTextFaceSource, error) {
	fontBytes, err := assets.ReadFile(assetPath)
	if err != nil {
		return nil, fmt.Errorf("read font %q: %w", assetPath, err)
	}
	font, err := text.NewGoTextFaceSource(bytes.NewReader(fontBytes))
	if err != nil {
		return nil, fmt.Errorf("create font source %q: %w", assetPath, err)
	}
	return font, nil
}

func mkFont(assetPath string) *text.GoTextFaceSource {
	font, err := loadFont(assetPath)
	if err != nil {
		panic(err)
	}
	return font
}

// Reload reloads both font faces from the active asset filesystem. Existing
// fonts remain unchanged if either font fails to load.
func Reload() error {
	mtg, err := loadFont(assets.PathMagicTTF)
	if err != nil {
		return err
	}
	sym, err := loadFont(assets.PathMagicSymTTF)
	if err != nil {
		return err
	}
	MtgFont = mtg
	MtgSymFont = sym
	return nil
}

func DrawText(screen *ebiten.Image, txt string, fontFace *text.GoTextFace, options *ebiten.DrawImageOptions) {
	R, G, B, A := color.White.RGBA()
	options.ColorScale.Scale(float32(R)/65535, float32(G)/65535, float32(B)/65535, float32(A)/65535)
	textOpts := text.DrawOptions{DrawImageOptions: *options}
	text.Draw(screen, txt, fontFace, &textOpts)
}
