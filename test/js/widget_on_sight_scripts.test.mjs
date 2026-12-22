// widget_on_sight_scripts.test.mjs — contract for boot.js's on-sight widget
// loader (ADR-063): a mount whose widget is not registered fetches the
// scripts the layout lists for it, in order, once per page, and register()
// then mounts it. Unlisted widgets keep the old unmatched-widget warning.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import path from 'node:path';
import vm from 'node:vm';

const here = path.dirname(fileURLToPath(import.meta.url));
const src = readFileSync(path.join(here, '..', '..', 'static', 'js', 'boot.js'), 'utf8');

function makeMount(name) {
  return {
    attributes: [{ name: 'data-widget', value: name }],
    getAttribute: (a) => (a === 'data-widget' ? name : null),
    querySelectorAll: () => [],
  };
}

/**
 * Boot boot.js in a vm over a document holding the given mounts and the
 * given widget script list, recording every script it appends to <head>.
 */
function boot(mountNames, manifest, extras) {
  const docHandlers = {};
  const warnings = [];
  const timers = [];
  const appended = [];
  const mounts = mountNames.map(makeMount);
  const queryAll = (sel) => {
    if (sel === '[data-widget]') return mounts;
    const m = /^\[data-widget="(.+)"\]$/.exec(sel);
    if (m) return mounts.filter((el) => el.getAttribute('data-widget') === m[1]);
    return [];
  };
  const plainEl = () => ({
    style: {}, className: '', innerHTML: '', textContent: '',
    setAttribute() {}, getAttribute() { return null; },
    classList: { add() {}, remove() {}, contains() { return false; } },
    appendChild() {}, removeChild() {}, insertBefore() {},
    addEventListener() {}, removeEventListener() {},
    querySelector() { return null; },
  });
  const manifestEl = manifest === undefined ? null : { textContent: JSON.stringify(manifest) };
  const document = {
    querySelectorAll: queryAll,
    querySelector: () => null,
    getElementById: (id) => (id === 'chronicle-widget-scripts' ? manifestEl
      : id === 'chronicle-widget-extras' && extras ? { textContent: JSON.stringify(extras) } : null),
    createElement: plainEl,
    documentElement: { getAttribute: () => null },
    addEventListener: (ev, fn) => { (docHandlers[ev] = docHandlers[ev] || []).push(fn); },
    removeEventListener: () => {},
    dispatchEvent: () => {},
    readyState: 'loading',
    head: { appendChild: (el) => appended.push(el) },
    body: { classList: { add() {}, remove() {} } },
    cookie: '',
  };
  const window = { addEventListener: () => {}, dispatchEvent: () => {}, location: { pathname: '/' } };
  function CustomEvent(type, init) { this.type = type; this.detail = (init || {}).detail || null; }
  const sandbox = {
    Chronicle: {}, document, window, htmx: { config: {} }, CustomEvent,
    console: { warn: (msg) => warnings.push(String(msg)), error: () => {}, log: () => {} },
    setTimeout: (fn) => { timers.push(fn); return timers.length; },
    clearTimeout: () => {},
    Promise, WeakMap, WeakSet,
  };
  vm.createContext(sandbox);
  vm.runInContext(src, sandbox);
  const fire = (ev, arg) => (docHandlers[ev] || []).forEach((fn) => fn(arg));
  return {
    warnings, appended, document, Chronicle: sandbox.Chronicle,
    fireDOMContentLoaded: () => fire('DOMContentLoaded'),
    fireAfterSettle: (target) => fire('htmx:afterSettle', { detail: { target } }),
    flush: () => { while (timers.length) timers.shift()(); },
  };
}

const LIST = { 'timeline-viz': ['/static/js/widgets/groups.js?v=1', '/static/plugins/chart/js/timeline_viz.js?v=1'] };

test('a listed widget fetches its scripts in order, with async off', () => {
  const b = boot(['timeline-viz'], LIST);
  b.fireDOMContentLoaded();
  assert.deepEqual(b.appended.map((s) => s.src), LIST['timeline-viz']);
  assert.ok(b.appended.every((s) => s.async === false), 'async=false keeps the listed order');
});

