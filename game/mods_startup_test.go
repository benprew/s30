package game

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/benprew/s30/assets"
	"github.com/benprew/s30/game/mods"
)

func TestNewGameWithOptionsActivatesModFlag(t *testing.T) {
	t.Cleanup(func() {
		if err := mods.ActivateVanilla(mods.ActivateOptions{SkipCardImages: true}); err != nil {
			t.Fatalf("restore vanilla failed: %v", err)
		}
	})

	modDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(modDir, "mod.toml"), []byte(`
id = "cli-test-mod"
name = "CLI Test Mod"
version = "1.0.0"
`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(modDir, "text"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(modDir, "text", "Advblocks.txt"), []byte("STARTBLOCK\nCLI Mod Lore\nENDBLOCK\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	g, err := NewGameWithOptions(Options{Mod: modDir})
	if err != nil {
		t.Fatalf("NewGameWithOptions(Mod) error: %v", err)
	}
	if g == nil {
		t.Fatal("expected non-nil Game")
	}
	if mods.Active() == nil || mods.Active().Manifest.ID != "cli-test-mod" {
		t.Fatalf("Active() = %+v, want cli-test-mod", mods.Active())
	}
	lore, err := assets.ReadFile(assets.PathAdvblocksTXT)
	if err != nil || !strings.Contains(string(lore), "CLI Mod Lore") {
		t.Fatalf("Advblocks.txt = %q, %v", lore, err)
	}
}

func TestNewGameWithOptionsReturnsErrorForUnknownMod(t *testing.T) {
	if _, err := NewGameWithOptions(Options{Mod: "does-not-exist-mod-id"}); err == nil {
		t.Fatal("expected error for unknown mod")
	}
}
