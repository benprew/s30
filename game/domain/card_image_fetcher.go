package domain

import (
	"archive/zip"
	"bytes"
	"container/list"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io/fs"
	"iter"
	"maps"
	"net/http"
	"path"
	"slices"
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

type artworkState uint8

const (
	artworkQueued artworkState = iota + 1
	artworkFetching
	artworkFailed
	artworkUnavailable
	artworkReady
)

type artworkEntry struct {
	views     [len(cardViewSizes)]cardImageView
	state     artworkState
	art       Artwork
	image     *ebiten.Image
	attempts  int
	nextRetry time.Time
	queueElem *list.Element
}

type decodedArtwork struct {
	id  string
	img *image.RGBA
}
type cardImageFetchSession struct {
	completed     chan decodedArtwork
	ctx           context.Context
	cancel        context.CancelFunc
	queue         list.List
	activeWorkers int
}

func (s *cardImageFetchSession) context() context.Context {
	if s.ctx == nil {
		s.ctx, s.cancel = context.WithCancel(context.Background())
	}
	return s.ctx
}

// CardImageCache stores decoded card artwork and fetches missing images through one shared worker queue.
type CardImageCache struct {
	mu          sync.RWMutex
	session     *cardImageFetchSession
	entries     map[string]*artworkEntry
	embeddedZip cardImageArchiveIndex
	modZip      cardImageArchiveIndex
	client      *http.Client
	maxWorkers  int

	variants   list.List
	retries    map[string]Artwork
	blankImage *ebiten.Image
}

// NewCardImageCache creates an empty card image cache with bounded background workers.
func NewCardImageCache() *CardImageCache {
	return &CardImageCache{
		session:    &cardImageFetchSession{completed: make(chan decodedArtwork, cardImageMaxWorkers*2)},
		entries:    make(map[string]*artworkEntry),
		client:     &http.Client{Timeout: cardImageHTTPTimeout},
		maxWorkers: cardImageMaxWorkers,
		retries:    make(map[string]Artwork),
	}
}

var defaultCardImageCache = NewCardImageCache()

// Get returns the cached full-size card image for id if present.
func (c *CardImageCache) Get(id string) (*ebiten.Image, bool) {
	img, _ := c.lookup(id)
	return img, img != nil
}

func (c *CardImageCache) lookup(id string) (img *ebiten.Image, resolved bool) {
	c.mu.RLock()
	entry := c.entries[id]
	if entry != nil {
		switch entry.state {
		case artworkReady:
			img = entry.image
			resolved = img != nil
		case artworkUnavailable:
			resolved = true
		}
	}
	c.mu.RUnlock()
	return img, resolved
}

// Stats counts cached artwork images and generated placeholders.
func (c *CardImageCache) Stats() (cards, labeledPlaceholders int) {
	c.mu.RLock()
	for _, entry := range c.entries {
		if entry.state == artworkReady {
			cards++
		} else if entry.hasViews() {
			labeledPlaceholders++
		}
	}
	c.mu.RUnlock()
	return cards, labeledPlaceholders
}

func prepareArtwork(src image.Image) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, CardFullWidth, CardFullHeight))
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
	return dst
}

// Cache stores a decoded image under its artwork ID.
func (c *CardImageCache) Cache(id string, img image.Image) {
	ebitenImg := prepareArtwork(img)
	c.mu.Lock()
	c.setReadyLocked(id, ebitenImg, true)
	c.mu.Unlock()
}

// Enqueue schedules artwork fetches at the back of the shared queue.
func (c *CardImageCache) Enqueue(arts ...Artwork) {
	c.enqueue(false, arts)
}

// EnqueuePriority schedules artwork fetches at the front of the shared queue.
func (c *CardImageCache) EnqueuePriority(arts ...Artwork) {
	c.enqueue(true, arts)
}

