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
| `frames_only_first_page` | info | a first page holding only page-anchored frames, kept as a page of its own |
| `unknown_check_code` | warning | a code in `--error`, `--ignore` or `[check]` that check does not have |
| `unknown_profile` | warning | a check profile that does not exist |
| `check_setting` | warning | a `[check]` setting that cannot be read |

## Profiles

A profile is a set of heavier checks switched on by name
(`--profile print`, or `[check] profile = "print"`).

| Code | Profile | Severity | Means |
|---|---|---|---|
| `low_resolution` | print | warning | a picture under the profile's resolution (300 dpi) at the size it is placed |
| `in_bleed` | print | warning | ink in the bleed that does not reach the trim |
| `outside_safe_margin` | print | warning | ink between the trim and the safe margin, which a cut may take |
| `past_trim` | print | warning | a frame running past the trim (and its bleed) |
| `gutter_too_small` | kdp | warning | an inside margin under KDP's least gutter for the page count |
