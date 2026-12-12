# Frame fixes probe (InQuire 0.9.0, 2026-12-11)

Area C: 0.8.0 frame fixes claimed in 0.9.0, against `inquire v0.9.0`
and LibreOffice 24.2.7.2 (`soffice`) renders. Inputs/outputs in
`../frames-090/` (`make.py` builds the .dj files; `lo/` = LO PDFs,
`*-1.png` = viewed page-1 renders).

**Most serious: §7 — a table preceded by a paragraph inside a rounded
frame is silently invisible in LibreOffice from ODT.** The ODF
structure is exactly as claimed (inner frame inside the rounded
shape) and a table-only rounded frame renders fine, but
paragraph-then-table loses the table with no warning from `convert`.
Everything else holds; one cosmetic DOCX divergence in §2 (region
frame text white in LO, black in InQuire/ODT).

## 1. Header region clipping in ODT — HOLDS

- `hdrftr.dj`: header frame x=2cm y=1cm w=17cm h=1cm, footer
  y=27.5cm h=1cm, margins 2.5/2/2.5/2cm, fill+border+radius.
  → ODT/DOCX/PDF, LO renders, bands measured in 200dpi PNGs
  (border outer box, pt).
- Expected header y 28.3–56.7, footer y 779.5–807.9, x 56.7–538.6.
  InQuire: header border y 28.4, h 28.1; footer y 779.8–807.8.
  LO-from-ODT: header y 27.7, h 29.5; footer y 779.0–808.6 —
  within ~0.7pt of InQuire, no clipping, text fully visible,
  present on page 2. Body first line y 71.2pt (LO) vs 72.1 (InQuire).
  ODT page layout: `fo:margin-top="28.35pt"`, header
  `fo:min-height="42.52pt" fo:margin-bottom="14.17pt"`.
- Verdict: holds, bands match to the point as claimed.

## 2. DOCX region frames keep fill/border/rounded — HOLDS, text colour diverges

- Same `hdrftr.dj` → DOCX. `word/header1.xml` / `footer2.xml` each
  carry a `wps:wsp` text box: `a:prstGeom prst="roundRect"`
  (`adj val 40000` = 0.4cm radius on 1cm height),
  `a:solidFill` 3366cc / 33aa66, `a:ln w="18000"` with cc0000 /
  0000cc. LO render: fill, border and rounded corners all present,
  band geometry identical to ODT (§1 numbers).
- Divergence: header/footer text renders **white** in LO-from-DOCX,
  black in InQuire and LO-from-ODT. The txbx runs carry no `w:rPr`
  at all (no font/size/colour), so the colour is whatever the
  renderer defaults shape text to; a body frame with the same
  run shape renders black in LO, so this is header/footer-specific.
  Unverified in real Word. Cosmetic unless the fill is light.

## 3. `leading = 1.04` exact line — HOLDS

- `leading104.dj` / `lh104.dj` / `defaultlh.dj`: Arial 12pt,
  40 numbered one-line paragraphs. Pitch from `pdftotext -bbox`:
  InQuire leading 12.48pt, line-height 104% 14.35pt.
  LO-from-ODT leading **12.45pt**, 104% 14.35pt, default 13.8pt.
  LO-from-DOCX leading 12.5pt. (0.8.0: LO leading was 14.35pt.)
- XML: ODT `fo:line-height="12.48pt"` on Normal (scaled per style);
  DOCX `w:spacing w:line="250" w:lineRule="exact"` (250 twips =
  12.5pt, rounding). Read-back of both ODT and DOCX gives
  `leading = 1.04`; `lh104.odt` reads back `line-height = "104%"`.
- Picture line (`leading-pic.dj`, image paragraph under leading):
  ODT automatic style `style:line-height-at-least="12.48pt"`,
  DOCX `w:line="250" w:lineRule="atLeast"` on that paragraph.
  Inline frames not separately built.
- Verdict: holds exactly as claimed.

## 4. Word auto line spacing reads as line-height — HOLDS

