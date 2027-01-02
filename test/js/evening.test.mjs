// evening.test.mjs — ending a game night from its page
// (internal/plugins/sessions/static/js/evening.js): which moment is asked
// about, when the line lies across, and in a real Chromium that an answer, a
// left-out moment, the two lines and the end reach Chronicle in order, and
// that an unsaved line is never lost to a redraw. The browser tests skip
// locally, and fail under CI, when playwright-core or a Chromium is missing.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import { pw, chromePath, skip } from './_browser_env.mjs';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const path = join(root, 'internal', 'plugins', 'sessions', 'static', 'js', 'evening.js');
const { askedNow, askedNext, layAcross, nameOf } = createRequire(import.meta.url)(path);
const widget = readFileSync(path, 'utf8');
const css = readFileSync(join(root, 'static', 'css', 'evening.css'), 'utf8');

const at = (h, m = 0) => new Date(Date.UTC(2027, 0, 2, h, m)).toISOString();
const fight = (key, h, answer) => ({ key, kind: 'fight', name: key, at: at(h), choices: ['Won', 'Lost'], answer });

test('the first open question is asked, and an answer moves on to the next', () => {
  const ms = [fight('a', 1, 'Won'), { key: 'l', kind: 'lines', count: 2, at: at(2) }, fight('b', 3), fight('c', 4)];
  assert.equal(askedNow(ms, ''), 'b');
  assert.equal(askedNow(ms, 'a'), 'a', 'an answered one can be opened again');
  assert.equal(askedNow(ms, 'l'), 'b', 'lines have no question');
  assert.equal(askedNext(ms, 'b'), 'c');
  assert.equal(askedNext([fight('a', 1, 'Won')], 'a'), 'a');
  assert.equal(nameOf(ms[1]), '2 lines from players');
});

test('the line lies across only when its words fit without touching', () => {
  const ms = [0, 1, 2, 3, 4].map((i) => fight('f' + i, 1, '')).map((m, i) => ({ ...m, at: at(1, i) }));
  ms[4].at = at(5);
  assert.equal(layAcross(ms, 400), null);
  assert.equal(layAcross([], 900), null);
  assert.equal(layAcross(Array(12).fill(ms[0]), 600), null);
  const { size, places } = layAcross(ms, 700);
  for (let i = 2; i < places.length; i++) assert.ok(places[i].x - places[i - 2].x >= size, 'neighbours on one side keep apart');
  assert.ok(places.every((p) => p.x >= size / 2 && p.x <= 700 - size / 2), 'none leaves the line');
});

const PAGE = (width) => `<!doctype html><html><head><style>.sr-only{position:absolute;clip:rect(0,0,0,0)}${css}</style></head><body>
<div id="fold" style="width:${width}px"><section data-widget="evening" data-url="/campaigns/c/sessions/s/evening" data-date="2027-01-02"></section></div>
<script>
  window.calls = []; window.notes = [];
  var ev = { number: 4, date: '2027-01-02', rolls: 3, moments: [
    { key: 'fight:1', kind: 'fight', name: '<img src=x onerror=window.bad=1>', at: '${at(19)}', choices: ['Won', 'Lost'] },
    { key: 'lines:1', kind: 'lines', count: 1, at: '${at(20)}' },
    { key: 'test:1', kind: 'test', name: 'The climb', at: '${at(21)}', choices: ['Made it', 'Fell'] }] };
  window.Chronicle = {
    register: function (n, def) { window.def = def; def.init(document.querySelector('[data-widget="' + n + '"]')); },
    notify: function (m) { window.notes.push(m); },
    apiFetch: function (url, o) {
      window.calls.push([o.method, url.replace('/campaigns/c/sessions/s/evening', ''), o.body]);
      if (window.refuse) return Promise.resolve({ ok: false, json: function () { return Promise.resolve({ message: 'Not now' }); } });
      var b = o.body || {};
      if (/answer$/.test(url)) ev.moments.forEach(function (m) { if (m.key === b.key) m.answer = b.answer; });
      if (/end$/.test(url)) ev.endedAt = '${at(22)}';
      if (/keep-playing$/.test(url)) delete ev.endedAt;
      if (b.leftOut) ev.moments.forEach(function (m) { m.leftOut = b.leftOut.indexOf(m.key) >= 0; });
      ['where', 'forNextTime'].forEach(function (k) { if (k in b) ev[k] = b[k]; });
      return Promise.resolve({ ok: true, json: function () { return Promise.resolve({ evening: JSON.parse(JSON.stringify(ev)) }); } });
    }
  };
</script>
<script>${widget}</script></body></html>`;

