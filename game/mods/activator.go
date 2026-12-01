package mods

import (
	"fmt"
	"io"
	"io/fs"
	"sync"

	_ "github.com/benprew/mage-go/cards"
	mage "github.com/benprew/mage-go/pkg/mage"
	"github.com/benprew/s30/assets"
	gameaudio "github.com/benprew/s30/game/audio"
	"github.com/benprew/s30/game/domain"
	"github.com/benprew/s30/game/ui/elements"
	"github.com/benprew/s30/game/ui/fonts"
	"github.com/benprew/s30/game/ui/imageutil"
)

// ActivateOptions configures side effects during mod activation.
type ActivateOptions struct {
	Audio          *gameaudio.AudioManager
	ValidateCard   func(name string) error
	ClearCaches    func()
	SkipCardImages bool
}

var (
	activeMu     sync.Mutex
	activeMod    *Mod
	activeCloser io.Closer
)

// Active returns the currently active mod, or nil when running Vanilla.
func Active() *Mod {
	activeMu.Lock()
	defer activeMu.Unlock()
	return activeMod
}

// DefaultCardValidator verifies that a card name is registered in mage-go.
func DefaultCardValidator(name string) error {
	if !mage.CardRegistered(name) {
		return fmt.Errorf("card not implemented in rules engine")
	}
	return nil
}

// Activate switches the game's active asset filesystem and reloads all domain
// data, fonts, and caches transactionally. Passing nil activates Vanilla.
func Activate(mod *Mod, opts ActivateOptions) error {
	if mod == nil {
		return ActivateVanilla(opts)
	}
	if mod.Err != nil {
		return mod.Err
	}

	activeMu.Lock()
	defer activeMu.Unlock()

	modFS, closer, err := mod.OpenFS()
	if err != nil {
		return fmt.Errorf("open mod %q: %w", mod.Manifest.ID, err)
	}

	layered := assets.NewLayeredFS(
		assets.Layer{
			FS:          modFS,
			ReplaceDirs: mod.Manifest.replaceDirSet(),
			RemoveFiles: mod.Manifest.removeFileSet(),
		},
		assets.Layer{FS: assets.BaseFS()},
	)

	prevFS := assets.FS()
	assets.SetActiveFS(layered)

	reloadOpts := domain.ReloadOptions{
		Cards:             mod.Manifest.ToDomainCardFilters(),
		ValidateRogueCard: DefaultCardValidator,
	}
	if opts.ValidateCard != nil {
		reloadOpts.ValidateCard = opts.ValidateCard
		reloadOpts.ValidateRogueCard = opts.ValidateCard
	} else if modOverridesCardDB(modFS) {
		reloadOpts.ValidateCard = DefaultCardValidator
	}

	if err := fonts.Reload(); err != nil {
		assets.SetActiveFS(prevFS)
		closeQuietly(closer)
		return fmt.Errorf("reload fonts for mod %q: %w", mod.Manifest.ID, err)
	}

	if err := domain.Reload(reloadOpts); err != nil {
		assets.SetActiveFS(prevFS)
		_ = fonts.Reload()
		closeQuietly(closer)
		return fmt.Errorf("reload data for mod %q: %w", mod.Manifest.ID, err)
	}

	closeQuietly(activeCloser)
	activeMod = mod
	activeCloser = closer

	clearRuntimeCaches(opts)
	if !opts.SkipCardImages {
		if _, err := domain.ReloadCardImages(); err != nil {
			return fmt.Errorf("reload card images for mod %q: %w", mod.Manifest.ID, err)
		}
	}
	return nil
}

// ActivateVanilla restores the embedded vanilla asset filesystem and reloads
// all domain data, fonts, and caches.
func ActivateVanilla(opts ActivateOptions) error {
	activeMu.Lock()
	defer activeMu.Unlock()

	prevFS := assets.FS()
	assets.Reset()

	if err := fonts.Reload(); err != nil {
		assets.SetActiveFS(prevFS)
		return fmt.Errorf("reload vanilla fonts: %w", err)
	}

	if err := domain.Reload(domain.ReloadOptions{}); err != nil {
		assets.SetActiveFS(prevFS)
		_ = fonts.Reload()
		return fmt.Errorf("reload vanilla data: %w", err)
	}

	closeQuietly(activeCloser)
	activeMod = nil
	activeCloser = nil

	clearRuntimeCaches(opts)
	if !opts.SkipCardImages {
		if _, err := domain.ReloadCardImages(); err != nil {
			return fmt.Errorf("reload vanilla card images: %w", err)
		}
	}
	return nil
}

func clearRuntimeCaches(opts ActivateOptions) {
	elements.ClearRenderedTextCache()
	imageutil.ResetRegistry()
	if opts.Audio != nil {
		opts.Audio.Reload()
	}
	if opts.ClearCaches != nil {
		opts.ClearCaches()
	}
}

func modOverridesCardDB(modFS fs.FS) bool {
	if _, err := fs.Stat(modFS, assets.PathCardsPlainJSON); err == nil {
		return true
	}
	if _, err := fs.Stat(modFS, assets.PathCardsJSON); err == nil {
		return true
	}
	return false
}

func closeQuietly(c io.Closer) {
	if c != nil {
		_ = c.Close()
	}
}
