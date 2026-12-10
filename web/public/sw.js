// Selvedge Edge PWA Cache (Stale-While-Revalidate for remote CDN product images & offline thumbnails)
const MEDIA_CACHE = 'selvedge-media-v1';

self.addEventListener('install', () => {
  self.skipWaiting();
});

self.addEventListener('activate', (event) => {
  event.waitUntil(
    caches.keys().then((keys) =>
      Promise.all(keys.filter((k) => k !== MEDIA_CACHE).map((k) => caches.delete(k)))
    )
  );
  self.clients.claim();
});

function isCacheableMedia(url) {
  return (
    url.pathname.startsWith('/data/uploads/') ||
    url.hostname.endsWith('.r2.dev') ||
    url.hostname.endsWith('.r2.cloudflarestorage.com') ||
    url.hostname.endsWith('.public.blob.vercel-storage.com')
  );
}

self.addEventListener('fetch', (event) => {
  if (event.request.method !== 'GET') return;
  const url = new URL(event.request.url);
  if (!isCacheableMedia(url)) return;

  event.respondWith(
    caches.open(MEDIA_CACHE).then(async (cache) => {
      const cached = await cache.match(event.request);
      const networkPromise = fetch(event.request)
        .then((res) => {
          if (res && res.ok) {
            cache.put(event.request, res.clone());
          }
          return res;
        })
        .catch(() => cached);
      return cached || networkPromise;
    })
  );
});
