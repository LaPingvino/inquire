# Diagrams in documents, and fitting

Status: diagram blocks, their drawing, `check` and `inquire test` are built; what is still
design is marked **(design)**. Diagrams are InqWire's (github.com/LaPingvino/inqwire), the
diagram and map library beside InQuire. InQuire imports InqWire; InqWire never imports InQuire.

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
  box's height); `fit`: `width` (default: the width, its own height, the column's height at
  most), `frame` (the box `width` × `height` exactly, `height` the column's when not given),
  `content` (the size its spec says, shrunk only to the column); `size` (`pocket`, `page`,
  `poster`: the size class, else the width's); `give` (the steps that may give way, in order:
  `minor-labels, detail, spacing, type`, or `none`); `min-type` (the type floor, in points).
  The spec file goes beside a single `.dj` (read and written with it) and in a bundle folder.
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
  under the caption. A drawing scaled into its target (DOT) grows no larger than its own size
  unless asked (`width=`, `fit=frame`); one too tall for its column at full width is drawn again
  fitted to the column's height too. Each diagram is drawn once a room in a render (a crowded
  map takes seconds), however many times the document is laid out.

## Fitting, and its report

The frame's size is the target (InqWire's `Target`: width, height, size class). A map is laid
out at that size; a DOT diagram is laid out by Graphviz and scaled into it. What does not fit
gives way in the `give` order (default: minor labels, then detail, then spacing, then type,
never below `min-type`), as InqWire's docs/STYLES.md describes.

The outcome is **always** reported, success included, as `check`'s note `diagram.fit` at the
block's address: the size class, the box, the scale, the type size, what gave way, every name
left out by name, the size it prints at (and its type, if that came out smaller), and the
frame's changes:

```
info diagram.fit #flow: pocket, 167.59 × 315.91 pt, scale 1, type 14 pt: nothing had to give; prints 175.59 × 331.91 pt; frame: drawn at its own size, 167.59 pt of its column's 451.28 pt (it would grow 2.69 times; width= or fit=frame to fill it)
```

`diagram.fit_floor` is a warning: names that find no place even with everything given, or a DOT
diagram whose scaled type prints under the floor.

**(design)** The rest of the negotiation: the document giving a diagram more room (growing its
frame, moving it to a page of its own) before the diagram gives way, and a diagram moved to the
next page said as a frame change. Today the frame is what the column gives, and a diagram that
does not fit on what is left of a page moves on to the next as a picture does, unsaid.

## In other formats

Every format but InQuire's own, Markdown and the PDF gets each diagram as a picture of it, drawn
as the PDF draws it (the document's faces, its column), its SVG an asset
(`assets/diagram-ID.svg`) shown at its printed width, its caption the picture's title. The SVG
keeps the spec (an `<inquire:diagram>` element in its `<metadata>`: the language, the
attributes, the text or the file's name and text), so the formats that keep an SVG as it is and
read it back read the picture back as the diagram block, the spec file back in the bundle: ODT,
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

## Fitting, shared by text frames and diagrams **(design)**

One fitting vocabulary is to serve both: copy-fitting for text frames (as InDesign and Scribus
users expect), and fitting for diagrams. The full table is in InqWire's docs/STYLES.md: `fit`,
`shrink`/`grow`, `min-type`/`max-type`, `aspect`, `reflow`, and `give` (the order in which
things give way). Diagrams take `fit`, `give` and `min-type` today (above).

- **Text frames:** `fit = "frame"` with `shrink = "80%"` shrinks a frame's text until it fits, or
  grows it to fill a poster panel, within the limits. When it can't fit, `overflow` says so, as
  it does today.
- **Styles carry fits:** a paragraph or frame style, or an InqWire style sheet, can carry default
  fit rules, so a "pocket guide" style brings its minimum type size with it.