test('the widget mounts once its script registers it', () => {
  const b = boot(['timeline-viz'], LIST);
  const inits = [];
  b.fireDOMContentLoaded();
  // The last script arriving is what register() looks like from boot.js.
  b.document.readyState = 'complete';
  b.Chronicle.register('timeline-viz', { init: (el) => inits.push(el) });
  b.appended[1].onload();
  b.flush();
  assert.equal(inits.length, 1);
  assert.deepEqual(b.warnings, []);
});

test('scripts are fetched once per page, across mounts and htmx swaps', () => {
  const b = boot(['timeline-viz', 'timeline-viz'], LIST);
  b.fireDOMContentLoaded();
  // Only widget mounts answer; a blanket answer would also hand a mount to
  // the whole-page frame scan, which expects frames.
  b.fireAfterSettle({ querySelectorAll: (sel) => (sel === '[data-widget]' ? [makeMount('timeline-viz')] : []) });
  assert.equal(b.appended.length, 2);
});

test('a widget arriving by boosted navigation fetches its scripts', () => {
  const b = boot([], LIST);
  b.fireDOMContentLoaded();
  assert.equal(b.appended.length, 0, 'nothing fetched on a page without the widget');
  b.fireAfterSettle({ querySelectorAll: (sel) => (sel === '[data-widget]' ? [makeMount('timeline-viz')] : []) });
  assert.equal(b.appended.length, 2);
});

test('a script shared by two widgets is fetched once', () => {
  const b = boot(['a', 'b'], { a: ['/static/s/shared.js', '/static/s/a.js'], b: ['/static/s/shared.js', '/static/s/b.js'] });
  b.fireDOMContentLoaded();
  assert.deepEqual(b.appended.map((s) => s.src), ['/static/s/shared.js', '/static/s/a.js', '/static/s/b.js']);
});

test('a listed widget is not reported as dead while its scripts load', () => {
  const b = boot(['timeline-viz'], LIST);
  b.fireDOMContentLoaded();
  b.flush();
  assert.deepEqual(b.warnings, []);
});

test('a failed download and a script that never registers are each reported', () => {
  const b = boot(['timeline-viz'], LIST);
  b.fireDOMContentLoaded();
  b.appended[0].onerror();
  assert.match(b.warnings[0], /Could not load \/static\/js\/widgets\/groups\.js/);
  b.appended[1].onload();
  assert.match(b.warnings[1], /did not register data-widget="timeline-viz"/);
});

test('an unlisted widget fetches nothing and keeps the dead-mount warning', () => {
  const b = boot(['ghost'], LIST);
  b.fireDOMContentLoaded();
  b.flush();
  assert.equal(b.appended.length, 0);
  assert.match(b.warnings[0], /No implementation registered for data-widget="ghost"/);
});

test('a page without the list behaves as before', () => {
  const b = boot(['ghost']);
  b.fireDOMContentLoaded();
  b.flush();
  assert.equal(b.appended.length, 0);
  assert.equal(b.warnings.length, 1);
});

test('a list entry named like an Object property is not mistaken for a widget', () => {
  const b = boot(['constructor', 'toString'], {});
  b.fireDOMContentLoaded();
  assert.equal(b.appended.length, 0);
});

test('only same-origin /static/ scripts are loaded, whatever the list says', () => {
  const bad = ['https://evil.example/x.js', '//evil.example/x.js', 'javascript:alert(1)',
    '/static/../api/x.js', '/uploads/x.js', '/static/js/x.js?v=1"><b'];
  const b = boot(['w'], { w: bad.concat(['/static/plugins/a/js/w.js?v=Ab_1-2']) });
  b.fireDOMContentLoaded();
  assert.deepEqual(b.appended.map((s) => s.src), ['/static/plugins/a/js/w.js?v=Ab_1-2']);
  assert.equal(b.warnings.filter((w) => /Refused widget script/.test(w)).length, bad.length);
});

