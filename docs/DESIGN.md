# InQuire — design

InQuire is a command-line document and presentation suite for assistants
(Muse, Claude) and the people they work with: what Lexington is for
screenplays, InQuire is for documents and slides. A quire is a gathering
of pages; the commands query and change a document by address, hence the
name.

The source of truth is a small set of plain-text files a model can read,
diff and edit with confidence. Office files (DOCX, ODT, PPTX, ODP) are
import/export formats, and a client's file survives an edit through
InQuire without being flattened.

Status markers: **[done]** is implemented and tested in this repository,
**[designed]** is specified here and not yet built.

## 1. Principles

1. **Text first.** Every layer is plain text a model reads without tools:
   Djot-style content, TOML styles, TOML layout, TOML data.
2. **Addresses, not positions.** Any block can carry a stable `{#id}`;
   commands take `#id`. An edit through `set #id` changes the bytes of
   that block and nothing else (byte-range splicing, never reformatting
   the whole file).
3. **Round trip is byte-exact.** Parsing and writing back an unedited
   content file gives the same bytes. Importing an office file and
   exporting it unedited gives the same parts (§7).
4. **One content model** for documents and slides; the difference is
   where blocks break and which layout they fall into. Every reader
   builds it and every writer starts from it, through the formats
   registry (`formats`); there is no second document model beside it
   (§8.0).
5. **Pure Go**, no LibreOffice, Word, Python or display. Pandoc is an
   optional second reader in tests only.
6. **The engine is InQuire's own.** The general document engine that
   grew in Lexington lives here (`typeset` for laying pages out, `canvas`
   for drawing, shaping and rasterising, `pdfw` the PDF writer, `images`,
   `cite`, `syntax`); the faces are the host's, registered
   (hostfonts for the command line: Noto Sans, Courier Badi, script
   subsets — core embeds no font, so a browser host carries only the
   faces it fetches, per script); Lexington's
   screenplay support builds on it, and InQuire never imports Lexington
   (`imports_test.go`).
7. **Lose data only when there is no other way, and then gracefully.**
   When a target format can't say something, try in this order:
   1. its native equivalent;
   2. an expansion into what it can say (an extra section, a field, a
      table, fixed text), with the intention kept beside it (a custom
      part, an extension, a passthrough id) so reading it back restores
      the original;
   3. a visual stand-in (the thing drawn as a picture, or written as
      text), again with the original kept where the format has room;
   4. leaving it out — only when the format has no room for anything, and
      then said: in the format's `Lossy` list, in `convert`'s report, and
      in the corpus with the reason. "Not written yet" is a bug to fix,
      not a reason; a `known` corpus line must say why no other way exists.

## 2. The bundle

A document is one of these shapes; all load to the same model.

```
report/                    folder bundle, for editing by hand
  content.dj               layer 1: text (required)
  styles.toml              layer 2: styles (optional)
  layout.toml              layer 3: pages, frames, slide masters (optional)
  data.toml                values for {{fields}} (optional)
  assets/                  pictures and other files the text names
  passthrough/             what an import could not map (§7), by id

report.inq                 zipped: content.inqs (the whole bundle as one
                           s-expression, §3.8) and the files beside it
                           (assets/…, passthrough/…), as DOCX keeps XML

report.inqs                one text: the whole bundle as an s-expression,
                           its files embedded (base64) at the end

report.dj                  single file: the content with TOML front matter
```

The folder and `.dj` are the writing surfaces: Djot and TOML, spelled as
written. `.inq` and `.inqs` hold the model itself (§3.8): the document
as a tree, meta, data, styles, layout and every file (pictures, the
passthrough of an office file's parts), so `.docx → .inqs → .docx` and
`.inq ↔ .inqs ↔ folder` lose nothing **[done]**. They keep the values,
not the TOML's spelling: a comment in a folder's `styles.toml` stays in
the folder and the `.dj`, and is not in a `.inq` made from them. An
`.inq` written before content.inqs (content.dj and TOML layers in the
zip) still reads, and is written in the new layout; `inquire convert
old.inq new.inq` upgrades one. The bundle keeps no history of versions,
so there is no `(history …)` part to write; when it does, it goes at the
end, after the assets.

A single file carries the other layers in front matter between `+++`
lines, each layer a TOML table:

```
+++
[meta]
title = "Quarterly report"
kind = "document"          # or "slides"

[data]
quarter = "Q3"

[styles.paragraph.Lead]
based-on = "Body"
size = 13
italic = true
+++
# Report for {{data.quarter}} {#top}

{.Lead}
This quarter we ...
```

`inquire convert report.dj report/` splits a single file into a bundle and
`inquire convert report/ report.dj` joins it again. **[done]**

Splitting and joining move the tables' text; they never decode and
encode it again **[done]**. `[styles.paragraph.Lead]` in the front matter
is `[paragraph.Lead]` in `styles.toml` (`[layout.…]` the same in
`layout.toml`), `[data]`'s keys are `data.toml`'s top level, `[data.x]`
its `[x]`, and `[meta]` stays `[meta]` in `data.toml` (after the data's
own keys, as TOML wants). Only the header lines are rewritten; comments
(a comment right above a table goes with it), key order, blank lines and
formatting stay as written. Joining writes the tables in the order meta,
data, styles, layout, so a single file written in that order comes back
byte for byte from a bundle, and a style edited in `styles.toml` changes
only its own table in the joined file. A table whose values the model
changed (meta's `kind` after `convert --to slides`) is the one encoded
again. Front matter the move cannot follow (keys outside any table, a
table of no layer) falls back to encoding the values.

A single file's front matter (and a `content.dj`'s own) is written back
byte for byte while the metadata is what it said when read. When the
model's metadata changed (a merged translation's title and `lang`), only
the changed keys' lines are written again where they stand, a trailing
comment kept; a key it lacked is added at the end of `[meta]` (made when
there is none, or the whole front matter when there was none); in `---`
YAML the top-level key's line. A value that spans lines is the one case
that falls back to encoding the values **[done]**.

