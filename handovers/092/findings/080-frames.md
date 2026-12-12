# Frame batch probe (InQuire 0.8.0, 2026-12-11)

Probe of the 0.8.0 frame batch against `inquire v0.8.0`: linked frame
chains to ODT/DOCX, header/footer region frames, picture-only frames,
bottom frames keeping their space, padding per side, rounded frames,
and the `line-height = "104%"` advice. LibreOffice (`soffice`)
renders used as the office check throughout.

Repro files: `../frames-080/` — `chain/` (the corpus
`newsletter-chain.dj` + assets, from the public test corpus),
`stable.*` (the 0.6.0 workaround bundle converted), `hdrftr.dj`,
`picframe.dj`, `bottom.dj`, `padround.dj`, `lh104.dj`,
`leading104.dj`, `reserve*.dj` (the bisection series for §2), LO
renders in `lo/`, page-1 PNGs beside them.

Headline: **the claims hold for the chain newsletter** — it matches
in InQuire, LibreOffice-from-ODT and LibreOffice-from-DOCX, blue
gradient bar and rounded colophon included. Header/footer frames,
picture-only frames, bottom-frame space, per-side padding and
rounded corners all work. One regression-shaped finding: the old
0.6.0 workaround bundle now loses its masthead in LibreOffice from
ODT (not DOCX, not InQuire PDF), isolated to paragraph-anchored
photo frames in page columns (§2).

## 1. Chain newsletter → ODT/DOCX, LibreOffice vs InQuire — HOLDS

- Command: `inquire convert chain/content.dj chain.odt` (and
  `.docx`), `inquire render chain/content.dj -o chain-inquire.pdf`,
  `soffice --headless --convert-to pdf chain.odt chain.docx`.
- Expected: master flow frames (`flow = "main"`, First = 2 columns
  under the masthead, Rest = 3 columns) written as real linked text
  boxes; page 1 matches InQuire's render in LibreOffice.
- Got: 2 pages everywhere. ODT carries the chain explicitly:
  frames `First/col1/1`, `First/col2/1`, `Rest/col1/2` …
  `Rest/col3/2` linked by `text:chain-next-name`. DOCX carries 16
  `wps:txbx` text boxes. LibreOffice page 1 from both formats
  matches InQuire's: masthead placeholders, blue gradient bar (the
  picture again, not flat colour), story in two columns, sidebar
  with headshots, rounded yellow colophon from ODT; from DOCX the
  colophon is plain text, as reported. Text reflows by a line or
  two between renderers; positions hold.
- Verdict: holds. The column workaround and deep bottom margin are
  indeed no longer needed — this bundle has neither.

## 2. Old workaround bundle → ODT: masthead covered in LibreOffice — REGRESSION-SHAPED

- Command: `inquire convert ../lorem-fractienieuws/stable
  stable.odt` (+ `.docx`, `render`), LO renders of both.
- Expected: the 0.6.0 bundle (page columns + masthead reserve frame
  + sidebar) still renders as it did in 0.6.0.
- Got: InQuire PDF fine; DOCX in LibreOffice fine. **ODT in
  LibreOffice: masthead gone** — no coat of arms, logo, title or
  website; columns start at the top of the page over where the
  masthead sits, blue bar visible only as fragments at the edges.
  Sidebar and colophon present. The frames are all in the ODT at
  the right positions (`draw:frame` Masthead/CoatOfArms/Logo/Title/
  Website/BlueBarText, page-anchored, z 0–4); they are covered,
  and the reserve frame no longer reserves.
- Bisection (`reserve.dj` → `reserve9.dj`, each step LO-rendered):
  reserve + through-title + 2 or 3 columns works; adding sidebar
  (`wrap = "left"`), bottom colophon, deep bottom margin, five more
  through frames, a picture frame, a grid table in the sidebar, and
  multi-page body all still work. Adding **one paragraph-anchored
  photo frame (`wrap = "none"`, explicit w/h) in the column body**
  reproduces it: LibreOffice puts the photo at the top of page 1
  covering the masthead and starts the columns at the top, ignoring
  the reserve; InQuire places the photo in the column flow below
  the reserve. Removing the reserve frame from the stable bundle
  un-covers the masthead (columns then flow under it, as expected);
  unique z values don't change anything.
