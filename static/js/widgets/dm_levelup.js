/**
 * dm_levelup.js - the party card's level-up fold on the DM Screen: opening it
 * (for the whole party or for one hero), tonight's extras, and the start post.
 *
 * The panel is swapped by HTMX on every refresh, so the fold's controls call
 * in through inline handlers built Go-side (dmscreen/levelup_onclick.go), and
 * what the Director has typed lives here as a draft that dm_screen.js hands
 * back to restore() after each redraw. A refresh while the fold is open must
 * not cost anyone their extras.
 */
(function () {
  'use strict';

  window.Chronicle = window.Chronicle || {};
  var C = window.Chronicle;

  var MAX_EXTRAS = 12;
  var draft = null; // { open, ticks, extras, check, self }

  function foldOf(el) {
    var sec = el.closest ? el.closest('[data-dms-sec]') : null;
    return sec ? sec.querySelector('[data-dms-lu]') : null;
  }

  function heroBoxes(fold) {
    return Array.prototype.slice.call(fold.querySelectorAll('[data-lu-hero]'));
  }

  function rows(fold) {
    return Array.prototype.slice.call(fold.querySelectorAll('[data-lu-extra]'));
  }

  function entryBtn(fold) {
    var sec = fold.closest('[data-dms-sec]');
    return sec ? sec.querySelector('[data-dms-lu-open]') : null;
  }

  function showErr(fold, msg) {
    var e = fold.querySelector('[data-lu-err]');
    if (!e) return;
    e.textContent = msg || '';
    e.hidden = !msg;
  }

  // The draft is read from the fold itself, so it is never out of step with
  // what is on screen.
  function snapshot(fold) {
    var ticks = {};
    heroBoxes(fold).forEach(function (b) { ticks[b.getAttribute('data-lu-hero')] = b.checked; });
    var self = fold.querySelector('[data-lu-self]');
    draft = {
      open: !fold.hidden,
      ticks: ticks,
      extras: rows(fold).map(function (r) {
        return {
          name: r.querySelector('[data-lu-name]').value,
          desc: r.querySelector('[data-lu-desc]').value,
          aud: r.querySelector('[data-lu-aud]').value
        };
      }),
      check: fold.querySelector('[data-lu-check]').checked,
      self: self && !self.disabled ? self.checked : null
    };
  }

  function addRow(fold, vals) {
    var tpl = fold.querySelector('[data-lu-tpl]');
    var holder = fold.querySelector('[data-lu-extras]');
    if (!tpl || !holder || rows(fold).length >= MAX_EXTRAS) return null;
    var node = tpl.content.firstElementChild.cloneNode(true);
    if (vals) {
      node.querySelector('[data-lu-name]').value = vals.name || '';
      node.querySelector('[data-lu-desc]').value = vals.desc || '';
      var sel = node.querySelector('[data-lu-aud]');
      sel.value = vals.aud || 'everyone';
      if (sel.value !== (vals.aud || 'everyone')) sel.value = 'everyone';
    }
    holder.appendChild(node);
    var add = fold.querySelector('[data-lu-add]');
    if (add) add.hidden = rows(fold).length >= MAX_EXTRAS;
    return node;
  }

  function setOpen(fold, on) {
    fold.hidden = !on;
    var b = entryBtn(fold);
    if (b) b.setAttribute('aria-expanded', on ? 'true' : 'false');
  }

  function paint(fold, d) {
    heroBoxes(fold).forEach(function (b) {
      var id = b.getAttribute('data-lu-hero');
      if (Object.prototype.hasOwnProperty.call(d.ticks, id)) b.checked = d.ticks[id];
    });
    rows(fold).forEach(function (r) { r.remove(); });
    (d.extras || []).forEach(function (x) { addRow(fold, x); });
    fold.querySelector('[data-lu-check]').checked = !!d.check;
    var self = fold.querySelector('[data-lu-self]');
    if (self && !self.disabled && d.self !== null) self.checked = !!d.self;
  }

  // Back to what the server drew: ticks as defaulted, no extras.
  function reset(fold) {
    heroBoxes(fold).forEach(function (b) { b.checked = b.defaultChecked; });
    rows(fold).forEach(function (r) { r.remove(); });
    var add = fold.querySelector('[data-lu-add]');
    if (add) add.hidden = false;
    fold.querySelector('[data-lu-check]').checked = fold.querySelector('[data-lu-check]').defaultChecked;
    var self = fold.querySelector('[data-lu-self]');
    if (self) self.checked = self.defaultChecked;
    showErr(fold, '');
  }

  function reveal(fold) {
    setOpen(fold, true);
    fold.classList.remove('dms-lu-enter');
    // Reflow so the entrance plays again on a second opening.
    void fold.offsetWidth;
    fold.classList.add('dms-lu-enter');
    if (fold.scrollIntoView) fold.scrollIntoView({ block: 'nearest' });
  }

  // heroId ticks that hero alone (a hero's own "Level up"); with none the
  // button is the party's, and it opens the fold or folds it shut again.
  function open(btn, heroId) {
    var fold = foldOf(btn);
    if (!fold) return;
    if (heroId) {
      reset(fold);
      heroBoxes(fold).forEach(function (b) { b.checked = b.getAttribute('data-lu-hero') === heroId; });
      reveal(fold);
      snapshot(fold);
      return;
    }
    if (!fold.hidden) { close(btn); return; }
    reset(fold);
    reveal(fold);
    snapshot(fold);
  }

  function close(btn) {
    var fold = btn.closest('[data-dms-lu]') || foldOf(btn);
    if (!fold) return;
    setOpen(fold, false);
    draft = null;
    var b = entryBtn(fold);
    if (b) b.focus({ preventScroll: true });
  }

  function add(btn) {
    var fold = btn.closest('[data-dms-lu]');
    if (!fold) return;
    var node = addRow(fold);
    if (node) node.querySelector('[data-lu-name]').focus({ preventScroll: true });
    snapshot(fold);
  }

  function remove(btn) {
    var fold = btn.closest('[data-dms-lu]');
    var row = btn.closest('[data-lu-extra]');
    if (!fold || !row) return;
    row.remove();
    var addBtn = fold.querySelector('[data-lu-add]');
    if (addBtn) addBtn.hidden = false;
    snapshot(fold);
  }

  function touch(el) {
    var fold = el.closest ? el.closest('[data-dms-lu]') : null;
    if (fold) snapshot(fold);
  }

  function body(fold) {
    var ids = heroBoxes(fold).filter(function (b) { return b.checked; }).map(function (b) { return b.getAttribute('data-lu-hero'); });
    var extras = [];
    var bad = null;
    rows(fold).forEach(function (r) {
      var name = r.querySelector('[data-lu-name]').value.trim();
      var desc = r.querySelector('[data-lu-desc]').value.trim();
      var who = r.querySelector('[data-lu-aud]').value;
      if (!name && !desc) return; // a row left blank is not an extra
      if (!name) { bad = r; return; }
      extras.push({
        name: name,
        description: desc,
        audience: who === 'everyone' ? { kind: 'everyone' } : { kind: 'players', userIds: [who] }
      });
    });
    var self = fold.querySelector('[data-lu-self]');
    var out = {
      target: parseInt(fold.getAttribute('data-target'), 10) || 0,
      heroIds: ids,
      extras: extras,
      checkPicks: fold.querySelector('[data-lu-check]').checked
    };
    // Sent only when changed, so an untouched switch leaves the campaign
    // setting alone.
    if (self && !self.disabled && self.checked !== self.defaultChecked) out.selfServe = self.checked;
    return { payload: out, bad: bad };
  }

  function start(btn) {
    var fold = btn.closest('[data-dms-lu]');
    if (!fold) return;
    var b = body(fold);
    if (!b.payload.heroIds.length) { showErr(fold, 'Tick at least one hero.'); return; }
    if (b.bad) {
      showErr(fold, 'Give each extra a name.');
      b.bad.querySelector('[data-lu-name]').focus({ preventScroll: true });
      return;
    }
    showErr(fold, '');
    btn.disabled = true;
    C.apiFetch(fold.getAttribute('data-url'), { method: 'POST', body: b.payload }).then(function (r) {
      if (r.ok) {
        draft = null;
        if (C.notify) C.notify('Level-up night started.', 'success');
        if (window.htmx) window.htmx.trigger(document.body, 'dms-refresh');
        return null;
      }
      return r.json().catch(function () { return {}; }).then(function (j) {
        showErr(fold, (j && j.message) || 'That could not be started. Try again.');
      });
    }).catch(function () {
      showErr(fold, 'That could not be started. Try again.');
    }).then(function () { btn.disabled = false; });
  }

  // Called by dm_screen.js after the panel is redrawn: an open fold comes back
  // as it was left.
  function restore(rootEl) {
    if (!draft || !draft.open || !rootEl) return;
    var fold = rootEl.querySelector('[data-dms-lu]');
    if (!fold) return;
    paint(fold, draft);
    setOpen(fold, true);
  }

  // The game-night page's "Level up the party": opens the screen and its party
  // card, then the fold, from outside the screen.
  function fromNight() {
    var host = document.querySelector('[data-widget="dm-screen"][data-tb-tool="dms"]');
    var api = host && host._dmsApi;
    if (!api || !api.open) return false;
    api.open('party').then(function (card) {
      var fold = card && card.querySelector('[data-dms-lu]');
      if (!fold) return;
      reset(fold);
      reveal(fold);
      snapshot(fold);
    });
    return true;
  }

  C.dmsLevelUp = {
    open: open, close: close, add: add, remove: remove, touch: touch, start: start,
    restore: restore, fromNight: fromNight
  };
})();
