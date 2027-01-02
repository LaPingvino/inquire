# InQuire GUI — design, first iteration

Status: design note, 2027-01-02. **Slice 1 (§9) is built** — the
structured desk in the Pages PWA (`site/`): tabs, flexible ribbon,
outline | blocks | source/check/preview panes, status bar, block
editing with byte-exact round-trip for unedited blocks, live check.
The rest is the shape to build toward, in fractalic slices, each
usable on its own. Names cited are current code at the time of
writing; slice-1 names are noted where they landed.

## 1. Vision

A GUI for InQuire the way Accolade became the GUI for Lexington: the
engine stays the product, the desk is a lens on it.

The editing model is LyX's, not Word's: **WYSIWYM** — what you see
is what you mean. Structured text is edited in place, styled as what
it is (a heading looks like a heading, a sidebar is a box, a kicker
is letter-spaced), and every visual element knows its source node.
Preview is a second surface over the same tree: canvas pages from
the real layout, where clicking an element selects its source block,
and visual checks and design moves are quick — fill, overflow and
master badges live on the page; dragging a focal point, resizing a
picture, nudging a frame or picking a master writes source
attributes, nothing else.

Two ambitions ride on the structure:

- **Data-bound documents.** Extra sources hook in easily and fill
  the document: a magazine issue merged from a corpus, contents
  tiles and horoscope cells bound to rows, a dictionary chapter
  poured from a database. The filled result is gated by the same
  check/test machinery as any document.
- **The most accessible word processor.** Not as a feature list —
  as a consequence of editing a tree instead of a canvas (§7).

The hard rule, inherited from the engine: **the GUI never invents a
representation the source can't say.** Every visual state
round-trips to `.dj`/`.inqs` exactly; direct manipulation is
allowed only where it writes attributes the source already has.

## 2. Architecture: one frontend, two hosts

The core/host split already exists and does most of the work. The
core is font-free (`hostfonts/` registers faces per script and
language via `FaceForScript`; no face is `typeset.ErrNoFace`), the
wasm build is clean (diagram and OCR engines stubbed on `js`), and
layout, masters, frames, check/spec, PDF and EPUB all run in it.
A GUI is another host.

- **Web first: landing page + PWA on GitHub Pages**, the Accolade
  playbook. WASM core inside, installable with icon straight from
  the browser, zero-install trial, kiosk-keyless. Vanilla DOM, no
  framework — Accolade's shell patterns (flexible ribbon, panes,
  chat) transfer.
- **Native wrap: Wails.** Same frontend in the system webview, Go
  backend with the core native (no WASM boundary), real window and
  icon, installers for Windows/macOS/Linux, native file dialogs and
  filesystem access for `.dj` bundles, assets and data sources.
  This is the LibreOffice-shaped experience: installed, in the
  dock, opens files.

One UI, two hosts, the core behind the same interface in both —
the Accolade/InQuire split applied again. Electron is rejected
(JS main process fighting a Go core, weight); pure-Go native
toolkits (Gio/Fyne) are rejected for now (ribbon, text editing and
canvas interaction rebuilt from scratch, Accolade's DOM lessons
lost, accessibility story ours to build instead of inherited, §7).

### 2.1 What the core must export

The renderer via WASM covers most UI needs. Three exports on top
of what exists:

1. **Paint ops per page.** `canvas.Recorder` already records a
   `Drawing` that `pdfw` consumes; the GUI host consumes the same
   drawing onto a JS canvas instead of PDF operators. Preview is
   print truth, not an approximation — same layout, same breaks,
   same frames.
2. **Geometry / hit map.** Every painted run and picture knows its
   source node and box. Block identity already exists
   (`edit.BlockAddresses`, `edit.Addresses`); the export joins
   painted geometry to those addresses. Click-to-source, focal
   dragging, frame nudging and badge placement all become DOM
   events over core geometry.
3. **Incremental relayout.** Re-layout from the edited section,
   not page 1. Section-bound masters (`{master=Opener}`, parts)
   and frame chains localise the blast radius; the streaming
   serializer's residency discipline is the model. A 1,100-page
   dictionary must edit like a pamphlet: lazy, viewport-first,
   only pages near the scroll position laid out and painted.

What the core does not cover: text input itself (browser editing
per block, §3), file handling (host), and chrome (DOM).

## 3. Surface: structured editor