async function open(t, width = 400, hidden = false) {
  const browser = await pw.chromium.launch({ executablePath: chromePath });
  t.after(() => browser.close());
  const p = await browser.newPage({ viewport: { width: 1000, height: 800 } });
  await p.setContent(hidden ? PAGE(width).replace('id="fold"', 'id="fold" hidden') : PAGE(width));
  if (!hidden) await p.waitForSelector('.evn-m');
  return p;
}
const writes = (p) => p.evaluate(() => window.calls.filter((c) => c[0] !== 'GET'));

test('a folded evening is read only once it is opened', { skip }, async (t) => {
  const p = await open(t, 400, true);
  await p.waitForTimeout(100);
  assert.equal(await p.evaluate(() => window.calls.length), 0);
  await p.evaluate(() => { document.getElementById('fold').hidden = false; });
  await p.waitForSelector('.evn-m');
  assert.deepEqual(await p.evaluate(() => window.calls), [['GET', '?date=2027-01-02', undefined]]);
});

test('the night is answered, trimmed and ended, with the typed lines saved first', { skip }, async (t) => {
  const p = await open(t);
  await p.click('text=Won');
  await p.waitForSelector('[data-answer][data-key="test:1"]');
  await p.click('[data-out="lines:1"]');
  await p.waitForSelector('.is-out');
  await p.fill('[data-field=where]', 'The inn');
  await p.fill('[data-field=forNextTime]', 'A knock');
  await p.click('text=End the night');
  await p.waitForSelector('text=Night 4 is played');
  const date = '2027-01-02';
  assert.deepEqual(await writes(p), [
    ['POST', '/answer', { date, key: 'fight:1', answer: 'Won' }],
    ['PUT', '', { date, leftOut: ['lines:1'] }],
    ['PUT', '', { date, where: 'The inn', forNextTime: 'A knock' }],
    ['POST', '/end', { date }],
  ]);
  assert.equal(await p.evaluate(() => document.activeElement.dataset.act), 'keep', 'the keyboard is not dropped');
  assert.equal(await p.evaluate(() => window.bad), undefined, 'a name is text, never markup');
  await p.click('text=Keep playing after all');
  await p.waitForSelector('text=End the night');
});

test('a redraw keeps what is being typed, and a refusal says so', { skip }, async (t) => {
  const p = await open(t);
  await p.focus('[data-field=where]');
  await p.keyboard.type('The i');
  await p.evaluate(() => { document.getElementById('fold').style.width = '700px'; });
  await p.waitForSelector('.evn.is-wide');
  await p.keyboard.type('nn');
  assert.equal(await p.inputValue('[data-field=where]'), 'The inn');
  await p.evaluate(() => { window.refuse = true; });
  await p.click('text=End the night');
  await p.waitForFunction(() => window.notes.includes('Not now'));
  assert.equal(await p.inputValue('[data-field=where]'), 'The inn');
  assert.ok(await p.isEnabled('text=End the night'), 'it can be pressed again');
});

test('leaving the page saves a line still being typed', { skip }, async (t) => {
  const p = await open(t);
  await p.fill('[data-field=where]', 'The inn');
  await p.evaluate(() => window.def.destroy(document.querySelector('[data-widget]')));
  assert.deepEqual(await writes(p), [['PUT', '', { date: '2027-01-02', where: 'The inn' }]]);
});
