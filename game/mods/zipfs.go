package mods

import (
	"archive/zip"
	"fmt"
	"io"
	"io/fs"
	"path"
	"strings"
)

const (
	maxModFileSize  uint64 = 64 << 20  // 64 MiB per file
	maxModTotalSize uint64 = 512 << 20 // 512 MiB total uncompressed
)

func openZipModFS(zipPath string) (fs.FS, io.Closer, error) {
	rc, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, nil, fmt.Errorf("open zip %q: %w", zipPath, err)
	}
	fsys, err := newSafeZipFS(&rc.Reader)
	if err != nil {
		_ = rc.Close()
		return nil, nil, err
	}
	return fsys, rc, nil
}

func newSafeZipFS(zr *zip.Reader) (fs.FS, error) {
	var totalBytes uint64
	hasRootManifest := false
	singleRoot := ""
	multipleRoots := false

	for _, f := range zr.File {
		if err := validateZipEntry(f); err != nil {
			return nil, err
		}
		if f.UncompressedSize64 > maxModFileSize {
			return nil, fmt.Errorf("zip entry %q exceeds max file size (%d bytes)", f.Name, maxModFileSize)
		}
		totalBytes += f.UncompressedSize64
		if totalBytes > maxModTotalSize {
			return nil, fmt.Errorf("zip archive exceeds max total uncompressed size (%d bytes)", maxModTotalSize)
		}

		cleanName := strings.TrimSuffix(f.Name, "/")
		if cleanName == "" || isIgnoredModEntry(cleanName) {
			continue
		}
		if cleanName == manifestFilename {
			hasRootManifest = true
			continue
		}

		top, _, hasSlash := strings.Cut(cleanName, "/")
		if !hasSlash && !f.FileInfo().IsDir() {
			multipleRoots = true
			continue
		}
		if singleRoot == "" {
			singleRoot = top
		} else if singleRoot != top {
			multipleRoots = true
		}
	}

	var base fs.FS = zr
	if !hasRootManifest && !multipleRoots && singleRoot != "" {
		if _, err := fs.Stat(zr, singleRoot+"/"+manifestFilename); err == nil {
			sub, subErr := fs.Sub(zr, singleRoot)
			if subErr != nil {
				return nil, fmt.Errorf("unwrap zip root %q: %w", singleRoot, subErr)
			}
			base = sub
		}
	}

	return filteredModFS{base: base}, nil
}

func validateZipEntry(f *zip.File) error {
	name := f.Name
	if name == "" || strings.HasPrefix(name, "/") || strings.Contains(name, `\`) {
		return fmt.Errorf("unsafe zip entry path %q", name)
	}
	if f.Mode()&fs.ModeSymlink != 0 {
		return fmt.Errorf("zip entry %q is a symlink, which is not allowed", name)
	}
	trimmed := strings.TrimSuffix(name, "/")
	if trimmed != "" && !fs.ValidPath(trimmed) {
		return fmt.Errorf("unsafe zip entry path %q", name)
	}
	return nil
}

func isIgnoredModEntry(p string) bool {
	if p == "__MACOSX" || strings.HasPrefix(p, "__MACOSX/") {
		return true
	}
	base := path.Base(p)
	return base == ".DS_Store" || base == "Thumbs.db"
}

type filteredModFS struct {
	base fs.FS
}

func (f filteredModFS) Open(name string) (fs.File, error) {
	if isIgnoredModEntry(name) {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	}
	return f.base.Open(name)
}

func (f filteredModFS) ReadFile(name string) ([]byte, error) {
	if isIgnoredModEntry(name) {
		return nil, &fs.PathError{Op: "readfile", Path: name, Err: fs.ErrNotExist}
	}
	return fs.ReadFile(f.base, name)
}

func (f filteredModFS) ReadDir(name string) ([]fs.DirEntry, error) {
	if isIgnoredModEntry(name) {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: fs.ErrNotExist}
	}
	entries, err := fs.ReadDir(f.base, name)
	if err != nil {
		return nil, err
	}
	out := make([]fs.DirEntry, 0, len(entries))
	for _, e := range entries {
		child := e.Name()
		if name != "." {
			child = name + "/" + child
		}
		if isIgnoredModEntry(child) {
			continue
		}
		out = append(out, e)
	}
	return out, nil
}
