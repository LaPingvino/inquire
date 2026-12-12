# Slots on a gallery template (InQuire main, pre-0.5.0, 2026-12-10)

Binary: `v0.4.2-0.20261210201339-15440e839ceb` (main, pre-0.5.0 tag).
Repro files: `../roundtrip-050/nudge-slots/` (`build_template.py`,
`gallery-word.docx`, `gallery-lo.docx`, `gallery-word.odt`,
`gallery-header.docx`, `probe2–5.docx` + build scripts, `slots-word.json`,
`slots-lo.json`, `render-own.pdf`).

**Template** (gallery-style, the way Word's built-ins look; python-docx +
raw OOXML): Title heading, "Click here to enter a subtitle" prompt, a
Lorem Ipsum paragraph, a real heading, two content controls (Author tag
with "Type the author name", Date tag with "Click here to enter a date"),
"[Your Name Here] prepared this section…" (bracket mid-sentence), "[Type
your address here]", "Click here to enter text", a 2×2 table with "[Enter
name]" / "Lorem ipsum" cells, and a normal closing paragraph. Second
template: the same file round-tripped through LibreOffice
(`gallery-lo.docx`); also an LO `.odt` conversion and a header/footer
variant. Every probe result was verified against the source
(`slots/filler.go`, `slots/slots.go` `cut()`, `slots/measure.go` in the
module cache) as well as by the probes.

Commands: `inquire slots gallery-word.docx`, `inquire slots
gallery-word.docx --json` (same for the LO variants).

## What works

- **Content controls**: found with tag, role (`date` for the Date tag),
  `partial: true` with `Before: "Author:"` / `"Date:"`; `fields` lists
  `{{author}}` and `{{date}}` (control, word/document.xml).
- **Table cells**: found with cell ids (`p11/r2c1`), capacities tracking
  the *actual* cell width — 2 words/line in the narrow 75pt python-docx
  cells (verified: box w 75.2, capacity w_pt 67.2), 6 words/line after LO
  widened the table in the ODT.
- **No false positives**: headings, normal paragraphs, table header cells
  correctly not slots.
- **Word vs LibreOffice**: byte-identical slots output (text and JSON) for
  the Word-authored and LO-round-tripped `.docx`.
- **Header/footer slots ARE found** (slots reads the package directly,
  unlike the .dj model): `header1/p1` prompt, `footer1/p1` lorem.
- **Boxes are sane**: checked against InQuire's own render (`inquire
  render` → `pdftotext -bbox`) — every box sits a consistent ~2pt above
  the glyph tops (line box vs glyph top). Cell boxes match the rendered
  table (x=90/165.2, 4pt cell padding, h=24). Capacities believable: 14
  words/line at 432pt/11pt body, 2/line in 67pt cells.
- **Lorem detection** is vocabulary-based (80% in-vocabulary, ⅓ strong
  words): 2-word "Lorem ipsum" in a cell counts; real Latin wouldn't.

## Finding 1 (headline): runs merge across filler kinds, and the slot takes only the first kind's label

`cut()` in `slots/slots.go` joins consecutive filler candidates with the
same *role* (body) regardless of filler kind; the merged slot keeps the
first block's `Filler`. Gallery: subtitle prompt + Lorem Ipsum body → one
slot labelled `prompt` (p2 p3). Probe3 (dive): five consecutive paragraphs
— lorem, prompt, lorem, lorem, prompt — became a **single "lorem" slot**;
another run of four (prompt, prompt, lorem, prompt) became one "prompt"
slot. The distinct spots collapse: filling that slot replaces all of them
with one text, and the absorbed kinds are invisible in the label. Partial
slots (controls with surrounding text) correctly don't merge. This is by
design per the package doc ("one a run of filler in one container"), but
for a gallery template it means separate spots become one fillable unit —
and a merge would silently overwrite the lorem body with the subtitle's
text. At minimum the merged slot should carry the mixed kinds.

## Finding 2: bracket placeholders only count if they start with a fixed verb list

`slots/filler.go` bracketed pattern:
`^\[(type|enter|insert|add|your|typ|klik|tapez|escriba|digite|geben)[^\]]*\]$`.
**Missed** (all confirmed by probe): "[Document Title]", "[Company Name]",
"[Date]", "[Name]", "[First Name] [Last Name]", "[Click here]" (click
isn't in the list), and "[Click here to enter text]" — brackets defeat the
click pattern, though the same words unbracketed *are* a prompt. Also
missed: a bracket with trailing real text ("[Your Name Here] prepared this
section…", the `$` anchor), a bracket mid-sentence, "Click here" alone
(needs "to enter/add/…"), "Please click here…" (anchored `^click`), "Enter
your name" (pattern needs a trailing "here"), "Type here" (the verb
pattern needs a word between verb and "here"). **Found**: "[Type the
document title]", "[Enter your name here]", "[Insert address]", "[Your
Name Here]" (starts with "your"). This matters because Word's own gallery
cover pages use exactly "[Document Title]" / "[Company Name]" / "[Date]" —
the noun-first shapes are the ones missed.

## Finding 3: header/footer slots have no page boxes

`header1/p1` and `footer1/p1` are found with role and a real capacity
(`elastic: false`, 14 words in 1 line, `w_pt: 432`) but the JSON has **no
`boxes` key at all** — the feature promises each slot with page boxes.
(`measure()` only appends boxes from the render's flow boxes, which don't
include header/footer paragraphs.) Minor: the text rendering says "~14
words in 1 lines".

## Observations (not bugs)

- **Capacity semantics**: for elastic slots, `words`/`lines` describe the
  filler as it stands (e.g. 42 words = the merged prompt+lorem text;
  lines = ceil(words/perLine)); the "how much fits" number is
  `words_per_line`. Documented in `slots.go`'s Capacity comment, but the
  field names read like a maximum — a possible confusion for merge/XLIFF
  consumers.
- **ODT path loses control slots**: after LibreOffice converts the .docx
  to .odt, the content controls become plain text ("Type the author name"
  matches no prompt regex), so the author/date slots vanish. That's LO's
  rewriting, not InQuire's reader — but slots on LO-authored templates
  won't see Word-style controls.
- **Boxes are InQuire-layout coordinates**: ~15pt offset from
  LibreOffice's rendering of the same file on page 1 (InQuire starts the
  title at y≈65 vs LO's 72). Self-consistent with InQuire's own render, so
  fine for anything using the same layout — but a consumer comparing
  against Word/LO coordinates would see the drift.

## Bottom line

Slots finds the right spots and measures them believably, with no false
positives on a gallery template — but two things to fix before it can be
trusted to drive a merge: runs shouldn't swallow distinct spots of
different kinds under one label (finding 1), and the bracket detector
misses the noun-first placeholders Word's own templates use (finding 2).
Header/footer slots reporting no boxes (finding 3) is the smaller gap.
