package duel

import (
	"image"
	"testing"

	"github.com/benprew/mage-go/pkg/mage/core"
	"github.com/benprew/mage-go/pkg/mage/gametest"
	"github.com/benprew/mage-go/pkg/mage/interactive"
	"github.com/hajimehoshi/ebiten/v2"
)

func TestSummoningSicknessPlacement(t *testing.T) {
	icon := ebiten.NewImage(97, 97)
	s := &DuelScreen{summonSickIcon: icon}
	pos := image.Pt(100, 200)

	tests := []struct {
		name    string
		perm    interactive.PermanentState
		wantOK  bool
		wantPos image.Point
	}{
		{
			name: "untapped summon-sick creature",
			perm: interactive.PermanentState{
				IsCreature: true,
				SummonSick: true,
			},
			wantOK:  true,
			wantPos: image.Pt(pos.X+(fieldCardW-97)/2, pos.Y+(fieldCardH-97)/2),
		},
		{
			name: "tapped summon-sick creature",
			perm: interactive.PermanentState{
				IsCreature: true,
				SummonSick: true,
				Tapped:     true,
			},
			wantOK:  true,
			wantPos: image.Pt(pos.X+(fieldCardH-97)/2, pos.Y+(fieldCardW-97)/2),
		},
		{
			name: "creature no longer summon-sick",
			perm: interactive.PermanentState{
				IsCreature: true,
				SummonSick: false,
			},
			wantOK: false,
		},
		{
			name: "creature with haste",
			perm: interactive.PermanentState{
				IsCreature: true,
				SummonSick: true,
				Keywords:   []string{"Haste"},
			},
			wantOK: false,
		},
		{
			name: "non-creature permanent with SummonSick",
			perm: interactive.PermanentState{
				IsCreature: false,
				IsLand:     true,
				SummonSick: true,
			},
			wantOK: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotIcon, gotPos, gotOK := s.summoningSicknessPlacement(tc.perm, pos)
			if gotOK != tc.wantOK {
				t.Fatalf("summoningSicknessPlacement ok = %v, want %v", gotOK, tc.wantOK)
			}
			if !tc.wantOK {
				return
			}
			if gotIcon != icon {
				t.Fatal("summoningSicknessPlacement returned wrong icon")
			}
			if gotPos != tc.wantPos {
				t.Fatalf("summoningSicknessPlacement pos = %v, want %v", gotPos, tc.wantPos)
			}
		})
	}

	if _, _, ok := (&DuelScreen{}).summoningSicknessPlacement(interactive.PermanentState{
		IsCreature: true,
		SummonSick: true,
	}, pos); ok {
		t.Fatal("expected ok=false when summonSickIcon is nil")
	}
}

func TestSummoningSicknessFromEngineSnapshot(t *testing.T) {
	t.Run("turn summoned", func(t *testing.T) {
		g := gametest.NewTestGame(t)
		for range 2 {
			g.AddCard(core.ZoneBattlefield, gametest.PlayerA, "Forest")
		}
		for range 4 {
			g.AddCard(core.ZoneBattlefield, gametest.PlayerA, "Mountain")
		}
		g.AddCard(core.ZoneHand, gametest.PlayerA, "Grizzly Bears")
		g.AddCard(core.ZoneHand, gametest.PlayerA, "Ball Lightning")
		g.AddCard(core.ZoneHand, gametest.PlayerA, "Sol Ring")

		g.CastSpell(1, core.PrecombatMain, gametest.PlayerA, "Grizzly Bears")
		g.CastSpell(1, core.PrecombatMain, gametest.PlayerA, "Ball Lightning")
		g.CastSpell(1, core.PrecombatMain, gametest.PlayerA, "Sol Ring")
		g.StopAt(1, core.BeginCombat)
		g.Execute()

		snap := interactive.SnapshotGameState(g.Game, 0)
		byName := make(map[string]interactive.PermanentState, len(snap.You.Battlefield))
		for _, p := range snap.You.Battlefield {
			byName[p.Name] = p
		}

		if bears, ok := byName["Grizzly Bears"]; !ok || !shouldShowSummoningSickness(bears) {
			t.Fatalf("expected newly cast Grizzly Bears to show summoning sickness, got %+v (present=%v)", bears, ok)
		}
		if ball, ok := byName["Ball Lightning"]; !ok || shouldShowSummoningSickness(ball) {
			t.Fatalf("expected haste Ball Lightning not to show summoning sickness, got %+v (present=%v)", ball, ok)
		}
		if ring, ok := byName["Sol Ring"]; !ok || shouldShowSummoningSickness(ring) {
			t.Fatalf("expected non-creature Sol Ring not to show summoning sickness, got %+v (present=%v)", ring, ok)
		}
		if land, ok := byName["Forest"]; !ok || shouldShowSummoningSickness(land) {
			t.Fatalf("expected non-creature Forest not to show summoning sickness, got %+v (present=%v)", land, ok)
		}
	})

	t.Run("after next untap", func(t *testing.T) {
		g := gametest.NewTestGame(t)
		for range 2 {
			g.AddCard(core.ZoneBattlefield, gametest.PlayerA, "Forest")
		}
		g.AddCard(core.ZoneHand, gametest.PlayerA, "Grizzly Bears")
		g.CastSpell(1, core.PrecombatMain, gametest.PlayerA, "Grizzly Bears")
		g.StopAt(3, core.BeginCombat)
		g.Execute()

		snap := interactive.SnapshotGameState(g.Game, 0)
		for _, p := range snap.You.Battlefield {
			if p.Name == "Grizzly Bears" {
				if shouldShowSummoningSickness(p) {
					t.Fatalf("expected Grizzly Bears not to show summoning sickness after controller's untap, got %+v", p)
				}
				return
			}
		}
		t.Fatal("Grizzly Bears not found on battlefield at turn 3")
	})
}
