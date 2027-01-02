// practice_fights.spec.mjs: practice fights in the page scripts.
//
// The real creature_fold.js, encounter_run.js and encounter_try.js run in a
// page against a stand-in server that records every request. It pins: a
// practice mount never calls the real fight's address or /rolls; closing
// "Try it in a fight" ends only a practice that drawer began, and waits for a
// slow start before ending it; a practice kept from before is left alone; on
// the Fight tab a fight started elsewhere gets a line and a way to it, the
// practice stays, and comes back once that fight is over; and a practice
// fold never mounts a stat block its game system hasn't vouched for; and the
// drawer offers the game system's conditions. A late practice read never
// replaces the real fight, and a real fight's report shows before the
// practice comes back.
//
// RUN: NODE_PATH="$(npm root -g)" node --test test/e2e/practice_fights.spec.mjs

import { test, before, after } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const { chromium } = require('playwright');

const repoRoot = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const js = (f) => readFileSync(join(repoRoot, 'internal/plugins/encounters/static/js', f), 'utf8');
const scripts = ['creature_fold.js', 'encounter_run.js', 'encounter_try.js'].map(js).join('\n;\n');

// The stand-in Chronicle: widgets mount through register, and apiFetch is a
// small server that keeps one practice and one real fight, and logs requests.
const STUB = `
window.__defs = {};
window.__srv = { practice: null, real: null, log: [], startDelay: 0, version: 1, realDelay: 0, putDelay: 0, p409: 0, practiceDelay: 0 };
function fight(name) {
  return { encounterId: 'e1', name: name, round: 1, turn: '', lines: [
    { id: 'h-1', kind: 'hero', name: 'Tyne', hp: [null] },
    { id: 'r1', kind: 'creature', name: 'Ash wolf', entityId: 'w1', hp: [null] }] };
}
window.__fight = fight;
function reply(status, body) {
  return { ok: status >= 200 && status < 300, status: status, json: function () { return Promise.resolve(body); } };
}
window.Chronicle = {
  register: function (name, def) { window.__defs[name] = def; },
  mountWidget: function (el) { var d = window.__defs[el.getAttribute('data-widget')]; if (d) d.init(el); },
  destroyWidget: function (el) { var d = window.__defs[el.getAttribute('data-widget')]; if (d && d.destroy) d.destroy(el); },
  notify: function () {},
  apiFetch: function (url, opts) {
    var S = window.__srv, m = (opts && opts.method) || 'GET', body = opts && opts.body;
    if (typeof body === 'string') body = JSON.parse(body);
    S.log.push(m + ' ' + url);
    var path = url.replace(/^\\/campaigns\\/c1/, '');
    var view = function (p) { return p ? { run: p.run, version: p.version, practice: true, statBlocks: [], conditions: ['Dazed', 'Prone'] } : { run: null, version: 0, practice: true }; };
    if (path === '/encounter-practice') {
      if (m === 'GET') {
        var snapP = view(S.practice);
        return new Promise(function (r) { setTimeout(r, S.practiceDelay); }).then(function () { return reply(200, snapP); });
      }
      if (m === 'DELETE') { var had = !!S.practice; S.practice = null; return Promise.resolve(reply(had ? 200 : 404, {})); }
      if (m === 'PUT') {
        return new Promise(function (r) { setTimeout(r, S.putDelay); }).then(function () {
          if (S.p409 > 0) { S.p409--; return reply(409, { message: 'changed' }); }
          if (!S.practice || body.version !== S.practice.version) return reply(409, { message: 'changed' });
          S.practice = { run: body.run, version: S.practice.version + 1 };
          return reply(200, { version: S.practice.version });
        });
      }
      if (m === 'POST') {
        return new Promise(function (r) { setTimeout(r, S.startDelay); }).then(function () {
          if (S.practice && !body.replace) return reply(409, { message: 'open' });
          S.practice = { run: fight('Ash wolf, tried out'), version: 1 };
          return reply(200, view(S.practice));
        });
      }
    }
    if (path === '/encounter-run' && m === 'GET') {
      var snap = S.real;
      return new Promise(function (r) { setTimeout(r, S.realDelay); }).then(function () {
        return reply(200, snap ? { run: snap, version: S.version } : { run: null, version: 0, ready: [], planned: [] });
      });
    }
    if (path === '/encounter-run' && m === 'DELETE') {
      S.real = null;
      return Promise.resolve(reply(200, { name: 'The real ambush', lines: ['Ash wolf left a silver fang.'] }));
    }
    if (path === '/encounter-run') return Promise.resolve(reply(200, { version: S.version }));
    if (/^\\/api\\/v1\\/campaigns\\/c1\\/entities\\//.test(url)) return Promise.resolve(reply(200, { entity_type_id: 5 }));
    if (/\\/fields$/.test(url)) return Promise.resolve(reply(200, { fields: [], fields_data: {} }));
    return Promise.resolve(reply(500, {}));
  }
};`;

