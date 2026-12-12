# Still-open 0.5.3 items re-checked on InQuire 0.6.0 (2026-12-11)

Binary: `inquire v0.6.0`. Repro files:
`../roundtrip-060/open-items/` (inputs reused from
`../roundtrip-052/{slots,merge,byplace}/` and
`../roundtrip-053/lists-frames/`, plus a cut-down
`probe-midsentence.docx`).

Re-check of the four items left open in `053-slots-merge.md` and
`053-lists-frames.md`. Headline: none of the four is changed by
0.6.0 — one of them turns out to have already worked in 0.5.3 via
a mechanism the 053 write-up missed, and the other three are
still present exactly as recorded.

## 1. Bare `[Name]` mid-sentence — WORKS, as a bracket field (already in 0.5.3)

- **Commands:** `inquire slots probe-brackets.docx --json`,
  `inquire slots merge-template.docx --json`, cut-down
  `probe-midsentence.docx` (four paragraphs: `[Name] prepared
  this section`, `Dear [Name],`, standalone `[Name]`,
  `Prepared by [Name] today.`), then
  `inquire merge hello.md --like probe-midsentence.docx
  --data name.csv` (`name.csv` = `name` / `Joop`).
- **Expected:** the mid-sentence shape is found and fillable
  (053 recorded it as invisible; only the standalone paragraph
  was a slot).
- **Got:** it is still not a *slot* — `slots` lists only the
  standalone `[Name]` (p3) — but every `[Name]` occurrence,
  mid-sentence ones included, is detected as a bracket *field*:
  `"fields": [{"name": "data.name", "kind": "bracket",
  "text": "[Name]"}]`. Merging with `--data name.csv` fills all
  of them: `Joop prepared this section`, `Dear Joop,`,
  `Prepared by Joop today.` (the standalone slot takes the
  merge body, as before). The same holds in the original
  template: `Dear [Name],` becomes `Dear Joop,`, report
  `"filled": true`.
- **Caveat on novelty:** this is not a 0.6.0 fix. The 0.5.3
  run's own JSON (`slots-template-053.json`,
  `slots-brackets-053.json`) already carries the same
  `data.name` bracket field — the 053 doc's "no slot or field"
  was wrong, and its "plain merge leaves `[Name]` untouched"
  is only true without `--data`. So the shape was fillable
  all along, via fields rather than slots; 0.6.0 behaves
  identically.

## 2. Elastic flow/cell slots never flag over-capacity — STILL PRESENT

- **Commands:** `inquire merge text-long.md --like
  template2.docx --json` (60 words into the flow slot p4,
  sample 36 words / 3 lines) and a targeted 200-word merge
  into the cell slot `p4/r2c2` of `template3.docx` (sample
  36 words / 4 lines), text and `--json` forms.
- **Expected:** an over-capacity flag (`capacity` / `over`)
  for elastic slots, as frame slots already get.
- **Got:** unchanged from 0.5.3. Both placements carry
  `"longer": true` with `sample_words` / `sample_lines` /
  `lines`, and the text form says `(60 words; ~5 lines where
  the sample's took 3: longer than the sample's)` (cell:
  `200 words; ~19 lines where the sample's took 4`). There is
  still no `capacity` key and no `over` flag on the placement
  for either the flow slot or the cell slot. (The `slots`
  listing does report an elastic capacity — cell `words: 36,
  lines: 4, elastic: true` — it just never reaches the merge
  report as an over-capacity verdict.)

## 3. LO `--by place` page-break paragraph split — STILL PRESENT, byte-identical

- **Command:** `inquire merge filled-lo.pdf --like
  byplace-template.docx --by place -o out-lo.docx`, then
  `inquire convert out-lo.docx out-lo-060.dj`.
- **Expected:** the last of the three page-break splits
  (D3+D1, at "Mondays, when the staff…") joined into one
  paragraph, as the other two were in 0.5.3.
- **Got:** still split. The output `.dj` is **byte-identical**
  to the 0.5.3 output (`cmp` clean): the paragraph still ends
  `…every morning except` and a new paragraph begins
  `Mondays, when the staff catalogue new arrivals. …`.
  Merge exits 0, `check` says ok. (Earlier occurrences of the
  same repeated text in the document are joined correctly;
  only this last, pagination-split occurrence remains.)

## 4. VML frame size dropped on read — STILL PRESENT (also in `.inqs`)

- **Commands:** `inquire convert unmodelled.docx
  unmod-060.dj`, `inquire convert unmodelled.docx
  unmod-060.inqs`, write-back `inquire convert unmod-060.dj
  unmod-060-rt.docx`. Source VML shape:
  `style="…width:180pt;height:60pt…"`.
- **Expected:** the VML size read into the model, as
  DrawingML sizes are since 0.5.3.
- **Got:** still dropped. The `.dj` front matter has
  `[[layout.frames]] name = "frame1" anchor = "char"
  w = "0cm" grow = true`, and the new exact model carries
  the same loss — `.inqs` has `(map :anchor "char" :grow
  true :name "frame1" :w "0cm")`. So the s-expression model
  faithfully keeps the tree as read; the size is lost in the
  VML reader before the model ever sees it. Write-back is
  unchanged: DrawingML with the invented 6in width
  (`wp:extent cx="5486400"`), not the original 180pt.

## Bottom line

0.6.0's headline work (`.inqs` exact model, named lists and
counters, 1-based paths, the marker rule) does not incidentally
close any of these four. One was already working in 0.5.3 —
mid-sentence `[Name]` fills as a bracket field via `--data`,
and the 053 doc understated it. The other three stand exactly
as recorded: elastic slots note `longer` but never flag
over-capacity, the last LO page-break split survives
byte-identically, and the VML frame size is still dropped on
read (now visibly so in `.inqs` too).

| 0.5.3 open item | 0.6.0 |
|---|---|
| Bare `[Name]` mid-sentence invisible | Works as a bracket field (`data.name`, fills via `--data`); not a slot; already present in 0.5.3's JSON |
| Elastic flow/cell slots never flag over-capacity | Still present — `longer: true` only, no `capacity`/`over` on the placement |
| LO `--by place` D3+D1 page-break split | Still present — output `.dj` byte-identical to 0.5.3 |
| VML frame size dropped on read | Still present — `w = "0cm"` in both `.dj` and `.inqs`; write-back invents 6in |
