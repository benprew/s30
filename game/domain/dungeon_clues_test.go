package domain

import (
	"image"
	"math/rand"
	"strings"
	"testing"
)

func TestPopulateDungeonCluesFillsAllThreeClues(t *testing.T) {
	enchantment := &Card{CardName: "Crusade"}
	d := &Dungeon{
		Name:        "Whispering Crypt",
		Difficulty:  DungeonDifficultyHard,
		Color:       ColorBlack,
		Enchantment: enchantment,
		MapTile:     image.Pt(10, 12),
	}

	PopulateDungeonClues(d, "Azar Haven", "North")

	if d.Clues[ClueLocation].Type != ClueLocation || d.Clues[ClueLocation].Text != "North of Azar Haven." {
		t.Errorf("location clue = %+v, want North of Azar Haven.", d.Clues[ClueLocation])
	}
	if d.Clues[CluePopulation].Type != CluePopulation || d.Clues[CluePopulation].Text != "Contains large black creatures." {
		t.Errorf("population clue = %+v, want Contains large black creatures.", d.Clues[CluePopulation])
	}
	if d.Clues[ClueEffect].Type != ClueEffect || d.Clues[ClueEffect].Text != "Crusade permanently in effect." {
		t.Errorf("effect clue = %+v, want Crusade permanently in effect.", d.Clues[ClueEffect])
	}
	if d.HasAnyClue() {
		t.Error("new clues must start unrevealed")
	}
}

func TestPopulateDungeonCluesPreservesRevealedState(t *testing.T) {
	d := &Dungeon{
		Difficulty: DungeonDifficultyEasy,
		Color:      ColorWhite,
		MapTile:    image.Pt(4, 5),
		Clues: [3]DungeonClue{
			{Type: ClueLocation, Revealed: true},
		},
	}

	PopulateDungeonClues(d, "Sharmal Keep", "East")

	if !d.Clues[ClueLocation].Revealed {
		t.Error("expected location clue to remain revealed")
	}
	if d.Clues[CluePopulation].Revealed {
		t.Error("expected population clue to stay unrevealed")
	}
	if !strings.Contains(d.Clues[ClueLocation].Text, "East of Sharmal Keep") {
		t.Errorf("unexpected location text: %q", d.Clues[ClueLocation].Text)
	}
}

func TestRevealNextClueRevealsDistinctCluesUntilComplete(t *testing.T) {
	d := &Dungeon{Difficulty: DungeonDifficultyMedium, Color: ColorRed}
	PopulateDungeonClues(d, "Bakur Spire", "West")
	rng := rand.New(rand.NewSource(7))

	seen := map[ClueType]bool{}
	wantOrdinals := []string{"first clue", "second clue", "third clue"}
	for i := range 3 {
		if got := d.NextClueOrdinal(); got != wantOrdinals[i] {
			t.Fatalf("step %d ordinal = %q, want %q", i, got, wantOrdinals[i])
		}
		clue, count := d.RevealNextClue(rng)
		if clue == nil {
			t.Fatalf("step %d returned nil clue", i)
		}
		if count != i+1 {
			t.Fatalf("step %d count = %d, want %d", i, count, i+1)
		}
		if seen[clue.Type] {
			t.Fatalf("clue type %v revealed twice", clue.Type)
		}
		seen[clue.Type] = true
	}

	if !d.AllCluesRevealed() {
		t.Error("expected AllCluesRevealed to be true")
	}
	if clue, count := d.RevealNextClue(rng); clue != nil || count != 3 {
		t.Errorf("fourth reveal = (%v, %d), want (nil, 3)", clue, count)
	}
}

