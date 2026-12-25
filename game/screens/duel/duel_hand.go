package duel

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"uuid"

	"github.com/benprew/mage-go/pkg/mage/interactive"
	"github.com/benprew/s30/game/domain"
	"github.com/benprew/s30/game/ui"
	"github.com/benprew/s30/game/ui/elements"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

const (
	handCardGap           = 8
	handRestScale         = 0.75
	handPeakScale         = 1.12
	handRestPeek          = 82
	handActiveBottomPad   = 6
	handDockRadiusCards   = 2.2
	handDockGapBoost      = 3.0
	handDockLerpSpeed     = 0.28
	handApproachMargin    = 36
	handCardSelectLift    = 18
	handDragPlayThreshold = 20
	handPlayBadgeW        = 114
	handPlayBadgeH        = 26
)

type handCardSlot struct {
	rect    image.Rectangle
	scale   float64
	weight  float64
	centerX float64
}

func (s *DuelScreen) isCardPlayable(id uuid.UUID) bool {
	return len(s.cardActions[id]) > 0
}

func dockBellWeight(dist float64) float64 {
	absDist := math.Abs(dist)
	if absDist >= handDockRadiusCards {
		return 0
	}
	return 0.5 * (1 + math.Cos(math.Pi*absDist/handDockRadiusCards))
}

func handBaseCenters(tray image.Rectangle, count int) (leftCenter, step float64) {
	restW := float64(domain.CardArtWidth) * handRestScale
	if count <= 1 {
		return float64(tray.Min.X) + float64(tray.Dx())/2, 0
	}
	maxStep := restW + handCardGap
	avail := max(0, float64(tray.Dx())-restW)
	step = min(maxStep, avail/float64(count-1))
	span := restW + float64(count-1)*step
	leftEdge := float64(tray.Min.X) + max(0, (float64(tray.Dx())-span)/2)
	return leftEdge + restW/2, step
}

func handFocusSlotForX(tray image.Rectangle, count, x int) float64 {
	if count <= 1 {
		return 0
	}
	leftCenter, step := handBaseCenters(tray, count)
	if step <= 0 {
		return 0
	}
	slot := (float64(x) - leftCenter) / step
	return min(max(slot, 0), float64(count-1))
}

