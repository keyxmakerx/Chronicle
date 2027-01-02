// button_working.test.mjs — a button whose action runs shows its working
// state and can't be pressed twice (Chronicle.working in static/js/theme.js,
// and the htmx request events that drive it).

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import vm from 'node:vm';

const here = dirname(fileURLToPath(import.meta.url));
const src = readFileSync(join(here, '..', '..', 'static', 'js', 'theme.js'), 'utf8');

// The selectors in a list, as a browser reads one.
const has = (list, one) => list.split(',').includes(one);

function btn(label, attrs = {}, cls = '.btn') {
  const a = { ...attrs };
  return {
    textContent: label,
    matches: (s) => has(s, cls),
    hasAttribute: (k) => k in a,
    getAttribute: (k) => (k in a ? a[k] : null),
    setAttribute: (k, v) => { a[k] = String(v); },
    removeAttribute: (k) => { delete a[k]; },
    closest(s) { return has(s, cls + '[data-working]') && 'data-working' in a ? this : null; },
  };
}

function load() {
  const handlers = {};
  const attrs = {};
  const html = {
    classList: { add() {}, remove() {}, contains: () => false, toggle() {} },
    hasAttribute: (k) => k in attrs, getAttribute: () => null, setAttribute() {}, removeAttribute() {},
  };
  const sandbox = {
    document: {
      documentElement: html, querySelectorAll: () => [],
      addEventListener: (ev, fn) => { (handlers[ev] = handlers[ev] || []).push(fn); },
    },
    localStorage: { getItem: () => null, setItem() {} },
    matchMedia: () => ({ matches: false }),
    Chronicle: {},
  };
  sandbox.window = sandbox;
  vm.createContext(sandbox);
  vm.runInContext(src, sandbox, { filename: 'theme.js' });
  return { C: sandbox.Chronicle, fire: (ev, e) => (handlers[ev] || []).forEach((fn) => fn(e)) };
}

test('working marks the button busy and swaps in its working label, then restores it', () => {
  const { C } = load();
  const b = btn('Save', { 'data-working-label': 'Saving…' });
  C.working(b, true);
  assert.equal(b.getAttribute('aria-busy'), 'true');
  assert.ok(b.hasAttribute('data-working'));
  assert.equal(b.textContent, 'Saving…');
  C.working(b, false);
  assert.equal(b.hasAttribute('data-working'), false);
  assert.equal(b.textContent, 'Save');
});

test('a button with no working label keeps its words', () => {
  const { C } = load();
  const b = btn('Publish');
  C.working(b, true);
  assert.equal(b.textContent, 'Publish');
  assert.ok(b.hasAttribute('data-working'));
});

test('an htmx request started by a button sets and clears its working state', () => {
  const { C, fire } = load();
  const b = btn('Send');
  fire('htmx:beforeRequest', { detail: { elt: b } });
  assert.ok(b.hasAttribute('data-working'));
  fire('htmx:afterRequest', { detail: { elt: b } });
  assert.equal(b.hasAttribute('data-working'), false);
  assert.ok(C.working);
});

test('a working button swallows a second press', () => {
  const { C, fire } = load();
  const b = btn('Send');
  C.working(b, true);
  let stopped = 0, prevented = 0;
  fire('click', { target: b, preventDefault: () => prevented++, stopPropagation: () => stopped++ });
  assert.deepEqual([prevented, stopped], [1, 1]);
  C.working(b, false);
  fire('click', { target: b, preventDefault: () => prevented++, stopPropagation: () => stopped++ });
  assert.deepEqual([prevented, stopped], [1, 1]);
});

// Templates write class="btn-primary" without "btn", so the guard has to know
// every button class: missing one let a double press make two pages.
for (const cls of ['.btn', '.btn-primary', '.btn-secondary', '.btn-danger', '.btn-ghost']) {
  test(`a form sent by a ${cls} button can't be sent twice`, () => {
    const { fire } = load();
    const b = btn('Create page', {}, cls);
    const form = {
      tagName: 'FORM', matches: () => false,
      querySelector: (s) => (has(s, `[type="submit"]${cls}`) ? b : null),
    };
    const press = () => {
      let stopped = false;
      fire('click', { target: b, preventDefault() {}, stopPropagation: () => { stopped = true; } });
      return stopped;
    };
    assert.equal(press(), false);
    fire('htmx:beforeRequest', { detail: { elt: form } });
    assert.equal(press(), true, 'the second press must be swallowed');
    fire('htmx:afterRequest', { detail: { elt: form } });
    assert.equal(press(), false);

    fire('htmx:beforeRequest', { detail: { elt: form, requestConfig: { triggeringEvent: { submitter: b } } } });
    assert.equal(press(), true, 'the pressed button is the one that works');
  });
}
