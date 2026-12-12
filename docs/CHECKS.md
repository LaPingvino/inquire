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
| `unknown_field` | warning | a `{{field}}` with no value |
| `unknown_layer` | warning | a `.toml` file in a bundle that is no layer |
| `unknown_meta` | warning | a `[meta]` key that is no metadata |
| `unmapped` | warning | an office element InQuire does not model, kept as a plain paragraph |
| `raw_text` | warning | a passthrough block holding text other formats lose |
| `raw_block` | warning | a raw block of another format |
| `passthrough_missing` | warning | a passthrough block whose source is gone |
| `passthrough_lost` | warning | passthrough content an edit drops |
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
| `table_only_property` | warning | `border` or `header-bold` on a paragraph or character style: only table styles draw them |
| `unknown_layout_key` | warning | a layout.toml key InQuire does not have: ignored, with the one meant |
| `front_matter_table` | warning | a layout or styles table written at the top of a file's front matter (`[master.X]`, `[paragraph.Body]`, `[[frames]]`): top-level tables are data, so it would do nothing; the message gives the right spelling (`[layout.master.X]`) |
| `picture_unreadable` | warning | a picture that cannot be drawn: a placeholder box prints instead |
| `svg_unsupported` | warning | an SVG element or feature the PDF does not draw, named; the rest of the picture is drawn (its text's fonts are not among them: see `font_substituted`) |
| `font_substituted` | warning | a font family the computer lacks: another family prints (named); for an SVG's text, prefixed by the picture, when no family of its font-family list is found (the embedded face it prints in named: the document's own of the family's kind, else the computer's) |
| `font_stand_in` | info | a family printed in its metric-compatible stand-in (Arial in Liberation Sans), in the text or an SVG's |
| `font_face` | warning | a weight or style of a family the computer lacks: another face of it prints (named), in the text or an SVG's |
| `frame_on_blank_page` | warning | a page frame anchored to a page left blank (a break to a recto or verso, or `pad-pages`): it is not drawn |
| `layout_value` | warning | a layout.toml value its key does not take (`number-format = "roman"`, `openings`, a part's `start`, `margin-notes`): the default is used |
| `unknown_part` | warning | `{part=name}` on a block with no `[parts.name]`: the part starts where the text is, its numbers going on |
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
| `picture_shrunk` | warning | a block picture asked wider (`width=`) than its column, or taller than a page: set smaller, by how much, on which page. One without `width=` is set at its own size or its column's width, whichever is less, by design, and not said (an SVG's pixel size is no author's ask); a picture inside a line wider than its column is `text_outside` |
| `unknown_check_code` | warning | a code in `--error`, `--ignore` or `[check]` that check does not have |
| `unknown_profile` | warning | a check profile that does not exist |
| `check_setting` | warning | a `[check]` setting that cannot be read |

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
| `gutter_too_small` | kdp | warning | an inside margin under KDP's least gutter for the page count |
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
```

Without a file, the defaults run: no empty pages, the text inside the
margins, no check errors. Strings are matched on the text drawn on the
page with spaces and line breaks taken as one (a phrase may wrap), and
also with none (a word drawn in pieces). The margins are the text area each
line was laid out in: the page's margins (`mirror-margins` and `gutter`
taken in), or a master's frames together; notes, floating frames and
running heads, which stand outside it by design, are not held to it. A document's `[check]` (`ignore`, `error`, `min-fill`,
`sparse-pages`) applies as in `check`.
