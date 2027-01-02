"use strict";
/* InQuire desk widgets: Polymer-style programming without Polymer.
   Declarative custom elements, one-way data flow down (properties
   are the API), events up (CustomEvent, bubbles+composed), a
   template per widget. Vanilla custom elements + this tiny helper:
   no framework dependency, no build step, nothing to fall away if
   income does. Light DOM on purpose: the desk's theme, form
   controls and focus order are one document, and style
   encapsulation would buy nothing here — the widget boundary is
   the property/event contract, not the shadow tree.
   Model documented in docs/gui-design.md §3.1. */

const esc = (s) => String(s ?? "").replace(/[&<>"']/g, (c) =>
  ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));

/* define(name, {props, template, wire}): props become reactive
   properties; setting one schedules a render from template(el).
   wire(el) attaches delegated listeners once. */
function define(name, { props = [], template, wire }) {
  class El extends HTMLElement {
    constructor() {
      super();
      this._props = {};
      this._queued = false;
      for (const p of props) {
        Object.defineProperty(this, p, {
          get() { return this._props[p]; },
          set(v) { this._props[p] = v; this._schedule(); },
        });
      }
    }
    connectedCallback() {
      if (!this._wired) { this._wired = true; if (wire) wire(this); }
      this._schedule();
    }
    _schedule() {
      if (this._queued || !this.isConnected) return;
      this._queued = true;
      queueMicrotask(() => { this._queued = false; this.render(); });
    }
    render() {
      const html = template(this);
      if (html !== null && html !== undefined) this.innerHTML = html;
    }
    emit(type, detail) {
      this.dispatchEvent(new CustomEvent(type,
        { detail, bubbles: true, composed: true }));
    }
  }
  customElements.define(name, El);
}

/* <inq-doctabs .docs .active> — events: tab-select, tab-close, new-doc */
define("inq-doctabs", {
  props: ["docs", "active"],
  template: (el) => (el.docs || []).map((d, i) => `
    <span class="doctab${i === el.active ? " active" : ""}" role="tab"
      aria-selected="${i === el.active}" data-tab="${i}" tabindex="0"
      title="${esc(d.name)}${d.dirty ? " (unsaved)" : ""}">
      ${d.dirty ? '<span class="dirty" aria-label="unsaved">●</span>' : ""}${esc(d.name)}
      <button class="tabclose" data-close="${i}" aria-label="Close ${esc(d.name)}">✕</button>
    </span>`).join("") +
    `<button class="iconbtn" data-new title="New document" aria-label="New document">＋</button>`,
  wire: (el) => el.addEventListener("click", (ev) => {
    const close = ev.target.closest("[data-close]");
    if (close) { ev.stopPropagation(); el.emit("tab-close", { index: +close.dataset.close }); return; }
    if (ev.target.closest("[data-new]")) { el.emit("new-doc", {}); return; }
    const tab = ev.target.closest("[data-tab]");
    if (tab) el.emit("tab-select", { index: +tab.dataset.tab });
  }),
});

/* <inq-ribbon .state> — state: {canUndo, canRedo, panes, block}
   block: {type, style, styles, index, count} or null.
   Events: ribbon-action {action, kind?, pane?}, type-change, style-change.
   Flexible ribbon (Accolade's pattern): groups carry importance;
   too narrow, the least important demote into the ⋯ menu — stable
   order, promotion only when it fits. */
