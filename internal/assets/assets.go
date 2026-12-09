// Package assets gathers the pictures an imported file names into a
// bundle's assets/ folder.
package assets

import (
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/model"
)

// Gather reads the local pictures the blocks name, relative to dir, into
// files as assets/NAME and points the pictures there. Pictures that are
// URLs or missing are left as they are.
func Gather(bs []*model.Block, dir string, files map[string][]byte) {
	done := map[string]string{}
	model.WalkInlines(bs, func(in *model.Inline) {
		if in.Kind != model.Image || in.URL == "" || strings.Contains(in.URL, "://") || strings.HasPrefix(in.URL, "data:") {
			return
		}
		if to, ok := done[in.URL]; ok {
			in.URL = to
			return
		}
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(in.URL)))
		if err != nil {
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

// Write writes the bundle's assets/ files beside an output file, so
// that the file's relative picture paths work.
func Write(files map[string][]byte, outFile string) error {
	dir := filepath.Dir(outFile)
	for name, data := range files {
		if !strings.HasPrefix(name, "assets/") {
			continue
		}
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(p, data, 0o644); err != nil {
			return err
		}
	}
	return nil
}
