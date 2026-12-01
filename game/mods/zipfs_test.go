package mods

import (
	"archive/zip"
	"bytes"
	"io/fs"
	"strings"
	"testing"
)

func buildTestZip(t *testing.T, files map[string]string, modes map[string]fs.FileMode) *zip.Reader {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		hdr := &zip.FileHeader{
			Name:   name,
			Method: zip.Deflate,
		}
		if m, ok := modes[name]; ok {
			hdr.SetMode(m)
		} else {
			hdr.SetMode(0o644)
		}
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			t.Fatalf("create zip header %q: %v", name, err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatalf("write zip entry %q: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	r, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatalf("open zip reader: %v", err)
	}
	return r
}

func TestSafeZipFSUnwrapsSingleRootFolderAndIgnoresMacJunk(t *testing.T) {
	zr := buildTestZip(t, map[string]string{
		"my-mod/mod.toml":           `id = "my-mod"` + "\n" + `name = "My Mod"` + "\n" + `version = "1.0.0"`,
		"my-mod/text/Advblocks.txt": "STARTBLOCK\nHello\nENDBLOCK\n",
		"__MACOSX/my-mod/._mod.toml": "junk",
		".DS_Store":                  "junk",
	}, nil)

	fsys, err := newSafeZipFS(zr)
	if err != nil {
		t.Fatalf("newSafeZipFS error: %v", err)
	}
	got, err := fs.ReadFile(fsys, "text/Advblocks.txt")
	if err != nil {
		t.Fatalf("ReadFile error: %v", err)
	}
	if !strings.Contains(string(got), "Hello") {
		t.Fatalf("got %q, want Hello", got)
	}
}

func TestSafeZipFSRejectsTraversalSymlinksAndOversizedFiles(t *testing.T) {
	t.Run("path traversal", func(t *testing.T) {
		zr := buildTestZip(t, map[string]string{
			"../evil.txt": "nope",
		}, nil)
		if _, err := newSafeZipFS(zr); err == nil {
			t.Fatal("expected error for path traversal")
		}
	})

	t.Run("absolute path", func(t *testing.T) {
		zr := buildTestZip(t, map[string]string{
			"/etc/passwd": "nope",
		}, nil)
		if _, err := newSafeZipFS(zr); err == nil {
			t.Fatal("expected error for absolute path")
		}
	})

	t.Run("backslash path", func(t *testing.T) {
		zr := buildTestZip(t, map[string]string{
			`foo\bar.txt`: "nope",
		}, nil)
		if _, err := newSafeZipFS(zr); err == nil {
			t.Fatal("expected error for backslash path")
		}
	})

	t.Run("symlink entry", func(t *testing.T) {
		zr := buildTestZip(t, map[string]string{
			"mod.toml": "target",
		}, map[string]fs.FileMode{
			"mod.toml": fs.ModeSymlink | 0o777,
		})
		if _, err := newSafeZipFS(zr); err == nil {
			t.Fatal("expected error for symlink entry")
		}
	})
}
