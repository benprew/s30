package domain

import (
	"errors"
	"strings"
	"testing"
	"testing/fstest"

	mage "github.com/benprew/mage-go/pkg/mage"
	"github.com/benprew/s30/assets"
)

func resetDomainAfterTest(t *testing.T) {
	t.Helper()
	t.Cleanup(func() {
		assets.Reset()
		if err := Reload(ReloadOptions{}); err != nil {
			t.Fatalf("reset domain Reload failed: %v", err)
		}
	})
}

func TestReloadCardAvailabilityDispositions(t *testing.T) {
	resetDomainAfterTest(t)

	err := Reload(ReloadOptions{
		Cards: CardFilterOptions{
			IncludeRarities: []string{"common"},
			Enable:          []string{"Serra Angel"},
			NoSale:          []string{"Lightning Bolt"},
			NoChoose:        []string{"Dark Ritual"},
			Disable:         []string{"Giant Growth"},
			DungeonTreasure: []string{"Sol Ring"},
		},
	})
	if err != nil {
		t.Fatalf("Reload error: %v", err)
	}

	bolt := FindCardByName("Lightning Bolt")
	if bolt == nil || bolt.Availability != AvailabilityNoSale {
		t.Fatalf("Lightning Bolt availability = %v, want NoSale", bolt)
	}
	if bolt.CanAppearInShop() || bolt.CanAppearInStartingDeck() {
		t.Fatal("NoSale card must not appear in shops or starting decks")
	}
	if !bolt.CanAppearInRandomReward() || !bolt.CanAppearInChoiceReward() {
		t.Fatal("NoSale card should still appear in rewards")
	}

	ritual := FindCardByName("Dark Ritual")
	if ritual == nil || ritual.Availability != AvailabilityNoChoose {
		t.Fatalf("Dark Ritual availability = %v, want NoChoose", ritual)
	}
	if ritual.CanAppearInChoiceReward() || ritual.CanAppearInShop() {
		t.Fatal("NoChoose card must not appear in choice rewards or shops")
	}
	if !ritual.CanAppearInRandomReward() {
		t.Fatal("NoChoose card should still appear in random rewards")
	}

	growth := FindCardByName("Giant Growth")
	if growth == nil || growth.Availability != AvailabilityDisabled {
		t.Fatalf("Giant Growth availability = %v, want Disabled", growth)
	}
	if growth.CanAppearInRandomReward() || growth.CanAppearInShop() {
		t.Fatal("Disabled card must not appear in player acquisition pools")
	}

	solRing := FindCardByName("Sol Ring")
	if solRing == nil || solRing.Availability != AvailabilityDungeonOnly {
		t.Fatalf("Sol Ring availability = %v, want DungeonOnly", solRing)
	}
	treasures := DungeonTreasurePool()
	if len(treasures) != 1 || treasures[0].CardName != "Sol Ring" {
		t.Fatalf("DungeonTreasurePool() = %v, want [Sol Ring]", treasures)
	}

	serra := FindCardByName("Serra Angel")
	if serra == nil || serra.Availability != AvailabilityEnabled {
		t.Fatalf("Serra Angel should be force-enabled over rarity filter")
	}

	// Shops must only stock enabled cards.
	for range 20 {
		for _, owned := range MkCards() {
			c := owned.Card()
			if !c.CanAppearInShop() {
				t.Fatalf("MkCards returned non-shop card %q (availability=%v)", c.CardName, c.Availability)
			}
		}
	}

	// Basic lands remain enabled even under rarity filters.
	for name := range basicLands {
		land := FindCardByName(name)
		if land == nil || land.Availability != AvailabilityEnabled {
			t.Fatalf("basic land %q availability = %v, want Enabled", name, land)
		}
	}

	// Disabled cards remain legal in rogue decks (e.g., Aga Galneer plays Giant Growth and Sol Ring).
	if _, ok := Rogues["Aga Galneer"]; !ok {
		t.Fatal("expected Aga Galneer rogue to load with disabled/dungeon-only cards")
	}
}

