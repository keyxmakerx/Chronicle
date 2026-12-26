// level_up_story_browser.test.mjs: the player's level-up story
// (static/js/widgets/level_up_story.js) in a real browser. The page body is the
// real Go-rendered one, dumped by TestDumpLevelUpStoryForBrowser; its
// stylesheet is the shipped static/css/level_up_story.css; a small fake server
// answers the open, picks and later posts. It pins: only the first card showing
// once the hold is taken; stepping forward and back; an ask's Next waiting for
// its count and naming a single pick; Later posting and leaving; Finish posting
// the picks and extras exactly; a story the Director sent back showing their
// note and starting from the earlier picks; a story held in another window showing the quiet
// line and no cards; the hold renewing; an arrow key stepping but never while
// typing in a field; and the page leaving full-surface mode when it goes.

import { test, after } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, mkdtempSync } from 'node:fs';
import { execFileSync } from 'node:child_process';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { pw, chromePath, skip } from './_browser_env.mjs';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const read = (p) => readFileSync(join(root, p), 'utf8');

function storyHTML(changed) {
  const out = join(mkdtempSync(join(tmpdir(), 'lus-')), 'story.html');
  const [run, envName] = changed === 'distinct'
    ? ['^TestDumpLevelUpDistinctForBrowser$', 'DMS_STORY_DISTINCT_OUT']
    : changed ? ['^TestDumpLevelUpChangedStoryForBrowser$', 'DMS_STORY_CHANGED_OUT']
    : ['^TestDumpLevelUpStoryForBrowser$', 'DMS_STORY_OUT'];
  const env = { ...process.env, [envName]: out };
  execFileSync('go', ['test', './internal/plugins/dmscreen', '-run', run, '-count=1'],
    { cwd: root, env, stdio: 'pipe' });
  return readFileSync(out, 'utf8');
}

const TOKENS = `:root { --surface-bg: #fff; --surface-text: #1b1b1f; --surface-text-muted: #555; --surface-raised: #f1f1f4; --surface-border: #d4d4da; --color-accent: #6366f1;
  --dur-large: 280ms; --ease-out: cubic-bezier(0.16, 1, 0.3, 1); }
  *, *::before, *::after { box-sizing: border-box; } body { margin: 0; font: 16px/1.4 system-ui, sans-serif; }
  .btn { padding: 8px 16px; border-radius: 8px; border: 1px solid #888; } .btn:disabled { opacity: .5; }`;

let browser;
after(async () => { if (browser) await browser.close(); });

async function open(srv, motion = 'off') {
  browser = browser || await pw.chromium.launch({ executablePath: chromePath });
  const ctx = await browser.newContext({ viewport: { width: 1200, height: 900 } });
  const page = await ctx.newPage();
  page.setDefaultTimeout(8000);
  const errors = [];
  page.on('pageerror', (e) => errors.push(String(e)));
  const body = `<!doctype html><html data-motion="${motion}"><head><meta charset="utf-8"><style>${TOKENS}</style>
<link rel="stylesheet" href="/css/level_up_story.css"></head><body>
<div id="pk-top-av" style="width:28px;height:28px">WA</div>
<input id="outside" aria-label="outside">
${srv.html}
<script>
var widgets = {};
window.Chronicle = {
  register: function (n, d) { widgets[n] = d; window.__widgets = widgets; },
  apiFetch: function (u, o) { o = o || {}; return fetch(u, { method: o.method, headers: { 'Content-Type': 'application/json' }, body: o.body && typeof o.body === 'object' ? JSON.stringify(o.body) : o.body }); }
};
</script><script src="/js/level_up_story.js"></script>
<script>${srv.opener ? "document.getElementById('outside').focus();" : ''}widgets['level-up-story'].init(document.querySelector('[data-widget="level-up-story"]'));</script></body></html>`;
  if (srv.bloom) await page.addInitScript((id) => sessionStorage.setItem('chronicle.levelup.bloom', id), srv.bloom);
  await page.route('http://chronicle.test/**', async (r) => {
    const req = r.request();
    const path = new URL(req.url()).pathname;
    srv.calls.push(req.method() + ' ' + path);
    if (path === '/') return r.fulfill({ contentType: 'text/html', body });
    if (path === '/js/level_up_story.js') return r.fulfill({ contentType: 'text/javascript', body: read('static/js/widgets/level_up_story.js') });
    if (path === '/css/level_up_story.css') return r.fulfill({ contentType: 'text/css', body: read('static/css/level_up_story.css') });
    if (path.endsWith('/open') && req.method() === 'POST') {
      return r.fulfill({ contentType: 'application/json', body: JSON.stringify({ held: !!srv.held, heldSide: srv.held ? (srv.heldSide === undefined ? 'foundry' : srv.heldSide) : '' }) });
    }
    if (path.endsWith('/picks') && req.method() === 'POST') {
      srv.picks.push(JSON.parse(req.postData()));
      if (srv.refuse) return r.fulfill({ status: 409, contentType: 'application/json', body: JSON.stringify({ message: 'Wren is already level 4.' }) });
      return r.fulfill({ contentType: 'application/json', body: JSON.stringify({ status: 'waiting' }) });
    }
    if (path.endsWith('/later') && req.method() === 'POST') return r.fulfill({ status: 204, body: '' });
    // Leaving the story is a navigation to the hero's page: answered, and noted.
    if (path === '/campaigns/c1/entities/h1') { srv.left = true; return r.fulfill({ contentType: 'text/html', body: '<!doctype html><title>hero</title>' }); }
    return r.fulfill({ status: 404, body: '' });
  });
  if (srv.clock) await page.clock.install();
  await page.goto('http://chronicle.test/');
  page.done = async () => { await ctx.close(); assert.deepEqual(errors, [], 'the page threw'); };
  return page;
}

