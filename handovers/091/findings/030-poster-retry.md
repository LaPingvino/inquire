# Poster retry on InQuire 0.3.0 (2026-12-10)

Retried the same poster against 0.3.0 (`go install github.com/LaPingvino/inquire@v0.3.0`).
Bundle: `../feast-masail-2026/convite-inquire-v2/`, PDF `../feast-masail-2026/convite-v2.pdf`,
PNG `../feast-masail-2026/convite-v2.png`. `inquire check` ok; `render --fit 1` passes:
1 page A4, 156pt free at the foot; text extracts cleanly and completely.

## What 0.3.0 now does (all five poster items from the 0.2.x test)

1. **Full-page background picture**: `[master.Default] image = "assets/background-a4.png"`
   draws stretched over the whole page. The source art is 1:2, so it was
   centre-cropped to A4 ratio first; the master does not crop or cover-fit
   by itself, it stretches to the page frame.
2. **Rule with an ornament in the middle**: no dedicated rule element, but
   composable: an empty div `::: {#Rule1 frame=Rule1} :::` with a
   paragraph-anchored `[[frames]]` entry (`background = "#c89b3c"`,
   `h = "0.06cm"`, `w = "18cm"`, `y = "0.57cm"`, `z = -1`, `wrap = "none"`)
   draws a thin gold bar across the star paragraph's middle, the star
   image (1.2cm, hollow nine-pointed, counted 9) sitting over it in flow.
   The bar does not push the star paragraph down; `y` is measured from the
   following paragraph's top, so it takes one guess at the star's centre.
3. **Boxes with a border and a fill**: paragraph-anchored frames
   (`background = "#fff7d6"`, `border = "1pt #c89b3c"`, `padding`,
   `grow = true`, `wrap = "none"`) with a div's blocks as content. Two
   adjacent boxes need an explicit gap: `margin = "0 0 0.4cm 0"` on the
   first, else their borders touch and read as one box. A frame's `h` is a
   minimum, so set it near the content's height or the box looks padded
   out (DateBox at 2.6cm min looked empty; 1.6cm is right for one line).
4. **Serif font chosen in the styles**: `font = "Liberation Serif"` on
   `[paragraph.Normal]`; the PDF resolves it from the system fonts
   (`canvas.SystemFamily`). Liberation Serif is close to the original's
   Times-like face. `Noto Sans` stays the built-in default.
5. **Page numbers off, one page**: `[page] page-numbers = false`, and with
   masters defined the renderer draws no page number unless a master has a
   footer frame with `{{page}}`. `--fit 1` enforces the single page.

## The one remaining gap: rounded corners

Frames draw fill + border as a plain rectangle (`drawFloat` strokes a
rect). There is no `radius`/`border-radius` key anywhere in
`style.Props`, `layout.Frame`, or the render code (the only `radius`
hits in the tree are in `metafile`, unrelated). The poster boxes are
square-cornered where the original is rounded. Everything else on the
poster list is now composable from existing pieces.

## Smaller notes

- Vertical rhythm is manual: there is no distribute/justify-to-fill, so
  filling the page is done with `space-before`/`space-after` and sizes
  (156pt free at the foot here; the original fills further down).
- The `y` offset of a paragraph-anchored rule is hand-tuned to the star
  paragraph's height; change the star size and the rule drifts off-centre.
  A rule element, or anchoring a frame to a picture's centre, would
  remove the guesswork.
- `check` is silent about all of this; the only feedback loop is rendering
  and looking.

Verdict: the poster is now a fair InQuire document, not a handout — the
five items from the 0.2.x test are done except rounded corners, which is
the single concrete gap left. (Note: all of this landed before the poster
agent even started — it came free with the newsletter agent's
borders/backgrounds/fonts work.)
