package corpus

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// UserAgent is what the fetcher says it is: honestly a script.
const UserAgent = "inquire-corpus-fetch/1 (Go; test corpus download)"

// FetchFile downloads e into cache unless a file with its hash is
// already there; it reports whether it downloaded.
func FetchFile(c *http.Client, e *Entry, cache string) (bool, error) {
	dst := filepath.Join(cache, filepath.FromSlash(e.Name))
	if Verify(e, dst) == nil {
		return false, nil
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return false, err
	}
	req, err := http.NewRequest(http.MethodGet, e.URL, nil)
	if err != nil {
		return false, err
	}
	req.Header.Set("User-Agent", UserAgent)
	resp, err := c.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false, fmt.Errorf("%s: %s", e.URL, resp.Status)
	}
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".fetch-*")
	if err != nil {
		return false, err
	}
	defer os.Remove(tmp.Name())
	if _, err := io.Copy(tmp, io.LimitReader(resp.Body, 256<<20)); err != nil {
		tmp.Close()
		return false, err
	}
	if err := tmp.Close(); err != nil {
		return false, err
	}
	if err := Verify(e, tmp.Name()); err != nil {
		return false, fmt.Errorf("%w (the source changed? check it and update the manifest)", err)
	}
	return true, os.Rename(tmp.Name(), dst)
}

// NewClient is the fetcher's HTTP client.
func NewClient() *http.Client { return &http.Client{Timeout: 5 * time.Minute} }