func computeHandDockSlots(tray image.Rectangle, count int, activity, focusSlot float64, selectedIdx int) []handCardSlot {
	if count <= 0 || tray.Empty() {
		return nil
	}
	activity = min(max(activity, 0), 1)
	focusSlot = min(max(focusSlot, 0), float64(count-1))

	slots := make([]handCardSlot, count)
	cardW := float64(domain.CardArtWidth)
	cardH := float64(domain.CardArtHeight)
	widths := make([]float64, count)
	heights := make([]float64, count)

	for i := range count {
		w := dockBellWeight(float64(i) - focusSlot)
		scale := handRestScale + activity*(handPeakScale-handRestScale)*w
		slots[i].scale = scale
		slots[i].weight = w
		widths[i] = cardW * scale
		heights[i] = cardH * scale
	}

	centers := make([]float64, count)
	if count == 1 {
		centers[0] = float64(tray.Min.X) + float64(tray.Dx())/2
	} else {
		gapCount := count - 1
		gapWeights := make([]float64, gapCount)
		maxGaps := make([]float64, gapCount)
		totalWeight := 0.0
		totalMaxGap := 0.0
		for i := range gapCount {
			mid := float64(i) + 0.5
			gw := 1.0 + activity*handDockGapBoost*dockBellWeight(mid-focusSlot)
			gapWeights[i] = gw
			totalWeight += gw
			mg := (widths[i]+widths[i+1])/2 + handCardGap
			maxGaps[i] = mg
			totalMaxGap += mg
		}

		availSpan := max(0, float64(tray.Dx())-widths[0]/2-widths[count-1]/2)
		gaps := make([]float64, gapCount)
		if totalMaxGap <= availSpan {
			copy(gaps, maxGaps)
		} else {
			remaining := availSpan
			remainingWeight := totalWeight
			capped := make([]bool, gapCount)
			for range gapCount {
				changed := false
				for i := range gapCount {
					if capped[i] {
						continue
					}
					g := remaining * gapWeights[i] / remainingWeight
					if g > maxGaps[i] {
						gaps[i] = maxGaps[i]
						capped[i] = true
						remaining -= maxGaps[i]
						remainingWeight -= gapWeights[i]
						changed = true
					}
				}
				if !changed {
					break
				}
			}
			for i := range gapCount {
				if !capped[i] {
					if remainingWeight > 0 {
						gaps[i] = remaining * gapWeights[i] / remainingWeight
					}
				}
			}
		}

		totalSpan := 0.0
		for _, g := range gaps {
			totalSpan += g
		}

		// Anchor the focused position near its base X so sweeping feels steady.
		leftBase, baseStep := handBaseCenters(tray, count)
		desiredFocusX := leftBase + focusSlot*baseStep
		focusFloor := int(math.Floor(focusSlot))
		focusFrac := focusSlot - float64(focusFloor)
		relFocus := 0.0
		for i := range focusFloor {
			relFocus += gaps[i]
		}
		if focusFloor < gapCount {
			relFocus += gaps[focusFloor] * focusFrac
		}

		minFirst := float64(tray.Min.X) + widths[0]/2
		maxFirst := float64(tray.Max.X) - widths[count-1]/2 - totalSpan
		firstCenter := desiredFocusX - relFocus
		if maxFirst < minFirst {
			firstCenter = (minFirst + maxFirst) / 2
		} else {
			firstCenter = min(max(firstCenter, minFirst), maxFirst)
		}

		centers[0] = firstCenter
		for i := range gapCount {
			centers[i+1] = centers[i] + gaps[i]
		}
	}

	restTopY := float64(duelScreenH - handRestPeek)
	for i := range count {
		w := widths[i]
		h := heights[i]
		fullVisibleY := float64(duelScreenH) - h - handActiveBottomPad
		topY := restTopY + (fullVisibleY-restTopY)*activity*slots[i].weight
		if i == selectedIdx {
			topY = min(topY, fullVisibleY) - handCardSelectLift
		}
		left := int(math.Round(centers[i] - w/2))
		top := int(math.Round(topY))
		slots[i].centerX = centers[i]
		slots[i].rect = image.Rect(left, top, left+int(math.Round(w)), top+int(math.Round(h)))
	}

	return slots
}

func (s *DuelScreen) selfHandSlots(hand []interactive.CardState) []handCardSlot {
	if len(hand) == 0 {
		return nil
	}
	selIdx := handIndexByID(hand, s.selectedHandCardID)
	activity := s.handDockActivity
	focus := s.handDockFocus
	if selIdx >= 0 && activity == 0 {
		activity = 1
		focus = float64(selIdx)
	}
	return computeHandDockSlots(s.currentLayout().handRect, len(hand), activity, focus, selIdx)
}

func (s *DuelScreen) selfHandCardRect(index, count int) image.Rectangle {
	if count <= 0 || index < 0 || index >= count {
		return image.Rectangle{}
	}
	slots := computeHandDockSlots(s.currentLayout().handRect, count, s.handDockActivity, s.handDockFocus, -1)
	return slots[index].rect
}

func (s *DuelScreen) selfHandPlayBadgeRect(cardRect image.Rectangle) image.Rectangle {
	centerX := cardRect.Min.X + cardRect.Dx()/2
	return image.Rect(
		centerX-handPlayBadgeW/2,
		cardRect.Min.Y-handPlayBadgeH-4,
		centerX+handPlayBadgeW/2,
		cardRect.Min.Y-4,
	)
}

func handIndexByID(hand []interactive.CardState, id uuid.UUID) int {
	if id == uuid.Nil() {
		return -1
	}
	for i, card := range hand {
		if card.ID == id {
			return i
		}
	}
	return -1
}

func (s *DuelScreen) clearHandInteraction() {
	s.selectedHandCardID = uuid.Nil()
	s.hoveredHandCardID = uuid.Nil()
	s.scrubbingHand = false
	s.draggingHandCardID = uuid.Nil()
	s.draggingHandName = ""
	s.draggingHandIsLand = false
}

