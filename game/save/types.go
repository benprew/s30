package save

import (
	"time"

	"github.com/benprew/s30/game/world"
)

// ModRef identifies a mod that was active when a save or report was created.
type ModRef struct {
	ID      string `json:"id"`
	Name    string `json:"name,omitempty"`
	Version string `json:"version,omitempty"`
}

type SaveData struct {
	Name    string       `json:"name"`
	GameID  string       `json:"game_id"`
	Version int          `json:"version"`
	SavedAt time.Time    `json:"saved_at"`
	Mods    []ModRef     `json:"mods,omitempty"`
	World   *world.Level `json:"world"`
}