// Clear removes all cached images and cancels active and queued fetches.
func (c *CardImageCache) Clear() {
	c.mu.Lock()
	old := c.session
	c.session = &cardImageFetchSession{completed: make(chan decodedArtwork, cardImageMaxWorkers*2)}
	clear(c.entries)
	clear(c.retries)
	c.variants.Init()
	c.blankImage = nil
	old.queue.Init()
	cancel := old.cancel
	c.mu.Unlock()

	if cancel != nil {
		cancel()
	}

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

func (c *CardImageCache) enqueue(priority bool, arts []Artwork) {
	if len(arts) == 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.enqueueLocked(priority, arts)
}

func (c *CardImageCache) enqueueLocked(priority bool, arts []Artwork) {
	now := time.Now()
	session := c.session
	for _, art := range arts {
		entry := c.entries[art.ID]
		if entry != nil {
			switch entry.state {
			case artworkReady, artworkFetching, artworkUnavailable:
				continue
			case artworkQueued:
				if priority && entry.queueElem != nil {
					session.queue.MoveToFront(entry.queueElem)
				}
				continue
			case artworkFailed:
				if now.Before(entry.nextRetry) {
					continue
				}
			}
		} else {
			entry = &artworkEntry{}
			c.entries[art.ID] = entry
		}
		delete(c.retries, art.ID)
		entry.state = artworkQueued
		entry.art = art
		if priority {
			entry.queueElem = session.queue.PushFront(entry)
		} else {
			entry.queueElem = session.queue.PushBack(entry)
		}
	}
	spawn := min(session.queue.Len(), c.maxWorkers-session.activeWorkers)
	var ctx context.Context
	if spawn > 0 {
		session.activeWorkers += spawn
		ctx = session.context()
	}

	for range spawn {
		go c.runWorker(session, ctx)
	}
}

func (c *CardImageCache) runWorker(session *cardImageFetchSession, ctx context.Context) {
	for {
		c.mu.Lock()
		if c.session != session || session.queue.Len() == 0 {
			session.activeWorkers--
			c.mu.Unlock()
			return
		}
		front := session.queue.Front()
		entry := session.queue.Remove(front).(*artworkEntry)
		entry.queueElem = nil
		entry.state = artworkFetching
		art := entry.art
		c.mu.Unlock()

		c.fetchAndCache(session, ctx, art)
	}
}

func (c *CardImageCache) currentSession() *cardImageFetchSession {
	c.mu.RLock()
	session := c.session
	c.mu.RUnlock()
	return session
}

func (c *CardImageCache) isCurrentSession(session *cardImageFetchSession) bool {
	c.mu.RLock()
	current := c.session == session
	c.mu.RUnlock()
	return current
}

func (c *CardImageCache) httpClient() *http.Client {
	c.mu.RLock()
	client := c.client
	c.mu.RUnlock()
	return client
}

func (c *CardImageCache) cacheForSession(session *cardImageFetchSession, id string, img image.Image) {
	if !c.isCurrentSession(session) {
		return
	}
	c.mu.Lock()
	ctx := session.context()
	c.mu.Unlock()
	result := decodedArtwork{id, prepareArtwork(img)}
	select {
	case session.completed <- result:
	case <-ctx.Done():
	}
}

// UpdateCardImages applies completed work on the game thread.
func UpdateCardImages() { defaultCardImageCache.Update() }

// Update refreshes live images and retries failed requests while a screen holds a view.
func (c *CardImageCache) Update() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for range len(c.session.completed) {
		result := <-c.session.completed
		c.setReadyLocked(result.id, result.img, false)
	}
	now := time.Now()
	for id, art := range c.retries {
		entry := c.entries[id]
		if now.Before(entry.nextRetry) {
			continue
		}
		delete(c.retries, id)
		if entry.hasViews() {
			c.enqueueLocked(true, []Artwork{art})
		}
	}
}

func (c *CardImageCache) setReadyLocked(id string, img *image.RGBA, overwrite bool) {
	entry := c.entries[id]
	if entry == nil {
		entry = &artworkEntry{}
		c.entries[id] = entry
	}
	if !overwrite && entry.state == artworkReady {
		return
	}
	if entry.queueElem != nil {
		c.session.queue.Remove(entry.queueElem)
		entry.queueElem = nil
	}
	delete(c.retries, id)
	entry.state = artworkReady
	entry.art = Artwork{}
	entry.attempts = 0
	entry.nextRetry = time.Time{}
	c.publish(entry, img)
}

func (c *CardImageCache) markUnavailableForSession(session *cardImageFetchSession, id string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.session != session {
		return
	}
	entry := c.entries[id]
	if entry != nil && entry.state == artworkReady {
		return
	}
	if entry == nil {
		entry = &artworkEntry{}
		c.entries[id] = entry
	}
	if entry.queueElem != nil {
		session.queue.Remove(entry.queueElem)
		entry.queueElem = nil
	}
	entry.state = artworkUnavailable
	entry.art = Artwork{}
	entry.attempts = 0
	entry.nextRetry = time.Time{}
}

func (c *CardImageCache) recordTransientFailure(session *cardImageFetchSession, id string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.session != session {
		return
	}
	entry := c.entries[id]
	if entry != nil && entry.state == artworkReady {
		return
	}
	if entry == nil {
		entry = &artworkEntry{}
		c.entries[id] = entry
	}
	if entry.queueElem != nil {
		session.queue.Remove(entry.queueElem)
		entry.queueElem = nil
	}
	entry.state = artworkFailed
	c.retries[id] = entry.art
	entry.art = Artwork{}
	entry.attempts++
	shift := min(entry.attempts-1, 4)
	delay := min(cardImageRetryBase<<shift, cardImageRetryMax)
	entry.nextRetry = time.Now().Add(delay)
}

