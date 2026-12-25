package duel

import (
	"image"
	"math"
	"testing"
	"uuid"

	"github.com/benprew/mage-go/pkg/mage/interactive"
	"github.com/benprew/s30/game/ui"
)

func setupHandLayoutTest() *DuelScreen {
	cardID := uuid.New()
	hand := []interactive.CardState{{ID: cardID, Name: "Lightning Bolt"}}

	state := &interactive.GameState{
		Step:         stepDeclareAttackers,
		ActivePlayer: "You",
		You: interactive.PlayerState{
			ID:        uuid.New(),
			Name:      "You",
			Life:      20,
			Hand:      hand,
			HandCount: len(hand),
		},
		Opponent: interactive.PlayerState{
			ID:   uuid.New(),
			Name: "Opponent",
			Life: 20,
		},
	}

	msg := &interactive.GameMsg{State: state}

	s := &DuelScreen{
		lastMsg:          msg,
		self:             &duelPlayer{name: "You", handX: 860, handY: 430},
		opponent:         &duelPlayer{name: "Opponent", handX: 860, handY: 298},
		pendingAttackers: make(map[uuid.UUID]bool),
		pendingBlockers:  make(map[uuid.UUID]uuid.UUID),
		cardActions:      make(map[uuid.UUID][]interactive.ActionOption),
		cardPositions:    make(map[uuid.UUID]image.Point),
	}
	return s
}

func (s *DuelScreen) firstHandCardPoint() (int, int) {
	rect := s.selfHandCardRect(0, len(s.lastMsg.State.You.Hand))
	return rect.Min.X + 10, rect.Min.Y + 10
}

func TestHandToggle_Collapse(t *testing.T) {
	s := setupHandLayoutTest()

	if s.handCollapsed {
		t.Fatal("hand should start expanded")
	}

	s.toggleHand()
	if !s.handCollapsed {
		t.Fatal("toggleHand should collapse the hand")
	}

	s.toggleHand()
	if s.handCollapsed {
		t.Fatal("toggleHand should expand the hand again")
	}
}

func TestHandCardIdx_CollapsedNotClickable(t *testing.T) {
	s := setupHandLayoutTest()
	hand := s.lastMsg.State.You.Hand

	x, y := s.firstHandCardPoint()

	if idx := s.handCardIdxAtPoint(x, y, s.self.handX, s.self.handY, len(hand), s.self); idx < 0 {
		t.Fatal("expanded hand card should be clickable")
	}

	s.toggleHand()

	if idx := s.handCardIdxAtPoint(x, y, s.self.handX, s.self.handY, len(hand), s.self); idx >= 0 {
		t.Fatalf("collapsed hand cards should not be clickable, got idx %d", idx)
	}
}

func TestHandHeader_AlwaysClickableForToggle(t *testing.T) {
	s := setupHandLayoutTest()
	toggle := s.currentLayout().handToggleRect
	midX := toggle.Min.X + toggle.Dx()/2
	midY := toggle.Min.Y + toggle.Dy()/2

	if !s.pointInHandHeader(midX, midY, s.self) {
		t.Fatal("toggle button point should be inside hand header when expanded")
	}

	s.toggleHand()

	if !s.pointInHandHeader(midX, midY, s.self) {
		t.Fatal("toggle button point should remain inside hand header when collapsed")
	}
}

func TestHandHeader_OutsidePointsRejected(t *testing.T) {
	s := setupHandLayoutTest()
	toggle := s.currentLayout().handToggleRect

	if s.pointInHandHeader(toggle.Min.X-1, toggle.Min.Y+1, s.self) {
		t.Fatal("point left of toggle should be rejected")
	}
	if s.pointInHandHeader(toggle.Min.X+1, toggle.Min.Y-1, s.self) {
		t.Fatal("point above toggle should be rejected")
	}
}

