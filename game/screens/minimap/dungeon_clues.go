package minimap

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	_ "image/png"
	"strings"

	"github.com/benprew/s30/assets"
	"github.com/benprew/s30/game/domain"
	"github.com/benprew/s30/game/ui"
	"github.com/benprew/s30/game/ui/elements"
	"github.com/benprew/s30/game/ui/imageutil"
	"github.com/benprew/s30/game/ui/screenui"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// Geometry of Dung_Bd.pic.png (640x480) scaled by SCALE (1.6) to 1024x768.
const (
	boardColLeftX    = 134 // 84 * 1.6
	boardColLeftW    = 402 // 251 * 1.6
	boardColRightX   = 555 // 347 * 1.6
	boardColRightW   = 405 // 253 * 1.6
	boardGridTopY    = 117 // 73 * 1.6
	boardRowPitch    = 99  // 62 * 1.6
	boardThumbSize   = 99  // 62 * 1.6
	boardRowsPerPage = 6
	boardPageEntries = boardRowsPerPage * 2

	boardDoneBtnID  = "BoardDone"
	boardMapBtnID   = "BoardWorldMap"
	boardScrollUpID = "BoardScrollUp"
	boardScrollDnID = "BoardScrollDown"
)

// dungeonListThumbCoords mirrors world.dungeonSpriteCoords in Locatn03.spr.png.
var dungeonListThumbCoords = [][2]int{
	{0, 4},
	{0, 5},
	{2, 0},
	{2, 1},
	{2, 2},
	{2, 3},
	{2, 4},
	{2, 5},
}

type dungeonBoardAssets struct {
	boardBg       *ebiten.Image
	boardDoneBtn  *elements.Button
	boardMapBtn   *elements.Button
	scrollUpBtn   *elements.Button
	scrollDownBtn *elements.Button
	thumbs        []*ebiten.Image
}

func loadDungeonBoardAssets(fontFace *text.GoTextFace) dungeonBoardAssets {
	boardImg, err := imageutil.LoadAssetImage(assets.PathDungeonBoard)
	if err != nil {
		panic(fmt.Errorf("failed to load dungeon board %s: %w", assets.PathDungeonBoard, err))
	}

	barImg := decodeAssetRGBA(assets.PathDungeonBar)
	doneNorm := cropBlackKey(barImg, image.Rect(16, 1, 16+59, 1+26))
	doneHover := cropBlackKey(barImg, image.Rect(76, 1, 76+59, 1+26))
	donePress := cropBlackKey(barImg, image.Rect(136, 1, 136+59, 1+26))

	boardDoneBtn := elements.NewButton(doneNorm, doneHover, donePress, 826, 46, SCALE)
	boardDoneBtn.ButtonText = elements.ButtonText{
		Text:      "Done",
		Font:      fontFace,
		TextColor: color.White,
		VAlign:    elements.AlignMiddle,
	}
	boardDoneBtn.ID = boardDoneBtnID

	boardMapBtn := elements.NewButton(doneNorm, doneHover, donePress, 718, 46, SCALE)
	boardMapBtn.ButtonText = elements.ButtonText{
		Text:      "Map",
		Font:      fontFace,
		TextColor: color.White,
		VAlign:    elements.AlignMiddle,
	}
	boardMapBtn.ID = boardMapBtnID

	upNorm := cropBlackKey(barImg, image.Rect(16, 28, 16+31, 28+36))
	upHover := cropBlackKey(barImg, image.Rect(48, 28, 48+31, 28+36))
	upPress := cropBlackKey(barImg, image.Rect(80, 28, 80+31, 28+36))
	scrollUpBtn := elements.NewButton(upNorm, upHover, upPress, 38, 350, SCALE)
	scrollUpBtn.ID = boardScrollUpID

	dnNorm := cropBlackKey(barImg, image.Rect(144, 28, 144+31, 28+36))
	dnHover := cropBlackKey(barImg, image.Rect(176, 28, 176+31, 28+36))
	dnPress := cropBlackKey(barImg, image.Rect(208, 28, 208+31, 28+36))
	scrollDownBtn := elements.NewButton(dnNorm, dnHover, dnPress, 38, 416, SCALE)
	scrollDownBtn.ID = boardScrollDnID

	return dungeonBoardAssets{
		boardBg:       imageutil.ScaleImage(boardImg, SCALE),
		boardDoneBtn:  boardDoneBtn,
		boardMapBtn:   boardMapBtn,
		scrollUpBtn:   scrollUpBtn,
		scrollDownBtn: scrollDownBtn,
		thumbs:        loadDungeonThumbnails(),
	}
}

