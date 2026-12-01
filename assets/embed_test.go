package assets

import (
	"testing"
	"testing/fstest"
)

func TestActiveFSSwitchAndReset(t *testing.T) {
	t.Cleanup(Reset)

	orig, err := ReadFile(PathAdvblocksTXT)
	if err != nil {
		t.Fatalf("ReadFile(%q) from baseFS failed: %v", PathAdvblocksTXT, err)
	}
	if len(orig) == 0 {
		t.Fatalf("expected non-empty base %q", PathAdvblocksTXT)
	}

	override := fstest.MapFS{
		PathAdvblocksTXT: {Data: []byte("modded-lore")},
	}
	SetActiveFS(NewLayeredFS(Layer{FS: override}, Layer{FS: BaseFS()}))

	got, err := ReadFile(PathAdvblocksTXT)
	if err != nil {
		t.Fatalf("ReadFile(%q) from layered FS failed: %v", PathAdvblocksTXT, err)
	}
	if string(got) != "modded-lore" {
		t.Fatalf("ReadFile(%q) = %q, want modded-lore", PathAdvblocksTXT, got)
	}

	// Non-overridden assets still resolve from baseFS.
	if !Exists(PathCardTiersTOML) {
		t.Fatalf("expected %q to exist via fallback", PathCardTiersTOML)
	}

	Reset()

	restored, err := ReadFile(PathAdvblocksTXT)
	if err != nil {
		t.Fatalf("ReadFile after Reset failed: %v", err)
	}
	if string(restored) != string(orig) {
		t.Fatalf("Reset did not restore original %q", PathAdvblocksTXT)
	}
}

func TestAllAssetPathsExistInBaseFS(t *testing.T) {
	paths := []string{
		PathMagicTTF,
		PathMagicSymTTF,
		PathCardsJSON,
		PathTokenCardsJSON,
		PathLandtile,
		PathLand,
		PathSland,
		PathIcons,
		PathIconb,
		PathLand2,
		PathSland2,
		PathCstlineMap,
		PathCstline2,
		PathCstline,
		PathCastles1,
		PathCastles2,
		PathCities1,
		PathDungeons,
		PathDungeonBackground,
		PathDungeon1,
		PathDungeon2,
		PathDungeon3,
		PathDungeonW,
		PathDungeonU,
		PathDungeonB,
		PathDungeonR,
		PathDungeonG,
		PathRandomEncounters,
		PathWorldFrame,
		PathWorldSpr,
		PathQuestScroll,
		PathRoads,
		PathCity,
		PathVillage,
		PathBuyCards,
		PathBuyCardsSprite,
		PathBuyCardsSpriteMap,
		PathWiseman,
		PathBuyButtons,
		PathAmsprite,
		PathMiniMapTerrSpr,
		PathMiniMapFrame,
		PathMiniMapFrameSprite,
		PathMiniMapFrameSpriteMap,
		PathCardTiersTOML,
		PathWorldTOML,
		PathStatbutt,
		PathDuelAnteBorder,
		PathDuelAnteBorderMap,
		PathDuelAnteStats,
		PathDuelAnteStatsMap,
		PathDuelLoseBg,
		PathDuelWinBg,
		PathDuelWinTextBox,
		PathEditDeckBg,
		PathEditDeckTile,
		PathEditDeckTerrain,
		PathEditDeckFilterSheet,
		PathEditDeckFilterSheetHover,
		PathEditDeckFilterSheetPressed,
		PathEditDeckGoldPlate,
		PathEditDeckBtn1,
		PathEditDeckBtn2,
		PathEditDeckBtn3,
		PathInfoBar,
		PathInfoBarMap,
		PathTradbut1,
		PathMenuSquare,
		PathStartTitle,
		PathStartMenu2,
		PathStartMenu2Norm,
		PathStartMenu2Hi,
		PathStartMenu3,
		PathStartMenu3But1,
		PathStartMenu3but,
		PathCardBlank,
		PathAdvblocksTXT,
	}

	for _, p := range paths {
		data, err := ReadFile(p)
		if err != nil {
			t.Errorf("ReadFile(%q) failed: %v", p, err)
			continue
		}
		if len(data) == 0 {
			t.Errorf("ReadFile(%q) returned empty bytes", p)
		}
	}

	dirs := []string{
		DirCharacters,
		DirMiniMap,
		DirRogueVisages,
		DirRogueConfigs,
		DirQuestConfigs,
		DirDuel,
		DirDuelAnte,
		DirRandEncounter,
		DirAudioSFX,
		DirAudioBGM,
	}
	for _, d := range dirs {
		entries, err := ReadDir(d)
		if err != nil {
			t.Errorf("ReadDir(%q) failed: %v", d, err)
			continue
		}
		if len(entries) == 0 {
			t.Errorf("ReadDir(%q) returned no entries", d)
		}
	}
}
