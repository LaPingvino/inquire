# Braille (BRF) out

`inquire convert book.dj book.brf` typesets a document as a braille
book: Braille ASCII (NABCC) bytes, CRLF line endings, a form feed
between pages — the file a braille display or embosser reads with its
table set to US, because the cells are already braille. Proper
capital and number signs are used throughout (that is the point of
BRF: no dot-7/8 computer-braille hacks for capitals and digits).

```
inquire convert book.dj book.brf --braille-lang cs --cells 40 --lines 25
```

- `--braille-lang`: the table's language. Default: the document's
  `lang`. A `lang=` span or block is set in its own table when one
  exists, so a Czech quotation in a Dutch book keeps its háčky.
- `--braille-grade`: 0/1, uncontracted (below). Default 1; German
  grade 0 is Basisschrift (letters only), grade 1 Vollschrift (the
  one-cell digraphs sch, ch, au, eu, ei, äu, ie, st).
- `--cells`: cells a line, default 40. `--lines`: lines a page, the
  page-number line among them, default 25.

## What a book looks like

- A title page when `layout.toml` asks for one (`[page] title-page`),
  title and author centred a third down the page, unnumbered.
- A table of contents from the document's `::: toc` div, in the
  preliminary pages (roman page numbers from ii), entries with dot
  leaders and the body page each heading actually lands on, in
  braille numerals. The body restarts at arabic 1.
- Level-1 headings start a new page; levels 1–2 are centred.
  Paragraphs indent two cells. Lists hang. Footnotes become endnotes
  with `(n)` markers. Running page numbers sit top right, with the
  number sign. Links keep their address after their text; pictures
  and diagrams keep their alt text/caption; tables are rows of cells
  separated by `|` (braille table layout is not built; `convert`
  says so). A character the table cannot say is written as dots 26
  and said, never silently dropped.

## Languages and grades

Grade 1 (uncontracted) tables: English (UEB), Nederlands, Čeština,
Esperanto, Deutsch (grade 0/1 above), Français (BFU intégral),
Español, Português, and Japanese tenji (`--braille-lang ja-tenji`:
kana input — gojūon, dakuten/handakuten/yōon prefixes, sokuon,
chōon; katakana folds to hiragana, as tenji does not distinguish
them; kanji have no tenji reading and are warned about, because
converting them needs a reading dictionary — helipad's job in the
browser, not a document converter's; no kantenji).

The assignments follow the corresponding liblouis grade-1 tables;
the table data lives in `braille/tables.go` and `braille/tenji.go`
with provenance and licence in `NOTICE` (liblouis tables are
LGPL-2.1-or-later; InQuire is MIT, the data is kept separate).
Emphasis is signed per run with its end sign where the table has
one; full typeform passage rules are table-engine work. Shared
punctuation follows the international base, not yet each language's
own liblouis punctuation — the generator's job, with the vectors. Long words split at the line end without syllable
hyphenation yet.

## Grade 2 (and 3): the roadmap, honestly

Contracted braille is where a hand table would lie, so
`--braille-grade 2` is refused with an error today, never
approximated. The path to it, scoped:

**What exists in liblouis.** Contracted tables ship for, among
others: English UEB grade 2 (`en-ueb-g2.ctb`, and GB/US/NZ
variants), German Kurzschrift (`de-g2.ctb` over a 380 KB
`de-g2-core.cti`), French (`fr-bfu-g2`/`Fr-Fr-g2.ctb`), Spanish
(`es-g2.ctb`), Danish (`da-dk-g2.ctb`), Welsh (`cy-cy-g2.ctb`),
Afrikaans (`afr-za-g2.ctb`), Irish (`ga-g2.ctb`), Arabic
(`ar-ar-g2.ctb`), Korean (`ko-g2.ctb`). Grade 3 exists as English
`en-g3.ctb` in liblouis; most other "grade 3" systems (German
Kurzschrift is already the contracted level) are national
conventions rather than separate liblouis tables. Dutch, Czech,
Esperanto and Portuguese have no contracted liblouis table to copy —
grade 1 is their literary norm in practice, which is why they are
in the starter set as they are.

**What a Go implementation needs.** Two honest routes:

1. *Rule interpreter*: parse the liblouis table language in Go
   (`letter`, `word`, `partword`, `begword`/`midword`/`endword`,
   `always`, `context`, multipass, emphasis classes, capital/number
   modes) and vendor the tables with their notices. Wasm-safe,
   deterministic, full coverage including grade 2/3 — and a real
   project: the opcode set is big, and a partial interpreter
   mistranslates *quietly*, the worst failure mode for a braille
   book a reader cannot proof against print.
2. *Generated contraction dictionaries*: at dev time, run liblouis
   over a word list and emit whole-word wordsigns (and safe
   groupsigns) as Go data, applied only where the whole word
   matches. Much smaller, testable word by word — but contractions
   are contextual (a groupsign legal mid-word may be illegal across
   a syllable or compound boundary, shortforms inflect, capital and
   emphasis modes interact), so a dictionary subset is only safe
   where it is validated against liblouis output vectors, word by
   word, and refused everywhere else.

**Validation either way**: shared test vectors
`{lang, grade, input, cells}` generated by liblouis itself (helipad
runs liblouis in the browser and offers every grade its tables
provide, so it is the reference), consumed by InQuire's Go tests. A
disagreement is a bug found by CI, not by the reader. Until one of
the routes lands behind those vectors, grade 1 done correctly beats
grade 2 done approximately.

## Sharing with helipad

helipad (the web tool) runs liblouis in the browser for paste-and-go
conversion in a hundred-plus languages; InQuire BRF is the
book-typesetting sibling. They share test vectors and table
provenance, so the two cannot drift apart unnoticed.
