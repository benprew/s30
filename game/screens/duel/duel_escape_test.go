package duel

import (
	"testing"
	"uuid"

	"github.com/benprew/mage-go/pkg/mage/interactive"
)

func TestDuelEscapeWithoutOverlayRequestsConcede(t *testing.T) {
	s := &DuelScreen{}

	s.handleEscape()

	if !s.concedeConfirm {
		t.Fatal("escape should request confirmation before conceding")
	}
	if s.viewingGraveyard != nil {
		t.Fatal("escape should not open graveyard view")
	}
	if s.isChoosingAbility() {
		t.Fatal("escape should not enter ability choosing mode")
	}
	if s.isChoosingX() {
		t.Fatal("escape should not enter X choosing mode")
	}
	if s.targetingCardID != uuid.Nil() {
		t.Fatal("escape should not enter targeting mode")
	}
}

func TestDuelEscapeCancelsConcedeConfirmation(t *testing.T) {
	s := &DuelScreen{concedeConfirm: true}

	s.handleEscape()

	if s.concedeConfirm {
		t.Fatal("escape should cancel the concede confirmation")
	}
}

func TestDuelCannotConcedeAfterGameOver(t *testing.T) {
	s := &DuelScreen{lastMsg: &interactive.GameMsg{GameOver: true}}

	if s.canConcede() {
		t.Fatal("concede should be unavailable after the duel ends")
	}
}

func TestDuelEscapeClosesActiveOverlay(t *testing.T) {
	t.Run("graveyard", func(t *testing.T) {
		s := &DuelScreen{viewingGraveyard: &duelPlayer{name: "You"}}
		s.handleEscape()
		if s.viewingGraveyard != nil {
			t.Fatal("escape should close graveyard view")
		}
	})

	t.Run("all graveyards", func(t *testing.T) {
		s := &DuelScreen{viewingAllGraveyards: true}
		s.handleEscape()
		if s.isViewingGraveyard() {
			t.Fatal("escape should close all-graveyards view")
		}
	})

	t.Run("graveyard targeting", func(t *testing.T) {
		s := &DuelScreen{
			targetingCardID:    uuid.New(),
			targetingActions:   map[uuid.UUID]interactive.ActionOption{uuid.New(): {}},
			selectedTargetIDs:  []uuid.UUID{uuid.New()},
			viewingGraveyard:   &duelPlayer{name: "You"},
			selectingGraveyard: true,
		}
		s.handleEscape()
		if s.isViewingGraveyard() || s.targetingCardID != uuid.Nil() || len(s.selectedTargetIDs) != 0 {
			t.Fatal("escape while targeting in graveyard should cancel targeting directly")
		}
	})

	t.Run("ability chooser", func(t *testing.T) {
		s := &DuelScreen{abilityChoosingActions: []interactive.ActionOption{{CardName: "Test"}}}
		s.handleEscape()
		if s.isChoosingAbility() {
			t.Fatal("escape should close ability chooser")
		}
	})

	t.Run("x chooser", func(t *testing.T) {
		s := &DuelScreen{xChoosingActions: []interactive.ActionOption{{CardName: "Fireball"}}}
		s.handleEscape()
		if s.isChoosingX() {
			t.Fatal("escape should close X chooser")
		}
	})

	t.Run("selected target", func(t *testing.T) {
		targetingID := uuid.New()
		s := &DuelScreen{
			targetingCardID:   targetingID,
			targetingActions:  map[uuid.UUID]interactive.ActionOption{uuid.New(): {}},
			selectedTargetIDs: []uuid.UUID{uuid.New()},
		}
		s.handleEscape()
		if s.targetingCardID != targetingID {
			t.Fatal("escape should keep targeting mode when only clearing the selected target")
		}
		if len(s.selectedTargetIDs) != 0 {
			t.Fatal("escape should clear selected target")
		}
	})

	t.Run("targeting", func(t *testing.T) {
		s := &DuelScreen{
			targetingCardID:  uuid.New(),
			targetingActions: map[uuid.UUID]interactive.ActionOption{uuid.New(): {}},
		}
		s.handleEscape()
		if s.targetingCardID != uuid.Nil() {
			t.Fatal("escape should close targeting mode")
		}
		if s.targetingActions != nil {
			t.Fatal("escape should clear targeting actions")
		}
	})
}
