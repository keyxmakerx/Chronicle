// The inventory widget hands apiFetch objects (it encodes once), and an edit
// sends only the key that changed.

import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import vm from 'node:vm';

function fakeElement() {
  const el = {
    children: [], dataset: {}, style: {}, listeners: {},
    appendChild(c) { this.children.push(c); return c; },
    addEventListener(n, fn) { this.listeners[n] = fn; },
    removeChild(c) { this.children.splice(this.children.indexOf(c), 1); },
    get firstChild() { return this.children[0] || null; },
    querySelector() { return null; },
    setAttribute() {}, focus() {},
  };
  return el;
}

function find(el, className) {
  if (String(el.className || '').split(' ').includes(className)) return el;
  for (const c of el.children) {
    const hit = find(c, className);
    if (hit) return hit;
  }
  return null;
}

async function mount(items) {
  const calls = [];
  let widget;
  const Chronicle = {
    register: (_, w) => { widget = w; },
    escapeHtml: (s) => String(s),
    kindIcon: () => '',
    notify() {},
    apiFetch: (url, opts) => {
      calls.push({ url, ...(opts || {}) });
      return Promise.resolve({ ok: true, json: () => Promise.resolve(items) });
    },
  };
  const document = {
    createElement: fakeElement,
    getElementById: () => null,
    head: fakeElement(),
  };
  const src = readFileSync(new URL('../../static/js/widgets/inventory.js', import.meta.url), 'utf8');
  vm.runInNewContext(src, { Chronicle, document, console, setTimeout, clearTimeout });
  const el = fakeElement();
  el.dataset = { relationsEndpoint: '/r', editable: 'true' };
  widget.init(el);
  await new Promise((r) => setTimeout(r, 0));
  return { calls, el };
}

test('an edit patches only the changed key, as an object', async () => {
  const { calls, el } = await mount([
    { id: 7, relationType: 'Has Item', metadata: { quantity: 3, equipped: false, notes: 'x' } },
  ]);
  find(el, 'inv-toggle').listeners.click();
  const save = calls.at(-1);
  assert.equal(save.url, '/r/7/metadata');
  assert.equal(save.method, 'PATCH');
  assert.deepEqual(JSON.parse(JSON.stringify(save.body)), { metadata: { equipped: true } });
});
