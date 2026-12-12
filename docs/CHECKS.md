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
| `dialect_spelling` | warning | a word in another dialect's spelling |
| `glossary` | warning | a translation not using a glossary's term (`check --glossary`) |
| `glossary_language` | warning | a glossary without the translation's language |
| `overflow` | warning | a slide's text, or a fixed frame's, that does not fit |
| `render_failed` | error | the document could not be laid out |
| `unknown_property` | warning | a style property InQuire does not have: ignored; the message names the one meant (`break-before` → `page-break-before`, `colour` → `color`) |
| `table_only_property` | warning | `border` or `header-bold` on a paragraph or character style: only table styles draw them |
| `unknown_layout_key` | warning | a layout.toml key InQuire does not have: ignored, with the one meant |
| `picture_unreadable` | warning | a picture that cannot be drawn: a placeholder box prints instead |
| `svg_unsupported` | warning | an SVG element or feature the PDF does not draw, named; the rest of the picture is drawn |
| `font_substituted` | warning | a font family the computer lacks: another family prints (named) |
| `font_stand_in` | info | a family printed in its metric-compatible stand-in (Arial in Liberation Sans) |
| `font_face` | warning | a weight or style of a family the computer lacks: another face of it prints (named) |
| `frame_on_blank_page` | warning | a page frame anchored to a page left blank (a break to a recto or verso, or `pad-pages`): it is not drawn |
| `layout_value` | warning | a layout.toml value its key does not take (`number-format = "roman"`, `openings`, a part's `start`, `margin-notes`): the default is used |
| `unknown_part` | warning | `{part=name}` on a block with no `[parts.name]`: the part starts where the text is, its numbers going on |
| `field_braces` | warning | a running head or foot (`[page] header`, `footer`…) with `{page}`, `{section}`… in single braces: printed as written; `{{page}}` is the field |
| `keep_too_tall` | warning | a block kept together (`keep-together`) taller than a page: it is split where it must, its widows and orphans kept |
| `low_contrast` | warning | text whose colour is too close to what it is drawn on, under WCAG 2's 4.5:1: a paragraph or character style's colour on its own background (white text on a pale pill), a span's own `color`/`background`, a style's or span's colour on the white page when it has no background (white text with nothing behind it); with a page master that has a background of its own the white-page case is not said |
| `unknown_check_code` | warning | a code in `--error`, `--ignore` or `[check]` that check does not have |
| `unknown_profile` | warning | a check profile that does not exist |
| `check_setting` | warning | a `[check]` setting that cannot be read |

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
profile = "kdp"          # print | kdp
strict = true
ignore = ["font_stand_in"]
error = ["missing_asset"]
bleed = "0.125in"        # the page is the trim and this much past it on each side
safe = "0.25in"          # how far inside the trim ink stays (default: the profile's)
dpi = 300                # the least resolution of a picture as placed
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
| `low_resolution` | print | warning | a picture under the profile's resolution (`dpi`, 300) at the size it is placed; a vector picture (SVG, EMF/WMF) has none |
| `in_bleed` | print | warning | art (a filled frame, a picture) reaching the trim that stops short of the page's edge in the bleed, or runs to the edge of a page with no bleed (a cut may leave a white hairline) |
| `outside_safe_margin` | print | warning | ink between the trim and the safe margin, which a cut may take: per side, with the pages and how far |
| `past_trim` | print | warning | a frame running past the page's edge (the trim and its bleed): what is there is cut off |
| `font_stand_in` | print | warning | under a print profile any font substitution is a warning, a metric-compatible stand-in too |
| `gutter_too_small` | kdp | warning | an inside margin under KDP's least gutter for the page count |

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
