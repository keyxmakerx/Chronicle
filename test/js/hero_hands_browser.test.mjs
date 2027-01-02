// hero_hands_browser.test.mjs — the creator's hands-on look: the hero in the
// middle, the pieces in a list, put on by dragging, with a plus or from the
// keyboard. What goes on brings the book's suggestions, every change can be
// taken back, a class without kits shows none, and what is sent to the server
// is the same as from the older looks.
//
// The plan is a synthetic one, not any real package's. Runs the real scripts in
// a real Chromium (see _browser_env.mjs); skips locally, and fails under CI,
// when it is missing.

import { test, before, after } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import { pw, chromePath, skip } from './_browser_env.mjs';

const base = join(dirname(fileURLToPath(import.meta.url)), '..', '..', 'internal/plugins/entities/static');
const C = '/campaigns/c1';
const ch = (name, properties = {}, extra = {}) => ({ key: name.toLowerCase(), slug: name.toLowerCase(), name, summary: name + ' summary.', source: 'package', properties, ...extra });
const G = { property: 'grants', field: 'skills_json', fields: { ability: 'abilities_json' } };
const opt = (name, group) => ({ name, value: name.toLowerCase(), group, description: name + ' rules.' });
const SCORES = ['might', 'agility', 'reason'].map((key) => ({ key, label: key[0].toUpperCase() + key.slice(1) }));
const PLAN = () => ({
  systemId: 'test', systemName: 'Test System',
  steps: [
    { fieldKey: 'ancestry', label: 'Ancestry', needed: true, grants: G, choices: [
      ch('Dwarf', { speed: 5, traits: [], grants: [{ label: 'Dwarf', gives: [opt('Climb', 'Exploration')] }] }), ch('Elf', { speed: 7 })] },
    { fieldKey: 'class', label: 'Class', needed: true, grants: G, choices: [
      ch('Fury', { starting_stamina: 21, kits: 1, primary: ['Might'], arrays: ['2, −1', '1, 0'], grants: [
        { label: 'Fury', count: 1, options: [opt('Climb', 'Exploration'), opt('Jump', 'Exploration'), opt('Swim', 'Exploration')] },
        { label: 'Fury', kind: 'ability', short: 'signature', count: 1, options: [{ name: 'Slam', value: 'Slam' }, { name: 'Roar', value: 'Roar' }] }] }),
      ch('Captain', { starting_stamina: 20, kits: 2, primary: ['Might'], arrays: ['2, −1'] }),
      ch('Mage', { starting_stamina: 18, kits: 0, kit_note: 'Mages use a wand instead.', primary: ['Reason'], arrays: ['2, −1'] }),
      ch('Home', { starting_stamina: 20 }, { source: 'campaign', key: 'home1' })] },
    { fieldKey: 'path', label: 'Path', needed: true, parent: 'class', choices: [ch('Bear', {}, { parent: 'Fury' }), ch('Boar', {}, { parent: 'Fury' })] },
    { fieldKey: 'kit', label: 'Kit', multi: true, countFrom: [{ step: 'class', property: 'kits', note: 'kit_note' }], choices: [ch('Panther', { stamina_bonus: 6, speed_bonus: 1 }), ch('Cloak', { stamina_bonus: 3 })] },
  ],
  numbers: { characteristics: { label: 'Characteristics', step: 'class', fields: SCORES, fixedProperty: 'primary', fixedValue: 2, arraysProperty: 'arrays' }, sums: [] },
  build: { sheet: 'test-sheet', suggest: { class: { Fury: { path: ['Bear'], kit: ['Panther'], ability: ['Slam'], skill: ['Jump'] }, Mage: {} } },
    picture: { field: 'class', none: { url: '/none.webp' }, of: {} } },
});

