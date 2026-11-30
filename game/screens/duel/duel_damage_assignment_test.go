package duel

import (
	"image"
	"testing"
	"time"
	"uuid"

	"github.com/benprew/mage-go/pkg/mage"
	"github.com/benprew/mage-go/pkg/mage/core"
	"github.com/benprew/mage-go/pkg/mage/interactive"
	"github.com/benprew/mage-go/pkg/mage/interactive/ai"
)

func TestPlayerDamageControlsClearBattlefieldOnBothSides(t *testing.T) {
	self := &duelPlayer{name: "You"}
	opponent := &duelPlayer{name: "Opponent"}
	s := &DuelScreen{self: self, opponent: opponent, cardPositions: make(map[uuid.UUID]image.Point)}
	for _, dp := range []*duelPlayer{self, opponent} {
		t.Run(dp.name, func(t *testing.T) {
			playerID := uuid.New()
			perms := []interactive.PermanentState{
				{ID: uuid.New(), IsCreature: true},
				{ID: uuid.New(), IsCreature: true},
				{ID: uuid.New(), IsLand: true, Tapped: true},
			}
			ps := interactive.PlayerState{ID: playerID, Battlefield: perms}
			state := &interactive.GameState{}
			if dp == self {
				state.You = ps
			} else {
				state.Opponent = ps
			}
			s.lastMsg = &interactive.GameMsg{Prompt: interactive.PromptAssignDamage, State: state}
			s.damageAssignment = map[uuid.UUID]int{playerID: 1, perms[0].ID: 1, perms[1].ID: 2}

			minus, plus := damageControlBounds(s.playerDamageControlPos(dp))
			for _, row := range allPermRows {
				rowPerms := s.fieldPerms(&ps, row)
				layout := s.fieldRowLayout(dp, row, rowPerms)
				for i, perm := range rowPerms {
					pos := layout.position(i)
					s.cardPositions[perm.ID] = pos
					if bounds := fieldPermanentBounds(perm, pos); bounds.Overlaps(minus) || bounds.Overlaps(plus) {
						t.Fatalf("damage controls %v and %v overlap card bounds %v", minus, plus, bounds)
					}
				}
			}
			point := plus.Min.Add(image.Pt(plus.Dx()/2, plus.Dy()/2))
			if got, delta := s.damageControlAt(point.X, point.Y); got != playerID || delta != 1 {
				t.Fatalf("player plus button selected %v with delta %d", got, delta)
			}
		})
	}
}

func TestSuggestedDamageAssignmentKillsMostBlockers(t *testing.T) {
	blockerA := interactive.PermanentState{ID: uuid.New(), Toughness: 3, Damage: 1}
	blockerB := interactive.PermanentState{ID: uuid.New(), Toughness: 2}
	blockerC := interactive.PermanentState{ID: uuid.New(), Toughness: 4}

	got := ai.SuggestedCombatDamage([]interactive.PermanentState{blockerA, blockerB, blockerC}, 5)

	if got[blockerA.ID] != 2 || got[blockerB.ID] != 2 || got[blockerC.ID] != 1 {
		t.Fatalf("assignment = %v, want 2/2/1", got)
	}
}

func TestSuggestedDamageAssignmentIncludesZeroDamageBlockers(t *testing.T) {
	pumped := interactive.PermanentState{ID: uuid.New(), Toughness: 3}
	unpumped := interactive.PermanentState{ID: uuid.New(), Toughness: 1}

	got := ai.SuggestedCombatDamage([]interactive.PermanentState{pumped, unpumped}, 2)

	if _, ok := got[unpumped.ID]; !ok {
		t.Fatalf("assignment = %v, want unpumped blocker present so it has damage controls", got)
	}
	if got[pumped.ID] != 2 || got[unpumped.ID] != 0 {
		t.Fatalf("assignment = %v, want pumped=2 unpumped=0", got)
	}
}

