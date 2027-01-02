// player_cards.js against a stand-in element: what it swaps in, what it keeps,
// and what it announces.
import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import vm from 'node:vm';

const src = readFileSync(new URL('../../static/js/widgets/player_cards.js', import.meta.url), 'utf8');

function rig() {
  const listeners = {}, sent = [], fetched = [], timers = [];
  let widget, answer = { ok: true, body: '<div data-pls-fight>one</div>' };
  const el = {
    isConnected: true, innerHTML: 'first',
    getAttribute: (k) => ({ 'data-card': 'fight', 'data-url': '/campaigns/c1/player-screen/card/fight' })[k],
    querySelector: () => null, querySelectorAll: () => [], closest: () => null, contains: () => false,
    dispatchEvent: (e) => sent.push(e),
  };
  const ctx = {
    window: {
      addEventListener: (n, f) => { listeners[n] = f; },
      removeEventListener: (n) => { delete listeners[n]; },
    },
    document: {
      activeElement: null,
      createElement: () => {
        const t = { content: { querySelector: (s) => (t.innerHTML.includes(s.slice(1, -1)) ? {} : null) } };
        return t;
      },
    },
    CustomEvent: class { constructor(type, o) { this.type = type; Object.assign(this, o); } },
    setTimeout: (f) => timers.push(f), clearTimeout: () => { timers.length = 0; },
    Chronicle: {
      register: (_, w) => { widget = w; },
      apiFetch: async (url) => {
        fetched.push(url);
        return { ok: answer.ok, text: async () => answer.body };
      },
    },
  };
  vm.runInNewContext(src, ctx);
  widget.init(el);
  const settle = () => new Promise((r) => setImmediate(r));
  return {
    el, sent, fetched, listeners, widget, settle,
    async tell(next) {
      answer = next;
      listeners['chronicle:fight-stale']();
      listeners['chronicle:fight-stale']();
      timers.splice(0).forEach((f) => f());
      await settle();
    },
  };
}

test('reads on mount, swaps a changed card once and says so', async () => {
  const r = rig();
  await r.settle();
  assert.equal(r.el.innerHTML, '<div data-pls-fight>one</div>');
  await r.tell({ ok: true, body: '<div data-pls-fight>two</div>' });
  assert.equal(r.el.innerHTML, '<div data-pls-fight>two</div>');
  assert.equal(r.fetched.length, 2, 'two messages close together are one read');
  assert.deepEqual(r.sent.map((e) => [e.type, e.detail.card, e.bubbles]),
    [['dms:card-changed', 'fight', true], ['dms:card-changed', 'fight', true]]);
});

test('keeps the old card when the read fails or answers something else', async () => {
  const r = rig();
  await r.settle();
  for (const next of [{ ok: false, body: '<div data-pls-fight>no</div>' }, { ok: true, body: '<form>sign in</form>' }]) {
    await r.tell(next);
    assert.equal(r.el.innerHTML, '<div data-pls-fight>one</div>');
  }
  r.widget.destroy(r.el);
  assert.deepEqual(Object.keys(r.listeners), []);
});