define("inq-ribbon", {
  props: ["state"],
  template: (el) => {
    const s = el.state || { panes: {}, block: null };
    const b = s.block;
    const types = [["paragraph", "Paragraph"], ["heading1", "Heading 1"],
      ["heading2", "Heading 2"], ["heading3", "Heading 3"], ["heading4", "Heading 4"],
      ["heading5", "Heading 5"], ["heading6", "Heading 6"], ["quote", "Quote"],
      ["list", "List"], ["other", "Other (source)"]];
    const styles = b ? ["", ...b.styles] : [""];
    if (b && b.style && !styles.includes(b.style)) styles.push(b.style);
    const paneBtn = (pane, label) =>
      `<button data-action="toggle-pane" data-pane="${pane}"
         aria-pressed="${!!s.panes[pane]}">${label}</button>`;
    return `
    <div class="rgroup" data-importance="10" role="group" aria-label="File">
      <div class="rbtns">
        <button data-action="open" title="Open .dj (Ctrl+O)"><span aria-hidden="true">📂</span>Open</button>
        <button data-action="save" title="Save .dj (Ctrl+S)"><span aria-hidden="true">💾</span>Save</button>
        <button data-action="sample" title="Load the sample document"><span aria-hidden="true">📄</span>Sample</button>
      </div><div class="rlabel">File</div></div>
    <div class="rgroup" data-importance="8" role="group" aria-label="Edit">
      <div class="rbtns">
        <button data-action="undo" ${s.canUndo ? "" : "disabled"} title="Undo (Ctrl+Z)"><span aria-hidden="true">↩</span>Undo</button>
        <button data-action="redo" ${s.canRedo ? "" : "disabled"} title="Redo (Ctrl+Y)"><span aria-hidden="true">↪</span>Redo</button>
      </div><div class="rlabel">Edit</div></div>
    <div class="rgroup" data-importance="9" role="group" aria-label="Selected block">
      <div class="rbtns">
        <label class="rsel">Type
          <select data-type aria-label="Selected block type" ${b ? "" : "disabled"}>
            ${types.map(([v, l]) => `<option value="${v}"${b && b.type === v ? " selected" : ""}${v === "other" ? " disabled" : ""}>${l}</option>`).join("")}
          </select></label>
        <label class="rsel">Style
          <select data-style aria-label="Selected block style" ${b ? "" : "disabled"}>
            ${styles.map((st) => `<option value="${esc(st)}"${b && (b.style || "") === st ? " selected" : ""}>${st ? "." + esc(st) : "(no style)"}</option>`).join("")}
          </select></label>
        <button data-action="edit-block" ${b ? "" : "disabled"} title="Edit selected block (Enter)"><span aria-hidden="true">✎</span>Edit</button>
        <button data-action="move-up" ${b && b.index > 0 ? "" : "disabled"} title="Move block up (Alt+↑)" aria-label="Move block up"><span aria-hidden="true">↑</span></button>
        <button data-action="move-down" ${b && b.index < b.count - 1 ? "" : "disabled"} title="Move block down (Alt+↓)" aria-label="Move block down"><span aria-hidden="true">↓</span></button>
        <button data-action="delete-block" ${b ? "" : "disabled"} title="Delete selected block" aria-label="Delete selected block"><span aria-hidden="true">🗑</span></button>
      </div><div class="rlabel">Block</div></div>
    <div class="rgroup" data-importance="6" role="group" aria-label="Insert block after selected">
      <div class="rbtns">
        <button data-action="insert" data-kind="paragraph">¶ Para</button>
        <button data-action="insert" data-kind="heading">H Heading</button>
        <button data-action="insert" data-kind="list">☰ List</button>
        <button data-action="insert" data-kind="quote">❝ Quote</button>
        <button data-action="insert" data-kind="table">▦ Table</button>
        <button data-action="insert" data-kind="footnote">† Note</button>
      </div><div class="rlabel">Insert</div></div>
    <div class="rgroup" data-importance="7" role="group" aria-label="Panes">
      <div class="rbtns">
        ${paneBtn("outline", "Outline")}${paneBtn("source", "Source")}
        ${paneBtn("check", "Check")}${paneBtn("preview", "Preview")}
      </div><div class="rlabel">View</div></div>
    <div class="rgroup" data-importance="5" role="group" aria-label="Help">
      <div class="rbtns">
        <button data-action="help" title="Keyboard shortcuts (?)"><span aria-hidden="true">⌨</span>Keys</button>
      </div><div class="rlabel">Help</div></div>
    <div class="roverflow" hidden>
      <button data-overflow aria-haspopup="menu" aria-expanded="false" title="More ribbon groups">⋯ More</button>
      <div class="rmenu" role="menu" hidden></div>
    </div>`;
  },
  wire: (el) => {
    el.addEventListener("click", (ev) => {
      const over = ev.target.closest("[data-overflow]");
      if (over) {
        const menu = el.querySelector(".rmenu");
        menu.hidden = !menu.hidden;
        over.setAttribute("aria-expanded", String(!menu.hidden));
        return;
      }
      const act = ev.target.closest("[data-action]");
      if (act) {
        const menu = el.querySelector(".rmenu");
        if (menu) menu.hidden = true;
        el.emit("ribbon-action", { action: act.dataset.action,
          kind: act.dataset.kind, pane: act.dataset.pane });
      }
    });
    el.addEventListener("change", (ev) => {
      if (ev.target.matches("[data-type]")) el.emit("type-change", { value: ev.target.value });
      if (ev.target.matches("[data-style]")) el.emit("style-change", { value: ev.target.value });
    });
    new ResizeObserver(() => el.fit()).observe(el);
  },
});
/* Demote least-important groups into the overflow menu until fit.
   Selects don't clone usefully into a menu; the Block group is
   importance 9, demoted only on very narrow screens, where the
   per-block tools still cover edit/move/delete. */
