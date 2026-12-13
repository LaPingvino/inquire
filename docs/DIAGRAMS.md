# Diagrams in documents, and fitting

Status: diagram blocks, their drawing, style sheets, the negotiation of their room, `check` and
`inquire test` are built; what is still design is marked **(design)**. Diagrams are InqWire's
(github.com/LaPingvino/inqwire), the diagram and map library beside InQuire. InQuire imports InqWire; InqWire never imports InQuire.

## Diagram blocks

A document holds a diagram written inline, or taken from a file in the bundle:

````djot
::: diagram {#mts spec=maps/mts.toml caption="The network" size=pocket}
:::

``` inqwire {#flow caption="How a request is handled"}
[map]
title = "Request flow"
...
```

``` dot {#deps width=60%}
digraph { parse -> check -> render }
```
````

- **Two forms, one block.** A fenced block in `inqwire` (InqWire's map language, TOML) or `dot`
  (Graphviz DOT), its attributes on the fence line; or an empty `::: diagram` div whose `spec=`
  names a file (`.dot` or `.gv` is DOT, `.toml` InqWire's, else the first word tells). Both are
  one block in the model (`model.Diagram`): the language and the text, or the file, and the
  attributes. Each keeps its form through `.dj`, the Markdown twin (```` ```{.dot #deps} ````,
  `::: {.diagram spec=…}`) and `.inqs` (`(diagram :lang "dot" :text "…" (@ :id "deps"))`).
  What a `::: diagram` div holds is printed under the drawing.
- **A listing stays code.** ```` ``` dot {.listing} ```` (or `{.listing}` on the line above) is a
  code block: DOT shown as text, not drawn. A ```` ``` dot ```` block that was a code listing
  before diagram blocks is a diagram now.
- **Attributes.** `caption` (printed under it, the picture's title elsewhere); `width` (a share
  of the column, `60%`, or a length, `8cm`; default the column's width); `height` (a length: the
  box's height); `fit`: `width` (default: the width, its own height, the column's height or
  `height` at most), `frame` (the box `width` × `height` exactly, `height` the column's when not given),
  `content` (the size its spec says, shrunk only to the column); `size` (`pocket`, `page`,
  `poster`: the size class, else the width's); `give` (the steps that may give way, in order:
  `minor-labels, detail, spacing, type`, or `none`); `min-type` (the type floor, in points);
  `margin` (the white round the drawing, inside its frame, a length; `0` for none; InqWire's
  `fit.margin`, default 4 pt); `reflow=false` (a DOT diagram laid out as written, never turned
  to the other rank direction or its leaves staggered for its frame: `fit.reflow = 0`);
  `style` (the style sheet it is drawn in: a sheet InqWire ships, `style=pocket-guide`, or a
  `.toml` file in the bundle, `style=styles/guide.toml`; below).
  The spec file goes beside a single `.dj` (read and written with it) and in a bundle folder;
  so do the style sheet files.
- Mermaid and draw.io follow when InqWire reads them **(design)**.

## Drawn by InQuire

InqWire lays the diagram out and returns a scene; InQuire draws it, as the PDF draws an SVG:

- **Measured as it prints.** InqWire's `Measurer` is InQuire's own text measurement
  (`metafile.TextMeasurer`): a font-family list finds its face exactly as the PDF's SVG reader
  finds it (the computer's faces, a family's stand-in, the document's own face), and widths are
  measured in that face with the computer's faces for what it lacks, as the reader measures a
  text chunk to anchor it. A label is never wider in print than it was measured.
- **The document's faces.** A diagram that names no font prints in the document's text face:
  the Body style's family when it names one, else the text face's kind (`sans-serif`, `serif`),
  which is the document's own face. Faces are embedded and subset, never the PDF's standard
  fonts. A family the computer lacks is said with the body text's codes (`font_substituted`,
  prefixed `diagram #id:`).
- **Vectors, PDF and PNG.** The scene goes out through InqWire's SVG writer at its printed size
  and is drawn by `metafile` as vectors: halos (`paint-order`) as glyph outlines under the
  fill, as 0.17 drew a map's labels. `render --png` and the desktop paint the same picture.
- **Room.** The room is the column's (or frame's, or slide body frame's) width, and its height
  under the caption; how much of it the diagram gets is negotiated (below). The document's
  family goes to InqWire as its house font (`Options.Family`), so nodes are sized and names
  measured in it. A drawing scaled into its target (DOT) grows no larger than its own size
  unless asked (`width=`, `fit=frame`): InqWire's `fit.grow = 1`, said as "held at its grow
  limit"; one too tall for its column at full width is drawn again fitted to the column's
  height too. The SVG is InqWire's at its printed size (`Size.PrintWidth`/`PrintHeight`, the
  margin included); what is still past the room (a `fit=content` drawing) is shrunk to it with
  `Result.ShrinkTo`, so the report, the floor and `text_too_small` speak of it as printed. Each
  diagram is drawn once a room in a render, and asked what it needs once a column width (a
  crowded map takes seconds, and asking draws it at several widths), however many times the
  document is laid out.

## Style sheets

A diagram's look comes from an InqWire style sheet (InqWire's docs/STYLES.md): the spec says
what the diagram is, the sheet how it looks and what must hold of it (its assertions), the way
CSS separates content from presentation. InQuire resolves the sheets it names (the block's
`style=` as InqWire's `Options.Style`, the house sheet as `Options.DefaultStyle`) and InqWire
chooses (InqWire's STYLES.md, "Which sheet"; `inqwire.SheetFor`), finding a spec's own sheet
through `Options.Lookup` over the bundle's files: InQuire reads no spec for its sheet.

- **Which sheet.** The first of: the block's `style=`; the sheet its spec names itself (`[map]
  style`, a DOT graph's `style`); the document's house sheet, `diagram-style` in its metadata
  (the front matter's `[meta]`, or `data.toml`'s in a bundle):

  ```toml
  [meta]
  title = "Lisbon in your pocket"
  diagram-style = "pocket-guide"      # or a file: "styles/guide.toml"
  ```

  A pocket guide sets its sheet once there; a block that wants another says `style=`. The
  spec's own sheet ranks above the house sheet because it is the more particular: a map
  written for a look keeps it in every book it goes into. (InqWire takes one sheet; a house
  sheet that should only add fitting to a spec's look is written to extend that look.)
  `diagram-style` sits in the metadata beside `csl`, the citation style, which it mirrors: a
  name of the engine's or a file in the bundle, travelling the same ways (front matter in TOML
  or YAML, the Markdown twin's front matter, office files' custom properties).
- **The sheet's fit is the block's default.** A sheet's `[style.fit] fit` (`width`, `frame`,
  `content`) is used when the block names no `fit=`; a block's own `fit=` always wins. The
  block's fit (else `width`) is InqWire's `Options.Fit`, which wins over the sheet's, and the
  sheet is handed to InqWire as it is. The
  sheet's other fitting words (`shrink`, `grow`, `min-type`, `max-type`, `aspect`, `reflow`,
  `give`) are InqWire's to apply; the block's attributes win over them (`min-type=`, `give=`,
  `margin=`, `reflow=`).
- **Faces.** A sheet that names the drawing's face (`font-family` in its `"*"` or `drawing`
  rule: `technical`'s DejaVu Sans) prints in it; any other prints in the document's face, as a
  diagram with no sheet does. The face is still measured as the PDF prints it.
- **Files.** A sheet file and every file its `extends` names (as InqWire follows it: an
  `extends` relative to its sheet's folder, else from the bundle's top; `/name` from the top
  only) travel with the document like spec
  files: in a bundle folder, beside a single `.dj` or `.md` (read and written with it), as
  assets handed out by `convert`. A spec's own `[map] style` file travels too; a DOT graph's
  own sheet file is not looked for when the document is read (it takes Graphviz to read).
- **Errors.** A sheet the bundle lacks is `missing_asset` (the block's address, or `meta
  diagram-style` for the house sheet); a name InqWire does not ship is `diagram_style`, naming
  the shipped sheets; a sheet that does not read is `diagram_style` with its place
  (`styles/guide.toml, line 4, column 1, at rule.station.marker: wants one of …`). A spec's own
  sheet that cannot be used is InqWire's `diagram.style_unresolved`, said once in the same
  words. The diagram is then drawn without any sheet (not in the next one down the order: a
  broken `style=` hands InqWire an empty sheet, and InqWire draws a spec whose own sheet it
  cannot use in none, never the house sheet), and its fit note says so. The house sheet's
  error is said once, at `meta diagram-style`, not for every diagram. A DOT spec's own sheet
  file that is missing is said at the block (`missing_asset`).
- **Said.** The fit note ends with the sheet and where it came from: `style: pocket-guide
  (the document's)`, `style: technical (style=)`, `style: schematic (its spec's)`. The sheet's
  assertions are checked on every drawing; one that fails is `diagram.assert_failed` with its
  places, and `inquire test` can name the sheet a diagram must be drawn in (`style`): the
  outcomes InqWire marks as the sheet's (`Origin`) must all hold, one for each of its
  assertions.
- **Kept in other formats.** The drawing's SVG keeps the sheet files it was drawn with and the
  document's house sheet (below), so a document read back from an ODT has `style=`, the sheet
  files and `diagram-style` again.

## Fitting, and its report

The frame's size is the target (InqWire's `Target`: width, height, size class). A map is laid
out at that size; a DOT diagram is laid out by Graphviz and scaled into it. What does not fit
gives way in the `give` order (default: minor labels, then detail, then spacing, then type,
never below `min-type`), as InqWire's docs/STYLES.md describes.

The outcome is **always** reported, success included, as `check`'s note `diagram.fit` at the
block's address: InqWire's fit report (the size class, the box, the scale, the type size, the
size it prints at, a reflow, a growth limit that held, a shrink to the room, what gave way,
every name by name, "left out by giving way" or "still without a place"), the frame's
changes, and how the document placed it:

```
info diagram.fit #flow: page, 451.28 × 285.64 pt, scale 0.86, type 12 pt, prints 151.65 × 285.64 pt, held at its max-type: nothing had to give; frame: 451.28 pt wide, as given; placed: fitted exactly (page 2)
info diagram.fit #chain: pocket, 240 × 300.73 pt, scale 0.71, type 10 pt, prints 46.57 × 300.73 pt, held at its max-type: nothing had to give; frame: 240 pt wide, as given; placed: moved to page 2 (79.35 pt were left on page 1); it needs 35 × 212.91 pt with nothing given (7 pt type)
info diagram.fit #grow: pocket, 150 × 138.61 pt, scale 0.5, type 7 pt, prints 35 × 138.61 pt: nothing had to give; frame: 194.59 pt tall at 150 pt wide, its column holds 138.61 pt: fitted to 150 × 138.61 pt; placed: frame grown from 150 × 46 to 150 × 138.61 pt within its page (page 1); it needs 35 × 138.61 pt with nothing given (7 pt type)
```

`diagram.fit_floor` is a warning: names that find no place even with everything given, or a
diagram whose type prints under the floor (scaled into its target, or shrunk to its room after
all).

## The negotiation: room before giving way

Before a diagram gives way, the document gives it room. InQuire asks InqWire what the diagram
needs of its column (`inqwire.Ask`, the column's width as the target, the block's settings):
the smallest frame it fits in with nothing given (its class's ordinary type, every name), and
after each give step. Then, in this order:

1. **As given.** Where it stands holds it: in the text's flow, what is left of the column holds
   the drawing as a fresh column would draw it; in a frame, it gives nothing there. Said
   `fitted exactly (page N)` when nothing gave, `in the room given (page N)` when it gave by
   its own order in a room the document could not make larger (the top of a column, a frame
   at its page's edge).
2. **Fitted to what is left.** In the flow, a drawing taller than what is left of the page whose
   nothing-given need still fits there is drawn for what is left (smaller, nothing given),
   so the page is not left half empty: `fitted to the N pt left on its page`. It is drawn for
   what is left first, and InqWire asked what it needs only when that drawing gives nothing
   and fits: a drawing costs one layout, an answer a search over several.
3. **A frame grows within its page.** A frame of a fixed height (anchored to the page or to a
   paragraph) holding a diagram that would give way grows, right and down from where it is
   placed (as wide or tall as the area when aligned by `hpos`/`vpos`), toward what the diagram
   needs: the first give step its page lets it reach with fewer steps given, or with nothing
   given, and no further. The bound is the page's text area (a paragraph's frame: its column,
   from where it is to the column's foot), its own box included. Said `frame grown from A × B
   to C × D pt within its page`, and `as far as its page allows` when that is less than the
   diagram needs. The text then goes round the grown frame.
4. **Moved on.** In the flow, a diagram whose need does not fit what is left moves, with its
   caption, to the top of the next column or page, where the column's whole height is free,
   and is drawn there as on a page of its own: `moved to page N (M pt were left on page K)`, or
   `moved to the next column of page N`.
5. **Gives way.** Only in the room settled does the diagram give, by its `give` order, as
   InqWire's report says.

Each placement that asked InqWire adds `it needs W × H pt with nothing given (T pt type)`:
one fitted to what was left, a frame grown, a diagram that gives way where nothing more can
be given (moved there or not), and a DOT diagram moved on (its Ask is two layouts). A map
moved on that gives nothing where it lands is not asked (it needs nothing more than it got,
and its Ask is a search of drawings), so its note ends with where it moved.

- **Pages counted as check counts them**: from 1, a title page not counted.
- **Fixed boxes.** `fit=frame` is the author's box: it is never grown, and is moved on like a
  picture when it does not fit what is left (said as above). `fit=content` asks for its own
  size: a frame grows toward it, the flow moves it when it does not fit.
- **Bounded.** One move at most (none from a column's top, where nothing more can be given),
  one growth of a frame (settled once, from its own size); each `Ask` is cached per block and
  column width within a render, each drawing per room, and made only when its answer is
  used (below, "Cost"). The PDF is laid out several times: each
  laying out settles afresh and keeps its own placement, never on a drawing shared between
  them, so the last laying out's placement is the one said.
- **Pages, not frames of pages.** "The next page" is the next column or page of the same shape:
  the room offered there is this column's full height. A page of its own in another shape (a
  page across all columns, a turned page) is not offered: the typesetter has no such page.
  A frame does not move to another page, and grows over nothing but the text, which goes
  round it; two frames are not kept apart.
- **Slides.** A slide's body is the text's flow: a diagram that does not fit what is left of it
  moves on as any block does (the slide's next frame, or the next slide), now said; a slide's
  frames are not grown.
- **Other formats.** Formats that get each diagram as a picture (ODT, DOCX, HTML, EPUB…) have
  no pages to negotiate: the diagram is drawn for the column's width and the page's (or slide
  body's) height and fitted there, as before.

## In other formats

Every format but InQuire's own, Markdown and the PDF gets each diagram as a picture of it, drawn
as the PDF draws it (the document's faces, its column), its SVG an asset
(`assets/diagram-ID.svg`) shown at its printed width, its caption the picture's title. The SVG
keeps the spec (an `<inquire:diagram>` element in its `<metadata>`: the language, the
attributes, the text or the file's name and text; the document's house sheet; each style sheet
file the drawing was drawn with, and the house sheet's, in an `<inquire:sheet name="…">` element
beside it), so the formats that keep an SVG as it is and read it back read the picture back as
the diagram block, the spec and sheet files back in the bundle and `diagram-style` back in the
metadata when the format lost it (a drawing from before sheets keeps neither, and reads back as
before): ODT,
DOCX, HTML, EPUB, FB2, ODP, PPTX, SILE, Scribus, XLIFF and Beamer. RTF and Word 97 (a PNG
drawing), LaTeX (not read) and plain text (the caption) keep the picture and lose the spec:
their `Lossy` list and `convert`'s report say so. A diagram that cannot be drawn leaves its
caption in its place, and `convert` says so.

## One `check`

InqWire's problems and assertion outcomes appear in `inquire check` with the block's address,
beside every other problem, under InqWire's own codes behind `diagram.` (`diagram.label_overlap`,
`diagram.assert_failed`, `diagram.fit`), with InqWire's severities; `diagram_unreadable` (error)
is a spec that does not read, `missing_asset` a spec file the bundle lacks. docs/CHECKS.md lists
them all.

## Testing diagrams with `inquire test`

`inquire test` reaches into each diagram block, on the diagram as it was finally laid out in its
frame (docs/CHECKS.md, "Diagrams in `inquire test`"), in the general terms of InqWire's result:
nodes, edges, groups and labels, with a map's lines and stops as one case:

- every assertion's outcome in the spec, with its source text, and extra assertions in
  InqWire's language run on the drawing as laid out, without editing its spec;
- labels placed (all, or at least a number), names dropped at most, problems by code that must
  or must not be there;
- the size class, the printed type size, the legend's entries;
- the style sheet it was drawn in (`style`), every one of the sheet's assertions holding;
- nodes (their name, label placed, lines, groups), labels (placed, dropped, side, leader,
  owner), edges (their ends, label, line), groups (title, members), lines (stops in drawn order,
  listed).

```toml
[[diagram]]
block = "#mts"
asserts = ["not-via:fertagus:Rossio", "in:Barreiro:Área 4"]
labels-placed = "all"
max-dropped = 0
```

testdata/diagrams/diagrams.dj with diagrams.test.toml beside it is a worked example: a map from
a file and a DOT diagram.

## Cost: drawing ahead

A crowded map takes a second to draw, and asking what it needs (`inqwire.Ask`) draws it at
several widths: InqWire 0.7 searches a grid of widths around the column's, four at a time
(InqWire's docs/DESIGN.md, "The asks round"). Each drawing and each answer is made once a
render (above), and:

- **Asked only when the answer is used.** In the flow, a diagram is drawn for what is left
  before InqWire is asked (the answer only confirms a drawing that already fits); a diagram
  moved on that gives nothing is not asked at all. A page of maps that fit asks nothing.
  (Asking those maps too, to end their notes with "it needs …", was measured: on the A4
  guide below it costs 6 s of 13, so they stay unasked; a DOT diagram moved on is asked.)
- **The drawing is Ask's prior.** Ask is handed the drawing already made for the column's
  width (`AskOptions.Prior`; a diagram fitted to its width is drawn for the width alone, so
  any room of that width will do), and draws that width no more.
- **Drawn ahead, side by side.** When the laying out meets its first diagram in the text's
  flow, the diagram blocks of the document are drawn for that column (its width and a fresh
  column's height) and, those that give way there, asked what they need of its width (as the
  laying out will ask), in the document's order, on all cores but one (`diagram.Cache.Ahead`),
  each Ask on one of them (`AskOptions.Workers = 1`: the pool is InQuire's), while the laying
  out goes on; it waits for one only when it reaches it. An Ask the laying out makes itself
  takes InqWire's workers (it waits for it). Each is exactly what the laying out would have
  made when it got there (the same block, room and width, nothing shared between them), so
  the PDF and `check` are the same as drawn in turn (a test holds that, byte for byte). A
  drawing being made is waited for, never made twice. What was started ahead and not asked
  for by the end of the render is not begun, and what is being made is cancelled (InqWire
  stops with its context); one cancelled is made again if it is asked for after all.
- **Graphviz is InqWire's to lock.** InqWire holds its own lock around every call into
  Graphviz (WebAssembly), so DOT diagrams are drawn ahead too; they take milliseconds.
- **Other formats** draw every diagram side by side the same way before writing the pictures
  in order.

On the guide's nine maps (InqWire's `mts`, `lisbon-metro`, `porto`, `cp`, `interurban`,
`lisbon-suburban`, `aml`, `amp`, `cp-porto`) with `diagram-style = "pocket-guide"`, `check`,
median of three on 8 cores (shared, load 3 to 5), InQuire 0.21.0 on InqWire 0.5.0 / InqWire
0.7.0 under 0.21.0's code / now: on A4, 19.2 s / 13.3 s / 12.9 s; on a pocket page (105 ×
148 mm), 27.0 s / 18.3 s / 18.9 s. The gain is InqWire's (its Ask drawn side by side, cheaper
searches); the prior saves one width an Ask, within the noise here, and one worker per Ask
inside Ahead or InqWire's four measured the same. Width-fitted maps are taller on the pocket
page now (a legend band where the legend covers a station, so more are fitted to the column's
height as frames; the last map lands on page 17, not 15), and the sheet's assertions fail 12
times, not 31. Those left are `legend-clear` on maps redrawn to the column's height: InqWire
gives a legend its band only on a width fit, and the redraw is a frame (interurban passes on a
page tall enough to keep its width fit).

## Fitting, shared by text frames and diagrams **(design)**

One fitting vocabulary is to serve both: copy-fitting for text frames (as InDesign and Scribus
users expect), and fitting for diagrams. The words are InqWire's (docs/STYLES.md, "Fitting"):
`fit`, `shrink`/`grow`, `min-type`/`max-type`, `aspect`, `reflow`, and `give`. Diagrams take
them today, from a block's attributes (`fit`, `give`, `min-type`, `margin`, `reflow`) and from
a style sheet's `[style.fit]` (above).

Where text frames stand: InQuire has **no copy-fitting** of text. A frame takes its text as
set: `grow = true` lets it grow down (its `h` the least), `fit-width = true` widens it to its
widest line, `clip` cuts what runs past, and `check` says `overflow` where text does not fit a
place that cannot grow (a slide's body, a fixed frame). Nothing shrinks or grows type to fit.

How frame fitting would use the same words **(design, not built)**:

- **`fit`** on a frame (layout.toml `[[frame]]`, a master's frame): `frame` sets the text so it
  fills the box (shrinks it till it fits, grows it to fill a poster panel); `width` keeps the
  width and lets the height grow as `grow` does now; `content` is today's: the text as set,
  `overflow` said. No `fit`, as now.
- **`shrink` / `grow`** (`"80%"`, `"120%"`): how far the type may move from its styles' sizes,
  every paragraph style in the frame scaled together (leading with it), as InDesign's auto-fit
  and Scribus's do; `min-type` / `max-type` in points the hard limits, `min-type` a floor as
  in diagrams: text never quietly prints under it, and what still does not fit is `overflow`,
  said with the scale reached.
- **`give`**, in text terms: the steps a frame's text may take before type shrinks, in order:
  `spacing` (paragraph spacing, then leading, to their styles' least), `tracking` (letter
  spacing, a little), then `type`. `minor-labels` and `detail` have no text meaning and are
  refused on a frame; a step that changes nothing is skipped, and the fit is reported by name
  as a diagram's is (`frame_fit`, info: the scale, what gave).
- **`aspect`, `reflow`**: no meaning for text (a frame's text reflows anyway); refused on a frame.
- **Styles carry fits**: a frame style or a paragraph style can carry `[fit]` defaults, as a
  diagram sheet's `[style.fit]` does, the frame's own attributes winning; a "pocket guide"
  document then brings its type floor to its frames and its maps from one place (its
  `diagram-style` sheet's `min-type` read for frames too is the open question: one floor for the
  whole book, or the frames' own).
- **Negotiation**, as diagrams have it: a frame that would shrink its text may grow within its
  page first (the frame negotiation above is the same code path), then shrink.
