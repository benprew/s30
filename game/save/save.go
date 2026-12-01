package save

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/benprew/s30/game/domain"
	"github.com/benprew/s30/game/mods"
	"github.com/benprew/s30/game/world"
)

const (
	currentSaveVersion         = 4
	legacyMovementSpeedMinimum = 5
	legacyMovementSpeedMaximum = 11
	legacyMovementSpeedScale   = 6
)

// ActiveModRefs returns the ModRef list for the currently active mod, or nil
// when running Vanilla.
func ActiveModRefs() []ModRef {
	active := mods.Active()
	if active == nil {
		return nil
	}
	return []ModRef{{
		ID:      active.Manifest.ID,
		Name:    active.Manifest.Name,
		Version: active.Manifest.Version,
	}}
}

// SaveGame writes the level to disk using the game's stable name, records any
// active mod metadata, and keeps only the latest save of that game.
func SaveGame(level *world.Level) (string, error) {
	return SaveGameWithMods(level, ActiveModRefs())
}

// SaveGameWithMods writes the level to disk with explicit mod metadata.
func SaveGameWithMods(level *world.Level, activeMods []ModRef) (string, error) {
	saveName := level.SaveName()

	jsonData, err := serializeSaveWithMods(level, activeMods)
	if err != nil {
		return "", fmt.Errorf("failed to serialize save data: %w", err)
	}

	savePath, err := writeSave(saveName, level.GameID, jsonData)
	if err != nil {
		return "", fmt.Errorf("failed to persist save data: %w", err)
	}
	return savePath, nil
}

func serializeSave(level *world.Level) ([]byte, error) {
	return serializeSaveWithMods(level, ActiveModRefs())
}

func serializeSaveWithMods(level *world.Level, activeMods []ModRef) ([]byte, error) {
	saveData := &SaveData{
		Name:    level.SaveName(),
		GameID:  level.GameID,
		Version: currentSaveVersion,
		SavedAt: time.Now(),
		Mods:    activeMods,
		World:   level,
	}

	return json.Marshal(saveData)
}

func deserializeSave(jsonData []byte) (*SaveData, error) {
	var saveData SaveData
	if err := json.Unmarshal(jsonData, &saveData); err != nil {
		return nil, fmt.Errorf("failed to unmarshal save data: %w", err)
	}

	if saveData.Version < 1 || saveData.Version > currentSaveVersion {
		return nil, fmt.Errorf("unsupported save version: %d", saveData.Version)
	}
	normalizeMovementSpeed(&saveData)
	cleanRemovedCards(&saveData)

	return &saveData, nil
}

func cleanRemovedCards(saveData *SaveData) {
	if saveData.World == nil {
		return
	}
	if saveData.World.Player != nil {
		saveData.World.Player.BonusDuelCards = filterValidCards(saveData.World.Player.BonusDuelCards)
	}
	for _, row := range saveData.World.Tiles {
		for _, tile := range row {
			if tile == nil {
				continue
			}
			if tile.City != nil {
				cards := tile.City.CardsForSale[:0]
				for _, owned := range tile.City.CardsForSale {
					if owned != nil && owned.Card() != nil && owned.Card().CardID() != "" {
						cards = append(cards, owned)
					}
				}
				tile.City.CardsForSale = cards
			}
		}
	}
}

func filterValidCards(cards []*domain.Card) []*domain.Card {
	if len(cards) == 0 {
		return cards
	}
	valid := make([]*domain.Card, 0, len(cards))
	for _, c := range cards {
		if c != nil && c.CardID() != "" {
			valid = append(valid, c)
		}
	}
	return valid
}

func normalizeMovementSpeed(saveData *SaveData) {
	if saveData.World == nil {
		return
	}
	if saveData.World.Player != nil {
		saveData.World.Player.MoveSpeed = normalizeSavedMovementSpeed(saveData.World.Player.MoveSpeed)
	}
	for i := range saveData.World.Enemies {
		saveData.World.Enemies[i].MoveSpeed = normalizeSavedMovementSpeed(saveData.World.Enemies[i].MoveSpeed)
	}
}

func normalizeSavedMovementSpeed(speed float64) float64 {
	if speed < legacyMovementSpeedMinimum || speed > legacyMovementSpeedMaximum {
		return speed
	}
	return speed / legacyMovementSpeedScale
}

func LoadGame(savePath string) (*world.Level, error) {
	jsonData, err := readSave(savePath)
	if err != nil {
		return nil, fmt.Errorf("failed to read save %s: %w", savePath, err)
	}

	saveData, err := deserializeSave(jsonData)
	if err != nil {
		return nil, fmt.Errorf("failed to deserialize save data: %w", err)
	}

	return saveData.World, nil
}
