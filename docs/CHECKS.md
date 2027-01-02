# Checks: what `inquire check` finds, by code

Every problem `check` (and `render`, for what it says on its own) gives
has a stable code. The codes are the contract: `--error CODE,...`,
`--ignore CODE,...` and a bundle's `[check]` table name them, and they
do not change meaning between releases. `check.Codes` holds the same
list; a test keeps the two in step.

Severity is the usual one: `error` fails `check` (exit 1), `warning`
fails it under `--strict`, `info` never does. `--error` raises a code to
an error, `--ignore` drops it.

## Every check

| Code | Severity | Means |
|---|---|---|
| `duplicate_id` | error | an id used by more than one block |
| `duplicate_note` | error | a footnote label defined twice |
| `missing_note` | error | a footnote reference without its note |
| `unused_note` | warning | a footnote no text refers to |
| `missing_asset` | error | a picture or file the document names that is not there |
| `broken_link` | error | a `#link` to no id |
| `unknown_style` | warning | a block or table in a style the styles do not have (a div: info) |
| `unknown_field` | warning | a `{{field}}` with no value (in the text, a running head or foot, or a frame's fixed text) |
| `barcode_invalid` | warning | a `{{barcode:…}}` field that cannot be encoded: an EAN/UPC check digit that is wrong (the right one named), a kind InQuire has not got (`ean13`, `upc`, `ean8`, `code128`), digits of no EAN/UPC length, or a character Code 128 subset B cannot hold. The field prints as written; a barcode that can be encoded is no `unknown_field` |
| `unknown_citation` | warning | a `[@key]` no work in the bibliography has, with the near key meant when there is one |
| `bibliography` | warning | the bibliography file is missing or unreadable (error), or part of it was skipped |
| `duplicate_reference` | warning | two bibliography keys that look like the same work (one title, accents aside), or differ only in case |
| `incomplete_reference` | warning | a cited work with no title, author/publisher or year to set (legislation, a court decision or a work with an authority or short title needs no author/publisher) |
| `unused_reference` | warning | works in the bibliography nothing cites and `nocite` does not list: said once, with a count and the first five |
| `unknown_layer` | warning | a `.toml` file in a bundle that is no layer |
| `unknown_meta` | warning | a `[meta]` key that is no metadata |
| `unmapped` | warning | an office element InQuire does not model, kept as a plain paragraph |
| `raw_text` | warning | a passthrough block holding text other formats lose |
| `raw_block` | warning | a raw block of another format |
| `passthrough_missing` | warning | a passthrough block whose source is gone |
| `passthrough_lost` | warning | passthrough content an edit drops |
| `span_overrun` | warning | a table cell's span running past the table's edge |
| `span_overlap` | warning | two table cells' spans covering the same cell |
| `span_covered_text` | warning | a table cell a span covers, holding text of its own |
| `passthrough_index` | warning | an unreadable passthrough index |
| `tracked_changes` | info | tracked changes left open |
| `shadowed_leading` | warning | a `leading` a `line-height` in the same style overrides |
| `list_continues` | warning | a list continuing one that does not exist |
| `list_name_once` | warning | a named list used once |
| `counter_once` | warning | a counter used once |
| `dialect_spelling` | warning | a mark spelled in the other dialect (Markdown's `**bold**` or `~~strike~~` in a .dj, Djot's `{-strike-}` in a .md): each kind said once, at its first block, with how many blocks have it and the first five |
| `glossary` | warning | a translation not using a glossary's term (`check --glossary`) |
| `glossary_language` | warning | a glossary without the translation's language |
| `overflow` | warning | a slide's text, or a frame's, that does not fit (an anchored frame's text past its foot is cut there in the PDF unless the frame says `clip = false`) |
| `render_failed` | error | the document could not be laid out |
| `unknown_property` | warning | a style property InQuire does not have: ignored; the message names the one meant (`break-before` → `page-break-before`, `colour` → `color`) |
| `table_only_property` | warning | `header-bold` on a paragraph or character style (only table styles draw it), or a box's `border`, `border-*`, `padding-*` or `badge` on a character style (whose box is its background, padding and radius: a pill) |
| `box_property` | warning | a box's property (a paragraph style's or a block's: docs/DESIGN.md §4.4) as InQuire cannot read or draw it: a border with neither width nor colour, padding that is not one to four lengths, an unknown `badge-corner`, a `badge-image` the bundle lacks; and, as said there, a radius with a border on some sides only (the bars are drawn square) |
| `unknown_layout_key` | warning | a layout.toml key InQuire does not have: ignored, with the one meant |
| `front_matter_table` | warning | a layout or styles table written at the top of a file's front matter (`[master.X]`, `[paragraph.Body]`, `[[frames]]`): top-level tables are data, so it would do nothing; the message gives the right spelling (`[layout.master.X]`) |
| `picture_unreadable` | warning | a picture that cannot be drawn: a placeholder box prints instead |
| `svg_unsupported` | warning | an SVG element or feature the PDF does not draw, named; the rest of the picture is drawn (its text's fonts are not among them: see `font_substituted`) |
| `font_substituted` | warning | a font family the computer lacks: another family prints (named); for an SVG's text, prefixed by the picture, when no family of its font-family list is found (the embedded face it prints in named: the document's own of the family's kind, else the computer's) |
| `font_stand_in` | info | a family printed in its metric-compatible stand-in (Arial in Liberation Sans), in the text or an SVG's |
| `font_face` | warning | a weight or style of a family the computer lacks: another face of it prints (named), in the text or an SVG's |
| `glyph_missing` | warning | a character no font has, neither the text's face nor any on the computer, named with its code point (`💡 (U+1F4A1)`): it prints as its font's missing-glyph mark. A character only a colour emoji font has (Noto Color Emoji, Apple Color Emoji: pictures, not outlines) is said apart, naming that font: the PDF draws outlines only. Ignorable characters (a variation selector such as U+FE0F, a zero-width joiner) no font has print as nothing and are not said |
| `frame_on_blank_page` | warning | a page frame anchored to a page left blank (a break to a recto or verso, or `pad-pages`): it is not drawn |
| `layout_value` | warning | a layout.toml value its key does not take (`number-format = "roman"`, `openings`, a part's `start`, `margin-notes`): the default is used |
| `unknown_part` | warning | `{part=name}` on a block with no `[parts.name]`: the part starts where the text is, its numbers going on |
| `unknown_master` | warning | a master named where `layout.toml` has none: a block's `{master=name}` or `{master-rest=name}` binding, a part's `master` or `master-rest`, a `[[sequence]]` step's, a master's `based-on`; it is ignored there (an opener, or its continuation pages, fall back to the sequence's master), so it is said |
| `unknown_anchor` | warning | a page frame's `anchor-to` naming no block id in the document: the frame stands on its `page` number (or page 1) instead of following a block, so it is said |
| `unknown_frame` | warning | a frame named where `layout.toml` has none: a block's `{frame=name}` with no anchored frame of that name and no master flow frame of that name; it is ignored there (the block flows where it is), so it is said |
| `frame_overflow` | warning | the flowing text overflowing a master frame, laid out: the content before a `{frame-break=true}` spilling into the next frame(s) — the frame, master, page and excess named, the break landing a frame later than written (`grow = true` on the frame lets it take the room from the frames below instead) — or content set past a frame's foot, over what follows |
| `toc_unsettled` | warning | a table of contents (`::: toc`) whose page numbers kept changing over six layings out (an entry's number growing a line, pushing a heading to the next page and back): the last laying out is printed; the message names the entries still moving |
| `field_braces` | warning | a running head or foot (`[page] header`, `footer`…) with `{page}`, `{section}`… in single braces: printed as written; `{{page}}` is the field |
| `no_hyphenation` | warning | `hyphenation = true` on text whose language has no hyphenation patterns (or with no language at all): its words are not hyphenated; the message lists the languages that have them |
| `keep_too_tall` | warning | a block kept together (`keep-together`) taller than a page: it is split where it must, its widows and orphans kept |
| `low_contrast` | warning | text whose colour is too close to what it is drawn on, under WCAG 2's 4.5:1: a paragraph or character style's colour on its own background (white text on a pale pill), a span's own `color`/`background`, a style's or span's colour on the white page when it has no background (white text with nothing behind it); with a page master that has a background of its own the white-page case is not said. Text meant not to be seen is left out: a style `[check] invisible-styles` names (a page-break anchor of white text; a name there that is no style warns `check_setting`), and a style 2pt or smaller, which nobody reads whatever its colour; the spans and blocks in such a style too |
| `cell_overflow` | warning | a table cell's content wider than its column: a word broken to fit, a picture wider than it; once a column of a table, with how many cells, their rows and pages; a row taller than a page (it runs past the page's foot: a row does not break); a table's columns asked wider than the text all together (set narrower in proportion) |
| `word_broken` | warning | a word of the text too long for its line (a URL, a long compound) broken across lines to fit, where the text has no break: once a paragraph, with its page and where it breaks (a table's cells: `cell_overflow`) |
| `text_outside` | warning | a line running past its column (a picture in it wider than the column, a word that cannot break): how far, on which page |
| `svg_labels` | warning | an SVG picture whose text (a map's labels) overlaps other text in it, or runs past its edges (the viewBox cuts it off): each pair and each cut label named, measured in the font it prints in; once a picture, with the pages it is on. A rotated label is checked against the edges, not against other labels (its box is too rough) |
| `figure_no_text` | warning | a picture standing as a block (a paragraph of it alone) with neither alt text (`![what it shows](map.svg)`) nor a caption (its title, or a `Caption` paragraph right before or after it): a screen reader says only "Picture", another format has no words for it |
| `caption_alone` | warning | a caption paragraph (style `Caption`, or `{numbering=figure}`/`table`) with no picture or table right before or after it |
| `picture_shrunk` | warning | a block picture asked wider (`width=`) than its column, or taller than a page: set smaller, by how much, on which page. A shrink under half a percent (a picture a hair taller than its page, set to the page) is not said, and a picture with no caption reserves no caption room under it, so an exactly-page-size picture fits exactly. One without `width=` is set at its own size or its column's width, whichever is less, by design, and not said (an SVG's pixel size is no author's ask); a picture inside a line wider than its column is `text_outside` |
| `picture_fit` | warning | a picture's `fit` (`cover` or `contain`, on the picture, its style, or its frame) or `focal` point as InQuire cannot use it: a fit neither `cover` nor `contain`, a focal point it cannot read (`"30% 70%"`, `"left top"`), or a fit with no slot height to crop or letterbox into — a block picture without `height=`, a picture in a line without both `width=` and `height=`, a frame without `h`. The picture prints stretched to its slot, or at its own proportions, centred |
| `unknown_check_code` | warning | a code in `--error`, `--ignore` or `[check]` that check does not have |
| `unknown_profile` | warning | a check profile that does not exist |
| `check_setting` | warning | a `[check]` setting that cannot be read |
| `diagram_unreadable` | error | a diagram block whose spec does not read (TOML or DOT InqWire cannot read, an attribute such as `width` or `give` that does not read): nothing is drawn, a placeholder box prints. A spec file missing from the bundle is `missing_asset` |
| `diagram_style` | error | a diagram's style sheet cannot be used: its `style=`, its spec's own (`[map] style`, a DOT graph's `style`) or the document's `diagram-style` names a sheet InqWire does not ship (the shipped sheets are named) or one that does not read (its place named: `rule.station.colour: …`); the diagram is drawn without it. The house sheet's is said once, at `meta diagram-style`. A sheet file missing from the bundle is `missing_asset` |

## Diagrams: what InqWire finds

A diagram block (docs/DIAGRAMS.md) is laid out by InqWire for its
frame when the document is laid out, and what InqWire finds in it is
said here, at the block's address, beside every other problem. Its codes
are InqWire's own behind `diagram.` (InqWire's `label_overlap` is
`diagram.label_overlap`), with InqWire's severity and meaning, so they
read the same in InqWire's tools and in `inquire check`; `--ignore` and
`--error` take them as they are (`--ignore diagram.label_dropped`). The
message starts with what it is about (a label, a node, a line):

```
warning diagram.line_loops_back #harbour: blue: turns back 158° at Docks (Central → Docks → Depot)
info diagram.fit #harbour: page, 451.28 × 338.46 pt, scale 1, type 8.5 pt (smallest 7.22 pt), prints 451.28 × 338.46 pt: nothing had to give; frame: 451.28 pt wide, as given; placed: fitted exactly (page 1)
```

`diagram.fit` is said for **every** diagram, success included. Its
first part is InqWire's fit report: the size class, the box it was
fitted to, the scale, the ordinary type size, the size it prints at
(its margin included), a reflow, a growth limit that held it ("held at
its grow limit": a diagram kept at its own size rather than grown to
its column), a shrink InQuire made to fit the room after all ("scaled
0.8 by the host", the type then said as printed), what gave way
(`give`), every name by name: "N left out by giving way: …" (minor
names given up) and "N still without a place: …" (names that found
none even then). Then, after `frame:`, how the frame was settled: the
column's width as given, a `width=` share of it, a width asked wider
than the column, a drawing too tall for its column (or its `height=`)
kept to that height (`narrowed to the N pt its column holds`: a map
drawn narrower, its height free, its legend band kept; `framed at the
N pt its column holds, its width kept`: a map drawn as a frame of its
width and that height, where narrower would lose its legend band or
draw with more errors;
`scaled into …`: a DOT diagram scaled into the width and that height;
InqWire's report says `at most N pt tall (narrowed from W pt)` or
`(framed: H pt tall at its width; …)`). Then, after `placed:`, the
negotiation (docs/DIAGRAMS.md): `fitted exactly` (with its page),
`fitted to the N pt left on its page`, `moved to page N (M pt were left
on page K)`, `moved to the next column of page N`, `frame grown from
A × B to C × D pt within its page` (`as far as its page allows` when
that is less than it needs), or `in the room given`; with what the
diagram needs with nothing given when InqWire was asked (`it needs W ×
H pt with nothing given (T pt type)`), or, for one moved or fitted to
what was left that gives nothing there, `it gives nothing in W × H pt
(T pt type)`: InqWire answers that from the drawing (`NotBelow`), not
searching how much smaller it could go.
`diagram.fit_floor` (a warning) is a diagram that does not fit even with
everything in its give order given, down to the type floor, or one
shrunk to its room after all so that its type prints under the floor. An
assertion written in the spec that does not hold is
`diagram.assert_failed` (an error).

| Code | Severity | Means |
|---|---|---|
| `diagram.area_label_off` | info | an area or feature's name lies mostly off it (a land feature's: on the water), and no area: or water: assertion asks for it; says what took its place |
| `diagram.assert_failed` | error | an assertion written in the source does not hold |
| `diagram.assert_invalid` | error | an assertion names something that does not exist or has the wrong arguments |
| `diagram.assert_unknown` | error | an assertion of a kind InqWire does not know |
| `diagram.edge_through_label` | warning | an edge or line's centre runs through a label's letters (the space above capitals and under letters without descenders does not count) |
| `diagram.edge_through_node` | warning | an edge runs through a node that is not one of its ends |
| `diagram.edge_touches_label` | info | a line's centre misses a label's letters, but its stroke touches them |
| `diagram.edges_omitted` | info | edges are left out of the drawing, with why and how many (an edge implied by a longer path, graph.reduce): what they said is still read from the drawing, and the property that draws them is named |
| `diagram.expand_auto` | info | a schematic map without expand has its crowded centre enlarged, because that leaves fewer problems |
| `diagram.expand_grown` | info | the map's enlarged centre was enlarged further, because that leaves fewer problems |
| `diagram.fit` | info | how a diagram was fitted and placed, said for every diagram (also when nothing had to give): size class, box, scale, type size, printed size, a reflow, a growth limit that held, a shrink to the room, what gave way, every name left out by giving way and every one still without a place; the frame's changes; how the document placed it (fitted exactly, fitted to what was left of the page, moved to page N, frame grown), with what it needs with nothing given when that was asked (or, moved or fitted to what was left giving nothing, that it gives nothing in the frame it has); and the style sheet it was drawn in |
| `diagram.fit_floor` | warning | even with everything in the give order given, down to the min-type floor, some names find no place |
| `diagram.geo_swapped` | warning | a station lies far from the others, but with its two numbers swapped it would lie among them |
| `diagram.junction_off_trunk` | warning | the lines reach a junction only by turning back from the trunk that leads to it |
| `diagram.label_ambiguous` | warning | a station's name lies as near another station as its own, so it reads as the other's |
| `diagram.label_clipped` | error | a label runs past the edge of a fixed canvas |
| `diagram.label_dropped` | info | a label of less than major importance was left out for want of room (a minor stop's name on a crowded map); says what took its place |
| `diagram.label_far` | warning | a label is far from what it labels |
| `diagram.label_gap` | warning | two labels are so close that they read as one (less than label.GapEm font sizes apart) |
| `diagram.label_offset_moved` | info | a name with an offset was placed elsewhere, because at the offset it would collide |
| `diagram.label_over_node` | warning | a label covers a node it does not belong in |
| `diagram.label_overflow` | warning | a label is bigger than the node it is drawn inside |
| `diagram.label_overlap` | error | two labels overlap |
| `diagram.label_unplaced` | error | the label solver found no free position for a label |
| `diagram.legend_over_line` | warning | a line or edge runs under the legend |
| `diagram.legend_overlap` | error | the legend covers a station, a hub or a label |
| `diagram.line_detour` | warning | a link between two stops is drawn far longer (1.5 times or more) than the straight way between them |
| `diagram.line_loops_back` | warning | a drawn line turns back on itself at a stop (135° or more) |
| `diagram.line_low_contrast` | info | a line's colour is hard to see on white (contrast under scene.LowContrast) and it has no casing |
| `diagram.node_clipped` | error | a node lies past the edge of a fixed canvas |
| `diagram.node_overlap` | warning | two nodes overlap |
| `diagram.not_laid_out` | error | the scene has nodes without positions; geometric checks were skipped |
| `diagram.position_untangled` | warning | a line doubled back in the given positions; the schematic layout moved a stop on along the line (check the coordinates or the stop order) |
| `diagram.reflow` | info | a DOT diagram was laid out again for its target (another rank direction, wide ranks staggered) because that prints its type larger |
| `diagram.ring_covers_stations` | warning | a water ring holds most of the stations: it is likely closed along the wrong shore |
| `diagram.ring_degenerate` | error | an area's ring has fewer than three distinct points or encloses no area |
| `diagram.ring_self_cross` | warning | an area's ring crosses itself (a figure eight), so part of it is filled inside out |
| `diagram.ring_self_touch` | warning | an area's ring has a point on one of its own edges: it comes back along itself and fills a slab or leaves a sliver |
| `diagram.station_far_out` | warning | a station lies far from all the others (maplang.FarOutFactor times their median spread): a digit off, or another place of the same name |
| `diagram.station_undefined` | warning | a map line names a station that has no table of its own (a typo?); it was placed between its neighbours |
| `diagram.style_unresolved` | error | the style sheet the source names could not be used (not shipped, a file the host lacks, or one that does not read): the drawing is drawn without it |
| `diagram.text_too_small` | warning | as printed, the drawing's text is smaller than its type floor (fit.min-type, else the size class's min-font) |
| `diagram.water_over_label` | info | a station on land has its name mostly on the water |
| `diagram.water_over_station` | warning | a station is drawn in the water although its position is on land |

## Layout: what laying out did

`check` lays the document out (as it does for `overflow`) and reads the
lines as laid out: what was drawn where, what each line is (a
paragraph's line *n* of *m*, a heading's, a table's row, its header row
drawn again on a page it goes on to, a picture, a caption) and the
block it is of. From those it says what layout did, each finding with
its page (the text's, from 1: a title page not counted, as `render
--report` counts) and, with `--json`, its box (`"page"`, `"box": {"x",
"y", "w", "h"}` in points from the page's top left). `cell_overflow`,
`text_outside` and `picture_shrunk` (above) are said by every check:
something does not fit, and is printed otherwise than written. How the
pages broke is the `layout` profile's (below), which `print` and `kdp`
take in:

| Code | Profile | Severity | Means |
|---|---|---|---|
| `heading_at_foot` | layout | warning | a heading alone at the foot of a page (or a column), what follows it on the next: its `keep-with-next` was off, or could not be held |
| `table_apart` | layout | warning | a heading or caption (style `Caption`, or `{numbering=table}`/`figure`) right before a table on another page than its first rows, or a caption right after one on another than its last |
| `header_at_foot` | layout | warning | a table's header row alone at a page's foot, its first row on the next (a first row too tall to go with it) |
| `orphan_line` | layout | warning | a paragraph split with fewer lines at a page's foot than its `orphans`: layout could not keep them (a page too short) |
| `widow_line` | layout | warning | a paragraph split with fewer lines at a page's top than its `widows` |
| `sparse_page` | layout | warning | a page whose text fills less than `[check] min-fill` (0.3) of its text area: not the last page, a page left blank, nor one `[check] sparse-pages` allows. A page's own anchored frames (anchored to it by number, or to a paragraph on it) count with its text: a painted frame (a background, a border, a picture) or one holding frames for its whole box, an unpainted one for the height of its text, each where it stands in the text area (a page set in frames is as full as they are). Frames on every page (`pages = "all"`/`"after"`) and a master's frames are the page's furniture and do not count, nor does what lies outside the text area (headers, footers, margins); one the text wraps around still makes the text's area smaller, as any frame does |

```
inquire check --profile layout guide.dj            # how the pages broke too
inquire check --profile layout --strict guide.dj   # and fail on any of it (exit 1)
inquire check --profile layout --json guide.dj     # with pages and boxes
```

```toml
[check]
profile = "layout"
min-fill = 0.25           # a page under a quarter full is sparse
sparse-pages = [12, 31]   # these may be (a chapter ending short, a map's page)
```

The layout profile is a profile, not a flag of its own: it switches on
heavier checks by name as `print` does, `[check] profile` carries it
with the document, and `--strict` makes its warnings fail.
`render` does not print these (it prints what it drew otherwise than
asked); `check` does.

## Settings: the flags and `[check]`

```
inquire check --strict doc.dj                    # a warning fails too (exit 1)
inquire check --ignore font_stand_in,unused_note doc.dj
inquire check --error unknown_property doc.dj    # this one is an error here
inquire check --profile print doc.dj             # heavier checks
```

The same settings travel with the document, in layout.toml's `[check]`
(in front matter `[check]` or `[layout.check]`):

```toml
[check]
profile = "kdp"          # layout | print | kdp
strict = true
ignore = ["font_stand_in"]
error = ["missing_asset"]
bleed = "0.125in"        # the page is the trim and this much past it on each side
safe = "0.25in"          # how far inside the trim ink stays (default: the profile's)
dpi = 300                # the least resolution of a picture as placed
min-fill = 0.3           # layout: how full a page must be not to be sparse
sparse-pages = [3]       # layout: pages that may be sparse
invisible-styles = ["Anchor"]  # text meant not to be seen: no low_contrast
```

A flag given is over the setting it names (`--strict=false` too; a list
given replaces the document's). A code `check` does not have, in either,
warns `unknown_check_code` (with the one meant); a profile that does not
exist, `unknown_profile`. `render` leaves out what `[check] ignore`
names from the warnings it prints too.

## Profiles

A profile is a set of heavier checks switched on by name
(`--profile print`, or `[check] profile = "print"`). They are measured
on the pages as laid out, so `check` lays the document out (as it does
anyway, for overflow) and looks at what is drawn.

| Code | Profile | Severity | Means |
|---|---|---|---|
| (layout's) | print | warning | `print` and `kdp` take in the `layout` profile's checks (Layout, above) |
| `low_resolution` | print | warning | a picture under the profile's resolution (`dpi`, 300) at the size it is placed; a vector picture (SVG, EMF/WMF) has none |
| `in_bleed` | print | warning | art (a filled frame, a picture) reaching the trim that stops short of the page's edge in the bleed, or runs to the edge of a page with no bleed (a cut may leave a white hairline) |
| `outside_safe_margin` | print | warning | ink between the trim and the safe margin, which a cut may take: per side, with the pages and how far |
| `past_trim` | print | warning | a frame running past the page's edge (the trim and its bleed): what is there is cut off |
| `font_stand_in` | print | warning | under a print profile any font substitution is a warning, a metric-compatible stand-in too |
| `font_not_embedded` | print | error | a font the PDF uses without embedding it (one of PDF's standard fonts: Helvetica, Times, Courier), which a press, KDP among them, turns down. InQuire embeds every face it prints in, a picture's text too (an SVG's generic `sans-serif`, `serif`, `monospace` prints in the document's own face of that kind, else the computer's, else the Go fonts built in), so this finds only a writer of its own asking for a standard font |
| `gutter_too_small` | kdp, ingram, lulu | warning | an inside margin under the house's least (Lulu: recommended) gutter for the page count, from the houses registry |
| `custom_trim` | kdp | warning | a custom trim size: it prints, but distribution is narrower (KDP: Amazon only, no Expanded Distribution; a 16×23cm book there is the case) |
| `total_ink_exceeded` | fogra39, fogra47, ingram, lulu, pt-* | warning | a page's most total ink over the limit (300% coated, 260% uncoated, Ingram 240%, Lulu 270%), the page and coverage named |
| `out_of_gamut` | fogra39, fogra47, ingram, pt-* | warning | a picture with colours outside the press gamut (over 1% of its pixels): separation will move them; said of the converted picture, or estimated of an RGB one before separation |
| `rich_black_text` | fogra39, fogra47, ingram, lulu, pt-* | warning | text in a rich black (chromatic inks under a heavy black): small text so printed misregisters; black text belongs on K alone |
| `rgb_color` | print (not kdp) | warning | the PDF paints colours in RGB, which a press converts by its own profile (a black into all four inks): once when it paints any fill, stroke or gradient of its own in RGB (none under `[layout.page] color-space = "cmyk"`), naming the colours the document gives in RGB (styles, frames, masters, the page, blocks and spans) to give as `cmyk(…)`; once per RGB picture (CMYK and grey ones are not), color-space or not. An EMF/WMF picture's vectors are not looked at. KDP takes RGB and converts it itself |

**Ink, not boxes.** The safe margin is checked against the ink as it
prints: the page is drawn (at two pixels a point) without the art that
reaches the trim, and the outermost ink found on each side is measured.
A border's stroke and a glyph's bearings, which run past the box they
belong to by a point or so, count; white counts as no ink.

**Bleed.** InQuire's page is the PDF's page: to print with bleed, make the
paper the trim size plus the bleed on each side and say the bleed in
`[check] bleed`. The trim is then the page less the bleed on every side
(KDP's interior bleed has none on the binding's side: a check that
knows the side is the `kdp` profile's to grow).

## The `kdp` profile

Everything `print` checks, with KDP's numbers (Kindle Direct
Publishing's paperback rules, "Set trim size, bleed, and margins"):

* **Safe margin** (outside, top and bottom): at least 0.25in, 0.375in
  with bleed. `kdp` makes that the safe margin unless `[check] safe`
  says another.
* **Gutter** (inside margin) by page count **[built]**:

  | Pages | Least inside margin |
  |---|---|
  | 24–150 | 0.375in |
  | 151–300 | 0.5in |
  | 301–500 | 0.625in |
  | 501–700 | 0.75in |
  | 701–828 | 0.875in |

  The inside margin is the smaller of left and right, or with
  `mirror-margins` the inside margin plus the `gutter`; and the ink on
  the binding's side of each page (a recto's left, a verso's right) is
  measured against the least gutter, so a frame or a border reaching
  into it is said even when the margins are right. A one-page document
  (a cover) is not checked for a gutter.

Designed, not built:

* **Spine width** from the page count and the paper: 0.002252in a page
  on white paper, 0.0025in on cream, 0.002347in for colour; a cover
  whose width is not back + spine + front + 2 × 0.125in bleed is
  warned, and text on the spine under 79 pages (KDP's least for spine
  text) too. Needs the page count of the interior, so the cover's
  check takes it: `[check] interior = "book.dj"` or `pages = 212`.
* **Barcode zone**: KDP prints its barcode 2in × 1.2in at the back
  cover's lower right, 0.25in from the trim and the spine; ink there is
  warned unless `[check] barcode = false` (the cover has its own).
* **Least page count** (24) and **trim sizes** KDP takes.

## Press profiles and the houses registry

`[layout.page] color-space` paints the PDF for a press:
`"cmyk"` (device CMYK, naive conversion), `"fogra39"` (coated) or
`"fogra47"` (uncoated), with `color-intent = "perceptual"` (the
default, for paintings), `"relative"`, `"saturation"` or
`"absolute"`. A fogra document separates its RGB colours and opaque
pictures to CMYK, keeps black and greys on K alone (K100 text stays
K100), limits total ink (300% coated, 260% uncoated), and embeds an
output intent naming the condition. The conversion is a parametric
model of the FOGRA39/47 class (package `press`), honestly labelled:
not a measured ICC profile, and the output intent alone is not a
PDF/X claim (no XMP pdfxid, no TrimBox yet). A printer who wants its
own measured profile still gets device CMYK it can re-separate, and
the proof checks below still measure the ink.

Editing houses are data (package `houses`, each entry with its
source and checked date, unverified fields flagged rather than
guessed): trim sizes (a custom trim carries its distribution
trade-off), bleed, safe margins, gutter by page count, page-count
limits, colour, ink limit, spine factors, spine-text minimum,
barcode, file requirements. The check profiles `kdp`, `ingram`,
`lulu`, `pt-academic` (16×23cm, FOGRA39, legal deposit) and
`pt-editora` derive from the registry; `fogra39`/`fogra47` proof a
press condition without a house. KDP and Lulu take RGB and convert
it themselves, so `rgb_color` is not said under them; IngramSpark
and the Portuguese norms are CMYK-only, so it is, with Ingram's ink
limit 240% and Lulu's 270% proofed either way.

## `inquire test`: golden assertions on the laid-out document

`check` says what may be wrong; `inquire test` says whether the
document is still what it was meant to be: it lays the document out and
holds it to a small TOML file of assertions, one line each, exit 1 when
one fails. Laying out is deterministic (the same files give the same
pages), so it belongs in CI beside the build:

```
inquire test guide.dj                       # guide.test.toml beside it, if any
inquire test guide.dj --spec ci/guide.toml
inquire test guide.dj --json                # every assertion: name, ok, detail, page
```

```
ok   pages 40-52: 48 pages
ok   no empty pages
FAIL "Single tickets" on page 12: it is on page 13
ok   text inside the margins
FAIL no check warnings or errors, none of cell_overflow: warning cell_overflow #fares: page 12: column 3 …
3 passed, 2 failed
```

The file (`guide.test.toml` beside `guide.dj`, `test.toml` in a
document folder, or `--spec`):

```toml
pages = "40-52"          # the page count: "48", "40-52", "40-" (at least), "-52" (at most)
empty-pages = false      # (the default) a page with nothing in its text fails;
                         # one left blank on purpose (a recto start, padding) passes
margins = true           # (the default) every line, row, picture and caption of the text
slack = "0.5pt"          # inside the page's margins, give or take this

[[text]]
page = 1                 # a page (from 1, as check and render --report count: a title
contains = ["Lisbon"]    # page not counted), "last", -1 (from the end), "3-5" (on one of
lacks = ["TODO"]         # them); left out: anywhere

[[text]]
page = "12-13"
contains = ["Single tickets", "Cacilhas €1.40"]

[check]
profile = "layout"       # check under a profile (else the document's [check] profile)
fail-on = "warning"      # the least severity that fails: error (the default), warning,
                         # info, none
deny = ["cell_overflow", "svg_labels"]   # these fail whatever their severity
allow = ["sparse_page"]                  # these never do

# print and colour assertions (each scopeable with `in = "Cover"`):
house = "ingram"         # a house preset (kdp, ingram, lulu, pt-academic,
                         # pt-editora): the colour assertions its registry
                         # entry implies, each overridable below
color-space = "fogra39"  # rgb, cmyk, fogra39 or fogra47: what the PDF paints
max-ink = 240            # most total ink on a page, in percent
black-text = true        # no rich-black text; black on K alone
output-intent = "fogra39"  # true, or the condition it must name
images-cmyk = true       # every picture CMYK or grey
max-gamut = 5            # at most this share of a picture's colours, in
                         # percent, outside the press gamut
```

### Naming blocks: selectors

The assertions below name blocks in a small subset of CSS selectors,
the same words everywhere. A block is named by what it is:

- a **kind**: `para`, `heading`, `list`, `item`, `quote`, `code`,
  `table`, `break`, `div`, `raw`, `footnote`, `pause`, `diagram` —
  and `picture`, a block that holds a picture;
- a **style's name** (`Title`, `Lead`): a block carrying it. A word
  that is a kind names the kind; any other word names a style;
- **`#id`**: the block with that id; **`.class`**: a block carrying
  the class; **`"text"`**: a heading whose text is this;
- **compounds**: `heading.chapter`, `.warning.reviewed`, `para#intro`
  — all of them on one block;
- **a space** (the descendant combinator): `div.chapter para` is a
  paragraph inside a chapter div; `heading "Intro" para` the
  paragraphs of the section the heading opens (a heading stands over
  its section: everything up to the next heading of its level or
  higher);
- **a comma**: any of the group (`table, picture`).

Nothing else: no pseudo-classes, no attribute selectors, no other
combinators. A selector that does not parse, or a scope or anchor
that does not resolve, fails the test — a spec error is never a
silent pass.

A **scope** narrows an assertion to one heading's section:
`in = "#body"` (or `in = "\"Body\""`) — from that heading to the end
of its section. Counts and words inside a scope count only its
blocks; page fills only the pages it occupies. The scope key works
on `words`, the page fills, and each `[[count]]`.

### Counts, places, and the shape of the book

```toml
words = "900-1100"       # the document's words, as a range like pages
in = "\"Body\""          # scope for words and the fills: this section only

[[count]]                # how many blocks a selector matches
match = "picture"
count = "4-6"
in = "#body"             # (optional) only in this section

[[place]]                # where a block is laid out
match = "\"Second chapter\""
page = "3-5"             # a page or range, as a text's
starts-page = true       # it is the first thing on its page
side = "recto"           # its first page is a recto (or "verso")

[[together]]             # two blocks on one page, or near
a = "#fig"
b = "\"First chapter\""
within = 1               # pages apart at most (0, or unset: the same page)

min-fill = 0.25          # every content page uses at least this much of its
last-page-fill = 0.4     # text area; the second: the last page only. A page
                         # left blank on purpose is exempt from both
min-fill-scope = "page"  # where fills are measured: "page" (the text
                         # area), "frames" (the flow frames together),
                         # "frame:NAME" (that frame alone)
min-type = 7             # the smallest printed type in the document (pt)
page-size = "a5"         # the trim size ("148x210mm" also reads)
min-dpi = 300            # every picture's effective resolution, at least
toc = true               # every contents entry's printed page is its heading's
page-numbers = true      # no {{page}}/{{pages}} field left unfilled
headings = true          # no skipped heading levels, no empty headings
leftovers = true         # no TODO, Lorem ipsum, XXX or unfilled {{…}} anywhere
duplicates = true        # no two identical body paragraphs
table-headers = true     # a table split over pages repeats its header row
widows = 2               # a paragraph over a break: at least this many lines
orphans = 2              # at its start on the new page / its end on the old
crossrefs = true         # every {{pageref:id}} prints the page its block is on
footnotes = true         # every note at a page's foot is set on its call's page
hyphens = 2              # at most this many hyphenated lines in a row, in
                         # any paragraph
fonts = true             # no font substituted, and every font used embedded
```

### Fill styles

One fill number rarely fits a whole document: a magazine holds its
body pages to 95% and lets its cover, its openers and the page a
section ends on be as sparse as they are. A `[[fill]]` rule names
the pages it governs — by master, by section, by a block standing
on them, or by place — and what it asks of them, its own `min-fill`
or `exempt`:

```toml
min-fill = 0.95

[[fill]]
master = "Cover"         # pages set on this master
exempt = true

[[fill]]
master = "Opener"
min-fill = 0.8
scope = "frames"         # measured in its frames together, not the
                         # page: a half-empty head frame over full
                         # columns is not a full opener
                         # ("frame:top" measures that frame alone)

[[fill]]
in = "#warnings"         # the pages this section occupies
min-fill = 0.5

[[fill]]
match = ".plate"         # the pages a matching block stands on
exempt = true

[[fill]]
page = "section-last"    # or 3, "3-5", "last", -1, "section-first":
exempt = true            # a top-level section's edge page, when no
                         # other section shares it
```

A rule gives exactly one of `master`, `in`, `match`, `page`, and
exactly one of `min-fill`, `exempt`; `scope` is where its fill is
measured (`page`, `frames`, `frame:NAME`), defaulting to the spec's
`min-fill-scope`, else `page`. The rules cascade, least specific
first: the document's `min-fill`, then master rules, then
`in`/`match` rules, then page rules; within a tier the later rule
wins, as in CSS. A page nothing governs is not held; a page left
blank on purpose is exempt whatever the rules say. A rule reaching
no page — an unknown master, a selector matching nothing laid out,
a named frame a governed page does not have — fails, named: a fill
style that silently governs nothing is a typo, not a pass. A
failure names the page, its fill, where it was measured, the
threshold, and the rule that set it: `page 4 is 60% filled, under
95% (min-fill 95%)`, `page 2 is 40% filled in frame top, under 80%
(master Opener min-fill 80% in frame top)`.

`crossrefs` holds the page references (`{{pageref:id}}` in the text)
to what the render found: the number each printed against the page
its block was laid out on, the two settled over layings out like a
contents page's numbers. A reference to no block is a `broken_link`
in `check`. `footnotes` holds a document that sets its notes at
pages' feet: a note carried to the next page fails. A document whose
notes print at a chapter's or the document's end is exempt by
design — the outcome says so rather than failing. `hyphens` counts
the lines the typesetter hyphenated (a line ending in a hyphen it
put in), in a row, within one paragraph; a note's or cell's lines do
not count toward the text's runs. `fonts` fails on a substituted
font (the layout's `font_substituted`: a family asked for that is
not there, printed in another) and on any font the pages' text is
set in that the PDF does not embed — the PDF's base-14 fonts
(courier, helvetica, times) embed nothing and fail like any other.

### Anchors and classes

A `[[anchor]]` table holds one block (its `match` must name exactly
one) to a rule:

```toml
[[anchor]]
match = "\"Second chapter\""
before = "\"Appendix\""     # document order: before (or after) another block
near = "\"First chapter\""  # word distance: at most this many words between
words = 400
section-words = "800-1200" # the word range of the section it opens
position = "first"         # the first (or "last") thing on its page
occurs = 3                 # its id or text occurs exactly this often
in-toc = true              # it is (or, false, is not) in the contents
with = "picture"           # its section (or, with-in = "page", its page)
with-in = "section"        # holds a block the selector matches
referenced = true          # a link points at its id (false: none does)
style = "Chapter"          # the style it carries
text = "All rights reserved."  # its exact text (the golden clause)

[[class]]                  # a house rule over a class: every block with
has = "warning"            # this class…
also = "reviewed"          # …also carries this class (or: style = "Warning",
                           # the style it carries; never = "Draft", a style
                           # it never carries)
```

A class's presence count is a `[[count]]` with a `.class` selector.
`check` itself warns on an unknown *style* (`unknown_style`); marker
classes carry no such registry, so class discipline lives here.

### Could come next

Not yet assertions, and what each would need:

- **footnote placement for endnotes** (a note in its chapter's list,
  in order): `footnotes` covers notes at pages' feet; notes at a
  chapter's or the document's end are placed by construction, and a
  test could hold their order and numbering against their calls.
- **a split span's continuation mark** (a rowspan cell split over a
  page break says "(continued)"): the typesetter splits the cell
  silently; a test would need the mark first.

Without a file, the defaults run: no empty pages, the text inside the
margins, no check errors. Strings are matched on the text drawn on the
page with spaces and line breaks taken as one (a phrase may wrap), and
also with none (a word drawn in pieces). The margins are the text area each
line was laid out in: the page's margins (`mirror-margins` and `gutter`
taken in), or a master's frames together; notes, floating frames and
running heads, which stand outside it by design, are not held to it. A document's `[check]` (`ignore`, `error`, `min-fill`,
`sparse-pages`) applies as in `check`.

### Diagrams in `inquire test`

A `[[diagram]]` table tests a diagram block as it was laid out in its
frame, in the general terms of InqWire's result: nodes, edges, groups
and labels, with a map's lines and stops as one case of them. Every
assertion the diagram's own spec holds is an outcome too, by its source
text (`ok   diagram #harbour: assert terminus:red:Docks`).
A sheet's assertions are outcomes the same way; `style` names the
sheet the diagram must be drawn in and holds them together (`ok   diagram
#harbour: style pocket-guide`, else what it was drawn in, or the
assertions that failed with their first problem). A style assertion that
fails is `diagram.assert_failed` in `check`, with its places, like any
other.

```toml
[[diagram]]
block = "#harbour"            # the diagram: "#id", or its address as check gives it
asserts = ["terminus:red:Docks", "not-via:red:Ferry Pier"]   # more, in InqWire's language,
                              # run on the drawing as laid out (the spec is not edited)
labels-placed = "all"         # every label has a place (none left out); or a number: at least
max-dropped = 0               # names fitting may leave out, at most
size = "page"                 # the size class it was drawn for: pocket, page, poster
min-type = 6                  # its ordinary type prints at least this (points)
style = "pocket-guide"        # drawn in this style sheet (the name the document gives it, or the
                              # sheet's own [style] name), and every assertion of the sheet held
legend = ["Red line", "Blue line"]          # the legend's rows' text, in order: a value scale's
                              # heading and swatches among them (["Zones", "Z1", "Z2", "Z1–Z2"])
problems = ["line_loops_back"]              # codes it must have (diagram. may be left off)
no-problems = ["label_unplaced", "fit_floor"]   # codes it must not have

  [[diagram.node]]            # a node (a station, a box, a state) by its id
  id = "docks"
  name = "Docks"              # the text beside or in it
  placed = true               # its label has a place
  lines = ["red", "blue"]     # lines it is on (others may be too)
  groups = ["central"]        # groups it is in

  [[diagram.label]]           # a label by its text
  text = "Halfway"
  placed = true               # or dropped = true (left out for want of room)
  side = "e"                  # the compass side of its anchor it sits on
  leader = false              # set off with a leader line
  owner = "node halfway"      # what it belongs to

  [[diagram.edge]]            # an edge, by the ids of its ends
  from = "check"
  to = "report"
  label = "no"                # its label's text
  line = ""                   # the line it is a piece of

  [[diagram.group]]           # a group (a cluster, a hub, a box) by its id
  id = "cluster_front"
  title = "Front end"
  contains = ["read", "parse"]

  [[diagram.line]]            # a line (a metro line, a DOT line= chain) by its id
  id = "red"
  stops = ["hill", "central", "market", "docks"]   # in drawn order, exactly
  listed = true               # the legend lists it

  [[diagram.area]]            # a map's area (a region, a group, a sector, water) by its id or name
  id = "south"
  name = "South bank"
  kind = "group"              # region, group, sector, water, …
  group = "South bank"        # (a region) the group it is drawn in, by id or name
  members = ["Almada", "Seixal"]   # (a group) regions it holds (others may be too)
  value = [2, 3]              # its value: a number, or a range [lo, hi]
  placed = true               # its name has a place
  leader = false              # its name on a leader line from inside it

  [[diagram.connection]]      # a map's [connection.ID] by its id
  id = "ferry"
  from = "Lisboa"             # its ends: an area's or group's id or name, or a station's id
  to = "south"
  label = "ferry · Z2"        # its label's text
  placed = true               # its label has a place
```

A failed `legend` says the rows it found, a scale's heading marked
(`legend: Zones (heading), Z1, Z2`).

testdata/diagrams/diagrams.dj and diagrams.test.toml beside it are a
worked example: a map from a file, a DOT diagram, and a zone map whose
regions come from a GeoJSON file beside its spec.
