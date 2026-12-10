//go:build !js

package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html"
	"mime"
	"net"
	"net/http"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/LaPingvino/inquire/formats"
)

// previewScript reloads the page when the server says the file changed.
const previewScript = `<script>new EventSource("/events").onmessage = () => location.reload();</script>`

// preview serves a document as HTML and tells the pages it served when
// the file changes (server-sent events).
type preview struct {
	path string
	mu   sync.Mutex
	subs map[chan struct{}]bool
}

func newPreview(path string) *preview { return &preview{path: path, subs: map[chan struct{}]bool{}} }

// changed tells every open page to reload.
func (p *preview) changed() {
	p.mu.Lock()
	defer p.mu.Unlock()
	for ch := range p.subs {
		select {
		case ch <- struct{}{}:
		default: // one reload pending is enough
		}
	}
}

func (p *preview) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/events":
		p.events(w, r)
	case "/", "/index.html":
		p.page(w)
	default:
		p.file(w, r)
	}
}

// page is the document as HTML, with the reload script.
func (p *preview) page(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	var buf bytes.Buffer
	b, err := load(p.path)
	if err == nil {
		f, _ := formats.Lookup("html")
		err = f.Write(b, &buf, formats.Options{})
	}
	if err != nil {
		buf.Reset()
		fmt.Fprintf(&buf, "<!DOCTYPE html>\n<html><body><pre>%s</pre></body></html>\n", html.EscapeString(err.Error()))
	}
	page := buf.String()
	if i := strings.LastIndex(page, "</body>"); i >= 0 {
		page = page[:i] + previewScript + "\n" + page[i:]
	} else {
		page += previewScript + "\n"
	}
	_, _ = w.Write([]byte(page))
}

// file is a file of the document's (a picture) by its name in it.
func (p *preview) file(w http.ResponseWriter, r *http.Request) {
	b, err := load(p.path)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	data, ok := b.Files[name]
	if !ok {
		http.NotFound(w, r)
		return
	}
	if t := mime.TypeByExtension(path.Ext(name)); t != "" {
		w.Header().Set("Content-Type", t)
	}
	_, _ = w.Write(data)
}

// events is the stream a page listens on: "reload" on each change.
func (p *preview) events(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	ch := make(chan struct{}, 1)
	p.mu.Lock()
	p.subs[ch] = true
	p.mu.Unlock()
	defer func() {
		p.mu.Lock()
		delete(p.subs, ch)
		p.mu.Unlock()
	}()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = fmt.Fprint(w, ": listening\n\n")
	fl.Flush()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ch:
			if _, err := fmt.Fprint(w, "data: reload\n\n"); err != nil {
				return
			}
			fl.Flush()
		}
	}
}

func cmdPreview(e *Env, c *ctx) error {
	addr := c.flags.String("addr", "127.0.0.1:0", "where to listen (port 0: a free one)")
	every := c.flags.Duration("every", 300*time.Millisecond, "how often to look at the file")
	if err := c.parse(1, 1); err != nil {
		return err
	}
	if _, err := load(c.args[0]); err != nil {
		return err
	}
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		return err
	}
	p := newPreview(c.args[0])
	srv := &http.Server{Handler: p, ReadHeaderTimeout: 10 * time.Second}
	ctx, stop := stopped()
	defer stop()
	fmt.Fprintf(e.Stdout, "http://%s/  (Ctrl+C stops)\n", ln.Addr())
	go watchLoop(ctx, func() string { return signature(p.path) },
		func(ctx context.Context) bool { return pollWait(ctx, *every) },
		func() {
			fmt.Fprintf(e.Stdout, "%s  changed: reloading\n", time.Now().Format("15:04:05"))
			p.changed()
		})
	go func() {
		<-ctx.Done()
		_ = srv.Close() // at once: the event streams do not end by themselves
	}()
	if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
