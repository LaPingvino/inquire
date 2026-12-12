# Slots + merge + merge `--by place` on InQuire 0.5.2 (2026-12-10)

Binary: `v0.5.2` (`go install github.com/LaPingvino/inquire@v0.5.2`).
Repro files: `../roundtrip-052/` (`slots/`, `merge/`, `byplace/`).
Re-run of the 0.5.0 probes in `050-slots.md`, `050-merge-text.md`,
`050-merge-by-place.md` against the real tag. Templates rebuilt from the
050 build scripts (plus cut-down rebuilds of template2/3/4/5 and the
bracket probe, whose build scripts did not survive); same inputs, same
word counts where it matters.

## Slots

### Finding 1 (050): runs merge across filler kinds — STILL PRESENT

`inquire slots gallery-word.docx --json`: p2 is still one slot labelled
`prompt` covering p2+p3 (subtitle prompt + Lorem Ipsum body); p9 is
still one `prompt` slot covering the `[Type your address here]` bracket
and the `Click here to enter text` paragraph. No mixed-kinds field in
the JSON. A merge would still overwrite the lorem body with the
subtitle's text.

### Finding 2 (050): bracket placeholders miss noun-first shapes — STILL PRESENT

Probe doc with 22 variants, each separated by a heading: still found
are `[Type the document title]`, `[Enter your name here]`,
`[Insert address]`, `[Your Name Here]`, `[Your Name]`, and unbracketed
`Write your answer here`. Still missed: `[Document Title]`,
`[Company Name]`, `[Date]`, `[Name]`, `[First Name] [Last Name]`,
`[Click here]`, `[Click here to enter text]`, `[Write your answer here]`,
`[Write your name]`, `[Choose a file]`, `[Select an item]`, `Click here`,
`Enter your name`, `Type here`, `Please click here to continue`,
`[Name] prepared this section`. Same verb list as 050.

### Finding 3 (050): header/footer slots have no page boxes — STILL PRESENT

`inquire slots probe-header.docx --json`: `header1/p1` and `footer1/p1`
are found with role, capacity and part, but still no `boxes` key.
The text form still says "~14 words in 1 lines".

### Still good

Word-authored vs LibreOffice-round-tripped `.docx` give byte-identical
slots output (6 slots each). Content controls, table cells, no false
positives — all as in 050.

## Merge text + mail merge

### Finding 1 (050, headline): a content control adjacent to filler is silently deleted — FIXED

- **Commands:** `inquire slots template2.docx`; `inquire merge
  text-long.md --like template2.docx -o out-long.docx` (118 words).
- **Got:** `slots` now lists the Address control as its own slot, `p6
  (address, control, tag="Address")` — the nested-`w:p` reader fix
  works, so `partOf` succeeds and the control is no longer folded into
  the body slot. The merge leaves the whole `Postal address:` paragraph
  and the sdt intact (6 `w:sdt` occurrences in `out-long.docx`) and
  honestly reports `filler left: p6 (address, control: "Type the
  address here.")`.

### Finding 2 (050): a bare `[Name]` placeholder is invisible — STILL PRESENT

`slots template.docx` lists no slot or field for `Dear [Name],`; the
merge leaves `[Name]` untouched and says nothing about it. (`{{name}}`
mustache fields are detected and fill from `--data`.)

### Finding 3 (050): over-capacity is never flagged — PARTLY FIXED

- **Fixed-capacity slots now flag.** The frame slot in template5
  reports sane capacity in `slots --json` (`elastic: false`, 42 words,
  7 lines, `w_pt: 200`, `h_pt: 100`, with a box) instead of the 050
  nonsense (`w_pt: -14.4`, `lines: 0`, `elastic: true`). A targeted
  58-word merge into it reports `"capacity": 42, "over": true` in JSON
  and `(58 words; holds ~42: too long)` in text. The `Over` path works
  now that the measurer is sane.
- **Flow and cell slots still never flag.** 118 words into the
  ~53-word flow slot p4: no `over` flag, no `capacity` key in the JSON
  report. Cell slots are elastic by design (rows grow), so they never
  flag either. Untargeted body text into a template with only a cell
  slot now reports `nowhere to go` and changes nothing (in 050 the
  text "just went in" — that input is not recoverable, so this may be a
  behaviour change or a difference in my rebuilt input; the targeted
  cell merge works: 49 words land, lorem replaced).

