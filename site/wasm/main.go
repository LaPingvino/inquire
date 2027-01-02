// Command wasm is the browser host for the InQuire core on the
// GitHub Pages site: a small main over the packages the PWA shell
// needs (parse, outline, check, HTML), not the whole CLI. The core
// is font-free; this host registers no faces, so PDF writing is not
// offered here — the shell says so plainly.
//
// Build: GOOS=js GOARCH=wasm go build -o inquire.wasm ./site/wasm
//
//go:build js && wasm

package main

import (
	"bytes"
	"encoding/json"
	"syscall/js"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/check"
	"github.com/LaPingvino/inquire/edit"
	"github.com/LaPingvino/inquire/html"
)

func reply(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return `{"ok":false,"error":"marshal failed"}`
	}
	return string(b)
}

func parse(src string) (*bundle.Bundle, string) {
	b, err := bundle.Parse(src)
	if err != nil {
		return nil, reply(map[string]any{"ok": false, "error": err.Error()})
	}
	return b, ""
}

// inquireOutline(src) -> JSON {ok, entries:[edit.Entry]}
func outline(_ js.Value, args []js.Value) any {
	if len(args) < 1 {
		return reply(map[string]any{"ok": false, "error": "no source"})
	}
	b, bad := parse(args[0].String())
	if bad != "" {
		return bad
	}
	return reply(map[string]any{"ok": true, "entries": edit.OutlineOf(b, 12)})
}

// inquireCheck(src) -> JSON {ok, problems:[check.Problem]}
func runCheck(_ js.Value, args []js.Value) any {
	if len(args) < 1 {
		return reply(map[string]any{"ok": false, "error": "no source"})
	}
	b, bad := parse(args[0].String())
	if bad != "" {
		return bad
	}
	ps := check.Run(b)
	if ps == nil {
		ps = []check.Problem{}
	}
	return reply(map[string]any{"ok": true, "problems": ps})
}

// inquireHTML(src) -> JSON {ok, html}
func renderHTML(_ js.Value, args []js.Value) any {
	if len(args) < 1 {
		return reply(map[string]any{"ok": false, "error": "no source"})
	}
	b, bad := parse(args[0].String())
	if bad != "" {
		return bad
	}
	var buf bytes.Buffer
	if err := html.Write(b, &buf, html.Options{}); err != nil {
		return reply(map[string]any{"ok": false, "error": err.Error()})
	}
	return reply(map[string]any{"ok": true, "html": buf.String()})
}

func main() {
	js.Global().Set("inquireOutline", js.FuncOf(outline))
	js.Global().Set("inquireCheck", js.FuncOf(runCheck))
	js.Global().Set("inquireHTML", js.FuncOf(renderHTML))
	js.Global().Set("inquireReady", true)
	select {}
}
