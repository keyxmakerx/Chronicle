/**
 * jot_capture.js -- the writing line at the foot of the Jot notes panel in
 * an outside app's frame (the Foundry jot window).
 *
 * A jot always belongs to a page, so the line names the page it will land
 * on: whatever the app says is in front of the player (an open sheet, their
 * selected token, the scene's journal, their own hero), or a page they
 * picked. The name is a quiet word; clicking it opens a page search with
 * recent pages first. Enter saves; with no page yet, Enter opens the search
 * and keeps the words.
 *
 * Names come from Chronicle (the page preview), never from the app, so the
 * line only ever offers a page this player can open.
 *
 * The widget "jot-capture" (loaded on sight, ADR-063) is mounted by notes.js
 * in the frame's panel. It follows the app's answer itself
 * (window "chronicle:jot-target", the latest kept on Chronicle.jotTarget by
 * notes_embed.js), falling back to data-entity-id, the page in view. A saved
 * jot is announced with a bubbling "chronicle:jot-captured" {note, page}.
 *
 * Also exposes Chronicle.JotCapture.mount(el, opts) -> { setTarget, destroy }.
 */
(function () {
  'use strict';

  var RECENT_KEY = 'chronicle_jots_recent';
  var RECENT_MAX = 5;
  var WHY = {
    sheet: 'the open sheet',
    token: 'your selected token',
    scene: 'this scene',
    hero: 'your hero',
    page: 'this page'
  };

  function readRecent(cid) {
    try {
      var all = JSON.parse(localStorage.getItem(RECENT_KEY) || '{}');
      var list = all && Array.isArray(all[cid]) ? all[cid] : [];
      return list.filter(function (p) { return p && typeof p.id === 'string' && typeof p.name === 'string'; });
    } catch (e) { return []; }
  }

  function keepRecent(cid, page) {
    try {
      var all = JSON.parse(localStorage.getItem(RECENT_KEY) || '{}') || {};
      var list = readRecent(cid).filter(function (p) { return p.id !== page.id; });
      list.unshift({ id: page.id, name: page.name });
      all[cid] = list.slice(0, RECENT_MAX);
      localStorage.setItem(RECENT_KEY, JSON.stringify(all));
    } catch (e) { /* not remembered */ }
  }

  /**
   * @param {HTMLElement} el - the foot to draw into
   * @param {{campaignId: string, onSaved: function(Object, {id: string, name: string})}} opts
   */
  function mount(el, opts) {
    var cid = opts.campaignId;
    var base = '/campaigns/' + encodeURIComponent(cid);
    var esc = Chronicle.escapeHtml;
    // target: the page the next jot lands on, {id, name, source}; name is ''
    // until Chronicle names it. app: the last one the app sent, so a pick
    // holds until the app's own answer changes.
    var target = null;
    var app = null;
    var seq = 0;
    var searchSeq = 0;
    var searchTimer = 0;
    var saving = false;

    el.classList.add('jot-capture');
    el.innerHTML =
      '<input type="text" class="jot-capture-input" placeholder="Write a jot" aria-label="New jot" autocomplete="off">' +
      '<div class="jot-capture-row">' +
      '<span class="jot-capture-on">Jot on</span>' +
      '<button type="button" class="jot-capture-target" aria-haspopup="dialog" aria-expanded="false"></button>' +
      '<span class="jot-capture-why"></span>' +
      '<span class="jot-capture-hint">Enter to save</span>' +
      '</div>' +
      '<div class="jot-capture-pick" role="dialog" aria-label="Choose a page" hidden>' +
      '<input type="text" class="jot-capture-find" placeholder="Find a page" aria-label="Find a page" autocomplete="off">' +
      '<div class="jot-capture-list" role="listbox" aria-label="Pages"></div>' +
      '</div>';

    var input = el.querySelector('.jot-capture-input');
    var targetBtn = el.querySelector('.jot-capture-target');
    var why = el.querySelector('.jot-capture-why');
    var pick = el.querySelector('.jot-capture-pick');
    var find = el.querySelector('.jot-capture-find');
    var list = el.querySelector('.jot-capture-list');

    function paint() {
      var named = target && target.name;
      targetBtn.textContent = named ? target.name : 'choose a page';
      targetBtn.classList.toggle('is-empty', !named);
      why.textContent = named && WHY[target.source] ? '· ' + WHY[target.source] : '';
    }

    /**
     * Ask Chronicle for the page's name. A page this player can't open (404
     * or 403) is dropped; any other failure keeps the page unnamed, and Enter
     * asks again, so a passing error doesn't lose it. then runs once named.
     */
    function name(t, then) {
      var mine = ++seq;
      target = { id: t.id, name: '', source: t.source };
      paint();
      Chronicle.apiFetch(base + '/entities/' + encodeURIComponent(t.id) + '/preview').then(function (r) {
        if (r.status === 404 || r.status === 403) return null;
        if (!r.ok) throw new Error('HTTP ' + r.status);
        return r.json();
      }).then(function (d) {
        if (mine !== seq) return;
        target = d && d.name ? { id: t.id, name: String(d.name), source: t.source } : null;
        paint();
        if (target && then) then();
      }).catch(function () {
        if (mine === seq) { target = { id: t.id, name: '', source: t.source, unnamed: true }; paint(); }
      });
    }

    /** The app says what is in front of the player now ({entityId, source}). */
    function setTarget(t) {
      var id = t && typeof t.entityId === 'string' ? t.entityId : '';
      var source = t && typeof t.source === 'string' ? t.source : '';
      var key = id + '|' + source;
      if (app === key) return;
      app = key;
      if (!id) { seq++; target = null; paint(); return; }
      name({ id: id, source: source });
    }

    function row(p, i) {
      return '<button type="button" role="option" class="jot-capture-opt" data-i="' + i + '">' + esc(p.name) +
        (p.type ? ' <span class="jot-capture-type">' + esc(p.type) + '</span>' : '') + '</button>';
    }

    // shown: the rows on screen; listFor: the words they answer ('' for
    // Recent), so Enter never picks a row from an older search.
    var shown = [];
    var listFor = '';
    var chooseWhenListed = false;
    function showList(groups) {
      shown = [];
      var html = '';
      groups.forEach(function (g) {
        if (!g.items.length) return;
        html += '<div class="jot-capture-group">' + esc(g.label) + '</div>';
        g.items.forEach(function (p) { html += row(p, shown.length); shown.push(p); });
      });
      list.innerHTML = html || '<p class="jot-capture-none">' + esc(groups.empty || 'Type to find a page.') + '</p>';
    }

    function showRecent() {
      listFor = '';
      var g = [{ label: 'Recent', items: readRecent(cid) }];
      g.empty = 'Type two letters or more to find a page.';
      showList(g);
    }

    function search() {
      var q = find.value.trim();
      if (q.length < 2) {
        searchSeq++;
        showRecent();
        if (chooseWhenListed) { chooseWhenListed = false; if (shown.length) choose(shown[0]); }
        return;
      }
      var mine = ++searchSeq;
      Chronicle.apiFetch(base + '/entities/search?pages=1&q=' + encodeURIComponent(q)).then(function (r) {
        if (!r.ok) throw new Error('HTTP ' + r.status);
        return r.json();
      }).then(function (d) {
        if (mine !== searchSeq) return;
        var items = ((d && d.results) || []).filter(function (p) { return p && p.id && p.name; })
          .map(function (p) { return { id: String(p.id), name: String(p.name), type: p.type_name ? String(p.type_name) : '' }; });
        var g = [{ label: 'Pages', items: items }];
        g.empty = 'No page by that name.';
        showList(g);
        listFor = q;
        if (chooseWhenListed && find.value.trim() === q) {
          chooseWhenListed = false;
          if (shown.length) choose(shown[0]);
        }
      }).catch(function () {
        if (mine !== searchSeq) return;
        var none = [];
        none.empty = 'Chronicle couldn’t search just now.';
        showList(none);
        listFor = q;
        chooseWhenListed = false;
      });
    }

    function openPick() {
      chooseWhenListed = false;
      pick.hidden = false;
      targetBtn.setAttribute('aria-expanded', 'true');
      find.value = '';
      showRecent();
      find.focus({ preventScroll: true });
    }

    function closePick(back) {
      if (pick.hidden) return;
      pick.hidden = true;
      targetBtn.setAttribute('aria-expanded', 'false');
      if (back) input.focus({ preventScroll: true });
    }

    function choose(p) {
      seq++;
      target = { id: p.id, name: p.name, source: 'picked' };
      paint();
      closePick(true);
    }

    function save() {
      var text = input.value.trim();
      if (!text || saving) return;
      if (target && target.unnamed) { name(target, save); return; }
      if (!target || !target.name) { openPick(); return; }
      var to = { id: target.id, name: target.name };
      saving = true;
      input.disabled = true;
      Chronicle.apiFetch(base + '/notes', {
        method: 'POST',
        body: { title: '', entityId: to.id, content: [{ type: 'text', value: text }] }
      }).then(function (r) {
        if (!r.ok) throw new Error('HTTP ' + r.status);
        return r.json();
      }).then(function (note) {
        input.value = '';
        keepRecent(cid, to);
        if (opts.onSaved) opts.onSaved(note, to);
      }).catch(function () {
        // The words stay in the line, so pressing Enter again retries.
        if (Chronicle.notify) Chronicle.notify('That jot didn’t save. Your words are still there; press Enter to try again.', 'error');
      }).then(function () {
        saving = false;
        input.disabled = false;
        input.focus({ preventScroll: true });
      });
    }

    function onInputKey(e) {
      if (e.key === 'Enter' && !e.isComposing) { e.preventDefault(); save(); }
    }
    function onTarget() { if (pick.hidden) openPick(); else closePick(true); }
    function onTargetKey(e) {
      if (e.key === 'Escape' && !pick.hidden) { e.preventDefault(); e.stopPropagation(); closePick(true); }
    }
    function onFind() {
      clearTimeout(searchTimer);
      searchTimer = setTimeout(search, 180);
    }
    function onFindKey(e) {
      if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); closePick(true); }
      else if (e.key === 'ArrowDown') {
        var first = list.querySelector('.jot-capture-opt');
        if (first) { e.preventDefault(); first.focus(); }
      } else if (e.key === 'Enter') {
        e.preventDefault();
        var q = find.value.trim();
        if (q.length < 2) q = '';
        if (listFor === q) { if (shown.length) choose(shown[0]); return; }
        // The list is for older words: search now and take the first answer.
        clearTimeout(searchTimer);
        chooseWhenListed = true;
        search();
      }
    }
    function onListKey(e) {
      var opt = e.target.closest && e.target.closest('.jot-capture-opt');
      if (!opt) return;
      var all = Array.prototype.slice.call(list.querySelectorAll('.jot-capture-opt'));
      var i = all.indexOf(opt);
      if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); closePick(true); }
      else if (e.key === 'ArrowDown') { e.preventDefault(); (all[i + 1] || opt).focus(); }
      else if (e.key === 'ArrowUp') { e.preventDefault(); (all[i - 1] || find).focus(); }
    }
    function onListClick(e) {
      var opt = e.target.closest && e.target.closest('.jot-capture-opt');
      if (opt) choose(shown[+opt.dataset.i]);
    }
    function onDocDown(e) {
      if (!pick.hidden && !pick.contains(e.target) && e.target !== targetBtn) closePick(false);
    }

    input.addEventListener('keydown', onInputKey);
    targetBtn.addEventListener('click', onTarget);
    targetBtn.addEventListener('keydown', onTargetKey);
    find.addEventListener('input', onFind);
    find.addEventListener('keydown', onFindKey);
    list.addEventListener('keydown', onListKey);
    list.addEventListener('click', onListClick);
    document.addEventListener('pointerdown', onDocDown, true);
    paint();

    return {
      setTarget: setTarget,
      destroy: function () {
        seq++;
        searchSeq++;
        clearTimeout(searchTimer);
        document.removeEventListener('pointerdown', onDocDown, true);
        el.innerHTML = '';
      }
    };
  }

  window.Chronicle = window.Chronicle || {};
  Chronicle.JotCapture = { mount: mount, WHY: WHY };

  Chronicle.register('jot-capture', {
    init: function (el, config) {
      var cap = mount(el, {
        campaignId: String(config.campaignId || ''),
        onSaved: function (note, page) {
          el.dispatchEvent(new CustomEvent('chronicle:jot-captured', { bubbles: true, detail: { note: note, page: page } }));
        }
      });
      var inView = String(config.entityId || '');
      cap.setTarget(Chronicle.jotTarget || { entityId: inView, source: inView ? 'page' : '' });
      function onTarget(e) { cap.setTarget(e.detail); }
      window.addEventListener('chronicle:jot-target', onTarget);
      el._jotCapture = cap;
      el._jotCaptureOnTarget = onTarget;
    },
    destroy: function (el) {
      if (el._jotCaptureOnTarget) {
        window.removeEventListener('chronicle:jot-target', el._jotCaptureOnTarget);
        delete el._jotCaptureOnTarget;
      }
      if (el._jotCapture) {
        el._jotCapture.destroy();
        delete el._jotCapture;
      }
    }
  });
})();
