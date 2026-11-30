package duel

import (
	"fmt"
	"image"
	"slices"
	"testing"
	"uuid"

	"github.com/benprew/mage-go/pkg/mage"
	"github.com/benprew/mage-go/pkg/mage/interactive"
)

func setupGraveyardTest() *DuelScreen {
	state := &interactive.GameState{
		Step:         stepPrecombatMain,
		ActivePlayer: "You",
		You: interactive.PlayerState{
			ID:   uuid.New(),
			Name: "You",
			Life: 20,
			Graveyard: []interactive.CardState{
				{ID: uuid.New(), Name: "Lightning Bolt"},
				{ID: uuid.New(), Name: "Counterspell"},
			},
		},
		Opponent: interactive.PlayerState{
			ID:   uuid.New(),
			Name: "Opponent",
			Life: 20,
			Graveyard: []interactive.CardState{
				{ID: uuid.New(), Name: "Giant Growth"},
			},
		},
	}

	msg := &interactive.GameMsg{State: state}

	s := &DuelScreen{
		lastMsg:          msg,
		self:             &duelPlayer{name: "You"},
		opponent:         &duelPlayer{name: "Opponent"},
		pendingAttackers: make(map[uuid.UUID]bool),
		pendingBlockers:  make(map[uuid.UUID]uuid.UUID),
		cardActions:      make(map[uuid.UUID][]interactive.ActionOption),
		cardPositions:    make(map[uuid.UUID]image.Point),
	}
	return s
}

func TestGraveyardBounds_Self(t *testing.T) {
	s := setupGraveyardTest()
	r := s.graveyardBounds(s.self)
	if !image.Pt(80, 600).In(r) {
		t.Errorf("expected (80,600) inside self graveyard bounds %v", r)
	}
	if image.Pt(0, 0).In(r) {
		t.Errorf("did not expect (0,0) inside self graveyard bounds %v", r)
	}
}

func TestGraveyardBounds_Opponent(t *testing.T) {
	s := setupGraveyardTest()
	r := s.graveyardBounds(s.opponent)
	if !image.Pt(80, 120).In(r) {
		t.Errorf("expected (80,120) inside opponent graveyard bounds %v", r)
	}
}

func TestGraveyardClick_OpensView(t *testing.T) {
	s := setupGraveyardTest()
	r := s.graveyardBounds(s.self)
	if !s.handleGraveyardClick(r.Min.X+5, r.Min.Y+5) {
		t.Fatal("expected click on self graveyard to be handled")
	}
	if s.viewingGraveyard != s.self {
		t.Errorf("expected viewingGraveyard to be self, got %v", s.viewingGraveyard)
	}
}

func TestGraveyardClick_OpensOpponentView(t *testing.T) {
	s := setupGraveyardTest()
	r := s.graveyardBounds(s.opponent)
	if !s.handleGraveyardClick(r.Min.X+5, r.Min.Y+5) {
		t.Fatal("expected click on opponent graveyard to be handled")
	}
	if s.viewingGraveyard != s.opponent {
		t.Errorf("expected viewingGraveyard to be opponent, got %v", s.viewingGraveyard)
	}
}

func TestGraveyardClick_EmptyGraveyardIgnored(t *testing.T) {
	s := setupGraveyardTest()
	s.lastMsg.State.You.Graveyard = nil
	r := s.graveyardBounds(s.self)
	if s.handleGraveyardClick(r.Min.X+5, r.Min.Y+5) {
		t.Fatal("expected click on empty graveyard to be ignored")
	}
	if s.viewingGraveyard != nil {
		t.Errorf("expected viewingGraveyard to remain nil")
	}
}

func TestGraveyardClick_OutsideBounds(t *testing.T) {
	s := setupGraveyardTest()
	if s.handleGraveyardClick(500, 500) {
		t.Fatal("expected click outside graveyard bounds to be ignored")
	}
}

func TestGraveyardBrowserOutsideClickCloses(t *testing.T) {
	s := setupGraveyardTest()
	r := s.graveyardBounds(s.self)
	s.handleGraveyardClick(r.Min.X+5, r.Min.Y+5)
	if s.viewingGraveyard != s.self {
		t.Fatal("expected view to be open")
	}
	s.updateGraveyardSelector(1024, 768, selectorClick(image.Rect(0, 0, 12, 12)))
	if s.viewingGraveyard != nil {
		t.Errorf("expected click outside the selector to close view")
	}
}

func TestCompactCardHitAreasMatchSharedSize(t *testing.T) {
	s := setupGraveyardTest()
	for _, dp := range []*duelPlayer{s.self, s.opponent} {
		if got := s.graveyardBounds(dp).Size(); got != image.Pt(110, 96) {
			t.Fatalf("graveyard size = %v", got)
		}
	}
	w, h := fieldCardW, fieldCardH
	if w != 110 || h != 96 {
		t.Fatalf("battlefield size = %dx%d", w, h)
	}
}

