# Unmodelled content: comments, headers/footers, text boxes, OLE objects (InQuire 0.4.1, 2026-12-10)

Repro files: `../roundtrip-041/nudge-unmodelled/` (`build_unmodelled.py`,
`build_probe2.py`, `unmodelled.docx`, `probe2.docx`, `unmodelled.dj`,
`probe2.dj`, `rt.docx`, `rt.odt`). Test file built with python-docx + raw
OOXML, validated by LibreOffice headless conversion to PDF.

## The file

`unmodelled.docx`: a real comment (`word/comments.xml` +
`commentReference`, author Reviewer, "This claim needs a source."), a
header ("Unmodelled test — header text, page " + PAGE field), a footer
("Footer text — draft copy"), a VML floating text box (`w:pict` /
`v:textbox` / `w:txbxContent`, "Text inside a floating text box."), and an
embedded Excel worksheet (OLE object, real `.xlsx` in `word/embeddings/` +
PNG fallback). `probe2.docx`: modern DrawingML text boxes (floating
`wp:anchor` + inline `wp:inline`, `wps:txbx`).

Commands: `inquire outline unmodelled.docx`, `inquire check unmodelled.docx`,
`inquire convert unmodelled.docx unmodelled.dj`, plus `.dj → .docx`,
`.dj → .odt`, `.docx → .odt`, and `.docx → .docx` round trips.

## Results per item

| Item | docx→dj | dj→docx | docx→odt | docx→docx |
|---|---|---|---|---|
| Comment | ✓ modelled | ✓ | ✓ annotation | byte-identical |
| Header/footer | LOST silent | LOST | LOST silent | byte-identical |
| VML text box | LOST silent (raw→dropped) | LOST | LOST | byte-identical |
| DrawingML text box | ✓ as frame div | ✓ round-trips | ✓ draw:frame (width 0pt?) | — (not tested) |
| Embedded OLE object | LOST silent (raw, empty) | LOST | LOST | byte-identical |

**1. Comments — survived, fully modelled.** `outline` shows
`~ com-ff8986 comment: This claim needs a source.`; the `.dj` gives
`A claim that needs checking.{>>This claim needs a source.<<}{author=Reviewer
date=2026-12-10T10:00:00Z}`. It round-trips: `.dj → .docx` rewrites
`word/comments.xml` with the text, `.dj → .odt` writes a proper
`<office:annotation>`, and `check` even notes it: `info tracked_changes #p3:
1 tracked change(s) or comment(s) open`. No finding here.

**2. Header/footer — LOST, silently.** Expected: header/footer text
somewhere in the model, or at least a warning. Got: no trace in `outline`
or in the `.dj` — "header text" and "Footer text" appear nowhere, and the
header's PAGE field goes with them. `check` says nothing about them (only
the comment info line). Also lost in `docx → odt`. But `docx → docx`
preserves them byte-identically — `word/header1.xml`, `word/footer1.xml`,
the PAGE field and the `headerReference` all md5-identical to the original.
So the loss is purely the `.dj` model (and any `.dj`-mediated path).

**3. VML text box — LOST, silently (same trap as the earlier sdt).**
Expected: text kept somehow. Got: `outline` shows `#p5 raw =raw w:p Text
inside a floating text box.`, and the `.dj` writer drops raw blocks, so the
text is nowhere in `unmodelled.dj`. `check` silent. Also lost in
`docx → odt`. Preserved byte-identically in `docx → docx` passthrough.
Caveat: LibreOffice renders this hand-built VML box poorly (only a "T"
leaks into its PDF text), so the VML shape may be missing something Word
normally adds — but the XML structure itself is Word's VML textbox form.

**4. DrawingML text box — SURVIVED (the modern form works).**
`probe2.docx`: both the floating and the inline box read as frame divs:

```
::: {frame=frame1}
Text inside a floating DrawingML text box.
:::
```

They round-trip (`.dj → .docx → .dj` keeps both frames with text), and
`docx → odt` writes them as `draw:frame` (one oddity, unverified visually:
the ODT frames record `svg:width="0pt"`, so the box may render collapsed
in LibreOffice — worth a look, not confirmed). One wart: `outline` lists
each box twice — once as the frame div and once as a raw duplicate
(`inquire get probe2.docx '#p3'` →
`{=raw #p3 kind=w:p text="228600114300Text inside a floating DrawingML
text box."}`, with the position offsets leaking into the raw text). The
`.dj` itself is clean (text once), and the duplicate disappears after a
`.dj` round trip. So VML boxes are lost, DrawingML boxes are kept — the
split follows the shape format, not the concept.

**5. Embedded OLE object (Excel worksheet) — LOST, silently.** Expected:
at least a placeholder, or the fallback image. Got: `outline` shows `#p7
raw =raw w:p ` (empty — the object has no text runs), the `.dj` has
nothing, `docx → odt` has no trace (no `Pictures/` part, no "OLEObject" /
"Embedded sheet" strings). Preserved byte-identically in `docx → docx`
passthrough (the `.xlsx` and the fallback PNG both md5-identical). Note
the fallback image is lost along with the object in every `.dj`-mediated
path — the model has no "picture with an object behind it" to hold it in.

## The finding, stated precisely

The trap is confirmed and its boundary is now clear: **anything the `.dj`
model has no shape for becomes a `raw` block (headers/footers never even
get that far — they are not in the body at all), the `.dj` writer drops raw
blocks, and `check` stays silent.** The office-to-office patcher, by
contrast, preserves all of it byte-identically — so a user who only ever
goes `.docx → .docx` loses nothing, while a user who touches `.dj` (or
`.odt`) silently loses headers, footers, VML text boxes and embedded
objects. Two concrete follow-ups for the fix: (a) `check` should warn when
a read produces raw blocks or ignores header/footer parts, the way it
already notes comments; (b) the VML/DrawingML split suggests the reader
models `wps:txbx` but not `v:textbox` — the VML path is the gap, and
DrawingML proves the frame model can already hold the content.
