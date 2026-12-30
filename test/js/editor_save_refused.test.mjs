// editor_save_refused.test.mjs — a save the server refuses as "not_saved"
// tells the writer so in the server's words, and keeps the text unsaved.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const src = readFileSync(join(root, 'static/js/widgets/editor.js'), 'utf8');

function loadSave(response) {
  const start = src.indexOf('  function saveContent(state) {');
  const end = src.indexOf('  // --- Save clashes ---');
  assert.ok(start > 0 && end > start, 'saveContent not found');
  const said = [];
  const statuses = [];
  const Chronicle = {
    apiFetch: () => Promise.resolve(response),
    notify: (msg) => said.push(msg),
    markClean: () => assert.fail('a refused save must not mark the page clean'),
  };
  const save = new Function('Chronicle', 'setStatus', 'textBody', 'updateSaveButton', 'scheduleTypingSave', 'showConflict', 'stashDraft', 'console',
    src.slice(start, end) + '\nreturn saveContent;')(
    Chronicle, (el, type, msg) => statuses.push([type, msg]), () => ({}), () => {}, () => {}, () => {}, (state, body) => { state.kept = body; }, { error() {} });
  return { save, said, statuses };
}

const settle = () => new Promise((r) => setTimeout(r, 0));

test('a refused save shows the server\'s words', async () => {
  const message = 'Your text was not saved: this night was marked played.';
  const s = loadSave({ ok: false, status: 400, json: () => Promise.resolve({ error: 'not_saved', message }) });
  const state = { rev: null, editSeq: 1, dirty: true, saving: false, endpoint: '/x', editor: {} };
  s.save(state);
  await settle();
  await settle();
  assert.deepEqual(s.said, [message]);
  assert.deepEqual(s.statuses.at(-1), ['error', message]);
  assert.equal(state.dirty, true);
  assert.equal(state.saving, false);
  assert.ok(state.kept, 'the words are put by, since a reload never closes the editor');
});

test('any other failure keeps the plain words', async () => {
  const s = loadSave({ ok: false, status: 500, json: () => Promise.reject(new Error('not json')) });
  s.save({ rev: null, editSeq: 1, dirty: true, saving: false, endpoint: '/x', editor: {} });
  await settle();
  await settle();
  assert.deepEqual(s.said, ['Failed to save content']);
});
