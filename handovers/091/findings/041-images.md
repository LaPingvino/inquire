# Images in odd places (InQuire 0.4.1, 2026-12-10)

Repro files: `../roundtrip-041/nudge-images/` (`build_images.py`,
`relink.py`, `images.docx`, `images-linkembed.docx`, `images.dj`,
`shape.emf`, `shape.wmf`). Test file built with python-docx + raw OOXML
for the bits it can't express. It holds seven pictures: an embedded star
PNG in the header, an embedded star PNG in the footer, an embedded star
PNG inline in the body (control), a **linked** star PNG in the body
(`r:link` to `star.png` sitting beside the docx, no embedded copy), an EMF
in the body (real EMF from LibreOffice `draw_emf_Export`), a BMP, and a
TIFF (both converted from the star PNG with PIL). The star is the
nine-pointed star PNG, so it's recognisable. LibreOffice converts the file
to PDF with all seven pictures rendering — the file is valid Word.
`inquire check` says `ok` throughout, including on the losses below.

Commands: `inquire check images.docx`, `inquire outline images.docx`,
`inquire convert images.docx images.dj`, round trips `.dj → .docx → .dj`
and `.dj → .odt → .dj`, plus `inquire render` to PDF.

## 1. Linked picture, link-only blip — LOST (the headline find)

- **Command:** `inquire convert images.docx images.dj`
- **Input:** `<a:blip r:link="rId999"/>` with an external relationship
  `Target="star.png" TargetMode="External"` and no `r:embed`.
- **Expected:** the picture kept — as a linked reference, or
  fetched/embedded from the file beside the docx.
- **Got:** outline shows `#p6 raw =raw w:p`; the whole paragraph vanishes
  from the `.dj`; `check` stays silent.
- **Exact condition** (`ooxml/readruns.go`, `pictureOf`): `r:embed` → use
  it; else `r:link` **and** `images.IsRemote(target)` → keep as a remote
  picture. A local relative link fails both branches → returns false →
  the picture-only paragraph becomes a raw block → the `.dj` writer drops
  raw blocks. This is the same silent-drop pattern as the content-control
  finding, in a new place.
- **Follow-up probe:** the same blip with **both** `r:link` and `r:embed`
  (`images-linkembed.docx`, the shape Word usually writes for a linked
  picture) reads fine as `![](assets/image1.png){width=2cm}` — the link
  just becomes an embedded reference. So the drop is exactly the link-only
  case. Real-world bite: Word files that link rather than embed pictures
  (corporate templates, mail-merge output) lose those pictures silently on
  read.

## 2. Header/footer pictures — LOST (text too)

- **Input:** `word/header1.xml` and `word/footer1.xml`, each with a label
  ("Header:"/"Footer:") plus an embedded star PNG.
- **Expected:** headers/footers read (or at least warned about).
- **Got:** no trace in `outline`, `.dj`, or the render. Round trip `.dj` →
  `.docx` has no header/footer parts at all. `check` says ok.
- **Mechanism:** the OOXML reader opens `word/footnotes.xml` and
  `word/comments.xml` but never any header/footer part (nothing in
  `ooxml/read.go`, `parts.go`, `patch.go`). The `.doc` binary reader *does*
  handle headers as regions/frames (`doc/read.go:274`), so the model
  supports them — the OOXML reader just never loads those parts. By
  omission, not by design.

## 3. Embedded PNG in the body — SURVIVED

`![](assets/image1.png){width=2cm}`; renders correctly in the PDF. Control
behaves as expected.

## 4. BMP — SURVIVED as a reference, LOST in the render

- **Read/round-trip:** `![](assets/image2.bmp){width=2cm}`; bytes preserved
  in `assets/` and in both `.docx` and `.odt` round trips; body identical
  after both round trips.
- **Render:** grey placeholder box reading `Picture / assets/image2.bmp
  (not a picture)`. `images.Decode` reads PNG, JPEG, GIF, WebP only
  (`ErrFormat = "not a picture this reads (PNG, JPEG, GIF, WebP)"`), and
  the PDF canvas agrees. A BMP in a foreign file survives the model but
  never prints.

## 5. EMF and WMF — SURVIVED, render as vector

EMF: `![](assets/shape.emf){width=2cm}`; bytes preserved through both round
trips; renders in the PDF as vector (gold square, cream circle — the
LO-made content). WMF (`shape.wmf`, LO `draw_wmf_Export`, standalone `.dj`
render test in `wmfonyl/`): renders as vector too. The metafile path works.

## 6. TIFF — SURVIVED and renders, but by accident

- `![](assets/star.tif){width=2cm}`; renders in the PDF (gold star; the
  black background is a PIL artifact — `convert('RGB')` maps transparency
  to black — the file's own pixels, faithfully rendered).
- **Mechanism, verified:** `images.Decode` on the TIFF **fails** in
  isolation (a Go program using only the `images` package: "not a picture
  this reads"). It works in the full binary only because a transitive
  dependency (`go-text/render` / `go-text/typesetting`) blank-imports
  `golang.org/x/image/tiff`, registering the decoder as a side effect (`go
  list -deps` confirms `golang.org/x/image/tiff` is linked). The `images`
  package docs say PNG/JPEG/GIF/WebP only. So TIFF rendering is fragile
  linkage luck: if that dependency is ever dropped, TIFFs silently become
  BMP-style placeholders. Worth either documenting or making deliberate
  (import the decoder, or say TIFF is unsupported).

## 7. Round trips — clean at body level

`.dj` → `.docx` → `.dj` and `.dj` → `.odt` → `.dj`: body diff is empty;
all four surviving images present in `word/media/` and `Pictures/`.
(Front-matter diff is only the known style noise — `leading = 1.0` /
`space-after = 0.0` lines dropped — python-docx default-style
materialisation, same pattern as the earlier session, not picture-related.)

## Ranking by severity

1. Link-only pictures lost silently — real files, silent.
2. Headers/footers never read — whole regions lost silently.
3. TIFF-by-accident — works today, fragile.
4. BMP placeholder in render only — visible, at least it complains.
