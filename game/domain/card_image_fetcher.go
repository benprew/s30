package domain

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"sync"
	"time"

	_ "image/jpeg"
	_ "image/png"

	"github.com/benprew/s30/assets"
	"github.com/benprew/s30/game/ui/fonts"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"golang.org/x/image/draw"
)

const (
	cardImageMaxWorkers  = 4
	cardImageHTTPTimeout = 15 * time.Second
	cardImageRetryBase   = 5 * time.Second
	cardImageRetryMax    = 60 * time.Second
	cardImageUserAgent   = "Shandalar30/card-image-fetcher"
)

type cardImageArchiveIndex map[string]*zip.File

type failedCardFetch struct {
	attempts  int
	nextRetry time.Time
}

type queuedCardArtwork struct {
	art  Artwork
	done *sync.WaitGroup
}

type cardImageFetchSession struct {
	gen           uint64
	ctx           context.Context
	cancel        context.CancelFunc
	queue         []queuedCardArtwork
	activeWorkers int
}

// CardImageCache stores decoded card artwork and fetches missing images through one shared worker queue.
type CardImageCache struct {
	images        sync.Map
	labeledBlanks sync.Map

	mu          sync.Mutex
	gen         uint64
	session     *cardImageFetchSession
	inFlight    map[string]bool
	failed      map[string]failedCardFetch
	embeddedZip cardImageArchiveIndex
	modZip      cardImageArchiveIndex

	blankMu    sync.Mutex
	blankImage *ebiten.Image

	client     *http.Client
	maxWorkers int
}

// NewCardImageCache creates an empty card image cache with bounded background workers.
func NewCardImageCache() *CardImageCache {
	return &CardImageCache{
		inFlight:   make(map[string]bool),
		failed:     make(map[string]failedCardFetch),
		client:     &http.Client{Timeout: cardImageHTTPTimeout},
		maxWorkers: cardImageMaxWorkers,
	}
}

var defaultCardImageCache = NewCardImageCache()

// Get returns the cached full-size card image for id if present.
func (c *CardImageCache) Get(id string) (*ebiten.Image, bool) {
	cached, ok := c.images.Load(id)
	if !ok {
		return nil, false
	}
	return cached.(*ebiten.Image), true
}

// Stats counts cached artwork images and generated placeholders.
func (c *CardImageCache) Stats() (cards, labeledPlaceholders int) {
	c.images.Range(func(_, _ any) bool {
		cards++
		return true
	})
	c.labeledBlanks.Range(func(_, _ any) bool {
		labeledPlaceholders++
		return true
	})
	return cards, labeledPlaceholders
}

// Cache stores a decoded image under its artwork ID.
func (c *CardImageCache) Cache(id string, img image.Image) {
	if img.Bounds().Dx() != CardFullWidth {
		img = resizeToWidth(img, CardFullWidth)
	}
	ebitenImg := ebiten.NewImageFromImage(img)
	c.mu.Lock()
	c.images.Store(id, ebitenImg)
	delete(c.inFlight, id)
	delete(c.failed, id)
	c.mu.Unlock()
}

// Enqueue schedules artwork fetches at the back of the shared queue.
func (c *CardImageCache) Enqueue(arts ...Artwork) {
	c.enqueue(false, nil, arts)
}

// EnqueuePriority schedules artwork fetches at the front of the shared queue.
func (c *CardImageCache) EnqueuePriority(arts ...Artwork) {
	c.enqueue(true, nil, arts)
}

// Preload schedules artwork fetches and waits until the newly queued items finish or the cache clears.
func (c *CardImageCache) Preload(arts []Artwork) {
	if len(arts) == 0 {
		return
	}
	var wg sync.WaitGroup
	c.enqueue(false, &wg, arts)
	wg.Wait()
}

// Clear removes all cached images and cancels active and queued fetches.
func (c *CardImageCache) Clear() {
	c.mu.Lock()
	c.gen++
	old := c.session
	c.session = nil
	c.images.Clear()
	clear(c.inFlight)
	clear(c.failed)
	var canceled []queuedCardArtwork
	if old != nil {
		canceled = old.queue
		old.queue = nil
		if old.cancel != nil {
			old.cancel()
		}
	}
	c.mu.Unlock()

	for _, item := range canceled {
		if item.done != nil {
			item.done.Done()
		}
	}

	c.labeledBlanks.Clear()
	clearCardImageVariants()
	c.blankMu.Lock()
	c.blankImage = nil
	c.blankMu.Unlock()
}