const html = `<!doctype html><html><head><meta charset="utf-8"></head><body>
<div id="root"></div>
<script>${STUB}</script>
<script>${scripts}</script></body></html>`;

let browser;
before(async () => { browser = await chromium.launch(); });
after(async () => { await browser?.close(); });

async function open() {
  const p = await browser.newPage();
  await p.setContent(html);
  return p;
}

const settle = (p, ms = 150) => p.waitForTimeout(ms);

// tryWord mounts the creature page's panel and returns its word.
async function tryWord(p) {
  await p.evaluate(() => {
    const el = document.createElement('div');
    el.setAttribute('data-widget', 'encounter-try');
    el.setAttribute('data-campaign-id', 'c1');
    el.setAttribute('data-entity-id', 'w1');
    el.setAttribute('data-is-gm', 'true');
    document.getElementById('root').appendChild(el);
    window.Chronicle.mountWidget(el);
  });
  return p.locator('.enc-try-word');
}

const log = (p) => p.evaluate(() => window.__srv.log.slice());
const stored = (p) => p.evaluate(() => !!window.__srv.practice);

test('Try it in a fight starts a practice, never touches the real fight or /rolls, and ends it on close', async () => {
  const p = await open();
  await (await tryWord(p)).click();
  await settle(p);
  assert.equal(await p.locator('.enc-try .erun-pstrip').count(), 1, 'the practice strip shows');
  assert.equal(await stored(p), true);
  assert.deepEqual(await p.locator('.enc-try datalist option').evaluateAll((n) => n.map((o) => o.value)), ['Dazed', 'Prone'],
    'the drawer offers the game system\'s conditions');
  await p.keyboard.press('Escape');
  await settle(p);
  assert.equal(await stored(p), false, 'closing ended the practice it began');
  const l = await log(p);
  assert.deepEqual(l.filter((x) => /encounter-run|\/rolls/.test(x)), [], 'no request to the real fight or to rolls');
  assert.ok(l.includes('DELETE /campaigns/c1/encounter-practice'));
  await p.close();
});

test('a practice kept from before is shown and left alone when the drawer closes', async () => {
  const p = await open();
  await p.evaluate(() => { window.__srv.practice = { run: window.__fight('An older practice'), version: 3 }; });
  await (await tryWord(p)).click();
  await settle(p);
  assert.equal(await p.locator('.enc-try .erun-ask').count(), 1, 'it asks before replacing');
  await p.locator('.enc-try [data-act="practice-keep"]').click();
  await settle(p);
  assert.match(await p.locator('.enc-try').innerText(), /An older practice/);
  await p.locator('.enc-try-x').click();
  await settle(p);
  assert.equal(await stored(p), true, 'the older practice is still there');
  assert.ok(!(await log(p)).some((x) => x.startsWith('DELETE')), 'nothing was deleted');
  await p.close();
});

test('Escape still closes the drawer after a redraw drops focus to the page', async () => {
  const p = await open();
  await p.evaluate(() => { window.__srv.practice = { run: window.__fight('An older practice'), version: 3 }; });
  await (await tryWord(p)).click();
  await settle(p);
  await p.locator('.enc-try [data-act="practice-keep"]').click();
  await settle(p);
  await p.keyboard.press('Escape');
  await settle(p, 400);
  assert.equal(await p.locator('.enc-try').count(), 0, 'the drawer closed');
  assert.equal(await p.evaluate(() => document.activeElement && document.activeElement.className), 'enc-try-word', 'focus went back to the word');
  await p.close();
});