func TestGraveyardBrowserUsesCompactCardBounds(t *testing.T) {
	s := setupGraveyardTest()
	s.viewingGraveyard = s.self
	cards, targeting := s.graveyardSelectorCards()
	if targeting || len(cards) != 2 {
		t.Fatal("missing graveyard cards")
	}
	layout := s.zoneSelector.layout(1024, 768, len(cards))
	for i := range cards {
		bounds := layout.cardBounds(i)
		if bounds.Size() != image.Pt(110, 96) || bounds.Overlaps(layout.previewBounds) {
			t.Fatalf("graveyard browser card bounds = %v", bounds)
		}
	}
}

func TestGraveyardBrowserInspectsLastCardWithoutSelecting(t *testing.T) {
	s := setupGraveyardTest()
	human, responses := newTestHuman()
	s.human = human
	s.viewingGraveyard = s.self
	graveyard := make([]interactive.CardState, 75)
	for i := range graveyard {
		graveyard[i] = interactive.CardState{ID: uuid.New(), Name: fmt.Sprintf("Card %d", i)}
	}
	s.lastMsg.State.You.Graveyard = graveyard
	cards, targeting := s.graveyardSelectorCards()
	first := s.zoneSelector.layout(1024, 768, len(cards))
	if targeting || first.end != 36 {
		t.Fatalf("first view should browse 36 cards, got layout %+v", first)
	}
	for range 2 {
		s.updateGraveyardSelector(1024, 768, selectorInput{pageDelta: 1})
	}
	last := s.zoneSelector.layout(1024, 768, len(cards))
	if last.end != len(graveyard) || last.previewBounds != first.previewBounds {
		t.Fatalf("last view should reach all %d cards with the same preview pane, got %+v", len(graveyard), last)
	}
	s.updateGraveyardSelector(1024, 768, selectorTap(last.cardBounds(last.end-1)))
	s.updateGraveyardSelector(1024, 768, selectorTap(last.selectBounds()))
	if s.zoneSelector.previewID != graveyard[len(graveyard)-1].ID || !s.isViewingGraveyard() {
		t.Fatal("clicking the last card should keep it magnified in the browser")
	}
	if len(s.selectedTargetIDs) != 0 || len(responses) != 0 {
		t.Fatal("browsing the graveyard should not select or submit a target")
	}
}

func TestGraveyardBrowserGroupsCardsByName(t *testing.T) {
	s := setupGraveyardTest()
	s.viewingGraveyard = s.self
	secondBolt := uuid.New()
	s.lastMsg.State.You.Graveyard = append(s.lastMsg.State.You.Graveyard,
		interactive.CardState{ID: secondBolt, Name: "Lightning Bolt"})
	cards, targeting := s.graveyardSelectorCards()
	if targeting || len(cards) != 2 || cards[0].label != "Lightning Bolt" || cards[1].label != "Counterspell" || cards[0].copyCount() != 2 {
		t.Fatalf("expected one tile per name in graveyard order, got %v", cards)
	}
	layout := s.zoneSelector.layout(1024, 768, len(cards))
	s.updateGraveyardSelector(1024, 768, selectorTap(layout.cardBounds(0)))
	_, next := layout.copyBounds(false)
	s.updateGraveyardSelector(1024, 768, selectorTap(next))
	if s.zoneSelector.previewID != secondBolt || !s.isViewingGraveyard() || len(s.selectedTargetIDs) != 0 {
		t.Fatal("the graveyard browser should inspect the second copy")
	}
}

func TestGraveyardSelectorConfirmsMultipleTargets(t *testing.T) {
	s := setupGraveyardTest()
	human, responses := newTestHuman()
	s.human = human
	s.lastMsg.State.You.Graveyard[1].Name = "Lightning Bolt"
	action := interactive.ActionOption{
		Type:        interactive.ActionCastSpell,
		CardID:      uuid.New(),
		CardName:    "Return cards",
		NeedsTarget: true,
		TargetType:  mage.TargetUpToNCardsInYourGraveyard(2),
	}
	for _, card := range s.lastMsg.State.You.Graveyard {
		action.ValidTargets = append(action.ValidTargets, card.ID)
	}
	s.lastMsg.State.You.Graveyard = append(s.lastMsg.State.You.Graveyard,
		interactive.CardState{ID: uuid.New(), Name: "Lightning Bolt"})
	s.enterTargetingMode(action.CardID, action.CardName, []interactive.ActionOption{action})
	cards, targeting := s.graveyardSelectorCards()
	if !targeting || len(cards) != 1 || cards[0].copyCount() != 2 {
		t.Fatal("expected one group with the two legal graveyard targets")
	}
	layout := s.zoneSelector.layout(1024, 768, len(cards))
	s.updateGraveyardSelector(1024, 768, selectorTap(layout.cardBounds(0)))
	_, next := layout.copyBounds(true)
	for i := range cards[0].copyCount() {
		if len(s.selectedTargetIDs) != i {
			t.Fatal("tapping a card should preview it before adding a target")
		}
		s.updateGraveyardSelector(1024, 768, selectorTap(layout.selectBounds()))
		if i+1 < cards[0].copyCount() {
			s.updateGraveyardSelector(1024, 768, selectorTap(next))
		}
	}
	if len(responses) != 0 || !slices.Equal(s.selectedTargetIDs, action.ValidTargets) {
		t.Fatal("selection should wait for confirmation with both cards selected")
	}
	s.updateGraveyardSelector(1024, 768, selectorClick(layout.doneBounds(768)))
	select {
	case got := <-responses:
		if !slices.Equal(got.Targets, action.ValidTargets) {
			t.Fatalf("submitted targets = %v, want %v", got.Targets, action.ValidTargets)
		}
	default:
		t.Fatal("Done should submit the selected graveyard targets")
	}
}