const SCRIPTS = ['hero_rules_lines', 'hero_looks', 'hero_stage', 'hero_borders', 'hero_portrait', 'hero_burst', 'hero_hands_drag', 'hero_hands', 'hero_creator'];
const html = (attrs, motion) => `<!doctype html><html data-gm-term="Director" data-motion="${motion}"><head><meta name="viewport" content="width=device-width,initial-scale=1"><meta charset="utf-8"><style>body{margin:0}button{min-width:20px}</style>
${['hero_creator', 'hero_stage', 'hero_borders', 'hero_hands'].map((n) => `<link rel="stylesheet" href="/css/${n}.css">`).join('')}</head><body>
<div class="hc" data-widget="hero-creator" data-hero-creator="true" data-look="stage" data-campaign-id="c1" data-plan-url="${C}/plan" data-create-url="${C}/new" data-preview-url="${C}/preview"
  data-csrf="tok" data-type-name="Character" data-for-self="true" ${attrs}><p class="hc-loading__text">Opening</p></div>
<script>window.Chronicle = { widgets: {}, register(n, d) { this.widgets[n] = d; document.querySelectorAll('[data-widget="' + n + '"]').forEach((el) => d.init(el)); },
  mountWidget(el) { const d = this.widgets[el.dataset.widget]; if (d) d.init(el); }, destroyWidget() {}, isMounted() { return false; }, gmTerm: () => 'Director', go: (u) => { window.went = u; },
  escapeHtml: (v) => String(v == null ? '' : v).replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c])),
  apiFetch: (u, o = {}) => fetch(u, { method: o.method || 'GET', body: o.body ? JSON.stringify(o.body) : undefined }) };
Chronicle.register('test-sheet', { init(el) { el.textContent = 'Sheet ' + el.dataset.fieldsData; } });</script>
${SCRIPTS.map((n) => `<script src="/js/${n}.js"></script>`).join('')}</body></html>`;

let browser;
before(async () => { if (!skip) browser = await pw.chromium.launch({ executablePath: chromePath, args: ['--no-sandbox'] }); });
after(async () => { if (browser) await browser.close(); });