func loadDungeonThumbnails() []*ebiten.Image {
	sheet, err := imageutil.LoadAssetSpriteSheet(6, 4, assets.PathDungeons)
	if err != nil {
		return nil
	}
	thumbs := make([]*ebiten.Image, 0, len(dungeonListThumbCoords))
	for _, coord := range dungeonListThumbCoords {
		r, c := coord[0], coord[1]
		if r >= len(sheet) || c >= len(sheet[r]) || sheet[r][c] == nil {
			thumbs = append(thumbs, nil)
			continue
		}
		src := sheet[r][c]
		b := src.Bounds()
		fit := min(float64(boardThumbSize-10)/float64(b.Dx()), float64(boardThumbSize-10)/float64(b.Dy()))
		thumbs = append(thumbs, imageutil.ScaleImage(src, fit))
	}
	return thumbs
}

func decodeAssetRGBA(assetPath string) *image.RGBA {
	data, err := assets.ReadFile(assetPath)
	if err != nil {
		panic(fmt.Errorf("failed to read %s: %w", assetPath, err))
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		panic(fmt.Errorf("failed to decode %s: %w", assetPath, err))
	}
	b := img.Bounds()
	rgba := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			rgba.Set(x-b.Min.X, y-b.Min.Y, img.At(x, y))
		}
	}
	return rgba
}

// cropBlackKey extracts r from src and clears pure-black palette-0 outer pixels to transparent.
func cropBlackKey(src *image.RGBA, r image.Rectangle) *ebiten.Image {
	out := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	for y := 0; y < r.Dy(); y++ {
		for x := 0; x < r.Dx(); x++ {
			c := src.RGBAAt(r.Min.X+x, r.Min.Y+y)
			if c.R == 0 && c.G == 0 && c.B == 0 {
				c.A = 0
			}
			out.SetRGBA(x, y, c)
		}
	}
	return ebiten.NewImageFromImage(out)
}

func (m *MiniMap) discoveredDungeons() []*domain.Dungeon {
	if m.level == nil {
		return nil
	}
	var out []*domain.Dungeon
	for _, d := range m.level.Dungeons {
		if d == nil || d.IsCastle() || !d.HasAnyClue() {
			continue
		}
		out = append(out, d)
	}
	return out
}

func (m *MiniMap) boardCellRect(slot int) image.Rectangle {
	row := slot / 2
	col := slot % 2
	x := boardColLeftX
	w := boardColLeftW
	if col == 1 {
		x = boardColRightX
		w = boardColRightW
	}
	y := boardGridTopY + row*boardRowPitch
	return image.Rect(x, y, x+w, y+boardRowPitch)
}

func (m *MiniMap) dungeonThumbFor(d *domain.Dungeon) *ebiten.Image {
	if len(m.dungeonThumbs) == 0 || d == nil {
		return nil
	}
	var seed int64
	if m.level != nil {
		seed = m.level.GenerationSeed
	}
	value := uint64(seed) ^ uint64(uint32(d.MapTile.X))*0x9e3779b1 ^ uint64(uint32(d.MapTile.Y))*0x85ebca77
	value ^= value >> 30
	value *= 0xbf58476d1ce4e5b9
	value ^= value >> 27
	return m.dungeonThumbs[int(value%uint64(len(m.dungeonThumbs)))]
}

