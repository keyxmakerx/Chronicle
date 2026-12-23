// permissions_card.test.mjs — pins the permissions widget's card: the trigger
// sits in the mount, the card and its backdrop on <body>, it loads from the
// endpoint, says when a tag widens a hidden page, and tears down cleanly.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import vm from 'node:vm';

const here = dirname(fileURLToPath(import.meta.url));
const jsPath = join(here, '..', '..', 'static', 'js', 'widgets', 'permissions.js');

// Minimal DOM: a node whose className and classList share one token set, so
// the widget's mix of `el.className = …` and `el.classList.add(…)` stays
// consistent and queryable.
function makeNode(tag) {
  const classes = new Set();
  const node = {
    tagName: (tag || 'div').toUpperCase(),
    children: [],
    _handlers: {},
    _attrs: {},
    style: {},
    offsetWidth: 0,
    get className() { return Array.from(classes).join(' '); },
    set className(v) { classes.clear(); String(v).split(/\s+/).forEach((c) => c && classes.add(c)); },
    classList: {
      add: (c) => classes.add(c),
      remove: (c) => classes.delete(c),
      contains: (c) => classes.has(c),
      toggle: (c, f) => { const on = f === undefined ? !classes.has(c) : f; if (on) classes.add(c); else classes.delete(c); return on; },
    },
    setAttribute(k, v) { this._attrs[k] = String(v); },
    getAttribute(k) { return k in this._attrs ? this._attrs[k] : null; },
    removeAttribute(k) { delete this._attrs[k]; },
    appendChild(c) { this.children.push(c); c._parent = this; return c; },
    removeChild(c) { const i = this.children.indexOf(c); if (i >= 0) this.children.splice(i, 1); return c; },
    addEventListener(ev, fn) { (this._handlers[ev] = this._handlers[ev] || []).push(fn); },
    removeEventListener() {},
    dispatch(ev) { (this._handlers[ev] || []).forEach((fn) => fn({ key: '', preventDefault() {} })); },
    set innerHTML(_v) { this.children = []; },
    get innerHTML() { return ''; },
    querySelector() { return null; },
    querySelectorAll() { return []; },
    get parentNode() { return this._parent || null; },
  };
  return node;
}

// Recursively find the first descendant carrying a class.
function findByClass(root, cls) {
  for (const c of root.children || []) {
    if (c.classList && c.classList.contains(cls)) return c;
    const deep = findByClass(c, cls);
    if (deep) return deep;
  }
  return null;
}

function boot(loadData) {
  const head = makeNode('head');
  const body = makeNode('body');
  const styleRegistry = {};
  const document = {
    getElementById: (id) => styleRegistry[id] || null,
    createElement: (tag) => {
      const n = makeNode(tag);
      // Elements given an id are registered so getElementById can find them.
      const origSet = Object.getOwnPropertyDescriptor(n, 'setAttribute');
      n.setAttribute = function (k, v) { origSet.value.call(n, k, v); };
      Object.defineProperty(n, 'id', { get() { return this._attrs.id; }, set(v) { this._attrs.id = v; styleRegistry[v] = this; } });
      return n;
    },
    head, body,
    addEventListener() {}, removeEventListener() {},
    querySelector() { return null; },
  };
  const apiCalls = [];
  const sandbox = {
    console,
    document,
    AbortController: class { constructor() { this.signal = {}; } abort() {} },
    setTimeout, clearTimeout,
    Chronicle: {
      _impls: {},
      register(name, impl) { this._impls[name] = impl; },
      escapeHtml: (s) => String(s == null ? '' : s),
      gmTerm: () => 'GM',
      apiFetch: (url, opts) => {
        apiCalls.push({ url, opts });
        const data = loadData || { visibility: 'default', is_private: false, members: [], groups: [], permissions: [] };
        return Promise.resolve({ ok: true, json: () => Promise.resolve(data) });
      },
    },
  };
  sandbox.window = sandbox;
  sandbox.global = sandbox;
  sandbox.__apiCalls = apiCalls;
  vm.createContext(sandbox);
  vm.runInContext(readFileSync(jsPath, 'utf8'), sandbox, { filename: 'permissions.js' });
  return { sandbox, document, body, apiCalls };
}

