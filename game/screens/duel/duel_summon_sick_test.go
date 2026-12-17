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
	for _, tc := range []struct {
		name   string
		tapped bool
		want   image.Point
	}{
		{"untapped", false, pos.Add(image.Pt((fieldCardW-97)/2, (fieldCardH-97)/2))},
		{"tapped", true, pos.Add(image.Pt((fieldCardH-97)/2, (fieldCardW-97)/2))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			perm := interactive.PermanentState{SummonSick: true, Tapped: tc.tapped}
			gotIcon, gotPos, ok := s.summoningSicknessPlacement(perm, pos)
			if !ok || gotIcon != icon || gotPos != tc.want {
				t.Errorf("got icon %p at %v (visible=%t), want %p at %v", gotIcon, gotPos, ok, icon, tc.want)
			}
		})
	}

	if _, _, ok := s.summoningSicknessPlacement(interactive.PermanentState{}, pos); ok {
		t.Error("unexpected spiral when SummonSick is false")
	}
	s.summonSickIcon = nil
	if _, _, ok := s.summoningSicknessPlacement(interactive.PermanentState{SummonSick: true}, pos); ok {
		t.Error("unexpected spiral when the image is missing")
	}
}

func TestSummoningSicknessFromEngineSnapshot(t *testing.T) {
	s := &DuelScreen{summonSickIcon: ebiten.NewImage(97, 97)}
	for _, tc := range []struct {
		name string
		turn int
		want map[string]bool
	}{
		{"turn summoned", 1, map[string]bool{"Grizzly Bears": true, "Ball Lightning": false, "Sol Ring": false, "Forest": false}},
		{"after next untap", 3, map[string]bool{"Grizzly Bears": false}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := gametest.NewTestGame(t)
			for range 2 {
				g.AddCard(core.ZoneBattlefield, gametest.PlayerA, "Forest")
			}
			for range 4 {
				g.AddCard(core.ZoneBattlefield, gametest.PlayerA, "Mountain")
			}
			for _, name := range []string{"Grizzly Bears", "Ball Lightning", "Sol Ring"} {
				g.AddCard(core.ZoneHand, gametest.PlayerA, name)
				g.CastSpell(1, core.PrecombatMain, gametest.PlayerA, name)
			}
			g.StopAt(tc.turn, core.BeginCombat)
			g.Execute()

			visible := make(map[string]bool)
			for _, p := range interactive.SnapshotGameState(g.Game, 0).You.Battlefield {
				_, _, visible[p.Name] = s.summoningSicknessPlacement(p, image.Point{})
			}
			for name, want := range tc.want {
				if got, ok := visible[name]; !ok || got != want {
					t.Errorf("%s spiral visible = %t (present=%t), want %t", name, got, ok, want)
				}
			}
		})
	}
}