func (m *MiniMap) openDungeonClueScreen(d *domain.Dungeon) (screenui.ScreenName, screenui.Screen) {
	return screenui.DungeonClueScr, NewDungeonClueScreen(d, m.level, screenui.DungeonCluesScr, nil, nil)
}

func (m *MiniMap) updateDungeonList(W, H int, scale float64) (screenui.ScreenName, screenui.Screen, error) {
	opts := &ebiten.DrawImageOptions{}
	if m.boardDoneBtn != nil {
		m.boardDoneBtn.Update(opts, scale, W, H)
		if m.boardDoneBtn.IsClicked() {
			return screenui.PopScr, nil, nil
		}
	}
	if m.boardMapBtn != nil {
		m.boardMapBtn.Update(opts, scale, W, H)
		if m.boardMapBtn.IsClicked() {
			m.OpenWorldMap()
			return screenui.NoScr, nil, nil
		}
	}

	discovered := m.discoveredDungeons()
	maxOffset := max(0, ((len(discovered)+1)&^1)-boardPageEntries)
	if m.dungeonScroll > maxOffset {
		m.dungeonScroll = maxOffset
	}

	if m.scrollUpBtn != nil && m.dungeonScroll > 0 {
		m.scrollUpBtn.Update(opts, scale, W, H)
		if m.scrollUpBtn.IsClicked() {
			m.dungeonScroll = max(0, m.dungeonScroll-2)
		}
	}
	if m.scrollDownBtn != nil && m.dungeonScroll < maxOffset {
		m.scrollDownBtn.Update(opts, scale, W, H)
		if m.scrollDownBtn.IsClicked() {
			m.dungeonScroll = min(maxOffset, m.dungeonScroll+2)
		}
	}

	end := min(len(discovered), m.dungeonScroll+boardPageEntries)
	for slot, d := range discovered[m.dungeonScroll:end] {
		if ui.Click(m.boardCellRect(slot)) {
			nextName, nextScr := m.openDungeonClueScreen(d)
			return nextName, nextScr, nil
		}
	}

	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		return screenui.PopScr, nil, nil
	}
	return screenui.NoScr, nil, nil
}

