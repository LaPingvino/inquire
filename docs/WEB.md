# InQuire on the web, and the GUI: what exists

Plainly: **GUI slice 1 exists; the rest is design.**
[gui-design.md](gui-design.md) is the LyX-style structured desk in
fractalic slices — slice 1 (structured editing in the browser PWA)
is built, canvas preview/direct manipulation/merge/collaboration
are not. This page documents what *does* exist for web and
embedding, so nobody has to guess, and no vapourware is implied.

## What exists today

### The structured desk (GUI slice 1)

The Pages PWA (`app.html`) is an application, not a web page:
document tabs, a flexible importance-ordered ribbon (groups demote
into a ⋯ menu as width shrinks, Accolade's pattern), outline |
blocks | source/check/preview panes, status bar, keyboard-first.
Open/save `.dj` by picker or drag-drop (local only, no account),
edit blocks in place, retype/restyle from the ribbon, insert/move/
delete, undo/redo, live `check` with click-to-block findings, HTML
preview. Every mutation is a node operation in the core
(`edit.GUIBlocks/GUISet/GUIInsert/GUIDelete/GUIMove/GUIRetype/
GUIStyle`) exposed to the shell as one stateless wasm call,
`inquireOp(json) -> json` (source in; source, blocks with rendered
HTML, styles, problems and preview out). Operations splice only
the touched block's bytes: unedited blocks, front matter and text
between blocks stay byte-identical — the hard rule (never invent a
representation the source can't say) made mechanical, and pinned
by tests. Block editing is a textarea with the block's exact
source, deliberately not contenteditable (rich-text editing would
invent or drop inline markup).

Widgets are Polymer-style vanilla custom elements
(`site/static/widgets.js`): declarative elements, properties down,
events up, a template per widget, no framework dependency and no
build step. See gui-design.md §3.1 for the model and why light DOM.

Honest residue: single `.dj` files only in the PWA (no bundle
folder/`.inq` open yet; tabs hold several documents), whole-document
reparse per operation (the paint-ops/geometry/incremental-relayout
exports are slice 2), retype only where conversion loses no text,
no PDF in the shell (font-free core, no faces registered here).

### CLI preview and watch

```sh
inquire preview book.dj   # HTML preview on localhost, reloads on save
inquire watch book.dj     # re-render PDF/HTML/PNG on every save
```

### The core compiles to js/wasm

The whole engine — parse, layout, masters/frames, check/test, PDF and
EPUB writing — builds for the browser:

```sh
GOOS=js GOARCH=wasm go build -o inquire.wasm .
```

Verified on current main (the binary is large; a host that only needs
conversion or EPUB should build a small `main` over the packages it
uses, not the CLI). Two engines are stubbed on `js`, honestly:
Graphviz/DOT diagrams render as a placeholder box saying why
(`inqwire.ErrNoDOT`; map diagrams draw natively), and the tompouce OCR
engine is out — PDF structure import still works, OCR does not run
in the browser build. See [OCR.md](OCR.md).

### The host split: fonts are the host's

The core is font-free. A host registers faces per script and language
(`hostfonts` package; `FaceForScript(script, lang, weight, italic)`)
— Serif for Latin, Naskh for Arabic in one book. With no face
registered, PDF writing refuses (`typeset.ErrNoFace`) instead of
falling back to an embedded face. The CLI registers the bundled
faces at startup; a web host registers the faces it serves. This is
what keeps the wasm build small and the embedding honest: whoever
ships the page ships the fonts, with their licences.

### Embedding as Go packages

Programs that would otherwise shell out to pandoc or Calibre use the
packages directly (native or wasm):

```go
b, err := formats.ReadFile("client.doc", formats.Options{})
err = formats.WriteFile(b, "client.md", formats.Options{Portable: true})
```

`twin` converts `.md` ↔ `.dj` as text in, text out, wasm-safe.
Accolade consumes InQuire this way; holywritings.net's book builder
registers its own faces and renders PDF+EPUB from the same core.

## What is design-only

The rest of [gui-design.md](gui-design.md): canvas page preview
with click-to-source, live page badges, direct manipulation, merge
slots in the UI, collaboration, and the Wails native wrap. The
design names three core exports preview needs (paint ops per page,
geometry/hit map, incremental relayout) — none are exported yet;
slice 1 did not need them.

Supported surfaces today: the CLI, `preview`/`watch`, the browser
desk (slice 1), and embedding. A document made in the GUI is just
a `.dj` document: the hard rule is that it never invents a
representation the source can't say, so nothing written today
needs converting tomorrow.