func TestGraveyardSelectorCanDeselectImmediatelyAndIgnoresOutsideClicks(t *testing.T) {
	s := setupGraveyardTest()
	human, _ := newTestHuman()
	s.human = human
	action := interactive.ActionOption{
		Type:         interactive.ActionCastSpell,
		CardID:       uuid.New(),
		CardName:     "Return cards",
		NeedsTarget:  true,
		TargetType:   mage.TargetUpToNCardsInYourGraveyard(2),
		ValidTargets: []uuid.UUID{s.lastMsg.State.You.Graveyard[0].ID, s.lastMsg.State.You.Graveyard[1].ID},
	}
	s.enterTargetingMode(action.CardID, action.CardName, []interactive.ActionOption{action})
	cards, _ := s.graveyardSelectorCards()
	layout := s.zoneSelector.layout(1024, 768, len(cards))

	s.updateGraveyardSelector(1024, 768, selectorTap(layout.cardBounds(0)))
	s.updateGraveyardSelector(1024, 768, selectorTap(layout.selectBounds()))
	if len(s.selectedTargetIDs) != 1 {
		t.Fatalf("expected 1 selected target, got %v", s.selectedTargetIDs)
	}
	// An idle mouse sample after touch release must not unpin or overwrite the preview.
	s.updateGraveyardSelector(1024, 768, selectorInput{position: layout.cardBounds(1).Min.Add(image.Pt(1, 1))})
	s.updateGraveyardSelector(1024, 768, selectorTap(layout.selectBounds()))
	if len(s.selectedTargetIDs) != 0 {
		t.Fatalf("second tap on Deselect should remove the target, got %v", s.selectedTargetIDs)
	}

	s.updateGraveyardSelector(1024, 768, selectorClick(image.Rect(0, 0, 12, 12)))
	if !s.isViewingGraveyard() || s.targetingCardID != action.CardID {
		t.Fatal("clicking outside while targeting should keep the graveyard selector open")
	}
}

func TestGraveyardBrowserFooterClickDoesNotCloseAndEmptyGridUnpins(t *testing.T) {
	s := setupGraveyardTest()
	s.viewingGraveyard = s.self
	graveyard := make([]interactive.CardState, 40)
	graveyard[0] = interactive.CardState{ID: uuid.New(), Name: "Lightning Bolt"}
	graveyard[1] = interactive.CardState{ID: uuid.New(), Name: "Lightning Bolt"}
	for i := 2; i < len(graveyard); i++ {
		graveyard[i] = interactive.CardState{ID: uuid.New(), Name: fmt.Sprintf("Card %d", i)}
	}
	s.lastMsg.State.You.Graveyard = graveyard

	cards, _ := s.graveyardSelectorCards()
	layout := s.zoneSelector.layout(1024, 768, len(cards))
	previous, _ := duelPageButtonBounds(layout.centerX, 768)
	s.updateGraveyardSelector(1024, 768, selectorClick(previous))
	if !s.isViewingGraveyard() {
		t.Fatal("clicking the pagination footer on page 1 must not close the graveyard browser")
	}

	s.updateGraveyardSelector(1024, 768, selectorClick(layout.cardBounds(0)))
	if !s.zoneSelector.previewPinned {
		t.Fatal("clicking a grouped card should pin its preview for copy stepping")
	}
	emptyGridPoint := image.Rect(layout.previewBounds.Max.X+selectorMargin+2, layout.previewBounds.Max.Y-10, layout.previewBounds.Max.X+selectorMargin+12, layout.previewBounds.Max.Y-2)
	s.updateGraveyardSelector(1024, 768, selectorClick(emptyGridPoint))
	if s.zoneSelector.previewPinned || !s.isViewingGraveyard() {
		t.Fatal("clicking empty space in the grid should unpin preview without closing")
	}
}
