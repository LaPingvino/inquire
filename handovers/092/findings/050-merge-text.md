# Merge text and mail merge (InQuire main, pre-0.5.0, 2026-12-10)

Binary: `v0.4.2-0.20261210201339-15440e839ceb` (main, pre-0.5.0 tag).
Repro files: `../roundtrip-050/nudge-merge/` (`build_template*.py`,
`template*.docx`, `text*.md`, `rows.csv`, `map2.toml`, `out*.docx`,
`out*.dj`, `cmp*/` part comparisons). Templates built with python-docx +
raw OOXML; LibreOffice used for sanity checks. Source cloned read-only
to pin down mechanisms.

**Templates:** template.docx — heading + fixed intro, `Dear [Name],`, a
Lorem Ipsum paragraph, `Click here to enter the event description.`, a
content control (tag `Address`, text `Type the address here.`, **no**
`showingPlcHdr`), `Type your message here.`, a fixed table, the
nine-pointed-star picture, fixed closing, a footnote. template2.docx —
same, but `Dear {{name}},` (mustache field), the control **with**
`w:showingPlcHdr`, plus a whole-paragraph `[Your Name]` prompt.
template3.docx — a table cell holding Lorem Ipsum (cell slot). template4 —
the Address control separated from the lorem by a real paragraph.
template5 — a floating DrawingML text box with lorem (frame slot).

## Verified working — no finding

1. **The byte-identical promise holds.** In every correctly-paired
   comparison, only the parts the merge report names as changed differ.
   `merge text.md --like template.docx`: only `word/document.xml`
   differs; table, picture, footnote, heading, `[Name]` line, sdt all
   byte-identical. Same for template2 + `text-long.md`, template4 +
   `text.md` / `text-addr.md`, and the combined mail merge. The formatting
   merge (`text-fmt.md`, bold/italic + a link) differs in exactly the 3
   parts the report named: `word/document.xml`,
   `word/_rels/document.xml.rels`, `word/styles.xml` (hyperlink rel +
   Hyperlink style — expected).
2. **Mail merge works both ways.** `merge text.md --like template2.docx
   --data rows.csv -o "out-{{name}}.docx"` (3 rows: Joop, Maria, Teófilo)
   writes three files, each with the right name in the right place (`Dear
   Joop,` / `Dear Maria,` / `Dear Teófilo,` — bold `Dear ` run preserved,
   name in a new run after it), zero cross-contamination. `-o
   out-combined.docx` writes one file with all three copies separated by
   page breaks (2 `w:br w:type="page"` + 2 `sectPr`).
3. **Markdown formatting survives** into the docx: `*New members*` →
   italic, `[the programme](https://example.org/programme)` → a real
   hyperlink.
4. **A control slot can be filled by targeting it.** `::: {slot=p4}`
   with an address into template4 → the sdt keeps its tag/id, the new
   text lands inside `sdtContent`, and `showingPlcHdr` is correctly
   removed once filled.
5. **Reporting is honest.** Unfilled slots are listed as `filler left:
   p7 …`; a field with no data reports `field data.name …: no value:
   kept`; `--slots map2.toml` literal text lands in the slot and the
   leftover content is appended after the last slot block, reported as
   `with content that had no slot of its own`.

## Finding 1 (headline): a content control adjacent to filler is silently deleted by a merge

- **Commands:** `inquire slots template2.docx`; `inquire merge
  text-long.md --like template2.docx -o out-long.docx`.
- **Input:** template2's Address control (`showingPlcHdr`, tag `Address`,
  text `Type the address here.`) sits in the paragraph `Postal address:
  …`, directly between the Lorem Ipsum paragraph and the `Type your
  message here.` prompt.
- **Expected:** the control is a distinct fillable element; a merge of
  body text should leave it alone (or report it).
- **Got:** `slots` merges the whole run — lorem + click-here + control
  paragraph + prompt + `[Your Name]` — into ONE slot `p4` (blocks p4–p8).
  The merge replaces that slot, and the entire `Postal address:`
  paragraph **and the sdt vanish from out-long.docx** (0 occurrences of
  `sdt` in `word/document.xml`). The report says only `changed:
  word/document.xml`. No warning anywhere.
