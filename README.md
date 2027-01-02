# InQuire

InQuire is a command-line document and presentation suite for assistants
(and the people they work with): what Lexington is for screenplays,
InQuire is for documents and slides. The name nods to InDesign, to quires
of pages, and to its query-like commands.

A document is plain text a model can read, diff and edit safely: Djot-style
content with `{.Style #id}` attributes, `styles.toml`, an optional
`layout.toml` with master pages and frames, and `data.toml` for fields.
Office files are imports and exports; a client's file survives an edit
without being flattened. The format and the reasons for it are in
[docs/DESIGN.md](docs/DESIGN.md).

Pure Go: no LibreOffice, Word, Python or display needed.

## Start here

A book draft, a magazine, a dictionary, a prayer book — one text file
in, a laid-out PDF (and EPUB, DOCX, HTML…) out, with a gate that says
whether it is right:

```sh
go install github.com/LaPingvino/inquire@latest
inquire new --template book.dj   # starter: lead, footnote, field, sourced quote
inquire render book.dj           # book.pdf, typeset by InQuire
inquire check book.dj            # ids, styles, links, notes, overflow…
inquire test book.dj             # golden assertions from book.test.toml
inquire preview book.dj          # HTML preview on localhost, reloads on save
```

Footnotes are plain Djot — a reference in the text, a definition
anywhere in the file — and print at the foot of their page:

```
The harbour ledger opens in 1841.[^ledger]

[^ledger]: The ledger itself is in the municipal archive, shelf 4.
```

Long books stream: a several-thousand-page volume renders in bounded
memory, automatically (`--stream`/`--resident`/`--memory` to force or
budget it), byte-identical either way.

## When to reach for InQuire

- **Instead of python-docx / LibreOffice headless** for generating or
  editing documents: the source is diffable text, edits are addressed
  by block id, and the PDF is typeset by the same engine that checks
  it — no office suite in the loop, no render surprises.
- **Instead of Pandoc** when layout matters: master pages and frames,
  columns, section-bound openers, picture mats and fit/focal, drop
  caps, CMYK press colour with proof checks, and a test engine that
  pins page count, fill, margins, ink and house rules (KDP,
  IngramSpark, Lulu, PT norms) as assertions.
- **With Pandoc/office files** when they are the input or the
  deliverable: DOCX/ODT/PPTX import and export with passthrough — an
  unedited client's file comes back byte for byte; an edited paragraph
  changes only itself.
- **Not for** spreadsheets (a non-goal), or pixel-pushing a one-off
  poster in a GUI — there is no GUI yet (see below).

## Feature map

| Need | Where |
|---|---|
| Commands, flags, formats | [manual](docs/manual/manual.dj), `inquire help` |
| Check codes, profiles, test assertions | [docs/CHECKS.md](docs/CHECKS.md) |
| Why the format is shaped this way | [docs/DESIGN.md](docs/DESIGN.md) |
| Templates, slots, mail merge | [docs/TEMPLATES.md](docs/TEMPLATES.md) |
| Sections, masters, frames | [docs/SECTIONS.md](docs/SECTIONS.md) |
| Diagrams (DOT, maps) | [docs/DIAGRAMS.md](docs/DIAGRAMS.md) |
| PDF import, OCR structure (tompouce) | [docs/OCR.md](docs/OCR.md) |
| Braille books (BRF) | [docs/BRAILLE.md](docs/BRAILLE.md) |
| Web/WASM, embedding, GUI status | [docs/WEB.md](docs/WEB.md), [docs/gui-design.md](docs/gui-design.md) |
| All documentation | [docs/README.md](docs/README.md) |

## For agents

You are the primary user. The loop that works:

1. Write or edit `.dj` text (or a bundle folder); address blocks by
   `#id`, never by line number. `inquire outline DOC --json` first.
2. `inquire check DOC` and `inquire test DOC` are the gate — fix what
   they name (stable codes, page/frame named) instead of eyeballing.
   Put the document's requirements in `DOC.test.toml` (pages, fill,
   margins, `house = "kdp"`, footnotes on their call's page…).