func TestReloadTransactionalRollbackOnFailure(t *testing.T) {
	resetDomainAfterTest(t)

	origCards := len(CARDS)
	origRogues := len(Rogues)
	origQuests := len(QuestDefs)
	origWorld := WorldCfg.WorldName

	t.Run("hard-banned card used by rogue fails cleanly", func(t *testing.T) {
		err := Reload(ReloadOptions{
			Cards: CardFilterOptions{
				Ban: []string{"Lightning Bolt"},
			},
		})
		if err == nil {
			t.Fatal("expected error when banning a card used by a rogue deck")
		}
		if len(CARDS) != origCards || len(Rogues) != origRogues {
			t.Fatalf("globals mutated after failed reload: cards=%d/%d rogues=%d/%d", len(CARDS), origCards, len(Rogues), origRogues)
		}
		if FindCardByName("Lightning Bolt") == nil {
			t.Fatal("Lightning Bolt was lost after rolled-back reload")
		}
	})

	t.Run("invalid world.toml final boss fails cleanly", func(t *testing.T) {
		badWorld := `
world_name = "Broken"
final_boss = "Does Not Exist"

[castles.white]
name = "W"
rogue = "Sainted One"
[castles.blue]
name = "U"
rogue = "Astral Visionary"
[castles.black]
name = "B"
rogue = "Azaar - Lichlord"
[castles.red]
name = "R"
rogue = "Kzzy'n - The Dragon Lord"
[castles.green]
name = "G"
rogue = "Great Druid"
[cities]
prefixes = ["A"]
postfixes = ["B"]
[dungeons]
names = ["C"]
`
		override := fstest.MapFS{
			assets.PathWorldTOML: {Data: []byte(badWorld)},
		}
		assets.SetActiveFS(assets.NewLayeredFS(assets.Layer{FS: override}, assets.Layer{FS: assets.BaseFS()}))
		defer assets.Reset()

		err := Reload(ReloadOptions{})
		if err == nil || !strings.Contains(err.Error(), "Does Not Exist") {
			t.Fatalf("expected missing final_boss error, got %v", err)
		}
		if WorldCfg.WorldName != origWorld {
			t.Fatalf("WorldCfg mutated to %q after failed reload", WorldCfg.WorldName)
		}
	})

	t.Run("ValidateCard callback failure rolls back", func(t *testing.T) {
		err := Reload(ReloadOptions{
			ValidateCard: func(name string) error {
				if name == "Lightning Bolt" {
					return errors.New("not implemented")
				}
				return nil
			},
		})
		if err == nil || !strings.Contains(err.Error(), "Lightning Bolt") {
			t.Fatalf("expected ValidateCard error for Lightning Bolt, got %v", err)
		}
		if len(CARDS) != origCards || len(QuestDefs) != origQuests {
			t.Fatal("globals mutated after ValidateCard failure")
		}
	})
}