func TestHorizontalHandHitTestPrefersTopmostAndSelectedCard(t *testing.T) {
	s := setupHandLayoutTest()
	var hand []interactive.CardState
	for range 7 {
		hand = append(hand, interactive.CardState{ID: uuid.New(), Name: "Mountain", IsLand: true})
	}
	s.lastMsg.State.You.Hand = hand
	s.lastMsg.State.You.HandCount = len(hand)
	s.syncLayout(1024)

	card0 := s.selfHandCardRect(0, len(hand))
	card1 := s.selfHandCardRect(1, len(hand))
	overlapX := card1.Min.X + 4
	if overlapX >= card0.Max.X {
		t.Fatalf("expected 7 cards on 1024px to overlap: card0=%v card1=%v", card0, card1)
	}
	if got := s.selfHandCardIndexAt(overlapX, card0.Min.Y+20, hand, true); got != 1 {
		t.Fatalf("overlap hit index = %d, want topmost card 1", got)
	}

	// Selecting card 0 raises and magnifies it on top of neighbors with a play badge.
	s.selectedHandCardID = hand[0].ID
	s.cardActions[hand[0].ID] = []interactive.ActionOption{{Type: interactive.ActionPlayLand, CardID: hand[0].ID}}
	slots := s.selfHandSlots(hand)
	selectedRect := slots[0].rect
	if got := s.selfHandCardIndexAt(selectedRect.Min.X+selectedRect.Dx()/2, selectedRect.Min.Y+20, hand, true); got != 0 {
		t.Fatalf("selected card hit index = %d, want raised card 0", got)
	}
	badge := s.selfHandPlayBadgeRect(selectedRect)
	if got := s.selfHandCardIndexAt(badge.Min.X+badge.Dx()/2, badge.Min.Y+badge.Dy()/2, hand, true); got != 0 {
		t.Fatalf("play badge hit index = %d, want selected card 0", got)
	}
}

func TestDockMagnificationCompactsAtRestAndExpandsAtFocus(t *testing.T) {
	tray := computeDuelLayout(1714).handRect
	rest := computeHandDockSlots(tray, 10, 0, 5, -1)
	active := computeHandDockSlots(tray, 10, 1, 5, -1)

	if math.Abs(rest[5].scale-handRestScale) > 0.001 {
		t.Fatalf("resting scale = %f, want %f", rest[5].scale, handRestScale)
	}
	if rest[5].rect.Min.Y != duelScreenH-handRestPeek {
		t.Fatalf("resting top Y = %d, want %d", rest[5].rect.Min.Y, duelScreenH-handRestPeek)
	}

	if math.Abs(active[5].scale-handPeakScale) > 0.001 {
		t.Fatalf("focused scale = %f, want %f", active[5].scale, handPeakScale)
	}
	if active[5].rect.Min.Y >= rest[5].rect.Min.Y {
		t.Fatalf("focused card top %d must rise above resting top %d", active[5].rect.Min.Y, rest[5].rect.Min.Y)
	}
	if active[4].scale <= rest[4].scale || active[4].scale >= active[5].scale {
		t.Fatalf("neighbor scale %f should sit between resting %f and peak %f", active[4].scale, rest[4].scale, active[5].scale)
	}
	if active[0].scale > active[4].scale {
		t.Fatalf("distant card scale %f should not exceed neighbor scale %f", active[0].scale, active[4].scale)
	}
}

func TestDockMagnificationSpreadsCrowdedHands(t *testing.T) {
	for _, width := range []int{1024, 1714} {
		tray := computeDuelLayout(width).handRect
		for _, count := range []int{12, 20} {
			focus := float64(count / 2)
			slots := computeHandDockSlots(tray, count, 1, focus, -1)
			for i := range count {
				if slots[i].rect.Min.X < tray.Min.X-1 || slots[i].rect.Max.X > tray.Max.X+1 {
					t.Fatalf("width=%d count=%d card %d rect %v overflows tray %v", width, count, i, slots[i].rect, tray)
				}
				if i > 0 && slots[i].centerX <= slots[i-1].centerX {
					t.Fatalf("width=%d count=%d card centers not monotonic at %d: %f <= %f",
						width, count, i, slots[i].centerX, slots[i-1].centerX)
				}
			}
			mid := count / 2
			focalGap := slots[mid+1].centerX - slots[mid].centerX
			outerGap := slots[1].centerX - slots[0].centerX
			if focalGap <= outerGap*1.8 {
				t.Fatalf("width=%d count=%d focal gap %f did not spread wider than outer gap %f",
					width, count, focalGap, outerGap)
			}
		}
	}
}

func TestDockFocusSlotIsMonotonic(t *testing.T) {
	tray := computeDuelLayout(1024).handRect
	prev := -1.0
	for x := tray.Min.X; x <= tray.Max.X; x += 5 {
		slot := handFocusSlotForX(tray, 14, x)
		if slot < prev {
			t.Fatalf("focus slot regressed at x=%d: %f < %f", x, slot, prev)
		}
		prev = slot
	}
}

