# The test corpus

`testdata/corpus/` holds real documents, freely licensed, for every
format InQuire reads or writes, and a few hand-made ones in its own
format. A harness runs each through every format and keeps the gaps
visible without turning the build red.

## Running it

```sh
go test ./internal/corpus -run Corpus -v           # committed files: the table at the end
go run ./internal/corpus/fetch                  # download the larger part into the cache
go test ./internal/corpus -run CorpusFetched -v    # ...and run it
```

CI runs only the committed part (`go test ./...`). `TestCorpusFetched`
skips, with a message, when the cache is empty, and under `-short`.

For each file the harness runs these cells, each guarded against
panics and hangs (`$INQUIRE_CORPUS_TIMEOUT`, default 5m):

| cell | passes when |
|---|---|
| `read` | the file's format (its extension) reads without error |
| `check` | the document has blocks and `inquire check` finds no errors (duplicate ids, notes without text, broken links, missing pictures) |
| `tree` | the document is the tree the reader built, exactly, and the tree its Djot reads back is that tree but for what `sexpr.Normalize` lets through; else one structural path (`doc/list[3]/item[1]/list[2]: :number "i" ≠ "a"`, counted from 1, DESIGN.md §3.8) |
| `bundle` | the bundle written as `.inqs` and as `.inq` reads back the same bundle, nothing normalised: document, meta, every layer, every file; as a folder, the document its Djot reads back and the rest the same |
| `dj`, `inq`, `inqs`, `docx`, `odt`, `epub`, `fb2`, `html`, `tex`, `pdf`, … | the writer writes it (a PDF starting `%PDF-`); where the format has a reader too, reading it back keeps ≥ 99 % of the words, adds ≤ 5 %, and loses no pictures |
| `pptx`, `odp` (write-only) | the writer writes a non-empty file |

The formats are the CLI's own importers and converters, so a format
registered there joins the run by itself. Text is compared as words
(NFC; a CJK character is a word; punctuation, pictures' descriptions,
comments and raw content for another format left out; fields filled,
tracked changes accepted), as multisets: a writer may move footnotes.

The table (`go test -v`, or `INQUIRE_CORPUS_REPORT=/path/prefix` to write
it to a file) has a line per input format and a column per cell,
counted as `pass/fail/known`; `+N` counts XPASSes; `-` means not run (no
reader for the input yet, or the read failed). Below it, every failing
and known cell with its reason.

## Known failures

A gap that is understood is written into the file's manifest entry, so
the test stays green and the gap stays listed:

```toml
known.tex = "Beamer reader decodes non-ASCII byte by byte: mojibake"
known.read = "encrypted: no password support"
```

A known cell that passes is reported as XPASS: remove its line. With
`INQUIRE_CORPUS_STRICT=1` an XPASS fails the test. A new writer or
reader shows up as new cells: fix what fails or record it as known.

## Golden files

The hand-made documents (`testdata/corpus/dj/stress-*.dj`) cover every
block and inline kind of the model, styles, layout masters, data
fields, slides, pictures and many scripts (`TestSyntheticCoverage`
checks the kinds). For each, `testdata/corpus/golden/<name>/` holds its
outline and its text after a round trip through each format that reads
and writes. A change to a reader or writer that changes what survives
shows as a diff; when the change is right:

```sh
go test ./internal/corpus -run CorpusGolden -args -update
```

## Adding a file

1. Check the licence at the source (the licence of a repository does
   not always cover files attached to its bug reports) and pin the URL
   to a commit or release, so the bytes never change.
2. Committed or fetched:
   * **committed** (`testdata/corpus/<format>/<name>.<ext>`): smaller
     than 200 KB, and a public-domain or permissive licence: `PD`,
     `CC0-1.0`, `MIT`, `BSD-2-Clause`, `BSD-3-Clause`, `Apache-2.0`,
     `CC-BY-3.0`, `CC-BY-4.0`, `Unlicense` (the list is `Committable` in
     `internal/corpus/manifest.go`). The committed corpus stays under
     8 MB.
   * **fetched** (`fetch = true`): larger files, and copyleft ones
     (`MPL-2.0`, `GPL-*`, `LGPL-*`, `CC-BY-SA-*`, `LPPL-1.3c`), which
     are never committed. They are downloaded into
     `$INQUIRE_CORPUS_CACHE`, else the user cache folder
     (`~/.cache/inquire-corpus` on Linux), and checked against their
     hash.
   * anything whose licence is unclear stays out, but for documents
     InQuire's author wrote and posted publicly himself: licence
     `unknown (author …, posted publicly …)`, fetched only.
