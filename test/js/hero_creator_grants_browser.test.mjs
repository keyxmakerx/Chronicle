// hero_creator_grants_browser.test.mjs — what a pick gives (skills,
// languages, perks, abilities). A step
// whose entries list skills (the plan's grants hint) asks each skill choice
// right after the pick, named after its source; skills given outright show
// in "Your hero so far"; a skill the hero already holds can't be picked
// again; the answers go to the server as grantPicks, apart from the picks.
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
const G = { property: 'skill_grants', field: 'skills_json', fields: { ability: 'abilities_json' } };
const opt = (name, group) => ({ name, value: name.toLowerCase(), group, description: name + ' rules.' });
const PLAN = () => ({ systemName: 'Test System', steps: [
  { fieldKey: 'culture', label: 'Culture', grants: G, choices: [
    ch('guild', 'Guild', { properties: { skill_grants: [
      { label: 'Urban environment', short: 'Urban', count: 1, options: [opt('Alertness', 'Intrigue'), opt('Brag', 'Interpersonal')] },
      { label: 'Bureaucratic organization', short: 'Bureaucratic', count: 1, options: [opt('Alertness', 'Intrigue'), opt('Lie', 'Interpersonal')] }] } }),
    ch('own', 'Build your own')] },
  { fieldKey: 'class', label: 'Class', grants: G, choices: [ch('tactician', 'Tactician', { properties: { skill_grants: [
    { label: 'Tactician', gives: [opt('Lead')] },
    { label: 'Tactician', count: 2, options: [opt('Alertness', 'Intrigue'), opt('Sneak', 'Intrigue'), opt('Swim', 'Exploration')] }] } }),
    ch('censor', 'Censor', { properties: { skill_grants: [
      { label: 'Censor', kind: 'perk', count: 1, options: [opt('Lucky Dog')] },
      { label: 'Censor', kind: 'language', gives: [opt('Caelian')] },
      { label: 'Censor', kind: 'ability', short: 'signature', count: 1, options: [
        { name: 'Halt Miscreant!', value: 'Halt Miscreant!', description: 'Holy magic slows your foe.', ability: { distance: 'Melee 1', tier1: '2 + M holy damage' } },
        { name: 'Back Blasphemer!', value: 'Back Blasphemer!' }] }] } })] },
] });

const html = `<!doctype html><html data-gm-term="Director"><head><meta charset="utf-8"><style>.sr-only{position:absolute;width:1px;height:1px;overflow:hidden}</style><link rel="stylesheet" href="/hero_creator.css"></head><body>
<div class="hc" data-widget="hero-creator" data-hero-creator="true" data-campaign-id="c1" data-plan-url="${C}/characters/new/plan" data-create-url="${C}/characters/new"
  data-csrf="tok" data-type-name="Character" data-for-self="true" data-practice="PRACTICE"><p class="hc-loading__text">Opening</p></div>
<script>window.Chronicle = { register: (n, d) => { window.hcImpl = d; document.querySelectorAll('[data-widget="' + n + '"]').forEach((el) => d.init(el)); }, escapeHtml: (v) => String(v == null ? '' : v).replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c])), gmTerm: () => 'Director' };</script>
<script src="/hero_rules_lines.js"></script><script src="/hero_creator.js"></script></body></html>`;

