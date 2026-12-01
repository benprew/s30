package duel

import (
	"fmt"
	"image"
	"image/color"
	"uuid"

	"github.com/benprew/mage-go/pkg/mage/interactive"
	"github.com/benprew/s30/assets"
	"github.com/benprew/s30/game/domain"
	"github.com/benprew/s30/game/ui/elements"
	"github.com/benprew/s30/game/ui/fonts"
	"github.com/benprew/s30/game/ui/imageutil"
	"github.com/benprew/s30/logging"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

const (
	choiceButtonWidth = 232
	choiceColumnGap   = 12
	choiceRowHeight   = 40
	choiceHeaderGap   = 10
)

type choiceDialog struct {
	initialized bool
	indices     []int
	cards       []selectorCard
	doneLabel   string
	doneIndex   int
	buttons     []*elements.Button
	sourceImage *ebiten.Image
	selector    cardSelector
}

type textChoiceLayout struct {
	gridPages
	titleY     int
	showSource bool
	gridOrigin image.Point
}

func (s *DuelScreen) textChoiceLayout(W, H int) textChoiceLayout {
	count := len(s.choice.indices)
	columns := 1
	if count > 6 {
		columns = min(4, max(1, (W-2*selectorMargin+choiceColumnGap)/(choiceButtonWidth+choiceColumnGap)))
	}
	rows := (count + columns - 1) / columns
	headerHeight := selectorTitleHeight + choiceHeaderGap
	availableHeight := H - 2*selectorMargin
	showSource := false
	if img := s.choice.sourceImage; img != nil {
		card := img.Bounds()
		if card.Dx() <= W-2*selectorMargin && card.Dy()+headerHeight+choiceRowHeight+selectorFooterHeight <= availableHeight {
			headerHeight += card.Dy()
			showSource = true
		}
	}
	footerHeight := 0
	if headerHeight+rows*choiceRowHeight > availableHeight {
		footerHeight = selectorFooterHeight
	}
	visibleRows := min(rows, max(1, (availableHeight-headerHeight-footerHeight)/choiceRowHeight))
	titleY := (H - headerHeight - footerHeight - visibleRows*choiceRowHeight) / 2
	gridWidth := columns*choiceButtonWidth + (columns-1)*choiceColumnGap
	pages := gridPages{
		centerX:     W / 2,
		columns:     columns,
		visibleRows: visibleRows,
	}.withScroll(count, s.choice.selector.scrollRow)
	return textChoiceLayout{
		gridPages:  pages,
		titleY:     titleY,
		showSource: showSource,
		gridOrigin: image.Pt((W-gridWidth)/2, titleY+headerHeight),
	}
}

func (l textChoiceLayout) buttonPosition(index int) image.Point {
	slot := index - l.first
	return l.gridOrigin.Add(image.Pt(
		slot%l.columns*(choiceButtonWidth+choiceColumnGap),
		slot/l.columns*choiceRowHeight,
	))
}

func (s *DuelScreen) choiceTitle() string {
	if s.choiceRequest != nil && s.choiceRequest.Reason != "" {
		return s.choiceRequest.Reason
	}
	return "Choose"
}

func (s *DuelScreen) choiceSelectorView() cardSelectorView {
	return cardSelectorView{
		title:      s.choiceTitle(),
		cards:      s.choice.cards,
		selectable: true,
		doneLabel:  s.choice.doneLabel,
		shortcuts:  true,
	}
}

func (s *DuelScreen) initChoiceUI() {
	req := s.choiceRequest
	s.choice.initialized = true
	var libraryNames map[uuid.UUID]string
	if req.Type == interactive.ChoiceCardFromLibrary && s.human != nil {
		// Some effects use this request type to select a card from a hand.
		library := s.human.Library()
		libraryNames = make(map[uuid.UUID]string, len(library))
		for _, card := range library {
			libraryNames[card.ID()] = card.Name()
		}
	}

	type textOption struct {
		index int
		label string
	}
	libraryTiles := make(map[string]int)
	cards := make([]selectorCard, 0, len(req.Options))
	var textOptions []textOption
	hasCards := false
	for i, opt := range req.Options {
		name, inLibrary := libraryNames[opt.ID]
		if inLibrary {
			if tile, exists := libraryTiles[name]; exists {
				cards[tile].count++
				continue
			}
		} else if opt.ID != uuid.Nil() && s.game != nil {
			if card := s.game.FindCardAnywhere(opt.ID); card != nil {
				name = card.Name()
			}
		}
		if name != "" {
			card := s.selectorCard(name, opt.ID)
			card.optionIndex = i
			if inLibrary {
				card.count = 1
				libraryTiles[name] = len(cards)
			}
			cards = append(cards, card)
			hasCards = true
			continue
		}
		textOptions = append(textOptions, textOption{index: i, label: opt.Label})
	}
	if hasCards {
		if len(textOptions) == 1 {
			s.choice.doneLabel = textOptions[0].label
			s.choice.doneIndex = textOptions[0].index
		} else {
			for _, opt := range textOptions {
				cards = append(cards, selectorCard{
					selectorCardCopy: selectorCardCopy{optionIndex: opt.index},
					label:            opt.label,
				})
			}
		}
		s.choice.cards = cards
		return
	}

	labels := make([]string, len(textOptions))
	s.choice.indices = make([]int, len(textOptions))
	for i, opt := range textOptions {
		label := opt.label
		if shortcut := i + 1; shortcut <= selectorShortcutCount {
			label = fmt.Sprintf("%d. %s", shortcut, label)
		}
		labels[i] = label
		s.choice.indices[i] = opt.index
	}
	s.initChoiceButtons(labels)
	s.choice.sourceImage = s.getCardArtImg(req.Reason, req.Reason, domain.CardViewFull)
}

func (s *DuelScreen) initChoiceButtons(labels []string) {
	sprites, err := imageutil.LoadAssetSpriteSheet(3, 1, assets.PathTradbut1)
	if err != nil {
		logging.Printf(logging.Duel, "Error loading choice button sprites: %v\n", err)
		s.choice.initialized = false
		return
	}
	var images [3]*ebiten.Image
	for i, img := range sprites[0] {
		images[i] = imageutil.ScaleImageInd(img, float64(choiceButtonWidth)/float64(img.Bounds().Dx()), 1)
	}
	fontFace := &text.GoTextFace{Source: fonts.MtgFont, Size: 16}
	s.choice.buttons = make([]*elements.Button, len(labels))
	for i, label := range labels {
		font := fontFace
		const textWidth = choiceButtonWidth - 16
		if width, _ := text.Measure(label, font, 0); width > textWidth {
			font = &text.GoTextFace{Source: fonts.MtgFont, Size: fontFace.Size * textWidth / width}
		}
		btn := elements.NewButton(images[0], images[1], images[2], 0, 0, 1)
		btn.ButtonText = elements.ButtonText{
			Text:      label,
			Font:      font,
			TextColor: color.White,
			HAlign:    elements.AlignCenter,
			VAlign:    elements.AlignMiddle,
		}
		s.choice.buttons[i] = btn
	}
}

func (s *DuelScreen) clearChoice() {
	s.choiceRequest = nil
	s.choice = choiceDialog{}
}

func (s *DuelScreen) updateChoiceUI(W, H int, in selectorInput) {
	if !s.choice.initialized {
		s.initChoiceUI()
	}
	if s.choice.cards != nil {
		res := s.choice.selector.update(W, H, s.choiceSelectorView(), in)
		switch {
		case res.selected:
			s.playSelectorClick()
			s.respondToChoice(res.copy.optionIndex)
		case res.done:
			s.playSelectorClick()
			s.respondToChoice(s.choice.doneIndex)
		}
		return
	}

	layout := s.textChoiceLayout(W, H)
	if delta := layout.scrollDelta(H, in); delta != 0 {
		s.choice.selector.scrollRow = min(max(layout.scrollRow+delta, 0), layout.maxScroll)
		return
	}
	if in.shortcut > 0 {
		idx := in.shortcut - 1
		if idx >= layout.first && idx < layout.end {
			s.respondToChoice(s.choice.indices[idx])
			return
		}
	}
	opts := &ebiten.DrawImageOptions{}
	for i := layout.first; i < layout.end; i++ {
		btn := s.choice.buttons[i]
		pos := layout.buttonPosition(i)
		btn.MoveTo(pos.X, pos.Y)
		btn.Update(opts, 1, W, H)
		if btn.IsClicked() {
			s.respondToChoice(s.choice.indices[i])
			return
		}
	}
}

func (s *DuelScreen) drawChoiceUI(screen *ebiten.Image, W, H int) {
	if s.choiceRequest == nil || !s.choice.initialized {
		return
	}
	if s.choice.cards != nil {
		s.drawCardSelector(screen, W, H, s.choiceSelectorView(), s.choice.selector)
		return
	}

	layout := s.textChoiceLayout(W, H)
	vector.FillRect(screen, 0, 0, float32(W), float32(H), color.RGBA{0, 0, 0, 160}, false)
	drawSelectorTitle(screen, W, layout.titleY, s.choiceTitle())
	if layout.showSource {
		cardW := s.choice.sourceImage.Bounds().Dx()
		opts := &ebiten.DrawImageOptions{}
		opts.GeoM.Translate(float64(W-cardW)/2, float64(layout.titleY+selectorTitleHeight))
		screen.DrawImage(s.choice.sourceImage, opts)
	}
	opts := &ebiten.DrawImageOptions{}
	for i := layout.first; i < layout.end; i++ {
		btn := s.choice.buttons[i]
		pos := layout.buttonPosition(i)
		btn.MoveTo(pos.X, pos.Y)
		btn.Draw(screen, opts, 1)
	}
	layout.drawPages(screen, H, len(s.choice.indices))
}
