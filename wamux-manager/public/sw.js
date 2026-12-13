/*
 * WaMux Manager service worker. Scope: /manager/.
 *
 * Strategy keeps deploys safe: HTML navigations are network-first (a new
 * deploy's index.html is picked up immediately, with the cached shell only
 * as offline fallback), while hashed /assets files are cache-first (their
 * names change per build). API calls are never intercepted.
 */
const CACHE = 'wamux-manager-v1';
const SHELL = '/manager/';

self.addEventListener('install', (event) => {
  event.waitUntil(
    caches
      .open(CACHE)
      .then((cache) => cache.addAll([SHELL, '/manager/manifest.webmanifest']))
      .then(() => self.skipWaiting())
  );
});

self.addEventListener('activate', (event) => {
  event.waitUntil(
    caches
      .keys()
      .then((keys) =>
        Promise.all(keys.filter((key) => key !== CACHE).map((key) => caches.delete(key)))
      )
      .then(() => self.clients.claim())
  );
});

self.addEventListener('fetch', (event) => {
  const { request } = event;
  if (request.method !== 'GET') return;

  const url = new URL(request.url);
  if (url.origin !== self.location.origin) return;

  const isNavigation = request.mode === 'navigate';
  const isManagerPath = url.pathname.startsWith('/manager/');
  const isAsset = url.pathname.startsWith('/assets/') || url.pathname.startsWith('/manager/icons/');
  if (!isNavigation && !isManagerPath && !isAsset) return;

  if (isNavigation) {
    event.respondWith(
      fetch(request)
        .then((response) => {
          const copy = response.clone();
          caches.open(CACHE).then((cache) => cache.put(SHELL, copy));
          return response;
        })
        .catch(() => caches.match(SHELL, { ignoreSearch: true }))
    );
    return;
  }

  if (isAsset) {
    event.respondWith(
      caches.match(request).then(
        (cached) =>
          cached ||
          fetch(request).then((response) => {
            const copy = response.clone();
            caches.open(CACHE).then((cache) => cache.put(request, copy));
            return response;
          })
      )
    );
  }
});
