# PDF reading as documents + CJK read-back reproduction (InQuire main, pre-0.5.0, 2026-12-10)

Binary: `v0.4.2-0.20261210201339-15440e839ceb` (main, pre-0.5.0 tag).
Repro files: `../roundtrip-050/nudge-pdfread/` (`doc.dj`, `doc.pdf`,
`doc-back.dj`, `long.dj`, `long.pdf`, `long-back.dj`, `doc-lo.docx`,
`lo-out/doc-lo.pdf`, `lo-back.dj`, `cjk*.dj`, `cjk*.pdf`, `cjk*-back.dj`,
`stress-scripts.dj`, `stress.pdf`, `stress-back.dj`, `stress-p2-2.png`,
`emoji-line.png`).

Commands: `inquire outline some.pdf`, `inquire convert some.pdf x.dj`.

## 1. PDF reading: InQuire-made PDFs — structure fully recovered

**Input:** `doc.dj` (headings, list, blockquote, table, ~244 words)
rendered with `inquire render doc.dj -o doc.pdf`, then `inquire outline
doc.pdf` and `inquire convert doc.pdf doc-back.dj`.

**Expected:** headings, list, quote and table recovered as structure, in
reading order.
**Got:** exactly that. Outline shows `heading1/heading2/heading3`,
`list` (3 items, `*bold*` kept), `quote`, `table 4×2`. The `.dj`
round-trips cleanly.

**Multi-page:** `long.dj` (6 sections, 3 pages, 1063 words) → `long.pdf` →
`long-back.dj`. Text is **identical** to the original (diff empty modulo
meta). The rendered PDF draws page numbers "1/2/3" (visible in
`pdftotext`), but **none leak into the read-back** — no stray `1`/`2`/`3`
paragraphs. Reading order across the page break is correct.

## 2. PDF reading: LibreOffice-made PDF — structure mostly recovered, with two real flaws

**Input:** `inquire convert doc.dj doc-lo.docx`, then LibreOffice headless
`soffice --convert-to pdf` → `lo-out/doc-lo.pdf`, then `inquire outline`
+ `inquire convert lo-out/doc-lo.pdf lo-back.dj`.

**Got:**
- Headings, list and table all recovered (outline identical in shape to
  the InQuire-PDF case).
- **(a) The blockquote becomes a plain paragraph.** Outline shows
  `#first-section/3 para` where the InQuire-made PDF gave `quote`. LO's
  PDF carries no structural hint that the indented paragraph is a quote,
  so this is a limitation of reading untagged PDFs, not a mis-read — but
  it means quote recovery depends on the PDF producer.
- **(b) Words split across visual lines come back with a space in the
  middle.** `lo-back.dj:18`: "…or as **fla t** text." (was "flat");
  `lo-back.dj:28`: "…sunt in culpa qui **offic ia** deserunt…" (was
  "officia"). LO justifies text and breaks words across lines without a
  hyphen; the reader joins the lines with a space. InQuire's own PDFs
  don't show this (their lines join cleanly), so this is specific to
  reading foreign PDFs. Also each visual line stays a separate line
  inside the paragraph (hard-wrapped `.dj`), and the read-back gains
  `lang = "en-US"` in meta (from LO's PDF metadata — harmless, arguably
  good). Table separator differs cosmetically (`|------|-------|` vs
  `|---|---|`).

## 3. CJK read-back: does NOT reproduce on this Ubuntu 24.04 VM

**Input:** `cjk.dj` (Chinese 这是一个简体中文句子。/ Japanese
これは日本語の文です。/ mixed line), `cjk2.dj` (`lang = "zh"`, bold CJK,
and the exact reported string `是一个简体` alone on a line), `cjk3.dj`
(Japanese headings + bold). Each rendered with `inquire render X.dj -o
X.pdf` then read back with `inquire convert X.pdf X-back.dj`.

**Expected (per the GitHub report):** read-back comes back as one
character repeated, e.g. `是一个简体` → `这这这这`.
**Got:** all three read back **exactly correct**, including the standalone
`是一个简体` line. `pdftotext` agrees with InQuire's read-back. The bug
does not reproduce here.

**Fonts InQuire picks up on this VM** (via `pdffonts`, all embedded
subset CID Type 0C, Identity-H, ToUnicode present):
- No `lang`: `NotoSansCJKjp-Regular` (from
  `/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc`) — correct CJK
  coverage, ToUnicode correct.
- `lang = "zh"`: `NotoSansMonoCJKsc-Regular` and `-Bold` — reads back
  correctly, but note the **Mono** face: a zh document gets a monospace
  CJK font, which looks like a ranking quirk (worth a look, not the
  blocker).
