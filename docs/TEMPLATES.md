# Structure, style, and pouring text into a sample

What is built is marked **[done]**, what is not yet **[designed]**:
`inquire slots`, `inquire merge` and `convert --like` work on DOCX, ODT
and PPTX samples; filling from a PDF, restyling and re-laying out a
deck's slides wait.

## Formats carry different halves

A document is *what it says* (structure: headings, paragraphs, lists,
quotes, tables, notes, ids) and *how it looks* (style: fonts, spacing,
colours, masters, headers, page). Formats carry different halves:

| Format | Structure | Style |
|---|---|---|
| `.dj` / `.md` (text only) | full | none (or a `styles.toml` beside it) |
| HTML, EPUB, FB2 | full | some (CSS; FB2 almost none) |
| LaTeX | full | in the class, not the file |
| DOCX, ODT, `.doc`, RTF | partial (styles stand in for meaning) | full |
| `.dotx`, `.ott` templates | a sample | full |
| PPTX, ODP, `.potx` | slides and layouts | full |
| PDF | almost none | full, frozen |

InQuire's bundle already keeps the halves apart: `content.dj` is
structure, `styles.toml` + `layout.toml` are style. So every format can
contribute the half it is good at.

## Pouring **[done]**

```
inquire convert notes.md report.docx --like company-report.docx
inquire convert talk.md talk.pptx --like conference.potx
inquire convert chapter.dj chapter.odt --like house-style.ott
```

`--like SAMPLE` takes the structure from the input and *everything else*
from the sample: its styles, page and sections, masters, headers and footers
(logo, address, `{{page}}`), numbering definitions, theme, fonts, document
properties it should keep. The output is the sample with its body replaced:
the sample's parts are written back through passthrough, byte for byte,
except the body (and what the new body needs: new pictures, notes,
relationships). Unlike pandoc's `--reference-doc`, which only takes the
style sheet, nothing of the sample's look is rebuilt or lost.

How it is done: the slots that live in the package's XML (content
controls, table cells, headers and footers, fill-in labels, ODF
placeholders, slide shapes, picture controls) are written there in
place; then the text of the main flow and of text boxes goes through the
sample's passthrough bundle, which the DOCX or ODT writer patches back
in (only the changed elements are written anew, each over its own
element: its paragraph properties and first run's look kept); then the
placeholders are filled in every part. Tests check the property: every
part but those the report names as changed is the sample's, byte for
byte (`styles.xml`, numbering, settings, theme, headers untouched when
nothing goes there), and a merge that would come out written anew
rather than patched fails instead. A text that adds no picture changes
`word/document.xml` only.

### Roles, not names **[done]**

The new text's blocks have **roles** (heading level, title, subtitle,
quote, list level, caption, note, code, table header…); the sample's styles
are matched to roles, not names:

1. the role's built-in style (Word's `sti`/`w:styleId` for Heading 1,
   Quote, Caption, List Bullet…; ODF's default style names), which also
   finds localised names ("Kop 1", "Überschrift 1", "Título 1");
2. a style the sample *uses* for that role: its outline level, or how its
   own sample text is built (the first big paragraph is its title:
   **[designed]**; the outline level is read);
3. a mapping the user gives, on the command line (`--slots map.toml`,
   its `[like]` table: `Lead = "IntroText"`), or in the bundle's
   `styles.toml` (`[like] Lead = "Intro text"`: **[designed]**).

A content block with no style takes the one its kind is written in
(Heading1, Quote) when the sample has it, else the sample's for its
role; a body paragraph poured into a slot takes the slot's style. The
report lists every mapping (`Heading1 → Kop1`, `Caption → the sample's
body style (it has none for it)`).

A block's own `{.Style}` wins when the sample has that style; when it
doesn't, `convert` says which styles it mapped where and which it could
not place (principle 7: said, not silently dropped).

### Placeholders **[done]**

A sample may mark where the text goes and what fills in around it:

- `{{content}}` (a paragraph holding only that field) — the body goes
  there; the sample's text before and after stays (a cover page, a fixed
  closing section). Without it, the whole body is replaced.
