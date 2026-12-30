// hero_log.test.mjs — pins the hero's log box (static/js/widgets/hero_log.js):
// Enter sends the line, and the panel drawn afterwards takes the cursor back
// and says the line was added.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import path from 'node:path';
import vm from 'node:vm';

const here = path.dirname(fileURLToPath(import.meta.url));
const src = readFileSync(path.join(here, '..', '..', 'static', 'js', 'widgets', 'hero_log.js'), 'utf8');

function panel(hero) {
  const on = {};
  const seen = { sent: 0, focused: 0 };
  const input = { addEventListener: (k, f) => { on[k] = f; }, focus: () => { seen.focused++; } };
  const form = {
    querySelector: () => input,
    addEventListener: (k, f) => { on[k] = f; },
    requestSubmit: () => { seen.sent++; },
  };
  const said = { textContent: '' };
  const el = { getAttribute: () => hero, querySelector: (s) => (s === 'form' ? form : said) };
  return { el, on, seen, said };
}

test('Enter sends, and the redrawn panel keeps the cursor and says so', () => {
  let def;
  const sandbox = { Chronicle: { register: (_, d) => { def = d; } }, setTimeout: (f) => f() };
  sandbox.window = sandbox;
  vm.createContext(sandbox);
  vm.runInContext(src, sandbox);

  const first = panel('h1');
  def.init(first.el);
  first.on.keydown({ key: 'Enter', preventDefault() {} });
  first.on.keydown({ key: 'Enter', isComposing: true, preventDefault() {} });
  assert.equal(first.seen.sent, 1);
  first.on['htmx:afterRequest']({ detail: { successful: true } });

  const other = panel('h2');
  def.init(other.el);
  assert.equal(other.seen.focused, 0, 'another hero’s panel is left alone');

  const again = panel('h1');
  def.init(again.el);
  assert.equal(again.seen.focused, 1);
  assert.equal(again.said.textContent, 'Line added.');
});
