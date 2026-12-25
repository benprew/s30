package duel

import (
	"testing"
	"uuid"

	"github.com/benprew/mage-go/pkg/mage"
	"github.com/benprew/mage-go/pkg/mage/interactive"
)

func TestDoneButtonLabels(t *testing.T) {
	passOpt := []interactive.ActionOption{{Type: interactive.ActionPass}}
	attackerID := uuid.New()
	blockerID := uuid.New()

	tests := []struct {
		name          string
		screen        *DuelScreen
		wantPrimary   string
		wantSecondary string
		wantActive    bool
	}{
		{
			name: "waiting on opponent",
			screen: &DuelScreen{
				lastMsg: &interactive.GameMsg{
					State: &interactive.GameState{ActivePlayer: "Opponent", Step: stepPrecombatMain},
				},
			},
			wantPrimary:   "Done",
			wantSecondary: "Waiting...",
			wantActive:    false,
		},
		{
			name: "your precombat main",
			screen: &DuelScreen{
				lastMsg: &interactive.GameMsg{
					Options: passOpt,
					State:   &interactive.GameState{ActivePlayer: "You", Step: stepPrecombatMain},
				},
			},
			wantPrimary:   "Next",
			wantSecondary: "To Combat",
			wantActive:    true,
		},
		{
			name: "your postcombat main",
			screen: &DuelScreen{
				lastMsg: &interactive.GameMsg{
					Options: passOpt,
					State:   &interactive.GameState{ActivePlayer: "You", Step: "Postcombat Main"},
				},
			},
			wantPrimary:   "End Turn",
			wantSecondary: "Pass",
			wantActive:    true,
		},
		{
			name: "resolve stack item",
			screen: &DuelScreen{
				lastMsg: &interactive.GameMsg{
					Options: passOpt,
					State: &interactive.GameState{
						ActivePlayer: "You",
						Step:         stepPrecombatMain,
						StackItems:   []interactive.StackItemState{{Name: "Lightning Bolt"}},
					},
				},
			},
			wantPrimary:   "Resolve",
			wantSecondary: "Pass Priority",
			wantActive:    true,
		},
		{
			name: "opponent turn priority",
			screen: &DuelScreen{
				lastMsg: &interactive.GameMsg{
					Options: passOpt,
					State:   &interactive.GameState{ActivePlayer: "Opponent", Step: stepPrecombatMain},
				},
			},
			wantPrimary:   "Pass",
			wantSecondary: "Continue",
			wantActive:    true,
		},
		{
			name: "declare attackers with none selected",
			screen: &DuelScreen{
				lastMsg: &interactive.GameMsg{
					Prompt:  interactive.PromptDeclareAttackers,
					Options: passOpt,
					State:   &interactive.GameState{ActivePlayer: "You", Step: stepDeclareAttackers},
				},
			},
			wantPrimary:   "No Attacks",
			wantSecondary: "Skip Combat",
			wantActive:    true,
		},
		{
			name: "declare attackers with selected creatures",
			screen: &DuelScreen{
				pendingAttackers: map[uuid.UUID]bool{attackerID: true},
				lastMsg: &interactive.GameMsg{
					Prompt:  interactive.PromptDeclareAttackers,
					Options: passOpt,
					State:   &interactive.GameState{ActivePlayer: "You", Step: stepDeclareAttackers},
				},
			},
			wantPrimary:   "Attack (1)",
			wantSecondary: "Declare Attackers",
			wantActive:    true,
		},
		{
			name: "declare blockers with none selected",
			screen: &DuelScreen{
				lastMsg: &interactive.GameMsg{
					Prompt:  interactive.PromptDeclareBlockers,
					Options: passOpt,
					State:   &interactive.GameState{ActivePlayer: "Opponent", Step: stepDeclareBlockers},
				},
			},
			wantPrimary:   "No Blocks",
			wantSecondary: "Take Damage",
			wantActive:    true,
		},
		{
			name: "declare blockers with blocker assigned",
			screen: &DuelScreen{
				pendingBlockers: map[uuid.UUID]uuid.UUID{blockerID: attackerID},
				lastMsg: &interactive.GameMsg{
					Prompt:  interactive.PromptDeclareBlockers,
					Options: passOpt,
					State:   &interactive.GameState{ActivePlayer: "Opponent", Step: stepDeclareBlockers},
				},
			},
			wantPrimary:   "Block (1)",
			wantSecondary: "Confirm Blockers",
			wantActive:    true,
		},
		{
			name: "targeting without target cancels",
			screen: &DuelScreen{
				targetingCardID: uuid.New(),
				targetingAction: interactive.ActionOption{TargetType: mage.TargetCreature()},
			},
			wantPrimary:   "Cancel",
			wantSecondary: "Targeting",
			wantActive:    true,
		},
		{
			name: "targeting with target confirms",
			screen: &DuelScreen{
				targetingCardID:   uuid.New(),
				targetingAction:   interactive.ActionOption{TargetType: mage.TargetCreature()},
				selectedTargetIDs: []uuid.UUID{uuid.New()},
			},
			wantPrimary:   "Confirm",
			wantSecondary: "1 target",
			wantActive:    true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			primary, secondary := tc.screen.doneButtonLabels()
			if primary != tc.wantPrimary || secondary != tc.wantSecondary {
				t.Fatalf("doneButtonLabels() = (%q, %q), want (%q, %q)", primary, secondary, tc.wantPrimary, tc.wantSecondary)
			}
			if active := tc.screen.doneButtonActive(); active != tc.wantActive {
				t.Fatalf("doneButtonActive() = %t, want %t", active, tc.wantActive)
			}
		})
	}
}

func TestHandleClickDoneUsesLayoutRect(t *testing.T) {
	human, responses := newTestHuman()
	s := &DuelScreen{
		human:    human,
		self:     &duelPlayer{name: "You"},
		opponent: &duelPlayer{name: "Opponent"},
		lastMsg: &interactive.GameMsg{
			Options: []interactive.ActionOption{{Type: interactive.ActionPass}},
			State:   &interactive.GameState{ActivePlayer: "You", Step: stepPrecombatMain},
		},
	}
	s.syncLayout(1714)

	done := s.currentLayout().doneRect
	s.handleClick(done.Min.X+done.Dx()/2, done.Min.Y+done.Dy()/2)

	select {
	case got := <-responses:
		if got.Type != interactive.ActionPass {
			t.Fatalf("submitted action = %v, want ActionPass", got.Type)
		}
	default:
		t.Fatal("clicking doneRect must submit pass")
	}
}
