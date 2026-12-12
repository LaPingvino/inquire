# Unmodelled content + fields/bibliography, re-probed on InQuire 0.5.2 (2026-12-10)

Re-probe of the two 0.4.1 findings docs
(`041-unmodelled-content.md`, `041-fields-bibliography.md`) against the
real 0.5.2 tag (`inquire v0.5.2`, `go install
github.com/LaPingvino/inquire@v0.5.2`).

Repro files: `../roundtrip-052/nudge-unmodelled-fields/` — the same
foreign inputs as 0.4.1 (`unmodelled.docx`, `probe2.docx`, `fields.docx`,
`probe3.docx`), plus small new builds (`mini-header.docx`,
`mini-firstpage.docx`, `rawtest.docx`, `sized.dj`) and the round-trip
outputs (`*.dj`, `rt.docx`, `rt.odt`, `fields-rt.docx`, `fields-pt.docx`,
`unmodelled.xlf`, `*.pdf`).

Commands throughout: `inquire outline`, `inquire check`,
`inquire convert` (docx→dj, dj→docx, dj→odt, docx→odt, docx→docx),
`inquire render … -o ….pdf`, `pdftotext -layout` to verify rendering,
`inquire get` for the model, zip inspection for the OOXML parts.

## Verdicts at a glance

| 0.4.1 finding | 0.5.2 |
|---|---|
| Header/footer lost silently | **Fixed** — read, written, in XLIFF |
| VML text box lost silently | **Fixed** (read as frame) — but see new frame-size finding |
| DrawingML text box kept | **Still kept** — same frame-size finding |
| OLE object lost silently | **Fixed as claimed** — fallback picture kept; the `.xlsx` itself is not restored |
| Nested `w:p` in inline sdt skipped wholesale | **Fixed** — CITATION → `[@key]` |
| `b:Sources` never read | **Fixed** — `[data.references.*]`, `nocite = "@*"` |
| BIBLIOGRAPHY result kept as plain text | **Fixed** — `::: {#refs}` div |
| TOC lost silently | **As documented** — left out, now warned about, not modelled |
| Silent drops everywhere | **Fixed** — `check` warns `raw_text`; convert warns on stderr; `unknown_layer` / `unknown_meta` warn |

## Unmodelled content — what is fixed

**1. Headers/footers — fixed, both directions, both formats.**
`inquire outline unmodelled.docx` now shows `#Header div "Unmodelled
test — header text, page {{page}}"` and `#Footer div "Footer text —
draft copy"`; the `.dj` holds them as `::: {frame=Header}` /
`::: {frame=Footer}` divs with the PAGE field as `{{page}}`.
`unmodelled.dj → rt.docx` writes a real `word/header1.xml` (text +
genuine PAGE field) and `word/footer2.xml`, with `headerReference` /
`footerReference` in `sectPr`. `.dj → .odt` writes proper
`<style:header>` / `<style:footer>` in `styles.xml`, with a real
`<text:page-number>` for `{{page}}`. Direct `docx → odt` likewise.
`inquire convert unmodelled.docx unmodelled.xlf --target-lang pt`
contains the header text, the footer text and the text-box text — XLIFF
includes headers/footers as claimed.

