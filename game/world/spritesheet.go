package world

import (
	"github.com/benprew/s30/assets"
	"github.com/benprew/s30/game/ui/imageutil"
	"github.com/hajimehoshi/ebiten/v2"
)

type SpriteSheet struct {
	Plains *ebiten.Image
	Water  *ebiten.Image
	Sand   *ebiten.Image
	Forest *ebiten.Image
	Marsh  *ebiten.Image
	Ice    *ebiten.Image
}

func loadWorldSheet(cols, rows int, assetPath string) ([][]*ebiten.Image, error) {
	return imageutil.LoadAssetSpriteSheet(cols, rows, assetPath)
}

// LoadWorldTileSheet loads the embedded SpriteSheet.
func LoadWorldTileSheet(tileWidth, tileHeight int) (*SpriteSheet, error) {
	sheet, err := loadWorldSheet(6, 1, assets.PathLandtile)
	if err != nil {
		return nil, err
	}

	return &SpriteSheet{
		Plains: sheet[0][0],
		Water:  sheet[0][1],
		Sand:   sheet[0][2],
		Forest: sheet[0][3],
		Marsh:  sheet[0][4],
		Ice:    sheet[0][5],
	}, nil
}
