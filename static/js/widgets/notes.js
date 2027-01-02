/**
 * notes.js -- Jot notes: the floating panel of notes on a page.
 *
 * One entry point, a small "Jot notes" tab bottom-right with this page's
 * count, opens the panel: This page / All my notes, how many Journal notes
 * reference the page (when any do), one flat list, and a line to write a note
 * in. A jot can be sent to the Journal, which makes a private Journal note
 * linked to the page and remembers it on the jot.
 *
 * The list holds two kinds of note side by side: jots (the notes API) and
 * Player Notes (the entity_notes API, when data-player-notes says the campaign
 * has them). Each stays in its own store: it is read, saved, shared and
 * deleted through that store's own routes, and that store decides who reads
 * it. fromPlayerNote gives a Player Note the shape of a jot, marked
 * store: 'player'. Only its writer may change one, and it has no history,
 * lock, pictures or Journal copy.
 *
 * Shared jots use pessimistic locking (2-min heartbeat, 5-min server expiry)
 * and keep version history. entryHtml is server-sanitized and rendered as-is;
 * [[note]] links in it are labelled per viewer (editor_notelink.js).
 *
 * Mount: <div data-widget="notes" data-campaign-id="..." data-entity-id="..." data-user-id="..."
 *             data-player-notes="true">
 */