test('the permissions widget registers itself', () => {
  const { sandbox } = boot();
  assert.ok(sandbox.Chronicle._impls.permissions, 'registered');
  assert.equal(typeof sandbox.Chronicle._impls.permissions.init, 'function');
  assert.equal(typeof sandbox.Chronicle._impls.permissions.destroy, 'function');
});

test('the trigger sits in the mount, the card and backdrop on body', () => {
  const { sandbox, body } = boot();
  const impl = sandbox.Chronicle._impls.permissions;
  const el = makeNode('div');
  impl.init(el, { editable: true, endpoint: '/x' });
  assert.ok(findByClass(el, 'perm-trigger'), 'trigger in the mount');
  assert.ok(findByClass(body, 'perm-card'), 'slide-in card on body');
  assert.ok(findByClass(body, 'perm-backdrop'), 'backdrop on body');
});

test('it loads from the endpoint', () => {
  const { sandbox, apiCalls } = boot();
  const impl = sandbox.Chronicle._impls.permissions;
  impl.init(makeNode('div'), { editable: true, endpoint: '/perms' });
  assert.equal(apiCalls.length, 1, 'load() called the endpoint');
  assert.equal(apiCalls[0].url, '/perms');
});

test('destroy clears the mount state', () => {
  const { sandbox } = boot();
  const impl = sandbox.Chronicle._impls.permissions;
  const el = makeNode('div');
  impl.init(el, { editable: true, endpoint: '/x' });
  assert.ok(el._permState, 'state attached');
  impl.destroy(el);
  assert.equal(el._permState, undefined, 'state cleared on destroy');
});

// --- a tag that widens a hidden page ---

const flush = () => new Promise((r) => setTimeout(r, 0));

test('tag grants are named in the card and marked on the trigger', async () => {
  const { sandbox, body } = boot({
    visibility: 'default', is_private: true, members: [], groups: [], permissions: [],
    tag_grants: [
      { tag_slug: 'revealed-act-1', tag_name: 'Revealed: Act 1', subject_type: 'role', subject_id: '1', subject_label: 'Players' },
    ],
  });
  const impl = sandbox.Chronicle._impls.permissions;
  const el = makeNode('div');
  impl.init(el, { editable: true, endpoint: '/perms' });
  await flush(); // let load() resolve and re-render

  const note = findByClass(body, 'perm-tag-note');
  assert.ok(note, 'tag-grants note rendered after load');
  // The exposure must be NAMED (subject + tag), never silent.
  const text = (function gather(n) {
    let s = n.textContent || '';
    for (const c of n.children || []) s += ' ' + gather(c);
    return s;
  })(note);
  assert.ok(/Players/.test(text), 'note names the subject');
  assert.ok(/Revealed: Act 1/.test(text), 'note names the tag');

  // The collapsed trigger gets the amber widened pip (a dm_only page exposed).
  const pip = findByClass(el, 'perm-trigger-widened');
  assert.ok(pip, 'widened pip on the trigger for a tag-exposed dm_only page');
});

test('no tag note or pip when there are no tag grants', async () => {
  const { sandbox, body } = boot({
    visibility: 'default', is_private: true, members: [], groups: [], permissions: [], tag_grants: [],
  });
  const impl = sandbox.Chronicle._impls.permissions;
  const el = makeNode('div');
  impl.init(el, { editable: true, endpoint: '/perms' });
  await flush();
  assert.equal(findByClass(body, 'perm-tag-note'), null, 'no note without grants');
  assert.equal(findByClass(el, 'perm-trigger-widened'), null, 'no pip without grants');
});

// Find the first descendant matching a predicate.
function findWhere(root, pred) {
  for (const c of root.children || []) {
    if (pred(c)) return c;
    const deep = findWhere(c, pred);
    if (deep) return deep;
  }
  return null;
}
