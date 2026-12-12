# Round trips and foreign files on InQuire 0.4.1 (2026-12-10)

Repro files: `../roundtrip-041/` (feast/poster round trips, `foreign.docx` +
`probe*.docx` with build scripts, title-page and notes bundles).
Installed as `go install github.com/LaPingvino/inquire@v0.4.1`.

## 1. Feast program .dj → .docx → .dj and .dj → .odt → .dj

Commands: `inquire convert feast.dj feast.docx`, `inquire convert feast.docx
feast-rt.docx.dj` (same for .odt). Content survives fully: text, headings,
ids, 🟙 in the title, quotes, `[data]` fields. A second round trip is
byte-stable for both formats.

What comes back changed:

- `{.Quote}` paragraphs come back as `>` block quotes. Same model (Quote
  style either way), different surface form.
- **`lang = "pt"` is dropped, both formats.** The writer never writes the
  document language: no `w:lang` in the .docx, no language in the .odt,
  so the reader has nothing to recover.
- Style values are reserialised as bare points: `size = 13` → `13.0`,
  `indent-left = "1cm"` → `28.35`, `space-before = "6pt"` → `6.0`;
  style order becomes alphabetical. Numerically equal, less readable.
- .docx adds `[styles.page] margins = "72pt", paper = "a4"` (defaults
  materialised).
- .odt materialises unused default styles (`Code`, `Normal` fully expanded,
  `SlideBody`) and adds `[layout.page] page-numbers = false,
  space-at-top = true`.

## 2. Poster bundle → .docx/.odt → .dj

Commands: `inquire convert poster poster.docx`, `inquire convert poster.docx
poster-rt.docx.dj` (same for .odt). All content, styles, anchored frames,
divs and star pictures survive, and the round-tripped .dj renders as a clean
one-page document. Second round trip byte-stable.

What comes back changed:

- **The master is lost, both formats.** `[master.Default] image` (the
  full-page background picture) and the body flow frame do not survive.
  The loss is on export: `poster.docx` carries only the star in
  `word/media`, no background part at all; `poster.odt` likewise has only
  the star in `Pictures/`. The round-tripped poster renders on white with
  default 1-inch margins.
- **The bundle's meta is lost, both formats.** `poster.docx`'s
  `docProps/core.xml` is empty and `poster.odt`'s `meta.xml` has no title,
  although `meta.toml` held title/author/date/lang. (Single-file
  front-matter meta *does* round-trip: `feast.docx` core.xml has
  title/creator/created.) Side note: there is no `meta.toml` — meta lives
  in `data.toml`'s `[meta]`, and a `meta.toml` file is silently ignored;
  also, data keys in `data.toml` must come *before* any table header, or
  TOML silently files them under `[meta]`. I tripped on both while testing.
- **Frame `z = -1` becomes `z = 1`, both formats.** The rule frames were
  `z = -1` (behind the star); they come back `z = 1`. Visually identical
  here (the star is hollow, the bar shows through either way), but the
  value flips.
- .docx drops `[layout.page] page-numbers = false`; .odt keeps it (and adds
  `space-at-top = true`, as .odt imports do).
- Div ids are dropped: `::: {#DateBox frame=DateBox}` → `::: {frame=DateBox}`.
- .docx lowercases hex colours (`#1F3A5F` → `#1f3a5f`); .odt keeps the case.

## 3. A Word file someone else made

`../roundtrip-041/foreign.docx`, built with python-docx plus raw OOXML (the
way Word or another tool writes it): bold/italic runs ending in a space, a
footnote with bold inside, a content control, a legacy FORMTEXT field, a
CITATION field and a BIBLIOGRAPHY field, a hanging-indent bibliography
entry, a numbered list with an indented paragraph between items. `inquire
outline` and `inquire convert foreign.docx foreign.dj` read it; `check`
says ok.

What reads right:

- Bold/italic ending in a space: `{*bold with a trailing space *}`,
  `{_italic with a trailing space _}` — no literal asterisks. The 0.4.1
  fix works.
- Footnote with bold inside: `[^1]` in text, `[^1]: The note itself, with
  *bold* inside.` at the end.
- FORMTEXT (fldSimple) result kept as text: `Your name: Default form text`.
- CITATION/BIBLIOGRAPHY (fldSimple) results kept as text.
- Hanging indent kept as `{indent-left=28.35pt indent-first=-28.35pt}`.
- Numbered list with an indented paragraph between items: numbering
  survives, 1, 2, 3.

What reads wrong:

- **(a) A field inside an inline content control loses its result.**
  Command: `inquire convert probe2.docx probe2.dj`. Input: a paragraph
  `Page ` + inline `w:sdt` holding a `PAGE` field (result `3`) + ` of the
  document.` Expected: `Page {{page}} of the document.` (a plain PAGE
  field reads that way — `field.docx` proves it) or at least `Page 3 of
  the document.` Got: `Page  of the document.` — neither the result nor
  the field marker. Same for a CITATION field in an sdt (`foreign.docx`
  #p7): `As Kiefte showed .` — `(Kiefte, 2026)` gone. The identical
  fields *outside* an sdt keep their results (`probe.docx`: `(Kiefte,
  2026) stands alone here.`, `Form via fldChar: FormText default`). This
  matters because Word wraps every inserted citation in exactly this
  sdt — real Word citations read empty.
- **(b) An sdt holding a whole paragraph, nested in a paragraph
  (`w:p > w:sdt > w:p`), becomes a raw block, and the .dj writer drops
  raw blocks.** Command: `inquire convert foreign.docx foreign.dj`.
  Input: `Text inside a content control, the name field.` Expected: that
  text in the .dj. Got: nothing — `inquire get foreign.docx '#p5'`
  shows `{=raw #p5 kind=w:p text="Text inside a content control, ..."}`
  but the .dj has no trace of it. A block-level sdt (direct child of
  `w:body`) reads fine (`probe.docx`), so this is the nested shape only —
  and Word would not normally nest a block sdt in a paragraph, so (b) is
  the weaker finding; (a) is the real one.
- `check` says ok on all of this — no warning that content was dropped.

## 4. Extras that work

- Plain-text out: `inquire convert feast.dj feast.txt` — clean, 47 lines.
- Latin-1 HTML: a hand-made ISO-8859-1 page (`latin1.html`, no charset)
  converts with café, naïve, açúcar, pão, à, Preço: 5€, ê, ô all correct.
- Title page (`[page] title-page = true`, bundle `tp/`): page 1 is the
  title + author centred, unnumbered and uncounted — content pages number
  from 1. `notes = "end"` puts notes after the text; `notes = "chapter"`
  with `notes-per-chapter = true` renumbers per chapter (bundle `notes/`).

Rounded corners from the poster list are still missing (0.3.0 finding
stands).
