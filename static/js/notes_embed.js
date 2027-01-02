/**
 * notes_embed.js -- the Journal or Jot notes, the calendar, or the docked
 * screen, inside an outside app's frame (the Foundry notebook, jot, calendar
 * and screen windows).
 *
 * The frame has no Chronicle sign-in. Its parent window (only an allowed
 * origin can frame this page) hands it the player's notes grant; from then
 * on Chronicle.apiFetch sends campaign requests to the grant's routes with
 * that token, and the frame fetches and mounts the same Journal or Jot
 * notes (or calendar, or screen) the site shows.
 *
 * Messages, all {type: ...}:
 *   frame -> parent  chronicle:embed-ready     {mode}      ready for a token
 *   parent -> frame  chronicle:notes-token     {token, entityId?}
 *   parent -> frame  chronicle:jots-page       {entityId}  the page in view
 *   parent -> frame  chronicle:jot-target      {entityId, source}  where a new jot goes
 *   parent -> frame  chronicle:open-note       {noteId}    show this note (Journal)
 *   parent -> frame  chronicle:theme           {dark}      which theme the app shows
 *   parent -> frame  chronicle:screen-open     {section, focus?}  open this part (screen)
 *   frame -> parent  chronicle:open-note       {noteId}    open in the notebook
 *   frame -> parent  chronicle:grant-rejected  {}          token no longer works
 * The token is accepted only from window.parent. Messages to the parent
 * carry no secrets, so they go to '*'.
 */