func (c *CardImageCache) decodeIndexed(id string) (image.Image, bool) {
	c.mu.RLock()
	modFile := c.modZip[id]
	embeddedFile := c.embeddedZip[id]
	c.mu.RUnlock()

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

func (c *CardImageCache) fetchAndCache(session *cardImageFetchSession, ctx context.Context, card Artwork) {
	if ctx.Err() != nil || !c.isCurrentSession(session) {
		return
	}
	id := card.ID
	if img, ok := c.decodeIndexed(id); ok {
		c.cacheForSession(session, id, img)
		return
	}
	url := card.BorderCropURL
	if url == "" {
		url = card.PngURL
	}
	if url == "" {
		fmt.Printf("WARN: No image URL for card: %s\n", card.CardName)
		c.markUnavailableForSession(session, id)
		return
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		fmt.Printf("WARN: Failed to create card image request for %s: %v\n", card.CardName, err)
		c.markUnavailableForSession(session, id)
		return
	}
	req.Header.Set("User-Agent", cardImageUserAgent)
	req.Header.Set("Accept", "image/*")

	resp, err := c.httpClient().Do(req)
	if err != nil {
		if ctx.Err() != nil || !c.isCurrentSession(session) {
			return
		}
		fmt.Printf("WARN: Failed to fetch card image for %s: %v\n", card.CardName, err)
		c.recordTransientFailure(session, id)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		fmt.Printf("WARN: HTTP %d fetching card image for %s\n", resp.StatusCode, card.CardName)
		if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone {
			c.markUnavailableForSession(session, id)
			return
		}
		c.recordTransientFailure(session, id)
		return
	}

	img, _, err := image.Decode(resp.Body)
	if err != nil {
		if ctx.Err() != nil || !c.isCurrentSession(session) {
			return
		}
		fmt.Printf("WARN: Failed to decode card image for %s: %v\n", card.CardName, err)
		c.recordTransientFailure(session, id)
		return
	}

	c.cacheForSession(session, id, img)
}

func (c *CardImageCache) blankLocked() *ebiten.Image {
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

func (c *CardImageCache) drawPlaceholder(img *ebiten.Image, name string, view CardView) {
	drawCardView(img, c.blankLocked(), view)
	bounds := img.Bounds()
	face := &text.GoTextFace{Source: fonts.MtgFont, Size: 14}
	w, h := text.Measure(name, face, 0)

	x := (float64(bounds.Dx()) - w) / 2
	y := (float64(bounds.Dy()) - h) / 2

	opts := text.DrawOptions{}
	opts.GeoM.Translate(x, y)
	opts.ColorScale.ScaleWithColor(color.Black)
	text.Draw(img, name, face, &opts)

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

type artworkCollector struct {
	seen map[string]struct{}
	list []Artwork
}

func (a *artworkCollector) add(art Artwork) {
	if _, ok := a.seen[art.ID]; ok {
		return
	}
	if a.seen == nil {
		a.seen = make(map[string]struct{})
	}
	a.seen[art.ID] = struct{}{}
	a.list = append(a.list, art)
}

func (a *artworkCollector) addPrintings(printings iter.Seq[*OwnedCard]) {
	for printing := range printings {
		if printing != nil && printing.Card() != nil {
			a.add(printing.Artwork())
		}
	}
}

// CollectPriorityCards returns the distinct artworks for owned and bonus cards.
func CollectPriorityCards(player *Player) []Artwork {
	if player == nil {
		return nil
	}
	var collector artworkCollector
	collector.addPrintings(maps.Keys(player.CardCollection))
	for _, card := range player.BonusDuelCards {
		if card != nil {
			collector.add(card.DefaultArtwork())
		}
	}
	return collector.list
}

// CollectShopArtworks returns the distinct artworks for a city's cards for sale.
func CollectShopArtworks(city *City) []Artwork {
	if city == nil {
		return nil
	}
	var collector artworkCollector
	collector.addPrintings(slices.Values(city.CardsForSale))
	return collector.list
}

// CollectCharacterArtworks returns the distinct artworks in a character's card collection.
func CollectCharacterArtworks(character *Character) []Artwork {
	if character == nil {
		return nil
	}
	var collector artworkCollector
	collector.addPrintings(maps.Keys(character.CardCollection))
	return collector.list
}
