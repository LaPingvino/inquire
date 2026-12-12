# InQuire 0.9.0 probe A: BELmonda PDF re-run

**Most serious: every claimed text fix verifies, but the layout loss is still total and still silent.** `convert` prints nothing (also `--json`: just `ok/written`); DOCX has no `<w:cols>`, renders **27 pages** in LibreOffice (original 12; Claude said ~32, presumably another renderer), single column, images full-width with half-empty pages (p.2 viewed: big white gap before next image). No warning that columns/frames were dropped.

Commands (workdir `~/workspace/inquire-exploration/belmonda-090/`):
```
~/go/bin/inquire convert ~/workspace/belmonda-letero/convert/original.pdf model.dj   # likewise model.inqs, direct.docx
soffice --headless -env:UserInstallation=file:///tmp/lo-belmonda090 --convert-to pdf --outdir lo direct.docx
pdftoppm -png -r 70 -f 1 -l 2 lo/direct.pdf lo/p   # viewed p.1–2; also original p.2
pdftohtml -xml original.pdf all.xml; pdftotext original.pdf orig.txt; pdfimages -list original.pdf
```
Counts by regex/token scan of `model.dj` (0.9.0) vs old `belmonda-letero/convert/model.dj` (0.8.0).

## Claim-by-claim

| Claim | Verdict |
|---|---|
| Hyphen splits 46→1 | **Confirmed**: 46 `word- cont` in 0.8.0, 1 in 0.9.0. But see below: the survivor is not fully faithful. |
| Standalone ĵ 9→0 | **Confirmed**: 9→0; displaced-ĵ words rejoined (`kreitaĵaro` etc.). |
| Letterspaced runs 3→0 | **Confirmed**: `E l l a B E L a m o n d o`, `…E s p e r a n t a…`, `v e n t o j` → normal headings. |
| Headings 0→27, four levels | **Confirmed numerically**: 27 = H1×11 H2×5 H3×7 H4×4. Quality mixed: imprint box fragments are H3 (`La BELmonda Letero`, `Bahaa`, `Esperanto-Ligo`), author line `Vyacheslav HROMOV` is H4, `Eventoj:` is H1. |
| Header frames + page-number field | **Confirmed**: `.dj` `First_header`/`Header` frames; DOCX `titlePg`, first header = masthead, default header = running head with real `PAGE` field (LO p.2 shows "paĝo 2"). First-page masthead renders as small plain header text, not a masthead. |
| Columns still missing, ~32 pp | **Confirmed in substance**: no columns; 27 pp in LO 24.2.7.2. |
| "Eventoj:" link is stale in source | **Confirmed, Claude right**: `pdftohtml -xml` p.12 shows annotation wrapping exactly `E v e n t o j :` → liberafolio URL. Still linked in 0.9.0 (`# [Eventoj:](…)`), faithfully. No over-coverage found: 19 dj links = 19 unique hrefs; 31 annotation rects in PDF (multi-line/blank continuations), link texts match rect text (incl. truncated display URL for esperanto-mexico, as in source). |
| "Renkonti��o" mojibake not InQuire's | **Confirmed, Claude right — our pipeline**: U+FFFD count 0 in 0.9.0 dj/inqs/docx **and** 0 in 0.8.0 `model.dj`, `model.inqs`, `direct.txt`, `direct.docx`, and `final.txt` (all have correct `Renkontiĝo`). The only U+FFFD anywhere is the literal search pattern `('Renkonti��o', 'Renkontiĝo')` in our own `improve.py` — a fix for damage that never existed in InQuire output. |

## Corrections / remaining artefacts

- **"Saĝ- kaj"**: printed original p.2 (viewed) really is `Saĝ- kaj ŝercangulo:` — a joke heading. But 0.9.0 gives `### Saĝ- kaj ŝerca ngulo:` — the `ŝerca ngulo` split is an extraction artefact, so "written that way in original" is only half true. (Our 0.8.0-era `improve.py` guess `Saĝa kaj ŝerca angulo:` was also wrong.)
- Dehyphenation joins some compounds: link *text* `…kongreso-deesperanto-jarsange…` (href correct), `50jariĝo` once (other instance correctly `50-jariĝo`; pdftotext also shows `50jariĝo`, so text layer shares the blame).
- Reading order: p.2 imprint box lands in body after the second article, as H3-headed sections — pollutes outline, duplicates masthead title.

## Silent-loss hunt

None found in content: images 22/22 (`pdfimages` 22 + smasks; dj/docx 22), links 19/19 unique, star 🟙 present (1), word-multiset diff vs pdftotext (6336 words) shows only dropped repeated running heads/page numbers (now the header frame) and correct rejoins (`Kitáb-i-Aqdas`, `x-sistemo`, `Esperanto-magazino`). `inquire check model.dj` → `ok`. The silence is about layout (columns, image sizing/placement, heading guesses), not content.
