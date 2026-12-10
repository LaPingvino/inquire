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
