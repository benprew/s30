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

func mkFont(assetPath string) *text.GoTextFaceSource {
	fontBytes, err := assets.ReadFile(assetPath)
	if err != nil {
		panic(fmt.Errorf("failed to read font %q: %w", assetPath, err))
	}
	font, err := text.NewGoTextFaceSource(bytes.NewReader(fontBytes))
	if err != nil {
		panic(fmt.Errorf("failed to create font source: %w", err))
	}
	return font
}

func DrawText(screen *ebiten.Image, txt string, fontFace *text.GoTextFace, options *ebiten.DrawImageOptions) {
	R, G, B, A := color.White.RGBA()
	options.ColorScale.Scale(float32(R)/65535, float32(G)/65535, float32(B)/65535, float32(A)/65535)
	textOpts := text.DrawOptions{DrawImageOptions: *options}
	text.Draw(screen, txt, fontFace, &textOpts)
}
