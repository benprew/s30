package world

import (
	"fmt"
	"math/rand"
	"strings"

	"github.com/benprew/s30/assets"
	"github.com/benprew/s30/game/domain"
	"github.com/benprew/s30/game/ui/imageutil"
	"github.com/hajimehoshi/ebiten/v2"
)

var (
	loadedCityImage    *ebiten.Image
	loadedVillageImage *ebiten.Image
)

// ClearImageCaches clears cached city and village background images so reloaded
// assets take effect.
func ClearImageCaches() {
	loadedCityImage = nil
	loadedVillageImage = nil
}

func genUniqueCityNames(count int, rng *rand.Rand) []string {
	cfg := domain.WorldCfg.Cities
	if count <= 0 || len(cfg.Prefixes) == 0 || len(cfg.Postfixes) == 0 {
		return nil
	}

	capacity := max(count, len(cfg.Prefixes)*len(cfg.Postfixes))
	pool := make([]string, 0, capacity)
	seen := make(map[string]bool, capacity)
	for _, prefix := range cfg.Prefixes {
		if !strings.HasSuffix(prefix, "s") {
			prefix += "'s"
		}
		for _, postfix := range cfg.Postfixes {
			name := prefix + " " + postfix
			if seen[name] {
				continue
			}
			seen[name] = true
			pool = append(pool, name)
		}
	}

	rng.Shuffle(len(pool), func(i, j int) {
		pool[i], pool[j] = pool[j], pool[i]
	})

	baseNames := pool
	for suffix := 2; len(pool) < count; suffix++ {
		for _, base := range baseNames {
			name := fmt.Sprintf("%s %d", base, suffix)
			if seen[name] {
				continue
			}
			seen[name] = true
			pool = append(pool, name)
			if len(pool) == count {
				break
			}
		}
	}

	return pool[:count]
}

func cityBgImage(tier int) *ebiten.Image {
	var err error
	if loadedCityImage == nil {
		loadedCityImage, err = imageutil.LoadAssetImage(assets.PathCity)
		if err != nil {
			panic(fmt.Sprintf("Unable to load cityBgImage: %s", err))
		}
	}
	if loadedVillageImage == nil {
		loadedVillageImage, err = imageutil.LoadAssetImage(assets.PathVillage)
		if err != nil {
			panic(fmt.Sprintf("Unable to load villageBgImage: %s", err))
		}
	}

	// Return the appropriate image based on tier
	if tier == 1 {
		return loadedVillageImage
	}
	return loadedCityImage
}
