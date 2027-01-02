// waiting_list.test.mjs: "Waiting for you". A put-back shows what it writes
// before anything is written, and every answered line makes all lists ask again.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import vm from 'node:vm';

const source = readFileSync(new URL('../../static/js/widgets/waiting_list.js', import.meta.url), 'utf8');
const settle = () => new Promise((r) => { setTimeout(r, 5); });

function boot({ attrs = {}, ok = true } = {}) {
  const calls = [];
  const said = [];
  const heard = {};
  let widget = null;
  const document = {
    addEventListener: (n, f) => { heard[n] = f; }, removeEventListener: (n) => { delete heard[n]; },
    dispatchEvent: (e) => heard[e.type]?.(e),
  };
  const Chronicle = {
    register: (_, w) => { widget = w; },
    notify: (m, kind) => said.push([m, kind]),
    apiFetch: async (url, opt = {}) => {
      calls.push([opt.method ?? 'GET', url, opt.body ? Object.fromEntries(opt.body) : undefined]);
      return { ok, text: async () => '<div data-wfy></div>', json: async () => ({ message: 'Asked already.' }) };
    },
  };
  class CustomEvent { constructor(type, o) { this.type = type; this.detail = o?.detail; } }
  vm.runInNewContext(source, { Chronicle, document, FormData, CustomEvent, Error, Object });
  const on = {};
  const el = {
    innerHTML: '', getAttribute: () => '/campaigns/c/waiting/list', hasAttribute: (n) => n in attrs,
    addEventListener: (n, f) => { on[n] = f; }, removeEventListener: (n) => { delete on[n]; },
    dispatchEvent: () => {}, querySelectorAll: () => [1],
  };
  const more = { hidden: true, innerHTML: '' };
  const row = { getAttribute: (n) => ({ 'data-wfy': 'hero:h1', 'data-wfy-base': '/campaigns/c/waiting' })[n], querySelector: () => more };
  const press = (kind, url = '') => {
    const btn = { disabled: false, getAttribute: (n) => (n === 'data-wfy-act' ? kind : url), closest: (s) => (s === '[data-wfy]' ? row : btn) };
    on.click({ target: btn, stopPropagation() {} });
    return btn;
  };
  widget.init(el);
  return { widget, el, calls, said, heard, on, more, press };
}

test('a box loads at once, and a lazy one only when its opener asks', async () => {
  const now = boot();
  await settle();
  assert.equal(now.calls.length, 1);
  const lazy = boot({ attrs: { 'data-lazy': '' } });
  await settle();
  assert.equal(lazy.calls.length, 0);
  lazy.on['wfy:load']();
  await settle();
  assert.equal(lazy.calls.length, 1);
});

test('putting back shows first and writes only on the second press', async () => {
  const b = boot({ attrs: { 'data-lazy': '' } });
  b.press('putback', '/pb');
  await settle();
  assert.deepEqual(b.calls, [['GET', '/pb', undefined]]);
  assert.equal(b.more.hidden, false);
  b.press('putback-yes', '/pb');
  await settle();
  assert.deepEqual(b.calls[1], ['POST', '/pb', undefined]);
  assert.equal(b.calls[2][1], '/campaigns/c/waiting/list', 'the list asks again');
});

test('Not now and Ask name their line', async () => {
  const b = boot({ attrs: { 'data-lazy': '' } });
  b.press('hide');
  b.press('remind');
  await settle();
  assert.deepEqual(b.calls.slice(0, 2), [
    ['POST', '/campaigns/c/waiting/hide', { key: 'hero:h1' }], ['POST', '/campaigns/c/waiting/remind', { key: 'hero:h1' }]]);
});

test('a refusal says why and gives the button back', async () => {
  const b = boot({ attrs: { 'data-lazy': '' }, ok: false });
  const btn = b.press('remind');
  await settle();
  assert.deepEqual(b.said, [['Asked already.', 'error']]);
  assert.equal(btn.disabled, false);
});

test('taken off the page, it stops listening', () => {
  const b = boot({ attrs: { 'data-lazy': '' } });
  b.widget.destroy(b.el);
  assert.deepEqual([Object.keys(b.on), Object.keys(b.heard)], [[], []]);
});
