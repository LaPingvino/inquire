# InQuire documentation

Start at the [README](../README.md) front door: quickstart, when to
reach for InQuire, feature map, and the agent loop. Then:

| Document | What it covers |
|---|---|
| [manual/manual.dj](manual/manual.dj) | The manual: every command and flag, the document model, styles, frames, formats, man page at the end. Itself an InQuire document — `inquire render docs/manual/manual.dj`. |
| [CHECKS.md](CHECKS.md) | Every `inquire check` code, profiles (layout, print, fogra39/47, houses), and the `inquire test` assertion language (pages, fill styles, ink, anchors…). |
| [DESIGN.md](DESIGN.md) | Why the format is shaped this way; **[done]**/**[designed]** markers say what is built. |
| [WEB.md](WEB.md) | Web/WASM and embedding: what exists today, what is design-only. |
| [gui-design.md](gui-design.md) | The GUI design, first iteration (LyX-style desk, preview, collab). Design only — nothing built. |
| [TEMPLATES.md](TEMPLATES.md) | Slots, pouring text into a sample, mail merge, XLIFF translation round-trip. |
| [SECTIONS.md](SECTIONS.md) | Sections, master pages, frames, section-bound openers. |
| [DIAGRAMS.md](DIAGRAMS.md) | Diagrams: DOT graphs, maps, and their checks. |
| [OCR.md](OCR.md) | PDF import and OCR structure evidence (tompouce); no OCR by default. |
| [BRAILLE.md](BRAILLE.md) | Braille books (BRF): grades, languages, cells/lines. |
| [CORPUS.md](CORPUS.md) | The test corpus: what it proves and how it is kept. |

Built into the program: `inquire help`, `inquire help formats`,
`inquire help apply`, `inquire help cite`, `inquire help inqs`.
