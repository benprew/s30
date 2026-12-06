package domain

import (
	"fmt"
	"image"
	"math/rand"
	"strings"
)

// RevealedDungeonClue pairs a dungeon with a newly revealed clue for reward displays.
type RevealedDungeonClue struct {
	Dungeon *Dungeon
	Clue    DungeonClue
}

// PopulateDungeonClues fills the location, population, and effect clue text for d
// while keeping any existing Revealed flags intact.
func PopulateDungeonClues(d *Dungeon, nearestCity, direction string) {
	if d == nil {
		return
	}
	locationText := fmt.Sprintf("Located at (%d, %d).", d.MapTile.X, d.MapTile.Y)
	if nearestCity != "" && direction != "" {
		locationText = fmt.Sprintf("%s of %s.", direction, nearestCity)
	}
	d.Clues[ClueLocation] = DungeonClue{
		Type:     ClueLocation,
		Text:     locationText,
		Revealed: d.Clues[ClueLocation].Revealed,
	}
	d.Clues[CluePopulation] = DungeonClue{
		Type:     CluePopulation,
		Text:     fmt.Sprintf("Contains %s %s creatures.", dungeonCreatureSizeWord(d.Difficulty), strings.ToLower(ColorMaskToString(d.Color))),
		Revealed: d.Clues[CluePopulation].Revealed,
	}
	d.Clues[ClueEffect] = DungeonClue{
		Type:     ClueEffect,
		Text:     dungeonEffectClueText(d),
		Revealed: d.Clues[ClueEffect].Revealed,
	}
}

func dungeonCreatureSizeWord(diff DungeonDifficulty) string {
	switch diff {
	case DungeonDifficultyMedium:
		return "medium"
	case DungeonDifficultyHard:
		return "large"
	default:
		return "small"
	}
}

func dungeonEffectClueText(d *Dungeon) string {
	if d.Enchantment != nil && d.Enchantment.CardName != "" {
		return fmt.Sprintf("%s permanently in effect.", d.Enchantment.CardName)
	}
	if d.CardRestriction != nil {
		if d.CardRestriction.ForbiddenColor != nil {
			return fmt.Sprintf("No %s cards allowed.", strings.ToLower(ColorMaskToString(*d.CardRestriction.ForbiddenColor)))
		}
		if d.CardRestriction.ForbiddenType != nil {
			return fmt.Sprintf("No %s cards allowed.", strings.ToLower(string(*d.CardRestriction.ForbiddenType)))
		}
	}
	return "Life losses carried over."
}

// HasAnyClue reports whether at least one clue for this dungeon is revealed.
func (d *Dungeon) HasAnyClue() bool {
	if d == nil {
		return false
	}
	for _, c := range d.Clues {
		if c.Revealed {
			return true
		}
	}
	return false
}

// HasClue reports whether the clue of type ct is revealed.
func (d *Dungeon) HasClue(ct ClueType) bool {
	if d == nil || int(ct) < 0 || int(ct) >= len(d.Clues) {
		return false
	}
	return d.Clues[ct].Revealed
}

// RevealedClueCount returns how many of the three dungeon clues are revealed.
func (d *Dungeon) RevealedClueCount() int {
	if d == nil {
		return 0
	}
	count := 0
	for _, c := range d.Clues {
		if c.Revealed {
			count++
		}
	}
	return count
}

// AllCluesRevealed reports whether all three clues for this dungeon are known.
func (d *Dungeon) AllCluesRevealed() bool {
	return d.RevealedClueCount() >= len(d.Clues)
}

// NextClueOrdinal returns the label for the next unrevealed clue.
func (d *Dungeon) NextClueOrdinal() string {
	switch d.RevealedClueCount() {
	case 0:
		return "first clue"
	case 1:
		return "second clue"
	case 2:
		return "third clue"
	default:
		return ""
	}
}

