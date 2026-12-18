/**
 * effect_looks.js: Customize's "Tokens and effects" tab (the "effect-looks"
 * widget, effect_looks_section.templ). How each condition looks on a token
 * in Foundry unless something closer says otherwise, which looks heroes may
 * pick for themselves, whether restrained is guessed from an ability's name,
 * and looks set on an ability by name wherever it is used.
 *
 * The choices are one draft section, "effectlooks", holding the whole setting
 * as the owner leaves it: { defaults, offered, abilities, no_guess,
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
    ['defaults', 'offered', 'abilities'].forEach(function (k) {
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

  function create(el) {
    var campaignId = el.getAttribute('data-campaign-id') || '';
    var tabUrl = '/campaigns/' + encodeURIComponent(campaignId) + '/customize/x/tokens-effects';
    var base = tidy(parse(el.getAttribute('data-current')));
    var cur = fromDraft();
    var P = null, views = [], alive = true, adding = '';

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

    function render() {
      if (!alive || !P) return;
      var keep = document.activeElement && el.contains(document.activeElement) ? keyOf(document.activeElement) : '';
      views.forEach(function (v) { v.stop(); }); views = [];
      el.innerHTML =
        '<p class="efl-lede">How conditions look on tokens in Foundry. A creature’s or hero’s own pick wins, then an ability’s look set here, then the condition’s look. Save with the bar below.</p>' +
        '<section class="efl-sec" aria-labelledby="efl-h-conds"><h2 class="efl-h" id="efl-h-conds">Each condition</h2>' +
        '<p class="efl-hint">The look a condition shows when nothing closer picks one.</p>' + conditionsHtml() +
        '<label class="efl-switch"><input type="checkbox" data-efl-guess' + (cur.no_guess ? '' : ' checked') + '><span><span class="efl-strong">Guess restrained from the ability’s name</span>' +
        '<span class="efl-what">A net, rope or web throws the net; earth or stone raises the rocks; iron or chains bring the manacles; spirits, ghosts or telekinesis bind with ghostly cuffs.</span></span></label></section>' +
        '<section class="efl-sec" aria-labelledby="efl-h-abs"><h2 class="efl-h" id="efl-h-abs">Abilities</h2>' +
        '<p class="efl-hint">A look set on an ability is used whoever uses it, unless their own page picks another. Name it as it is written on the stat block or sheet.</p>' + abilitiesHtml() + '</section>' +
        '<section class="efl-sec" aria-labelledby="efl-h-one"><h2 class="efl-h" id="efl-h-one">One creature or hero</h2>' +
        '<p class="efl-hint">A boss can wear looks of its own: open its page, press <span class="efl-strong">Editor</span> on its picture, then <span class="efl-strong">Effects</span>. Its own look wins over everything here. Heroes choose theirs the same way, from the looks offered above.</p></section>';
      Array.prototype.forEach.call(el.querySelectorAll('.efl-tile'), function (b) {
        views.push(P.preview(b.querySelector('canvas'), b.getAttribute('data-efl-k'), b.getAttribute('data-efl-look')));
      });
      Array.prototype.forEach.call(el.querySelectorAll('[data-efl-mini]'), function (c) {
        views.push(P.preview(c, c.getAttribute('data-efl-mini'), c.getAttribute('data-efl-look')));
      });
      if (keep) { var f = el.querySelector(keep); if (f) f.focus({ preventScroll: true }); }
    }
    // Redrawing keeps focus on the same control.
    function keyOf(a) {
      var attrs = ['data-efl-offer', 'data-efl-ablook', 'data-efl-addk', 'data-efl-rename', 'data-efl-drop'];
      if (a.hasAttribute('data-efl-default')) return '[data-efl-default][data-efl-k="' + a.getAttribute('data-efl-k') + '"][aria-checked="true"]';
      if (a.hasAttribute('data-efl-newname')) return '[data-efl-newname]';
      if (a.hasAttribute('data-efl-guess')) return '[data-efl-guess]';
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
      var b = e.target.closest && e.target.closest('button');
      if (!b || !el.contains(b)) return;
      if (b.hasAttribute('data-efl-default')) { if (b.getAttribute('aria-checked') !== 'true') setDefault(b.getAttribute('data-efl-k'), b.getAttribute('data-efl-look')); }
      else if (b.hasAttribute('data-efl-offer')) toggleOffer(b.getAttribute('data-efl-k'), b.getAttribute('data-efl-offer'));
      else if (b.hasAttribute('data-efl-drop')) drop(b.getAttribute('data-efl-drop'), b);
      else if (b.hasAttribute('data-efl-unpair')) { var ab = b.getAttribute('data-efl-unpair'), k = b.getAttribute('data-efl-k'); change(function () { delete cur.abilities[ab][k]; }); }
    });
    el.addEventListener('change', function (e) {
      var t = e.target;
      if (t.hasAttribute('data-efl-guess')) change(function () { if (t.checked) delete cur.no_guess; else cur.no_guess = true; });
      else if (t.hasAttribute('data-efl-ablook')) { var ab = t.getAttribute('data-efl-ablook'), k = t.getAttribute('data-efl-k'); change(function () { cur.abilities[ab][k] = t.value; }); }
      else if (t.hasAttribute('data-efl-addk') && t.value) { var a2 = t.getAttribute('data-efl-addk'), k2 = t.value; change(function () { cur.abilities[a2][k2] = P.looksFor(k2)[0]; }); }
      else if (t.hasAttribute('data-efl-rename')) rename(t.getAttribute('data-efl-rename'), t.value);
    });
    el.addEventListener('input', function (e) { if (e.target.hasAttribute('data-efl-newname')) adding = e.target.value; });
    el.addEventListener('submit', function (e) {
      if (!e.target.hasAttribute('data-efl-add')) return;
      e.preventDefault();
      addAbility(adding);
    });
    // Arrow keys move along one condition's looks, so each is one tab stop.
    el.addEventListener('keydown', function (e) {
      var b = e.target.closest && e.target.closest('[data-efl-default]');
      if (!b) return;
      var d = e.key === 'ArrowRight' || e.key === 'ArrowDown' ? 1 : e.key === 'ArrowLeft' || e.key === 'ArrowUp' ? -1 : 0;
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
