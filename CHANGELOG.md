# Changelog

What changed between releases, newest first. (Started with 0.9.x; the
releases before it are described by their tags' messages.)

## [Unreleased]

### Added

- `letter-spacing` (tracking) as a style property and direct formatting
  on paragraphs and spans: drawn in the PDF (`Tc`) and measured into line
  breaking, written as ODF `fo:letter-spacing` and DOCX `w:spacing` in
  `w:rPr`, and read back from both; CSS `letter-spacing` in HTML.
- docs/CHECKS.md: every problem code `check` gives, in one list
  (`check.Codes`).

### Fixed

- A style property InQuire does not have (a typo, CSS's `colour`,
  `break-before`, `padding`) was ignored silently: `check` and `render`
  now warn `unknown_property` for each, with the property meant;
  `border`/`header-bold` on a paragraph or character style warn
  `table_only_property`; an unknown layout.toml key warns
  `unknown_layout_key`. `render` prints its warnings on stderr (and in
  `--json` as `problems`).