- Verdict: the chain form supersedes this bundle, so impact is
  limited to documents still using page columns + paragraph-anchored
  frames — but those rendered correctly from 0.6.0's ODT export, so
  something in the 0.8.0 ODT writer (or its interaction with LO's
  column layout) changed. Minimal repro: `reserve9.dj`.

## 3. Header/footer region frames — HOLD, header clipped in ODT

- Command: `hdrftr.dj` (header frame y=1cm, footer y=27.5cm, both
  `region = "header"/"footer"`, `pages = "all"`, coloured
  backgrounds) → ODT/DOCX/PDF, LO renders.
- Got: frames present on every page in all three (ODT page 2
  checked; DOCX 2 pages × 2; InQuire 3 pages × 2 — page counts
  differ by line metrics, frames don't). In LibreOffice from ODT
  the header frame is clipped at the top (text half cut: the frame
  sits partly above the page style's header area); footer fine.
  From DOCX both are present and unclipped, but the background
  colours are lost (plain text).
- Verdict: the 0.6.0 "vanish in a fresh ODT" gap is closed.
  Header geometry vs the ODT header area is worth a look; DOCX
  background loss is cosmetic.

## 4. Picture-only page frame — HOLDS

- Command: `picframe.dj` (page frame holding only the blue gradient
  bar image, `wrap = "none"`) → ODT, LO render.
- Got: the gradient bar shows in LibreOffice; body starts below it.
  Also visible in the chain newsletter (§1) in both formats.
- Verdict: the 0.6.0 empty-box gap is closed.

## 5. Bottom frame `wrap = "none"` keeps its space — HOLDS

- Command: `bottom.dj` (colophon frame at y=26cm, normal 2cm
  margins, no deep bottom margin, body text overflowing the page)
  → InQuire PDF and ODT/LO.
- Got: InQuire stops the body above the frame and flows the rest to
  the next page; LibreOffice likewise. Rounded corners draw in
  both.
- Verdict: the 0.6.0 "text flows under it in InQuire PDF" gap is
  closed; the deep-margin workaround is unnecessary.

## 6. Padding per side and rounded frames — HOLD

- Command: `padround.dj` (frame `padding = "0.1cm 1.5cm 0.6cm
  0.3cm"`, `radius = "0.8cm"`, background + border) → InQuire PDF,
  ODT/LO, DOCX.
- Got: InQuire and LibreOffice-from-ODT agree: rounded corners,
  text inset a hair at the top, 1.5cm short of the right edge,
  0.3cm from the left. The chain newsletter's bar text
  (`padding = "0.15cm 0.12cm"`) and rounded colophon show the same
  in §1.
- Verdict: holds in both renderers (0.6.0 took a single padding
  length and drew the colophon square in LO).

## 7. `line-height = "104%"` vs `leading = 1.04` — ADVICE CONFIRMED

- Command: `lh104.dj` / `leading104.dj` (Arial 12pt, same text) →
  InQuire PDF and ODT/LO; line pitch measured from
  `pdftotext -bbox` word positions, page 1.
- Got: InQuire pitch 14.35pt for `line-height = "104%"`, 12.48pt
  (= 12 × 1.04) for `leading = 1.04`. LibreOffice from ODT: 14.35pt
  for **both** — `leading` exports as `fo:line-height` percent,
  which LO computes on the font's line height including its gap.
  So a `leading` document runs ~15% longer in LibreOffice than in
  InQuire, while `line-height = "104%"` matches to the tenth of a
  point.
- Verdict: exactly as announced. Office line heights include the
  font's line gap; use the percent form when the office render must
  match.
