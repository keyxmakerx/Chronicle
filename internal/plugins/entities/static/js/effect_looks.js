/**
 * effect_looks.js: Customize's "Tokens and effects" tab (the "effect-looks"
 * widget, effect_looks_section.templ). How each condition looks on a token
 * in Foundry unless something closer says otherwise, which looks heroes may
 * pick for themselves, whether restrained is guessed from an ability's name,
 * and looks set on an ability by name wherever it is used. On top sits the
 * try-it bench: one look for a whole kind of ability at once (weapons,
 * spells, mind powers, everything else), tried on a token first, so dozens of
 * abilities never become dozens of rows; one ability can be set apart.
 *
 * The choices are one draft section, "effectlooks", holding the whole setting
 * as the owner leaves it: { defaults, offered, kinds, abilities, no_guess,
 * token_frame, _changes }. The save bar saves it (customize_effectlooks.go);
 * it is removed from the draft when it matches what is saved. Each look is
 * drawn living by the Foundry module's own drawing (condition_looks/), so the
 * owner picks what the table will see.
 */
(function () {
  'use strict';

  var SECTION = 'effectlooks';

  function esc(s) { return Chronicle.escapeHtml(String(s == null ? '' : s)); }
  function clone(v) { return JSON.parse(JSON.stringify(v || {})); }
  function parse(s) { try { var v = JSON.parse(s || '{}'); return v && typeof v === 'object' ? v : {}; } catch (e) { return {}; } }
  // The setting with the save bar's keys left out and empty parts dropped, so
  // two equal settings compare equal.
  function tidy(v) {
    var out = {};
    ['defaults', 'offered', 'kinds', 'abilities'].forEach(function (k) {
      if (v[k] && typeof v[k] === 'object' && Object.keys(v[k]).length) out[k] = v[k];
    });
    if (v.no_guess) out.no_guess = true;
    if (v.token_frame) out.token_frame = v.token_frame;
    return out;
  }
  function same(a, b) { return JSON.stringify(sortKeys(tidy(a))) === JSON.stringify(sortKeys(tidy(b))); }
  function sortKeys(v) {
    if (Array.isArray(v)) return v.map(sortKeys);
    if (!v || typeof v !== 'object') return v;
    var o = {};
    Object.keys(v).sort().forEach(function (k) { o[k] = sortKeys(v[k]); });
    return o;
  }
  // The key an ability's looks are kept under, as the server and Foundry key it.
  function abilityKey(name) {
    var k = String(name || '').toLowerCase().split(/\s+/).filter(Boolean).join(' ');
    return k.length > 80 ? '' : k;
  }

  // The kinds of ability, in the order the Foundry module sorts an ability
  // that carries two keywords: psionic, then magic, then weapon.
  var KINDS = ['weapon', 'magic', 'psionic', 'other'];
  var KIND_NAMES = { weapon: 'Weapons', magic: 'Spells', psionic: 'Mind powers', other: 'Everything else' };
  var VERBS = { bleeding: 'cause bleeding', dazed: 'daze', frightened: 'frighten', restrained: 'restrain', slowed: 'slow', weakened: 'weaken' };
  function kindOf(keywords) {
    var ks = (Array.isArray(keywords) ? keywords : String(keywords || '').split(',')).map(function (x) { return String(x).trim().toLowerCase(); });
    for (var i = 0; i < 3; i++) if (ks.indexOf(['psionic', 'magic', 'weapon'][i]) >= 0) return ['psionic', 'magic', 'weapon'][i];
    return 'other';
  }
  function list(v) { if (typeof v === 'string') { try { v = JSON.parse(v); } catch (e) { v = []; } } return Array.isArray(v) ? v : []; }
  // The monster book's abilities sorted by kind and by the conditions their
  // words cause: { kind: { condition: [names] } }. The campaign's game system
  // serves the book; with none, the bench shows no counts.
  function bookAbilities(campaignId, P) {
    var url = '/campaigns/' + encodeURIComponent(campaignId) + '/systems/drawsteel/data/monsters.json';
    return fetch(url, { credentials: 'same-origin' }).then(function (r) { return r.ok ? r.json() : null; }).then(function (all) {
      if (!Array.isArray(all)) return null;
      var out = {}, seen = {};
      KINDS.forEach(function (k) { out[k] = {}; });
      all.forEach(function (m) {
        var p = (m && m.properties) || {};
        list(p.abilities_json).concat(list(p.villain_actions_json)).forEach(function (a) {
          if (!a || !a.name) return;
          var kind = kindOf(a.keywords), name = String(a.name);
          P.conditionsIn(JSON.stringify(a)).forEach(function (c) {
            var at = kind + '|' + c + '|' + name.toLowerCase();
            if (seen[at]) return;
            seen[at] = true;
            (out[kind][c] = out[kind][c] || []).push(name);
          });
        });
      });
      return out;
    }, function () { return null; });
  }

  function create(el) {
    var campaignId = el.getAttribute('data-campaign-id') || '';
    var tabUrl = '/campaigns/' + encodeURIComponent(campaignId) + '/customize/x/tokens-effects';
    var base = tidy(parse(el.getAttribute('data-current')));
    var cur = fromDraft();
    var P = null, views = [], alive = true, adding = '';
    // The bench: its condition, kind and the look being tried (not yet kept).
    var bench = { k: 'restrained', kind: 'weapon', look: '', apart: false, name: '', view: null }, book = null;

    function fromDraft() {
      var d = window.Chronicle && Chronicle.customizeDraft ? Chronicle.customizeDraft() : null;
      var s = d && typeof d === 'object' ? d[SECTION] : null;
      return s && typeof s === 'object' ? tidy(s) : clone(base);
    }
    function write() {
      if (!Chronicle.customizeSet) return;
      if (same(cur, base)) { Chronicle.customizeSet(SECTION, null, { step: true }); return; }
      var v = tidy(cur);
      v._changes = [{ label: 'Tokens and effects', href: tabUrl }];
      Chronicle.customizeSet(SECTION, v, { step: true });
    }

    function lookName(v) { return P.LOOK_NAMES[v] || v; }
    function condName(k) { return P.CONDITION_NAMES[k] || k; }
    function defaultOf(k) { var v = cur.defaults && cur.defaults[k]; return v && P.looksFor(k).indexOf(v) >= 0 ? v : P.looksFor(k)[0]; }
    function offeredOf(k) { var l = cur.offered && cur.offered[k]; return Array.isArray(l) ? l : P.looksFor(k); }

    function tile(k, v, on, attr) {
      return '<button type="button" class="efl-tile' + (on ? ' is-on' : '') + '" role="radio" aria-checked="' + on + '" tabindex="' + (on ? 0 : -1) + '" ' + attr +
        ' data-efl-k="' + k + '" data-efl-look="' + esc(v) + '"><canvas class="efl-pic" aria-hidden="true"></canvas><span class="efl-tile-nm">' + esc(lookName(v)) + '</span></button>';
    }

    function conditionsHtml() {
      return P.CONDITIONS.map(function (k) {
        var looks = P.looksFor(k), on = defaultOf(k), off = offeredOf(k), id = 'efl-k-' + k;
        return '<div class="efl-cond"><p class="efl-k" id="' + id + '">' + condName(k) + '</p>' +
          '<div class="efl-tiles" role="radiogroup" aria-labelledby="' + id + '">' +
          looks.map(function (v) { return tile(k, v, v === on, 'data-efl-default'); }).join('') + '</div>' +
          (looks.length > 1 ? '<div class="efl-offer" role="group" aria-label="' + esc(condName(k) + ': looks heroes may pick') + '"><span class="efl-cap">Heroes may pick</span>' +
            looks.map(function (v) {
              return '<button type="button" class="efl-chip" data-efl-offer="' + esc(v) + '" data-efl-k="' + k + '" aria-pressed="' + (off.indexOf(v) >= 0) + '">' + esc(lookName(v)) + '</button>';
            }).join('') + '</div>' : '') +
          '</div>';
      }).join('');
    }

    function lookSelect(ab, k, v) {
      return '<select class="efl-sel" data-efl-ablook="' + esc(ab) + '" data-efl-k="' + k + '" aria-label="' + esc(condName(k) + ' look for ' + ab) + '">' +
        P.looksFor(k).map(function (x) { return '<option value="' + esc(x) + '"' + (x === v ? ' selected' : '') + '>' + esc(lookName(x)) + '</option>'; }).join('') + '</select>';
    }
    function abilitiesHtml() {
      var abs = cur.abilities || {}, names = Object.keys(abs).sort();
      var rows = names.map(function (ab) {
        var m = abs[ab] || {}, ks = P.CONDITIONS.filter(function (k) { return m[k]; }), free = P.CONDITIONS.filter(function (k) { return !m[k]; });
        return '<li class="efl-ab" data-efl-ab="' + esc(ab) + '">' +
          '<div class="efl-ab-top"><input class="efl-ab-name" type="text" maxlength="80" value="' + esc(ab) + '" data-efl-rename="' + esc(ab) + '" aria-label="Ability name">' +
          '<button type="button" class="efl-word is-danger" data-efl-drop="' + esc(ab) + '">Remove</button></div>' +
          '<ul class="efl-pairs">' + ks.map(function (k) {
            return '<li class="efl-pair"><span class="efl-pair-k">' + esc(condName(k)) + '</span>' + lookSelect(ab, k, m[k]) +
              '<canvas class="efl-mini" aria-hidden="true" data-efl-mini="' + k + '" data-efl-look="' + esc(m[k]) + '"></canvas>' +
              '<button type="button" class="efl-x" data-efl-unpair="' + esc(ab) + '" data-efl-k="' + k + '" aria-label="' + esc('Remove ' + condName(k) + ' from ' + ab) + '"><i class="fa-solid fa-xmark" aria-hidden="true"></i></button></li>';
          }).join('') + '</ul>' +
          (free.length ? '<label class="efl-addk"><span class="efl-cap">Add a condition</span><select class="efl-sel" data-efl-addk="' + esc(ab) + '"><option value="">Choose…</option>' +
            free.map(function (k) { return '<option value="' + k + '">' + condName(k) + '</option>'; }).join('') + '</select></label>' : '') +
          '</li>';
      }).join('');
      return (rows ? '<ul class="efl-abs">' + rows + '</ul>' : '<p class="efl-hint">No ability has its own look yet.</p>') +
        '<form class="efl-add" data-efl-add><input class="efl-ab-name" type="text" maxlength="80" placeholder="Ability name, as on the stat block" aria-label="Ability name" data-efl-newname value="' + esc(adding) + '">' +
        '<button type="submit" class="btn-secondary btn-sm">Add ability</button></form>';
    }

    function kindLook(kind, k) { var v = cur.kinds && cur.kinds[kind] && cur.kinds[kind][k]; return v && P.looksFor(k).indexOf(v) >= 0 ? v : ''; }
    function benchConds() { return P.CONDITIONS.filter(function (k) { return P.looksFor(k).length > 1; }); }
    function benchHtml() {
      var ks = benchConds();
      if (ks.indexOf(bench.k) < 0) bench.k = ks[0];
      var k = bench.k, kind = bench.kind, kept = kindLook(kind, k), shown = bench.look || kept || defaultOf(k);
      bench.look = shown;
      var names = book && book[kind] && book[kind][k] ? book[kind][k] : null;
      var count = function (kd) { var l = book && book[kd] && book[kd][k]; return book ? '<span class="efl-bn">' + (l ? l.length : 0) + '</span>' : ''; };
      var said = names && names.length
        ? esc(KIND_NAMES[kind]) + ' in the monster book ' + VERBS[k] + ' ' + names.length + (names.length === 1 ? ' way: ' + esc(names[0]) + '.' : ' ways, from ' + esc(names[0]) + ' to ' + esc(names[names.length - 1]) + '.')
        : esc(KIND_NAMES[kind]) + (book ? ' in the monster book never ' + VERBS[k] + '.' : '.');
      var all = kept ? ' All of them: <b>' + esc(lookName(kept)) + '</b>.' : ' They show the condition’s look, <b>' + esc(lookName(defaultOf(k))) + '</b>.';
      return '<section class="efl-bench" aria-labelledby="efl-h-bench">' +
        '<div class="efl-bench-tok"><canvas class="efl-bench-pic" aria-hidden="true" data-efl-benchpic></canvas></div>' +
        '<div class="efl-bench-body">' +
        '<h2 class="efl-h" id="efl-h-bench">Try it on a token</h2>' +
        '<p class="efl-hint">Set a look for a whole kind of ability at once. An ability you set apart keeps its own.</p>' +
        '<div class="efl-bench-ks" role="tablist" aria-label="Condition">' + ks.map(function (c) {
          return '<button type="button" role="tab" class="efl-bench-k' + (c === k ? ' is-on' : '') + '" aria-selected="' + (c === k) + '" tabindex="' + (c === k ? 0 : -1) + '" data-efl-benchk="' + c + '">' + esc(condName(c)) + '</button>';
        }).join('') + '</div>' +
        '<p class="efl-cap" id="efl-bench-cap">Look · the arrow keys flip through</p>' +
        '<div class="efl-bench-looks" role="radiogroup" aria-labelledby="efl-bench-cap">' + P.looksFor(k).map(function (v) {
          return '<button type="button" role="radio" class="efl-chip" aria-checked="' + (v === shown) + '" tabindex="' + (v === shown ? 0 : -1) + '" data-efl-benchlook="' + esc(v) + '">' + esc(lookName(v)) + '</button>';
        }).join('') + '</div>' +
        '<div class="efl-bench-grid">' +
        '<div class="efl-bench-kinds" role="listbox" aria-label="Kind of ability" tabindex="0" aria-activedescendant="efl-bk-' + kind + '">' + KINDS.map(function (kd) {
          var v = kindLook(kd, k);
          return '<div role="option" id="efl-bk-' + kd + '" class="efl-bench-kind' + (kd === kind ? ' is-on' : '') + '" aria-selected="' + (kd === kind) + '" data-efl-benchkind="' + kd + '">' +
            '<span>' + esc(KIND_NAMES[kd]) + (v ? '<span class="efl-bench-set">' + esc(lookName(v)) + '</span>' : '') + '</span>' + count(kd) + '</div>';
        }).join('') + '</div>' +
        '<div class="efl-bench-say" aria-live="polite"><p>' + said + all + '</p>' +
        '<div class="efl-bench-do">' +
        (shown !== kept ? '<button type="button" class="btn-primary btn-sm" data-efl-keep>Keep for ' + esc(KIND_NAMES[kind]) + '</button>' : '') +
        '<button type="button" class="efl-word" data-efl-apart aria-expanded="' + bench.apart + '">Set one apart…</button>' +
        (kept ? '<button type="button" class="efl-word" data-efl-unkeep>Back to the condition’s look</button>' : '') + '</div>' +
        (bench.apart ? '<form class="efl-apart" data-efl-apartform><input class="efl-ab-name" type="text" maxlength="80" list="efl-apart-names" placeholder="Ability name, as on the stat block" aria-label="Ability to set apart" data-efl-apartname value="' + esc(bench.name) + '">' +
          '<datalist id="efl-apart-names">' + (names || []).map(function (n) { return '<option value="' + esc(n) + '"></option>'; }).join('') + '</datalist>' +
          '<button type="submit" class="btn-secondary btn-sm">Give it ' + esc(lookName(shown)) + '</button></form>' : '') +
        '</div></div></div></section>';
    }

    function render() {
      if (!alive || !P) return;
      var keep = document.activeElement && el.contains(document.activeElement) ? keyOf(document.activeElement) : '';
      views.forEach(function (v) { v.stop(); }); views = [];
      el.innerHTML =
        '<p class="efl-lede">How conditions look on tokens in Foundry. A creature’s or hero’s own pick wins, then an ability’s look set here, then the look for its kind of ability, then the condition’s look. Save with the bar below.</p>' + benchHtml() +
        '<section class="efl-sec" aria-labelledby="efl-h-conds"><h2 class="efl-h" id="efl-h-conds">Each condition</h2>' +
        '<p class="efl-hint">The look a condition shows when nothing closer picks one.</p>' + conditionsHtml() +
        '<label class="efl-switch"><input type="checkbox" data-efl-guess' + (cur.no_guess ? '' : ' checked') + '><span><span class="efl-strong">Guess restrained from the ability’s name</span>' +
        '<span class="efl-what">A net, rope or web throws the net; earth or stone raises the rocks; iron or chains bring the manacles; spirits, ghosts or telekinesis bind with ghostly cuffs.</span></span></label></section>' +
        '<section class="efl-sec" aria-labelledby="efl-h-abs"><h2 class="efl-h" id="efl-h-abs">Abilities</h2>' +
        '<p class="efl-hint">A look set on an ability is used whoever uses it, unless their own page picks another. Name it as it is written on the stat block or sheet.</p>' + abilitiesHtml() + '</section>' +
        '<section class="efl-sec" aria-labelledby="efl-h-one"><h2 class="efl-h" id="efl-h-one">One creature or hero</h2>' +
        '<p class="efl-hint">A boss can wear looks of its own: open its page, press <span class="efl-strong">Editor</span> on its picture, then <span class="efl-strong">Effects</span>. Its own look wins over everything here. Heroes choose theirs the same way, from the looks offered above.</p></section>';
      var bp = el.querySelector('[data-efl-benchpic]');
      bench.view = bp ? P.preview(bp, bench.k, bench.look) : null;
      if (bench.view) views.push(bench.view);
      Array.prototype.forEach.call(el.querySelectorAll('.efl-tile'), function (b) {
        views.push(P.preview(b.querySelector('canvas'), b.getAttribute('data-efl-k'), b.getAttribute('data-efl-look')));
      });
      Array.prototype.forEach.call(el.querySelectorAll('[data-efl-mini]'), function (c) {
        views.push(P.preview(c, c.getAttribute('data-efl-mini'), c.getAttribute('data-efl-look')));
      });
      if (keep) { var f = el.querySelector(keep); if (f) f.focus({ preventScroll: true }); }
    }
    // The bench alone is redrawn while looks are tried, so the tiles below
    // don't replay their arrival on every flip.
    function renderBench() {
      var old = el.querySelector('.efl-bench');
      if (!old) { render(); return; }
      var keep = document.activeElement && old.contains(document.activeElement) ? keyOf(document.activeElement) : '';
      if (bench.view) { bench.view.stop(); views = views.filter(function (v) { return v !== bench.view; }); }
      var box = document.createElement('div');
      box.innerHTML = benchHtml();
      old.replaceWith(box.firstChild);
      var bp = el.querySelector('[data-efl-benchpic]');
      bench.view = P.preview(bp, bench.k, bench.look);
      views.push(bench.view);
      if (keep) { var f = el.querySelector(keep); if (f) f.focus({ preventScroll: true }); }
    }
    function tryLook(v) { bench.look = v; renderBench(); }
    function pickKind(kd) { bench.kind = kd; bench.look = ''; bench.apart = false; renderBench(); }
    function pickCond(c) { bench.k = c; bench.look = ''; bench.apart = false; renderBench(); }
    function keepKind() {
      var k = bench.k, kd = bench.kind, v = bench.look;
      change(function () {
        cur.kinds = cur.kinds || {};
        cur.kinds[kd] = cur.kinds[kd] || {};
        cur.kinds[kd][k] = v;
      });
    }
    function unkeepKind() {
      var k = bench.k, kd = bench.kind;
      bench.look = '';
      change(function () {
        if (!cur.kinds || !cur.kinds[kd]) return;
        delete cur.kinds[kd][k];
        if (!Object.keys(cur.kinds[kd]).length) delete cur.kinds[kd];
      });
    }
    function setApart() {
      var key = abilityKey(bench.name), k = bench.k, v = bench.look;
      if (!key) { say('Give the ability a name of up to 80 letters.'); return; }
      bench.apart = false; bench.name = '';
      change(function () {
        cur.abilities = cur.abilities || {};
        cur.abilities[key] = cur.abilities[key] || {};
        cur.abilities[key][k] = v;
      });
      say(key + ' keeps ' + lookName(v) + '. Change it under Abilities.');
    }

    // Redrawing keeps focus on the same control.
    function keyOf(a) {
      var attrs = ['data-efl-offer', 'data-efl-ablook', 'data-efl-addk', 'data-efl-rename', 'data-efl-drop'];
      if (a.hasAttribute('data-efl-default')) return '[data-efl-default][data-efl-k="' + a.getAttribute('data-efl-k') + '"][aria-checked="true"]';
      if (a.hasAttribute('data-efl-newname')) return '[data-efl-newname]';
      if (a.hasAttribute('data-efl-guess')) return '[data-efl-guess]';
      if (a.hasAttribute('data-efl-benchlook')) return '[data-efl-benchlook][aria-checked="true"]';
      if (a.hasAttribute('data-efl-benchk')) return '[data-efl-benchk][aria-selected="true"]';
      if (a.classList.contains('efl-bench-kinds')) return '.efl-bench-kinds';
      if (a.hasAttribute('data-efl-apartname')) return '[data-efl-apartname]';
      if (a.hasAttribute('data-efl-keep') || a.hasAttribute('data-efl-unkeep') || a.hasAttribute('data-efl-apart')) return '[data-efl-apart]';
      for (var i = 0; i < attrs.length; i++) {
        if (a.hasAttribute(attrs[i])) {
          var s = '[' + attrs[i] + '="' + CSS.escape(a.getAttribute(attrs[i])) + '"]';
          return a.hasAttribute('data-efl-k') ? s + '[data-efl-k="' + a.getAttribute('data-efl-k') + '"]' : s;
        }
      }
      return '';
    }

    function change(fn) { fn(); write(); render(); }
    // A pick is kept even when it is the first look: with none kept, Foundry
    // falls back to its own world setting, which may name another look.
    function setDefault(k, v) {
      change(function () {
        cur.defaults = cur.defaults || {};
        cur.defaults[k] = v;
      });
    }
    function toggleOffer(k, v) {
      change(function () {
        var all = P.looksFor(k), l = offeredOf(k).slice(), i = l.indexOf(v);
        if (i >= 0) l.splice(i, 1); else l.push(v);
        cur.offered = cur.offered || {};
        // Every look offered is the same as no list.
        if (all.every(function (x) { return l.indexOf(x) >= 0; })) delete cur.offered[k];
        else cur.offered[k] = all.filter(function (x) { return l.indexOf(x) >= 0; });
      });
    }
    function say(text) { if (Chronicle.customizeToast) Chronicle.customizeToast(text, true); }
    function addAbility(name) {
      var key = abilityKey(name);
      if (!key) { say('Give the ability a name of up to 80 letters.'); return; }
      cur.abilities = cur.abilities || {};
      if (cur.abilities[key]) { say('That ability is already in the list.'); return; }
      adding = '';
      change(function () { cur.abilities[key] = {}; });
      var add = el.querySelector('[data-efl-addk="' + CSS.escape(key) + '"]');
      if (add) add.focus();
    }
    function rename(from, to) {
      var key = abilityKey(to);
      if (key === from) return;
      if (!key || (cur.abilities && cur.abilities[key])) { say(key ? 'Another ability already has that name.' : 'Give the ability a name of up to 80 letters.'); render(); return; }
      change(function () { cur.abilities[key] = cur.abilities[from]; delete cur.abilities[from]; });
    }
    function drop(ab, btn) {
      var go = function () { change(function () { delete cur.abilities[ab]; }); };
      if (Chronicle.askSlip) Chronicle.askSlip(btn, { ask: 'Remove ' + ab + '?', detail: 'Its looks go back to the campaign’s.', discard: 'Remove', onDiscard: go });
      else if (window.confirm('Remove ' + ab + '? Its looks go back to the campaign’s.')) go();
    }

    el.addEventListener('click', function (e) {
      var opt = e.target.closest && e.target.closest('[data-efl-benchkind]');
      if (opt && el.contains(opt)) { pickKind(opt.getAttribute('data-efl-benchkind')); var lb = el.querySelector('.efl-bench-kinds'); if (lb) lb.focus({ preventScroll: true }); return; }
      var b = e.target.closest && e.target.closest('button');
      if (!b || !el.contains(b)) return;
      if (b.hasAttribute('data-efl-default')) { if (b.getAttribute('aria-checked') !== 'true') setDefault(b.getAttribute('data-efl-k'), b.getAttribute('data-efl-look')); }
      else if (b.hasAttribute('data-efl-offer')) toggleOffer(b.getAttribute('data-efl-k'), b.getAttribute('data-efl-offer'));
      else if (b.hasAttribute('data-efl-drop')) drop(b.getAttribute('data-efl-drop'), b);
      else if (b.hasAttribute('data-efl-benchlook')) tryLook(b.getAttribute('data-efl-benchlook'));
      else if (b.hasAttribute('data-efl-benchk')) pickCond(b.getAttribute('data-efl-benchk'));
      else if (b.hasAttribute('data-efl-keep')) keepKind();
      else if (b.hasAttribute('data-efl-unkeep')) unkeepKind();
      else if (b.hasAttribute('data-efl-apart')) {
        bench.apart = !bench.apart; renderBench();
        var nm = bench.apart && el.querySelector('[data-efl-apartname]'); if (nm) nm.focus();
      }
      else if (b.hasAttribute('data-efl-unpair')) { var ab = b.getAttribute('data-efl-unpair'), k = b.getAttribute('data-efl-k'); change(function () { delete cur.abilities[ab][k]; }); }
    });
    el.addEventListener('change', function (e) {
      var t = e.target;
      if (t.hasAttribute('data-efl-guess')) change(function () { if (t.checked) delete cur.no_guess; else cur.no_guess = true; });
      else if (t.hasAttribute('data-efl-ablook')) { var ab = t.getAttribute('data-efl-ablook'), k = t.getAttribute('data-efl-k'); change(function () { cur.abilities[ab][k] = t.value; }); }
      else if (t.hasAttribute('data-efl-addk') && t.value) { var a2 = t.getAttribute('data-efl-addk'), k2 = t.value; change(function () { cur.abilities[a2][k2] = P.looksFor(k2)[0]; }); }
      else if (t.hasAttribute('data-efl-rename')) rename(t.getAttribute('data-efl-rename'), t.value);
    });
    el.addEventListener('input', function (e) {
      if (e.target.hasAttribute('data-efl-newname')) adding = e.target.value;
      if (e.target.hasAttribute('data-efl-apartname')) bench.name = e.target.value;
    });
    el.addEventListener('submit', function (e) {
      if (e.target.hasAttribute('data-efl-apartform')) { e.preventDefault(); setApart(); return; }
      if (!e.target.hasAttribute('data-efl-add')) return;
      e.preventDefault();
      addAbility(adding);
    });
    // Arrow keys move along one condition's looks, so each is one tab stop.
    // On the bench they flip the look tried, the condition or the kind.
    function step(arr, at, d) { var i = arr.indexOf(at); return arr[(i + d + arr.length) % arr.length]; }
    el.addEventListener('keydown', function (e) {
      var d = e.key === 'ArrowRight' || e.key === 'ArrowDown' ? 1 : e.key === 'ArrowLeft' || e.key === 'ArrowUp' ? -1 : 0;
      var t = e.target;
      if (t.hasAttribute && t.hasAttribute('data-efl-benchlook') && d) { e.preventDefault(); tryLook(step(P.looksFor(bench.k), bench.look, d)); return; }
      if (t.hasAttribute && t.hasAttribute('data-efl-benchk') && d) { e.preventDefault(); pickCond(step(benchConds(), bench.k, d)); return; }
      if (t.classList && t.classList.contains('efl-bench-kinds') && d) { e.preventDefault(); pickKind(step(KINDS, bench.kind, d)); return; }
      var b = t.closest && t.closest('[data-efl-default]');
      if (!b) return;
      if (!d) return;
      e.preventDefault();
      var row = Array.prototype.slice.call(b.parentElement.querySelectorAll('[data-efl-default]')), n = (row.indexOf(b) + d + row.length) % row.length;
      setDefault(row[n].getAttribute('data-efl-k'), row[n].getAttribute('data-efl-look'));
    });
    function onDraft() { cur = fromDraft(); render(); }
    document.addEventListener('chronicle:customize-draft', onDraft);

    var src = el.getAttribute('data-preview-src') || '';
    (/^\/static\/js\/condition_looks\/preview\.js(\?v=[A-Za-z0-9._-]+)?$/.test(src) ? import(src) : Promise.reject(new Error('no preview source'))).then(function (m) {
      P = m; render();
      bookAbilities(campaignId, P).then(function (b) { book = b; if (alive && b) renderBench(); });
    }, function () {
      if (alive) el.innerHTML = '<p class="efl-hint" role="alert">The looks could not be loaded. Reload the page to try again.</p>';
    });

    return {
      destroy: function () {
        alive = false;
        views.forEach(function (v) { v.stop(); });
        document.removeEventListener('chronicle:customize-draft', onDraft);
      }
    };
  }

  Chronicle.register('effect-looks', {
    init: function (el) { el._effectLooks = create(el); },
    destroy: function (el) { if (el._effectLooks) el._effectLooks.destroy(); el._effectLooks = null; }
  });
})();