test('closing before a slow start finishes still ends that practice', async () => {
  const p = await open();
  await p.evaluate(() => { window.__srv.startDelay = 300; });
  await (await tryWord(p)).click();
  await settle(p, 50);
  await p.locator('.enc-try-x').click();
  await settle(p, 500);
  assert.equal(await stored(p), false, 'no practice is left behind');
  const l = await log(p);
  assert.ok(l.indexOf('DELETE /campaigns/c1/encounter-practice') > l.indexOf('POST /campaigns/c1/encounter-practice'), 'the end waited for the start');
  await p.close();
});

test('on the Fight tab, a fight started elsewhere gets a line, the practice stays and comes back after', async () => {
  const p = await open();
  await p.evaluate(() => {
    window.__srv.practice = { run: window.__fight('Ash wolf, tried out'), version: 1 };
    const el = document.createElement('div');
    el.setAttribute('data-widget', 'encounter-run');
    el.setAttribute('data-campaign-id', 'c1');
    document.getElementById('root').appendChild(el);
    window.Chronicle.mountWidget(el);
  });
  await settle(p);
  assert.equal(await p.locator('.erun-pstrip').count(), 1, 'the practice shows while no fight is on');
  await p.evaluate(() => { window.__srv.real = window.__fight('The real ambush'); window.dispatchEvent(new Event('chronicle:fight-changed')); });
  await settle(p, 500);
  const go = p.locator('[data-act="to-real"]');
  assert.equal(await go.count(), 1, 'one line offers the fight');
  assert.match(await p.locator('.erun-pstrip').innerText(), /A fight has started at the table/);
  await go.click();
  await settle(p);
  assert.equal(await p.locator('.erun-pstrip').count(), 0, 'the real fight shows without the practice strip');
  assert.match(await p.locator('#root').innerText(), /The real ambush/);
  assert.equal(await stored(p), true, 'the practice is still there');
  await p.evaluate(() => { window.__srv.real = null; window.dispatchEvent(new Event('chronicle:fight-changed')); });
  await settle(p, 500);
  assert.equal(await p.locator('.erun-pstrip').count(), 1, 'the practice comes back once the fight is over');
  assert.ok(!(await log(p)).some((x) => /^(POST|PUT|DELETE) \/campaigns\/c1\/encounter-run/.test(x)), 'nothing wrote to the real fight');
  await p.close();
});

// fightTab mounts the Fight tab over an open practice (version 1, the same
// as the real fight's) and starts a real fight elsewhere, read slowly.
async function fightTab(p, opts) {
  await p.evaluate((o) => {
    const S = window.__srv;
    S.practice = { run: window.__fight('Ash wolf, tried out'), version: 1 };
    Object.assign(S, o);
    const el = document.createElement('div');
    el.setAttribute('data-widget', 'encounter-run');
    el.setAttribute('data-campaign-id', 'c1');
    document.getElementById('root').appendChild(el);
    window.Chronicle.mountWidget(el);
  }, opts);
  await settle(p);
  await p.evaluate(() => { window.__srv.real = window.__fight('The real ambush'); window.__srv.realDelay = 900; window.dispatchEvent(new Event('chronicle:fight-changed')); });
  await p.locator('[data-act="to-real"]').waitFor({ timeout: 3000 });
}

// typeStamina sets the hero's Stamina box the way a change event does.
const typeStamina = (p, n) => p.evaluate((v) => {
  const i = document.querySelector('.erun-line input[data-f="hp"]');
  i.value = String(v);
  i.dispatchEvent(new Event('change', { bubbles: true }));
}, n);

const realWrites = (l) => l.filter((x) => /^(POST|PUT|DELETE) \/campaigns\/c1\/encounter-run/.test(x));
const heroHP = (p) => p.evaluate(() => window.__srv.practice && window.__srv.practice.run.lines.find((l) => l.id === 'h-1').hp[0]);

test('a Stamina typed just before Go to the fight is saved to the practice, never to the fight', async () => {
  const p = await open();
  await fightTab(p, {});
  await typeStamina(p, 7);
  await p.locator('[data-act="to-real"]').click();
  await settle(p, 2500);
  assert.match(await p.locator('#root').innerText(), /The real ambush/, 'the tab moved to the fight');
  assert.deepEqual(realWrites(await log(p)), [], 'nothing was written to the real fight');
  assert.equal(await heroHP(p), 7, 'the edit is kept in the practice');
  await p.close();
});

