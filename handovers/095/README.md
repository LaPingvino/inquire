# 095 — InQuire 0.14.0 probe (2026-12-12)

Installed v0.14.0 over v0.13.0. Probed every claim in
`handover/2026-12-12-0518-claude.md`. Repros: `toc.dj`, `frames.dj`,
`roman.dj` in this directory.

## Verified

- **TOC** (`toc.dj`): `::: toc {levels="1-2" title="Enhavo"}` fills
  from headings with dot leaders and correct pages; `toc=false`
  excludes, `toc-subtitle=` prints under the entry. ODT gets
  `text:table-of-content`, DOCX a `TOC \o "1-2" \h` field; both read
  back as a toc block with levels/title/toc attrs intact.
- **Roman front matter** (`roman.dj`): entries show `i` for the
  front part and `1` after the decimal restart — the Iqán case works.
- **Hyphenation eo** (`toc.dj`, style `hyphenation=true, lang="eo"`):
  es-perantistoj, malfacil-aĵoj, mon-do, in-struojn; `Kitáb` stays
  whole as promised. ODT `fo:hyphenate="true"`, DOCX
  `w:autoHyphenation`; `hyphenation` + `lang` survive read-back both
  ways.
- **Header/footer/margin frames** (`frames.dj`, no `region`, running
  `pages="all"`): top-margin frame → DOCX `word/header1.xml`,
  bottom → `word/footer2.xml`, side-margin thumb anchored in the
  header; ODT keeps all three in styles. `--drop-frames
  header,footer,margin` leaves them out and names them
  (TopHead, BotFoot, SideThumb).
- **`{.PageBreak}`**: real break in PDF; ODT `fo:break-before="page"`,
  DOCX `w:pageBreakBefore`.
- **`front_matter_table`**: `[master.X]` warns with the
  `[layout.master.X]` spelling.
- **`dialect_spelling`**: one line, "in 6 blocks: #/1 … #/5, …".

## Deliverables re-rendered, unchanged

- Iqán interior 160pp, transit guide EN 47pp, planner 5×8 76pp —
  same page counts as 0.13.0. Nothing rebuilt in place: the Iqán's
  hand-built contents frames (page 7) still work, and adopting the
  native toc (star/rules/subtitles redesign) is Joop's call, not a
  silent swap. Editor DOCX/ODT unaffected (no frames in
  `iqan-eo-editor.dj`).
- Iqán `check` still shows the known `low_contrast` lines
  (Hidden/Anchor white-on-white intentional, gold MarginNote 4.3:1).

## Minor finding

- `::: {part=front}` (div form) is silently accepted but does
  nothing: headings inside get TOC page `0` and no part numbering.
  Part is a block attribute (`# H {part=front}`); `check` could warn
  on `part=` on a div, like `front_matter_table` does. Repro: wrap
  `roman.dj`'s sections in `::: {part=…}` divs.