func TestCombatDamageAutomaticallyAssignsLethalToAllBlockers(t *testing.T) {
	trample := mage.WithKeyword(core.Trample)
	for _, tc := range []struct {
		name         string
		power        int
		keywords     []mage.CardOption
		markedDamage int
		wantLife     int
	}{
		{name: "trample", power: 7, keywords: []mage.CardOption{trample}, wantLife: 2},
		{name: "without trample", power: 7, wantLife: 6},
		{name: "marked damage", power: 2, markedDamage: 1, wantLife: 6},
		{name: "deathtouch", power: 2, keywords: []mage.CardOption{trample, mage.WithKeyword(core.Deathtouch)}, wantLife: 6},
	} {
		t.Run(tc.name, func(t *testing.T) {
			human := interactive.NewHumanPlayer("You")
			opponent := mage.NewBasePlayer("Opponent")
			opponent.SetLife(12)
			g := mage.NewGame(human, opponent)
			attacker := g.PutOnBattlefield(mage.NewCreature("Ball Lightning", "{R}{R}{R}", tc.power, 2, tc.keywords...), human.PlayerID())
			unblocked := g.PutOnBattlefield(mage.NewCreature("Shivan Dragon", "{4}{R}{R}", 6, 6), human.PlayerID())
			first := g.PutOnBattlefield(mage.NewCreature("Scathe Zombies", "{2}{B}", 2, 2), opponent.PlayerID())
			second := g.PutOnBattlefield(mage.NewCreature("El-Hajjâj", "{1}{B}{B}", 1, 1), opponent.PlayerID())
			first.Damage = tc.markedDamage
			combat := g.GetCombat()
			combat.AddAttacker(attacker.ID(), opponent.PlayerID())
			combat.AddAttacker(unblocked.ID(), opponent.PlayerID())
			combat.AddBlocker(first.ID(), attacker.ID())
			combat.AddBlocker(second.ID(), attacker.ID())

			s := &DuelScreen{human: human, self: &duelPlayer{name: "You"}, opponent: &duelPlayer{name: "Opponent"}}
			resolved := make(chan struct{})
			go func() {
				g.ExecuteCombatDamage()
				close(resolved)
			}()
			t.Cleanup(func() {
				select {
				case <-resolved:
				case human.FromTUI() <- interactive.PriorityAction{Type: interactive.ActionAssignCombatDamage}:
				}
			})

			select {
			case msg := <-human.ToTUI():
				s.applyGameMsg(msg)
			case <-time.After(time.Second):
				t.Fatal("combat damage prompt did not arrive")
			}
			if _, _, err := s.Update(1024, 768, 1); err != nil {
				t.Fatal(err)
			}
			if s.humanHasPriority() || len(s.damageAssignment) != 0 {
				t.Fatal("combat damage still asks for input")
			}
			select {
			case <-resolved:
			case <-time.After(time.Second):
				t.Fatal("combat damage did not resolve automatically")
			}
			if opponent.Life() != tc.wantLife {
				t.Errorf("opponent life = %d, want %d", opponent.Life(), tc.wantLife)
			}
			if g.FindPermanent(first.ID()) != nil || g.FindPermanent(second.ID()) != nil {
				t.Error("both blockers should die")
			}
		})
	}
}

func TestCombatDamageKeepsControlsWhenDamageIsShort(t *testing.T) {
	human, fromTUI := newTestHuman()
	s := &DuelScreen{human: human, self: &duelPlayer{name: "You"}, opponent: &duelPlayer{name: "Opponent"}}
	attacker := interactive.PermanentState{ID: uuid.New(), Keywords: []string{core.Trample.String()}}
	first := interactive.PermanentState{ID: uuid.New(), Toughness: 2}
	second := interactive.PermanentState{ID: uuid.New(), Toughness: 2}
	s.applyGameMsg(interactive.GameMsg{
		Prompt: interactive.PromptAssignCombatDamage,
		State: &interactive.GameState{
			You:      interactive.PlayerState{Battlefield: []interactive.PermanentState{attacker}},
			Opponent: interactive.PlayerState{Battlefield: []interactive.PermanentState{first, second}},
		},
		Options: []interactive.ActionOption{{
			PermanentID:  attacker.ID,
			MaxXValue:    2,
			ValidTargets: []uuid.UUID{first.ID, second.ID},
		}},
	})
	if _, _, err := s.Update(1024, 768, 1); err != nil {
		t.Fatal(err)
	}
	if !s.humanHasPriority() || len(s.damageAssignment) != 2 {
		t.Fatal("expected controls for both blockers")
	}
	select {
	case action := <-fromTUI:
		t.Fatalf("combat damage sent before confirmation: %+v", action)
	default:
	}

	s.increaseAssignedDamage(second.ID)
	s.increaseAssignedDamage(second.ID)
	s.submitPendingAndPass()
	select {
	case action := <-fromTUI:
		if action.Type != interactive.ActionAssignCombatDamage || len(action.Damage) != 1 || action.Damage[second.ID] != 2 {
			t.Errorf("combat damage = %+v, want 2 damage to the second blocker", action)
		}
	default:
		t.Fatal("combat damage was not sent on confirmation")
	}
}

