//go:build !js

package artworkstore

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
)

type fileStore struct {
	dir string
}

// Open uses the platform cache directory unless an app-private root is supplied.
func Open(root string) (Store, error) {
	if root == "" {
		dir, err := os.UserCacheDir()
		if err != nil {
			return nil, err
		}
		root = filepath.Join(dir, "s30")
	}
	return fileStore{dir: filepath.Join(root, "card-art-v1")}, nil
}

func (s fileStore) path(url string) string {
	return filepath.Join(s.dir, fmt.Sprintf("%x.img", sha256.Sum256([]byte(url))))
}

func (s fileStore) Get(url string) ([]byte, error) {
	f, err := os.Open(s.path(url))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return ReadImage(f)
}

func (s fileStore) Put(url string, data []byte) error {
	if len(data) > MaxImageBytes {
		return ErrTooLarge
	}
	if err := os.MkdirAll(s.dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(s.dir, ".art-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, writeErr := f.Write(data)
	closeErr := f.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), s.path(url))
}
