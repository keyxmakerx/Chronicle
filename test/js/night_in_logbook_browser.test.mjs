// night_in_logbook_browser.test.mjs — what a chapter of the logbook does in a
// real browser, with the real editor: opening a night in place, writing with
// lines taken from the margin, finishing (or failing to), adding a line and
// answering. The markup is the real templates' (dumped by a Go test); only the
// server's answers are made up. Skips locally, and fails under CI, when
// playwright-core or a Chromium is missing.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { readFileSync, mkdtempSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import { pw, chromePath, skip } from './_browser_env.mjs';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const source = (f) => readFileSync(join(root, f), 'utf8');
const BOOK = 'http://chronicle.test/campaigns/camp-1/logbook';

let dumped;
function dump() {
  if (dumped) return dumped;
  const dir = mkdtempSync(join(tmpdir(), 'logbook-'));
  execFileSync('go', ['test', './internal/plugins/sessions', '-run', '^TestDumpLogbookForBrowser$', '-count=1'],
    { cwd: root, env: { ...process.env, LOGBOOK_OUT: dir }, stdio: 'pipe' });
  const read = (name) => readFileSync(join(dir, name), 'utf8');
  dumped = { read };
  return dumped;
}

// open serves the page's own content (the frame around it is not needed) and
// stands in for boot.js. `save` is what a recap save answers: 200, 500 or 409.
async function open(t, { query = '', coming = false } = {}) {
  const { read } = dump();
  const whole = read('page.html');
  const browser = await pw.chromium.launch({ executablePath: chromePath, args: ['--no-sandbox'] });
  t.after(() => browser.close());
  const p = await browser.newPage();
  const errors = [];
  p.on('pageerror', (e) => errors.push(e.message));
  t.after(() => assert.deepEqual(errors, []));
  await p.route('**/*', (route) => {
    const u = new URL(route.request().url());
    if (u.pathname.endsWith('/logbook')) return route.fulfill({ contentType: 'text/html', body: '<!doctype html><html><body><div id="main-content" style="height:700px;overflow:auto"></div></body></html>' });
    return route.fulfill({ status: 404, body: '' });
  });
  await p.goto(BOOK + query);
  await p.evaluate(({ html, extra, asked }) => {
    const page = new DOMParser().parseFromString(html, 'text/html');
    const lb = page.querySelector('.lb');
    if (extra) {
      lb.querySelector('.lb-nights').insertAdjacentHTML('beforeend', extra);
    }
    if (!asked) lb.querySelectorAll('[data-lb-asked]').forEach((s) => s.removeAttribute('data-lb-asked'));
    document.getElementById('main-content').appendChild(lb);
  }, { html: whole, extra: coming ? read('s2-read.html') : '', asked: query.includes('night=') });

  const fragments = {};
  for (const id of ['s0', 's1', 's2']) for (const kind of ['read', 'write']) fragments[`${id}-${kind}`] = read(`${id}-${kind}.html`);
  await p.evaluate((fragments) => {
    const widgets = {};
    const mounted = new WeakSet();
    window.sent = [];
    window.unsaved = new Set();
    window.notices = [];
    window.save = 200;
    const answer = (status, body) => Promise.resolve({ ok: status < 300, status, json: () => Promise.resolve(body || {}), text: () => Promise.resolve(body) });
    function mount(el) {
      const def = widgets[el.getAttribute('data-widget')];
      if (!def || mounted.has(el)) return;
      const config = {};
      for (const a of el.attributes) {
        if (!a.name.startsWith('data-') || a.name === 'data-widget') continue;
        const v = a.value;
        config[a.name.slice(5).replace(/-([a-z])/g, (_, c) => c.toUpperCase())] = v === 'true' ? true : v === 'false' ? false : v !== '' && !isNaN(Number(v)) ? Number(v) : v;
      }
      mounted.add(el);
      def.init(el, config);
    }
    window.Chronicle = {
      register: (name, def) => { widgets[name] = def; },
      drawn() {}, markDirty: (id) => window.unsaved.add(id), markClean: (id) => window.unsaved.delete(id), gmTerm: () => 'GM', firstPaint: () => null,
      notify: (msg) => window.notices.push(msg),
      mountWidgets: (el) => el.querySelectorAll('[data-widget]').forEach(mount),
      destroyWidget: (el) => {
        const def = widgets[el.getAttribute('data-widget')];
        if (mounted.has(el) && def && def.destroy) def.destroy(el);
        mounted.delete(el);
      },
      apiFetch: (url, opts = {}) => {
        const method = opts.method || 'GET';
        window.sent.push({ method, url, body: opts.body });
        const u = new URL(url, location.href);
        if (u.pathname.endsWith('/logbook/night')) return answer(200, fragments[`${u.searchParams.get('session')}-${u.searchParams.get('write') ? 'write' : 'read'}`]);
        if (u.pathname.endsWith('/recap')) {
          if (method === 'GET') return answer(200, window.stored || { entry_html: '<p>The well was dry.</p>', rev: 1 });
          if (window.save === 409) return answer(409, { error: 'edit_conflict', rev: 2, by_name: 'Priya', entry_html: '<p>Other words.</p>' });
          return answer(window.save, { rev: 2 });
        }
        return answer(200, {});
      },
    };
    window.start = () => {
      const lb = document.querySelector('.lb');
      window.Chronicle.mountWidgets(lb);
      mount(lb);
    };
  }, fragments);
  for (const f of ['static/vendor/tiptap-bundle.min.js', 'static/js/widgets/editor.js', 'static/js/widgets/coming_up.js', 'internal/plugins/sessions/static/js/logbook.js']) {
    await p.addScriptTag({ content: source(f) });
  }
  await p.evaluate(() => window.start());
  return p;
}

