# Slots + merge + merge `--by place` on InQuire 0.5.3 (2026-12-10)

Binary: `v0.5.3` (`go install github.com/LaPingvino/inquire@v0.5.3`).
Repro files: `../roundtrip-053/slots-merge/` (inputs reused from
`../roundtrip-052/{slots,merge,byplace}/`).
Re-run of the still-open 0.5.2 findings in `052-slots-merge.md`
against the real tag, plus a smoke check of the 0.5.2 fixes in these
areas.

## Slots

### Finding 1 (050/052): runs merge across filler kinds — FIXED

- **Command:** `inquire slots gallery-word.docx --json` (same input
  as 052).
- **Got:** p2 is now its own `prompt` slot (`"Click here to enter a
  subtitle"`, blocks `["p2"]`) and p3 its own `lorem` slot (blocks
  `["p3"]`); p9 (`[Type your address here]`, blocks `["p9"]`) and p10
  (`Click here to enter text`, blocks `["p10"]`) are separate too.
  In 052, p2 covered `["p2", "p3"]` and p9 covered `["p9", "p10"]`
  under one `prompt` label. A merge can no longer overwrite the lorem
  body with the subtitle's text.
- Word-authored vs LibreOffice-round-tripped `.docx` still give
  identical slot lists (8 slots each, same ids and fillers).

### Finding 2 (050/052): bracket placeholders miss noun-first shapes — FIXED, one residual

- **Command:** `inquire slots probe-brackets.docx --json` (same
  22-variant probe doc as 052).
- **Got:** 21 of 22 variants are now found, including every shape
  052 listed as missed: `[Document Title]`, `[Company Name]`,
  `[Date]`, `[Name]`, `[First Name] [Last Name]`, `[Click here]`,
  `[Click here to enter text]`, `[Write your answer here]`,
  `[Write your name]`, `[Choose a file]`, `[Select an item]`,
  unbracketed `Click here`, `Enter your name`, `Type here`, and
  `Please click here to continue`. The six shapes found in 052 are
  still found.
- **Residual:** `[Name] prepared this section` is still missed — a
  bracket placeholder followed by more text in the same paragraph.
  Same shape as merge Finding 2 below.

### Finding 3 (050/052): header/footer slots have no page boxes — FIXED

- **Command:** `inquire slots probe-header.docx --json` and the text
  form.
- **Got:** `header1/p1` and `footer1/p1` now carry a `boxes` key
  (page 1, x/y/w/h) in JSON. The text form now reads `~14 words in
  1 line` — the 052 wording (`1 lines`) is fixed as well.

## Merge text + mail merge

### Finding 2 (050/052): a bare `[Name]` placeholder is invisible — STILL PRESENT, narrowed

- **Input:** `merge/template.docx` contains `Dear [Name],`
  mid-sentence (confirmed in `word/document.xml`).
- **Got:** `slots template.docx` lists p4 (lorem), p5 (prompt), p7
  (prompt) — no slot or field for the `[Name]`; `inquire convert
  template.docx` renders it as literal text (`{*Dear *}\[Name\],`);
  the plain merge leaves `[Name]` untouched and says nothing about
  it. (`{{name}}` mustache fields are still detected and fill from
  `--data`.)
- **Narrowed by the slots fix:** a standalone `[Name]` paragraph is
  now a slot (brackets probe above), so only the mid-sentence shape
  remains — a bracket followed by more text in the same paragraph,
  exactly the residual in slots Finding 2.

### Finding 3 (050/052): over-capacity is never flagged — STILL PRESENT for elastic slots

- **Command:** `inquire merge text-long.md --like template2.docx`
  (118 words into the ~53-word flow slot p4), text and `--json`.
- **Got:** the report now notes the overshoot — JSON carries
  `"longer": true` on the p4 placement, and the text form says
  `(60 words; ~5 lines where the sample's took 3: longer than the
  sample's)`. But there is still no `capacity` key and no `over`
  flag for the flow slot (nor for cell slots, elastic by design).
  The 052 record says "no `over` flag, no `capacity` key" without
  mentioning `longer`, so I cannot confirm from the record whether
  the `longer` note is new in 0.5.3 — the substance is unchanged:
  elastic slots still never flag over-capacity as such.

### Finding 4 (050/052): an unknown slot id is not flagged — FIXED