func TestTouchHandTapSelectsThenPlays(t *testing.T) {
	human, responses := newTestHuman()
	landID := uuid.New()
	boltID := uuid.New()
	hand := []interactive.CardState{
		{ID: landID, Name: "Mountain", IsLand: true},
		{ID: boltID, Name: "Lightning Bolt"},
	}
	s := setupHandLayoutTest()
	s.human = human
	s.lastMsg.State.You.Hand = hand
	s.lastMsg.State.You.HandCount = len(hand)
	s.cardActions[landID] = []interactive.ActionOption{{
		Type:     interactive.ActionPlayLand,
		CardID:   landID,
		CardName: "Mountain",
	}}
	s.cardActions[boltID] = []interactive.ActionOption{{
		Type:     interactive.ActionCastSpell,
		CardID:   boltID,
		CardName: "Lightning Bolt",
	}}

	// First touch tap selects without playing.
	s.handleSelfHandCardClick(hand[0], 0, true)
	if s.selectedHandCardID != landID {
		t.Fatalf("selectedHandCardID = %v, want %v", s.selectedHandCardID, landID)
	}
	select {
	case got := <-responses:
		t.Fatalf("first touch tap must not submit action, got %+v", got)
	default:
	}

	// Tapping a different card switches selection without playing.
	s.handleSelfHandCardClick(hand[1], 1, true)
	if s.selectedHandCardID != boltID {
		t.Fatalf("selectedHandCardID = %v, want %v", s.selectedHandCardID, boltID)
	}
	select {
	case got := <-responses:
		t.Fatalf("switching selection must not submit action, got %+v", got)
	default:
	}

	// Tapping the selected card again plays it.
	s.handleSelfHandCardClick(hand[1], 1, true)
	if s.selectedHandCardID != uuid.Nil() {
		t.Fatalf("selectedHandCardID should clear after play, got %v", s.selectedHandCardID)
	}
	select {
	case got := <-responses:
		if got.CardID != boltID || got.Type != interactive.ActionCastSpell {
			t.Fatalf("submitted action = %+v, want cast %v", got, boltID)
		}
	default:
		t.Fatal("second touch tap on selected card must submit action")
	}

	// Mouse click plays immediately on the first click.
	s.handleSelfHandCardClick(hand[0], 0, false)
	select {
	case got := <-responses:
		if got.CardID != landID || got.Type != interactive.ActionPlayLand {
			t.Fatalf("mouse click action = %+v, want play land %v", got, landID)
		}
	default:
		t.Fatal("mouse click must submit action immediately")
	}
}

func TestDragHandCardPlaysAboveTrayAndCancelsInsideTray(t *testing.T) {
	human, responses := newTestHuman()
	landID := uuid.New()
	hand := []interactive.CardState{{ID: landID, Name: "Mountain", IsLand: true}}
	s := setupHandLayoutTest()
	s.human = human
	s.lastMsg.State.You.Hand = hand
	s.lastMsg.State.You.HandCount = 1
	s.lastMsg.State.Step = stepPrecombatMain
	s.cardActions[landID] = []interactive.ActionOption{{
		Type:     interactive.ActionPlayLand,
		CardID:   landID,
		CardName: "Mountain",
	}}
	s.syncLayout(1714)

	cardRect := s.selfHandCardRect(0, 1)
	startPt := image.Pt(cardRect.Min.X+30, cardRect.Min.Y+30)
	noDrag := func() (ui.Drag, bool) { return ui.Drag{}, false }

	// Release inside the hand tray cancels without playing.
	cancelStart := func() (ui.Drag, bool) {
		return ui.Drag{Start: startPt, Position: startPt.Add(image.Pt(0, -10))}, true
	}
	cancelEnd := func() (ui.Drag, bool) {
		return ui.Drag{Start: startPt, Position: image.Pt(startPt.X, handTopY+10)}, true
	}
	if !s.updateHandDragWith(cancelStart, noDrag, noDrag, false) {
		t.Fatal("expected drag start on playable hand card")
	}
	if !s.updateHandDragWith(noDrag, noDrag, cancelEnd, false) {
		t.Fatal("expected drag end to be handled")
	}
	select {
	case got := <-responses:
		t.Fatalf("releasing inside hand tray must not play card, got %+v", got)
	default:
	}

	// Release above the play threshold plays the card.
	playPos := image.Pt(startPt.X, handTopY-handDragPlayThreshold-20)
	playStart := func() (ui.Drag, bool) {
		return ui.Drag{Start: startPt, Position: startPt.Add(image.Pt(0, -30))}, true
	}
	playMove := func() (ui.Drag, bool) {
		return ui.Drag{Start: startPt, Position: playPos}, true
	}
	playEnd := func() (ui.Drag, bool) {
		return ui.Drag{Start: startPt, Position: playPos}, true
	}
	if !s.updateHandDragWith(playStart, noDrag, noDrag, true) {
		t.Fatal("expected drag start for play")
	}
	if !s.updateHandDragWith(noDrag, playMove, noDrag, true) || s.draggingHandPos != playPos {
		t.Fatalf("draggingHandPos = %v, want %v", s.draggingHandPos, playPos)
	}
	if !s.updateHandDragWith(noDrag, noDrag, playEnd, true) {
		t.Fatal("expected drag end for play")
	}
	select {
	case got := <-responses:
		if got.CardID != landID || got.Type != interactive.ActionPlayLand {
			t.Fatalf("drag release action = %+v, want play land %v", got, landID)
		}
	default:
		t.Fatal("releasing dragged card above tray must play it")
	}
}

