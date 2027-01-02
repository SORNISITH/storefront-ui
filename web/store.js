const set = JSON.parse(document.getElementById('settings').textContent);
const $ = id => document.getElementById(id);
const make = (tag, text, props = {}) => Object.assign(document.createElement(tag), props, text != null && { textContent: text });

let timer;
const say = (text, bad) => { const n = $('note'); n.textContent = text; n.className = bad ? 'error' : ''; n.hidden = false; clearTimeout(timer); timer = setTimeout(() => { n.hidden = true; }, bad ? 8000 : 3000); };
// n = things in the cart, '' = not signed in; kept, so the next page shows it at once ("g2" = a guest with 2 things).
let guest = false;
const showCount = n => {
  const e = $('count'), out = guest || n === '';
  for (const one of [e, document.querySelector('[data-count]')]) if (one) { one.textContent = n; one.hidden = !n; }
  for (const link of document.querySelectorAll('#enter,[data-guest]')) link.hidden = !out;
  for (const link of document.querySelectorAll('[data-user]')) link.hidden = out;
  try {
    const now = guest ? "g" + n : String(n), old = localStorage.nzCart ?? '';
    localStorage.nzCart = now;
    if (!old || !now || (old[0] === 'g') !== guest) { delete localStorage.nzOrders; nzOrders(); } // somebody else now
  } catch { /* no storage */ }
};

const count = async () => {
  const r = await fetch(set.cart, { headers: { Accept: 'application/json' } });
  if (r.status === 401) { showCount(''); return; }
  if (!r.ok) return;
  const now = await r.json();
  guest = !!now.guest;
  showCount(now.quantity);
};
if (set.cart) count().catch(() => {});

// Search: suggestions under the field.
const input = document.querySelector('#search input'), found = $('found');
let wait, turn = 0;
// named: the name, for a shop also the badge; the badge is HTML of our own server without any text of people.
const named = p => { const e = make('span', p.name); if (p.badge) { const b = make('span', null, { innerHTML: p.badge }); e.append(' ', b); } return e; };
input.addEventListener('input', () => {
  clearTimeout(wait);
  const q = input.value.trim(), mine = ++turn;
  if (!q) { found.hidden = true; return; }
  wait = setTimeout(async () => {
    const r = await fetch(`${set.base}/suggest?` + new URLSearchParams({ q })).catch(() => null);
    if (mine !== turn || !r?.ok) return;
    const list = await r.json();
    if (mine !== turn) return;
    found.replaceChildren(...list.map(p => { const a = make('a', null, { href: p.url }); a.append(p.image ? make('img', null, { src: p.image, alt: '', width: 40, height: 40 }) : make('span', ''), named(p), make('b', p.price)); return a; }));
    found.hidden = !list.length;
  }, 200);
});
document.addEventListener('click', e => { if (!e.target.closest('#search')) found.hidden = true; });
$('search').addEventListener('keydown', e => {
  if (e.key === 'Escape') { found.hidden = true; input.focus(); }
  if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp' || found.hidden) return;
  e.preventDefault();
  const all = [input, ...found.children];
  all[(all.indexOf(document.activeElement) + (e.key === 'ArrowDown' ? 1 : all.length - 1)) % all.length].focus();
});

// The next products come into the same page.
$('more')?.addEventListener('click', async e => {
  const link = e.currentTarget;
  if (e.ctrlKey || e.metaKey || e.shiftKey) return;
  e.preventDefault();
  if (link.ariaBusy === 'true') return;
  link.ariaBusy = 'true';
  try {
    const r = await fetch(link.href);
    if (!r.ok) throw 0;
    const page = new DOMParser().parseFromString(await r.text(), 'text/html'), next = page.getElementById('more');
    $('list').append(...page.querySelectorAll('#list > li'));
    if (next) link.setAttribute('href', next.getAttribute('href')); else link.remove();
  } catch { location.href = link.href; }
  link.ariaBusy = 'false';
});

// The small picture stays behind the big one until the big one is ready.
const big = $('big'), sharp = big?.firstElementChild;
const clear = () => { if (sharp.naturalWidth) big.style.backgroundImage = ''; };
if (big) { sharp.addEventListener('load', clear); if (sharp.complete) clear(); }
for (const a of document.querySelectorAll('.thumbs a')) {
  const load = () => Object.assign(new Image(), { src: a.dataset.big });
  a.addEventListener('pointerenter', load, { once: true });
  a.addEventListener('click', e => {
    if (e.ctrlKey || e.metaKey || e.shiftKey) return;
    e.preventDefault(); look(a);
    // The picture of another color also picks that color.
    const url = a.getAttribute('href'), option = [...document.querySelectorAll('[data-image]:not(:disabled)')].filter(o => o.dataset.image === url);
    if (option.length && !option.some(o => o.checked)) { option[0].checked = true; choose(); }
  });
}
// look: shows the picture of a small one.
async function look(a) {
  big.href = a.href;
  document.querySelector('.thumbs [aria-current]').removeAttribute('aria-current'); a.setAttribute('aria-current', 'true');
  await Object.assign(new Image(), { src: a.dataset.big }).decode().catch(() => {});
  if (big.href === a.href) sharp.src = a.dataset.big;
}