func (s *DuelScreen) syncSelfHandSelection() {
	if s.lastMsg == nil || s.lastMsg.State == nil || s.handCollapsed {
		s.selectedHandCardID = uuid.Nil()
		s.hoveredHandCardID = uuid.Nil()
		s.scrubbingHand = false
		return
	}
	hand := s.lastMsg.State.You.Hand
	if handIndexByID(hand, s.selectedHandCardID) < 0 {
		s.selectedHandCardID = uuid.Nil()
	}
	if handIndexByID(hand, s.hoveredHandCardID) < 0 {
		s.hoveredHandCardID = uuid.Nil()
	}
}

func (s *DuelScreen) pointInHandDockZone(mx, my int) bool {
	if s.handCollapsed {
		return false
	}
	tray := s.currentLayout().handRect
	if mx < tray.Min.X || mx >= tray.Max.X || my >= duelScreenH {
		return false
	}
	topY := duelScreenH - handRestPeek - handApproachMargin
	if s.handDockActivity > 0.05 {
		topY = duelScreenH - int(math.Round(float64(domain.CardArtHeight)*handPeakScale)) - handActiveBottomPad - handCardSelectLift
	}
	return my >= topY
}

func (s *DuelScreen) updateHandDock(mx, my int, touch bool) {
	if s.lastMsg == nil || s.lastMsg.State == nil || s.handCollapsed || len(s.lastMsg.State.You.Hand) == 0 {
		s.handDockActivity = 0
		s.hoveredHandCardID = uuid.Nil()
		return
	}
	hand := handDisplayOrder(s.lastMsg.State.You.Hand)
	count := len(hand)
	tray := s.currentLayout().handRect

	targetActivity := 0.0
	targetFocus := min(max(s.handDockFocus, 0), float64(count-1))

	switch {
	case s.scrubbingHand:
		targetActivity = 1.0
		targetFocus = handFocusSlotForX(tray, count, mx)
	case s.selectedHandCardID != uuid.Nil():
		if idx := handIndexByID(hand, s.selectedHandCardID); idx >= 0 {
			targetActivity = 1.0
			targetFocus = float64(idx)
		}
	case !touch && s.targetingCardID == uuid.Nil() && s.draggingHandCardID == uuid.Nil() && s.pointInHandDockZone(mx, my):
		targetActivity = 1.0
		targetFocus = handFocusSlotForX(tray, count, mx)
	}

	if s.handDockActivity == 0 && targetActivity > 0 {
		// Jump focus to the entry point before expanding so cards open where the pointer entered.
		s.handDockFocus = targetFocus
	} else {
		s.handDockFocus += (targetFocus - s.handDockFocus) * handDockLerpSpeed
	}
	s.handDockActivity += (targetActivity - s.handDockActivity) * handDockLerpSpeed
	if math.Abs(targetActivity-s.handDockActivity) < 0.01 {
		s.handDockActivity = targetActivity
	}
	if math.Abs(targetFocus-s.handDockFocus) < 0.01 {
		s.handDockFocus = targetFocus
	}
}

func handDrawOrder(count, focusIdx int) []int {
	if count <= 0 {
		return nil
	}
	order := make([]int, 0, count)
	if focusIdx < 0 || focusIdx >= count {
		for i := range count {
			order = append(order, i)
		}
		return order
	}
	for i := 0; i < focusIdx; i++ {
		order = append(order, i)
	}
	for i := count - 1; i > focusIdx; i-- {
		order = append(order, i)
	}
	order = append(order, focusIdx)
	return order
}

func (s *DuelScreen) handFocusIndex(hand []interactive.CardState) int {
	if len(hand) == 0 {
		return -1
	}
	if selIdx := handIndexByID(hand, s.selectedHandCardID); selIdx >= 0 {
		return selIdx
	}
	if s.handDockActivity > 0.05 {
		idx := int(math.Round(s.handDockFocus))
		return min(max(idx, 0), len(hand)-1)
	}
	return -1
}