Blocks rendered styled, in flow, not page-accurate — LyX's editing
surface. Click a block to edit its text in place; Enter splits;
the style picker changes the node; structure is visible and
foldable (sections, sidebars, frames, tables, figures with their
captions and alt text). Inline markup is shown as what it means —
emphasis, links, fields (`{{pageref:id}}`, `{{barcode:…}}`,
`{{data.…}}`) as labelled chips that open their editor — with a
source view one keystroke away for anyone who wants the `.dj`
itself. Vim mode, checked against vim, as in Accolade.

Editing is per block over the tree: an edit is a node operation
(replace text, split, merge, restyle, move), which is also the
unit of undo, of collaboration (§8), and of incremental relayout.

### 3.1 Widget model (slice 1, as built)

Polymer-style widget programming, without Polymer: declarative
custom elements, one-way data flow down, events up, properties as
the API, a template per widget (`site/static/widgets.js` —
`inq-ribbon`, `inq-doctabs`, `inq-block`, `inq-outline`,
`inq-check`, `inq-statusbar`, `inq-pane`). The controller
(`app.js`) holds documents, selection, undo and panes; it sets
widget properties and listens for their `CustomEvent`s. Widgets
never reach into each other or the core. Vanilla custom elements
plus a ~30-line `define` helper suffice, so there is no framework
dependency and no build step to lock in — bearable if income
falls, like the rest of the stack. Light DOM on purpose: theme,
form controls and focus order are one document; the widget
boundary is the property/event contract, not a shadow tree.
Block editing is a textarea holding the block's exact source,
not contenteditable: rich-text editing would have to invent or
drop inline markup, which the hard rule forbids. The styled view
shows what it means; the textarea says it exactly.

Shaping is the known hard part: Arabic, Hebrew, Devanagari,
Tetum diacritics. The browser shapes the editing surface; the
core shapes print. Where they disagree, print wins and the
difference is a bug with a repro, not a shrug — the corpus
discipline applies.

## 4. Surface: preview

Canvas pages from the real layout (§2.1), beside or instead of
the editor, synchronised both ways: click a preview element, its
source block highlights; edit, the preview reflows incrementally.

Visual checks are live text, not eyeballs: per-page badges from
what `render.Page` and check already compute — fill (Covered/Area,
min-fill styles by master/section), `frame_overflow`, the page's
master by name, house-profile findings, gamut and ink where press
colour is on. A page that fails its gate says so on the page.

Direct manipulation, where honest — each gesture writes source
attributes and nothing else:

- drag a picture's focal point → `focal="30% 70%"`;
- resize a picture / pick its mat → width, `fit`, border/padding;
- nudge or resize a frame → frame geometry in layout;
- pick a master from the page's context → `{master=…}` on the
  section heading;
- drop cap, cell background, keep-with-next from the block's menu.

Anything the source can't say is not offered. That constraint is
the design, not a limitation of it.

## 5. Surface: check panel

The spec engine, live: check profile (house, press, magazine),
test spec assertions, findings as a navigable list — click a
finding, land on the block or page. This is the differentiator
no word processor has: the document carries its own gate, and
the GUI shows it while you write, not after you export.

## 6. Merge: hooking in extra sources

Data-bound documents, mail-merge grown up. A template declares
slots; sources fill them; the filled document is checked like
any other.

Much of the machinery exists: `slots` already finds where a
template wants text (filler, placeholders, picture boxes, table
cells, headers/footers), measures capacity by laying out, and
merge pours text in; `data.toml` fields (`{{data.client}}`)
already substitute at render. The GUI surface adds:

- **Named slots in source**: `{{slot:feature}}` and bound
  structures — contents tiles bound to a list, table rows bound
  to records — declared in the document, visible in the editor
  as slots with their binding.
- **Source hookup**: a `.dj` fragment, CSV/JSON, a Dolt query, a
  corpus export. Binding is a document-level declaration
  (source, query/path, slot mapping), stored with the bundle,
  re-runnable.
- **Fill and gate**: one action fills, lays out, and runs
  check/test on the result — fill percentages, overflow, house
  profile — before anyone eyeballs a page. Issue 02 of a
  magazine is: same masters, same styles, new fill, gate green.

MLT-style project definitions (queued for streaming) and merge
bindings are the same idea at two scales; design them together.

## 7. Accessibility

The claim, grounded: word processors bolt accessibility onto a
visual canvas. Here the canvas is the *output*; the document was
always structure. So:

