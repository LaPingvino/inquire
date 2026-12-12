# InQuire 0.9.0 — Area D: style patching of foreign files

## Headline: known gap is silent — any non-line style edit rewrites the whole style, no warning anywhere

Changing `color` (alone, or with line-height/leading), `size`, `space-after`, or `align` on the foreign
`ParentProbe` style rewrote it from the model and silently dropped everything unmodelled:
`w:link` (linked char style orphaned), `w:keepLines`, `w:widowControl`, `w:contextualSpacing`,
theme fonts (`w:rFonts w:asciiTheme="majorHAnsi" …`), `w:szCs`, `w:lang`, `w:uiPriority`, `w:rsid`,
`w:customStyle`, `w:beforeAutospacing`. Only modelled bits survive (`w:keepNext` does).
No warning: `convert` prints nothing, exit 0; `--json` → `{"ok":true,…}`; `check` → `ok`; `--dryrun` → just "would write".
Same in ODT (below). This is the stated known gap, but it is completely unreported at the point of loss.

Two smaller silent traps:

- **`leading` added next to an existing `line-height` is dead.** `line-height = "125%"` + `leading = 1.17`:
  `check` ok, `styles` shows `leading=1.17`, but DOCX export keeps `w:line="300" w:lineRule="auto"`,
  ODT keeps `fo:line-height="125%"`, and InQuire's own render pitch is unchanged (20.43pt, = original).
  Line-height wins everywhere; nothing says so. (To use leading you must delete `line-height`.)
- **`line-height = "14pt"` (absolute) gets no child compensation.** Parent 12pt → `w:line="280" exact`;
  18pt child inherits it unchanged and renders in LibreOffice as severely overlapping lines.
  Arguably absolute means absolute, but the asymmetry with `leading` (which rescales children) is
  silent — no warning that a bigger child now clips.

## Claims verified

Fixture: `stylepatch-090/make_foreign.py` (python-docx + raw `styles.xml` injection) — `ParentProbe`
(12pt, basedOn Normal, link→`ParentProbeChar`, keepNext/keepLines/widowControl/contextualSpacing,
theme rFonts, spacing line=300 auto), children `ChildProbe` 18pt and `ChildSmall` 8pt, body text in all.
Workflow: `inquire convert foreign.docx bundle-dir` (passthrough/source.docx + styles.toml),
edit `styles.toml`, `inquire convert bundle-dir out.docx`. No-change roundtrip is **byte-identical**.

1. **Line-only edit is surgical — holds (DOCX + ODT).**
   - `line-height "125%"→"104%"`: only part changed is `word/styles.xml`; within it only ParentProbe's
     spacing element: `w:line="300"→"250"` (auto; attribute order in that element changes, nothing else).
     keepLines/keepNext/theme fonts/link byte-identical; all other styles untouched.
   - Removing `line-height`: likewise only `w:line`/`w:lineRule` attrs removed.
   - Adding `leading = 1.04` to a variant with no line spacing: only `w:line="250" w:lineRule="exact"`
     added to the existing spacing element; everything else preserved.
2. **Child exact lines — holds for `leading`.** `leading = 1.17` (replacing line-height):
   parent `w:line="281" exact` (12×1.17), ChildProbe gains `<w:pPr><w:spacing w:line="421" exact/></w:pPr>`
   (18×1.17), ChildSmall `187` (8×1.17). LibreOffice render: no clipping/overlap.
   A child with its own `line-height = "200%"` is left untouched (correct).
   Leading is recorded in `docProps/custom.xml` (`inquire:leading:ParentProbe = "1.17 12pt"`,
   children `"… inherited"`), and reimport restores `leading = 1.17` on the parent only.

## ODT spot-check (foreign = LibreOffice-converted DOCX, `foreign-lo.odt`)

Mirrors DOCX exactly:
- `line-height 125%→104%`: only `styles.xml` differs, only `fo:line-height` value (moved to front of
  the element); `fo:keep-together`, `style:contextual-spacing`, `loext:linked-style-name`, orphans/widows preserved.
- `leading = 1.04`: parent `fo:line-height="12.48pt"`, children gain `18.72pt`/`8.32pt` paragraph-properties;
  `meta.xml` gains `inquire:leading:*` user-defined entries. Rest preserved.
- `color` + `leading`: whole style rewritten — loses `loext:linked-style-name`, `fo:keep-together`,
  contextual-spacing, orphans/widows, asian/complex font props. Silent, exit 0.

## Repro

```
cd ~/workspace/inquire-exploration/stylepatch-090
python3 make_foreign.py
~/go/bin/inquire convert foreign.docx bundle-dir
# edit [paragraph.ParentProbe] in bundle-dir/styles.toml (variants kept as bundle-A…O, bundle-ODT*)
~/go/bin/inquire convert bundle-A out-A.docx
python3 diffstyles.py foreign.docx out-A.docx   # per-style + per-part diff
python3 diffodt.py foreign-lo.odt out-ODT1.odt
```
Key variants: A line-height%, B line-height pt, C leading, F leading+line-height, G leading added,
H–M other-property edits, N line-height removed, O child with own line-height, ODT1–3.
