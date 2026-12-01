package world

import (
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