func TestDungeonVisibilityRules(t *testing.T) {
	d := &Dungeon{Name: "Sunken Vault", Difficulty: DungeonDifficultyEasy, Color: ColorBlue}
	PopulateDungeonClues(d, "Talrand Mere", "South")

	if d.IsVisibleOnOverworld() {
		t.Error("dungeon with no clues must stay hidden on overworld")
	}
	if d.IsVisibleOnMiniMap() {
		t.Error("dungeon with no clues must stay hidden on minimap")
	}

	d.RevealClue(CluePopulation)
	if !d.IsVisibleOnOverworld() {
		t.Error("dungeon with any clue must appear on overworld")
	}
	if d.IsVisibleOnMiniMap() {
		t.Error("dungeon without location clue must stay hidden on minimap")
	}

	d.RevealClue(ClueLocation)
	if !d.IsVisibleOnMiniMap() {
		t.Error("dungeon with location clue must appear on minimap")
	}

	d.Cleared = true
	if d.IsVisibleOnOverworld() {
		t.Error("cleared dungeon must hide on overworld")
	}
	if !d.IsVisibleOnMiniMap() {
		t.Error("cleared dungeon with location clue stays visible on minimap")
	}
}

func TestCollectRewardMarksDungeonClearedWhenLastRestrictedChestTaken(t *testing.T) {
	lotus := &Card{CardName: "Black Lotus"}
	mox := &Card{CardName: "Mox Jet"}
	d := &Dungeon{
		RestrictedCards: []*Card{lotus, mox},
		Grid: [][]DungeonTile{{
			{Type: DungeonTileTreasure, Reward: &DungeonReward{Type: DungeonRewardRestrictedCard, Card: lotus}},
			{Type: DungeonTileTreasure, Reward: &DungeonReward{Type: DungeonRewardRestrictedCard, Card: mox}},
		}},
	}
	st := &DungeonState{CurrentDungeon: d}
	p := newTestPlayer()

	st.CollectReward(&d.Grid[0][0], p)
	if d.Cleared {
		t.Fatal("dungeon marked cleared with one restricted chest left")
	}
	if got := len(d.RemainingTreasureCards()); got != 1 {
		t.Fatalf("remaining treasure cards = %d, want 1", got)
	}

	st.CollectReward(&d.Grid[0][1], p)
	if !d.Cleared {
		t.Fatal("dungeon must be marked cleared after last restricted chest is taken")
	}
	if got := len(d.RemainingTreasureCards()); got != 0 {
		t.Fatalf("remaining treasure cards = %d, want 0", got)
	}
}

func TestPickClueDungeonSkipsClearedAndCompleteAndPrefersNearby(t *testing.T) {
	cleared := &Dungeon{Name: "Cleared", MapTile: image.Pt(1, 1), Cleared: true}
	complete := &Dungeon{Name: "Complete", MapTile: image.Pt(1, 1)}
	PopulateDungeonClues(complete, "Town", "North")
	complete.RevealClue(ClueLocation)
	complete.RevealClue(CluePopulation)
	complete.RevealClue(ClueEffect)

	near := &Dungeon{Name: "Near", MapTile: image.Pt(2, 2)}
	far := &Dungeon{Name: "Far", MapTile: image.Pt(40, 40)}
	PopulateDungeonClues(near, "Town", "East")
	PopulateDungeonClues(far, "Town", "West")

	rng := rand.New(rand.NewSource(11))
	nearWins := 0
	for range 50 {
		got := PickClueDungeon([]*Dungeon{cleared, complete, near, far}, image.Pt(1, 1), rng)
		if got == nil {
			t.Fatal("expected a dungeon clue candidate")
		}
		if got == cleared || got == complete {
			t.Fatalf("picked ineligible dungeon %q", got.Name)
		}
		if got == near {
			nearWins++
		}
	}
	if nearWins < 40 {
		t.Errorf("expected nearby dungeon to be preferred, got %d/50", nearWins)
	}

	if got := PickClueDungeon([]*Dungeon{cleared, complete}, image.Pt(1, 1), rng); got != nil {
		t.Errorf("expected nil when no eligible dungeons exist, got %q", got.Name)
	}
}