const newSrv = (extra) => ({ html: storyHTML(extra && extra.changed), picks: [], calls: [], ...extra });
const shownKind = (page) => page.evaluate(() => {
  const c = Array.from(document.querySelectorAll('[data-lus-card]')).filter((e) => !e.hidden);
  return c.length === 1 ? c[0].getAttribute('data-kind') : 'count:' + c.length;
});
const ready = (page) => page.waitForSelector('[data-lus][data-state="ready"]');
const optIn = (page, kind, name) => page.locator(`[data-lus-card][data-kind="${kind}"]:not([hidden]) [data-lus-opt][data-name="${name}"]`);
const nextBtn = (page) => page.locator('[data-lus-card]:not([hidden]) [data-lus-next]');

test('story: opens by taking the hold, then shows only the first card', { skip }, async () => {
  const srv = newSrv();
  const page = await open(srv);
  await ready(page);
  assert.ok(srv.calls.includes('POST /campaigns/c1/level-ups/lu1/open'));
  assert.equal(await shownKind(page), 'recap');
  assert.match(await page.textContent('[data-lus-card]:not([hidden]) h1'), /Level 4/);
  assert.match(await page.textContent('[data-lus-fromto]'), /3\s*\S\s*4/);
  assert.equal(await page.evaluate(() => document.documentElement.hasAttribute('data-full-surface')), true);
  await page.done();
});

test('story: Next and Back step through every card, an ask waits for its pick', { skip }, async () => {
  const srv = newSrv();
  const page = await open(srv);
  await ready(page);
  const order = [];
  order.push(await shownKind(page));
  await nextBtn(page).click(); order.push(await shownKind(page)); // numbers
  await nextBtn(page).click(); order.push(await shownKind(page)); // ask a1
  assert.equal(await nextBtn(page).isDisabled(), true, 'a choice cannot be skipped');
  await optIn(page, 'ask', 'Lore').click();
  assert.equal(await optIn(page, 'ask', 'Lore').getAttribute('aria-checked'), 'true');
  assert.equal((await nextBtn(page).textContent()).trim(), 'Take Lore', 'a single pick names itself');
  await optIn(page, 'ask', 'Alchemy').click();
  assert.equal(await optIn(page, 'ask', 'Lore').getAttribute('aria-checked'), 'false', 'one answer: choosing another replaces it');
  await nextBtn(page).click(); order.push(await shownKind(page)); // ask a2
  await page.locator('[data-lus-card]:not([hidden]) [data-lus-back]').click();
  assert.equal(await shownKind(page), 'ask');
  assert.equal(await optIn(page, 'ask', 'Alchemy').getAttribute('aria-checked'), 'true', 'stepping back keeps the pick');
  assert.deepEqual(order, ['recap', 'numbers', 'ask', 'ask']);
  await page.done();
});

