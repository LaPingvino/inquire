# Sections, parts and page roles [designed]

Word and ODF disagree on how a document changes its pages, and converters
lose meaning in the gap between them. InQuire keeps the *meaning* — why a
writer changes pages — in a form neither format owns, and lets each writer
spell it out the way its format does.

## What people mean by a "section"

Behind every Word section break or ODF page-style change sits one or more of
five separate intentions:

| Intention | Example | Word spells it | ODF spells it |
|---|---|---|---|
| **This content is a part of its own** | front matter, a chapter, an appendix | a section break | a paragraph naming a master page |
| **Pages look different here** | landscape table, wider margins | the section's `sectPr` | another page style |
| **Running content changes** | a chapter title in the header; no header on a chapter's first page | headers per section (first, even, default), *Link to Previous*, `titlePg`, document-wide `evenAndOddHeaders` | header, header-left, header-first per page style; the *next style* chain (First Page → Default) |
| **Counting restarts or changes form** | roman front matter, arabic body | page number restart and format per section | page number restart on a paragraph, format per page style |
| **The text flows differently, mid-page** | two columns under a one-column intro | a *continuous* section break | `text:section` with columns |

Each format tangles some of these together. Word ties all five to one range;
ODF ties running content to the page's look and keeps flow apart. InQuire
keeps them apart, so each converts on its own.

## The model

### Parts: where content belongs

A part starts at a block marked `{part=name}` and runs until the next part
starts (parts are a row, like Word's sections; a document without marks is
one part). The mark may be on a div that holds the part's content
(`::: {part=front}` … `:::`): the part starts at the div's first block,
as if marked there, and runs on past the div's end until the next part
starts (a div does not end a part). ODT and DOCX have no div: read back,
the mark is on that first block. What a part *is* lives in `layout.toml`:

```toml designed
[parts.front]
master = "Plain"
start = "right"            # page | right | left | continue
numbering = { restart = 1, format = "lower-roman" }

[parts.body]
master = "Chapter"
start = "right"
numbering = { restart = 1, format = "decimal" }

[parts.wide]               # a landscape table in the middle
master = "Landscape"
start = "page"
numbering = "continue"
```

`start = "right"` is the intention ("chapters open on a right-hand page");
the blank page it may need is a *page role*, not content.

**[done: `start`, `numbering` and `master`]** A part's `start` (`page`,
`right`, `left`, `continue`) and `numbering = { restart, format }` are
laid out; its `master` binds its first page to that master (the part
starts on a new page on it, on the side `start` asks; the pages after
it fall back to the layout's sequence until the next part or a block's
own `{master=name}` binding, which is the same binding without a
part). The master's variants by role below still wait. `page-break-before = "recto"`
(or `"verso"`) on a style or block is the same start without a part: a
blank page is put in when the next page is on the other side. A blank page
has no running head or foot, no page frames (a frame anchored to it is
said, `frame_on_blank_page`), and its footnotes go on. `[page] pad-pages =
4` pads the count with blank pages to a multiple (signatures).

**[done] Running heads and feet without masters.** `[page] header` and
`footer`, or `header-recto`/`header-verso` and `footer-recto`/`footer-verso`
(right-hand and left-hand pages, by the PDF's parity: the title page
counts), are text with fields — `{{page}}` in the part's form, `{{pages}}`,
`{{section}}` and `{{subsection}}` (the level-1/2 heading first begun on the
page, else the one in force), `{{title}}`. They print in styles Header and
Footer (HeaderRecto… when defined) and are the roles `left`/`right` below
in short. An *opening page* (its text starts with a level-1 heading or a
part) prints what `[page] openings` leaves: `footer` (default), `header`,
`both`, `none` — the role `first`. Blank pages print neither.

**[done] In ODT and DOCX** (office.Sections): a section starts at a
part, a side's break and an opening level-1 heading on a new page. ODT
says it with master pages (Standard the running one, `header-left` for
verso, `num-format` per number form; a section's first paragraph names
its opening or side master, `page-usage` right/left, `page-number` for a
restart); DOCX with a `w:sectPr` per section (`type` oddPage/evenPage/
nextPage, `pgNumType`, `titlePg`) and default/even/first header parts.
The layout's own keys ride along in a custom property (`inquire:running`)
and come back as written; a foreign office file's sections still read as
the last section's headers. LibreOffice decides recto and verso by the
page *number*, not the sheet, and shows a DOCX section's first-page
header only where the page style changes: a section that changes
nothing else (no restart, no new form) gets the running head on its
opening page there. Not checked in Word. The section break is a paragraph
of its own, 1pt high.

