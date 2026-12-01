package assets

import (
	"errors"
	"io"
	"io/fs"
	"testing"
	"testing/fstest"
)

func TestLayeredFSOverlayPrecedence(t *testing.T) {
	base := fstest.MapFS{
		"text/a.txt":        {Data: []byte("base-a")},
		"text/b.txt":        {Data: []byte("base-b")},
		"configs/rogues/1":  {Data: []byte("rogue-1")},
		"configs/rogues/2":  {Data: []byte("rogue-2")},
	}
	mid := fstest.MapFS{
		"text/b.txt": {Data: []byte("mid-b")},
		"text/c.txt": {Data: []byte("mid-c")},
	}
	top := fstest.MapFS{
		"text/b.txt": {Data: []byte("top-b")},
		"text/d.txt": {Data: []byte("top-d")},
	}

	lfs := NewLayeredFS(
		Layer{FS: top},
		Layer{FS: mid},
		Layer{FS: base},
	)

	cases := map[string]string{
		"text/a.txt":       "base-a",
		"text/b.txt":       "top-b",
		"text/c.txt":       "mid-c",
		"text/d.txt":       "top-d",
		"configs/rogues/1": "rogue-1",
	}
	for path, want := range cases {
		got, err := fs.ReadFile(lfs, path)
		if err != nil {
			t.Fatalf("ReadFile(%q) error: %v", path, err)
		}
		if string(got) != want {
			t.Fatalf("ReadFile(%q) = %q, want %q", path, got, want)
		}
	}

	entries, err := fs.ReadDir(lfs, "text")
	if err != nil {
		t.Fatalf("ReadDir(text) error: %v", err)
	}
	wantNames := []string{"a.txt", "b.txt", "c.txt", "d.txt"}
	if len(entries) != len(wantNames) {
		t.Fatalf("ReadDir(text) len = %d, want %d", len(entries), len(wantNames))
	}
	for i, want := range wantNames {
		if entries[i].Name() != want {
			t.Fatalf("entries[%d].Name() = %q, want %q", i, entries[i].Name(), want)
		}
	}

	if err := fstest.TestFS(lfs, "text/a.txt", "text/b.txt", "text/c.txt", "text/d.txt", "configs/rogues/1", "configs/rogues/2"); err != nil {
		t.Fatalf("fstest.TestFS failed: %v", err)
	}
}

func TestLayeredFSReplaceDirs(t *testing.T) {
	base := fstest.MapFS{
		"configs/rogues/arzakon.toml":    {Data: []byte("base-arzakon")},
		"configs/rogues/witch.toml":      {Data: []byte("base-witch")},
		"configs/rogues/sub/nested.toml": {Data: []byte("base-nested")},
		"configs/quests/quests.toml":     {Data: []byte("base-quests")},
	}
	mod := fstest.MapFS{
		"configs/rogues/kaervek.toml": {Data: []byte("mod-kaervek")},
	}

	lfs := NewLayeredFS(
		Layer{
			FS: mod,
			ReplaceDirs: map[string]bool{
				"configs/rogues": true,
				"configs/quests": true,
			},
		},
		Layer{FS: base},
	)

	if _, err := fs.ReadFile(lfs, "configs/rogues/arzakon.toml"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("expected ErrNotExist for replaced base rogue, got %v", err)
	}
	if _, err := fs.ReadFile(lfs, "configs/rogues/sub/nested.toml"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("expected ErrNotExist for nested replaced base rogue, got %v", err)
	}
	if _, err := fs.ReadFile(lfs, "configs/quests/quests.toml"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("expected ErrNotExist for replaced empty quests dir, got %v", err)
	}

	got, err := fs.ReadFile(lfs, "configs/rogues/kaervek.toml")
	if err != nil || string(got) != "mod-kaervek" {
		t.Fatalf("ReadFile(kaervek) = %q, %v; want mod-kaervek", got, err)
	}

	rogueEntries, err := fs.ReadDir(lfs, "configs/rogues")
	if err != nil {
		t.Fatalf("ReadDir(configs/rogues) error: %v", err)
	}
	if len(rogueEntries) != 1 || rogueEntries[0].Name() != "kaervek.toml" {
		t.Fatalf("ReadDir(configs/rogues) = %v, want [kaervek.toml]", rogueEntries)
	}

	questEntries, err := fs.ReadDir(lfs, "configs/quests")
	if err != nil {
		t.Fatalf("ReadDir(configs/quests) error: %v", err)
	}
	if len(questEntries) != 0 {
		t.Fatalf("ReadDir(configs/quests) len = %d, want 0", len(questEntries))
	}

	if err := fstest.TestFS(lfs, "configs/rogues/kaervek.toml"); err != nil {
		t.Fatalf("fstest.TestFS failed: %v", err)
	}
}

