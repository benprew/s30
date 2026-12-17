package domain

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"image"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/benprew/s30/assets"
)

// Keep sources in priority order. A bad override must not hide valid artwork.
type cardImageSource func() (image.Image, error)
type cardImageIndex map[string][]cardImageSource

func (index cardImageIndex) decode(id string) (image.Image, bool) {
	for _, load := range index[id] {
		img, err := load()
		if err == nil {
			return img, true
		}
		fmt.Printf("WARN: cannot decode card image %s: %v\n", id, err)
	}
	return nil, false
}

func indexCardImages(cards []*Card, includeMod bool) (cardImageIndex, error) {
	index := make(cardImageIndex)
	if includeMod {
		fsys := assets.FS()
		if err := index.addLoose(fsys, cards); err != nil {
			return nil, err
		}
		if data, err := fs.ReadFile(fsys, assets.PathCardImagesZip); err == nil {
			if zipErr := index.addArchive(data); zipErr != nil {
				return nil, fmt.Errorf("load mod card image archive: %w", zipErr)
			}
		} else if !errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("read %s: %w", assets.PathCardImagesZip, err)
		}
	}
	if len(assets.CardImagesZip) > 0 && !assets.IsBasePathHidden(assets.PathCardImagesZip) {
		if err := index.addArchive(assets.CardImagesZip); err != nil {
			return nil, fmt.Errorf("open embedded card image archive: %w", err)
		}
	}
	return index, nil
}

func (index cardImageIndex) addArchive(data []byte) error {
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return err
	}
	for _, file := range slices.Backward(reader.File) {
		if id, ok := cardIDFromImageFilename(file.Name); ok {
			index[id] = append(index[id], func() (image.Image, error) { return decodeCardImageEntry(file) })
		}
	}
	return nil
}

func (index cardImageIndex) addLoose(fsys fs.FS, cards []*Card) error {
	entries, err := fs.ReadDir(fsys, assets.DirCardImages)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read %s: %w", assets.DirCardImages, err)
	}
	aliases := make(map[string]string, len(cards))
	for _, card := range cards {
		slug := sanitizeFilename(card.Name())
		if _, exists := aliases[slug]; !exists {
			aliases[slug] = card.DefaultArtwork().ID
		}
	}
	for _, entry := range entries {
		id, ok := cardIDFromImageFilename(entry.Name())
		if entry.IsDir() || !ok {
			continue
		}
		name := path.Join(assets.DirCardImages, entry.Name())
		f, openErr := fsys.Open(name)
		if openErr != nil {
			return fmt.Errorf("read card image %s: %w", name, openErr)
		}
		_, _, configErr := image.DecodeConfig(f)
		if err := errors.Join(configErr, f.Close()); err != nil {
			return fmt.Errorf("decode card image %s: %w", name, err)
		}
		var load cardImageSource = func() (image.Image, error) {
			file, err := fsys.Open(name)
			if err != nil {
				return nil, err
			}
			defer file.Close()
			img, _, err := image.Decode(file)
			return img, err
		}
		if target := aliases[sanitizeFilename(id)]; target != "" {
			index[target] = append(index[target], load)
		} else {
			index[id] = slices.Insert(index[id], 0, load)
		}
	}
	return nil
}

func cardIDFromImageFilename(name string) (string, bool) {
	name = path.Base(name)
	ext := strings.ToLower(path.Ext(name))
	if ext != ".jpg" && ext != ".jpeg" && ext != ".png" {
		return "", false
	}

	id := strings.TrimSuffix(name, path.Ext(name))
	if before, after, found := strings.Cut(id, "-200-"); found && (strings.Contains(before, "-") || strings.HasPrefix(after, "200-")) {
		id = before + "-" + after
	}
	return id, id != ""
}

func decodeCardImageEntry(file *zip.File) (image.Image, error) {
	entry, err := file.Open()
	if err != nil {
		return nil, fmt.Errorf("open card image %s: %w", file.Name, err)
	}
	img, _, decodeErr := image.Decode(entry)
	if err := errors.Join(decodeErr, entry.Close()); err != nil {
		return nil, fmt.Errorf("read card image %s: %w", file.Name, err)
	}
	return img, nil
}