const SYS = '/campaigns/11111111-2222-3333-4444-555555555555/systems/drawsteel/widgets/';
const SYS_LIST = { 'stat-block': [SYS + 'math.js?v=3.9.0', SYS + 'stat-block.js?v=3.9.0'] };

test('a game system widget loads from its campaign path', () => {
  const b = boot(['stat-block'], SYS_LIST);
  b.fireDOMContentLoaded();
  assert.deepEqual(b.appended.map((s) => s.src), SYS_LIST['stat-block']);
  assert.deepEqual(b.warnings, []);
});

test('other campaign paths are refused', () => {
  const b = boot(['stat-block'], { 'stat-block': ['/campaigns/c1/media/x.js', '/campaigns/c1/systems/s/widgets/../../x.js', '//evil.test/x.js'] });
  b.fireDOMContentLoaded();
  assert.equal(b.appended.length, 0);
  assert.equal(b.warnings.length, 3);
});

test('a widget that adds to another loads when that one appears', async () => {
  const b = boot(['review'], SYS_LIST, { review: ['stat-block'] });
  b.fireDOMContentLoaded();
  assert.equal(b.appended.length, 2);
  let ready = false;
  const wait = b.Chronicle.widgetExtras('review').then(() => { ready = true; });
  assert.equal(b.appended.length, 2, 'asking again loads nothing twice');
  b.appended[0].onload();
  await Promise.resolve();
  assert.equal(ready, false, 'not ready until every script has settled');
  b.appended[1].onerror();
  await wait;
  assert.equal(ready, true, 'a failed script still lets the host go on');
});

test('a widget nothing adds to is ready at once', async () => {
  const b = boot([], {}, {});
  await b.Chronicle.widgetExtras('review');
  assert.equal(b.appended.length, 0);
});

test('widgetReady fetches a widget\'s scripts without a mount and resolves once they are in', async () => {
  const b = boot([], LIST);
  let ready = false;
  const p = b.Chronicle.widgetReady('timeline-viz').then(() => { ready = true; });
  assert.deepEqual(b.appended.map((s) => s.src), LIST['timeline-viz']);
  b.appended[0].onload();
  await Promise.resolve();
  assert.equal(ready, false, 'the last script is still loading');
  b.appended[1].onerror();
  await p;
  assert.equal(ready, true, 'a failed download still lets the caller go on');
  await b.Chronicle.widgetReady('not-listed');
});

test('a widget registered by another widget\'s list waits for the rest of its own', async () => {
  const b = boot([], { river: ['/static/js/view.js', '/static/js/river.js'], view: ['/static/js/blend.js', '/static/js/view.js', '/static/js/editor.js'] });
  const inits = [];
  b.Chronicle.widgetReady('river');
  b.document.readyState = 'complete';
  b.Chronicle.register('view', { init: (el) => inits.push(el) });
  const el = makeMount('view');
  const settle = () => b.fireAfterSettle({ querySelectorAll: (sel) => (sel === '[data-widget]' ? [el] : []) });
  settle();
  settle();
  assert.deepEqual(b.appended.map((s) => s.src), ['/static/js/view.js', '/static/js/river.js', '/static/js/blend.js', '/static/js/editor.js']);
  assert.equal(inits.length, 0, 'not mounted before its helpers');
  b.appended.forEach((s) => s.onload());
  await new Promise((r) => setTimeout(r, 0));
  assert.deepEqual(inits, [el], 'mounted once');
});

test('a script that failed is asked for again by the next mount, once', async () => {
  const b = boot(['timeline-viz'], LIST);
  b.fireDOMContentLoaded();
  b.appended[0].onerror();
  assert.equal(b.appended.length, 2, 'no retry by itself');
  b.fireAfterSettle({ querySelectorAll: (sel) => (sel === '[data-widget]' ? [makeMount('timeline-viz')] : []) });
  assert.deepEqual(b.appended.slice(2).map((s) => s.src), [LIST['timeline-viz'][0]]);
});
