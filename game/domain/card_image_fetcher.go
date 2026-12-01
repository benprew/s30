package domain

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"sync"
	"sync/atomic"

	_ "image/jpeg"
	_ "image/png"

	"github.com/benprew/s30/assets"
	"github.com/benprew/s30/game/ui/fonts"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"golang.org/x/image/draw"
)

var cardImages sync.Map
var fetchingSet sync.Map
var labeledBlankCards sync.Map
var cardImageCacheGen atomic.Uint64

var blankCardMu sync.Mutex
var blankCardImage *ebiten.Image

// CardImageCacheStats counts cached artwork images and generated placeholders.
func CardImageCacheStats() (cards, labeledPlaceholders int) {
	cardImages.Range(func(_, _ any) bool {
		cards++
		return true
	})
	labeledBlankCards.Range(func(_, _ any) bool {
		labeledPlaceholders++
		return true
	})
	return cards, labeledPlaceholders
}

func blankCard() *ebiten.Image {
	blankCardMu.Lock()
	defer blankCardMu.Unlock()
	if blankCardImage != nil {
		return blankCardImage
	}
	data, err := assets.ReadFile(assets.PathCardBlank)
	if err != nil {
		panic(fmt.Sprintf("failed to read blank card: %v", err))
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		panic(fmt.Sprintf("failed to decode blank card: %v", err))
	}
	blankCardImage = ebiten.NewImageFromImage(img)
	return blankCardImage
}

func labeledBlankCard(name string) *ebiten.Image {
	if cached, ok := labeledBlankCards.Load(name); ok {
		return cached.(*ebiten.Image)
	}

	base := blankCard()
	bounds := base.Bounds()
	img := ebiten.NewImage(bounds.Dx(), bounds.Dy())
	img.DrawImage(base, nil)

	face := &text.GoTextFace{Source: fonts.MtgFont, Size: 14}
	w, h := text.Measure(name, face, 0)

	x := (float64(bounds.Dx()) - w) / 2
	y := (float64(bounds.Dy()) - h) / 2

	opts := text.DrawOptions{}
	opts.GeoM.Translate(x, y)
	opts.ColorScale.ScaleWithColor(color.Black)
	text.Draw(img, name, face, &opts)

	labeledBlankCards.Store(name, img)
	return img
}

func resizeToWidthWithInterpolator(src image.Image, targetWidth int, scaler draw.Interpolator) image.Image {
	bounds := src.Bounds()
	srcW := bounds.Dx()
	srcH := bounds.Dy()
	scale := float64(targetWidth) / float64(srcW)
	targetHeight := int(float64(srcH) * scale)
	dst := image.NewRGBA(image.Rect(0, 0, targetWidth, targetHeight))
	scaler.Scale(dst, dst.Bounds(), src, bounds, draw.Over, nil)
	return dst
}

func resizeToWidth(src image.Image, targetWidth int) image.Image {
	return resizeToWidthWithInterpolator(src, targetWidth, draw.ApproxBiLinear)
}

func cacheCardImage(id string, img image.Image) {
	if img.Bounds().Dx() != CardFullWidth {
		img = resizeToWidth(img, CardFullWidth)
	}
	cardImages.Store(id, ebiten.NewImageFromImage(img))
}

func cacheCardImageForGen(gen uint64, id string, img image.Image) {
	if cardImageCacheGen.Load() != gen {
		return
	}
	if img.Bounds().Dx() != CardFullWidth {
		img = resizeToWidth(img, CardFullWidth)
	}
	if cardImageCacheGen.Load() != gen {
		return
	}
	cardImages.Store(id, ebiten.NewImageFromImage(img))
}

func storeCardImageForGen(gen uint64, id string, img *ebiten.Image) {
	if cardImageCacheGen.Load() != gen {
		return
	}
	cardImages.Store(id, img)
}

// CacheCardImage stores a decoded image under its artwork ID.
func CacheCardImage(id string, img image.Image) {
	cacheCardImage(id, img)
}

// ClearCardImageCache clears all cached card images and invalidates in-flight fetches.
func ClearCardImageCache() {
	cardImageCacheGen.Add(1)
	cardImages.Clear()
	fetchingSet.Clear()
	labeledBlankCards.Clear()
	clearCardImageVariants()
	blankCardMu.Lock()
	blankCardImage = nil
	blankCardMu.Unlock()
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

func loadCardImagesFromArchive(data []byte) (int, error) {
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return 0, fmt.Errorf("open embedded card image archive: %w", err)
	}

	loaded := 0
	for _, file := range reader.File {
		id, ok := cardIDFromImageFilename(file.Name)
		if !ok {
			continue
		}

		entry, err := file.Open()
		if err != nil {
			fmt.Printf("WARN: Failed to open embedded card image %s: %v\n", file.Name, err)
			continue
		}
		img, _, decodeErr := image.Decode(entry)
		closeErr := entry.Close()
		if decodeErr != nil {
			fmt.Printf("WARN: Failed to decode embedded card image %s: %v\n", file.Name, decodeErr)
			continue
		}
		if closeErr != nil {
			fmt.Printf("WARN: Failed to close embedded card image %s: %v\n", file.Name, closeErr)
			continue
		}

		cacheCardImage(id, img)
		loaded++
	}

	return loaded, nil
}

