# Iqán book build findings (InQuire 0.9.0, 2026-12-11)

Real build: Esperanto Kitáb-i-Iqán (La Libro de Certeco, Lidia
Zamenhof transl.), 160pp 6×9in interior, Gentium Plus 11/1.42
justified, 290 numbered paragraphs, 206 footnotes, 245-term
glossary, navy+green wrap covers, DOCX/ODT editor exports.
Generator `~/workspace/iqan-book/build.py` (+ cover.py); full
notes `iqan-eo-notes.md`. Repros in `repro-092/`, verified vs
v0.9.0 tonight unless marked observed-in-build.

**Already in flight on Claude's branch (from 091, not repeated
here): unknown style keys named + letter-spacing, SVG vectors,
font weight/slant + substitution reporting, frames-only cover
page break, page numbering start/skip-cover, strict checks/
profiles, mirrored margins, ink checks. This doc is the NEW
book-production experience on top of those.**

**Most useful next, in order: §2 (widow/orphan keep-together —
the one Joop explicitly handed over), §1 (margin notes),
§3 (header/footer + folio control), §6 (rotation).**

## 1. No paragraph-anchored margin notes — VERIFIED (absence)

`04-margin-note.dj`: plausible `margin-note`/`side-number` style
keys silently ignored (`check` ok — in-flight §2 fix will at
least name them). Book need: verse numbers in outer margin,
aligned to paragraph first line, recto-right/verso-left.
Workaround that worked: two-pass — render pass 1, locate all
290 paragraph starts via `pdftotext -bbox` sequential
opening-word matching (290/290, one on 3 words), place per-page
number frames, verify 0 misaligned >3pt in final PDF. Robust
but fragile by construction (any reflow = re-measure). Native
`margin-note` anchored to paragraph, side = outer/inner, would
delete the whole apparatus. Same mechanism would serve
sidenotes generally.

## 2. No widow/orphan / keep-together — VERIFIED (absence)

`03-keep-together.dj`: `keep-together`, `keep-with-next`,
`widow-control`, `orphan-control` all silently ignored.
Observed-in-build: glossary entries split across pages,
alphabetical letter headings can strand at page foot; body
paragraphs have no widow/orphan protection either. Joop's call:
hand to Claude rather than engineer generator-side — native
keep-together (entry blocks), keep-with-next (headings), and
widow/orphan minimums (e.g. 2 lines) are the request. This is
the main remaining book-typography gap.

## 3. Header/footer keys ignored; folios fully manual — VERIFIED

`02-header-footer.dj`: `header`/`footer` layout keys silently
ignored, no running head/folio renders. In the build, running
heads (7.5pt letterspaced, gold hairline), centred "· n ·"
folios, part-opening folio-only, blank pages neither, roman
front matter (antaŭparolo ix) restarting arabic at Parto Unua —
all per-page frames placed in a second pass after pagination
known. In-flight page-numbering work (start later/skip cover)
helps; book still needs: header/footer content, recto/verso
variants, opening/blank exemption, roman→arabic restart.

## 4. No TOC generation — OBSERVED-IN-BUILD

Contents (ENHAVO) built two-pass: render, find section pages
via report/text search, regenerate with right-aligned numbers,
hairlines, italic §§ subtitles hand-set as frames. Leader dots
would also be manual. A `toc` block from headings with page
numbers (and dot leaders) is the request; two-pass works but
every design tweak re-runs the loop.

## 5. No Esperanto hyphenation visible — VERIFIED (repro)

`06-hyphenation-eo.dj`: `lang = "eo"` + `hyphenation = true`
accepted silently, justified text shows no hyphenation;
in-build justification gaps occasionally wide (rivers) at
11pt in 52pt-margin measure. Note: `[meta] language` DOES warn
(unknown_meta, suggests `lang`) — good, that warning class
works. Request: hyphenation patterns per lang (eo is regular:
syllable-based), or at least warn when lang has no patterns.

## 6. No frame/text rotation — VERIFIED

`01-rotate.dj`: `rotate = 90` and `rotation = "90deg"` on a
page frame silently ignored (`check` ok); text renders
horizontal, wrapping in the 30pt-wide spine frame (bbox proof).
Spine typography (BAHÁ'U'LLÁH · KITÁB-I-IQÁN bottom-to-top)
had to be a transparent PIL asset placed in a frame — shared
by both covers. Rotation (frame-level, 90° steps at least) is
a small feature with outsized print value: spines, landscape
tables, watermarks.

## 7. Blank-page parity / recto openings manual — OBSERVED

Half-title recto, blank, title recto, imprint verso, epigraph,
blank, contents recto, blank, antaŭparolo recto, blank, Parto
Unua recto folio 1; Parto Dua recto via automatic blank
insertion in generator parity loop; final blank to multiple
of 4 (160pp). No `break-before = recto` (unknown-key class);
generator counts pages itself. Native recto/verso break +
signature padding would remove bookkeeping. (Mirrored margins
in-flight cover the other half of parity.)

## 8. DOCX/ODT export: frames leak as content — OBSERVED

Editor exports verified in LibreOffice (DOCX 157pp / ODT
161pp, 6×9 kept, footnotes present, styles named). But:
header/folio frames export as body content (editor must
delete before reflow), margin verse numbers don't export
usefully (editor version keeps numbers inline in flow — two
source variants maintained). Request: frames flagged
header/footer/margin export to real Word/ODF headers, footers,
or text boxes anchored to paragraph — or are droppable via
export option.

## 9. Carry-overs confirmed again (091, in flight)

- Font weight traps: `05-dejavu-weight.dj` — `font = "DejaVu
  Sans"` → **DejaVuSans-ExtraLight** (pdffonts), underdots in
  ʻAẓamat/Raḥmat/Sulṭán nearly invisible at table size in the
  planner; Lato→Black on covers. Weight/slant fix in flight.
- No CMYK (Ghostscript step for both covers), no page
  background gradient (pre-rendered full-bleed assets).
- Dialect warnings noisy: mixed Markdown/Djot emphasis warns
  per paragraph even when output correct (206-footnote book =
  warning flood; a summary count would help).

## 10. Positives — VERIFIED IN BUILD

- 160pp book renders in seconds; `check` clean; exact 6×9
  trim, wrap covers exact 12.628×9.25in, spine recomputed
  from page count.
- Footnotes at page foot work natively across 206 notes.
- Gentium Plus embedding, full ĉĝĥĵŝŭ + á í ʿ ḥ ṭ; 🟙 ornament
  in contents; justified text with first-line indent clean.
- Two-pass generator pattern (measure → place frames) is
  reliable: 290/290 margin numbers, contents numbers exact,
  parity blanks automatic. The model holds; the gaps above
  are features, not foundations.
- DOCX/ODT from same source usable for real editorial work
  (Bernhard/German editor) — the doors-out promise working.

## Showcase

Book files: `iqan-eo-interior.pdf`, `iqan-eo-complete{,-green}.pdf`,
covers, `iqan-eo.docx/.odt`, notes — in your_files; Bernhard
zip packaging in flight at time of writing (impressum corner +
Gentium italic footer final touches). Generator rebuild is one
command when the new InQuire lands:
`python3 build.py && python3 cover.py && python3 cover_green.py`.
