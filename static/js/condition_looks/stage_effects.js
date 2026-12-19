// stage_effects.js: the Hero stage's Effects tab. The page's abilities that
// cause a condition with a look sit in a row of words under the tabs; picking
// one plays it in the scene on the foe, since Foundry draws the look on
// whoever the ability hits, never on the one using it. Under the row, a row of
// living tiles per condition the ability causes, also drawn on the foe: the
// campaign's look first, then every look this page may wear for it. Picking a
// tile is this page's own choice for that ability and condition; picking the
// campaign's tile gives it back to the campaign. A hero sees only the looks
// the campaign offers players.
//
// On a hero's page the hero's style comes first (stage_styles.js): one style
// every ability follows, and a shape and style per ability.
//
// The picks save to the page's token_effects field as they are made (the
// Foundry module reads it as the actor's effectLooks flag): they change
// nothing about the token, so they don't wait for the stage's Done.

import { CONDITION_NAMES, LOOK_NAMES, conditionsIn, looksFor, preview } from './preview.js';
import { abilityLookKey, pickLook } from './_condition-variants.js';
import { abilitiesOf as styledAbilitiesOf } from './hero_styles.js';
import { mount as mountStyles } from './stage_styles.js';

const SAVE_DELAY = 500;

function esc(s) {
  return String(s == null ? '' : s).replace(/[&<>"']/g, (c) => '&#' + c.charCodeAt(0) + ';');
}

// A list field holds JSON as text, or (from older writers) the list itself.
function listOf(v) {
  if (Array.isArray(v)) return v;
  if (typeof v !== 'string' || !v.trim()) return [];
  try { const j = JSON.parse(v); return Array.isArray(j) ? j : []; } catch { return []; }
}

/** The page's abilities that cause a looked condition: [{ key, name, conds }]. */
export function abilitiesOf(fields) {
  const out = [], seen = new Set();
  for (const a of listOf(fields && fields.abilities_json).concat(listOf(fields && fields.villain_actions_json))) {
    if (!a || typeof a !== 'object' || typeof a.name !== 'string') continue;
    const key = abilityLookKey(a.name);
    if (!key || seen.has(key)) continue;
    const words = Object.keys(a).filter((k) => k !== 'name').map((k) => (typeof a[k] === 'string' ? a[k] : JSON.stringify(a[k]))).join(' ');
    const conds = conditionsIn(words);
    if (!conds.length) continue;
    seen.add(key);
    out.push({ key, name: a.name.trim().replace(/\s+/g, ' '), conds });
  }
  return out;
}

/** The page's own picks as kept: { abilityKey: { condition: look } }. */
function ownPicks(fields) {
  const raw = fields && fields.token_effects, out = {};
  if (!raw || typeof raw !== 'object' || Array.isArray(raw)) return out;
  for (const [ab, picks] of Object.entries(raw)) {
    const key = abilityLookKey(ab);
    if (!key || !picks || typeof picks !== 'object') continue;
    for (const [k, v] of Object.entries(picks)) if (typeof v === 'string') (out[key] = out[key] || {})[k] = v;
  }
  return out;
}

/**
 * Draw the tab into host, and play the chosen ability on the scene's foe.
 * @param {HTMLElement} host
 * @param {{campaignId: string, hero: boolean, fields: object, name?: string,
 *          scene?: HTMLElement, foe?: HTMLElement,
 *          save(patch: object): Promise<void>, say(text: string, kind?: string): void}} ctx
 * @returns {{enter(): void, leave(): void}} the stage calls these as the tab
 *   is shown and left, so the foe plays only while the tab is open
 */
export function mount(host, ctx) {
  const abilities = abilitiesOf(ctx.fields);
  const picks = ownPicks(ctx.fields);
  const views = [];
  let campaign = {}, timer = 0, saving = Promise.resolve(), loaded = false, shown = true;
  let cur = abilities[0] ? abilities[0].key : '', curK = '';
  let foeImg = null, stagePlay = null, stageCanvas = null, caption = null;
  // A hero chooses a style first; the condition looks follow under it. The
  // stage shows whichever part was used last.
  const styled = ctx.hero ? styledAbilitiesOf(ctx.fields) : [];
  host.innerHTML = (ctx.hero ? '<div class="hs-sty"></div>' : '') + '<div class="hs-fx-conds"></div>';
  const condHost = host.querySelector('.hs-fx-conds');
  let active = ctx.hero ? 'sty' : 'cond';
  const sty = ctx.hero ? mountStyles(host.querySelector('.hs-sty'), {
    who: ctx.name || '', abilities: styled, picks, campaign: () => (loaded ? campaign : null),
    changed: () => save(), scene: ctx.scene, foe: ctx.foe,
    onStage: () => { active = 'sty'; stopFoe(); },
  }) : null;

  function allowed(k) {
    const all = looksFor(k), list = campaign.offered && campaign.offered[k];
    return ctx.hero && Array.isArray(list) ? all.filter((v) => list.includes(v)) : all;
  }
  function theirs(ab, k) { return pickLook(k, { abilityNames: [ab.name], campaign }); }
  function mine(ab, k) {
    const v = picks[ab.key] && picks[ab.key][k];
    return v && allowed(k).includes(v) ? v : '';
  }
  function current() { return abilities.find((a) => a.key === cur) || abilities[0]; }

  // The foe as the scene draws it, frame and all, so a tile and the scene
  // show the look on the same creature.
  function foePicture() {
    if (foeImg) return foeImg;
    const c = ctx.foe && ctx.foe.querySelector('canvas');
    if (!c || !c.width) return null;
    try { foeImg = new Image(); foeImg.src = c.toDataURL(); } catch { foeImg = null; }
    return foeImg;
  }

  // The scene plays one condition at a time: the one last chosen, else the
  // ability's first. The foe's own drawing hides under the look's, which
  // draws the foe itself.
  function playOnFoe() {
    const ab = current();
    if (active !== 'cond') return;
    if (sty) sty.stop();
    if (!shown || !loaded || !ab || !ctx.scene || !ctx.foe) { stopFoe(); return; }
    const k = ab.conds.includes(curK) ? curK : ab.conds[0], look = mine(ab, k) || theirs(ab, k);
    const img = foePicture();
    if (!stageCanvas) {
      stageCanvas = document.createElement('canvas');
      stageCanvas.className = 'hs-foe-fx';
      stageCanvas.setAttribute('aria-hidden', 'true');
      caption = document.createElement('p');
      caption.className = 'hs-fx-cap';
      caption.setAttribute('aria-live', 'polite');
      ctx.scene.appendChild(stageCanvas);
      ctx.scene.appendChild(caption);
    }
    const r = ctx.foe.getBoundingClientRect(), sc = ctx.scene.getBoundingClientRect(), s = r.width * 1.75;
    Object.assign(stageCanvas.style, { left: (r.left - sc.left + r.width / 2 - s / 2) + 'px', top: (r.top - sc.top + r.height / 2 - s / 2) + 'px', width: s + 'px', height: s + 'px' });
    ctx.foe.classList.add('is-fx');
    if (stagePlay) stagePlay.stop();
    stagePlay = preview(stageCanvas, k, look, { img });
    caption.innerHTML = '<b>' + esc(ab.name) + '</b> hits: the foe is ' + esc((CONDITION_NAMES[k] || k).toLowerCase()) + ', in ' + esc(LOOK_NAMES[look] || look);
  }
  function stopFoe() {
    if (stagePlay) { stagePlay.stop(); stagePlay = null; }
    if (stageCanvas) { stageCanvas.remove(); caption.remove(); stageCanvas = null; caption = null; }
    if (ctx.foe) ctx.foe.classList.remove('is-fx');
  }

  function tile(ab, k, look, label, on) {
    return '<button type="button" class="hs-tile hs-fx-tile' + (on ? ' is-on' : '') + '" role="radio" aria-checked="' + on + '" tabindex="' + (on ? 0 : -1) +
      '" data-fx-ab="' + esc(ab.key) + '" data-fx-k="' + k + '" data-fx-look="' + esc(look) + '" title="' + esc(label) + '">' +
      '<canvas aria-hidden="true"></canvas><span class="hs-tile-name">' + esc(label) + '</span></button>';
  }

  function render() {
    views.forEach((v) => v.stop()); views.length = 0;
    if (!abilities.length) {
      stopFoe();
      // A hero with no such ability has the style above and needs no word here.
      condHost.innerHTML = ctx.hero ? '' : '<p class="hs-fx-empty">None of this page’s abilities causes bleeding, dazed, frightened, restrained, slowed or weakened, so there is no look to choose here. The campaign’s looks are used.</p>';
      return;
    }
    const ab = current();
    const words = abilities.map((a) => '<button type="button" class="hs-fx-word" role="tab" data-fx-pick="' + esc(a.key) + '" aria-selected="' + (a.key === ab.key) + '" tabindex="' + (a.key === ab.key ? 0 : -1) + '">' + esc(a.name) + '</button>').join('');
    const note = ctx.hero ? 'Your Director chooses which looks heroes may use.' : 'A look picked here wins over the campaign’s.';
    condHost.innerHTML = (ctx.hero ? '<p class="hs-sty-cap hs-fx-head">Conditions your abilities cause</p>' : '') +
      '<div class="hs-fx-abs"><div class="hs-fx-words" role="tablist" aria-label="Abilities">' + words + '</div>' +
      '<button type="button" class="hs-word hs-fx-again" data-fx-again>Play it again</button></div>' +
      '<section class="hs-fx-ab" role="tabpanel" aria-label="' + esc(ab.name) + '">' + ab.conds.map((k) => {
        const own = mine(ab, k), camp = theirs(ab, k), looks = allowed(k).filter((v) => v !== camp || own === v);
        const id = 'hs-fx-' + ab.key.replace(/[^a-z0-9]/g, '-') + '-' + k;
        return '<div class="hs-fx-cond"><span class="hs-fx-k" id="' + id + '">' + esc(CONDITION_NAMES[k] || k) +
          '<small>' + (own ? 'Its own look' : 'The campaign’s look') + '</small></span>' +
          '<div class="hs-fx-looks" role="radiogroup" aria-labelledby="' + id + '">' +
          tile(ab, k, '', 'Campaign’s: ' + (LOOK_NAMES[camp] || camp), !own) +
          looks.map((v) => tile(ab, k, v, LOOK_NAMES[v] || v, own === v)).join('') +
          '</div></div>';
      }).join('') + '<p class="hs-fx-note">Foundry draws these on whoever the ability hits. ' + note + '</p></section>';
    const img = foePicture();
    condHost.querySelectorAll('.hs-fx-tile').forEach((b) => {
      const k = b.dataset.fxK;
      views.push(preview(b.querySelector('canvas'), k, b.dataset.fxLook || theirs(ab, k), { img }));
    });
    playOnFoe();
  }

  function save() {
    clearTimeout(timer);
    timer = setTimeout(() => {
      const out = {};
      for (const [ab, m] of Object.entries(picks)) {
        const kept = Object.fromEntries(Object.entries(m).filter(([, v]) => v));
        if (Object.keys(kept).length) out[ab] = kept;
      }
      saving = saving.then(() => ctx.save({ token_effects: Object.keys(out).length ? out : null })).then(
        () => ctx.say('Saved. Foundry shows it after the page syncs.'),
        (e) => ctx.say((e && e.message) || 'The look was not saved. Check your connection and try again.', 'error'));
    }, SAVE_DELAY);
  }

  function choose(b) {
    const ab = b.dataset.fxAb, k = b.dataset.fxK, v = b.dataset.fxLook;
    picks[ab] = picks[ab] || {};
    if (v) picks[ab][k] = v; else delete picks[ab][k];
    curK = k;
    render();
    const again = host.querySelector('.hs-fx-tile[data-fx-ab="' + CSS.escape(ab) + '"][data-fx-k="' + k + '"][aria-checked="true"]');
    if (again) again.focus({ preventScroll: true });
    save();
  }
  function pickAbility(key, focus) {
    if (key !== cur) { cur = key; curK = ''; render(); } else playOnFoe();
    if (focus) { const w = host.querySelector('[data-fx-pick="' + CSS.escape(key) + '"]'); if (w) w.focus({ preventScroll: true }); }
  }

  condHost.addEventListener('click', (e) => {
    active = 'cond';
    const w = e.target.closest('[data-fx-pick]');
    if (w && host.contains(w)) { pickAbility(w.dataset.fxPick); return; }
    if (e.target.closest('[data-fx-again]')) { playOnFoe(); return; }
    const b = e.target.closest('.hs-fx-tile');
    if (!b || !host.contains(b)) return;
    if (b.getAttribute('aria-checked') !== 'true') choose(b);
    else { curK = b.dataset.fxK; playOnFoe(); }
  });
  // Arrow keys move along the abilities and along one condition's looks, so
  // each row is one tab stop.
  condHost.addEventListener('keydown', (e) => {
    const d = e.key === 'ArrowRight' || e.key === 'ArrowDown' ? 1 : e.key === 'ArrowLeft' || e.key === 'ArrowUp' ? -1 : 0;
    if (!d) return;
    const w = e.target.closest && e.target.closest('[data-fx-pick]');
    if (w) {
      e.preventDefault(); e.stopPropagation();
      active = 'cond';
      const i = abilities.findIndex((a) => a.key === w.dataset.fxPick), n = (i + d + abilities.length) % abilities.length;
      pickAbility(abilities[n].key, true);
      return;
    }
    const b = e.target.closest && e.target.closest('.hs-fx-tile');
    if (!b) return;
    e.preventDefault(); e.stopPropagation();
    active = 'cond';
    const row = Array.from(b.parentElement.querySelectorAll('.hs-fx-tile')), n = (row.indexOf(b) + d + row.length) % row.length;
    choose(row[n]);
  });

  condHost.innerHTML = '<p class="hs-fx-wait">Loading the campaign’s looks…</p>';
  // A player is told only the looks of the abilities named here, this page's own.
  const named = abilities.concat(styled).map((a) => 'ability=' + encodeURIComponent(a.name)).join('&');
  window.Chronicle.apiFetch('/campaigns/' + encodeURIComponent(ctx.campaignId) + '/effect-looks' + (named ? '?' + named : ''))
    .then((r) => (r.ok ? r.json() : {}))
    .catch(() => ({}))
    .then((j) => {
      campaign = j && typeof j === 'object' ? j : {}; loaded = true;
      if (sty) { sty.render(); if (shown && active === 'sty') sty.play(); }
      render();
    });

  return {
    enter() { shown = true; if (sty && active === 'sty') sty.play(); else playOnFoe(); },
    leave() { shown = false; stopFoe(); if (sty) sty.leave(); },
  };
}
