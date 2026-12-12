# Slides + Images re-probe (InQuire 0.5.2, 2026-12-10)

Re-probe of the 0.4.1 findings in `041-slides-two-columns.md` and
`041-images.md`, against the real `v0.5.2` tag. Repro files:
`../roundtrip-052/slides-images/` (`deck.pptx`, `deck.odp`,
`comparison.pptx`, `images.docx`, `images-linkembed.docx`, `star.png`,
`shape.emf`, `shape.wmf`). The foreign files are the same inputs as
0.4.1 (deck built with python-pptx 1.0.2, images built with python-docx
+ raw OOXML); `star.png` sits beside `images.docx`, as the link-only
test requires.

Verdict up front: **every finding in both areas is fixed.** No new
losses found. Two cosmetic nuances below (linked picture becomes
embedded on write; ODT renames header/footer frames).

## Slides

### 1. Two-column layout — FIXED (PPTX and ODP)

- **Commands:** `inquire convert deck.pptx deck.dj`, `inquire convert
  deck.dj deck-rt.pptx`, `inquire convert deck-rt.pptx deck-rt.dj`
  (same for a fresh `.odp` written from the fixed `.dj`).
- **Input:** slide 4 ("Two columns"), TwoContent layout, two body
  placeholders (`<p:ph sz="half" idx="1"/>` and `idx="2"`).
- **Expected:** slide 4 keeps two placeholders through the round trip.
- **Got:** the imported master now carries both frames
  (`{ name = "body", x = "36pt", w = "318pt" }` and
  `{ name = "body2", x = "366pt", w = "318pt" }`), and slide 4 reads as

  ```
  {#s4-1}
  - Left column text.

  {#s4-2 frame=body2}
  - Right column text.
  ```

  After the round trip `deck-rt.pptx` slide4.xml has three shapes
  (title + `<p:ph idx="1"/>` + `<p:ph idx="2"/>`) with the texts in
  the right shapes. A second round trip is byte-stable
  (`deck-rt.dj` == `deck-rt2.dj`). `inquire render deck.dj --png 4`
  shows the two columns side by side (checked visually).
- **ODP:** a fresh `.odp` written from the fixed `.dj` has 3 frames on
  page 4 and reads back with both columns. Note: the stale 0.4.1-era
  `deck.odp` in the old repro dir still reads collapsed — correctly,
  since that file genuinely contains a single body frame with both
  texts (it was written from collapsed output). Nothing to recover
  there; not a bug.

### 2. Comparison layout — FIXED

- **Input:** new cut-down deck `comparison.pptx`, one Comparison slide
  (default template layout 4), four body placeholders filled with
  "Option A" / "A is cheap." / "Option B" / "B is fast."
  (first attempt used placeholder indexes 10–13, which do not exist
  on the slide — the slide came out empty and the test was vacuous;
  re-built with the real indexes 1–4).
- **Expected:** all four placeholders survive import and round trip.
- **Got:** the imported master carries `body`, `body2`, `body3`,
  `body4`; the `.dj` has `{#s1-1}` … `{#s1-4 frame=body4}` with the
  right texts; the round-tripped `.pptx` has title + `idx` 1–4 with
  the texts in the right shapes. `inquire check` says ok.

### 3. Everything else that survived in 0.4.1 still survives

Title slide, bulleted list with nested bullet and bold run, speaker
notes (`::: notes`), picture slide, all 11 masters. Only cosmetic
noise: master-table order differs between reads (already known from
0.4.1).

## Images

### 1. Linked picture, link-only blip — FIXED

- **Command:** `inquire convert images.docx images.dj`
  (`star.png` beside the docx, as in 0.4.1).
- **Input:** `<a:blip r:link="rId999"/>`, external relationship
  `Target="star.png" TargetMode="External"`, no `r:embed`.
- **Expected:** the picture kept.
- **Got:** `![](star.png){width=2cm}` in the `.dj`, read from the file
  beside the docx; it renders as a real star in the PDF. `inquire
  check` says ok, no raw block anywhere.
- **Nuance (not a loss):** on write the link becomes an embedded
  picture — the round-tripped `.docx` has `word/media/star.png` with
  an `r:embed` blip and no external relationship, and the `.dj` after
  the round trip reads `![](assets/star.png)`. The picture survives;
  the link-ness does not. The link+embed control
  (`images-linkembed.docx`) still reads fine.

### 2. Header/footer pictures — FIXED

- **Input:** `word/header1.xml` / `word/footer1.xml`, each with a
  label plus an embedded star PNG.
- **Got:** `outline` shows `#Header` / `#Footer` divs; the `.dj` has

  ```
  ::: {frame=Header}
  {.Header}
  {*Header: *}![](assets/image1.png){width=1.5cm}
  :::
  ```

  (same for Footer). The round-tripped `.docx` contains
  `word/header1.xml` and `word/footer2.xml`, and the render shows
  both stars (header at the top, footer at the bottom of the page).
- **Nuance (cosmetic):** the ODT round trip renames the frames to
  `Header_Standard` / `Footer_Standard` (ODT master-page naming
  leaking into the frame name). Content and pictures survive.

### 3. Embedded PNG in the body — still fine

`![](assets/image1.png){width=2cm}`; renders correctly. Control
behaves as expected.

### 4. BMP — FIXED in the render

- **Read/round-trip:** as in 0.4.1, `![](assets/image2.bmp)` with
  bytes preserved.
- **Render:** the PDF now shows a real gold star (the black
  background is the PIL transparency artifact in the test file
  itself, noted in 0.4.1). The 0.4.1 `Picture / assets/image2.bmp
  (not a picture)` placeholder is gone.

### 5. EMF and WMF — still vector

EMF renders in the PDF (gold square, cream circle); WMF renders the
same in a standalone `.dj` render test (`wmfonyl/`).

### 6. TIFF — FIXED, now on purpose

`![](assets/star.tif)` renders as a real star in the PDF. In 0.4.1
this worked only by accident of a transitive import registering the
TIFF decoder; the 0.5.2 notes say BMP and TIFF are supported on
purpose, and the render confirms it.

### 7. Round trips — clean at body level

`.dj` → `.docx` → `.dj`: the only body diff is the linked picture's
path normalisation (`star.png` → `assets/star.png`, see §1).
`.dj` → `.odt` → `.dj`: same, plus the `Header_Standard` /
`Footer_Standard` frame renames (see §2). No content lost on either
path.

## Not re-reported (documented as decided/left in 0.5.2)

Picture bullets and multiple-masters approximation are documented
as left alone; neither was probed or treated as a finding here.