async function open(t, { width = 1200, height = 860, attrs = '', motion = 'off', plan = PLAN, touch = false, build = null, draft = null } = {}) {
  const cx = await browser.newContext({ viewport: { width, height }, hasTouch: touch, isMobile: touch });
  t.after(() => cx.close());
  const pg = await cx.newPage(), seen = { sent: [], errors: [] };
  pg.setDefaultTimeout(5000);
  pg.on('pageerror', (e) => seen.errors.push(e.stack));
  await pg.route('http://t.test/**', (route) => {
    const req = route.request(), p = new URL(req.url()).pathname;
    const ok = (b) => route.fulfill({ contentType: 'application/json', body: JSON.stringify(b) });
    if (/^\/(js|css|img)\//.test(p)) { try { return route.fulfill({ contentType: p.endsWith('.css') ? 'text/css' : p.endsWith('.js') ? 'text/javascript' : 'image/webp', body: readFileSync(join(base, p)) }); } catch { return route.fulfill({ status: 404 }); } }
    if (p === C + '/plan') return ok(plan());
    if (req.method() !== 'GET') {
      const body = JSON.parse(req.postData() || '{}');
      if (p === C + '/preview') return ok({ fields: { stamina_max: 1, class: (body.picks.class || {}).name } });
      seen.sent.push({ p, body });
      return ok(build && p === C + '/build' ? build(body) : { id: 'e9', url: C + '/entities/e9' });
    }
    if (p.endsWith('.webp')) return route.fulfill({ status: 404 });
    return route.fulfill({ contentType: 'text/html', body: html(attrs, motion) });
  });
  if (draft) await pg.addInitScript((d) => { localStorage.setItem('chronicle:hero-draft:c1', JSON.stringify(d)); }, draft);
  await pg.goto('http://t.test/');
  await pg.waitForSelector('.hh-cols');
  return { pg, seen };
}
const row = (pg, name) => pg.locator('.hh-row', { has: pg.locator('.hh-t > b', { hasText: name }) }).first();
const plus = (pg, name) => row(pg, name).locator('.hh-ic').click();
const sock = (pg, id) => pg.locator('[data-hh-sock="' + id + '"]').first().innerText().then((s) => s.replace(/\s*\n\s*/g, ' | ').replace(/^\w \| /, ''));
const list = (pg, id) => pg.evaluate((i) => document.querySelector('[data-widget="hero-creator"]')._heroCreator.go(i), id);
const note = (pg) => pg.locator('.hh-foot').innerText();
const stat = (pg, k) => pg.locator('[data-stat="' + k + '"]').innerText();
async function drag(pg, from, to, { drop = true } = {}) {
  const a = await from.boundingBox(), b = await to.boundingBox();
  await pg.mouse.move(a.x + 30, a.y + a.height / 2);
  await pg.mouse.down();
  for (let i = 1; i <= 6; i++) await pg.mouse.move(a.x + 30 + (b.x + b.width / 2 - a.x - 30) * i / 6, a.y + a.height / 2 + (b.y + b.height / 2 - a.y - a.height / 2) * i / 6);
  if (drop) await pg.mouse.up();
}

test('a class dragged onto the hero brings the book’s suggestions, and one undo takes it all back', { skip }, async (t) => {
  const { pg, seen } = await open(t);
  await plus(pg, 'Dwarf');
  await list(pg, 's:class');
  await drag(pg, row(pg, 'Fury'), pg.locator('.hh-por'), { drop: false });
  assert.match(await stat(pg, 'stamina'), /27/, 'the figure it would become shows while it is held');
  assert.equal(await sock(pg, 's:class'), 'CLASS | Empty', 'and nothing is on yet');
  await pg.mouse.up();
  assert.equal(await sock(pg, 's:class'), 'CLASS | Fury');
  assert.equal(await sock(pg, 's:kit'), 'KIT | Panther');
  assert.equal(await sock(pg, 's:path'), 'Bear');
  assert.match(await note(pg), /Fury came with Bear, the Panther kit, 1 skill and 1 ability\./);
  assert.deepEqual([await stat(pg, 'stamina'), await stat(pg, 'speed')], ['27', '6']);
  await pg.keyboard.press('Control+z');
  assert.deepEqual([await sock(pg, 's:class'), await sock(pg, 's:kit'), await sock(pg, 's:ancestry')], ['CLASS | Empty', 'KIT | Empty', 'ANCESTRY | Dwarf']);
  assert.equal(await stat(pg, 'speed'), '5');
  await pg.keyboard.press('Control+y');
  assert.equal(await sock(pg, 's:kit'), 'KIT | Panther');
  await pg.waitForSelector('[data-hero-preview][data-foundry-linked="false"]', { state: 'attached' });
  await pg.fill('[data-name]', 'Tess');
  await pg.click('.hh-make');
  await pg.waitForFunction(() => window.went || location.pathname !== '/');
  const { body } = seen.sent[0];
  assert.deepEqual(Object.fromEntries(Object.entries(body.picks).map(([k, v]) => [k, v.name])), { ancestry: 'Dwarf', class: 'Fury', path: 'Bear', kit: 'Panther' });
  assert.deepEqual(Object.values(body.grantPicks).flat().sort(), ['Jump', 'Slam']);
  assert.deepEqual(body.characteristics, { might: 2, agility: 2, reason: -1 });
  assert.deepEqual(seen.errors, []);
});

test('two kits count in the figures, each number once at the higher', { skip }, async (t) => {
  const { pg, seen } = await open(t);
  await plus(pg, 'Dwarf');
  await list(pg, 's:class');
  await plus(pg, 'Captain');
  await list(pg, 's:kit');
  await plus(pg, 'Cloak');
  assert.equal(await stat(pg, 'stamina'), '23');
  await plus(pg, 'Panther');
  assert.deepEqual([await stat(pg, 'stamina'), await stat(pg, 'speed')], ['26', '6']);
  assert.deepEqual(seen.errors, []);
});

test('a class that uses no kit has no kit list and says why; what the old class brought goes back', { skip }, async (t) => {
  const { pg } = await open(t);
  await list(pg, 's:class');
  await plus(pg, 'Fury');
  await list(pg, 's:class');
  await plus(pg, 'Mage');
  assert.match(await pg.locator('.hh-doll').innerText(), /None for a Mage\s*Mages use a wand instead\./);
  assert.match(await note(pg), /Mage instead of Fury\. Bear, Panther and 2 more went back to the list\.|went back to the list/);
  await list(pg, 's:class');
  assert.doesNotMatch(await pg.locator('.hh-lists').innerText(), /Kit/);
  // The campaign's own class comes without suggestions.
  await plus(pg, 'Home');
  assert.match(await note(pg), /Home instead of Mage\./);
});

// A campaign's Director rewrites an entry that has suggestions and one that is
// suggested, keeps Boar off the list and wants to be asked about the Elf.
const HOMEBREW = () => {
  const p = PLAN(), [anc, cls, path, kit] = p.steps, fury = cls.choices[0];
  Object.assign(fury, { name: 'Emberborn', source: 'campaign', key: '7', standsFor: 'Fury' });
  path.choices[0].parent = 'Emberborn'; path.choices.pop();
  path.rules = { limited: true, notHereCount: 1, notHere: [{ name: 'Boar', reason: 'No boars in Therin.' }] };
  Object.assign(kit.choices[0], { name: 'Ash Cat', source: 'campaign', key: '8', standsFor: 'Panther' });
  Object.assign(anc.choices[1], { state: 'ask_first' });
  anc.choices.push(ch('Moth Folk', { speed: 6 }, { source: 'campaign', key: '9', mine: true, status: 'draft', entryId: 9 }));
  return p;
};
test('homebrew: a rewritten entry still brings its suggestions, and the Director’s rules show', { skip }, async (t) => {
  const { pg, seen } = await open(t, { plan: HOMEBREW });
  await list(pg, 's:class');
  await plus(pg, 'Emberborn');
  assert.equal(await sock(pg, 's:kit'), 'KIT | Ash Cat', 'a renamed kit is found by what it stands for');
  assert.match(await note(pg), /Emberborn came with Bear, the Ash Cat kit, 1 skill and 1 ability\./);
  await list(pg, 's:path');
  assert.equal(await row(pg, 'Boar').count(), 0);
  await pg.click('.hh-body [data-act="nothere"]');
  assert.match(await pg.locator('.hh-body').innerText(), /Boar[\s\S]*No boars in Therin/);
  await list(pg, 's:ancestry');
  assert.match(await row(pg, 'Moth Folk').innerText(), /Draft/);
  assert.match(await row(pg, 'Elf').innerText(), /Ask first/i);
  await plus(pg, 'Elf');
  assert.match(await pg.locator('[data-hh-wait]').innerText(), /Elf needs your Director’s okay/);
  // A class of the campaign's own brings nothing with it.
  await list(pg, 's:class');
  await plus(pg, 'Home');
  assert.match(await note(pg), /Home instead of Emberborn\./);
  assert.deepEqual(seen.errors, []);
});

test('traits take the book’s set or go back in one press', { skip }, async (t) => {
  const plan = () => { const p = PLAN(); Object.assign(p.steps[0].choices[0].properties, { stability: 1, trait_points: 3, quick_build: ['Tough', 'Grounded'], purchased_traits: [{ name: 'Tough', cost: 2, description: 'x' }, { name: 'Grounded', cost: 1, description: 'You have a +1 bonus to {@combat stability}.' }, { name: 'Loud', cost: 1, description: 'x' }] }); return p; };
  const { pg, seen } = await open(t, { plan });
  await plus(pg, 'Dwarf');
  await list(pg, 'buy:ancestry');
  const on = () => pg.locator('.hh-row.is-on .hh-t > b').allInnerTexts();
  assert.deepEqual(await on(), ['Tough', 'Grounded']);
  assert.equal(await stat(pg, 'stab'), '2', 'a trait’s bonus counts');
  await pg.click('.hh-body [data-act="unbuy"]');
  assert.deepEqual(await on(), []);
  assert.equal(await stat(pg, 'stab'), '1');
  await plus(pg, 'Loud');
  await pg.click('.hh-body [data-act="quick"]');
  assert.deepEqual(await on(), ['Tough', 'Grounded']);
  await pg.keyboard.press('Control+z');
  assert.deepEqual(await on(), ['Loud']);
  assert.deepEqual(seen.errors, []);
});

test('pieces trade places, go back to the list, and Escape puts a carried one back', { skip }, async (t) => {
  const { pg, seen } = await open(t);
  await list(pg, 's:class');
  await plus(pg, 'Fury');
  await drag(pg, pg.locator('[data-char="agility"]'), pg.locator('[data-char="reason"]'));
  assert.match(await pg.locator('.hh-chars').innerText(), /−1\s*Agility\s*\+2\s*Reason/);
  await list(pg, 's:kit');
  await drag(pg, row(pg, 'Cloak'), pg.locator('[data-hh-sock="s:kit"]'));
  assert.equal(await sock(pg, 's:kit'), 'KIT | Cloak');
  await drag(pg, pg.locator('[data-hh-sock="s:kit"]'), pg.locator('.hh-tray'), { drop: false });
  await pg.keyboard.press('Escape');
  await pg.mouse.up();
  assert.equal(await sock(pg, 's:kit'), 'KIT | Cloak');
  await drag(pg, pg.locator('[data-hh-sock="s:kit"]'), pg.locator('.hh-tray'));
  assert.equal(await sock(pg, 's:kit'), 'KIT | Empty');
  // A skill another pick already gives can't go on twice.
  await plus(pg, 'Panther');
  await list(pg, 's:ancestry');
  await plus(pg, 'Dwarf');
  await list(pg, 'k:skill');
  assert.match(await row(pg, 'Climb').innerText(), /from Dwarf/);
  assert.deepEqual(seen.errors, []);
});

test('the keyboard does all of it, and its single keys stay out of the boxes', { skip }, async (t) => {
  const { pg, seen } = await open(t);
  await pg.locator('.hh-row .hh-rb').first().focus();
  await pg.keyboard.press('ArrowDown');
  assert.match(await pg.evaluate(() => document.activeElement.innerText), /Elf/);
  await pg.keyboard.press('Enter');
  assert.match(await pg.locator('.hh-open').innerText(), /Elf summary/);
  await pg.keyboard.press('+');
  assert.equal(await sock(pg, 's:ancestry'), 'ANCESTRY | Elf');
  await pg.fill('[data-name]', '');
  await pg.locator('[data-name]').pressSequentially('A+/b');
  assert.equal(await pg.inputValue('[data-name]'), 'A+/b');
  await pg.keyboard.press('Control+z');
  assert.equal(await sock(pg, 's:ancestry'), 'ANCESTRY | Elf', 'undo in a box is the box’s own');
  assert.deepEqual(seen.errors, []);
});

test('on a phone the list is a sheet: it steps aside for a finger’s drag and for a big change', { skip }, async (t) => {
  const { pg, seen } = await open(t, { width: 360, height: 740, touch: true });
  const at = () => pg.locator('.hh-tray').getAttribute('data-h');
  assert.equal(await at(), 'half');
  assert.ok(await pg.evaluate(() => document.documentElement.scrollWidth <= innerWidth));
  const cd = await pg.context().newCDPSession(pg), b = await row(pg, 'Dwarf').locator('.hh-pic').boundingBox();
  const touch = (type, x, y) => cd.send('Input.dispatchTouchEvent', { type, touchPoints: type === 'touchEnd' ? [] : [{ x, y }] });
  await touch('touchStart', b.x + 20, b.y + 20);
  for (let i = 1; i <= 6; i++) await touch('touchMove', b.x + 20 + i * 8, b.y + 20 - i * 30);
  assert.equal(await at(), 'rest');
  await touch('touchEnd');
  assert.equal(await sock(pg, 's:ancestry'), 'ANCESTRY | Dwarf');
  await list(pg, 's:class');
  if (await at() === 'rest') await pg.tap('.hh-grip');
  await row(pg, 'Fury').locator('.hh-ic').tap();
  assert.equal(await at(), 'rest');
  assert.match(await pg.locator('.hh-grip').innerText(), /Fury came with/);
  const small = await pg.evaluate(() => [...document.querySelectorAll('.hh button')].filter((n) => { const r = n.getBoundingClientRect(); return r.width && getComputedStyle(n).visibility !== 'hidden' && !n.closest('.hh-grip, [data-hh-sheet]') && r.height < 43.5; }).map((n) => n.className));
  assert.deepEqual(small, []);
  assert.deepEqual(seen.errors, []);
});

test('a finished hero opens with its picks, and a change made elsewhere is not written over unasked', { skip }, async (t) => {
  const pre = { name: 'Ada', picks: { ancestry: { name: 'Elf' }, class: { name: 'Fury' }, path: { name: 'Boar' }, kit: { name: 'Cloak' } }, held: { skill: ['Swim'], ability: ['Roar'] }, scores: { might: 2, agility: -1, reason: 2 }, seen: 'abc' };
  const { pg, seen } = await open(t, { attrs: `data-preload='${JSON.stringify(pre)}' data-build-url="${C}/build" data-fields-url="${C}/fields" data-hero-url="${C}/entities/e1"`,
    build: (b) => (b.anyway ? { patch: { kit: 'Panther' } } : { changed: true }) });
  assert.deepEqual([await sock(pg, 's:class'), await sock(pg, 's:path'), await sock(pg, 's:kit')], ['CLASS | Fury', 'Boar', 'KIT | Cloak'], 'nothing suggested over its own picks');
  assert.match(await pg.locator('.hh-abs').innerText(), /Roar/);
  assert.match(await pg.locator('.hh-chars').innerText(), /−1\s*Agility\s*\+2\s*Reason/);
  await list(pg, 's:path');
  await plus(pg, 'Boar');
  await list(pg, 's:kit');
  await plus(pg, 'Panther');
  await pg.click('.hh-make');
  await pg.waitForSelector('[data-act="saveanyway"]');
  assert.deepEqual(seen.sent.map((s) => s.p), [C + '/build'], 'nothing saved');
  assert.equal(seen.sent[0].body.seen, 'abc');
  assert.deepEqual(seen.sent[0].body.dropped, { step: ['path'] }, 'what was taken off is named');
  await pg.click('[data-act="saveanyway"]');
  await pg.waitForFunction(() => window.went);
  assert.deepEqual(seen.sent.at(-1), { p: C + '/fields', body: { fields_patch: { kit: 'Panther' } } });
  assert.deepEqual(seen.errors, []);
});

test('a finished hero says which parts stay as they are', { skip }, async (t) => {
  const plan = () => { const p = PLAN(); p.steps[0].choices[0].properties = { signature_points: 2, traits: [{ name: 'Tough', cost: 1 }, { name: 'Quick', cost: 1 }] }; return p; };
  const pre = { name: 'Ada', picks: { ancestry: { name: 'Dwarf', options: ['Tough'] }, class: { name: 'Fury' }, kit: { name: 'Cloak' } }, held: { ability: ['Roar'] }, kept: { kit: ['Homemade'] }, fixed: ['ability'] };
  const { pg, seen } = await open(t, { plan, attrs: `data-preload='${JSON.stringify(pre)}' data-build-url="${C}/build" data-fields-url="${C}/fields" data-hero-url="${C}/entities/e1"`,
    build: () => ({ patch: {}, left: ['abilities_json'], labels: { abilities_json: 'abilities' } }) });
  const body = () => pg.locator('[data-hh-body]').innerText();
  await list(pg, 's:kit');
  assert.match(await body(), /Your hero also has Homemade, which isn’t on this list\. It stays when you save\./);
  const abil = await pg.evaluate(() => { const c = document.querySelector('[data-widget="hero-creator"]')._heroCreator; return 'a:' + c.plan.steps.filter((s) => s.levelAsk && s.levelAsk.kind === 'ability')[0].levelAsk.id; });
  await list(pg, abil);
  assert.match(await body(), /A hero already made keeps its \S+( \S+)?\. Ask your Director to change them on its page\./);
  assert.doesNotMatch(await body(), /Choose 1/);
  assert.equal(await pg.locator('[data-hh-body] .hh-ic, [data-hh-body] .hh-do').count(), 0, 'nothing to add or take off');
  await pg.locator('.hh-rb').first().click();
  await pg.locator('.hh-row').first().press('+').catch(() => {});
  assert.equal(await pg.locator('[data-hh-body] .hh-do').count(), 0);
  assert.match(await pg.locator('.hh-abs').innerText(), /Roar/);
  await list(pg, 's:class');
  await plus(pg, 'Mage');
  assert.match(await pg.locator('.hh-abs').innerText(), /^\S+\s+Roar\s*$/, 'another class leaves it on the hero');
  assert.doesNotMatch(await note(pg), /Roar/, 'so nothing says it went');
  await list(pg, 's:class');
  await pg.locator('.hh-row.is-on .hh-ic').click();
  assert.doesNotMatch(await note(pg), /Roar/);
  await plus(pg, 'Fury');
  assert.match(await pg.locator('.hh-abs').innerText(), /^\S+\s+Roar\s*$/, 'its own again: no empty place, and nothing suggested');
  assert.doesNotMatch(await pg.locator('.hh-foot').innerText(), /abilit/);
  assert.equal(await pg.locator('[data-hh-tab="abil"] small').count(), 0);
  await list(pg, 'buy:ancestry');
  assert.doesNotMatch(await body(), /already made|also has/);
  await plus(pg, 'Tough');
  await pg.click('.hh-make');
  await pg.waitForSelector('.hc-error.is-saved:not([hidden])');
  await pg.waitForSelector('[data-error]:not([hidden])');
  assert.deepEqual(seen.sent[0].body.picks.ancestry, { name: 'Dwarf', options: [] }, 'the last trait taken off is sent as none');
  assert.match(await pg.locator('[data-error]').innerText(), /^Saved, but some things stay as they were: abilities\. Ask your Director/);
  assert.deepEqual(seen.errors, []);
});

test('a hero missing its maximums has the server fill them after the save', { skip }, async (t) => {
  const pre = { name: 'Ada', picks: { class: { name: 'Fury' } } };
  const { pg, seen } = await open(t, { attrs: `data-preload='${JSON.stringify(pre)}' data-build-url="${C}/build" data-fill-url="${C}/hero-fill" data-fields-url="${C}/fields" data-hero-url="${C}/entities/e1"`,
    build: () => ({ patch: { kit: 'Panther' }, left: [], fill: true }) });
  await pg.click('.hh-make');
  await pg.waitForFunction(() => window.went);
  assert.deepEqual(seen.sent.slice(1), [{ p: C + '/fields', body: { fields_patch: { kit: 'Panther' } } }, { p: C + '/hero-fill', body: {} }], 'no numbers are sent');
});

for (const [what, flags, why, ask] of [
  ['past level 1', { pastStart: true }, 'only a level 1 hero’s starting numbers can be worked out here', 'change it'],
  ['at level 1', {}, 'your hero’s picks don’t give a number for it', 'change it'],
  ['with no level', { levelUnclear: true }, 'your hero has no level but looks to be past level 1', 'set the level'],
]) test('a save that leaves a maximum empty says why, ' + what, { skip }, async (t) => {
  const { pg, seen } = await open(t, { attrs: `data-preload='${JSON.stringify({ name: 'Ada', picks: { class: { name: 'Fury' } } })}' data-build-url="${C}/build" data-fill-url="${C}/hero-fill" data-fields-url="${C}/fields" data-hero-url="${C}/entities/e1"`,
    build: () => ({ patch: {}, left: [], fill: false, empty: ['Max Stamina'], ...flags }) });
  await pg.click('.hh-make');
  await pg.waitForSelector('.hc-error.is-saved:not([hidden])');
  assert.ok((await pg.locator('[data-error]').innerText()).startsWith('Saved. Nothing was filled in for Max Stamina, because ' + why + '. Ask your Director to ' + ask + ' on your hero’s page.'));
  assert.equal(seen.sent.length, 1);
});

test('a draft from before this look opens in it, and nothing loops or moves with motion off', { skip }, async (t) => {
  const { pg, seen } = await open(t, { draft: { name: 'Old', picks: { class: { name: 'Fury', options: [] }, kit: { name: 'Panther', options: [] } } } });
  assert.equal(await sock(pg, 's:class'), 'CLASS | Fury');
  assert.equal(await pg.inputValue('[data-name]'), 'Old');
  await list(pg, 's:ancestry');
  await plus(pg, 'Elf');
  assert.equal(await pg.evaluate(() => document.getAnimations().length), 0);
  assert.deepEqual(seen.errors, []);
});

test('a system without a build plan keeps the older look', { skip }, async (t) => {
  const plan = () => { const p = PLAN(); delete p.build; return p; };
  const cx = await browser.newContext(); t.after(() => cx.close());
  const pg = await cx.newPage();
  await pg.route('http://t.test/**', (r) => { const p = new URL(r.request().url()).pathname; if (/^\/(js|css)\//.test(p)) return r.fulfill({ contentType: p.endsWith('.css') ? 'text/css' : 'text/javascript', body: readFileSync(join(base, p)) }); return p === C + '/plan' ? r.fulfill({ contentType: 'application/json', body: JSON.stringify(plan()) }) : r.fulfill({ contentType: 'text/html', body: html('', 'off') }); });
  await pg.goto('http://t.test/');
  await pg.waitForSelector('.hc-app');
  assert.equal(await pg.locator('.hh-cols').count(), 0);
});

for (const [what, attrs] of [['practice hero', 'data-practice="true"'], ['try-out', 'data-tryout="true"']]) {
  test('a ' + what + ' is built the same way', { skip }, async (t) => {
    const { pg, seen } = await open(t, { attrs });
    await list(pg, 's:class');
    await plus(pg, 'Fury');
    assert.equal(await sock(pg, 's:kit'), 'KIT | Panther');
    assert.doesNotMatch(await pg.locator('.hh-words').innerText(), /own picture/);
    await pg.fill('[data-name]', 'Pip');
    await pg.click('.hh-make');
    await pg.waitForFunction(() => window.went || location.pathname !== '/' || document.querySelector('.hc-app[data-made]') || !document.querySelector('.hh-cols'), null, { timeout: 3000 }).catch(() => {});
    assert.deepEqual(seen.errors, []);
    assert.equal(seen.sent.length, what === 'try-out' ? 0 : 1);
  });
}

test('Calm leaves only fades', { skip }, async (t) => {
  const { pg } = await open(t, { motion: 'calm' });
  await list(pg, 's:class');
  await plus(pg, 'Fury');
  const moving = await pg.evaluate(() => document.getAnimations().flatMap((a) => a.effect.getKeyframes()).filter((k) => k.transform && k.transform !== 'none').length);
  assert.equal(moving, 0);
  assert.equal(await pg.locator('canvas').count(), 0, 'no painted burst');
});
