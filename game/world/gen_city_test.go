package world

import (
	"image"
	"math/rand"
	"strings"
	"testing"

	"github.com/benprew/s30/game/domain"
)

func TestClearImageCachesResetsCityAndVillageImages(t *testing.T) {
	if cityBgImage(int(domain.TierCapital)) == nil || cityBgImage(int(domain.TierHamlet)) == nil {
		t.Fatal("expected city and village background images to load")
	}
	if loadedCityImage == nil || loadedVillageImage == nil {
		t.Fatal("expected city and village images to be cached")
	}

	ClearImageCaches()

	if loadedCityImage != nil || loadedVillageImage != nil {
		t.Fatal("expected ClearImageCaches to reset city and village images")
	}
}

func TestGenCityNameUsesWorldConfig(t *testing.T) {
	orig := domain.WorldCfg
	t.Cleanup(func() { domain.WorldCfg = orig })

	domain.WorldCfg.Cities = domain.CitiesConfig{
		Prefixes:  []string{"Zhalfirin"},
		Postfixes: []string{"Oasis"},
	}

	got := genCityNameWithRNG(rand.New(rand.NewSource(1)))
	if !strings.Contains(got, "Zhalfirin") || !strings.Contains(got, "Oasis") {
		t.Fatalf("genCityNameWithRNG() = %q, want Zhalfirin + Oasis", got)
	}
}

func TestGenUniqueCityNamesProducesDistinctNames(t *testing.T) {
	for seed := int64(1); seed <= 5; seed++ {
		names := genUniqueCityNames(35, rand.New(rand.NewSource(seed)))
		if len(names) != 35 {
			t.Fatalf("seed %d: len(names) = %d, want 35", seed, len(names))
		}
		seen := make(map[string]bool, len(names))
		for _, name := range names {
			if name == "" {
				t.Fatalf("seed %d: generated empty city name", seed)
			}
			if seen[name] {
				t.Fatalf("seed %d: duplicate city name %q", seed, name)
			}
			seen[name] = true
		}
	}

	orig := domain.WorldCfg
	t.Cleanup(func() { domain.WorldCfg = orig })
	domain.WorldCfg.Cities = domain.CitiesConfig{
		Prefixes:  []string{"Azar", "Bakur"},
		Postfixes: []string{"Keep", "Tower"},
	}
	names := genUniqueCityNames(6, rand.New(rand.NewSource(1)))
	if len(names) != 6 {
		t.Fatalf("tiny pool: len(names) = %d, want 6", len(names))
	}
	seen := make(map[string]bool, len(names))
	for _, name := range names {
		if seen[name] {
			t.Fatalf("tiny pool: duplicate city name %q in %v", name, names)
		}
		seen[name] = true
	}
}

func TestPlaceCitiesAssignsUniqueNames(t *testing.T) {
	for seed := int64(1); seed <= 50; seed++ {
		level := createTestLevel(47, 63)
		level.GenerationSeed = seed
		validLocations := level.mapTerrainTypes(generateTerrainBands(level.W, level.H, seed))
		level.placeCastles(seed+1, nil, nil, nil, nil, nil)
		level.placeCities(validLocations, nil, 35, 6, rand.New(rand.NewSource(seed+2)))

		seen := make(map[string]bool, 35)
		cityCount := 0
		for y := 0; y < level.H; y++ {
			for x := 0; x < level.W; x++ {
				city := level.Tile(image.Point{X: x, Y: y}).City
				if city == nil {
					continue
				}
				cityCount++
				if seen[city.Name] {
					t.Fatalf("seed %d: duplicate placed city name %q", seed, city.Name)
				}
				seen[city.Name] = true
			}
		}
		if cityCount == 0 {
			t.Fatalf("seed %d: placed 0 cities", seed)
		}
	}
}