**2. First-page header — fixed.** A fresh build (`mini-firstpage.docx`,
python-docx, `different_first_page_header_footer = True`) reads as
`#Header_First` ("FIRST PAGE HEADER") plus `#Header` ("Later pages
header"). Round trip writes `headerReference type="first"` and
`type="default"` plus `<w:titlePg/>`. A header-only doc
(`mini-header.docx`, header "Hi") reads cleanly and `check` says `ok`.

**3. VML text box — fixed (read as frame).** `outline` shows
`#frame1 div "Text inside a floating text box."`; the `.dj` has
`::: {frame=frame1}` with the text. `.dj → .docx` writes it back as a
modern DrawingML `wps:txbx` shape (VML in, DrawingML out — text
survives). Documented caveat respected: VML *frame edits* are not
exported; this is the read path.

**4. OLE object — fixed as claimed.** The embedded worksheet's fallback
picture is now `![embedded object](assets/ole-fallback.png)` in the
`.dj`, the asset file is written on convert, and it survives to
`word/media/ole-fallback.png` in `.docx` and `Pictures/ole-fallback.png`
in `.odt`. The `.xlsx` object itself is not restored — only the picture
— which is exactly what the 0.5.2 notes claim ("keeps fallback
pictures"), so this is not re-reported as a loss.

**5. Nothing silent any more.** `inquire check fields.docx` warns
`raw_text #p7` / `#p8` for the two sdts holding text; convert warns on
stderr `Word's table of contents (made from the headings) left out`.
A stray `meta.toml` in a bundle warns `unknown_layer meta.toml: not a
layer of a bundle …`; a key under `[meta]` warns `unknown_meta front
matter: [meta] foo is no metadata …`. A block-level sdt holding plain
text (`rawtest.docx`, hand-built) keeps its text as a plain paragraph in
the `.dj` and still gets the `raw_text` warning. (My `rawtest.docx` put
the sdt after `sectPr`, so I make no claim about its ordering.)

## Fields / bibliography — what is fixed

**6. Nested paragraph in an inline content control — fixed.**
`probe3.docx`, same three cases as 0.4.1, `inquire convert probe3.docx
probe3.dj`:
`A plain runs B.` kept; `C nested para text D.` kept (was `C  D.`);
`E {{page}} F.` kept (was `E  F.` — the PAGE field survives as
`{{page}}`). `check probe3.docx` says `ok`.

**7. CITATION → `[@key]` — fixed.** `fields.docx`:
`As Kiefte showed [@Kiefte2026].` in the `.dj`, where 0.4.1 gave
`As Kiefte showed .`.

**8. `b:Sources` — fixed, cited and uncited.** `fields.dj` front matter
carries `nocite = "@*"` under `[meta]` and full
`[data.references.Kiefte2026]` (Book, Joop Kiefte, "Test-driven
reading", 2026, Barreiro, Self-published) and
`[data.references.Dixon2020]` (JournalArticle, Andrew Dixon, "Stylish
Bibliographies", 2020). The BIBLIOGRAPHY field becomes an empty
`::: {#refs}` div in the body, as claimed.

**9. `docx → docx` passthrough — byte-identical.** `inquire convert
fields.docx fields-pt.docx`: every part md5-identical, including
`word/document.xml` and `customXml/item1.xml` — Word citations kept
as-is, as claimed.

**10. REF / PAGEREF / DATE — still survive.** Unchanged from 0.4.1:
`See [Target chapter](#TargetChapter) on page 1, and again on page
[1](#TargetChapter).`, `Dated 10 December 2026.`

**Observation (not a failure of the claimed fix): `.dj → .docx` renders
citations and bibliography as static text.** `fields.dj →
fields-rt.docx` writes `(Kiefte 2026)` as plain runs — no `CITATION`
field, no `BIBLIOGRAPHY` field — and the `{#refs}` div becomes
formatted static entries (`Dixon, Andrew. 2020. "Stylish
Bibliographies." …`, Bibliography style). `customXml/item1.xml` *is*
written back with both sources, so Word has the data, but the fields
themselves don't come back — a round trip `.docx → .dj → .docx` turns
live Word citations into frozen text. Worth knowing; the 0.4.1 loss
(citations vanishing entirely) is gone.

## New finding: frame dimensions are lost on read (0.5.2)

This is the one fresh loss, and it is visible, not silent.

**Command / input.** `probe2.docx` (DrawingML text boxes, hand-built,
`wp:extent cx="2286000" cy="762000"` — 2.5in × 0.83in) and
`unmodelled.docx` (VML text box). `inquire outline`, `inquire check`,
`inquire render … -o ….pdf`, `inquire get probe2.docx '#frame1'`.

**Expected.** The frame keeps its size (2.5in wide), so its text lays
out on one or two lines and `check` stays quiet.

**Actual.**
- `inquire get probe2.docx '#frame1'` shows the frame div with **no
  size attributes at all** — `wp:extent` is dropped on read (same for
  the VML shape size). The `.dj` holds bare `::: {frame=frame1}`.
- `inquire check` warns on both files: `warning overflow page 1: the
  text of a fixed frame (a running head or foot) is longer than the
  frame and runs past its foot`. It does *not* fire for a header-only
  doc (`mini-header.docx`: `ok`), so the warning tracks the text-box
  frames, not headers.
- PDF render lays the frame text out **one character per line**, running
  past the frame's foot (`pdftotext -layout` on `probe2.pdf` and on
  `probe2-docx.pdf` — the direct `.docx → PDF` path, not only via
  `.dj`). The header in the same PDF renders fine on one line.
- `.dj → .docx` writes the frame back with `wp:extent cx="0"
  cy="914400"` — a **zero-width** text box in Word. (0.4.1 already
  showed the same root cause on the ODT side, `svg:width="0pt"`; the
  0.5.2 `check` warning and the PDF render now make it visible.)
- The ODT writer instead uses a 432pt default width
  (`svg:width="432pt"` in `rt.odt`), so ODT renders the box acceptably
  while DOCX gets width 0.

**Control.** A hand-written `.dj` frame *with* a size —
`::: {frame=f1 width=6cm height=2cm}` — renders on one line and
`check` says `ok`. So the renderer supports sized frames; only the
reader drops the size. The fix belongs in the reader (carry
`wp:extent` / VML shape size into the frame div), and the warning is
correct given the model — it is a symptom, not the disease.

**Minor, same area.** `outline` still lists each DrawingML box twice —
frame div plus an empty raw duplicate (`#p3 raw =raw w:p`,
`#p5 raw =raw w:p`). Better than 0.4.1 (the raw no longer leaks the
position offsets and text — `228600114300Text inside…` — into the
duplicate), but the empty raw entries are still there. The `.dj` itself
is clean (text once).

## Deliberately not re-reported

- TOC: left out by design, now warned about (convert stderr +
  `raw_text` on check). Not a bug per the 0.5.2 notes.
- ODT embedded-object pictures, ODT header edits, VML frame edits not
  exported yet — documented, not tested here.
- Plain div ids only kept for frames — not tested here.