test('story: a two-pick ask holds at its count, and Finish posts every answer and extra', { skip }, async () => {
  const srv = newSrv();
  const page = await open(srv);
  await ready(page);
  await nextBtn(page).click(); await nextBtn(page).click();
  await optIn(page, 'ask', 'Lore').click(); await nextBtn(page).click();
  await optIn(page, 'ask', 'Eye of the Gale').click(); await nextBtn(page).click();
  // a3 wants two of three.
  await optIn(page, 'ask', 'Ear').click();
  assert.equal(await nextBtn(page).isDisabled(), true);
  await optIn(page, 'ask', 'Eye').click();
  await optIn(page, 'ask', 'Hand').click();
  assert.equal(await optIn(page, 'ask', 'Hand').getAttribute('aria-checked'), 'false', 'a third pick is not taken');
  await nextBtn(page).click();
  assert.equal(await shownKind(page), 'gives');
  await nextBtn(page).click();
  assert.equal(await shownKind(page), 'extras');
  await optIn(page, 'extras', 'Pat\'s boon').click();
  await nextBtn(page).click();
  assert.equal(await shownKind(page), 'finish');
  assert.match(await page.textContent('[data-lus-card]:not([hidden]) .lus-lead'), /to your Director/);
  await page.locator('[data-lus-finish]').click();
  await page.waitForFunction(() => location.pathname === '/campaigns/c1/entities/h1');
  assert.deepEqual(srv.picks, [{ asks: { a1: ['Lore'], a2: ['Eye of the Gale'], a3: ['Ear', 'Eye'] }, extras: ['Pat\'s boon'] }]);
  await page.done();
});

test('story: a refused finish says why and posts nothing more', { skip }, async () => {
  const srv = newSrv({ refuse: true });
  const page = await open(srv);
  await ready(page);
  for (let i = 0; i < 2; i++) await nextBtn(page).click();
  await optIn(page, 'ask', 'Lore').click(); await nextBtn(page).click();
  await optIn(page, 'ask', 'Eye of the Gale').click(); await nextBtn(page).click();
  await optIn(page, 'ask', 'Ear').click(); await optIn(page, 'ask', 'Eye').click(); await nextBtn(page).click();
  await nextBtn(page).click(); await nextBtn(page).click();
  await page.locator('[data-lus-finish]').click();
  await page.waitForSelector('[data-lus-err]:not([hidden])');
  assert.equal((await page.textContent('[data-lus-err]')).trim(), 'Wren is already level 4.');
  assert.equal(await page.locator('[data-lus-finish]').isDisabled(), false, 'the player can try again');
  assert.equal(srv.picks.length, 1);
  await page.done();
});

test('story: Later posts and returns to the hero page', { skip }, async () => {
  const srv = newSrv();
  const page = await open(srv);
  await ready(page);
  await page.locator('[data-lus-card]:not([hidden]) [data-lus-later]').click();
  await page.waitForFunction(() => location.pathname === '/campaigns/c1/entities/h1');
  assert.ok(srv.calls.includes('POST /campaigns/c1/level-ups/lu1/later'));
  assert.equal(srv.picks.length, 0, 'Later saves nothing');
  await page.done();
});

test('story: held in another window shows the quiet line and no cards', { skip }, async () => {
  const srv = newSrv({ held: true });
  const page = await open(srv);
  await page.waitForSelector('[data-lus][data-state="held"]');
  assert.match(await page.textContent('[data-lus-held]'), /This level-up is open in Foundry right now\./);
  assert.equal(await page.locator('[data-lus-held]').isVisible(), true);
  assert.equal(await page.locator('[data-lus-stage]').isVisible(), false);
  assert.equal(await page.locator('[data-lus-opt]:visible').count(), 0, 'no picks');
  await page.done();
});

test('story: a hold that does not name its side says "somewhere else"', { skip }, async () => {
  const srv = newSrv({ held: true, heldSide: '' });
  const page = await open(srv);
  await page.waitForSelector('[data-lus][data-state="held"]');
  assert.match(await page.textContent('[data-lus-held]'), /This level-up is open somewhere else right now\./);
  await page.done();
});

const inDialog = (page) => page.evaluate(() => !!document.activeElement && document.querySelector('[data-lus]').contains(document.activeElement));

test('story: focus moves into the dialog and Tab never leaves it', { skip }, async () => {
  const srv = newSrv();
  const page = await open(srv);
  await ready(page);
  assert.equal(await inDialog(page), true, 'focus starts inside');
  for (let i = 0; i < 25; i++) {
    await page.keyboard.press('Tab');
    assert.equal(await inDialog(page), true, 'Tab ' + i + ' left the dialog');
  }
  for (let i = 0; i < 25; i++) {
    await page.keyboard.press('Shift+Tab');
    assert.equal(await inDialog(page), true, 'Shift+Tab ' + i + ' left the dialog');
  }
  // Focus sent to the page behind is pulled back.
  await page.evaluate(() => document.getElementById('outside').focus());
  assert.equal(await inDialog(page), true, 'focus escaped by script');
  await page.done();
});

