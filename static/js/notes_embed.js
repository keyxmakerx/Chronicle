/**
 * notes_embed.js -- the Journal or Jot notes, the calendar, the docked
 * screen, or a builder (the monster maker, the hero creator), inside an
 * outside app's frame (the Foundry notebook, jot, calendar, screen and
 * builder windows).
 *
 * The frame has no Chronicle sign-in. Its parent window (only an allowed
 * origin can frame this page) hands it the player's notes grant; from then
 * on Chronicle.apiFetch sends campaign requests to the grant's routes with
 * that token, and the frame fetches and mounts the same Journal or Jot
 * notes (or calendar, or screen) the site shows.
 *
 * Messages, all {type: ...}:
 *   frame -> parent  chronicle:embed-ready     {mode}      ready for a token
 *   parent -> frame  chronicle:notes-token     {token, entityId?, view?}  view 'pieces': the maker's list alone
 *   parent -> frame  chronicle:jots-page       {entityId}  the page in view
 *   parent -> frame  chronicle:jot-target      {entityId, source}  where a new jot goes
 *   parent -> frame  chronicle:open-note       {noteId}    show this note (Journal)
 *   parent -> frame  chronicle:theme           {dark}      which theme the app shows
 *   parent -> frame  chronicle:screen-open     {section, focus?, alone?}  open this part (screen); alone, show nothing else
 *   frame -> parent  chronicle:open-note       {noteId}    open in the notebook
 *   frame -> parent  chronicle:grant-rejected  {}          token no longer works
 *   frame -> parent  chronicle:build-needed    {}          the token may not build
 *   frame -> parent  chronicle:built           {kind, entityId, name}  saved (builders)
 *   frame -> parent  chronicle:build-dirty     {dirty}     unsaved work (builders)
 *   frame -> parent  chronicle:hero-draft      {name, picks, knows, left, picture}  what others may see
 *   frame -> parent  chronicle:build-close     {}          the person is done here (builders)
 *   frame -> parent  chronicle:piece           {phase, id, x, y, ...}  a part dragged out (monster)
 *   parent -> frame  chronicle:build-ask       {key, act, ...}  do this, the builder's own acts (monster)
 *   frame -> parent  chronicle:build-answer    {key, ok, text, ...}  what came of it (monster)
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
  var view = '';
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

  // The builders. Their code calls the addresses it uses on the site; here
  // each goes to the grant's own route for it, and anything else is refused
  // rather than sent, so a builder can never act as whoever happens to be
  // signed in to Chronicle in this browser.
  var builder = mode === 'monster' || mode === 'hero';
  var siteFetch = Chronicle.apiFetch;

  function refusal(status) {
    return Promise.resolve(new Response('{"error":"not_here","message":"This works on the Chronicle site, not in this window."}',
      { status: status, headers: { 'Content-Type': 'application/json' } }));
  }

  // The maker's page calls, as /api/v1 names them on the site.
  function buildPath(url) {
    var base = '/api/v1/campaigns/' + encodeURIComponent(cid);
    if (url.indexOf(base + '/') !== 0) return '';
    var m = /^\/(entity-types|entities)(\/[^/?#]+)?(\?[^#]*)?$/.exec(url.slice(base.length));
    if (!m || (m[1] === 'entity-types' && m[2])) return '';
    return '/campaigns/' + encodeURIComponent(cid) + '/build/' + (m[1] === 'entity-types' ? 'types' : 'pages') + (m[2] || '') + (m[3] || '');
  }

  var classPictures = null, draftNo = 0;
  // A small face for the others' strip of heroes being made: the class
  // picture, or the one for no class yet when the class isn't everyone's to see.
  function faceOf(picks) {
    var cls = classPictures && picks.filter(function (p) { return p.key === classPictures.field && !p.hidden; })[0];
    var pic = cls && classPictures.of && classPictures.of[cls.name] || classPictures && classPictures.none;
    if (!pic || !pic.small) return Promise.resolve('');
    return new Promise(function (done) {
      var im = new Image();
      im.onerror = function () { done(''); };
      im.onload = function () {
        try {
          var cv = document.createElement('canvas'), side = Math.min(im.naturalWidth, im.naturalHeight);
          cv.width = cv.height = 96;
          cv.getContext('2d').drawImage(im, (im.naturalWidth - side) / 2, 0, side, side, 0, 0, 96, 96);
          done(cv.toDataURL('image/webp', 0.8));
        } catch (e) { done(''); }
      };
      im.src = pic.small;
    });
  }

  // Class pictures sit behind the grant too, and a picture can't show it, so
  // each is fetched once and named by a local address in the plan.
  function withPictures(res) {
    if (!res.ok) return res;
    return res.json().then(function (plan) {
      var p = plan && plan.build && plan.build.picture, jobs = [], got = {};
      function fill(pic) {
        ['url', 'small'].forEach(function (k) {
          var at = pic && pic[k];
          if (typeof at !== 'string' || at.indexOf('/campaigns/') !== 0) return;
          got[at] = got[at] || siteFetch(at, { headers: { Accept: 'image/*' } }).then(function (r) {
            return r.ok ? r.blob() : null;
          }).then(function (b) { return b ? URL.createObjectURL(b) : ''; }).catch(function () { return ''; });
          jobs.push(got[at].then(function (u) { pic[k] = u; }));
        });
      }
      if (p) {
        classPictures = p;
        fill(p.none);
        Object.keys(p.of || {}).forEach(function (n) { fill(p.of[n]); });
      }
      return Promise.all(jobs).then(function () {
        return new Response(JSON.stringify(plan), { status: 200, headers: { 'Content-Type': 'application/json' } });
      });
    });
  }

  if (builder) {
    Chronicle.apiFetch = function (url, opts) {
      if (typeof url !== 'string') return refusal(403);
      if (url.indexOf('/campaigns/') !== 0) {
        url = buildPath(url);
        if (!url) return refusal(403);
      }
      var p = siteFetch.call(Chronicle, url, opts).then(function (res) {
        if (res.status === 401) tell({ type: 'chronicle:grant-rejected' });
        return res;
      });
      return mode === 'hero' && /\/characters\/new\/plan(\?|$)/.test(url) ? p.then(withPictures) : p;
    };
    document.addEventListener('chronicle:built', function (e) {
      var d = e.detail || {};
      e.preventDefault();
      tell({ type: 'chronicle:built', kind: d.kind === 'hero' ? 'hero' : 'monster', entityId: String(d.entityId || ''), name: String(d.name || '').slice(0, 200) });
    });
    document.addEventListener('chronicle:build-dirty', function (e) {
      tell({ type: 'chronicle:build-dirty', dirty: !!(e.detail && e.detail.dirty) });
    });
    document.addEventListener('chronicle:hero-draft', function (e) {
      var d = e.detail || {}, n = ++draftNo;
      faceOf(d.picks || []).then(function (face) {
        if (n !== draftNo) return;
        tell({ type: 'chronicle:hero-draft', name: d.name || '', picks: d.picks || [], knows: d.knows || {}, left: d.left || 0, picture: face });
      });
    });
    document.addEventListener('chronicle:build-close', function () { tell({ type: 'chronicle:build-close' }); });
    ['piece', 'build-answer'].forEach(function (n) {
      document.addEventListener('chronicle:' + n, function (e) {
        if (mode === 'monster' && e.detail) tell(Object.assign({}, e.detail, { type: 'chronicle:' + n }));
      });
    });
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

  // A builder needs the campaign's game system scripts, which this page was
  // served without; they are asked for once.
  var systemScripts = null;
  function builderScripts() {
    if (!builder) return Promise.resolve();
    systemScripts = systemScripts || Chronicle.apiFetch('/campaigns/' + encodeURIComponent(cid) + '/build/scripts').then(function (r) {
      // A refusal is told by the page's own request, which says why.
      return r.ok ? r.json().then(Chronicle.addWidgetScripts) : null;
    }).catch(function () { systemScripts = null; });
    return systemScripts;
  }

  function load() {
    var seq = ++loading;
    var q = '?mode=' + encodeURIComponent(mode);
    if (mode === 'jots' && entityId) q += '&entity=' + encodeURIComponent(entityId);
    // The calendar window shows the calendar plugin's own page over the
    // same grant; the notes modes show the notes fragment.
    var path = mode === 'calendar' ? '/calendars/embed' : mode === 'screen' ? '/screen/embed'
      : mode === 'hero' ? '/build/hero/embed'
        : mode === 'monster' ? '/build/monster/embed?entity=' + encodeURIComponent(entityId) + '&view=' + view
          : '/notes/embed' + q;
    builderScripts().then(function () {
      return Chronicle.apiFetch('/campaigns/' + encodeURIComponent(cid) + path, { headers: { Accept: 'text/html' } });
    }).then(function (res) {
      if (res.status === 401 || res.status === 403) {
        return res.text().then(function (t) {
          if (seq !== loading) return;
          var msg = '', code = '';
          try { var j = JSON.parse(t); msg = j.message || ''; code = j.error || ''; } catch (e) { /* not JSON */ }
          if (code === 'build_not_allowed') {
            tell({ type: 'chronicle:build-needed' });
            say('Chronicle hasn\'t been told that Foundry may build for you yet.');
            return;
          }
          if (res.status === 401 && mode !== 'screen' && !builder) tell({ type: 'chronicle:grant-rejected' });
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
  var pendingCard = null, aloneId = '', aloneWatch = null;
  // The screen redraws by replacing its cards, so the mark is put back on each
  // new one before the next paint.
  function markAlone() {
    var card = null;
    document.querySelectorAll('[data-dms-sec]').forEach(function (c) {
      var on = !!aloneId && c.getAttribute('data-dms-sec') === aloneId;
      if (on) card = c;
      if (on !== c.classList.contains('dms-alone')) c.classList.toggle('dms-alone', on);
    });
    document.documentElement.classList.toggle('dms-one-card', !!card);
    if (!aloneId || aloneWatch) return;
    aloneWatch = new MutationObserver(markAlone);
    aloneWatch.observe(document.body, { childList: true, subtree: true });
  }
  // Alone, the frame is that one card: no icons, no other cards. A card this
  // screen does not have leaves the whole screen there, never an empty frame.
  function openScreenCard(section, search, alone) {
    var host = body.querySelector('[data-dms-embed]');
    var api = host && host._dmsApi;
    if (!api) { pendingCard = { section: section, search: search, alone: alone }; waitForDock(50); return; }
    pendingCard = null;
    api.open(section).then(function (card) {
      if (card) { aloneId = alone ? section : ''; markAlone(); }
      var input = card && search && card.querySelector('[data-dms-filter]');
      if (input) { input.focus(); input.select(); }
    });
  }
  // The dock's scripts load on sight, so its handle can take a moment.
  function waitForDock(tries) {
    if (!pendingCard) return;
    var host = body.querySelector('[data-dms-embed]');
    if (host && host._dmsApi) { openScreenCard(pendingCard.section, pendingCard.search, pendingCard.alone); return; }
    if (tries > 0) setTimeout(function () { waitForDock(tries - 1); }, 100);
  }

  window.addEventListener('message', function (e) {
    if (e.source !== window.parent || !e.data || typeof e.data !== 'object') return;
    var d = e.data;
    if (d.type === 'chronicle:notes-token' && typeof d.token === 'string' && d.token) {
      Chronicle.embed = { token: d.token, go: go };
      // A fresh grant for a builder already open must not throw away what is
      // being made in it.
      if (builder && body.querySelector('[data-widget]')) return;
      entityId = typeof d.entityId === 'string' ? d.entityId : '';
      view = d.view === 'pieces' ? 'pieces' : '';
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
      openScreenCard(d.section, d.focus === 'search', d.alone === true);
    } else if (d.type === 'chronicle:build-ask' && mode === 'monster' && typeof d.act === 'string') {
      document.dispatchEvent(new CustomEvent('chronicle:build-ask', { detail: d }));
    } else if (d.type === 'chronicle:open-note' && mode === 'journal' && typeof d.noteId === 'string' && d.noteId) {
      pendingNote = d.noteId;
      openPending();
    }
  });

  tell({ type: 'chronicle:embed-ready', mode: mode });
})();
