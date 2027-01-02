#!/bin/sh
# Build the GitHub Pages site into _site/ from repo sources.
# Nothing generated is committed: landing/PWA shell from site/static,
# manual and docs rendered by InQuire itself from docs/, example
# pages rendered from site/examples/*.dj, WASM core from site/wasm.
# Usage: site/build.sh [output-dir]   (default: _site)
set -eu
cd "$(dirname "$0")/.."
OUT="${1:-_site}"
rm -rf "$OUT"
mkdir -p "$OUT/docs" "$OUT/examples" .site-build

echo "== inquire binary"
go build -o .site-build/inquire .

echo "== static shell"
cp site/static/* "$OUT/"

echo "== wasm core"
GOOS=js GOARCH=wasm go build -trimpath -ldflags="-s -w" -o "$OUT/inquire.wasm" ./site/wasm
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" "$OUT/wasm_exec.js" 2>/dev/null \
  || cp "$(go env GOROOT)/misc/wasm/wasm_exec.js" "$OUT/wasm_exec.js"

echo "== manual + docs (rendered by InQuire from repo sources)"
.site-build/inquire convert docs/manual/manual.dj "$OUT/docs/manual.html"
for md in docs/*.md; do
  name="$(basename "$md" .md)"
  [ "$name" = "README" ] && continue
  .site-build/inquire convert "$md" "$OUT/docs/$name.html"
done
# Internal doc links point at .md sources in the repo; on the site
# they are the generated .html pages beside them.
for html in "$OUT"/docs/*.html; do
  sed -i.bak -E 's/href="([A-Za-z0-9_.-]+)\.md"/href="\1.html"/g; s/href="manual\/manual\.dj"/href="manual.html"/g; s/href="\.\.\/README\.md"/href="..\/"/g' "$html"
  rm -f "$html.bak"
done

echo "== docs index"
cat > "$OUT/docs/index.html" <<'EOF'
<!DOCTYPE html>
<html lang="en"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>InQuire documentation</title>
<link rel="icon" href="../icon.svg" type="image/svg+xml">
<link rel="stylesheet" href="../style.css"></head>
<body>
<header class="site"><div class="wrap">
  <a class="brand" href="../"><img src="../icon.svg" alt="">InQuire</a>
  <nav class="main"><a href="../app.html">Try it in the browser</a>
  <a href="manual.html">Manual</a>
  <a href="https://github.com/LaPingvino/inquire">GitHub</a></nav>
</div></header>
<main class="wrap"><section>
<h2>Documentation</h2>
<p>Rendered at build time from the repository sources by InQuire
itself — what you read here is what the current code says.</p>
<table class="map">
<tr><td><a href="manual.html">Manual</a></td><td>Every command and flag, the document model, styles, frames, formats.</td></tr>
<tr><td><a href="CHECKS.html">Checks and tests</a></td><td>Every check code, profiles (layout, print, fogra39/47, houses), and the test assertion language.</td></tr>
<tr><td><a href="DESIGN.html">Design</a></td><td>Why the format is shaped this way; done/designed markers say what is built.</td></tr>
<tr><td><a href="WEB.html">Web and WASM</a></td><td>What exists today for the browser and embedding; what is design only.</td></tr>
<tr><td><a href="gui-design.html">GUI design</a></td><td>The LyX-style structured desk, first iteration. Design only.</td></tr>
<tr><td><a href="TEMPLATES.html">Templates</a></td><td>Slots, pouring text into a sample, mail merge, XLIFF round-trip.</td></tr>
<tr><td><a href="SECTIONS.html">Sections</a></td><td>Sections, master pages, frames, section-bound openers.</td></tr>
<tr><td><a href="DIAGRAMS.html">Diagrams</a></td><td>DOT graphs, maps, and their checks.</td></tr>
<tr><td><a href="OCR.html">OCR</a></td><td>PDF import and OCR structure evidence (tompouce); no OCR by default.</td></tr>
<tr><td><a href="BRAILLE.html">Braille</a></td><td>Braille books (BRF): grades, languages, cells and lines.</td></tr>
<tr><td><a href="CORPUS.html">Corpus</a></td><td>The test corpus: what it proves and how it is kept.</td></tr>
</table>
</section></main>
<footer class="site"><div class="wrap">InQuire documentation, generated from source.</div></footer>
</body></html>
EOF

echo "== examples (generic fixtures, rendered close-up)"
for dj in site/examples/*.dj; do
  name="$(basename "$dj" .dj)"
  cp "$dj" "$OUT/examples/$name.dj"
  .site-build/inquire render "$dj" --png 1 -o "$OUT/examples/$name.png" >/dev/null
done

rm -rf .site-build
echo "built $OUT:"
du -sh "$OUT"
find "$OUT" -type f | sort
