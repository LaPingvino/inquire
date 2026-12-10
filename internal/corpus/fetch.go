package corpus

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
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
	resp, err := get(c, e.URL)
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

// get fetches url, waiting and trying again (three times at most) when
// the server says it is asked too often.
func get(c *http.Client, url string) (*http.Response, error) {
	for try := 0; ; try++ {
		req, err := http.NewRequest(http.MethodGet, url, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", UserAgent)
		resp, err := c.Do(req)
		if err != nil || resp.StatusCode != http.StatusTooManyRequests || try == 3 {
			return resp, err
		}
		resp.Body.Close()
		wait := 15 * time.Second
		if s, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && s > 0 && s < 300 {
			wait = time.Duration(s) * time.Second
		}
		time.Sleep(wait)
	}
}

// NewClient is the fetcher's HTTP client.
func NewClient() *http.Client { return &http.Client{Timeout: 5 * time.Minute} }
