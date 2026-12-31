const CACHE_VERSION = 16;
const CACHE_PREFIX = "cais-static-v";
const CACHE = CACHE_PREFIX + CACHE_VERSION;
const PRECACHE_NAME = CACHE + "-precache";

const PRECACHE = [
  "/static/css/styles.css",
  "/static/js/amarra.js",
  "/static/manifest.webmanifest",
  "/static/icons/icon-192.png",
  "/static/icons/icon-512.png",
  "/static/offline.html",
];

self.addEventListener("install", (event) => {
  event.waitUntil(
    caches
      .open(PRECACHE_NAME)
      .then((cache) => cache.addAll(PRECACHE))
      .then(() => self.skipWaiting())
  );
});

self.addEventListener("activate", (event) => {
  event.waitUntil(
    caches
      .keys()
      .then((keys) =>
        Promise.all(
          keys
            .filter((k) => k.startsWith(CACHE_PREFIX) && k !== CACHE && k !== PRECACHE_NAME)
            .map((k) => caches.delete(k))
        )
      )
      .then(() => self.clients.claim())
  );
});

// #114: view.Write sends Cache-Control: no-store on authenticated pages, and
// Drive fragments are per-user. The SW used to persist any ok response, so a
// shared device could serve the previous user's dashboard offline.
async function putIfCacheable(request, response) {
  const cacheControl = response.headers.get("cache-control") || "";
  if (/no-store|private/i.test(cacheControl)) return;
  const copy = response.clone();
  const cache = await caches.open(CACHE);
  await cache.put(request, copy);
}

async function cacheResponse(request, response) {
  if (response?.ok) {
    try {
      await putIfCacheable(request, response);
    } catch {
      // Storage failures must not discard a valid network response (#417).
    }
  }
  return response;
}

function matchCache(request, cacheName) {
  return caches.match(request, { cacheName }).catch(() => undefined);
}

async function cachedStatic(request) {
  return (await matchCache(request, CACHE)) ?? matchCache(request, PRECACHE_NAME);
}

// Network-first for HTML Drive, /static/js/ (amarra.js + app JS), and
// Tailwind CSS so template and runtime updates show without a CACHE_VERSION
// bump (#399). Icons, images, and the manifest stay cache-first — those
// still need `amarra-cais pwa --bump`. Navigations fall back to offline.html.
//
// allowCachedFallback: only the static allowlist (js/css) may be served
// from the cache; pages and Drive fragments never fall back to cached HTML.
function networkFirst(request, fallbackURL, allowCachedFallback = false) {
  // #359: a bare fetch() can be satisfied by a year-old HTTP cache of the
  // unversioned URL. no-cache revalidates; Cache Storage still covers offline.
  return fetch(request, { cache: "no-cache" })
    .then((response) => (allowCachedFallback ? cacheResponse(request, response) : response))
    .catch(async () => {
      if (allowCachedFallback) {
        const cached = await cachedStatic(request);
        if (cached) return cached;
      }
      const fallback = fallbackURL && (await matchCache(fallbackURL, PRECACHE_NAME));
      return fallback || Response.error();
    });
}

async function cacheFirst(request) {
  const cached = await cachedStatic(request);
  if (cached) return cached;
  return cacheResponse(request, await fetch(request));
}

// #421: app-specific rules live in web/sw.custom.js. `amarra-cais pwa` injects
// that file here so template updates keep them.
// #421: injected from web/sw.custom.js by amarra-cais pwa; edits to sw.js are overwritten.
PRECACHE.push(
  "/static/css/shell.css",
  "/static/css/upload.css",
  "/static/css/book.css",
  "/static/css/workspace.css",
  "/static/css/forms.css",
  "/static/js/workspace.js",
  "/static/manifest.webmanifest?v=2",
  "/static/icons/icon-192.png?v=2",
  "/static/icons/icon-512.png?v=2",
  "/static/icons/icon-512-maskable.png?v=2",
  "/static/icons/apple-touch-icon.png?v=2",
  "/static/favicon.svg?v=2",
  "/static/favicon.ico?v=2",
  "/static/favicon-32.png?v=2"
);

self.amarraSwFetchBefore = (event, request, url) =>
  /\/books\/\d+\/(download|pdf)$/.test(url.pathname);
// #421: end web/sw.custom.js

// Apps may post { type: "amarra:clear-cache" } after a logout.
self.addEventListener("message", (event) => {
  const data = event.data || {};
  if (data.type === "amarra:clear-cache") {
    event.waitUntil(caches.delete(CACHE));
  }
});

self.addEventListener("fetch", (event) => {
  const { request } = event;
  const url = new URL(request.url);

  // #421: app rules from web/sw.custom.js run before framework handlers.
  // Return true from self.amarraSwFetchBefore(event, request, url) to bypass.
  if (typeof self.amarraSwFetchBefore === "function") {
    let bypass = false;
    try {
      bypass = self.amarraSwFetchBefore(event, request, url) === true;
    } catch (err) {
      console.error("amarraSwFetchBefore failed", err);
    }
    if (bypass) return;
  }

  // Logout wipes user-scoped entries even if a page had been cached before the
  // no-store policy existed.
  if (request.method === "POST" && url.pathname === "/logout") {
    event.respondWith(
      fetch(request).then(async (response) => {
        // The public precache still serves offline.html after logout.
        await caches.delete(CACHE).catch(() => {});
        return response;
      })
    );
    return;
  }

  if (request.method !== "GET") {
    return;
  }

  if (url.pathname.startsWith("/static/js/") || url.pathname.startsWith("/static/css/")) {
    event.respondWith(networkFirst(request, null, true));
    return;
  }

  if (url.pathname.startsWith("/static/")) {
    event.respondWith(cacheFirst(request));
    return;
  }

  if (request.mode === "navigate") {
    event.respondWith(networkFirst(request, "/static/offline.html"));
    return;
  }

  if (request.headers.get("accept")?.includes("text/html")) {
    event.respondWith(networkFirst(request));
  }
});
