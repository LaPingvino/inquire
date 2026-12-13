# Diagrams in documents, and fitting (design, not built yet)

Status: design. Published early so users can see the direction before it is built. It builds on
InqWire (github.com/LaPingvino/inqwire), the diagram and map library beside InQuire. InQuire may
import InqWire; InqWire never imports InQuire.

## Diagram blocks

A document can hold a diagram written inline, or taken from a file:

````djot designed
::: diagram {spec="maps/mts.toml" width="100%" style="pocket-guide"}
:::

``` inqwire {#flow caption="How a request is handled"}
[map]
title = "Request flow"
...
```

``` dot {#deps}
digraph { parse -> check -> render }
```
````

- **Specs:** InqWire's TOML (maps, boxes, notes), or DOT. Mermaid and draw.io follow when InqWire
  reads them.
- **Drawn by InQuire itself:** InqWire lays the diagram out and returns a scene. InQuire draws it
  as vectors in the PDF and PNG, in the document's own fonts, measured with the same metrics that
  print, so labels never come out wider than they were measured.
- **Office formats:** ODT and DOCX get the diagram as SVG (with a PNG stand-in where a format
  needs one), with the spec kept so it reads back as a diagram block.
- **One `check`:** InqWire's problems and assertion results appear in `inquire check` with the
  block's address, beside every other problem.

## Testing diagrams with `inquire test`

`inquire test` reaches into each diagram block, on the diagram as it was finally laid out in its
frame:

- every assertion's outcome, with its source text;
- problems by code, per block;
- nodes/stations and their labels: placed or not, dropped as minor, where, and what displaced them;
- lines and their stops in drawn order, edges and their ends;
- what each group, area or box contains;
- the size class and scale used, and the legend's entries;
- extra assertions in InqWire's language, run against a laid-out diagram without editing its spec:

```toml designed
[[diagram]]
block = "#mts"
asserts = ["not-via:fertagus:Rossio", "in:Barreiro:Área 4"]
labels-placed = "all"
max-dropped = 0
```

## Fitting, shared by text frames and diagrams

One fitting vocabulary serves both: copy-fitting for text frames (as InDesign and Scribus users
expect), and fitting for diagrams. The full table is in InqWire's docs/STYLES.md: `fit`,
`shrink`/`grow`, `min-type`/`max-type`, `aspect`, `reflow`, and `give` (the order in which
things give way).

- **Text frames:** `fit = "frame"` with `shrink = "80%"` shrinks a frame's text until it fits, or
  grows it to fill a poster panel, within the limits. When it can't fit, `overflow` says so, as
  it does today.
- **Diagrams in frames:** the diagram states what it needs, and the document either gives it room
  or the diagram gives way in its `give` order (default: minor labels, then detail, then spacing,
  then type, and type never below its `min-type` floor). The outcome is **always** reported,
  success included: final size class, scale and type size, labels and stops dropped by name, and
  frame changes (grown, moved to its own page, fitted exactly). It appears in `check`, not only in
  `inquire test`.
- **Styles carry fits:** a paragraph or frame style, or an InqWire style sheet, can carry default
  fit rules, so a "pocket guide" style brings its minimum type size with it.