const buy = $('buy'), quantity = buy?.elements.quantity;
const choose = () => {
  const v = buy.querySelector('[name=variant_id]:checked');
  if (!v) return;
  const left = Number(v.dataset.stock);
  $('price').textContent = v.dataset.price;
  $('was').textContent = v.dataset.was; $('was').hidden = !v.dataset.was;
  $('stock').textContent = left < 1 ? set.texts.sold : left < 6 ? set.texts.left.replace('{n}', left) : set.texts.stock;
  if (quantity) { quantity.max = left; if (quantity.value > left) quantity.value = Math.max(1, left); }
};
if (buy) { choose(); buy.addEventListener('change', e => {
  choose();
  if (e.target.name !== 'variant_id') return;
  // An option without its own picture shows the main one.
  const all = [...document.querySelectorAll('.thumbs a')], a = all.find(one => one.getAttribute('href') === e.target.dataset.image) || all[0];
  if (a) look(a);
}); buy.addEventListener('submit', async e => {
  e.preventDefault();
  const button = buy.querySelector('.primary');
  if (button.disabled) return;
  button.disabled = true;
  try {
    const r = await fetch(set.cart, { method: 'POST', headers: { 'Content-Type': 'application/json', Accept: 'application/json' }, body: JSON.stringify({ variant_id: buy.querySelector('[name=variant_id]:checked').value, quantity: Number(quantity.value) }) });
    if (r.status === 401 && set.login) { location.href = set.login; return; }
    const out = await r.json().catch(() => ({}));
    if (!r.ok) throw new Error(out.error);
    guest = !!out.guest; showCount(out.quantity); say(set.texts.added);
  } catch (error) { say(error.message || set.texts.error, true); } finally { button.disabled = false; }
}); }

// Saved products: kept by the server, the list of IDs also here for the button.
const wish = $('wish');
if (wish) {
  const list = () => { try { return JSON.parse(localStorage.nzWishes || '[]'); } catch { return []; } };
  const paint = on => { wish.setAttribute('aria-pressed', on); wish.textContent = on ? '♥ ' + set.texts.saved : '♡ ' + set.texts.save; };
  paint(list().includes(wish.dataset.id));
  wish.addEventListener('click', async () => {
    const id = wish.dataset.id, on = wish.getAttribute('aria-pressed') !== 'true';
    wish.disabled = true;
    try {
      const r = await fetch(`${set.wish}/${encodeURIComponent(id)}`, { method: on ? 'PUT' : 'DELETE', headers: { Accept: 'application/json' } });
      if (r.status === 401 && set.login) { location.href = set.login; return; }
      if (!r.ok) throw new Error((await r.json().catch(() => ({}))).error);
      paint(on);
      try { localStorage.nzWishes = JSON.stringify(on ? [...list(), id].slice(-500) : list().filter(one => one !== id)); } catch { /* no storage */ }
    } catch (error) { say(error.message || set.texts.error, true); } finally { wish.disabled = false; }
  });
}

// Report: tells the staff about a product, a shop or a person.
document.querySelector('[data-report]')?.addEventListener('click', async e => {
  const button = e.currentTarget, reason = prompt(set.texts.why)?.trim();
  if (!reason) return;
  button.disabled = true;
  try {
    const r = await fetch(set.report, { method: 'POST', headers: { 'Content-Type': 'application/json', Accept: 'application/json' }, body: JSON.stringify({ topic: button.dataset.report, reason }) });
    if (r.status === 401 && set.login) { location.href = set.login; return; }
    if (!r.ok) throw 0;
    say(set.texts.thanks);
  } catch { say(set.texts.error, true); button.disabled = false; }
});
// The address of a product, without the rest of a copied one.
const copy = $('copy'), share = $('share');
if (copy) {
  const link = () => new URL(copy.dataset.link, location.href).href;
  copy.addEventListener('click', async () => {
    try { await navigator.clipboard.writeText(link()); } catch { // no clipboard without https
      const text = document.createElement('textarea');
      text.value = link(); text.readOnly = true; text.style.cssText = 'position:fixed;top:0;opacity:0;font-size:16px';
      document.body.append(text); text.select(); text.setSelectionRange(0, text.value.length);
      const done = document.execCommand('copy'); text.remove(); copy.focus();
      if (!done) { say(set.texts.error, true); return; }
    }
    say(set.texts.copied);
  });
  share.hidden = !navigator.share;
  share.addEventListener('click', () => navigator.share({ title: document.title, url: link() }).catch(() => {}));
}