func TestReloadPlainJSONCardDatabaseAndRoundTrip(t *testing.T) {
	resetDomainAfterTest(t)

	origCount := len(CARDS)
	origBoss := WorldCfg.FinalBoss

	plainCardsJSON := `[
		{"CardName":"Plains","TypeLine":"Basic Land — Plains","Colors":[],"ColorIdentity":["W"],"Rarity":"common","SetID":"leb","CollectorNo":"1"},
		{"CardName":"Island","TypeLine":"Basic Land — Island","Colors":[],"ColorIdentity":["U"],"Rarity":"common","SetID":"leb","CollectorNo":"2"},
		{"CardName":"Swamp","TypeLine":"Basic Land — Swamp","Colors":[],"ColorIdentity":["B"],"Rarity":"common","SetID":"leb","CollectorNo":"3"},
		{"CardName":"Mountain","TypeLine":"Basic Land — Mountain","Colors":[],"ColorIdentity":["R"],"Rarity":"common","SetID":"leb","CollectorNo":"4"},
		{"CardName":"Forest","TypeLine":"Basic Land — Forest","Colors":[],"ColorIdentity":["G"],"Rarity":"common","SetID":"leb","CollectorNo":"5"},
		{"CardName":"Lightning Bolt","ManaCost":"{R}","TypeLine":"Instant","Colors":["R"],"ColorIdentity":["R"],"Rarity":"common","SetID":"leb","CollectorNo":"6"}
	]`
	customRogue := `
name = "Custom Boss"
level = 12
main_cards = [["20", "Mountain"], ["4", "Lightning Bolt"]]
sideboard_cards = []
walking_sprite = "Rd_Wiz.spr.png"
walking_shadow_sprite = "Swiz.spr.png"
face = "MPS_Arzakon.png"
`
	customWorld := `
world_name = "TestPlane"
final_boss = "Custom Boss"
[castles.white]
name = "W"
rogue = "Custom Boss"
[castles.blue]
name = "U"
rogue = "Custom Boss"
[castles.black]
name = "B"
rogue = "Custom Boss"
[castles.red]
name = "R"
rogue = "Custom Boss"
[castles.green]
name = "G"
rogue = "Custom Boss"
[cities]
prefixes = ["Neo"]
postfixes = ["Spire"]
[dungeons]
names = ["Test Crypt"]
`

	modFS := fstest.MapFS{
		"card_info/scryfall_cards.json":  {Data: []byte(plainCardsJSON)},
		"configs/rogues/custom_boss.toml": {Data: []byte(customRogue)},
		assets.PathWorldTOML:             {Data: []byte(customWorld)},
	}
	assets.SetActiveFS(assets.NewLayeredFS(
		assets.Layer{
			FS:          modFS,
			ReplaceDirs: map[string]bool{assets.DirRogueConfigs: true},
		},
		assets.Layer{FS: assets.BaseFS()},
	))

	if err := Reload(ReloadOptions{}); err != nil {
		t.Fatalf("mod Reload failed: %v", err)
	}
	if len(CARDS) != 6 {
		t.Fatalf("len(CARDS) = %d, want 6", len(CARDS))
	}
	if len(Rogues) != 1 || Rogues["Custom Boss"] == nil {
		t.Fatalf("Rogues = %v, want only Custom Boss", Rogues)
	}
	if WorldCfg.WorldName != "TestPlane" || WorldCfg.FinalBoss != "Custom Boss" {
		t.Fatalf("WorldCfg = %+v, want TestPlane / Custom Boss", WorldCfg)
	}

	// Round-trip back to Vanilla.
	assets.Reset()
	if err := Reload(ReloadOptions{}); err != nil {
		t.Fatalf("vanilla Reload failed: %v", err)
	}
	if len(CARDS) != origCount {
		t.Fatalf("restored len(CARDS) = %d, want %d", len(CARDS), origCount)
	}
	if WorldCfg.FinalBoss != origBoss {
		t.Fatalf("restored FinalBoss = %q, want %q", WorldCfg.FinalBoss, origBoss)
	}
}

func TestBaseCampaignFiltersReprintedArtwork(t *testing.T) {
	allowedSets := makeLowerSet(WorldCfg.Cards.IncludeSets)
	for _, name := range []string{"Mountain", "Stone Rain"} {
		card := FindCardByName(name)
		if card == nil || len(card.Artworks) == 0 {
			t.Fatalf("%s has no artwork", name)
		}
		for _, art := range card.Artworks {
			if !allowedSets[art.SetID] {
				t.Errorf("%s has a printing from %q outside the base campaign", name, art.SetID)
				break
			}
		}
	}
}

