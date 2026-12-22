// shop_room_long_browser.test.mjs — the long shop room
// (static/js/widgets/shop_room_long.js) in a real Chromium.
//
// Every starter room draws every kind of bay as sound SVG, and each painting
// it uses is in the repo. A shop opens on its bays, walks and answers a press
// on a good; when the paintings cannot be read it draws the
// bays without them instead of leaving walls bare. With motion off nothing
// in the room is left running.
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
const FILES = ['icons', 'paper', 'counter', 'long', 'live', 'parts_strange', 'parts_trades', 'parts_places', 'parts_buildings'].map((f) => 'shop_room_' + f + '.js').concat('shop_room.js');

const sells = (id, name, icon, price, quantity) => ({ id, relationType: 'sells', targetEntityId: 'e' + id, targetEntityName: name, targetEntityType: 'Goods', targetEntityIcon: 'fa-' + icon, metadata: { price, currency: 'gp', quantity } });
const GOODS = [sells(11, 'Healing Potion', 'flask', 2, 4), sells(12, 'Spellbook', 'book', 25, 1), sells(13, 'Bandages', 'bandage', 1, 6), sells(14, 'Dagger', 'dagger', 2, 2)];
const LAYOUT = { layout: { version: 1, roomType: 'apothecary', setting: 'room', size: 'm', furniture: 'normal', decorations: 'some', palette: 'oak', seeds: { room: 1, goods: 1, deco: 1 }, look: 'counter', mood: '', effects: null, pieces: [], decor: [], items: {}, portrait: null, lines: ['Evening.'] } };
const BUYERS = { canBuyNow: true, buyers: [] };

