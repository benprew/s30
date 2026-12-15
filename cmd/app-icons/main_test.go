package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestPackagedIconsMatchSource(t *testing.T) {
	root := filepath.Join("..", "..")
	out := t.TempDir()
	if err := generate(filepath.Join(root, "assets/art/app-icon.jpeg"), out); err != nil {
		t.Fatal(err)
	}
	err := filepath.WalkDir(out, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		name, err := filepath.Rel(out, path)
		if err != nil {
			return err
		}
		want, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		got, err := os.ReadFile(filepath.Join(root, name))
		if err != nil || !bytes.Equal(got, want) {
			t.Errorf("run make icons to update %s", name)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