func (m *MiniMap) drawDungeonList(screen *ebiten.Image, scale float64) {
	if m.dungeonBoardBg != nil {
		screen.DrawImage(m.dungeonBoardBg, &ebiten.DrawImageOptions{})
	}

	drawShadowedText(screen, 30, "Dungeon & Castle Clues", boardColLeftX, 44, color.RGBA{R: 245, G: 225, B: 165, A: 255}, scale)

	if m.boardDoneBtn != nil {
		m.boardDoneBtn.Draw(screen, &ebiten.DrawImageOptions{}, 1.0)
	}
	if m.boardMapBtn != nil {
		m.boardMapBtn.Draw(screen, &ebiten.DrawImageOptions{}, 1.0)
	}

	discovered := m.discoveredDungeons()
	if len(discovered) > boardPageEntries {
		if m.scrollUpBtn != nil {
			m.scrollUpBtn.Draw(screen, &ebiten.DrawImageOptions{}, 1.0)
		}
		if m.scrollDownBtn != nil {
			m.scrollDownBtn.Draw(screen, &ebiten.DrawImageOptions{}, 1.0)
		}
	}

	if len(discovered) == 0 {
		lines := []string{
			"No dungeon clues discovered yet.",
			"Defeat wandering enemies, speak with Wise Men,",
			"or complete quests to uncover hidden dungeons.",
		}
		y := 320
		for i, line := range lines {
			size := 20.0
			var col color.Color = color.RGBA{R: 215, G: 220, B: 235, A: 255}
			if i == 0 {
				size = 26
				col = color.RGBA{R: 255, G: 225, B: 140, A: 255}
			}
			txt := elements.NewText(size, line, boardColLeftX, y)
			txt.Color = col
			txt.HAlign = elements.AlignCenter
			txt.BoundsW = float64(boardColRightX + boardColRightW - boardColLeftX)
			txt.Draw(screen, &ebiten.DrawImageOptions{}, scale)
			y += 38
		}
		return
	}

	mp := ui.Position()
	end := min(len(discovered), m.dungeonScroll+boardPageEntries)
	for slot, d := range discovered[m.dungeonScroll:end] {
		rect := m.boardCellRect(slot)
		hovered := mp.In(rect)
		if hovered {
			vector.FillRect(screen, float32(rect.Min.X+boardThumbSize), float32(rect.Min.Y+1), float32(rect.Dx()-boardThumbSize-1), float32(rect.Dy()-2), color.RGBA{R: 255, G: 225, B: 120, A: 28}, false)
		}

		if d.HasClue(domain.ClueLocation) {
			if thumb := m.dungeonThumbFor(d); thumb != nil {
				tb := thumb.Bounds()
				tOpts := &ebiten.DrawImageOptions{}
				tOpts.GeoM.Translate(
					float64(rect.Min.X+(boardThumbSize-tb.Dx())/2),
					float64(rect.Min.Y+(boardThumbSize-tb.Dy())/2),
				)
				if d.Cleared {
					tOpts.ColorScale.ScaleAlpha(0.45)
				}
				screen.DrawImage(thumb, tOpts)
			}
		} else {
			q := elements.NewText(32, "?", rect.Min.X, rect.Min.Y+28)
			q.Color = color.RGBA{R: 90, G: 110, B: 135, A: 180}
			q.HAlign = elements.AlignCenter
			q.BoundsW = boardThumbSize
			q.Draw(screen, &ebiten.DrawImageOptions{}, scale)
		}

		textX := rect.Min.X + boardThumbSize + 14
		var nameColor color.Color = color.White
		if hovered {
			nameColor = color.RGBA{R: 255, G: 230, B: 115, A: 255}
		} else if d.Cleared {
			nameColor = color.RGBA{R: 155, G: 160, B: 175, A: 255}
		}
		drawShadowedText(screen, 21, d.Name, textX, rect.Min.Y+12, nameColor, scale)

		summary := dungeonListSummary(d)
		drawShadowedText(screen, 15, summary, textX, rect.Min.Y+44, color.RGBA{R: 195, G: 210, B: 230, A: 255}, scale)

		meta := fmt.Sprintf("Clues %d/3", d.RevealedClueCount())
		if d.Cleared {
			meta = "Cleared  |  " + meta
		} else if n := len(d.RemainingTreasureCards()); n > 0 {
			meta = fmt.Sprintf("%s  |  %d treasure(s)", meta, n)
		}
		drawShadowedText(screen, 14, meta, textX, rect.Min.Y+70, color.RGBA{R: 155, G: 175, B: 205, A: 255}, scale)
	}
}

func dungeonListSummary(d *domain.Dungeon) string {
	var parts []string
	if d.HasClue(domain.ClueLocation) && d.Clues[domain.ClueLocation].Text != "" {
		parts = append(parts, strings.TrimSuffix(d.Clues[domain.ClueLocation].Text, "."))
	}
	if d.HasClue(domain.CluePopulation) {
		parts = append(parts, fmt.Sprintf("%s %s", d.Difficulty, domain.ColorMaskToString(d.Color)))
	}
	if len(parts) == 0 && d.HasClue(domain.ClueEffect) && d.Clues[domain.ClueEffect].Text != "" {
		parts = append(parts, strings.TrimSuffix(d.Clues[domain.ClueEffect].Text, "."))
	}
	if len(parts) == 0 {
		return "Click to inspect clues"
	}
	return strings.Join(parts, " - ")
}

func drawShadowedText(screen *ebiten.Image, size float64, label string, x, y int, col color.Color, scale float64) {
	sh := elements.NewText(size, label, x+2, y+2)
	sh.Color = color.RGBA{R: 10, G: 8, B: 12, A: 225}
	sh.Draw(screen, &ebiten.DrawImageOptions{}, scale)

	txt := elements.NewText(size, label, x, y)
	txt.Color = col
	txt.Draw(screen, &ebiten.DrawImageOptions{}, scale)
}