- Patched DOCX (from `defaultlh.docx`) with
  `<w:spacing w:line="276" w:lineRule="auto"/>` in the Normal style
  (`auto276-style.docx`) and as direct paragraph formatting
  (`auto276-direct.docx`). Read back: style form →
  `line-height = "115%"` on Normal; direct form →
  `{line-height=115%}` on each patched paragraph. 276/240 = 115%.

## 5. Footnotes in a frame chain → plain body + warning — HOLDS

- `chain-footnote.dj` (2-column master flow chain, footnote in
  paragraph 2) → DOCX prints verbatim:
  `inquire: warning: the text has notes, which Word allows in no text box: it is written as a plain body, not through the masters' linked frames`
- Output: zero `wps:txbx` in `word/document.xml`, real
  `word/footnotes.xml` with `w:footnoteReference w:id="1"`;
  LO render shows single-column body with the footnote at page
  foot. The same doc → ODT keeps the chain and warns only about
  the fixed box count (§6).

## 6. `convert` reports chain limits — HOLDS

- `chain-plain.dj` / `chain-long.dj` (4 pages in InQuire) → ODT and
  DOCX both print verbatim:
  `inquire: warning: the frame chain is written as boxes over the pages InQuire's layout takes: text that runs longer in a word processor stays hidden in the last box (no boxes are added)`
- Box count fixed at InQuire's layout: ODT 8 frames
  `Main/col1/1`…`Main/col2/4` linked by `draw:chain-next-name`
  (7 links); DOCX 8 `wps:wsp` boxes, 7 `linkedTxbx`. LO renders
  4 pages from both. The warning does not state the page/box count.

## 7. Table in rounded ODT frame — STRUCTURE AS CLAIMED, TABLE LOST IN LO (para-first)

- `roundtable.dj`: rounded frame (radius 0.8cm, fill, border,
  padding 0.4cm) containing a paragraph then a 3×3 table → ODT.
  `content.xml`: `draw:custom-shape` (enhanced geometry
  `inquire-round-rectangle`) > `text:p` > inner
  `draw:frame draw:name="Box text" text:anchor-type="as-char"` >
  `draw:text-box fo:min-height="147.4pt"` > paragraph +
  `table:table`. No table directly inside the rounded shape.
  No ODF validator installed; structural check only.
- **LO render: rounded box and paragraph present, table absent**
  (no table text anywhere in the PDF, no `convert` warning).
  InQuire PDF and LO-from-DOCX both show the table.
- Bisection: table-only in the rounded frame (`rt-tableonly.dj`)
  renders in LO; paragraph+table in a square frame
  (`rt-square.dj`) renders; table-then-paragraph (`rt-after.dj`)
  renders both; two paragraphs, no table (`rt-twopara.dj`) fine;
  taller rounded frame (h=12cm, `rt-tall.dj`) still loses it.
  So the trigger is a paragraph before the table inside the inner
  frame of a rounded shape — silent data loss in the office render
  of exactly the construction this fix introduced.

## Commands

```
cd ~/workspace/inquire-exploration/frames-090 && python3 make.py
I=~/go/bin/inquire
$I convert hdrftr.dj hdrftr.odt; $I convert hdrftr.dj hdrftr.docx
$I render hdrftr.dj -o hdrftr-inquire.pdf   # likewise leading104/lh104/chain-*/roundtable
$I convert chain-footnote.dj chain-footnote.docx   # §5 warning
$I convert chain-long.dj chain-long.odt            # §6 warning (and .docx)
$I convert leading104.odt leading104-back.dj       # read-backs §3
soffice --headless --convert-to pdf --outdir lo <each .odt/.docx, renamed *-odt/*-docx to avoid clobber>
pdftoppm -png -r 200 -f 1 -l 1 <pdf> <prefix>     # band measurement + viewing
pdftotext -bbox -f 1 -l 1 <pdf> -                  # line pitch §3
unzip -p <file> word/header1.xml                   # §2; content.xml/styles.xml for ODT
```
