// InQuire site service worker: cache the shell and core so the PWA
// works offline after first load. Bump VERSION when the shell changes.
const VERSION = "inquire-site-v2";
const CORE = [
  "./", "index.html", "app.html", "style.css", "app.js",
  "widgets.js", "manifest.webmanifest", "icon.svg", "icon-192.png", "icon-512.png",
  "wasm_exec.js", "inquire.wasm",
];

self.addEventListener("install", (ev) => {
  ev.waitUntil(caches.open(VERSION).then((c) => c.addAll(CORE)).then(() => self.skipWaiting()));
});

self.addEventListener("activate", (ev) => {
  ev.waitUntil(
    caches.keys()
      .then((keys) => Promise.all(keys.filter((k) => k !== VERSION).map((k) => caches.delete(k))))
      .then(() => self.clients.claim())
  );
});

self.addEventListener("fetch", (ev) => {
  if (ev.request.method !== "GET") return;
  ev.respondWith(
    caches.match(ev.request, { ignoreSearch: true }).then((hit) =>
      hit || fetch(ev.request).then((res) => {
        const copy = res.clone();
        caches.open(VERSION).then((c) => c.put(ev.request, copy));
        return res;
      })
    )
  );
});
