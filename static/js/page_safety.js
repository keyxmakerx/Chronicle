/**
 * page_safety.js -- small helpers for undo on world pages.
 *
 * 1. History rows carry <time data-page-time datetime="..."> with a UTC
 *    fallback label; this rewrites them in the reader's own time zone as
 *    "Today 21:14", "Yesterday 18:02" or "28 Sep".
 * 2. After a page is deleted the server redirects to the page list with
 *    ?trashed=<id>; this shows "Moved to Trash" with an Undo button that
 *    restores it, and drops the parameter so a reload doesn't repeat it.
 *    ?notes=<n> (set when the page had Player Notes) adds "with its n notes".
 *    Another kind of thing (a game night) adds &kind=<kind>, on whichever
 *    campaign page its delete lands, and restores through the Trash's
 *    route for that kind.
 * 3. A page opened at #history (the sidebar's Page history) opens the History
 *    side bar on the page's words, as the History button does.
 * 4. Sheet history: a page opened at #sheet-history (where a put-back lands)
 *    opens the side bar on the sheet's changes.
 * 5. The History side bar (either drawer): its close button and Escape close
 *    it, it takes focus as it opens, and only one is open at a time.
 */
(function () {
  'use strict';

  var MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];

  function pad(n) { return n < 10 ? '0' + n : String(n); }

  function sameDay(a, b) {
    return a.getFullYear() === b.getFullYear() && a.getMonth() === b.getMonth() && a.getDate() === b.getDate();
  }

  function label(d) {
    var now = new Date();
    var yesterday = new Date(now.getFullYear(), now.getMonth(), now.getDate() - 1);
    var hm = pad(d.getHours()) + ':' + pad(d.getMinutes());
    if (sameDay(d, now)) return 'Today ' + hm;
    if (sameDay(d, yesterday)) return 'Yesterday ' + hm;
    var s = d.getDate() + ' ' + MONTHS[d.getMonth()];
    return d.getFullYear() === now.getFullYear() ? s : s + ' ' + d.getFullYear();
  }

  function localizeTimes(root) {
    var els = (root || document).querySelectorAll('time[data-page-time]');
    for (var i = 0; i < els.length; i++) {
      var d = new Date(els[i].getAttribute('datetime'));
      if (!isNaN(d.getTime())) {
        els[i].textContent = label(d);
        els[i].title = d.toLocaleString();
      }
    }
  }

  function offerUndo() {
    var params = new URLSearchParams(window.location.search);
    var id = params.get('trashed');
    var kind = params.get('kind') || '';
    var m = kind
      ? window.location.pathname.match(/^\/campaigns\/([^/]+)\//)
      : window.location.pathname.match(/^\/campaigns\/([^/]+)\/entities\/?$/);
    if (!id || !m || !window.Chronicle || !Chronicle.notify) return;
    if (kind && !/^[a-z-]+$/.test(kind)) return;

    var notes = parseInt(params.get('notes'), 10);
    var withNotes = notes > 0 ? ' with its ' + notes + (notes === 1 ? ' note' : ' notes') : '';
    params.delete('trashed');
    params.delete('notes');
    params.delete('kind');
    var rest = params.toString();
    history.replaceState(history.state, '', window.location.pathname + (rest ? '?' + rest : ''));

    Chronicle.notify('Moved to Trash' + withNotes + '.', 'success', { duration: 10000, action: { label: 'Undo', onClick: function (btn) {
      btn.disabled = true;
      var path = '/campaigns/' + encodeURIComponent(m[1]) + '/trash/' + (kind ? kind + '/' : '') + encodeURIComponent(id) + '/restore';
      Chronicle.apiFetch(path, {
        method: 'POST',
      })
        .then(function (res) {
          if (!res.ok) throw new Error('restore failed: ' + res.status);
          return res.json();
        })
        .then(function (data) {
          window.location.href = data.url;
        })
        .catch(function () {
          btn.disabled = false;
          Chronicle.notify('Could not put it back. It is still in Campaign settings > Trash.', 'error');
        });
    } } });
  }

  function openHistory() {
    if (window.location.hash !== '#history') return;
    var slot = document.getElementById('page-history-slot');
    var m = window.location.pathname.match(/^(\/campaigns\/[^/]+\/entities\/[^/]+)\/?$/);
    if (!slot || !m || !window.htmx) return;
    // Seen once: a reload or Back must not reopen what was closed.
    history.replaceState(history.state, '', window.location.pathname + window.location.search);
    window.htmx.ajax('GET', m[1] + '/history', { target: slot });
  }

  // Sheet history: a put-back reloads the page with #sheet-history (and how
  // many parts were left because they changed again, or couldn't be set),
  // which opens the drawer.
  function openSheetHistory() {
    if (window.location.hash !== '#sheet-history') return;
    var slot = document.getElementById('sheet-history-slot');
    var base = slot && slot.getAttribute('data-sheet-history-url');
    if (!slot || !base || !window.htmx) return;
    var params = new URLSearchParams(window.location.search);
    var note = new URLSearchParams();
    var skipped = parseInt(params.get('sheet_skipped') || '', 10);
    var held = parseInt(params.get('sheet_held') || '', 10);
    if (skipped > 0) note.set('skipped', String(skipped));
    if (held > 0) note.set('held', String(held));
    if (params.get('sheet_none') === '1') note.set('none', '1');
    params.delete('sheet_skipped');
    params.delete('sheet_held');
    params.delete('sheet_none');
    params.delete('sheet_put');
    var rest = params.toString(), q = note.toString();
    history.replaceState(history.state, '', window.location.pathname + (rest ? '?' + rest : ''));
    window.htmx.ajax('GET', base + (q ? '?' + q : ''), { target: slot });
  }

  function closeHistory() {
    [].forEach.call(document.querySelectorAll('.shx'), function (d) { d.remove(); });
  }

  document.addEventListener('click', function (e) {
    if (e.target.closest && e.target.closest('[data-shx-close]')) closeHistory();
  });
  document.addEventListener('keydown', function (e) {
    if (e.key === 'Escape' && document.querySelector('.shx') && !e.defaultPrevented) closeHistory();
  });
  // The side bar takes focus as it opens, so a keyboard reader lands in it,
  // and a newly opened one closes any other. A tab or a picked version swaps
  // the drawer in place and keeps focus where it was.
  document.addEventListener('htmx:afterSwap', function (e) {
    var slot = e.target;
    if (!slot || (slot.id !== 'sheet-history-slot' && slot.id !== 'page-history-slot')) return;
    var fresh = slot.querySelector('.shx');
    if (!fresh) return;
    [].forEach.call(document.querySelectorAll('.shx'), function (d) { if (d !== fresh) d.remove(); });
    var x = fresh.querySelector('[data-shx-close]');
    if (x) x.focus();
  });

  function init() {
    localizeTimes(document);
    offerUndo();
    openHistory();
    openSheetHistory();
  }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', init);
  } else {
    init();
  }
  document.addEventListener('htmx:afterSwap', function (e) { localizeTimes(e.target); });
  // hx-boost navigation into the page list arrives without a page load.
  document.addEventListener('htmx:afterSettle', function () { offerUndo(); openHistory(); openSheetHistory(); });
  window.addEventListener('hashchange', openHistory);
  window.addEventListener('hashchange', openSheetHistory);
})();
