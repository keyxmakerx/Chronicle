// editor_secret_block_browser.test.mjs -- the real editor in a real browser:
// whatever is written or pasted inside a secret block stays inside it, since
// the server hides the block whole and nothing outside it.
//
// Needs playwright-core and a Chromium (see _browser_env.mjs); skips locally,
// and fails under CI, when either is missing.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import { pw, chromePath, skip } from './_browser_env.mjs';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const service = readFileSync(join(root, 'internal/plugins/entities/content_template_service.go'), 'utf8');
const NPC = JSON.parse(/var npcProfileJSON = `([^`]*)`/.exec(service)[1]);
const LINE = { type: 'secretBlock', content: [{ type: 'paragraph', attrs: { prompt: 'Plot hooks.' } }] };

async function mount(t, content, attrs = { local: true }) {
  const browser = await pw.chromium.launch({ executablePath: chromePath, args: ['--no-sandbox'] });
  t.after(() => browser.close());
  const p = await browser.newPage();
  await p.setContent('<!doctype html><html><body><div id="ed"></div></body></html>');
  await p.evaluate(() => {
    window.said = [];
    document.addEventListener('selectionchange', () => { const s = document.getSelection(); window.told = [s.focusNode, s.focusOffset]; });
    window.Chronicle = {
      register(n, w) { this[n] = w; }, drawn() {}, markDirty() {}, markClean() {}, gmTerm: () => 'DM',
      notify: (m) => window.said.push(m), firstPaint: () => window.seed, escapeHtml: (s) => s, placeAtCaret() {},
      apiFetch: () => Promise.resolve({ ok: true, json: () => Promise.resolve([]) }),
    };
  });
  for (const f of ['static/vendor/tiptap-bundle.min.js', 'static/js/widgets/editor_secret.js', 'static/js/widgets/editor.js']) {
    await p.addScriptTag({ content: readFileSync(join(root, f), 'utf8') });
  }
  await p.evaluate(({ content, attrs }) => {
    window.seed = { entry: JSON.stringify({ type: 'doc', content }) };
    window.el = document.getElementById('ed');
    Chronicle.editor.init(el, attrs);
  }, { content, attrs });
  return p;
}
const doc = (p) => p.evaluate(() => JSON.parse(Chronicle.EditorText.get(el).json).content);
const words = (n) => n.text || (n.content || []).map(words).join(' ');
const paste = (p, type, data) => p.evaluate(([type, data]) => {
  const d = new DataTransfer(); d.setData(type, data);
  document.querySelector('.ProseMirror').dispatchEvent(new ClipboardEvent('paste', { clipboardData: d, bubbles: true, cancelable: true }));
}, [type, data]);

/** Waits until the editor and the browser agree where the caret is, offset letters into its line: whichever moved it, the other hears of it a moment later. A key pressed before the browser has announced the last move can have its own move undone. */
const settled = (p, offset) => p.waitForFunction((offset) => {
  const v = el.querySelector('.ProseMirror').editor.view, s = document.getSelection(), sel = v.state.selection;
  if (!window.told || window.told[0] !== s.focusNode || window.told[1] !== s.focusOffset) return false;
  return (offset === undefined || sel.$head.parentOffset === offset) && v.hasFocus() && s.anchorNode && v.posAtDOM(s.anchorNode, s.anchorOffset) === sel.anchor && v.posAtDOM(s.focusNode, s.focusOffset) === sel.head;
}, offset);

/** Clicks into the block and lets the editor settle: 20ms after taking focus it puts the caret back where it last knew it, undoing a key pressed just before. */
async function clickIn(p) {
  await p.click('.chronicle-secret-block p');
  await p.evaluate(() => new Promise((done) => setTimeout(done, 20)));
}

/** Everything but the block, and the block, as the server tells them apart. */
async function split(p) {
  const nodes = await doc(p);
  return { open: nodes.filter((n) => n.type !== 'secretBlock').map(words).join(' ').replace(/\s+/g, ' ').trim(), block: nodes.filter((n) => n.type === 'secretBlock') };
}

for (const [name, write, kinds] of [
  ['lines', async (p) => { await p.keyboard.type('spy'); await p.keyboard.press('Enter'); await p.keyboard.press('Enter'); await p.keyboard.type('spy'); }, 'paragraph paragraph paragraph'],
  ['a list, left with two Enters', async (p) => { await p.keyboard.type('- spy'); await p.keyboard.press('Enter'); await p.keyboard.press('Enter'); await p.keyboard.type('spy'); }, 'bulletList paragraph'],
  ['a heading', (p) => p.keyboard.type('## spy'), 'heading'],
  ['a code block', (p) => p.keyboard.type('``` spy'), 'codeBlock'],
  ['three pasted lines', (p) => paste(p, 'text/plain', 'spy\n\nspy\n\nspy'), 'paragraph paragraph paragraph'],
  ['a pasted heading, list and table', (p) => paste(p, 'text/html', '<h2>spy</h2><ul><li>spy</li></ul><table><tr><td>spy</td></tr></table>'), 'heading bulletList table'],
]) {
  test(`${name} in a secret block stay in it`, { skip }, async (t) => {
    const p = await mount(t, [{ type: 'paragraph', content: [{ type: 'text', text: 'Open' }] }, LINE]);
    await p.click('.chronicle-secret-block p');
    await write(p);
    const { open, block } = await split(p);
    assert.equal(open, 'Open');
    assert.equal(block.length, 1);
    assert.equal(block[0].content.map((n) => n.type).join(' '), kinds);
    assert.match(words(block[0]), /spy/);
  });
}

