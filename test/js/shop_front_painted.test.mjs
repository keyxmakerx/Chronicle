// shop_front_painted.test.mjs — the painted street and the long shop room
// (static/js/widgets/shop_front_painted.js, shop_street.js,
// shop_room_long.js) must offer exactly the choices the server accepts, or a
// pick would fail to save. Every painting they name must be in the repo, and
// a saved building must come through the page's own cleaning unchanged.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { existsSync, readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import vm from 'node:vm';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const read = (...p) => readFileSync(join(root, ...p), 'utf8');

const W = { Chronicle: { register() {}, escapeHtml: String } };
W.window = W;
vm.createContext(W);
for (const f of ['shop_facades', 'shop_storefront_architecture', 'shop_storefront', 'shop_front_painted', 'shop_street', 'shop_room_counter', 'shop_room_long']) vm.runInContext(read('static/js/widgets', f + '.js'), W);
const P = W.ShopFrontPainted, L = W.ShopRoomLong.options;

function goSet(file, name) {
  const m = read('internal/plugins/armory', file).match(new RegExp('\\b' + name + '\\s*=\\s*setOf\\(([^)]*)\\)'));
  assert.ok(m, `no ${name} in ${file}`);
  return [...m[1].matchAll(/"([^"]*)"/g)].map((x) => x[1]).sort();
}
// Copied into this realm's arrays, which deepEqual tells apart from the page's.
const names = (v) => [...(Array.isArray(v) ? v.map((x) => (Array.isArray(x) ? x[0] : x)) : Object.keys(v))].sort();

test('the building squares match the server lists', () => {
  const go = (n) => goSet('shop_front_building.go', n);
  assert.deepEqual(names(P.LISTS.street), go('shopFrontStreet'));
  assert.deepEqual(names(P.LISTS.upper), go('shopFrontUpper'));
  assert.deepEqual(names(P.LISTS.roof), go('shopFrontRoofed'));
  assert.deepEqual(names(P.LISTS.top), go('shopFrontTops'));
});

test('the long room matches the server lists', () => {
  const go = (n) => goSet('shop_room_bays_validate.go', n);
  assert.deepEqual(names(L.kinds), go('shopRoomBayKinds'));
  assert.deepEqual(names(L.floors), go('shopRoomFloors'));
  assert.deepEqual(names(L.airs), go('shopRoomAirs'));
  assert.deepEqual(names(L.life), go('shopRoomLife'));
  assert.deepEqual(names(L.places), go('shopRoomPlaces'));
  assert.deepEqual(names(L.weathers), go('shopRoomWorldWeather'));
  assert.deepEqual(names(L.hours), go('shopRoomHours'));
});

test('a street has every place but the drawn view', () => {
  const S = W.ShopStreetPlaces;
  assert.deepEqual(names(S.places), names(L.places).filter((p) => p !== 'drawn'));
  assert.deepEqual(names(S.weathers), names(L.weathers));
  assert.deepEqual(names(S.hours), names(L.hours));
});

test('every painted square has its picture and mask', () => {
  for (const n of new Set([...names(P.LISTS.street), ...names(P.LISTS.upper), ...names(P.LISTS.roof), ...names(P.LISTS.top)])) {
    if (!n) continue;
    assert.ok(existsSync(join(root, P.base, n + '.webp')), n);
    assert.ok(existsSync(join(root, P.base, n + '_m.webp')), n + ' mask');
  }
});

test('cleaning keeps a good building and survives a broken one', () => {
  const b = { street: ['g_doorplain', 'g_bread'], upper: [['u_timber', 'u_round']], roof: 'r_slate', top: ['x_chimney', ''], paint: '#3a5a3a', wall: '#c8b898', own: { g1: { paint: '#7a2a2a' } } };
  const got = JSON.parse(JSON.stringify(P.clean(b)));
  for (const k of ['street', 'upper', 'roof', 'top', 'paint', 'wall', 'own']) assert.deepEqual(got[k], b[k], k);
  for (const bad of [null, {}, { street: [] }, { street: 'x' }]) assert.ok(!P.clean(bad));
  assert.equal(P.clean({ street: Array(40).fill('nope'), upper: Array(9).fill([]), top: null }).street.length, P.MAX.bays);
});