- **The editor is a tree.** Headings, sections, frames, figures
  with alt text — navigable by structure with a screen reader,
  not by visual scanning. A blind author edits the same tree a
  sighted author sees paginated.
- **Preview is optional confirmation.** The canvas is the one
  inaccessible surface and it is never the only way to do
  anything: every visual action (focal point, master choice,
  frame nudge) has a source-attribute equivalent reachable by
  keyboard; fill/overflow/check results are text.
- **The gate enforces it.** Alt text present, heading order
  sane, reading order from the tree — check can fail a document
  for missing alt the way it fails for overflow. Output is
  already tagged PDF, BRF braille (`docs/BRAILLE.md`), and EPUB
  with real navigation.
- **Keyboard-first.** Vim mode; no mouse-only operation;
  language and grade per document, never one global setting
  (the helipad lesson).
- **Inherited platform story.** Wails renders in the system
  webview — WebView2 (Windows) and WKWebView (macOS) have strong
  screen-reader support; WebKitGTK (Linux) is the weakest of the
  three, stated plainly. The UI is DOM, so ARIA done well works
  wherever the engine does; the PWA in a full browser is the
  strongest a11y surface today.

"Most accessible word processor" is the ambition; the mechanism
is that nobody's reading mode is a special case.

## 8. Collaboration

Accolade-style: chat pane, presence, kiosk-keyless join — same
shell. The tree makes the document side easier than screenplays:
operations at node level (edit this paragraph, move this
section, restyle this sidebar) instead of character-level text
soup, with block addresses as identity. Two people filling a
magazine issue from different sources, gate green for both.

Transport and conflict model are deliberately not decided here
(§10); node ops are the interface either way.

## 9. Fractalic slices

Build low-hanging fruit, work the blockers it surfaces, rinse
and repeat. Each slice ships and gets used — magazine,
dictionary, prayer books as the test corpus.

1. **Structured text in place.** Styled blocks, click to edit,
   style picker, source view, open/save `.dj` bundle in the PWA.
   *Acceptance:* write and restyle a real document end to end;
   round-trip byte-stable. **Built** (2027-01-02): node operations
   in `edit` (`GUIBlocks/GUISet/GUIInsert/GUIDelete/GUIMove/
   GUIRetype/GUIStyle`) splice only the touched block's bytes —
   unedited blocks, front matter and text between blocks stay
   byte-identical, pinned by tests; one stateless `inquireOp`
   wasm call carries source in, source+blocks+check+preview out.
   The three exports of §2.1 are not needed yet: slice 1 reparses
   whole, honest at pamphlet scale, and they remain slice 2's
   work. Residue, plainly: no `.inq`/bundle-folder open in the
   PWA (single `.dj` files, tabs for several), no drag reorder
   (buttons and Alt+arrows), retype only where conversion loses
   no text (else edit source), no vim mode yet.
2. **Preview beside it.** Canvas pages via paint ops, hit map,
   click-to-source, live badges, incremental relayout.
   *Acceptance:* magazine opener edited with preview truth;
   dictionary-scale document scrolls and edits without full
   reflow.
3. **Direct manipulation.** Focal drag, picture resize/mat,
   frame nudge, master pick — attribute write-back only.
   *Acceptance:* a cover composed in the GUI, source diff shows
   attributes only.
4. **Merge slots.** Named slots, source bindings, fill + gate.
   *Acceptance:* a magazine issue filled from data, gate report
   before eyeballs.
5. **Native wrap.** Wails build, icon, installers, filesystem,
   file associations. *Acceptance:* installed app opens a bundle
   from the file manager on each platform; same frontend as PWA.

Collaboration (§8) and the check panel (§5) can land from
slice 2 onward, as blockers and appetite dictate.

## 10. Open questions / decisions for Joop

- Name: InQuire is the engine; is the desk named separately?
- Editor text surface: slice 1 chose per-block source textarea
  (§3.1); contenteditable/custom editor remains open if shaping
  or inline-chip editing (§3) wants it.
- Collab transport/conflict model, and whether it reuses
  Accolade's wire or starts node-op-native.
- Merge binding format: extend `data.toml`, or a project file
  shared with the MLT-style definitions?
- Wails timing: PWA-only until slice 3, or native wrap earlier
  for filesystem-shaped workflows (dictionary, corpus)?
- Which house/profile defaults the check panel ships with.