async function page(t, { motion = 'off', paintings = true } = {}) {
  const browser = await pw.chromium.launch({ executablePath: chromePath, args: ['--no-sandbox'] });
  t.after(() => browser.close());
  const p = await browser.newPage({ viewport: { width: 1200, height: 760 } });
  p.errors = [];
  p.on('pageerror', (e) => p.errors.push(e.message));
  await p.route('**/*', (r) => {
    const path = new URL(r.request().url()).pathname, file = join(root, path);
    if (path === '/') return r.fulfill({ contentType: 'text/html;charset=utf-8', body: `<!doctype html><html data-motion="${motion}"><head><meta charset="utf-8"><style>[hidden]{display:none}body{margin:0}</style></head><body><div id="w" data-widget="shop_room" data-room-endpoint="/campaigns/c1/armory/shops/s1/room" data-relations-endpoint="/rel" data-shop-name="The Shop" data-campaign-url="/campaigns/c1" data-csrf-token="t"></div></body></html>` });
    if (!paintings && path.startsWith('/static/img/shop/room/')) return r.fulfill({ status: 404, body: '' });
    return path.startsWith('/static/') && existsSync(file) && statSync(file).isFile() ? r.fulfill({ path: file }) : r.fulfill({ status: 404, body: '' });
  });
  await p.goto('http://shop.test/');
  await p.evaluate(([goods, layout, buyers]) => {
    window.Chronicle = {
      escapeHtml: (s) => String(s).replace(/[&<>"']/g, (c) => '&#' + c.charCodeAt(0) + ';'),
      register: (n, impl) => { window.__impl = impl; },
      apiFetch: (url) => Promise.resolve({ ok: true, status: 200, json: () => Promise.resolve(JSON.parse(JSON.stringify(/room$/.test(url) ? layout : /buyers$/.test(url) ? buyers : goods))) })
    };
  }, [GOODS, LAYOUT, BUYERS]);
  for (const f of FILES) await p.addScriptTag({ url: '/static/js/widgets/' + f });
  return p;
}

async function enter(p) {
  await p.evaluate(() => window.__impl.init(document.getElementById('w')));
  await p.waitForSelector('.shr-front');
  await p.click('.shr-front');
  await p.waitForFunction(() => { const s = document.querySelector('.srl'); return s && !s.classList.contains('src-baking') && document.querySelector('.srl-bay.on'); }, null, { timeout: 45000 });
}

test('every starter draws every bay, from paintings that exist', { skip }, async (t) => {
  const p = await page(t);
  const got = await p.evaluate(() => {
    const C = window.ShopRoomCounter, L = window.ShopRoomLong, bad = [], pics = {};
    const goods = [{ id: 1, n: 'Potion', ic: 'flask', c: '#aa3344', price: '2 gp', left: 3 }, { id: 2, n: 'Odd thing', ic: 'anchor', c: '#8a8e96', price: '1 gp', left: 1 }];
    C.starters.forEach((s) => Object.keys(L.options.kinds).forEach((kind) => [false, true].forEach((plain) => L.options.floors.forEach((floor, i) => {
      if (i && kind !== 'wall') return;
      const where = [s.name, kind, floor, plain ? 'plain' : 'painted'].join(' / ');
      try {
        const v = C.drawBay({ kind, theme: C.normalise(s), goods, props: kind === 'bench' ? C.options.floorProps.concat(C.options.props.slice(0, 40)) : s.props, floor, at: 300, seed: 3, plain }, {}, '');
        const doc = new DOMParser().parseFromString('<svg xmlns="http://www.w3.org/2000/svg">' + v.svg + '</svg>', 'image/svg+xml');
        if (doc.querySelector('parsererror')) bad.push(where + ': broken drawing');
        if (/NaN|undefined/.test(v.svg)) bad.push(where + ': ' + v.svg.match(/.{60}(NaN|undefined).{20}/)?.[0]);
        // Every filter the drawing asks for has to be in it, or the part vanishes.
        (v.svg.match(/filter="url\(#[^)]+\)/g) || []).forEach((f) => { const id = f.slice(13, -1); if (!v.svg.includes('id="' + id + '"') && !bad.includes(where + ': no ' + id)) bad.push(where + ': no ' + id); });
        if (plain && v.pics.length) bad.push(where + ': paintings in a plain bay');
        v.pics.forEach((u) => { pics[u] = 1; });
      } catch (e) { bad.push(where + ': ' + e.message); }
    }))));
    return { bad, pics: Object.keys(pics) };
  });
  assert.deepEqual(got.bad.slice(0, 12), []);
  assert.ok(got.pics.length > 20, String(got.pics.length));
  for (const u of got.pics) assert.ok(existsSync(join(root, u)), u);
});

test('every painted good has its picture', () => {
  const src = readFileSync(join(root, 'static/js/widgets/shop_room_counter.js'), 'utf8');
  const table = src.slice(src.indexOf('var PAINTED = {'), src.indexOf('};', src.indexOf('var PAINTED = {')));
  const names = [...table.matchAll(/: '([a-z]+)'/g)].map((m) => m[1]);
  assert.ok(names.length > 30);
  for (const n of new Set(names)) assert.ok(existsSync(join(root, 'static/img/shop/room', `g_${n}.webp`)), n);
});

test('a shop opens on its bays, walks and answers a press on a good', { skip }, async (t) => {
  const p = await page(t);
  await enter(p);
  assert.ok(await p.$$eval('.srl-bay', (b) => b.length) >= 6);
  const before = await p.$eval('.srl-walk', (w) => w.scrollLeft);
  await p.focus('.srl-walk');
  await p.keyboard.press('ArrowRight');
  await p.waitForFunction((x) => document.querySelector('.srl-walk').scrollLeft > x, before);
  await p.waitForSelector('.srl-hot[data-k="ware:11"]', { state: 'attached' });
  await p.click('.srl-hot[data-k="ware:11"]');
  await p.waitForSelector('.srl-hot.sel[data-k="ware:11"]');
  const small = await p.$$eval('.srl-hot', (b) => b.map((x) => x.getBoundingClientRect()).filter((r) => r.width < 43.5 || r.height < 43.5).length);
  assert.equal(small, 0);
  assert.equal(await p.evaluate(() => document.querySelector('.srl').getAnimations({ subtree: true }).filter((a) => a.playState === 'running').length), 0);
  assert.deepEqual(p.errors, []);
});

test('each kind of shop is furnished its own way, every good has one place, and kept goods stay put', { skip }, async (t) => {
  const p = await page(t);
  const got = await p.evaluate(() => {
    const L = window.ShopRoomLong, C = window.ShopRoomCounter, bad = [], rooms = {};
    const ICONS = ['flask', 'book', 'sword', 'ring', 'scroll', 'box', 'jar', 'shield-halved', 'gem', 'leaf', 'shirt', 'broom'];
    const make = (n) => Array.from({ length: n }, (_, i) => ({ id: i + 1, n: 'Good ' + i, ic: ICONS[i % ICONS.length], p: i % 9, qty: i % 5 ? 2 : null }));
    ['general', 'forge', 'apothecary', 'library', 'jeweler', 'market'].forEach((type) => [0, 1, 7, 30, 140].forEach((n) => {
      const its = make(n), r = L.usual(C.starterFor(type), its, type), st = L.stock(r.list, its), all = r.list.flatMap((b) => st[b.id]);
      if (all.length !== n || new Set(all.map((g) => g.id)).size !== n || st.more.length) bad.push(type + ' ' + n + ': ' + all.length + ' placed');
      if (JSON.stringify(L.normalise(r)) !== JSON.stringify(r)) bad.push(type + ' ' + n + ': the usual room is not a sound one');
      r.list.forEach((b) => { if (st[b.id].length > L.options.capOf(b.kind)) bad.push(type + ': too much in ' + b.kind); });
      if (n === 30) rooms[type] = r.list.map((b) => b.kind).join();
    }));
    const list = [{ id: 1, kind: 'door' }, { id: 2, kind: 'keeper' }, { id: 3, kind: 'shelves' }, { id: 4, kind: 'rack', goods: ['2', '99'] }], kept = L.stock(list, make(4));
    return { bad, rooms, kept: kept[4].map((g) => g.id), twice: L.normalise({ list: list.concat({ id: 5, kind: 'table', goods: ['2', 'x', '3'] }) }).list.map((b) => b.goods) };
  });
  assert.deepEqual(got.bad, []);
  assert.equal(new Set(Object.values(got.rooms)).size, 6);
  assert.equal(got.kept[0], 2);
  assert.deepEqual(got.twice.slice(3), [['2', '99'], ['3']]);
});

test('without the paintings the bays are still drawn', { skip }, async (t) => {
  const p = await page(t, { paintings: false });
  await enter(p);
  const seen = await p.$eval('.srl-bay.on .srl-pic', (c) => { const d = c.getContext('2d').getImageData(c.width >> 2, c.height >> 1, 40, 40).data; const s = new Set(); for (let i = 0; i < d.length; i += 4) s.add(d[i] + ',' + d[i + 1] + ',' + d[i + 2]); return s.size; });
  assert.ok(seen > 20, 'one flat colour');
  assert.deepEqual(p.errors, []);
});
