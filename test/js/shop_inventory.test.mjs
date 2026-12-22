// shop_inventory.test.mjs — the shop inventory widget against the wire shapes
// its endpoints actually return: relations carry camelCase `targetEntityId`
// (internal/widgets/relations/model.go), entity pages route by ID, and entity
// search also returns maps/timelines/events that cannot be stocked.
//
// Dependency-free mini-DOM in a vm sandbox, like permissions_inline.test.mjs.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import vm from 'node:vm';

const here = dirname(fileURLToPath(import.meta.url));
const jsPath = join(here, '..', '..', 'static', 'js', 'widgets', 'shop_inventory.js');

function makeNode(tag) {
  const classes = new Set();
  const node = {
    tagName: (tag || 'div').toUpperCase(),
    children: [],
    dataset: {},
    style: {},
    _attrs: {},
    textContent: '',
    get className() { return Array.from(classes).join(' '); },
    set className(v) { classes.clear(); String(v).split(/\s+/).forEach((c) => c && classes.add(c)); },
    classList: { contains: (c) => classes.has(c) },
    setAttribute(k, v) { this._attrs[k] = String(v); },
    appendChild(c) { this.children.push(c); return c; },
    removeChild(c) { const i = this.children.indexOf(c); if (i >= 0) this.children.splice(i, 1); return c; },
    set innerHTML(_v) { this.children = []; },
    get innerHTML() { return ''; },
    querySelector(sel) { return findByClass(this, sel.replace(/^\./, '')); },
    focus() {},
  };
  return node;
}

function findByClass(root, cls) {
  for (const c of root.children || []) {
    if (c.classList && c.classList.contains(cls)) return c;
    const deep = findByClass(c, cls);
    if (deep) return deep;
  }
  return null;
}

function findAllByClass(root, cls, out = []) {
  for (const c of root.children || []) {
    if (c.classList && c.classList.contains(cls)) out.push(c);
    findAllByClass(c, cls, out);
  }
  return out;
}

function json(body) {
  return Promise.resolve({ ok: true, status: 200, json: () => Promise.resolve(body) });
}

// boot mounts the widget with apiFetch routed by URL to `routes`.
function boot(routes, editable = true, director = false) {
  const notices = [];
  const writes = [];
  const sandbox = {
    console: { error() {}, log() {}, warn() {} },
    document: { createElement: makeNode, createTextNode: (t) => ({ nodeType: 3, textContent: String(t), children: [] }) },
    setTimeout: (fn) => { fn(); return 0; },
    clearTimeout() {},
    Chronicle: {
      _impls: {},
      register(name, impl) { this._impls[name] = impl; },
      escapeHtml: (s) => String(s == null ? '' : s),
      kindIcon: () => '',
      notify: (msg, type) => notices.push({ msg, type }),
      apiFetch: (url, opts) => {
        if (opts && opts.method === 'PATCH') {
          writes.push({ url, method: opts.method, body: JSON.parse(JSON.stringify(opts.body)) });
          return json({});
        }
        if (opts && opts.method === 'PUT') writes.push({ url, method: opts.method });
        for (const [prefix, body] of routes) {
          if (url.startsWith(prefix)) return json(body);
        }
        return Promise.resolve({ ok: false, status: 404, json: () => Promise.resolve({}) });
      },
    },
  };
  vm.createContext(sandbox);
  vm.runInContext(readFileSync(jsPath, 'utf8'), sandbox);
  const el = makeNode('div');
  el.dataset = {
    relationsEndpoint: '/campaigns/c1/entities/shop1/relations',
    entitySearchEndpoint: '/campaigns/c1/entities/search',
    quickCreateEndpoint: '/campaigns/c1/entities/quick-create',
    campaignUrl: '/campaigns/c1',
    editable: editable ? 'true' : 'false',
    director: director ? 'true' : 'false',
  };
  sandbox.Chronicle._impls.shop_inventory.init(el);
  return { el, notices, writes };
}

const flush = () => new Promise((r) => setImmediate(r));

const sellsRelation = {
  id: 7,
  sourceEntityId: 'shop1',
  targetEntityId: 'item-abc',
  targetEntityName: 'Longsword',
  targetEntitySlug: 'longsword',
  targetEntityType: 'Item',
  relationType: 'sells',
  metadata: { price: 15, quantity: 2, in_stock: true },
};

test('a stocked entity item renders as a linked entity, not a custom item', async () => {
  const { el } = boot([['/campaigns/c1/entities/shop1/relations', [sellsRelation]]], false);
  await flush(); await flush();
  const link = findByClass(el, 'shop-inv-item-name');
  assert.ok(link, 'entity item must render as a link');
  assert.equal(link.textContent, 'Longsword');
  assert.equal(link.href, '/campaigns/c1/entities/item-abc', 'entity pages route by ID, not slug');
  assert.equal(findByClass(el, 'shop-inv-item-name-plain'), null, 'must not fall back to "Unnamed item"');
});

test('only "sells" relations are listed', async () => {
  const other = { ...sellsRelation, id: 8, targetEntityId: 'npc1', relationType: 'owned by' };
  const { el } = boot([['/campaigns/c1/entities/shop1/relations', [sellsRelation, other]]], false);
  await flush(); await flush();
  assert.equal(findAllByClass(el, 'shop-inv-item').length, 1);
});

// An edit sends only its own key, so it cannot put back stock sold since the
// page loaded.
test('changing the price sends only the price', async () => {
  const rel = { ...sellsRelation, metadata: { price: 15, quantity: 2, in_stock: true } };
  const { el, writes } = boot([['/campaigns/c1/entities/shop1/relations', [rel]]]);
  await flush(); await flush();
  const price = findByClass(el, 'shop-inv-price-input');
  price.value = '20';
  price.onchange();
  assert.deepEqual(writes, [{ url: '/campaigns/c1/entities/shop1/relations/7/metadata', method: 'PATCH', body: { metadata: { price: 20 } } }]);
});

