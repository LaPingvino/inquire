//go:build !js

package cli

import (
	"bufio"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// A change fires once it holds still for a poll; no change, no fire.
func TestWatchLoop(t *testing.T) {
	sigs := []string{"a", "a", "b", "b", "b", "c", "d", "d", "d", "e"}
	i := 0
	var fired []string
	cur := func() string { return sigs[min(i, len(sigs)-1)] }
	watchLoop(context.Background(), cur, func(context.Context) bool { i++; return i < len(sigs) },
		func() { fired = append(fired, cur()) })
	if strings.Join(fired, "") != "bd" {
		t.Errorf("fired at %v, want b d (c never held still, e not yet)", fired)
	}
}

// watch renders at once and after each save, a line each time, until
// stopped.
func TestWatchCommand(t *testing.T) {
	dir := t.TempDir()
	doc := filepath.Join(dir, "w.md")
	if err := os.WriteFile(doc, []byte("# Watch\n\nOne *two* three.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	polls := make(chan bool)
	oldStop, oldWait := stopped, pollWait
	stopped = func() (context.Context, context.CancelFunc) { return ctx, cancel }
	pollWait = func(ctx context.Context, _ time.Duration) bool { return <-polls }
	defer func() { stopped, pollWait = oldStop, oldWait }()
	var out syncBuf
	done := make(chan int)
	go func() {
		done <- Main([]string{"watch", doc, "-o", filepath.Join(dir, "w.html")}, &Env{Stdout: &out, Stderr: &out})
	}()
	polls <- true // the first poll: the first render is done by then
	if err := os.WriteFile(doc, []byte("# Watch\n\nOne *two* three {--four--}.\n\n[^x]: unused\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(time.Hour)
	_ = os.Chtimes(doc, future, future)
	polls <- true // changed
	polls <- true // held still: renders
	polls <- false
	if code := <-done; code != 0 {
		t.Fatalf("exit %d: %s", code, out.String())
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 || !strings.Contains(lines[0], "1 pages, 4 words, ok") || !strings.Contains(lines[1], "warning") {
		t.Errorf("report:\n%s", out.String())
	}
	if html, _ := os.ReadFile(filepath.Join(dir, "w.html")); !strings.Contains(string(html), "<em>two</em>") {
		t.Errorf("html: %s", html)
	}
}

type syncBuf struct {
	mu sync.Mutex
	b  strings.Builder
}

func (s *syncBuf) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuf) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// The preview serves the document with the reload script, and its
// event stream says reload when the file changes.
func TestPreview(t *testing.T) {
	dir := t.TempDir()
	doc := filepath.Join(dir, "p.md")
	if err := os.WriteFile(doc, []byte("# Preview\n\nSome **bold**.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	p := newPreview(doc)
	srv := httptest.NewServer(p)
	defer srv.Close()
	res, err := http.Get(srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	page, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if !strings.Contains(string(page), "<strong>bold</strong>") || !strings.Contains(string(page), "EventSource") {
		t.Errorf("page: %s", page)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", srv.URL+"/events", nil)
	res, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	r := bufio.NewReader(res.Body)
	if l, _ := r.ReadString('\n'); !strings.HasPrefix(l, ": listening") { // subscribed
		t.Fatalf("stream starts %q", l)
	}
	p.changed()
	for {
		l, err := r.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		if strings.TrimSpace(l) == "data: reload" {
			break
		}
	}
	if res, err := http.Get(srv.URL + "/nothing.png"); err != nil || res.StatusCode != http.StatusNotFound {
		t.Errorf("missing file: %v %v", res, err)
	}
}
