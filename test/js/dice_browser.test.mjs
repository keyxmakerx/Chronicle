// dice_browser.test.mjs — Chronicle.dice in a real Chromium, loaded the way
// the layout does it: boot.js's stub fetches dice.js on the first roll, the
// engine, three.js and cannon-es load from the URLs the layout lists, and a
// set or crit file is fetched only when a roll needs it. A throw draws over
// the page and resolves with the decided values once the dice land; a press
// skips to the result and a second press clears it; Calm and Off resolve at
// once; and every set throws without an error. The crits play in
// dice_crits_succ_browser.test.mjs and dice_crits_fail_browser.test.mjs.
//
// Needs playwright-core and a Chromium (see _browser_env.mjs); skips locally,
// and fails under CI, when either is missing.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { existsSync } from 'node:fs';
import { skip, SIZE, page, enginePage } from './_dice_page.mjs';

test('dice.js is fetched on the first roll, not with the page', { skip }, async (t) => {
  const p = await page(t, 'off');
  const before = await p.evaluate(() => !!document.querySelector('script[src*="dice.js"]'));
  const res = await p.evaluate(() => Chronicle.dice.roll([{ label: 'd20', dice: [{ sides: 20 }] }], { results: [[17]] }));
  const after = await p.evaluate(() => document.querySelectorAll('script[src*="dice.js"]').length);
  assert.equal(before, false);
  assert.deepEqual(res, [{ label: 'd20', values: [17], crits: [null] }]);
  assert.equal(after, 1);
});

const GROUPS = [{ label: 'Power roll', dice: [{ sides: 10 }, { sides: 10 }] }, { label: 'Damage', dice: [{ sides: 6 }, { sides: 12 }, { sides: 4 }] }];
const RESULTS = [[9, 10], [6, 11, 3]];

test('a throw draws, lands on the decided values, then clears away', { skip }, async (t) => {
  const p = await page(t, null);
  const out = await p.evaluate(async ({ GROUPS, RESULTS }) => {
    const at = performance.now();
    const seen = { canvas: false, settled: [], ended: 0 };
    const watch = new MutationObserver(() => { if (document.querySelector('canvas.chronicle-dice')) seen.canvas = true; });
    watch.observe(document.body, { childList: true });
    const res = await Chronicle.dice.roll(GROUPS, {
      results: RESULTS, from: document.getElementById('roll'),
      onSettle: (pts) => seen.settled.push(pts), onEnd: () => { seen.ended++; seen.endedWithCanvas = !!document.querySelector('canvas.chronicle-dice'); }
    });
    seen.took = performance.now() - at;
    await new Promise((r) => { const w = () => (seen.ended ? r() : setTimeout(w, 100)); w(); });
    return { res, seen };
  }, { GROUPS, RESULTS });
  assert.deepEqual(out.res, [{ label: 'Power roll', values: [9, 10], crits: [null, null] }, { label: 'Damage', values: [6, 11, 3], crits: [null, null, null] }]);
  assert.ok(out.seen.canvas, 'the dice were drawn over the page');
  assert.ok(out.seen.took > 300, `the promise waited for the dice to land (${Math.round(out.seen.took)}ms)`);
  assert.equal(out.seen.settled.length, 1, 'onSettle fires once');
  assert.equal(out.seen.settled[0].length, 5, 'with a resting place for each die');
  out.seen.settled[0].forEach((pt) => assert.ok(pt.x > 0 && pt.x < SIZE.width && pt.y > 56 && pt.y < SIZE.height, `${JSON.stringify(pt)} is on the page, below the top bar`));
  assert.equal(out.seen.ended, 1, 'onEnd fires once');
  assert.equal(out.seen.endedWithCanvas, false, 'onEnd waits until the dice are gone');
  await p.waitForFunction(() => document.getElementById('chronicle-dice-live')?.textContent === 'Power roll: 9, 10. Damage: 6, 11, 3');
});

test('a set or crit file is fetched only when a roll needs it', { skip }, async (t) => {
  const p = await page(t, null);
  const res = await p.evaluate(() => Chronicle.dice.roll([{ label: 'Attack', dice: [{ sides: 20, set: 'cage', colour: 'iron' }] }], { results: [[20]], succ: 'godlight' }));
  assert.deepEqual(res, [{ label: 'Attack', values: [20], crits: ['succ'] }]);
  const dice = p.fetched.filter((f) => f.startsWith('/static/js/dice/')).sort();
  // The table's crit fail comes too, since an other-kind echo plays it, and with the two crits only
  // their own painted pictures.
  assert.deepEqual(dice, ['/static/js/dice/crits/godlight.js', '/static/js/dice/crits/kit.js', '/static/js/dice/crits/rift.js', '/static/js/dice/engine.js', '/static/js/dice/sets/cage.js',
    '/static/js/dice/tex/grim/cracks.webp', '/static/js/dice/tex/grim/rays.webp', '/static/js/dice/tex/grim/smoke.webp']);
  await p.waitForFunction(() => !document.querySelector('canvas.chronicle-dice'), null, { timeout: 120000 });
});

