//go:build !js

package mods

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
)

func writeZipFile(t *testing.T, dst string, files map[string]string) {
	t.Helper()
	f, err := os.Create(dst)
	if err != nil {
		t.Fatalf("create %q: %v", dst, err)
	}
	defer f.Close()

	zw := zip.NewWriter(f)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create %q: %v", name, err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatalf("zip write %q: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
}

func TestDiscoverFindsZipDirAndIsolatesBrokenMods(t *testing.T) {
	dir := t.TempDir()
	SetModsDir(dir)
	t.Cleanup(func() { SetModsDir("") })

	// 1. Valid unpacked directory mod.
	unpackedDir := filepath.Join(dir, "alpha_dir")
	if err := os.MkdirAll(unpackedDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(unpackedDir, "mod.toml"), []byte(`
id = "alpha-dir"
name = "Alpha Dir Mod"
version = "1.0.0"
`), 0o644); err != nil {
		t.Fatal(err)
	}

	// 2. Valid zip mod with single root folder.
	writeZipFile(t, filepath.Join(dir, "beta.zip"), map[string]string{
		"beta-wrapper/mod.toml": `
id = "beta-zip"
name = "Beta Zip Mod"
version = "2.1.0"
`,
	})

	// 3. Corrupt zip file must be isolated as an invalid Mod entry.
	if err := os.WriteFile(filepath.Join(dir, "broken.zip"), []byte("not-a-zip"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 4. Directory with bad mod.toml must be isolated as an invalid Mod entry.
	badDir := filepath.Join(dir, "bad_dir")
	if err := os.MkdirAll(badDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(badDir, "mod.toml"), []byte(`id = "vanilla"`), 0o644); err != nil {
		t.Fatal(err)
	}

	discovered, err := Discover()
	if err != nil {
		t.Fatalf("Discover() error: %v", err)
	}

	byID := map[string]*Mod{}
	invalidCount := 0
	for _, m := range discovered {
		if m.Valid() {
			byID[m.Manifest.ID] = m
		} else {
			invalidCount++
		}
	}

	if byID["alpha-dir"] == nil || byID["alpha-dir"].Source != SourceDir {
		t.Fatalf("missing or wrong source for alpha-dir: %+v", byID["alpha-dir"])
	}
	if byID["beta-zip"] == nil || byID["beta-zip"].Source != SourceZip {
		t.Fatalf("missing or wrong source for beta-zip: %+v", byID["beta-zip"])
	}
	if invalidCount < 2 {
		t.Fatalf("invalidCount = %d, want at least 2", invalidCount)
	}

	// Resolve works by ID, zip path, and directory path.
	if m, err := Resolve("beta-zip"); err != nil || m.Manifest.ID != "beta-zip" {
		t.Fatalf("Resolve(beta-zip) = %+v, %v", m, err)
	}
	if m, err := Resolve(filepath.Join(dir, "beta.zip")); err != nil || m.Manifest.ID != "beta-zip" {
		t.Fatalf("Resolve(zip path) = %+v, %v", m, err)
	}
	if m, err := Resolve(unpackedDir); err != nil || m.Manifest.ID != "alpha-dir" {
		t.Fatalf("Resolve(dir path) = %+v, %v", m, err)
	}
}

func TestExternalModOverridesBuiltInWithSameID(t *testing.T) {
	builtIn := discoverBuiltInFromFS(fstest.MapFS{
		"shared-mod/mod.toml": {Data: []byte(`
id = "shared-mod"
name = "Built-In Version"
version = "1.0.0"
`)},
	})
	external := []*Mod{
		{
			Manifest: Manifest{ID: "shared-mod", Name: "Local Override", Version: "1.1.0"},
			Source:   SourceDir,
			Location: "/tmp/shared-mod",
		},
	}

	merged := mergeDiscoveredMods(builtIn, external)
	if len(merged) != 1 {
		t.Fatalf("merged len = %d, want 1", len(merged))
	}
	if merged[0].Source != SourceDir || merged[0].Manifest.Name != "Local Override" {
		t.Fatalf("expected external mod to override built-in, got %+v", merged[0])
	}
}
