const set = JSON.parse(document.getElementById('settings').textContent);
const $ = id => document.getElementById(id);
const make = (tag, text, props = {}) => Object.assign(document.createElement(tag), props, text != null && { textContent: text });

let timer;
const say = (text, bad) => { const n = $('note'); n.textContent = text; n.className = bad ? 'error' : ''; n.hidden = false; clearTimeout(timer); timer = setTimeout(() => { n.hidden = true; }, bad ? 8000 : 3000); };
// n = things in the cart, '' = not signed in; kept, so the next page shows it at once.
const showCount = n => {
  const e = $('count'), out = n === '';
  if (e) { e.textContent = n; e.hidden = !n; }
  if ($('enter')) $('enter').hidden = !out;
  for (const link of document.querySelectorAll('[data-user]')) link.hidden = out;
  try { localStorage.nzCart = n; } catch { /* no storage */ }
};

const count = async () => {
  const r = await fetch(set.cart, { headers: { Accept: 'application/json' } });
  if (r.status === 401) { showCount(''); return; }
  if (!r.ok) return;
  showCount((await r.json()).quantity);
};
if (set.cart) count().catch(() => {});

// Search: suggestions under the field.
const input = document.querySelector('#search input'), found = $('found');
let wait, turn = 0;
input.addEventListener('input', () => {
  clearTimeout(wait);
  const q = input.value.trim(), mine = ++turn;
  if (!q) { found.hidden = true; return; }
  wait = setTimeout(async () => {
    const r = await fetch(`${set.base}/suggest?` + new URLSearchParams({ q })).catch(() => null);
    if (mine !== turn || !r?.ok) return;
    const list = await r.json();
    if (mine !== turn) return;
    found.replaceChildren(...list.map(p => { const a = make('a', null, { href: p.url }); a.append(p.image ? make('img', null, { src: p.image, alt: '', width: 40, height: 40 }) : make('span', ''), make('span', p.name), make('b', p.price)); return a; }));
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
  a.addEventListener('click', async e => {
    if (e.ctrlKey || e.metaKey || e.shiftKey) return;
    e.preventDefault();
    big.href = a.href;
    document.querySelector('.thumbs [aria-current]').removeAttribute('aria-current'); a.setAttribute('aria-current', 'true');
    await load().decode().catch(() => {});
    if (big.href === a.href) sharp.src = a.dataset.big;
  });
}

const buy = $('buy'), quantity = buy?.elements.quantity;
const choose = () => {
  const v = buy.querySelector('[name=variant_id]:checked');
  if (!v) return;
  const left = Number(v.dataset.stock);
  $('price').textContent = v.dataset.price;
  $('stock').textContent = left < 1 ? set.texts.sold : left < 6 ? set.texts.left.replace('{n}', left) : set.texts.stock;
  if (quantity) { quantity.max = left; if (quantity.value > left) quantity.value = Math.max(1, left); }
};
if (buy) { choose(); buy.addEventListener('change', choose); buy.addEventListener('submit', async e => {
  e.preventDefault();
  const button = buy.querySelector('.primary');
  if (button.disabled) return;
  button.disabled = true;
  try {
    const r = await fetch(set.cart, { method: 'POST', headers: { 'Content-Type': 'application/json', Accept: 'application/json' }, body: JSON.stringify({ variant_id: buy.querySelector('[name=variant_id]:checked').value, quantity: Number(quantity.value) }) });
    if (r.status === 401 && set.login) { location.href = set.login; return; }
    const out = await r.json().catch(() => ({}));
    if (!r.ok) throw new Error(out.error);
    showCount(out.quantity); say(set.texts.added);
  } catch (error) { say(error.message || set.texts.error, true); } finally { button.disabled = false; }
}); }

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