// IndexEmbeddedArchive prepares the embedded archive so the game can read each image when necessary.
func (c *CardImageCache) IndexEmbeddedArchive() (int, error) {
	if len(assets.CardImagesZip) == 0 {
		c.mu.Lock()
		c.embeddedZip = nil
		c.mu.Unlock()
		return 0, nil
	}
	index, err := indexCardImageArchive(assets.CardImagesZip)
	if err != nil {
		return 0, fmt.Errorf("open embedded card image archive: %w", err)
	}
	c.mu.Lock()
	c.embeddedZip = index
	c.mu.Unlock()
	return len(index), nil
}

// Reload clears the cache, indexes local artwork archives, and loads loose artwork from the active mod.
func (c *CardImageCache) Reload() (int, error) {
	c.Clear()
	c.mu.Lock()
	c.modZip = nil
	c.mu.Unlock()

	total := 0
	if assets.IsBasePathHidden(assets.PathCardImagesZip) {
		c.mu.Lock()
		c.embeddedZip = nil
		c.mu.Unlock()
	} else {
		embeddedCount, err := c.IndexEmbeddedArchive()
		if err != nil {
			return total, err
		}
		total += embeddedCount
	}

	if data, readErr := assets.ReadFile(assets.PathCardImagesZip); readErr == nil {
		index, zipErr := indexCardImageArchive(data)
		if zipErr != nil {
			return total, fmt.Errorf("load mod card image archive: %w", zipErr)
		}
		c.mu.Lock()
		c.modZip = index
		c.mu.Unlock()
		total += len(index)
	} else if !errors.Is(readErr, fs.ErrNotExist) {
		return total, fmt.Errorf("read %s: %w", assets.PathCardImagesZip, readErr)
	}

	dirLoaded, err := c.loadDir(assets.FS(), assets.DirCardImages)
	if err != nil {
		return total, err
	}
	return total + dirLoaded, nil
}

func (c *CardImageCache) enqueue(priority bool, wg *sync.WaitGroup, arts []Artwork) {
	if len(arts) == 0 {
		return
	}
	now := time.Now()
	c.mu.Lock()
	var session *cardImageFetchSession
	spawn := 0
	for _, art := range arts {
		if _, loaded := c.images.Load(art.ID); loaded {
			continue
		}
		if c.inFlight[art.ID] {
			if priority && c.session != nil {
				c.promoteQueuedLocked(c.session, art.ID)
			}
			continue
		}
		if failed, ok := c.failed[art.ID]; ok && now.Before(failed.nextRetry) {
			continue
		}
		if session == nil {
			session = c.ensureSessionLocked()
		}
		c.inFlight[art.ID] = true
		if wg != nil {
			wg.Add(1)
		}
		item := queuedCardArtwork{art: art, done: wg}
		if priority {
			session.queue = append(session.queue, queuedCardArtwork{})
			copy(session.queue[1:], session.queue)
			session.queue[0] = item
		} else {
			session.queue = append(session.queue, item)
		}
	}
	if session != nil {
		need := min(len(session.queue), c.maxWorkers-session.activeWorkers)
		if need > 0 {
			session.activeWorkers += need
			spawn = need
		}
	}
	c.mu.Unlock()

	for range spawn {
		go c.runWorker(session)
	}
}

func (c *CardImageCache) ensureSessionLocked() *cardImageFetchSession {
	if c.session == nil {
		ctx, cancel := context.WithCancel(context.Background())
		c.session = &cardImageFetchSession{
			gen:    c.gen,
			ctx:    ctx,
			cancel: cancel,
		}
	}
	return c.session
}

func (c *CardImageCache) promoteQueuedLocked(session *cardImageFetchSession, id string) {
	for i := 1; i < len(session.queue); i++ {
		if session.queue[i].art.ID == id {
			item := session.queue[i]
			copy(session.queue[1:i+1], session.queue[:i])
			session.queue[0] = item
			return
		}
	}
}

func (c *CardImageCache) runWorker(session *cardImageFetchSession) {
	for {
		c.mu.Lock()
		if c.session != session || len(session.queue) == 0 {
			session.activeWorkers--
			c.mu.Unlock()
			return
		}
		item := session.queue[0]
		session.queue[0] = queuedCardArtwork{}
		session.queue = session.queue[1:]
		if len(session.queue) == 0 {
			session.queue = nil
		}
		c.mu.Unlock()

		c.fetchAndCache(session.ctx, session.gen, item.art)
		if item.done != nil {
			item.done.Done()
		}
	}
}