Chronicle.register('notes', {
  /**
   * Initialize the jot panel.
   * @param {HTMLElement} el - Mount point element.
   * @param {Object} config - Parsed data-* attributes.
   */
  init: function (el, config) {
    var campaignId = config.campaignId || '';
    var entityId = config.entityId || '';
    var currentUserId = config.userId || '';
    var playerNotes = config.playerNotes === 'true' || config.playerNotes === true;
    // In an outside app's frame (the Foundry jot window) the frame is the
    // panel: always open, filling it, with no tab, close, pin or resize.
    var embedded = config.embed === 'true' || config.embed === true;

    var HEARTBEAT_INTERVAL = 2 * 60 * 1000; // 2 minutes
    var STORAGE_KEY = 'chronicle_notes_size'; // older saves: size only
    var STORAGE_PLACE = 'chronicle_jots_place';
    var STORAGE_TEXT_SIZE = 'chronicle_notes_text_size';
    var STORAGE_PINNED = 'chronicle_jots_pinned';
    var TEXT_SIZE_DEFAULT = 'md';
    var REF_CAP = 12;

    var state = {
      open: false,
      tab: entityId ? 'page' : 'mine', // 'page' (this page's jots) or 'mine' (all of mine)
      jots: [],       // the viewer's own notes, on every page
      pageJots: [],   // the notes on this page the viewer can see
      pageNames: {},  // page id -> name
      showId: '',     // a note to bring into view once the list is drawn
      draft: readDraft(), // the line being written: text, visibility, sharedWith
      refs: [],       // Journal notes that link to this page
      editingId: null,
      loading: true,
      loadFailed: false, // the last load failed: say so, not "no jots"
      searchFilter: '',
      // Locking state.
      lockHeartbeatTimer: null,
      lockedNoteId: null,       // note we currently hold a lock on
      // Version history sub-panel.
      versionsNoteId: null,     // note whose history is shown (null = hidden)
      versions: [],
      versionsLoading: false,
      // Cached campaign members for share picker.
      members: null,
      membersLoading: null, // the request while it is out
      // The viewer's Journal notes, for the [[ picker; loaded on first edit.
      journal: null
    };

    // What is being written in the line at the foot stays in this tab until it
    // is saved, so a page change or a reload never loses it. The key names the
    // writer, so the next person to sign in here never meets it. Signing out
    // clears every key with this prefix (boot.js).
    function emptyDraft() { return { id: 'new', text: '', visibility: 'private', sharedWith: [] }; }
    function draftKey() { return 'chronicle-draft:jot:' + campaignId + ':' + entityId + ':' + currentUserId; }
    function readDraft() {
      var d = null;
      try { d = JSON.parse(sessionStorage.getItem(draftKey())); } catch (e) { /* none kept */ }
      return d && typeof d.text === 'string'
        ? { id: 'new', text: d.text, visibility: d.visibility || 'private', sharedWith: Array.isArray(d.sharedWith) ? d.sharedWith : [] }
        : emptyDraft();
    }
    function keepDraft() {
      try {
        if (state.draft.text) sessionStorage.setItem(draftKey(), JSON.stringify(state.draft));
        else sessionStorage.removeItem(draftKey());
      } catch (e) { /* not kept */ }
    }

    // Track mini TipTap editor instances per note ID for cleanup.
    var miniEditors = {};
    var wikiExt = null;    // the [[ picker of the jot being edited
    var mentionExt = null; // the @ picker of the jot being edited

    // Debounced autosave for the note currently in edit mode. Mirrors
    // journal.js: an edit schedules a save ~1.5s after typing stops, and a
    // blur / SPA-navigation / page-unload flushes immediately. notesDirty
    // gates every save so blur, the timer, and the explicit Done button all
    // "save only if there are unsaved changes" — which is what keeps Done
    // from writing the note a second time after a blur already flushed it.
    var AUTOSAVE_DELAY = 1500; // ms
    var autosaveTimer = null;
    var noteLinksOff = null; // unsubscribes the note-link labels of the drawn list
    var notesDirty = false;

    // --- DOM Construction ---

    // The one way in: a small tab bottom-right with this page's jot count.
    var fab = document.createElement('button');
    fab.type = 'button';
    fab.className = 'jot-tab';
    fab.innerHTML = '<i class="fa-solid fa-note-sticky" aria-hidden="true"></i><span class="jot-tab-label">Jot notes</span><span class="jot-tab-count" hidden></span>';
    fab.setAttribute('aria-label', 'Open jot notes');
    fab.setAttribute('aria-expanded', 'false');

    // Panel container.
    var panel = document.createElement('div');
    panel.className = 'notes-panel notes-panel-hidden';
    panel.setAttribute('role', 'dialog');
    panel.setAttribute('aria-label', 'Jot notes');
    panel.innerHTML = buildPanelHTML(entityId);

    el.appendChild(fab);
    el.appendChild(panel);

    // --- Saved preferences (localStorage) ---

    // Where the sheet sits: floating where it was left, pinned to a side, or
    // folded to its title bar (jot_place.js holds the rules). A phone's
    // sheet and an outside app's frame have one fixed place instead.
    var JP = Chronicle.JotPlace;
    var mainEl = document.getElementById('main-content');
    var place = readPlace();
    // While a dialog or an edit needs the space the sheet steps aside to
    // aside.place, or off the edge for a dialog; the saved place is kept.
    var aside = null;

    function readPlace() {
      var saved = null;
      try {
        saved = JSON.parse(localStorage.getItem(STORAGE_PLACE)) || JSON.parse(localStorage.getItem(STORAGE_KEY));
      } catch (e) { /* a fresh place */ }
      return JP.read(saved);
    }

    function savePlace() {
      try { localStorage.setItem(STORAGE_PLACE, JSON.stringify(place)); } catch (e) { /* not remembered */ }
    }

    function isDesk() { return !embedded && window.innerWidth >= 640; }

    /** Restore and apply the saved text size preference. */
    function restoreTextSize() {
      try {
        var saved = localStorage.getItem(STORAGE_TEXT_SIZE);
        if (saved && (saved === 'sm' || saved === 'md' || saved === 'lg')) {
          applyTextSize(saved);
          return;
        }
      } catch (e) { /* ignore */ }
      applyTextSize(TEXT_SIZE_DEFAULT);
    }

    /** Apply a text size class to the panel and update the settings UI. */
    function applyTextSize(size) {
      panel.classList.remove('notes-size-sm', 'notes-size-md', 'notes-size-lg');
      panel.classList.add('notes-size-' + size);
      panel.querySelectorAll('.notes-size-opt').forEach(function (btn) {
        var on = btn.getAttribute('data-size') === size;
        btn.classList.toggle('notes-size-opt-active', on);
        btn.setAttribute('aria-pressed', String(on));
      });
      try { localStorage.setItem(STORAGE_TEXT_SIZE, size); } catch (e) { /* ignore */ }
    }

    restoreTextSize();

    function isPinnedOpen() {
      try { return localStorage.getItem(STORAGE_PINNED) === '1'; } catch (e) { return false; }
    }

    // --- Moving, resizing and pinning ---
    // Document listeners live on el so destroy() can take them away: the
    // widget is re-mounted on every page change.
    var header = panel.querySelector('.notes-header');
    var resizeHandle = panel.querySelector('.notes-resize-handle');
    var dockBtns = panel.querySelectorAll('.notes-dock-btn');
    var collapseBtn = panel.querySelector('.notes-collapse-btn');
    var gesture = null; // { kind: 'move' | 'size', ... } while a pointer drags

    // A bar resting on the window's bottom edge says how tall it is in
    // --bottom-bar (the Table's line on a touch screen), and the sheet keeps
    // above it. The height is read as the sheet is drawn, but not while it
    // is dragged: the window does not change under a drag.
    // One probe stays on the page: adding and removing it on every resize
    // frame made the browser restyle the whole page each time.
    var barH = 0, barProbe = null;
    function readBar() {
      if (!barProbe || !barProbe.isConnected) {
        barProbe = document.createElement('div');
        barProbe.setAttribute('aria-hidden', 'true');
        barProbe.style.cssText = 'position:fixed;left:0;bottom:0;width:0;height:var(--bottom-bar,0px);visibility:hidden;pointer-events:none';
        document.body.appendChild(barProbe);
        el._notesBarProbe = barProbe;
      }
      barH = barProbe.offsetHeight;
    }
    /** The lowest the sheet may reach: the window's bottom, or the bar's top. */
    function floorY() { return window.innerHeight - barH; }

    /** Draws the sheet at its place (or where it has stepped aside to). */
    function applyPlace() {
      var root = document.documentElement;
      var desk = isDesk();
      if (desk && !gesture) readBar();
      var docked = desk && state.open && !!place.dock;
      var shown = aside && aside.place ? aside.place : place;
      root.classList.toggle('jot-dock-l', docked && place.dock === 'l');
      root.classList.toggle('jot-dock-r', docked && place.dock === 'r');
      panel.classList.toggle('notes-panel-placed', desk);
      panel.classList.toggle('notes-panel-docked', docked);
      // An outside app's frame has no fold button, so it never shows folded.
      panel.classList.toggle('notes-panel-collapsed', !embedded && !docked && !!shown.folded);
      panel.classList.toggle('notes-panel-aside-l', !!aside && aside.off === 'l');
      panel.classList.toggle('notes-panel-aside-r', !!aside && aside.off === 'r');
      collapseBtn.setAttribute('aria-expanded', String(docked || !shown.folded));
      collapseBtn.title = !docked && shown.folded ? 'Unfold' : 'Fold to the title bar';
      dockBtns.forEach(function (b) {
        var on = !!place.dock && b.getAttribute('data-dock') === place.dock;
        b.setAttribute('aria-pressed', String(on));
        b.classList.toggle('notes-pin-on', on);
      });
      var st = panel.style;
      if (!desk) { st.left = st.top = st.width = st.height = ''; return; }
      if (docked) {
        var w = JP.dockWidth(place, window.innerWidth);
        var col = mainEl && mainEl.parentElement ? mainEl.parentElement.getBoundingClientRect() : { left: 0, right: window.innerWidth };
        var top = mainEl ? Math.max(0, mainEl.getBoundingClientRect().top) : 0;
        root.style.setProperty('--jot-dock-w', w + 'px');
        st.left = (place.dock === 'l' ? col.left : col.right - w) + 'px';
        st.top = top + 'px';
        st.width = w + 'px';
        st.height = (floorY() - top) + 'px';
        return;
      }
      var q = JP.clamp(shown, window.innerWidth, floorY());
      st.left = q.x + 'px';
      st.top = q.y + 'px';
      st.width = q.w + 'px';
      st.height = q.folded ? '' : q.h + 'px';
    }

    /** The sheet's place as drawn, for a gesture that starts from it. */
    function drawnPlace() {
      return JP.clamp(place, window.innerWidth, floorY());
    }

    // Any hand on the sheet takes it back from wherever it stepped aside to.
    function takeBack() {
      if (!aside) return;
      aside = null;
      panel.classList.remove('notes-panel-gliding');
      applyPlace();
    }

    header.addEventListener('pointerdown', function (e) {
      if (!isDesk() || e.button !== 0 || e.target.closest('button, input, .notes-settings-popover')) return;
      // A press only becomes a move once the pointer travels, so a click on
      // a pinned sheet's title bar (to focus it) leaves it pinned.
      gesture = { kind: 'press', x: e.clientX, y: e.clientY };
    });

    function startMove(e) {
      takeBack();
      if (place.dock) {
        // Pulled off its side, it floats under the pointer at its own size.
        place.dock = null;
        place.x = e.clientX - 120;
        place.y = e.clientY - 18;
        applyPlace();
      }
      var r = panel.getBoundingClientRect();
      gesture = { kind: 'move', dx: e.clientX - r.left, dy: e.clientY - r.top };
      panel.classList.add('notes-panel-moving');
      document.body.style.userSelect = 'none';
    }

    // On a phone the sheet's title bar takes a swipe: down folds it to the
    // bar, up opens it again. A tap still reaches the buttons.
    header.addEventListener('pointerdown', function (e) {
      if (embedded || isDesk() || e.pointerType === 'mouse' || e.target.closest('button, input, .notes-settings-popover')) return;
      var y0 = e.clientY;
      function end(ev) {
        document.removeEventListener('pointerup', end);
        document.removeEventListener('pointercancel', end);
        var dy = ev.clientY - y0;
        if (ev.type !== 'pointerup' || Math.abs(dy) < 24) return;
        var fold = dy > 0;
        if (!!place.folded === fold) return;
        place.folded = fold;
        place.dock = null;
        applyPlace();
        savePlace();
      }
      document.addEventListener('pointerup', end);
      document.addEventListener('pointercancel', end);
    });

    resizeHandle.addEventListener('pointerdown', function (e) {
      if (!isDesk() || e.button !== 0) return;
      e.preventDefault();
      takeBack();
      var p = drawnPlace();
      gesture = { kind: 'size', x: e.clientX, y: e.clientY, w: p.w, h: p.h };
      panel.classList.add('notes-panel-moving');
      document.body.style.userSelect = 'none';
    });

    el._notesPointerMove = function (e) {
      if (!gesture) return;
      if (gesture.kind === 'press') {
        if (Math.abs(e.clientX - gesture.x) + Math.abs(e.clientY - gesture.y) < 4) return;
        startMove(e);
      }
      if (gesture.kind === 'move') {
        place.x = e.clientX - gesture.dx;
        place.y = e.clientY - gesture.dy;
      } else {
        place.w = gesture.w + (e.clientX - gesture.x);
        place.h = gesture.h + (e.clientY - gesture.y);
      }
      applyPlace();
    };
    el._notesPointerUp = function () {
      if (!gesture) return;
      var pressed = gesture.kind === 'press';
      gesture = null;
      if (pressed) return;
      panel.classList.remove('notes-panel-moving');
      document.body.style.userSelect = '';
      // Keep what was drawn, so a sheet dragged past an edge stays where it shows.
      var p = drawnPlace();
      place.x = p.x; place.y = p.y; place.w = p.w; place.h = p.h;
      savePlace();
    };
    document.addEventListener('pointermove', el._notesPointerMove);
    document.addEventListener('pointerup', el._notesPointerUp);
    document.addEventListener('pointercancel', el._notesPointerUp);

    // Arrow keys on the title bar move the sheet; on the corner they resize it.
    header.addEventListener('keydown', function (e) {
      if (e.target !== header || !isDesk() || place.dock) return;
      var m = JP.step(e.key, e.shiftKey);
      if (!m) return;
      e.preventDefault();
      takeBack();
      var p = drawnPlace();
      place.x = p.x + m[0];
      place.y = p.y + m[1];
      applyPlace();
      savePlace();
    });
    resizeHandle.addEventListener('keydown', function (e) {
      var m = JP.step(e.key, e.shiftKey);
      if (!m || !isDesk()) return;
      e.preventDefault();
      takeBack();
      var p = drawnPlace();
      place.w = p.w + m[0];
      place.h = p.h + m[1];
      applyPlace();
      savePlace();
    });

    // Pinned to a side, the page narrows to make room; pressed again, it floats.
    dockBtns.forEach(function (b) {
      b.addEventListener('click', function () {
        takeBack();
        var side = b.getAttribute('data-dock');
        place.dock = place.dock === side ? null : side;
        place.folded = false;
        applyPlace();
        savePlace();
      });
    });

    // --- Stepping aside ---
    // A floating sheet never sits on what needs the space: it slides off its
    // nearest edge while a dialog is open, and folds into the far corner
    // while something under it is being edited. Both come back by
    // themselves; a pinned sheet covers nothing, so it stays.
    function sheetRect() {
      return panel.getBoundingClientRect();
    }

    function openModal() {
      var list = document.querySelectorAll('dialog[open], [aria-modal="true"]');
      for (var i = 0; i < list.length; i++) {
        if (!panel.contains(list[i]) && list[i].getClientRects().length) return list[i];
      }
      return null;
    }

    // Typing counts as editing; ticking a box or pressing an input button does not.
    function isEditable(t) {
      if (!t) return false;
      if (t.isContentEditable || t.tagName === 'TEXTAREA' || t.tagName === 'SELECT') return true;
      return t.tagName === 'INPUT' && !/^(checkbox|radio|button|submit|reset|range|color|file|image|hidden)$/i.test(t.type);
    }

    function stepAside(kind, target) {
      if (!state.open || !isDesk() || place.dock || gesture) return;
      var tr = target.getBoundingClientRect();
      if (!JP.overlaps(sheetRect(), tr)) return;
      if (kind === 'dialog') {
        var r = sheetRect();
        aside = { kind: kind, off: (r.left + r.right) / 2 > window.innerWidth / 2 ? 'r' : 'l' };
      } else {
        aside = { kind: kind, place: JP.asideFor(place, tr, window.innerWidth, floorY()) };
        panel.classList.add('notes-panel-gliding');
      }
      applyPlace();
    }

    function comeBack() {
      if (!aside) return;
      aside = null;
      applyPlace();
      setTimeout(function () { if (!aside) panel.classList.remove('notes-panel-gliding'); }, 400);
    }

    el._notesFocusIn = function (e) {
      var t = e.target;
      if (!t || !t.closest || panel.contains(t) || fab.contains(t)) return;
      var modal = t.closest('dialog[open], [aria-modal="true"]');
      if (modal) {
        if (!aside) stepAside('dialog', modal);
        return;
      }
      if (aside && aside.kind === 'dialog') {
        if (!openModal()) comeBack();
        return;
      }
      if (isEditable(t) && mainEl && mainEl.contains(t)) {
        if (aside) return;
        stepAside('edit', t.closest('.ProseMirror, [contenteditable="true"]') || t);
        return;
      }
      if (aside) comeBack();
    };
    // A dialog that closes without moving focus anywhere still lets it back.
    el._notesDialogClose = function () {
      if (aside && aside.kind === 'dialog') setTimeout(function () { if (!openModal()) comeBack(); }, 0);
    };
    document.addEventListener('focusin', el._notesFocusIn);
    document.addEventListener('close', el._notesDialogClose, true);

    window.addEventListener('resize', applyPlace);
    el._notesOnResize = applyPlace;
    // A pinned sheet follows the page's edges, which move without a window
    // resize when the sidebar collapses or a banner appears above the page.
    if (mainEl && typeof window.ResizeObserver === 'function') {
      el._notesMainObserver = new ResizeObserver(function () {
        if (state.open && place.dock) applyPlace();
      });
      el._notesMainObserver.observe(mainEl);
    }

    // Cache panel elements.
    var headerTitle = panel.querySelector('.notes-header-title');
    var closeBtn = panel.querySelector('.notes-close');
    var pinPanelBtn = panel.querySelector('.notes-pin-panel');
    var tabBtns = panel.querySelectorAll('.notes-tab');
    var compose = panel.querySelector('.jot-compose');
    var composeInput = panel.querySelector('.jot-compose-input');
    var notesList = panel.querySelector('.notes-list');
    var searchBox = panel.querySelector('.notes-search');
    var searchInput = panel.querySelector('.notes-search-input');
    var refsBox = panel.querySelector('.jot-refs');
    var tabCount = fab.querySelector('.jot-tab-count');

    // --- Live updates ---

    /**
     * While the panel is open, note events (ids only, each reaching only
     * the note's audience) reload the list quietly. A reload never redraws
     * under someone at work: while a jot is being edited, its history is
     * open, or focus is in the list, it waits and tries again. That also
     * covers our own saves, which come back as note.updated.
     */
    var live = (function () {
      var ws = null;
      var retry = null;
      var reload = null;
      var delay = 0;
      var on = false;

      function busy() {
        var a = document.activeElement;
        return !!(state.editingId || state.versionsNoteId || state.loading ||
          (a && a !== document.body && notesList.contains(a)));
      }

      function refresh(wait) {
        clearTimeout(reload);
        reload = setTimeout(function tick() {
          if (!on) return;
          if (busy()) { reload = setTimeout(tick, 2000); return; }
          loadNotes(true);
        }, wait);
      }

      function connect() {
        if (!on || typeof window.WebSocket !== 'function' || !campaignId) return;
        var url = (window.location.protocol === 'https:' ? 'wss:' : 'ws:') + '//' + window.location.host +
          '/ws?campaign=' + encodeURIComponent(campaignId);
        // In an outside app's frame the notes grant stands in for the
        // sign-in cookie, offered as a subprotocol (as the Journal does).
        var embed = Chronicle.embed;
        var sock;
        try {
          sock = embed && embed.token
            ? new WebSocket(url, ['chronicle.notes', 'chronicle.grant.' + embed.token])
            : new WebSocket(url);
        } catch (e) { return; }
        ws = sock;
        sock.addEventListener('message', function (ev) {
          var msg;
          try { msg = JSON.parse(ev.data); } catch (e) { return; }
          if (!msg || msg.campaignId !== campaignId || typeof msg.type !== 'string' || !/^(entity_)?note\./.test(msg.type)) return;
          refresh(400);
        });
        sock.addEventListener('error', function (e) { if (e.preventDefault) e.preventDefault(); });
        sock.addEventListener('open', function () { delay = 0; });
        sock.addEventListener('close', function () {
          if (ws === sock) ws = null;
          if (!on) return;
          // Reconnect gently; reload on return so nothing is missed.
          delay = Math.min(60000, (delay || 2500) * 2);
          retry = setTimeout(function () { connect(); refresh(0); }, delay);
        });
      }

      return {
        refresh: refresh,
        start: function () {
          if (on) return;
          on = true;
          delay = 0;
          connect();
        },
        stop: function () {
          on = false;
          clearTimeout(retry);
          clearTimeout(reload);
          if (ws) { try { ws.close(); } catch (e) { /* already closing */ } ws = null; }
        }
      };
    })();

    // --- Opening, pinning, collapsing ---

    /** Runs fn once the page editor's scripts, which a jot is written with, are here. */
    function withEditor(fn) {
      if (!Chronicle.widgetReady) fn();
      else Chronicle.widgetReady('editor').then(fn);
    }

    function openPanel() {
      state.open = true;
      panel.classList.remove('notes-panel-hidden');
      fab.classList.add('jot-tab-hidden');
      fab.setAttribute('aria-expanded', 'true');
      applyPlace();
      loadNotes();
      live.start();
      // The list shows without the editor's scripts; its note links and
      // diagrams are filled in once they are here.
      withEditor(function () { if (state.open && window.TipTap) renderNotes(); });
    }

    function closePanel() {
      if (embedded) return;
      state.open = false;
      live.stop();
      flushAutosave();
      panel.classList.add('notes-panel-hidden');
      fab.classList.remove('jot-tab-hidden');
      fab.setAttribute('aria-expanded', 'false');
      // Release any held lock when closing the panel.
      releaseLockIfHeld();
      state.editingId = null;
      state.versionsNoteId = null;
      aside = null;
      panel.classList.remove('notes-panel-gliding');
      // The page gets its room back; the sheet keeps its shape while it fades.
      document.documentElement.classList.remove('jot-dock-l', 'jot-dock-r');
      fab.focus({ preventScroll: true });
    }

    fab.addEventListener('click', function () {
      openPanel();
      setTimeout(function () {
        var first = panel.querySelector('.notes-tab-active') || composeInput;
        if (first) first.focus({ preventScroll: true });
      }, 100);
    });

    // A note on the page already open needs no page load to show it there.
    notesList.addEventListener('click', function (e) {
      var link = e.target.closest('.jot-page[data-here]');
      if (!link || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey) return;
      e.preventDefault();
      setTab('page');
      showNote(link.closest('.note-card').getAttribute('data-id'));
    });

    closeBtn.addEventListener('click', closePanel);

    if (embedded) {
      fab.hidden = true;
      panel.classList.add('notes-panel-embed');
      closeBtn.hidden = true;
      pinPanelBtn.hidden = true;
      collapseBtn.hidden = true;
      resizeHandle.hidden = true;
      dockBtns.forEach(function (b) { b.hidden = true; });
    }

    // A panel kept open opens again by itself on the next page.
    function paintPinPanel() {
      var on = isPinnedOpen();
      pinPanelBtn.setAttribute('aria-checked', String(on));
    }
    pinPanelBtn.addEventListener('click', function () {
      try { localStorage.setItem(STORAGE_PINNED, isPinnedOpen() ? '0' : '1'); } catch (e) { /* not remembered */ }
      paintPinPanel();
    });
    paintPinPanel();

    // Fold to the title bar. A folded sheet floats; one stepped aside for an
    // edit opens back where it was.
    collapseBtn.addEventListener('click', function () {
      if (aside) { takeBack(); return; }
      place.folded = !(place.folded && !place.dock);
      if (place.folded) place.dock = null;
      applyPlace();
      savePlace();
    });

    // Escape inside the panel closes it (or its open popover first).
    panel.addEventListener('keydown', function (e) {
      if (e.key !== 'Escape' || e.defaultPrevented) return;
      var pop = panel.querySelector('.note-share-popover:not(.note-share-hidden)');
      if (pop) { pop.classList.add('note-share-hidden'); e.preventDefault(); return; }
      if (!settingsPopover.classList.contains('notes-settings-hidden')) {
        settingsPopover.classList.add('notes-settings-hidden');
        settingsBtn.setAttribute('aria-expanded', 'false');
        e.preventDefault();
        return;
      }
      e.preventDefault();
      closePanel();
    });

    // On mobile, dodge the virtual keyboard by adjusting panel bottom offset
    // when the visual viewport shrinks (keyboard opening). The keyboard also
    // covers a bar resting on the bottom edge, so the room the sheet keeps
    // for that bar is given back while the keyboard is up.
    function onViewport() {
      if (!state.open) return;
      var kbHeight = window.innerHeight - window.visualViewport.height;
      panel.style.bottom = (kbHeight > 0 ? kbHeight : 0) + 'px';
      panel.classList.toggle('notes-panel-kb', kbHeight > 0);
    }
    if (window.visualViewport && window.innerWidth < 640) {
      window.visualViewport.addEventListener('resize', onViewport);
    }

    // The writing line: Enter saves, Shift+Enter starts a new line.
    if (compose) {
      composeInput.value = state.draft.text;
      composeInput.addEventListener('input', function () {
        state.draft.text = composeInput.value;
        keepDraft();
        paintCompose();
      });
      composeInput.addEventListener('keydown', function (e) {
        if (e.key !== 'Enter' || e.shiftKey || e.isComposing) return;
        e.preventDefault();
        createNote(false);
      });
      compose.querySelector('.jot-compose-save').addEventListener('click', function () { createNote(false); });
      compose.querySelector('.jot-compose-full').addEventListener('click', function () { createNote(true); });
      paintCompose();
    }

    /** Draws the writing line for what is in it and who it is for. */
    function paintCompose() {
      if (!compose) return;
      compose.classList.toggle('has-text', !!composeInput.value.trim());
      composeInput.style.height = 'auto';
      composeInput.style.height = Math.min(composeInput.scrollHeight, 140) + 'px';
      var slot = compose.querySelector('.jot-compose-who');
      slot.innerHTML = shareHtml(state.draft, 'draft', whoReads(state.draft), true);
      bindShare(slot);
    }

    // The frame's writing line is its own widget, loaded on sight; it says
    // when it saved a jot.
    var captureEl = panel.querySelector('[data-widget="jot-capture"]');
    if (captureEl) {
      captureEl.addEventListener('chronicle:jot-captured', function (e) { onCaptured(e.detail.note, e.detail.page); });
      Chronicle.mountWidget(captureEl);
    }

    /**
     * A jot written in the line joins the lists it belongs in. One filed on
     * another page than the one in view is listed under All my notes; while
     * This page is open it would not show, so a toast says where it went.
     */
    function onCaptured(note, page) {
      state.pageNames[page.id] = page.name;
      if (note.entityId && note.entityId === entityId) {
        state.pageJots.unshift(note);
      }
      if (note.userId === currentUserId) state.jots.unshift(note);
      updateTabCount();
      renderNotes();
      if (state.tab === 'page' && note.entityId !== entityId) {
        Chronicle.notify('Note saved on ' + page.name + '. It is under All my notes.', 'success');
      }
    }

    // Search filter: re-render on input with debounce.
    var searchTimer = null;
    searchInput.addEventListener('input', function () {
      clearTimeout(searchTimer);
      searchTimer = setTimeout(function () {
        state.searchFilter = searchInput.value.trim().toLowerCase();
        renderNotes();
      }, 150);
    });

    // Tab switching.
    tabBtns.forEach(function (btn) {
      btn.addEventListener('click', function () {
        // The tab already open reloads its list, so the click always shows
        // something happening (the loading line, then the list or the
        // empty line), even when it is the only tab. The short wait keeps
        // the loading line on screen long enough to be seen.
        if (btn.getAttribute('data-tab') === state.tab && !state.editingId && !state.versionsNoteId) {
          if (state.loading) return;
          state.loading = true;
          renderNotes();
          setTimeout(loadNotes, 300);
          return;
        }
        setTab(btn.getAttribute('data-tab'));
        renderNotes();
      });
    });

    // Settings gear -- toggle popover.
    var settingsBtn = panel.querySelector('.notes-settings-btn');
    var settingsPopover = panel.querySelector('.notes-settings-popover');
    settingsBtn.addEventListener('click', function (e) {
      e.stopPropagation();
      var open = settingsPopover.classList.toggle('notes-settings-hidden') === false;
      settingsBtn.setAttribute('aria-expanded', String(open));
    });
    settingsPopover.querySelectorAll('.notes-size-opt').forEach(function (btn) {
      btn.addEventListener('click', function (e) {
        e.stopPropagation();
        applyTextSize(btn.getAttribute('data-size'));
      });
    });

    // Close the settings and share popovers when clicking outside them.
    el._notesDocClick = function (e) {
      if (!settingsPopover.classList.contains('notes-settings-hidden') &&
          !settingsPopover.contains(e.target) && !settingsBtn.contains(e.target)) {
        settingsPopover.classList.add('notes-settings-hidden');
        settingsBtn.setAttribute('aria-expanded', 'false');
      }
      panel.querySelectorAll('.note-share-popover:not(.note-share-hidden)').forEach(function (p) {
        var shareBtn = p.previousElementSibling;
        if (!p.contains(e.target) && (!shareBtn || !shareBtn.contains(e.target))) {
          p.classList.add('note-share-hidden');
        }
      });
    };
    document.addEventListener('click', el._notesDocClick);

    // --- External Events ---
    // Listen for note-created events (from quick capture modal) to refresh.
    var _onNoteCreated = function () { if (state.open) loadNotes(); else loadCount(); };
    window.addEventListener('chronicle:note-created', _onNoteCreated);

    // An "open this note" request (search, session journal): a jot opens here;
    // anything else is a Journal note and opens in the Journal.
    var _onOpenNote = function (e) {
      var noteId = e.detail && e.detail.noteId;
      if (!noteId) return;
      fetchNote(noteId).then(function (note) {
        if (!note) return;
        if (!note.entityId) {
          if (Chronicle.openJournalNote && Chronicle.openJournalNote(note.id)) return;
          Chronicle.go(journalUrl(note.id));
          return;
        }
        showNote(noteId);
      });
    };
    window.addEventListener('chronicle:open-note', _onOpenNote);

    /** Opens the panel at a note, in whichever tab lists it. */
    function showNote(id) {
      state.showId = id;
      if (state.open) loadNotes(); else openPanel();
    }

    /** Brings the note asked for into view, once the list it is in is drawn. */
    function pickTabFor(id) {
      var has = function (list) { return list.some(function (n) { return n.id === id; }); };
      if (has(state.pageJots)) setTab('page');
      else if (has(state.jots)) setTab('mine');
    }
    function revealAsked() {
      var id = state.showId;
      if (!id) return;
      state.showId = '';
      var noteEl = notesList.querySelector('.note-card[data-id="' + CSS.escape(id) + '"]');
      if (!noteEl) { Chronicle.notify('That note isn’t here any more.', 'info'); return; }
      noteEl.scrollIntoView({ block: 'nearest' });
      noteEl.classList.add('note-highlight');
      setTimeout(function () { noteEl.classList.remove('note-highlight'); }, 2000);
    }

    function setTab(name) {
      state.tab = name;
      tabBtns.forEach(function (b) {
        var on = b.getAttribute('data-tab') === name;
        b.classList.toggle('notes-tab-active', on);
        b.setAttribute('aria-selected', String(on));
      });
    }

    // --- API Functions ---

    function apiUrl(path) {
      return '/campaigns/' + campaignId + '/notes' + (path || '');
    }

    function journalUrl(noteId) {
      return '/campaigns/' + encodeURIComponent(campaignId) + '/journal' + (noteId ? '/' + encodeURIComponent(noteId) : '');
    }

    function fetchNote(id) {
      return Chronicle.apiFetch(apiUrl('/' + encodeURIComponent(id)))
        .then(function (r) { return r.ok ? r.json() : null; })
        .catch(function () { return null; });
    }

    // Jots deleted but still inside their undo window: a reload from the
    // server, which still has them, must not bring them back.
    var heldIds = {};
    function jotsOnly(list) {
      return (list || []).filter(function (n) { return n.entityId && !n.isFolder && !heldIds[n.id]; });
    }

    // --- The Player Notes store ---

    // Who can read a Player Note, in a jot's words and back. 'gm_scribe' has
    // no jot twin: it is offered only on a note that already has it.
    var AUDIENCE = { private: 'private', party: 'everyone', gm: 'dm_only', gm_scribe: 'dm_scribe', custom: 'custom' };

    function isPlayerNote(note) { return !!note && note.store === 'player'; }

    /** The plain text of a Player Note kept only as editor JSON. */
    function jsonText(node) {
      if (!node || typeof node !== 'object') return '';
      if (typeof node.text === 'string') return node.text;
      return (node.content || []).map(jsonText).join(node.type === 'doc' ? '\n' : '');
    }

    function fromPlayerNote(n) {
      // An audience not known here must never read as "Only you".
      var vis = Object.keys(AUDIENCE).filter(function (k) { return AUDIENCE[k] === n.audience; })[0] || 'unknown';
      var text = n.bodyHtml ? '' : jsonText(n.body);
      return {
        id: n.id, store: 'player', entityId: n.entityId, userId: n.authorUserId,
        title: n.title || '', entryHtml: n.bodyHtml || (text ? '<p>' + Chronicle.escapeHtml(text) + '</p>' : ''),
        content: [], visibility: vis, sharedWith: n.sharedWith || [], pinned: !!n.pinned,
        createdAt: n.createdAt, updatedAt: n.updatedAt
      };
    }

    /** A change in a jot's words, as the Player Notes API takes it. */
    function toPlayerNote(data) {
      var out = {};
      if ('title' in data) out.title = data.title;
      if ('entryHtml' in data) out.bodyHtml = data.entryHtml;
      if ('pinned' in data) out.pinned = data.pinned;
      if ('visibility' in data) {
        out.audience = AUDIENCE[data.visibility];
        if (data.visibility === 'custom') out.sharedWith = data.sharedWith;
      }
      return out;
    }

    /** Where a note is saved and deleted: its own store's address. */
    function noteUrl(note, id) {
      return isPlayerNote(note)
        ? '/campaigns/' + campaignId + '/entities/' + encodeURIComponent(note.entityId) + '/notes/' + encodeURIComponent(id)
        : apiUrl('/' + id);
    }

    /** A page's Player Notes, or the viewer's own on every page. */
    function fetchPlayerNotes(pageId, read) {
      if (!playerNotes) return Promise.resolve([]);
      return Chronicle.apiFetch('/campaigns/' + campaignId + (pageId ? '/entities/' + encodeURIComponent(pageId) + '/notes' : '/player-notes/own'))
        .then(read).then(function (list) { return (list || []).map(fromPlayerNote); });
    }

    /**
     * @param {boolean} [quiet] keep the list on screen while it reloads
     *   (a live update), instead of showing the loading line.
     */
    function loadNotes(quiet) {
      // The jot being edited keeps what was typed over the fresh copy.
      keepEditingInputs();
      var editing = state.editingId ? findNote(state.editingId) : null;
      if (!quiet) {
        state.loading = true;
        renderNotes();
      }

      // One store failing fails the load: half a list would pass for all of it.
      // A page or store that isn't the viewer's has nothing for them.
      var read = function (r) {
        if (r.status === 403 || r.status === 404) return [];
        if (!r.ok) throw new Error('HTTP ' + r.status);
        return r.json();
      };

      return Promise.all([
        Chronicle.apiFetch(apiUrl('?scope=jots')).then(read),
        entityId ? Chronicle.apiFetch(apiUrl('?scope=entity&entity_id=' + encodeURIComponent(entityId))).then(read) : [],
        fetchPlayerNotes('', read),
        entityId ? fetchPlayerNotes(entityId, read) : []
      ]).then(function (results) {
        // Someone started editing while a live reload was out: drawing now
        // would replace the editor under them, so try again later.
        if (quiet && state.editingId !== (editing ? editing.id : null)) {
          live.refresh(2000);
          return;
        }
        state.jots = jotsOnly(results[0]).concat(jotsOnly(results[2])).filter(function (n) { return n.userId === currentUserId; });
        state.pageJots = jotsOnly(results[1]).concat(jotsOnly(results[3]));
        if (editing) replaceNoteInState(editing);
        state.loading = false;
        state.loadFailed = false;
        updateTabCount();
        if (state.showId) pickTabFor(state.showId);
        renderNotes();
        revealAsked();
        loadPageNames();
        loadRefs();
      }).catch(function () {
        if (quiet) return;
        state.loading = false;
        state.loadFailed = true;
        state.jots = [];
        state.pageJots = [];
        renderNotes();
      });
    }

    /** Names this page, for the title, and the pages of the viewer's notes. */
    function loadPageNames() {
      var want = entityId && !(entityId in state.pageNames) ? [entityId] : [];
      state.jots.forEach(function (n) {
        if (!(n.entityId in state.pageNames) && want.indexOf(n.entityId) === -1) want.push(n.entityId);
      });
      // The server names up to 200 pages per request.
      for (var i = 0; i < want.length; i += 200) askPageNames(want.slice(i, i + 200));
    }

    function askPageNames(ids) {
      Chronicle.apiFetch(apiUrl('/page-names?ids=' + encodeURIComponent(ids.join(','))))
        .then(function (r) { return r.ok ? r.json() : {}; })
        .then(function (names) {
          // A page the viewer cannot see stays unnamed ("" marks it asked).
          ids.forEach(function (id) { state.pageNames[id] = (names && names[id]) || ''; });
          paintTitle();
          if (state.tab === 'mine') renderNotes();
        })
        .catch(function () { /* the cards say "on a page" */ });
    }

    function paintTitle() {
      var name = entityId && state.pageNames[entityId];
      headerTitle.textContent = name ? 'Notes on ' + name : 'Notes';
      headerTitle.title = headerTitle.textContent;
    }

    /** How many Journal notes the viewer can see link to this page. */
    function loadRefs() {
      if (!entityId || !refsBox) return;
      Chronicle.apiFetch(apiUrl('/page-refs?entity_id=' + encodeURIComponent(entityId)))
        .then(function (r) { return r.ok ? r.json() : []; })
        .then(function (refs) {
          state.refs = refs || [];
          renderRefs();
        })
        .catch(function () { /* the box keeps its last count */ });
    }

    /**
     * Loads this page's jot count for the tab while the panel is closed.
     * Away from a page a jot can't be written, so there the tab only shows
     * once the viewer has jots of their own to read; until then it would
     * invite a note it can't take.
     */
    function loadCount() {
      var read = function (r) { return r.ok ? r.json() : []; };
      if (!entityId) {
        if (embedded) return;
        fab.hidden = true;
        Promise.all([Chronicle.apiFetch(apiUrl('?scope=jots')).then(read), fetchPlayerNotes('', read)])
          .then(function (lists) {
            fab.hidden = !jotsOnly(lists[0].concat(lists[1])).some(function (n) { return n.userId === currentUserId; });
          })
          .catch(function () { /* no list, no tab: nothing to read here */ });
        return;
      }
      Promise.all([Chronicle.apiFetch(apiUrl('?scope=entity&entity_id=' + encodeURIComponent(entityId))).then(read), fetchPlayerNotes(entityId, read)])
        .then(function (lists) {
          if (state.open) return;
          state.pageJots = jotsOnly(lists[0].concat(lists[1]));
          updateTabCount();
        })
        .catch(function () { /* the tab just shows no count */ });
    }

    function updateTabCount() {
      var n = entityId ? state.pageJots.length : 0;
      tabCount.hidden = n === 0;
      tabCount.textContent = String(n);
      fab.setAttribute('aria-label', n ? 'Open jot notes, ' + n + ' on this page' : 'Open jot notes');
    }

    /**
     * Leaves the jot being edited before another one opens: its unsaved
     * edit is saved and its edit lock handed back.
     */
    function leaveEditing(nextId) {
      flushAutosave();
      if (state.lockedNoteId && state.lockedNoteId !== nextId) releaseLock(state.lockedNoteId);
    }

    /**
     * Saves what is in the writing line as a jot on this page. With edit, the
     * new jot (empty or not) opens in the full editor, the cursor in its body.
     */
    var creating = false;
    function createNote(edit) {
      var text = state.draft.text.trim();
      if (!entityId || creating || (!text && !edit)) return;
      if (edit) leaveEditing(null);
      creating = true;
      var sent = state.draft.text;
      var body = { title: '', entityId: entityId, content: [{ type: 'text', value: text }], visibility: state.draft.visibility };
      if (body.visibility === 'custom') body.sharedWith = state.draft.sharedWith;
      Chronicle.apiFetch(apiUrl(), { method: 'POST', body: body }).then(function (r) {
        if (!r.ok) throw new Error('HTTP ' + r.status);
        return r.json();
      }).then(function (note) {
        creating = false;
        // The next note starts private again, so one shared note never
        // shares the ones after it.
        // Words typed while this one was on its way begin the next note.
        var typed = state.draft.text;
        state.draft = emptyDraft();
        if (typed !== sent) state.draft.text = typed.indexOf(sent) === 0 ? typed.slice(sent.length).replace(/^\s+/, '') : typed;
        keepDraft();
        composeInput.value = state.draft.text;
        paintCompose();
        addNoteToState(note);
        if (!edit) { renderNotes(); notesList.scrollTop = 0; return; }
        withEditor(function () {
          state.editingId = note.id;
          renderNotes();
          var ed = miniEditors[note.id];
          if (ed && ed.commands) ed.commands.focus('end');
        });
      }).catch(function () {
        // The words stay in the line, so Enter tries again.
        creating = false;
        Chronicle.notify('That note didn’t save. Your words are still there; press Enter to try again.', 'error');
      });
    }

    function addNoteToState(note) {
      if (entityId) setTab('page');
      state.pageJots.unshift(note);
      if (note.userId === currentUserId) state.jots.unshift(note);
      updateTabCount();
    }

    function updateNote(id, data, keepalive) {
      var player = isPlayerNote(findNote(id));
      return Chronicle.apiFetch(noteUrl(findNote(id), id), {
        method: 'PUT',
        body: player ? toPlayerNote(data) : data,
        keepalive: !!keepalive
      }).then(function (r) {
        if (!r.ok) throw new Error('HTTP ' + r.status);
        return r.json();
      }).then(function (updated) {
        if (player) updated = fromPlayerNote(updated);
        replaceNoteInState(updated);
        return updated;
      });
    }

    // The jot leaves the lists at once and is held out of reloads, so
    // nothing brings it back in the undo window; the request waits until
    // the window closes.
    function deleteNote(id) {
      var url = noteUrl(findNote(id), id);
      var was = { jots: state.jots.slice(), pageJots: state.pageJots.slice() };
      var drop = function () {
        heldIds[id] = true;
        state.jots = state.jots.filter(function (n) { return n.id !== id; });
        state.pageJots = state.pageJots.filter(function (n) { return n.id !== id; });
        if (state.editingId === id) state.editingId = null;
        updateTabCount();
        renderNotes();
      };
      // Undo or a failed delete puts the jot back where it was.
      var putBack = function () {
        delete heldIds[id];
        var keep = function (list, old) {
          var j = old.filter(function (n) { return n.id === id; })[0];
          if (!j || list.some(function (n) { return n.id === id; })) return list;
          var at = old.indexOf(j), out = list.slice();
          out.splice(Math.min(at, out.length), 0, j);
          return out;
        };
        state.jots = keep(state.jots, was.jots);
        state.pageJots = keep(state.pageJots, was.pageJots);
        updateTabCount();
        renderNotes();
      };
      Chronicle.holdForUndo({
        message: 'Note deleted',
        hide: drop,
        restore: putBack,
        commit: function (leaving) {
          // Release lock before deleting if we hold one.
          if (state.lockedNoteId === id) {
            releaseLockIfHeld();
          }
          Chronicle.apiFetch(url, {
            method: 'DELETE',
            keepalive: !!leaving
          }).then(function (r) {
            if (!r.ok) throw new Error('HTTP ' + r.status);
            delete heldIds[id];
          }).catch(function () {
            putBack();
            Chronicle.notify('Could not delete the note.', 'error');
          });
        }
      });
    }

    function toggleCheck(noteId, blockIdx, itemIdx) {
      Chronicle.apiFetch(apiUrl('/' + noteId + '/toggle'), {
        method: 'POST',
        body: { blockIndex: blockIdx, itemIndex: itemIdx }
      }).then(function (r) { return r.json(); })
        .then(function (updated) {
          replaceNoteInState(updated);
          renderNotes();
        });
    }

    function replaceNoteInState(updated) {
      state.jots = state.jots.map(function (n) { return n.id === updated.id ? updated : n; });
      state.pageJots = state.pageJots.map(function (n) { return n.id === updated.id ? updated : n; });
    }

    /**
     * Sends a jot to the Journal: the server makes (or finds) the private
     * Journal note, and the Journal opens at it.
     */
    function sendToJournal(noteId) {
      Chronicle.apiFetch(apiUrl('/' + encodeURIComponent(noteId) + '/send-to-journal'), { method: 'POST' })
        .then(function (r) {
          if (!r.ok) throw new Error('HTTP ' + r.status);
          return r.json();
        })
        .then(function (res) {
          if (res.jot) replaceNoteInState(res.jot);
          renderNotes();
          Chronicle.notify(res.existing ? 'Already in the Journal.' : 'Sent to the Journal, linked both ways.', 'success');
          openInJournal(res.note.id);
        })
        .catch(function () {
          Chronicle.notify('Could not send the note to the Journal.', 'error');
        });
    }

    function openInJournal(noteId) {
      flushAutosave();
      if (Chronicle.openJournalNote && Chronicle.openJournalNote(noteId)) return;
      Chronicle.go(journalUrl(noteId));
    }

    // --- Locking API ---

    /** Acquire edit lock on a shared note. Returns the refreshed note or null. */
    function acquireLock(noteId) {
      return Chronicle.apiFetch(apiUrl('/' + noteId + '/lock'), {
        method: 'POST'
      }).then(function (r) {
        if (!r.ok) return null;
        return r.json();
      }).then(function (note) {
        if (note) {
          replaceNoteInState(note);
          state.lockedNoteId = noteId;
          startHeartbeat(noteId);
        }
        return note;
      });
    }

    /** Release a held lock. */
    function releaseLock(noteId) {
      stopHeartbeat();
      state.lockedNoteId = null;
      return Chronicle.apiFetch(apiUrl('/' + noteId + '/unlock'), {
        method: 'POST'
      }).catch(function () { /* best effort */ });
    }

    /** Release the currently held lock, if any. */
    function releaseLockIfHeld() {
      if (state.lockedNoteId) {
        releaseLock(state.lockedNoteId);
      }
    }

    /** Send heartbeat to keep the lock alive. */
    function sendHeartbeat(noteId) {
      Chronicle.apiFetch(apiUrl('/' + noteId + '/heartbeat'), {
        method: 'POST'
      }).catch(function () { /* best effort */ });
    }

    function startHeartbeat(noteId) {
      stopHeartbeat();
      state.lockHeartbeatTimer = setInterval(function () {
        sendHeartbeat(noteId);
      }, HEARTBEAT_INTERVAL);
    }

    function stopHeartbeat() {
      if (state.lockHeartbeatTimer) {
        clearInterval(state.lockHeartbeatTimer);
        state.lockHeartbeatTimer = null;
      }
    }

    // --- Version History API ---

    function loadVersions(noteId) {
      state.versionsLoading = true;
      state.versionsNoteId = noteId;
      state.versions = [];
      renderNotes();

      Chronicle.apiFetch(apiUrl('/' + noteId + '/versions')).then(function (r) { return r.ok ? r.json() : []; })
        .then(function (versions) {
          state.versions = versions || [];
          state.versionsLoading = false;
          renderNotes();
        }).catch(function () {
          state.versions = [];
          state.versionsLoading = false;
          renderNotes();
        });
    }

    function restoreVersion(noteId, versionId) {
      Chronicle.apiFetch(apiUrl('/' + noteId + '/versions/' + versionId + '/restore'), {
        method: 'POST'
      }).then(function (r) { return r.json(); })
        .then(function (note) {
          replaceNoteInState(note);
          state.versionsNoteId = null;
          state.versions = [];
          renderNotes();
        });
    }

    // --- Members API (for share picker) ---

    /** Fetch campaign members for the share picker. Caches the result. */
    function fetchMembers() {
      if (state.members) return Promise.resolve(state.members);
      if (state.membersLoading) return state.membersLoading;
      state.membersLoading = Chronicle.apiFetch(apiUrl('/members'))
        .then(function (r) { return r.ok ? r.json() : []; })
        .then(function (members) {
          // Exclude the current user from the picker. The wire shape is the
          // memberRef in internal/widgets/notes/handler.go — user_id/username/
          // role — so match on user_id, not a non-existent `id`.
          state.members = (members || []).filter(function (m) {
            return m && m.user_id && m.user_id !== currentUserId;
          });
          state.membersLoading = null;
          return state.members;
        })
        .catch(function () {
          state.membersLoading = null;
          state.members = [];
          return [];
        });
      return state.membersLoading;
    }

    /** The viewer's Journal notes, for the [[ picker. Loaded once, on first edit. */
    function loadJournalForLinks() {
      if (state.journal) return;
      state.journal = [];
      Chronicle.apiFetch(apiUrl('/index'))
        .then(function (r) { return r.ok ? r.json() : { notes: [] }; })
        .then(function (idx) {
          state.journal = ((idx && idx.notes) || []).filter(function (n) { return !n.isFolder && !n.archived; });
          if (Chronicle.NoteLabels) Chronicle.NoteLabels.prime(campaignId, state.journal);
        })
        .catch(function () { /* pages still link; notes just are not offered */ });
    }

    function linkCandidates(query) {
      var q = (query || '').trim().toLowerCase();
      return (state.journal || []).filter(function (n) {
        return !q || (n.title || '').toLowerCase().indexOf(q) !== -1;
      }).slice(0, 6).map(function (n) {
        return { id: n.id, title: n.title || 'Untitled', sub: 'Journal note' };
      });
    }

    // --- Rendering ---

    /** Jots flat, pinned first, then the most recently changed. */
    function sortJots(list) {
      return list.slice().sort(function (a, b) {
        if (!!a.pinned !== !!b.pinned) return a.pinned ? -1 : 1;
        return (Date.parse(b.updatedAt) || 0) - (Date.parse(a.updatedAt) || 0);
      });
    }

    function renderRefs() {
      if (!refsBox) return;
      var refs = state.refs || [];
      // Nothing linking here is nothing to say.
      refsBox.hidden = refs.length === 0;
      refsBox.querySelector('.jot-refs-count').textContent = refs.length;
      refsBox.querySelector('.jot-refs-noun').textContent = refs.length === 1 ? 'Journal note references this page' : 'Journal notes reference this page';
      var list = refsBox.querySelector('.jot-refs-list');
      var html = refs.slice(0, REF_CAP).map(function (r) {
        return '<a class="refline" href="' + Chronicle.escapeAttr(journalUrl(r.id)) + '" data-open-note="' + Chronicle.escapeAttr(r.id) + '">' +
          Chronicle.escapeHtml(r.title || 'Untitled') + ' <i class="fa-solid fa-arrow-right" aria-hidden="true"></i></a>';
      }).join('');
      if (refs.length > REF_CAP) {
        html += '<a class="refline more" href="' + Chronicle.escapeAttr(journalUrl() + '?links=' + encodeURIComponent(entityId)) + '">+' +
          (refs.length - REF_CAP) + ' more — see them in the Journal</a>';
      }
      list.innerHTML = html;
    }

    function renderNotes() {
      keepEditingInputs();
      // If version history sub-panel is open, render that instead.
      if (state.versionsNoteId) {
        renderVersionsPanel();
        return;
      }
      paintTitle();

      if (state.loading) {
        notesList.innerHTML = '<div class="notes-empty"><i class="fa-solid fa-spinner fa-spin"></i> Loading...</div>';
        return;
      }

      var list = state.tab === 'page' ? state.pageJots : state.jots;
      // A short list needs no filter; one in use stays.
      searchBox.hidden = list.length < 8 && !state.searchFilter;
      if (state.searchFilter) {
        var q = state.searchFilter;
        list = list.filter(function (n) { return searchText(n).indexOf(q) !== -1; });
      }
      if (!list.length) {
        if (state.loadFailed) {
          notesList.innerHTML = '<div class="notes-empty">Couldn\'t load your notes.<br><button type="button" class="notes-retry" data-jot-retry>Try again</button></div>';
          notesList.querySelector('[data-jot-retry]').addEventListener('click', function () { loadNotes(); });
          return;
        }
        var emptyMsg = state.searchFilter ? 'No notes match'
          : state.tab === 'page' ? 'No notes on this page yet.'
            : 'No notes yet. Notes live on pages: open one to write a note.';
        notesList.innerHTML = '<div class="notes-empty">' + Chronicle.escapeHtml(emptyMsg) + '</div>';
        return;
      }

      notesList.innerHTML = sortJots(list).map(renderNoteCard).join('');
      // Writers and the people a note is for are named; names load once, then
      // the lines that use them are filled in where they stand.
      if (!state.members && !state.membersLoading && list.some(function (n) { return n.userId !== currentUserId || n.visibility === 'custom'; })) {
        fetchMembers().then(paintWho);
      }

      // [[links]] to notes are stored without titles; label them for this viewer.
      if (noteLinksOff) noteLinksOff();
      noteLinksOff = Chronicle.hydrateNoteLinks ? Chronicle.hydrateNoteLinks(notesList, campaignId) : null;
      bindCardEvents();
      initMiniEditors();
      // Saved diagrams in the cards that show HTML are drawn here.
      if (Chronicle.EditorDiagram && Chronicle.EditorDiagram.hydrate) Chronicle.EditorDiagram.hydrate(notesList);
    }

    /**
     * Carries what is typed in the jot being edited into its state before the
     * list is drawn again, so a redraw (a share change, page names arriving)
     * never puts back an older title or checklist line. Nothing is saved here.
     */
    function keepEditingInputs() {
      if (!state.editingId) return;
      var card = notesList.querySelector('.note-card[data-id="' + state.editingId + '"]');
      var note = findNote(state.editingId);
      if (!card || !note) return;
      var titleInput = card.querySelector('.note-title-input');
      if (titleInput) note.title = titleInput.value.trim() || (isPlayerNote(note) ? '' : 'Untitled');
      card.querySelectorAll('.note-check-text-input').forEach(function (inp) {
        var b = note.content && note.content[parseInt(inp.getAttribute('data-block'), 10)];
        var it = b && b.items && b.items[parseInt(inp.getAttribute('data-item'), 10)];
        if (it) it.text = inp.value;
      });
    }

    /** The writer's name, once the members have loaded; '' until then. */
    function authorName(userId) {
      var m = (state.members || []).filter(function (x) { return x.user_id === userId; })[0];
      return m ? (m.username || '') : '';
    }

    /** Who can read a note, as the line under it says it. */
    function whoReads(note) {
      var gm = 'the ' + Chronicle.gmTerm();
      var mine = !note.userId || note.userId === currentUserId;
      var writer = authorName(note.userId) || 'Someone';
      switch (visOf(note)) {
        case 'party': return mine ? 'You and the party' : writer + ', for the party';
        case 'gm': return mine ? 'You and ' + gm : writer + ', for ' + gm;
        case 'gm_scribe': return mine ? 'You, ' + gm + ' and Scribes' : writer + ', for ' + gm + ' and Scribes';
        case 'custom': return mine ? 'You and ' + peopleWords(note.sharedWith || []) : writer + ', shared with you';
        case 'private': return mine ? 'Only you' : writer;
        default: return mine ? 'Shared' : writer + ', shared';
      }
    }

    /** "Mara", "Mara and Priya", "3 others". */
    function peopleWords(ids) {
      var names = ids.map(authorName);
      if (ids.length === 1) return names[0] || '1 other';
      if (ids.length === 2 && names[0] && names[1]) return names.join(' and ');
      return ids.length + ' others';
    }

    function paintWho() {
      notesList.querySelectorAll('.note-who').forEach(function (el) {
        var note = findNote(el.closest('.note-card').getAttribute('data-id'));
        if (note) el.textContent = el.title = whoReads(note);
      });
      var word = compose && compose.querySelector('.note-share-word');
      if (word) word.textContent = whoReads(state.draft);
    }

    function visOf(note) {
      return note.visibility || (note.isShared ? 'party' : (note.sharedWith && note.sharedWith.length ? 'custom' : 'private'));
    }

    /** A note's title, or '' for one without: its words speak for it. */
    function titleOf(note) { return note.title && note.title !== 'Untitled' ? note.title : ''; }

    /** Everything the filter looks in: title, page and words. */
    function searchText(note) {
      var words = [titleOf(note), state.pageNames[note.entityId] || ''];
      if (note.entryHtml) words.push(new DOMParser().parseFromString(note.entryHtml, 'text/html').body.textContent);
      (note.content || []).forEach(function (b) {
        if (b.value && !note.entryHtml) words.push(b.value);
        (b.items || []).forEach(function (it) { words.push(it.text || ''); });
      });
      return words.join(' ').toLowerCase();
    }

    /** The Share word and its who-can-see-it list, for a note or the draft. */
    function shareHtml(note, kind, word, caret) {
      var nid = Chronicle.escapeAttr(note.id);
      var vis = visOf(note);
      var gm = Chronicle.gmTerm();
      var opt = function (value, label) {
        return '<label class="note-share-opt"><input type="radio" name="share-' + nid + '" value="' + (value === 'custom' ? 'specific' : value) + '"' +
          (vis === value ? ' checked' : '') + '> ' + Chronicle.escapeHtml(label) + '</label>';
      };
      return '<div class="note-share-wrap">' +
        '<button type="button" class="note-share-btn" title="Who can read this note" aria-haspopup="true" aria-expanded="false"><span class="note-share-word">' + Chronicle.escapeHtml(word) + '</span>' +
        (caret ? ' <i class="fa-solid fa-chevron-down" aria-hidden="true"></i>' : '') + '</button>' +
        '<div class="note-share-popover note-share-hidden" data-note-id="' + nid + '" data-kind="' + kind + '">' +
        '<div class="note-share-opts" role="radiogroup" aria-label="Who can read this note">' +
        opt('private', 'Only you') + opt('party', 'The party') + opt('gm', 'The ' + gm) +
        (vis === 'gm_scribe' ? opt('gm_scribe', 'The ' + gm + ' and Scribes') : '') +
        opt('custom', 'Specific people') +
        '</div>' +
        '<div class="note-share-members' + (vis === 'custom' ? '' : ' note-share-hidden') + '" data-note-id="' + nid + '">' +
        '<div class="note-share-members-loading">Loading…</div>' +
        '</div></div></div>';
    }

    function toolBtn(cls, icon, label, attrs) {
      return '<button type="button" class="note-btn ' + cls + '" title="' + label + '" aria-label="' + label + '"' + (attrs || '') + '><i class="fa-solid ' + icon + '" aria-hidden="true"></i></button>';
    }

    function renderNoteCard(note) {
      var isEditing = state.editingId === note.id;
      var isOwner = note.userId === currentUserId;
      var player = isPlayerNote(note);
      var isLockedByOther = visOf(note) !== 'private' && note.lockedBy && note.lockedBy !== currentUserId && note.lockedAt;
      var title = titleOf(note);
      var accent = /^#[0-9a-fA-F]{3,8}$/.test(note.color || '') && note.color !== '#374151' ? ' style="--note-edge:' + note.color + '"' : '';
      var html = '<div class="note-card' + (accent ? ' has-edge' : '') + (isEditing ? ' is-editing' : '') + '"' + accent + ' data-id="' + Chronicle.escapeAttr(note.id) + '">';

      if (isEditing) {
        html += '<input type="text" class="note-title-input" value="' + Chronicle.escapeAttr(title) + '" placeholder="Title, if it needs one" aria-label="Title" maxlength="200">';
      } else if (title || note.pinned || isLockedByOther) {
        html += '<div class="note-card-header"><span class="note-title">' + Chronicle.escapeHtml(title) + '</span>' +
          (isLockedByOther ? '<span class="note-lock-badge" title="Being edited by someone else"><i class="fa-solid fa-lock" aria-hidden="true"></i></span>' : '') +
          (note.pinned ? '<span class="note-pin-mark" title="Pinned"><i class="fa-solid fa-thumbtack" aria-hidden="true"></i></span>' : '') + '</div>';
      }

      // Content blocks.
      html += '<div class="note-card-body">';

      if (isEditing) {
        // TipTap rich text editor mount point (initialized after DOM insertion).
        html += '<div class="note-tiptap-mount" data-note-editor="' + Chronicle.escapeAttr(note.id) + '"></div>';

        // Checklist blocks remain as interactive checkboxes (not TipTap).
        (note.content || []).forEach(function (block, bIdx) {
          if (block.type !== 'checklist') return;
          html += '<div class="note-checklist" data-block="' + bIdx + '">';
          (block.items || []).forEach(function (item, iIdx) {
            var checked = item.checked ? ' checked' : '';
            var strikeClass = item.checked ? ' note-checked' : '';
            html += '<label class="note-check-item' + strikeClass + '">';
            html += '<input type="checkbox"' + checked + ' data-block="' + bIdx + '" data-item="' + iIdx + '" class="note-checkbox">';
            html += '<input type="text" class="note-check-text-input" value="' + Chronicle.escapeAttr(item.text) + '" data-block="' + bIdx + '" data-item="' + iIdx + '" placeholder="List item...">';
            html += '</label>';
          });
          html += '<button class="note-add-check-item" data-block="' + bIdx + '"><i class="fa-solid fa-plus word-ic text-[9px]"></i> Add item</button>';
          html += '</div>';
        });
        // A Player Note's page editor writes none of these.
        if (!player) html += '<div class="note-add-block"><button class="note-add-tasks" type="button" title="Checklist" aria-label="Checklist"><i class="fa-solid fa-list-check"></i></button>' +
          (Chronicle.EditorImage ? '<button class="note-add-picture" type="button" title="Picture" aria-label="Picture"><i class="fa-solid fa-image"></i></button>' : '') +
          (Chronicle.EditorDiagram && Chronicle.EditorDiagram.insert ? '<button class="note-add-diagram" type="button" title="Diagram" aria-label="Diagram"><i class="fa-solid fa-diagram-project"></i></button>' : '') + '</div>';
      } else {
        // Display mode: the rich text, then any checklist blocks.
        if (note.entryHtml) {
          html += '<div class="note-entry-html">' + note.entryHtml + '</div>';
        } else {
          (note.content || []).forEach(function (block) {
            if (block.type === 'text' && block.value) {
              html += '<p class="note-text">' + Chronicle.escapeHtml(block.value) + '</p>';
            }
          });
        }
        (note.content || []).forEach(function (block, bIdx) {
          if (block.type !== 'checklist') return;
          html += '<div class="note-checklist" data-block="' + bIdx + '">';
          (block.items || []).forEach(function (item, iIdx) {
            var checked = item.checked ? ' checked' : '';
            var strikeClass = item.checked ? ' note-checked' : '';
            html += '<label class="note-check-item' + strikeClass + '">';
            html += '<input type="checkbox"' + checked + ' data-block="' + bIdx + '" data-item="' + iIdx + '" class="note-checkbox">';
            html += '<span>' + Chronicle.escapeHtml(item.text) + '</span>';
            html += '</label>';
          });
          html += '</div>';
        });
      }
      html += '</div>';

      // Under the words: who can read it, and on the other tab where it is.
      html += '<div class="note-foot"><span class="note-foot-words">';
      if (state.tab === 'mine') {
        var pageName = note.entityId === entityId ? 'this page' : state.pageNames[note.entityId];
        html += '<a class="jot-page"' + (note.entityId === entityId ? ' data-here' : '') + ' href="/campaigns/' + Chronicle.escapeAttr(encodeURIComponent(campaignId)) + '/entities/' + Chronicle.escapeAttr(encodeURIComponent(note.entityId)) +
          '#note=' + Chronicle.escapeAttr(encodeURIComponent(note.id)) + '">On ' + Chronicle.escapeHtml(pageName || 'a page') + '</a> · ';
      }
      html += '<span class="note-who" title="' + Chronicle.escapeAttr(whoReads(note)) + '">' + Chronicle.escapeHtml(whoReads(note)) + '</span></span>';
      if (!isEditing) {
        var tools = '';
        if (isOwner) {
          tools += toolBtn('note-pin-btn', 'fa-thumbtack', note.pinned ? 'Unpin' : 'Pin');
          if (!player) tools += note.linkedNoteId
            ? toolBtn('', 'fa-link', 'Open in Journal', ' data-open-journal="' + Chronicle.escapeAttr(note.linkedNoteId) + '"')
            : toolBtn('', 'fa-paper-plane', 'Send to Journal', ' data-send-journal');
        }
        if (!player) tools += toolBtn('note-history-btn', 'fa-clock-rotate-left', 'Version history');
        if (!isLockedByOther && (isOwner || !player)) tools += toolBtn('note-edit-btn', 'fa-pen', 'Edit');
        if (isOwner) tools += toolBtn('note-delete-btn', 'fa-trash-can', 'Delete');
        // On touch the tools wait behind one button, so they never crowd the list.
        if (tools) html += '<div class="note-actions">' + tools + '</div>' + toolBtn('note-more-btn', 'fa-ellipsis', 'More', ' aria-expanded="false"');
      }
      if (isOwner) html += shareHtml(note, 'note', 'Share');
      if (isEditing) html += '<button type="button" class="note-done-btn">Done</button>';
      html += '</div>';

      html += '</div>';
      return html;
    }

    /** Render the version history sub-panel. */
    function renderVersionsPanel() {
      var note = findNote(state.versionsNoteId);
      var title = Chronicle.escapeHtml(note && titleOf(note) || 'Note');

      headerTitle.textContent = 'History';

      if (state.versionsLoading) {
        notesList.innerHTML = '<div class="notes-versions-header">' +
          '<button class="note-btn notes-versions-back" title="Back"><i class="fa-solid fa-arrow-left"></i></button>' +
          '<span class="notes-versions-title">' + title + '</span>' +
          '</div>' +
          '<div class="notes-empty"><i class="fa-solid fa-spinner fa-spin"></i> Loading...</div>';
        bindVersionsBackBtn();
        return;
      }

      var html = '<div class="notes-versions-header">' +
        '<button class="note-btn notes-versions-back" title="Back"><i class="fa-solid fa-arrow-left"></i></button>' +
        '<span class="notes-versions-title">' + title + '</span>' +
        '</div>';

      if (!state.versions || state.versions.length === 0) {
        html += '<div class="notes-empty">No version history yet</div>';
      } else {
        html += '<div class="notes-versions-list">';
        state.versions.forEach(function (v) {
          var date = new Date(v.createdAt);
          var dateStr = date.toLocaleDateString() + ' ' + date.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
          html += '<div class="notes-version-item" data-vid="' + Chronicle.escapeAttr(v.id) + '">';
          html += '<div class="notes-version-info">';
          html += '<span class="notes-version-title">' + Chronicle.escapeHtml(v.title || 'Untitled') + '</span>';
          html += '<span class="notes-version-date">' + Chronicle.escapeHtml(dateStr) + '</span>';
          html += '</div>';
          html += '<button class="note-btn notes-version-restore" title="Restore this version"><i class="fa-solid fa-rotate-left text-[10px]"></i></button>';
          html += '</div>';
        });
        html += '</div>';
      }

      notesList.innerHTML = html;
      bindVersionsBackBtn();
      bindVersionEvents();
    }

    function bindVersionsBackBtn() {
      var backBtn = notesList.querySelector('.notes-versions-back');
      if (backBtn) {
        backBtn.addEventListener('click', function (e) {
          e.stopPropagation();
          state.versionsNoteId = null;
          state.versions = [];
          renderNotes();
        });
      }
    }

    function bindVersionEvents() {
      notesList.querySelectorAll('.notes-version-restore').forEach(function (btn) {
        btn.addEventListener('click', function (e) {
          e.stopPropagation();
          var item = btn.closest('.notes-version-item');
          var vid = item.getAttribute('data-vid');
          restoreVersion(state.versionsNoteId, vid);
        });
      });
    }

    function bindCardEvents() {
      // Edit button -- for shared notes, acquire lock first.
      notesList.querySelectorAll('.note-edit-btn').forEach(function (btn) {
        btn.addEventListener('click', function (e) {
          e.stopPropagation();
          var card = btn.closest('.note-card');
          var noteId = card.getAttribute('data-id');
          var note = findNote(noteId);
          leaveEditing(noteId);
          if (note && !isPlayerNote(note) && note.visibility && note.visibility !== 'private') {
            acquireLock(noteId).then(function (locked) {
              if (locked) {
                withEditor(function () { state.editingId = noteId; renderNotes(); });
              } else {
                // The jot open before has already let go of its lock.
                if (state.editingId && state.editingId !== noteId) {
                  state.editingId = null;
                  renderNotes();
                }
                showLockError();
              }
            });
          } else {
            withEditor(function () { state.editingId = noteId; renderNotes(); });
          }
        });
      });

      // Done button -- save, exit editing, release lock.
      notesList.querySelectorAll('.note-done-btn').forEach(function (btn) {
        btn.addEventListener('click', function (e) {
          e.stopPropagation();
          var card = btn.closest('.note-card');
          var noteId = card.getAttribute('data-id');
          // Flush instead of an unconditional save: clicking Done blurs the
          // editor first (which already flushed if dirty), so a bare
          // save here would write the note a second time.
          flushAutosave();
          state.editingId = null;
          // Release lock if we hold one for this note.
          if (state.lockedNoteId === noteId) {
            releaseLock(noteId);
          }
          renderNotes();
        });
      });

      // Autosave: mark dirty + debounce on edits to the title and checklist
      // text inputs. The TipTap editor is wired separately via onUpdate in
      // initMiniEditors.
      notesList.querySelectorAll('.note-title-input, .note-check-text-input').forEach(function (inp) {
        inp.addEventListener('input', markNoteDirty);
      });

      // Pin (card foot, owner only).
      notesList.querySelectorAll('.note-pin-btn').forEach(function (btn) {
        btn.addEventListener('click', function (e) {
          e.stopPropagation();
          var noteId = btn.closest('.note-card').getAttribute('data-id');
          var note = findNote(noteId);
          if (note) {
            updateNote(noteId, { pinned: !note.pinned }).then(function () {
              renderNotes();
            }).catch(function () { Chronicle.notify('Could not pin the note.', 'error'); });
          }
        });
      });

      // Send to Journal / Open in Journal (card foot, owner only).
      notesList.querySelectorAll('[data-send-journal]').forEach(function (btn) {
        btn.addEventListener('click', function (e) {
          e.stopPropagation();
          sendToJournal(btn.closest('.note-card').getAttribute('data-id'));
        });
      });
      notesList.querySelectorAll('[data-open-journal]').forEach(function (btn) {
        btn.addEventListener('click', function (e) {
          e.stopPropagation();
          openInJournal(btn.getAttribute('data-open-journal'));
        });
      });

      bindShare(notesList);

      notesList.querySelectorAll('.note-more-btn').forEach(function (btn) {
        btn.addEventListener('click', function (e) {
          e.stopPropagation();
          var on = btn.closest('.note-card').classList.toggle('tools-open');
          btn.setAttribute('aria-expanded', String(on));
        });
      });

      // Delete button.
      notesList.querySelectorAll('.note-delete-btn').forEach(function (btn) {
        btn.addEventListener('click', function (e) {
          e.stopPropagation();
          var card = btn.closest('.note-card');
          deleteNote(card.getAttribute('data-id'), card);
        });
      });

      // History button.
      notesList.querySelectorAll('.note-history-btn').forEach(function (btn) {
        btn.addEventListener('click', function (e) {
          e.stopPropagation();
          loadVersions(btn.closest('.note-card').getAttribute('data-id'));
        });
      });

      // Checkbox toggle (works in both view and edit modes).
      notesList.querySelectorAll('.note-checkbox').forEach(function (cb) {
        cb.addEventListener('change', function () {
          var noteId = cb.closest('.note-card').getAttribute('data-id');
          var bIdx = parseInt(cb.getAttribute('data-block'), 10);
          var iIdx = parseInt(cb.getAttribute('data-item'), 10);
          toggleCheck(noteId, bIdx, iIdx);
        });
      });

      // Add an item to a legacy checklist block.
      notesList.querySelectorAll('.note-add-check-item').forEach(function (btn) {
        btn.addEventListener('click', function (e) {
          e.stopPropagation();
          var card = btn.closest('.note-card');
          var noteId = card.getAttribute('data-id');
          var bIdx = parseInt(btn.getAttribute('data-block'), 10);
          var note = findNote(noteId);
          if (note && note.content[bIdx] && note.content[bIdx].type === 'checklist') {
            // One save carries what was typed and the new, empty line.
            keepEditingInputs();
            note.content[bIdx].items.push({ text: '', checked: false });
            if (autosaveTimer) { clearTimeout(autosaveTimer); autosaveTimer = null; }
            notesDirty = false;
            saveEditingNote(noteId).then(function () {
              renderNotes();
              var inputs = notesList.querySelectorAll('.note-card[data-id="' + noteId + '"] .note-check-text-input[data-block="' + bIdx + '"]');
              if (inputs.length) inputs[inputs.length - 1].focus();
            });
          }
        });
      });

      // A checklist in the rich text, the same kind the Journal writes.
      notesList.querySelectorAll('.note-add-tasks').forEach(function (btn) {
        btn.addEventListener('mousedown', function (e) { e.preventDefault(); });
        btn.addEventListener('click', function (e) {
          e.stopPropagation();
          var ed = miniEditors[state.editingId];
          if (ed && ed.chain().toggleTaskList) ed.chain().focus().toggleTaskList().run();
        });
      });

      // A picture in the rich text. Pasting or dropping one works too.
      notesList.querySelectorAll('.note-add-picture').forEach(function (btn) {
        btn.addEventListener('mousedown', function (e) { e.preventDefault(); });
        btn.addEventListener('click', function (e) {
          e.stopPropagation();
          var ed = miniEditors[state.editingId];
          if (ed && Chronicle.EditorImage) Chronicle.EditorImage.pickAndInsert(ed, campaignId);
        });
      });

      // A diagram in the rich text (Mermaid text, drawn beside it).
      notesList.querySelectorAll('.note-add-diagram').forEach(function (btn) {
        btn.addEventListener('mousedown', function (e) { e.preventDefault(); });
        btn.addEventListener('click', function (e) {
          e.stopPropagation();
          var ed = miniEditors[state.editingId];
          if (ed && Chronicle.EditorDiagram) Chronicle.EditorDiagram.insert(ed);
        });
      });

      // Journal references open in the Journal.
      notesList.querySelectorAll('a.note-link').forEach(function (a) {
        a.addEventListener('click', function () { flushAutosave(); });
      });
    }

    /** The Share words inside root open and close their lists. */
    function bindShare(root) {
      root.querySelectorAll('.note-share-btn').forEach(function (btn) {
        btn.addEventListener('click', function (e) {
          e.stopPropagation();
          var popover = btn.nextElementSibling;
          panel.querySelectorAll('.note-share-popover').forEach(function (p) {
            if (p !== popover) p.classList.add('note-share-hidden');
          });
          var open = !popover.classList.toggle('note-share-hidden');
          btn.setAttribute('aria-expanded', String(open));
          if (!open) return;
          initSharePopover(popover);
          popover.scrollIntoView({ block: 'nearest' });
        });
      });
    }

    /** What a share list speaks for: a note in the list, or the one being written. */
    function shareTarget(popover) {
      if (popover.getAttribute('data-kind') === 'draft') {
        return {
          note: state.draft,
          set: function (data) {
            state.draft.visibility = data.visibility;
            state.draft.sharedWith = data.sharedWith || [];
            keepDraft();
            paintWho();
            return Promise.resolve();
          }
        };
      }
      var id = popover.getAttribute('data-note-id');
      return { note: findNote(id), set: function (data) { return updateNote(id, data); } };
    }

    /** Initialize a share popover: wire the four audiences and load members. */
    function initSharePopover(popover) {
      var target = shareTarget(popover);
      if (!target.note || popover._wired) {
        if (target.note && popover.querySelector('input[value="specific"]:checked')) loadShareMembers(popover);
        return;
      }
      popover._wired = true;

      popover.querySelectorAll('input[type="radio"]').forEach(function (radio) {
        radio.addEventListener('change', function () {
          var val = radio.value;
          var membersDiv = popover.querySelector('.note-share-members');
          if (val === 'specific') {
            if (membersDiv) membersDiv.classList.remove('note-share-hidden');
            // Nobody is picked yet, so the line must not keep a wider audience.
            if (target.note === state.draft && state.draft.visibility !== 'custom') target.set({ visibility: 'private' });
            loadShareMembers(popover);
            return;
          }
          if (membersDiv) membersDiv.classList.add('note-share-hidden');
          target.set({ visibility: val }).then(function () {
            if (popover.getAttribute('data-kind') === 'note') renderNotes();
          }).catch(shareFailed);
        });
      });

      // If "specific" is already selected, load members now.
      var specificRadio = popover.querySelector('input[value="specific"]');
      if (specificRadio && specificRadio.checked) {
        loadShareMembers(popover);
      }
    }

    // The list is drawn again, so it never shows a choice that wasn't kept.
    function shareFailed() {
      Chronicle.notify('Could not change who sees the note.', 'error');
      renderNotes();
    }

    /** Load and render member checkboxes in a share popover. */
    function loadShareMembers(popover) {
      var membersDiv = popover.querySelector('.note-share-members');
      if (!membersDiv) return;
      var target = shareTarget(popover);

      fetchMembers().then(function (members) {
        if (!members || members.length === 0) {
          membersDiv.innerHTML = '<div class="note-share-no-members">No other members</div>';
          return;
        }
        var currentShared = (target.note && target.note.visibility === 'custom' && target.note.sharedWith) || [];
        var html = '';
        members.forEach(function (m) {
          // memberRef fields (handler.go): user_id / username / role.
          var checked = currentShared.indexOf(m.user_id) !== -1 ? ' checked' : '';
          html += '<label class="note-share-member">';
          html += '<input type="checkbox" class="note-share-member-cb" value="' + Chronicle.escapeAttr(m.user_id) + '"' + checked + '>';
          html += ' ' + Chronicle.escapeHtml(m.username || m.user_id);
          html += '</label>';
        });
        membersDiv.innerHTML = html;
        popover.scrollIntoView({ block: 'nearest' });

        // Each tick shares with the ticked people; none ticked is private.
        membersDiv.querySelectorAll('.note-share-member-cb').forEach(function (cb) {
          cb.addEventListener('change', function () {
            var selected = [];
            membersDiv.querySelectorAll('.note-share-member-cb:checked').forEach(function (c) {
              selected.push(c.value);
            });
            var data = selected.length ? { visibility: 'custom', sharedWith: selected } : { visibility: 'private' };
            target.set(data).then(paintWho).catch(shareFailed);
          });
        });
      });
    }

    /** Say that someone else holds the jot. */
    function showLockError() {
      Chronicle.notify('This note is being edited by someone else', 'warning');
    }

    /**
     * Saves the jot being edited: its title and checklist lines as typed
     * (kept in state by keepEditingInputs, so this works while the card is
     * off screen) and the editor's text. Returns the save.
     */
    function saveEditingNote(noteId, keepalive) {
      var note = findNote(noteId);
      if (!note) return Promise.resolve(null);
      if (noteId === state.editingId) keepEditingInputs();

      var updateData = { title: note.title };
      var editor = miniEditors[noteId];
      if (editor) {
        var entryJSON = JSON.stringify(editor.getJSON());
        var entryHTML = editor.getHTML();
        updateData.entry = entryJSON;
        updateData.entryHtml = entryHTML;
        // Update local note state for display after save.
        note.entry = entryJSON;
        note.entryHtml = entryHTML;
      }
      // Legacy checklists live outside the editor.
      if (note.content && note.content.some(function (b) { return b.type === 'checklist'; })) {
        updateData.content = note.content;
      }

      return updateNote(noteId, updateData, keepalive).catch(function (err) {
        // A keepalive request is capped (about 64 KB) and fails with a
        // TypeError beyond that; a plain retry still works on a page that
        // is only hidden, so the text is not lost to the cap.
        if (keepalive && err instanceof TypeError) {
          return updateNote(noteId, updateData, false).catch(function () {
            Chronicle.notify('Could not save the note.', 'error');
            return null;
          });
        }
        Chronicle.notify('Could not save the note.', 'error');
        return null;
      });
    }

    /**
     * Mark the in-progress edit dirty and (re)arm the debounced autosave.
     * Called from every edit surface: the TipTap editor, the title input,
     * and the checklist text inputs.
     */
    function markNoteDirty() {
      notesDirty = true;
      if (autosaveTimer) clearTimeout(autosaveTimer);
      autosaveTimer = setTimeout(flushAutosave, AUTOSAVE_DELAY);
    }

    /**
     * Persist the note currently being edited if it has unsaved changes,
     * then clear the dirty flag and any pending timer. Safe to call from
     * blur, navigation, page-unload, and the Done button — a no-op when
     * nothing is being edited or nothing changed, so it never double-saves.
     */
    function flushAutosave() {
      flushNow(false);
    }

    /**
     * Flush for a page that is going away or being hidden: the same save,
     * sent with keepalive so the browser finishes it after the page is gone.
     * Separate from flushAutosave because that one is also an event handler,
     * and an Event argument must never be read as the keepalive flag.
     */
    function flushOnHide() {
      flushNow(true);
    }

    function flushNow(keepalive) {
      if (autosaveTimer) {
        clearTimeout(autosaveTimer);
        autosaveTimer = null;
      }
      if (!notesDirty || !state.editingId) return;
      saveEditingNote(state.editingId, keepalive);
      notesDirty = false;
    }

    /** Drop any pending autosave without saving (fresh edit session). */
    function resetAutosave() {
      if (autosaveTimer) {
        clearTimeout(autosaveTimer);
        autosaveTimer = null;
      }
      notesDirty = false;
    }

    /**
     * Initialize the TipTap editor for the jot in edit mode: the Journal's
     * editor, with [[links]], @mentions and checklists. Populated from the
     * jot's entry, else its HTML, else its legacy text blocks.
     */
    function initMiniEditors() {
      // Destroy stale editors for notes no longer editing.
      Object.keys(miniEditors).forEach(function (noteId) {
        if (noteId !== state.editingId) {
          destroyMiniEditor(noteId);
        }
      });

      if (!state.editingId) return;
      if (!window.TipTap) return; // The editor's scripts could not load.

      var mount = panel.querySelector('[data-note-editor="' + state.editingId + '"]');
      if (!mount) return;
      var open = miniEditors[state.editingId];
      if (open) {
        // The list was drawn again: the same editor, unsaved text and all,
        // moves into the new card.
        if (open.view && open.view.dom && open.view.dom.parentNode !== mount) mount.appendChild(open.view.dom);
        return;
      }

      var note = findNote(state.editingId);
      if (!note) return;

      var initialContent = null;
      if (note.entry) {
        try {
          initialContent = typeof note.entry === 'string' ? JSON.parse(note.entry) : note.entry;
        } catch (e) {
          initialContent = null;
        }
      }
      if (!initialContent && note.entryHtml) {
        initialContent = note.entryHtml;
      }
      if (!initialContent) {
        initialContent = legacyBlocksToHTML(note);
      }

      // A Player Note takes what its page editor takes: words, links, mentions.
      var jot = !isPlayerNote(note);
      if (jot) loadJournalForLinks();
      var extensions = [
        TipTap.StarterKit.configure({ link: false, underline: false }),
        TipTap.Underline,
        TipTap.Placeholder.configure({ placeholder: jot ? 'Write something… type [[ to link a note or a page.' : 'Write your note…' }),
        (Chronicle.MentionLink || TipTap.Link).configure({ openOnClick: false, autolink: true })
      ];
      if (jot && Chronicle.NoteLink) extensions.push(Chronicle.NoteLink.configure({ campaignId: campaignId, onOpen: openInJournal }));
      if (jot && TipTap.TaskList && TipTap.TaskItem) extensions.push(TipTap.TaskList, TipTap.TaskItem.configure({ nested: true }));
      // Pictures are in the schema for everyone, so a note holding one loads.
      if (jot && Chronicle.EditorImage) extensions.push(Chronicle.EditorImage.extension);
      if (jot && Chronicle.EditorDiagram && Chronicle.EditorDiagram.extension) extensions.push(Chronicle.EditorDiagram.extension);
      var pictureProps = jot && Chronicle.EditorImage ? Chronicle.EditorImage.pasteDropProps(function () { return editor; }, campaignId) : {};

      wikiExt = jot && Chronicle.WikiLinkExtension ? Chronicle.WikiLinkExtension({ campaignId: campaignId, notes: linkCandidates }) : null;
      mentionExt = Chronicle.MentionExtension ? Chronicle.MentionExtension({ campaignId: campaignId }) : null;

      var editor = new TipTap.Editor({
        element: mount,
        extensions: extensions,
        editable: true,
        content: initialContent || '<p></p>',
        editorProps: {
          attributes: {
            class: 'prose prose-sm max-w-none focus:outline-none min-h-[60px] p-2 text-fg-body'
          },
          handleKeyDown: function (view, event) {
            if (wikiExt && wikiExt.onKeyDown(null, event)) return true;
            if (mentionExt && mentionExt.onKeyDown(null, event)) return true;
            return false;
          },
          handlePaste: pictureProps.handlePaste,
          handleDrop: pictureProps.handleDrop
        },
        // Autosave: debounce on content changes, flush when the editor
        // loses focus (e.g. the user clicks elsewhere before the timer).
        // Toggling editability also emits an update; only edits count.
        onUpdate: function (p) { if (p.transaction && !p.transaction.docChanged) return; if (wikiExt) wikiExt.onUpdate(p.editor); if (mentionExt) mentionExt.onUpdate(p.editor); markNoteDirty(); },
        onBlur: function () { flushAutosave(); }
      });

      miniEditors[state.editingId] = editor;
      if (jot && Chronicle.EditorImage) Chronicle.EditorImage.useNotePictures(editor, campaignId);
      if (wikiExt) wikiExt.onCreate(editor);
      if (mentionExt) mentionExt.onCreate(editor);
      // New edit session: start clean so a stale flag from a prior note
      // can't trigger a spurious save. Runs once per session — initMiniEditors
      // returns early when the editor already exists.
      resetAutosave();
    }

    /** Destroy a mini TipTap editor instance for a note. */
    function destroyMiniEditor(noteId) {
      if (wikiExt) { wikiExt.onDestroy(); wikiExt = null; }
      if (mentionExt) { mentionExt.onDestroy(); mentionExt = null; }
      if (miniEditors[noteId]) {
        miniEditors[noteId].destroy();
        delete miniEditors[noteId];
      }
    }

    /** Convert legacy text blocks to HTML for TipTap initialization. */
    function legacyBlocksToHTML(note) {
      if (!note.content || note.content.length === 0) return '';
      var html = '';
      note.content.forEach(function (block) {
        if (block.type === 'text' && block.value) {
          block.value.split('\n').forEach(function (line) {
            html += '<p>' + Chronicle.escapeHtml(line || '') + '</p>';
          });
        }
        // Checklist blocks are rendered separately, not in TipTap.
      });
      return html || '<p></p>';
    }

    function findNote(id) {
      for (var i = 0; i < state.pageJots.length; i++) {
        if (state.pageJots[i].id === id) return state.pageJots[i];
      }
      for (var j = 0; j < state.jots.length; j++) {
        if (state.jots[j].id === id) return state.jots[j];
      }
      return null;
    }

    // --- Panel HTML ---

    function buildPanelHTML(eid) {
      var tabsHtml = '<div class="notes-tabs" role="tablist">' +
        (eid ? '<button class="notes-tab notes-tab-active" data-tab="page" role="tab" aria-selected="true">This page</button>' : '') +
        '<button class="notes-tab' + (eid ? '' : ' notes-tab-active') + '" data-tab="mine" role="tab" aria-selected="' + (eid ? 'false' : 'true') + '">All my notes</button>' +
        '</div>';

      var refsHtml = eid
        ? '<details class="jot-refs" hidden><summary><i class="fa-solid fa-link" aria-hidden="true"></i> <span class="jot-refs-count">0</span> <span class="jot-refs-noun">Journal notes reference this page</span></summary>' +
          '<div class="jot-refs-list"></div></details>'
        : '';

      // In an app's frame the foot is a writing line that names its page
      // (the jot-capture widget), so a jot can be added with no page open.
      var footHtml = embedded
        ? '<div class="jot-capture-foot" data-widget="jot-capture" data-campaign-id="' + Chronicle.escapeAttr(campaignId) +
          '" data-entity-id="' + Chronicle.escapeAttr(eid || '') + '"></div>'
        : eid
        ? '<div class="jot-compose"><textarea class="jot-compose-input" rows="1" placeholder="Write a note…" aria-label="Write a note on this page. Enter saves it."></textarea>' +
          '<button type="button" class="note-btn jot-compose-full" title="Write in the full editor" aria-label="Write in the full editor"><i class="fa-solid fa-up-right-and-down-left-from-center" aria-hidden="true"></i></button>' +
          '<div class="jot-compose-who"></div><button type="button" class="jot-compose-save">Save</button></div>'
        : '<div class="notes-foot-hint">Notes live on pages: open one to write a note there.</div>';

      // The title bar is the handle: drag it, or focus it and use the arrow keys.
      return '<div class="notes-header" role="group" tabindex="0" aria-label="Notes title bar. Arrow keys move the panel.">' +
        '<span class="notes-header-title">Notes</span>' +
        '<div class="notes-header-actions"><div class="notes-header-tools">' +
        '<button class="note-btn notes-dock-btn" type="button" data-dock="l" title="Pin to the left" aria-label="Pin to the left side" aria-pressed="false"><i class="fa-solid fa-angles-left" aria-hidden="true"></i></button>' +
        '<button class="note-btn notes-dock-btn" type="button" data-dock="r" title="Pin to the right" aria-label="Pin to the right side" aria-pressed="false"><i class="fa-solid fa-angles-right" aria-hidden="true"></i></button>' +
        '<button class="note-btn notes-collapse-btn" type="button" title="Fold to the title bar" aria-label="Fold jot notes" aria-expanded="true"><i class="fa-solid fa-chevron-down" aria-hidden="true"></i></button>' +
        '<button class="note-btn notes-settings-btn" type="button" title="Settings" aria-label="Jot notes settings" aria-haspopup="true" aria-expanded="false"><i class="fa-solid fa-gear" aria-hidden="true"></i></button>' +
        '</div>' +
        '<button class="note-btn notes-close" type="button" title="Close" aria-label="Close jot notes"><i class="fa-solid fa-xmark"></i></button>' +
        '</div>' +
        '<div class="notes-settings-popover notes-settings-hidden">' +
        '<div class="notes-settings-label">Text Size</div>' +
        '<div class="notes-settings-sizes">' +
        '<button type="button" class="notes-size-opt" data-size="sm" aria-label="Small text" aria-pressed="false">S</button>' +
        '<button type="button" class="notes-size-opt" data-size="md" aria-label="Medium text" aria-pressed="false">M</button>' +
        '<button type="button" class="notes-size-opt" data-size="lg" aria-label="Large text" aria-pressed="false">L</button>' +
        '</div>' +
        '<button type="button" class="notes-pin-panel" role="switch" aria-checked="false"><span>Keep open on every page</span><span class="notes-switch" aria-hidden="true"></span></button>' +
        '</div>' +
        '</div>' +
        '<div class="notes-body">' +
        tabsHtml +
        refsHtml +
        '<div class="notes-search" hidden><input type="text" class="notes-search-input" placeholder="Find in these notes…" aria-label="Find in these notes" autocomplete="off"></div>' +
        '<div class="notes-list"></div>' +
        footHtml +
        '</div>' +
        '<button type="button" class="notes-resize-handle" title="Drag to resize" aria-label="Resize jot notes. Arrow keys change the size."></button>';
    }

    // Journal references in the refs box open in place when the Journal is up.
    if (refsBox) {
      refsBox.addEventListener('click', function (e) {
        var a = e.target.closest('[data-open-note]');
        if (!a) return;
        if (Chronicle.openJournalNote && Chronicle.openJournalNote(a.getAttribute('data-open-note'))) e.preventDefault();
      });
    }

    // --- hx-boost navigation sync ---
    // The panel is outside #main-content, so it persists across boosted
    // navigations. Re-mount it with the new page when the URL changes.
    function onNavigated() {
      // SPA navigation tears the widget down; flush any unsaved edit first.
      flushAutosave();
      var newEntityId = JP.pageId(window.location.pathname);
      if (newEntityId !== entityId) {
        if (newEntityId) {
          el.setAttribute('data-entity-id', newEntityId);
        } else {
          el.removeAttribute('data-entity-id');
        }
        // Only this panel: boot.js sends chronicle:navigated before the
        // swap, so the page being left is still here, its widgets already
        // destroyed, and a wider scan would start them again.
        Chronicle.destroyWidget(el);
        Chronicle.mountWidget(el);
      }
    }

    window.addEventListener('chronicle:navigated', onNavigated);

    // Best-effort save if the tab is closed / reloaded mid-edit. The PUT
    // may not complete during unload (same caveat as the lock release
    // below), but it costs nothing and rescues the common case.
    // Handlers are named so destroy() can remove every one of them.
    function onVisibilityChange() {
      if (document.visibilityState === 'hidden') flushOnHide();
    }
    window.addEventListener('beforeunload', flushOnHide);
    // beforeunload does not fire reliably on mobile; hiding the page does.
    window.addEventListener('pagehide', flushOnHide);
    el._notesOnVisibility = onVisibilityChange;
    document.addEventListener('visibilitychange', el._notesOnVisibility);

    // A panel kept open reopens on the next page; otherwise just count this page.
    // An address ending #note=<id> (the Journal's rows, a note's page link)
    // opens it at that note, once: the address is then the page's own again.
    var asked = embedded ? null : /^#note=([0-9a-f-]{36})$/i.exec(window.location.hash);
    if (asked) {
      try { window.history.replaceState(window.history.state, '', window.location.pathname + window.location.search); } catch (e) { /* stays */ }
      showNote(asked[1]);
    } else if (embedded || isPinnedOpen()) openPanel(); else loadCount();

    // Store references for cleanup.
    el._notesState = state;
    el._notesFab = fab;
    el._notesPanel = panel;
    el._notesMiniEditors = miniEditors;
    el._notesNavHandler = onNavigated;
    el._notesBeforeUnload = flushOnHide;
    el._notesOnCreated = _onNoteCreated;
    el._notesOnOpenNote = _onOpenNote;
    el._notesViewport = window.visualViewport ? onViewport : null;
    el._notesLinksOff = function () {
      if (noteLinksOff) noteLinksOff();
      noteLinksOff = null;
      Object.keys(miniEditors).forEach(destroyMiniEditor);
    };
    el._notesRelease = releaseLockIfHeld;
    el._notesLive = live;
    el._notesCapture = captureEl;
  },

  /**
   * Clean up the jot panel.
   * @param {HTMLElement} el - Mount point element.
   */
  destroy: function (el) {
    // Flush any unsaved edit, then drop the page-unload autosave listener.
    if (el._notesBeforeUnload) {
      el._notesBeforeUnload();
      window.removeEventListener('beforeunload', el._notesBeforeUnload);
      window.removeEventListener('pagehide', el._notesBeforeUnload);
      delete el._notesBeforeUnload;
    }
    if (el._notesOnVisibility) {
      document.removeEventListener('visibilitychange', el._notesOnVisibility);
      delete el._notesOnVisibility;
    }
    document.removeEventListener('pointermove', el._notesPointerMove);
    document.removeEventListener('pointerup', el._notesPointerUp);
    document.removeEventListener('pointercancel', el._notesPointerUp);
    if (el._notesMainObserver) {
      el._notesMainObserver.disconnect();
      delete el._notesMainObserver;
    }
    document.removeEventListener('focusin', el._notesFocusIn);
    document.removeEventListener('close', el._notesDialogClose, true);
    if (el._notesOnResize) {
      window.removeEventListener('resize', el._notesOnResize);
      delete el._notesOnResize;
    }
    if (el._notesBarProbe) {
      if (el._notesBarProbe.parentNode) el._notesBarProbe.parentNode.removeChild(el._notesBarProbe);
      delete el._notesBarProbe;
    }
    // The page gets its room back; a re-mount pins the sheet again if it is open.
    document.documentElement.classList.remove('jot-dock-l', 'jot-dock-r');
    document.removeEventListener('click', el._notesDocClick);
    if (el._notesViewport && window.visualViewport) {
      window.visualViewport.removeEventListener('resize', el._notesViewport);
    }
    // Remove hx-boost navigation handler.
    if (el._notesNavHandler) {
      window.removeEventListener('chronicle:navigated', el._notesNavHandler);
      delete el._notesNavHandler;
    }
    // Remove external event listeners.
    if (el._notesOnCreated) {
      window.removeEventListener('chronicle:note-created', el._notesOnCreated);
      delete el._notesOnCreated;
    }
    if (el._notesOnOpenNote) {
      window.removeEventListener('chronicle:open-note', el._notesOnOpenNote);
      delete el._notesOnOpenNote;
    }
    if (el._notesCapture) {
      if (Chronicle.destroyWidget) Chronicle.destroyWidget(el._notesCapture);
      delete el._notesCapture;
    }
    if (el._notesLive) {
      el._notesLive.stop();
      delete el._notesLive;
    }
    // Hand back a held edit lock and stop its heartbeat.
    if (el._notesRelease) {
      el._notesRelease();
      delete el._notesRelease;
    }
    // Label subscriptions and the editors (and their pickers) go too.
    if (el._notesLinksOff) {
      el._notesLinksOff();
      delete el._notesLinksOff;
    }
    delete el._notesMiniEditors;
    if (el._notesFab) el._notesFab.remove();
    if (el._notesPanel) el._notesPanel.remove();
    delete el._notesState;
    delete el._notesFab;
    delete el._notesPanel;
  }
});