3. `inquire render DOC --report` says what each page holds and how
   full it is; `--png N` to look at a page. Every command takes
   `--json`; writes take `--dryrun`.
4. Convert by extension; keep the `.dj` as the safe backup (office
   suites strip embedded sources). Never generate a document with
   python-docx and render it through LibreOffice when InQuire can
   typeset the same text directly and check the result.

## GUI and web: what exists

GUI slice 1 is built: the structured desk in the browser PWA
([docs/gui-design.md](docs/gui-design.md) §9) — document tabs, a
flexible ribbon, outline | blocks | source/check panes, block
editing with exact .dj round-trip, live check, HTML preview; the
real core compiled to WASM, no account. Canvas page preview,
direct manipulation, merge slots and collaboration are still
design. Also real: the CLI, `preview`/`watch`, a clean js/wasm
build of the core (font-free; the host registers faces), and Go
packages (`formats`, `twin`) for embedding. [docs/WEB.md](docs/WEB.md)
says exactly what is real and what is design.

## Install

```sh
go install github.com/LaPingvino/inquire@latest
```

## A document

`report.dj`, a single file with its other layers as front matter:

```
+++
[meta]
title = "Pilot proposal"

[data]
client = "Acme Ltd"

[styles.paragraph.Lead]
based-on = "Body"
size = 14
italic = true
color = "#334488"
+++
# Proposal for {{data.client}} {#title}

{.Lead}
A short pilot of six weeks, with two teams and one question.

## Summary

{#summary-text}
We propose a pilot of _six weeks_ with *two* teams.[^cost]
{~~Ten~>Twelve~~}{author=Muse} people take part.{>>check with Ana<<}

[^cost]: Costs are in the appendix.
```

The same document as a folder (`report/content.dj`, `styles.toml`,
`layout.toml`, `data.toml`, `assets/`) or zipped (`report.inq`); the
front matter's tables move into the files and back as written (comments
and key order kept), so `.dj` → folder → `.dj` gives the same bytes:

```sh
inquire new report/                    # a fresh bundle (styles.toml with the common settings commented)
inquire new --template report.dj       # a starter with a lead paragraph, a footnote, a quote with its source
inquire convert report.dj report/      # split into a bundle folder
inquire convert report/ report.inq     # zip it
inquire convert report.inq report.dj   # back to one file
```

## Reading and editing by address

Every block has an address: its `#id`, an automatic one for headings
(`#summary`), or its place: `#summary/2` (the second block after that
heading), `#/5` (the fifth from the top). The `#` may be left out, which
saves quoting it in a shell.

```sh
inquire outline report.dj              # every block, its address, style, first words
inquire get report.dj summary-text     # the block's source, exactly as written
inquire get report.dj summary --section  # a heading with its whole section (--depth N: N levels down)
echo 'We propose a pilot of *eight* weeks.' | inquire set report.dj summary-text --dryrun
echo 'We propose a pilot of *eight* weeks.' | inquire set report.dj summary-text
inquire insert report.dj --after summary-text < more.dj   # --pin: new blocks get ids
inquire delete report.dj summary/3
inquire id report.dj summary/2 budget  # pin an id on a block reached by place
inquire apply report.dj edits.toml     # a batch of steps, all or none
inquire accept report.dj c3 ins-3fa91b # settle tracked changes by id (outline shows them)
inquire reject report.dj --all
```

A batch is a TOML (or JSON) list of steps; if one fails, nothing is
written and the error names the step:

```toml
[[step]]
op = "set"
at = "#summary-text"
text = "We propose a pilot of *eight* weeks."

[[step]]
op = "insert"
after = "#summary-text"
text = "{#risk}\nThe main risk is the timeline."

[[step]]
op = "accept"
ids = ["c3"]
```

Every edit prints what it did to the addresses: the blocks it wrote
(`written #summary/2`), removed, and those whose place moved
(`moved #summary/3 → #summary/4`), and warns on stderr when it was given a
positional address (`#summary/3`), which names another block once blocks
before it move. `insert --pin` gives the new blocks ids made from their
text. `outline --json` has each block's whole text in `full_text`.

