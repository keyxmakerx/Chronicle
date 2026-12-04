/**
 * sheet_marks.js -- the mark a hero's number wears after a rule changed it.
 *
 * A Homebrew rule (a played card, a respite, anything with a "change the
 * hero's sheet" step) can move a number or put on a condition, and the run
 * can be taken back. The mark sits on the number it changed, names the card
 * ("+5 Second wind"), and a tap shows what happened, who set it off and Undo
 * (only when the server says the viewer may). The attributes widget draws it
 * on a hero page; a game system's own sheet can call the same helpers.
 *
 *   Chronicle.sheetMarks.group(changes)        -> {field: group}  (pure)
 *   Chronicle.sheetMarks.markText(group)       -> "+5 Second wind"
 *   Chronicle.sheetMarks.detail(group, now)    -> {rows, more}
 *   Chronicle.sheetMarks.build(group, opts)    -> the mark's element
 *   Chronicle.sheetMarks.undo(campaignId, runId, heroId) -> Promise
 *
 * `changes` is the sheet-changes route's list; each carries `marks` (the
 * fields it moved). The server decides who may read the list and who may undo;
 * everything it says reaches the page through textContent, never as markup.
 */
(function () {
  'use strict';

  var C = (window.Chronicle = window.Chronicle || {});
  if (C.sheetMarks) return;

  var CHANGED = 'chronicle:deck-effects-changed';
  var WINDOW_MS = 12 * 3600 * 1000; // the server lists the last twelve hours; a stale list never outlives it on screen

  // ---- Pure helpers (unit-tested in test/js/sheet_marks.test.mjs) ----

  /** signed: a change as a signed whole or decimal number, with a true minus sign. */
  function signed(n) {
    n = Number(n) || 0;
    var s = String(Math.round(Math.abs(n) * 100) / 100);
    return (n < 0 ? '−' : '+') + s;
  }

  /** cardOf: the card's name out of a change's source ("card: Tonic"); the whole text otherwise. */
  function cardOf(source) { return String(source || '').replace(/^card:\s*/i, '').replace(/^Homebrew:\s*/i, ''); }

  function upperFirst(s) { s = String(s || ''); return s.charAt(0).toUpperCase() + s.slice(1); }

  /** fresh: whether a change is still inside the window the marks stay for. */
  function fresh(at, now) {
    var t = Date.parse(at);
    return !isFinite(t) || (now || Date.now()) - t < WINDOW_MS;
  }

  /**
   * group: one entry per field, newest change first inside it. A change that
   * moved two fields appears under both, and Undo on either takes the whole
   * change back. A change with no marks (an action that names no field)
   * and one older than the window are left out.
   */
  function group(changes, now) {
    var out = {};
    (changes || []).forEach(function (c) {
      if (!c || !fresh(c.at, now)) return;
      (c.marks || []).forEach(function (m) {
        if (!m || !m.field) return;
        var g = out[m.field] || (out[m.field] = { field: m.field, label: m.label || m.field, items: [], net: 0, condition: false });
        var isCond = !!m.condition;
        if (isCond) g.condition = true; else g.net += Number(m.by) || 0;
        g.items.push({
          id: c.id, card: cardOf(c.source), isCard: /^card:/i.test(c.source || ''), by: Number(m.by) || 0, condition: m.condition || '',
          who: c.by || '', at: c.at, lines: c.lines || [], canUndo: !!c.canUndo
        });
      });
    });
    return out;
  }

  /** markText: what the mark says: the group's net move (or the condition) and the newest card. */
  function markText(g) {
    if (!g || !g.items.length) return '';
    var top = g.items[0];
    var what = g.condition && !g.net ? upperFirst(top.condition) : signed(g.net);
    return top.card ? what + ' ' + top.card : what;
  }

  /** ago: "just now", "3 min ago", "2 h ago". */
  function ago(at, now) {
    var t = Date.parse(at);
    if (!isFinite(t)) return '';
    var s = Math.max(0, Math.round(((now || Date.now()) - t) / 1000));
    if (s < 60) return 'just now';
    if (s < 3600) return Math.round(s / 60) + ' min ago';
    return Math.round(s / 3600) + ' h ago';
  }

  /** rowOf: one change in the detail: what it did, the card, who set it off and when. */
  function rowOf(it, now) {
    var did = it.condition ? upperFirst(it.condition) : signed(it.by);
    var from = [it.card, it.who ? 'played by ' + it.who : '', ago(it.at, now)].filter(Boolean).join(' · ');
    return { id: it.id, did: did, line: (it.lines || []).filter(Boolean).join(' '), from: from, canUndo: it.canUndo };
  }

  /** detail: the newest change in full; the others, if any, behind "+N more". */
  function detail(g, now) {
    var rows = (g ? g.items : []).map(function (it) { return rowOf(it, now); });
    return { rows: rows.slice(0, 1), more: rows.slice(1) };
  }

  /** signature: the ids of a list, so a refresh that changed nothing redraws nothing. */
  function signature(changes) {
    return (changes || []).map(function (c) { return c && c.id; }).join(',');
  }

  function undoUrl(campaignId, runId) {
    return '/campaigns/' + encodeURIComponent(campaignId) + '/homebrew/runs/' + encodeURIComponent(runId) + '/undo';
  }

  function listUrl(campaignId, heroId) {
    return '/campaigns/' + encodeURIComponent(campaignId) + '/homebrew/sheet-changes?hero=' + encodeURIComponent(heroId);
  }

  /** words: a refusal as a sentence, never a status code. */
  function words(err) {
    var m = err && err.message ? String(err.message) : '';
    if (!m || /^request failed|^status \d|Failed to fetch|NetworkError|Load failed/i.test(m)) return 'That did not go through. Check your connection and try again.';
    m = m.charAt(0).toUpperCase() + m.slice(1);
    return /[.!?]$/.test(m) ? m : m + '.';
  }

  /** motionLevel: 'off', 'calm' or 'full'; a device asking for less motion is Off. */
  function motionLevel() {
    var m = document.documentElement.getAttribute('data-motion');
    if (m === 'off' || m === 'calm') return m;
    try { if (window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches) return 'off'; } catch (e) { /* no media queries */ }
    return 'full';
  }

  // ---- Drawing ----

  function injectCSS() {
    if (document.getElementById('sheet-marks-css')) return;
    var s = document.createElement('style');
    s.id = 'sheet-marks-css';
    // Colour and edges come from tokens so every theme and style kit follows.
    // The value row never changes height: the mark is one line that clips
    // its card name rather than wrapping, and the number stays first.
    s.textContent = [
      '.sm-val { position: relative; display: flex; align-items: baseline; gap: 8px; min-width: 0; }',
      '.sm-mark { flex: 0 1 auto; align-self: center; min-width: 0; max-width: 100%; display: inline-flex; align-items: center; gap: 6px; padding: 0 2px; border: 0; background: none; font: inherit; font-size: 12.5px; line-height: 1; color: var(--color-text-muted); cursor: pointer; white-space: nowrap; }',
      '.sm-mark:hover, .sm-mark[aria-expanded="true"] { color: var(--color-text-primary); }',
      '.sm-mark:focus-visible, .sm-w:focus-visible { outline: 2px solid var(--color-accent); outline-offset: 2px; border-radius: var(--shape-r-tag, 4px); }',
      '.sm-bar { flex: none; width: 3px; height: 10px; border-radius: 1px; background: currentColor; }',
      '.sm-t { min-width: 0; overflow: hidden; text-overflow: ellipsis; font-variant-numeric: tabular-nums; }',
      '.sm-detail { position: absolute; z-index: var(--z-popup, 50); left: 0; top: 100%; margin-top: 4px; width: min(22rem, 100%); padding: 12px; border: var(--shape-edge, 1px) solid var(--color-border); border-radius: var(--shape-r-panel, 12px); background: var(--color-card-bg, var(--color-bg-secondary)); box-shadow: var(--elev-hover); color: var(--color-text-body); font-size: 14px; line-height: 1.5; white-space: normal; transform-origin: top left; opacity: 0; transform: scale(0.96); transition: opacity var(--dur-standard, 200ms) var(--ease-out), transform var(--dur-standard, 200ms) var(--ease-out); }',
      '.sm-detail.is-in { opacity: 1; transform: none; }',
      'html[data-motion="off"] .sm-detail { transition: none; }',
      '.sm-l { margin: 0; color: var(--color-text-primary); font-variant-numeric: tabular-nums; overflow-wrap: anywhere; }',
      '.sm-q { margin: 2px 0 0; font-size: 12.5px; color: var(--color-text-muted); overflow-wrap: anywhere; }',
      '.sm-row + .sm-row { margin-top: 10px; padding-top: 10px; border-top: var(--shape-rule, 1px) solid var(--color-border-light, var(--color-border)); }',
      '.sm-acts { display: flex; flex-wrap: wrap; gap: 0 14px; margin: 6px 0 0; }',
      '.sm-w { display: inline-flex; align-items: center; min-height: 28px; padding: 0 2px; border: 0; background: none; font: inherit; font-size: 14px; font-weight: 500; color: var(--color-accent-link, var(--color-accent)); cursor: pointer; }',
      '.sm-w:hover { text-decoration: underline; }',
      '.sm-w:disabled { opacity: 0.45; cursor: default; text-decoration: none; }',
      '.sm-err { margin: 6px 0 0; font-size: 12.5px; color: rgb(var(--color-bad-rgb, 185 28 28)); }',
      '@media (max-width: 639px), (pointer: coarse) {',
      '  .sm-mark { min-height: 44px; margin-block: -14px; }',
      '  .sm-w { min-height: 44px; }',
      '}'
    ].join('\n');
    document.head.appendChild(s);
  }

  function el(tag, cls, text) {
    var n = document.createElement(tag);
    if (cls) n.className = cls;
    if (text != null) n.textContent = text;
    return n;
  }

  function row(r, opts) {
    var box = el('div', 'sm-row');
    box.appendChild(el('p', 'sm-l', r.line || r.did));
    if (r.from) box.appendChild(el('p', 'sm-q', r.from));
    if (r.canUndo) {
      var acts = el('p', 'sm-acts');
      var u = el('button', 'sm-w', 'Undo');
      u.type = 'button';
      u.setAttribute('data-sm-undo', r.id);
      u.setAttribute('aria-label', 'Undo ' + (r.line || r.did));
      u.addEventListener('click', function () { opts.onUndo(r.id, u); });
      acts.appendChild(u);
      box.appendChild(acts);
    }
    return box;
  }

  /**
   * build: the mark as a quiet word-button with its detail after it. opts:
   *   open     whether the detail starts open
   *   now      the clock, for "3 min ago"
   *   onToggle(open)  the owner keeps which mark is open across redraws
   *   onUndo(runId, button)  the owner takes the run back
   * Returns {wrap, mark, detail, setError(msg)}; wrap goes where the number is.
   */
  function build(g, opts) {
    injectCSS();
    opts = opts || {};
    var now = opts.now || Date.now();
    var d = detail(g, now);
    var frag = document.createDocumentFragment();
    var mark = el('button', 'sm-mark');
    mark.type = 'button';
    mark.setAttribute('aria-expanded', 'false');
    mark.setAttribute('data-sm-mark', g.field);
    var said = markText(g);
    mark.setAttribute('aria-label', 'Changed by a card: ' + said + '. Show what happened');
    mark.appendChild(el('span', 'sm-bar'));
    var t = el('span', 'sm-t', said);
    t.title = said;
    mark.appendChild(t);
    frag.appendChild(mark);

    var panel = null, err = null;
    function onDoc(ev) { if (panel && !panel.contains(ev.target) && !mark.contains(ev.target)) close(false); }
    function onKey(ev) { if (ev.key === 'Escape' && panel) { ev.stopPropagation(); close(true); } }
    function open(instant) {
      if (panel) return;
      panel = el('div', 'sm-detail');
      panel.setAttribute('role', 'group');
      panel.setAttribute('aria-label', 'What changed ' + g.label);
      d.rows.forEach(function (r) { panel.appendChild(row(r, opts)); });
      if (d.more.length) {
        var more = el('div', 'sm-more');
        var toggle = el('button', 'sm-w', '+' + d.more.length + ' more');
        toggle.type = 'button';
        toggle.setAttribute('aria-expanded', 'false');
        var list = el('div', 'sm-list');
        list.hidden = true;
        d.more.forEach(function (r) { var x = row(r, opts); x.classList.add('sm-row'); list.appendChild(x); });
        toggle.addEventListener('click', function () {
          list.hidden = !list.hidden;
          toggle.setAttribute('aria-expanded', String(!list.hidden));
          toggle.textContent = list.hidden ? '+' + d.more.length + ' more' : 'Fewer';
        });
        more.appendChild(toggle);
        more.appendChild(list);
        more.className = 'sm-row';
        panel.appendChild(more);
      }
      err = el('p', 'sm-err');
      err.setAttribute('role', 'alert');
      err.hidden = true;
      panel.appendChild(err);
      mark.parentNode.appendChild(panel);
      mark.setAttribute('aria-expanded', 'true');
      document.addEventListener('mousedown', onDoc, true);
      document.addEventListener('keydown', onKey, true);
      if (instant || motionLevel() === 'off') panel.classList.add('is-in');
      else { void panel.offsetWidth; panel.classList.add('is-in'); }
      if (opts.onToggle) opts.onToggle(true);
    }
    function close(refocus) {
      if (!panel) return;
      var p = panel;
      panel = null;
      document.removeEventListener('mousedown', onDoc, true);
      document.removeEventListener('keydown', onKey, true);
      mark.setAttribute('aria-expanded', 'false');
      if (opts.onToggle) opts.onToggle(false);
      if (motionLevel() === 'off') p.remove();
      else {
        p.classList.remove('is-in');
        setTimeout(function () { if (p.parentNode) p.remove(); }, 160);
      }
      if (refocus) mark.focus({ preventScroll: true });
    }
    mark.addEventListener('click', function () { if (panel) close(false); else open(false); });
    var out = {
      frag: frag, mark: mark, group: g,
      open: open, close: close,
      detach: function () { document.removeEventListener('mousedown', onDoc, true); document.removeEventListener('keydown', onKey, true); },
      setError: function (msg) { if (err) { err.textContent = msg || ''; err.hidden = !msg; } }
    };
    // Opened before it is attached, the panel rides in the fragment to the number.
    if (opts.open) open(true);
    return out;
  }

  /** undo: takes one change back and tells the page, so every mark and list reads again. */
  function undo(campaignId, runId, heroId) {
    var done = function () { document.dispatchEvent(new CustomEvent(CHANGED, { detail: { heroId: heroId || '' } })); };
    return C.apiAction(undoUrl(campaignId, runId), { method: 'POST', body: {} }).then(function (d) { done(); return d; }, function (e) { done(); throw e; });
  }

  /** undoneText: what an undo gave back, in plain words. */
  function undoneText(isCard) {
    return isCard ? 'Undone. The card stays where it is.' : 'Undone.';
  }

  C.sheetMarks = {
    EVENT: CHANGED, signed: signed, cardOf: cardOf, group: group, markText: markText, detail: detail, ago: ago,
    signature: signature, listUrl: listUrl, undoUrl: undoUrl, words: words, motionLevel: motionLevel,
    undoneText: undoneText, build: build, undo: undo
  };
})();
