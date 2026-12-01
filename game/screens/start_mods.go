package screens

import (
	"fmt"
	"image"
	"image/color"
	"io/fs"

	"github.com/benprew/s30/assets"
	"github.com/benprew/s30/game/mods"
	"github.com/benprew/s30/game/ui"
	"github.com/benprew/s30/game/ui/elements"
	"github.com/benprew/s30/game/ui/fonts"
	"github.com/benprew/s30/game/ui/imageutil"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

const (
	modListX        = 56
	modListY        = 110
	modListW        = 404
	modListH        = 440
	modRowHeight    = 40
	modVisibleRows  = 10
	modDetailX      = 484
	modDetailY      = 110
	modDetailW      = 484
	modDetailH      = 440
	modPreviewMaxW  = 440
	modPreviewMaxH  = 140
)

type modListItem struct {
	mod   *mods.Mod // nil represents Vanilla
	label string
}

func (s *StartScreen) showModsButton() bool {
	if s.modsButtonChecked {
		return s.hasModsOption
	}
	s.modsButtonChecked = true
	if dir, err := mods.ModsDir(); err == nil && dir != "" {
		s.modsDirDisplay = dir
		s.hasModsOption = true
		return true
	}
	discovered, err := mods.Discover()
	if err == nil && len(discovered) > 0 {
		s.hasModsOption = true
		return true
	}
	s.hasModsOption = false
	return false
}

func (s *StartScreen) enterModsMode() {
	s.mode = startModeMods
	s.modError = ""
	s.refreshModList()
}

func (s *StartScreen) refreshModList() {
	if dir, err := mods.ModsDir(); err == nil {
		s.modsDirDisplay = dir
	}

	discovered, err := mods.Discover()
	if err != nil {
		s.modError = err.Error()
	}

	active := mods.Active()
	activeID := ""
	if active != nil {
		activeID = active.Manifest.ID
	}

	items := make([]modListItem, 0, len(discovered)+1)
	vanillaPrefix := "  "
	if activeID == "" {
		vanillaPrefix = "* "
	}
	items = append(items, modListItem{
		mod:   nil,
		label: vanillaPrefix + "Vanilla (Base Game)",
	})

	selectedIdx := 0
	for _, m := range discovered {
		prefix := "  "
		if m.Valid() && m.Manifest.ID == activeID {
			prefix = "* "
			selectedIdx = len(items)
		}
		tag := "[" + m.Source.String() + "]"
		if !m.Valid() {
			tag = "[Error]"
		}
		items = append(items, modListItem{
			mod:   m,
			label: fmt.Sprintf("%s%s %s", prefix, m.DisplayName(), tag),
		})
	}

	s.modItems = items
	s.modScrollOffset = 0
	s.selectModIndex(selectedIdx)
	s.ensureModsPanelButtons()
}

func (s *StartScreen) ensureModsPanelButtons() {
	if s.modApplyBtn != nil {
		return
	}
	btnSprites, err := imageutil.LoadAssetSpriteSheet(3, 1, assets.PathTradbut1)
	if err != nil {
		return
	}
	fontFace := &text.GoTextFace{Source: fonts.MtgFont, Size: 22}
	applyW, _ := elements.TextButtonSize("Apply", fontFace)
	refreshW, _ := elements.TextButtonSize("Refresh", fontFace)
	backW, _ := elements.TextButtonSize("Back", fontFace)

	const gap = 24
	const btnY = 650

	if s.modsDirDisplay != "" {
		totalW := refreshW + gap + applyW + gap + backW
		startX := (virtScreenW - totalW) / 2
		s.modRefreshBtn = elements.NewButtonFromConfig(elements.ButtonConfig{
			Normal: btnSprites[0][0], Hover: btnSprites[0][1], Pressed: btnSprites[0][2],
			Text: "Refresh", Font: fontFace, ID: "mods_refresh", X: startX, Y: btnY,
		})
		s.modApplyBtn = elements.NewButtonFromConfig(elements.ButtonConfig{
			Normal: btnSprites[0][0], Hover: btnSprites[0][1], Pressed: btnSprites[0][2],
			Text: "Apply", Font: fontFace, ID: "mods_apply", X: startX + refreshW + gap, Y: btnY,
		})
		s.modBackBtn = elements.NewButtonFromConfig(elements.ButtonConfig{
			Normal: btnSprites[0][0], Hover: btnSprites[0][1], Pressed: btnSprites[0][2],
			Text: "Back", Font: fontFace, ID: "mods_back", X: startX + refreshW + gap + applyW + gap, Y: btnY,
		})
		return
	}

	totalW := applyW + gap + backW
	startX := (virtScreenW - totalW) / 2
	s.modApplyBtn = elements.NewButtonFromConfig(elements.ButtonConfig{
		Normal: btnSprites[0][0], Hover: btnSprites[0][1], Pressed: btnSprites[0][2],
		Text: "Apply", Font: fontFace, ID: "mods_apply", X: startX, Y: btnY,
	})
	s.modBackBtn = elements.NewButtonFromConfig(elements.ButtonConfig{
		Normal: btnSprites[0][0], Hover: btnSprites[0][1], Pressed: btnSprites[0][2],
		Text: "Back", Font: fontFace, ID: "mods_back", X: startX + applyW + gap, Y: btnY,
	})
}

func (s *StartScreen) selectModIndex(idx int) {
	if len(s.modItems) == 0 {
		s.modSelectedIdx = 0
		s.modPreviewImg = nil
		return
	}
	if idx < 0 {
		idx = 0
	}
	if idx >= len(s.modItems) {
		idx = len(s.modItems) - 1
	}
	s.modSelectedIdx = idx
	if idx < s.modScrollOffset {
		s.modScrollOffset = idx
	}
	if idx >= s.modScrollOffset+modVisibleRows {
		s.modScrollOffset = idx - modVisibleRows + 1
	}
	s.modPreviewImg = loadModPreviewImage(s.modItems[idx].mod)
}

func loadModPreviewImage(m *mods.Mod) *ebiten.Image {
	if m == nil || !m.Valid() || m.Manifest.PreviewImage == "" {
		return nil
	}
	fsys, closer, err := m.OpenFS()
	if err != nil {
		return nil
	}
	if closer != nil {
		defer closer.Close()
	}
	data, err := fs.ReadFile(fsys, m.Manifest.PreviewImage)
	if err != nil {
		return nil
	}
	img, err := imageutil.LoadImage(data)
	if err != nil {
		return nil
	}
	b := img.Bounds()
	if b.Dx() == 0 || b.Dy() == 0 {
		return nil
	}
	scaleX := float64(modPreviewMaxW) / float64(b.Dx())
	scaleY := float64(modPreviewMaxH) / float64(b.Dy())
	scale := min(scaleX, scaleY, 1.0)
	if scale < 1.0 {
		return imageutil.ScaleImage(img, scale)
	}
	return img
}

func (s *StartScreen) updateModsMode(W, H int, scale float64) {
	opts := &ebiten.DrawImageOptions{}

	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		s.mode = startModeMenu
		s.modError = ""
		return
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyArrowUp) && s.modSelectedIdx > 0 {
		s.selectModIndex(s.modSelectedIdx - 1)
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyArrowDown) && s.modSelectedIdx+1 < len(s.modItems) {
		s.selectModIndex(s.modSelectedIdx + 1)
	}

	_, wheelY := ebiten.Wheel()
	if wheelY > 0 && s.modScrollOffset > 0 {
		s.modScrollOffset--
	} else if wheelY < 0 && s.modScrollOffset+modVisibleRows < len(s.modItems) {
		s.modScrollOffset++
	}

	listRect := image.Rect(modListX, modListY, modListX+modListW, modListY+modListH)
	if ui.Click(listRect) {
		pos := ui.Position()
		row := (pos.Y - (modListY + 12)) / modRowHeight
		idx := s.modScrollOffset + row
		if row >= 0 && row < modVisibleRows && idx >= 0 && idx < len(s.modItems) {
			s.selectModIndex(idx)
			s.modError = ""
		}
	}

	if s.modRefreshBtn != nil {
		s.modRefreshBtn.Update(opts, scale, W, H)
		if s.modRefreshBtn.IsClicked() {
			s.modRefreshBtn.State = elements.StateNormal
			s.modError = ""
			s.refreshModList()
			return
		}
	}

	if s.modApplyBtn != nil {
		s.modApplyBtn.Update(opts, scale, W, H)
		if s.modApplyBtn.IsClicked() {
			s.modApplyBtn.State = elements.StateNormal
			s.applySelectedMod()
			return
		}
	}

	if s.modBackBtn != nil {
		s.modBackBtn.Update(opts, scale, W, H)
		if s.modBackBtn.IsClicked() {
			s.modBackBtn.State = elements.StateNormal
			s.mode = startModeMenu
			s.modError = ""
		}
	}
}