### Finding 4 (050): an unknown slot id is not flagged — STILL PRESENT

- **Command:** `inquire merge text-bogus.md --like template2.docx`
  with `::: {slot=p99}` (p99 is not a slot).
- **Expected:** an error, or at least "no such slot p99".
- **Got:** the text lands in p4, reported as a normal placement
  (`p4 body ← body "This text targets a slot id…"`) in text and JSON.
  Nothing anywhere says p99 was bogus. (Same shape caught again by
  accident: targeting `slot=p4` on template4, where the control is p5,
  silently placed the address into p6.)

### New finding: a merge into a VML frame slot reports placement but exports nothing

- **Command:** `inquire merge text-frame-big.md --like template5.docx
  -o out-frame-big.docx`, targeting `slot=frame1-p1` with 58 words.
- **Expected:** the text lands in the text box, or the report says the
  edit was not exported.
- **Got:** the report says `frame1-p1 ← body … (58 words; holds ~42:
  too long)` and `"over": true` — but `out-frame-big.docx` is
  **byte-identical to template5.docx**: the lorem is still in the box,
  the new text is nowhere, `changed_parts` is null, and `inquire
  check` says `ok`. Joop's 0.5.2 notes do document "VML frame edits
  not exported yet", so the limitation is known — but the merge report
  over-claims: it says the text was placed into a file it did not
  change.

### Still good (re-verified)

- **Byte-identical promise holds:** plain merge into template.docx
  differs only in `word/document.xml`.
- **Mail merge both ways:** `--data rows.csv` writes three files with
  the right names (`Dear Joop,` / `Dear Maria,` / `Dear Teófilo,`,
  no cross-contamination) and a combined file with 2 page breaks.
- **Targeted control fill works:** `::: {slot=p5}` into template4
  puts the address inside the sdt, keeps the tag, and removes
  `showingPlcHdr` once filled.

## Merge `--by place`

Test set rebuilt from `build_byplace.py`; reference PDFs re-rendered
(InQuire, 2 pp) and re-exported (LibreOffice, 3 pp, Exercise 3 on p2).

### Finding 1 (050, headline): `[Write …]` is invisible and its answer is silently discarded — STILL PRESENT

- `slots template.docx` still finds only 4 slots; `[Write your answer
  here]` is in none of them.
- InQuire-PDF merge: p8 gets `rain.` + 2×C (97 words) — answer B ("My
  favourite season…", 16 words) lost all but its last word, the rest
  listed as "the sample's own text".
- LO-PDF merge: B vanishes entirely from p8 (506 words of C material
  instead).
- The placeholder text itself survives in the output. Merge exits 0,
  `check` says `ok` on both outputs.

### Finding 2 (050): a source paragraph spanning a page break comes back as two paragraphs — STILL PRESENT

Same three splits as 050, at the same points: InQuire merge, D1+D2
splits at "Even so, someone always tries…"; LO merge, C2 splits at
"fresh bread from the bakery…"; LO merge, D3+D1 splits at "Mondays,
when the staff…". Joined text is complete and correct in all three;
only the segmentation follows the reference PDF's pagination.

### Non-finding (050): the different page break did NOT confuse placement — still holds

Every other slot's text lands in the right slot, verified
character-for-character in both merges (A, C, D1, D2, D3, E, F all
whole and in place).

### New (050 claim verified): headers/footers now work in `--by place`

Cut-down probe (`template-hf.docx` with a header prompt + one body
slot; `ref-hf.pdf` from LibreOffice with header "Annual Report 2026"
and real body text): the merge fills `header1/p1` with "Annual Report
2026" (`changed: word/document.xml, word/header1.xml`) and the body
slot with the body text. The 0.5.2 header/footer claim holds for
`--by place`.

## Bottom line

The merge side is where 0.5.2 delivers: the headline control-deletion
is fixed by the reader fix, fixed-capacity slots now report `over`,
and headers/footers flow through `--by place`. The slots side is
unchanged from 050 — all three findings (run merging, bracket verb
list, header/footer boxes) are still present — and `--by place` still
loses any answer sitting on a `[Write …]` placeholder and still splits
paragraphs at the reference's page breaks. Two report-honesty gaps
remain: an unknown slot id silently lands elsewhere, and a VML-frame
merge reports placement into a byte-identical file.
