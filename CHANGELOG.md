# Changelog

What changed between releases, newest first. (Started with 0.9.x; the
releases before it are described by their tags' messages.)

## [Unreleased]

### Added

- `letter-spacing` (tracking) as a style property and direct formatting
  on paragraphs and spans: drawn in the PDF (`Tc`) and measured into line
  breaking, written as ODF `fo:letter-spacing` and DOCX `w:spacing` in
  `w:rPr`, and read back from both; CSS `letter-spacing` in HTML.
- SVG pictures are drawn as vectors in the PDF (`metafile.DecodeSVG`):
  paths, shapes, fills and strokes with opacities and dashes, groups,
  transforms, the viewBox, `<use>`, clip paths, linear and radial
  gradients, text, embedded PNG/JPEG. What is not drawn (CSS `<style>`,
  masks, filters, markers…) is named in an `svg_unsupported` warning.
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
- An SVG (or a metafile) in a picture frame printed as an empty box, an
  SVG in the text as "not a picture" (its bytes were handed to the
  raster decoder); a picture that cannot be drawn now warns
  `picture_unreadable` instead of printing a silent placeholder.
