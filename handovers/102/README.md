# 102 — Olavo trial: Markdown ↔ Djot escapes literal brackets (InQuire v0.16.0, 2026-12-12)

Source: Olavo, via his assistant Isaac, draft report for
LaPingvino (not sent as a GitHub issue); Joop forwarded it
2026-12-12. Real document: 634-line / 5,622-word Portuguese
Markdown worldbuilding "bible", private; experiments on a copy,
original unchanged. Muĉjo re-verified the minimal repro below
on local `inquire v0.16.0` — exact match. Olavo's build:
`main` f3adb59 (`v0.16.0-1-gf3adb59`), Go 1.27.5, Ubuntu 24.04.

## 1. Markdown ↔ Djot round trip escapes literal brackets — VERIFIED

Every literal `[` / `]` in text comes back escaped. In Olavo's
doc: 80 labels `**[Decidido — 2026-12-10]:**` →
`**\[Decidido — 2026-12-10\]:**`, diff on 170 lines.
Semantically unchanged, second round trip stable, nothing lost —
but README says `.md` / `.dj` twins "convert both ways without
loss", and escaped spelling is noisy to read/edit by hand.

Minimal repro alongside: `in.md`, `out.dj`, `back.md` as produced.

```markdown
# Title

- **[Decided — 2026-12-10]:** bold bracketed label.
- [plain bracketed] text.
- A [link](https://example.com) and a citation [@key].
```

```sh
inquire convert in.md out.dj
inquire convert out.dj back.md
diff -u in.md back.md
```

Actual `back.md`: first two bullets escaped (`\[Decided …\]`,
`\[plain bracketed\]`); real link and citation `[@key]` pass
through untouched, as they should. Escaping already happens in
the `.dj` output; Markdown writer keeps it.

Expected: literal brackets that do not form a link, span,
citation, footnote or reference come back unescaped, so the
round trip is byte-identical — or, if escaping is a deliberate
safety choice, README's "without loss" claim says spelling may
gain escapes.

Possible direction (Olavo/Isaac): both writers escape `[` and
`]` unconditionally in text (`textEscaper` in `djot/write.go`
and `mdtext/writeinline.go`). Escape only where brackets would
be read back as markup — e.g. followed by `(`, `[`, `{`, or
forming a citation/footnote/reference. Ambiguity cases
(shortcut reference links, spans with attributes) need care;
citation handling in `escapeText` already shows the pattern of
leaving a recognised form alone.

## 2. Positives — from Olavo's trial

- `outline`: 47 blocks, heading addresses with accents
  (`#14-língua-khvrumar`, `#7-vestimenta`).
- `check`: ok. `get … 7-vestimenta --section`: exact section.
- Surgical `set` by address with `--dryrun`: only addressed
  block changed; sensible warning that positional `#…/1` can
  name another block once earlier blocks move.
- `render`: clean 14-page PDF in 0.77 s; DOCX/ODT/EPUB/HTML
  conversions all succeeded.
