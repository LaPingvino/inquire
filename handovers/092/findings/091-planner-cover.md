# Planner + KDP cover build findings (InQuire 0.9.0, 2026-12-11)

Real build, not a probe: Bahá'í pocket planner 183–184 B.E. (76pp,
5×8in standard KDP trim; earlier 4×6in) generated as `.dj` by a Go
program, plus the KDP full-wrap cover (751×594pt) built in InQuire.
Repros in `repro-091/`, each re-verified against `inquire v0.9.0`
this evening unless marked observed-in-build. Theme: silent gaps —
things that fail with `check` saying `ok`.

**Most useful fixes, in order: §2 (warn on unknown style
properties — would have caught §9 and half of §8), §1 (SVG), §8
(font weights), §5 (frames-only first page), §6 (page-number
exemption).**

## 1. SVG image renders as empty box, silently — VERIFIED

`01-svg.dj` (+ `star.svg`): frame containing only `![](star.svg)`.
`check` → `ok`. Render: bordered empty box; `pdfimages -list`
shows no image at all. PNG in the same frame works. Either render
SVG or warn in `check`/`render` — silent empty box is the worst
outcome. (Planner cover star had to be a computed PNG.)

## 2. Unknown style properties silently ignored — VERIFIED

`02-unknown-props.dj`: style with `break-before = true`,
`border`, `padding`, `letter-spacing`, `colour` (all plausible,
none real). `check` → `ok`; render is plain text, 1 page, no
break/border/tracking/red. In the build, `break-before` vs the
real `page-break-before` cost trial-and-error. A `check` warning
listing unknown properties (ideally with did-you-mean) closes this
whole class, incl. §9.

## 3. Frame overflow paints unclipped — PARTLY VERIFIED

Observed-in-build: long unbreakable words / underscore runs in
frames spilled past frame and page edge, `check` silent on
horizontal overflow. Repro attempt `03-long-word.dj` (56-char word,
100pt frame): word now hyphen-breaks inside the frame width, but
paints **past the frame foot unclipped** (frame foot y=84pt, text
to y=85.1pt; underscore variant to y=99.6pt). `check` does warn
here ("text … runs past its foot") — good. So: horizontal spill
not reproduced in this shape; unclipped vertical paint verified.
Clipping frame content (or an opt-in) would match print intent.

## 4. `space-before` ignored at page top — VERIFIED

`04-space-before.dj`: `space-before = "144pt"` on first paragraph
and on a `page-break-before` paragraph. Both render at
yMin=37.2pt (36pt margin + ~1pt) — the 144pt vanishes on both
pages. May be intended (CSS-like), but cover spacing then needs
frames; if intended, worth documenting. Blank lines collapse too.

## 5. Frames-only first page merges with next — VERIFIED

`05-frames-only-first-page.dj`: cover = page-anchored frame only,
then flow paragraph with `page-break-before`, frame anchored
page 2. Result 2 pages, but page 1 contains cover frame **and**
the page-2 flow text (break at document start suppressed), page 2
only the anchored frame. In the planner this silently shifted
frame page anchors by one until a hidden flow paragraph was added
to the cover (see `{.Hidden}` in `cover.dj`/planner source).
A `check` warning ("first page has no flow content; break
suppressed") or honouring the break would save real debugging.

## 6. Page numbers: no cover/first-page exemption — VERIFIED

`06-page-numbers.dj` (default numbering): cover page gets "1",
page 2 gets "2". No property found for "start numbering at page
2" / suppress-on-first. Planner workaround: `page-numbers =
false` for the whole book — losing numbers everywhere to keep the
cover clean. Numbers also draw over/near frames with no regard
for full-bleed cover frames (observed-in-build).

## 7. Underscore-only paragraphs → fixed centred rule — VERIFIED

`07-underscore-rules.dj`: paragraphs of 10, 40, 80 underscores,
`align = "left"`, 360pt page, 24pt margins. All three render as
an identical **104pt rule, centred x=128–231**, grey; length and
alignment ignored (measured in 72dpi render). This was the
planner's notes lines: short centred rules whatever the source.
Workaround: thin background frames. If the rule conversion is a
feature (thematic break), length/alignment should still mean
something, or `check` could note the conversion. Note: underscores
*mixed with text* render as literal text and wrap normally.

## 8. Font weight selection broken-ish — VERIFIED

`08-lato-weights.dj`, `pdffonts` on render: `font = "Lato"` →
**Lato-Black**; `bold = true` → Lato-Bold; `"Lato Regular"`,
`"Lato Light"`, `"Lato Medium"` → all silently **NotoSans-Regular**
fallback. Lato Regular/Light/Medium are installed (fc-list). No
way found to request a non-Black, non-Bold weight. Cover
workaround: Lato Black/Bold for display, Noto Sans body. Silent
fallback to a different family is the nasty part — §2-style
warning would help; a `weight =` property would fix it properly.

## 9. No letter-spacing/tracking — VERIFIED (via §2)

`letter-spacing = "3pt"` in `02-unknown-props.dj` silently
ignored. Cover author name spaced with literal spaces
(`J O O P   K I E F T E`-style). Common print need; property
request, not a bug per se.

## 10. No CMYK / colour management — OBSERVED-IN-BUILD

Press cover needed CMYK: InQuire RGB render → Ghostscript
DeviceCMYK conversion externally. KDP accepts RGB, but press
work wants CMYK (and ideally embedded profile / PDF/X). Feature
request.

## 11. No page background gradient / fill-to-edge — OBSERVED

Frame `background` is flat colour only; no page background.
Workaround that worked well: full-bleed image frame
(751×594pt PNG, PIL-generated navy gradient + starfield) with
text frames over it — see `repro-091/cover.dj` (assets omitted
from zip). A gradient/background property would remove the
pre-render step for simple cases.

## 12. Positives — VERIFIED

- Custom paper exact: `288pt×432pt`, `360pt×576pt`, cover
  `751pt×594pt` all render at exact size (pdfinfo).
- Scale: planner 1,622 page-anchored frames, 76 pages, renders
  in ~2.2s; earlier 1,113-frame version ~1s. `check` overflow
  warnings genuinely useful while tuning frame label text.
- 🟙 U+1F7D9 renders with font fallback: DejaVu Sans Bahai /
  Courier Badi carry the glyph, plain DejaVu Sans doesn't, yet
  474 🟙 extract via pdftotext from the final planner PDF and
  glyphs are visible in renders. Sunset column set in DejaVu
  Sans Bahai to make the source explicit.
- Full-bleed cover: exact back/spine/front frames, native
  typography, QR image frames; final CMYK PDF exact template
  size, barcode zone clean. InQuire genuinely shines here.
- Tables-as-column-frames, per-side padding, background/border
  frames all behaved for the week grid and Feast/Holy Days lists.

## Showcase

`repro-091/cover.dj` — the real KDP cover source (751×594pt,
back/spine/front frames, 🟙 motifs on spine). PNG assets
(cover-bg/star, QR) omitted for size; structure and styles are
the point. Planner generator + CHANGES with full build notes:
gist `LaPingvino/7b651c6177e02f96683683ff76ce2918`.
