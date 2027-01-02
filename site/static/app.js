"use strict";
/* InQuire structured desk, slice 1 (docs/gui-design.md) — controller.
   Widgets (widgets.js) are declarative custom elements: this file
   sets their properties (data down) and listens to their events
   (intent up). Every mutation is a node operation in the core
   (edit.GUI* via inquireOp), splicing only the touched block's
   bytes; the shell holds tabs, selection, undo and panes, and
   invents no representation the .dj source can't say. */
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

## Chapter one: low water

The harbour ledger opens in 1841, in a hand so *careful* that the
ink seems ruled rather than written. Every boat that entered was
entered twice: once for the tide, and once for the truth.

- Tides, twice a day
- Boats, as they came
- Debts, until they were paid

> A port is a promise the land makes to the sea.

| Year | Boats | Notes |
|------|-------|-------|
| 1841 | 312 | first full year |
| 1842 | 298 | the hard winter |

[^ledger]: The ledger itself is in the municipal archive, shelf 4.
`;

const NEW_DOC = `# Untitled

Write here. Select a block and press Enter to edit its source;
the ribbon changes its type and style, inserts and moves blocks.
`;

const TEMPLATES = {
  paragraph: "New paragraph.",
  heading: "## New heading",
  list: "- First item\n- Second item",
  quote: "> Quoted words.",
  table: "| Column | Column |\n|--------|--------|\n| cell | cell |",
  footnote: "[^note]: The note text.",
};

let docs = [];      // {name, src, dirty, history[], future[], selected, state}
let active = 0;
let editing = -1;
let statusMsg = "Loading the WASM core…";
const narrow = window.innerWidth <= 700;
const panes = { outline: !narrow, source: !narrow, check: true, preview: false };
const doc = () => docs[active];
const core = (req) => JSON.parse(window.inquireOp(JSON.stringify(req)));

function kindLabel(b) {
  const names = { para: "Paragraph", heading: "Heading " + b.level, list: "List",
    quote: "Quote", table: "Table", footnote: "Footnote [^" + (b.label || "") + "]",
    code: "Code", div: "Div", raw: "Raw", break: "Break", pause: "Pause", diagram: "Diagram" };
  return names[b.kind] || b.kind;
}

/* ---------- data down: properties to widgets ---------- */

function render() {
  const d = doc();
  if (!d) return;
  $("doctabs").docs = docs.map((x) => ({ name: x.name, dirty: x.dirty }));
  $("doctabs").active = active;

  const sel = d.state.blocks[d.selected] || null;
  $("ribbon").state = {
    canUndo: d.history.length > 0,
    canRedo: d.future.length > 0,
    panes: { ...panes },
    block: sel && {
      type: sel.kind === "para" ? "paragraph"
        : sel.kind === "heading" ? "heading" + sel.level
        : ["quote", "list"].includes(sel.kind) ? sel.kind : "other",
      style: sel.style || "", styles: d.state.styles,
      index: d.selected, count: d.state.blocks.length,
    },
  };

  /* Blocks: reuse elements by position so an open editor (and its
     caret) survives re-renders; the widget itself refuses to
     re-render its textarea while editing. */
  const host = $("blocks");
  const blocks = d.state.blocks;
  while (host.children.length > blocks.length) host.lastChild.remove();
  blocks.forEach((b, i) => {
    let el = host.children[i];
    if (!el || el.tagName !== "INQ-BLOCK") {
      el = document.createElement("inq-block");
      if (host.children[i]) host.replaceChild(el, host.children[i]);
      else host.append(el);
    }
    el.kindLabel = kindLabel(b);
    el.selected = i === d.selected;
    el.editing = i === editing;
    el.block = b;
  });
  if (!blocks.length)
    host.innerHTML = `<p class="status">Empty document — add a block below.</p>`;

  $("outline").headings = blocks.filter((b) => b.kind === "heading");
  $("outline").selected = d.selected;
  $("problems").problems = d.state.problems;
  $("problems").blocks = blocks;

  const srcEl = $("src");
  if (document.activeElement !== srcEl && srcEl.value !== d.src) srcEl.value = d.src;
  $("pane-outline").hidden = !panes.outline;
  $("pane-source").hidden = !panes.source;
  $("pane-check").hidden = !panes.check;
  $("pane-preview").hidden = !panes.preview;
  $("pane-side").hidden = !(panes.source || panes.check || panes.preview);
  $("panes").classList.toggle("no-outline", !panes.outline);
  $("panes").classList.toggle("no-side", !(panes.source || panes.check || panes.preview));
  if (panes.preview) $("preview").srcdoc = d.state.html;

  const errs = d.state.problems.filter((p) => p.severity === "error").length;
  const warns = d.state.problems.length - errs;
  const bar = $("statusbar");
  bar.status = statusMsg;
  bar.doc = `${d.name}${d.dirty ? " ● unsaved" : ""} · ${blocks.length} block${blocks.length === 1 ? "" : "s"}`;
  bar.check = d.state.problems.length === 0
    ? "✓ check: no problems"
    : `⚠ check: ${errs} error${errs === 1 ? "" : "s"}, ${warns} warning${warns === 1 ? "" : "s"}`;
  bar.block = sel
    ? `${sel.address} · ${kindLabel(sel)}${sel.style ? " · ." + sel.style : ""} — Enter edits`
    : "";
  document.title = (d.dirty ? "● " : "") + d.name + " — InQuire";
}
function setStatus(msg) { statusMsg = msg; render(); }

/* ---------- core operations ---------- */

function apply(req, { select = null, editAfter = false } = {}) {
  const d = doc();
  const res = core({ src: d.src, ...req });
  if (!res.ok) { setStatus("⚠ " + res.error); return false; }
  if (res.src !== d.src) {
    d.history.push(d.src);
    if (d.history.length > 100) d.history.shift();
    d.future = [];
    d.dirty = true;
  }
  d.src = res.src;
  d.state = res;
  if (select !== null) d.selected = select;
  d.selected = Math.max(0, Math.min(d.selected, res.blocks.length - 1));
  editing = editAfter ? d.selected : -1;
  render();
  if (editAfter) focusEditor();
  return true;
}

function loadDoc(name, src, { dirty = false } = {}) {
  const res = core({ op: "load", src });
  if (!res.ok) { setStatus("⚠ " + name + ": " + res.error); return false; }
  docs.push({ name, src: res.src, dirty, history: [], future: [], selected: 0, state: res });
  active = docs.length - 1;
  editing = -1;
  render();
  return true;
}

function undoRedo(dir) {
  const d = doc();
  const from = dir < 0 ? d.history : d.future;
  const to = dir < 0 ? d.future : d.history;
  if (!from.length) return;
  to.push(d.src);
  const res = core({ op: "load", src: from.pop() });
  if (res.ok) {
    d.src = res.src; d.state = res;
    d.dirty = dir > 0 || d.history.length > 0;
    editing = -1;
    d.selected = Math.min(d.selected, Math.max(0, res.blocks.length - 1));
    render();
  }
}

function save() {
  const d = doc();
  const a = document.createElement("a");
  a.href = URL.createObjectURL(new Blob([d.src], { type: "text/plain" }));
  a.download = d.name.endsWith(".dj") ? d.name : d.name + ".dj";
  a.click();
  URL.revokeObjectURL(a.href);
  d.dirty = false;
  setStatus("Saved " + a.download + " — check it with: inquire check " + a.download);
}

async function openFiles(files) {
  let opened = 0;
  for (const f of files) if (loadDoc(f.name, await f.text())) opened++;
  if (opened) setStatus(`Opened ${opened} document${opened === 1 ? "" : "s"} — local only, nothing uploaded.`);
}

function insertKind(kind, index, after) {
  let text = TEMPLATES[kind];
  if (kind === "footnote") {
    const n = doc().state.blocks.filter((b) => b.kind === "footnote").length;
    if (n) text = `[^note${n + 1}]: The note text.`;
  }
  const at = index === -1 ? doc().state.blocks.length : index + (after ? 1 : 0);
  apply({ op: "insert", index, after, text }, { select: at, editAfter: true });
}
function moveBlock(i, dir) {
  if (apply({ op: "move", index: i, dir }, { select: i + dir })) focusBlock(i + dir);
}
function blockAction(action, index) {
  const d = doc();
  switch (action) {
    case "edit-block": d.selected = index; editing = index; render(); focusEditor(); break;
    case "insert-after": insertKind("paragraph", index, true); break;
    case "move-up": moveBlock(index, -1); break;
    case "move-down": moveBlock(index, 1); break;
    case "delete-block":
      apply({ op: "delete", index }, { select: Math.max(0, index - 1) });
      focusBlock(doc().selected);
      break;
  }
}

/* ---------- focus ---------- */

function focusBlock(i) {
  const el = $("blocks").children[i];
  const art = el && el.querySelector(".block");
  if (art) { art.focus({ preventScroll: true }); art.scrollIntoView({ block: "nearest" }); }
}
function focusEditor() {
  requestAnimationFrame(() => {
    const ta = document.querySelector(".block-editor");
    if (ta) {
      ta.focus();
      ta.style.height = "auto";
      ta.style.height = Math.min(ta.scrollHeight + 4, 420) + "px";
      ta.setSelectionRange(ta.value.length, ta.value.length);
      ta.scrollIntoView({ block: "nearest" });
    }
  });
}
function select(i, { focus = false } = {}) {
  const d = doc();
  d.selected = Math.max(0, Math.min(i, d.state.blocks.length - 1));
  if (editing !== d.selected) editing = -1;
  render();
  if (focus) focusBlock(d.selected);
}

/* ---------- events up: widget intent ---------- */

$("doctabs").addEventListener("tab-select", (e) => {
  active = e.detail.index; editing = -1; render();
});
$("doctabs").addEventListener("tab-close", (e) => {
  const i = e.detail.index;
  if (docs[i].dirty && !confirm(`Close ${docs[i].name} with unsaved changes?`)) return;
  docs.splice(i, 1);
  if (!docs.length) { loadDoc("harbour-ledger.dj", SAMPLE); return; }
  active = Math.min(active, docs.length - 1);
  editing = -1;
  render();
});
$("doctabs").addEventListener("new-doc", () => loadDoc("untitled.dj", NEW_DOC, { dirty: true }));

$("ribbon").addEventListener("ribbon-action", (e) => {
  const { action, kind, pane } = e.detail;
  const d = doc();
  switch (action) {
    case "open": $("file").click(); break;
    case "save": save(); break;
    case "sample": if (loadDoc("harbour-ledger.dj", SAMPLE)) setStatus("Sample loaded."); break;
    case "undo": undoRedo(-1); break;
    case "redo": undoRedo(1); break;
    case "edit-block": case "move-up": case "move-down": case "delete-block":
      blockAction(action, d.selected); break;
    case "insert": insertKind(kind, d.selected, true); break;
    case "toggle-pane": panes[pane] = !panes[pane]; render(); break;
    case "help": $("help").showModal(); break;
  }
});
$("ribbon").addEventListener("type-change", (e) => {
  const v = e.detail.value;
  apply(v.startsWith("heading")
    ? { op: "retype", index: doc().selected, kind: "heading", level: +v.slice(7) }
    : { op: "retype", index: doc().selected, kind: v, level: 0 },
    { select: doc().selected });
});
$("ribbon").addEventListener("style-change", (e) =>
  apply({ op: "style", index: doc().selected, style: e.detail.value },
    { select: doc().selected }));

$("blocks").addEventListener("block-select", (e) => select(e.detail.index));
$("blocks").addEventListener("block-action", (e) => blockAction(e.detail.action, e.detail.index));
$("blocks").addEventListener("edit-commit", (e) => {
  const i = editing;
  editing = -1;
  if (apply({ op: "set", index: i, text: e.detail.text }, { select: i }))
    focusBlock(doc().selected);
});
$("blocks").addEventListener("edit-cancel", () => {
  const i = editing;
  editing = -1;
  render();
  focusBlock(i);
});
$("outline").addEventListener("goto", (e) => {
  if (window.innerWidth <= 700) panes.outline = false; // drawer closes
  select(e.detail.index, { focus: true });
});
$("problems").addEventListener("goto", (e) => select(e.detail.index, { focus: true }));
$("dismiss-note").addEventListener("click", () => { $("honest").hidden = true; });
for (const btn of document.querySelectorAll("[data-append]"))
  btn.addEventListener("click", () => insertKind(btn.dataset.append, -1, true));
$("file").addEventListener("change", (ev) => { openFiles(ev.target.files); ev.target.value = ""; });

/* Source pane: typing reparses live; never overwritten under caret. */
let srcTimer;
$("src").addEventListener("input", () => {
  clearTimeout(srcTimer);
  srcTimer = setTimeout(() => {
    const d = doc();
    const text = $("src").value;
    if (text === d.src) return;
    const res = core({ op: "load", src: text });
    if (!res.ok) { setStatus("⚠ Source: " + res.error); return; }
    d.history.push(d.src);
    if (d.history.length > 100) d.history.shift();
    d.future = [];
    d.src = res.src; d.state = res; d.dirty = true; editing = -1;
    d.selected = Math.min(d.selected, Math.max(0, res.blocks.length - 1));
    render();
  }, 350);
});

/* Drag-drop open. */
let dragDepth = 0;
document.addEventListener("dragenter", (ev) => {
  ev.preventDefault();
  if (++dragDepth === 1) $("dropveil").hidden = false;
});
document.addEventListener("dragleave", () => {
  if (--dragDepth <= 0) { dragDepth = 0; $("dropveil").hidden = true; }
});
document.addEventListener("dragover", (ev) => ev.preventDefault());
document.addEventListener("drop", (ev) => {
  ev.preventDefault();
  dragDepth = 0;
  $("dropveil").hidden = true;
  if (ev.dataTransfer.files.length) openFiles(ev.dataTransfer.files);
});

/* Keyboard. */
document.addEventListener("keydown", (ev) => {
  const inText = ev.target.matches("textarea, input, select");
  if ((ev.ctrlKey || ev.metaKey) && ev.key.toLowerCase() === "s") { ev.preventDefault(); save(); return; }
  if ((ev.ctrlKey || ev.metaKey) && ev.key.toLowerCase() === "o") { ev.preventDefault(); $("file").click(); return; }
  if (editing >= 0) {
    if (ev.key === "Enter" && (ev.ctrlKey || ev.metaKey)) {
      ev.preventDefault();
      const ta = document.querySelector(".block-editor");
      if (ta) $("blocks").dispatchEvent(new CustomEvent("edit-commit",
        { detail: { text: ta.value }, bubbles: true }));
    } else if (ev.key === "Escape") {
      ev.preventDefault();
      $("blocks").dispatchEvent(new CustomEvent("edit-cancel", { bubbles: true }));
    }
    return;
  }
  if ((ev.ctrlKey || ev.metaKey) && ev.key.toLowerCase() === "z" && !inText) { ev.preventDefault(); undoRedo(-1); return; }
  if ((ev.ctrlKey || ev.metaKey) && ev.key.toLowerCase() === "y" && !inText) { ev.preventDefault(); undoRedo(1); return; }
  if (inText || !doc()) return;
  const d = doc();
  if (ev.key === "?") $("help").showModal();
  else if (ev.key === "ArrowDown" && ev.altKey) { ev.preventDefault(); moveBlock(d.selected, 1); }
  else if (ev.key === "ArrowUp" && ev.altKey) { ev.preventDefault(); moveBlock(d.selected, -1); }
  else if (ev.key === "ArrowDown") { ev.preventDefault(); select(d.selected + 1, { focus: true }); }
  else if (ev.key === "ArrowUp") { ev.preventDefault(); select(d.selected - 1, { focus: true }); }
  else if ((ev.key === "Enter" || ev.key === "F2") &&
           ev.target.closest && ev.target.closest(".block")) {
    ev.preventDefault();
    blockAction("edit-block", d.selected);
  }
});

window.addEventListener("beforeunload", (ev) => {
  if (docs.some((d) => d.dirty)) ev.preventDefault();
});

/* ---------- boot ---------- */
async function boot() {
  try {
    const go = new Go();
    const result = await WebAssembly.instantiateStreaming(fetch("inquire.wasm"), go.importObject)
      .catch(async () => {
        const bytes = await (await fetch("inquire.wasm")).arrayBuffer();
        return WebAssembly.instantiate(bytes, go.importObject);
      });
    go.run(result.instance); // never returns; core registers first
  } catch (err) {
    statusMsg = "⚠ WASM core failed to load: " + err;
    $("statusbar").status = statusMsg;
    return;
  }
  const wait = setInterval(() => {
    if (window.inquireReady) {
      clearInterval(wait);
      loadDoc("harbour-ledger.dj", SAMPLE);
      setStatus("Core ready — editing, check and preview run locally in your browser.");
    }
  }, 30);
}
if ("serviceWorker" in navigator) navigator.serviceWorker.register("sw.js");
boot();