func TestWorldConfigSetFiltersAppliedOnReload(t *testing.T) {
	resetDomainAfterTest(t)

	atqWorld := `
world_name = "Antiquities Only"
final_boss = "Arzakon"
[castles.white]
name = "W"
rogue = "Sainted One"
[castles.blue]
name = "U"
rogue = "Astral Visionary"
[castles.black]
name = "B"
rogue = "Azaar - Lichlord"
[castles.red]
name = "R"
rogue = "Kzzy'n - The Dragon Lord"
[castles.green]
name = "G"
rogue = "Great Druid"
[cities]
prefixes = ["Argive"]
postfixes = ["Hold"]
[dungeons]
names = ["Koilos"]
[cards]
include_sets = ["atq", "4ed"]
exclude_sets = ["4ED"]
`
	assets.SetActiveFS(assets.NewLayeredFS(
		assets.Layer{FS: fstest.MapFS{assets.PathWorldTOML: {Data: []byte(atqWorld)}}},
		assets.Layer{FS: assets.BaseFS()},
	))

	if err := Reload(ReloadOptions{}); err != nil {
		t.Fatalf("Reload with world.toml set filters: %v", err)
	}
	factory := FindCardByName("Mishra's Factory")
	if factory == nil || factory.Availability != AvailabilityEnabled {
		t.Fatalf("Mishra's Factory availability = %v, want Enabled", factory)
	}
	if len(factory.Artworks) != 4 {
		t.Errorf("Mishra's Factory has %d printings, want 4", len(factory.Artworks))
	}
	for _, art := range factory.Artworks {
		if art.SetID != "atq" {
			t.Errorf("Mishra's Factory has a printing from %q, want only Antiquities", art.SetID)
		}
	}
	if bolt := FindCardByName("Lightning Bolt"); bolt == nil || bolt.Availability != AvailabilityDisabled {
		t.Error("Lightning Bolt should be disabled when all included printings are excluded")
	}
	if mountain := FindCardByName("Mountain"); mountain == nil || mountain.Availability != AvailabilityEnabled || len(mountain.Artworks) == 0 {
		t.Errorf("Mountain = %v, want an enabled basic land with fallback artwork", mountain)
	}

	if err := Reload(ReloadOptions{
		Cards: CardFilterOptions{
			IncludeSets:     []string{"mir"},
			Enable:          []string{"Lightning Bolt"},
			DungeonTreasure: []string{"Sol Ring"},
		},
	}); err != nil {
		t.Fatalf("Reload with override include_sets: %v", err)
	}
	stoneRain := FindCardByName("Stone Rain")
	if stoneRain == nil || stoneRain.Availability != AvailabilityEnabled {
		t.Fatalf("Stone Rain availability after override = %v, want Enabled", stoneRain)
	}
	const mirageStoneRain = "mir-194-stone-rain"
	if got := stoneRain.DefaultArtwork().ID; got != mirageStoneRain || len(stoneRain.Artworks) != 1 {
		t.Errorf("Stone Rain has %d printings with default %q, want only %q", len(stoneRain.Artworks), got, mirageStoneRain)
	}
	if art := stoneRain.Printing("leb-178-stone-rain").Artwork(); art.ID != mirageStoneRain {
		t.Errorf("Stone Rain artwork for a saved Limited Edition Beta printing = %q, want %q", art.ID, mirageStoneRain)
	}
	for _, tc := range []struct {
		name         string
		availability CardAvailability
	}{
		{"Lightning Bolt", AvailabilityEnabled},
		{"Sol Ring", AvailabilityDungeonOnly},
	} {
		card := FindCardByName(tc.name)
		if card == nil || card.Availability != tc.availability || len(card.Artworks) == 0 {
			t.Errorf("%s = %v, want availability %v and fallback artwork", tc.name, card, tc.availability)
		}
	}
}

func TestFallbackTierPopulatesUntieredCards(t *testing.T) {
	resetDomainAfterTest(t)

	assets.SetActiveFS(assets.NewLayeredFS(
		assets.Layer{FS: fstest.MapFS{assets.PathCardTiersTOML: {Data: []byte("s = []\na = []\nb = []\nc = []\nd = []\nf = []\n")}}},
		assets.Layer{FS: assets.BaseFS()},
	))

	if err := Reload(ReloadOptions{}); err != nil {
		t.Fatalf("Reload with empty card_tiers.toml: %v", err)
	}

	bolt := FindCardByName("Lightning Bolt")
	if bolt == nil {
		t.Fatal("Lightning Bolt not found")
	}
	if _, ok := CardTierForName(bolt.CardName); !ok {
		t.Fatal("expected fallback tier for untiered card Lightning Bolt")
	}
	if len(CardsInTiers(TierC, TierD, TierF)) == 0 {
		t.Fatal("expected starting-deck tier pools to contain fallback-tiered cards")
	}
	shivan := FindCardByName("Shivan Dragon")
	if shivan == nil {
		t.Fatal("Shivan Dragon not found")
	}
	if shivan.Price <= 30 {
		t.Fatalf("Shivan Dragon fallback price = %d, want > 30 (rare fallback tier)", shivan.Price)
	}
}

func TestUnregisteredCardsDisabledInSharedDB(t *testing.T) {
	for _, c := range CARDS {
		if !mage.CardRegistered(c.CardName) && c.Availability != AvailabilityDisabled {
			t.Fatalf("unregistered card %q has availability %v, want Disabled", c.CardName, c.Availability)
		}
	}
}
