package duel

import (
	"testing"
	"uuid"

	"github.com/benprew/mage-go/pkg/mage"
	"github.com/benprew/mage-go/pkg/mage/interactive"
)

func TestXChoiceFiltersTargetsUsingEngineOptions(t *testing.T) {
	first, second := uuid.New(), uuid.New()
	action := interactive.ActionOption{
		Type:         interactive.ActionCastSpell,
		CardID:       uuid.New(),
		CardName:     "Test X spell",
		NeedsX:       true,
		MaxXValue:    6,
		NeedsTarget:  true,
		TargetType:   mage.TargetCreature(),
		ValidTargets: []uuid.UUID{first, second},
		XTargetOptions: []mage.SpellTargetOption{
			{XValue: 0, Candidates: [][]uuid.UUID{{first}}},
			{XValue: 4, Candidates: [][]uuid.UUID{{second}}},
		},
	}
	for _, tc := range []struct {
		name   string
		x      int
		target uuid.UUID
	}{
		{name: "zero X", x: 0, target: first},
		{name: "nonzero X", x: 4, target: second},
		{name: "X has no targets", x: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			human, responses := newTestHuman()
			s := &DuelScreen{human: human}
			s.enterXChoosingMode([]interactive.ActionOption{action})
			s.selectXValue(tc.x)
			if tc.target == uuid.Nil() {
				if len(s.targetingActions) != 0 {
					t.Fatalf("expected no targets at X=%d, got %v", tc.x, s.targetingActions)
				}
				return
			}
			if _, ok := s.targetingActions[tc.target]; !ok || len(s.targetingActions) != 1 {
				t.Fatalf("at X=%d, want only target %v, got %v", tc.x, tc.target, s.targetingActions)
			}
			s.selectTarget(tc.target)
			if !s.submitTargetingAction() {
				t.Fatal("could not confirm the offered target")
			}
			select {
			case got := <-responses:
				if got.CardID != action.CardID || got.XValue != tc.x || len(got.Targets) != 1 || got.Targets[0] != tc.target {
					t.Fatalf("unexpected cast action: %+v", got)
				}
			default:
				t.Fatal("target confirmation did not submit the cast")
			}
		})
	}
}

func TestStandardXSpellRetainsValidTargets(t *testing.T) {
	creatureID := uuid.New()
	action := interactive.ActionOption{
		Type:         interactive.ActionCastSpell,
		CardID:       uuid.New(),
		CardName:     "Test X spell",
		NeedsX:       true,
		MaxXValue:    5,
		NeedsTarget:  true,
		TargetType:   mage.TargetCreature(),
		ValidTargets: []uuid.UUID{creatureID},
	}

	s := &DuelScreen{
		cardActions: map[uuid.UUID][]interactive.ActionOption{action.CardID: {action}},
	}
	s.performCardAction(action.CardID, action.CardName)
	if !s.isChoosingX() {
		t.Fatal("a standard X spell must ask for X")
	}
	s.selectXValue(5)
	if _, ok := s.targetingActions[creatureID]; !ok {
		t.Fatal("expected creature to be targetable for standard X spell")
	}
}

func TestXTargetSelectionUsesEngineValues(t *testing.T) {
	first, second := uuid.New(), uuid.New()
	action := interactive.ActionOption{
		Type:         interactive.ActionCastSpell,
		CardID:       uuid.New(),
		CardName:     "Test X spell",
		NeedsX:       true,
		MaxXValue:    4,
		NeedsTarget:  true,
		TargetType:   mage.TargetCreature(),
		ValidTargets: []uuid.UUID{first, second},
		XTargetOptions: []mage.SpellTargetOption{
			{XValue: 0, Candidates: [][]uuid.UUID{{first}}},
			{XValue: 4, Candidates: [][]uuid.UUID{{second}}},
		},
	}
	for _, tc := range []struct {
		name   string
		target uuid.UUID
		x      int
	}{
		{name: "target fixes X to zero", target: first, x: 0},
		{name: "target fixes X to a nonzero value", target: second, x: 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			human, responses := newTestHuman()
			s := &DuelScreen{
				human:       human,
				cardActions: map[uuid.UUID][]interactive.ActionOption{action.CardID: {action}},
			}
			s.performCardAction(action.CardID, action.CardName)
			if s.isChoosingX() || s.targetingCardID != action.CardID {
				t.Fatal("targeting must open when each target determines X")
			}
			if len(s.targetingActions) != len(action.ValidTargets) {
				t.Fatalf("expected both targets to be selectable, got %v", s.targetingActions)
			}
			select {
			case got := <-responses:
				t.Fatalf("cast submitted before target confirmation: %+v", got)
			default:
			}
			s.selectTarget(tc.target)
			if !s.submitTargetingAction() {
				t.Fatal("could not confirm the offered target")
			}
			select {
			case got := <-responses:
				if got.Type != action.Type || got.CardID != action.CardID || got.XValue != tc.x || len(got.Targets) != 1 || got.Targets[0] != tc.target {
					t.Fatalf("unexpected cast action: %+v", got)
				}
			default:
				t.Fatal("target confirmation did not submit the cast")
			}
		})
	}
}

func TestXTargetSelectionPromptsForAmbiguousX(t *testing.T) {
	human, responses := newTestHuman()
	firstID, secondID := uuid.New(), uuid.New()
	action := interactive.ActionOption{
		Type:         interactive.ActionCastSpell,
		CardID:       uuid.New(),
		CardName:     "Test removal",
		NeedsX:       true,
		MaxXValue:    4,
		NeedsTarget:  true,
		TargetType:   mage.TargetCreature(),
		ValidTargets: []uuid.UUID{firstID, secondID},
		XTargetOptions: []mage.SpellTargetOption{
			{XValue: 2, Candidates: [][]uuid.UUID{{firstID}}},
			{XValue: 3, Candidates: [][]uuid.UUID{{firstID}}},
			{XValue: 4, Candidates: [][]uuid.UUID{{secondID}}},
		},
	}
	s := &DuelScreen{
		human:       human,
		cardActions: map[uuid.UUID][]interactive.ActionOption{action.CardID: {action}},
	}
	s.performCardAction(action.CardID, action.CardName)
	if !s.isChoosingX() {
		t.Fatal("multiple X values for one target require an X choice")
	}
	s.selectXValue(3)
	if len(s.targetingActions) != 1 {
		t.Fatalf("targets = %v, want only the target legal for X=3", s.targetingActions)
	}
	if _, ok := s.targetingActions[firstID]; !ok {
		t.Fatal("the engine target for X=3 must be selectable")
	}
	if len(action.ValidTargets) != 2 || len(s.cardActions[action.CardID][0].ValidTargets) != 2 {
		t.Fatal("X selection changed the available action")
	}
	s.selectTarget(firstID)
	if !s.submitTargetingAction() {
		t.Fatal("target selection must submit the spell")
	}
	select {
	case got := <-responses:
		if got.XValue != 3 {
			t.Fatalf("X = %d, want the chosen value 3", got.XValue)
		}
	default:
		t.Fatal("missing cast action")
	}
}
