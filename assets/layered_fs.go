package assets

import (
	"errors"
	"io"
	"io/fs"
	"path"
	"sort"
	"strings"
	"time"
)

// Layer holds one filesystem in a LayeredFS stack and optional rules that hide
// lower layers.
type Layer struct {
	FS          fs.FS
	ReplaceDirs map[string]bool
	RemoveFiles map[string]bool
}

// LayeredFS resolves paths across an ordered list of layers. Index 0 has the
// highest priority.
type LayeredFS struct {
	layers []Layer
}

// NewLayeredFS creates a LayeredFS from layers ordered from highest to lowest
// priority.
func NewLayeredFS(layers ...Layer) *LayeredFS {
	copied := make([]Layer, 0, len(layers))
	for _, layer := range layers {
		if layer.FS == nil && len(layer.ReplaceDirs) == 0 && len(layer.RemoveFiles) == 0 {
			continue
		}
		copied = append(copied, Layer{
			FS:          layer.FS,
			ReplaceDirs: normalizePathSet(layer.ReplaceDirs),
			RemoveFiles: normalizePathSet(layer.RemoveFiles),
		})
	}
	return &LayeredFS{layers: copied}
}

func normalizePathSet(in map[string]bool) map[string]bool {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]bool, len(in))
	for raw, enabled := range in {
		if !enabled {
			continue
		}
		cleaned := cleanLayerPath(raw)
		if cleaned != "" {
			out[cleaned] = true
		}
	}
	return out
}

func cleanLayerPath(p string) string {
	p = strings.TrimSpace(p)
	p = strings.TrimLeft(p, "/")
	if p == "" {
		return ""
	}
	cleaned := path.Clean(p)
	if cleaned == "." {
		return "."
	}
	if !fs.ValidPath(cleaned) {
		return ""
	}
	return cleaned
}

func isCoveredByDir(name string, dirs map[string]bool) bool {
	if len(dirs) == 0 {
		return false
	}
	if dirs["."] || dirs[name] {
		return true
	}
	cur := name
	for {
		dir := path.Dir(cur)
		if dir == "." || dir == cur {
			return false
		}
		if dirs[dir] {
			return true
		}
		cur = dir
	}
}

func joinFSPath(dir, name string) string {
	if dir == "." {
		return name
	}
	return dir + "/" + name
}

// Open opens the named file or merged directory from the highest-priority layer
// that contains it.
func (l *LayeredFS) Open(name string) (fs.File, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrInvalid}
	}

	for _, layer := range l.layers {
		if layer.FS != nil {
			info, err := fs.Stat(layer.FS, name)
			if err == nil {
				if info.IsDir() {
					return l.openDir(name, info)
				}
				return layer.FS.Open(name)
			}
			if !errors.Is(err, fs.ErrNotExist) {
				return nil, err
			}
		}

		if layer.ReplaceDirs[name] {
			return l.openDir(name, syntheticDirInfo(name))
		}
		if isCoveredByDir(name, layer.ReplaceDirs) || isCoveredByDir(name, layer.RemoveFiles) {
			return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
		}
	}

	if name == "." {
		return l.openDir(".", syntheticDirInfo("."))
	}
	return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
}

// HidesLowerLayers reports whether a layer hides lower-priority files at name.
func (l *LayeredFS) HidesLowerLayers(name string) bool {
	if !fs.ValidPath(name) {
		return false
	}
	for _, layer := range l.layers {
		if isCoveredByDir(name, layer.ReplaceDirs) || isCoveredByDir(name, layer.RemoveFiles) {
			return true
		}
	}
	return false
}

// Stat returns file information for the named file or directory.
func (l *LayeredFS) Stat(name string) (fs.FileInfo, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "stat", Path: name, Err: fs.ErrInvalid}
	}

	for _, layer := range l.layers {
		if layer.FS != nil {
			info, err := fs.Stat(layer.FS, name)
			if err == nil {
				return info, nil
			}
			if !errors.Is(err, fs.ErrNotExist) {
				return nil, err
			}
		}

		if layer.ReplaceDirs[name] {
			return syntheticDirInfo(name), nil
		}
		if isCoveredByDir(name, layer.ReplaceDirs) || isCoveredByDir(name, layer.RemoveFiles) {
			return nil, &fs.PathError{Op: "stat", Path: name, Err: fs.ErrNotExist}
		}
	}

	if name == "." {
		return syntheticDirInfo("."), nil
	}
	return nil, &fs.PathError{Op: "stat", Path: name, Err: fs.ErrNotExist}
}

