// The app on the phone: public pages and pictures also without internet. Nothing of a signed-in person is kept.
const base = '{base}', pages = 'nz-pages-{version}', files = 'nz-files-{version}', offline = base + '/offline';
const open = /^\/($|(p|c|s|info)\/|(popular|new)$)/; // the same for everybody

addEventListener('install', e => e.waitUntil(caches.open(pages).then(c => c.addAll([offline, base + '/'])).then(() => skipWaiting())));
addEventListener('activate', e => e.waitUntil((async () => {
  for (const key of await caches.keys()) if (key.startsWith('nz-') && key !== pages && key !== files) await caches.delete(key);
  await registration.navigationPreload?.enable();
  await clients.claim();
})()));

const keep = async (name, request, answer, most) => {
  const cache = await caches.open(name);
  await cache.put(request, answer);
  const all = (await cache.keys()).filter(one => !one.url.endsWith(offline));
  for (const old of all.slice(0, Math.max(0, all.length - most))) await cache.delete(old);
};

// page: from the internet, without internet the last copy.
const page = async (e, path) => {
  try {
    const r = await e.preloadResponse || await fetch(e.request);
    if (r.ok && !r.redirected && r.headers.get('Cache-Control') !== 'no-store' && open.test(path)) e.waitUntil(keep(pages, e.request.url, r.clone(), 60).catch(() => {}));
    return r;
  } catch (error) {
    const found = open.test(path) && await caches.match(e.request.url, { ignoreVary: true }) || await caches.match(offline, { ignoreVary: true });
    if (!found) throw error;
    return found;
  }
};

// file: scripts with a version and public pictures, the copy first.
const file = async e => {
  const found = await caches.match(e.request, { ignoreVary: true });
  if (found) return found;
  const r = await fetch(e.request);
  if (r.status === 200 && /public/.test(r.headers.get('Cache-Control'))) e.waitUntil(keep(files, e.request, r.clone(), 200).catch(() => {}));
  return r;
};

addEventListener('fetch', e => {
  const url = new URL(e.request.url);
  if (e.request.method !== 'GET' || url.origin !== location.origin || !url.pathname.startsWith(base + '/')) return;
  const path = url.pathname.slice(base.length);
  if (e.request.mode === 'navigate') { if (!path.startsWith('/api/')) e.respondWith(page(e, path)); }
  else if (path.startsWith('/storefront/') && url.search || e.request.destination === 'image') e.respondWith(file(e));
});