func (s *DuelScreen) selfHandCardIndexAt(mx, my int, hand []interactive.CardState, includeSelectedRaised bool) int {
	if s.handCollapsed || len(hand) == 0 {
		return -1
	}
	pt := image.Pt(mx, my)
	slots := s.selfHandSlots(hand)
	selIdx := handIndexByID(hand, s.selectedHandCardID)
	if includeSelectedRaised && selIdx >= 0 {
		raised := slots[selIdx].rect
		if pt.In(raised) {
			return selIdx
		}
		if s.isCardPlayable(hand[selIdx].ID) && pt.In(s.selfHandPlayBadgeRect(raised)) {
			return selIdx
		}
	}

	if !includeSelectedRaised && s.handDockActivity > 0.05 && s.pointInHandDockZone(mx, my) {
		focusIdx := int(math.Round(handFocusSlotForX(s.currentLayout().handRect, len(hand), mx)))
		focusIdx = min(max(focusIdx, 0), len(hand)-1)
		if pt.In(slots[focusIdx].rect) {
			return focusIdx
		}
	}

	order := handDrawOrder(len(hand), s.handFocusIndex(hand))
	for i := len(order) - 1; i >= 0; i-- {
		idx := order[i]
		if pt.In(slots[idx].rect) {
			return idx
		}
	}
	return -1
}

func (s *DuelScreen) isHandDragPlayPoint(pt image.Point) bool {
	return pt.Y < s.currentLayout().handRect.Min.Y-handDragPlayThreshold
}

func (s *DuelScreen) canDragHandCard() bool {
	if s.lastMsg == nil || s.lastMsg.State == nil || s.handCollapsed {
		return false
	}
	if s.targetingCardID != uuid.Nil() || s.isInDeclareBlockers() {
		return false
	}
	if s.lastMsg.Prompt == interactive.PromptAssignCombatDamage || s.lastMsg.Prompt == interactive.PromptAssignDamage {
		return false
	}
	return true
}

func (s *DuelScreen) startDraggingHandCard(card interactive.CardState, cardRect image.Rectangle, pos image.Point) {
	s.scrubbingHand = false
	s.draggingHandCardID = card.ID
	s.draggingHandName = card.Name
	s.draggingHandIsLand = card.IsLand
	s.draggingHandPos = pos
	s.draggingHandOffset = image.Pt(
		min(max(pos.X-cardRect.Min.X, 0), domain.CardArtWidth),
		min(max(pos.Y-cardRect.Min.Y, 0), domain.CardArtHeight),
	)
	s.selectedHandCardID = uuid.Nil()
	s.hoveredHandCardID = uuid.Nil()
	s.loadCardPreviewInstance(card.Name, card.ID.String())
}

func (s *DuelScreen) updateHandDrag() bool {
	return s.updateHandDragWith(ui.DragStart, ui.Dragging, ui.DragEnd, ui.TouchInput())
}

