// hero_creator_level_browser.test.mjs — the choices a class asks at level 1.
// Picking a class that asks something adds a "Level 1 choices" step right
// after it, one for each choice; the picks are sent apart from the hero's
// own picks, come back from a kept draft, and go when the class changes. A
// practice hero is not asked.
//
// The plan is a synthetic one, not any real package's. Runs hero_creator.js in
// a real Chromium. Needs playwright-core and a Chromium (see _browser_env.mjs);
// skips locally, and fails under CI, when either is missing.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import { pw, chromePath, skip } from './_browser_env.mjs';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const C = '/campaigns/c1';
const js = (n) => readFileSync(join(root, 'internal/plugins/entities/static/js', n));
const css = () => readFileSync(join(root, 'internal/plugins/entities/static/css/hero_creator.css'));

const ch = (key, name, extra = {}) => ({ key, slug: key, name, summary: name + ' summary.', source: 'package', properties: {}, ...extra });
const PLAN = () => ({ systemName: 'Test System', steps: [
  { fieldKey: 'ancestry', label: 'Ancestry', choices: [ch('orc', 'Orc')] },
  { fieldKey: 'class', label: 'Class', needed: true, levels: { max: 10, stats: [] }, choices: [ch('stormcaller', 'Stormcaller'), ch('fury', 'Fury'), ch('shadow', 'Shadow')] },
  { fieldKey: 'kit', label: 'Kit', choices: [ch('panther', 'Panther')] },
], levelAsks: { class: {
  stormcaller: [
    { id: 'p1', kind: 'perk', verb: 'Take a perk', count: 1, options: [{ name: 'Arcane Trick', description: 'A small spell.' }, { name: 'Night Owl' }] },
    { id: 's1', kind: 'skill', verb: 'Learn a skill', count: 2, options: [{ name: 'Climb' }, { name: 'Swim' }, { name: 'Hide' }] },
  ],
  shadow: [{ id: 'a1', kind: 'ability', verb: 'Learn an ability', count: 1, options: [{ name: 'Gale Lash', description: 'A whip of wind.', ability: { tier1: '2 damage', distance: 'Ranged 10' } }, { name: 'Still Air' }] }],
} } });

const html = `<!doctype html><html data-gm-term="Director"><head><meta charset="utf-8"><style>.sr-only{position:absolute;width:1px;height:1px;overflow:hidden}</style><link rel="stylesheet" href="/hero_creator.css"></head><body>
<div class="hc" data-widget="hero-creator" data-hero-creator="true" data-campaign-id="c1" data-plan-url="${C}/characters/new/plan" data-create-url="${C}/characters/new"
  data-csrf="tok" data-type-name="Character" data-for-self="true" data-practice="PRACTICE"><p class="hc-loading__text">Opening</p></div>
<script>window.Chronicle = { register: (n, d) => { window.hcImpl = d; document.querySelectorAll('[data-widget="' + n + '"]').forEach((el) => d.init(el)); }, escapeHtml: (v) => String(v == null ? '' : v).replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c])), gmTerm: () => 'Director' };</script>
<script src="/hero_rules_lines.js"></script><script src="/hero_creator.js"></script></body></html>`;

async function open(t, { width = 1100, practice = false, draft = null } = {}) {
  const browser = await pw.chromium.launch({ executablePath: chromePath, args: ['--no-sandbox'] });
  t.after(() => browser.close());
  const pg = await browser.newPage({ viewport: { width, height: 900 }, reducedMotion: 'reduce' });
  const seen = { post: [] };
  await pg.route('http://t.test/**', (route) => {
    const req = route.request(), p = new URL(req.url()).pathname;
    const ok = (b, status = 200) => route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(b) });
    if (p === '/hero_creator.js') return route.fulfill({ contentType: 'text/javascript', body: js('hero_creator.js') });
    if (p === '/hero_creator.css') return route.fulfill({ contentType: 'text/css', body: css() });
    if (p === '/hero_rules_lines.js') return route.fulfill({ contentType: 'text/javascript', body: js('hero_rules_lines.js') });
    if (p === C + '/characters/new/plan') return ok(PLAN());
    if (p === C + '/characters/new' && req.method() === 'POST') { seen.post.push(JSON.parse(req.postData())); return ok({ id: 'e9', url: C + '/entities/e9' }, 201); }
    return route.fulfill({ contentType: 'text/html', body: html.replace('PRACTICE', String(practice)) });
  });
  if (draft) await pg.addInitScript((d) => { try { if (!localStorage.getItem('seeded')) { localStorage.setItem('seeded', '1'); localStorage.setItem(d.key, JSON.stringify(d.value)); } } catch (e) { /* none */ } },
    { key: (practice ? 'chronicle:hero-practice:c1' : 'chronicle:hero-draft:c1'), value: draft });
  await pg.goto('http://t.test/');
  await pg.waitForSelector('.hc-app');
  return { pg, seen };
}
const text = (pg, sel) => pg.locator(sel).first().innerText();
const gcard = (pg, name) => pg.locator('.hc-gcard', { hasText: name });
const rail = (pg, key) => pg.locator('.hc-rail .hc-row[data-k="' + key + '"]');
const pick = async (pg, name) => { await gcard(pg, name).click(); await pg.click('.hc-right [data-act="choose"]'); };
const live = (pg) => pg.waitForFunction(() => document.querySelector('.hc-live') && document.querySelector('.hc-live').textContent !== '').then(() => text(pg, '.hc-live'));

const rows = (pg) => pg.locator('.hc-rail .hc-row').allInnerTexts().then((l) => l.map((x) => x.replace(/\s*\n\s*/g, ' | ')));
const finish = async (pg, name) => {
  await pg.locator('.hc-rail .hc-row').last().click();
  await pg.fill('[data-name]', name);
  await pg.click('[data-act="create"]');
  await pg.waitForTimeout(150);
};