func TestDamageAssignmentControlsMoveDamageBetweenBlockers(t *testing.T) {
	blockerA := uuid.New()
	blockerB := uuid.New()
	s := &DuelScreen{
		lastMsg: &interactive.GameMsg{Options: []interactive.ActionOption{{ValidTargets: []uuid.UUID{blockerA, blockerB}}}},
		damageAssignment: map[uuid.UUID]int{
			blockerA: 2,
			blockerB: 1,
		},
	}

	s.increaseAssignedDamage(blockerB)
	if s.damageAssignment[blockerA] != 1 || s.damageAssignment[blockerB] != 2 {
		t.Fatalf("after increase = %v, want A=1 B=2", s.damageAssignment)
	}

	s.decreaseAssignedDamage(blockerB)
	if s.damageAssignment[blockerA] != 2 || s.damageAssignment[blockerB] != 1 {
		t.Fatalf("after decrease = %v, want A=2 B=1", s.damageAssignment)
	}
}

func TestSubmitDamageAssignmentSendsAction(t *testing.T) {
	fromTUI := make(chan interactive.PriorityAction, 1)
	human := interactive.NewHumanPlayerWithChannels("You", make(chan interactive.GameMsg, 1), fromTUI, nil, nil)
	blockerA := uuid.New()
	blockerB := uuid.New()
	s := &DuelScreen{
		human: human,
		lastMsg: &interactive.GameMsg{
			Prompt: interactive.PromptAssignCombatDamage,
		},
		damageAssignment: map[uuid.UUID]int{
			blockerA: 2,
			blockerB: 1,
		},
	}

	s.submitPendingAndPass()

	action := <-fromTUI
	if action.Type != interactive.ActionAssignCombatDamage {
		t.Fatalf("action.Type = %v, want ActionAssignCombatDamage", action.Type)
	}
	if action.Damage[blockerA] != 2 || action.Damage[blockerB] != 1 {
		t.Fatalf("damage = %v, want A=2 B=1", action.Damage)
	}
}

func TestDamageAssignmentOrderPutsLethalBlockersFirst(t *testing.T) {
	blockerA := interactive.PermanentState{ID: uuid.New(), Toughness: 3}
	blockerB := interactive.PermanentState{ID: uuid.New(), Toughness: 2}
	blockerC := interactive.PermanentState{ID: uuid.New(), Toughness: 4}
	s := &DuelScreen{
		lastMsg: &interactive.GameMsg{
			State: &interactive.GameState{
				Opponent: interactive.PlayerState{
					Battlefield: []interactive.PermanentState{blockerA, blockerB, blockerC},
				},
			},
			Options: []interactive.ActionOption{{
				ValidTargets: []uuid.UUID{blockerA.ID, blockerB.ID, blockerC.ID},
			}},
		},
		damageAssignment: map[uuid.UUID]int{
			blockerA.ID: 1,
			blockerB.ID: 2,
			blockerC.ID: 2,
		},
	}

	order := s.damageAssignmentOrder()
	if order[0] != blockerB.ID {
		t.Fatalf("order[0] = %v, want lethal blocker %v first", order[0], blockerB.ID)
	}
}