test('story: focus that moves into another dialog or a toast is not pulled back', { skip }, async () => {
  const srv = newSrv();
  const page = await open(srv);
  await ready(page);
  await page.evaluate(() => {
    document.body.insertAdjacentHTML('beforeend',
      '<div id="d1" role="dialog"><button id="in-d1">one</button></div>' +
      '<div id="d2" aria-modal="true"><button id="in-d2">two</button></div>' +
      '<div id="toasts" role="status" aria-live="polite"><button id="in-toast">undo</button></div>' +
      '<div id="al" role="alert"><button id="in-alert">retry</button></div>');
  });
  for (const id of ['in-d1', 'in-d2', 'in-toast', 'in-alert']) {
    await page.evaluate((i) => document.getElementById(i).focus(), id);
    assert.equal(await page.evaluate(() => document.activeElement.id), id, id + ' keeps focus');
  }
  // A plain control behind the story is still pulled back in.
  await page.evaluate(() => document.getElementById('outside').focus());
  assert.equal(await inDialog(page), true);
  await page.done();
});

test('story: Tab wraps from the last control to the first and back', { skip }, async () => {
  const srv = newSrv();
  const page = await open(srv);
  await ready(page);
  const ids = await page.evaluate(() => {
    const r = document.querySelector('[data-lus]');
    return Array.from(r.querySelectorAll('a[href], button, input, select, textarea, [tabindex]'))
      .filter((n) => !n.disabled && n.getAttribute('tabindex') !== '-1' && n.getClientRects().length > 0).length;
  });
  assert.ok(ids >= 2, 'the first card has Next and Later');
  const label = () => page.evaluate(() => document.activeElement.textContent.trim());
  await page.evaluate(() => document.querySelector('[data-lus-card]:not([hidden]) [data-lus-later]').focus());
  await page.keyboard.press('Tab');
  assert.equal(await label(), 'Next', 'past the last control comes the first');
  await page.keyboard.press('Shift+Tab');
  assert.equal(await label(), 'Later', 'before the first control comes the last');
  await page.done();
});

test('story: closing gives focus back to what opened it', { skip }, async () => {
  const srv = newSrv({ opener: true });
  const page = await open(srv);
  await ready(page);
  assert.equal(await inDialog(page), true);
  await page.evaluate(() => window.__widgets['level-up-story'].destroy());
  assert.equal(await page.evaluate(() => document.activeElement && document.activeElement.id), 'outside');
  await page.done();
});

test('story: arrows step, but never while typing in a field', { skip }, async () => {
  const srv = newSrv();
  const page = await open(srv);
  await ready(page);
  await page.locator('body').click({ position: { x: 5, y: 5 } });
  await page.keyboard.press('ArrowRight');
  assert.equal(await shownKind(page), 'numbers');
  // The dialog keeps focus, so the field has to be inside it.
  await page.evaluate(() => {
    const i = document.createElement('input');
    i.id = 'inside'; i.setAttribute('aria-label', 'inside');
    document.querySelector('[data-lus-card]:not([hidden])').appendChild(i);
  });
  await page.focus('#inside');
  await page.keyboard.press('ArrowRight');
  assert.equal(await shownKind(page), 'numbers', 'a key typed in a field is the field\'s');
  await page.evaluate(() => document.activeElement.blur());
  await page.keyboard.press('ArrowLeft');
  assert.equal(await shownKind(page), 'recap');
  // An ask with nothing picked does not advance on the arrow.
  await page.keyboard.press('ArrowRight'); await page.keyboard.press('ArrowRight');
  assert.equal(await shownKind(page), 'ask');
  await page.keyboard.press('ArrowRight');
  assert.equal(await shownKind(page), 'ask');
  await page.done();
});

test('story: the hold is renewed while the page stays open', { skip }, async () => {
  const srv = newSrv({ clock: true });
  const page = await open(srv);
  await ready(page);
  const opens = () => srv.calls.filter((c) => c === 'POST /campaigns/c1/level-ups/lu1/open').length;
  const before = opens();
  await page.clock.runFor(31000);
  await page.waitForTimeout(100);
  assert.ok(opens() > before, 'no renewal after 31 seconds');
  await page.done();
});

test('story: Calm fades and Off shows at once', { skip }, async () => {
  for (const [motion, want] of [['calm', 'lus-fade'], ['off', 'none']]) {
    const srv = newSrv();
    const page = await open(srv, motion);
    await ready(page);
    const name = await page.evaluate(() => getComputedStyle(document.querySelector('[data-lus-card]:not([hidden])')).animationName);
    assert.equal(name, want, motion);
    await page.done();
  }
});