test('a practice save already on its way and refused stays on the practice', async () => {
  const p = await open();
  await fightTab(p, { putDelay: 300, p409: 1 });
  await typeStamina(p, 7);
  await settle(p, 600);
  await p.locator('[data-act="to-real"]').click();
  await settle(p, 3000);
  assert.deepEqual(realWrites(await log(p)), [], 'nothing was written to the real fight');
  assert.ok((await log(p)).filter((x) => x === 'PUT /campaigns/c1/encounter-practice').length >= 2, 'the refused save was tried again on the practice');
  assert.equal(await heroHP(p), 7, 'the edit is kept in the practice');
  await p.close();
});

test('a practice fold never mounts a stat block its game system has not vouched for', async () => {
  const p = await open();
  const out = await p.evaluate(async () => {
    const F = window.Chronicle.CreatureFold, root = document.getElementById('root');
    const mk = (blocks) => { const b = F.build({ campaignId: 'c1', entityId: 'w1', name: 'Ash wolf', practice: true, statBlocks: blocks }); root.appendChild(b); return b; };
    const plain = mk([{ widget: 'unvouched-sb', systemId: 'x', typeIds: [5] }]);
    const vouched = mk([{ widget: 'vouched-sb', systemId: 'x', typeIds: [5], practice: true }]);
    await new Promise((r) => setTimeout(r, 100));
    const m = vouched.querySelector('[data-widget="vouched-sb"]');
    return { plain: plain.querySelectorAll('[data-widget]').length, vouched: !!m, mark: m && m.getAttribute('data-practice') };
  });
  assert.equal(out.plain, 0, 'the unvouched stat block is not mounted');
  assert.equal(out.vouched, true, 'a vouched one is');
  assert.equal(out.mark, '1', 'and carries the practice mark');
  await p.close();
});

test('a practice read still on its way when the tab goes to the fight never takes the fight’s place', async () => {
  const p = await open();
  await fightTab(p, {});
  await settle(p, 1200);
  // A follow-up read of the practice, answered slowly, then Go to the fight.
  await p.evaluate(() => {
    const S = window.__srv;
    S.practice.version = 5;
    S.practiceDelay = 1500; S.realDelay = 0;
    window.dispatchEvent(new Event('chronicle:fight-changed'));
  });
  await settle(p, 900);
  await p.locator('[data-act="to-real"]').click();
  await settle(p, 2500);
  assert.match(await p.locator('#root').innerText(), /The real ambush/, 'the fight stays on screen after the late answer');
  assert.equal(await p.locator('.erun-pstrip').count(), 0);
  await typeStamina(p, 5);
  await settle(p, 2500);
  assert.equal(await heroHP(p), null, 'the practice was not written with the fight’s edit');
  await p.close();
});

test('ending a real fight with a practice open shows its report first; Done brings the practice back', async () => {
  const p = await open();
  await p.evaluate(() => {
    const S = window.__srv;
    S.practice = { run: window.__fight('Ash wolf, tried out'), version: 1 };
    S.real = window.__fight('The real ambush');
    const el = document.createElement('div');
    el.setAttribute('data-widget', 'encounter-run');
    el.setAttribute('data-campaign-id', 'c1');
    document.getElementById('root').appendChild(el);
    window.Chronicle.mountWidget(el);
  });
  await settle(p);
  assert.match(await p.locator('#root').innerText(), /The real ambush/);
  await p.locator('.erun-endbox [data-act="end"]').click();
  await p.locator('[data-act="end-yes"]').click();
  await settle(p, 800);
  const text = await p.locator('#root').innerText();
  assert.match(text, /The real ambush is over/, 'the report shows');
  assert.match(text, /silver fang/);
  assert.match(text, /Your practice is still open/);
  assert.equal(await p.locator('.erun-pstrip').count(), 0, 'the practice waits');
  assert.equal(await stored(p), true);
  await p.locator('.erun-ended [data-act="report-done"]').click();
  await settle(p, 500);
  assert.equal(await p.locator('.erun-pstrip').count(), 1, 'Done brings the practice back');
  await p.close();
});