func (c *CardImageCache) currentGen() uint64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.gen
}

func (c *CardImageCache) setInFlightForTest(id string, active bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if active {
		c.inFlight[id] = true
		return
	}
	delete(c.inFlight, id)
}

func (c *CardImageCache) cacheForGen(gen uint64, id string, img image.Image) {
	if c.currentGen() != gen {
		return
	}
	if img.Bounds().Dx() != CardFullWidth {
		img = resizeToWidth(img, CardFullWidth)
	}
	c.storeForGen(gen, id, ebiten.NewImageFromImage(img))
}

func (c *CardImageCache) storeForGen(gen uint64, id string, img *ebiten.Image) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.gen != gen {
		return
	}
	c.images.LoadOrStore(id, img)
	delete(c.inFlight, id)
	delete(c.failed, id)
}

func (c *CardImageCache) recordTransientFailure(gen uint64, id string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.gen != gen {
		return
	}
	delete(c.inFlight, id)
	state := c.failed[id]
	state.attempts++
	shift := min(state.attempts-1, 4)
	delay := min(cardImageRetryBase<<shift, cardImageRetryMax)
	state.nextRetry = time.Now().Add(delay)
	c.failed[id] = state
}

func (c *CardImageCache) decodeIndexed(id string) (image.Image, bool) {
	c.mu.Lock()
	modFile := c.modZip[id]
	embeddedFile := c.embeddedZip[id]
	c.mu.Unlock()

	for _, file := range []*zip.File{modFile, embeddedFile} {
		if file == nil {
			continue
		}
		img, err := decodeCardImageEntry(file)
		if err == nil {
			return img, true
		}
		fmt.Printf("WARN: %v\n", err)
	}
	return nil, false
}

func (c *CardImageCache) fetchAndCache(ctx context.Context, gen uint64, card Artwork) {
	if ctx.Err() != nil || c.currentGen() != gen {
		return
	}
	id := card.ID
	if img, ok := c.decodeIndexed(id); ok {
		c.cacheForGen(gen, id, img)
		return
	}
	url := card.BorderCropURL
	if url == "" {
		url = card.PngURL
	}
	if url == "" {
		fmt.Printf("WARN: No image URL for card: %s\n", card.CardName)
		c.storeForGen(gen, id, c.labeledBlank(card.CardName))
		return
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		fmt.Printf("WARN: Failed to create card image request for %s: %v\n", card.CardName, err)
		c.storeForGen(gen, id, c.labeledBlank(card.CardName))
		return
	}
	req.Header.Set("User-Agent", cardImageUserAgent)
	req.Header.Set("Accept", "image/*")

	resp, err := c.client.Do(req)
	if err != nil {
		if ctx.Err() != nil || c.currentGen() != gen {
			return
		}
		fmt.Printf("WARN: Failed to fetch card image for %s: %v\n", card.CardName, err)
		c.recordTransientFailure(gen, id)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		fmt.Printf("WARN: HTTP %d fetching card image for %s\n", resp.StatusCode, card.CardName)
		if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone {
			c.storeForGen(gen, id, c.labeledBlank(card.CardName))
			return
		}
		c.recordTransientFailure(gen, id)
		return
	}

	img, _, err := image.Decode(resp.Body)
	if err != nil {
		if ctx.Err() != nil || c.currentGen() != gen {
			return
		}
		fmt.Printf("WARN: Failed to decode card image for %s: %v\n", card.CardName, err)
		c.recordTransientFailure(gen, id)
		return
	}

	c.cacheForGen(gen, id, img)
}

func (c *CardImageCache) blank() *ebiten.Image {
	c.blankMu.Lock()
	defer c.blankMu.Unlock()
	if c.blankImage != nil {
		return c.blankImage
	}
	data, err := assets.ReadFile(assets.PathCardBlank)
	if err != nil {
		panic(fmt.Sprintf("failed to read blank card: %v", err))
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		panic(fmt.Sprintf("failed to decode blank card: %v", err))
	}
	c.blankImage = ebiten.NewImageFromImage(img)
	return c.blankImage
}

func (c *CardImageCache) labeledBlank(name string) *ebiten.Image {
	if cached, ok := c.labeledBlanks.Load(name); ok {
		return cached.(*ebiten.Image)
	}

	base := c.blank()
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

	c.labeledBlanks.Store(name, img)
	return img
}