func TestSuggestedDividedDamageAssignmentRequiresAtLeastOnePerTarget(t *testing.T) {
	t1 := uuid.New()
	t2 := uuid.New()
	s := &DuelScreen{}

	got := suggestedDividedDamageAssignment([]uuid.UUID{t1, t2}, 4, s)
	if got[t1] < 1 || got[t2] < 1 {
		t.Fatalf("expected each target to have at least 1 damage, got %v", got)
	}
	if got[t1]+got[t2] != 4 {
		t.Fatalf("expected sum 4, got %v", got)
	}
}

func TestDividedDamageControlsCannotDropBelowOne(t *testing.T) {
	t1 := uuid.New()
	t2 := uuid.New()
	s := &DuelScreen{
		lastMsg: &interactive.GameMsg{
			Prompt:  interactive.PromptAssignDamage,
			Options: []interactive.ActionOption{{ValidTargets: []uuid.UUID{t1, t2}}},
		},
		damageAssignment: map[uuid.UUID]int{
			t1: 3,
			t2: 1,
		},
	}

	// Decreasing t2 when it has 1 should be a no-op under CR 601.2d
	s.decreaseAssignedDamage(t2)
	if s.damageAssignment[t2] != 1 || s.damageAssignment[t1] != 3 {
		t.Fatalf("target dropped below 1: %v", s.damageAssignment)
	}

	// Decreasing t1 from 3 to 2 should increase t2 from 1 to 2
	s.decreaseAssignedDamage(t1)
	if s.damageAssignment[t1] != 2 || s.damageAssignment[t2] != 2 {
		t.Fatalf("expected 2/2, got %v", s.damageAssignment)
	}
}

func TestDividedDamageControlsUsePromptOrder(t *testing.T) {
	first, second, third := uuid.New(), uuid.New(), uuid.New()
	s := &DuelScreen{
		lastMsg: &interactive.GameMsg{
			Prompt:  interactive.PromptAssignDamage,
			Options: []interactive.ActionOption{{ValidTargets: []uuid.UUID{first, second, third}}},
		},
	}
	for range 32 {
		s.damageAssignment = map[uuid.UUID]int{first: 2, second: 2, third: 1}
		s.increaseAssignedDamage(third)
		if s.damageAssignment[first] != 1 || s.damageAssignment[second] != 2 || s.damageAssignment[third] != 2 {
			t.Fatalf("increase used the wrong donor: %v", s.damageAssignment)
		}
		s.decreaseAssignedDamage(third)
		if s.damageAssignment[first] != 2 || s.damageAssignment[second] != 2 || s.damageAssignment[third] != 1 {
			t.Fatalf("decrease used the wrong recipient: %v", s.damageAssignment)
		}
	}
}

func TestSubmitDividedDamageAssignmentSendsAction(t *testing.T) {
	fromTUI := make(chan interactive.PriorityAction, 1)
	human := interactive.NewHumanPlayerWithChannels("You", make(chan interactive.GameMsg, 1), fromTUI, nil, nil)
	t1 := uuid.New()
	t2 := uuid.New()
	s := &DuelScreen{
		human: human,
		lastMsg: &interactive.GameMsg{
			Prompt:  interactive.PromptAssignDamage,
			Options: []interactive.ActionOption{{ValidTargets: []uuid.UUID{t1, t2}}},
			State: &interactive.GameState{
				Opponent: interactive.PlayerState{Battlefield: []interactive.PermanentState{{ID: t1, Toughness: 2}}},
			},
		},
		damageAssignment: map[uuid.UUID]int{
			t1: 2,
			t2: 2,
		},
	}

	s.submitPendingAndPass()

	action := <-fromTUI
	if action.Type != interactive.ActionAssignDamage {
		t.Fatalf("action.Type = %v, want ActionAssignDamage", action.Type)
	}
	if action.Damage[t1] != 2 || action.Damage[t2] != 2 {
		t.Fatalf("damage = %v, want t1=2 t2=2", action.Damage)
	}
	if len(action.DamageOrder) != 0 {
		t.Fatalf("divided damage action includes combat damage order %v", action.DamageOrder)
	}
}