test('a new roll replaces one still on the table', { skip }, async (t) => {
  const p = await page(t, null);
  await p.evaluate(() => {
    window.__a = { ended: 0 };
    window.__ra = Chronicle.dice.roll([{ label: 'a', dice: [{ sides: 20 }] }], { results: [[1]], onEnd: () => window.__a.ended++ });
  });
  await p.waitForSelector('canvas.chronicle-dice', { state: 'attached', timeout: 30000 });
  const out = await p.evaluate(async () => {
    let most = 1;
    const mo = new MutationObserver(() => { most = Math.max(most, document.querySelectorAll('canvas.chronicle-dice').length); });
    mo.observe(document.body, { childList: true });
    const b = await Chronicle.dice.roll([{ label: 'b', dice: [{ sides: 8 }] }], { results: [[8]] });
    return { a: await window.__ra, b, most, aEnded: window.__a.ended };
  });
  assert.deepEqual(out.a, [{ label: 'a', values: [1], crits: ['fail'] }]);
  assert.deepEqual(out.b, [{ label: 'b', values: [8], crits: [null] }]);
  assert.equal(out.most, 1, 'the old table goes before the new one is drawn');
  assert.equal(out.aEnded, 1, 'the replaced roll ends');
  await p.waitForFunction(() => document.querySelectorAll('canvas.chronicle-dice').length === 0, null, { timeout: 120000 });
});

test('a throw whose files are late goes on without its dice', { skip }, async (t) => {
  const p = await page(t, null);
  p.delay['/static/vendor/three-dice.min.js'] = 8000;
  const out = await p.evaluate(async () => {
    const at = performance.now(), seen = { settled: [], ended: 0 };
    const res = await Chronicle.dice.roll([{ label: 'x', dice: [{ sides: 6 }] }], {
      results: [[4]], onSettle: (pts) => seen.settled.push(pts), onEnd: () => seen.ended++
    });
    seen.took = performance.now() - at;
    // Past the moment the library arrives: the late roll must not be thrown then.
    await new Promise((r) => setTimeout(r, 7000));
    seen.canvas = document.querySelectorAll('canvas.chronicle-dice').length;
    return { res, seen };
  });
  assert.deepEqual(out.res, [{ label: 'x', values: [4], crits: [null] }]);
  assert.ok(out.seen.took > 3500 && out.seen.took < 6000, `the roll waited about 4s (${Math.round(out.seen.took)}ms)`);
  assert.deepEqual(out.seen.settled, [[]]);
  assert.equal(out.seen.ended, 1);
  assert.equal(out.seen.canvas, 0);
});

test('stop() before the files arrive means those dice are never thrown', { skip }, async (t) => {
  const p = await page(t, null);
  p.delay['/static/js/dice.js'] = 800;
  const out = await p.evaluate(async () => {
    let drawn = false, ended = 0;
    const mo = new MutationObserver(() => { if (document.querySelector('canvas.chronicle-dice')) drawn = true; });
    mo.observe(document.body, { childList: true });
    const r = Chronicle.dice.roll([{ label: 'x', dice: [{ sides: 12 }] }], { results: [[7]], onEnd: () => ended++ });
    setTimeout(() => Chronicle.dice.stop(), 200);
    const res = await r;
    await new Promise((w) => setTimeout(w, 3000));
    return { res, drawn, ended };
  });
  assert.deepEqual(out.res, [{ label: 'x', values: [7], crits: [null] }]);
  assert.equal(out.drawn, false);
  assert.equal(out.ended, 1);
});

test('a press skips to the result, which stays until a second press', { skip }, async (t) => {
  const p = await page(t, null);
  await p.evaluate(() => {
    window.__settled = 0;
    window.__roll = Chronicle.dice.roll([{ label: 'x', dice: [{ sides: 20 }, { sides: 20 }] }], { results: [[20, 7]], onSettle: () => { window.__settled = performance.now(); } });
  });
  await p.waitForSelector('canvas.chronicle-dice', { state: 'attached', timeout: 30000 });
  const pressed = await p.evaluate(() => performance.now());
  await p.mouse.click(600, 400);
  await p.waitForFunction(() => window.__settled > 0, null, { timeout: 10000 });
  const settledAfter = await p.evaluate((at) => window.__settled - at, pressed);
  assert.ok(settledAfter < 1500, `the dice land at once on a press (${Math.round(settledAfter)}ms)`);
  // Skipped dice stay with their numbers lit, longer than an unskipped rest.
  await new Promise((r) => setTimeout(r, 2000));
  assert.equal(await p.evaluate(() => !!document.querySelector('canvas.chronicle-dice')), true, 'still on the page 2s later');
  await p.mouse.click(600, 400);
  await p.waitForFunction(() => !document.querySelector('canvas.chronicle-dice'), null, { timeout: 2000 });
});

