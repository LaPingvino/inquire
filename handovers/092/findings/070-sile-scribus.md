# Scribus (.sla) and SILE (.sil) probe (InQuire 0.7.0, 2026-12-11)

Probe of the 0.7.0 DTP batch against `inquire v0.7.0`: Scribus
`.sla`/`.sla.gz` read/write, SILE `.sil` read/write, using the stable
FractieNieuws bundle as the newsletter test case.

Neither `sile` nor `scribus` is installed on this VM, so the claims
"typesets in sile" and "opens in Scribus, PDF matching InQuire's own"
could not be verified here. What was verified: file structure,
round-trip fidelity, and InQuire reading its own output back.

Repro files: `../sile-scribus-070/` — `newsletter.sla(.gz)`,
`newsletter.sil`, the read-backs beside them, `two-chains.sla`
(hand-edited), `features.dj`, `unknown.sil`, `book.sil`,
`eo-cjk*.dj`.

Headline: **the claims hold.** The newsletter writes to `.sla` with
master page, named page frames and the story as a linked frame
chain, and reads back with structure and ids intact; `.sla` →
InQuire → `.sla` is byte-identical, including injected CMYK colour,
extra layer, line and curve. A second chain becomes separate page
frames, as stated. The newsletter writes to `.sil` with master
templates, column frame chains and explicit page frames, and reads
back to a 2-page document; footnote, field, nested list, enumerate
and table round-trip. Unknown SILE commands are kept raw with a
warning; book class comes back plain with headings mapped. One
nuance: the Esperanto/CJK guard triggers on an Esperanto span beside
CJK *text*, not on document language plus a CJK font alone.

## 1. Newsletter → .sla / .sla.gz, read back — HOLDS

- Command: `inquire convert stable/ newsletter.sla` (and
  `.sla.gz`), `inquire convert newsletter.sla newsletter-back.inqs`,
  `inquire outline newsletter-back.inqs`,
  `inquire render newsletter-back.inqs`.
- Expected: pages/master pages become masters and frames; the story
  becomes one flow.
- Got: Scribus 1.6.7 XML, one `MASTERPAGE` ("Normal"), 12
  `PAGEOBJECT`s: the 9 named frames (Masthead, CoatOfArms,
  Municipality, Logo, Title, Website, BlueBarText, Sidebar,
  Colophon) plus the story as a chain of 3 linked text frames
  (`NEXTITEM`/`BACKITEM`, `COLUMNS="3"`), all story text in the
  first frame, the rest empty continuation. Read back: outline shows
  the frame divs with ids kept, sidebar and photo divs, story
  paragraphs in order; renders 2 pages. `.sla.gz` reads back
  byte-identical to `.sla`.
- Nuance: the `.sla` declares 3 pages (chain frames for an estimated
  flow length) where InQuire's own PDF is 2. Scribus would show a
  third page until the text reflows; the extra frame is empty.
- Verdict: holds, with the page-count estimate worth knowing.

## 2. .sla → InQuire → .sla round trip — BYTE-IDENTICAL

- Command: `inquire convert newsletter.sla newsletter-rt.sla`;
  `cmp newsletter.sla newsletter-rt.sla`.
- Got: byte-identical (135,604 bytes). Same counts of PAGEOBJECT,
  COLOR, LAYERS, PAGE, MASTERPAGE, STYLE, CHARSTYLE; frame names
  unchanged.
- Verdict: holds exactly, not approximately.

## 3. Second chain, CMYK, layer, line, curve — AS CLAIMED

- Input: `two-chains.sla` — `newsletter.sla` hand-edited to add a
  CMYK colour (`SpotCMYK`), a second layer ("Foreground"), a second
  linked chain (Chain2A → Chain2B, with text), a line (PTYPE 5) and
  a bézier curve (PTYPE 7), both stroked in the CMYK colour.
- Command: `inquire convert two-chains.sla two-chains.inqs`,
  `inquire outline two-chains.inqs`,
  `inquire convert two-chains.sla two-chains-rt.sla`,
  `inquire convert two-chains.inqs two-chains-model.sla`.