func (s *DuelScreen) updateHandDragWith(
	dragStart func() (ui.Drag, bool),
	dragging func() (ui.Drag, bool),
	dragEnd func() (ui.Drag, bool),
	touch bool,
) bool {
	if s.scrubbingHand {
		if drag, active := dragging(); active {
			s.updateScrubPosition(drag.Position)
			return true
		}
		if drag, ended := dragEnd(); ended {
			s.updateScrubPosition(drag.Position)
			s.scrubbingHand = false
			return true
		}
		s.scrubbingHand = false
		return false
	}

	if s.draggingHandCardID == uuid.Nil() {
		drag, started := dragStart()
		if !started || !s.canDragHandCard() {
			return false
		}
		hand := handDisplayOrder(s.lastMsg.State.You.Hand)
		idx := s.selfHandCardIndexAt(drag.Start.X, drag.Start.Y, hand, true)
		if idx < 0 {
			return false
		}
		delta := drag.Position.Sub(drag.Start)
		isHorizontalScrub := touch && !s.isHandDragPlayPoint(drag.Position) && absInt(delta.X) >= absInt(delta.Y)
		if isHorizontalScrub {
			s.scrubbingHand = true
			s.handDockActivity = 1
			s.updateScrubPosition(drag.Position)
			return true
		}
		card := hand[idx]
		if !s.isCardPlayable(card.ID) {
			if touch {
				s.scrubbingHand = true
				s.handDockActivity = 1
				s.updateScrubPosition(drag.Position)
				return true
			}
			return false
		}
		slots := s.selfHandSlots(hand)
		s.startDraggingHandCard(card, slots[idx].rect, drag.Position)
		return true
	}

	if drag, active := dragging(); active {
		s.draggingHandPos = drag.Position
		return true
	}
	if drag, ended := dragEnd(); ended {
		cardID := s.draggingHandCardID
		cardName := s.draggingHandName
		s.draggingHandCardID = uuid.Nil()
		s.draggingHandName = ""
		s.draggingHandIsLand = false
		if s.isHandDragPlayPoint(drag.Position) && s.isCardPlayable(cardID) {
			s.performCardAction(cardID, cardName)
		}
		return true
	}

	s.draggingHandCardID = uuid.Nil()
	s.draggingHandName = ""
	s.draggingHandIsLand = false
	return false
}