(function () {
  'use strict';

  var root = document.getElementById('notes-embed');
  if (!root || window.parent === window) return;

  var cid = root.dataset.campaignId;
  var mode = root.dataset.mode;
  var status = root.querySelector('[data-embed-status]');
  var body = root.querySelector('[data-embed-body]');
  var entityId = '';
  var pendingNote = '';
  var loading = 0;

  // Dark until the parent says which theme it shows (chronicle:theme), so an
  // app that never says keeps the dark windows it was made for.
  document.documentElement.classList.add('dark');

  // The screen's own htmx requests (a time step, a refetch after a level-up)
  // name site paths and carry no cookie here, so they go to the grant's routes
  // with the token, as Chronicle.apiFetch does for everything else.
  if (mode === 'screen') {
    document.body.addEventListener('htmx:configRequest', function (e) {
      var d = e.detail;
      if (!Chronicle.embed || !d || typeof d.path !== 'string' || d.path.indexOf('/campaigns/') !== 0) return;
      d.path = '/api/notes-app' + d.path;
      d.headers['Authorization'] = 'Bearer ' + Chronicle.embed.token;
    });
    document.body.addEventListener('htmx:responseError', function (e) {
      var xhr = e.detail && e.detail.xhr;
      if (xhr && xhr.status === 401) tell({ type: 'chronicle:grant-rejected' });
    });
    // The screen fetches for itself, so a grant that stopped working is
    // noticed on any of its calls, not only the first.
    var plainFetch = Chronicle.apiFetch;
    Chronicle.apiFetch = function () {
      return plainFetch.apply(this, arguments).then(function (res) {
        if (res.status === 401 && Chronicle.embed) tell({ type: 'chronicle:grant-rejected' });
        return res;
      });
    };
  }

  function tell(msg) {
    try { window.parent.postMessage(msg, '*'); } catch (e) { /* parent gone */ }
  }

  function say(text) {
    status.textContent = text;
    status.hidden = !text;
  }

  // A page opens on the site in a new tab (the player's own sign-in there);
  // a Journal note opens in the Journal here, or in the app's notebook.
  var journalPath = new RegExp('^/campaigns/[^/]+/journal/([^/?#]+)');
  function go(url) {
    var path = url;
    try { path = new URL(url, window.location.origin).pathname; } catch (e) { /* keep */ }
    var m = journalPath.exec(path);
    if (m) {
      var id = decodeURIComponent(m[1]);
      if (Chronicle.openJournalNote && Chronicle.openJournalNote(id)) return;
      tell({ type: 'chronicle:open-note', noteId: id });
      return;
    }
    window.open(new URL(url, window.location.origin).href, '_blank', 'noopener');
  }

  // Links in notes are site addresses; follow them through go().
  document.addEventListener('click', function (e) {
    if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey) return;
    var a = e.target.closest && e.target.closest('a[href]');
    if (!a || a.target === '_blank') return;
    var href = a.getAttribute('href') || '';
    if (href.charAt(0) === '#') return;
    var u;
    try { u = new URL(href, window.location.origin); } catch (err) { return; }
    e.preventDefault();
    if (u.origin === window.location.origin) go(u.pathname + u.search + u.hash);
    else window.open(u.href, '_blank', 'noopener');
  });

  // Pictures and voice memos: an <img> or <audio> here can't send the
  // grant, so each /media/ address is swapped for a short-lived link
  // Chronicle signs for this player (only for files they may open). Links
  // last 15 minutes, so audio not yet played is re-signed every 10.
  var MEDIA = 'img[src],audio[src],video[src],source[src]';
  var mediaTimer = 0;

  function mediaPath(src) {
    try {
      var u = new URL(src, window.location.origin);
      if (u.origin !== window.location.origin || u.pathname.indexOf('/media/') !== 0) return '';
      return u.pathname;
    } catch (e) { return ''; }
  }

  function signMedia() {
    mediaTimer = 0;
    if (!Chronicle.embed) return;
    var els = [];
    var paths = [];
    Array.prototype.forEach.call(body.querySelectorAll(MEDIA), function (el) {
      var src = el.getAttribute('src');
      if (el.dataset.mediaSigned === src) return;
      var p = mediaPath(src);
      if (!p) return;
      el.dataset.mediaPath = p;
      els.push(el);
      if (paths.indexOf(p) === -1) paths.push(p);
    });
    if (!paths.length) return;
    Chronicle.apiFetch('/campaigns/' + encodeURIComponent(cid) + '/notes/media-links', {
      method: 'POST', body: { paths: paths.slice(0, 100) }
    }).then(function (res) {
      return res.ok ? res.json() : {};
    }).then(function (d) {
      var links = (d && d.links) || {};
      els.forEach(function (el) {
        var link = links[el.dataset.mediaPath];
        if (!link) return;
        el.dataset.mediaSigned = link;
        el.setAttribute('src', link);
        if (el.tagName === 'SOURCE' && el.parentNode && el.parentNode.load) el.parentNode.load();
      });
    }).catch(function () { /* stays as it was; tried again on the next change */ });
  }

  function queueMedia() {
    if (!mediaTimer) mediaTimer = setTimeout(signMedia, 50);
  }

  new MutationObserver(queueMedia).observe(body, {
    childList: true, subtree: true, attributes: true, attributeFilter: ['src']
  });
  // A link that ran out mid-recording (a long pause, then a seek) gets a
  // fresh one; error events don't bubble, so listen while capturing.
  body.addEventListener('error', function (e) {
    var el = e.target;
    // Twice at most, so a file that can't play doesn't loop.
    if (el && el.dataset && el.dataset.mediaSigned && (+el.dataset.mediaRetries || 0) < 2) {
      el.dataset.mediaRetries = (+el.dataset.mediaRetries || 0) + 1;
      el.dataset.mediaSigned = '';
      queueMedia();
    }
  }, true);
  setInterval(function () {
    Array.prototype.forEach.call(body.querySelectorAll('audio[data-media-signed],video[data-media-signed]'), function (el) {
      if (el.readyState < 2) el.dataset.mediaSigned = '';
    });
    queueMedia();
  }, 10 * 60 * 1000);

  // A note asked for before the Journal has mounted opens once it has.
  function openPending() {
    if (pendingNote && Chronicle.openJournalNote && Chronicle.openJournalNote(pendingNote)) pendingNote = '';
  }
  window.addEventListener('chronicle:journal-ready', openPending);

  function load() {
    var seq = ++loading;
    var q = '?mode=' + encodeURIComponent(mode);
    if (mode === 'jots' && entityId) q += '&entity=' + encodeURIComponent(entityId);
    // The calendar window shows the calendar plugin's own page over the
    // same grant; the notes modes show the notes fragment.
    var path = mode === 'calendar' ? '/calendars/embed' : mode === 'screen' ? '/screen/embed' : '/notes/embed' + q;
    Chronicle.apiFetch('/campaigns/' + encodeURIComponent(cid) + path, {
      headers: { Accept: 'text/html' }
    }).then(function (res) {
      if (res.status === 401 || res.status === 403) {
        return res.text().then(function (t) {
          if (seq !== loading) return;
          var msg = '';
          try { msg = JSON.parse(t).message || ''; } catch (e) { /* not JSON */ }
          if (res.status === 401 && mode !== 'screen') tell({ type: 'chronicle:grant-rejected' });
          say(msg || (mode === 'calendar'
            ? 'Chronicle turned this window away. Close it and open the calendar again to reconnect.'
            : mode === 'screen'
              ? 'Chronicle turned this window away. Close it and open the screen again to reconnect.'
              : 'Chronicle turned this window away. Reconnect from the notebook button.'));
        });
      }
      if (!res.ok) throw new Error('embed ' + res.status);
      return res.text().then(function (html) {
        if (seq !== loading) return;
        Array.prototype.forEach.call(body.querySelectorAll('[data-widget]'), function (w) {
          if (Chronicle.destroyWidget) Chronicle.destroyWidget(w);
        });
        body.innerHTML = html;
        say('');
        Chronicle.mountWidgets(body);
        openPending();
        if (mode === 'screen') waitForDock(50);
      });
    }).catch(function () {
      if (seq === loading) say('Chronicle couldn\'t be reached. It will try again when you reopen this window.');
    });
  }

  // The parent asks for one of the screen's cards (Foundry's Find a rule and
  // Encounters buttons). An ask that comes before the dock has mounted waits
  // for it; the card's search takes focus when asked.
  var pendingCard = null;
  function openScreenCard(section, search) {
    var host = body.querySelector('[data-dms-embed]');
    var api = host && host._dmsApi;
    if (!api) { pendingCard = { section: section, search: search }; waitForDock(50); return; }
    pendingCard = null;
    api.open(section).then(function (card) {
      var input = card && search && card.querySelector('[data-dms-filter]');
      if (input) { input.focus(); input.select(); }
    });
  }
  // The dock's scripts load on sight, so its handle can take a moment.
  function waitForDock(tries) {
    if (!pendingCard) return;
    var host = body.querySelector('[data-dms-embed]');
    if (host && host._dmsApi) { openScreenCard(pendingCard.section, pendingCard.search); return; }
    if (tries > 0) setTimeout(function () { waitForDock(tries - 1); }, 100);
  }

  window.addEventListener('message', function (e) {
    if (e.source !== window.parent || !e.data || typeof e.data !== 'object') return;
    var d = e.data;
    if (d.type === 'chronicle:notes-token' && typeof d.token === 'string' && d.token) {
      Chronicle.embed = { token: d.token, go: go };
      entityId = typeof d.entityId === 'string' ? d.entityId : '';
      load();
    } else if (d.type === 'chronicle:jots-page' && mode === 'jots' && Chronicle.embed) {
      var next = typeof d.entityId === 'string' ? d.entityId : '';
      if (next !== entityId) {
        entityId = next;
        load();
      }
    } else if (d.type === 'chronicle:jot-target' && mode === 'jots') {
      // What is in front of the player: an open sheet, their selected token,
      // the scene's journal or their hero. Kept for a panel mounted later;
      // jot_capture.js names it, so a page they can't open is never offered.
      var t = {
        entityId: typeof d.entityId === 'string' ? d.entityId : '',
        source: typeof d.source === 'string' ? d.source : ''
      };
      Chronicle.jotTarget = t;
      window.dispatchEvent(new CustomEvent('chronicle:jot-target', { detail: t }));
    } else if (d.type === 'chronicle:theme' && typeof d.dark === 'boolean') {
      document.documentElement.classList.toggle('dark', d.dark);
    } else if (d.type === 'chronicle:screen-open' && mode === 'screen' && typeof d.section === 'string' && /^[a-z-]{1,32}$/.test(d.section)) {
      openScreenCard(d.section, d.focus === 'search');
    } else if (d.type === 'chronicle:open-note' && mode === 'journal' && typeof d.noteId === 'string' && d.noteId) {
      pendingNote = d.noteId;
      openPending();
    }
  });

  tell({ type: 'chronicle:embed-ready', mode: mode });
})();