test('a press on a link or a control carries on and leaves the dice rolling', { skip }, async (t) => {
  const p = await page(t, null);
  await p.evaluate(() => {
    const a = document.createElement('a');
    a.id = 'away'; a.href = '#elsewhere'; a.textContent = 'Another page';
    a.style.cssText = 'position:absolute;left:40px;top:80px';
    document.body.appendChild(a);
    window.__settled = 0;
    window.__roll = Chronicle.dice.roll([{ label: 'x', dice: [{ sides: 20 }, { sides: 20 }] }], { results: [[20, 7]], onSettle: () => { window.__settled = performance.now(); } });
  });
  // The press listeners arm a moment after the throw starts.
  await p.waitForFunction(() => !!document.body._chronicleDice, null, { timeout: 30000 });
  await new Promise((r) => setTimeout(r, 50));
  // Following a link (to another page, in place), pressing a button, and keys that move or type.
  await p.click('#away');
  await p.click('#roll');
  await p.keyboard.press('Tab');
  const pressed = await p.evaluate(() => ({ at: performance.now(), settled: window.__settled }));
  assert.equal(pressed.settled, 0, 'still rolling after the presses');
  await p.evaluate(() => window.__roll);
});

test('Escape on the page skips the dice like a press', { skip }, async (t) => {
  const p = await page(t, null);
  await p.evaluate(() => {
    window.__settled = 0;
    window.__roll = Chronicle.dice.roll([{ label: 'x', dice: [{ sides: 20 }] }], { results: [[12]], onSettle: () => { window.__settled = performance.now(); } });
  });
  await p.waitForFunction(() => !!document.body._chronicleDice, null, { timeout: 30000 });
  await new Promise((r) => setTimeout(r, 50));
  const pressed = await p.evaluate(() => performance.now());
  await p.keyboard.press('Escape');
  await p.waitForFunction(() => window.__settled > 0, null, { timeout: 10000 });
  const settledAfter = await p.evaluate((at) => window.__settled - at, pressed);
  assert.ok(settledAfter < 1500, `Escape lands the dice at once (${Math.round(settledAfter)}ms)`);
});

test('the catalogue lists every set, colour and crit with the defaults', { skip }, async (t) => {
  const p = await page(t, 'off');
  const c = await p.evaluate(() => Chronicle.dice.catalogue());
  assert.deepEqual(c.sets.map((s) => s.key), ['jewelled', 'confetti', 'acrylic', 'cage', 'heartlight', 'gothic', 'obsidian', 'moonstone', 'oak', 'nebula', 'bone', 'scale',
    'damascus', 'cloisonne', 'kintsugi', 'leather', 'runestone', 'arcana', 'relic', 'agate', 'neon', 'amber', 'botanical', 'clockwork',
    'dichroic', 'machined', 'opal', 'liquidcore', 'rutile', 'gem', 'stones', 'spellglass', 'singularity', 'vampire']);
  for (const s of c.sets) {
    assert.ok(s.name && s.show && s.showWhat, `${s.key} has a name and a show`);
    assert.ok(s.colours.length >= 3, `${s.key} has colours`);
    for (const col of s.colours) assert.ok(col.key && col.name && /^#[0-9a-f]{6}$/i.test(col.swatch[0]) && /^#[0-9a-f]{6}$/i.test(col.glow), `${s.key}/${col.key}`);
  }
  assert.deepEqual(c.crits.succ.map((x) => x.key), ['godlight', 'dragoneye', 'seal', 'feybloom', 'goldhoard', 'thunder', 'constellation', 'geode', 'halo', 'wyrm', 'anvil', 'hawking', 'whitehole', 'bloodcrown', 'bleeding', 'armillary', 'runeheart']);
  assert.deepEqual(c.crits.fail.map((x) => x.key), ['rot', 'pit', 'rift', 'wilt', 'brokentable', 'void', 'chains', 'candles', 'voidhunger', 'silk', 'maelstrom', 'holeout', 'coffin', 'nightcloak', 'gorgon', 'bloodeyes', 'wardbreak', 'misfire']);
  for (const x of c.crits.succ.concat(c.crits.fail)) {
    assert.ok(x.name && x.what && x.echoWhat, x.key);
    // The Dice tab's shelf shows every crit as its still.
    const still = new URL(x.still);
    assert.equal(still.pathname, '/static/js/dice/tex/stills/' + x.key + '.webp');
    assert.ok(existsSync(new URL('../..' + still.pathname, import.meta.url)), `${x.key} has a still`);
  }
  assert.deepEqual(c.defaults, { set: 'jewelled', colour: 'onyx', succ: 'godlight', fail: 'rift', quality: 'auto' });
});

test('an advantage roll plays its duel, and a skipped one leaves both dice flat', { skip, timeout: 300000 }, async (t) => {
  const p = await enginePage(t);
  const out = await p.evaluate(async () => {
    await E.loadDuel();
    const tipOf = (d) => Math.acos(Math.min(1, E.landedFace(d, d.group.quaternion).dot)) * 180 / Math.PI;
    const dice = [{ sides: 20, kind: 'jewelled', value: 15, counts: true }, { sides: 20, kind: 'jewelled', value: 7 }], duel = { win: 0, lose: 1 };
    const full = await E.roll({ dice, duel, quality: { mode: 'basic' }, hold: 0 });
    const b = E.roll({ dice, duel, quality: { mode: 'basic' }, skippable: true });
    for (let n = 0; n < 900 && !document.querySelector('[data-dice-title]'); n++) await new Promise((r) => setTimeout(r, 50));
    const title = (document.querySelector('[data-dice-title]') || {}).textContent, on = document.body._chronicleDice.st;
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }));
    await new Promise((r) => setTimeout(r, 1000));
    const tips = on.dice.map(tipOf);
    E.stop();
    await b;
    return { duel: full.duel, values: full.values, crit: full.crit, title, tips, listed: E.CRIT_KEYS.succ.includes('duel') };
  });
  assert.equal(out.duel, true);
  assert.deepEqual(out.values, [15, 7]);
  assert.equal(out.crit, null);
  assert.match(out.title, /ADVANTAGE/);
  assert.ok(Math.max(...out.tips) < 12, `the dice lie flat: ${out.tips}`);
  assert.equal(out.listed, false, 'nobody can pick it');
});