// LoadEmbeddedCardImages loads all artwork included in the binary into the
// card image cache. Builds without embedded artwork have nothing to load.
func LoadEmbeddedCardImages() (int, error) {
	if len(assets.CardImagesZip) == 0 {
		return 0, nil
	}
	return loadCardImagesFromArchive(assets.CardImagesZip)
}

// ReloadCardImages clears the card image cache, reloads embedded artwork, and
// layers mod card images from art/cardimages.zip and art/cardimages/ on top.
func ReloadCardImages() (int, error) {
	ClearCardImageCache()

	total, err := LoadEmbeddedCardImages()
	if err != nil {
		return total, err
	}

	if data, readErr := assets.ReadFile(assets.PathCardImagesZip); readErr == nil {
		n, zipErr := loadCardImagesFromArchive(data)
		if zipErr != nil {
			return total, fmt.Errorf("load mod card image archive: %w", zipErr)
		}
		total += n
	} else if !errors.Is(readErr, fs.ErrNotExist) {
		return total, fmt.Errorf("read %s: %w", assets.PathCardImagesZip, readErr)
	}

	dirLoaded, err := loadCardImagesFromDir(assets.FS(), assets.DirCardImages)
	if err != nil {
		return total, err
	}
	return total + dirLoaded, nil
}

func loadCardImagesFromDir(fsys fs.FS, dir string) (int, error) {
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return 0, nil
		}
		return 0, fmt.Errorf("read %s: %w", dir, err)
	}

	loaded := 0
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		id, ok := cardIDFromImageFilename(entry.Name())
		if !ok {
			continue
		}
		data, err := fs.ReadFile(fsys, path.Join(dir, entry.Name()))
		if err != nil {
			return loaded, fmt.Errorf("read card image %s: %w", entry.Name(), err)
		}
		img, _, err := image.Decode(bytes.NewReader(data))
		if err != nil {
			return loaded, fmt.Errorf("decode card image %s: %w", entry.Name(), err)
		}
		cacheCardImage(id, img)
		if card := FindCardBySanitizedName(id); card != nil {
			defaultID := card.DefaultArtwork().ID
			if defaultID != "" && defaultID != id {
				cacheCardImage(defaultID, img)
			}
		}
		loaded++
	}
	return loaded, nil
}

func fetchAndCacheArtwork(card Artwork) {
	gen := cardImageCacheGen.Load()
	id := card.ID
	url := card.BorderCropURL
	if url == "" {
		url = card.PngURL
	}
	if url == "" {
		fmt.Printf("WARN: No image URL for card: %s\n", card.CardName)
		storeCardImageForGen(gen, id, labeledBlankCard(card.CardName))
		return
	}

	resp, err := http.Get(url)
	if err != nil {
		fmt.Printf("WARN: Failed to fetch card image for %s: %v\n", card.CardName, err)
		storeCardImageForGen(gen, id, blankCard())
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		fmt.Printf("WARN: HTTP %d fetching card image for %s\n", resp.StatusCode, card.CardName)
		storeCardImageForGen(gen, id, blankCard())
		return
	}

	img, _, err := image.Decode(resp.Body)
	if err != nil {
		fmt.Printf("WARN: Failed to decode card image for %s: %v\n", card.CardName, err)
		storeCardImageForGen(gen, id, blankCard())
		return
	}

	cacheCardImageForGen(gen, id, img)
}

// CollectPriorityCards returns the selected artwork for owned and bonus cards.
func CollectPriorityCards(player *Player) []Artwork {
	if player == nil {
		return nil
	}

	seen := make(map[string]bool)
	var priority []Artwork

	for printing := range player.CardCollection {
		art := printing.Artwork()
		if !seen[art.ID] {
			seen[art.ID] = true
			priority = append(priority, art)
		}
	}

	for _, definition := range player.BonusDuelCards {
		if definition == nil {
			continue
		}
		art := definition.DefaultArtwork()
		if !seen[art.ID] {
			seen[art.ID] = true
			priority = append(priority, art)
		}
	}

	return priority
}

func PreloadCardImages(priorityCards []Artwork) {
	if len(priorityCards) == 0 {
		return
	}

	const numWorkers = 4
	ch := make(chan Artwork, len(priorityCards))

	var wg sync.WaitGroup
	workers := min(numWorkers, len(priorityCards))
	for range workers {
		wg.Go(func() {
			for card := range ch {
				if _, loaded := cardImages.Load(card.ID); loaded {
					continue
				}
				fetchAndCacheArtwork(card)
			}
		})
	}

	seen := make(map[string]bool, len(priorityCards))
	for _, card := range priorityCards {
		if seen[card.ID] {
			continue
		}
		seen[card.ID] = true
		ch <- card
	}

	close(ch)
	wg.Wait()
}