func TestLayeredFSRemoveFiles(t *testing.T) {
	base := fstest.MapFS{
		"configs/rogues/a.toml": {Data: []byte("base-a")},
		"configs/rogues/b.toml": {Data: []byte("base-b")},
		"configs/rogues/c.toml": {Data: []byte("base-c")},
	}
	mod := fstest.MapFS{
		"configs/rogues/c.toml": {Data: []byte("mod-c")},
	}

	lfs := NewLayeredFS(
		Layer{
			FS: mod,
			RemoveFiles: map[string]bool{
				"configs/rogues/b.toml": true,
				// Mod file at the same path still wins over RemoveFiles.
				"configs/rogues/c.toml": true,
			},
		},
		Layer{FS: base},
	)

	if _, err := fs.ReadFile(lfs, "configs/rogues/b.toml"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("expected ErrNotExist for removed file, got %v", err)
	}
	gotC, err := fs.ReadFile(lfs, "configs/rogues/c.toml")
	if err != nil || string(gotC) != "mod-c" {
		t.Fatalf("ReadFile(c.toml) = %q, %v; want mod-c", gotC, err)
	}

	entries, err := fs.ReadDir(lfs, "configs/rogues")
	if err != nil {
		t.Fatalf("ReadDir error: %v", err)
	}
	want := []string{"a.toml", "c.toml"}
	if len(entries) != len(want) {
		t.Fatalf("ReadDir len = %d, want %d", len(entries), len(want))
	}
	for i, w := range want {
		if entries[i].Name() != w {
			t.Fatalf("entries[%d] = %q, want %q", i, entries[i].Name(), w)
		}
	}
}

func TestLayeredFSInvalidPathsAndDirPagination(t *testing.T) {
	base := fstest.MapFS{
		"dir/1.txt": {Data: []byte("1")},
		"dir/2.txt": {Data: []byte("2")},
		"dir/3.txt": {Data: []byte("3")},
	}
	lfs := NewLayeredFS(Layer{FS: base})

	for _, bad := range []string{"../secret", "/abs/path", "dir//1.txt", ""} {
		if _, err := lfs.Open(bad); !errors.Is(err, fs.ErrInvalid) {
			t.Fatalf("Open(%q) err = %v, want fs.ErrInvalid", bad, err)
		}
		if _, err := lfs.ReadFile(bad); !errors.Is(err, fs.ErrInvalid) {
			t.Fatalf("ReadFile(%q) err = %v, want fs.ErrInvalid", bad, err)
		}
		if _, err := lfs.ReadDir(bad); !errors.Is(err, fs.ErrInvalid) {
			t.Fatalf("ReadDir(%q) err = %v, want fs.ErrInvalid", bad, err)
		}
	}

	f, err := lfs.Open("dir")
	if err != nil {
		t.Fatalf("Open(dir) error: %v", err)
	}
	defer f.Close()

	dirFile, ok := f.(fs.ReadDirFile)
	if !ok {
		t.Fatalf("expected fs.ReadDirFile")
	}

	chunk1, err := dirFile.ReadDir(2)
	if err != nil || len(chunk1) != 2 {
		t.Fatalf("chunk1 = %d, %v; want 2, nil", len(chunk1), err)
	}
	chunk2, err := dirFile.ReadDir(2)
	if err != nil || len(chunk2) != 1 {
		t.Fatalf("chunk2 = %d, %v; want 1, nil", len(chunk2), err)
	}
	chunk3, err := dirFile.ReadDir(2)
	if !errors.Is(err, io.EOF) || len(chunk3) != 0 {
		t.Fatalf("chunk3 = %d, %v; want 0, io.EOF", len(chunk3), err)
	}
}

func TestLayeredFSNormalizesLayerConfigAndCopiesMaps(t *testing.T) {
	base := fstest.MapFS{
		"configs/rogues/a.toml": {Data: []byte("base-a")},
		"text/hint.txt":         {Data: []byte("base-hint")},
	}
	replaceDirs := map[string]bool{"/configs/rogues/": true}
	removeFiles := map[string]bool{"/text/hint.txt": true}

	lfs := NewLayeredFS(
		Layer{FS: fstest.MapFS{}, ReplaceDirs: replaceDirs, RemoveFiles: removeFiles},
		Layer{FS: base},
	)

	// Mutating caller maps after construction must not affect LayeredFS.
	delete(replaceDirs, "/configs/rogues/")
	delete(removeFiles, "/text/hint.txt")

	if _, err := fs.ReadFile(lfs, "configs/rogues/a.toml"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("expected ErrNotExist for replaced dir, got %v", err)
	}
	if _, err := fs.ReadFile(lfs, "text/hint.txt"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("expected ErrNotExist for removed file, got %v", err)
	}
}