test('a cut gem draws in HD with light bending through it, and in Basic as glass', { skip, timeout: 300000 }, async (t) => {
  const p = await enginePage(t);
  const out = await p.evaluate(async () => {
    const hd = await E.portrait({ kind: 'gem', colour: 'peridot', value: 20, px: 96 });
    const dice = [{ sides: 20, kind: 'gem', colour: 'sapphire', value: 7 }, { sides: 6, kind: 'gem', colour: 'ruby', value: 2 }];
    const thrown = [];
    for (const mode of ['hd', 'basic']) thrown.push(await E.roll({ dice, quality: { mode }, hold: 0 }));
    return { hd: hd.slice(0, 22), thrown };
  });
  assert.equal(out.hd, 'data:image/png;base64,');
  out.thrown.forEach((r) => { assert.equal(r.drawn, true); assert.deepEqual(r.values, [7, 2]); });
});

test('every painted stone and every spell in glass draws, in HD and in Basic', { skip, timeout: 300000 }, async (t) => {
  const p = await enginePage(t);
  const out = await p.evaluate(async () => {
    const kinds = ['stones', 'spellglass'], sides = [4, 6, 8, 10, 100, 12, 20], thrown = [], stills = [];
    for (const kind of kinds) {
      const colours = E.kindOf(kind).colours.map((c) => c.key);
      for (const colour of colours) stills.push(await E.portrait({ kind, colour, value: 20, px: 48 }));
      thrown.push(await E.roll({ dice: colours.map((colour, i) => ({ sides: sides[i % 7], kind, colour, value: sides[i % 7] === 100 ? 30 : 2 })), quality: { mode: 'basic' }, still: true, hold: 0 }));
    }
    return { stills, thrown: thrown.map((r) => r.drawn) };
  });
  assert.equal(out.stills.length, 30);
  assert.equal(new Set(out.stills).size, 30, 'no two looks draw the same die');
  assert.deepEqual(out.thrown, [true, true]);
});

test('a stone waits for its picture, and only for its own', { skip }, async (t) => {
  const p = await page(t, null);
  await p.evaluate(async () => {
    window.E = await import('/static/js/dice/engine.js');
    E.configure({ three: '/static/vendor/three-dice.min.js', cannon: '/static/vendor/cannon-es.js' });
  });
  p.delay['/static/js/dice/tex/stone/lava.webp'] = 600;
  const ms = await p.evaluate(async () => { await E.libs(); await E.loadSets(['stones']); const at = performance.now(); await E.loadSets(['stones'], [{ kind: 'stones', colour: 'lava' }]); return performance.now() - at; });
  assert.ok(ms > 500, `waited for the picture (${Math.round(ms)}ms)`);
  assert.deepEqual(p.fetched.filter((f) => f.includes('/tex/')), ['/static/js/dice/tex/stone/lava.webp']);
});

