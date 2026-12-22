// shop_street_browser.test.mjs — the painted Shops street
// (static/js/widgets/shop_street.js) in a real Chromium.
//
// A dealer stands beside their shop and turns up at their hour; players see
// no trace of one who isn't here, the Owner sees them faded. On a shop's own
// page the widget shows that shop and the dealers beside it, and pressing the
// building asks the room to open instead of following the link.
//
// Needs playwright-core and a Chromium (see _browser_env.mjs); skips locally,
// and fails under CI, when either is missing.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { existsSync, readFileSync, statSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import { pw, chromePath, skip } from './_browser_env.mjs';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const FILES = ['shop_facades', 'shop_storefront_architecture', 'shop_storefront', 'shop_front_painted', 'shop_room_live', 'shop_street'];
const shop = (id, name, dealer) => ({ id, name, url: '#' + id, townId: '', townName: '', saved: true, front: { style: 'timber', colour: '#d7b98f', awning: 'none', sign: 'board', wares: [], closed: 'dark', ...(dealer ? { dealer } : {}) } });

async function street(t, { hour = 'night', gm = false, one = '', shops } = {}) {
  const browser = await pw.chromium.launch({ executablePath: chromePath, args: ['--no-sandbox'] });
  t.after(() => browser.close());
  const p = await browser.newPage({ viewport: { width: 1200, height: 800 } });
  p.errors = [];
  p.on('pageerror', (e) => p.errors.push(e.message));
  await p.route('**/*', (r) => {
    const path = new URL(r.request().url()).pathname, file = join(root, path);
    if (path === '/') return r.fulfill({ contentType: 'text/html;charset=utf-8', body: '<!doctype html><html data-motion="off"><head><meta charset="utf-8"><link rel="stylesheet" href="/static/css/shop_street.css"><style>[hidden]{display:none!important}</style></head><body><section id="w"></section></body></html>' });
    return path.startsWith('/static/') && existsSync(file) && statSync(file).isFile() ? r.fulfill({ path: file }) : r.fulfill({ status: 404, body: '' });
  });
  await p.goto('http://shop.test/');
  await p.evaluate((view) => {
    window.Chronicle = {
      escapeHtml: (s) => String(s).replace(/[&<>"']/g, (c) => '&#' + c.charCodeAt(0) + ';'),
      register: (n, impl) => { window.__impl = impl; },
      apiFetch: (url, o) => { if (o && o.body) window.__sent = o.body; return Promise.resolve({ ok: true, status: 200, json: () => Promise.resolve(JSON.parse(JSON.stringify(view))) }); }
    };
  }, { open: true, truncated: false, shops, looks: { '': { place: 'city', weather: 'clear', hour, follow: false } } });
  for (const f of FILES) await p.addScriptTag({ url: '/static/js/widgets/' + f + '.js' });
  await p.evaluate(([mount, one]) => { const w = document.getElementById('w'); for (const k in mount) w.setAttribute(k, mount[k]); if (one) w.setAttribute('data-shop', one); window.__impl.init(w); }, [MOUNT(gm), one]);
  await p.waitForSelector('.ss-lot', { state: 'attached' });
  return p;
}
const names = (p) => p.$$eval('.ss-lot:not([hidden]) .ss-nm', (e) => e.map((x) => x.textContent));
function MOUNT(gm) { return { 'data-campaign-id': 'c1', ...(gm ? { 'data-can-dress': 'true' } : {}) }; }
const SHOPS = [shop('a', 'Dark Dealer', { figure: 'pedlar', by: 'b', when: 'night' }), shop('b', 'Bakery'), shop('c', 'Smithy')];

test('a dealer stands beside their shop at night and leaves no trace for players by day', { skip }, async (t) => {
  let p = await street(t, { shops: SHOPS });
  assert.deepEqual(await names(p), ['Bakery', 'Dark Dealer', 'Smithy']);
  assert.deepEqual(p.errors, []);
  p = await street(t, { shops: SHOPS, hour: 'day' });
  assert.deepEqual(await names(p), ['Bakery', 'Smithy']);
  p = await street(t, { shops: SHOPS, hour: 'day', gm: true });
  assert.deepEqual(await names(p), ['Bakery', 'Dark Dealer (not here now)', 'Smithy']);
});

test('dealers who stand beside each other are all still listed', { skip }, async (t) => {
  const p = await street(t, { shops: [shop('a', 'One', { figure: 'coat', by: 'b', when: 'always' }), shop('b', 'Two', { figure: 'goblin', by: 'a', when: 'always' })] });
  assert.equal((await names(p)).length, 2);
});

test('on a shop\'s own page its building opens the room and the dealer keeps their link', { skip }, async (t) => {
  const p = await street(t, { shops: [SHOPS[1], SHOPS[0]], one: 'b' });
  const got = await p.evaluate(() => {
    const seen = []; document.addEventListener('shop:enter', (e) => seen.push(e.detail.shop));
    const press = (id) => { const e = new MouseEvent('click', { bubbles: true, cancelable: true }); document.querySelector('[data-front="' + id + '"]').dispatchEvent(e); return e.defaultPrevented; };
    return { own: press('b'), dealer: press('a'), seen };
  });
  assert.deepEqual(got, { own: true, dealer: false, seen: ['b'] });
  assert.deepEqual(p.errors, []);
});

test('the dealer lists match the server', { skip }, async (t) => {
  const p = await street(t, { shops: SHOPS });
  const go = readFileSync(join(root, 'internal/plugins/armory/shop_front_dealer.go'), 'utf8');
  const list = (n) => [...go.match(new RegExp(n + '\\s*= setOf\\(([^)]*)\\)'))[1].matchAll(/"([^"]*)"/g)].map((m) => m[1]).sort();
  const js = await p.evaluate(() => ({ f: Object.keys(ChronicleShopStreet.dealers).sort(), w: Object.keys(ChronicleShopStreet.when).sort() }));
  assert.deepEqual(js, { f: list('shopDealerFigures'), w: list('shopDealerWhen') });
  for (const f of js.f) assert.ok(existsSync(join(root, 'static/img/shop/front/d_' + f + '.webp')), f);
});
