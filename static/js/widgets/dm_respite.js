/**
 * dm_respite.js - the party card's respite on the DM Screen: opening the
 * preview, the press, and its Undo.
 *
 * The panel is swapped by HTMX on every refresh, so the controls call in
 * through inline handlers built Go-side (dmscreen/respite.templ), and the
 * fold's ticks live here as a draft that dm_screen.js hands back to
 * restore() after each redraw. The server works the respite out again from
 * each sheet as it is at the press, so the preview is never what gets
 * written.
 */
(function () {
  'use strict';

  window.Chronicle = window.Chronicle || {};
  var C = window.Chronicle;

  var draft = null; // { open, leave: {id: true}, moveDate }
  var busy = false;

  function foldOf(el) {
    var sec = el && el.closest ? el.closest('[data-dms-sec]') : null;
    return sec ? sec.querySelector('[data-dms-rest]') : null;
  }

  function entryOf(fold) {
    var sec = fold.closest('[data-dms-sec]');
    return sec ? sec.querySelector('[data-dms-rest-open]') : null;
  }

  // A refusal's own words are shown when it has some.
  function post(url, body) {
    if (!C.apiFetch) return Promise.reject(new Error('Chronicle didn’t answer.'));
    return C.apiFetch(url, { method: 'POST', body: body }).then(function (r) {
      return r.json().catch(function () { return {}; }).then(function (j) {
        if (!r.ok) {
          var e = new Error((j && (j.message || j.error)) || 'Chronicle didn’t take it.');
          // A 4xx is a refusal before anything was written; anything else may
          // have landed with only the answer lost.
          e.refused = r.status >= 400 && r.status < 500;
          throw e;
        }
        return j;
      });
    }, function () { throw new Error('Chronicle didn’t answer.'); });
  }

  function say(msg, kind, opts) {
    if (C.notify) C.notify(msg, kind, opts);
  }

  function refresh() {
    if (window.htmx) window.htmx.trigger(document.body, 'dms-refresh');
  }

  function read(fold) {
    var leave = {};
    Array.prototype.forEach.call(fold.querySelectorAll('[data-rest-hero]'), function (b) {
      if (!b.checked) leave[b.getAttribute('data-rest-hero')] = true;
    });
    var d = fold.querySelector('[data-rest-date]');
    return { open: !fold.hidden, leave: leave, moveDate: d ? d.checked : false };
  }

  function show(fold, on) {
    fold.hidden = !on;
    var b = entryOf(fold);
    if (b) b.setAttribute('aria-expanded', on ? 'true' : 'false');
  }

  function err(fold, msg) {
    var p = fold.querySelector('[data-rest-err]');
    if (!p) return;
    p.textContent = msg || '';
    p.hidden = !msg;
  }

  function open(btn) {
    var fold = foldOf(btn);
    if (!fold) return;
    var opening = fold.hidden;
    show(fold, opening);
    if (opening) {
      err(fold, '');
      fold.classList.remove('dms-lu-enter');
      void fold.offsetWidth;
      fold.classList.add('dms-lu-enter');
      var go = fold.querySelector('[data-rest-take]');
      if (go) go.focus();
    }
    draft = read(fold);
  }

  function close(btn) {
    var fold = foldOf(btn);
    if (!fold) return;
    show(fold, false);
    draft = null;
    var b = entryOf(fold);
    if (b) b.focus();
  }

  // A hero left out doesn't roll, so the projects line follows the ticks.
  function countRolls(fold) {
    var line = fold.querySelector('[data-rest-projects]');
    if (!line) return;
    var all = Number(line.getAttribute('data-rest-projects')) || 0;
    if (!all) return;
    var n = all;
    Array.prototype.forEach.call(fold.querySelectorAll('[data-rest-hero]'), function (b) {
      if (!b.checked) n -= Number(b.getAttribute('data-rest-rolls')) || 0;
    });
    line.textContent = n < 1 ? 'None get a roll' : n === 1 ? '1 in progress gets its roll' : n + ' in progress get their roll';
  }

  function touch(el) {
    var fold = el && el.matches && el.matches('[data-dms-rest]') ? el : foldOf(el);
    if (!fold) return;
    draft = read(fold);
    countRolls(fold);
  }

  function undo(url, list) {
    post(url + '/undo', { undo: list }).then(function (r) {
      say(r.message || 'Put the heroes’ numbers back.', 'success');
      refresh();
    }, function (e) {
      say('Not undone. ' + e.message, 'error');
    });
  }

  function take(btn) {
    var fold = foldOf(btn);
    if (!fold || busy) return;
    var url = fold.getAttribute('data-url');
    var d = read(fold);
    busy = true;
    btn.disabled = true;
    btn.textContent = 'Resting…';
    err(fold, '');
    post(url, { leave: Object.keys(d.leave), moveDate: d.moveDate }).then(function (r) {
      busy = false;
      draft = null;
      var list = r.undo || [];
      var kind = r.failed && r.failed.length ? 'warning' : 'success';
      say(r.message || 'The party took a respite.', kind, list.length ? { undo: function () { undo(url, list); } } : undefined);
      refresh();
    }, function (e) {
      busy = false;
      btn.disabled = false;
      btn.textContent = 'Take the respite';
      // A second respite rolls projects and moves the date again, and neither
      // can be undone, so an unconfirmed one is never offered as a blind retry.
      if (e.refused) err(fold, 'Nothing changed. ' + e.message + ' Try again.');
      else err(fold, 'Couldn’t confirm the respite. It may have gone through: check a hero’s Stamina and the date before pressing again.');
    });
  }

  // After a redraw the fold comes back as it was: open, with the same ticks.
  function restore(root) {
    if (!draft || !root) return;
    var fold = root.querySelector('[data-dms-rest]');
    if (!fold) { draft = null; return; }
    Array.prototype.forEach.call(fold.querySelectorAll('[data-rest-hero]'), function (b) {
      b.checked = !draft.leave[b.getAttribute('data-rest-hero')];
    });
    var dt = fold.querySelector('[data-rest-date]');
    if (dt) dt.checked = draft.moveDate;
    countRolls(fold);
    show(fold, draft.open);
  }

  C.dmsRespite = { open: open, close: close, touch: touch, take: take, restore: restore, _read: read };
})();
