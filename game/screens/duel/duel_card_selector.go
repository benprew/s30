package duel

import (
	"fmt"
	"image"
	"image/color"
	"uuid"

	gameaudio "github.com/benprew/s30/game/audio"
	"github.com/benprew/s30/game/domain"
	"github.com/benprew/s30/game/ui"
	"github.com/benprew/s30/game/ui/elements"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

const (
	selectorMargin        = 16
	selectorTitleHeight   = 30
	selectorFooterHeight  = 52
	selectorGridTop       = 76
	selectorTileGap       = 6
	selectorShortcutCount = 9
)

type gridPages struct {
	centerX     int
	columns     int
	visibleRows int
	scrollRow   int
	maxScroll   int
	first       int
	end         int
}

func (p gridPages) withScroll(count, row int) gridPages {
	rows := (count + p.columns - 1) / p.columns
	p.visibleRows = min(p.visibleRows, rows)
	p.maxScroll = rows - p.visibleRows
	p.scrollRow = min(max(row, 0), p.maxScroll)
	p.first = p.scrollRow * p.columns
	p.end = min(p.first+p.visibleRows*p.columns, count)
	return p
}

func (p gridPages) scrollDelta(H int, in selectorInput) int {
	if p.maxScroll == 0 {
		return 0
	}
	previous, next := duelPageButtonBounds(p.centerX, H)
	switch {
	case in.pageDelta < 0 || (p.scrollRow > 0 && in.clicked(previous)):
		return -p.visibleRows
	case in.pageDelta > 0 || (p.scrollRow < p.maxScroll && in.clicked(next)):
		return p.visibleRows
	default:
		return in.rowDelta
	}
}

func (p gridPages) drawPages(screen *ebiten.Image, H, count int) {
	if p.maxScroll == 0 {
		return
	}
	previous, next := duelPageButtonBounds(p.centerX, H)
	if p.scrollRow > 0 {
		drawSelectorButton(screen, "Previous", previous)
	}
	if p.scrollRow < p.maxScroll {
		drawSelectorButton(screen, "Next", next)
	}
	label := fmt.Sprintf("%d–%d of %d", p.first+1, p.end, count)
	drawDuelLabel(screen, label, image.Rect(previous.Max.X, previous.Min.Y, next.Min.X, next.Max.Y))
}

func duelPageButtonBounds(centerX, H int) (image.Rectangle, image.Rectangle) {
	return image.Rect(centerX-200, H-52, centerX-90, H-16), image.Rect(centerX+90, H-52, centerX+200, H-16)
}

type selectorCardCopy struct {
	id          uuid.UUID
	optionIndex int
	detail      string
	note        string
	selected    bool
}

type selectorCard struct {
	selectorCardCopy
	card        *domain.Card
	label       string
	count       int
	otherCopies []selectorCardCopy
}

func (c selectorCard) copyCount() int {
	return 1 + len(c.otherCopies)
}

func (c selectorCard) badgeCount() int {
	return max(c.count, c.copyCount())
}

func (c selectorCard) copyAt(index int) selectorCardCopy {
	if index == 0 {
		return c.selectorCardCopy
	}
	return c.otherCopies[index-1]
}

func (c selectorCard) copyIndex(id uuid.UUID) int {
	if id == uuid.Nil() {
		return -1
	}
	if c.id == id {
		return 0
	}
	for i, instance := range c.otherCopies {
		if instance.id == id {
			return i + 1
		}
	}
	return -1
}

func (c selectorCard) hasSelection() bool {
	if c.selected {
		return true
	}
	for _, instance := range c.otherCopies {
		if instance.selected {
			return true
		}
	}
	return false
}

func groupSelectorCards(cards []selectorCard) []selectorCard {
	if len(cards) < 2 {
		return cards
	}
	groups := cards[:0]
	indices := make(map[string]int, len(cards))
	for _, card := range cards {
		if i, found := indices[card.label]; found {
			groups[i].otherCopies = append(groups[i].otherCopies, card.selectorCardCopy)
			continue
		}
		indices[card.label] = len(groups)
		groups = append(groups, card)
	}
	return groups
}

type cardSelector struct {
	scrollRow     int
	previewID     uuid.UUID
	previewPinned bool
}

type cardSelectorView struct {
	title        string
	cards        []selectorCard
	selectable   bool
	doneLabel    string
	closeOutside bool
	shortcuts    bool
}

type selectorResult struct {
	selected bool
	card     selectorCard
	copy     selectorCardCopy
	done     bool
	closed   bool
}

type selectorLayout struct {
	gridPages
	titleY        int
	previewBounds image.Rectangle
	gridBounds    image.Rectangle
	gridOrigin    image.Point
}

func (s cardSelector) layout(W, H, count int) selectorLayout {
	previewWidth := domain.CardFullWidth + 2*selectorMargin
	bottom := H - selectorFooterHeight - selectorMargin
	preview := image.Rect(selectorMargin, selectorGridTop, selectorMargin+previewWidth, bottom)
	grid := image.Rect(preview.Max.X+selectorMargin, selectorGridTop, W-selectorMargin, bottom)
	maxCols := max(1, (grid.Dx()+selectorTileGap)/(domain.CardArtMiniWidth+selectorTileGap))
	columns := min(maxCols, max(1, count))
	gridWidth := columns*domain.CardArtMiniWidth + (columns-1)*selectorTileGap
	pages := gridPages{
		centerX:     grid.Min.X + grid.Dx()/2,
		columns:     columns,
		visibleRows: max(1, (grid.Dy()+selectorTileGap)/(domain.CardArtMiniHeight+selectorTileGap)),
	}.withScroll(count, s.scrollRow)
	return selectorLayout{
		gridPages:     pages,
		titleY:        selectorMargin,
		previewBounds: preview,
		gridBounds:    grid,
		gridOrigin:    image.Pt(grid.Min.X+(grid.Dx()-gridWidth)/2, grid.Min.Y),
	}
}

func (l selectorLayout) cardBounds(index int) image.Rectangle {
	slot := index - l.first
	x := l.gridOrigin.X + slot%l.columns*(domain.CardArtMiniWidth+selectorTileGap)
	y := l.gridOrigin.Y + slot/l.columns*(domain.CardArtMiniHeight+selectorTileGap)
	return image.Rect(x, y, x+domain.CardArtMiniWidth, y+domain.CardArtMiniHeight)
}

func (l selectorLayout) selectBounds() image.Rectangle {
	bounds := l.previewBounds.Inset(selectorMargin)
	bounds.Min.Y = bounds.Max.Y - 56
	return bounds
}

func (l selectorLayout) copyBounds(selectable bool) (image.Rectangle, image.Rectangle) {
	const height, width, gap = 48, 80, 8
	bounds := l.previewBounds.Inset(selectorMargin)
	if selectable {
		bounds.Max.Y = l.selectBounds().Min.Y - gap
	}
	y := bounds.Max.Y - height
	return image.Rect(bounds.Min.X, y, bounds.Min.X+width, bounds.Max.Y),
		image.Rect(bounds.Max.X-width, y, bounds.Max.X, bounds.Max.Y)
}

func (l selectorLayout) doneBounds(H int) image.Rectangle {
	centerX := (l.previewBounds.Min.X + l.previewBounds.Max.X) / 2
	return image.Rect(centerX-55, H-52, centerX+55, H-16)
}

func (l selectorLayout) cardIndexAt(pointer image.Point) int {
	for i := l.first; i < l.end; i++ {
		if pointer.In(l.cardBounds(i)) {
			return i
		}
	}
	return -1
}

type selectorInput struct {
	position  image.Point
	click     func(image.Rectangle) bool
	touch     bool
	rowDelta  int
	pageDelta int
	shortcut  int
}

func readSelectorInput() selectorInput {
	in := selectorInput{position: ui.Position(), click: ui.Click, touch: ui.TouchInput()}
	for i := range selectorShortcutCount {
		if inpututil.IsKeyJustPressed(ebiten.Key1 + ebiten.Key(i)) {
			in.shortcut = i + 1
			break
		}
	}
	if ui.Pressed() {
		return in
	}
	_, wheelY := ebiten.Wheel()
	switch {
	case inpututil.IsKeyJustPressed(ebiten.KeyPageUp):
		in.pageDelta = -1
	case inpututil.IsKeyJustPressed(ebiten.KeyPageDown):
		in.pageDelta = 1
	case wheelY > 0 || inpututil.IsKeyJustPressed(ebiten.KeyArrowUp):
		in.rowDelta = -1
	case wheelY < 0 || inpututil.IsKeyJustPressed(ebiten.KeyArrowDown):
		in.rowDelta = 1
	}
	return in
}

func (in selectorInput) clicked(bounds image.Rectangle) bool {
	return in.click != nil && in.click(bounds)
}

func (s *cardSelector) hover(layout selectorLayout, cards []selectorCard, pointer image.Point) int {
	i := layout.cardIndexAt(pointer)
	if i >= 0 && cards[i].copyIndex(s.previewID) < 0 {
		s.previewID = cards[i].id
	}
	return i
}

func (s cardSelector) previewIndex(layout selectorLayout, cards []selectorCard) (int, int) {
	fallback := -1
	for i := layout.first; i < layout.end; i++ {
		if index := cards[i].copyIndex(s.previewID); index >= 0 {
			return i, index
		}
		if fallback < 0 {
			fallback = i
		}
	}
	return fallback, 0
}

func (s cardSelector) canConfirm(instance selectorCardCopy) bool {
	return s.previewPinned && s.previewID == instance.id
}

func (s *cardSelector) changeCopy(layout selectorLayout, card selectorCard, index int, in selectorInput, selectable bool) bool {
	if card.copyCount() == 1 {
		return false
	}
	previous, next := layout.copyBounds(selectable)
	switch {
	case index > 0 && in.clicked(previous):
		index--
	case index+1 < card.copyCount() && in.clicked(next):
		index++
	default:
		return false
	}
	s.previewID = card.copyAt(index).id
	s.previewPinned = true
	return true
}

func (s *cardSelector) update(W, H int, view cardSelectorView, in selectorInput) selectorResult {
	layout := s.layout(W, H, len(view.cards))
	if delta := layout.scrollDelta(H, in); delta != 0 {
		s.scrollRow = min(max(layout.scrollRow+delta, 0), layout.maxScroll)
		s.previewPinned = false
		layout.gridPages = layout.withScroll(len(view.cards), s.scrollRow)
		s.hover(layout, view.cards, in.position)
		return selectorResult{}
	}
	if view.shortcuts && view.selectable && in.shortcut > 0 {
		idx := in.shortcut - 1
		if idx >= layout.first && idx < layout.end {
			card := view.cards[idx]
			return selectorResult{selected: true, card: card, copy: card.selectorCardCopy}
		}
	}
	if tile, index := s.previewIndex(layout, view.cards); tile >= 0 {
		card := view.cards[tile]
		if s.changeCopy(layout, card, index, in, view.selectable) {
			return selectorResult{}
		}
		instance := card.copyAt(index)
		if view.selectable && s.canConfirm(instance) && in.clicked(layout.selectBounds()) {
			return selectorResult{selected: true, card: card, copy: instance}
		}
	}
	if view.doneLabel != "" && in.clicked(layout.doneBounds(H)) {
		return selectorResult{done: true}
	}
	if i := layout.cardIndexAt(in.position); i >= 0 {
		card := view.cards[i]
		clicked := in.clicked(layout.cardBounds(i))
		needsConfirmation := in.touch || card.copyCount() > 1
		if clicked || (!in.touch && !s.previewPinned) {
			if card.copyIndex(s.previewID) < 0 {
				s.previewID = card.id
			}
			if clicked {
				s.previewPinned = needsConfirmation && (view.selectable || card.copyCount() > 1)
			}
		}
		if view.selectable && clicked && !needsConfirmation {
			return selectorResult{selected: true, card: card, copy: card.selectorCardCopy}
		}
		return selectorResult{}
	}
	if in.clicked(image.Rect(0, 0, W, H)) {
		if in.position.In(layout.gridBounds) {
			s.previewPinned = false
			return selectorResult{}
		}
		inFooter := layout.maxScroll > 0 && in.position.Y >= H-selectorFooterHeight
		if view.closeOutside && !in.position.In(layout.previewBounds) && !inFooter {
			return selectorResult{closed: true}
		}
	}
	return selectorResult{}
}

func (s *DuelScreen) selectorCard(name string, id uuid.UUID) selectorCard {
	card := s.getDomainCard(name)
	if card == nil {
		card = domain.FindCardByName(name)
	}
	return selectorCard{selectorCardCopy: selectorCardCopy{id: id}, card: card, label: name}
}

func (s *DuelScreen) playSelectorClick() {
	if audio := gameaudio.Get(); audio != nil {
		audio.PlaySFX(gameaudio.SFXClick2)
	}
}

func (s *DuelScreen) selectZoneTarget(id uuid.UUID) {
	s.selectTarget(id)
	minTargets, maxTargets := s.targetBounds()
	if minTargets == 1 && maxTargets == 1 && s.submitTargetingAction() {
		s.exitTargetingMode()
	}
}

func (s *DuelScreen) canConfirmZoneTargets(targeting bool) bool {
	minTargets, maxTargets := s.targetBounds()
	return targeting && (minTargets != 1 || maxTargets != 1) && s.targetSelectionComplete()
}

func (s *DuelScreen) drawCardSelector(screen *ebiten.Image, W, H int, view cardSelectorView, state cardSelector) {
	layout := state.layout(W, H, len(view.cards))
	vector.FillRect(screen, 0, 0, float32(W), float32(H), color.RGBA{0, 0, 0, 225}, false)
	drawSelectorTitle(screen, W, layout.titleY, view.title)
	preview, copyIndex := state.previewIndex(layout, view.cards)
	for i := layout.first; i < layout.end; i++ {
		card := view.cards[i]
		border := color.RGBA{96, 96, 104, 255}
		switch {
		case card.hasSelection():
			border = color.RGBA{0, 255, 0, 255}
		case i == preview:
			border = color.RGBA{255, 255, 0, 255}
		}
		art := s.cardArtImg(card.card, card.id.String(), domain.CardViewArtMini)
		bounds := layout.cardBounds(i)
		drawDuelCardTile(screen, art, bounds, card.label, border)
		if count := card.badgeCount(); count > 1 {
			drawSelectorCount(screen, bounds, count)
		}
	}
	if preview >= 0 {
		card := view.cards[preview]
		confirm := view.selectable && state.canConfirm(card.copyAt(copyIndex))
		s.drawCardMagnification(screen, layout, card, copyIndex, view.selectable, confirm)
	}
	layout.drawPages(screen, H, len(view.cards))
	if view.doneLabel != "" {
		drawSelectorButton(screen, view.doneLabel, layout.doneBounds(H))
	}
}

func drawDuelCardTile(screen, art *ebiten.Image, r image.Rectangle, label string, border color.RGBA) {
	x, y, w, h := float32(r.Min.X), float32(r.Min.Y), float32(r.Dx()), float32(r.Dy())
	vector.FillRect(screen, x, y, w, h, color.RGBA{40, 40, 40, 255}, false)
	if art != nil {
		opts := &ebiten.DrawImageOptions{}
		opts.GeoM.Translate(float64(r.Min.X+(r.Dx()-art.Bounds().Dx())/2), float64(r.Min.Y))
		screen.DrawImage(art, opts)
	} else {
		drawDuelLabel(screen, label, r.Inset(4))
	}
	vector.StrokeRect(screen, x, y, w, h, 2, border, false)
}

func drawSelectorCount(screen *ebiten.Image, tile image.Rectangle, count int) {
	bounds := image.Rect(tile.Max.X-38, tile.Max.Y-24, tile.Max.X-3, tile.Max.Y-3)
	vector.FillRect(screen, float32(bounds.Min.X), float32(bounds.Min.Y),
		float32(bounds.Dx()), float32(bounds.Dy()), color.RGBA{24, 24, 28, 235}, false)
	drawDuelLabel(screen, fmt.Sprintf("(%d)", count), bounds)
}

func (s *DuelScreen) drawCardMagnification(screen *ebiten.Image, layout selectorLayout,
	card selectorCard, copyIndex int, selectable, confirm bool,
) {
	bounds := layout.previewBounds
	instance := card.copyAt(copyIndex)
	x, y := float32(bounds.Min.X), float32(bounds.Min.Y)
	w, h := float32(bounds.Dx()), float32(bounds.Dy())
	vector.FillRect(screen, x, y, w, h, color.RGBA{32, 32, 36, 255}, false)
	vector.StrokeRect(screen, x, y, w, h, 1, color.RGBA{96, 96, 104, 255}, false)
	content := bounds.Inset(selectorMargin)
	if confirm {
		button := layout.selectBounds()
		content.Max.Y = button.Min.Y - selectorMargin
		label := "Select"
		if instance.selected {
			label = "Deselect"
		}
		drawSelectorButton(screen, label, button)
	}
	if count := card.copyCount(); count > 1 {
		previous, next := layout.copyBounds(selectable)
		content.Max.Y = previous.Min.Y - selectorMargin
		if copyIndex > 0 {
			drawSelectorButton(screen, "Previous", previous)
		}
		if copyIndex+1 < count {
			drawSelectorButton(screen, "Next", next)
		}
		drawDuelLabel(screen, fmt.Sprintf("%d of %d", copyIndex+1, count),
			image.Rect(previous.Max.X, previous.Min.Y, next.Min.X, next.Max.Y))
	}
	const detailHeight = 30
	for _, label := range []string{instance.note, instance.detail} {
		if label != "" {
			content.Max.Y -= detailHeight
			drawDuelLabel(screen, label, image.Rect(content.Min.X, content.Max.Y, content.Max.X, content.Max.Y+detailHeight))
		}
	}
	img := s.cardArtImg(card.card, instance.id.String(), domain.CardViewFull)
	if img == nil {
		drawDuelLabel(screen, card.label, content)
		return
	}
	size := img.Bounds().Size()
	scale := min(1, float64(content.Dx())/float64(size.X), float64(content.Dy())/float64(size.Y))
	opts := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
	opts.GeoM.Scale(scale, scale)
	opts.GeoM.Translate(
		float64(content.Min.X)+(float64(content.Dx())-float64(size.X)*scale)/2,
		float64(content.Min.Y)+(float64(content.Dy())-float64(size.Y)*scale)/2,
	)
	screen.DrawImage(img, opts)
}

func drawSelectorTitle(screen *ebiten.Image, W, y int, label string) {
	title := elements.NewText(24, label, 0, y)
	title.HAlign, title.BoundsW = elements.AlignCenter, float64(W)
	title.BoundsH = selectorTitleHeight
	title.Draw(screen, nil, 1)
}

func drawSelectorButton(screen *ebiten.Image, label string, bounds image.Rectangle) {
	shade := uint8(40)
	if ui.Position().In(bounds) {
		shade = 65
	}
	vector.FillRect(screen, float32(bounds.Min.X), float32(bounds.Min.Y),
		float32(bounds.Dx()), float32(bounds.Dy()), color.RGBA{shade, shade, shade, 255}, false)
	drawDuelLabel(screen, label, bounds)
}

func drawDuelLabel(screen *ebiten.Image, label string, bounds image.Rectangle) {
	if bounds.Dx() <= 0 || bounds.Dy() <= 0 {
		return
	}
	txt := elements.NewText(16, label, bounds.Min.X, bounds.Min.Y)
	if width, _ := txt.Measure(); width > float64(bounds.Dx()) {
		txt = elements.NewText(16*float64(bounds.Dx())/width, label, bounds.Min.X, bounds.Min.Y)
	}
	txt.HAlign, txt.VAlign = elements.AlignCenter, elements.AlignMiddle
	txt.BoundsW, txt.BoundsH = float64(bounds.Dx()), float64(bounds.Dy())
	txt.Draw(screen, nil, 1)
}