Tracked changes (`{++…++}`, `{--…--}`, `{~~old~>new~~}`, comments) are
listed under their block by `outline`, each with an id: its own `{#id}`
if it has one, else one made from its text (`ins-3fa91b`) that other
edits leave alone.

`set` replaces the bytes of that block and nothing else, and keeps its
style and id unless the new text gives its own. `--dryrun` prints the
unified diff it would make. Every command takes `--json`:

```sh
$ inquire get report.dj nope --json
{
  "ok": false,
  "error": { "code": "not_found", "message": "not_found: no block #nope" }
}
```

### Trees: paths and the s-expression form

Djot is for writing; a nested structure (a sublist, a table in a frame)
is spelled there by conventions. The `.inqs` form says the tree as a
tree, an exact dump of the model (docs/DESIGN.md §3.8), and a path
reaches into it: an id or `/`, then indexes from 1 (or ids) down the
nesting, a table's row and cell last.

```sh
inquire get report.dj steps/1/2 --inqs     # the list #steps, its first item, that item's second block
inquire outline report.dj --inqs           # the whole document as a tree
echo '(list :ordered true :number "i" (item (para "rye")))' | inquire set report.dj steps/1/2 --inqs
inquire convert report.docx report.inqs    # the whole bundle in one text: layers, passthrough, pictures
```

```inqs
(inqs
  (meta :title "Pilot")
  (doc
    (heading :level 1 "Pilot")
    (list :marker "-"
      (item
        (para "Mix.")
        (list :ordered true :start 1 :marker "." :number "a"
          (item (para "flour"))
          (item (para "water"))))
      (item (para "Bake.")))))
```

A zipped `.inq` holds the same as `content.inqs`, its pictures beside
it; a folder stays Djot and TOML for editing by hand.

## Checking and comparing

```sh
inquire check report.dj    # duplicate ids, unknown styles, missing pictures, unknown
                           # fields, broken #links, notes, unknown citations, overflow
                           # (a full slide or a running foot too long: not page breaks)
inquire check --profile layout guide.dj  # and how the pages broke: headings and table headers
                           # stranded, captions apart from tables, widows, sparse pages (pages, boxes)
inquire test guide.dj      # golden assertions from guide.test.toml: page count, text on pages,
                           # no empty pages, margins, no check codes of a severity (CI)
inquire styles report.dj   # resolved styles (after based-on) and where they are used
inquire diff old.dj new.dj # block-level changes keyed by id: changed, added, removed, moved
```

## Rendering

```sh
inquire render report.dj                  # report.pdf
inquire render report.dj --final          # tracked changes accepted, comments left out
inquire render report.dj --png 1          # page 1 as report-1.png, to look at the layout
inquire render report.dj --png 2 --scale 2 -o page2.png
inquire render report.dj --report         # what each page starts with, how full it is
inquire render program.dj --fit 1         # exit 1 if it takes more than one page, saying by how much
```

`--fit` never shrinks anything; it says what to cut: `does not fit on 1
page: it takes 2; the 1 page past it holds 107pt ≈ 7.5 lines of text, the
first 1 page has 43pt ≈ 3.0 lines free; cut about 5–8 lines to fit`.

The PDF is laid out by InQuire's typesetter (`typeset`) in the document's fonts where
the computer has them (or a metric-compatible stand-in: Liberation
Sans/Arimo for Arial, Liberation Serif/Tinos for Times New Roman, …;
a variable font at the weight asked, a Type 1 font converted),
else Noto Sans; a character none of them has from the computer's outline
fonts (no colour emoji), `glyph_missing` when none has it: each paragraph in the look its style resolves to, footnotes at the page foot,
tracked insertions underlined and deletions struck through. With a
`layout.toml`, text flows through the master pages' frames:

```toml
[page]
paper = "a5"

[[master.Default.frames]]
name = "left"
x = "1cm"
y = "1.5cm"
w = "6cm"
h = "17cm"
flow = "main"

[[master.Default.frames]]
name = "right"
x = "7.8cm"
y = "1.5cm"
w = "6cm"
h = "17cm"
flow = "main"

[[master.Default.frames]]
name = "foot"
x = "1cm"
y = "19.6cm"
w = "12.8cm"
h = "0.6cm"
text = "{{title}} — {{page}}/{{pages}}"
style = "Footer"
```

