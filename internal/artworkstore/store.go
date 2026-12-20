// Package artworkstore persists downloaded card images without interpreting their contents.
package artworkstore

import (
	"errors"
	"io"
)

// MaxImageBytes limits the encoded size of a single downloaded or cached image.
const MaxImageBytes = 2 << 20

var ErrTooLarge = errors.New("artwork exceeds 2 MiB")

// ReadImage rejects oversized inputs even when their length is unknown.
func ReadImage(r io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, MaxImageBytes+1))
	if len(data) > MaxImageBytes {
		return nil, ErrTooLarge
	}
	return data, err
}

// Store associates the original image bytes with their download URL.
type Store interface {
	Get(url string) ([]byte, error)
	Put(url string, data []byte) error
}
