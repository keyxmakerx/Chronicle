// hovercard.test.mjs — contracts for the one hover card (static/js/hovercard.js):
// every caller's text is escaped, only safe links are followed, and the look
// falls back to Paper when the campaign has not chosen one (data-cz-hover,
// written by layouts.AppearanceAttrs).

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import path from 'node:path';
import vm from 'node:vm';

const here = path.dirname(fileURLToPath(import.meta.url));
const src = readFileSync(path.join(here, '..', '..', 'static', 'js', 'hovercard.js'), 'utf8');

/** Loads hovercard.js with <html data-cz-hover=attr>; returns Chronicle.hovercard. */
function load(attr) {
  const noop = () => {};
  const document = {
    addEventListener: noop,
    documentElement: { getAttribute: (k) => (k === 'data-cz-hover' ? attr ?? null : null) },
  };
  const window = { addEventListener: noop };
  const sandbox = { window, document };
  vm.createContext(sandbox);
  vm.runInContext(src, sandbox);
  return window.Chronicle.hovercard;
}

test('look: Paper unless the campaign picked another known look', () => {
  assert.equal(load(undefined).look(), 'paper');
  assert.equal(load('night').look(), 'night');
  assert.equal(load('compact').look(), 'compact');
  assert.equal(load('plain').look(), 'plain');
  assert.equal(load('bogus').look(), 'paper');
});

test('html escapes every field a caller passes', () => {
  const h = load().html({
    kind: '<b>NPC</b>', title: '"Varrin" <script>', text: 'a & b',
    facts: [['<i>Role</i>', 'Watch <captain>']], foot: '<hr>', pic: '/x.png" onerror="alert(1)',
  });
  assert.ok(!h.includes('<script>'), h);
  assert.ok(!h.includes('<b>NPC'), h);
  assert.ok(!h.includes('<i>Role'), h);
  assert.ok(!h.includes('<hr>'), h);
  assert.ok(!h.includes('" onerror'), h);
  assert.ok(h.includes('&quot;Varrin&quot; &lt;script&gt;'), h);
  assert.ok(h.includes('a &amp; b'), h);
});

test('links: same-site paths and http(s) only', () => {
  const hc = load();
  const link = (href) => hc.html({ title: 'T', link: { href, label: 'Open' } });
  assert.ok(link('/campaigns/1/entities/2').includes('href="/campaigns/1/entities/2"'));
  assert.ok(link('https://example.com/a').includes('href="https://example.com/a"'));
  assert.ok(!link('javascript:alert(1)').includes('href='));
  assert.ok(!link('//evil.example').includes('href='));
  assert.ok(!link('data:text/html,x').includes('href='));
});

test('a card with no link or foot has no footer', () => {
  const h = load().html({ kind: 'Rule', title: 'Edge', text: '+2 to a power roll.' });
  assert.ok(!h.includes('chc__foot'), h);
  assert.ok(h.includes('chc__title'), h);
});

test('a badge sits on the picture only when there is a picture, escaped', () => {
  const hc = load();
  const both = hc.html({ title: 'Goblin', pic: '/media/a', badge: '/media/t' });
  assert.match(both, /<span class="chc__picw"><span class="chc__frame"><img class="chc__pic" src="\/media\/a" alt=""><\/span><img class="chc__badge" src="\/media\/t" alt=""><\/span>/);
  assert.ok(!hc.html({ title: 'Goblin', pic: '/media/a' }).includes('chc__picw'), 'a lone picture keeps its plain markup');
  assert.ok(!hc.html({ title: 'Goblin', badge: '/media/t' }).includes('chc__badge'), 'no badge without a picture');
  assert.ok(!hc.html({ title: 'G', pic: '/a', badge: '/t" onerror="alert(1)' }).includes('" onerror'));
});

test('the badge motion is off for reduced motion and Chronicle\'s Calm and Off', () => {
  const css = readFileSync(path.join(here, '..', '..', 'static', 'css', 'paper.css'), 'utf8');
  assert.match(css, /prefers-reduced-motion: reduce\) \{\s*\.chc--show \.chc__frame \.chc__pic, \.chc--show \.chc__badge \{ animation: none; \}/);
  assert.match(css, /html:is\(\[data-motion="calm"\], \[data-motion="off"\], \[data-view-motion="calm"\], \[data-cz-reduce\]\) \.chc--show :is\(\.chc__frame \.chc__pic, \.chc__badge\) \{ animation: none; \}/);
});

test('long press: the browser taking the touch or its own menu ends the press', () => {
  for (const ev of ['touchend', 'touchcancel', 'contextmenu']) {
    const noop = () => {};
    const handlers = {};
    const timers = new Map();
    let next = 1;
    const document = { addEventListener: noop, documentElement: { getAttribute: () => null } };
    const window = { addEventListener: noop };
    const sandbox = {
      window, document,
      setTimeout: (fn) => { timers.set(next, fn); return next++; },
      clearTimeout: (id) => timers.delete(id),
    };
    vm.createContext(sandbox);
    vm.runInContext(src, sandbox);
    const link = { closest: () => link };
    const root = {
      contains: () => true,
      addEventListener: (name, fn) => { handlers[name] = fn; },
      removeEventListener: noop,
    };
    window.Chronicle.hovercard.bind(root, 'a', () => null, {});
    handlers.touchstart({ target: link });
    assert.equal(timers.size, 1, `${ev}: the press timer is armed`);
    handlers[ev]({ target: link });
    assert.equal(timers.size, 0, `${ev}: the press timer is cleared`);
  }
});

/** Binds one trigger and records the delay of every timer the card starts. */
function bindTrigger(opts, focusVisible) {
  const noop = () => {};
  const delays = [];
  const document = { addEventListener: noop, documentElement: { getAttribute: () => null } };
  const window = { addEventListener: noop };
  const sandbox = { window, document, setTimeout: (_fn, ms) => { delays.push(ms); return delays.length; }, clearTimeout: noop };
  vm.createContext(sandbox);
  vm.runInContext(src, sandbox);
  const heard = {};
  const root = { addEventListener: (type, fn) => { heard[type] = fn; }, removeEventListener: noop, contains: () => true };
  const trigger = {
    isConnected: true, setAttribute: noop, contains: () => false, matches: () => focusVisible,
    closest: (sel) => (sel === '[data-glance]' ? trigger : null),
  };
  window.Chronicle.hovercard.bind(root, '[data-glance]', () => null, opts);
  return { heard, trigger, delays };
}

test('glance: opens after 150ms of pointer rest, 250ms for an ordinary card', () => {
  const g = bindTrigger({ glance: true }, true);
  g.heard.pointerover({ pointerType: 'mouse', target: g.trigger });
  assert.deepEqual(g.delays, [150]);
  const plain = bindTrigger({}, true);
  plain.heard.pointerover({ pointerType: 'mouse', target: plain.trigger });
  assert.deepEqual(plain.delays, [250]);
});

test('glance: no card for touch, no long press, focus only from the keyboard', () => {
  const g = bindTrigger({ glance: true }, false);
  g.heard.pointerover({ pointerType: 'touch', target: g.trigger });
  g.heard.touchstart({ target: g.trigger });
  g.heard.focusin({ target: g.trigger });
  assert.deepEqual(g.delays, [], 'a tap, a press or a script moving focus opens nothing');
  const k = bindTrigger({ glance: true }, true);
  k.heard.focusin({ target: k.trigger });
  assert.deepEqual(k.delays, [150]);
});
