// ask_here_browser.test.mjs — how Chronicle asks instead of the browser's
// confirm and prompt pop-ups: the card at the button (askHere, askName,
// askFirst in static/js/theme.js), undo instead of asking (holdForUndo in
// static/js/notifications.js), and how an hx-confirm question is split into
// its parts (confirmParts in static/js/boot.js).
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
const read = (f) => readFileSync(join(root, f), 'utf8');
const THEME = read('static/js/theme.js');
const ASK_JS = THEME.slice(THEME.indexOf('/**\n * Asking at the button'));
const NOTIFY_JS = read('static/js/notifications.js');
const BOOT = read('static/js/boot.js');

// confirmParts runs on its own: it is a plain function inside boot.js.
const partsSrc = BOOT.slice(BOOT.indexOf('  function confirmParts('));
const confirmParts = new Function(partsSrc.slice(0, partsSrc.indexOf('\n  }\n') + 4) + '; return confirmParts;')();

test('an hx-confirm question splits into the question, what goes and the button', () => {
  assert.deepEqual(confirmParts('Revoke this API key? This cannot be undone.', 'Revoke'),
    { ask: 'Revoke this API key?', detail: 'This cannot be undone.', yes: 'Revoke', danger: true });
  assert.deepEqual(confirmParts('Approve Draw Steel?', '  Approve\n '),
    { ask: 'Approve Draw Steel?', detail: '', yes: 'Approve', danger: false });
  // A long button text (an icon row with a sentence) gives a plain label.
  const long = confirmParts('Delete this event? This action cannot be undone.', 'Delete this event from every calendar it is on');
  assert.equal(long.yes, 'Yes, go ahead');
  assert.equal(long.danger, true);
  assert.equal(confirmParts('Open downtime?', '').yes, 'Go ahead');
});

const CSS = ':root{--dur-standard:200ms;--ease-out:ease}' +
  read('static/css/input.css').split('\n').filter((l) => l.includes('ask-here')).join('\n');

async function page(t) {
  const browser = await pw.chromium.launch({ executablePath: chromePath, args: ['--no-sandbox'] });
  t.after(() => browser.close());
  const p = await browser.newPage({ viewport: { width: 800, height: 600 } });
  const errors = [];
  p.on('pageerror', (e) => errors.push(e.message));
  p.on('dialog', (d) => { errors.push('native ' + d.type()); d.dismiss(); });
  t.after(() => assert.deepEqual(errors, []));
  await p.clock.install();
  await p.setContent('<!doctype html><html><head><style>' + CSS + '</style></head><body>' +
    '<ul><li id="jot">Grey Chapel</li></ul><button id="del" style="margin:40px 0 0 600px">Delete</button>' +
    '<button id="other">Other</button></body></html>');
  await p.addScriptTag({ content: NOTIFY_JS });
  await p.addScriptTag({ content: ASK_JS });
  return p;
}

test('askHere: a card at the button, Keep focused, Escape keeps', { skip }, async (t) => {
  const p = await page(t);
  await p.evaluate(() => {
    window.log = [];
    document.getElementById('del').addEventListener('click', (e) => Chronicle.askHere(e.currentTarget, {
      ask: 'Delete “Saltreach”?', detail: 'This can’t be undone.', yes: 'Delete the calendar',
      onYes: () => log.push('yes'), onKeep: () => log.push('keep')
    }));
  });
  await p.click('#del');
  const card = await p.evaluate(() => {
    const c = document.querySelector('.ask-here');
    const b = document.getElementById('del').getBoundingClientRect(), r = c.getBoundingClientRect();
    return { role: c.getAttribute('role'), q: c.querySelector('b').textContent, detail: c.querySelector('span').textContent,
      buttons: [...c.querySelectorAll('button')].map((x) => [x.textContent, x.className]),
      focus: document.activeElement.textContent, under: r.top >= b.bottom, onScreen: r.left >= 8 && r.right <= innerWidth - 8 };
  });
  assert.deepEqual(card, { role: 'alertdialog', q: 'Delete “Saltreach”?', detail: 'This can’t be undone.',
    buttons: [['Keep', 'btn-secondary btn-sm'], ['Delete the calendar', 'btn-danger btn-sm']],
    focus: 'Keep', under: true, onScreen: true });
  await p.keyboard.press('Escape');
  assert.deepEqual(await p.evaluate(() => [log, document.activeElement.id]), [['keep'], 'del']);
  await p.clock.runFor(200);
  assert.equal(await p.locator('.ask-here').count(), 0);

  // Enter on the focused Keep never deletes; the red button does.
  await p.click('#del');
  await p.keyboard.press('Enter');
  await p.click('#del');
  await p.click('.ask-here .btn-danger');
  // A press outside keeps.
  await p.click('#del');
  await p.clock.runFor(10);
  await p.click('#other');
  assert.deepEqual(await p.evaluate(() => log), ['keep', 'keep', 'yes', 'keep']);
});

test('askName: Enter saves the trimmed name, an empty one is not saved, Escape cancels', { skip }, async (t) => {
  const p = await page(t);
  await p.evaluate(() => {
    window.names = [];
    document.getElementById('del').addEventListener('click', (e) => Chronicle.askName(e.currentTarget, {
      ask: 'Rename this post', value: 'Old name', yes: 'Rename', onSave: (v) => names.push(v)
    }));
  });
  await p.click('#del');
  assert.equal(await p.evaluate(() => document.activeElement.value), 'Old name');
  await p.keyboard.type('   ');
  await p.keyboard.press('Enter');
  assert.equal(await p.locator('.ask-here').count(), 1, 'an empty name keeps the card out');
  await p.keyboard.type('  Letters to Mira ');
  await p.keyboard.press('Enter');
  await p.click('#del');
  await p.keyboard.press('Escape');
  assert.deepEqual(await p.evaluate(() => names), ['Letters to Mira']);
});