customElements.whenDefined("inq-ribbon").then(() => {
  const proto = customElements.get("inq-ribbon").prototype;
  proto.fit = function () {
    const menu = this.querySelector(".rmenu");
    const over = this.querySelector(".roverflow");
    if (!menu || !over) return;
    const groups = [...this.querySelectorAll(".rgroup")];
    for (const g of groups) g.hidden = false;
    menu.innerHTML = "";
    over.hidden = true;
    const byImportance = [...groups].sort(
      (a, b) => (+a.dataset.importance) - (+b.dataset.importance));
    for (const g of byImportance) {
      if (this.scrollWidth <= this.clientWidth + 1) break;
      g.hidden = true;
      over.hidden = false;
      const head = document.createElement("div");
      head.className = "rmenu-head";
      head.textContent = g.querySelector(".rlabel").textContent;
      menu.append(head);
      for (const btn of g.querySelectorAll("button")) {
        const clone = btn.cloneNode(true);
        clone.setAttribute("role", "menuitem");
        menu.append(clone);
      }
    }
  };
  const origRender = proto.render;
  proto.render = function () { origRender.call(this); this.fit(); };
});

/* <inq-block .block .selected .editing .kindLabel>
   Events: block-select, block-action {action}, edit-commit {text},
   edit-cancel. While editing, re-renders never touch the textarea:
   the caret and the typed text are the user's, not the model's. */