test('search offers only entity pages that are not already stocked', async () => {
  const { el } = boot([
    ['/campaigns/c1/entities/shop1/relations', [sellsRelation]],
    ['/campaigns/c1/entities/search', { results: [
      { id: 'item-abc', name: 'Longsword', url: '/campaigns/c1/entities/item-abc' },
      { id: 'item-def', name: 'Shield', url: '/campaigns/c1/entities/item-def' },
      { id: 'map1', name: 'Shield Map', url: '/campaigns/c1/maps/map1' },
    ], total: 3 }],
  ]);
  await flush(); await flush();
  findAllByClass(el, 'shop-inv-link').find((b) => b.textContent === 'Add a good').onclick();
  const input = findByClass(el, 'shop-inv-search');
  input.value = 'Shi';
  input.oninput();
  await flush(); await flush();
  const rows = findAllByClass(el, 'shop-inv-search-item');
  assert.deepEqual(rows.map((r) => r.dataset.entityId), ['item-def']);
});

// Today's shelf: a good marked for it is listed to a reader only on a day it
// is out, and the reader's list waits for the shelf so it never flashes up.
const flagged = (id, name) => ({ ...sellsRelation, id, targetEntityId: 'item-' + id, targetEntityName: name, metadata: { price: 1, today: true } });
// The mini-DOM has no firstChild, so each render is appended; read the last.
const last = (el) => el.children[el.children.length - 1];
const TODAY = ['/campaigns/c1/armory/shops/shop1/today', { spots: 1, hoursToDawn: 5, pool: [21, 22], today: [21] }];

test('a reader sees only the goods out on today’s shelf, marked as such', async () => {
  const { el } = boot([['/campaigns/c1/entities/shop1/relations', [sellsRelation, flagged(21, 'Ember salt'), flagged(22, 'Stormglass')]], TODAY], false);
  await flush(); await flush(); await flush();
  const names = findAllByClass(last(el), 'shop-inv-item-name').map((n) => n.textContent);
  assert.deepEqual(names, ['Longsword', 'Ember salt']);
  const notes = findAllByClass(last(el), 'shop-inv-today-note').map((n) => n.textContent);
  assert.deepEqual(notes, ['Only today']);
});

test('with the armory off a reader still sees every good', async () => {
  const { el } = boot([['/campaigns/c1/entities/shop1/relations', [sellsRelation, flagged(22, 'Stormglass')]]], false);
  await flush(); await flush(); await flush();
  assert.equal(findAllByClass(last(el), 'shop-inv-item').length, 2);
});

test('an editor sees every good, which are out today, and the shelf switch', async () => {
  const { el } = boot([['/campaigns/c1/entities/shop1/relations', [sellsRelation, flagged(21, 'Ember salt'), flagged(22, 'Stormglass')]], TODAY], true);
  await flush(); await flush(); await flush();
  assert.equal(findAllByClass(last(el), 'shop-inv-item').length, 3);
  const notes = findAllByClass(last(el), 'shop-inv-today-note').map((n) => n.textContent);
  assert.deepEqual(notes, ['On today’s shelf, out today', 'On today’s shelf, not out today']);
  assert.equal(findAllByClass(last(el), 'shop-inv-today-on').length, 2);
  assert.equal(findAllByClass(last(el), 'shop-inv-today-off').length, 1);
  assert.ok(findByClass(last(el), 'shop-inv-shelf'), 'the places line shows once a good is marked');
});

// Shop goods and Fill the shelves belong to the Director: a Scribe who can
// edit the stock list sees neither the button nor the "Shop good" tag.
const goodRel = { ...sellsRelation, id: 30, targetEntityId: 'g1', targetEntityName: 'Rope', targetEntityShopGood: true, metadata: { price: 1 } };
const unpriced = { ...sellsRelation, id: 31, targetEntityId: 'g2', targetEntityName: 'Odd axe', targetEntityShopGood: true, metadata: {} };

test('the Director gets Fill the shelves and the Shop good tag', async () => {
  const { el } = boot([['/campaigns/c1/entities/shop1/relations', [goodRel, sellsRelation]]], true, true);
  await flush(); await flush(); await flush();
  const view = last(el);
  assert.ok(findAllByClass(view, 'shop-inv-fill-btn').some((b) => b.textContent === 'Fill the shelves'));
  assert.deepEqual(findAllByClass(view, 'shop-inv-good').map((n) => n.textContent), ['Shop good']);
});

test('a Scribe editing the list sees no Fill button and no Shop good tag', async () => {
  const { el } = boot([['/campaigns/c1/entities/shop1/relations', [goodRel, unpriced]]], true, false);
  await flush(); await flush(); await flush();
  const view = last(el);
  assert.equal(findAllByClass(view, 'shop-inv-fill-btn').length, 0);
  assert.equal(findAllByClass(view, 'shop-inv-good').length, 0);
  assert.equal(findAllByClass(view, 'shop-inv-noprice').length, 1, 'a good with no price is still flagged for the editor');
});

test('a reader sees no shop good tag and no Fill button', async () => {
  const { el } = boot([['/campaigns/c1/entities/shop1/relations', [goodRel]]], false, false);
  await flush(); await flush(); await flush();
  assert.equal(findAllByClass(last(el), 'shop-inv-good').length, 0);
  assert.equal(findAllByClass(last(el), 'shop-inv-fill-btn').length, 0);
});
