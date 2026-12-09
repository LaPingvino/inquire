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

## Install

```sh
go install github.com/LaPingvino/inquire@latest
```

(While InQuire uses an unreleased Lexington branch, build it from a
checkout with `../lexington-inquire` beside it; see `go.mod`.)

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
`layout.toml`, `data.toml`, `assets/`) or zipped (`report.inq`):

```sh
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
echo 'We propose a pilot of *eight* weeks.' | inquire set report.dj summary-text --dryrun
echo 'We propose a pilot of *eight* weeks.' | inquire set report.dj summary-text
inquire insert report.dj --after summary-text < more.dj
inquire delete report.dj summary/3
inquire id report.dj summary/2 budget  # pin an id on a block reached by place
```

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

## Checking and comparing

```sh
inquire check report.dj    # duplicate ids, unknown styles, missing pictures,
                           # unknown fields, broken #links, notes, overflowing frames
inquire styles report.dj   # resolved styles (after based-on) and where they are used
inquire diff old.dj new.dj # block-level changes keyed by id: changed, added, removed, moved
```

## Rendering

```sh
inquire render report.dj                  # report.pdf
inquire render report.dj --final          # tracked changes accepted, comments left out
inquire render report.dj --png 1          # page 1 as report-1.png, to look at the layout
inquire render report.dj --png 2 --scale 2 -o page2.png
```

The PDF is laid out by Lexington's prose writer with Noto Sans: each
paragraph in the look its style resolves to, footnotes at the page foot,
tracked insertions underlined and deletions struck through. With a
`layout.toml`, text flows through the master pages' frames:

```toml
[page]
paper = "a5"

[master.Default]
frames = [
  { name = "left",  x = "1cm",   y = "1.5cm", w = "6cm", h = "17cm", flow = "main" },
  { name = "right", x = "7.8cm", y = "1.5cm", w = "6cm", h = "17cm", flow = "main" },
  { name = "foot",  x = "1cm",   y = "19.6cm", w = "12.8cm", h = "0.6cm",
    text = "{{title}} — {{page}}/{{pages}}", style = "Footer" },
]
```

## Status

Built: the format (content, styles, layout, data; three bundle shapes),
outline/get/set/insert/delete/id/styles/check/diff with `--json` and
`--dryrun`, PDF and PNG rendering with styles and master frames. See
DESIGN.md's **[done]**/**[designed]** markers for the rest.

## Licence

MIT OR GPL-3.0-or-later, as Lexington.