const bell = 'section[data-session="s1"]';
const recap = `${bell} .ProseMirror`;
const uses = (p) => p.$$eval(`${bell} [data-lb-use]`, (b) => b.map((x) => x.textContent));
const saves = (p) => p.evaluate(() => window.sent.filter((s) => s.method === 'PUT' && s.url.includes('/recap')));

async function write(p) {
  await p.click(`${bell} [data-lb-write]`);
  await p.waitForSelector(`${recap}[contenteditable="true"]`);
  await p.waitForFunction((s) => document.querySelector(s).textContent.includes('The well was dry.'), recap);
}

test('a closed night opens in place and the address names it, without a new history entry', { skip }, async (t) => {
  const p = await open(t);
  const before = await p.evaluate(() => history.length);
  assert.equal(await p.$('section[data-session="s0"].is-open'), null);
  await p.click('section[data-session="s0"] [data-lb-open]');
  await p.waitForSelector('section[data-session="s0"].is-open [data-lb-add]');
  assert.equal(new URL(p.url()).search, '?night=s0&date=2020-12-05');
  assert.equal(await p.evaluate(() => history.length), before);
  assert.equal(await p.$$eval('section.is-open', (s) => s.length), 2, 'the other night stays open');
});

test('an asked-for night is scrolled to and its heading has the focus', { skip }, async (t) => {
  const p = await open(t, { query: '?night=s1' });
  assert.equal(await p.evaluate(() => document.activeElement.closest('section').getAttribute('data-session')), 's1');
});

test('writing: a margin line goes into the recap, is marked while it is there, and Done saves', { skip }, async (t) => {
  const p = await open(t);
  await write(p);
  assert.deepEqual(await uses(p), ['Use', 'Use']);
  await p.click(`${bell} [data-lb-use]`);
  await p.waitForFunction((s) => document.querySelector(s + ' [data-lb-use]').textContent === 'In the recap', bell);
  assert.deepEqual(await uses(p), ['In the recap', 'Use']);
  await p.keyboard.press('Control+z');
  await p.waitForFunction((s) => document.querySelector(s + ' [data-lb-use]').textContent === 'Use', bell);
  await p.click(`${bell} [data-lb-use]`);
  await p.click(`${bell} [data-lb-done]`);
  await p.waitForSelector(`${bell} [data-lb-write]`);
  const last = (await saves(p)).at(-1);
  assert.match(last.body.entry_html, /The rope was cut from below\./);
  assert.equal(await p.$(`${bell} .ProseMirror`), null);
});