// RevealClue marks a specific clue type as revealed and returns it.
func (d *Dungeon) RevealClue(ct ClueType) *DungeonClue {
	if d == nil || int(ct) < 0 || int(ct) >= len(d.Clues) {
		return nil
	}
	d.Clues[ct].Revealed = true
	d.ClueDeprioritized = false
	return &d.Clues[ct]
}

// RevealNextClue reveals one random unrevealed clue and returns it with the new revealed count.
func (d *Dungeon) RevealNextClue(rng *rand.Rand) (*DungeonClue, int) {
	if d == nil {
		return nil, 0
	}
	unrevealed := make([]int, 0, len(d.Clues))
	for i, c := range d.Clues {
		if !c.Revealed {
			unrevealed = append(unrevealed, i)
		}
	}
	if len(unrevealed) == 0 {
		return nil, d.RevealedClueCount()
	}
	pick := unrevealed[clueRandIntn(rng, len(unrevealed))]
	d.Clues[pick].Revealed = true
	d.ClueDeprioritized = false
	return &d.Clues[pick], d.RevealedClueCount()
}

// IsVisibleOnOverworld reports whether this dungeon entrance appears on the overworld map.
// Castles are always visible; regular dungeons stay hidden until a clue is found and hide once cleared.
func (d *Dungeon) IsVisibleOnOverworld() bool {
	if d == nil {
		return false
	}
	if d.IsCastle() {
		return true
	}
	return d.HasAnyClue() && !d.Cleared
}

// IsVisibleOnMiniMap reports whether this dungeon is marked on the world minimap.
func (d *Dungeon) IsVisibleOnMiniMap() bool {
	if d == nil || d.IsCastle() {
		return false
	}
	return d.HasClue(ClueLocation)
}

// RemainingTreasureCards returns the restricted treasure cards still uncollected inside d.
func (d *Dungeon) RemainingTreasureCards() []*Card {
	if d == nil {
		return nil
	}
	var cards []*Card
	for y := range d.Grid {
		for x := range d.Grid[y] {
			t := &d.Grid[y][x]
			if t.Type == DungeonTileTreasure && t.Reward != nil &&
				t.Reward.Type == DungeonRewardRestrictedCard && t.Reward.Card != nil {
				cards = append(cards, t.Reward.Card)
			}
		}
	}
	return cards
}

// UpdateCleared marks a non-castle dungeon as cleared once no treasure chests remain.
func (d *Dungeon) UpdateCleared() bool {
	if d == nil || d.IsCastle() || len(d.Grid) == 0 {
		return false
	}
	hasRestricted := len(d.RestrictedCards) > 0
	for y := range d.Grid {
		for x := range d.Grid[y] {
			t := &d.Grid[y][x]
			if t.Type != DungeonTileTreasure || t.Reward == nil {
				continue
			}
			if !hasRestricted || t.Reward.Type == DungeonRewardRestrictedCard {
				return d.Cleared
			}
		}
	}
	d.Cleared = true
	return true
}

// PickClueDungeon chooses an uncleared dungeon with unrevealed clues, preferring closer dungeons
// and deprioritizing dungeons whose clue the player recently declined.
func PickClueDungeon(dungeons []*Dungeon, playerTile image.Point, rng *rand.Rand) *Dungeon {
	var best *Dungeon
	bestScore := 0
	for _, d := range dungeons {
		if d == nil || d.IsCastle() || d.Cleared || d.AllCluesRevealed() {
			continue
		}
		dist := absIntClue(playerTile.X-d.MapTile.X) + absIntClue(playerTile.Y-d.MapTile.Y)
		score := clueRandIntn(rng, dist+1) + dist/2
		if d.ClueDeprioritized {
			score = score*3 + 1
		}
		if best == nil || score < bestScore {
			best = d
			bestScore = score
		}
	}
	return best
}

func clueRandIntn(rng *rand.Rand, n int) int {
	if n <= 1 {
		return 0
	}
	if rng != nil {
		return rng.Intn(n)
	}
	return rand.Intn(n)
}

func absIntClue(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