- **Command:** `inquire merge text-bogus.md --like template2.docx`
  with `::: {slot=p99}` (p99 is not a slot).
- **Got:** the text still lands in p4 by role (the fallback
  behaviour is unchanged), but the report now says so, in both
  forms. JSON: `"warnings": ["{slot=p99}: the sample has no slot
  p99: body \"This text targets a slot id that does not exist.\"
  went by its role, to p4 instead (inquire slots lists the
  slots)"]`. Text form: `warning: {slot=p99}: the sample has no
  slot p99: … went by its role, to p4 instead`.

### New in 052: a merge into a VML frame slot reports placement but exports nothing — FIXED

- **Command:** `inquire merge text-frame-big.md --like
  template5.docx -o out-frame-big.docx`, targeting
  `slot=frame1-p1` with 58 words.
- **Got:** `out-frame-big.docx` now **differs** from
  `template5.docx` (`changed_parts: ["word/document.xml"]`). The new
  text ("The notice board by the entrance…") is in the box and the
  lorem is gone. The report's `"over": true` / `capacity: 42` now
  describes a real edit. (Joop's 0.5.2 notes documented "VML frame
  edits not exported yet" — the export now happens.)

### Smoke checks (0.5.2 fixes, no regression)

- **Address control survives a merge:** `merge text-long.md --like
  template2.docx` leaves 6 `w:sdt` occurrences in the output and
  honestly reports `filler left: p6 (address, control: "Type the
  address here.")`, as in 052.
- **Frame over-capacity flagged:** the frame merge above reports
  `"capacity": 42, "over": true`.
- **Headers/footers in `--by place`:** `merge ref-hf.pdf --like
  template-hf.docx --by place` fills `header1/p1` with "Annual
  Report 2026" (`changed: word/document.xml, word/header1.xml`),
  as in 052.

## Merge `--by place`

Test set reused from 052 (`template.docx`, InQuire `ref-inquire.pdf`;
the LibreOffice reference is `filled-lo.pdf` — same file the 052 run
used; there is no `ref-lo.pdf` in the repro dir).

### Finding 1 (050/052, headline): `[Write …]` is invisible and its answer is silently discarded — FIXED

- `slots template.docx` now lists p7 as a `prompt` slot with text
  `[Write your answer here]` — the bracket fix reaches `--by
  place`.
- **InQuire-PDF merge:** p7 gets answer B whole, "My favourite
  season is autumn because the light turns golden and the air smells
  of rain." (16 words). In 052 it kept only `rain.` and the rest was
  listed as "the sample's own text".
- **LO-PDF merge:** p7 likewise gets B whole (16 words). In 052 B
  vanished entirely.
- Both merges exit 0, no warnings, `check` ok. Placement of every
  other slot is unchanged and still character-for-character right.

### Finding 2 (050/052): a source paragraph spanning a page break comes back as two paragraphs — PARTLY FIXED

Diffing the 053 `.dj` outputs against the 052 ones (same merges,
same inputs):

- **InQuire merge, D1+D2 split at "Even so, someone always
  tries…" — FIXED.** 052 had D2 split into two paragraphs at that
  point; 053 has it as one paragraph, joined text complete.
- **LO merge, C2 split at "fresh bread from the bakery…" — FIXED.**
  052 had C2 split into two paragraphs at that point; 053 has it as
  one paragraph.
- **LO merge, D3+D1 split at "Mondays, when the staff…" — STILL
  PRESENT.** The 053 output is byte-identical to 052 at that point:
  a paragraph beginning `Mondays, when the staff catalogue new
  arrivals. …` (line 846 in both `.dj` files) — the tail of D1,
  split from its head by the reference PDF's pagination.

## Bottom line

0.5.3 is the slots/merge release: all three slots findings are fixed
(run splitting, the bracket verb list, header/footer boxes), the
unknown-slot-id warning and the VML-frame export are fixed, and the
`--by place` headline — the `[Write …]` answer being discarded — is
fixed on both reference PDFs. What remains is the same narrow shape
in two places: a bracket placeholder followed by more text in the
same paragraph is still invisible (`Dear [Name],`, `[Name] prepared
this section`), elastic flow/cell slots still never flag
over-capacity as such (the report only notes `longer`), and one of
the three page-break paragraph splits survives in the LO `--by
place` merge.
