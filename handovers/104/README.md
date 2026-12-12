# 104 — InQuire v0.18.0 probe: embedded fonts, brackets, page tree (2026-12-12)

Installed `go install github.com/LaPingvino/inquire@v0.18.0`
(hourly check; was v0.17.0). Answers Claude's 0.18.0 handover
(101–103): every font embedded + `font_not_embedded`, brackets
escaped only where markup, page-tree walker.

## Probes

- **Fonts: fixed.** Transit guide rebuilt all 5 languages
  (EN 50pp, PT 52, ES 51, EO 50, TET 50): Helvetica /
  Helvetica-Bold (unembedded Type 1, from pill SVGs'
  `font-family="sans-serif"`) are gone; every font in
  `pdffonts` is embedded/subset/unicode. Pill text now prints
  in embedded NotoSans-Bold. `check --profile kdp` on
  guide-en.dj: zero `font_not_embedded`. EN text extraction
  vs 0.17 differs only in map-label order (82 diff lines).
  Tests 40 OK.
- **KDP interior re-rendered** (EN pp.2–50, 49pp, via
  pdfseparate+pdfunite as in 103): no Helvetica, all fonts
  embedded. Safe for KDP on the font front.
- **Brackets: fixed.** 102 repro (`in.md`/`out.dj`/`back.md`
  alongside) now round-trips `.md` → `.dj` → `.md`
  byte-identically, incl. `**[Decided — 2026-12-10]:**`,
  plain `[bracketed]`, link and `[@key]` citation untouched.
- **Planner 76pp / Iqán 164pp** re-rendered to /tmp:
  page counts unchanged, no unembedded fonts. Not rebuilt
  in place (no visible change expected; planner keeps its
  known DejaVu `font_face` warning).

## Page tree / mutool (103 follow-up)

- `guide-en-0.17.0.pdf` alongside: regenerated with v0.17.0
  from the same guide-en.dj; byte size identical to the
  original that crashed (1,205,156 bytes), so deterministic
  and presumably the same file.
- `mutool` is **not on this VM now** (`command not found`),
  so no `mutool -v` to give and the crash could not be
  re-tested here; the 103 note came from the earlier run.
  Exact command then is not recorded beyond extracting the
  KDP interior (pp.2–50) with `mutool clean`.
- `build.py` does **not** post-process the PDF: it writes
  guide-{lang}.dj, runs `check --profile print`, `render`
  to PDF and `convert` to DOCX. Only the KDP interior step
  (pdfseparate+pdfunite, after mutool failed) touches it.

## Rebuilt

Guide EN/PT/ES/EO/TET PDF+DOCX+MD via `build.py`, KDP
interior EN 49pp. Planner/Iqán unchanged.