func (s *DuelScreen) updateScrubPosition(pos image.Point) {
	if s.lastMsg == nil || s.lastMsg.State == nil {
		return
	}
	hand := handDisplayOrder(s.lastMsg.State.You.Hand)
	if len(hand) == 0 {
		return
	}
	focus := handFocusSlotForX(s.currentLayout().handRect, len(hand), pos.X)
	s.handDockFocus = focus
	s.handDockActivity = 1
	idx := min(max(int(math.Round(focus)), 0), len(hand)-1)
	card := hand[idx]
	s.selectedHandCardID = card.ID
	s.loadCardPreviewInstance(card.Name, card.ID.String())

	// Pulling upward while scrubbing transitions smoothly into drag-to-play.
	if s.isHandDragPlayPoint(pos) && s.isCardPlayable(card.ID) {
		slots := s.selfHandSlots(hand)
		s.startDraggingHandCard(card, slots[idx].rect, pos)
	}
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func (s *DuelScreen) handleSelfHandCardClick(card interactive.CardState, idx int, touch bool) {
	s.selectedCardIdx = idx
	if !touch {
		s.selectedHandCardID = uuid.Nil()
		s.performCardAction(card.ID, card.Name)
		return
	}
	if s.selectedHandCardID == card.ID {
		s.selectedHandCardID = uuid.Nil()
		if s.isCardPlayable(card.ID) {
			s.performCardAction(card.ID, card.Name)
		}
		return
	}
	s.selectedHandCardID = card.ID
	s.handDockFocus = float64(idx)
	s.loadCardPreviewInstance(card.Name, card.ID.String())
}

func (s *DuelScreen) drawSelfHandTray(screen *ebiten.Image, ps *interactive.PlayerState) {
	if ps == nil {
		return
	}
	dl := s.currentLayout()
	if !s.handCollapsed && len(ps.Hand) > 0 {
		backdropTop := float32(duelScreenH - handRestPeek + 14)
		vector.FillRect(screen, float32(dl.boardX), backdropTop,
			float32(dl.boardW), float32(duelScreenH)-backdropTop,
			color.RGBA{12, 10, 18, 130}, false)
		vector.FillRect(screen, float32(dl.boardX), backdropTop,
			float32(dl.boardW), 1, color.RGBA{105, 92, 78, 150}, false)

		hand := handDisplayOrder(ps.Hand)
		slots := s.selfHandSlots(hand)
		selIdx := handIndexByID(hand, s.selectedHandCardID)
		focusIdx := s.handFocusIndex(hand)
		order := handDrawOrder(len(hand), focusIdx)

		for _, i := range order {
			card := hand[i]
			slot := slots[i]
			dimmed := card.ID == s.draggingHandCardID
			isSelected := i == selIdx
			lifted := i == focusIdx && (s.handDockActivity > 0.25 || isSelected)
			s.drawHandCard(screen, card, slot.rect, lifted, isSelected, dimmed)
			if isSelected && !dimmed && !s.scrubbingHand && s.isCardPlayable(card.ID) {
				s.drawHandPlayBadge(screen, slot.rect, card.IsLand)
			}
		}
	}

	s.drawHandToggleButton(screen, ps.HandCount)
	s.drawDraggedHandCard(screen)
}

func (s *DuelScreen) drawHandCard(screen *ebiten.Image, card interactive.CardState, rect image.Rectangle, lifted, selected, dimmed bool) {
	if !dimmed {
		vector.FillRect(screen, float32(rect.Min.X+3), float32(rect.Min.Y+4),
			float32(rect.Dx()), float32(rect.Dy()), color.RGBA{0, 0, 0, 120}, false)
	}

	cardImg := s.getCardArtImg(card.Name, card.ID.String(), domain.CardViewArtOnly)
	if cardImg != nil {
		opts := &ebiten.DrawImageOptions{}
		imgBounds := cardImg.Bounds()
		if imgBounds.Dx() > 0 && imgBounds.Dy() > 0 && (imgBounds.Dx() != rect.Dx() || imgBounds.Dy() != rect.Dy()) {
			opts.GeoM.Scale(float64(rect.Dx())/float64(imgBounds.Dx()), float64(rect.Dy())/float64(imgBounds.Dy()))
			opts.Filter = ebiten.FilterLinear
		}
		opts.GeoM.Translate(float64(rect.Min.X), float64(rect.Min.Y))
		if dimmed {
			opts.ColorScale.ScaleAlpha(0.35)
		}
		screen.DrawImage(cardImg, opts)
	} else {
		fill := color.RGBA{55, 52, 70, 255}
		if dimmed {
			fill.A = 95
		}
		vector.FillRect(screen, float32(rect.Min.X), float32(rect.Min.Y),
			float32(rect.Dx()), float32(rect.Dy()), fill, false)
		vector.StrokeRect(screen, float32(rect.Min.X), float32(rect.Min.Y),
			float32(rect.Dx()), float32(rect.Dy()), 1, color.RGBA{140, 135, 160, 255}, false)
		nameTxt := elements.NewText(12, card.Name, rect.Min.X+6, rect.Min.Y+8)
		nameTxt.Color = color.RGBA{235, 235, 240, 255}
		nameTxt.BoundsW = float64(rect.Dx() - 12)
		nameTxt.Draw(screen, &ebiten.DrawImageOptions{}, 1.0)
	}

	if dimmed {
		return
	}

	playable := s.isCardPlayable(card.ID)
	switch {
	case selected && playable:
		vector.StrokeRect(screen, float32(rect.Min.X)-1, float32(rect.Min.Y)-1,
			float32(rect.Dx())+2, float32(rect.Dy())+2, 3, color.RGBA{255, 225, 110, 255}, false)
	case selected:
		vector.StrokeRect(screen, float32(rect.Min.X)-1, float32(rect.Min.Y)-1,
			float32(rect.Dx())+2, float32(rect.Dy())+2, 3, color.RGBA{150, 210, 255, 255}, false)
	case lifted && playable:
		vector.StrokeRect(screen, float32(rect.Min.X)-1, float32(rect.Min.Y)-1,
			float32(rect.Dx())+2, float32(rect.Dy())+2, 3, color.RGBA{255, 200, 75, 255}, false)
	case playable:
		vector.StrokeRect(screen, float32(rect.Min.X), float32(rect.Min.Y),
			float32(rect.Dx()), float32(rect.Dy()), 2, color.RGBA{255, 155, 30, 255}, false)
	}
}

func (s *DuelScreen) drawHandPlayBadge(screen *ebiten.Image, cardRect image.Rectangle, isLand bool) {
	badge := s.selfHandPlayBadgeRect(cardRect)
	label := "Tap to Cast"
	if isLand {
		label = "Tap to Play"
	}
	x, y := float32(badge.Min.X), float32(badge.Min.Y)
	w, h := float32(badge.Dx()), float32(badge.Dy())
	vector.FillRect(screen, x-1, y-1, w+2, h+2, color.RGBA{20, 14, 10, 220}, false)
	vector.FillRect(screen, x, y, w, h, color.RGBA{196, 102, 22, 255}, false)
	vector.StrokeRect(screen, x, y, w, h, 1.5, color.RGBA{255, 225, 120, 255}, false)
	drawCenteredScaledText(screen, label, 13, color.RGBA{255, 252, 240, 255}, badge.Inset(3))
}

func (s *DuelScreen) drawDraggedHandCard(screen *ebiten.Image) {
	if s.draggingHandCardID == uuid.Nil() {
		return
	}
	dl := s.currentLayout()
	ready := s.isHandDragPlayPoint(s.draggingHandPos)
	if ready {
		zoneY := float32(dl.doneRect.Max.Y + 6)
		zoneH := float32(dl.handRect.Min.Y-handDragPlayThreshold) - zoneY
		if zoneH > 0 {
			vector.FillRect(screen, float32(dl.boardX+4), zoneY,
				float32(dl.boardW-8), zoneH, color.RGBA{32, 26, 10, 32}, false)
			vector.StrokeRect(screen, float32(dl.boardX+4), zoneY,
				float32(dl.boardW-8), zoneH, 2, color.RGBA{160, 132, 62, 160}, false)
		}
	}

	x := s.draggingHandPos.X - s.draggingHandOffset.X
	y := s.draggingHandPos.Y - s.draggingHandOffset.Y
	rect := image.Rect(x, y, x+domain.CardArtWidth, y+domain.CardArtHeight)
	card := interactive.CardState{ID: s.draggingHandCardID, Name: s.draggingHandName, IsLand: s.draggingHandIsLand}
	s.drawHandCard(screen, card, rect, true, ready, false)
	if ready {
		badge := s.selfHandPlayBadgeRect(rect)
		label := "Release to Cast"
		if s.draggingHandIsLand {
			label = "Release to Play"
		}
		bx, by := float32(badge.Min.X-8), float32(badge.Min.Y)
		bw, bh := float32(badge.Dx()+16), float32(badge.Dy())
		vector.FillRect(screen, bx, by, bw, bh, color.RGBA{26, 20, 14, 220}, false)
		vector.StrokeRect(screen, bx, by, bw, bh, 1.5, color.RGBA{255, 225, 120, 255}, false)
		drawCenteredScaledText(screen, label, 13, color.RGBA{255, 245, 210, 255},
			image.Rect(int(bx)+4, int(by)+2, int(bx+bw)-4, int(by+bh)-2))
	}
}

func (s *DuelScreen) drawHandToggleButton(screen *ebiten.Image, handCount int) {
	rect := s.currentLayout().handToggleRect
	if rect.Empty() {
		return
	}
	hovered := ui.Position().In(rect)
	fill := color.RGBA{46, 42, 54, 235}
	border := color.RGBA{155, 138, 112, 255}
	if hovered {
		fill = color.RGBA{66, 60, 76, 245}
		border = color.RGBA{220, 196, 145, 255}
	}

	x, y := float32(rect.Min.X), float32(rect.Min.Y)
	w, h := float32(rect.Dx()), float32(rect.Dy())
	vector.FillRect(screen, x-1, y-1, w+2, h+2, color.RGBA{16, 12, 10, 210}, false)
	vector.FillRect(screen, x, y, w, h, fill, false)
	vector.StrokeRect(screen, x, y, w, h, 1.5, border, false)

	primary := fmt.Sprintf("Hand (%d)", handCount)
	secondary := "Hide"
	if s.handCollapsed {
		secondary = "Show"
	}
	drawCenteredScaledText(screen, primary, 15, color.RGBA{245, 240, 230, 255},
		image.Rect(rect.Min.X+6, rect.Min.Y+4, rect.Max.X-6, rect.Min.Y+27))
	drawCenteredScaledText(screen, secondary, 12, color.RGBA{205, 195, 175, 255},
		image.Rect(rect.Min.X+6, rect.Min.Y+26, rect.Max.X-6, rect.Max.Y-4))
}