test('a picture that never comes leaves a plain stone, and is not kept as a portrait', { skip, timeout: 60000 }, async (t) => {
  const p = await enginePage(t);
  p.delay['/static/js/dice/tex/stone/lava.webp'] = 8000;
  const out = await p.evaluate(async () => {
    await E.libs(); await E.loadSets(['stones']);
    const at = performance.now(), look = { kind: 'stones', colour: 'lava' };
    await E.loadSets(['stones'], [look]);
    const ms = performance.now() - at;
    const drawn = (await E.roll({ dice: [{ sides: 20, value: 20, ...look }], quality: { mode: 'basic' }, still: true, hold: 0 })).drawn;
    return { ms, drawn, portrait: await E.portrait({ ...look, px: 48 }).then(() => 'drawn', () => 'refused') };
  });
  assert.ok(out.ms < 3500, `gave up waiting (${Math.round(out.ms)}ms)`);
  assert.equal(out.drawn, true);
  assert.equal(out.portrait, 'refused');
});

test('what moves inside a die holds still in Calm, and never jumps when a roll is skipped', { skip, timeout: 120000 }, async (t) => {
  const p = await enginePage(t);
  const out = await p.evaluate(async () => {
    const seen = async (still) => {
      const steps = [], kind = E.kindOf('spellglass'), was = kind.build;
      kind.build = () => ({ parts: [], tick: (dt) => steps.push(dt) });
      const roll = E.roll({ dice: [{ sides: 20, kind: 'spellglass', colour: 'ember', value: 20 }], quality: { mode: 'basic' }, still });
      if (!still) { while (!steps.length) await new Promise(requestAnimationFrame); document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true })); }
      await roll; kind.build = was;
      return { n: steps.length, max: Math.max(...steps) };
    };
    return { calm: await seen(true), skipped: await seen(false) };
  });
  assert.equal(out.calm.n, 20, 'one moment, then nothing moves');
  assert.ok(out.skipped.max <= 0.05, `longest step ${out.skipped.max}`);
});

test('every setting holds a gem on every shape of die, in HD and in Basic', { skip, timeout: 300000 }, async (t) => {
  const p = await enginePage(t);
  const out = await p.evaluate(async () => {
    await E.loadSets(['gem']);
    const base = E.kindOf('gem'), kinds = ['prong', 'talon', 'crown', 'vcap', 'collet', 'pave', 'chain', 'strap', 'vine', 'wrap', 'druzy'];
    kinds.forEach((k) => E.registerSet(Object.assign({}, base, { key: 'gemset-' + k, setting: { kind: k } })));
    const sides = [4, 6, 8, 10, 100, 12, 20], thrown = [];
    for (const mode of ['hd', 'basic']) {
      thrown.push(await E.roll({ dice: kinds.map((k, i) => ({ sides: sides[i % 7], kind: 'gemset-' + k, colour: 'ruby', value: sides[i % 7] === 100 ? 30 : 2 })), quality: { mode }, hold: 0 }));
    }
    return { n: kinds.length, thrown };
  });
  out.thrown.forEach((r) => { assert.equal(r.drawn, true); assert.equal(r.values.length, out.n); });
});

test('every set throws and lights its number, on every shape of die', { skip, timeout: 300000 }, async (t) => {
  const p = await enginePage(t);
  // Twelve sets to a throw, so the dice have room to land; the shapes shift between throws.
  const res = await p.evaluate(async () => {
    const sides = [4, 6, 8, 10, 100, 12, 20], out = [];
    for (let from = 0; from < E.SET_KEYS.length; from += 12) {
      out.push(await E.roll({
        dice: E.SET_KEYS.slice(from, from + 12).map((kind, j) => { const n = sides[(from / 12 * 3 + j) % 7]; return { sides: n, kind, value: n === 100 ? 90 : 3 }; }),
        quality: { mode: 'basic' }, hold: 0
      }));
    }
    return { out, n: E.SET_KEYS.length };
  });
  assert.equal(res.out.length, Math.ceil(res.n / 12));
  res.out.forEach((r, i) => {
    assert.equal(r.drawn, true);
    assert.equal(r.values.length, Math.min(12, res.n - i * 12));
  });
});

