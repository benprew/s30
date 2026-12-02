package mods

import (
	"bytes"
	"image"
	_ "image/png"
	"io/fs"
	"strings"
	"testing"

	"github.com/benprew/s30/assets"
	"github.com/benprew/s30/game/domain"
)

func TestBuiltInJamuraaModActivation(t *testing.T) {
	resetModsAfterTest(t)

	jamuraa, err := FindByID("jamuraa")
	if err != nil {
		t.Fatalf("FindByID(jamuraa): %v", err)
	}
	if !jamuraa.Valid() {
		t.Fatalf("jamuraa mod invalid: %v", jamuraa.Err)
	}
	if jamuraa.Source != SourceBuiltIn {
		t.Fatalf("Source = %v, want SourceBuiltIn", jamuraa.Source)
	}

	if err = Activate(jamuraa, ActivateOptions{SkipCardImages: true}); err != nil {
		t.Fatalf("Activate(jamuraa): %v", err)
	}

	if domain.WorldCfg.WorldName != "Jamuraa" {
		t.Fatalf("WorldName = %q, want Jamuraa", domain.WorldCfg.WorldName)
	}
	if domain.WorldCfg.FinalBoss != "Volrath the Evincar" {
		t.Fatalf("FinalBoss = %q, want Volrath the Evincar", domain.WorldCfg.FinalBoss)
	}
	if len(domain.Rogues) != 55 {
		t.Fatalf("len(domain.Rogues) = %d, want 55", len(domain.Rogues))
	}

	expectedRogues := []string{
		"Mangara of Corondor",
		"Master of Time Teferi",
		"Kaervek the Ruthless",
		"Zirilan of the Claw",
		"Empress of Beasts Jolrael",
		"Volrath the Evincar",
	}
	for _, name := range expectedRogues {
		if domain.Rogues[name] == nil {
			t.Fatalf("missing Jamuraa rogue %q", name)
		}
	}

	castleNames := map[string]bool{
		domain.WorldCfg.Castles.White.Name: true,
		domain.WorldCfg.Castles.Blue.Name:  true,
		domain.WorldCfg.Castles.Black.Name: true,
		domain.WorldCfg.Castles.Red.Name:   true,
		domain.WorldCfg.Castles.Green.Name: true,
	}
	for _, dname := range domain.WorldCfg.Dungeons.Names {
		if castleNames[dname] {
			t.Fatalf("dungeon list duplicates castle name %q", dname)
		}
	}

	lore, err := assets.ReadFile(assets.PathAdvblocksTXT)
	if err != nil || !strings.Contains(string(lore), "Jamuraa was once a garden") {
		t.Fatalf("expected Jamuraa lore in Advblocks.txt, err=%v", err)
	}

	if bolt := domain.FindCardByName("Lightning Bolt"); bolt == nil || bolt.Availability != domain.AvailabilityNoChoose {
		t.Fatalf("Lightning Bolt availability = %v, want NoChoose", bolt)
	}
	if ring := domain.FindCardByName("Sol Ring"); ring == nil || ring.Availability != domain.AvailabilityDungeonOnly {
		t.Fatalf("Sol Ring availability = %v, want DungeonOnly", ring)
	}
	if strip := domain.FindCardByName("Strip Mine"); strip == nil || strip.Availability != domain.AvailabilityDisabled {
		t.Fatalf("Strip Mine availability = %v, want Disabled", strip)
	}
	if drake := domain.FindCardByName("Azimaet Drake"); drake == nil || !drake.CanAppearInShop() || !drake.CanAppearInStartingDeck() {
		t.Fatalf("Mirage card Azimaet Drake should be enabled in Jamuraa, got %v", drake)
	}
	if aftershock := domain.FindCardByName("Aftershock"); aftershock == nil || !aftershock.CanAppearInShop() {
		t.Fatalf("Tempest card Aftershock should be enabled in Jamuraa, got %v", aftershock)
	}
	if juzam := domain.FindCardByName("Juzám Djinn"); juzam == nil || juzam.Availability != domain.AvailabilityDisabled {
		t.Fatalf("Arabian Nights card Juzám Djinn should be disabled in Jamuraa, got %v", juzam)
	}

	imageChecks := []struct {
		path string
		w, h int
	}{
		{"art/screens/start/Title.pic.png", 640, 480},
		{"art/screens/start/Menu2-Norm.pic.png", 164, 413},
		{"art/screens/city/City.png", 512, 280},
		{assets.PathLandtile, 1236, 102},
		{assets.PathLand, 1025, 1474},
		{assets.PathLand2, 1025, 1474},
		{assets.PathSland, 1025, 1474},
		{assets.PathSland2, 1025, 1474},
		{assets.PathCstline, 408, 1092},
		{assets.PathRoads, 1230, 204},
		{assets.PathCities1, 1230, 820},
		{assets.PathCastles1, 618, 1854},
		{"art/rogues/MPS_Arzakon.png", 138, 170},
		{"art/screens/duel/Terr_Blackpict.pic.png", 0, 0},
	}
	for _, tc := range imageChecks {
		raw, readErr := assets.ReadFile(tc.path)
		if readErr != nil {
			t.Fatalf("ReadFile(%s): %v", tc.path, readErr)
		}
		base, baseErr := fs.ReadFile(assets.BaseFS(), tc.path)
		if baseErr != nil {
			t.Fatalf("read base image %s: %v", tc.path, baseErr)
		}
		if bytes.Equal(raw, base) {
			t.Errorf("Jamuraa uses the base image for %s", tc.path)
		}
		img, _, decErr := image.Decode(bytes.NewReader(raw))
		if decErr != nil {
			t.Fatalf("Decode(%s): %v", tc.path, decErr)
		}
		b := img.Bounds()
		if tc.w > 0 && (b.Dx() != tc.w || b.Dy() != tc.h) {
			t.Fatalf("%s size = %dx%d, want %dx%d", tc.path, b.Dx(), b.Dy(), tc.w, tc.h)
		}
		if tc.path == "art/screens/start/Menu2-Norm.pic.png" {
			_, _, _, a := img.At(0, 0).RGBA()
			if a != 0 {
				t.Fatalf("Menu2-Norm.pic.png pixel (0,0) alpha = %d, want 0", a)
			}
		}
	}

	if err = ActivateVanilla(ActivateOptions{SkipCardImages: true}); err != nil {
		t.Fatalf("ActivateVanilla: %v", err)
	}
	if domain.WorldCfg.WorldName != "Shandalar" || domain.WorldCfg.FinalBoss != "Arzakon" {
		t.Fatalf("Vanilla world not restored: %+v", domain.WorldCfg)
	}
	if drake := domain.FindCardByName("Azimaet Drake"); drake == nil || drake.Availability != domain.AvailabilityDisabled {
		t.Fatalf("Mirage card Azimaet Drake should be disabled in Vanilla, got %v", drake)
	}
}
