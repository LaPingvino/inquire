// Package assets gathers the pictures an imported file names into a
// bundle's assets/ folder, and hands them out again beside an exported
// file.
package assets

import (
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/model"
)

// ReadFunc gives the bytes of a file an imported file names by a
// relative path (false: not there).
type ReadFunc func(name string) ([]byte, bool)

// WriteFunc takes a file an exported file names by a relative path.
type WriteFunc func(name string, data []byte) error

// Beside reads files by their path relative to dir, never from outside
// it: a picture named ../x or /x is not read (a downloaded page must not
// pull other files into the document).
func Beside(dir string) ReadFunc {
	return func(name string) ([]byte, bool) {
		if !inside(name) {
			return nil, false
		}
		d, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
		return d, err == nil
	}
}

// Into writes files into dir, never outside it.
func Into(dir string) WriteFunc {
	return func(name string, data []byte) error {
		if !inside(name) {
			return nil
		}
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		return os.WriteFile(p, data, 0o644)
	}
}

// inside reports whether a relative path stays in its folder.
func inside(name string) bool {
	name = filepath.ToSlash(name)
	if path.IsAbs(name) || filepath.IsAbs(filepath.FromSlash(name)) || filepath.VolumeName(filepath.FromSlash(name)) != "" {
		return false
	}
	name = path.Clean(name)
	return name != ".." && !strings.HasPrefix(name, "../")
}

// Gather reads the local pictures the blocks name through read into
// files as assets/NAME and points the pictures there. Pictures that are
// URLs or missing are left as they are; a nil read reads none.
func Gather(bs []*model.Block, read ReadFunc, files map[string][]byte) {
	if read == nil {
		return
	}
	done := map[string]string{}
	model.WalkInlines(bs, func(in *model.Inline) {
		if in.Kind != model.Image || in.URL == "" || strings.Contains(in.URL, "://") || strings.HasPrefix(in.URL, "data:") {
			return
		}
		if to, ok := done[in.URL]; ok {
			in.URL = to
			return
		}
		data, ok := read(in.URL)
		if !ok {
			return
		}
		name := "assets/" + strings.TrimPrefix(path.Clean(filepath.ToSlash(in.URL)), "assets/")
		if strings.Contains(strings.TrimPrefix(name, "assets/"), "../") || strings.HasPrefix(in.URL, "/") {
			name = "assets/" + path.Base(filepath.ToSlash(in.URL))
		}
		base, ext := strings.TrimSuffix(name, path.Ext(name)), path.Ext(name)
		for n := 2; files[name] != nil; n++ {
			name = base + "-" + strconv.Itoa(n) + ext
		}
		files[name] = data
		done[in.URL] = name
		in.URL = name
	})
}

// Put hands the bundle's assets/ files to write, so that an exported
// file's relative picture paths work beside it; a nil write drops them.
func Put(files map[string][]byte, write WriteFunc) error {
	if write == nil {
		return nil
	}
	names := make([]string, 0, len(files))
	for name := range files {
		if strings.HasPrefix(name, "assets/") {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	for _, name := range names {
		if err := write(name, files[name]); err != nil {
			return err
		}
	}
	return nil
}

// Write writes the bundle's assets/ files beside an output file.
func Write(files map[string][]byte, outFile string) error {
	return Put(files, Into(filepath.Dir(outFile)))
}
