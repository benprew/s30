package mods

import (
	"image"
	"io"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/benprew/s30/assets"
	"github.com/benprew/s30/game/domain"
)

func resetModsAfterTest(t *testing.T) {
	t.Helper()
	t.Cleanup(func() {
		if err := ActivateVanilla(ActivateOptions{SkipCardImages: true}); err != nil {
			t.Fatalf("ActivateVanilla cleanup failed: %v", err)
		}
	})
}

func makeMemoryMod(t *testing.T, manifestTOML string, files map[string]string) *Mod {
	t.Helper()
	m, err := ParseManifest([]byte(manifestTOML))
	if err != nil {
		t.Fatalf("ParseManifest: %v", err)
	}
	mapFS := fstest.MapFS{
		"mod.toml": {Data: []byte(manifestTOML)},
	}
	for k, v := range files {
		mapFS[k] = &fstest.MapFile{Data: []byte(v)}
	}
	return &Mod{
		Manifest: m,
		Source:   SourceBuiltIn,
		Location: "memory:" + m.ID,
		openFS: func() (fs.FS, io.Closer, error) {
			return mapFS, nil, nil
		},
	}
}

func TestActivateModAndRestoreVanilla(t *testing.T) {
	resetModsAfterTest(t)

	mod := makeMemoryMod(t, `
id = "test-pauper"
name = "Test Pauper"
version = "1.0.0"

[cards]
nosale = ["Lightning Bolt"]
dungeon_treasure = ["Sol Ring"]
`, map[string]string{
		assets.PathAdvblocksTXT: "STARTBLOCK\nWelcome to Jamuraa!\nENDBLOCK\n",
	})

	if err := Activate(mod, ActivateOptions{SkipCardImages: true}); err != nil {
		t.Fatalf("Activate error: %v", err)
	}
	if Active() == nil || Active().Manifest.ID != "test-pauper" {
		t.Fatalf("Active() = %+v, want test-pauper", Active())
	}

	lore, err := assets.ReadFile(assets.PathAdvblocksTXT)
	if err != nil || !strings.Contains(string(lore), "Welcome to Jamuraa!") {
		t.Fatalf("Advblocks.txt = %q, %v", lore, err)
	}
	if bolt := domain.FindCardByName("Lightning Bolt"); bolt == nil || bolt.Availability != domain.AvailabilityNoSale {
		t.Fatalf("Lightning Bolt availability = %v, want NoSale", bolt)
	}

	if err := ActivateVanilla(ActivateOptions{SkipCardImages: true}); err != nil {
		t.Fatalf("ActivateVanilla error: %v", err)
	}
	if Active() != nil {
		t.Fatalf("Active() = %+v, want nil", Active())
	}
	if bolt := domain.FindCardByName("Lightning Bolt"); bolt == nil || bolt.Availability != domain.AvailabilityEnabled {
		t.Fatalf("Lightning Bolt availability after Vanilla = %v, want Enabled", bolt)
	}
}

func TestActivateRejectsUnimplementedMageCardAndRollsBack(t *testing.T) {
	resetModsAfterTest(t)

	plainCardsJSON := `[
		{"CardName":"Plains","TypeLine":"Basic Land — Plains","Colors":[],"ColorIdentity":["W"],"Rarity":"common","SetID":"leb","CollectorNo":"1"},
		{"CardName":"Island","TypeLine":"Basic Land — Island","Colors":[],"ColorIdentity":["U"],"Rarity":"common","SetID":"leb","CollectorNo":"2"},
		{"CardName":"Swamp","TypeLine":"Basic Land — Swamp","Colors":[],"ColorIdentity":["B"],"Rarity":"common","SetID":"leb","CollectorNo":"3"},
		{"CardName":"Mountain","TypeLine":"Basic Land — Mountain","Colors":[],"ColorIdentity":["R"],"Rarity":"common","SetID":"leb","CollectorNo":"4"},
		{"CardName":"Forest","TypeLine":"Basic Land — Forest","Colors":[],"ColorIdentity":["G"],"Rarity":"common","SetID":"leb","CollectorNo":"5"},
		{"CardName":"Fake Unimplemented Spell","ManaCost":"{R}","TypeLine":"Instant","Colors":["R"],"ColorIdentity":["R"],"Rarity":"common","SetID":"leb","CollectorNo":"6"}
	]`
	customRogue := `
name = "Test Boss"
level = 12
main_cards = [["20", "Mountain"]]
sideboard_cards = []
walking_sprite = "Rd_Wiz.spr.png"
walking_shadow_sprite = "Swiz.spr.png"
face = "MPS_Arzakon.png"
`
	customWorld := `
world_name = "BadPlane"
final_boss = "Test Boss"
[castles.white]
name = "W"
rogue = "Test Boss"
[castles.blue]
name = "U"
rogue = "Test Boss"
[castles.black]
name = "B"
rogue = "Test Boss"
[castles.red]
name = "R"
rogue = "Test Boss"
[castles.green]
name = "G"
rogue = "Test Boss"
[cities]
prefixes = ["A"]
postfixes = ["B"]
[dungeons]
names = ["C"]
`
	badMod := makeMemoryMod(t, `
id = "bad-cards"
name = "Bad Cards"
version = "1.0.0"
[overlay]
replace_dirs = ["configs/rogues"]
`, map[string]string{
		assets.PathCardsPlainJSON:       plainCardsJSON,
		"configs/rogues/test_boss.toml": customRogue,
		assets.PathWorldTOML:            customWorld,
		assets.PathAdvblocksTXT:         "STARTBLOCK\nShould Not Persist\nENDBLOCK\n",
	})

	origWorld := domain.WorldCfg.WorldName
	err := Activate(badMod, ActivateOptions{SkipCardImages: true})
	if err == nil || !strings.Contains(err.Error(), "Fake Unimplemented Spell") {
		t.Fatalf("expected unimplemented card error, got %v", err)
	}
	if Active() != nil {
		t.Fatalf("Active() = %+v after failed activation, want nil", Active())
	}
	if domain.WorldCfg.WorldName != origWorld {
		t.Fatalf("WorldName mutated to %q after rollback", domain.WorldCfg.WorldName)
	}
	lore, _ := assets.ReadFile(assets.PathAdvblocksTXT)
	if strings.Contains(string(lore), "Should Not Persist") {
		t.Fatal("assets.FS() was not rolled back after failed activation")
	}
}

func TestArtworkFailureKeepsActiveModAndImages(t *testing.T) {
	resetModsAfterTest(t)
	defer domain.ClearCardImageCache()
	good := makeMemoryMod(t, "id='good'\nname='Good'\nversion='1'", nil)
	if err := Activate(good, ActivateOptions{}); err != nil {
		t.Fatal(err)
	}
	card := domain.FindCardByName("Lightning Bolt")
	domain.CacheCardImage(card.DefaultArtwork().ID, image.NewRGBA(image.Rect(0, 0, 245, 342)))
	before, _ := card.CardImage(domain.CardViewFull)
	for _, file := range []string{assets.PathCardImagesZip, assets.DirCardImages + "/bad.png"} {
		bad := makeMemoryMod(t, "id='bad'\nname='Bad'\nversion='1'", map[string]string{file: "invalid"})
		if err := Activate(bad, ActivateOptions{}); err == nil {
			t.Fatalf("accepted %s", file)
		}
		if Active() != good || domain.FindCardByName("Lightning Bolt") != card || !card.ImageLoaded() {
			t.Fatalf("failed %s replaced active state", file)
		}
		if after, _ := card.CardImage(domain.CardViewFull); after != before {
			t.Fatal("changed cached art")
		}
	}
}
