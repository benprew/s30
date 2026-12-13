package assets

import (
	"embed"
	"io/fs"
	"sync"
)

//go:embed fonts/Planewalker-38m6.ttf fonts/PlanewalkerDings-Pl9d.ttf
//go:embed card_info/scryfall_cards.json.zst card_info/token_cards.json
//go:embed art/screens/world/land/Landtile.spr.png art/screens/world/land/Land.spr.png art/screens/world/land/Sland.spr.png
//go:embed art/screens/Icons.spr.png art/screens/Iconb.spr.png
//go:embed art/screens/world/land/Land2.spr.png art/screens/world/land/Sland2.spr.png
//go:embed art/screens/world/land/Cstline_map.txt art/screens/world/land/Cstline2.spr.png art/screens/world/land/Cstline1.spr.png
//go:embed art/screens/world/land/Castles1.spr.png art/screens/world/land/Castles2.spr.png
//go:embed art/screens/world/land/Locatn01.spr.png art/screens/world/land/Locatn03.spr.png art/screens/world/land/Locatn07.spr.png
//go:embed art/screens/world/land/Roads.spr.png
//go:embed art/screens/world/Advinter1024.pic.png art/screens/world/Worlds.spr.png art/screens/world/Questnew.spr.png
//go:embed art/screens/world/characters/*.png
//go:embed art/screens/dungeons/Cavebkgd.pic.png art/screens/dungeons/Dung_Bd.pic.png art/screens/dungeons/Clueback.pic.png art/screens/dungeons/Cluebutn.pic.png
//go:embed art/screens/dungeons/Dungeon1.spr.png art/screens/dungeons/Dungeon2.spr.png art/screens/dungeons/Dungeon3.spr.png
//go:embed art/screens/dungeons/Dungeonw.spr.png art/screens/dungeons/Dungeonu.spr.png art/screens/dungeons/Dungeonb.spr.png
//go:embed art/screens/dungeons/Dungeonr.spr.png art/screens/dungeons/Dungeong.spr.png
//go:embed art/screens/city/City.png art/screens/city/Village.png
//go:embed art/screens/city/Buycards.png art/screens/city/Smbuybttn.png art/screens/city/Smbuybttn_map.json art/screens/city/Wiseman3.pic.png
//go:embed art/screens/Buybuttons.spr.png art/screens/Amsprite.spr.png
//go:embed art/screens/mini_map/*.png art/screens/mini_map/Mapbttns_map.json
//go:embed art/rogues/*.png configs/rogues/*.toml configs/card_tiers.toml configs/world.toml configs/quests/*.toml
//go:embed art/screens/duel/*.png art/screens/Statbutt.spr.png
//go:embed art/screens/duel_ante/*.png art/screens/duel_ante/Prdfrmb_map.json art/screens/duel_ante/Prdfrma_map.json
//go:embed art/screens/duel_win/Winbak01.pic.png art/screens/duel_win/Endplak.pic.png
//go:embed art/screens/edit_deck/Dekbar1.pic.png art/screens/edit_deck/Dektile4.pic.png
//go:embed art/screens/edit_deck/sprite_sheet.png art/screens/edit_deck/sprite_sheet_hover.png art/screens/edit_deck/sprite_sheet_pressed.png
//go:embed art/screens/edit_deck/Dektit1.pic.png art/screens/edit_deck/Dekbtn1.pic.png art/screens/edit_deck/Dekbtn2.pic.png art/screens/edit_deck/Dekbtn3.pic.png
//go:embed art/ui/MapBttns.png art/ui/MapBttns_map.json art/ui/Tradbut1.pic.png art/ui/MenuSquare.png art/ui/Dun_Bar.pic.png
//go:embed art/screens/start/Title.pic.png art/screens/start/Menu2.pic.png art/screens/start/Menu2-Norm.pic.png art/screens/start/Menu2-Hi.pic.png
//go:embed art/screens/start/Menu3.pic.png art/screens/start/Menu3-But1.pic.png art/screens/start/Menu3but.pic.png
//go:embed art/screens/rand_encounter/*.png
//go:embed art/card/Cardbk_Gold.pic.png
//go:embed text/Advblocks.txt
//go:embed audio/sfx/* audio/bgm/*
var baseFS embed.FS

var (
	activeMu sync.RWMutex
	activeFS fs.FS = baseFS
)

// FS returns the active asset filesystem.
func FS() fs.FS {
	activeMu.RLock()
	defer activeMu.RUnlock()
	return activeFS
}

// BaseFS returns the embedded vanilla asset filesystem.
func BaseFS() fs.FS {
	return baseFS
}

// SetActiveFS replaces the active asset filesystem. Passing nil restores BaseFS.
func SetActiveFS(fsys fs.FS) {
	activeMu.Lock()
	defer activeMu.Unlock()
	if fsys == nil {
		activeFS = baseFS
		return
	}
	activeFS = fsys
}

// Reset restores the active asset filesystem to the embedded vanilla assets.
func Reset() {
	SetActiveFS(nil)
}

// ReadFile reads the named asset from the active filesystem.
func ReadFile(name string) ([]byte, error) {
	return fs.ReadFile(FS(), name)
}

// ReadDir lists directory entries in the active filesystem.
func ReadDir(name string) ([]fs.DirEntry, error) {
	return fs.ReadDir(FS(), name)
}

// Exists reports whether the named asset exists in the active filesystem.
func Exists(name string) bool {
	_, err := fs.Stat(FS(), name)
	return err == nil
}

// IsBasePathHidden reports whether the active overlay hides a base asset path.
func IsBasePathHidden(name string) bool {
	layered, ok := FS().(*LayeredFS)
	return ok && layered.HidesLowerLayers(name)
}