test('the Vampire bats leave with their throw: a second throw, a skip, a stop and Calm', { skip, timeout: 600000 }, async (t) => {
  const p = await enginePage(t);
  const out = await p.evaluate(async () => {
    const host = document.createElement('div');
    host.style.cssText = 'position:fixed;left:0;top:0;width:480px;height:320px';
    document.body.appendChild(host);
    const bats = (st) => st.scene.children.filter((o) => o.name === 'bat').length;
    const throwDice = (values, extra) => E.roll(Object.assign({ host, quality: { mode: 'basic' }, hold: 0,
      dice: values.map((value) => ({ sides: 20, kind: 'vampire', value })) }, extra));
    const flying = async () => {
      for (let n = 0; n < 2000; n++) {
        const st = host._chronicleDice && host._chronicleDice.st;
        if (st && bats(st)) return st;
        await new Promise(requestAnimationFrame);
      }
      throw new Error('no bats flew');
    };
    const at = (st) => st.dice.map((d) => d.group.position.toArray().concat(d.group.quaternion.toArray()).map((v) => v.toFixed(3)).join());
    // Every die is down (on the table, or leaning on another in this small box), shows its value and stays put.
    const rests = async (st, values) => {
      const before = at(st);
      await new Promise((r) => setTimeout(r, 300));
      return { still: at(st).join() === before.join(), down: st.dice.every((d) => d.group.position.y < d.rest + 2 * d.size),
        shown: st.dice.map((d) => d.faces[E.landedFace(d, d.group.quaternion).face].value).join() === values.join(), bats: bats(st), canvases: host.querySelectorAll('canvas').length };
    };
    const twelve = [20, 1, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12];

    const a = throwDice(twelve);
    const stA = await flying(), most = bats(stA);
    const b = throwDice([17], { keep: true });
    const first = { values: (await a).values, dead: !!stA.dead, bats: bats(stA), dice: stA.dice.length };
    const stB = await flying(), one = bats(stB);
    const second = { values: (await b).values, rest: await rests(stB, [17]) };

    const c = throwDice(twelve, { keep: true, skippable: true });
    const stC = await flying();
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }));
    const skipped = { values: (await c).values, rest: await rests(stC, twelve) };

    const d = throwDice(twelve);
    const stD = await flying();
    E.stop(host);
    const stopped = { values: (await d).values, bats: bats(stD), canvases: host.querySelectorAll('canvas').length };

    await throwDice([2, 19], { keep: true, still: true });
    const calm = { bats: bats(host._chronicleDice.st), slots: host._chronicleDice.st.scene.userData.vampCarried || 0 };
    E.stop(host);
    return { twelve, most, one, first, second, skipped, stopped, calm };
  });
  assert.ok(out.most >= 1 && out.most <= 5, `a few bats for twelve dice (${out.most})`);
  assert.ok(out.one >= 1 && out.one <= 3, `and for one die (${out.one})`);
  assert.deepEqual(out.first, { values: out.twelve, dead: true, bats: 0, dice: 0 }, 'the replaced throw takes its bats with it');
  const still = { still: true, down: true, shown: true, bats: 0, canvases: 1 };
  assert.deepEqual(out.second, { values: [17], rest: still });
  assert.deepEqual(out.skipped, { values: out.twelve, rest: still });
  assert.deepEqual(out.stopped, { values: out.twelve, bats: 0, canvases: 0 });
  assert.deepEqual(out.calm, { bats: 0, slots: 0 }, 'dice set down call no bats');
});

