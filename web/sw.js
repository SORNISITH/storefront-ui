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

// ready: pages that somebody is about to open, in memory for 15 seconds; a change on the server empties it.
const ready = new Map();
const load = async url => {
  if (ready.get(url)?.until > Date.now()) return;
  for (const [key, one] of ready) if (one.until < Date.now()) ready.delete(key);
  const answer = fetch(url, { headers: { 'X-Preload': '1' } });
  ready.set(url, { answer, until: Date.now() + 15000 });
  try {
    const r = await answer;
    if (!r.ok || r.redirected || !/html/.test(r.headers.get('Content-Type'))) { ready.delete(url); return; }
    const pictures = [...(await r.clone().text()).matchAll(/<img class="pic" src="([^"]+)"/g)].slice(0, 8);
    await Promise.all(pictures.map(one => fetch(new URL(one[1].replaceAll('&amp;', '&'), url)).catch(() => {})));
  } catch { ready.delete(url); }
};
addEventListener('message', e => {
  const url = new URL(e.data?.load || 'x:', location.href);
  if (url.origin === location.origin && url.pathname.startsWith(base + '/') && !url.pathname.startsWith(base + '/api/')) e.waitUntil(load(url.href.split('#')[0]));
});

// page: the copy that is ready, or from the internet, without internet the last copy.
const page = async (e, path) => {
  const url = e.request.url.split('#')[0], early = ready.get(url);
  ready.delete(url);
  if (early?.until > Date.now() && !['reload', 'no-cache'].includes(e.request.cache)) {
    const r = await early.answer.catch(() => null);
    // The real request counts the view and is the copy for later.
    if (r?.ok && !r.redirected) { e.waitUntil(real(e, path).catch(() => {})); return r; }
  }
  return real(e, path);
};
const real = async (e, path) => {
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
  if (e.request.method !== 'GET') ready.clear();
  if (e.request.method !== 'GET' || url.origin !== location.origin || !url.pathname.startsWith(base + '/')) return;
  const path = url.pathname.slice(base.length);
  if (e.request.mode === 'navigate') { if (!path.startsWith('/api/')) e.respondWith(page(e, path)); }
  else if (path.startsWith('/storefront/') && url.search || e.request.destination === 'image') e.respondWith(file(e));
});
// The messages of notify-api on the lock screen.
addEventListener('push', e => {
  let n = {};
  try { n = e.data.json(); } catch {}
  e.waitUntil(registration.showNotification(n.title || 'News', { body: n.text, tag: n.id, data: n.link, icon: base + '/storefront/icon-192.png' }));
});
addEventListener('notificationclick', e => {
  e.notification.close();
  const to = new URL(e.notification.data || base + '/', location.origin);
  if (to.origin !== location.origin) return;
  e.waitUntil(clients.matchAll({ type: 'window' }).then(async all => {
    const open = all.find(c => c.url === to.href) || all[0];
    if (!open) return clients.openWindow(to.href);
    await open.focus();
    if (open.url !== to.href) await open.navigate(to.href).catch(() => clients.openWindow(to.href));
  }));
});