test('the NPC profile opens with its notes in the block, and it reads back from HTML', { skip }, async (t) => {
  const p = await mount(t, NPC.content);
  const { open, block } = await split(p);
  assert.doesNotMatch(open, /DM Notes/);
  assert.equal(words(block[0]).trim(), 'DM Notes');
  const again = await p.evaluate(() => {
    const e = el.querySelector('.ProseMirror').editor;
    const html = e.getHTML(), before = JSON.stringify(e.getJSON());
    e.commands.setContent(html);
    return { html, same: JSON.stringify(e.getJSON()) === before };
  });
  assert.match(again.html, /<span data-secret="true" class="chronicle-secret-block"><h2>DM Notes<\/h2>/);
  assert.ok(again.same, 'the saved HTML holds the same document');
});

test('Backspace takes away an empty block, and leaves one with words', { skip }, async (t) => {
  const p = await mount(t, [LINE]);
  await clickIn(p);
  const press = async (key, offset) => { await p.keyboard.press(key); await settled(p, offset); };
  await p.keyboard.type('a');
  await settled(p, 1);
  await press('Home', 0);
  await press('Backspace', 0);
  assert.equal(words((await split(p)).block[0]), 'a');
  await press('End', 1);
  await press('Backspace', 0);
  await press('Backspace', 0);
  await p.keyboard.type('Open');
  assert.deepEqual(await split(p), { open: 'Open', block: [] });
});

// Selecting from the text above into the block: each of these would take the
// block's edge away and leave what is left of it in the open.
const AROUND = [{ type: 'paragraph', content: [{ type: 'text', text: 'Public one' }] },
  { type: 'secretBlock', content: [{ type: 'paragraph', content: [{ type: 'text', text: 'Notes' }] }, { type: 'paragraph', content: [{ type: 'text', text: 'SPY secret' }] }] },
  { type: 'paragraph', content: [{ type: 'text', text: 'Public two' }] }];
