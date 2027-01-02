# The InQuire site (GitHub Pages)

Landing page, documentation and the slice-1 PWA shell. Everything
generated is built from repo sources at build time — no committed
copies to go stale:

```sh
sh site/build.sh          # builds _site/ (gitignored)
python3 -m http.server -d _site 8000   # look at it locally
```

What the build does (`site/build.sh`):

- copies the hand-written shell from `site/static/` (landing,
  `app.html`, CSS/JS, manifest, service worker, icons);
- builds the WASM core from `site/wasm/` — a small main over
  `bundle`/`edit`/`check`/`html`, not the whole CLI — plus Go's
  `wasm_exec.js`;
- renders the manual (`docs/manual/manual.dj`) and every
  `docs/*.md` to HTML **with InQuire itself**, rewriting internal
  `.md` links to the generated pages;
- renders the generic example documents in `site/examples/`
  (book, magazine, dictionary) to page PNGs for the landing page.

The KDP guide is not in this repo, so the site does not link it;
the houses registry and `docs/CHECKS.md` carry the KDP rules here.

## Publishing (maintainer's switch)

Nothing publishes itself. To go live: repository Settings → Pages →
Source: **GitHub Actions**, then run the *Pages* workflow
(`.github/workflows/pages.yml`) or push to `main` touching
`site/`/`docs/`. The workflow builds with the same script and
deploys `_site/` via `actions/deploy-pages`.

## Honest state

The PWA is the structured desk, slice 1 of
[docs/gui-design.md](../docs/gui-design.md): document tabs, a
flexible importance-ordered ribbon, outline | blocks |
source/check/preview panes, status bar; open/save `.dj` (picker
and drag-drop), edit blocks in place, retype/restyle/insert/move/
delete, undo — every mutation a core node operation
(`edit.GUI*` via one stateless `inquireOp` wasm call) splicing
only the touched block's bytes, so unedited blocks stay
byte-identical. Widgets are Polymer-style vanilla custom
elements (`site/static/widgets.js`): properties down, events up,
a template per widget, no framework and no build step. Real
core, in-browser, no account, installable, offline after first
load. Canvas preview, direct manipulation, merge UI and
collaboration are design only. PDF export is not offered: the
core is font-free and this host registers no faces.
