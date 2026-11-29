package duel

import (
	"slices"
	"testing"
	"uuid"

	"github.com/benprew/mage-go/pkg/mage"
	"github.com/benprew/mage-go/pkg/mage/interactive"
	"github.com/hajimehoshi/ebiten/v2"
)

func TestXSpellChoosesTargetsBeforeXWhenLimitsDependOnTargetCount(t *testing.T) {
	for _, tc := range []struct {
		name        string
		limits      []int
		targetCount int
		wantMaxX    int
		cancel      bool
	}{
		{name: "two targets use the second X limit", limits: []int{5, 4, 3}, targetCount: 2, wantMaxX: 4},
		{name: "cannot select more targets than the engine allows", limits: []int{1, 0}, targetCount: 2, wantMaxX: 0},
		{name: "zero targets use the first X limit", limits: []int{1, 0}, targetCount: 0, wantMaxX: 1},
		{name: "cancel at the X chooser", limits: []int{5, 4, 3}, targetCount: 2, wantMaxX: 4, cancel: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			human, responses := newTestHuman()
			targets := []uuid.UUID{uuid.New(), uuid.New(), uuid.New()}
			action := interactive.ActionOption{
				Type:              interactive.ActionCastSpell,
				CardID:            uuid.New(),
				CardName:          "Test X spell",
				NeedsX:            true,
				MaxXByTargetCount: tc.limits,
				NeedsTarget:       true,
				TargetType:        mage.TargetUpToNCreatures(len(targets)),
				ValidTargets:      targets,
			}
			s := &DuelScreen{
				human:       human,
				cardActions: map[uuid.UUID][]interactive.ActionOption{action.CardID: {action}},
				doneBtn:     [3]*ebiten.Image{ebiten.NewImage(10, 10)},
			}

			s.performCardAction(action.CardID, action.CardName)
			if s.isChoosingX() || s.targetingCardID != action.CardID {
				t.Fatal("targeting must open before the X chooser")
			}
			if minimum, maximum := s.targetBounds(); minimum != 0 || maximum != len(tc.limits) {
				t.Fatalf("target bounds = %d–%d, want 0–%d", minimum, maximum, len(tc.limits))
			}
			selected := targets[:tc.targetCount]
			for _, target := range selected {
				s.selectTarget(target)
			}
			if tc.targetCount == len(tc.limits) && tc.targetCount < len(targets) {
				s.selectTarget(targets[tc.targetCount])
			}
			if !slices.Equal(s.selectedTargetIDs, selected) {
				t.Fatalf("selected targets %v, want %v", s.selectedTargetIDs, selected)
			}

			s.updateTargetingMouse(duelBoardX+2, duelMsgY, true, 1024)
			if !s.isChoosingX() || s.targetingCardID != uuid.Nil() || s.xMaxValue != tc.wantMaxX {
				t.Fatalf("Done must open the X chooser with max X=%d, got %d", tc.wantMaxX, s.xMaxValue)
			}
			select {
			case got := <-responses:
				t.Fatalf("cast submitted before X confirmation: %+v", got)
			default:
			}
			if tc.cancel {
				s.handleEscape()
				if s.isChoosingX() {
					t.Fatal("Escape must close the X chooser")
				}
				select {
				case got := <-responses:
					t.Fatalf("Escape submitted a cast: %+v", got)
				default:
				}
				return
			}

			s.selectXValue(tc.wantMaxX)
			select {
			case got := <-responses:
				if got.Type != action.Type || got.CardID != action.CardID || got.XValue != tc.wantMaxX || !slices.Equal(got.Targets, selected) {
					t.Fatalf("unexpected cast action: %+v", got)
				}
			default:
				t.Fatal("X confirmation did not submit the cast")
			}
		})
	}
}

func TestEscapeCancelsTargetingBeforeX(t *testing.T) {
	human, responses := newTestHuman()
	target := uuid.New()
	action := interactive.ActionOption{
		Type:              interactive.ActionCastSpell,
		CardID:            uuid.New(),
		CardName:          "Test X spell",
		NeedsX:            true,
		MaxXByTargetCount: []int{5},
		NeedsTarget:       true,
		TargetType:        mage.TargetUpToNCreatures(1),
		ValidTargets:      []uuid.UUID{target},
	}
	s := &DuelScreen{
		human:       human,
		cardActions: map[uuid.UUID][]interactive.ActionOption{action.CardID: {action}},
	}
	s.performCardAction(action.CardID, action.CardName)
	s.selectTarget(target)
	s.handleEscape()
	if len(s.selectedTargetIDs) != 0 || s.targetingCardID != action.CardID {
		t.Fatal("the first Escape must clear the selection and keep targeting open")
	}
	s.handleEscape()
	if s.targetingCardID != uuid.Nil() || s.isChoosingX() {
		t.Fatal("the second Escape must cancel the cast")
	}
	select {
	case got := <-responses:
		t.Fatalf("Escape submitted a cast: %+v", got)
	default:
	}
}
