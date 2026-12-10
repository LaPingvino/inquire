// Package corpus is InQuire's corpus of real documents for its readers
// and writers (docs/CORPUS.md): the manifest of testdata/corpus, the
// cache of the larger files fetched on demand, and the harness that runs
// every file through every format.
package corpus

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"
)

// ManifestName is the manifest's file name in the corpus folder.
const ManifestName = "MANIFEST.toml"

// MaxCommitted is the largest file committed to the repository; larger
// ones are fetched into the cache.
const MaxCommitted = 200 << 10

// MaxCommittedTotal is the most the committed corpus may weigh.
const MaxCommittedTotal = 8 << 20

// Committable are the licences a committed file may have (docs/CORPUS.md):
// public domain and permissive ones. Copyleft (GPL, LGPL, MPL, CC BY-SA)
// files are fetched, never committed.
var Committable = map[string]bool{
	"PD": true, "CC0-1.0": true, "MIT": true, "BSD-2-Clause": true, "BSD-3-Clause": true,
	"Apache-2.0": true, "CC-BY-3.0": true, "CC-BY-4.0": true, "Unlicense": true, "0BSD": true,
	"W3C-20150513": true, "LicenseRef-W3C-Software-Document-2023": true, // W3C's document licence: copy with its notice
	"InQuire": true, // hand-made for this repository, MIT like the rest of it
}

// Fetchable are the licences a fetched file may have: the committable
// ones and copyleft licences that allow redistribution.
var Fetchable = map[string]bool{
	"GPL-2.0-only": true, "GPL-2.0-or-later": true, "GPL-3.0-or-later": true, "LGPL-3.0-or-later": true,
	"MPL-2.0": true, "CC-BY-SA-3.0": true, "CC-BY-SA-4.0": true, "LPPL-1.3c": true,
	"OFL-1.1": true, "AGPL-3.0-or-later": true, "GFDL-1.2-only": true,
}

// AuthorOnly reports whether a licence is "unknown (author …)": a file
// the author of InQuire wrote himself and posted publicly without a
// licence. It may be fetched for local tests, never committed.
func AuthorOnly(licence string) bool {
	return strings.HasPrefix(licence, "unknown (author ")
}

// Manifest lists the corpus.
type Manifest struct {
	File []*Entry `toml:"file"`
	// Dir is the corpus folder the manifest was read from.
	Dir string `toml:"-"`
}

// Entry is one document of the corpus.
type Entry struct {
	// Name is the file's path under the corpus folder (committed) or the
	// cache (fetched), with / separators: <format>/<name>.<ext>.
	Name string `toml:"name"`
	// Fetch: the file is not committed; FetchFiles downloads it from URL.
	Fetch bool `toml:"fetch,omitempty"`
	// URL is where the file comes from, pinned to a commit or release.
	URL string `toml:"url"`
	// Source names the project or collection, and its page.
	Source string `toml:"source"`
	// Licence is an SPDX identifier, or PD for the public domain.
	Licence string `toml:"licence"`
	// Attribution, when the licence asks for one.
	Attribution string `toml:"attribution,omitempty"`
	// Stresses are the features the file exercises (see docs/CORPUS.md).
	Stresses []string `toml:"stresses"`
	SHA256   string   `toml:"sha256"`
	Size     int64    `toml:"size"`
	// Known are the harness's cells expected to fail, by cell ("read",
	// "check", or an output format such as "docx" or "pdf"), with why.
	Known map[string]string `toml:"known,omitempty"`
	// Notes are anything else worth knowing about the file.
	Notes string `toml:"notes,omitempty"`
}

// Format is the entry's format: its file name's extension.
func (e *Entry) Format() string {
	return strings.TrimPrefix(strings.ToLower(path.Ext(e.Name)), ".")
}

// LoadManifest reads dir/MANIFEST.toml.
func LoadManifest(dir string) (*Manifest, error) {
	m := &Manifest{Dir: dir}
	md, err := toml.DecodeFile(filepath.Join(dir, ManifestName), m)
	if err != nil {
		return nil, err
	}
	if und := md.Undecoded(); len(und) > 0 {
		return nil, fmt.Errorf("%s: unknown keys %v", ManifestName, und)
	}
	seen := map[string]bool{}
	for _, e := range m.File {
		if seen[e.Name] {
			return nil, fmt.Errorf("%s: %s listed twice", ManifestName, e.Name)
		}
		seen[e.Name] = true
	}
	sort.SliceStable(m.File, func(i, j int) bool { return m.File[i].Name < m.File[j].Name })
	return m, nil
}

// CacheDir is where fetched files live: $INQUIRE_CORPUS_CACHE, else
// inquire-corpus in the user's cache folder (~/.cache/inquire-corpus).
func CacheDir() (string, error) {
	if d := os.Getenv("INQUIRE_CORPUS_CACHE"); d != "" {
		return d, nil
	}
	d, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "inquire-corpus"), nil
}

// ErrNotFetched: a fetched entry is not in the cache.
var ErrNotFetched = errors.New("not in the cache")

// Path is where the entry's file is: in the corpus folder if committed,
// else in cache (ErrNotFetched if it is not there yet).
func (m *Manifest) Path(e *Entry, cache string) (string, error) {
	if !e.Fetch {
		return filepath.Join(m.Dir, filepath.FromSlash(e.Name)), nil
	}
	p := filepath.Join(cache, filepath.FromSlash(e.Name))
	if _, err := os.Stat(p); err != nil {
		return "", ErrNotFetched
	}
	return p, nil
}

// Hash is a file's SHA-256, in hex.
func Hash(p string) (string, int64, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

// Verify checks a file against its entry's hash and size.
func Verify(e *Entry, p string) error {
	sum, n, err := Hash(p)
	if err != nil {
		return err
	}
	if sum != e.SHA256 || n != e.Size {
		return fmt.Errorf("%s: sha256 %s size %d, the manifest says %s size %d", e.Name, sum, n, e.SHA256, e.Size)
	}
	return nil
}
