// A page whose live connection drops comes back to it, however many tries it
// takes: a server restart or a sleeping phone outlasts the first retry. A page
// whose first try never opens belongs to someone not signed in and stops.

import test, { after } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { pw, chromePath, skip } from './_browser_env.mjs';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const read = (p) => readFileSync(join(root, p), 'utf8');

// Each script, and the request that shows it reading what it missed.
const WATCHERS = [
  { file: 'page_live.js', name: 'page-live', asks: '/campaigns/c1/entities/e1' },
  { file: 'npc_talk.js', name: 'npc-talk', asks: '/campaigns/c1/talk' },
  { file: 'cutscene_stage.js', name: 'cutscene-stage', asks: '/campaigns/c1/cutscenes/mine' },
  { file: 'levelup_arrival.js', name: 'levelup-arrival', asks: '/campaigns/c1/level-ups/mine' },
];

const PAGE = `<!doctype html><html><body><main id="main-content"><p>Bren</p></main>
<div id="mount" data-campaign-id="c1"></div><script>
window.asked = []; window.socks = []; window.defs = {};
window.WebSocket = function () { this.on = {}; window.socks.push(this); };
window.WebSocket.prototype.addEventListener = function (t, f) { this.on[t] = f; };
window.WebSocket.prototype.close = function () {};
window.htmx = { ajax: function (m, u) { window.asked.push(u); return Promise.resolve(); } };
window.Chronicle = {
  register: function (n, d) { window.defs[n] = d; },
  apiFetch: function (u) { window.asked.push(u); return Promise.resolve({ ok: true, status: 200, json: function () { return Promise.resolve([]); } }); }
};
</script></body></html>`;

let browser = null;
after(async () => { if (browser) await browser.close(); });

async function open(w) {
  browser = browser || await pw.chromium.launch({ executablePath: chromePath, args: ['--no-sandbox'] });
  const p = await browser.newPage();
  const errors = [];
  p.on('pageerror', (e) => errors.push(String(e)));
  await p.clock.install();
  await p.route('http://t.test/**', (r) => r.fulfill({ contentType: 'text/html', body: PAGE }));
  await p.goto('http://t.test/campaigns/c1/entities/e1');
  await p.addScriptTag({ content: read('static/js/widgets/' + w.file) });
  await p.evaluate((n) => window.defs[n].init(document.getElementById('mount'), { campaignId: 'c1', entityId: 'e1', userId: 'u1' }), w.name);
  return { p, errors };
}
const fire = (p, type) => p.evaluate((t) => window.socks[window.socks.length - 1].on[t]({}), type);
const tries = (p) => p.evaluate(() => window.socks.length);

for (const w of WATCHERS) {
  test(`${w.file} keeps trying after a retry fails, and reads what it missed`, { skip }, async () => {
    const { p, errors } = await open(w);
    await fire(p, 'open');
    await fire(p, 'close');
    for (const n of [2, 3, 4]) {
      await p.clock.runFor(61000);
      assert.equal(await tries(p), n, 'one more try after each that failed');
      if (n < 4) await fire(p, 'close');
    }
    await p.evaluate(() => { window.asked = []; });
    await fire(p, 'open');
    await p.clock.runFor(61000);
    const asked = await p.evaluate(() => window.asked);
    assert.ok(asked.some((u) => u.startsWith(w.asks)), 'asked: ' + JSON.stringify(asked));
    assert.equal(await tries(p), 4, 'an open connection is left alone');
    assert.deepEqual(errors, []);
    await p.close();
  });

  test(`${w.file} stops when its first connection is refused`, { skip }, async () => {
    const { p, errors } = await open(w);
    await fire(p, 'close');
    await p.clock.runFor(300000);
    assert.equal(await tries(p), 1);
    assert.deepEqual(errors, []);
    await p.close();
  });
}