test('a d10 on its 10 or its 1 gets a small show of its own, and leaves nothing behind', { skip, timeout: 600000 }, async (t) => {
  const p = await enginePage(t);
  const out = await p.evaluate(async () => {
    const host = document.createElement('div');
    host.style.cssText = 'position:fixed;left:0;top:0;width:480px;height:320px';
    document.body.appendChild(host);
    const d10 = (values, extra) => values.map((value, i) => Object.assign({ sides: 10, kind: 'jewelled', value }, extra && extra[i]));
    const go = (dice, extra) => E.roll(Object.assign({ host, quality: { mode: 'basic' }, hold: 0, dice }, extra));
    const kinds = (res) => res.flourish.map((x) => x.i + ':' + x.kind).sort().join(' ');
    // A resting table holds as many things as one whose dice showed nothing special.
    const rest = (st, values) => ({
      shown: st.dice.map((d) => d.faces[E.landedFace(d, d.group.quaternion).face].value).join() === values.join(),
      upright: st.dice.every((d) => d.group.scale.x === 1 && d.group.scale.y === 1), things: st.scene.children.length });
    const plain = async (values) => { await go(d10(values), { keep: true }); const n = host._chronicleDice.st.scene.children.length; E.stop(host); return n; };
    const bare4 = await plain([3, 4, 3, 4]), bare3 = await plain([3, 4, 5]);

    // Only a d10's 10 and 1: not the percentile tens die's "10", not a d20's 1, not a crit die.
    const mixed = await go(d10([10, 3, 1, 7, 10, 1, 5]).concat([{ sides: 100, kind: 'jewelled', value: 10 }, { sides: 20, kind: 'jewelled', value: 1 }]));
    const many = await go(d10([10, 10, 10, 10, 10, 10, 1, 1, 1, 1, 1]));
    const off = await go(d10([10, 1]), { flourish: false });
    const calm = await go(d10([10, 1]), { still: true });
    const crit = await go(d10([10, 10], [{ crit: 'succ', counts: true }, { crit: 'succ' }]).concat(d10([1])), { succFx: 'godlight', failFx: 'rift' });

    // Played through with keep: the dice end at rest on their values with nothing else on the table.
    const kept = await go(d10([10, 1, 10, 1]), { keep: true });
    const played = rest(host._chronicleDice.st, [10, 1, 10, 1]);
    E.stop(host);
    // Skipped at once: the same.
    const sk = go(d10([10, 1, 1]), { keep: true, skippable: true });
    await new Promise((r) => setTimeout(r, 50));
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }));
    const skipped = { values: (await sk).values, rest: rest(host._chronicleDice.st, [10, 1, 1]) };
    E.stop(host);
    // Stopped mid-show: the table goes.
    const st = go(d10([10, 1]));
    for (let n = 0; n < 4000 && !(host._chronicleDice && host._chronicleDice.st.fx.length); n++) await new Promise(requestAnimationFrame);
    E.stop(host);
    await st;
    return { mixed: kinds(mixed), many: kinds(many), off: off.flourish.length, calm: calm.flourish.length, crit: { list: kinds(crit), grand: crit.grand },
      kept: kinds(kept), played, skipped, bare4, bare3, stopped: host.querySelectorAll('canvas').length };
  });
  assert.equal(out.mixed, '0:ten 2:one 4:ten 5:one');
  assert.equal(out.many.split(' ').filter((x) => x.endsWith('ten')).length, 4, 'at most four flourishes a throw');
  assert.equal(out.many.split(' ').filter((x) => x.endsWith('one')).length, 4, 'and four fumbles');
  assert.equal(out.off, 0, 'crit animations off plays none');
  assert.equal(out.calm, 0, 'Calm plays none');
  assert.ok(out.crit.list === '' || out.crit.list === '2:one', `the crit dice play only their crit (${out.crit.list})`);
  assert.equal(out.crit.grand >= 0 && out.crit.grand <= 1, true);
  assert.equal(out.kept, '0:ten 1:one 2:ten 3:one');
  assert.deepEqual(out.played, { shown: true, upright: true, things: out.bare4 });
  assert.deepEqual(out.skipped, { values: [10, 1, 1], rest: { shown: true, upright: true, things: out.bare3 } });
  assert.equal(out.stopped, 0);
});

for (const motion of ['calm', 'off']) {
  test(`${motion} motion resolves at once with the same values`, { skip }, async (t) => {
    const p = await page(t, motion);
    const out = await p.evaluate(async ({ GROUPS, RESULTS }) => {
      const res = await Chronicle.dice.roll(GROUPS, { results: RESULTS });
      return { res, drawnYet: !!document.querySelector('canvas.chronicle-dice') };
    }, { GROUPS, RESULTS });
    assert.deepEqual(out.res.map((r) => r.values), RESULTS);
    // Resolved before any dice were drawn: nothing waits on the drawing.
    assert.equal(out.drawnYet, false);
    if (motion === 'off') {
      await new Promise((r) => setTimeout(r, 300));
      assert.equal(await p.evaluate(() => document.querySelectorAll('canvas').length), 0, 'Off draws nothing');
    } else {
      // Calm still sets the dice down, without throwing them, and fades them in.
      await p.waitForSelector('canvas.chronicle-dice', { state: 'attached', timeout: 30000 });
    }
  });
}

test('a throw into a host lands inside it and, with keep, rests there until stop(host)', { skip }, async (t) => {
  const p = await page(t, null);
  const out = await p.evaluate(async () => {
    const host = document.createElement('div');
    host.style.cssText = 'position:relative;width:300px;height:240px';
    document.body.appendChild(host);
    const res = await Chronicle.dice.roll([{ label: 'd20', dice: [{ sides: 20 }] }], { results: [[13]], host, keep: true, skippable: false });
    await new Promise((r) => setTimeout(r, 4000));
    const inHost = !!host.querySelector('canvas.chronicle-dice'), overPage = !!document.querySelector('body > canvas.chronicle-dice');
    Chronicle.dice.stop(host);
    await new Promise((r) => setTimeout(r, 200));
    return { res, inHost, overPage, after: !!host.querySelector('canvas.chronicle-dice') };
  });
  assert.deepEqual(out.res, [{ label: 'd20', values: [13], crits: [null] }]);
  assert.equal(out.inHost, true, 'the die rests in the host after the throw');
  assert.equal(out.overPage, false, 'nothing is drawn over the page');
  assert.equal(out.after, false, 'stop(host) clears it');
});