func (s *StartScreen) applySelectedMod() {
	if s.modSelectedIdx < 0 || s.modSelectedIdx >= len(s.modItems) {
		return
	}
	selected := s.modItems[s.modSelectedIdx].mod
	if selected != nil && !selected.Valid() {
		s.modError = selected.Err.Error()
		return
	}
	if s.OnApplyMod != nil {
		if err := s.OnApplyMod(selected); err != nil {
			s.modError = err.Error()
			return
		}
	}
	s.modError = ""
	s.mode = startModeMenu
}

func (s *StartScreen) drawModsMode(screen *ebiten.Image, W, H int, scale float64) {
	opts := &ebiten.DrawImageOptions{}
	screen.DrawImage(s.background, opts)

	// Darken background so mod list and metadata text stay legible over any title art.
	vector.FillRect(screen, 0, 0, float32(W), float32(H), color.RGBA{12, 10, 8, 210}, false)

	titleFont := &text.GoTextFace{Source: fonts.MtgFont, Size: 38}
	titleText := "Select Mod"
	titleW, _ := text.Measure(titleText, titleFont, 0)
	titleOpts := &text.DrawOptions{}
	titleOpts.GeoM.Translate(float64(W)/2-titleW/2, 42)
	titleOpts.ColorScale.Scale(1, 1, 1, 1)
	text.Draw(screen, titleText, titleFont, titleOpts)

	panelBg := color.RGBA{24, 20, 16, 235}
	panelBorder := color.RGBA{140, 115, 70, 255}
	vector.FillRect(screen, modListX, modListY, modListW, modListH, panelBg, false)
	vector.StrokeRect(screen, modListX, modListY, modListW, modListH, 2, panelBorder, false)
	vector.FillRect(screen, modDetailX, modDetailY, modDetailW, modDetailH, panelBg, false)
	vector.StrokeRect(screen, modDetailX, modDetailY, modDetailW, modDetailH, 2, panelBorder, false)

	rowFont := &text.GoTextFace{Source: fonts.MtgFont, Size: 18}
	endIdx := min(s.modScrollOffset+modVisibleRows, len(s.modItems))
	for i := s.modScrollOffset; i < endIdx; i++ {
		rowY := float32(modListY + 12 + (i-s.modScrollOffset)*modRowHeight)
		if i == s.modSelectedIdx {
			vector.FillRect(screen, modListX+6, rowY, modListW-12, modRowHeight-4, color.RGBA{95, 72, 35, 220}, false)
		}
		item := s.modItems[i]
		rowOpts := &text.DrawOptions{}
		rowOpts.GeoM.Translate(float64(modListX+14), float64(rowY+8))
		if item.mod != nil && !item.mod.Valid() {
			rowOpts.ColorScale.Scale(1, 0.45, 0.45, 1)
		} else {
			rowOpts.ColorScale.Scale(1, 1, 1, 1)
		}
		text.Draw(screen, item.label, rowFont, rowOpts)
	}

	s.drawSelectedModDetails(screen)

	if s.modError != "" {
		errFont := &text.GoTextFace{Source: fonts.MtgFont, Size: 17}
		errLines := wrapText(s.modError, errFont, 900)
		ey := 566.0
		for _, line := range errLines {
			ew, eh := text.Measure(line, errFont, 0)
			eOpts := &text.DrawOptions{}
			eOpts.GeoM.Translate(float64(W)/2-ew/2, ey)
			eOpts.ColorScale.Scale(1, 0.4, 0.4, 1)
			text.Draw(screen, line, errFont, eOpts)
			ey += eh + 4
		}
	}

	if s.modsDirDisplay != "" {
		dirFont := &text.GoTextFace{Source: fonts.MtgFont, Size: 16}
		dirText := "Mods folder: " + s.modsDirDisplay
		dw, _ := text.Measure(dirText, dirFont, 0)
		dOpts := &text.DrawOptions{}
		dOpts.GeoM.Translate(float64(W)/2-dw/2, 616)
		dOpts.ColorScale.Scale(0.75, 0.75, 0.75, 1)
		text.Draw(screen, dirText, dirFont, dOpts)
	}

	if s.modRefreshBtn != nil {
		s.modRefreshBtn.Draw(screen, opts, scale)
	}
	if s.modApplyBtn != nil {
		s.modApplyBtn.Draw(screen, opts, scale)
	}
	if s.modBackBtn != nil {
		s.modBackBtn.Draw(screen, opts, scale)
	}
}