// Like a shop or a person.
const like = $('like');
if (like) {
  const at = `${set.like}/${encodeURIComponent(like.dataset.id)}`;
  const paint = ({ likes, liked }) => { like.setAttribute('aria-pressed', liked); like.querySelector('b').textContent = likes; };
  const send = async method => {
    const r = await fetch(at, { method, headers: { Accept: 'application/json' } });
    if (r.status === 401 && set.login) { location.href = set.login; return; }
    const out = await r.json().catch(() => ({}));
    if (!r.ok) throw new Error(out.error);
    paint(out);
  };
  send('GET').catch(() => {});
  like.addEventListener('click', async () => {
    like.disabled = true;
    try { await send(like.getAttribute('aria-pressed') === 'true' ? 'DELETE' : 'PUT'); } catch (error) { say(error.message || set.texts.error, true); } finally { like.disabled = false; }
  });
}

$('ask')?.addEventListener('submit', async e => {
  e.preventDefault();
  const form = e.target, f = form.elements, button = form.querySelector('.primary');
  if (button.disabled) return;
  button.disabled = true;
  try {
    const r = await fetch(set.ask, { method: 'POST', headers: { 'Content-Type': 'application/json', Accept: 'application/json' }, body: JSON.stringify({ name: f.name.value, phone: f.phone.value, website: f.website.value, subject: ('Pre-order: ' + form.dataset.name).slice(0, 200), text: `${f.quantity.value} × ${form.dataset.name}\n${location.href}\n${f.note.value}` }) });
    const out = await r.json().catch(() => ({}));
    if (!r.ok) throw new Error(out.error);
    form.replaceChildren(form.querySelector('h1'), make('p', set.texts.asked, { role: 'status' }));
  } catch (error) { say(error.message || set.texts.error, true); button.disabled = false; }
});

// The owner moves, zooms and changes the photo and the cover on the page.
const fields = document.querySelectorAll('[data-photo]');
if (fields.length) import(set.files + '/crop.js').catch(() => null).then(cut => { for (const field of fields) {
  const pen = field.parentNode, box = pen.parentNode, cover = field.dataset.photo === 'cover';
  const take = async file => {
    if (!file) return;
    const body = new FormData();
    body.append('file', file); pen.ariaBusy = 'true'; field.disabled = true;
    const read = async r => { const out = r.status === 204 ? {} : await r.json().catch(() => ({})); if (!r.ok) throw new Error(out.error); return out; };
    try {
      const { url } = await read(await fetch(set.files + '?public=1', { method: 'POST', headers: { Accept: 'application/json' }, body }));
      await read(await fetch(field.dataset.api, { method: 'PUT', headers: { 'Content-Type': 'application/json', Accept: 'application/json' }, body: JSON.stringify({ [field.dataset.photo]: url }) }));
      for (const old of box.querySelectorAll('img, .pic')) old.remove();
      box.prepend(make('img', null, { src: url + '?w=' + (cover ? 1600 : 400), alt: '' }));
      say(set.texts.saved);
    } catch (error) { say(error.message || set.texts.error, true); }
    pen.ariaBusy = 'false'; field.disabled = false;
  };
  if (cut) cut.field(field, { ratio: cover ? 4 : 1 }, () => box.querySelector('img')?.getAttribute('src').split('?w=')[0], take);
  else field.addEventListener('change', () => { const file = field.files[0]; field.value = ''; take(file); });
} });

// The person shows a list to everybody or keeps it private.
document.addEventListener('change', async e => {
  const tick = e.target;
  if (!tick.dataset.tab) return;
  tick.disabled = true;
  try {
    const r = await fetch(set.tab + '/' + tick.dataset.tab, { method: 'PUT', headers: { 'Content-Type': 'application/json', Accept: 'application/json' }, body: JSON.stringify({ public: tick.checked }) });
    if (!r.ok) throw new Error((await r.json().catch(() => ({}))).error);
    say(tick.checked ? set.texts.shown : set.texts.private);
    document.querySelector(`#activity nav a[href^="?tab=${tick.dataset.tab}#"] .lock`)?.toggleAttribute('hidden', tick.checked);
  } catch (error) { tick.checked = !tick.checked; say(error.message || set.texts.error, true); }
  tick.disabled = false;
});

