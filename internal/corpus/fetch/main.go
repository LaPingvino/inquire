// Command fetch downloads the corpus files that are too large or too
// many to commit (docs/CORPUS.md) into the cache, checking each against
// the manifest's SHA-256. With -hash it prints the manifest lines for
// files being added.
//
//	go run ./internal/corpus/fetch                 # everything missing
//	go run ./internal/corpus/fetch -only epub/     # names containing epub/
//	go run ./internal/corpus/fetch -hash testdata/corpus/docx/new.docx
package main

import (
	"flag"
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/LaPingvino/inquire/internal/corpus"
)

func main() {
	dir := flag.String("dir", "testdata/corpus", "the corpus folder (with MANIFEST.toml)")
	cache := flag.String("cache", "", "the cache folder (default $INQUIRE_CORPUS_CACHE, else the user cache's inquire-corpus)")
	only := flag.String("only", "", "fetch only the entries whose name contains this")
	hash := flag.Bool("hash", false, "print sha256 and size lines for the files named as arguments")
	flag.Parse()
	if *hash {
		for _, p := range flag.Args() {
			sum, n, err := corpus.Hash(p)
			if err != nil {
				fail(err)
			}
			fmt.Printf("# %s\nsha256 = %q\nsize = %d\n", p, sum, n)
		}
		return
	}
	if err := fetch(*dir, *cache, *only); err != nil {
		fail(err)
	}
}

func fetch(dir, cache, only string) error {
	m, err := corpus.LoadManifest(dir)
	if err != nil {
		return err
	}
	if cache == "" {
		if cache, err = corpus.CacheDir(); err != nil {
			return err
		}
	}
	c := corpus.NewClient()
	var got, had, bad int
	last := map[string]time.Time{} // gently: one request a host every few seconds
	for _, e := range m.File {
		if !e.Fetch || !strings.Contains(e.Name, only) {
			continue
		}
		host := ""
		if u, err := url.Parse(e.URL); err == nil {
			host = u.Host
		}
		if d := time.Until(last[host].Add(hostGap)); d > 0 {
			time.Sleep(d)
		}
		fetched, err := corpus.FetchFile(c, e, cache)
		if fetched || err != nil {
			last[host] = time.Now()
		}
		switch {
		case err != nil:
			bad++
			fmt.Fprintf(os.Stderr, "%s: %v\n", e.Name, err)
		case fetched:
			got++
			fmt.Println("fetched", e.Name)
		default:
			had++
		}
	}
	fmt.Printf("%d fetched, %d already in %s, %d failed\n", got, had, cache, bad)
	if bad > 0 {
		return fmt.Errorf("%d files could not be fetched", bad)
	}
	return nil
}

// hostGap is the least time between two downloads from one host
// (and a 429 makes it wait as asked).
const hostGap = 2 * time.Second

func fail(err error) {
	fmt.Fprintln(os.Stderr, "fetch:", err)
	os.Exit(1)
}
