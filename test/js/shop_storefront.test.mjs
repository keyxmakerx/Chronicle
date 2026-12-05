// shop_storefront.test.mjs — the storefront drawing (static/js/widgets/
// shop_storefront.js) must offer exactly the choices the server accepts
// (internal/plugins/armory/shop_front_model.go), or a pick would fail to save
// or a saved storefront would draw the wrong thing. It must also never let a
// stored value reach the SVG as markup, and the street must group shops by
// town in a stable order.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import vm from 'node:vm';

const here = dirname(fileURLToPath(import.meta.url));
const root = join(here, '..', '..');

function load() {
  const sandbox = { Chronicle: { register() {}, escapeHtml: (s) => String(s).replace(/[&<>"']/g, (c) => `&#${c.charCodeAt(0)};`) } };
  sandbox.window = sandbox;
  vm.createContext(sandbox);
  for (const f of ['shop_facades.js', 'shop_storefront_architecture.js', 'shop_storefront.js', 'shop_street.js']) {
    vm.runInContext(readFileSync(join(root, 'static', 'js', 'widgets', f), 'utf8'), sandbox);
  }
  return sandbox;
}
const W = load();
const S = W.ChronicleStorefront;

function goSet(name) {
  const src = readFileSync(join(root, 'internal', 'plugins', 'armory', 'shop_front_model.go'), 'utf8');
  const m = src.match(new RegExp(name + '\\s*=\\s*setOf\\(([^)]*)\\)'));
  assert.ok(m, `no ${name} set in shop_front_model.go`);
  return [...m[1].matchAll(/"([^"]*)"/g)].map((x) => x[1]).sort();
}

test('the choices match the server lists', () => {
  const pairs = [['style', 'shopFrontStyles'], ['awning', 'shopFrontAwnings'], ['sign', 'shopFrontSigns'],
    ['icon', 'shopFrontIcons'], ['facade', 'shopFrontFacades'], ['ware', 'shopFrontWares'], ['closed', 'shopFrontClosed']];
  for (const [js, go] of pairs) assert.deepEqual([...S.LISTS[js]].sort(), goSet(go), js);
});

test('every ware can be drawn', () => {
  assert.deepEqual([...S.WARES].sort(), [...S.LISTS.ware].sort());
});

test('a stored value never reaches the drawing as markup', () => {
  const svg = S.draw({
    name: '<img src=x onerror=alert(1)>', words: '"><script>x</script>', style: '<g>', colour: '"/><script>',
    trim: 'red;fill:url(x)', awning: 'stripe', awningColour: '#12345g', sign: 'banner', wares: ['gem', '<x>'],
    closed: 'board', closedNote: '<b>shut</b>', refuseNote: '<i>no</i>',
  });
  assert.doesNotMatch(svg, /<script|<img|<b>|<i>|<x>|url\(x\)|#12345g/i);
  assert.match(svg, /^<svg[\s\S]*<\/svg>$/);
});

test('clean keeps listed values and drops the rest', () => {
  const c = S.clean({ style: 'stone', colour: '#ABCDEF', sign: 'neon', wares: ['gem', 'dragon', 'herb', 'bread', 'sword'], closed: 'board' });
  assert.equal(c.style, 'stone');
  assert.equal(c.colour, '#abcdef');
  assert.equal(c.sign, 'hang');
  assert.deepEqual([...c.wares], ['gem', 'herb', 'bread']);
});

test('shops are grouped by town, with townless shops last', () => {
  const g = W.ChronicleShopStreet.groupByTown([
    { id: '1', name: 'A' }, { id: '2', name: 'B', townId: 't', townName: 'Thornbury' },
    { id: '3', name: 'C', townId: 's', townName: 'Saltmere' }, { id: '4', name: 'D', townId: 't', townName: 'Thornbury' },
  ]);
  assert.deepEqual(Array.from(g, (t) => t.name), ['Thornbury', 'Saltmere', 'Other shops']);
  assert.deepEqual(Array.from(g[0].shops, (s) => s.id), ['2', '4']);
});

test('every drawn building renders with its own ids and no script', () => {
  const ids = new Set();
  for (const slug of S.LISTS.facade.filter(Boolean)) {
    const svg = S.draw({ name: 'x', facade: slug });
    assert.match(svg, /class="facade"/, slug);
    assert.doesNotMatch(svg, /<script|<image|href|<style|on\w+=/i, slug);
    for (const m of svg.matchAll(/ id="([^"]+)"/g)) { assert.ok(!ids.has(m[1]), m[1]); ids.add(m[1]); }
  }
  assert.doesNotMatch(S.draw({ name: 'x', facade: '"><script>' }), /script/);
});

const A = W.ChronicleStorefrontArchitecture;

test('every architecture picker value is accepted by the server', () => {
  const pairs = {
    layout: 'shopFrontLayouts', roof: 'shopFrontRoofs', windows: 'shopFrontWindows',
    entry: 'shopFrontEntries', masonry: 'shopFrontMasonry', feature: 'shopFrontFeature',
  };
  for (const [key, go] of Object.entries(pairs)) assert.deepEqual([...A.LISTS[key]].sort(), goSet(go), key);
  for (const layout of A.LISTS.layout) assert.equal(A.clean(A.defaults(layout)).layout, layout);
});

test('architecture is optional and is preserved beneath a drawn facade', () => {
  const architecture = {layout: 'corner', roof: 'gable', windows: 'plate', entry: 'arch', masonry: 'brick'};
  const front = {name: 'Iron Shop', architecture};
  assert.deepEqual({...S.clean(front).architecture}, architecture);
  assert.match(S.draw(front), /id="sfa-\d+-front"/);
  const drawn = {...front, facade: 'quiet-foundry'};
  assert.match(S.draw(drawn), /class="facade"/);
  assert.deepEqual({...S.clean(drawn).architecture}, architecture);
  for (const missingOrBad of [undefined, null, {}, {...architecture, roof: 'unsupported'}, {...architecture, surplus: 'x'}]) {
    assert.ok(!('architecture' in S.clean({...front, architecture: missingOrBad})));
    assert.doesNotMatch(S.draw({...front, architecture: missingOrBad}), /sfa-/);
  }
});

test('built fronts keep the street state hooks and isolated SVG IDs', () => {
  const all = new Set();
  const owned = {shutters: ['c-shutters'], curtains: ['c-curtL', 'c-curtR'], boards: ['c-boards'], board: ['c-board'], dark: []};
  for (const layout of A.LISTS.layout) {
    for (const closed of S.LISTS.closed) {
      const svg = S.draw({name: '<img src=x>', words: '<b>Shop</b>', refuseNote: '<i>No</i>', closed,
        closedNote: '<b>Late</b>', lamp: true, architecture: A.defaults(layout)});
      for (const bit of ['glass', 'lampglow', 'flame', 'c-bar']) assert.match(svg, new RegExp(`class="${bit}"`));
      for (const bit of owned[closed]) assert.match(svg, new RegExp(`class="closer ${bit}"`));
      assert.doesNotMatch(svg, /<script|<img|<b>|<i>|foreignObject|NaN|undefined/i);
      const own = new Set();
      for (const [, id] of svg.matchAll(/ id="([^"]+)"/g)) {
        assert.ok(!all.has(id), id);
        all.add(id);
        own.add(id);
      }
      for (const [, id] of svg.matchAll(/url\(#([^)]*)\)/g)) assert.ok(own.has(id), id);
    }
  }
});

test('a front saved before the rooftop feature still draws, and a bad feature does not', () => {
  const base = {layout: 'market', roof: 'gable', windows: 'sash', entry: 'arch', masonry: 'brick'};
  assert.deepEqual({...A.clean(base)}, base);
  assert.deepEqual({...A.clean({...base, feature: ''})}, base);
  assert.equal(A.clean({...base, feature: 'chimney'}).feature, 'chimney');
  assert.equal(A.clean({...base, feature: 'dragon'}), null);
});

test('every preset draws and saves only values the server accepts', () => {
  const sets = {style: 'shopFrontStyles', awning: 'shopFrontAwnings', sign: 'shopFrontSigns', icon: 'shopFrontIcons', closed: 'shopFrontClosed'};
  const ids = new Set();
  for (const p of A.PRESETS) {
    assert.ok(!ids.has(p.id), p.id);
    ids.add(p.id);
    const f = A.applyPreset({name: 'Shop', style: 'timber', wares: ['gem'], words: 'Mine', closedNote: 'Later'}, p.id);
    assert.deepEqual({...A.clean(f.architecture)}, {...p.architecture}, p.id);
    for (const [k, go] of Object.entries(sets)) if (k in f) assert.ok(goSet(go).includes(f[k]), `${p.id} ${k}=${f[k]}`);
    for (const k of ['colour', 'trim', 'awningColour', 'shutterColour', 'curtainColour']) if (f[k]) assert.match(f[k], /^#[0-9a-f]{6}$/, `${p.id} ${k}`);
    assert.equal(f.facade, '', p.id);
    assert.equal(f.words, 'Mine', 'a preset keeps the shop\'s own words');
    assert.deepEqual([...f.wares], ['gem'], 'a preset keeps the shop\'s wares');
    assert.match(S.draw(f), /^<svg[\s\S]*<\/svg>$/);
  }
});

test('each drawn building has a preset that rebuilds it from parts', () => {
  const replaced = A.PRESETS.map((p) => p.replaces).filter(Boolean).sort();
  assert.deepEqual(replaced, S.LISTS.facade.filter(Boolean).sort());
});

test('every sign kind and rooftop feature draws, and the classic front falls back', () => {
  for (const sign of S.LISTS.sign) {
    for (const feature of A.LISTS.feature) {
      for (const roof of A.LISTS.roof) {
        const svg = S.draw({name: '<b>x</b>', words: 'A sign of twenty-four ch', sign, icon: 'sword',
          architecture: {layout: 'corner', roof, windows: 'plate', entry: 'square', masonry: 'timber', feature}});
        assert.doesNotMatch(svg, /NaN|undefined|<b>/, `${sign} ${feature} ${roof}`);
      }
    }
    assert.doesNotMatch(S.draw({name: 'x', sign}), /NaN|undefined/, `classic ${sign}`);
  }
  // The newer signs are carried on the classic front as the nearest classic one.
  assert.match(S.draw({name: 'Board name', sign: 'carved'}), /Board name/);
});

test('a long sign is fitted to its board rather than running off it', () => {
  const svg = S.draw({name: 'x', words: 'WWWWWWWWWWWWWWWWWWWWWWWW', sign: 'window',
    architecture: {layout: 'corner', roof: 'gable', windows: 'sash', entry: 'arch', masonry: 'brick'}});
  assert.match(svg, /textLength="\d+(\.\d+)?" lengthAdjust="spacingAndGlyphs"/);
});