`meta` (in front matter, or `[meta]` at the top of `data.toml` in a
bundle) holds `title`, `author`, `date`, `lang`, `kind` (`document` or
`slides`), `paper` (`a4`, `letter`, `a5`, or `W×H` with units:
`16cm×9cm`, `13.333in×7.5in`), for citations `bibliography` and
`csl` (§3.5), and `diagram-style`, the house style sheet of its diagrams
(docs/DIAGRAMS.md). In front matter these keys may also stand outside any
table (`title = "…"` before the first table, Hugo's way and the YAML
twin's): they are metadata all the same, `[meta]`'s value first where
both are given, and any other key there is a field (`{{data.key}}`), as
in YAML. They are never dropped unread **[done]**.

## 3. Layer 1: content (`content.dj`)

The text is Djot-style: Markdown's readable shapes with Djot's regular
attribute syntax. Only the subset below is defined; anything else is
plain text.

### 3.1 Blocks

| Text | Block | Notes |
|---|---|---|
| `# Title` … `###### Title` | heading 1–6 | gets an automatic id (§3.4) |
| text lines | paragraph | ends at a blank line |
| `- item`, `* item`, `+ item` | bullet list | nested by indentation; `{bullet="➢"}` over it keeps a bullet of its own (`bullet-font=` when the glyph needs a symbol font) |
| `1. item`, `1) item`, `(1) item` | numbered list | as in Djot, `a.` `A)` `i.` `(I)` are lettered and roman lists (an ambiguous mark reads roman unless the next marks say letters; `{number=a}` settles it), and a change of mark starts a new list. **The marker rule** (a deviation from Djot, which reads only a list's first number): at one level, a mark that does not go on from the one before it starts a new list, so every list reads the numbers it is written with: `1. 2.`, a blank line, `4.` are two lists, the second from 4; `a. b.`, a blank line, `i. ii.` a lettered list and a roman one, nothing retyped; `1. 2.`, a blank line, `3.` one loose list; `1. 1. 1.` one list (every item repeating the first number is that way of writing one); content indented under an item never splits a list. Two lists side by side that would read as one are written with `{% a new list %}` between them, so a written `.dj` always reads back the same; lettered and roman marks never interrupt a paragraph, and in a list item any mark starts a sublist |
| `> text` | quote | holds blocks |
| ```` ``` lang ```` … ```` ``` ```` | code block | text as is |
| `\| a \| b \|` + `\|---\|---\|` | table | first row the header; `:--:` aligns |
| `::: {table=grid}` > `{table=row}` > `{table=cell}` | grid table | cells that hold blocks (§3.3) |
| `* * *` or `---` | thematic break | in slides: a slide break (§9) |
| `__________` (underscores only, three or more) | writing line | text, not a break (as in Djot, whose breaks are `*` and `-` only; CommonMark's `___` break holds in `.md`): a paragraph of underscores, the line a form or planner leaves to write on. It keeps its length, as many underscores as written, and its paragraph's alignment; one longer than its line is set in one line exactly the measure wide, its underscores closer together and none dropped. ODT and DOCX get the letter spacing InQuire's laying out finds for that (a writing line's negative spacing is dropped again on reading back, as it is worked out anew); LibreOffice draws no spacing tighter than a sixth of the size, so a line more than about one and a half measures long breaks there, and `convert` says so |
| `::: Name` … `:::` | div | a named container: `::: notes`, `::: columns`, any style |
| `::: toc` … `:::` | table of contents | filled from the headings where it is laid out (§3.10) |
| `[^n]: text` | footnote | indented lines continue it |
| `{=raw #id}` | passthrough block | an opaque piece kept from an import (§7) |

### 3.2 Inline

| Text | Meaning |
|---|---|
| `_emphasis_` | italic |
| `*strong*` | bold (Markdown's `**x**` is also read as bold) |
| `` `code` `` | code |
| `~sub~`, `^sup^` | sub- and superscript |
| `[text](url)` | link; `(#id)` links inside the document |
| `![alt](assets/p.png)` | picture |
| `[text]{.Name}` | a character style on a span |
| `[^n]` | footnote reference |
| `{{data.key}}` | field: replaced by `data.toml`'s value when rendered, kept as a field in DOCX/ODT |
| `{{page}}`, `{{pages}}`, `{{date}}`, `{{title}}` | built-in fields |
| `{{barcode:5901234123457}}` | barcode field **[done]**: EAN-13/UPC-A/EAN-8 by digit count or named kind (`ean13`, `upc`, `ean8`; the check digit made when omitted, a wrong one check's `barcode_invalid`), else Code 128 subset B; package `barcode` encodes the modules, render draws them as a picture (the value its caption and alt text), HTML/EPUB inline SVG; DOCX/ODT/Scribus write the field itself, said in their loss lists |
| `{++inserted++}` | tracked insertion |
| `{--deleted--}` | tracked deletion |
| `{~~old~>new~~}` | tracked substitution (a deletion and an insertion) |
| `{==marked==}{>>comment<<}` | comment anchored on a range |
| `{>>comment<<}` | comment at a point |
| `\` + newline | hard line break |

CriticMarkup may carry its author and date as attributes right after it:
`{++new text++}{author="Muse" date=2026-12-09}`. In DOCX they become
`w:ins`/`w:del`/`w:comment`; in ODT `text:tracked-changes` and
`office:annotation`; in PDF insertions are underlined, deletions struck
and comments are shown inline in brackets with their author (margin
notes **[designed]**), or all are settled with `--final`, which accepts
every change and leaves comments out.

**Change ids [done].** Every change and comment has an id, shown by
`outline` (under its block) and `get` (on stderr, and in `--json`;
`get DOC ID` prints a change's own markup). An explicit id in the
attribute block right after it wins: `{~~ten~>twelve~~}{#c3}`. Otherwise
the id is the kind and the first six hex digits of the SHA-256 of the
change's own bytes (with its attributes): `ins-3fa91b`, `del-…`,
`sub-…`, `com-…`; the same change written twice gets `-2`, `-3` in
document order. A hash of its own bytes was chosen over the block's id
plus an ordinal because the ordinal shifts whenever an earlier change in
the same block is settled, and the block's address shifts when blocks
are inserted: a reviewer accepting changes one by one would see the
remaining ids move. A hashed id moves only when the change itself is
edited, which makes it a different change. `inquire accept DOC ID...` and
`reject` settle those changes, all or none (an unknown id writes
nothing), replacing only the change's own bytes: accept keeps an
insertion's text, drops a deletion's, takes a substitution's new text;
reject the reverse; a comment (with the range it is on) is removed
either way, its range's text kept. Where a change leaves nothing, one of
the two spaces around it goes. `--all` settles every change; accepting
all gives the text `--final` renders. Changes in code are text, not
changes.

### 3.3 Attributes

An attribute block `{…}` gives a block or a span its style, id and
key/value pairs:

```
{.Warning #budget-note keep-with-next=true}
The budget assumes the grant is renewed.

The [grant]{.Term #grant-word} runs until 2027.
```

* `.Name` names a paragraph style (on a block) or a character style (on a
  span). The first class is the style; more classes are kept but only the
  first maps to office styles.
* `#id` is the stable address: letters, digits, `-`, `_`, `.`; unique in
  the document.
* `key=value` or `key="value"` are kept as properties. Known keys:
  `keep-with-next`, `page-break-before`, `frame` (the frame a block goes
  into, §5), `slide` and `notes` (§10), `lang` (§3.5), `source` and
  `source-lang` (on a quote, §3.5), `author`/`date` (on CriticMarkup),
  `width` (pictures), `linked=true` (a picture linked, not embedded:
  its file stays beside the document; read from a word processor's
  linked picture, DOCX `r:link`, ODT/ODP `xlink:href` outside the
  package, PPTX `r:link`, and written back as a link by the formats
  that can link, though the bundle holds the file's bytes to draw it).
* **Direct formatting** is the styles.toml keys as attributes, over the
  block's or span's style: on a paragraph `font size bold italic
  underline strike color background align space-before space-after
  indent-left indent-right indent-first line-height tabs tab-distance`,
  on a span `font size underline color background` (bold and italic are
  `*`/`_`). Office imports put a paragraph's automatic style (ODT) or
  `w:pPr`/`w:rPr` (DOCX) here, what differs from its named style only:
  `{.Header size=10pt color="#ffffff" tabs="8.5cm center; 17cm right"}`,
  `[small print]{font=Arial size=8pt}`. Writers give an edited or new
  paragraph an automatic style (ODT) or its own properties (DOCX) for
  them; an unedited one keeps its source bytes.
* `[]{frame=Name}`, an empty span, is where a paragraph sets a frame
  anchored as a character (§5.0): in its line, pushed by its tabs.
* **Simple tables** (pipe tables) take `{.Style columns="3cm 30% 1* auto"
  keep-together=true keep-with-next=true}` on the line above: a table
  style (else `Table`), the columns' widths (a length, a share of the
  text's width, a weight of what is left, or `auto`: as wide as its text
  needs), and keeps. In a `.md` file a pipe table's delimiter row says
  the widths as pandoc reads it: when a line of the table is longer than
  72 characters and its dashes are not all `---`, each column's dashes
  (colons counted) are its weight (`|----------|:----------------------|`:
  `columns="10* 24*"`); a columns attribute over the table wins, and the
  Markdown writer writes whole weights back as dashes (with no attribute
  line when the dashes say it). Djot's own tables take the attribute
  only. The PDF sets its cells in the body's paragraph style
  with the table style's text over it (font, size, colour, weight…), its
  padding (`padding`, 4pt by default), `border` (`none`: no rules) and
  `header-bold`; widths given are kept (asked wider than the text all
  together, set narrower in proportion), a cell's text wraps in its
  column, a word wider than its column is broken and said
  (`cell_overflow`); a row goes whole to the next page, the header row
  is kept with the first row under it and drawn again at the top of each
  page the table goes on to (DOCX `w:tblHeader`, ODT
  `table:table-header-rows`). `keep-together` (its own, or its table
  style's) keeps the rows on one page when they fit on one (taller than
  a page: split, its header repeated, said `keep_too_tall`); a heading
  before a table goes with its header and first row. DOCX: widths as
  `w:gridCol`/`w:tcW` with `w:tblLayout` fixed, keep-together as every
  row `w:cantSplit` and the paragraphs of all rows but the last
  `w:keepNext` (keep-with-next: the last row's too), read back from that
  pattern only (`w:cantSplit` alone is not a keep); a table style's keeps,
  which Word's cannot hold, as the custom property `inquire:keep:Style`,
  its padding as `w:tblCellMar`. ODT: widths as column styles, keeps as
  `style:may-break-between-rows="false"` and `fo:keep-with-next` on the
  table's (or its style's) `style:table-properties`, padding on each
  cell, the table style's padding and border also as
  `inquire:box:table:Style`. Even columns read back as none (any word
  processor's table is even by default); a share or a weight is written
  as the length it comes to on the page and reads back so.
* **Grid tables.** A table whose cells hold blocks (several paragraphs,
  pictures, merged cells, a look of their own), and an office table
  without a header row, is nested divs: `::: {table=grid columns="1.6cm
  3.5cm" header-rows=1 name=Board}`, rows `{table=row height=1.65cm}`
  (exact) or `min-height=…`, cells `{table=cell colspan=2 rowspan=2
  background="#e4f2f4" border="1pt #469fbe" border-bottom=none
  padding=0.1cm padding-left=… valign=middle}` holding the cell's
  blocks. ODT `table:table` and DOCX `w:tbl` read and write it (spans,
  covered cells, horizontal and vertical merges, row heights, cell
  borders, shading, padding, the table style: `::: TableGrid {table=grid}`,
  whose border rules the cells that have none of their own); a table
  nested in a cell is a grid in the cell's div; a table with a shaded
  cell is a grid, not a pipe table. Its header rows are kept with the
  row under them and drawn again on each page it goes on to, and its
  keeps are a simple table's. The PDF lays its rows out as tall as
  their tallest cell (or their height), a merged cell keeping its
  columns in the rows under it.
  For the passthrough a grid is one unit: unedited it keeps its bytes,
  edited the whole table is written anew. Formats without it get the
  cells' blocks in order.

A block's attributes stand on the line(s) directly above it; a span's
directly after it. A heading may carry them at its end:
`# Results {#results}`.

### 3.4 Addresses

`#id` names a block (or a span with an id). Headings without an explicit
id get one from their text (`# Market Size` → `#market-size`, made unique
with `-2`, `-3`). Other blocks can be reached by position under a heading,
`#market-size/2` (the second block after that heading), or from the top,
`#/5`. Positional addresses shift when blocks are inserted, so `inquire
id #market-size/2 budget` pins an explicit id onto that block. `outline`
lists every block with its address.

A **structural path** reaches into the tree, as the s-expression form
(§3.8) nests it **[done]**: segments after an id (or after `/`, from the
top), each an index into a block's children (a list's items, an item's
blocks, a quote's or div's) or the id of a block under it; in a table, a
row and then a cell. Every index counts from 1, as people count and as
the older positional forms always did. `steps/1/2` is the list
`#steps`, its first item, that item's second block (a sublist); `/3/1`
the third top-level block's first child; `prices/3/2` the table's third
row's second cell. One number after the top (`#/5`) is the fifth block,
and after a block without children (`#heading/2`) the second block after
it, as before; `0` is no index, and says so.
An item's text is its blocks (`get` gives them, `set` replaces
them, `insert` beside an item adds an item); a cell's is its inlines.
`get --inqs` and `outline --inqs` print the tree, `set --inqs` and
`insert --inqs` (`inqs = true` in `apply`) take one, so a whole list,
table or frame is replaced as a tree rather than as text written in the
right convention. An edit inside a block writes that top-level block
again and leaves the rest of the file as it was. A path with an index is
positional and warned of; one of ids only is not.

Because they shift, every edit says what it did to the addresses
**[done]**: `set`, `insert`, `delete` and `apply` print the blocks they
wrote (`written #summary/2`), removed, and the blocks after them whose
positional address moved (`moved #summary/3 → #summary/4`); in `--json`
as `effect: {written, removed, moved: [{from, to}]}`, and per step of
`apply` as `written`. An edit whose address was positional warns on
stderr (`warnings` in `--json`; `positional: true` on an `apply` step),
`id` excepted, whose purpose it is. `insert --pin` (`pin = true` on an
`apply` step) gives each new block without an id one made from its text,
as change ids are: its kind and six hex digits of the SHA-256 of its
source (`{#para-3fa91b}`), `-2`, `-3` when taken. It is a flag rather
than the default because insert otherwise writes the text it is given
byte for byte.

### 3.5 Citations, quote sources and languages **[done]**

**Citations** are pandoc's: `[@key]`, `[@key, p. 12]`, `[see @a; @b]`,
`[-@key]` (the author left out), and `@key` in the text (only when the
bibliography has that key, so an @ in other text stays text). The works
come from meta's `bibliography`, a BibTeX (`.bib`) or CSL-JSON (`.json`)
file beside the document (inside its folder: it is a file of the bundle,
and a single file's is read from beside it and written beside it), and
from works written in the document itself, a table each under
`[data.references]` with BibTeX's field names:

```toml
[meta]
bibliography = "refs.bib"   # optional
csl = "apa"                 # optional: a style of the cite package's, or a .csl file in the bundle

[data.references.reis1950]
type = "book"               # BibTeX's entry type; book when left out
author = ["Reis, Tomas", "Lopes, Ana"]
title = "Sayings of the Harbour"
publisher = "Tide Books"
year = 1950
```

The text keeps `[@key]` as written; the writers set them
(`biblio.View`, a copy, the document untouched): PDF, DOCX, ODT, HTML,
EPUB, FB2, RTF, PPTX and ODP get the citation in the style (`(Reis and
Lopes 1950)`; without `csl` the cite package's author-date style after
Chicago) and the bibliography of the works cited, in a `::: {#refs}`
div if the document has one, else at its end under a heading in its
language (`References`, `Referências`, …), each entry a paragraph in the
`Bibliography` style (a hanging indent). DOCX keeps them live for Word:
each bracketed citation is a `CITATION` field over its set text (`\p`
its page, `\m` each further work, `\n` with the author left out), the
bibliography a `BIBLIOGRAPHY` field over its entries, and the works a
`b:Sources` part (Word's Manage Sources), so Word updates them and a
DOCX read back gives `[@key]` and the `#refs` div again; an `@key` in
the text has no field of Word's and stays its set text. Markdown keeps `[@key]` and `@key` for
pandoc (`bibliography:` and `csl:` in its front matter) and adds the
same bibliography (run through `pandoc --citeproc` it would be listed
twice: drop one); LaTeX keeps them as `\cite` (an `@key` in the text
too) and adds a `thebibliography` of `\bibitem{key}`, so a stock
`pdflatex` resolves them, numbered. `check` warns of a key no work has (`unknown_citation`, with the near
key meant, also when the document has no bibliography at all), fails
on a bibliography file that is missing or unreadable, and helps
consolidate a hand-collected one: `duplicate_reference` (one work
twice under two keys, accents aside, or keys differing only in case),
`incomplete_reference` (a cited work with no title, author/publisher
or year) and `unused_reference` (works nothing cites, said once with
a count).

Legal and reference works cite by siglum with `csl = "legal-sigla"`
(also `legal`, `sigla`): `[@CPC, art. 123]` sets `(CPC, art. 123)`,
the siglum a work's `shorttitle` else its key, the locator as written
(`art.`, `§`, `n.º`…), and the bibliography lists the sigla
alphabetically, titles as written. A title's capitals are preserved
in a document whose language is not English (BibTeX titles are
sentence-cased for CSL only on the English assumption), or anywhere
with meta's `title-case = "preserve"` (`"sentence"` sentence-cases
regardless; a CSL style may also say `title-case="preserve"` on its
root, as legal-sigla does, and `text-case="sentence"` in a style
sentence-cases properly). Meta's `bibliography-title` names the
generated bibliography's heading (`"Diplomas citados"`; inside a
`::: {#refs}` div it is added unless the div already holds a heading,
so the list can live in the front matter under its own heading and
style) and `bibliography-entry-style` its entries' paragraph style
(default `Bibliography`).

**A quote's source** is an attribute of the quote, kept with it:

```
{source="Ines Varela, The Lamp and the Road, ch. 2" lang=en}
> Let every house keep one lamp burning toward the road.
```

Writers put it under the quote as its last paragraph, `— source`, in
the `Attribution` style (based on `Quote`: the quote's indent; set
`align = "right"` on it to put it at the quote's right edge), with the
quote's last paragraph kept with it (`keep-with-next`: in the PDF its
last two lines go to the next page with the source rather than leave
the source alone at a page's top; a quote of three lines or fewer goes
whole) and close under it. In DOCX the keep is `w:keepNext`; ODT does
not carry it yet. The source is in
the document's language, not the quote's, unless `source-lang=` says
another. The source may hold inline markup and a `[@key]` citation.

**Languages.** meta's `lang` is the document's; `lang=` on a block (a
BCP 47 tag: `en`, `pt-PT`) is that block's, and a container's (a quote,
a div, a list) holds for everything in it. Writers say it: the PDF's
catalogue `/Lang` and each structure element whose language differs
(`/Lang` on its `P`, `H1`, `L`, …; screen readers switch voice); DOCX
`w:lang` on the runs and the document's in `w:docDefaults`; ODT an
automatic paragraph style with `fo:language`/`fo:country` over the
paragraph's own, and the document's in the paragraphs' default style; HTML and EPUB `lang` and `xml:lang` on the element
(read back as `lang=`). Not affected, because InQuire does not produce
them: hyphenation (the line breaker does not hyphenate, §12) and quote
marks (a quote is a block, set off by its indent; the text's own
quotation marks are as typed). The CJK font fallback still follows the
document's language only.

### 3.6 Example

```
# Proposal {#title}

{.Subtitle}
For {{data.client}}, prepared {{date}}

## Summary {#summary}

{#summary-text}
We propose a pilot of _six weeks_ with *two* teams.[^cost]
{~~Ten~>Twelve~~} people take part.{>>check with Ana<<}{author="Muse"}

| Phase | Weeks |
|---|--:|
| Pilot | 6 |
| Review | 2 |

[^cost]: Costs are in the appendix.
```

### 3.7 The Markdown twin (`.md`) **[done]**

Everything a `.dj` says, a `.md` says too: the same blocks, spelled with
CommonMark and pandoc's extensions plus InQuire's own. A single `.md`
file, or `content.md` in a folder or zip, is a document like a `.dj`:
every command reads it, and the edits (`set`, `insert`, `delete`, `id`,
`apply`, `accept`, `reject`) splice only the touched block's bytes, so
any text editor plus InQuire is a working setup. The extension decides
the dialect, because the two read a lone `*x*` differently.

| Djot (`.dj`) | Markdown twin (`.md`) | Notes |
|---|---|---|
| `_x_`, `{_x_}` inside a word | `*x*` | `_x_` reads as emphasis in both |
| `*x*` | `**x**` | `**x**` reads as strong in both; `__x__` only in `.md` |
| `{-x-}` | `~~x~~` | both read both |
| `{_x_}`, `{*x*}`, `{-x-}` | the same | in `.md` only where CommonMark's flanking rules keep `*`, `**`, `~~` from opening or closing (`~~l[i]{.U}~~c`) |
| `` `$x$`{=latex} `` | `$x$`, `$$x$$` | math is raw LaTeX in the model, as the office readers keep it |
| `` `<b>`{=html} ``, ```` ```=html ```` | `<b>`, ```` ```{=html} ```` | an HTML block written elsewhere reads as raw HTML |
| autolinks are text | `<https://…>` is a link | the twin writes `[url](url)` |
| — | setext headings, indented code, `[text][ref]` with `[ref]: url` | read; written the canonical way |
| `+++` TOML front matter | the same, or `---` YAML | YAML: pandoc's keys (`title`, `author`…), `meta`, `data`, `styles`, `layout`; other keys are data |

The same in both: `{#id .Style key=val}` on headings, on the line over a
block and after an inline; `::: Name` divs; `[^n]` footnotes; pipe
tables (a table without a header row has an empty one in `.md`);
`^sup^`/`~sub~`; `[text]{.Style}`; CriticMarkup with ids; `{{fields}}`;
`{=fmt …}` passthrough lines; `. . .` pauses. `check` warns of a mark
spelled in the other dialect (`dialect_spelling`): Djot's `{-x-}`,
`{_x_}` or `{*x*}` in a `.md` where Markdown's marks would do; `**x**`, `__x__` or `~~x~~` in a `.dj`, and there a lone `*x*`
when the file spells bold the Markdown way (likely meant as italic). A
Markdown file with slide conventions and no `kind` is a deck, as pandoc
reads it.

`.md` → `.dj` → `.md` and `.dj` → `.md` → `.dj` give the same blocks
(tested over the fixtures and the corpus Markdown), and the same bytes
when the first text was in the canonical spelling.

**Brackets in text** are escaped only where a reader would take them
for markup (`syntax.MarkBrackets`, `syntax.ResolveBrackets`): the writer
marks each pair of brackets within one text (over its line ends, not
across emphasis or a link) and, the document written, writes a pair as
it is unless a `(`, `[` or `{` follows it (a link, a reference link, a
span), it opens with `^` or holds `@` (a note, a citation), a `^` stands
before it (pandoc's inline note), it is a nested pair's outer one at its
edges (`[[x]]`, a wiki link), it starts a line (after a list item's,
quote's or heading's marks) with `:` after it or as `[ ]`/`[x]` (a
definition, a task box), or its text is a label the document defines (a
shortcut reference link, Markdown passthrough's). A bracket without its
partner in the same text is escaped. So `**[Decided — 2026-12-10]:**`
goes through `.md` → `.dj` → `.md` as it is (handover 102: it came back
`**\[Decided …\]:**`); a random test over brackets among marks checks
that both writers' text reads back to the same blocks. pandoc reads the twin
as intended except the attribute lines over paragraphs (pandoc has
none; it shows them as text) and `+++` front matter; `inquire convert
--portable` writes Markdown for GitHub and pandoc instead (changes
accepted, styles and ids left out, fields filled in, YAML metadata).

Markdown is read by goldmark (CommonMark, GFM tables, strikethrough,
footnotes) with inline parsers for CriticMarkup, fields, `{-x-}` and
math, and a line pre-pass for fenced divs and pauses that keeps a map
back to the source, so each top-level block knows its bytes.

**For an editor in front of InQuire** (Accolade), package `twin` is the
whole API, text in and text or bytes out, wasm-safe:

```go
md, err := twin.ToMarkdown(djText)     // and twin.ToDjot(mdText), twin.Convert(text, from, to)
d := twin.DialectOf("notes.md")        // twin.Markdown
err = twin.Render(mdText, d, "pdf", w, twin.Options{ReadAsset: read}) // any registry format: "html", ".docx"…
problems, err := twin.Check(mdText, d)
b, err := twin.Open(mdText, d)         // the bundle, to go further
```

On the command line the same idea is `inquire watch FILE [-o out.pdf|.html]
[--png N]` (renders on every save, a line of report each time) and
`inquire preview FILE` (an HTML preview on localhost that reloads itself
on save); both poll the file, so they need no cgo and work on Windows.

### 3.8 The s-expression form (`.inqs`) **[done]**

Djot and Markdown are writing surfaces: a tree is spelled flat, by
conventions (indentation for a sublist, a marker style for its
numbering, a fence for a div, an attribute line for the block after
it), and a reader that builds a tree, a writer that spells it and a
parser that reads it back must agree on every one. Most bugs Muĉjo found
were trees encoded flat and decoded slightly wrong: sublists, content
controls in paragraphs, nested tables, frames anchored in paragraphs,
lists going on. The s-expression form says the tree as a tree, with no
convention of its own (package `sexpr`), beside Djot rather than
instead of it:

```inqs
; a comment runs to the end of the line
(inqs
  (meta :title "Pilot" :lang "en")
  (doc
    (heading :level 1 (@ :id "top") "Pilot")
    (list :ordered true :start 1 :marker "."
      (item
        (para "Mix " (emph "well") ".")
        (list :ordered true :start 1 :marker "." :number "a"
          (item (para "flour"))))
      (item (para "Bake.")))
    (table :align ("" "right") :header true
      (row (cell "Item") (cell "Cost"))
      (row (cell "Flour") (cell "2"))))
  (data :client "Acme")
  (styles :paragraph (map :Lead (map :based-on "Body" :size 13)))
  (assets
    (asset "assets/dot.png" :type "image/png"
      (base64
        "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9"
        "awAAAABJRU5ErkJggg=="))))
```

`(kind :key value child…)`: a list's first item is its kind, `:key
value` pairs its fields, the rest its children; strings are `"…"` with
Go's escapes, numbers bare, `true` and `false` symbols. A block's fields
(`:level`, `:ordered`, `:start`, `:marker`, `:number`, `:loose`, `:lang`,
`:text`, `:align`, `:header`, `:label`) come first, then its attributes
`(@ :id "x" :class "a" "key" "value")`, its inlines, its child blocks and
a table's rows. An inline is a string when it is plain text, else
`(emph …)`, `(link :url "…" …)`, `(code-span :text "…")` and so on; every
field is written for every kind when it is set and left out when it is
zero. The layers are their TOML values (`(map :key value …)`,
`(array …)`, `(datetime "…")`, TOML's dates without a zone kept as
such), the files last, each with its name and media type: embedded in a
single `.inqs`, by name and size in a zipped `.inq`, whose other entries
are the files. A Markdown bundle says `:dialect "markdown"`.

The writer is canonical: keys sorted where the model has no order, one
form for each tree, a list on one line when it fits in 100 columns and
holds no blocks (a paragraph always on one line, as its text is), else a
child to a line. Writing and reading back gives the same model, field
for field (`sexpr` tests every kind with every field set, and fails when
the model gains a field the form does not know).

A `.inqs` file and a zipped `.inq` (its `content.inqs`) have no Djot
source: their document is the tree they say, exactly, with nothing
normalised, and so is the document a reader builds (`Bundle.SetBlocks`).
Djot is the source only of a folder and a single `.dj` (or `.md`) file.
Such a bundle still keeps its tree written as Djot (`Content`), for the
commands that edit text: an edit reads back only the blocks whose text it
changed, and every other block stays the tree's own. Writing the tree as
Djot (a folder, a `.dj`, a `.md`) is where what Djot cannot hold is lost,
and `convert` says so, with the path (`Bundle.TextLoss`, principle 7);
any reader → `.inqs` → model gives the reader's tree back unchanged.

**The identity check.** The corpus (docs/CORPUS.md) checks every file,
by every reader, twice:

* `tree`: the document is the tree the reader built (`Bundle.Built`),
  exactly; and the tree its Djot reads back is that tree, but for the
  differences below. A difference is one structural path, not a dump:
  `doc/list[3]/item[1]/list[2]: :number "i" ≠ "a"` (counted
  from 1, as a path is).
* `bundle`: the bundle written as `.inqs` and as `.inq` and read back is
  the same bundle, with nothing normalised: document, meta, every layer,
  every file; written as a folder, its document is the one its Djot
  reads back, and the rest the same.

In the Djot comparison only (never for `.inqs`) a few differences are
let through, each a place Djot has no way to say something or no
writer could see it (`sexpr.Normalize`): text runs side
by side are one run; a soft break right after a hard break is none;
line breaks at a block's end, spaces at its start and end, and a
paragraph left with nothing in it are none; an alignment that leaves
every column as it is, is none; a list with an item of more than one
block is loose (Djot's definition), and one of one item of one block
tight; a line break in a heading or a table cell is a space (they are
one line in Djot); a list with no items is none; a code block's text
ends with one line end; adjacent emphasis, strong, sub, superscript or
code of one kind without attributes are one (`^a^^b^` is `^ab^`). What the check
found when it was built, each fixed with a test: a hard break and a
line end that split a paragraph; a break at a paragraph's end, in a
heading or in a cell written as a stray `\`; emphasis in emphasis
written `__x__`; a table's alignment without a header row left out; a
comment and its reply on the same words (`{=={==x==}==}`) closed early;
`*\* x*` closed at the escaped star; a `_` in a link's address closing
the emphasis around the link; a cell or a paragraph of a no-break space
read as empty; code in a footnote losing its indentation; a class that
is no name (CSS in a class attribute) not read back; a link's address
with a space losing its backslashes (`..\..\Dip, Caesar.doc`), or with
a `]` closing the span around it; emphasis inside emphasis closing
early; a code span with a space at both edges losing them; an escaped
backtick in a table cell opening a code span over the next `|`; a
`<pre>`'s CRLF line ends and an `alt`'s line indentation, which Djot
cannot hold; and an `<li>`'s attributes moving to its paragraph (or,
with an id of its own, to a div around its blocks). Known: a tab at the start
of a line of text, which Djot strips and cannot escape.

### 3.9 Named lists and counters **[done]**

A list can have a name, `{list=steps}`: its identity. A later list of
the same name goes on with its numbering wherever it stands, past
paragraphs, tables, headings between:

```
{list=steps}
1. Mix.
2. Stir.

Let it rest.

{list=steps}
3. Bake.
```

The numbers a list is written with stay its own (the marker rule,
§3.1): a continued list says where it goes on (`3.`), the name says
that it is the same list. `check` warns when the two disagree
(`list_continues`), and of a list name used once or a counter used
once that styles.toml does not define, likely misspelt (§11).

A **counter** numbers headings and paragraphs: `{numbering=chapters}`
on a heading or a paragraph draws its number from the counter
`chapters`, at the heading's level (a paragraph at level 1); a deeper
level restarts under each higher one. styles.toml defines a counter's
levels and formats:

```toml
[numbering.chapters]
format = ["%1.", "%1.%2", "%1.%2.%3"]   # %N: level N's number
style  = ["1", "1", "a"]               # per level: 1, a, A, i, I
start  = 1
headings = true                        # numbers every heading without a numbering= of its own

[numbering.figure]
format = ["Figure %1:"]
```

A counter styles.toml does not define counts `1`, `1.1`, `1.1.1`; the
usual caption and appendix names have defaults: `figure` (Figure 1),
`table` (Table 1), `appendix` (Appendix A, a counter of its own, so the
appendices start again at A). `{numbering=none}` leaves a heading out of
a `headings = true` counter. The label goes before the block's text,
with a space: `1.1 Scope`, `Figure 2: A cat`.

Lists and counters are one model (`model.Number`): each name one
sequence of numbers through the document, in order; every writer and
the typesetter take continuations and labels from it, none counts on
its own. Where each goes:

| Format | Named lists | Counters |
|---|---|---|
| PDF, PNG | the list's numbers | the label before the text |
| DOCX | one `w:num` for the lists of a name, the name its `w:name`; read: lists of one numbering apart (a shared `numId`) are named alike | headings: a numbering of the counter's levels (`w:lvlText` is the format), as outline numbering; captions: the label's text around a `SEQ` field; read back both |
| ODT | `xml:id` (`NAME-N`) and `text:continue-list`; read: `text:continue-list`, `text:continue-numbering` | the headings' counter as the chapter numbering (`text:outline-style`) when its formats are ODF's (a prefix, the levels joined by `.`, a suffix); other headings `text:is-list-header`; captions and other counters' headings the label around a `text:sequence` |
| DOC | one list (`ilfo`) for the lists of a name; read: an `ilfo` used apart | — |
| RTF | one `\ls` for the lists of a name, the name its `\listname` | — |
| HTML, EPUB | `<ol start>` and `data-list` | `data-numbering` kept on the block |

A reader names lists only when the file says they are one (a shared
numbering used apart, a continue-list): `list-1`, `list-2` … unless the
file keeps a name (DOCX `w:name`, RTF `\listname`, an ODT `xml:id`
InQuire wrote).

### 3.10 Table of contents **[done]**

A div of class `toc` is a table of contents, filled from the headings
where the document is laid out:

```djot
{levels="1-2" leaders=dots title="Enhavo"}
::: toc
:::

# Parto Unua {toc-subtitle="§§ 1–147"}

## Antaŭparolo {toc=false}
```

* `levels` — the heading levels it lists: `"1-3"` (the default), `"2-3"`,
  `"2"` (1 to 2);
* `leaders` — what fills the room before a page number: `dots` (the
  default), `middle-dots`, `dashes`, `line`, `none`; several, one a
  level from the first it lists (`leaders="none dots"`: parts without,
  chapters with; the last for the levels after);
* `title` — a title over the entries, in style `TOCHeading`; blocks inside
  the div print before it;
* `separator` — an ornament: a line of text (`"✦ ✦ ✦"`, inline markup
  allowed) in style `TOCSeparator` (centred by default), or `rule` for a
  thematic break's rule; `separator-at` says where, any of `title` (under
  the title), `groups` (before each entry of the highest level listed
  but the first: between the parts), `end` (after the last entry);
  `groups` by default;
* on a heading: `toc=false` leaves it out; `toc-subtitle="…"` puts a line
  under its entry (style `TOCSubtitle1`…`TOCSubtitle6` by the heading's
  level when the sheet has it, else `TOCSubtitle`; at its indent), the
  finding's italic §§ ranges. Headings in frames, notes and speaker
  notes are not listed.

How it looks is the styles': the title is `TOCHeading`, an entry
`TOC1`–`TOC6` (its font, size, colour, indents, spacing), a subtitle as
above, an ornament `TOCSeparator`, and two character styles when the
sheet has them: `TOCPage` for the page numbers and `TOCLeader` for the
leader (its colour, weight, size), each with a level's own over it
(`TOCPage1`: the parts' numbers bold). The entries are links to their
headings but print as their paragraph's text, as a word processor's do
(not blue, not underlined).

```toml
[paragraph.TOCHeading]
align = "center"
color = "#8a6d1f"
[character.TOCPage1]
bold = true
[character.TOCLeader]
color = "#999999"
```

An entry is a paragraph in `TOC1`–`TOC6` (by level; Word's `toc 1`…,
LibreOffice's `Contents 1`…): the heading's text with its number, linked
to it, a right tab at the column's edge with the leader, and the page it
starts on as that page prints its number (a part's form: roman in the
front matter, decimal after a restart). The page numbers are known only
once the pages are: the PDF is laid out with the numbers the last laying
out found until they no longer change (a long table of contents pushing
the text on settles in a few), at most six times; if they still move, the
last laying out is printed and `toc_unsettled` says which entries kept
moving.

| Format | Out | Read |
|---|---|---|
| PDF, PNG | the entries, linked, settled as above | — |
| ODT | `text:table-of-content`: its source's `text:outline-level` (the level it lists up to), its title template, an entry template a level (link, chapter, text, right tab stop with that level's `style:leader-char` and `TOCLeader`'s style, page number in `TOCPage`'s) LibreOffice updates it by; its index title the title and the ornament under it; its body the entries as InQuire laid them out (their links in `Index Link`, plain), ornaments and subtitles among them | the levels, title and leader from its source; the entries are made again |
| DOCX | a content control of the "Table of Contents" gallery holding the title (`TOCHeading`), the ornament under it and a `TOC \o "from-to" \h \z \u` field whose result is the entries as InQuire laid them out (leader and page number runs in `TOCLeader` and `TOCPage`), the headings bookmarked | the levels from the field, the title from the TOC Heading paragraph, the leader from the first entry's right tab |
| LaTeX | `\tableofcontents` (its title as `\contentsname`, `tocdepth` the levels); its look is the class's: leaders, subtitles, ornaments and the entry styles are not written | — |
| RTF, DOC, SILE, SLA | the entries written out, with the pages InQuire's PDF has (said) | — |
| HTML, EPUB, FB2, text, slides | the entries written out as links, no page numbers (said) | — |

What ODT and DOCX cannot say rides along as custom properties
(`inquire:toc:N`, the table of contents' attributes; `inquire:toc-heading:ID`,
a heading's `toc` and `toc-subtitle`), read back onto the blocks; ODT also
cannot start from a level other than 1 (DOCX can). A subtitle, and an
ornament between the groups or at the end, is a paragraph of the
entries as written; Word and LibreOffice drop them when they update the
table of contents (the ornament under the title stays: it is outside the
entries). An ODT's entry templates name the page numbers' and leaders'
styles and each level's leader, which LibreOffice builds the entries by
when it updates them (written as LibreOffice reads them; an update itself
not checked); a DOCX's TOC field has no place for them, so Word drops them on an update, and LibreOffice does
not show them in a DOCX at all (it shows the entries' paragraph styles;
checked). Read back, the styles are styles and the attributes come from
`inquire:toc:N`; the ornaments are made again, not read as blocks. A patched office document (an import
kept with its package) keeps its own table of contents as it was, a
passthrough block: it is not laid out in the PDF.

## 4. Layer 2: styles (`styles.toml`)

Styles map close to 1:1 onto `styles.xml` in both ODF and OOXML. Three
families: `paragraph`, `character`, `table`. A style is based on another
(`based-on`) and inherits what it does not set. A default set exists
(`Normal`/`Body`, `Heading1`–`Heading6`, `Title`, `Subtitle`, `Quote`,
`Code`, `ListBullet`, `ListNumber`, `Caption`, `FootnoteText`,
`Attribution`, `Bibliography`, `Emphasis`, `Strong`, `CodeChar`,
`Table`); `styles.toml` overrides or adds.

```toml
[page]                     # defaults for the whole document
paper = "a4"
margins = "2.5cm"          # one value, or "top right bottom left"
first-number = 1           # read as layout.toml's [page] first-number, where it lives now

[paragraph.Body]
size = 11
leading = 1.3              # line height as a factor of the size
space-after = "6pt"

[paragraph.Lead]
based-on = "Body"
size = 13
italic = true
color = "#334455"

[paragraph.Warning]
based-on = "Body"
bold = true
background = "#fff3cd"
indent-left = "1cm"
keep-with-next = true

[character.Term]
italic = true
color = "#225588"

[table.Grid]                # its cells' text, padding, border, keeps (§3.3, simple tables)
border = "0.5pt #888888"
header-bold = true
```

### 4.1 Properties and their office equivalents

| styles.toml | OOXML (`w:style`) | ODF (`style:style`) | PDF (render → typeset) |
|---|---|---|---|
| table name `Lead` | `w:styleId`/`w:name` | `style:name`/`style:display-name` | look of blocks with `.Lead` |
| `based-on` | `w:basedOn` | `style:parent-style-name` | resolved before layout |
| `next` | `w:next` | `style:next-style-name` | — |
| `font` | `w:rFonts` | `style:font-name` (its `svg:font-family`) | the computer's face of the family, else a metric-compatible stand-in (Arial → Liberation Sans/Arimo, Times New Roman → Liberation Serif/Tinos, Courier New → Liberation Mono/Cousine, Calibri → Carlito, Cambria → Caladea), else Noto Sans; a name with style words (`"Lato Light"`, `"Lato Regular"`, `"Inter Semi Bold Italic"`) is the family at that weight and slant. The face is chosen by OS/2 weight and slant: plain `"Lato"` is Lato Regular (0.9.0 took the family's first face, Lato Black) |
| `weight` (100–900, or `thin`, `extra-light`, `light`, `regular`, `medium`, `semibold`, `bold`, `extra-bold`, `black`) | none: the face's name in `w:rFonts` (`Lato Light`, as Word names a family's other weights, of the style's font, its own or inherited; read back as that font, which prints the same); 700 as `w:b`; with no font at all, bold from 600 (said, for a style and for a span) | `fo:font-weight` (`300`) | the family's face nearest the weight; `bold` over it the heavier one (700, or 900 over 600 and more) |
| `size` | `w:sz` (half-points) | `fo:font-size` | size |
| `bold`, `italic` | `w:b`, `w:i` | `fo:font-weight`, `fo:font-style` | bold, italic |
| `underline`, `strike` | `w:u`, `w:strike` | `style:text-underline-style`, `…line-through…` | on character styles; on paragraphs **[designed]** |
| `color` | `w:color` | `fo:color` | text colour (`cmyk(…)`: below the table) |
| `small-caps` | `w:smallCaps` | `fo:font-variant="small-caps"` | lower-case letters as capitals at 0.8 of the size (synthesized in the PDF, the text layer reading the letters as written through `/ActualText`; a true capital stays full size); CSS `font-variant: small-caps` |
| `letter-spacing` (`"3pt"`, negative tightens) | `w:spacing w:val` in `w:rPr` (twips) | `fo:letter-spacing` | room after each character (PDF `Tc`), measured into line breaking; not in joined Arabic |
| `background` | `w:shd` (a character style's and a span's in `w:rPr`) | `fo:background-color` (a character style's and a span's in `style:text-properties`) | one box behind the block's lines and the room between them (§4.4); on a character style or a span, a box behind its text (as tall as its letters, one a line it runs over); on a table style, its cells' fill |
| `border`, `border-top`/`-right`/`-bottom`/`-left` ("4pt #007a33"; a CSS style word is read past; `none`) | a paragraph style's: `w:pBdr` (each side's padding its `w:space`, at most 31 pt); a table style's: `w:tblBorders` | a paragraph style's: `fo:border-*`; a table style's: each cell's | a paragraph style's box's border (§4.4); a table style's cells' rules |
| `padding-top`/`-right`/`-bottom`/`-left` | `w:pBdr`'s `w:space` (a side padded, not bordered: `w:val="none"`) | `fo:padding-*` | one side's padding over `padding` |
| `badge`, `badge-image`, `badge-size`, `badge-fill`, `badge-color`, `badge-corner` | none: kept with the box (`inquire:box:paragraph:Style`), read back; `convert` says it | as DOCX | a mark over the box's corner (§4.4) |
| `padding` (one to four lengths, CSS order; a number is points) | a paragraph style's: `w:pBdr`'s `w:space` (§4.4); a character style's: none, kept as the custom property `inquire:box:Style` ("1pt 4pt; 6pt", with the radius), read back; a table style's: `w:tblCellMar` | a character style's: as DOCX; a table style's: each cell's `fo:padding` | a character style's: room around its text inside its background, the left and right taken into the line (a pill); a box broken over lines closes on each with its padding and rounded ends (CSS's `box-decoration-break: clone`), as LibreOffice and Word draw a character background line by line (they have no padding or radius: kept as the custom property); a table style's: its cells' room inside their borders |
| `radius` | none: kept with the padding (`inquire:box:Style`; a paragraph style's in `inquire:box:paragraph:Style`), the run's shading or the paragraph's border square; `convert` says it | as DOCX | a character style's background box's corners rounded; a paragraph style's box's (§4.4) |
| `fit` (`cover`, `contain`), `focal` (`"30% 70%"`, `"left top"`) | none: not carried (the picture stretched to its slot there) | none: as DOCX | a picture's slot (its `width=` by `height=`, a frame's box): `cover` scales it to cover the slot and crops at its edges, `contain` to fit inside and letterboxes on its mat or frame background; `focal` centres the crop or letterbox (that point of the picture at that point of the slot, CSS `object-position`); HTML/EPUB `object-fit`/`object-position`; a fit with no slot height, an unknown fit, or an unreadable focal is check's `picture_fit` (§4.4, §5.0) |
| `drop-cap` (lines the initial spans, 2 or more; a paragraph style's, or `{drop-cap=3}` on the paragraph) | none: not carried, said in the loss list | none: as DOCX | the first letter (an opening quote with it) set that many lines tall at the paragraph's left, those lines wrapping round it at its measured width, then full width; a paragraph with fewer lines than the cap spans, a column the cap would take over 60% of, and a right-to-left paragraph set plain; orphans rise to the cap's lines so it moves with them at a column's foot; HTML/EPUB CSS `initial-letter` |
| `header-background` (a table style's) | each header cell's `w:shd` on a fresh write | each header cell's `fo:background-color` | the header row's cells' fill, over the table style's `background` (every cell's); a cell's own background (`{background=#f2a541}` at its head in `.dj`, `(cell :background "#f2a541" …)` in `.inqs`, `model.Block.CellBackgrounds`) wins over both, across its span and padding; HTML/EPUB CSS, a cell's own as its `style`; a shaded DOCX/ODT table reads back as cell backgrounds (more header rows than one: a grid); Scribus carries neither, said in its loss list |
| `align` (left, center, right, justify) | `w:jc` | `fo:text-align` | alignment (justify stretches every line but the last, and any ending in a hard break, to the measure by its spaces, a space growing to at most four times its width so a short line does not open into rivers) |
| `space-before`, `space-after` | `w:spacing before/after` | `fo:margin-top/bottom` | gaps (at a page's top: §5, `space-at-top`) |
| `leading` | `w:spacing line` exact (size × leading; at least that in a paragraph holding a picture) | `fo:line-height` exact (the same; `style:line-height-at-least` with a picture) | line height: size × leading |
| `line-height` (`150%`, `12pt`, `at-least 12pt`) | `w:spacing line` + `lineRule` auto (a share)/exact/atLeast | `fo:line-height`, `style:line-height-at-least` | an office line: the font's own ascent, descent and line gap (hhea; by the tallest piece on it) times the share, or the height exactly or at least; overrides `leading` |
| `tabs` (`"8.5cm center; 17cm right ."`) | `w:tabs` (`w:leader`) | `style:tab-stops` (`style:leader-text`) | stops from the text's left: left, center, right, decimal(`,`), an optional leader drawn up to them |
| `tab-distance` | — | `style:tab-stop-distance` | the default stops past the last (1.25cm) |
| `indent-left`, `indent-right`, `indent-first` | `w:ind left/right/firstLine` | `fo:margin-left/right`, `fo:text-indent` | indents |
| `keep-with-next` (headings: on by default) | `w:keepNext` | `fo:keep-with-next` | on a picture paragraph, its caption paragraph bound to the picture (a title caption travels inside the picture's room, mat or not); on the page of the next block's first lines (its orphans; all of a block that does not break): the whole block when it does not break itself (a heading), else its last lines (its widows), as word processors keep with next |
| `keep-together` (on a paragraph, or a div: its blocks) | `w:keepLines`; a div's paragraphs each with `w:keepLines` and all but the last `w:keepNext` (Word has no group) | `fo:keep-together`; a div as in DOCX | whole on one page when it fits on one; taller than a page it is split and said (`keep_too_tall`) |
| `widows`, `orphans` (2 by default; 1: none) | `w:widowControl` (on is 2 lines each; other numbers of a style kept as the custom property `inquire:widows:Style`, a paragraph's own said lost) | `fo:widows`, `fo:orphans` (absent: none, so an ODT's style without them reads back as 1) | the fewest lines of a paragraph alone at a page's top and at its foot: a break falls only where both are left, a paragraph too short for both goes whole |
| `hyphenation` (`true`; off by default; also a block's `hyphenation=` attribute) | `w:autoHyphenation` in settings.xml when anything hyphenates, then `w:suppressAutoHyphens` in docDefaults and `w:val="0"` on what hyphenates (a style, a paragraph); read: on where settings.xml says so and nothing suppresses it | `fo:hyphenate` | a word that does not fit at a line's end, justified or ragged, is broken at the last place its language's Liang patterns (TeX's, from hyph-utf8: eo, en-us, en-gb, de, nl, fr, es, pt, it; `hyphen/patterns/NOTICE`) allow whose head and hyphen still fit, or after a hyphen of its own; the hyphen reads as a soft hyphen (`/ActualText`); a word with a letter the patterns lack (a transliteration's á) stays whole; a language without patterns is said (`no_hyphenation`) |
| `lang` (a style's language, BCP 47; a block's `lang=` over it, the document's under) | `w:lang` in `w:rPr` | `fo:language`, `fo:country`, `fo:script` (one equal to the document's dropped on reading) | the language hyphenation goes by |
| `page-break-before` | `w:pageBreakBefore` | `fo:break-before="page"` | new page/frame; through a keep-with-next chain the break is pulled before the chain (a kicker kept with its headline opens the page with it, whichever style breaks; both breaking is one break; at a fresh page/frame no blank page is made) |
| `outline-level` | `w:outlineLvl` | `style:default-outline-level` | headings only make the PDF outline **[designed: by level]** |

A pill in ODT and DOCX stays a run's shading, square and tight. Neither
format can round or pad a run's background. ODF's `draw:rect` with
`draw:corner-radius`, anchored as a character, and Word's inline
`roundRect` text box would draw a rounded pill (the ODF one checked in
LibreOffice, with a fixed size; the Word one not tried). Both were turned
down as a judgement, not a measured failure. They take the text out of
its line, so it cannot wrap (a pill over two lines). Its fill is the
shape's, so an edit to the character style no longer reaches it. Its
text becomes a text box's, which other programs handle less well than
a run. Losing the corners is the smaller loss (principle 7). The padding and
radius are kept in `inquire:box:Style` and read back, and `convert` says
the loss.

Lengths take `pt`, `cm`, `mm`, `in`, `px` (1/96 in); a bare number is
points. Colours are `#rrggbb` (or `#rgb`), or a press's inks as
`cmyk(c, m, y, k)` (CSS's `device-cmyk(c m y k)` too): each a percentage
(`cmyk(0%, 60%, 100%, 0%)`), a share from 0 to 1, or, when any bare
number is over 1, a percentage (`cmyk(0, 60, 100, 0)`). The PDF paints a
CMYK colour in device CMYK (`k`/`K`) as given; Scribus keeps it as a
CMYK colour (and a Scribus file's CMYK colours read as `cmyk(…)`); the
PNG and every format that has RGB only (HTML, EPUB, LaTeX, RTF, `.doc`,
PowerPoint, Impress…) get the naive conversion (no profile), said by
`convert`, as is a gradient written as its first colour where a format
has none. ODT and DOCX
write that RGB and keep the CMYK colour of a style, a frame, a master or
the page in a custom property (`inquire:color:style:paragraph/Normal/
color`…) that reading back sets again where the colour is still the one
written; a CMYK colour on a block or a span itself is RGB from then on,
and `convert` says so. `[layout.page] color-space = "cmyk"` paints the
whole PDF in device CMYK for a press: CMYK colours as given, greys and
black on the black ink alone, other RGB colours converted without a
profile (a picture keeps its own colours, and an EMF/WMF picture's
vectors stay RGB); `check --profile print` says what is still RGB
(`rgb_color`, docs/CHECKS.md). `color-space = "fogra39"` (coated) or
`"fogra47"` (uncoated) separates for that press condition instead
(package `press`): a parametric model of the condition — GCR black
generation, dot-gain compensation, total-ink limiting (300%/260%),
rendering intent by `color-intent` (perceptual default) — honestly
not a measured ICC profile, no measured profile being licence-clean
to bundle. Black and greys separate to K alone under every intent,
so K100 text survives; opaque pictures separate to DeviceCMYK
(transparent ones stay RGB, CMYK having nowhere for alpha, and are
said); the PDF embeds an output intent naming the condition with a
generated ICC profile of the model — an intent, not a PDF/X claim.
The Drawing keeps the proof (per-page most ink, rich-black text,
per-picture gamut/ink), which the press check profiles
(`fogra39`, `fogra47`, and the houses `kdp`/`ingram`/`lulu`/
`pt-academic`/`pt-editora` deriving from package `houses`' sourced
registry) and the test engine's colour assertions measure.

A face that is not the one asked is said, never silent: a family the
computer lacks warns `font_substituted` (it prints in Noto Sans), one
printed in its metric-compatible stand-in `font_stand_in` (info), a
weight or slant the family lacks `font_face` naming the face used
("Lato at weight 100 is not on this computer: prints in Lato Light
(weight 300)") — said when text is first drawn in it.

A family the computer has as a **variable font** (Source Serif 4,
Cantarell, Inter: one file for every weight, CFF2 or TrueType with
gvar) prints each weight as a static TrueType font made of it
(`canvas.InstanceFont`): every glyph's outline and advance at the
instance's coordinates, read by go-text (gvar, CFF2 blends, HVAR, MVAR,
avar), the glyphs keeping their numbers so the cmap and the layout
tables stay right. Its faces are its named instances (fvar), each at
the weight asked where its wght axis reaches (Cantarell at 600 is wght
600); italic is the italic file's instance, or the ital or slnt axis
(ital 1, slnt at its minimum) when the font has no italic instance; a
family with neither prints roman and warns `font_face`. Not instanced:
GPOS's deltas (kerning, which InQuire does not apply to Latin text
anyway), GSUB's feature variations (a glyph swapped at heavy weights
keeps its default form), hinting. A **Type 1 font** (`.pfb`, `.pfa`:
Bitstream Charter) is converted to TrueType (`canvas.Type1Font`): its
charstrings decrypted and run (flex, hint replacement, seac's accented
letters; the hints are not kept), its curves made quadratic to within
1/2048 em, its glyphs mapped to characters by their names (the Adobe
Glyph List), its widths its charstrings' (no `.afm` needed). The PDF
embeds it subset as any TrueType font, not the Type 1 program as
`FontFile`: one text path for every font. A face the computer has but
that cannot be read so warns `font_substituted` with the reason ("is on
this computer but cannot be printed (its Type 1 font x.pfb cannot be
read: …)"), never "not on this computer". sysfont finds such families
by their own name, OS/2 and fvar tables (x/image opens neither CFF2
nor Type 1), and a family named without its foundry (Charter: Bitstream
Charter; also URW, Adobe, ITC).

A character the text's face lacks prints from the computer's fonts
(pdfw/sysfont: the system's fallback, then every font folder), and
only from an **outline**: a colour emoji font's pictures (Noto Color
Emoji's CBDT, Apple Color Emoji's sbix) and a COLR font's empty base
glyph (its colour layers over it) are not drawn — a COLR base used to be
taken and printed as a blank, unsaid. So 💡 prints from an outline font
that has it (Noto Emoji, Symbola, Unifont Upper), monochrome in the
text's colour, and ⚠ from Noto Sans Symbols 2 or DejaVu. A character no
font has warns `glyph_missing` with its code point ("no font has 💡
(U+1F4A1), neither the text's nor any on this computer"); one only a
colour font has is said apart, naming it ("💡 (U+1F4A1): only in Noto
Color Emoji, a colour font (CBDT pictures), which the PDF does not
draw"). It prints as a box (tofu) drawn in the text's colour, whatever
the font's .notdef looks like (Noto Sans's is a box; many fonts' is
empty and printed nothing), its character kept in the PDF's text (shown
invisibly over the box, so a search or a copy still finds it); a badge
that holds one is said too, as `box_property` naming the badge (write a
character a font has, or a `badge-image`). Ignorable characters print as
nothing in text not shaped, whether or not a font has them: a variation
selector (U+FE0F after ⚠), ZWJ and the other format characters (Noto
Sans draws ZWJ as a visible mark, Unifont as a dashed box); an emoji
sequence prints as its parts.

A key a style does not have (a typo, CSS's `colour`, `break-before`,
`padding`) is not read, and never silently: `check` and `render` warn
`unknown_property` for each, with the property meant
(`break-before` → `page-break-before`, `colour` → `color`, `tracking` →
`letter-spacing`); `header-bold` on a paragraph or character style, and
a box's border, side padding or badge on a character style, warn
`table_only_property`; a box's property InQuire cannot read or draw as
written warns `box_property` (§4.4); a
layout.toml key it does not have warns `unknown_layout_key`
(docs/CHECKS.md lists every code).

Office documents fold their defaults into their root paragraph styles
(DOCX `w:docDefaults`; ODT `style:default-style` over an office base of
no gaps, no indents, `line-height = "100%"`, black); ODT's `Standard` is
`Normal` when the document has no `Normal` of its own, and is written
back under its name.

What styles.toml does not express (theme fonts, latent styles, numbering
definitions, style links, conditional table formatting) stays in the
imported `styles.xml`, which InQuire keeps and patches (§7).

**Written back canonically.** An import writes `styles.toml` in one
form, whatever form the source had: only the styles that differ from
the defaults (a default style as InQuire writes it to the office file
is not repeated); the properties in the order the table above has them;
a length always with a unit, in the shortest one that gives it exactly
enough for an office file (`"1cm"` read back as 28.35 points is `"1cm"`
again, `13` is `"13pt"`, `"6pt"` stays `"6pt"`); `leading` as written.
An office's proportional line height is a share of the font's own line
(its ascent, descent and line gap, some 15% taller than the size), so a
fresh ODT or DOCX writes `leading` as the exact line it is (size ×
leading: `fo:line-height="12.48pt"`, `w:lineRule="exact"`) on every
paragraph style that sets its size or leading, and on a paragraph whose
direct size is its own; a paragraph holding a picture gets at least that
line instead (an exact one would clip the picture, whose line InQuire
makes as tall as it); with no size set anywhere the line is the body
size's (11pt). A `line-height` and a `leading` in one style: the line
height rules and the leading does nothing (`check` warns,
`shadowed_leading`); a leading rules over a line height its style
inherits. An exact `line-height` (`"14pt"`, a body grid) is the line of
the style that sets it: a style based on it that sets a bigger size
gets at least that line (`"at-least 14pt"`) instead, in InQuire's layout
and in the office files (written on the style, its mark
`"line at-least 14pt"` reading it back as inherited), else its lines
would be set over each other and clipped; a smaller size keeps the
exact line. A paragraph whose direct size is bigger than its style's
under such a line gets at least it as its own (dropped again on
reading back, as the leading's); a patch that gives a style an exact
line writes the grown line of the styles under it in place. A custom property per style
(`inquire:leading:Normal = "1.04 12pt"`) reads the exact line back as
`leading` while the style's size and line are still those; edited in
the office, it stays the office's `line-height`. A patch of someone
else's file writes a style's leading so only where the edit gave it
one, and rewrites the styles whose exact line that changed (a size of
their own under the new leading: an inherited exact line would clip
their bigger text). A style a patch changes, whatever the edit, is
changed in place: only what the changed properties are written as
changes (an attribute of DOCX `w:spacing`, `w:rFonts`, `w:color`, an
element of `w:pPr`/`w:rPr` put in its schema place; an attribute of
ODT `style:paragraph-properties`/`style:text-properties`, the tab stops
whole), all else in it kept, what InQuire does not model included
(`w:link`, `w:keepLines`, `w:uiPriority`, `loext:linked-style-name`,
`fo:keep-together`, the fonts of Asian and complex scripts). An
attribute that would override the new value goes with it (a theme font
over `w:ascii`, a theme colour over `w:val`, spacing in lines or
`w:beforeAutospacing` over `w:before`, `style:font-name` over
`fo:font-family`, `style:use-window-font-color` over `fo:color`); the
complex script's twin follows where the style has one (`w:szCs`,
`w:bCs`, `w:iCs`; ODT's `-asian`/`-complex` size, weight, posture).
A style InQuire's own stands for (DOCX's default table style, the
plumbing ones) is indexed as the model has it, so an edit to it is
patched in too (a DOCX table style's header row bold in its
`w:tblStylePr w:type="firstRow"`, read back over InQuire's own); an
edited style the patch still cannot reach is said ("edited but not
written"), and so is an edited ODT table style (an ODT keeps its look
on each table: the tables the patch leaves keep the old one). What cannot change in place (a file whose namespace
prefixes are not the usual ones) is written anew
from its props, and `convert` says so (Options.Warn: "style X is
written anew …: what InQuire does not model in it is dropped"); nothing
is dropped silently. The patch adds just those custom properties (meta.xml's
`meta:user-defined`, `docProps/custom.xml`, made when missing); a
patch without such an edit leaves the file's parts as they were. The paragraphs' own
lines the writer added are dropped on reading back. A Word `auto` line
is a share of the font's own line, as ODT's percent: it reads as
`line-height = "115%"`, an office line height, not as `leading`. The block form is canonical in
the same way: a quote in the default `Quote` style is `> text`, so
`{.Quote}` on a paragraph reads back as a quote; a quote in another
style keeps its class.

### 4.4 Boxes and callouts **[done]**

A paragraph style's `background`, `border` (all sides, or one side's:
`border-left = "4pt #007a33"` is an accent bar), `padding` (and
`padding-top` …), `radius` and badge draw a **box** round its
paragraph's lines: one fill behind them and the leading between them,
the borders on its edges, the text inside the padding. Its `indent-left`
and `indent-right` are outside the box, its space before and after too.
The same properties on a block's attributes (`{border-left="4pt
#c75109"}`) draw its own.

```toml
[paragraph.Tip]
background = "#eef6f3"
border-left = "4pt #007a33"
padding = "6pt 8pt 6pt 14pt"
radius = "4pt"              # rounds the fill (and a border alike on all four sides)
badge = "💡"                # a glyph, a word, or badge-image = "icons/tip.svg"
badge-fill = "#007a33"      # a circle behind it (none: the mark alone)
badge-color = "#ffffff"
badge-size = "16pt"         # across (twice the text's size by default)
badge-corner = "top-left"   # top-right, bottom-left, bottom-right
```

A **callout** is a div of such a style, or with such attributes:
`::: Tip` … `:::`. It is one box round all its blocks (paragraphs,
lists, tables, pictures), which flow inside it; its blocks take the
style's text (font, size, colour, spacing between them) but not its box,
its indents or its page break, which are the callout's. The first
block's space before and the last's after are left out: the padding is
the room there. Paragraphs in a row with the same box (fill, borders,
padding, radius, badge and indents alike) are drawn as one box, as Word
and LibreOffice join their borders and shading; a callout written to
DOCX or ODT reads back as such paragraphs and draws the same. The one
exception: a following paragraph asking `space-before` (its style's or
its own) starts a box of its own, the space standing unfilled between
the two — adjacent sidebars separate by their space-before, while
`space-after` inside a joined box stays paragraph spacing in the fill.
The separation is render's lowering (`joinBoxes`), before the
typesetter: each box then opens and closes by the ordinary box rules,
column advance included.

A **picture block** (a picture alone in its paragraph) takes the same
properties as a **mat** tight round its slot and caption, not round
the column: `padding` is the mat's width, `background` its colour (a
`contain` letterbox shows it), `border` its edge, `radius` rounds the
corners and clips the picture to them (a radius alone clips, drawing
nothing else). The properties may sit on the paragraph's style or
attributes or on the picture's (`![alt](x.jpg){width=252pt .Framed}`,
`{border="2pt #224466" padding=12pt}`), the picture's own winning;
`fit`/`focal` (the table above) may sit in the same places. A height
alone with a fit takes the column's width as the slot's width. In the
typesetter the mat is `Image.Mat` and the fit `Image.Fit`/`FocalX/Y`;
the picture is drawn fitted and clipped to its slot
(`drawFitted`, a rounded clip in canvas/pdfw) in a block, in a line
(both sides given; a mat is a block's), anchored to a paragraph, in a
frame, and as a master's frame image. HTML/EPUB carry the mat and fit
as CSS on the `img` (a picture paragraph's style also reaches its
picture: `.Framed > img` for the fit); DOCX/ODT keep the mat as the
paragraph's box, full column wide, and do not carry the fit.

How a callout moves with the text (the rules):

- It is kept together when it fits on a page (or column): moved whole to
  the next one when it does not fit where it is. `keep-together = false`
  lets it break anywhere, as a paragraph does (its widows and orphans
  kept).
- One taller than a page breaks, without a warning (`keep_too_tall` is
  for a keep the document asked for).
- At a break the box is cut: its fill and side borders go on in the next
  page or column; the cut edges have no border and square corners (CSS's
  `box-decoration-break: slice`), but the padding is drawn on both sides
  of the cut (as `clone` would), so no line touches the fill's edge. A
  cut's bottom padding stops at the page's foot; a box never starts with
  its top padding alone at a page's foot (its top is kept with its first
  lines).
- A badge's centre is on its corner: half of it out of the box, over the
  room around it. A top corner's is drawn on the box's first part, a
  bottom corner's on its last. It is an ornament: not read in a tagged
  PDF. Pad the box so its first line clears the badge.
- A radius rounds the fill, and a border alike on all four sides; a
  border on some sides only is drawn as square bars (`check` says so:
  `box_property`).
- A box beside a frame the text wraps round is drawn at its full width:
  its lines wrap round the frame, its fill does not.

In the PDF the box is drawn under its lines once its height on the page
is known (canvas.Doc.Here and DrawUnder splice it into the page's
content). Out:

| Format | A paragraph style's box | A callout |
|---|---|---|
| `.dj`, `.md`, `.inqs` | as written | as written: a div |
| HTML, EPUB | CSS on its class: `background-color`, `border-*`, `padding`, `border-radius`; the badge a `::before` (read back) | a `<div>` of its class (a block's own box as its `style`; a block's own badge is kept as `data-badge` only) |
| ODT | `fo:background-color`, `fo:border-*`, `fo:padding-*`; radius and badge in `inquire:box:paragraph:Style` | its paragraphs in its style (or carrying its box as their direct formatting), which LibreOffice joins into one box; the div is not kept |
| DOCX | `w:shd`, `w:pBdr` (padding as `w:space`, at most 31 pt); radius and badge as ODT | as ODT, Word joining them |

`convert` says what a format leaves out (the radius and badge it cannot
draw, a callout written as paragraphs, a block's own radius or badge,
which no style keeps), as principle 7 asks.

## 5. Layer 3: layout (`layout.toml`)

Without a layout file the document flows: one text frame per page inside
the margins, footnotes at the page foot, page numbers centred at the
foot. A layout file adds master pages and frames, in the spirit of
Scribus SLA:

```toml
[page]
paper = "a4"

[[master.Default.frames]]
name = "body"
x = "2.5cm"
y = "2.5cm"
w = "16cm"
h = "24cm"
flow = "main"

[[master.Default.frames]]
name = "footer"
x = "2.5cm"
y = "27.5cm"
w = "16cm"
h = "1cm"
text = "{{title}} — {{page}}/{{pages}}"
style = "Footer"

[master.TwoColumn]
based-on = "Default"
frames = [
  { name = "left",  x = "2.5cm", y = "2.5cm", w = "7.7cm", h = "24cm", flow = "main" },
  { name = "right", x = "10.8cm", y = "2.5cm", w = "7.7cm", h = "24cm", flow = "main" },
]

[[sequence]]               # which master the pages use, in order
master = "Default"
pages = 1
[[sequence]]
master = "TwoColumn"       # the rest
```

* A **frame** is a rectangle on a master page. `flow = "main"` makes it
  part of the main story: text fills the frames of a flow in order (left
  then right, page after page), which is the SLA frame chain. A frame
  with `text` holds fixed text with fields (running heads, footers).
  A fresh ODT or DOCX writes the flow as a chain of linked text boxes
  (ODT `draw:text-box` with `draw:chain-next-name`; DOCX a `wps:txbx`
  with an `id` and `wps:linkedTxbx` boxes going on with it), one for each
  flow frame on each page InQuire's own layout takes, named
  `master/frame/page`, the text in the first box. (DOCX has no frame
  anchored to a page number: its body is a paragraph for each page, a
  page break before it, holding that page's boxes, the page's frames in
  a paragraph after it.) Read back, a chain that holds the document's
  text (its body has no text of its own) is the body again, its boxes
  the masters' flow frames and the `[[sequence]]` (the same as the SLA
  reader makes of its chains); unchanged, the file is written back as it
  was, and an edit patches the text inside the first box. The boxes are
  as many as InQuire's pages: an office suite whose lines are taller
  keeps the text that does not fit in the last box, out of sight; a
  patched file gets no more boxes when an edit adds text. Both are said
  by `convert` (the formats' `Lossy` lists; `WriteLosses` for the
  document at hand), as is a DOCX frame placed on the page losing its
  page number when read (Word anchors it in a paragraph). Footnotes in
  the flow stay notes inside the first box of an ODT; Word allows no
  note in a text box, so a DOCX whose flow has notes is written as a
  plain body, the chain left out, and `convert` says so. **[done]**
* **Section-bound masters** **[done]**: the sequence assigns masters
  by page count, so reflow silently misaligns a section opener. A
  block bound to a master — `{master=Opener}` on a heading, a
  paragraph or a div (its first block), the same attribute a slide
  picks its master with — starts a new page on that master wherever
  the text before it ends (on the fresh page the flow left, when
  there is one; a recto/verso break on the block still picks the
  side, a blank page before it if need be); the pages after it fall
  back to the sequence until the next binding. A part binds the same
  way with `[parts.feature] master = "Opener"` (docs/SECTIONS.md:
  its first page; the master's variants by role are still designed).
  A master named where layout.toml has none — a binding, a part's
  master, a sequence step's, a `based-on` — is check's
  `unknown_master`, never a silent fallback. The page report names
  each page's master. In the typesetter the binding is `Look.Master`
  and the layout is told the bound name (`Layout.Frames/Under/Over`);
  a page's furniture (its master's background, its page floats) is
  drawn with its first content, so a bound block landing on a fresh
  page can still pick that page's master — the order on the page is
  unchanged, and streaming stays byte-identical to resident.
* **Frame overflow** **[done]**: content before a `{frame-break=true}`
  that does not fit its frame spills into the next frame of the
  chain and the break lands a frame later than written, what follows
  set where the spilled content already is; content taller than its
  frame is set past its foot. Both are check's `frame_overflow`,
  naming the frame, master, page and the excess in points — an
  overprint is never silent. A paragraph crossing into a frame of
  another width is rebroken for it (the width plan goes down the
  chain, not only beside floats), so spilled lines no longer run at
  the head frame's width over the column beside them. A flow frame
  with `grow = true` takes the room its content needs from the
  frames below it instead (they move down and shrink in proportion,
  their feet staying), until they have no more to give; on a page
  anchored frames cut the chain on it does not grow — their places
  are the page's — and the spill is said instead.
* `background = "#…"` or `image = "assets/…"` on a master or frame draws
  behind its text (an anchored frame's `image`: stretched over it in the
  PDF, the ODT frame's `style:background-image`). `[page] background`
  is every page's on a document without masters (a master has its own).
  A background may be a linear gradient, CSS's form:
  `linear-gradient(180deg, #001d3d, cmyk(100%, 60%, 0, 40%) 60%,
  #000814)`: an angle (`deg`, `turn`, `rad`, `grad`, or `to bottom`, `to
  top right`…; to bottom by default), two or more colours, each at an
  offset or spread evenly. The PDF draws an axial shading through the
  box's centre long enough for its corners to take the end colours, in
  DeviceCMYK when every stop is CMYK (or color-space is), else DeviceRGB.
  ODT: `draw:fill="gradient"` with a linear `draw:gradient` (its first
  and last colours as ODF 1.3 has them, every stop as LibreOffice's
  `loext:gradient-stop`, checked in LibreOffice) for a frame, a rounded
  frame's shape, a header or footer and the page, its first colour as
  `fo:background-color` for a reader of one colour. DOCX: an anchored
  frame's `a:gradFill`; the page's (Word's `w:background`) is VML's
  gradient fill, two colours only, its first and last (said; checked in
  LibreOffice). Both keep the gradient as written in a custom property,
  read back; the page's background, which the office suites hold as
  every page's, comes back as `[page] background` again.
* A block with `frame=name` goes into that named frame instead of the
  main flow (a sidebar, a pull quote). **[done for anchored frames, below;
  for a master's named frames designed]**
* `[page] columns = 3` and `column-gap` divide the body frame into
  columns the main flow fills in turn (ODT `style:columns`). **[done]**
* `[page] page-numbers = false`: no page numbers of InQuire's own (office
  imports set it: their footers print theirs; a document with a footer
  region of its own has none either, unless `page-numbers = true`).
  `first-number = 0` is the number the first page counts as (1 by
  default; 0 counts a cover 0, so the page after it is 1): `{{page}}`,
  InQuire's numbers and the PDF's page labels follow it, `{{pages}}`
  stays the count of pages; ODT writes it as `style:page-number` on the
  first paragraph (with the Standard page style named), DOCX as
  `w:pgNumType w:start`, `.doc` as the section's restart, each read
  back. `number-first-page = false` leaves InQuire's number off the
  first page (a cover), as Word's different first page and ODF's First
  Page style do; InQuire's own numbers are not written into an office
  file's footer, so it travels as the `inquire:number-first-page`
  property. A footer of the document's own uses a `first` frame (`pages
  = ""` on page 1, the running one `pages = "after"`) instead. Both are
  the whole document's part's `numbering` and its master's `first`
  variant in docs/SECTIONS.md, said before parts exist. A page frame
  showing `{{page}}`/`{{pages}}` (a running foot) is laid out on each
  page with its number.
* `[page] mirror-margins = true`: the margins' right is the outside and
  their left the inside, swapping on a verso (an even page of the PDF:
  a recto's inside is its left, a verso's its right), as a bound book's;
  `gutter = "0.125in"` adds room on the inside for the binding (on the
  left without mirroring). The text area, InQuire's page number and
  frames placed against the margins (`hrel = "margin"`) follow the
  page's side; `hpos = "inside"`/`"outside"` aligns a frame to the
  binding's side or the other. ODT: `style:page-usage="mirrored"` and
  LibreOffice's `loext:margin-gutter` (its `fo:margin-left` holds the
  gutter); DOCX: `w:mirrorMargins` and `w:pgMar w:gutter`; both read
  back. A master's frames are where they are written on every page (not
  mirrored); `.doc` gets plain margins (said). `space-at-top = true`
  keeps a paragraph's space before it at the top of a page, column or
  frame, and a box's (a frame's, a cell's) last paragraph's space after
  inside it, as word processors do (ODT imports set it unless the
  document's `AddParaTableSpacingAtStart` is off). Without it, the
  space before a block at a page's or column's top follows print layout
  and Word: **kept at the document's start and after a break the
  document asks for** (`page-break-before`, a `{.PageBreak}`,
  `frame-break`; whatever sets the space, the style or the block), and
  **kept wherever the block lands when `space-before` is set on the block
  itself** (`{space-before=144pt}`); **collapsed where the flow's own page
  or column break pushes a block over** (ordinary flow: a heading at the
  top of a page because the page before was full starts at the margin).
  A frame's and a cell's first block start at its padding.

* **Turned frames** **[done]**: a frame's `rotate = 90` (degrees
  counter-clockwise, or `"90deg"`) turns it about its centre: x, y, w, h
  stay the box it covers on the page, its text set across it at a quarter
  turn (90 reads bottom to top: a spine; 270 top to bottom), any other
  angle in the box turned (a watermark). The PDF turns it with a matrix;
  the recorded drawing keeps the turn (pictures, ink checks). ODT writes a
  quarter turn as the text frame's `style:writing-mode` (bt-lr, tb-rl), any
  other angle as a shape's `draw:transform`; DOCX as the text box's
  `bodyPr vert` (vert270, vert) or `a:xfrm rot`; both read back. LibreOffice
  26.8 draws the quarter turns as InQuire does; a text box turned by
  another angle was not seen turned there (not checked in Word). A
  picture frame and a master's frame are written unturned (said).
* **Margin notes** **[done]**: `{margin-note="12"}` on a paragraph or
  heading prints its text (Djot inline) in the page's margin beside the
  block's first line, its first baseline on the block's (verse numbers,
  sidenotes). `[page] margin-notes` is the side: `"outside"` (the
  default: a recto's right, a verso's left, following
  `mirror-margins`), `"inside"`, `"left"`, `"right"`; `margin-side` on
  the block overrides it. `margin-note-gap` (9pt) is the room between
  note and text, `margin-note-width` its width (the margin less twice
  the gap); the note's look is the `MarginNote` paragraph style, set
  toward the text unless the style aligns it. A note that would overlap
  the one before it on that side of the page goes down under it. A
  fresh ODT or DOCX has each as a text frame anchored to its paragraph,
  named `MarginNote-N`, as wide as the margin less the gap, against the
  page's edge on the notes' side (ODT `style:horizontal-pos="outside"`
  `style:horizontal-rel="page"` `style:mirror="horizontal-on-even"`;
  DOCX `wp:positionH relativeFrom="page"` aligned `outside`), dropped
  by its first baseline's difference; read back, the frames are the
  notes again. An office paragraph's alignment cannot swap with the
  page's side, so there an outside or inside note is centred in its
  frame. A patched file writes no new frames: a note added to an
  imported file's paragraph is said lost (`convert`).

### 5.0 Anchored frames **[done]**

Frames a word processor anchors (ODT `draw:frame`, DOCX `wp:anchor` and
text boxes) are `[[frames]]` entries; their content is the block named
by `frame=name`, standing in `content.dj` before the paragraph that
anchors it: a div for a text frame, a paragraph holding one picture for
a picture (a div holding only such a paragraph is a picture frame too:
ODT `draw:frame` with `draw:image`, DOCX a picture, the picture filling
the frame in the PDF).

```toml
[[frames]]
name = "Sidebar"
anchor = "page"        # page | paragraph | char
page = 1               # for anchor = "page"
pages = "all"          # or "after" (pages after page): a running frame
region = "header"      # header | footer: kept in the master page when patched; a
                       # fresh ODT has it as the page style's header/footer (page 1
                       # only: a first page style going on to one without), read back
                       # as the same frame (its height written with the room to
                       # the text, as a least one: LibreOffice counts that room in
                       # it, and grows the region rather than clip its text); a
                       # fresh DOCX as a header/footer part, a frame with a fill,
                       # border or corners as a text box on the page in it (read
                       # back as the frame); text without a colour is black (a DOCX
                       # with a filled frame says so in docDefaults, as Word's
                       # automatic colour came out white on a dark fill in
                       # LibreOffice 24.2; custom property inquire:ink, read back
                       # as no colour)
x = "13.54cm"          # from the page (page anchor), else from the column
y = "6.86cm"           # and the anchoring paragraph's top
w = "5.5cm"
h = "19.27cm"
grow = true            # h is a minimum: the frame grows with its text
fit-width = true       # w is a minimum: as wide as its widest line (ODT fo:min-width)
hpos = "center"        # left | center | right: aligned instead of x
vpos = "top"           # top | middle | bottom
hrel = "page"          # paragraph anchor: x, hpos from the page or its
vrel = "margin"        # margins ("margin") instead of column/paragraph
wrap = "left"          # none | left | right | around | through
z = 2                  # drawing order; negative is behind the text
background = "#e4f2f4"
border = "0.035cm #469fbe"
padding = "0.15cm"     # one to four lengths, CSS order (top right bottom left)
radius = "0.3cm"       # rounded corners (DOCX: a roundRect shape; ODT: a text frame
                       # is a draw:custom-shape rounded rectangle holding the text,
                       # LibreOffice's text frames cannot round; its paragraphs and
                       # lists are the shape's text, and each table stands in a text
                       # box of its own in a paragraph of its own, as a shape's text
                       # holds only paragraphs and lists (LibreOffice 24.2 drew no
                       # table after a paragraph in one box holding all the text, as
                       # 0.9.0 wrote it); read back as the frame, 0.9.0's form too)
fit = "cover"          # a picture frame's picture (or the frame's image) in
                       # the frame's box: cover crops, contain letterboxes on
                       # the background; unset, stretched to the frame. A
                       # picture frame's padding and border are its mat:
                       # the picture stands inside them
focal = "30% 70%"      # where the crop or letterbox is centred
margin = "0.2cm"       # the space kept around it when text wraps
clip = false           # print its text past its edges; by default (true) what
                       # does not fit is cut at the frame's edges in the PDF, as
                       # print layout does, and check's overflow still says it.
                       # ODT style:overflow-behavior="clip", DOCX vertOverflow/
                       # horzOverflow="clip" (LibreOffice cuts either way); false:
                       # DOCX "overflow", ODT a custom property inquire:clip:Name
                       # (ODF has no frame whose text runs past it), both read
                       # back, the loss said. A master's fixed frames are not cut;
                       # a rounded frame is cut at its rounded corners (the
                       # PDF's clipping path, the recorded drawing's Clip
                       # radius, Paint's mask).
```

```djot
::: {#Sidebar frame=Sidebar}
Councillors …
:::
```

A pull-quote straddling two columns needs no new mechanism: a
paragraph-anchored frame with `hrel = "page"` placed across the gutter
and `wrap = "around"`, written before the text that wraps round it,
takes its exclusion out of both columns — the text runs on both sides
of it and full width below (pinned by a geometry test; the manual has
the recipe). Rotated furniture is `rotate = 90`/`270` on a page frame;
a barcode field in one is a cover spine's.

Frames on every page (`pages = "all"` or `"after"`) go where a word
processor keeps them, never into the body (where Word would show them
on the first page only and an editor reflowing the text would have to
delete them): **[done]**

* `region = "header"` / `"footer"`: the page style's header or footer
  (above); `region = "margin"`: on every page beside the text (a thumb
  index, a side title), which ODT and DOCX place on the page from the
  header.
* A running frame with no region lying wholly in the top or bottom
  margin is the header's or footer's; one wholly in a side margin is a
  margin frame (`office.BandOf`). The PDF is laid out as before. Not
  when `[page] header`/`footer` give running heads: the header and
  footer are theirs, and such a frame stays where it was (a frame that
  says its region is said not written: `RunningLosses`). A margin frame
  on one page only is a frame of that page's, as any.
* A word processor's page has one header and one footer: of the frames
  of one region (and the same pages) the first that starts at the left
  margin is the header's own text (a header's paragraphs start there;
  DOCX's header and footer distances are its y and the room under it),
  the others and the margin frames are frames placed on the page
  (`hrel`/`vrel = "page"`) anchored in it (a margin frame with no header
  to go in gets an empty one). Read back, each is a running page frame
  of its own again, in the region it sits in (an empty header made for
  them dropped). DOCX keeps no names for a header's or footer's own
  frame: it reads back as `Header`/`Footer` (ODT keeps them).
* `convert --drop-frames header,footer,margin` (or `all`) leaves those
  frames and their text out of an ODT or DOCX, for an editor who
  reflows the text; `margin` takes the margin notes too; said, with
  their names. Limits: a header's frames for page 1 only beside ones
  for every page (`pages = "all"` and `"after"` in one region) still
  share one slot in the writers, the first kept; a patched export
  (same-format, passthrough) keeps its own headers and footers.

The PDF/PNG renderer places them: a page frame on its page, a paragraph
frame at its paragraph (on the next column or page when it does not
fit); text keeps out of a frame's rectangle line by line (`wrap = left`:
text on its left only, `none`: above and below only, `through`: over
it); frames draw in `z` order. That is text over a picture — a
magazine cover: a full-page picture frame (`wrap = "through"`, `z`
below, `fit = "cover"` with its `focal` point) under text frames for
the masthead and cover lines (a higher `z`, a panel's `background`,
`padding` and `radius`), the cover text real, searchable text tagged
as text, the art a figure with its alt; a `{.PageBreak}` before the
body puts it on page 2 while the cover frames keep page 1 (the manual
has the worked example; `render`'s magazine fixture proves it). A page
frame with `wrap = none` at the foot
of the page (a colophon) keeps the text above it, the next column or
page taking the rest. A text frame without a background is written to
an ODT as transparent (LibreOffice paints one without white, hiding
a picture under it). A frame anchored as a character
(`anchor = "char"`, a picture in the line) stays an inline picture with
its `width`/`height`; a text frame set as a character is a block before
its paragraph, and the paragraph marks its place with `[]{frame=Name}`:
the PDF sets it there as a box in the line, tabs pushing it (a logo at
the right margin by a right tab), its foot on the baseline or raised by
its `y`. Inside another frame (a header) frames without a place share a
line, left to right, feet on its baseline. A picture anchored to a
paragraph in a frame or cell is an inline picture with `anchor=paragraph
x=… y=…`: drawn from the paragraph's corner, the paragraph's text going
on under it unless `wrap=through` (an empty paragraph keeps its line
under the picture's top); a box is at least as tall as what is anchored
in it. A frame placed by `y` is placed by its edge (its margin only
counts where it follows the text). DOCX reads text boxes once from the DrawingML shape
(not again from the VML fallback) and an edit is written into both; a
VML-only text box (`w:pict`, older Word and other tools) reads as a
frame too and an edit to its text is written into its `v:textbox`, the
shape kept. A text box whose file gives no size is as wide as its text,
at most the column, and grows with it (written anew: the column's
width), never a zero-wide box.
* `page-break-before` (or `{.PageBreak}`) moves to the next page;
  `frame-break` to the next frame in the chain. `PageBreak` is a class
  but no style: a `{.PageBreak}` line before a block with a style of its
  own (`{.PageBreak}` then `# Title {.Part}`) gives the block both, the
  break and the style (the block's style is its first class that is not
  `PageBreak`). `{.PageBreak}` on a div
  breaks before its first block; an empty `::: {.PageBreak}` div before
  what follows it. ODT and DOCX write it as the paragraph's
  `fo:break-before="page"` / `w:pageBreakBefore` (a div's on its first
  paragraph; before a table or code an empty paragraph that breaks), and
  read a plain break back as `{.PageBreak}` (an empty breaking paragraph
  as the empty div). A break before the
  text's first block is dropped (no empty first page), except when page
  1 holds frames anchored to it by number (a cover): there the text
  starts on page 2, and page-anchored frames keep the pages they name.
  Office suites drop a break before a document's first paragraph, so
  the ODT and DOCX writers put an empty paragraph before such text (in
  DOCX the cover's frame is anchored in it); read back, it goes again.

### 5.1 Slide masters

Slides use the same masters, with named placeholder frames (`title`,
`body`, `notes`) as PPTX layouts and ODP presentation masters do:

```toml
[page]
paper = "13.333in×7.5in"   # 16:9

[master.Title]
frames = [
  { name = "title", x = "1in", y = "2.6in", w = "11.333in", h = "1.4in", style = "SlideTitle" },
  { name = "body",  x = "1in", y = "4.1in", w = "11.333in", h = "1.2in", style = "Subtitle" },
]

[master.Content]
frames = [
  { name = "title", x = "0.6in", y = "0.4in", w = "12.1in", h = "1.1in", style = "SlideTitle" },
  { name = "body",  x = "0.6in", y = "1.6in", w = "12.1in", h = "5.4in" },
]
```

A slide picks its master with `{master=Title}` on its first block; the
first slide defaults to `Title`, the rest to `Content`.

### 5.2 Mapping

| layout.toml | ODF | OOXML (DOCX) | PPTX | SLA |
|---|---|---|---|---|
| `[page] paper`, margins | `style:page-layout-properties` | `w:sectPr/w:pgSz`, `w:pgMar` | `p:sldSz` | `<DOCUMENT PAGEWIDTH…>` |
| master | `style:master-page` | section (header/footer refs) | `p:sldLayout` (+ `p:sldMaster`) | `<MASTERPAGE>` |
| frame with `flow` | text body area; masters' flow frames: linked text boxes (`draw:chain-next-name`) | body; masters' flow frames: linked text boxes (`wps:linkedTxbx`) | placeholder `p:sp` with `p:ph` | text frame `<PAGEOBJECT PTYPE=4 NEXTITEM>` |
| fixed-text frame | `style:header`/`style:footer` or `draw:frame` | header/footer part | shape on the layout | text frame on master |
| frame `background` | `draw:fill-color` | — | `p:bg` | `PCOLOR` |
| `sequence` | pages' `style:master-page-name` | sections | slides' layout relationship | pages' `MNAM` |

DOCX has one flow per section: extra frames export as text boxes
(`wp:anchor`) **[done]**; columns as `w:cols` **[done]**; masters' flow
frames as a chain of linked text boxes **[done]**.

A paragraph frame that is the body's first block, under a page frame
that keeps the text off the top of page 1 (a masthead reserve, `wrap =
"none"`), is drawn by LibreOffice at the column's top, over the
reserve: the paragraph's area starts there, only its lines are pushed
below. A fresh ODT or DOCX sets such a frame (wrap none, no offset of
its own) as a character in a paragraph of its own (DOCX: an inline
drawing, its margins the drawing's), aligned as the frame, and names it
in a custom property (`inquire:lifted:Photo = "paragraph"`; a DOCX
inline drawing has no z, so another keeps it: `inquire:lifted-z:Photo
= "5"`); reading back makes it the paragraph frame it was, aligned as
its paragraph, and drops the holding paragraph, so the model does not
change. The frames waiting for a paragraph (the page frames a DOCX
anchors in the first one) stand in the holding paragraph before it, never
in the text of a text frame written there (0.9.0 put them in the lifted
frame's text box, and they read back inside it). Elsewhere, and in a patch, a
paragraph frame stays one.

Stacking in a fresh ODT: a word processor keeps one stack of all its
drawing objects, and `draw:z-index` is an object's place in it. InQuire
writes each object's rank as its index, unique and dense from 0, in
InQuire's own order (`z`, ties in the document's order, as the PDF
stacks them; pictures in lines and the box inside a rounded frame above
the frames, in the document's order). The page frames, which open the
body, are written in that order, so an importer that takes objects as
they come, one that sets each index as it comes, and one that sorts by
index afterwards all agree. Every frame's style says
`style:run-through="foreground"` (or `"background"` below z 0):
LibreOffice puts a shape that does not say so behind the text, so a
rounded frame (a `draw:custom-shape`) sank under every other frame
(26.8: a colophon under the white reserve; 24.2 reportedly drew the
reserve over the masthead once such a shape came after it). Where an
index is not the frame's `z`, a custom property keeps it
(`inquire:z:Title = "3 8"`: z 3, written at rank 8), and reading back
gives `z = 3` while the frame is still at rank 8 (moved in a word
processor, the new rank is its z). Read back, the page frames come in
their stacking order, which is how they stack anyway. A patched ODT
keeps its objects' indices; a frame written fresh into it gets its `z`
as before.

### 5.3 Overflow, the page report and fitting **[done]**

A document's text going on to the next page, or to the next frame of its
flow, is not overflow: that is how a document flows. `check` reports
overflow only where text does not fit a place that cannot grow: a slide's
body frame (the rest goes on to a page of its own, `slide N`), and a
fixed-text frame (a master's running head or foot) whose text runs past
its foot (`page N`).

`render` says how many pages and words the document has. `--report`
adds a line a page: the top-level block that starts first on it (by
address), the block it continues from the page before when it does not
start with one of its own, and the height its text takes and leaves
free at its foot, in points and in lines of body text (a slide deck:
the page each slide starts on, and which overflow). `--json` always has
these (`page_report`: `page`, `first`, `continues`, `used_pt`,
`free_pt`).

`--fit N` is a check, not a shrink: the PDF is written either way, and
when the document takes more than N pages (a deck: more than N slides,
or a slide overflowing) render exits 1 and says by how much: the height
of the text on the pages past the Nth, the room free at the feet of the
first N, and so about how many body lines to cut (at least the
difference, at most all of it, since keeps may stop text moving into the
free room): `does not fit on 1 page: it takes 2; the 1 page past it
holds 84pt ≈ 5.9 lines of text, the first 1 page has 40pt ≈ 2.8 lines
free; cut about 4–6 lines to fit`. In `--json` as `fit`: `want`,
`pages`, `fits`, `over_pt`, `free_pt`, `over_lines`, `free_lines`,
`cut_lines_min`, `cut_lines_max`, `message`.

A paragraph kept with the next block (`keep-with-next`) starts where
its first line and two more fit, and its last two lines go to the next
page with the next block's first line rather than leave it alone there.
A heading keeps its line and two lines of what follows.

## 6. Data (`data.toml`)

Plain TOML. `{{data.client}}` reads `client`; `{{data.team.lead}}`
nested keys. Rendering to PDF substitutes the value. DOCX and ODT write
the value as text inside a hidden bookmark `_InQ<n>_<field>`, which the
import reads back as the field; `{{page}}`/`{{pages}}` are real fields
(`PAGE`/`NUMPAGES`, `text:page-number`/`text:page-count`). **[done]**
Real data fields (a `w:fldSimple` with the value as its result, ODT
`text:user-field-get`) so the value can be updated in the office suite
**[designed]**.

## 7. Round-trip faithfulness (passthrough)

Importing a client's DOCX/ODT must not flatten it. The rule: **InQuire
patches the original package; it never regenerates parts it did not
change.**

On import:

1. The original package is kept whole at `passthrough/source.docx` (or
   `.odt`, `.pptx`, `.odp`).
2. Every body-level element (paragraph, table, section break, content
   control, …) gets an id, its position in the original body.
   Paragraphs and tables that map are written to `content.dj` with that
   id: `{#p12}`. The imported text of each mapped block is hashed and the
   hash recorded in `passthrough/index.toml`.
3. Elements that do not map (content controls, fields InQuire does not
   know, text boxes, charts, SmartArt, section breaks, …) become a
   passthrough block in the text: `{=raw #p13 kind="w:sdt"}` with a
   one-line preview in a comment. Moving or deleting that line moves or
   deletes the element; its XML is never edited. Only an export back to its own
   format can keep it, so `check` warns (`raw_block`) of every one that
   holds something (text, or an element other than an empty paragraph or
   a section's end): other formats leave it out.
4. Inline pieces of a mapped paragraph that do not map (a field, a
   bookmark, a drawing inside a run) are kept in the index too; if the
   paragraph is edited, InQuire keeps them where their neighbouring text
   still is and `check` warns about any it had to drop.
5. `styles.toml` is generated from the package's styles (properties of
   §4.1 only), and the hashes of each style recorded.

On export to the same format:

* The package's parts are copied unchanged, except `word/document.xml`
  (or `content.xml`), and `styles.xml` when `styles.toml` changed.
* In the body, each block whose id is known and whose text hash is
  unchanged is written as the **original XML, byte for byte**. A block
  that changed keeps its original paragraph properties (`w:pPr`) and the
  run properties of the run it started in, and its text is rewritten. New
  blocks are generated from their style. Blocks removed from the text are
  left out. Order follows `content.dj`.
* A style changed in `styles.toml` is rewritten in `styles.xml`; other
  styles keep their XML.

Acceptance: import → export without edits gives identical parts; one
`set #id` changes exactly one paragraph in `document.xml`. **[done for
DOCX and ODT: points 1–3 and 5 (the preview is the raw block's `text`
attribute), byte-equal parts, pPr and first-run look kept on edit, table
rows spliced; point 4: the opaque pieces are recorded in the index and
`check` warns (`passthrough_lost`) when a block holding them was edited —
designed: keeping them in the edited paragraph. PPTX and ODP: §9.5]**

Anchored frames (§5.0) are blocks of their own though their element
stands inside the paragraph that anchors them; the index records each
frame (`[[frame]]`: name, host element, its place there) and the blocks
of a text frame under `body = "frame/<name>"`. Unchanged, the host's
bytes are written whole; a frame's text edited patches only the
paragraphs inside the frame (in the original frame element, both copies
of a DOCX text box); a frame deleted takes its element out of the host;
a host paragraph edited gets its frames back at its start. **[done for
ODT and DOCX]** An ODT's headers and footers (those of the master page
it starts with and of the one it goes on with) import as page frames
with `region = "header"`/`"footer"` (`pages = "all"`, or `page = 1` and
`pages = "after"`), their text and frames in the frame's div; they live
in `styles.xml`, which is not patched: an edit to them is not exported
and `check` warns (`passthrough_lost`). **[done for ODT; DOCX headers
designed; patching styles.xml designed]**

## 8. Output formats

| Format | Direction | Path |
|---|---|---|
| PDF (documents) | out **[done]** | `render`: model + styles + layout lowered into `typeset`'s boxes (blocks with their looks, spans, floats, the frames) → `typeset` lays out the pages → the PDF writer (`canvas`, `pdfw`) |
| PDF (slides) | out **[done]** | each slide a page of the slide size, frames from the master |
| PNG | out **[done]** | the PDF's `pdf.Drawing` rasterised (`render --png N`) |
| PDF in | in **[done]** | `pdfread` on `pdfparse` (the PDF parser, a patched ledongthuc/pdf, moved here from Lexington with its text runs, columns, reading order, right-to-left lines, small capitals, garbled-layer detection and OCR through Tesseract). A tagged PDF (InQuire's own, accessible ones) is read by its structure tree: headings, paragraphs, lists (numbered from their labels), tables, quotations (a BlockQuote, or a P whose role is a word processor's quote style: LibreOffice tags its Quotations and Word's Quote as P), code (its indents from where its lines stand), figures with their descriptions, captions and picture files (PNG, JPEG as it is), notes, links (a link's text what its annotation's rectangle covers), sub- and superscripts; a frame (a Div: a word processor's text box, a banner over the columns) put where it stands on its page; in a tree that tags no headings (a word processor's paragraphs set by hand), headings told by their size and weight; a tree that leaves text out is not trusted and the file is read as untagged. An untagged one's structure is guessed from how it looks: headings by size and weight, paragraphs by spacing and indents, lists by their marks, columns rebuilt, pictures where they stand (a quotation is not told from an indented paragraph there: nothing on the page says which). Either way: a page's furniture (a tagged PDF's artifacts, an untagged one's running heads and page numbers) is kept as header and footer frames (`region`), the first page's own (a masthead) and the running one (every page, or every page after the first) with its page number a `{{page}}` field (`page-numbers = false` then); a page number alone at the foot is InQuire's own; what fits neither is a note (`convert` says so). A word broken at a line's end with a hyphen is joined, a hyphenated word broken at its hyphen keeps it (by the document's own words: the form it spells elsewhere; a capital after the hyphen, a number, an address, a single letter keep it). A letter drawn out of turn into the hole its line left (a fallback font's glyph, drawn after the line) is read where it stands; letterspaced text reads as words. A simple font's code its ToUnicode maps to more than one character (a ligature, fi) is one glyph, so the word it is in reads whole. `pdfread.ReadLayout` gives the geometry (per page its lines in reading order, each with its box, runs and spans with font, size, weight, colour and rise, its structure element) for filling a template from a PDF of the same layout (TEMPLATES.md). The writer helps: a page's furniture (a master's text, page numbers, a header repeated on each page after its first) is drawn as artifacts, a slide's title tagged as its heading, a quotation as a BlockQuote, a picture's stand-in (one on the web, not fetched) as a Figure whose address is a URL associated file (`/AF`), a word broken at a line's end read with a soft hyphen (ActualText). Not read: styles (a PDF's look is read as structure only), speaker notes (never printed), pictures drawn as vectors or not drawn at all (SVGs InQuire cannot draw: no file to give back) |
| DOCX | in/out **[done]** | own OOXML reader/writer (styles, tracked changes, comments, notes, tables, pictures) |
| ODT | in/out **[done]** | own ODF reader/writer, same coverage |
| PPTX | in/out **[done]** | slide per slide, layouts from masters, notes slides; in with passthrough (§9.5) |
| ODP | in/out **[done]** | `draw:page` per slide, `presentation:notes`; in with passthrough (§9.5) |
| Beamer `.tex` | in/out **[done]** (common subset) | §9.3 |
| Markdown | in/out **[done]** | in: pandoc/Marp conventions, documents and slides; goldmark plus a line pre-pass. Out (`markdown.Write`): CommonMark with pandoc's extensions — YAML front matter, footnotes, pipe tables, fenced divs, heading and picture attributes, `~sub~`/`^sup^`, `{=fmt}` raw blocks, `[@key]` citations kept; portable by default (paragraph and span styles left out), `WriteOptions.Attributes` keeps every attribute and reads back to the same content |
| LaTeX `.tex` | out **[done]** | `latex.Write`: article or report, sections with `\label` ids, figures with captions, footnotes, tables, listings, `[@key]` as `\cite`; the blocks and inlines are `latex.Writer`, which Beamer shares |
| RTF | in/out **[done]** | `rtf`: style sheet (paragraph and character styles, headings by name or `\outlinelevel`), emphasis, lists (`\listtable`, old `\pn`), tables, PNG/JPEG pictures, footnotes, HYPERLINK fields, `\revised`/`\deleted` changes, `\u` Unicode with `\uc` and code pages; no colours, headers or comments |
| Word `.doc` | in/out **[done]** | `doc` (on `internal/cfb`, which reads and writes compound files): Word 97–2003 binary. Read: text in 8- and 16-bit pieces, footnotes and endnotes, field results (HYPERLINK as links, PAGE/NUMPAGES as fields, INCLUDEPICTURE as a linked picture), paragraph and character styles (built-in ones by number, so a localized "Heading 1" is a heading) with their fonts, sizes, colours, indents, spacing and alignment, bold/italic/underline/strike/sub/super, lists, tables, pictures (PNG, JPEG, BMP, EMF/WMF), headers and footers as anchored frames, the page, title and author; Word 6/95 and encrypted files refused; an RTF or DOCX file named `.doc` is read as what it is. Write (nFib 0x00C1, one Unicode piece): a stylesheet with InQuire's styles on Word's built-in ones where they match (Normal, Heading 1–9, Title, Subtitle, Block Text, Footnote Text, Header, Footer, Hyperlink, Strong, Emphasis…) and user styles otherwise, font table, character and paragraph formatting (fonts, sizes, colours, toggles, alignment, indents, spacing, leading, keep-with-next, page break before), the section (paper, margins, columns, a different first page, `[page] first-number`), headers and footers from anchored frames in a header/footer region, footnotes (endnotes as footnotes), lists (LST/LFO), tables and grid tables (widths, borders, spans, header rows), PNG/JPEG pictures in the Data stream (others drawn as PNG; a picture by address as INCLUDEPICTURE), hyperlinks and page fields, SummaryInformation. Not written: comments, tracked changes, other frames, table styles |
| EPUB 3 | in/out **[done]** | `epub`: a chapter a file (split at the highest heading level), nav.xhtml + toc.ncx, CSS from the styles, pictures from the bundle (`assets/cover.*` is the cover), EPUB footnotes; reads EPUB 2 and 3 through the HTML reader |
| FB2 | in/out **[done]** | `fb2`: nested sections from headings, notes body, base64 binaries, tables; lists as marked paragraphs (FB2 has none), read back as lists; any XML encoding in |
| HTML | in/out **[done]** | `html`: one polyglot XHTML5 file, styles as CSS classes from the resolved styles, footnotes as an end list with back links, pictures as data: URIs; read via `x/net/html` (CSS classes back to styles) |
| XLIFF 2.1 | in/out **[done]** | `xliff`: a unit a paragraph, heading, table cell (and a quote's source), ids the package's (read with passthrough); containers as groups; inline formatting as `pc`/`ph` with the Djot they stand for as original data; role notes; quotations with a source `translate="no"`, noted to take their authorised translation; the front matter and pictures beside it, so it reads back on its own; `merge book.xlf --like book.docx` puts the targets back by id with `lang` set (TEMPLATES.md) |
| Scribus SLA | in/out **[done]** | `sla`: Scribus 1.6 (`.sla`, `.sla.gz`); §8.2 |
| SILE | in/out **[done]** | `sile`: SIL source for sile 0.15 (`.sil`; SILE's XML form read too); §8.2 |
| Plain text | out **[done]** | `plaintext`: the text as read, links' addresses after their text, list marks, quotes indented, table cells by tabs, notes numbered at the end; `ShowChanges` keeps tracked changes as shown |
| Braille BRF | out **[done]** | `braille`: a braille book (Braille ASCII/NABCC, CRLF, form-feed pages), title page, TOC with braille page numbers, endnotes, running numbers, 40×25 default; grade-1 tables en/nl/cs/eo/de/fr/es/pt + ja-tenji following liblouis (LGPL data separated, NOTICE), grade 2 refused not approximated; docs/BRAILLE.md |

### 8.0 One model, one typesetter

InQuire has one document model: `model` (blocks and inlines with
attributes), with the style sheet (`style`) and the page layout
(`layout`) beside it in a `bundle`. Every format in the registry
(`formats`) reads into it and writes from it; what a writer needs that
is not text — a title page, where the notes go, the paper, the language,
the program named as the file's generator — is a property of the model,
its styles or its layout (`[page] title-page`, `notes`,
`notes-per-chapter`, `size`; the meta's `lang`; `formats.SetGenerator`),
never a second document.

`typeset` is only the typesetter: line breaking and justification, tab
stops, pages and the frames text flows through, floats the text wraps
around, footnotes (at the page foot, after each chapter or after the
text), tables, pictures, a title page and a tagged PDF's structure, all
drawn through `canvas`. It reads no file format and has no document
model of its own: its input is a lowered box form (`typeset.Doc`:
blocks each with its resolved `Look`, spans of formatted text, floats,
the `Layout`'s frames and callbacks), which `render` makes from a
bundle. Its public surface is that form, `WritePDF`, `PDFFonts` and
`Missing` (what no font can print).

Until v0.3 there were two: Lexington's `prose` package came with its own
Markdown-shaped model and its own DOCX, ODT, HTML and Markdown readers
and writers, and render lowered InQuire's model onto it. prose dropped
styles, ids and whatever it could not show — right for Accolade's notes,
wrong for a client's file — so InQuire wrote its own office formats and
the two drifted. prose became `typeset`; its readers and writers went,
after what they did better moved to the registry (the ODT mimetype
stored first, plain text with numbered notes, the title page, the notes'
places, bibliography entries' hanging indents, GitHub's heading anchors
for Markdown documents). Lexington's Markdown documents (`mddoc`) are
now a bundle written through the registry and `render`.

### 8.0.1 Streaming PDF, and choosing it **[done]**

A long book renders to PDF in bounded memory. `pdfw` has one
serializer and two retention modes: the header, the pages' content
streams in page order, the page dictionaries (shadings, annotations),
the pages tree, the fonts subset from the glyphs used, the pictures,
the graphics states, the structure tree from its compact index, the
outline, the metadata, the catalog, the information dictionary and
the cross-reference table. Resident keeps every page's content and
every mark drawn (`Result.Drawing`, what a PNG and `check` read)
until the end; streaming flushes each page's content stream as the
page is finished, drops it, and records no marks (the Drawing has
the pages' numbers and sizes only). The two write the same bytes,
byte for byte, pinned by a test: what is over a page (a running head
or foot) is drawn as the page is finished in both modes — so its
glyphs take their font codes then — a box's background part on the
page is closed there rather than at its next line, and the
serializer's order is the streamable one in both. A page is truly
finished when it is left: its footnotes are at its foot, its floats
and margin notes drawn, its box parts closed; links to it are
annotations and destinations in the index that stays. Drawing on a
flushed page panics, so a revisit is a bug said at once, not a
corrupt book.

What stays resident streaming is the bound, stated plainly: the
model tree and the lowered typeset tree, the structure index (an
element a paragraph, a marked-content id a page and element), the
fonts and pictures, the notes as laid out, the links and outline,
the result's lines and boxes, and one page's content. It grows with
the document's structure, not with its pages drawn: a 2,805-page,
520,581-word volume of 9,133 prayers streamed at 240 MB peak RSS
where the resident estimate was about 0.9 GB.

What needs the pages first — a table of contents' numbers,
`{{pages}}` in a running head, foot, master's frame or anchored page
frame, `{{section}}` in an anchored frame — settles in measure
passes streamed to nowhere, nothing kept but the numbers, then one
writing pass with them. That is one laying out more than settling
used to take (its last pass was the confirming one, kept whole); no
pass holds the document now. `{{page}}`, `{{section}}` and a part's
numbering in what is over a page need no settling: the page's own
laying out has told them by the time it is left. A one-page document
goes unnumbered and a longer one is numbered in both modes: only the
last page knows it is the last, and it is told so.

Choosing is automatic and said: before laying out, the words and
pictures are counted and the resident size estimated (a baseline, a
calibrated cost a word, an allowance a picture; `render/memory.go`
states the calibration and its measurements). Over the budget —
half the memory available, 256 MB to 2 GB, `--memory 512MB` to say
otherwise — it streams from the start, never switching mid-render;
`--stream` and `--resident` on `render` and `convert` (PDF out)
override. One line on stderr, and `memory` in `--json`, gives the
mode, the estimate, the budget and the process's peak RSS after, so
the estimate can be recalibrated from real runs. `check`, `test` and
`render --png` are resident by construction: they read the marks.

### 8.1 Vector metafiles **[done]**

Office files keep many pictures as metafiles: WMF and EMF in DOCX, PPTX
and RTF (Word's clip art, charts pasted from Excel, OLE objects' previews),
SVM in ODF (the replacement pictures of charts and formulas,
`ObjectReplacements/`) and in LibreOffice's RTF. `metafile` (pure Go, no
import of any format package) reads them: `Decode` tells the kind by the
header and plays the records into a `Picture`, a list of paths (pens and
brushes, fill rules), clips, text runs (face, size, weight, slant, angle,
colour, advances), bitmaps and SVM gradients, in points from the
picture's top left; `Bounds` is its size from the header (WMF's placeable
header, else the window it draws in; EMF's frame; SVM's preferred size).
GDI's state (window, viewport, world transform, map modes, SaveDC, the
object table, path brackets) and SVM's (map modes, Push/Pop by flags,
nested metafiles) are played there, so the two outputs draw the same list:

- `Picture.PNG(dpi)` paints it on a transparent ground with a scanline
  filler of its own (even-odd and non-zero fills; rasterx's scanner has
  no even-odd) and rasterx's stroker; text as the glyphs' outlines in
  the faces the PDF prints it in (below), what they lack from the
  computer's fonts (`pdfw/sysfont`).
- `Picture.Draw(d, x, y, w, h)` draws it into a PDF as vectors through
  `canvas.Doc.DrawVector` (the page's state saved, the rectangle clipped):
  paths as PDF paths, text in embedded faces: an SVG's in the faces found
  for it (below), a metafile's face by its name (EMF, WMF, SVM) in the
  computer's face of that family or its stand-in, else a face of its
  kind (below); characters they lack in embedded system fonts. Never in
  the PDF's standard fonts, which are not embedded: a press, KDP among
  them, turns a PDF with them down (check's `font_not_embedded`),
  bitmaps as images, gradients as bands. A
  `Recorder` records a stand-in picture (the PNG painting) as an Image mark,
  so `render --png` and the desktop show what the PDF prints.

**SVG** is read into the same `Picture` (`DecodeSVG`, kind `svg`), so the
PDF draws it as vectors too, in the text and in a frame: paths (all
commands, arcs included), rect (rounded), circle, ellipse, line,
polyline, polygon; fill, stroke, their opacities and `opacity`, fill
rule, dashes, caps, joins, `currentColor`; presentation attributes and
`style="…"`; groups, `transform`, nested `svg` and the `viewBox` with
`preserveAspectRatio`; `<use>` (of a symbol too); `clip-path`;
linear and radial gradients (by their first and last stop, through
`href` chains, either units); pattern fills (the tile repeated and
clipped to the shape: either units, `patternTransform`, a `viewBox`,
`href` chains; a pattern stroke or text fill prints in the tile's
first colour and is named); text (below); PNG and JPEG pictures it
embeds as `data:`. What it does not draw — a CSS
`<style>` sheet, masks, filters, markers, text on a path, a
linked picture, a gradient's middle stops — is named in
`Picture.Unsupported`, and render and check warn `svg_unsupported` with
those names; the rest is drawn. An SVG that draws nothing as vectors
prints as the picture oksvg rasterises it to, and says so. A picture
that cannot be drawn at all (not a picture, damaged) warns
`picture_unreadable` (a missing one is check's `missing_asset`): the
grey placeholder box is never silent. (0.9.0 drew an SVG in the text as
its raster and one in a frame as an empty box.)

An SVG's **text** prints in the faces its `font-family` list names,
looked up the way the document's text looks up a family
(`DecodeSVGFonts`, given `PDFFonts.Face` or `Family` by typeset): the
computer's faces, a family's metric-compatible stand-in, the
document's own face, the face nearest the weight and slant. The first
family found prints, embedded and subset, and shares the body's subset
when the body uses the same face (`canvas.FaceFile`). A generic family
(`sans-serif`, `serif`, `monospace`…) prints in an embedded face of its
kind, without a warning: the document's own (the body text's face if it
is of that kind, by its shapes: `metafile.FaceKind`, an i as wide as an
m for monospace, an I or l that is a bare bar for sans serif; Courier
Badi, the code's face, for monospace), else the computer's (Liberation,
Arimo/Tinos/Cousine, DejaVu, Noto, in that order), else the Go fonts
built in (Go for serif too: it has none). A list none of whose families
is found prints the same way, by its first family's kind as its name
says (mono, serif, else sans), and warns. Elsewhere (a writer's PNG) the
lookup is the computer's fonts alone (`SystemFonts`). Tspans are read
in the file's order, each in its own fill, stroke, font, size, weight,
slant and letter spacing. A text chunk starts at the text's x/y and at
each tspan that sets one, and is anchored (`text-anchor`) by its width
in the faces that print it; `dx`/`dy` shift what follows. White space
is collapsed as a browser collapses it (kept under
`xml:space="preserve"`). `paint-order="stroke"` (a map label's halo)
draws the stroke as the glyphs' outline under every fill of the text,
so no halo covers a neighbour's letters and the text is read back
once; without it the stroke is drawn over the fill. The `font`
shorthand and numeric and relative weights are read. What prints
otherwise than asked is said with the body text's codes, prefixed by
the picture: `font_substituted` when no family of the list is found
(naming the face used), `font_stand_in`, `font_face`. Not
drawn, and named in `svg_unsupported`: a position list for each
character (it is drawn from its first value), `rotate`, `textPath`,
`tref`. Also not drawn: `word-spacing`, `baseline-shift`,
`dominant-baseline`, `textLength`, kerning (the body text has none
either). A variable font prints at the instance asked, as in the body.

A writer that turns an SVG with text into a PNG (the PNG PowerPoint
gets beside the SVG, RTF, Word 97 `.doc`) draws it through the same
reader (`metafile.DrawableSVG`), so its text is there in the
computer's fonts (not the document's: a writer has no PDF fonts), and
what of its text prints otherwise than asked is in convert's report
("map.svg (drawn as a PNG for RTF): font "Jost" is not on this
computer…"). oksvg, which drops text entirely but draws a gradient's
middle stops, still draws an SVG without text. Formats that keep the
SVG (DOCX, ODT, ODP, HTML, EPUB, SILE) keep its bytes as they are, its
fonts named in it for the application that shows it.

An EMF+ file is drawn by the EMF records it keeps beside its EMF+ ones (a
dual file, as Office writes them); an EMF+-only file draws nothing
(`Picture.PlusOnly`). A WMF that carries the EMF it was made from in its
comments draws that EMF. Unknown records are skipped (`Picture.Skipped`
counts them); a damaged file draws what comes before the damage.

Where they are used **[done]**. A writer whose format cannot show a
metafile's kind puts in its PNG drawing (`Picture.StandIn`: 200 dpi at
the size it is shown, the longer side 2400 pixels at most); one that
draws nothing here (EMF+ only, damaged) is treated as before.

1. **PPTX out**: an SVM (PowerPoint draws WMF and EMF itself) is a
   picture of its PNG drawing, fitted to its box by `Bounds`; the
   original's bytes are kept in an extension part on the picture's
   `cNvPr`, as for the placeholder, and the reader takes the picture
   back as the original. An SVM that does not draw is still the outlined
   placeholder.
2. **RTF out**: EMF as `\emfblip`, placeable WMF as `\wmetafile8`; an SVM
   (or a WMF without its placeable header) as `\pngblip` of its drawing at
   its own size. An SVM → EMF writer would keep it as vectors; there is
   none yet.
3. **PDF out** (documents and slides, through render and typeset): a WMF, EMF or SVM
   picture is drawn as vectors by `Draw` (a block picture, one in a
   line, a master's picture), as wide as the document's `width` says,
   else at its own size, and in a picture frame (an anchored frame
   holding one picture) filling it; `render --png` and the desktop show
   it through the Recorder's stand-in.
4. **Documents out** (`internal/metaview`, a view of the bundle with the
   drawn PNGs beside the metafiles, the pictures naming them with the
   metafile's own width when they give none; the metafile itself left
   out): HTML, EPUB and FB2 show no metafile, so all three kinds become
   PNGs; DOCX shows WMF and EMF, so an SVM becomes its PNG (DOCX has no
   place to keep the original: a round trip through DOCX loses the SVM's
   vectors); ODT shows all three and keeps them as they are. DOCX and ODT
   size a metafile with no width by its own size (not 3 by 2 inches).

### 8.2 Desktop publishing: Scribus SLA and SILE **[done]**

Both map onto the three layers, so a document set in InQuire, Scribus or
SILE keeps its frames.

**Scribus (`sla`).** A page or master page's text frames become
layout.toml frames; a chain of linked frames (`NEXTITEM`/`BACKITEM`) is
one flow, its frames `flow = "main"` on the masters with the pages'
masters as `[[sequence]]` (a second chain becomes page frames; a frame
on one page only, a page frame). Story text becomes content; `STYLE` and
`CHARSTYLE` become styles.toml (based-on, fonts, sizes, spacing,
indents, alignment, colours by name); pictures embedded in the file
(`ImageData`) are taken into the bundle and written embedded again, a
linked one stays linked;
tables, footnotes (Scribus's note frames) and numbered and bulleted
lists map both ways, a list's numbering per level its own `NUMBERING`.
What InQuire has no model for — CMYK colours, shapes
and Bézier paths, lines, layers, Scribus's document settings — is kept
with the source file (passthrough, as the office formats keep theirs):
written back, unchanged stories and items are copied as they were and an
edited story is set anew in its frames. A document written anew has no
link targets (Scribus's text has none), comments or changes.

**SILE (`sile`).** The writer makes SIL source that `sile` typesets with
the plain class and InQuire's support code in the file (`\lua{…}`):
styles as `\inquire:style` with styles.toml's own properties, paragraphs
`\style:Name{…}`, spans `\charstyle:Name{…}`; masters as SILE master
templates whose frames are the flow's chain with the notes' frame under
the first; fixed text, fills and pictures drawn per page; a page frame
on a master of its page whose flow frames go around it; fields (the
number of pages from sile's run before: run sile twice); footnotes,
lists, quotes, verbatim, links, tables whose cells wrap (SILE 0.15 has
no ptable). What SILE has no use for stays in the file for InQuire
(`\begin[type=inquire]{raw}`, which SILE skips): raw content for other
formats, comments and tracked changes, the metadata and data. Read back,
all of it returns; a hand-written file's sections, lists, fonts, links,
notes and verbatim map onto the model, and commands InQuire has no model
for (a `\define`, `\hrule`, a package's own) stay SILE source
(`{=sile}` raw), written back as they were. Not typeset: grid tables'
layout (their cells one after another), frames anchored to the text
(set in it), paragraph borders and backgrounds, syntax highlighting.

Checked by the programs themselves: written files open and render in
Scribus 1.6 headless (`xvfb-run scribus -g -ns -py`, exporting PDF) and
typeset with sile 0.15.13 (`sile_test.go` compares the PDF's words).

## 9. Presentations

### 9.1 Slides in the content model

A document with `kind = "slides"` breaks into slides (`slides.Split`,
the one structure every slide writer lays out: per slide a master, a
title, body blocks and notes blocks) **[done]**:

* a thematic break `---` (or `* * *`) ends a slide; one with an id
  starts a slide that is kept even when empty (§9.5);
* a heading at the **slide level** starts a slide. The slide level is
  meta's `slide-level`, else pandoc's rule: the highest heading level
  that is followed directly by content. A heading with an explicit
  `master=…`, and a first block that is a heading and the only one of
  its level (the deck's title), are left out of that count, so a
  `# Title` followed by a subtitle does not pull the level up to 1.
  Headings above the slide level make section title slides; headings
  below it stay on their slide. With no heading followed by content the
  deepest heading's level is used; with no headings, slides break at
  `---` only. `slide-level = -1` is Marp's rule: breaks only, and a
  heading that opens a slide is its title;
* `::: notes` … `:::` (and a block with `notes=true`) is the slide's
  speaker notes;
* `::: incremental` … `:::` (or a list with `{.incremental}`;
  `.nonincremental` undoes it inside) reveals its items one at a time;
  `. . .` on its own line is a pause. `slides.Steps` numbers the build
  steps;
* `::: columns` with `::: column` children (`width=40%`,
  `width=0.4\textwidth`) lays out side by side;
* the first slide uses the `Title` master, section slides `Section`,
  the rest `Content`; `master=…` on the heading (or on the break or the
  first block that starts the slide) overrides;
* `{slide=new}`, `{slide=same}`, `{slide=skip}` and a `{.slide}` div
  (§10.1 rule 6) are honoured here too;
* raw blocks (```` ```=latex ````, `{=raw …}`) before any content, or
  marked `outside=slide`, stand between slides (a Beamer `\appendix`),
  not on one; footnote definitions go with the slides that cite them.

```
+++
[meta]
title = "Pilot plan"
kind = "slides"
+++
# Pilot plan {master=Title}

Ana Souza · December 2026

## Why a pilot {#why}

{.incremental}
- Six weeks
- Two teams
- One question

::: notes
Stress that the review is built in.
:::

## Budget {#budget}

![Cost per week](assets/cost.png)
```

### 9.2 Markdown slides in

Pandoc and Marp conventions: `---` slide separators, front matter
(`title`, `author`, `date`, `lang`, `marp: true`, `slide-level`, Marp's
`headingDivider`), `<!-- … -->` comments as speaker notes (a leading
`notes:` dropped; Marp directive comments such as `<!-- _class: lead -->`
are not notes and stay as raw HTML), pandoc `::: notes`, `. . .` pauses,
`::: incremental` and `{.incremental}`, `::: columns`, Djot attribute
lines, `{=fmt}` raw code and `` `x`{=latex} `` raw inlines,
`![a](p.png){width=50%}`. A Marp deck gets `slide-level = -1`. A `.md`
is read as the Markdown twin (§3.7): what is in the file is what the
deck holds, so a pandoc deck's front-matter title no longer makes a
title slide of its own (the `markdown.Import` API still does, for a
deck converted into a Djot bundle). Markdown
emphasis is converted to Djot's (`*x*`/`_x_` emphasis, `**x**` strong)
by reading CommonMark with goldmark (tables, strikethrough, footnotes);
a line pre-pass turns what goldmark does not know (fenced divs, pauses,
attribute lines) into markers, so references and footnotes resolve
across divs. pandoc's `~sub~`, `^super^` and bracketed spans
(`[text]{.Style}`) are read too. Markdown with none of the slide
conventions imports as a document; pictures beside the file go into
`assets/`. **[done]**

### 9.3 Beamer

| Beamer | InQuire |
|---|---|
| `\title`, `\subtitle`, `\author`, `\date` + `\titlepage`/`\maketitle` | meta + a `master=Title` slide (subtitle `{.Subtitle}`, author · date) |
| `\section{…}`, `\subsection{…}` | a level-1 (level-2) heading: a section slide; frames are then level 2 (3) |
| `\begin{frame}{Title}` / `\frametitle{}` / `\frame{…}` | `## Title` slide; an untitled frame starts after a `* * *` |
| `\begin{frame}[fragile]`, other options | `fragile=true`, `frame-options="…"` (fragile is implied by code) |
| `itemize`/`enumerate`/`description` + `\item` | lists (description terms bold) |
| `\item<2->`, `\pause`, `[<+->]` | incremental / pause |
| `\textbf`, `\emph`, `\textit`, `\texttt`, `\sout`, `\textsuperscript`, `\href`, `\url`, `\alert` | inline (`\alert` as `[x]{.alert}`) |
| `\includegraphics[width=…]{f}` | picture with `width` (other options kept in `options`) |
| `\begin{columns}`/`\column{…}`/`column` | `::: columns` |
| `\note{…}` | `::: notes` |
| `block`, `alertblock`, `exampleblock` | `::: block {title="…"}` (and the others by name) |
| `center`, `quote` | `::: center`, quote |
| `\footnote` | footnote |
| `verbatim`, `lstlisting`, `minted` | code block (with its language) |
| a simple `tabular` (l/c/r, `&`, `\\`, `\hline`) | table |
| `$…$`, `\(…\)`, unknown commands | raw LaTeX inlines `` `x`{=latex} `` |
| anything else | kept as raw LaTeX ```` ```=latex ```` (between frames: `outside=slide`) and written back verbatim on Beamer output; dropped elsewhere |

The preamble is kept whole in `passthrough/beamer-preamble.tex` and
written back as it was; without one, Beamer output writes a stock
preamble (`ulem` and `listings` when used). Out: a Beamer `.tex` with
the same constructs, for a stock `pdflatex` (not available here; tests
check the text, and Beamer in → out → in gives the same content).
**[done]**

### 9.4 PPTX and ODP out

Each master becomes a slide layout (PPTX `slideLayoutN.xml` on one
`slideMaster1.xml`; ODP `style:master-page`), its `title` and `body`
frames placeholders of the matching type (`title`/`ctrTitle`, `body`
or `subTitle`; ODP `title`, `outline`, `subtitle`), frames with fixed
text shapes on the layout (`{{page}}` a slide-number field). The
bundle's layout is used when it has masters, else
`layout.DefaultSlides`. A slide's body frame is divided among its
content (`slides.Arrange`): runs of text, figures (fitted, aspect kept)
and tables stacked in order, `::: columns` side by side. Lists keep
their levels and numbering; emphasis, strong, code, links, sub/sup and
footnote references are runs; footnotes go small at the foot. Speaker
notes go to `notesSlideN.xml` / `presentation:notes`. Incremental items
and pauses become click-by-click "appear" builds: PPTX `p:timing` by
paragraph (`p:bldP build="p"`), ODP `anim:par` effects on paragraphs
and frames by `xml:id`. Pictures are embedded from `assets/` (PNG,
JPEG, GIF; others show their alt text). **[done]** Checked structurally
(well-formed parts, every relationship target and `r:id`, content
types or manifest, ODP `mimetype` first and stored); no PPTX/ODP reader
is available here to open them.

### 9.5 PPTX and ODP in

A deck is read into the same content as §9.1, by the inverse of the
split (`slides.Join`), at `slide-level = 2` (written in meta):

* every slide starts at an **anchor**: its title as a level-2 heading
  `## Results {#s3}` (level 1 on a Section layout), or, untitled, a
  break with the id, `{#s3}` + `* * *`. A break with an id always starts
  a slide and keeps it even when empty (a blank slide stays);
* `master=…` names the slide's layout where Split's default (Title
  first, Section for level 1, Content after) would differ;
* the body is the slide's shapes in their tree order, each top-level
  block with an id `s3-1`, `s3-2`, …: text shapes (the body
  placeholder, subtitles, text boxes) as paragraphs and lists, a run of
  bulleted paragraphs a list nested by level, numbered ones ordered;
  whether a paragraph has a bullet comes from the paragraph or, when it
  says nothing, from its placeholder (a body placeholder's paragraphs
  do; a title's, subtitle's or text box's do not); runs give emphasis,
  strong, strike, sub/superscript, links, code (a monospaced font), line
  breaks and the slide-number field `{{page}}`;
* pictures become figures with their media in `assets/` (the
  description is the alt text), tables tables (the first row a header
  when the table says so, merged cells empty);
* a group's shapes are read as the slide's own (PPTX `p:grpSp`, ODP
  `draw:g`; patched back inside the group); a picture alone in a link
  (ODP `draw:a`) is a figure in that link;
* charts, SmartArt, media and OLE objects become passthrough
  blocks, `{=pptx #s3-x5 kind=chart text="Chart 4"}`; empty
  placeholders, date, footer and slide-number placeholders, connectors
  and shapes without text are not in the text and stay where they are;
* the notes page's body placeholder is `::: notes`;
* the layouts (ODP: master pages) become `layout.toml` masters with
  their title and body frames (a placeholder without a position takes
  its master's): a layout named with a plain word keeps its name
  (InQuire's own Title, Section and Content come back as such),
  otherwise its type names it (PPTX `title` Title, `secHead` Section,
  `obj` Content) or its words run together (`Two Content` →
  `TwoContent`). The slide size is the page. A layout with more than
  one body placeholder (Two Content, Comparison: placeholders told
  apart only by `idx`) has a body frame for each, `body`, `body2`,
  `body3`… in the layout's order; a slide placeholder finds its frame by
  `idx` (else by type), and its blocks after the first frame's name it,
  `{#s4-2 frame=body2}`. Written back, each body frame is a placeholder
  of its own (PPTX `idx` 1, 2, …; ODP an outline each, in order, an
  empty one kept before a filled one), and the PDF sets each frame's
  blocks in its frame. Regrouped as a document (§10.2) the mark goes.

What the writers make for slides, the readers take back:

* a slide's footnotes are a text box named `Footnotes`, each note a
  paragraph opening with its label in superscript; a reference is its
  own superscript run raised to 35 % (an ordinary superscript: 30 %,
  ODF `super`), which is how a reader tells `x²` from a reference.
  Read back, the box is footnotes again and the raised labels
  references; notes no slide cites go with the last slide;
* a picture that stood in text (a paragraph, list item, table cell,
  title, note) has a box of its own after the text; one the bundle
  lacks is linked (PPTX `r:link`, ODP `xlink:href` outside the
  package); an SVG in PPTX has a PNG drawing of it beside the
  `svgBlip`;
* PPTX embeds only pictures PowerPoint is known to draw (PNG, JPEG,
  GIF, BMP, TIFF, EMF, WMF, SVG with its PNG). Any other (SVM, PICT, …)
  is a light outlined box with its description, named `Picture
  placeholder: <path>`, read back as the picture; its bytes are kept as
  a part of their own (an octet stream), named by a relationship of
  InQuire's type from an `a:ext` of InQuire's URI on the box's
  `cNvPr`, so PPTX → bundle → PPTX/ODP keeps the original. PowerPoint
  ignores the extension; Google Slides drops it (the box stays, the
  original is lost). A metafile renderer will put a PNG drawing in the
  box, as for SVG. ODP embeds every picture as it is.

Passthrough (§7) is kept per slide and per shape: the index records a
slide's anchor, its place in the package and its content hash, and for
each block the shape it came from (`body = "s3/4"`) with the hashes of
its paragraphs. On export to the same format:

* a slide whose content is unchanged is copied with its notes, byte for
  byte; slides follow content.dj's order (the slide list is rewritten
  only when the order or the set changed); a deleted slide's parts,
  relationships and content types go;
* in a changed slide the text shapes are reassembled paragraph by
  paragraph, as DOCX bodies are: unchanged paragraphs keep their bytes;
  a new or edited one takes the paragraph properties of the one it
  replaces when level and bullet agree, and its first run's look. A
  changed picture or table is written again in its place; a shape whose
  blocks were all deleted goes (an emptied placeholder stays, empty).
  Passthrough blocks are kept on their own slide only (moved to another
  slide they are dropped);
* new text on a slide joins the text shape before it (else the body
  placeholder); new pictures and tables go into the layout's body frame;
  a new slide is written on the source's layout of its master's name;
  new notes get a notes page (PPTX: and a notes master if the deck had
  none).

Tested for PPTX: InQuire's own decks read back as the same slides
(master, title, body, notes); an unedited round trip gives the same
parts; one `set` changes one `a:p` of one slide; slides deleted, moved
and added, notes edited; a PowerPoint-shaped sample (a slide order other
than the part names, inherited bullets, split runs, fields, a chart, a
group, a connector, notes with slide-image and number placeholders); a
deck pandoc writes (when pandoc is installed). **[done for PPTX]**

ODP the same way, with these differences. Master pages are the layouts,
named by `style:display-name` (else the style name with `_20_` read as a
space), their frames those of class title, outline and subtitle. The
unit of a text box is one of its top-level elements, a `text:p` or a
whole `text:list` (so editing one item rewrites its list; per-item
styles and `xml:id`s inside it go); lists nest by `text:list`, numbered
where the level style has a number format; looks come from the
automatic text styles. An edited element keeps its start tag (its
paragraph or list style and the `xml:id` animations point at) and the
span its text started in. Shapes on a changed page keep their order;
automatic styles, list styles and ids a patch needs are new names after
a fresh prefix (an existing automatic style with the same XML is
reused), pictures get free names and manifest entries; `styles.xml` is
not patched. InQuire's own ODP writer puts every plain paragraph in a
list without labels (`L0`), so each block is one element. Tested as
PPTX is, with a LibreOffice-shaped sample (display names with `_20_`,
automatic styles for bold and italic, LibreOffice's nesting of outline
lists, notes, a picture, a footer, an empty placeholder, a custom
shape). **[done for ODP]**

Shapes without text (charts, OLE objects, decoration) are not in the
text in ODP, so they cannot be deleted from it. What a deck keeps that
the text does not show: positions and sizes,
fonts and colours of runs (kept on unchanged paragraphs and as the
template of edited ones), animations and transitions (kept on unchanged
slides). What InQuire's own slide writers flatten, so that reading their
output cannot give it back: `::: columns` (read back as the pieces in
order), quotes, headings inside a slide (bold paragraphs), footnotes
(small text at the foot), incremental builds and pauses, code blocks
(monospaced runs), tracked changes (shown settled).

## 10. Documents ↔ slides

Both kinds share the content model, so a conversion is a re-grouping of
the same blocks, keeping their ids. `inquire convert --to slides
report/ deck/` and `--to doc`; `--dryrun` prints the split (which block
goes to which slide or section, and what moves to notes) without
writing. Blocks a conversion leaves unchanged keep their source text.

### 10.1 Document → slides (deterministic rules)

1. **Slide level**: headings at `--slide-level N` (default: meta's
   `slide-level`, else pandoc's rule as in §9.1) start a slide;
   headings above it become section slides; headings below it become
   bold paragraphs on their slide (marked `heading=N`).
2. **Bullets stay**: lists move to the slide as they are.
3. **Paragraphs**: a paragraph of at most `--max-words` (default 30) stays
   on the slide. A longer one moves to the slide's speaker notes, and its
   first sentence stays on the slide as a bullet with `from=<id>` (its
   first `--max-words` words and "…" when the sentence is longer, or
   there is no end mark). The CLI does not invent condensed wording:
   condensing is the assistant's job, done afterwards with `set #id`.
4. **Overflow**: when a slide's content exceeds the body frame (measured
   by laying it out), trailing blocks move to a continuation slide titled
   "<title> (cont.)". **[designed]**
5. **Figures and tables** get their own slide, titled with their caption
   (a picture's alt text, a table's `caption=`, else the slide's title);
   what follows them goes to a continuation slide "<title> (cont.)". A
   figure that opens its slide stays on it. A document without headings is
   converted with Marp's rule (`slide-level = -1`): such a slide starts
   at a break `{made=slides}`, its title the heading that opens it.
6. **Overrides**: `{slide=new}` starts a slide at that block,
   `{slide=same}` keeps it on the previous slide, `{slide=skip}` leaves it
   out; `{notes=true}` sends it to the notes; `{.slide}` on a div makes the
   div one slide; `{.notes}` on a div makes it notes. They are kept in
   the output and honoured by the split (§9.1).
7. Every block keeps its id; a block that was split gets `from=<id>` on
   each part, so the way back can join them.

What the way back needs is written as attributes:

| Rule | Mark | Way back |
|---|---|---|
| 1, a heading below the slide level | `{heading=N}` on a bold paragraph | the heading again |
| 3, a long paragraph | a bullet whose paragraph has `{from=ID}`; the paragraph in `::: notes` after it | the paragraph in the bullet's place |
| 5, a figure's or table's slide, a continuation | a heading `{made=slides}` with a fresh id | dropped |
| a block that had no id and needs one | `{#ID auto-id=true}` | the id dropped |

The output's meta has `kind = "slides"` and the `slide-level` used, so
the split the dry run prints is the split the deck gets.

### 10.2 Slides → document

1. Slide titles become headings at the slide level; section slides at the
   level above (headings keep their levels).
2. Speaker notes become body paragraphs after the slide's content, marked
   `notes=true` so that converting back sends them to the notes again (a
   block with `from=<id>` is replaced by the notes block of that id: the
   original paragraph returns).
3. Bullets stay lists; pauses and `incremental` are dropped; columns
   become their contents in order. Breaks stay.
4. Ids are kept, so `inquire diff` between the original document and the
   round-tripped one shows only what was edited on the slide side.

**[done: both directions, the rules above except overflow measuring
(rule 4) — designed]**. Tested: document → slides → document gives an
empty `inquire diff` (this file included); slides → document → slides
keeps every id and loses only what rule 3 drops; the dry run's slides
are the saved deck's.

## 11. Commands

All commands read a bundle folder, a `.inq` zip, a `.inqs` file (§3.8),
or a `.dj` or `.md` single file (§3.7).
Output goes to stdout unless `-o`. `--dryrun` on any command that writes
prints a unified diff of what would change and exits 0 without writing.
`--json` gives machine-readable output where it makes sense.

| Command | What it does |
|---|---|
| `inquire new [--slides\|--template] PATH` | a fresh bundle or single file; a folder or `.inq` gets a `styles.toml` with the common settings commented; `--template` starts a document with a lead paragraph in its own style, a footnote, a field and a quote with its source |
| `inquire outline DOC [ADDRESS]` | every block: address, kind, style, first words; headings nested (`--json`: `text` the first words, `full_text` the block's whole text); `--inqs`: the document (or the block) as an s-expression tree (§3.8) |
| `inquire get DOC #id` | the block's source text (Djot), exactly as in the file; any address, a structural path too (`steps/1/2`, §3.4); `--inqs`: the block as a tree |
| `inquire get DOC #heading --section` / `--depth N` | the heading and its section in one piece (up to the next heading of its level or higher), as written; `--depth N` keeps sub-sections down to N levels deeper and leaves deeper ones out whole (named on stderr, `omitted` in `--json`; 0: the heading's own text) |
| `inquire set DOC #id < text` | replaces the block's source with stdin; keeps the id unless the new text sets another; `--inqs`: stdin is a tree, replacing a list, table or frame structurally |
| `inquire insert DOC --after #id < text` / `--before` / `--end` | adds blocks; `--pin` gives them ids (§3.4); `--inqs`: stdin is a tree |
| `inquire delete DOC #id` | removes a block |
| `inquire id DOC ADDRESS NEWID` | pins an id on a block reached by position |
| `inquire apply DOC EDITS` | a batch of `set`/`insert`/`delete`/`id`/`accept`/`reject` steps from a TOML or JSON file (`-`: stdin), all or none (§13) |
| `inquire accept DOC ID...` / `--all` | accepts tracked changes by id; comments are removed (§3.2) |
| `inquire reject DOC ID...` / `--all` | rejects tracked changes by id; comments are removed |
| `inquire styles DOC` | the resolved styles (after based-on), with where each is used |
| `inquire check DOC` | problems: duplicate ids, unknown styles, missing assets, unknown fields, broken `#links`, footnotes without text, overflow (§5.3); a list name used once (`list_name_once`), a counter used once that styles.toml does not define (`counter_once`), a continued list written from another number than it goes on with (`list_continues`, §3.9) |
| `inquire check DOC --profile layout [--json]` | and what laying out did, page by page (docs/CHECKS.md, "Layout"): a heading or a table's header row alone at a page's foot, a heading or caption apart from its table, widows and orphans that could not be kept off, sparse pages; always: cells and words broken to fit, lines past their column, pictures set smaller, SVG labels overlapping or cut. Each with its page and (`--json`) its box, read from typeset's trace of every line drawn (`render.Result.Lines`); `print` and `kdp` take the layout profile in |
| `inquire test DOC [--spec spec.toml]` | golden assertions on the laid-out document from a small TOML file (`DOC.test.toml` by default): page count range, strings on pages, no empty pages, the text inside the margins, no check problems of a severity; exit 1 on a failure (docs/CHECKS.md) |
| `inquire check DOC --glossary TERMS [--source SRC] [--lang L]` | a translation against its glossary (TOML, per target language: source term = target term or list, `*` for inflected forms): warns where a place's translation lacks the term; an `.xlf` has both sides, a document is paired with `--source` by place (TEMPLATES.md) |
| `inquire diff A B` | block-level diff keyed by id: moved, changed, added, removed |
| `inquire render DOC [-o out.pdf] [--report] [--fit N]` | PDF; the pages and words, `--report` what each page holds, `--fit N` a page budget (§5.3) |
| `inquire render DOC --png N [-o page.png] [--scale 1.5]` | one page (or slide) as a picture, so a model can see the layout |
| `inquire convert IN OUT [--show-changes] [--portable]` | by extension, through the format registry (§14.1; `inquire help formats` lists them); `--portable`: Markdown for GitHub/pandoc, not the twin |
| `inquire convert FILE.md` / `FILE.dj` | the twin beside it (§3.7), not over one edited since |
| `inquire watch DOC [-o out.pdf\|out.html] [--png N]` | renders again on every save, a line of report each time: pages, words, check's problems |
| `inquire preview DOC [--addr 127.0.0.1:0]` | an HTML preview on localhost that reloads itself on save (server-sent events) |
| `inquire convert --to slides\|doc IN OUT [--dryrun]` | §10 |
| `inquire slots SAMPLE [--json]` | a sample's filler (Lorem Ipsum, "Click here…" prompts, content controls, ODF placeholders, slide placeholders, picture placeholders) as slots: id, container, role, capacity, the sample's text around it, its boxes on the page (TEMPLATES.md) |
| `inquire merge [CONTENT] --like SAMPLE [--data ROWS] [--slots MAP] [--by role\|order\|place] [--dryrun] -o OUT` | the content poured into the sample's slots (or at its `{{content}}`, or as its whole body), its placeholders and MERGEFIELDs filled from the content's metadata and the rows (CSV/TSV/TOML/JSON, `-`): a file a row when OUT holds a `{{field}}`, else one with a page break between rows; the sample's other parts byte for byte; a report of what went where, what is too long, the filler left and the content with nowhere to go (TEMPLATES.md); `--by place`: CONTENT is a filled PDF of the sample's layout, each slot given the PDF's text where it stands; CONTENT an `.xlf` made from the sample: its translation put back by id, OUT of the sample's kind (its format, or for a bundle any of its shapes: folder, `.inq`, `.dj`, `.md`) |
| `inquire convert IN OUT --like SAMPLE` | the same merge without rows |

Exit status: 0 ok, 1 problems found (`check`) or failure, 2 usage.

## 12. Out of scope, and why

* **Spreadsheets.** Joop uses VisiData and Dolt; a table here is a
  document table. Embedded spreadsheet objects pass through untouched.
* **WYSIWYG editing.** The editor is a text editor or a model; `render
  --png` is how the layout is seen.
* **Full TeX typesetting quality** (Knuth–Plass line breaking,
  hyphenation, microtypography): typeset's line breaker is greedy and does
  not hyphenate, so `lang=` has no hyphenation to choose. A later step
  could add hyphenation patterns, chosen by the block's language.
* **Arbitrary fonts.** PDF uses the host's registered faces (the
  command line's Noto Sans text, Courier Badi code and script subsets
  in hostfonts; a browser host's fetched faces, per script through
  FaceForScript), and the computer's faces for the families styles
  and SVG text name (TrueType, OpenType CFF, variable fonts instanced,
  Type 1 converted). No colour emoji: the PDF prints outlines. Rare scripts take a system font at runtime, never a
  bundled one; so does Arabic in proportional text (the computer's
  sans-serif Arabic face, Courier Badi's monospaced Arabic where there is
  none, as in the browser).
* **Office features without a text form**: macros, form controls,
  SmartArt, charts, embedded OLE objects. They survive as passthrough,
  they are not editable.
* **Animations beyond builds** (motion paths, transitions): kept on
  passthrough, never generated.
* **Rendering through LibreOffice/Word.** None exists on the machines this
  runs on; output is checked structurally and with pandoc when present.

## 13. Prior art: OfficeCLI

[OfficeCLI](https://github.com/iOfficeAI/OfficeCLI) (.NET, Apache-2.0) is a
single-binary agent CLI for DOCX/XLSX/PPTX: element paths
(`/body/p[3]/r[1]`, `/slide[1]/shape[2]`), CSS-like queries, `get --depth`
subtrees, `dump` of a file or subtree to batch JSON that `batch` replays
atomically, `view` as HTML/screenshot, `--json` everywhere with
structured error codes, raw-XML access as a last layer, and `{{key}}`
template merge. Ideas only; no code is taken.

Taken from it:

* `--json` on every command, with exit codes 0/1/2 and structured error
  codes in the JSON (`not_found`, `duplicate_id`, `failed` **[done]**;
  finer ones **[designed]**); `check`'s problems carry codes
  (`unknown_style`, `missing_asset`, … **[done]**).
* Subtree addressing: `outline DOC #id` an outline of one section
  **[done]**; `get #id --section` (or `--depth N`) a heading with what is
  under it **[done]**.
* A batch of edits applied atomically: `inquire apply DOC EDITS`
  **[done]**. EDITS is a `.toml` or `.json` file, or `-` for stdin (JSON
  told from TOML by its text). In TOML each step is a `[[step]]` table:
  `op = "set"` with `at` and `text`; `op = "insert"` with `text` and one
  of `after`, `before` or `end = true`; `op = "delete"` with `at`;
  `op = "id"` with `at` and `id`; `op = "accept"` or `"reject"` with
  `ids = [...]` or `all = true`. In JSON the same keys, as a list of steps
  or `{"steps": [...]}`. Unknown keys are refused. Steps run in order on
  the content in memory, each seeing what the ones before left (so a
  positional address means the place at that step). If a step fails (an
  address naming nothing, an id that would be there twice, a step without
  what its op needs) nothing is written and the error names the step,
  from 1: in `--json`, `{"ok": false, "error": {"code", "message",
  "step", "op"}}` with code `not_found`, `duplicate_id` or
  `invalid_edits`. On success `--json` gives `{"ok": true, "result":
  {"written", "diff", "steps": [{"step", "op", "at", "ids"}]}}`;
  `--dryrun` the unified diff of the whole batch.
* Self-correction loop: `check` plays the role of its `validate`/`view
  issues`; `render --png` of its screenshots, without a browser.
* Layers of access: text (content.dj) for nearly everything, raw XML
  only through passthrough.

Where InQuire differs:

* **A text middle format** is the source of truth, not the office XML:
  a model edits Djot and TOML it can read and diff in full, and the
  addresses are ids written in the text rather than element indexes that
  shift when something is inserted.
* **ODF as well as OOXML**, both ways, from the same model.
* **A layout layer** (masters, frames, frame chains) and own PDF/PNG
  rendering in pure Go, no browser.
* **Documents ↔ slides** from one content model, keeping ids (§10).
* **Beamer** in and out, and Markdown slides (pandoc/Marp) in.
* No spreadsheets (§12).

## 14. Format conversion as a library

InQuire should be good enough to stand in for pandoc and Calibre
(`ebook-convert`) for common documents, as a Go library, with no external
program. It need not be perfect.

### 14.1 The registry **[done]**

Package `formats` is one table of every reader and writer, one line a
format (`formats/builtin.go`), and a small API (`formats/formats.go`):

```go
package formats

type Options struct {
    Passthrough bool // keep an office file's package (DOCX, ODT; §7)
    ShowChanges bool // show tracked changes and comments, not accept them
    ReadAsset  func(name string) ([]byte, bool)    // files the input names (pictures); nil: none
    WriteAsset func(name string, data []byte) (string, error) // files the output names (assets/…) → the address to name them by ("" keeps it); nil: dropped
    Warn       func(loss string)  // hears what the writer loses of this document (its Lossy list as it applies); convert says it
}
type ReadFunc func(r io.ReaderAt, size int64, opt Options) (*bundle.Bundle, error)
type WriteFunc func(b *bundle.Bundle, w io.Writer, opt Options) error
type Format struct {
    Name       string   // "rtf", "docx", "markdown", …
    Title      string   // "Rich Text Format"
    Extensions []string // ".rtf"; the first the usual one
    MIME       string
    Read       ReadFunc  // nil: write only
    Write      WriteFunc // nil: read only
    Lossy      []string  // what the format cannot carry
}
func (f Format) CanRead() bool
func (f Format) CanWrite() bool

func Register(f Format)                         // same name: replaces
func All() []Format                             // by name
func Lookup(name string) (Format, bool)          // name, else extension, else MIME
func ByExtension(ext string) (Format, bool)      // ".rtf" or "rtf"
func ByMIME(mime string) (Format, bool)          // parameters ignored
func ForPath(path string) (Format, bool)
func ReadFile(path string, opt Options) (*bundle.Bundle, error)
func WriteFile(b *bundle.Bundle, path string, opt Options) error
func Convert(in, out string, opt Options) error
func CanWritePath(path string) bool
```

Every reader produces the same model (with passthrough where the format
has a package to patch, §7); every writer takes it. Streams carry the
main file; the files beside it (a Markdown or HTML file's pictures, the
`assets/` a Markdown or LaTeX file names) go through `ReadAsset` and
`WriteAsset`, so a program without a file system (WebAssembly) or with
its own storage (Accolade) decides where they live; `WriteAsset` returns
the address the output names a picture by (a `data:` URI, another
folder), and the document written is then a copy, the caller's left
as it was. `ReadFile` and
`WriteFile` fill them in from the path: pictures are read from the
input's folder and never from outside it (a downloaded page cannot pull
other files into the document), and written beside the output. A
folder, `.inq` or `.dj` path is a bundle (`bundle.Load`/`SaveAs`);
`.inq` and `.dj` are also registered for streams (`bundle.ReadZip`,
`WriteZip`, `Text`). `.tex` is one extension with two writers: Beamer
for slides, an article for documents; reading it takes Beamer and
refuses other classes rather than make slides of an article.

`inquire convert` is this registry (`--show-changes`; `inquire help
formats` prints the table); other programs call `formats.ReadFile`,
`formats.Convert`, or `Lookup(name).Read/Write` on bytes, instead of
running pandoc or ebook-convert. No format package imports `formats`.

### 14.2 Matrix and priorities

| Format | Read | Write | Priority | Notes |
|---|---|---|---|---|
| InQuire (.dj, folder, .inq, .inqs) | done | done | — | `.inqs`: the whole bundle as an s-expression (§3.8) |
| Markdown | done | done | — | pandoc/Marp slides too; out: CommonMark + pandoc's extensions |
| PDF | done | done | — | render → typeset; PNG pages; read by its structure when tagged, guessed when not (`pdfread`, §8) |
| XLIFF 2.1 | done | done | — | for translation: text by id, back into the original by `merge --like` |
| DOCX, ODT | done | done | — | with passthrough |
| PPTX, ODP | done | done | — | with passthrough (§9.5) |
| Beamer .tex | done | done | — | |
| **EPUB 3** | done | done | first | XHTML + nav + OPF; EPUB 2 read; covers, pictures, notes as EPUB footnotes (`epub:type`) |
| **FB2** | done | done | first | FictionBook XML: sections, emphasis, notes, binary pictures |
| **HTML** | done | done | first | one file, styles as CSS classes; reading via `x/net/html` |
| **RTF** | done | done | then | the common control words: styles, emphasis, lists, tables, pictures, footnotes, Unicode |
| **LaTeX** | — | done | then | article/report; shares its writer with Beamer |
| **Word .doc** | done | done | then | legacy binary (CFB + Word 97 piece table): text, styles, formatting, lists, tables, notes, pictures, headers and footers, the page |
| **AZW3 (KF8)** | — | 3 | later | PalmDB container + KF8 (EPUB-like XHTML, FDST/skeleton/fragments) |
| **MOBI** | — | 3 | later | the MOBI 6 part of the same container, for old readers |
| PDB (eReader/PalmDoc) | — | 4 | maybe | PalmDoc text is a few lines more on the MOBI container; eReader dropped |
| LRF (Sony BBeB) | — | — | dropped | readers discontinued in 2010; undocumented format |
| LIT (MS Reader) | — | — | dropped | Microsoft retired Reader in 2012; DRM-oriented, encrypted parts |

Order of work after the milestones of this first version: the registry
(moving the CLI's maps into it), then EPUB 3 and FB2 (both XML in a
zip or alone, small, and the formats most asked for), HTML, then RTF,
LaTeX out and `.doc` in (all done), then AZW3/MOBI.

## 15. Later

Long-term direction, not a constraint on the design above. InQuire grows
its own front ends — a GUI and a TUI — into a new office suite from a
new philosophy: word processing for hackers, where the text file is the
document and every view is a view of it. The engine stays front-end
friendly for that: no GUI toolkit in the library, an editable model with
stable ids, layout that can be redone page by page. InQuire is the base
(format, document model, office formats, PDF engine, typesetting, the
`inquire` CLI); Lexington's screenplay support sits on it, and Accolade
uses InQuire as a backend for import and export only.

The audience includes people who loved WordStar and WordPerfect. The
model for the editor is WordPerfect's **Reveal Codes**: the formatted
view and the editable source together, the cursor kept in step between
them. WordStar's **dot commands** (`.pa`, `.mt`, `.he` on lines of their
own) are kin to the attribute lines and the layout layer here: layout
said in the text, in plain words. The front ends are keyboard first,
with selectable keymaps (WordStar's diamond, vim, the common one).

For that cursor sync the library keeps a source↔layout mapping ready:
every block already knows its byte range in content.dj (`Block.Src`);
the next step is to carry source offsets through to every laid-out line
and glyph box (a `Src` on typeset's spans and pieces, recorded in the
drawing beside each text mark), so a click on the page finds its byte
and a byte finds its place on the page. **[designed]**

The general packages came from Lexington (`prose`, now `typeset`, the drawing half of
its `pdf` as `canvas`, `pdfw`, `images`, `cite`, Markdown's `syntax`, the
fonts); the screenplay (`lex`, `fountain`, `rules`, the screenplay
layout) stays in Lexington, which imports InQuire.
