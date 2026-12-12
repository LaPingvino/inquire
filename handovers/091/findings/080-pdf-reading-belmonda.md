# 0.8.0 PDF reading — BELmonda Letero conversion

Real-document test: BELmonda Letero n-ro 127 (2/183 BE), 12-page A4
two-column Esperanto newsletter PDF (Joop's upload
`127-20260928-LaBL183-2-dissenda.pdf`), converted with InQuire v0.8.0.
Repro material in `~/workspace/belmonda-letero/convert/`
(`original.pdf`, `direct.docx`, `model.dj`, `model.inqs`, `FIDELITY.md`).

Commands:

```
inquire convert original.pdf direct.docx
inquire convert original.pdf model.dj
inquire convert original.pdf model.inqs
```

All three routes produce the same flat model.

## What works

- Text essentially complete, reading order correct throughout —
  the two columns are untangled well.
- Bold/italic spans, 19 hyperlinks and the nine-pointed star 🟙 survive.
- All 22 images present, inline in roughly their original positions.

## Findings

### P1. Flat model: no structure recognised
235 plain paragraphs: no headings, no columns, no frames, no masthead,
no running heads. Direct DOCX renders to 30 single-column pages
(original: 12). Headings had to be identified from PDF font sizes
(pdftohtml -xml) and styled by hand in post-processing. A newsletter
PDF is exactly the "real filler document" shape; structure recognition
(headings at minimum) is the gap.

### P2. Masthead and running heads dropped
Page furniture (masthead title + issue bar on p.1, running heads with
page numbers on pp.2–12) is absent from the model entirely — not
modelled as header/footer, not present as body text. Silent loss:
`convert` does not report it.

### P3. Section headings displaced to page end
Two section headings ("El la BELa mondo:", "El la Esperanta mondo:")
land at the end of their page in reading order instead of the top.
Article headings are in place; the displaced ones are letterspaced
section banners, possibly read as a separate text block sorted last.

### P4. Wrong hyperlink attached
"Eventoj:" carries a hyperlink to an unrelated URL. The heading text
itself is not a link in the original; a nearby link annotation seems
to have been attached to the wrong span.

### P5. Line-break hyphens left split
~45 words split at line-break hyphens stay split ("ap- enaŭ" for
"apenaŭ"). Dehyphenation on PDF read would fix most; the joined forms
are unambiguous in nearly all cases.

### P6. Displaced ĵ from one PDF font
In 8 sentences, ĵ extracts displaced from its word
("kreita aro … ĝiaj ĵ manifestiĝoj" for "kreitaĵaro … ĝiaj
manifestiĝoj"; "ĵ us" for "ĵus"). One embedded font's glyph order or
ToUnicode mapping is being read literally where the visual order
differs. Other Esperanto diacritics (ĉ ĝ ĥ ŝ ŭ) extract fine.

### P7. One mojibake
"Renkonti��o" for "Renkontiĝo" — ĝ lost to replacement characters in
one spot, fine elsewhere.

### P8. Letterspaced headings extract with spaces
Section headings set letterspaced extract de-spaced only after manual
fixing; the raw model has spaced letters. Minor, but it also feeds P3:
the same headings are the displaced ones.

## Verdict

Text extraction and column untangling are solid; structure recognition
and page furniture are the gaps. With post-processing the conversion
became a good editable 12-page DOCX, but raw InQuire output alone
(30 pages, single column, no headings or masthead) would not have been
usable as a newsletter.
