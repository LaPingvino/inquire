"use strict";
const $ = (id) => document.getElementById(id);
const SAMPLE = `+++
[meta]
title = "The Harbour Ledger"

[styles.paragraph.Lead]
based-on = "Body"
size = 13
italic = true
color = "#123a6d"
+++

# The Harbour Ledger

{.Lead}
A short book about a port, its clerks, and the book they kept
for ninety years.[^ledger]

[^ledger]: The ledger itself is in the municipal archive, shelf 4.

## Chapter one: low water

The harbour ledger opens in 1841, in a hand so careful that the
ink seems ruled rather than written. Every boat that entered was
entered twice: once for the tide, and once for the truth.
`;

function esc(s) {
  return String(s ?? "").replace(/[&<>"']/g, (c) =>
    ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
}

function run() {
  const src = $("src").value;
  const outline = JSON.parse(window.inquireOutline(src));
  const check = JSON.parse(window.inquireCheck(src));
  const html = JSON.parse(window.inquireHTML(src));

  if (!outline.ok) {
    $("blocks").innerHTML = `<p class="status">Parse error: ${esc(outline.error)}</p>`;
  } else {
    $("blocks").innerHTML = outline.entries.map((e) => {
      const cls = ["block", e.kind === "heading" ? "heading" : "", e.style ? "styled" : ""].join(" ");
      const meta = [e.address, e.kind, e.level ? "level " + e.level : "", e.style ? "." + e.style : ""]
        .filter(Boolean).join(" · ");
      return `<div class="${cls}" style="margin-left:${(e.depth || 0) * 18}px">
        <div class="meta">${esc(meta)}</div>
        <div class="text">${esc(e.full_text || e.text)}</div></div>`;
    }).join("") || `<p class="status">Empty document.</p>`;
  }

  if (!check.ok) {
    $("problems").innerHTML = `<p class="status">Check error: ${esc(check.error)}</p>`;
  } else if (!check.problems.length) {
    $("problems").innerHTML = `<p class="status">Check: no problems found.</p>`;
  } else {
    $("problems").innerHTML = check.problems.map((p) =>
      `<div class="problem ${esc(p.severity)}"><span class="sev">${esc(p.severity)}</span>
       <code>${esc(p.code)}</code> ${p.address ? esc(p.address) + ": " : ""}${esc(p.message)}</div>`
    ).join("");
  }

  $("preview").srcdoc = html.ok ? html.html : `<p>Preview error: ${esc(html.error)}</p>`;
}

async function boot() {
  $("src").value = SAMPLE;
  try {
    const go = new Go();
    const result = await WebAssembly.instantiateStreaming(fetch("inquire.wasm"), go.importObject)
      .catch(async () => {
        const bytes = await (await fetch("inquire.wasm")).arrayBuffer();
        return WebAssembly.instantiate(bytes, go.importObject);
      });
    go.run(result.instance); // never returns; core registers its functions first
  } catch (err) {
    $("status").textContent = "WASM core failed to load: " + err;
    return;
  }
  const wait = setInterval(() => {
    if (window.inquireReady) {
      clearInterval(wait);
      $("status").textContent = "Core ready — check and preview run locally in your browser.";
      run();
    }
  }, 30);
}

$("run").addEventListener("click", run);
$("sample").addEventListener("click", () => { $("src").value = SAMPLE; run(); });
$("download").addEventListener("click", () => {
  const a = document.createElement("a");
  a.href = URL.createObjectURL(new Blob([$("src").value], { type: "text/plain" }));
  a.download = "document.dj";
  a.click();
  URL.revokeObjectURL(a.href);
});
$("file").addEventListener("change", async (ev) => {
  const f = ev.target.files[0];
  if (!f) return;
  $("src").value = await f.text();
  run();
});
let timer;
$("src").addEventListener("input", () => {
  clearTimeout(timer);
  timer = setTimeout(() => { if (window.inquireReady) run(); }, 400);
});

if ("serviceWorker" in navigator) navigator.serviceWorker.register("sw.js");
boot();
