// The calendar view is one object shared by every mount, so whatever the
// editor puts on it must come off when the calendar is left. Otherwise each
// new editor wraps the last one's wrappers, and every calendar the owner has
// opened stays in memory with them.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import vm from 'node:vm';

const src = readFileSync(new URL('../../static/js/widgets/calendar_editor.js', import.meta.url), 'utf8');
const viewSrc = readFileSync(new URL('../../static/js/widgets/calendar_view.js', import.meta.url), 'utf8');
const sandbox = { module: { exports: {} }, console, Chronicle: { escapeHtml: String }, document: { querySelector: () => null, addEventListener() {} }, window: {} };
sandbox.window = sandbox;
vm.createContext(sandbox);
vm.runInContext(src, sandbox);
const { CalendarEditor } = sandbox.module.exports;

function fakeView() {
  return {
    canAuthorDmOnly: true,
    renderHeader() { return 'header'; },
    _paintMonth() { return 'month'; },
    _evpHTML() { return 'evp<!--EVP_FOOT-->'; },
    _mvHTML() { return 'mv'; },
    showFlap() {},
    openEraManager() {},
    _showFlapHTML() {},
  };
}
const WRAPPED = ['renderHeader', '_paintMonth', '_evpHTML', '_mvHTML', 'showFlap', 'openEraManager', '_mvDirectorHTML'];

function installWrappers(view) {
  const ed = new CalendarEditor(view);
  view._editor = ed;
  ed._wrapGridRendering();
  ed._wrapEvpRendering();
  ed._wrapMvRendering();
  ed._wrapFlapRendering();
  return ed;
}

test('leaving the calendar puts the view back as it was', () => {
  const view = fakeView();
  const before = Object.fromEntries(WRAPPED.map((k) => [k, view[k]]));
  const ed = installWrappers(view);
  for (const k of WRAPPED) assert.notEqual(view[k], before[k], k + ' is wrapped while editing');
  ed.destroy();
  for (const k of WRAPPED) assert.equal(view[k], before[k], k + ' is restored');
  assert.equal(Object.prototype.hasOwnProperty.call(view, '_mvDirectorHTML'), false, 'a property the editor added is removed');
  assert.equal(view._editor, null);
});

test('ten visits leave no wrapping behind for the eleventh to build on', () => {
  const view = fakeView();
  const before = Object.fromEntries(WRAPPED.map((k) => [k, view[k]]));
  for (let i = 0; i < 10; i++) installWrappers(view).destroy();
  for (const k of WRAPPED) assert.equal(view[k], before[k], k + ' is the view\'s own again');
  const ed = installWrappers(view);
  assert.match(view._evpHTML({ id: 'e1' }, null), /^evp<button[^>]*data-change-event="e1"/, 'the new editor still adds its footer');
  ed.destroy();
});

test('the resize watcher and the Escape listener are taken down with the editor', () => {
  assert.match(src, /var ro = new ResizeObserver\(measure\);\s*ro\.observe\(this\.drawer\);\s*this\._undo\.push\(function \(\) \{ ro\.disconnect\(\); \}\);/);
  assert.match(src, /document\.addEventListener\('keydown', onEsc, true\);\s*this\._undo\.push\(function \(\) \{ document\.removeEventListener\('keydown', onEsc, true\); \}\);/);
});

test('the calendar view destroys its editor when it is destroyed', () => {
  assert.match(viewSrc, /destroy: function \(el\) \{\s*if \(this\._editor\) this\._editor\.destroy\(\);\s*this\._editor = null;\s*this\._editorEl = null;/);
});