- `{{title}}`, `{{author}}`, `{{date}}`, `{{data.*}}` anywhere in the
  sample, its headers and footers — filled from the input's meta and data.
  In Word these are fields or content controls; in ODF fields or
  user fields; in a sample made by hand, the literal text `{{title}}`.
- A bracketed placeholder among a paragraph's own text ("Dear
  [Name],", "[Your Name Here] prepared this section") is a field named
  by its words, the prompt's own left out: `[Name]` is `data.name`,
  `[Company Name]` `data.company_name`, `[Date]` `date`; a value whose
  name differs only in case and spacing fills it (a CSV's "First Name"
  column fills `[First Name]`). `inquire slots` lists it (`bracket
  [Name]`) in a DOCX or ODT, where a merge fills it (a PPTX's text goes
  through the same filling, not listed nor tested yet), and a
  merge with no value for it keeps it and says so. A paragraph of
  nothing but placeholders is a slot instead (above).
- Word's own: a `MERGEFIELD name` (simple or complex) is `{{data.name}}`
  — read in as that field (the value it shows, when merged once, kept
  as the document's data; Word's `«name»` is no value) and filled from a
  row; one with no value is
  left for Word, and a `data.name` field with no value is written out as
  a MERGEFIELD, so a mail merge made here goes on in Word. TITLE and
  AUTHOR fields take the title and author; a content control is bound
  by its tag (`title`, `date`, `data.place`).
- `{{#if name}}…{{/if}}` keeps its text when the field has a value (not
  empty, `false`, `0` or `no`) and takes it out otherwise: inside a
  paragraph, or as two paragraphs of their own around whole blocks.
- The literal `{{name}}` is found wherever Word split it into runs
  (`{{ti` + bold `tle}}`); the value takes the look of the run it starts
  in.

### One merge, three inputs **[done]**

Pouring and mail merge are one operation — a smart merge of up to three
inputs, each giving the half it is good at:

```
inquire merge CONTENT --like SAMPLE [--data ROWS] -o OUT
```