- **Pinned down:** (a) In `slots/docx.go` `paragraph()`, an inline control
  only gets its tag role (`address`) if `partOf(text)` succeeds — i.e.
  the control's text is found inside the model's paragraph text. But the
  reader drops the sdt's text from the model (the known 0.4.1 nested-
  `w:p`-in-inline-sdt gap), so the paragraph text is just `Postal
  address:`, `partOf` fails, the role stays `body`, and `cut()` merges
  the control candidate into the neighbouring body slot. (b) Control
  probe, template4: the same control separated from the lorem by a real
  paragraph becomes its own slot `p4 (body, control, tag="Address")`,
  survives a merge unfilled, and is honestly reported as `filler left`.
  (c) Asymmetry: the identical control **without** `showingPlcHdr`
  (template1) is treated as context, never becomes a slot candidate, and
  survives every merge. So the exact condition is: control showing its
  placeholder **and** adjacent to same-role filler.
- **Why it matters:** this is the 0.4.1 reader gap turning into a
  merge-time deletion — a template author who puts an address control
  right after the intro paragraph loses it the first time anyone merges
  text in, silently.

## Finding 2: a bare `[Name]` placeholder is invisible

- **Input:** `Dear [Name],` in template.docx.
- **Expected (per the brief: slots "finds … placeholders"):** a slot or a
  field.
- **Got:** neither. `slots` lists no placeholder; `merge` leaves `[Name]`
  untouched and says nothing about it.
- **Mechanism (verified in source):** the recognised placeholder forms
  are (a) whole-paragraph bracketed prompts starting with a verb or
  `your` (`slots/filler.go`:
  `^\[(type|enter|insert|add|your|…)[^\]]*\]$`, case-insensitive — so
  `[Your Name]` as a whole paragraph *would* match, `[Name]` does not),
  (b) `{{name}}` mustache fields anywhere in text (these *are* detected
  — `field {{data.name}}` — and fill correctly from `--data`), (c)
  content controls with `showingPlcHdr`, (d) ODF/PPTX placeholders. A
  hand-written `[Name]` mid-sentence falls through all of them. A person
  writing a template by hand would naturally write exactly that.

## Finding 3: over-capacity is never flagged — and docx slots are all elastic

- **Commands:** `merge text-long.md --like template2.docx` (98 words
  into the 53-word flow slot), `merge text-cell.md --like template3.docx`
  (34 words into the 8-word cell slot), `merge text-frame.md --like
  template5.docx` (28 words into the 8-word frame slot).
- **Expected:** at least a note that the text is ~2–4× the slot's measured
  capacity.
- **Got:** nothing — no `over` flag, no `capacity` key in the `--json`
  report, in text or JSON. The text just goes in.
- **Mechanism (verified in source):** `slots/merge.go` only sets `Over`
  when `!sl.Capacity.Elastic && sl.Capacity.Words > 0`, and flow/cell
  slots are always elastic ("grows"). Frame slots are the only fixed
  kind, and the one built here — a docx DrawingML text box — reports
  nonsense capacity in `slots --json`: `w_pt: -14.4`, `lines: 0`,
  `words_per_line` absent, still `elastic: true`. The renderer's box for
  the frame is negative-width, so the fixed-capacity path never engages
  and `Over` can never fire for it either. (Caveat: the hand-built text
  box renders vertically letter-by-letter in LibreOffice too, so the
  *rendering* is the construction's fault, not InQuire's — but the
  negative capacity number in `slots --json` is InQuire's measurer, not
  the box.)

## Finding 4: an unknown slot id is not flagged

- **Command:** `inquire merge text-targeted.md --like template2.docx -o
  out-targeted.docx`, where the content has `::: {slot=p7}` but `p7` is
  not a slot id (it was merged into `p4`).
- **Expected:** an error, or at least "no such slot p7".
- **Got:** the text is appended after the last slot block (`after p8 …
  (7 words; with content that had no slot of its own)`). The report is
  honest about *where* it went, but never says the requested slot id was
  bogus. A mistyped slot id silently lands text in an unexpected place.

## Worth knowing, not a bug: adjacent filler merges into one slot — on both sides

Two adjacent body paragraphs in the content form one unit (source:
`slots/assign.go` `joins`), so they all pour into the first body slot and
later slots are left as `filler left` — even with `--by order`. Same on
the template side (`slots/slots.go` `cut`): lorem + click-here + control +
prompt + `[Your Name]` became one slot. Distinct slots need a non-filler
paragraph between them, different roles, or explicit `{slot=id}`
targeting. This is documented behaviour (`docs/TEMPLATES.md`), but it is
the single most surprising thing about merge for a first-time user, and it
is what makes Finding 1 possible.