func (c *CardImageCache) loadArchive(data []byte) (int, error) {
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
		img, err := decodeCardImageEntry(file)
		if err != nil {
			fmt.Printf("WARN: %v\n", err)
			continue
		}
		c.Cache(id, img)
		loaded++
	}
	return loaded, nil
}

func (c *CardImageCache) loadDir(fsys fs.FS, dir string) (int, error) {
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
		c.Cache(id, img)
		if card := FindCardBySanitizedName(id); card != nil {
			defaultID := card.DefaultArtwork().ID
			if defaultID != "" && defaultID != id {
				c.Cache(defaultID, img)
			}
		}
		loaded++
	}
	return loaded, nil
}

// CardImageCacheStats counts cached artwork images and generated placeholders.
func CardImageCacheStats() (cards, labeledPlaceholders int) {
	return defaultCardImageCache.Stats()
}

// CacheCardImage stores a decoded image under its artwork ID.
func CacheCardImage(id string, img image.Image) {
	defaultCardImageCache.Cache(id, img)
}

// ClearCardImageCache clears all cached card images and cancels active and queued fetches.
func ClearCardImageCache() {
	defaultCardImageCache.Clear()
}

// IndexEmbeddedCardImages prepares the archive so the game can read each image when necessary.
func IndexEmbeddedCardImages() (int, error) {
	return defaultCardImageCache.IndexEmbeddedArchive()
}

// LoadEmbeddedCardImages loads all artwork included in the binary into the card image cache.
func LoadEmbeddedCardImages() (int, error) {
	if len(assets.CardImagesZip) == 0 {
		return 0, nil
	}
	return defaultCardImageCache.loadArchive(assets.CardImagesZip)
}

// ReloadCardImages clears the cache, indexes local artwork archives, and loads loose artwork from the active mod.
func ReloadCardImages() (int, error) {
	return defaultCardImageCache.Reload()
}

// EnqueueCardImages schedules background artwork fetches on the shared queue.
func EnqueueCardImages(arts []Artwork) {
	defaultCardImageCache.Enqueue(arts...)
}

// StartPreloadCardImages schedules background preloading on the shared queue.
func StartPreloadCardImages(priorityCards []Artwork) {
	defaultCardImageCache.Enqueue(priorityCards...)
}

// PreloadCardImages fetches the given artworks on the shared queue and waits for them to finish.
func PreloadCardImages(priorityCards []Artwork) {
	defaultCardImageCache.Preload(priorityCards)
}

func labeledBlankCard(name string) *ebiten.Image {
	return defaultCardImageCache.labeledBlank(name)
}

func loadCardImagesFromArchive(data []byte) (int, error) {
	return defaultCardImageCache.loadArchive(data)
}

func fetchAndCacheArtwork(card Artwork) {
	defaultCardImageCache.fetchAndCache(context.Background(), defaultCardImageCache.currentGen(), card)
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

func indexCardImageArchive(data []byte) (cardImageArchiveIndex, error) {
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("open card image archive: %w", err)
	}
	index := make(cardImageArchiveIndex, len(reader.File))
	for _, file := range reader.File {
		if id, ok := cardIDFromImageFilename(file.Name); ok {
			index[id] = file
		}
	}
	return index, nil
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

// CollectShopArtworks returns the distinct artworks for a city's cards for sale.
func CollectShopArtworks(city *City) []Artwork {
	if city == nil || len(city.CardsForSale) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(city.CardsForSale))
	out := make([]Artwork, 0, len(city.CardsForSale))
	for _, printing := range city.CardsForSale {
		if printing == nil || printing.Card() == nil {
			continue
		}
		art := printing.Artwork()
		if !seen[art.ID] {
			seen[art.ID] = true
			out = append(out, art)
		}
	}
	return out
}

// CollectCharacterArtworks returns the distinct artworks in a character's card collection.
func CollectCharacterArtworks(character *Character) []Artwork {
	if character == nil || len(character.CardCollection) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(character.CardCollection))
	out := make([]Artwork, 0, len(character.CardCollection))
	for printing := range character.CardCollection {
		if printing == nil || printing.Card() == nil {
			continue
		}
		art := printing.Artwork()
		if !seen[art.ID] {
			seen[art.ID] = true
			out = append(out, art)
		}
	}
	return out
}
