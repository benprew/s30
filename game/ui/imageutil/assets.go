package imageutil

import (
	"fmt"

	"github.com/benprew/s30/assets"
	"github.com/hajimehoshi/ebiten/v2"
)

// LoadAssetImage reads an image asset from the active filesystem and decodes it.
func LoadAssetImage(assetPath string) (*ebiten.Image, error) {
	data, err := assets.ReadFile(assetPath)
	if err != nil {
		return nil, fmt.Errorf("read image %q: %w", assetPath, err)
	}
	return LoadImage(data)
}

// LoadAssetMaskedImage reads a side-by-side [color | mask] sprite asset from the
// active filesystem and decodes it with transparency from the right-half mask.
func LoadAssetMaskedImage(assetPath string) (*ebiten.Image, error) {
	data, err := assets.ReadFile(assetPath)
	if err != nil {
		return nil, fmt.Errorf("read masked image %q: %w", assetPath, err)
	}
	return LoadMaskedImage(data)
}

// LoadAssetSpriteSheet reads a grid sprite sheet from the active filesystem and
// slices it into sprWidth by sprHeight cells.
func LoadAssetSpriteSheet(sprWidth, sprHeight int, assetPath string) ([][]*ebiten.Image, error) {
	data, err := assets.ReadFile(assetPath)
	if err != nil {
		return nil, fmt.Errorf("read sprite sheet %q: %w", assetPath, err)
	}
	return LoadSpriteSheet(sprWidth, sprHeight, data)
}

// LoadAssetMappedSprite reads a sprite sheet and its JSON map from the active
// filesystem and extracts named subimages.
func LoadAssetMappedSprite(spritePath, mapPath string) (map[string]*ebiten.Image, error) {
	spriteData, err := assets.ReadFile(spritePath)
	if err != nil {
		return nil, fmt.Errorf("read sprite sheet %q: %w", spritePath, err)
	}
	mapData, err := assets.ReadFile(mapPath)
	if err != nil {
		return nil, fmt.Errorf("read sprite map %q: %w", mapPath, err)
	}
	return LoadMappedSprite(spriteData, mapData)
}

// LoadAssetVariableRowSpriteSheet reads a variable-row sprite sheet from the
// active filesystem and slices it according to rowSpecs.
func LoadAssetVariableRowSpriteSheet(rowSpecs []RowSpec, assetPath string) ([][]*ebiten.Image, error) {
	data, err := assets.ReadFile(assetPath)
	if err != nil {
		return nil, fmt.Errorf("read sprite sheet %q: %w", assetPath, err)
	}
	return LoadVariableRowSpriteSheet(rowSpecs, data)
}

// LoadAssetButtonMap reads a button sprite sheet and its JSON frame list from
// the active filesystem and extracts each subimage.
func LoadAssetButtonMap(spritePath, mapPath string) ([]*ebiten.Image, error) {
	spriteData, err := assets.ReadFile(spritePath)
	if err != nil {
		return nil, fmt.Errorf("read button sprite %q: %w", spritePath, err)
	}
	mapData, err := assets.ReadFile(mapPath)
	if err != nil {
		return nil, fmt.Errorf("read button sprite map %q: %w", mapPath, err)
	}
	sprInfo, err := LoadSprInfoFromJSON(mapData)
	if err != nil {
		return nil, err
	}
	return LoadSubimages(spriteData, &sprInfo)
}
