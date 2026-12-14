// stage_effects.js: the Hero stage's Effects tab. For each of the page's
// abilities that causes a condition with a look, a row of living tiles: the
// campaign's look first, then every look this page may wear for it. Picking
// one is this page's own choice for that ability and condition, which Foundry
// draws on whoever the ability hits; picking the campaign's tile gives it back
// to the campaign. A hero sees only the looks the campaign offers players.
//
// The picks save to the page's token_effects field as they are made (the
// Foundry module reads it as the actor's effectLooks flag): they change
// nothing about the token, so they don't wait for the stage's Done.

import { CONDITION_NAMES, LOOK_NAMES, conditionsIn, looksFor, preview } from './preview.js';
import { abilityLookKey, pickLook } from './_condition-variants.js';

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
 * Draw the tab into host.
 * @param {HTMLElement} host
 * @param {{campaignId: string, hero: boolean, fields: object, picture?: HTMLImageElement,
 *          save(patch: object): Promise<void>, say(text: string, kind?: string): void}} ctx
 */
export function mount(host, ctx) {
  const abilities = abilitiesOf(ctx.fields);
  const picks = ownPicks(ctx.fields);
  const views = [];
  let campaign = {}, timer = 0, saving = Promise.resolve();

  function allowed(k) {
    const all = looksFor(k), list = campaign.offered && campaign.offered[k];
    return ctx.hero && Array.isArray(list) ? all.filter((v) => list.includes(v)) : all;
  }
  function theirs(ab, k) { return pickLook(k, { abilityNames: [ab.name], campaign }); }
  function mine(ab, k) {
    const v = picks[ab.key] && picks[ab.key][k];
    return v && allowed(k).includes(v) ? v : '';
  }

  function tile(ab, k, look, label, on) {
    return '<button type="button" class="hs-tile hs-fx-tile' + (on ? ' is-on' : '') + '" role="radio" aria-checked="' + on + '" tabindex="' + (on ? 0 : -1) +
      '" data-fx-ab="' + esc(ab.key) + '" data-fx-k="' + k + '" data-fx-look="' + esc(look) + '" title="' + esc(label) + '">' +
      '<canvas aria-hidden="true"></canvas><span class="hs-tile-name">' + esc(label) + '</span></button>';
  }

  function render() {
    views.forEach((v) => v.stop()); views.length = 0;
    if (!abilities.length) {
      host.innerHTML = '<p class="hs-fx-empty">None of this page’s abilities causes bleeding, dazed, frightened, restrained, slowed or weakened, so there is no look to choose here. The campaign’s looks are used.</p>';
      return;
    }
    const intro = ctx.hero
      ? 'How the conditions your abilities cause look on whoever they hit, in Foundry. Your Director chooses which looks heroes may use.'
      : 'How the conditions this page’s abilities cause look on whoever they hit, in Foundry. A look picked here wins over the campaign’s.';
    host.innerHTML = '<p class="hs-fx-intro">' + intro + '</p>' + abilities.map((ab) => {
      return '<section class="hs-fx-ab" aria-label="' + esc(ab.name) + '"><h3 class="hs-fx-name">' + esc(ab.name) + '</h3>' + ab.conds.map((k) => {
        const own = mine(ab, k), camp = theirs(ab, k), looks = allowed(k).filter((v) => v !== camp || own === v);
        const id = 'hs-fx-' + ab.key.replace(/[^a-z0-9]/g, '-') + '-' + k;
        return '<div class="hs-fx-cond"><span class="hs-fx-k" id="' + id + '">' + esc(CONDITION_NAMES[k] || k) +
          '<small>' + (own ? 'Its own look' : 'The campaign’s look') + '</small></span>' +
          '<div class="hs-fx-looks" role="radiogroup" aria-labelledby="' + id + '">' +
          tile(ab, k, '', 'Campaign’s: ' + (LOOK_NAMES[camp] || camp), !own) +
          looks.map((v) => tile(ab, k, v, LOOK_NAMES[v] || v, own === v)).join('') +
          '</div></div>';
      }).join('') + '</section>';
    }).join('');
    host.querySelectorAll('.hs-fx-tile').forEach((b) => {
      const ab = abilities.find((a) => a.key === b.dataset.fxAb), k = b.dataset.fxK;
      views.push(preview(b.querySelector('canvas'), k, b.dataset.fxLook || theirs(ab, k), { img: ctx.picture }));
    });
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
    render();
    const again = host.querySelector('.hs-fx-tile[data-fx-ab="' + CSS.escape(ab) + '"][data-fx-k="' + k + '"][aria-checked="true"]');
    if (again) again.focus({ preventScroll: true });
    save();
  }

  host.addEventListener('click', (e) => {
    const b = e.target.closest('.hs-fx-tile');
    if (b && host.contains(b) && b.getAttribute('aria-checked') !== 'true') choose(b);
  });
  // Arrow keys move along one condition's looks, so each row is one tab stop.
  host.addEventListener('keydown', (e) => {
    const b = e.target.closest && e.target.closest('.hs-fx-tile');
    if (!b) return;
    const d = e.key === 'ArrowRight' || e.key === 'ArrowDown' ? 1 : e.key === 'ArrowLeft' || e.key === 'ArrowUp' ? -1 : 0;
    if (!d) return;
    e.preventDefault(); e.stopPropagation();
    const row = Array.from(b.parentElement.querySelectorAll('.hs-fx-tile')), n = (row.indexOf(b) + d + row.length) % row.length;
    choose(row[n]);
  });

  host.innerHTML = '<p class="hs-fx-wait">Loading the campaign’s looks…</p>';
  // A player is told only the looks of the abilities named here, this page's own.
  const named = abilities.map((a) => 'ability=' + encodeURIComponent(a.name)).join('&');
  window.Chronicle.apiFetch('/campaigns/' + encodeURIComponent(ctx.campaignId) + '/effect-looks' + (named ? '?' + named : ''))
    .then((r) => (r.ok ? r.json() : {}))
    .catch(() => ({}))
    .then((j) => { campaign = j && typeof j === 'object' ? j : {}; render(); });
}