test('askName: a phone keyboard opening (resize, scroll) keeps the half-typed name', { skip }, async (t) => {
  const p = await page(t);
  await p.evaluate(() => {
    window.names = [];
    document.getElementById('del').addEventListener('click', (e) => Chronicle.askName(e.currentTarget, {
      ask: 'Name this filter', yes: 'Save', onSave: (v) => names.push(v)
    }));
  });
  await p.click('#del');
  await p.clock.runFor(10);
  await p.keyboard.type('Coast');
  await p.evaluate(() => { window.dispatchEvent(new Event('resize')); window.dispatchEvent(new Event('scroll')); });
  assert.equal(await p.locator('.ask-here').count(), 1, 'the card stays while its field is typed in');
  await p.keyboard.type(' roads');
  await p.keyboard.press('Enter');
  assert.deepEqual(await p.evaluate(() => names), ['Coast roads']);
  // A plain question with no field still steps aside when the page moves.
  await p.evaluate(() => document.getElementById('other').addEventListener('click', (e) => Chronicle.askHere(e.currentTarget, { ask: 'Delete?', yes: 'Delete' })));
  await p.click('#other');
  await p.clock.runFor(10);
  assert.equal(await p.locator('.ask-here.is-on').count(), 1);
  await p.evaluate(() => window.dispatchEvent(new Event('resize')));
  assert.equal(await p.locator('.ask-here.is-on').count(), 0, 'a question without a field closes as Keep');
});

test('askFirst resolves with the answer, at the control just pressed', { skip }, async (t) => {
  const p = await page(t);
  await p.evaluate(() => {
    window.answers = [];
    document.getElementById('del').addEventListener('click', async () => {
      answers.push(await Chronicle.askFirst(null, { ask: 'Cover every hex again?', yes: 'Cover them' }));
    });
  });
  await p.click('#del');
  await p.click('.ask-here .btn-danger');
  await p.click('#del');
  await p.click('.ask-here .btn-secondary');
  assert.deepEqual(await p.evaluate(() => answers), [true, false]);
});

test('holdForUndo: gone at once, sent after eight seconds, Undo sends nothing', { skip }, async (t) => {
  const p = await page(t);
  // The installed clock still flows with real time; paused, only runFor moves
  // it, so a slow runner can't push the eight seconds past the 7.9s check.
  await p.clock.pauseAt(Date.now() + 1000);
  await p.evaluate(() => {
    window.sent = [];
    window.hold = () => Chronicle.holdForUndo({
      message: 'Jot “Grey Chapel” deleted',
      hide: () => { document.getElementById('jot').hidden = true; },
      restore: () => { document.getElementById('jot').hidden = false; },
      commit: (leaving) => sent.push(leaving)
    });
  });
  await p.evaluate(() => hold());
  assert.equal(await p.evaluate(() => document.getElementById('jot').hidden), true);
  assert.match(await p.locator('body').innerText(), /Jot “Grey Chapel” deleted\s*Undo/);
  await p.clock.runFor(7900);
  assert.deepEqual(await p.evaluate(() => sent), []);
  await p.clock.runFor(200);
  assert.deepEqual(await p.evaluate(() => sent), [false]);

  // Two at once each keep their own Undo.
  await p.evaluate(() => { document.getElementById('jot').hidden = false; hold(); hold(); });
  assert.equal(await p.locator('button', { hasText: 'Undo' }).count() >= 2, true);
  await p.locator('button', { hasText: 'Undo' }).last().click();
  await p.locator('button', { hasText: 'Undo' }).nth(-2).click();
  await p.clock.runFor(9000);
  assert.deepEqual(await p.evaluate(() => [sent, document.getElementById('jot').hidden]), [[false], false]);

  // Leaving the page sends what is held, at once.
  await p.evaluate(() => { hold(); window.dispatchEvent(new Event('pagehide')); });
  assert.deepEqual(await p.evaluate(() => sent), [false, true]);
  await p.clock.runFor(9000);
  assert.deepEqual(await p.evaluate(() => sent), [false, true]);
});

test('a card with no button, or a too-tall one, still opens on screen', { skip }, async (t) => {
  const p = await page(t);
  const box = () => p.evaluate(() => {
    const r = document.querySelector('.ask-here').getBoundingClientRect();
    return r.top >= 8 && r.bottom <= innerHeight - 8 && r.left >= 8 && r.right <= innerWidth - 8;
  });
  await p.evaluate(() => { window.got = []; Chronicle.askHere(null, { ask: 'Delete the group?', onYes: () => got.push('yes') }); });
  assert.equal(await box(), true);
  await p.click('.ask-here .btn-danger');
  assert.deepEqual(await p.evaluate(() => got), ['yes']);
  await p.evaluate(() => {
    const tall = document.createElement('div');
    tall.style.cssText = 'height:2000px';
    document.body.prepend(tall);
    Chronicle.askHere(tall, { ask: 'Switch role and leave your changes?' });
  });
  assert.equal(await box(), true);
});