func (s *StartScreen) drawSelectedModDetails(screen *ebiten.Image) {
	if s.modSelectedIdx < 0 || s.modSelectedIdx >= len(s.modItems) {
		return
	}
	selected := s.modItems[s.modSelectedIdx].mod

	nameFont := &text.GoTextFace{Source: fonts.MtgFont, Size: 26}
	metaFont := &text.GoTextFace{Source: fonts.MtgFont, Size: 17}
	bodyFont := &text.GoTextFace{Source: fonts.MtgFont, Size: 18}

	x := float64(modDetailX + 20)
	y := float64(modDetailY + 20)
	maxW := float64(modDetailW - 40)

	drawLine := func(txt string, face text.Face, r, g, b float32) {
		_, h := text.Measure("Mg", face, 0)
		tOpts := &text.DrawOptions{}
		tOpts.GeoM.Translate(x, y)
		tOpts.ColorScale.Scale(r, g, b, 1)
		text.Draw(screen, txt, face, tOpts)
		y += h + 6
	}

	if selected == nil {
		drawLine("Vanilla (Base Game)", nameFont, 1, 1, 1)
		drawLine("Source: Embedded base assets", metaFont, 0.78, 0.78, 0.78)
		y += 8
		for _, line := range wrapText("Play the standard Shandalar 30 campaign with the default card pool, art, music, and enemies.", bodyFont, maxW) {
			drawLine(line, bodyFont, 0.92, 0.92, 0.92)
		}
		return
	}

	drawLine(selected.DisplayName(), nameFont, 1, 1, 1)
	if !selected.Valid() {
		drawLine("Status: Invalid mod", metaFont, 1, 0.45, 0.45)
		drawLine("Location: "+selected.Location, metaFont, 0.75, 0.75, 0.75)
		y += 8
		for _, line := range wrapText(selected.Err.Error(), bodyFont, maxW) {
			drawLine(line, bodyFont, 1, 0.5, 0.5)
		}
		return
	}

	m := selected.Manifest
	meta := fmt.Sprintf("v%s  •  %s", m.Version, selected.Source.String())
	if m.Author != "" {
		meta = fmt.Sprintf("v%s  •  by %s  •  %s", m.Version, m.Author, selected.Source.String())
	}
	drawLine(meta, metaFont, 0.8, 0.8, 0.8)

	if s.modPreviewImg != nil {
		y += 4
		pOpts := &ebiten.DrawImageOptions{}
		pOpts.GeoM.Translate(x, y)
		screen.DrawImage(s.modPreviewImg, pOpts)
		y += float64(s.modPreviewImg.Bounds().Dy()) + 12
	}

	if m.Description != "" {
		y += 6
		for _, line := range wrapText(m.Description, bodyFont, maxW) {
			drawLine(line, bodyFont, 0.94, 0.94, 0.94)
		}
	}

	if m.MinGameVersion != "" {
		y += 8
		drawLine("Requires game version: "+m.MinGameVersion, metaFont, 0.95, 0.85, 0.5)
	}
}