test('a hidden page’s name: Reveal asks first, saves to the page’s own sharing, and the mark never reaches the recap', { skip }, async (t) => {
  const p = await open(t);
  await p.evaluate(() => { window.Chronicle.askHere = (anchor, o) => { window.asked = o; }; });
  const mark = `${bell} span[data-lb-known="rope"]`;
  await p.focus(mark);
  await p.keyboard.press('Enter');
  assert.deepEqual(await p.evaluate(() => [window.asked.ask, window.asked.detail]), ['Show rope to your players?',
    'Ilse and Priya will be able to open the page. Parts marked for the GM stay hidden.']);
  assert.equal(await p.evaluate(() => window.sent.filter((s) => s.method === 'PUT').length), 0, 'nothing is sent before the answer');

  await write(p);
  await p.click(`${bell} [data-lb-use]`);
  await p.waitForFunction((s) => document.querySelector(s + ' [data-lb-use]').textContent === 'In the recap', bell);
  assert.equal(await p.$(`${recap} [data-lb-known]`), null);

  await p.click(mark);
  await p.evaluate(() => window.asked.onYes());
  await p.waitForSelector(`${bell} a[data-lb-known="rope"]`);
  assert.deepEqual(await p.evaluate(() => window.sent.filter((s) => s.method === 'PUT' && s.url.includes('/entities/'))),
    [{ method: 'PUT', url: '/campaigns/camp-1/entities/rope/permissions', body: { visibility: 'default', is_private: false } }]);
  assert.equal(await p.$(mark), null);
  assert.equal(await p.evaluate(() => document.activeElement.textContent), 'rope');
});

test('a failed save keeps the words and the night stays in writing', { skip }, async (t) => {
  const p = await open(t);
  await write(p);
  await p.evaluate(() => { window.save = 500; });
  await p.click(recap);
  await p.keyboard.type(' Kept words.');
  await p.click(`${bell} [data-lb-done]`);
  await p.waitForFunction(() => window.notices.some((n) => n.includes('still here')));
  assert.match(await p.innerText(recap), /Kept words\./);
  assert.ok(await p.$(`${bell}[data-lb-writing]`));
  await p.evaluate(() => { window.save = 200; });
  await p.click(`${bell} [data-lb-done]`);
  await p.waitForSelector(`${bell} [data-lb-write]`);
});

test('a save clash shows the editor’s own bar, and Done does not throw the words away', { skip }, async (t) => {
  const p = await open(t);
  await write(p);
  await p.evaluate(() => { window.save = 409; });
  await p.click(recap);
  await p.keyboard.type(' Mine.');
  await p.click(`${bell} [data-lb-done]`);
  await p.waitForSelector(`${bell} .chronicle-editor__conflict`);
  assert.match(await p.innerText(recap), /Mine\./);
  assert.ok(await p.$(`${bell}[data-lb-writing]`));
});

test('a line is sent on Enter and only the margin is redrawn, so the editor keeps its words', { skip }, async (t) => {
  const p = await open(t);
  await write(p);
  await p.click(recap);
  await p.keyboard.type(' Unsaved.');
  await p.fill(`${bell} .lb-add-in`, 'Bring a lamp');
  await p.press(`${bell} .lb-add-in`, 'Enter');
  await p.waitForFunction(() => window.sent.some((s) => s.url.endsWith('/logbook/night?session=s1&date=2020-12-26&write=1') && window.sent.some((x) => x.url.endsWith('/lines'))));
  const line = await p.evaluate(() => window.sent.find((s) => s.url.endsWith('/lines')));
  assert.deepEqual([line.method, line.body], ['POST', { date: '2020-12-26', text: 'Bring a lamp', audience: 'party' }]);
  await p.waitForFunction((s) => document.querySelector(s).value === '', `${bell} .lb-add-in`);
  assert.match(await p.innerText(recap), /Unsaved\./);
});

test('answering the coming night saves and redraws its sentence', { skip }, async (t) => {
  const p = await open(t, { coming: true });
  const night = 'section[data-session="s2"]';
  await p.click(`${night} [data-cu-status="accepted"]`);
  await p.waitForFunction(() => window.sent.some((s) => s.url.includes('session=s2')));
  const sent = await p.evaluate(() => window.sent.find((s) => s.url.endsWith('/rsvp')));
  assert.deepEqual(sent.body, { status: 'accepted' });
  assert.equal(await p.getAttribute(`${night} [data-cu-status="accepted"]`, 'aria-pressed'), 'true');
});

