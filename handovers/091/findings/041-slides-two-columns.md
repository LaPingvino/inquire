# Slides: two same-type placeholders collapse into one (InQuire 0.4.1, 2026-12-10)

Repro files: `../roundtrip-041/nudge-slides/` (`build_deck.py`, `deck.pptx`,
`deck.dj`, `deck-rt.pptx`, `deck-rt.dj`, `deck.odp`, `deck-rt.odp.dj`).
Deck built with python-pptx 1.0.2, sanity-checked in LibreOffice 24.2.

## What survives

Title slide, bulleted list (including a nested bullet and a `*bold*` run),
speaker notes (`::: notes` div, also present in the round-tripped .pptx),
picture (`![star.png](assets/image1.png)`, in `ppt/media` / ODP `Pictures/`
after round trip), and all 11 masters (same set after round trip; only
cosmetic reordering of the `[layout.master.*]` tables, and ±0.01 pt geometry
noise on the ODP path from cm/pt rounding). A second round trip is
byte-stable. `inquire check` says ok throughout.

## The finding: two-column layout collapses

Slide 4 ("Two columns") has two body placeholders side by side — left
"Left column text.", right "Right column text." — and should stay two
columns through `.dj` → `.pptx`/`.odp` → `.dj`.

Commands: `inquire convert deck.pptx deck.dj`, `inquire convert deck.dj
deck-rt.pptx`, `inquire convert deck-rt.pptx deck-rt.dj` (same for .odp).

Expected: slide 4 keeps two placeholders.
Got, after round trip (both formats):

```
## Two columns {#s4 master=TwoContent}

{#s4-1}
- Left column text.
- Right column text.
```

`{#s4-2}` is gone. `inquire render deck.dj --png 4` shows it visually: one
column, two bullets stacked in the left half (the render of the original
`.dj` and of the round-tripped `.dj` are byte-identical PNGs). In
PowerPoint/Impress the original shows two columns; the round-tripped file
shows one.

## Where it breaks: import, not export

The source layout (`slideLayout4.xml`) has two body placeholders
distinguished only by index: `<p:ph sz="half" idx="1"/>` and `<p:ph
sz="half" idx="2"/>` (no `type`, both default body). InQuire's imported
master keeps only one frame: `[layout.master.TwoContent]` has a single
`{ name = "body", x = "36pt", w = "318pt" }`. Both slide blocks map to that
one frame (`{#s4-1}`, `{#s4-2}` in the `.dj`), so on write the writer emits
a single body shape (`<p:ph idx="1"/>`) containing both texts — verified in
`deck-rt.pptx` slide4.xml (2 shapes: title + one body, text "Left column
text.Right column text.") and in `deck.odp` (page 4 has 2 frames: title +
one body with both texts). Read-back then merges them into one list. No
words are lost; the layout is. `inquire check` says ok on the collapsed
file — no warning.

## Scope

Any layout with two same-type placeholders is affected, not just
TwoContent: `Comparison` (two bodies) imports with a single `body` frame
the same way, and the vertical-text / caption layouts share the pattern.
Root cause: frames are keyed by name/type, so two placeholders of the same
type are indistinguishable after import.
