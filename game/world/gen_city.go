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

func formatCityName(prefix, postfix string) string {
	if !strings.HasSuffix(prefix, "s") {
		prefix += "'s"
	}
	return prefix + " " + postfix
}

func genCityNameWithRNG(rng *rand.Rand) string {
	prefixes := domain.WorldCfg.Cities.Prefixes
	postfixes := domain.WorldCfg.Cities.Postfixes
	prefix := prefixes[rng.Intn(len(prefixes))]
	postfix := postfixes[rng.Intn(len(postfixes))]
	return formatCityName(prefix, postfix)
}

func genUniqueCityNames(count int, rng *rand.Rand) []string {
	prefixes := domain.WorldCfg.Cities.Prefixes
	postfixes := domain.WorldCfg.Cities.Postfixes
	if count <= 0 || len(prefixes) == 0 || len(postfixes) == 0 {
		return nil
	}

	pool := make([]string, 0, len(prefixes)*len(postfixes))
	poolSeen := make(map[string]bool, len(prefixes)*len(postfixes))
	for _, prefix := range prefixes {
		for _, postfix := range postfixes {
			name := formatCityName(prefix, postfix)
			if !poolSeen[name] {
				poolSeen[name] = true
				pool = append(pool, name)
			}
		}
	}
	if len(pool) == 0 {
		return nil
	}

	rng.Shuffle(len(pool), func(i, j int) {
		pool[i], pool[j] = pool[j], pool[i]
	})

	names := make([]string, 0, count)
	seen := make(map[string]bool, count)
	for _, name := range pool {
		if len(names) >= count {
			break
		}
		seen[name] = true
		names = append(names, name)
	}

	for suffix := 2; len(names) < count; suffix++ {
		for _, base := range pool {
			if len(names) >= count {
				break
			}
			candidate := fmt.Sprintf("%s %d", base, suffix)
			if seen[candidate] {
				continue
			}
			seen[candidate] = true
			names = append(names, candidate)
		}
	}

	return names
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