Frames a word processor anchors — an ODT `draw:frame`, a DOCX text box
or anchored picture — import as `[[frames]]` (place, size, anchor, wrap,
z-order, fill, border) with their content as a block named `frame=…`,
and the PDF/PNG puts them on the page with the text wrapping around
them; `[page] columns = 3` sets text in columns:

```toml
[page]
columns = 3
column-gap = "0.2cm"

[[frames]]
name = "Sidebar"
anchor = "page"
page = 1
x = "13.5cm"
y = "6.9cm"
w = "5.5cm"
h = "19.3cm"
wrap = "left"
background = "#e4f2f4"
```

```djot
::: {#Sidebar frame=Sidebar}
Councillors …
:::
```

What an office document formats by hand over its styles — a paragraph's
size, colour, line height or tab stops, a span's font — imports as
attributes with the styles.toml keys, and goes back as the document's
own automatic style (ODT) or properties (DOCX):

```djot
{.Header size=10pt color="#ffffff" line-height="at-least 12pt" tabs="8.5cm center; 17cm right"}
Volume 3	Issue 2	May
```

Tables whose cells hold more than a line (several paragraphs, photos,
merged cells, shaded or bordered cells) are grid tables, nested divs
that ODT and DOCX read and write and the PDF lays out:

```djot
::: {table=grid columns="1.5cm 3.5cm"}
::: {table=row height=1.65cm}
::: {table=cell background="#e4f2f4" border-bottom="1pt #469fbe"}
![](assets/ana.png){width=1.4cm}
:::

::: {table=cell}
Ana Example

(chair)
:::
:::
:::
```

## Citations, sources, languages

```
+++
[meta]
lang = "pt-PT"
bibliography = "refs.bib"      # BibTeX or CSL-JSON beside the document (optional)

[data.references.reis1950]     # or works written in the document itself
author = ["Reis, Tomas", "Lopes, Ana"]
title = "Sayings of the Harbour"
year = 1950
+++
O pão partido em conjunto é o tratado mais antigo [@reis1950, p. 14].

{lang=en source="Ines Varela, The Lamp and the Road, ch. 2"}
> Let every house keep one lamp burning toward the road.
```

PDF, DOCX, ODT, HTML and EPUB get the citations in the style (meta's
`csl`: `apa`, `ieee`, …; by default an author-date style) and a
bibliography; Markdown and LaTeX keep `[@key]`/`\cite` and list the works
too. A quote's `source` stands under it (style `Attribution`), kept on the
page with the quote's last lines. `lang=` marks a block's language for
screen readers and office suites (PDF `/Lang`, DOCX `w:lang`, ODT
`fo:language`, HTML `lang`). `check` warns of unknown keys.

## Slides