async function select(p, from, to) {
  await p.focus('.ProseMirror');
  await p.evaluate(([from, to]) => {
    const e = el.querySelector('.ProseMirror').editor, at = (w, off) => { let r; e.state.doc.descendants((n, pos) => { if (n.isText && n.text.includes(w)) r = pos + n.text.indexOf(w) + off; }); return r; };
    e.commands.setTextSelection({ from: at(...from), to: at(...to) });
  }, [from, to]);
  await settled(p);
}
for (const [name, act] of [
  ['Backspace', (p) => p.keyboard.press('Backspace')],
  ['typing', (p) => p.keyboard.type('x')],
  ['Enter', (p) => p.keyboard.press('Enter')],
  ['a paste', (p) => paste(p, 'text/plain', 'x')],
  ['a cut', (p) => p.keyboard.press('Control+x')],
]) {
  test(`${name} over a selection that reaches into the block leaves it shut`, { skip }, async (t) => {
    const p = await mount(t, AROUND);
    await select(p, ['Public one', 7], ['SPY', 4]);
    await act(p);
    await p.waitForFunction(() => window.said.length);
    const { open, block } = await split(p);
    assert.equal(open, 'Public one Public two');
    assert.equal(block.map(words).join(), 'Notes SPY secret');
    assert.equal((await p.innerText('.ProseMirror')).replace(/\s+/g, ' ').trim(), 'Public one Notes SPY secret Public two', 'the screen shows the same');
    assert.match(await p.evaluate(() => window.said.join()), /only the DM sees/);
  });
}

test('a selection that takes the whole block, or none of its words with it, still works', { skip }, async (t) => {
  const p = await mount(t, AROUND);
  await select(p, ['Public one', 7], ['SPY', 10]);
  await p.keyboard.press('Backspace');
  assert.equal((await split(p)).open, 'Public Public two');
  await p.keyboard.press('Control+z');
  assert.equal((await split(p)).block.map(words).join(), 'Notes SPY secret');
  await select(p, ['Public one', 7], ['Public two', 7]);
  await p.keyboard.press('Backspace');
  assert.deepEqual(await split(p), { open: 'Public two', block: [] });
  await p.keyboard.press('Control+z');
  await select(p, ['SPY', 4], ['Public two', 7]);
  await p.keyboard.press('Backspace');
  const { open, block } = await split(p);
  assert.doesNotMatch(open, /SPY|secret|Notes/);
  assert.match(words(block[0]), /Notes SPY/);
  await p.keyboard.press('Control+a');
  await p.keyboard.type('Open');
  assert.deepEqual(await split(p), { open: 'Open', block: [] });
  assert.equal(await p.evaluate(() => window.said.length), 0);
});

test('the arrow keys lead out below a block that ends the page', { skip }, async (t) => {
  const p = await mount(t, [LINE]);
  await clickIn(p);
  await p.keyboard.type('spy');
  await settled(p, 3);
  await p.keyboard.press('ArrowDown');
  await settled(p, 0);
  await p.keyboard.type('Open');
  const { open, block } = await split(p);
  assert.equal(open, 'Open');
  assert.equal(words(block[0]), 'spy');
});

test('a recap, which every member reads, gets a template without its secrets', { skip }, async (t) => {
  const p = await mount(t, [{ type: 'paragraph' }], { local: true, secrets: false });
  await p.evaluate(() => { Chronicle.SlashCommands = { addCommand(c) { window.slash = c; } }; });
  await p.addScriptTag({ content: readFileSync(join(root, 'static/js/template_picker.js'), 'utf8') });
  const said = await p.evaluate(async (json) => {
    Chronicle.apiFetch = () => Promise.resolve({ ok: true, json: () => Promise.resolve([{ id: 1, name: 'NPC Profile', content_json: json }]) });
    el.dataset.campaignId = 'c1';
    const editor = el.querySelector('.ProseMirror').editor;
    window.slash.customHandler(editor);
    return new Promise((done) => setTimeout(() => {
      const row = document.querySelector('[role="option"]');
      if (row) row.dispatchEvent(new MouseEvent('mousedown', { bubbles: true, cancelable: true }));
      setTimeout(() => done(window.said.join()), 50);
    }, 100));
  }, JSON.stringify(NPC));
  assert.match(said, /inserted/);
  const text = (await doc(p)).map(words).join(' ');
  assert.match(text, /Connections/);
  assert.doesNotMatch(text, /DM Notes/);
});