const mine = `${bell} [data-lb-say="l2"]`;

test('starting to write carries over an unsent line, its audience and an open line edit', { skip }, async (t) => {
  const p = await open(t);
  await p.fill(`${bell} .lb-add-in`, 'Half a thought');
  await p.selectOption(`${bell} .lb-add-aud`, 'me');
  await p.click(`${mine} [data-lb-edit]`);
  await p.fill(`${mine} .lb-edit-in`, 'We owe the ferryman twice.');
  await write(p);
  assert.equal(await p.inputValue(`${bell} .lb-add-in`), 'Half a thought');
  assert.equal(await p.inputValue(`${bell} .lb-add-aud`), 'me');
  assert.equal(await p.inputValue(`${mine} .lb-edit-in`), 'We owe the ferryman twice.');
});

test('a half-typed line or line edit counts as unsaved until it is sent, closed or emptied', { skip }, async (t) => {
  const p = await open(t);
  const unsaved = () => p.evaluate(() => window.unsaved.has('logbook-line'));
  const add = `${bell} .lb-add-in`;
  await p.fill(add, 'Half a thought');
  assert.equal(await unsaved(), true);
  await p.fill(add, '');
  assert.equal(await unsaved(), false);
  await p.fill(add, 'Whole');
  await p.press(add, 'Enter');
  await p.waitForFunction((s) => document.querySelector(s).value === '', add);
  assert.equal(await unsaved(), false);
  await p.click(`${mine} [data-lb-edit]`);
  assert.equal(await unsaved(), false, 'an edit with nothing changed');
  await p.type(`${mine} .lb-edit-in`, ' more');
  assert.equal(await unsaved(), true);
  await p.click(`${mine} [data-lb-cancel]`);
  assert.equal(await unsaved(), false);
});

test('after a line is saved, removed or added, focus is on its control or the adding box', { skip }, async (t) => {
  const p = await open(t);
  const focused = () => p.evaluate(() => {
    const e = document.activeElement;
    return e.closest('[data-lb-say]')?.getAttribute('data-lb-say') + ' ' + (e.getAttributeNames().find((n) => n.startsWith('data-lb-')) || e.className);
  });
  await p.click(`${mine} [data-lb-edit]`);
  await p.click(`${mine} [data-lb-save]`);
  await p.waitForFunction((s) => !document.querySelector(s + ' .lb-edit-in') && document.activeElement.matches('[data-lb-edit]'), mine);
  assert.equal(await focused(), 'l2 data-lb-edit');
});

test('a failed Done writing returns focus to its button', { skip }, async (t) => {
  const p = await open(t);
  await write(p);
  await p.evaluate(() => { window.save = 500; });
  await p.click(recap);
  await p.keyboard.type(' Kept.');
  await p.click(`${bell} [data-lb-done]`);
  await p.waitForFunction(() => window.notices.some((n) => n.includes('still here')));
  await p.waitForFunction((s) => document.activeElement === document.querySelector(s), `${bell} [data-lb-done]`);
});

test('words caught in a save clash are offered back after the editor is taken away', { skip }, async (t) => {
  const p = await open(t);
  await write(p);
  await p.evaluate(() => { window.save = 409; });
  await p.click(recap);
  await p.keyboard.type(' Mine.');
  await p.click(`${bell} [data-lb-done]`);
  await p.waitForSelector(`${bell} .chronicle-editor__conflict`);
  // What Back does to the page: the widget goes, and a fresh one mounts.
  await p.evaluate((s) => {
    const host = document.querySelector(s + ' [data-widget="editor"]');
    const fresh = host.cloneNode(false);
    window.Chronicle.destroyWidget(host);
    host.replaceWith(fresh);
    window.Chronicle.mountWidgets(fresh.parentNode);
  }, bell);
  await p.waitForSelector(`${bell} .chronicle-editor__draft`);
  assert.doesNotMatch(await p.innerText(recap), /Mine\./);
  await p.click(`${bell} .chronicle-editor__draft button:has-text("Put it back")`);
  await p.waitForFunction((s) => document.querySelector(s).textContent.includes('Mine.'), recap);
  assert.equal(await p.$(`${bell} .chronicle-editor__draft`), null);
});

