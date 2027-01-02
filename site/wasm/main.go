// Command wasm is the browser host for the InQuire core on the
// GitHub Pages site: a small main over the packages the PWA shell
// needs (parse, GUI node operations, check, HTML), not the whole
// CLI. The core is font-free; this host registers no faces, so PDF
// writing is not offered here — the shell says so plainly.
//
// The GUI surface is one stateless call, inquireOp(json) -> json:
// the document source goes in, the (possibly edited) source comes
// back with its blocks, styles, check problems and HTML preview.
// Node operations live in edit (GUISet, GUIMove, …) and splice only
// the touched block's bytes, so unedited blocks stay byte-identical
// (docs/gui-design.md slice 1). The three heavier exports the
// design names — paint ops, geometry/hit map, incremental
// relayout — are slice 2; slice 1 reparses whole, which is honest
// at pamphlet scale and stated in the shell.
//
// Build: GOOS=js GOARCH=wasm go build -o inquire.wasm ./site/wasm
//
//go:build js && wasm

package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"syscall/js"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/check"
	"github.com/LaPingvino/inquire/edit"
	"github.com/LaPingvino/inquire/html"
	"github.com/LaPingvino/inquire/model"
)

func reply(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return `{"ok":false,"error":"marshal failed"}`
	}
	return string(b)
}

type request struct {
	Op    string `json:"op"`
	Src   string `json:"src"`
	Index int    `json:"index"`
	After bool   `json:"after"`
	Dir   int    `json:"dir"`
	Text  string `json:"text"`
	Kind  string `json:"kind"`
	Level int    `json:"level"`
	Style string `json:"style"`
}

type blockOut struct {
	edit.GUIBlock
	HTML string `json:"html"`
}

// blockHTML renders one block for the styled view. Footnotes, raw
// and diagram blocks get a safe labelled rendering: the editor
// shows what they are, never injects their payload into the page.
func blockHTML(b *bundle.Bundle, i int) string {
	bl := b.Doc.Blocks[i]
	var sb strings.Builder
	switch bl.Kind {
	case model.Footnote:
		sb.WriteString("<p><sup>[^" + html.Esc(bl.Label) + "]</sup> ")
		f := html.NewFragment(b, html.Options{})
		var inner strings.Builder
		f.Blocks(&inner, bl.Children)
		sb.WriteString(strings.TrimSpace(strings.TrimPrefix(
			strings.TrimSuffix(strings.TrimSpace(inner.String()), "</p>"), "<p>")))
		sb.WriteString("</p>")
	case model.Raw, model.Diagram, model.Pause, model.Break:
		sb.WriteString("<p class=\"block-raw\">" + html.Esc(bl.Kind.String()) +
			" block — edit its source</p>")
	default:
		f := html.NewFragment(b, html.Options{})
		f.Blocks(&sb, []*model.Block{bl})
	}
	return sb.String()
}

func state(b *bundle.Bundle, src string) string {
	bs := edit.GUIBlocks(b)
	blocks := make([]blockOut, len(bs))
	for i, gb := range bs {
		blocks[i] = blockOut{gb, blockHTML(b, i)}
	}
	ps := check.Run(b)
	if ps == nil {
		ps = []check.Problem{}
	}
	var buf bytes.Buffer
	preview := ""
	if err := html.Write(b, &buf, html.Options{}); err == nil {
		preview = buf.String()
	}
	return reply(map[string]any{
		"ok": true, "src": src, "blocks": blocks,
		"styles": edit.GUIStyles(b), "problems": ps, "html": preview,
	})
}

func op(_ js.Value, args []js.Value) any {
	if len(args) < 1 {
		return reply(map[string]any{"ok": false, "error": "no request"})
	}
	var r request
	if err := json.Unmarshal([]byte(args[0].String()), &r); err != nil {
		return reply(map[string]any{"ok": false, "error": err.Error()})
	}
	b, err := bundle.Parse(r.Src)
	if err != nil {
		return reply(map[string]any{"ok": false, "error": err.Error()})
	}
	switch r.Op {
	case "load":
		// Unedited: the source comes back exactly as it went in.
		return state(b, r.Src)
	case "set":
		err = edit.GUISet(b, r.Index, r.Text)
	case "insert":
		err = edit.GUIInsert(b, r.Index, r.After, r.Text)
	case "delete":
		err = edit.GUIDelete(b, r.Index)
	case "move":
		err = edit.GUIMove(b, r.Index, r.Dir)
	case "retype":
		err = edit.GUIRetype(b, r.Index, r.Kind, r.Level)
	case "style":
		err = edit.GUIStyle(b, r.Index, r.Style)
	default:
		return reply(map[string]any{"ok": false, "error": "unknown op " + r.Op})
	}
	if err != nil {
		return reply(map[string]any{"ok": false, "error": err.Error()})
	}
	return state(b, b.Text())
}

// The read-only calls the shell shipped with, kept for embedders.
func outline(_ js.Value, args []js.Value) any {
	if len(args) < 1 {
		return reply(map[string]any{"ok": false, "error": "no source"})
	}
	b, err := bundle.Parse(args[0].String())
	if err != nil {
		return reply(map[string]any{"ok": false, "error": err.Error()})
	}
	return reply(map[string]any{"ok": true, "entries": edit.OutlineOf(b, 12)})
}

func runCheck(_ js.Value, args []js.Value) any {
	if len(args) < 1 {
		return reply(map[string]any{"ok": false, "error": "no source"})
	}
	b, err := bundle.Parse(args[0].String())
	if err != nil {
		return reply(map[string]any{"ok": false, "error": err.Error()})
	}
	ps := check.Run(b)
	if ps == nil {
		ps = []check.Problem{}
	}
	return reply(map[string]any{"ok": true, "problems": ps})
}

func renderHTML(_ js.Value, args []js.Value) any {
	if len(args) < 1 {
		return reply(map[string]any{"ok": false, "error": "no source"})
	}
	b, err := bundle.Parse(args[0].String())
	if err != nil {
		return reply(map[string]any{"ok": false, "error": err.Error()})
	}
	var buf bytes.Buffer
	if err := html.Write(b, &buf, html.Options{}); err != nil {
		return reply(map[string]any{"ok": false, "error": err.Error()})
	}
	return reply(map[string]any{"ok": true, "html": buf.String()})
}

func main() {
	js.Global().Set("inquireOp", js.FuncOf(op))
	js.Global().Set("inquireOutline", js.FuncOf(outline))
	js.Global().Set("inquireCheck", js.FuncOf(runCheck))
	js.Global().Set("inquireHTML", js.FuncOf(renderHTML))
	js.Global().Set("inquireReady", true)
	select {}
}