func TestTouchHorizontalScrubMagnifiesAndPullUpPlays(t *testing.T) {
	human, responses := newTestHuman()
	var hand []interactive.CardState
	for range 12 {
		hand = append(hand, interactive.CardState{ID: uuid.New(), Name: "Mountain", IsLand: true})
	}
	s := setupHandLayoutTest()
	s.human = human
	s.lastMsg.State.You.Hand = hand
	s.lastMsg.State.You.HandCount = len(hand)
	s.lastMsg.State.Step = stepPrecombatMain
	for _, card := range hand {
		s.cardActions[card.ID] = []interactive.ActionOption{{
			Type:     interactive.ActionPlayLand,
			CardID:   card.ID,
			CardName: card.Name,
		}}
	}
	s.syncLayout(1714)

	startRect := s.selfHandCardRect(1, len(hand))
	startPt := image.Pt(startRect.Min.X+20, startRect.Min.Y+30)
	targetRect := s.selfHandCardRect(9, len(hand))
	scrubPt := image.Pt(targetRect.Min.X+targetRect.Dx()/2, startPt.Y)
	noDrag := func() (ui.Drag, bool) { return ui.Drag{}, false }

	// Horizontal touch slide enters scrub mode and glides selection to card 9.
	scrubStart := func() (ui.Drag, bool) {
		return ui.Drag{Start: startPt, Position: startPt.Add(image.Pt(30, 0))}, true
	}
	scrubMove := func() (ui.Drag, bool) {
		return ui.Drag{Start: startPt, Position: scrubPt}, true
	}
	scrubEnd := func() (ui.Drag, bool) {
		return ui.Drag{Start: startPt, Position: scrubPt}, true
	}
	if !s.updateHandDragWith(scrubStart, noDrag, noDrag, true) || !s.scrubbingHand {
		t.Fatal("horizontal touch drag inside hand must enter scrub mode")
	}
	if !s.updateHandDragWith(noDrag, scrubMove, noDrag, true) {
		t.Fatal("scrub move must be handled")
	}
	if s.selectedHandCardID != hand[9].ID {
		t.Fatalf("scrubbed selection = %v, want card 9 (%v)", s.selectedHandCardID, hand[9].ID)
	}
	if !s.updateHandDragWith(noDrag, noDrag, scrubEnd, true) || s.scrubbingHand {
		t.Fatal("releasing scrub must end scrubbing")
	}
	if s.selectedHandCardID != hand[9].ID {
		t.Fatal("releasing scrub should keep the scrubbed card selected")
	}
	select {
	case got := <-responses:
		t.Fatalf("scrub release must not play a card, got %+v", got)
	default:
	}

	// Pulling upward during a scrub transitions smoothly into drag-to-play.
	pullUpPt := image.Pt(scrubPt.X, handTopY-handDragPlayThreshold-25)
	if !s.updateHandDragWith(scrubStart, noDrag, noDrag, true) || !s.scrubbingHand {
		t.Fatal("expected second scrub start")
	}
	pullMove := func() (ui.Drag, bool) {
		return ui.Drag{Start: startPt, Position: pullUpPt}, true
	}
	pullEnd := func() (ui.Drag, bool) {
		return ui.Drag{Start: startPt, Position: pullUpPt}, true
	}
	s.updateHandDragWith(noDrag, pullMove, noDrag, true)
	if s.scrubbingHand || s.draggingHandCardID != hand[9].ID {
		t.Fatalf("pulling up during scrub should switch to dragging card 9, got scrub=%t drag=%v",
			s.scrubbingHand, s.draggingHandCardID)
	}
	s.updateHandDragWith(noDrag, noDrag, pullEnd, true)
	select {
	case got := <-responses:
		if got.CardID != hand[9].ID {
			t.Fatalf("played card = %v, want card 9 (%v)", got.CardID, hand[9].ID)
		}
	default:
		t.Fatal("releasing after scrub pull-up must play the card")
	}
}