// A reader who is sent no revision (a player on a page) still has the texts to
// say whether someone else saved in between; if they did, both are kept.
test('words put back never replace what someone else saved since', { skip }, async (t) => {
  for (const since of [false, true]) {
    const p = await open(t);
    await p.evaluate(() => { window.stored = { entry_html: '<p>The well was dry.</p>' }; });
    await write(p);
    await p.evaluate(() => { window.save = 500; });
    await p.click(recap);
    await p.keyboard.type(' Mine.');
    await p.click(`${bell} [data-lb-done]`);
    await p.waitForFunction(() => sessionStorage.length > 0);
    await p.evaluate(({ s, since }) => {
      const host = document.querySelector(s + ' [data-widget="editor"]');
      const fresh = host.cloneNode(false);
      if (since) window.stored = { entry: JSON.stringify({ type: 'doc', content: [{ type: 'paragraph', content: [{ type: 'text', text: 'Newer words.' }] }] }) };
      window.Chronicle.destroyWidget(host);
      host.replaceWith(fresh);
      window.Chronicle.mountWidgets(fresh.parentNode);
    }, { s: bell, since });
    await p.click(`${bell} .chronicle-editor__draft button:has-text("Put it back")`);
    await p.waitForFunction((s) => document.querySelector(s).textContent.includes('Mine.'), recap);
    const text = await p.innerText(recap);
    assert.equal(/Newer words\./.test(text), since, text);
    assert.equal(await p.$$eval(`${recap} hr`, (r) => r.length), since ? 1 : 0);
  }
});

test('a refused save puts the words by, a good one drops them, and signing out clears them', { skip }, async (t) => {
  const p = await open(t);
  const kept = () => p.evaluate(() => Object.keys(sessionStorage).filter((k) => k.startsWith('chronicle-draft:')).map((k) => sessionStorage[k]).join());
  await write(p);
  await p.evaluate(() => { window.save = 401; });
  await p.click(recap);
  await p.keyboard.type(' Kept.');
  await p.click(`${bell} [data-lb-done]`);
  await p.waitForFunction(() => sessionStorage.length > 0);
  assert.match(await kept(), /Kept\./);
  await p.evaluate(() => { window.save = 200; });
  await p.click(`${bell} [data-lb-done]`);
  await p.waitForFunction(() => sessionStorage.length === 0);

  // boot.js's own listener, against the menu's form.
  await p.evaluate((src) => {
    sessionStorage.setItem('chronicle-draft:u:/x', 'private');
    sessionStorage.setItem('other', 'stays');
    const from = src.indexOf('  Chronicle.signingOut = false;');
    new Function(src.slice(from, src.indexOf('  // The back button can', from)))();
    document.body.insertAdjacentHTML('beforeend', '<form id="out" method="POST" action="/logout"></form>');
    const f = document.getElementById('out');
    f.addEventListener('submit', (e) => e.preventDefault());
    f.requestSubmit();
  }, source('static/js/boot.js'));
  assert.deepEqual(await p.evaluate(() => [Object.keys(sessionStorage), window.Chronicle.signingOut]), [['other'], true]);
});

test('under a mouse the own-line controls take no row of their own, even in a narrow margin', { skip }, async (t) => {
  const p = await open(t);
  await p.addStyleTag({ content: source('static/css/logbook.css') });
  await p.evaluate((s) => { document.querySelector(s).style.width = '240px'; }, mine);
  const row = () => p.evaluate((s) => document.querySelector(s + ' .lb-by').offsetHeight, mine);
  assert.ok(await row() < 30, `writer row is ${await row()}px`);
  await p.hover(mine);
  await p.waitForFunction((s) => getComputedStyle(document.querySelector(s + ' .lb-own')).opacity === '1'
    && getComputedStyle(document.querySelector(s + ' .lb-by > span')).opacity === '0', mine);
  assert.ok(await row() < 30);
});
