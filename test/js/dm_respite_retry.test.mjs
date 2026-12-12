// dm_respite_retry.test.mjs — a respite rolls crafting projects and moves the
// date, and neither can be undone. So when the press gets no answer, or a
// server error, the fold must not say "Nothing changed. Try again.": the
// respite may already have landed. Only a 4xx refusal is safe to retry.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import vm from 'node:vm';

const here = dirname(fileURLToPath(import.meta.url));
const src = readFileSync(join(here, '..', '..', 'static', 'js', 'widgets', 'dm_respite.js'), 'utf8');

// press boots the widget with apiFetch doing `answer`, presses Take the
// respite, and returns the fold's error line once the press settles.
async function press(answer) {
  const errLine = { textContent: '', hidden: true };
  const btn = { disabled: false, textContent: 'Take the respite' };
  const fold = {
    hidden: false,
    getAttribute: () => '/campaigns/c1/dm-screen/respite',
    querySelector: (sel) => (sel === '[data-rest-err]' ? errLine : null),
    querySelectorAll: () => [],
    closest: () => null,
  };
  const sec = { querySelector: (sel) => (sel === '[data-dms-rest]' ? fold : null) };
  btn.closest = () => sec;
  const Chronicle = { apiFetch: () => answer(), notify() {} };
  const sandbox = { window: { Chronicle }, console };
  vm.runInNewContext(src, sandbox);
  sandbox.window.Chronicle.dmsRespite.take(btn);
  await new Promise((r) => setTimeout(r, 0));
  await new Promise((r) => setTimeout(r, 0));
  return { errLine, btn };
}

const reply = (status, body) => Promise.resolve({ ok: status < 300, status, json: () => Promise.resolve(body) });

test('a 4xx refusal says nothing changed and invites a retry', async () => {
  const { errLine, btn } = await press(() => reply(400, { message: 'Pick at least one hero.' }));
  assert.match(errLine.textContent, /^Nothing changed\. Pick at least one hero\. Try again\.$/);
  assert.equal(btn.disabled, false);
});

test('a lost answer never says nothing changed', async () => {
  const { errLine } = await press(() => Promise.reject(new TypeError('network')));
  assert.doesNotMatch(errLine.textContent, /Nothing changed/);
  assert.match(errLine.textContent, /may have gone through/);
});

test('a server error never says nothing changed', async () => {
  const { errLine } = await press(() => reply(502, {}));
  assert.doesNotMatch(errLine.textContent, /Nothing changed/);
  assert.match(errLine.textContent, /check a hero’s Stamina and the date/);
});
