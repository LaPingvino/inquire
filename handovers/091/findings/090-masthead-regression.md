# 0.9.0 masthead-covered regression (Area B)

## Verdict

Still reproduces on this machine with InQuire 0.9.0, but the 0.8.0
attribution was wrong: the covering object is not the photo frame
(the photo renders in place, mid-column). It is the white masthead
**reserve frame itself** (z=0) painted over the z=3/z=4 masthead
frames — the blue bar's ends peek out exactly where they extend past
the reserve's x=2cm/w=17cm box. Bisect: the trigger is a
page-anchored **rounded frame** (`radius` → ODT `draw:custom-shape`)
appearing in document order **after** the reserve and the frames it
covers. In the stable bundle that is the Colophon (`radius="0.15cm"`).
Not the photo, not `wrap="none"`, not page columns, not
`space-at-top`. DOCX route is intact everywhere. InQuire's own PDF
is intact everywhere.

Since Claude cannot reproduce on LibreOffice 26.8.3.1 and this is
24.2.7.2, the version gap is the prime suspect: this looks like an
LO 24.2 z-order bug with `draw:custom-shape` among page-anchored
`draw:frame`s. The z-indexes in the ODT are correct (reserve 0,
masthead 3, bar 4, colophon 2). Worth Claude trying
`masthead-090/v6-radius-colophon-late.dj` on 26.8 to confirm it's
fixed upstream rather than merely untriggered there.

## The four data points Claude asked for

1. `soffice --version` → `LibreOffice 24.2.7.2 420(Build:2)`
2. `reserve9.dj` → `~/workspace/inquire-exploration/frames-080/reserve9.dj`
   (for the zip; note it references `chain/assets/…` relative to
   `frames-080/`). New minimal trigger:
   `masthead-090/v6-radius-colophon-late.dj` (= reserve9 + colophon
   `radius="0.15cm"` + colophon block moved after Title; asset paths
   rewritten to `../frames-080/chain/assets/…`).
3. Fonts: `fc-match Arial` → `LiberationSans-Regular.ttf: "Liberation Sans" "Regular"`;
   `fc-match "Liberation Sans"` → same.
4. 0.9.0 still shows it here: yes, stable bundle → ODT → LO 24.2
   page 1 masthead white-covered. But `reserve9.dj` as-is is now
   intact in both ODT and DOCX (its photo is first body block, now
   written as-char — see below; and it has no rounded frame).

## Results

| Case | InQuire PDF | LO from ODT | LO from DOCX |
|---|---|---|---|
| stable bundle | intact, 2 pp | **masthead covered**, 2 pp | intact, 2 pp |
| reserve9.dj | intact | intact (TITLE visible) | intact |
| firstblock.dj (new, below) | intact* | intact | intact |

Bisect (all LO-from-ODT, page 1 viewed):

- stable minus both photo frames → still covered.
- stable minus Colophon block → **intact**.
- stable `space-at-top=false` → still covered.
- stable colophon plain text instead of table (radius kept) → still covered.
- stable colophon `radius` removed (→ `draw:frame` not `draw:custom-shape`) → **intact**.
- stable colophon block moved to end of content → still covered.
- reserve9 + body text before photo (photo paragraph-anchored again,
  `wrap="none"`) → intact; also `wrap="through"` and `columns=1` → intact.
- reserve9 + colophon radius, colophon in original position
  (before Reserve/Title) → intact.
- reserve9 + colophon radius, colophon block after Title (v6) →
  **TITLE covered**; DUMMY 1–4 (before Reserve in document order)
  stay visible. InQuire PDF of v6 intact.
- v6 minus radius (v7) → intact.

So the exact condition here: white reserve (z=0) + frames over it
(z≥3) + a later-in-document page-anchored rounded frame. Elements
between reserve and rounded frame in document order get covered;
elements before the reserve do not.

## Fixed related case: photo frame first body block

`masthead-090/firstblock.dj`: reserve + title page frames, then a
paragraph-anchored photo frame (image + caption) as first body
block, 3-column body. Confirmed fixed:

- ODT: `<draw:frame draw:name="Photo" text:anchor-type="as-char" …>`
  inside its own `<text:p>`, not floating/paragraph-anchored.
- DOCX: `<wp:inline>` (name="Photo") in its own centred paragraph,
  first in `w:body`; no `wp:anchor` for the photo.
- LO renders (ODT and DOCX): TITLE visible, photo below the reserve
  in column 1. Masthead not covered.
- Readback ODT → .dj: clean. Photo frame def restored
  (`anchor="paragraph"`, w/h, hpos, wrap, z, margin; only
  `padding="0cm"` dropped) and `{#Photo frame=Photo}` block back in
  place with image + caption.
- Readback DOCX → .dj: **frame def restored but block nesting is
  wrong** (`firstblock-from-docx.dj`): `::: {#Photo frame=Photo}`
  opens first and swallows the Reserve and Title blocks plus the
  image and caption before closing — because the inline photo
  paragraph is first in `w:body`, ahead of the anchored shapes.
  Also `hpos`/`z` lost in the DOCX round trip. This is a real
  (if cosmetic-until-re-rendered) 0.9.0 finding.
- Minor: caption is in the XML but not visible in either LO render
  (grey image fills the frame); in InQuire's own PDF the caption
  sits at the frame's bottom edge overlapping the first body line.
  Frame h=7.05cm, image 5.53cm wide — same geometry as stable's
  PhotoPage1, whose caption does show.

## Commands

Work dir `~/workspace/inquire-exploration/masthead-090/`
(variants s1–s6, v1–v7, firstblock, PNGs, ODT/DOCX/PDFs there).

```sh
INQ=~/go/bin/inquire   # inquire v0.9.0
$INQ convert ~/workspace/inquire-exploration/lorem-fractienieuws/stable stable-090.odt
$INQ convert ~/workspace/inquire-exploration/lorem-fractienieuws/stable stable-090.docx
$INQ render  ~/workspace/inquire-exploration/lorem-fractienieuws/stable -o stable-090-inquire.pdf
cd ~/workspace/inquire-exploration/frames-080
$INQ convert reserve9.dj ~/workspace/inquire-exploration/masthead-090/reserve9-090.odt
$INQ convert reserve9.dj ~/workspace/inquire-exploration/masthead-090/reserve9-090.docx
# LO render, fresh profile each time:
prof=$(mktemp -d /tmp/lo-prof-XXXXXX)
soffice --headless -env:UserInstallation=file://$prof \
  --convert-to pdf --outdir /tmp/lo-out stable-090.odt
pdftoppm -png -r 90 -f 1 -l 1 stable-090-lo-odt.pdf stable-090-lo-odt-p1
# first-block readback:
$INQ convert firstblock.odt  firstblock-from-odt.dj
$INQ convert firstblock.docx firstblock-from-docx.dj
```