- Got: two warnings on read — "the text was changed in Scribus since
  InQuire wrote it: read from the frames" and "2 lines kept for the
  export to .sla only" (the line and curve). The second chain reads
  as a separate page-frame div (`#Chain2A`, text intact), not a
  second flow — the stated limit. Round trip `.sla` → `.sla` is
  byte-identical; even through the model (`.inqs` → `.sla`) the
  CMYK colour, layer, line, curve path and second chain all survive.
- Verdict: holds, including the stated second-chain limit.

## 4. Newsletter → .sil, read back — HOLDS

- Command: `inquire convert stable/ newsletter.sil`,
  `inquire convert newsletter.sil newsletter-sil-back.inqs`,
  `inquire render newsletter-sil-back.inqs`.
- Got: `\begin[class=plain]{document}` with an embedded Lua support
  block; `\define-master-template` with a column frame chain
  (`content` → `column2` → `column3`, footnotes frame), a
  first-page variant starting below the masthead, and
  `\inquire:page-frame` entries with explicit x/y/w/h, backgrounds
  and wrap for masthead, logo, title, blue bar, sidebar, colophon.
  Read back: frame divs, sidebar, story in order; renders 2 pages,
  1470 words — same as the `.sla` read-back.
- Nuance: div ids are not restored on `.sil` read-back (outline
  shows `#/1`, `#/2`, … where `.sla` read-back kept `#Masthead`
  etc.), though frame names are in the source
  (`\inquire:page-frame[name=Masthead,…]`).
- Verdict: holds; id loss on read-back is the one asymmetry.

## 5. Footnote, list, table, field → .sil → back — HOLDS

- Input: `features.dj` — heading, footnote, `{{data.place}}` field,
  nested bullet list, numbered list, pipe table, meta + data.
- Got: `\footnote[inquire-label=note]{…}`,
  `\inquire:field[name=data.place]{Barreiro}`, `itemize`/`enumerate`
  with nesting, `\inquire:table` with header row. Read back to
  `.dj`: footnote, field, lists, table, meta and data all restored.
- Cosmetic: front matter closes as `place = "Barreiro"+++` — no
  newline before the closing `+++`. It still parses.
- Verdict: holds.

## 6. Unknown SILE commands kept as-is — HOLDS

- Input: `unknown.sil` with `\frobnicate[mode=fast]{world}` and
  `\weirdcmd`, plus a `\chapter` in plain class.
- Got: warning "2 commands InQuire has no model for kept as SILE
  source (raw sile content, written back to .sil only)"; `.dj` holds
  them as `` `\frobnicate[mode=fast]{world}`{=sile} ``; writing back
  to `.sil` restores them verbatim. `\chapter` maps to a heading.
- Verdict: holds, and the warning says exactly what happens.

## 7. Book class → plain — AS CLAIMED

- Input: `book.sil` (`class=book`, `\chapter`, `\section`, a
  book-only command).
- Got: chapter → `#`, section → `##`; written back as
  `class=plain` with `\style:Heading1`/`Heading2`; the book-only
  command is kept raw, so it would fail to typeset — the stated
  limit, confirmed.
- Verdict: as claimed.

## 8. Esperanto + CJK guard — HOLDS, trigger narrower than stated

- Inputs: `eo-cjk.dj` (document `lang = "eo"`, Normal font "Noto
  Sans CJK JP"), `eo-cjk2.dj` (same plus CJK text), `eo-cjk3.dj`
  (English document, `[…]{lang=eo}` span beside Japanese text).
- Got: the first two write `\language[main=eo]` with no warning and
  no skip. The third warns "Esperanto set without its hyphenation
  beside CJK text (SILE 0.15 fails to write the PDF with both)" and
  emits `\lua{inquire.skipLanguage.eo = true}`. Source confirms the
  trigger: CJK text present *and* a `lang=eo` span in the body.
- Verdict: the guard works, but document-level Esperanto with a CJK
  font does not trip it — if that combination also crashes SILE, it
  is unguarded. Worth a look.

## Not verified here

- Typesetting the `.sil` output in `sile` (not installed) — so
  "every readable corpus file typesets" and "newsletter closely
  matches InQuire's own PDF" rest on Joop/Claude's run.
- Opening the `.sla` output in Scribus and comparing its PDF export
  (not installed). The XML is Scribus 1.6.7-shaped and round-trips
  byte-identically through InQuire, which is necessary but not
  sufficient.
