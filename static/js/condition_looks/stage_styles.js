// stage_styles.js: the hero's style on the Hero stage's Effects tab. "Your
// style" is a row of style tiles every ability follows; each ability below
// has Change, which folds open under its row with the look's shapes (for a
// look that has more than one) and that ability's own style. Only what the
// campaign offers is shown, and a pick the Director stopped offering is
// kept and said so.
//
// The stage plays the chosen ability's look from the hero to the other
// token, drawn by the Foundry module's own code (stage_play.js), with a
// caption and a replay icon. Where it can't be drawn (motion turned down, no
// WebGL2) the style's swatch stands on the target instead. stage_effects.js
// mounts this above the condition looks and shares the page's token_effects
// picks, so both save as one field.

import { STYLES, LOOKS, EVERY, STYLE_KEY, SHAPE_KEY, styleOf, shapeName, stylesFor, shapesFor, shapesOf, styleFor, shapeFor, campaignStyle, offered, doesOf } from './hero_styles.js';
import { player as stagePlayer, can as canPlay, playable } from './stage_play.js';

function esc(s) {
  return String(s == null ? '' : s).replace(/[&<>"']/g, (c) => '&#' + c.charCodeAt(0) + ';');
}

function motionLevel() {
  const m = document.documentElement.getAttribute('data-motion');
  if (m === 'off' || (window.matchMedia && matchMedia('(prefers-reduced-motion: reduce)').matches)) return 'off';
  return m === 'calm' ? 'calm' : 'full';
}

// The Fold: to the content's real height, pushing what follows down, 200ms
// out of the ease-out curve; closing is quicker, on ease-in. Calm fades in
// place; Off opens and closes at once.
const FOLD_IN = { duration: 200, easing: 'cubic-bezier(0.16, 1, 0.3, 1)' };
const FOLD_OUT = { duration: 160, easing: 'cubic-bezier(0.4, 0, 1, 1)' };
function foldOpen(el) {
  el.hidden = false;
  const m = motionLevel();
  if (m === 'off' || !el.animate) return;
  if (m === 'calm') { el.animate([{ opacity: 0 }, { opacity: 1 }], FOLD_IN); return; }
  el.animate([{ height: '0px', opacity: 0 }, { height: el.scrollHeight + 'px', opacity: 1 }], FOLD_IN);
}
function foldClose(el, done) {
  const m = motionLevel();
  const end = () => { el.hidden = true; if (done) done(); };
  if (m === 'off' || !el.animate) { end(); return; }
  const frames = m === 'calm' ? [{ opacity: 1 }, { opacity: 0 }] : [{ height: el.offsetHeight + 'px', opacity: 1 }, { height: '0px', opacity: 0 }];
  el.animate(frames, FOLD_OUT).onfinish = end;
}

const sw = (slug, cls) => '<span class="hsw' + (cls ? ' ' + cls : '') + '" style="--i:' + styleOf(slug).i + '" aria-hidden="true"></span>';

/**
 * @param {HTMLElement} host
 * @param {{who: string, abilities: {key: string, name: string, look: string}[], picks: object,
 *          campaign(): object, changed(): void, scene?: HTMLElement, foe?: HTMLElement,
 *          onStage(): void}} ctx
 * @returns {{render(): void, play(): void, stop(): void, leave(): void}} stop
 *   takes this off the stage; leave also closes an open fold
 */
export function mount(host, ctx) {
  const abs = ctx.abilities;
  const picks = ctx.picks;
  let cur = abs[0] ? abs[0].key : '', open = '', onOutside = null, fx = null, cap = null, note = null, again = null, pl = null;

  const camp = () => ctx.campaign() || {};
  const own = (key, k) => (picks[key] && picks[key][k]) || '';
  function set(key, k, v) {
    if (v) (picks[key] = picks[key] || {})[k] = v;
    else if (picks[key]) { delete picks[key][k]; if (!Object.keys(picks[key]).length) delete picks[key]; }
    ctx.changed();
  }
  const heroStyle = () => styleFor(camp(), picks, '', true);
  const abilityOf = (key) => abs.find((a) => a.key === key);

  // What the row says: its shape, then whose style it plays in.
  function lookLine(ab) {
    const c = camp(), shape = shapeFor(c, picks, ab.key, ab.look, true), mine = own(ab.key, STYLE_KEY);
    const style = mine && offered(c, STYLE_KEY, mine) ? styleOf(mine).name + ', its own' : 'your style';
    return (shape ? shapeName(ab.look, shape) + ' · ' : '') + style;
  }

  function tilesHtml() {
    const c = camp(), on = heroStyle();
    return stylesFor(c).map((s) => '<button type="button" class="hs-tile hs-sty-tile' + (s.slug === on ? ' is-on' : '') + '" role="radio" aria-checked="' + (s.slug === on) +
      '" tabindex="' + (s.slug === on ? 0 : -1) + '" data-sty="' + s.slug + '" title="' + esc(s.note) + '">' + sw(s.slug) + '<span class="hs-tile-name">' + esc(s.name) + '</span></button>').join('');
  }
  // A kept pick the campaign no longer offers is said, not dropped.
  function keptHtml() {
    const c = camp(), mine = own(EVERY, STYLE_KEY);
    if (!mine || offered(c, STYLE_KEY, mine) || mine === campaignStyle(c)) return '';
    return '<p class="hs-sty-kept">You picked ' + esc(styleOf(mine).name) + ', which your Director does not offer now, so your effects play in ' + esc(styleOf(campaignStyle(c)).name) + '. Your pick comes back if they offer it again.</p>';
  }
  function rowsHtml() {
    if (!abs.length) return '<p class="hs-fx-empty">None of this page’s abilities has an effect of its own yet. Your style dresses each one as it does.</p>';
    return '<ul class="hs-sty-abs" aria-label="Abilities">' + abs.map((ab) => {
      const id = 'hs-sty-f-' + ab.key.replace(/[^a-z0-9]/g, '-');
      return '<li class="hs-sty-row' + (ab.key === cur ? ' is-cur' : '') + '" data-sty-ab="' + esc(ab.key) + '"><div class="hs-sty-line">' +
        '<button type="button" class="hs-sty-name" aria-pressed="' + (ab.key === cur) + '">' + esc(ab.name) + '</button>' +
        '<span class="hs-sty-look">' + esc(lookLine(ab)) + '</span>' +
        '<button type="button" class="hs-word hs-sty-chg" aria-expanded="' + (open === ab.key) + '" aria-controls="' + id + '" aria-label="' + esc('Change ' + ab.name) + '">Change</button></div>' +
        '<div class="hs-sty-fold" id="' + id + '" role="region" aria-label="' + esc(ab.name) + '"' + (open === ab.key ? '' : ' hidden') + '>' + (open === ab.key ? foldHtml(ab) : '') + '</div></li>';
    }).join('') + '</ul>';
  }
  function chip(group, v, label, on, extra) {
    return '<button type="button" class="hs-chip" role="radio" aria-checked="' + on + '" tabindex="' + (on ? 0 : -1) + '" data-sty-' + group + '="' + esc(v) + '">' + (extra || '') + esc(label) + '</button>';
  }
  function foldHtml(ab) {
    const c = camp(), shapes = shapesFor(c, ab.look), shape = shapeFor(c, picks, ab.key, ab.look, true);
    const mine = own(ab.key, STYLE_KEY), mineOn = mine && offered(c, STYLE_KEY, mine) ? mine : '', hero = heroStyle();
    let shapePart;
    if (shapes.length > 1) {
      shapePart = '<p class="hs-sty-k" id="hs-sty-shk">Shape</p><div class="hs-chips" role="radiogroup" aria-labelledby="hs-sty-shk">' +
        shapes.map((s) => chip('shape', s.slug, s.name, s.slug === shape)).join('') + '</div>';
    } else {
      shapePart = '<p class="hs-sty-one">' + (shapesOf(ab.look).length > 1 ? 'Your Director offers one shape of this look.' : 'This look has one shape.') + '</p>';
    }
    const styles = stylesFor(c).filter((s) => s.slug !== hero);
    return '<div class="hs-sty-sheet"><button type="button" class="hs-ic hs-sty-x" data-sty-close aria-label="Close"><i class="fa-solid fa-xmark" aria-hidden="true"></i></button>' + shapePart +
      '<p class="hs-sty-k" id="hs-sty-stk">Style</p><div class="hs-chips" role="radiogroup" aria-labelledby="hs-sty-stk">' +
      chip('own', '', 'Your style', !mineOn || mineOn === hero) +
      styles.map((s) => chip('own', s.slug, s.name, mineOn === s.slug, sw(s.slug, 'is-sm'))).join('') + '</div></div>';
  }

  function render() {
    const c = camp();
    const offeredAny = stylesFor(c).length > 1;
    host.innerHTML = '<div class="hs-sty-top"><span class="hs-sty-cap" id="hs-sty-cap">Your style</span><span class="hs-sty-hint">' +
      (offeredAny ? 'Every ability plays in it unless you change one below.' : 'Your Director plays every hero in ' + esc(styleOf(campaignStyle(c)).name) + '.') + '</span></div>' +
      '<div class="hs-sty-tiles" role="radiogroup" aria-labelledby="hs-sty-cap">' + tilesHtml() + '</div>' + keptHtml() + rowsHtml();
    if (open) {
      const f = host.querySelector('.hs-sty-row[data-sty-ab="' + CSS.escape(open) + '"] .hs-sty-fold');
      if (f) f.hidden = false;
    }
    caption();
  }

  const STILL_NOTE = 'Foundry plays the effect at the table; here you see its style.';
  const LIVE_NOTE = 'As Foundry plays it at the table.';

  // The swatch stands where the foe is, as a condition's look draws over it.
  function still(ab) {
    const r = ctx.foe.getBoundingClientRect(), sc = ctx.scene.getBoundingClientRect(), s = r.width * 1.1;
    ctx.foe.classList.add('is-fx');
    Object.assign(fx.style, { left: (r.left - sc.left + r.width / 2 - s / 2) + 'px', top: (r.top - sc.top + r.height / 2 - s / 2) + 'px', width: s + 'px', height: s + 'px' });
    fx.innerHTML = sw(styleFor(camp(), picks, ab.key, true), 'is-stage');
    fx.hidden = false;
    note.textContent = STILL_NOTE;
    note.classList.remove('is-live');
    again.hidden = true;
  }

  // The stage: the chosen ability's line, and its look played from the hero
  // to the foe, or its style's swatch where it can't be played.
  function play() {
    const ab = abilityOf(cur);
    if (!ab || !ctx.scene || !ctx.foe) { stop(); return; }
    ctx.onStage();
    if (!fx) {
      fx = document.createElement('div');
      fx.className = 'hs-sty-fx';
      fx.setAttribute('aria-hidden', 'true');
      cap = document.createElement('p');
      cap.className = 'hs-fx-cap is-sty';
      cap.setAttribute('aria-live', 'polite');
      note = document.createElement('p');
      note.className = 'hs-sty-note';
      note.textContent = STILL_NOTE;
      again = document.createElement('button');
      again.type = 'button';
      again.className = 'hs-ic hs-sty-again';
      again.setAttribute('aria-label', 'Play it again');
      again.title = 'Play it again';
      again.innerHTML = '<i class="fa-solid fa-rotate-right" aria-hidden="true"></i>';
      again.hidden = true;
      again.addEventListener('click', () => play());
      ctx.scene.appendChild(fx); ctx.scene.appendChild(cap); ctx.scene.appendChild(note); ctx.scene.appendChild(again);
    }
    caption();
    const hero = ctx.scene.querySelector('.hs-token');
    if (!hero || !canPlay() || !playable(ab.look)) { if (pl) pl.stop(); still(ab); return; }
    ctx.foe.classList.remove('is-fx');
    fx.hidden = true;
    note.textContent = LIVE_NOTE;
    note.classList.add('is-live');
    again.hidden = false;
    pl = pl || stagePlayer(ctx.scene);
    const shown = fx;
    pl.play({ look: ab.look, style: styleFor(camp(), picks, ab.key, true), shape: shapeFor(camp(), picks, ab.key, ab.look, true), from: hero, to: ctx.foe }).then((ok) => {
      if (!ok && fx === shown && abilityOf(cur) === ab) still(ab);
    });
  }
  function caption() {
    const ab = abilityOf(cur);
    if (!cap || !ab) return;
    cap.innerHTML = '<b>' + esc(ab.name) + '</b>: ' + esc(doesOf(ab, ctx.who)) + ', in ' + esc(styleOf(styleFor(camp(), picks, ab.key, true)).name);
    const s = fx && fx.firstChild;
    if (s) s.style.setProperty('--i', styleOf(styleFor(camp(), picks, ab.key, true)).i);
  }
  function stop() {
    if (pl) { pl.free(); pl = null; }
    if (fx) { fx.remove(); cap.remove(); note.remove(); again.remove(); fx = cap = note = again = null; if (ctx.foe) ctx.foe.classList.remove('is-fx'); }
  }

  function closeFold(focus) {
    if (!open) return;
    const key = open, row = host.querySelector('.hs-sty-row[data-sty-ab="' + CSS.escape(key) + '"]');
    open = '';
    document.removeEventListener('pointerdown', onOutside, true);
    onOutside = null;
    if (!row) return;
    const btn = row.querySelector('.hs-sty-chg');
    btn.setAttribute('aria-expanded', 'false');
    const f = row.querySelector('.hs-sty-fold');
    foldClose(f, () => { if (open !== key) f.innerHTML = ''; });
    if (focus) btn.focus({ preventScroll: true });
  }
  function openFold(key) {
    const was = open;
    if (was) closeFold(false);
    if (was === key) return;
    open = key; cur = key;
    const row = host.querySelector('.hs-sty-row[data-sty-ab="' + CSS.escape(key) + '"]');
    host.querySelectorAll('.hs-sty-row').forEach((r) => { const on = r === row; r.classList.toggle('is-cur', on); r.querySelector('.hs-sty-name').setAttribute('aria-pressed', on); });
    const f = row.querySelector('.hs-sty-fold');
    f.innerHTML = foldHtml(abilityOf(key));
    row.querySelector('.hs-sty-chg').setAttribute('aria-expanded', 'true');
    foldOpen(f);
    play();
    const first = f.querySelector('[aria-checked="true"]');
    if (first) first.focus({ preventScroll: true });
    // A press anywhere outside the open fold and its Change closes it.
    onOutside = (e) => { if (!row.querySelector('.hs-sty-fold').contains(e.target) && !row.querySelector('.hs-sty-chg').contains(e.target)) closeFold(false); };
    setTimeout(() => { if (open === key && onOutside) document.addEventListener('pointerdown', onOutside, true); }, 0);
  }

  // A pick redraws the rows' words and the open fold's chips in place, so
  // the fold doesn't replay its opening.
  function refresh(focusSel) {
    host.querySelector('.hs-sty-tiles').innerHTML = tilesHtml();
    const kept = host.querySelector('.hs-sty-kept'), k = keptHtml();
    if (kept) kept.outerHTML = k || ''; else if (k) host.querySelector('.hs-sty-tiles').insertAdjacentHTML('afterend', k);
    host.querySelectorAll('.hs-sty-row').forEach((r) => { r.querySelector('.hs-sty-look').textContent = lookLine(abilityOf(r.dataset.styAb)); });
    if (open) { const f = host.querySelector('.hs-sty-row[data-sty-ab="' + CSS.escape(open) + '"] .hs-sty-fold'); if (f) f.innerHTML = foldHtml(abilityOf(open)); }
    if (focusSel) { const b = host.querySelector(focusSel); if (b) b.focus({ preventScroll: true }); }
    play();
  }
  function pickStyle(s) {
    const c = camp();
    // The campaign style needs no pick when it is not on offer: every hero has it.
    set(EVERY, STYLE_KEY, s === campaignStyle(c) && !offered(c, STYLE_KEY, s) ? '' : s);
    refresh('.hs-sty-tile[aria-checked="true"]');
  }

  host.addEventListener('click', (e) => {
    const t = e.target.closest('button');
    if (!t || !host.contains(t)) return;
    const row = t.closest('.hs-sty-row');
    if (t.dataset.sty) { if (t.getAttribute('aria-checked') !== 'true') pickStyle(t.dataset.sty); else play(); return; }
    if (t.hasAttribute('data-sty-close')) { closeFold(true); return; }
    if (t.classList.contains('hs-sty-chg')) { openFold(row.dataset.styAb); return; }
    if (t.classList.contains('hs-sty-name')) {
      cur = row.dataset.styAb;
      host.querySelectorAll('.hs-sty-row').forEach((r) => { const on = r === row; r.classList.toggle('is-cur', on); r.querySelector('.hs-sty-name').setAttribute('aria-pressed', on); });
      play();
      return;
    }
    if (t.dataset.styShape !== undefined) { cur = row.dataset.styAb; set(cur, SHAPE_KEY, t.dataset.styShape); refresh('[data-sty-shape][aria-checked="true"]'); return; }
    if (t.dataset.styOwn !== undefined) { cur = row.dataset.styAb; set(cur, STYLE_KEY, t.dataset.styOwn); refresh('[data-sty-own][aria-checked="true"]'); }
  });
  // Arrow keys move along a row of tiles or chips, so each row is one tab
  // stop; Escape closes the open fold and goes back to its Change.
  host.addEventListener('keydown', (e) => {
    if (e.key === 'Escape' && open) { e.preventDefault(); e.stopPropagation(); closeFold(true); return; }
    const d = e.key === 'ArrowRight' || e.key === 'ArrowDown' ? 1 : e.key === 'ArrowLeft' || e.key === 'ArrowUp' ? -1 : 0;
    const b = d && e.target.closest && e.target.closest('.hs-sty-tile, .hs-chip');
    if (!b) return;
    e.preventDefault(); e.stopPropagation();
    const row = Array.from(b.parentElement.querySelectorAll('button')), n = row[(row.indexOf(b) + d + row.length) % row.length];
    n.click();
  });

  return {
    render,
    play,
    stop,
    leave() { closeFold(false); stop(); },
  };
}

export { STYLES, LOOKS };