A presentation is the same format with `kind = "slides"`: headings at the
slide level start slides (pandoc's rule), `---` breaks, `::: notes` for
speaker notes, `{.incremental}` lists and `. . .` pauses, `::: columns`,
`{master=Title}` to pick a master from `layout.toml` (16:9 Title,
Section and Content masters by default).

```sh
inquire new --slides talk.dj
inquire render talk.dj --png 2          # slide 2 as a picture
inquire convert talk.dj talk.pptx       # also .odp, .tex (Beamer), .pdf
inquire convert slides.md talk.dj       # Markdown slides (pandoc/Marp conventions)
inquire convert talk.tex talk.dj        # Beamer in (the common subset)
```

Documents and slides convert into each other, keeping ids, so an edit on
one side can be carried to the other:

```sh
inquire convert --to slides report.dj deck.dj --dryrun   # which block goes to which slide
inquire convert --to slides report.dj deck.dj
inquire convert --to doc deck.dj report-again.dj
inquire diff report.dj report-again.dj                    # nothing, if nothing was edited
```

## Markdown, the twin

A `.md` is the same document as a `.dj`, spelled in Markdown (pandoc's
extensions plus attribute lines, CriticMarkup and `{{fields}}`): every
command reads it and edits it in place, so any text editor plus InQuire
is a setup. The two convert both ways without loss: the same blocks
read back, in InQuire's canonical spelling. Text that could read as a
mark comes back escaped (`5 \* 3`); a bracket only where it would read
as a link, span, note, citation, reference or task box (`\[a\](b)` as
text, a pair split by emphasis), so `**[Decided]:**` stays as it is.

```sh
inquire convert notes.md                 # notes.dj beside it (and back)
inquire watch notes.md -o notes.pdf      # render on every save
inquire preview notes.md                 # http://127.0.0.1:…/ reloads on save
```

The differences, in short (the full table is in DESIGN.md §3.7):

| `.dj` | `.md` |
|---|---|
| `_emph_` | `*emph*` |
| `*strong*` | `**strong**` |
| `{-struck-}` | `~~struck~~` |
| `` `$x$`{=latex} `` | `$x$` |
| `` `<b>`{=html} `` | `<b>` |
| `+++` TOML front matter | `+++` TOML, or `---` YAML |

Everything else (`{#id .Style}`, `::: divs`, footnotes, tables,
CriticMarkup, fields) is written the same. `inquire check` warns when a
file uses the other dialect's spelling. Programs (Accolade) use package
`twin`: `twin.ToMarkdown`, `twin.ToDjot`, `twin.Render`.

## Other formats

`inquire convert IN OUT` picks the formats by extension (`inquire help
formats` lists them; `--show-changes` keeps tracked changes and comments
visible instead of accepting them):

| Format | In | Out |
|---|---|---|
| `.dj`, bundle folder, `.inq` | yes | yes |
| `.docx`, `.odt` | yes, keeping what does not map (passthrough) | yes |
| `.pptx`, `.odp` | yes, with passthrough | yes |
| `.tex` | Beamer | Beamer for slides, else an article |
| `.md` | yes, the twin of `.dj` | yes, the twin; `--portable` for GitHub/pandoc |
| `.rtf` | yes | yes |
| `.doc` (Word 97–2003) | yes | yes |
| `.epub`, `.fb2`, `.html` | yes | yes |
| `.sla`, `.sla.gz` (Scribus 1.6) | yes: frames, linked chains as one flow, masters, styles, pictures; the rest kept (passthrough) | yes |
| `.sil` (SILE; `.xml` in SILE's XML form) | yes: what maps onto the model, other commands kept as SILE source | yes, for `sile` to typeset (frames, masters, notes, tables) |
| `.txt` | — | yes: the text, links' addresses after them, notes numbered at the end |
| `.brf` | — | yes: a braille book (grade 1: en, nl, cs, eo, de, fr, es, pt, ja-tenji; `--braille-lang/--braille-grade/--cells/--lines`, docs/BRAILLE.md) |
| `.pdf` | yes: a tagged PDF by its structure (InQuire's own, accessible ones), another by how it looks (headings, paragraphs, lists, columns; page numbers and running heads dropped) | yes (render) |
| `.png` (render) | — | yes |

The same table is a Go package, `formats`, for programs that would
otherwise run pandoc or Calibre:

```go
b, err := formats.ReadFile("client.doc", formats.Options{})
err = formats.WriteFile(b, "client.md", formats.Options{Portable: true}) // plain Markdown, pictures beside it (without Portable: the twin)

f, _ := formats.Lookup("rtf") // by name, extension or MIME type
err = f.Write(b, w, formats.Options{WriteAsset: save})
```

A DOCX or ODT imported and exported again without edits comes back with
every part byte for byte the same; an edited paragraph changes that
paragraph only, keeping its paragraph and first run's formatting, and
the rest of the client's file (headers, numbering, content controls, its
styles.xml) stays; a frame's text edited changes only the text inside
that frame (in a DOCX text box both its copies). Fields, bookmarks or drawings *inside* an edited
paragraph are not kept yet: `inquire check` warns (`passthrough_lost`)
before you export.

```sh
inquire convert client.docx work/
echo 'The revised sentence.' | inquire set work/ p12
inquire convert work/ client-edited.docx
```

A PPTX or ODP deck comes in the same way: a slide a `## Title {#s3}`
heading (or an `{#s3}` break when it has no title), its text as
paragraphs and lists (`#s3-1`, `#s3-2`, …), pictures, tables, `::: notes`,
its layouts as `layout.toml` masters, and charts, groups and the like as
passthrough lines. Exported again, unchanged slides are copied byte for
byte, an edited paragraph changes that paragraph only, and slides can be
added, deleted and reordered (DESIGN.md §9.5).

```sh
inquire convert talk.pptx deck/
echo 'A sharper point.' | inquire set deck/ s3-2
inquire convert deck/ talk-edited.pptx
```

## Pouring text into a sample, mail merge

A gallery template or a client's layout holds filler: Lorem Ipsum,
"Click here to enter text", content controls, a grey picture.
`inquire slots` finds it and says what each place is for and how much
fits; `inquire merge` pours a text into it, keeping everything else of
the sample byte for byte, and says what went where and what did not fit
(docs/TEMPLATES.md):

```sh
inquire slots workbook-template.docx               # p4 body grows ~10 words a line; Sidebar-p1 holds ~50 words…
inquire merge lesson.md --like workbook-template.docx -o lesson.docx --dryrun   # the report, nothing written
inquire convert lesson.md lesson.docx --like workbook-template.docx
inquire merge --like certificate.docx --data names.csv -o "cert-{{name}}.docx"  # mail merge: a file a row
inquire merge reference.pdf --like template.docx --by place -o filled.docx      # each slot the PDF's text where it stands
```

`{{title}}`, `{{data.name}}`, `{{#if x}}…{{/if}}`, Word's MERGEFIELDs and
content controls tagged with a field name are filled in the body,
headers and footers; `--slots map.toml` gives a slot its text by hand.
DOCX, ODT and PPTX samples (a `.dotx`, `.ott` or `.potx` too).

## Translating

A book's text goes out as XLIFF 2.1 for a translator's tool and comes
back into the same layout:

```sh
inquire convert workbook.docx workbook.xlf --target-lang nl
inquire merge workbook.xlf --like workbook.docx -o werkboek.docx   # what was translated, what was left
inquire check workbook.xlf --glossary terms.toml                   # terms the translation must use
```

Inline formatting goes as protected placeholders; quotations with a
source are marked not to translate, with a note to use their authorised
translation; each translated paragraph keeps its look and gets its
language. With `--by place` (docs/TEMPLATES.md), `merge` fills a
template's slots from a PDF of the same layout first.

## Status

In daily use for books, magazines and prayer books: the format, the
commands, PDF/PNG (streaming for long books), DOCX/ODT/PPTX/ODP both
ways with passthrough, slides, batch edits and tracked changes,
documents↔slides, EPUB/FB2/HTML/RTF/Markdown both ways, man pages
both ways, braille out, press colour (parametric FOGRA39/FOGRA47 —
labelled as a model, not a measured ICC profile or a PDF/X claim),
the houses registry, PDF import with tompouce OCR structure, and the
format registry as a Go API. DESIGN.md's **[done]**/**[designed]**
markers say what is built and what is not yet (the GUI, LaTeX articles
in, AZW3/MOBI, real updatable data fields). PPTX/ODP output is checked
structurally and by its own tests; no office suite was available to
open it.

## Licence

MIT (see LICENSE).

pdfread's built-in OCR engine is tompouce
(github.com/LaPingvino/tompouce), Apache-2.0; see NOTICE for its
credits and docs/OCR.md for how the engines are chosen. InQuire
embeds no trained OCR model.

Some test fixtures are built from OpenStreetMap data (the municipalities in
`testdata/diagrams/maps/aml-municipalities.geojson`, with `aml-zones.toml` taken from InqWire's
`maplang/testdata/areas`; the files' headers say so). That data is © OpenStreetMap contributors,
available under the Open Database Licence (ODbL 1.0,
<https://opendatacommons.org/licenses/odbl/>), not under MIT.
