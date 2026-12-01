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

func genCityNameWithRNG(rng *rand.Rand) string {
	prefixes := domain.WorldCfg.Cities.Prefixes
	postfixes := domain.WorldCfg.Cities.Postfixes
	prefix := prefixes[rng.Intn(len(prefixes))]
	if !strings.HasSuffix(prefix, "s") {
		prefix += "'s"
	}

	postfix := postfixes[rng.Intn(len(postfixes))]

	return prefix + " " + postfix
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