test('a class that asks at level 1 adds its choices as steps after it, and their picks are sent apart', { skip }, async (t) => {
  const { pg, seen } = await open(t);
  assert.doesNotMatch((await rows(pg)).join(), /Level 1/, 'nothing is asked before a class is picked');
  await rail(pg, 'class').click();
  await pick(pg, 'Stormcaller');
  await pg.waitForFunction(() => document.querySelector('.hc-app').getAttribute('data-step') === '2');
  const r = await rows(pg);
  assert.match(r[2], /Level 1 choices \| 1 perk to choose/);
  assert.match(r[3], /Level 1 choices \| 2 skills to choose/);
  assert.match(r[4], /Kit/);
  assert.match(await text(pg, '.hc-intro'), /Choose a perk[\s\S]*Stormcaller gives this at level 1\./);
  // An option with no rules text says so instead of showing an empty card.
  await gcard(pg, 'Night Owl').click();
  assert.match(await text(pg, '.hc-right'), /No rules text is written for this one\./);
  await pick(pg, 'Arcane Trick');
  await pg.waitForFunction(() => document.querySelector('.hc-app').getAttribute('data-step') === '3');
  assert.match(await text(pg, '.hc-intro'), /Choose 2 skills/);
  await pick(pg, 'Swim');
  assert.match(await live(pg), /Swim chosen\. Choose one more\./);
  // A choice that holds fewer than it asks is said, not sent short.
  await finish(pg, 'Tess');
  assert.equal(seen.post.length, 0);
  assert.match(await text(pg, '[data-error]'), /takes 2 skills/);
  await pg.locator('.hc-rail .hc-row').nth(3).click();
  await pick(pg, 'Climb');
  await finish(pg, 'Tess');
  assert.deepEqual(seen.post[0].levelPicks, { p1: ['Arcane Trick'], s1: ['Swim', 'Climb'] });
  assert.deepEqual(Object.keys(seen.post[0].picks), ['class'], 'the level 1 steps are never sent as the hero\'s own picks');
});

test('an ability to choose shows its parts, and a choice left alone is not sent', { skip }, async (t) => {
  const { pg, seen } = await open(t);
  await rail(pg, 'class').click();
  await pick(pg, 'Shadow');
  await pg.waitForFunction(() => document.querySelector('.hc-app').getAttribute('data-step') === '2');
  assert.match(await text(pg, '.hc-intro'), /Choose an ability/);
  await gcard(pg, 'Gale Lash').click();
  assert.match(await text(pg, '.hc-right'), /A whip of wind\.[\s\S]*Ranged 10[\s\S]*Tier 1\s*2 damage/);
  await finish(pg, 'Vex');
  assert.equal(seen.post[0].levelPicks, undefined);
});

test('changing the class takes its level 1 steps and their picks away', { skip }, async (t) => {
  const { pg, seen } = await open(t);
  await rail(pg, 'class').click();
  await pick(pg, 'Stormcaller');
  await pg.waitForFunction(() => document.querySelector('.hc-app').getAttribute('data-step') === '2');
  await pick(pg, 'Arcane Trick');
  await rail(pg, 'class').click();
  await pick(pg, 'Fury');
  assert.doesNotMatch((await rows(pg)).join(), /Level 1/);
  await finish(pg, 'Brak');
  assert.equal(seen.post[0].levelPicks, undefined);
  assert.equal(seen.post[0].picks.class.name, 'Fury');
});

test('a kept draft brings the level 1 picks back, and carries on at the first one still open', { skip }, async (t) => {
  const draft = { name: 'Tess', picks: { ancestry: { name: 'Orc', options: [] }, class: { name: 'Stormcaller', options: [] }, 'level1:0': { name: 'Night Owl', options: [] }, 'level1:1': { name: 'Swim, Gone', options: [] } } };
  const { pg } = await open(t, { draft });
  const r = await rows(pg);
  assert.match(r[2], /Level 1 choices \| Night Owl/);
  assert.match(r[3], /Level 1 choices \| Swim$/, 'an option the class no longer offers is dropped');
  assert.equal(await pg.locator('.hc-app').getAttribute('data-step'), '4', 'the kit is the first step with no pick');
});

test('a practice hero is not asked level 1 choices', { skip }, async (t) => {
  const { pg, seen } = await open(t, { practice: true });
  await rail(pg, 'class').click();
  await pick(pg, 'Stormcaller');
  assert.doesNotMatch((await rows(pg)).join(), /Level 1/);
  await finish(pg, 'Tess');
  assert.equal(seen.post[0].levelPicks, undefined);
});

test('on a phone the level 1 step follows the class under its own name', { skip }, async (t) => {
  const draft = { name: '', picks: { ancestry: { name: 'Orc', options: [] }, class: { name: 'Stormcaller', options: [] } } };
  const { pg } = await open(t, { width: 390, draft });
  assert.equal(await pg.locator('.hc-app').getAttribute('data-view'), 'phone');
  assert.equal(await pg.locator('.hc-app').getAttribute('data-step'), '2', 'the draft carries on at the first level 1 choice');
  assert.match(await text(pg, '.hc-shead'), /Level 1 perk/);
  assert.match(await text(pg, '.hc-body'), /Choose a perk[\s\S]*Arcane Trick/);
  // A level 1 choice may be left for later, so the step can be skipped.
  assert.equal(await pg.locator('[data-act="skip"]').count(), 1);
  await pg.click('[data-act="skip"]');
  await pg.waitForFunction(() => document.querySelector('.hc-app').getAttribute('data-step') === '3');
});