// ReadFile reads the named file from the highest-priority layer that contains
// it.
func (l *LayeredFS) ReadFile(name string) ([]byte, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "readfile", Path: name, Err: fs.ErrInvalid}
	}

	for _, layer := range l.layers {
		if layer.FS != nil {
			data, err := fs.ReadFile(layer.FS, name)
			if err == nil {
				return data, nil
			}
			if !errors.Is(err, fs.ErrNotExist) {
				return nil, err
			}
		}

		if isCoveredByDir(name, layer.ReplaceDirs) || isCoveredByDir(name, layer.RemoveFiles) {
			return nil, &fs.PathError{Op: "readfile", Path: name, Err: fs.ErrNotExist}
		}
	}

	return nil, &fs.PathError{Op: "readfile", Path: name, Err: fs.ErrNotExist}
}

// ReadDir reads the named directory and merges entries across all visible
// layers, sorted by name.
func (l *LayeredFS) ReadDir(name string) ([]fs.DirEntry, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: fs.ErrInvalid}
	}

	merged := make(map[string]fs.DirEntry)
	removed := make(map[string]bool)
	foundDir := false

	for _, layer := range l.layers {
		if layer.FS != nil {
			info, statErr := fs.Stat(layer.FS, name)
			if statErr == nil {
				if !info.IsDir() {
					if !foundDir {
						return nil, &fs.PathError{Op: "readdir", Path: name, Err: errors.New("not a directory")}
					}
				} else {
					foundDir = true
					entries, err := fs.ReadDir(layer.FS, name)
					if err != nil {
						return nil, err
					}
					for _, entry := range entries {
						childPath := joinFSPath(name, entry.Name())
						if removed[childPath] {
							continue
						}
						if _, exists := merged[entry.Name()]; !exists {
							merged[entry.Name()] = entry
						}
					}
				}
			} else if !errors.Is(statErr, fs.ErrNotExist) {
				return nil, statErr
			}
		}

		if layer.ReplaceDirs[name] {
			foundDir = true
			break
		}
		if isCoveredByDir(name, layer.ReplaceDirs) || isCoveredByDir(name, layer.RemoveFiles) {
			break
		}

		for removedPath := range layer.RemoveFiles {
			removed[removedPath] = true
		}
	}

	if !foundDir {
		if name == "." {
			return nil, nil
		}
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: fs.ErrNotExist}
	}

	out := make([]fs.DirEntry, 0, len(merged))
	for _, entry := range merged {
		out = append(out, entry)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Name() < out[j].Name()
	})
	return out, nil
}

func (l *LayeredFS) openDir(name string, info fs.FileInfo) (fs.ReadDirFile, error) {
	entries, err := l.ReadDir(name)
	if err != nil {
		return nil, err
	}
	return &layeredDir{
		name:    name,
		info:    info,
		entries: entries,
	}, nil
}

type layeredDir struct {
	name    string
	info    fs.FileInfo
	entries []fs.DirEntry
	offset  int
}

func (d *layeredDir) Stat() (fs.FileInfo, error) {
	return d.info, nil
}

func (d *layeredDir) Read([]byte) (int, error) {
	return 0, &fs.PathError{Op: "read", Path: d.name, Err: errors.New("is a directory")}
}

func (d *layeredDir) Close() error {
	return nil
}

func (d *layeredDir) ReadDir(n int) ([]fs.DirEntry, error) {
	remaining := len(d.entries) - d.offset
	if n <= 0 {
		out := d.entries[d.offset:]
		d.offset = len(d.entries)
		return out, nil
	}
	if remaining == 0 {
		return nil, io.EOF
	}
	if n > remaining {
		n = remaining
	}
	out := d.entries[d.offset : d.offset+n]
	d.offset += n
	return out, nil
}

type dirFileInfo string

func syntheticDirInfo(name string) fs.FileInfo {
	if name == "." {
		return dirFileInfo(".")
	}
	return dirFileInfo(path.Base(name))
}

func (d dirFileInfo) Name() string       { return string(d) }
func (d dirFileInfo) Size() int64        { return 0 }
func (d dirFileInfo) Mode() fs.FileMode  { return fs.ModeDir | 0o555 }
func (d dirFileInfo) ModTime() time.Time { return time.Time{} }
func (d dirFileInfo) IsDir() bool        { return true }
func (d dirFileInfo) Sys() any           { return nil }
