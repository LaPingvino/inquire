# Lists and ODT styles (InQuire 0.4.1, 2026-12-10)

Repro files: `../roundtrip-041/nudge-lists/` (`build_lists.py`,
`lists.docx`, `lists.odt` (LibreOffice-converted), `lists.dj`,
`lists-odt.dj`, round-trip outputs, `probe*.dj`).

**`lists.docx`** (python-docx + raw `numbering.xml`, LO-verified by
rendering to PDF — LO shows `1. / a) / b) / • / I.`, continuation `4. /
5.`, restart at `5`, override list as `–` bullets, Wingdings ``/``):
a 4-level mixed list (decimal / lowerLetter / bullet / upperRoman), the
same `numId` reused after a plain paragraph (should continue at 4), a `num`
with `lvlOverride startOverride=5`, a `num` with `lvlOverride` carrying a
whole `w:lvl` flipping level 0 to a bullet, Wingdings-bullet levels, a
picture-bullet level (`lvlPicBulletId` + related image), direct formatting
in an item.

**`lists.odt`** — the same file converted by LibreOffice, so a genuine
LO-authored ODT with real list styles (`WWNum1–5`), plus
`text:continue-numbering="true"` on the continued list.

Ran for each: `inquire outline`, `inquire check` (ok everywhere, even on
the mis-reads), `inquire convert` to `.dj`, and `.dj → .docx/.odt → .dj`
with diff. All bodies are byte-stable through round trips — the mis-reads
below are stable, not drift.

## 1. LOST — ordered formats other than decimal are normalized to decimal (both paths)

Command: `inquire convert lists.docx lists.dj`. Input: level 1
`lowerLetter "%2)"`, level 3 `upperRoman "%4."`. Expected: `a) First
sub-item`, `I. Deep roman item`. Got: `1) First sub-item`, `1. Deep roman
item`. The `)` marker survives, the letter/roman format doesn't. Root
cause, verified in source and by probe: the model only has
`Ordered/Start/Marker("."/")")`, and the djot reader only recognises digit
markers (`isDigit` in `parseList`'s `same()` in `djot/block.go`) —
hand-written `a. one` / `i. one` in a `.dj` parse as plain paragraphs. So
letter/roman lists cannot survive `.dj` at all; this is a model gap, not
just a reader gap.

## 2. LOST — list continuation across an intervening paragraph (both paths) — the most promising one

Command: `inquire convert lists.docx lists.dj`. Input: items with
`numId=1`, a plain paragraph, then items with `numId=1` again (LO renders
`4. Fourth top item`, `5. Fifth top item`). Expected: `4. / 5.` Got: `1.
Fourth top item, should continue at 4` / `2. Fifth top item`. Same on the
ODT path, even though LO wrote `text:continue-numbering="true"` on the
continued list — the ODT reader doesn't read that attribute
(`odf/body.go` `listOf` has no continue handling). Deeper probe: the model
*can* represent this — hand-written `probe3.dj` (two lists separated by a
paragraph, second starting at 4) survives `.dj → .docx → .dj` as `4. /
5.`. So it's purely a reader gap: neither reader tracks numbering state
across lists. (Related `.dj`-reader quirk, same probe: two ordered lists
separated *only* by a blank line merge into one loose list — `parseList`
continues across blank lines — so `1. / 2. / [blank] / 4. / 5.` renumbers
to `1–4` through `.docx`. With a paragraph between them they stay
separate.)

## 3. WRONG READ — `lvlOverride` format changes ignored (DOCX only)

Command: `inquire convert lists.docx lists.dj`. Input: `numId=5`,
`lvlOverride` with a full `w:lvl` changing level 0 to `bullet "–"`.
Expected: bullets (LO and Word honour it). Got: `1. Should be a bullet if
the override is honoured…`. Source confirms: `readNumbering` in
`ooxml/numbering.go` only applies `startOverride`, never a `w:lvl` inside
`lvlOverride`. Contrast: the ODT path reads this list correctly as bullets
(`- Should be a bullet…`), because LO baked the override into the ODF list
style. ODT gets this one right, DOCX wrong.

## 4. CHANGED (normalized) — custom bullet characters dropped (both paths)

Input: Wingdings `` (U+F0D8) and `` (U+F0B7) bullets. Got: plain `-`
bullets at both depths. Model has no bullet-character field; the writer
emits `•/◦/▪` by depth. Minor, but a real Word document's `` bullets come
back as `•`.

## 5. INCONCLUSIVE — picture bullets

The `lvlPicBulletId` construction isn't valid: LO itself falls back to `•`
and drops the image on conversion to ODT, so there's no working reference
to judge InQuire against. InQuire reads the level as a plain bullet; there
is no `lvlPicBullet` handling anywhere in the reader. Not a finding, just
an untestable corner with this construction.

## 6. SURVIVED — nesting, restart, direct formatting (both paths)

4-level nesting with correct indents; `startOverride=5` honoured
(`5. / 6.`); deep bullet level; bold + red run inside an item survive (in
the 0.4.1 trailing-space span form `{*bold lead *}[red middle
]{color="#c00000"}`).

## 7. Style noise: both readers import *every* defined style, used or not

`lists.dj` (DOCX path) is 832 lines / 163 style tables for a document
using ~5 styles — python-docx's template junk (all `ColorfulGrid` /
`LightGrid` / `MediumShading` table styles etc.). `lists-odt.dj` is 453
lines / 85 tables (LO defaults + `WWNum` list styles). So the ODT path is
**not** generally noisier — it depends on the source file's own style
count. The earlier 0.4.1 observation (ODT materialising `Code` /
`SlideBody`) was InQuire's own writer echo: InQuire-written `.odt` files
carry InQuire's defaults in `styles.xml`, which the reader re-imports. A
foreign LO file shows no `Code`/`SlideBody`. Round-trip churn is cosmetic:
DOCX RT drops `leading = 1.0` / `space-after = 0.0` (832→634 lines); ODT RT
drops the whole `[styles.table]` section, converts `leading` →
`line-height`, and mangles the date (`2013-12-23T23:15:00Z` →
`2013-12-23T23:15:00`, `Z` dropped).

## 8. Testing gotcha worth knowing

`.dj → .dj` convert is a passthrough for unedited content (`inquire diff`
shows nothing) — always round-trip through `.docx`/`.odt` to actually
exercise the model. The first probe "round trips" were meaningless until
re-run through `.docx`.

**Bottom line:** the dive-worthy bug is #2 (continuation lost on both
paths, even with explicit `continue-numbering`), with #1 (letter/roman
formats) and #3 (ignored `lvlOverride` formats) as real but model-limited
seconds.
