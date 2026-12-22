// The review's "Use these on every page" button: its default visibility is
// for new pages, so a row that changes an existing page keeps its own.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import vm from 'node:vm';

const src = readFileSync(fileURLToPath(new URL('../../static/js/widgets/ai_import_review.js', import.meta.url)), 'utf8');

test('the default visibility skips rows that change a page that exists', () => {
  const window = {};
  vm.runInNewContext(src, { window, Chronicle: { register() {} }, Event: class {} });
  const fields = {
    bulk_default_visibility: { value: 'public' },
    bulk_default_conflict: { value: '' },
    page_0_action: { value: 'create' },
    page_0_visibility: { name: 'page_0_visibility', value: '' },
    page_1_action: { value: 'update' },
    page_1_visibility: { name: 'page_1_visibility', value: '' },
    page_2_action: { value: 'create' },
    page_2_conflict: { value: 'update' },
    page_2_visibility: { name: 'page_2_visibility', value: '' },
  };
  const review = window.aiImportReview(0);
  review.$root = {
    querySelector: (s) => fields[s.replace(/^\[name="?/, '').replace(/"?\]$/, '')] || null,
    querySelectorAll: (s) => (s.includes('_visibility')
      ? [fields.page_0_visibility, fields.page_1_visibility, fields.page_2_visibility] : []),
  };
  review.applyDefaultsToAll();
  assert.deepEqual(
    [fields.page_0_visibility.value, fields.page_1_visibility.value, fields.page_2_visibility.value],
    ['public', '', '']);
});