### Masters and page roles: what a page looks like

A master is a page design (size, margins, columns, frames for headers and
footers — as today). It may have **variants by role**; the renderer picks one
per page:

1. `first` — the first page of a part;
2. `left` / `right` — by page parity, when the master is `pages = "facing"`;
3. `blank` — a page inserted only to honour `start = "right"`/`"left"`;
4. the master itself otherwise.

```toml designed
[master.Chapter]
based-on = "Plain"         # inherit everything not said here
pages = "facing"

[master.Chapter.first]     # chapter openings: no header
frames = []

[master.Chapter.left]
# header frame with {{part.title}} on the outer edge …
```

**Inheritance is `based-on`, like styles.** Word's *Link to Previous* is a
part whose master is based on the previous part's and overrides only what
changed; ODF's *next style* chain is a master's `first` variant. Neither is
expanded into copies, so both survive a round trip.

### Counters: how pages are numbered

**[done for the one part a document has today]** layout.toml's `[page]
first-number` is the document's `numbering.restart`, and `[page]
number-first-page = false` is its master's `first` variant without the
page number; when parts come, they become the first part's.

**[done]** `numbering` on a part restarts or continues the page counter and sets its
form (`decimal`, `lower-roman`, `upper-roman`, `lower-alpha`, `upper-alpha`).
`{{page}}` shows the part's form; `{{pages}}` the document's total;
`{{part.pages}}` the part's (not yet). `[page] number-format` is the form
before any part restarts it; the PDF's page labels follow both.

### Flow regions: columns mid-page

`::: {columns=2 gap=0.5cm}` around blocks changes the flow without starting a
page — Word's continuous section break, ODF's `text:section`. A flow region
never changes page size, margins or running content; when an imported
continuous break does, it becomes a part with `start = "continue"`.

## Converting

| From | Becomes |
|---|---|
| Word section | a part (its break kind → `start`) with a master; a header not linked to the previous section makes the master override it, a linked one inherits by `based-on`; `titlePg` → a `first` variant; `evenAndOddHeaders` → `pages = "facing"` with `left`/`right` |
| Word continuous break changing only columns | a flow region |
| ODF paragraph with `style:master-page-name` | a part start |
| ODF page style with *next style* | a master with a `first` variant (First Page → Default) |
| ODF header-left / header-first | `left` / `first` variants |
| ODF `text:section` with columns | a flow region |

Writers expand the model the other way: DOCX writes one `sectPr` per part
(and per flow region), linking headers where the master inherits; ODT writes
page styles with their *next* chain and `text:section`s; `.doc` writes SEPX
per part; PDF just renders the roles. Passthrough still keeps an unedited
file's original section markup byte for byte.

## Beyond both

Kept apart, the five intentions combine in ways neither format can say
natively. Each of these renders in InQuire's own PDF; a writer for a format
that can't say it expands it into what that format can (an extra section, a
field, a fixed text) and keeps the intention beside it, so InQuire → Word →
InQuire comes back whole.

- **Blank pages that are really blank.** `start = "right"` may insert a page;
  its `blank` role has its own design (none, or "This page intentionally left
  blank"). Word prints the section's header on an odd-page break's blank
  page; ODF uses the next style.
- **Facing pages per part.** Word's odd/even headers are one switch for the
  whole document; a part here may be facing (chapters) while another is not
  (a landscape appendix).
- **A `last` role.** The last page of a part gets its own variant ("continued
  in…", a colophon footer); both formats need field tricks for that.
- **Running heads from the content.** `{{heading}}` (the heading in force on
  the page, LaTeX's `\markright`), `{{heading.first}}`, `{{part.title}}` —
  Word needs STYLEREF fields, ODF chapter fields, each with their own limits.
- **Nested parts and counters.** Book → part → chapter, each with its own
  counter and form (`II-3`, `A.4`); Word's sections are one flat row.
- **Roles from what a page holds.** A master variant for pages where a table
  continues (`table-continued`: "…continued" in the header) or that hold a
  full-page figure (no header over it).

## Tests

Real files from LibreOffice's and Apache POI's test suites and bug trackers
built to break this, plus hand-made stress documents: a thesis (roman front
matter, chapters opening on the right with no header on the first page),
a landscape table mid-document, a newsletter whose two columns start
mid-page, and odd/even headers with a different first page.
