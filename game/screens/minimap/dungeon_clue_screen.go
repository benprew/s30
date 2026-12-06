package minimap

import (
	"fmt"
	"image"
	"image/color"
	"strings"

	"github.com/benprew/s30/assets"
	"github.com/benprew/s30/game/domain"
	"github.com/benprew/s30/game/ui/elements"
	"github.com/benprew/s30/game/ui/fonts"
	"github.com/benprew/s30/game/ui/imageutil"
	"github.com/benprew/s30/game/ui/screenui"
	"github.com/benprew/s30/game/world"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

const (
	detailTextX     = 32
	detailMapX      = 500
	detailMapY      = 26
	detailMapW      = 480
	detailMapH      = 230
	detailCardScale = 0.80
	detailCardGap   = 14
	detailDoneBtnID = "DetailDone"
)

// DungeonClueScreen displays all discovered clues, rumored treasure cards, and a
// zoomed map preview (when located) for one dungeon over Clueback.pic.png.
type DungeonClueScreen struct {
	dungeon       *domain.Dungeon
	level         *world.Level
	returnScr     screenui.ScreenName
	returnScreen  screenui.Screen
	highlight     *domain.ClueType
	bg            *ebiten.Image
	doneBtn       *elements.Button
	terrainSprite [][]*ebiten.Image
	mapPreviewBuf *ebiten.Image
	blinkCounter  int
}

// NewDungeonClueScreen creates a standalone clue detail screen for dungeon.
// Clicking Done or pressing Escape returns to returnScr (and optional returnScreen).
// When highlight is non-nil, that newly revealed clue is emphasized in gold.
func NewDungeonClueScreen(
	dungeon *domain.Dungeon,
	level *world.Level,
	returnScr screenui.ScreenName,
	returnScreen screenui.Screen,
	highlight *domain.ClueType,
) *DungeonClueScreen {
	clueImg, err := imageutil.LoadAssetImage(assets.PathDungeonClueBg)
	if err != nil {
		panic(fmt.Errorf("failed to load dungeon clue bg %s: %w", assets.PathDungeonClueBg, err))
	}

	fontFace := &text.GoTextFace{
		Source: fonts.MtgFont,
		Size:   miniMapFontSize,
	}

	clueBtnsImg := decodeAssetRGBA(assets.PathDungeonClueBtns)
	cNorm := cropBlackKey(clueBtnsImg, image.Rect(1, 1, 1+89, 1+35))
	cHover := cropBlackKey(clueBtnsImg, image.Rect(91, 1, 91+89, 1+35))
	cPress := cropBlackKey(clueBtnsImg, image.Rect(181, 1, 181+89, 1+35))

	doneBtn := elements.NewButton(cNorm, cHover, cPress, 35, 669, SCALE)
	doneBtn.ButtonText = elements.ButtonText{
		Text:      "Done",
		Font:      fontFace,
		TextColor: color.White,
		VAlign:    elements.AlignMiddle,
	}
	doneBtn.ID = detailDoneBtnID

	var terrain [][]*ebiten.Image
	var previewBuf *ebiten.Image
	if level != nil && dungeon != nil && dungeon.HasClue(domain.ClueLocation) {
		terrain = loadScaledMiniMapTerrain()
		previewBuf = ebiten.NewImage(detailMapW, detailMapH)
	}

	return &DungeonClueScreen{
		dungeon:       dungeon,
		level:         level,
		returnScr:     returnScr,
		returnScreen:  returnScreen,
		highlight:     highlight,
		bg:            imageutil.ScaleImage(clueImg, SCALE),
		doneBtn:       doneBtn,
		terrainSprite: terrain,
		mapPreviewBuf: previewBuf,
	}
}

func (s *DungeonClueScreen) IsFramed() bool { return false }

func (s *DungeonClueScreen) IsOverlay() bool { return true }

func (s *DungeonClueScreen) Update(W, H int, scale float64) (screenui.ScreenName, screenui.Screen, error) {
	s.blinkCounter = (s.blinkCounter + 1) % blinkPeriod

	if s.doneBtn != nil {
		s.doneBtn.Update(&ebiten.DrawImageOptions{}, scale, W, H)
		if s.doneBtn.IsClicked() {
			return s.returnScr, s.returnScreen, nil
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) ||
		inpututil.IsKeyJustPressed(ebiten.KeySpace) ||
		inpututil.IsKeyJustPressed(ebiten.KeyEnter) {
		return s.returnScr, s.returnScreen, nil
	}
	return screenui.NoScr, nil, nil
}

func (s *DungeonClueScreen) Draw(screen *ebiten.Image, W, H int, scale float64) {
	if s.bg != nil {
		screen.DrawImage(s.bg, &ebiten.DrawImageOptions{})
	}
	d := s.dungeon
	if d == nil {
		if s.doneBtn != nil {
			s.doneBtn.Draw(screen, &ebiten.DrawImageOptions{}, 1.0)
		}
		return
	}

	drawShadowedText(screen, 34, d.Name, detailTextX, 26, color.RGBA{R: 255, G: 230, B: 145, A: 255}, scale)

	sub := fmt.Sprintf("Clues discovered: %d of 3", d.RevealedClueCount())
	if s.highlight != nil {
		sub = fmt.Sprintf("New Dungeon Clue (%d of 3)", d.RevealedClueCount())
	}
	if d.Cleared {
		sub += "  (Cleared)"
	}
	drawShadowedText(screen, 18, sub, detailTextX, 72, color.RGBA{R: 220, G: 205, B: 185, A: 255}, scale)

	sections := []struct {
		heading string
		ct      domain.ClueType
	}{
		{"Creatures:", domain.CluePopulation},
		{"Dungeon Rules:", domain.ClueEffect},
		{"Location:", domain.ClueLocation},
	}
	y := 124
	for _, sec := range sections {
		drawShadowedText(screen, 22, sec.heading, detailTextX, y, color.RGBA{R: 240, G: 195, B: 120, A: 255}, scale)
		y += 30
		body := "- Unknown."
		var bodyCol color.Color = color.RGBA{R: 180, G: 170, B: 165, A: 255}
		if d.HasClue(sec.ct) && d.Clues[sec.ct].Text != "" {
			body = "- " + d.Clues[sec.ct].Text
			bodyCol = color.White
			if s.highlight != nil && *s.highlight == sec.ct {
				bodyCol = color.RGBA{R: 255, G: 235, B: 130, A: 255}
			}
		}
		drawShadowedText(screen, 20, body, detailTextX+10, y, bodyCol, scale)
		y += 56
	}

	if d.HasClue(domain.ClueLocation) && s.level != nil && s.mapPreviewBuf != nil && len(s.terrainSprite) > 0 {
		s.drawLocationPreview(screen, d)
	}

	treasures := d.RemainingTreasureCards()
	drawShadowedText(screen, 22, "Rumored Treasures:", detailMapX, 290, color.RGBA{R: 240, G: 195, B: 120, A: 255}, scale)
	if len(treasures) == 0 {
		msg := "All dungeon treasures have been claimed."
		if !d.Cleared {
			msg = "No restricted treasures recorded."
		}
		drawShadowedText(screen, 19, "- "+msg, detailMapX+10, 326, color.RGBA{R: 230, G: 225, B: 220, A: 255}, scale)
	} else {
		cardX := detailMapX
		cardY := 332
		names := make([]string, 0, len(treasures))
		for i, c := range treasures {
			names = append(names, c.CardName)
			if i >= 3 {
				continue
			}
			img, err := c.CardImage(domain.CardViewFullMini)
			if err != nil || img == nil {
				continue
			}
			opts := &ebiten.DrawImageOptions{}
			opts.GeoM.Scale(detailCardScale, detailCardScale)
			opts.GeoM.Translate(float64(cardX), float64(cardY))
			screen.DrawImage(img, opts)
			cardX += int(float64(img.Bounds().Dx())*detailCardScale) + detailCardGap
		}
		drawShadowedText(screen, 17, strings.Join(names, ", "), detailMapX, 552, color.RGBA{R: 255, G: 245, B: 225, A: 255}, scale)
	}

	if s.doneBtn != nil {
		s.doneBtn.Draw(screen, &ebiten.DrawImageOptions{}, 1.0)
	}
}

func (s *DungeonClueScreen) drawLocationPreview(screen *ebiten.Image, d *domain.Dungeon) {
	buf := s.mapPreviewBuf
	buf.Fill(color.RGBA{R: 16, G: 28, B: 46, A: 255})

	xref := map[int][2]int{
		world.TerrainWater:     {0, 0},
		world.TerrainForest:    {0, 2},
		world.TerrainMarsh:     {0, 3},
		world.TerrainMountains: {0, 5},
		world.TerrainSand:      {0, 6},
		world.TerrainPlains:    {0, 18},
	}
	tileW := s.terrainSprite[0][0].Bounds().Dx() - 1
	tileH := s.terrainSprite[0][0].Bounds().Dy() - 1
	citySpr := s.terrainSprite[1][1]
	castleSpr := s.terrainSprite[1][2]
	dungeonSpr := s.terrainSprite[3][1]

	targetOff := 0
	if d.MapTile.Y%2 == 1 {
		targetOff = tileW / 2
	}
	originX := float64(detailMapW/2) - float64(d.MapTile.X*tileW+targetOff)
	originY := float64(detailMapH/2) - float64(d.MapTile.Y*tileH)/2

	for y, row := range s.level.Tiles {
		offset := 0
		if y%2 == 1 {
			offset = tileW / 2
		}
		py := originY + float64(y*tileH)/2
		if py < -float64(tileH*2) || py > float64(detailMapH+tileH*2) {
			continue
		}
		for x, col := range row {
			px := originX + float64(x*tileW+offset)
			if px < -float64(tileW*2) || px > float64(detailMapW+tileW*2) {
				continue
			}
			opts := &ebiten.DrawImageOptions{}
			opts.GeoM.Translate(px, py)
			coord := xref[col.TerrainType]
			buf.DrawImage(s.terrainSprite[coord[0]][coord[1]], opts)

			if col.IsCity() {
				cOpts := &ebiten.DrawImageOptions{}
				cOpts.GeoM.Translate(px, py-13)
				buf.DrawImage(citySpr, cOpts)
			}
			if col.IsCastle && col.Castle != nil {
				cOpts := &ebiten.DrawImageOptions{}
				cOpts.GeoM.Translate(px, py-13)
				buf.DrawImage(castleSpr, cOpts)
			}
			if x == d.MapTile.X && y == d.MapTile.Y && s.blinkCounter%blinkPeriod < blinkVisible {
				dOpts := &ebiten.DrawImageOptions{}
				dOpts.GeoM.Translate(px, py-10)
				buf.DrawImage(dungeonSpr, dOpts)
			}
		}
	}

	for y, row := range s.level.Tiles {
		offset := 0
		if y%2 == 1 {
			offset = tileW / 2
		}
		py := originY + float64(y*tileH)/2
		if py < -20 || py > float64(detailMapH+20) {
			continue
		}
		for x, col := range row {
			if !col.IsCity() || col.City.Name == "" {
				continue
			}
			px := originX + float64(x*tileW+offset)
			if px < -40 || px > float64(detailMapW+40) {
				continue
			}
			lbl := elements.NewText(15, col.City.Name, 0, 8)
			tw, _ := lbl.Measure()
			lbl.X = int(px - tw/2 + float64(tileW)/2)
			lbl.Y = int(py + 12)
			lbl.Color = color.White
			lbl.Draw(buf, &ebiten.DrawImageOptions{}, 1.0)
		}
	}

	pOpts := &ebiten.DrawImageOptions{}
	pOpts.GeoM.Translate(detailMapX, detailMapY)
	screen.DrawImage(buf, pOpts)
	vector.StrokeRect(screen, detailMapX-2, detailMapY-2, detailMapW+4, detailMapH+4, 3, color.RGBA{R: 165, G: 120, B: 75, A: 255}, false)
	vector.StrokeRect(screen, detailMapX-5, detailMapY-5, detailMapW+10, detailMapH+10, 1.5, color.RGBA{R: 55, G: 35, B: 22, A: 240}, false)
}
