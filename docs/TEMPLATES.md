# Structure, style, and pouring text into a sample [designed]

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

## Pouring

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

### Roles, not names

The new text's blocks have **roles** (heading level, title, subtitle,
quote, list level, caption, note, code, table header…); the sample's styles
are matched to roles, not names:

1. the role's built-in style (Word's `sti`/`w:styleId` for Heading 1,
   Quote, Caption, List Bullet…; ODF's default style names), which also
   finds localised names ("Kop 1", "Überschrift 1", "Título 1");
2. a style the sample *uses* for that role: its outline level, or how its
   own sample text is built (the first big paragraph is its title);
3. a mapping the user gives, in the bundle's `styles.toml`
   (`[like] Lead = "Intro text"`) or on the command line.

A block's own `{.Style}` wins when the sample has that style; when it
doesn't, `convert` says which styles it mapped where and which it could
not place (principle 7: said, not silently dropped).

### Placeholders

A sample may mark where the text goes and what fills in around it:

- `{{content}}` (a paragraph holding only that field) — the body goes
  there; the sample's text before and after stays (a cover page, a fixed
  closing section). Without it, the whole body is replaced.
- `{{title}}`, `{{author}}`, `{{date}}`, `{{data.*}}` anywhere in the
  sample, its headers and footers — filled from the input's meta and data.
  In Word these are fields or content controls; in ODF fields or
  user fields; in a sample made by hand, the literal text `{{title}}`.

### One merge, three inputs

Pouring and mail merge are one operation — a smart merge of up to three
inputs, each giving the half it is good at:

```
inquire merge CONTENT --like SAMPLE [--data ROWS] -o OUT
```

- CONTENT gives the structure (any readable format; may be left out when
  the sample's own text is the letter);
- SAMPLE gives the look (`--like`; may be left out to keep CONTENT's own);
- ROWS give the values (`--data`: CSV/TSV/TOML/JSON or `-`; one output per
  row, or one combined output with a page break per row).

`convert IN OUT --like SAMPLE` is the same merge with no rows.

### Slides

For PPTX/ODP the sample gives the masters and layouts; each slide picks
the layout matching its role (title slide, section header, title and
content, two content, picture with caption, blank), by the layout's type
(`p:sldLayout type=…`) first, its name second. The sample's own slides are
dropped unless marked to keep (a closing "Thank you" slide).

## Samples full of Lorem Ipsum: slots

Most real samples — brochures, newsletters, flyers, CVs, slide decks from a
template gallery — have no `{{content}}` marks. They hold *filler*: Lorem
Ipsum in the body, "Click here to enter a title", "Company Name", a grey
picture, each in its own place, styled by hand and often in a text box.
Replacing that text automatically is where tools fail: they don't know
where one slot ends, what it is for, or how much fits in it.

InQuire turns filler into **slots**:

1. **Find the filler.** Known filler text (Lorem Ipsum and its many
   generators' vocabularies, in any order; the "Click here…/Type your…/
   Insert…" prompts in the languages templates ship in), and the formats'
   own placeholder marks: Word content controls showing their placeholder
   (`w:showingPlcHdr`), ODF `text:placeholder`, PowerPoint placeholder
   shapes (`p:ph`) with their prompt text, picture placeholders. Real Latin
   is not filler: detection needs the known vocabulary, not just
   "not the document's language".
2. **Cut it into slots.** A slot is a run of filler in one container (a
   paragraph range in the main flow, a text box or frame, a table cell, a
   shape) with:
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

### Filling from a PDF of the same layout

A common case made for human work: the sample `.docx` holds only filler,
and the real text — the reference language — exists only as a PDF of the
*same* layout, filled. By hand that is copy, paste and fix line breaks, box
by box.

InQuire does it by place on the page:

1. lay out the sample: every slot gets its box on its page (the renderer
   already knows where each frame, cell and paragraph lands);
2. read the PDF as text with geometry — each line's page, position, font,
   size and colour, with reading order and columns rebuilt, and the PDF's
   own structure tags used when it has them;
3. give each slot the PDF text inside its box (overlap, not exact
   coordinates: the PDF was made from an earlier version of the layout),
   joining lines into paragraphs and undoing hyphenation at line ends; a
   slot's style decides where headings and paragraphs split;
4. report what matched where, slots with no PDF text, and PDF text that
   landed in no slot.

```
inquire merge reference.pdf --like template.docx --by place -o filled.docx
```

The filled document is then an ordinary source for translation: each slot's
text out by id (or as XLIFF), translated, and back with `apply`.

PDF reading moves here from Lexington **[done]**: its PDF parser
(`pdfparse`: filters including LZW, TeX encodings, encrypted files) and
the general reading (`pdfread`: column and reading-order rebuilding,
garbled-text detection and OCR for scans) are InQuire's, and Lexington
builds its screenplay classification on them. What this step consumes is
`pdfread.ReadLayout`: per page its lines in reading order, each with its
box, its runs and spans (font, size, bold, italic, colour, raised or
lowered) and, in a tagged PDF, its structure element (H1, P, LI, TD, …).

## The other way: restyling

`inquire restyle doc.docx --like house-style.docx` keeps a document's text
and swaps its look for the sample's — the same matching by role, run on an
existing document. A bundle can do the same by taking another bundle's
`styles.toml` and `layout.toml`.

## Tests

Real templates from LibreOffice's template gallery and Word's built-in
templates where their licences allow, localised samples (Dutch, German,
Portuguese style names), a letterhead with a logo and address in the
header, a slide master with five layouts; the property that a poured
document's non-body parts equal the sample's byte for byte.