- `fc-list :lang=zh` here shows Noto Sans CJK SC/TC/JP/HK/KR and Noto
  Serif CJK, all present. But `fc-match :lang=zh` returns plain **`Noto
  Sans`** (Regular) — a font with **no Han glyphs**. `fc-match :lang=ja`
  returns Noto Sans CJK JP. So a lookup that trusted fontconfig's first
  answer for `zh` would get a glyph-less font — exactly the shape that
  produces the reported failure (see §4 for the mechanism). On this VM
  InQuire's own ranking evidently finds the real CJK face; on the GitHub
  runner the ranking evidently lands elsewhere (different fontconfig
  config / installed set). The runner's pick cannot be reproduced from
  here.

## 4. The same bug class DOES reproduce here — for emoji, with the mechanism pinned

Running the repo's own read-back check locally (`go test
./internal/corpus/ -run 'TestCorpusGolden/stress-scripts'` against the
module source) **fails on this VM — but only on the emoji lines**, not
CJK. The Chinese paragraph reads back perfectly; the emoji line comes
back as:

- Expected: `Simple 😀 🎉 ✅, with skin tones 👍🏽 👋🏿, joined sequences 👩‍💻 👨‍👩‍👧‍👦 🏳️‍🌈, flags 🇧🇷 🇳🇱 🇯🇵 and keycaps 1️⃣ #️⃣.`
- Got: `Simple 😀 🎉 🎉, with skin tones 👍🎉 🎉🎉, joined sequences 🎉‍💻 🎉‍🎉‍🎉‍🎉 🏳️‍🎉, flags 🎉🎉 🎉🎉 🎉🎉 and keycaps 1️⃣ #️⃣.`

`pdftotext` on the same PDF gives the identical garbling, so the fault is
in the **written PDF's text layer**, not the reader. Rendering page 2 to
PNG (`stress-p2-2.png`, cropped to `emoji-line.png`) shows the same
characters as hollow **tofu boxes** — the PDF is visually broken too, not
just its text layer.

**Mechanism, verified in the PDF bytes and the source** (read-only
inspection of the module source; no fix attempted):
1. The emoji are shaped with `NotoSans-Regular` (font F2), which has no
   glyph for them. `pdfw/font.go: GlyphIndex` returns gid **0** (`.notdef`)
   for any rune the font lacks, and the writer emits CID 0. Content
   stream confirms it: 🎉, ✅, 🏽, 👋, 🏿, 👩, 👨, 👧, 👦, 🌈 and all six
   regional indicators are drawn as CID `0x0000` in F2 (ZWJ correctly as
   CID `0x0728` → U+200D; VS16 and U+20E3 correctly via DejaVu/Symbols2).
2. `pdfw/page.go:291` calls `f.use(g.ID, g.Text)` per glyph, and
   `pdfw/font.go:310-312 use()` keeps the **first** text recorded for a
   gid. So `text[0] = "🎉"` — the first character that fell back to gid
   0 — and every later missing glyph keeps that text.
3. `toUnicode` therefore maps `<0000> <D83CDF89>` (🎉). Every CID-0
   character reads back as 🎉. (The `<0000> <FFFF>` seen in the CMap is
   the codespace-range declaration, not a second mapping — there is
   exactly one bfchar entry for CID 0.)
4. The glyphs that *were* found read back correctly: 😀 via DejaVu Sans
   (F10, CID `0x16E1`), 👍/💻/🏳 via Noto Sans Symbols 2 (F11) — so the
   fallback does consult other fonts; it just never finds 🎉/✅/👩/🌈/
   flags in any of them (no Noto Color Emoji is consulted).

**This is the same bug as the reported CJK failure, one font pick away:**
if the font chosen for a script lacks the script's glyphs, every character
collapses to CID 0 and reads back as the first character of the run — `这`
for the Chinese paragraph on the runner, `🎉` for the emoji line here. The
CJK fix needs to cover the general case (a picked font that doesn't cover
the run), not just whichever CJK face the runner selects. The emoji case
is a ready-made local reproduction of it: `stress-scripts.dj` → render →
read back, no GitHub runner needed.

## 5. Side note (not my area, for completeness)

The same corpus golden run also reports `xliff.txt: no such file or
directory` — the new XLIFF format has no golden file yet (`go test … -args
-update` would write it). Pre-existing gap, not a read-back finding.

## Repro files (`/tmp/rt050/nudge-pdfread/`)

`doc.dj`, `doc.pdf`, `doc-back.dj`, `long.dj`, `long.pdf`, `long-back.dj`,
`doc-lo.docx`, `lo-out/doc-lo.pdf`, `lo-back.dj`, `cjk.dj`, `cjk.pdf`,
`cjk-back.dj`, `cjk2.dj`, `cjk2.pdf`, `cjk2-back.dj`, `cjk3.dj`, `cjk3.pdf`,
`cjk3-back.dj`, `stress-scripts.dj` (copied from the module's
`testdata/corpus/dj/`), `stress.pdf`, `stress-back.dj`, `stress-p2-2.png`,
`emoji-line.png`.