// The lists of a person change without a new page.
if ($('activity')) {
  // toTab: on a phone the row of tabs is wider than the page.
  const toTab = () => { const tab = document.querySelector('#activity [aria-current]'), row = tab?.parentNode; if (row) row.scrollLeft = tab.offsetLeft - row.offsetLeft - (row.clientWidth - tab.offsetWidth) / 2; };
  toTab(); document.fonts.ready.then(toTab);
  const tabOf = () => new URLSearchParams(location.search).get('tab');
  let now = tabOf(), last = 0;
  // ahead: the list of a tab is loaded when somebody points at it, kept for 10 seconds.
  const ready = new Map(), get = async url => { const r = await fetch(url); if (!r.ok) throw 0; return r.text(); };
  const ahead = e => {
    const url = e.target.closest?.('#activity nav a:not([aria-current])')?.href;
    if (!url || ready.get(url)?.until > Date.now()) return;
    const text = get(url); text.catch(() => ready.delete(url));
    ready.set(url, { text, until: Date.now() + 10000 });
  };
  for (const kind of ['pointerover', 'pointerdown', 'focusin']) document.addEventListener(kind, ahead, { passive: true });
  document.addEventListener('change', () => ready.clear());
  const open = async url => {
    const mine = ++last, early = ready.get(url);
    ready.delete(url);
    $('activity').ariaBusy = 'true';
    try {
      const next = new DOMParser().parseFromString(await (early?.until > Date.now() ? early.text : get(url)), 'text/html').getElementById('activity');
      if (mine !== last) return false;
      if (!next) throw 0;
      $('activity').replaceWith(next);
      toTab();
      return true;
    } catch { if (mine === last) location.href = url; return false; }
  };
  document.addEventListener('click', async e => {
    const link = e.target.closest?.('#activity nav a');
    if (!link || e.button || e.ctrlKey || e.metaKey || e.shiftKey || e.altKey) return;
    e.preventDefault();
    const url = link.href;
    if (!await open(url)) return;
    history.pushState(null, '', url.split('#')[0]); now = tabOf();
    document.querySelector('#activity [aria-current]').focus({ preventScroll: true });
  });
  addEventListener('popstate', () => { if (tabOf() !== now) { now = tabOf(); open(location.href); } });
}

// Every upload field takes files that are dropped on it; a file next to it does not open and close the page.
const fits = (field, file) => !field.accept || field.accept.split(',').some(a => a.trim().startsWith('.') ? file.name.toLowerCase().endsWith(a.trim()) : new RegExp('^' + a.trim().replace('*', '.*') + '$').test(file.type));
for (const kind of ['dragover', 'dragleave', 'drop']) document.addEventListener(kind, e => {
  if (!e.dataTransfer?.types.includes('Files') || !document.querySelector('[type=file]')) return;
  e.preventDefault();
  const from = e.target.closest ? e.target : e.target.parentElement;
  const place = from?.closest(':is(label,.cover,.face,.pic):has([type=file]:not(:disabled))'), field = place?.querySelector('[type=file]');
  if (!field || field.closest('[hidden]')) return;
  place.classList.toggle('over', kind === 'dragover');
  const files = kind === 'drop' ? [...e.dataTransfer.files].filter(file => fits(field, file)).slice(0, field.multiple ? 99 : 1) : [];
  if (!files.length) return;
  const all = new DataTransfer();
  for (const file of files) all.items.add(file);
  field.files = all.files;
  field.dispatchEvent(new Event('change', { bubbles: true }));
});

// The QR code of a shop as a PNG, for a print or a message.
$('qr_save')?.addEventListener('click', async e => {
  const image = $('qr_box').querySelector('img'), paper = document.createElement('canvas'), a = document.createElement('a');
  await image.decode();
  paper.width = 1200; paper.height = 1520;
  paper.getContext('2d').drawImage(image, 0, 0, 1200, 1520);
  a.href = paper.toDataURL('image/png'); a.download = e.target.dataset.name + '.png'; a.click();
});

// The big picture of a small one or of an option is loaded when somebody points at it.
for (const kind of ['pointerover', 'pointerdown', 'focusin']) document.addEventListener(kind, e => {
  const option = e.target.closest?.('.options label')?.querySelector('[data-image]')?.dataset.image;
  const a = e.target.closest?.('.thumbs a') || option && [...document.querySelectorAll('.thumbs a')].find(one => one.getAttribute('href') === option);
  if (a) new Image().src = a.dataset.big;
}, { passive: true });
