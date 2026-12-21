package ui

import (
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// DrawCursor draws the software pointer when gamepad cursor mode is active.
func DrawCursor(screen *ebiten.Image) {
	if !GamepadCursorActive() || screen == nil {
		return
	}

	pos := Position()
	x := float32(pos.X)
	y := float32(pos.Y)

	var path vector.Path
	path.MoveTo(x, y)
	path.LineTo(x, y+20)
	path.LineTo(x+5, y+15)
	path.LineTo(x+9, y+23)
	path.LineTo(x+12, y+21)
	path.LineTo(x+8, y+13)
	path.LineTo(x+15, y+13)
	path.Close()

	fillColor := color.RGBA{R: 250, G: 244, B: 224, A: 255}
	if Pressed() {
		fillColor = color.RGBA{R: 255, G: 215, B: 90, A: 255}
	}

	fillOpts := &vector.DrawPathOptions{AntiAlias: true}
	fillOpts.ColorScale.ScaleWithColor(fillColor)
	vector.FillPath(screen, &path, &vector.FillOptions{}, fillOpts)

	strokeOpts := &vector.DrawPathOptions{AntiAlias: true}
	strokeOpts.ColorScale.ScaleWithColor(color.RGBA{R: 24, G: 18, B: 12, A: 255})
	vector.StrokePath(screen, &path, &vector.StrokeOptions{Width: 1.75, MiterLimit: 10}, strokeOpts)
}