- CONTENT gives the structure (any readable format; may be left out when
  the sample's own text is the letter);
- SAMPLE gives the look (`--like`; may be left out to keep CONTENT's own:
  **[designed]**, `--like` is needed today);
- ROWS give the values (`--data`: CSV/TSV/TOML/JSON or `-`; one output per
  row, or one combined output with a page break per row).

One output per row when `-o` holds a field (`-o "cert-{{name}}.docx"`,
`{{row}}` the row's number; a value's `/` and the like made safe; two
rows making one name is an error, not an overwrite);
else one document, the rows' one after another, each on a new page
(DOCX; their drawing, bookmark and control ids renumbered; the headers
are the first row's, said in the report when the rows' differ; rows
that add pictures need a file each). A `.dotx`, `.ott` or `.potx`
sample written to a `.docx`, `.odt` or `.pptx` becomes a document.

The report (text, or `--json`) says per output what went where (slot,
role, the content's blocks, words against the slot's capacity: too long
when over a fixed slot's; for an elastic slot of Lorem Ipsum — the
flow, a table cell — the lines the text takes at the slot's words a
line against the lines the filler took, *longer than the sample's*
when it is half again as many and two more at least: a note, not an
error, since the flow and the cell grow, but the layout was drawn for
the filler's length; a prompt or control has no length to measure
against), what had no slot of its own and went on after the block
before it, the filler left, the content with nowhere to go (a table's
cells past the sample's table too), every field filled or left, the
styles mapped, and the parts changed. `--dryrun` shows it and writes
nothing.

`convert IN OUT --like SAMPLE` is the same merge with no rows.

### Slides **[designed]**

For PPTX/ODP the sample gives the masters and layouts; each slide picks
the layout matching its role (title slide, section header, title and
content, two content, picture with caption, blank), by the layout's type
(`p:sldLayout type=…`) first, its name second. The sample's own slides are
dropped unless marked to keep (a closing "Thank you" slide).

Built so far: a deck sample's own slides are filled as slots: the
placeholder shapes' text (title, subtitle, body; a heading goes to a
slide's title, what follows it into that slide's body shape) and
picture placeholders (the shape becomes a picture, cropped to the
placeholder's box as PowerPoint fills one). Picking layouts and making
slides for the content is not built yet.

## Samples full of Lorem Ipsum: slots **[done]**

Most real samples — brochures, newsletters, flyers, CVs, slide decks from a
template gallery — have no `{{content}}` marks. They hold *filler*: Lorem
Ipsum in the body, "Click here to enter a title", "Company Name", a grey
picture, each in its own place, styled by hand and often in a text box.
Replacing that text automatically is where tools fail: they don't know
where one slot ends, what it is for, or how much fits in it.

InQuire turns filler into **slots**:

1. **Find the filler.** Known filler text (Lorem Ipsum and its many
   generators' vocabularies, in any order; the "Click here…/Type your…/
   Insert…" prompts in the languages templates ship in, "Enter your
   name", "Type here"; a paragraph of nothing but bracketed
   placeholders: verb-first ones, "[Type the title]", "[Click here…]",
   "[Write your answer here]", "[Choose …]", "[Your Name]", and the
   noun-first ones Word's gallery uses, capitalised words naming a
   placeholder's thing: "[Document Title]", "[Company Name]", "[Date]",
   "[First Name] [Last Name]"; not a reference "[1]", an editor's
   "[sic]", "[the river]", "[citation needed]", "[...]", a link's text,
   nor a linked "Click here to see the plan"), and the formats'
   own placeholder marks: Word content controls showing their placeholder
   (`w:showingPlcHdr`), ODF `text:placeholder`, PowerPoint placeholder
   shapes (`p:ph`) with their prompt text, picture placeholders. Real Latin
   is not filler: detection needs the known vocabulary, not just
   "not the document's language".
2. **Cut it into slots.** A slot is a spot of filler in one container (a
   paragraph range in the main flow, a text box or frame, a table cell, a
   shape): Lorem Ipsum paragraphs next to each other in one role are one
   slot, but a prompt, a content control or a placeholder is a spot of
   its own, so a run of filler is cut where its kind changes (a
   subtitle's "Click here…" then a body of Lorem Ipsum are two slots,
   never one labelled by the first). The slots cut from one run stay a
   run: content that goes to its first slot is dealt out over it in
   order, each slot taking as many paragraphs as it has of filler and
   the last the rest (by role, in order, and by place alike). Each slot
   has:
   - an **id** (the container's, or a generated stable one);
   - a **role** guessed from its style, size, place and neighbours —
     title, subtitle, heading, body, sidebar, pull quote, caption, name,
     date, address, button, picture;
   - a **capacity**, measured by laying it out: fixed slots (frames, cells,
     shapes) hold about *n* words or lines in their style; the main flow
     and threaded frames are elastic;
   - the **sample's own text before and after**, which stays.
3. **Fill them.** Content blocks go to slots by an explicit
   `{slot=sidebar}` on a block, else by role (title → the title slot, the
   body → the main flow, a quote → the pull-quote slot, pictures → picture
   slots with the frame's size and crop), else in reading order. Each slot
   keeps the style of the filler it replaces, including direct formatting
   on the filler's first run.
4. **Say what didn't fit.** Overflowing slots, slots left with filler, and
   content with nowhere to go are reported (principle 7), never cut off or
   left as Lorem Ipsum silently.

Built: all of the above for DOCX, ODT and PPTX samples, with
`{slot=ID}` on a content block, `--slots map.toml` (`[slots]` gives a
slot a content block, `"#id"`, or a text: a fill-in label, a header)
and `--by role|order`. An id that names no slot is a warning in the
report (text and `warnings` in JSON), never a silent landing: a block
of a slot's run (`p5` in the run p4–p6) goes to that slot; an unknown
id's block goes by its role (or in order) as if untargeted, the
warning saying where it went; a `--slots` text for an unknown id is
not placed and is listed with the content that had nowhere to go. A
picture control gets the picture fitted into
its box (proportions kept); a fill-in line keeps its line; a header
keeps its logo and its page fields. Units with no slot of their own go
on after the block the content before them went to (in a slide, into
its body shape) and are reported as such. Text with nowhere to go
inside a sample's own container (a header of an ODT, which lives in
styles.xml) is reported, not written.

The inference is a guess, so it is visible and correctable:

```
inquire slots brochure.docx            # id, role, capacity, sample text
inquire slots brochure.docx --json     # the same for an assistant
inquire merge text.md --like brochure.docx --slots map.toml -o out.docx
```

This is where an assistant and InQuire meet: InQuire measures ("the
sidebar holds about 80 words, the pull quote two lines of 30 characters"),
the assistant writes text to fit, and `merge --dryrun` shows the result
before anything is written.

### Filling from a PDF of the same layout **[done]**

A common case made for human work: the sample `.docx` holds only filler,
and the real text — the reference language — exists only as a PDF of the
*same* layout, filled. By hand that is copy, paste and fix line breaks, box
by box.

InQuire does it by place on the page:

1. lay out the sample: every slot gets its box on its page (the renderer
   already knows where each frame, cell and paragraph lands) —
   **[done]**: `render.Result.Boxes` holds every block's, frame's and
   table cell's box (`id`, `page`, `x`, `y`, `w`, `h` in points from the
   page's top left; a cell `table/r2c3`), and `inquire slots --json`
   gives each slot its boxes (a DOCX header's or footer's slot its
   paragraph's in the running head or foot, found through the last
   section's references; a part no section uses is drawn nowhere and
   gets a note instead);
2. read the PDF as text with geometry — each line's page, position, font,
   size and colour, with reading order and columns rebuilt, and the PDF's
   own structure tags used when it has them;
3. give each slot the PDF text inside its box (overlap, not exact
   coordinates: the PDF was made from an earlier version of the layout),
   joining lines into paragraphs and undoing hyphenation at line ends; a
   slot's style decides where headings and paragraphs split;
4. report what matched where, slots with no PDF text, and PDF text that
   landed in no slot — and, apart from the sample's own text the PDF
   repeats, the PDF's lines that stand where the sample has its own
   text but say something else: *dropped*, since the sample's text
   stays there. Whatever of the PDF is not in the result is counted in
   a warning at the head of the report, then listed.

```
inquire merge reference.pdf --like template.docx --by place -o filled.docx
```

How it matches (`slots.FromPDF`, the PDF read by `pdfread.ReadLayout`):
the running heads and feet are the lines in the page's margins (the
first page's go to the header and footer slots, page numbers left
out); a text box's slots take the lines standing inside the frame
across the page, near where it is; picture slots the PDF's pictures in
order (a running head's logo and artifacts left out); the main flow —
the sample's top-level blocks in order, slots and its own text — is
matched to the PDF's lines left in reading order by a dynamic
programme, each block a run of lines next to each other, at the least
cost of text unlike the block's style in size and weight, text standing
outside the block across the page, words other than the sample's own
where it has its own text, a number of lines far from what the
sample's layout gives, a slot left empty, a line left over. Exact
coordinates are never needed, so a PDF from another program, with other
fonts and line and page breaks, fills the same slots. Within a slot,
lines join into paragraphs where the gap over a line is wide, a line is
indented or its look changes; a paragraph goes on over a page break
unless the new page's first line starts one (indented, in another look,
or the line before it ended short of the measure: the first word would
have fitted on it), so the paragraphs follow the source, not where the
reference's pages break; a list's marks start its items and are
left out; a hyphen at a line's end is left out before a lower-case word
(a compound's own kept, a soft hyphen dropped); text bolder or more
slanted than its paragraph is strong or emphasis; a fill-in label's
printed leader is left out (the sample's own leader stays). A table's
lines are cut into its rows at the widest gaps and each run goes to the
column it stands in (the columns found from where the PDF's runs
start). The title's text fills `{{title}}`. Tested on the workbook's
PDF made by InQuire and by LibreOffice (a tagged PDF, other fonts, a
page break elsewhere): both give the filled workbook's text exactly.
Not yet: a text box whose lines stand among the flow's across the page
(it is told by its column), more than one picture per slot, OCR'd scans
(read, but untested here). The header's running head fills its slot
from either PDF (DOCX headers and footers are read as header and footer
frames, and InQuire prints them).

The filled document is then an ordinary source for translation
**[done]**:

```
inquire convert book.docx book.xlf --target-lang nl   # XLIFF 2.1, a unit a place, by id
inquire merge book.xlf --like book.docx -o boek.docx  # the translation back into the layout
inquire merge book.xlf --like book/ -o boek/          # or into a bundle (folder, .inq, .dj)
inquire check book.xlf --glossary terms.toml          # the terms it must use
```

The XLIFF file has a unit for each paragraph, heading and table cell
(its id the package's, so it goes back by id), the containers as groups,
inline formatting as protected placeholders (`pc`/`ph`, the original
markup kept as their data), a note on each unit's role. A quotation
with a source (`source=`, or a quote followed by its attribution line)
is `translate="no"` with the note to use its authorised translation:
a published text is not translated anew. The document's settings and
pictures travel with the file, so it also reads back on its own
(`inquire convert book.xlf book.dj`). Merged back, each translated
place keeps its paragraph's look and gets `lang` (the target's; the
source's where a place was left untranslated, a quotation awaiting its
authorised translation for one), and the report lists what was left,
what is still to be put in and what the two sides do not share. The
document's title and language become the translation's: in a `.dj`'s
front matter, in a DOCX's `docProps/core.xml` and default run language,
in an ODT's `meta.xml` and default paragraph style (those parts change
only then). A
quotation's target is never put in, even when the translator (or a tool
filling every target) gave one, or took its `translate="no"` off: the
place stays in the source language, is listed among the quotations
still to get their authorised translation, and the report says the
target was ignored and why (`convert book.xlf` notes it the same way,
and the glossary check does not read it). A DOCX's header and footer
text travel as units of their own and go back into their parts. Not in
the file yet: text inside content controls kept as passthrough; a
picture in a translated paragraph is related anew (`document.xml.rels`
changes, the picture is the same).

The glossary is per target language, the source term with the target
terms that may stand for it (a trailing `*` for inflected forms):

```toml
[nl]
"Spiritual Assembly" = "Geestelijke Raad*"
"junior youth" = ["tieners", "junior jongeren"]
```

`check --glossary` warns (`glossary`) of each place whose source uses a
term and whose translation has none of its target terms, or fewer times;
an `.xlf` has both sides, a translated document is checked against
`--source` by place. The translation's language is `--lang`, else the
one the document declares; when that is still its source's (a
translation made elsewhere, its metadata unchanged), the one most of
its places are marked in, and with none `check` says so rather than
check against the source's terms. A place marked as left in the source
language is no translation, and is not checked.

PDF reading moves here from Lexington **[done]**: its PDF parser
(`pdfparse`: filters including LZW, TeX encodings, encrypted files) and
the general reading (`pdfread`: column and reading-order rebuilding,
garbled-text detection and OCR for scans) are InQuire's, and Lexington
builds its screenplay classification on them. What this step consumes is
`pdfread.ReadLayout`: per page its lines in reading order, each with its
box, its runs and spans (font, size, bold, italic, colour, raised or
lowered) and, in a tagged PDF, its structure element (H1, P, LI, TD, …).

## The other way: restyling **[designed]**

`inquire restyle doc.docx --like house-style.docx` keeps a document's text
and swaps its look for the sample's — the same matching by role, run on an
existing document. A bundle can do the same by taking another bundle's
`styles.toml` and `layout.toml`.

## Tests **[done]**

Real templates from LibreOffice's template gallery and Word's built-in
templates where their licences allow, localised samples (Dutch, German,
Portuguese style names), a letterhead with a logo and address in the
header, a slide master with five layouts; the property that a poured
document's non-body parts equal the sample's byte for byte.

Built: `testdata/templates`, made by `internal/workbook` (invented text
only): a workbook sample full of filler (Lorem Ipsum, "Click here"
prompts, content controls, a picture control, a sidebar text box, a
table, fill-in lines, a header with a logo and a footer with page
numbers), the same filled in English and as plain Djot, a Dutch sample
(Titel, Kop 1, Citaat…), a certificate with MERGEFIELDs, `{{…}}` split
across runs and `{{#if}}` with its rows, an ODT with `text:placeholder`
and a PPTX with `p:ph` prompts; the filled workbook's PDF by InQuire
and by LibreOffice as references for filling by place. Real gallery
templates and a five-layout master: **[designed]** (none with a licence
that lets them be committed yet).