test('a portrait is a still picture of the set\'s own die, drawn on one kept table', { skip, timeout: 120000 }, async (t) => {
  const p = await page(t, null);
  const out = await p.evaluate(async () => {
    // The page's stub loads dice.js on its first roll or catalogue; a picker always asks for the catalogue first.
    await Chronicle.dice.catalogue();
    const a = await Chronicle.dice.portrait({ set: 'jewelled', colour: 'onyx', px: 72 });
    const b = await Chronicle.dice.portrait({ set: 'oak', colour: '', value: 7, px: 72 });
    const again = await Chronicle.dice.portrait({ set: 'jewelled', colour: 'onyx', px: 72 });
    const size = await new Promise((r) => { const i = new Image(); i.onload = () => r([i.width, i.height]); i.src = a; });
    // How much of the picture is the die (not see-through), from its alpha.
    const cover = await new Promise((r) => { const i = new Image(); i.onload = () => { const c = document.createElement('canvas'); c.width = i.width; c.height = i.height; const g = c.getContext('2d'); g.drawImage(i, 0, 0); const d = g.getImageData(0, 0, c.width, c.height).data; let n = 0; for (let k = 3; k < d.length; k += 4) if (d[k] > 128) n++; r(n / (d.length / 4)); }; i.src = a; });
    return { png: /^data:image\/png/.test(a), differ: a !== b, cached: a === again, size, cover, tables: document.querySelectorAll('canvas.chronicle-dice').length };
  });
  assert.equal(out.png, true);
  assert.equal(out.differ, true, 'two sets give two pictures');
  assert.equal(out.cached, true, 'the same die is drawn once');
  assert.deepEqual(out.size, [72, 72]);
  assert.ok(out.cover > 0.3 && out.cover < 0.95, `the die fills the picture without spilling off it (${out.cover})`);
  assert.equal(out.tables, 1, 'one hidden table draws every portrait');
});

// A colour's tex names a picture the portrait waits for; a set that reads no picture still gets its portrait.
test('every colour of the Verdant cage gives a portrait', { skip, timeout: 120000 }, async (t) => {
  const p = await page(t, null);
  const out = await p.evaluate(async () => {
    const cat = await Chronicle.dice.catalogue();
    const colours = cat.sets.find((s) => s.key === 'cage').colours.map((c) => c.key);
    const shots = [];
    for (const colour of colours) shots.push(await Chronicle.dice.portrait({ set: 'cage', colour, px: 40 }).then((u) => u.slice(0, 22), (e) => String(e)));
    return { colours, shots };
  });
  assert.equal(out.colours.length, 5);
  out.shots.forEach((s, i) => assert.equal(s, 'data:image/png;base64,', `${out.colours[i]}: ${s}`));
});

test('a loose hole goes on the side of the die with room, never over the die beside it', { skip, timeout: 120000 }, async (t) => {
  const p = await enginePage(t);
  const out = await p.evaluate(async () => {
    const { roomBeside, T } = await import('/static/js/dice/crits/stage3d.js');
    const die = (x, z) => ({ size: 1, group: { position: new T.Vector3(x, 0.8, z) } });
    const near = (P, d) => Math.hypot(P.x - d.group.position.x, P.z - d.group.position.z) - d.size;
    const place = (me, others, hw, hh) => {
      const st = { dice: [me].concat(others), hw, hh, padTop: 0 };
      const P = roomBeside({ st, die: me, c: me.group.position, s: 1 }, 2.3, 1.1, 1.75);
      return { P, room: Math.min(...others.map((d) => near(P, d))), inside: Math.abs(P.x) <= hw - 1.75 * P.k + 1e-6 && Math.abs(P.z) <= hh - 1.75 * P.k + 1e-6, k: P.k };
    };
    // Two d10s side by side, the second lying toward the table's middle, where the hole used to go.
    const a = die(-3, 0), pair = place(a, [die(-0.9, 0.2)], 8, 5);
    // Hemmed in by a die on every side: no side is clear, so it shrinks into the widest gap.
    const b = die(-1, 0), wedged = place(b, [die(1.8, 0), die(-3.8, 0), die(-1, 2.8), die(-1, -2.8)], 8, 5);
    return { pair, wedged };
  });
  assert.ok(out.pair.room >= 1.75, `the hole keeps clear of the die beside it (room ${out.pair.room.toFixed(2)})`);
  assert.equal(out.pair.k, 1, 'with room to spare it keeps its full size');
  assert.ok(out.pair.inside, 'and stays on the board');
  assert.ok(out.wedged.inside, 'wedged, it still stays on the board');
  assert.ok(out.wedged.k < 1, `wedged, it shrinks (k ${out.wedged.k})`);
  assert.ok(out.wedged.room >= 1.75 * out.wedged.k - 1e-6, `to fit the room it has (room ${out.wedged.room.toFixed(2)}, k ${out.wedged.k.toFixed(2)})`);
});