3. Hash it and add an entry to `testdata/corpus/MANIFEST.toml`:

   ```sh
   go run ./internal/corpus/fetch -hash testdata/corpus/docx/new.docx
   ```

   ```toml
   [[file]]
   name = "docx/new.docx"               # <format>/<file>; the folder is the extension
   url = "https://raw.githubusercontent.com/owner/repo/<commit>/path/new.docx"
   source = "Project name (https://...)"
   licence = "Apache-2.0"
   attribution = "The Apache Software Foundation"   # when the licence asks
   stresses = ["tables", "merged-cells", "footnotes"]
   sha256 = "..."
   size = 12345
   notes = "bug attachment (tdf12345)"
   ```

4. `go test ./internal/corpus` checks the manifest against the files:
   every committed file listed and hashed, licences and sizes within
   the policy. Then run the corpus and record what fails as known.

The fetcher says what it is in its User-Agent, waits two seconds between
downloads from one host (longer when a server answers 429), and is only pointed at sources that allow scripted downloads
(Git hosts, release assets, APIs). Sites that ask for a human, such as
Project Gutenberg's, are not used.

Private documents (client files, the Lexington corpus) never go here,
committed or fetched.

## Stress tags

`stresses` uses these words, so a search finds every file for a
feature: styles, numbering, nested-lists, tables, merged-cells,
footnotes, endnotes, tracked-changes, comments, fields, headers-footers,
sections, columns, frames, frame-chains, images-png, images-jpeg, images-svg, images-emf,
math, rtl-arabic, rtl-hebrew, cjk, cjk-vertical, devanagari, emoji,
hyperlinks, bookmarks, toc, large, prose; for slides masters, layouts,
notes, slide-tables, pictures, charts, group-shapes, overlays,
incremental; for ebooks cover, nav, notes, endnotes, poetry, epub2,
epub3; malformed and encrypted for files that should fail cleanly.

## What is in it

About 160 files: some 85 committed (about 3 MB) and 75 fetched (larger,
or under copyleft licences). By format: DOCX (python-docx, Apache POI,
Tika, docx4j, LibreOffice), Word .doc (POI, Tika, LibreOffice;
encrypted, malformed and Word 95 files included to fail cleanly), RTF
(POI, Tika, LibreOffice, pandoc), ODT (ODF Toolkit, Tika, LibreOffice),
PPTX (python-pptx, POI, Tika, ShapeCrawler, Open-XML-SDK, LibreOffice),
ODP (ODF Toolkit, odfdo, LibreOffice), Beamer decks (beamer, metropolis,
Persian, Arabic and Chinese decks), Markdown documents and slides
(pandoc, Marp, Slidev, reveal.js, GitHub Docs, translated READMEs),
EPUB 2 and 3 (IDPF samples in Arabic, Hebrew, Japanese, Devanagari,
MathML; Tika and vers-one fixtures), FB2 (Chekhov, pandoc, FBReader
help in Chinese and Ukrainian), HTML (Wikipedia in six languages, W3C
layout requirements, MathML Core, US Code, Standard Ebooks). Each
entry's `stresses` and `notes` say what it is for; `source` names the
licence file it was checked against.

Gaps: no Devanagari in office formats, no RTL PowerPoint with real
text, no committable real-world EPUB (the real books are fetched).

## Licence texts

`testdata/corpus/LICENSES/` holds the licence texts and notices the
committed files need (Apache-2.0 with the POI, Tika and ODF Toolkit
NOTICE files; MIT with each file's copyright line) and a table of every
committed file with its licence and attribution. A new committed file
adds its row there, and its copyright line to `MIT.txt` when it is MIT.