define("inq-block", {
  props: ["block", "selected", "editing", "kindLabel"],
  template: (el) => {
    const b = el.block;
    if (!b) return "";
    if (el.editing && el.querySelector(".block-editor")) return null;
    const meta = `${esc(b.address)} · ${esc(el.kindLabel)}${b.style ? " · ." + esc(b.style) : ""}`;
    const indent = `style="margin-left:${Math.min(b.depth, 4) * 14}px"`;
    if (el.editing) {
      return `<article class="block editing" role="listitem" ${indent}>
        <div class="meta">${meta} · editing source</div>
        <textarea class="block-editor" spellcheck="false"
          aria-label="Source of block ${esc(b.address)}">${esc(b.source)}</textarea>
        <div class="block-actions">
          <button data-commit class="primary">Done (Ctrl+Enter)</button>
          <button data-cancel>Cancel (Esc)</button>
          <span class="status">Empty text deletes the block. Attributes are source too.</span>
        </div></article>`;
    }
    const tool = (action, label, glyph) =>
      `<button data-tool="${action}" title="${label}" aria-label="${label} ${esc(b.address)}">${glyph}</button>`;
    return `<article class="block kind-${esc(b.kind)}${el.selected ? " selected" : ""}${b.style ? " styled" : ""}"
        role="listitem" tabindex="0" ${indent}
        aria-label="${esc(el.kindLabel)} ${esc(b.address)}: ${esc(b.text.slice(0, 80))}"
        aria-current="${!!el.selected}">
      <div class="meta">${meta}
        <span class="block-tools">
          ${tool("edit-block", "Edit source (Enter)", "✎")}
          ${tool("insert-after", "Add paragraph below", "＋")}
          ${tool("move-up", "Move up (Alt+↑)", "↑")}
          ${tool("move-down", "Move down (Alt+↓)", "↓")}
          ${tool("delete-block", "Delete block", "🗑")}
        </span></div>
      <div class="block-body">${b.html}</div>
    </article>`;
  },
  wire: (el) => {
    el.addEventListener("click", (ev) => {
      if (ev.target.closest("[data-commit]")) {
        el.emit("edit-commit", { text: el.querySelector(".block-editor").value });
        return;
      }
      if (ev.target.closest("[data-cancel]")) { el.emit("edit-cancel", {}); return; }
      const toolBtn = ev.target.closest("[data-tool]");
      if (toolBtn) {
        el.emit("block-action", { action: toolBtn.dataset.tool, index: el.block.index });
        return;
      }
      if (!el.editing) el.emit("block-select", { index: el.block.index });
    });
    el.addEventListener("dblclick", () => {
      if (!el.editing) el.emit("block-action", { action: "edit-block", index: el.block.index });
    });
  },
});

/* <inq-outline .headings .selected> — event: goto {index} */
define("inq-outline", {
  props: ["headings", "selected"],
  template: (el) => (el.headings && el.headings.length)
    ? el.headings.map((b) => `<button class="outline-item${b.index === el.selected ? " active" : ""}"
        data-goto="${b.index}" style="padding-left:${8 + (b.level - 1) * 14}px"
        aria-label="Go to heading ${esc(b.text)}">${esc(b.text || "(untitled)")}</button>`).join("")
    : `<p class="status">No headings yet.</p>`,
  wire: (el) => el.addEventListener("click", (ev) => {
    const btn = ev.target.closest("[data-goto]");
    if (btn) el.emit("goto", { index: +btn.dataset.goto });
  }),
});

/* <inq-check .problems .blocks> — event: goto {index}.
   Severity is a word and a symbol, never colour alone. */
define("inq-check", {
  props: ["problems", "blocks"],
  template: (el) => {
    const ps = el.problems || [];
    if (!ps.length) return `<p class="status">✓ No problems found.</p>`;
    return ps.map((p) => {
      const blk = (el.blocks || []).find((b) => b.address === p.address);
      const inner = `<span class="sev">${p.severity === "error" ? "⚠ error" : "• warning"}</span>
        <code>${esc(p.code)}</code> ${p.address ? esc(p.address) + ": " : ""}${esc(p.message)}`;
      return blk
        ? `<button class="problem ${esc(p.severity)}" data-goto="${blk.index}">${inner}</button>`
        : `<div class="problem ${esc(p.severity)}">${inner}</div>`;
    }).join("");
  },
  wire: (el) => el.addEventListener("click", (ev) => {
    const btn = ev.target.closest("[data-goto]");
    if (btn) el.emit("goto", { index: +btn.dataset.goto });
  }),
});

/* <inq-statusbar .status .doc .check .block> */
define("inq-statusbar", {
  props: ["status", "doc", "check", "block"],
  template: (el) => `
    <span role="status">${esc(el.status || "")}</span>
    <span>${esc(el.doc || "")}</span>
    <span>${esc(el.check || "")}</span>
    <span class="status-right">${esc(el.block || "")}</span>`,
});

/* <inq-pane title="…">…</inq-pane> — a titled pane; content is the
   author's (light DOM children move under the heading once). */
define("inq-pane", {
  props: [],
  template: () => null,
  wire: (el) => {
    const h = document.createElement("h2");
    h.textContent = el.getAttribute("title") || "";
    el.prepend(h);
  },
});