async function open(t, { width = 1100, practice = false, draft = null, plan = PLAN } = {}) {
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
    if (p === C + '/characters/new/plan') return ok(plan());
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

test('a pick\'s skill choices follow it, named after their source, and go to the server apart', { skip }, async (t) => {
  const { pg, seen } = await open(t);
  await rail(pg, 'culture').click();
  await pick(pg, 'Guild');
  await pg.waitForFunction(() => document.querySelector('.hc-app').getAttribute('data-step') === '1');
  const r = await rows(pg);
  assert.match(r[1], /Urban skill \| 1 skill to choose/);
  assert.match(r[2], /Bureaucratic skill \| 1 skill to choose/);
  assert.match(await text(pg, '.hc-intro'), /Choose an Urban skill[\s\S]*Guild \(Urban environment\) gives this\./);
  // The card's top line is the skill's group, not the step's name again.
  assert.equal((await gcard(pg, 'Brag').locator('.hc-top').innerText()).trim().toLowerCase(), 'interpersonal');
  await pick(pg, 'Alertness');
  await pg.waitForFunction(() => document.querySelector('.hc-app').getAttribute('data-step') === '2');
  assert.match(await text(pg, '.hc-intro'), /Choose a Bureaucratic skill/);
  // A skill the hero already holds says where from and can't be chosen.
  assert.match(await gcard(pg, 'Alertness').innerText(), /Yours already, from Guild \(Urban environment\)\./);
  // The step opens on the first skill that can be chosen, not the held one.
  assert.equal(await pg.evaluate(() => document.querySelector('[data-widget="hero-creator"]')._heroCreator.curEntry().name), 'Lie');
  await pick(pg, 'Lie');
  await rail(pg, 'class').click();
  await pick(pg, 'Tactician');
  assert.match(await text(pg, '.hc-sofar'), /Skills given: Lead/);
  await pg.waitForFunction(() => /Choose 2 Tactician skills/.test(document.querySelector('.hc-intro').textContent));
  await pick(pg, 'Sneak');
  await pick(pg, 'Swim');
  await finish(pg, 'Tess');
  assert.deepEqual(seen.post[0].grantPicks, { 'grant:culture:0': ['Alertness'], 'grant:culture:1': ['Lie'], 'grant:class:0': ['Sneak', 'Swim'] });
  assert.equal(seen.post[0].levelPicks, undefined, 'skill answers are not level 1 choices');
  assert.deepEqual(Object.keys(seen.post[0].picks).sort(), ['class', 'culture']);
});

test('a pick that gives no choice adds no step', { skip }, async (t) => {
  const { pg } = await open(t);
  await rail(pg, 'culture').click();
  await pick(pg, 'Build your own');
  assert.doesNotMatch((await rows(pg)).join(), /skill/);
});

test('the abilities a class gives are asked like its skills, a kind the system keeps no field for is not, and the review names what is missed', { skip }, async (t) => {
  const { pg, seen } = await open(t);
  await rail(pg, 'class').click();
  await pick(pg, 'Censor');
  const r = (await rows(pg)).join('\n');
  assert.match(r, /Signature ability \| 1 ability to choose/);
  assert.doesNotMatch(r, /perk/i, 'no field for perks, so none is asked');
  assert.doesNotMatch(await text(pg, '.hc-sofar'), /Languages given/, 'nor shown as given');
  await pg.waitForFunction(() => /Choose a signature ability/.test(document.querySelector('.hc-intro').textContent));
  await gcard(pg, 'Halt Miscreant!').click();
  assert.match(await text(pg, '.hc-right'), /Holy magic slows your foe\.[\s\S]*Melee 1[\s\S]*Tier 1\s*2 \+ M holy damage/);
  // Left unpicked: the review says so, and the hero is still made.
  await pg.locator('.hc-rail .hc-row').last().click();
  assert.match(await text(pg, '.hc-fin'), /Still to choose: Signature ability\.[\s\S]*add them on the sheet later/);
  await finish(pg, 'Ada');
  assert.equal(seen.post.length, 1);
  assert.equal(seen.post[0].grantPicks, undefined);
});

test('a grant can bring its own noun', { skip }, async (t) => {
  const { pg, seen } = await open(t, { plan: () => {
    const p = PLAN();
    p.steps[1].choices.push(ch('mage', 'Mage', { properties: { skill_grants: [
      { label: 'Mage', kind: 'ability', noun: ['cantrip', 'cantrips'], count: 2, options: [opt('Light'), opt('Spark'), opt('Hush')] },
      { label: 'Mage', kind: 'ability', noun: ['level 1 spell', 'level 1 spells'], count: 1, options: [opt('Shield')] }] } }));
    return p;
  } });
  await rail(pg, 'class').click();
  await pick(pg, 'Mage');
  const r = (await rows(pg)).join('\n');
  assert.match(r, /cantrips \| 2 cantrips to choose/i);
  assert.match(r, /level 1 spell \| 1 level 1 spell to choose/i);
  await pg.waitForFunction(() => /Choose 2 Mage cantrips/.test(document.querySelector('.hc-intro').textContent));
  await pick(pg, 'Light');
  await pick(pg, 'Spark');
  await pick(pg, 'Shield');
  await finish(pg, 'Ilse');
  assert.deepEqual(seen.post[0].grantPicks, { 'grant:class:0': ['Light', 'Spark'], 'grant:class:1': ['Shield'] });
});

test('on a phone, choosing one of several puts the entry away so the next can be picked', { skip }, async (t) => {
  const { pg } = await open(t, { width: 390, draft: { picks: { class: { name: 'Tactician', options: [] } }, name: '' } });
  await pg.click('[data-mode="list"]');
  const step = () => pg.evaluate(() => document.querySelector('[data-widget="hero-creator"]')._heroCreator.cur().label);
  const choose = async (name) => { await pg.locator('.hc-lrow[data-i]', { hasText: name }).click(); await pg.locator('[data-act="choose"]').last().click(); };
  await pg.evaluate(() => { const c = document.querySelector('[data-widget="hero-creator"]')._heroCreator; c.goStep(c.plan.steps.findIndex((s) => /Tactician/.test(s.label))); });
  assert.match(await step(), /Tactician/);
  await choose('Sneak');
  await pg.waitForFunction(() => !document.querySelector('.hc-sheet'));
  // The message from opening the entry can still land first, so wait for this one.
  await pg.waitForFunction(() => /Sneak chosen\. Choose one more\./.test(document.querySelector('.hc-live')?.textContent || ''));
  assert.match(await pg.evaluate(() => document.activeElement.textContent), /Sneak/, 'focus goes back to the list');
  await choose('Swim');
  await pg.waitForFunction(() => !/Tactician/.test(document.querySelector('[data-widget="hero-creator"]')._heroCreator.cur()?.label || ''));
});