test('story: after the Director asked for a change it shows the note, escaped, and starts from the earlier picks', { skip }, async () => {
  const srv = newSrv({ changed: true });
  const page = await open(srv);
  await ready(page);
  const note = await page.textContent('[data-lus-note]');
  assert.match(note, /Your Director asked for a change\./);
  assert.ok(note.includes('Pick another skill, <please>.'), 'the note shows as text, tags and all');
  assert.equal(await page.locator('[data-lus-note] please').count(), 0, 'nothing in the note became markup');
  assert.equal(await shownKind(page), 'recap');
  await nextBtn(page).click(); await nextBtn(page).click(); // numbers, then the first ask
  assert.equal(await optIn(page, 'ask', 'Lore').getAttribute('aria-checked'), 'true', 'the earlier pick is selected');
  assert.equal(await nextBtn(page).isDisabled(), false, 'a full answer needs no new click');
  assert.equal((await nextBtn(page).textContent()).trim(), 'Take Lore');
  // Changing a pick still works.
  await optIn(page, 'ask', 'Alchemy').click();
  assert.equal(await optIn(page, 'ask', 'Lore').getAttribute('aria-checked'), 'false');
  await page.done();
});

test('story: a sent-back story can be finished from the earlier picks alone', { skip }, async () => {
  const srv = newSrv({ changed: true });
  const page = await open(srv);
  await ready(page);
  for (let i = 0; i < 20 && (await shownKind(page)) !== 'finish'; i++) await nextBtn(page).click();
  assert.equal(await shownKind(page), 'finish');
  await page.click('[data-lus-finish]');
  await page.waitForTimeout(100);
  assert.deepEqual(srv.picks, [{ asks: { a1: ['Lore'], a2: ['Eye of the Gale'], a3: ['Ear', 'Hand'] }, extras: ["Everyone's charm"] }]);
  await page.done();
});

test('story: a first telling shows no note and no picks', { skip }, async () => {
  const srv = newSrv();
  const page = await open(srv);
  await ready(page);
  assert.equal(await page.locator('[data-lus-note]').count(), 0);
  assert.equal(await page.locator('[data-lus-opt][aria-checked="true"]').count(), 0);
  await page.done();
});

test('story: opened from the arrival pill, the player\'s own picture sits in the title and the note is used up', { skip }, async () => {
  const srv = newSrv({ bloom: 'lu1' });
  const page = await open(srv);
  await ready(page);
  assert.equal(await page.locator('.lus-portrait').count(), 1);
  assert.equal((await page.textContent('.lus-portrait')).trim(), 'WA');
  const box = await page.locator('.lus-portrait').boundingBox();
  assert.ok(Math.abs(box.width - 56) < 1 && Math.abs(box.height - 56) < 1, 'it is 3.5rem across');
  assert.ok(Math.abs(box.x + box.width / 2 - 600) < 12, 'and centred');
  assert.equal(await page.evaluate(() => sessionStorage.getItem('chronicle.levelup.bloom')), null);
  assert.equal(await page.locator('.lus-portrait').getAttribute('aria-hidden'), 'true');
  await page.done();
});

test('story: opened any other way, or for another level-up, there is no picture in the title', { skip }, async () => {
  for (const bloom of [undefined, 'someone-elses']) {
    const page = await open(newSrv({ bloom }));
    await ready(page);
    assert.equal(await page.locator('.lus-portrait').count(), 0, String(bloom));
    await page.done();
  }
});

test('story: what one choice took is not offered by another of its kind', { skip }, async () => {
  const srv = newSrv({ changed: 'distinct' });
  const page = await open(srv);
  await ready(page);
  await optIn(page, 'ask', 'Brawny').click();
  await page.addStyleTag({ content: '.lus-options { min-height: 3000px; }' });
  await page.evaluate(() => { document.querySelector('[data-lus]').scrollTop = 900; });
  await page.evaluate(() => document.querySelector('[data-lus-card]:not([hidden]) [data-lus-next]').click());
  assert.equal(await page.evaluate(() => document.querySelector('[data-lus]').scrollTop), 0, 'the next card starts at its top');
  assert.equal(await optIn(page, 'ask', 'Brawny').isVisible(), false);
  await optIn(page, 'ask', 'Sly').click();
  await page.locator('[data-lus-card]:not([hidden]) [data-lus-back]').click();
  assert.equal(await optIn(page, 'ask', 'Sly').isVisible(), false);
  assert.equal(await optIn(page, 'ask', 'Brawny').getAttribute('aria-checked'), 'true', 'its own pick stays');
  await nextBtn(page).click();
  await nextBtn(page).click();
  await page.click('[data-lus-finish]');
  await page.waitForURL('**/entities/h1');
  assert.deepEqual(srv.picks[0].asks, { a: ['Brawny'], b: ['Sly'] });
  await page.done();
});
