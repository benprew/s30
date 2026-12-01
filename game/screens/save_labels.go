package screens

import (
	"fmt"

	"github.com/benprew/s30/game/mods"
	"github.com/benprew/s30/game/save"
)

func installedModMap() map[string]*mods.Mod {
	discovered, err := mods.Discover()
	if err != nil {
		return nil
	}
	installed := make(map[string]*mods.Mod, len(discovered))
	for _, m := range discovered {
		if m.Valid() {
			installed[m.Manifest.ID] = m
		}
	}
	return installed
}

// formatSaveLabel builds the button label for a saved game, including a mod
// badge when the save was created with a mod.
func formatSaveLabel(sv save.SaveInfo, installed map[string]*mods.Mod) string {
	ts := sv.SavedAt.Format("Jan 02 2006 15:04")
	if len(sv.Mods) == 0 {
		return fmt.Sprintf("%s  -  %s", sv.Name, ts)
	}
	ref := sv.Mods[0]
	modName := ref.Name
	if modName == "" {
		modName = ref.ID
	}
	if _, ok := installed[ref.ID]; ok {
		return fmt.Sprintf("%s [%s]  -  %s", sv.Name, modName, ts)
	}
	return fmt.Sprintf("%s [Missing: %s]  -  %s", sv.Name, modName, ts)
}

// missingModMessage returns a user-facing error if any mod required by sv is
// not installed.
func missingModMessage(sv save.SaveInfo, installed map[string]*mods.Mod) string {
	for _, ref := range sv.Mods {
		if _, ok := installed[ref.ID]; !ok {
			name := ref.Name
			if name == "" {
				name = ref.ID
			}
			return fmt.Sprintf("This save requires mod %q (%s), which is not installed.", name, ref.ID)
		}
	}
	return ""
}
