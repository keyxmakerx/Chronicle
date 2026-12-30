// quick_capture.test.mjs: where Quick Capture saves. On a wiki page with Jot
// notes on it is a jot on that page; elsewhere, or with the add-on off, a
// Journal note; and text already begun keeps the place it was begun for.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import vm from 'node:vm';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const read = (p) => readFileSync(join(root, p), 'utf8');

// Just enough DOM for the modal: elements that hold children, listeners and
// whatever properties the script sets.
function element(tag) {
  return {
    tag, style: {}, children: [], listeners: {}, attrs: {}, value: '', textContent: '', innerHTML: '',
    appendChild(c) { this.children.push(c); return c; },
    addEventListener(type, fn) { this.listeners[type] = fn; },
    setAttribute(k, v) { this.attrs[k] = v; },
    getAttribute(k) { return this.attrs[k] ?? null; },
    focus() {},
  };
}

function find(el, id) {
  if (el.id === id) return el;
  for (const c of el.children) {
    const hit = find(c, id);
    if (hit) return hit;
  }
  return null;
}

function page({ path = '/campaigns/c1/entities/e1', jots = true } = {}) {
  const body = element('body');
  const mount = element('div');
  mount.setAttribute('data-campaign-id', 'c1');
  const posts = [];
  const toasts = [];
  const events = [];
  const window = {
    location: { pathname: path },
    addEventListener() {},
    dispatchEvent(e) { events.push(e); },
  };
  const document = {
    body,
    createElement: element,
    getElementById: (id) => find(body, id),
    querySelectorAll: () => (jots ? [mount] : []),
    addEventListener() {},
  };
  const Chronicle = {
    apiFetch(url, opts) {
      if (opts && opts.method === 'POST') {
        posts.push({ url, body: opts.body });
        return Promise.resolve({ ok: true, json: () => Promise.resolve({ id: 'n1' }) });
      }
      return Promise.resolve({ ok: true, json: () => Promise.resolve({ e1: 'Lions Gate', e2: 'The Mill' }) });
    },
    notify(message, type, opts) { toasts.push({ message, opts }); },
  };
  window.Chronicle = Chronicle;
  const sandbox = {
    window, document, Chronicle, console,
    requestAnimationFrame: (fn) => fn(),
    CustomEvent: class { constructor(type, init) { this.type = type; this.detail = init && init.detail; } },
  };
  vm.createContext(sandbox);
  vm.runInContext(read('static/js/widgets/jot_place.js'), sandbox);
  vm.runInContext(read('static/js/quick_capture.js'), sandbox);
  const settle = () => new Promise((r) => setImmediate(r));
  return {
    window, posts, toasts, events, settle,
    async open(text) {
      Chronicle.openQuickCapture();
      if (text !== undefined) find(body, 'qc-content').value = text;
      await settle();
    },
    close() { find(body, 'qc-content').listeners.keydown({ key: 'Escape', preventDefault() {} }); },
    async save() { find(body, 'qc-submit').listeners.click(); await settle(); await settle(); },
    button() { return find(body, 'qc-submit').innerHTML.replace(/<[^>]*>/g, '').trim(); },
    where() {
      const el = find(body, 'qc-where');
      return el.style.display === 'none' ? '' : el.textContent;
    },
  };
}

test('on a wiki page it saves a jot there and opens it from the toast', async () => {
  const p = page();
  await p.open('a thought');
  assert.equal(p.where(), 'On Lions Gate');
  assert.equal(p.button(), 'Save jot');
  await p.save();
  assert.equal(p.posts[0].body.entityId, 'e1');
  const toast = p.toasts[0];
  assert.equal(toast.opts.action.label, 'Open the jot');
  toast.opts.action.onClick();
  const open = p.events.find((e) => e.type === 'chronicle:open-note');
  assert.equal(open.detail.noteId, 'n1');
});

test('elsewhere, or with Jot notes off, it is a Journal note', async (t) => {
  const cases = [
    { name: 'not on a page', opts: { path: '/campaigns/c1/maps' } },
    { name: 'the new page form', opts: { path: '/campaigns/c1/entities/new' } },
    { name: 'Jot notes off', opts: { jots: false } },
  ];
  for (const c of cases) {
    await t.test(c.name, async () => {
      const p = page(c.opts);
      await p.open('a thought');
      assert.equal(p.where(), '');
      await p.save();
      assert.equal('entityId' in p.posts[0].body, false);
      assert.equal(p.toasts[0].opts.action.href, '/campaigns/c1/journal/n1');
    });
  }
});

test('text already begun does not move to another page', async () => {
  const p = page();
  await p.open('begun here');
  p.close();
  p.window.location.pathname = '/campaigns/c1/entities/e2';
  await p.open();
  assert.equal(p.where(), 'On Lions Gate');
  await p.save();
  assert.equal(p.posts[0].body.entityId, 'e1');

  // Saved, so the next draft takes the page it is opened on.
  await p.open('next');
  assert.equal(p.where(), 'On The Mill');
});

test('a draft begun off any page stays a Journal note', async () => {
  const p = page({ path: '/campaigns/c1' });
  await p.open('begun on home');
  p.close();
  p.window.location.pathname = '/campaigns/c1/entities/e1';
  await p.open();
  await p.save();
  assert.equal('entityId' in p.posts[0].body, false);
});
