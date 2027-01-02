/**
 * raised_hand.js - a player's raised hand, told to whoever runs the game.
 * Mounted once per campaign page by the layout, outside #main-content so it
 * outlives boosted navigation.
 *
 * A player's hand button (data-hand-raise) sits on the players' screen and on
 * the phone's Table line. Raising it puts a small pill on every Director's
 * page with "Go ahead" and "Lower"; "Go ahead" is told to the player. The
 * same hand goes up in Foundry, because the server tells the module too.
 *
 * The Table's socket carries `hand.changed` ({userId, up, go}) and re-sends it
 * here as chronicle:hand-changed. A page that opens later, or reconnects,
 * reads the hands instead. Nothing here takes focus or a key.
 */
(function () {
  'use strict';

  // How long a player sees that it is their turn to speak.
  var GO_MS = 7000;
  // More pills than this fold into one line of words.
  var MAX_PILLS = 3;
  var ICON = '<span class="rh-hand" aria-hidden="true"><i class="fa-solid fa-hand"></i></span>';

  // who is how a hand is named: the hero first, since that is what the table
  // calls them, with the player behind it.
  function who(h) {
    if (!h) return 'Someone';
    if (h.hero && h.name && h.hero !== h.name) return h.hero + ' (' + h.name + ')';
    return h.hero || h.name || 'Someone';
  }

  // moreText names the hands that did not fit, in words.
  function moreText(n) { return n === 1 ? 'One more hand is up' : n + ' more hands are up'; }

  var pure = { who: who, moreText: moreText, MAX_PILLS: MAX_PILLS };
  if (typeof module !== 'undefined' && module.exports) module.exports = pure;
  if (typeof document === 'undefined') return;

  var W = window, C = W.Chronicle;
  function gm() { return C.gmTerm ? C.gmTerm() : 'GM'; }

  // A player's own hand, shared by every button on the page.
  var mine = { on: false, up: false, busy: false, move: null };

  function buttonWords(b) {
    var words = mine.up ? 'Lower your hand' : 'Raise your hand';
    b.setAttribute('aria-pressed', String(mine.up));
    b.setAttribute('aria-label', words);
    b.title = mine.up ? 'Your hand is up. Press to lower it.' : 'Raise your hand: the ' + gm() + ' sees it here and in Foundry';
    var t = b.querySelector('[data-hand-words]');
    if (t) t.textContent = mine.up ? 'Your hand is up' : 'Raise hand';
  }

  function paint() {
    Array.prototype.forEach.call(document.querySelectorAll('[data-hand-raise]'), buttonWords);
  }

  // The Table and the screen draw their own markup and ask for the button
  // here, so the button exists only where somebody will see the hand.
  C.raisedHand = {
    html: function (cls) {
      if (!mine.on) return '';
      return '<button type="button" class="' + (cls || 'rh-btn') + '" data-hand-raise aria-pressed="' + mine.up + '" aria-label="' +
        (mine.up ? 'Lower your hand' : 'Raise your hand') + '"><i class="fa-solid fa-hand" aria-hidden="true"></i></button>';
    },
    paint: paint
  };

  function loadCSS(href) {
    if (!href || document.querySelector('link[data-rh-css]')) return;
    var l = document.createElement('link');
    l.rel = 'stylesheet'; l.href = href; l.setAttribute('data-rh-css', '');
    document.head.appendChild(l);
  }

  Chronicle.register('raised-hand', {
    init: function (host) {
      var cid = host.getAttribute('data-campaign-id') || '';
      var uid = host.getAttribute('data-user-id') || '';
      var director = host.getAttribute('data-director') === 'true';
      if (!cid) return;
      var base = '/campaigns/' + encodeURIComponent(cid);
      var alive = true, box = null, live = null, hands = [], goTimer = null, asking = 0;

      function send(url, body) {
        return C.apiFetch(url, { method: 'PUT', body: body }).then(function (r) {
          if (!r.ok) throw new Error('status ' + r.status);
          return r;
        });
      }

      // ---- The pills ---------------------------------------------------

      function ensureBox() {
        if (box) return box;
        loadCSS(host.getAttribute('data-css-src'));
        box = document.createElement('div');
        box.className = 'rh-box';
        // The words are read out from a separate line, so redrawing a pill
        // does not read every button again.
        live = document.createElement('p');
        live.className = 'sr-only';
        live.setAttribute('role', 'status');
        document.body.appendChild(box);
        document.body.appendChild(live);
        return box;
      }

      function say(text) { ensureBox(); live.textContent = text; }

      function pill(key, words, buttons) {
        var p = document.createElement('div');
        p.className = 'rh-pill';
        p.setAttribute('data-rh-key', key);
        p.setAttribute('role', 'group');
        p.setAttribute('aria-label', words);
        p.innerHTML = ICON + '<span class="rh-words"></span>';
        p.querySelector('.rh-words').textContent = words;
        buttons.forEach(function (b) {
          var x = document.createElement('button');
          x.type = 'button';
          x.className = b.main ? 'rh-go' : 'rh-quiet';
          x.textContent = b.text;
          x.addEventListener('click', function () { b.run(p); });
          p.appendChild(x);
        });
        return p;
      }

      function remove(p) {
        if (!p || p._rhGone) return;
        p._rhGone = true;
        // A pressed button must not drop the keyboard at the top of the page.
        if (p.contains(document.activeElement)) document.activeElement.blur();
        p.classList.add('rh-out');
        setTimeout(function () { p.remove(); }, C.motionMs ? C.motionMs('--dur-standard', 200) : 200);
      }

      // ---- The Director ------------------------------------------------

      function answer(h, goAhead, p) {
        var all = p.querySelectorAll('button');
        Array.prototype.forEach.call(all, function (b) { b.disabled = true; });
        send(base + '/dm-screen/hands/' + encodeURIComponent(h.userId), { go: goAhead }).then(function () {
          hands = hands.filter(function (x) { return x.userId !== h.userId; });
          drawHands();
        }).catch(function () {
          Array.prototype.forEach.call(all, function (b) { b.disabled = false; });
          p.querySelector('.rh-words').textContent = 'That didn’t go through. ' + who(h) + ' still has a hand up.';
        });
      }

      function drawHands() {
        if (!hands.length && !box) return;
        ensureBox();
        var want = {};
        hands.slice(0, MAX_PILLS).forEach(function (h) { want[h.userId] = h; });
        Array.prototype.forEach.call(box.querySelectorAll('.rh-pill'), function (p) {
          if (!want[p.getAttribute('data-rh-key')]) remove(p);
        });
        hands.slice(0, MAX_PILLS).forEach(function (h) {
          var there = Array.prototype.some.call(box.querySelectorAll('.rh-pill:not(.rh-out)'), function (p) { return p.getAttribute('data-rh-key') === h.userId; });
          if (there) return;
          box.appendChild(pill(h.userId, who(h) + ' has a hand up', [
            { text: 'Go ahead', main: true, run: function (p) { answer(h, true, p); } },
            { text: 'Lower', run: function (p) { answer(h, false, p); } }
          ]));
        });
        var more = box.querySelector('.rh-more'), left = hands.length - MAX_PILLS;
        if (left > 0) {
          if (!more) { more = document.createElement('p'); more.className = 'rh-more'; }
          more.textContent = moreText(left);
          box.appendChild(more);
        } else if (more) more.remove();
      }

      function askHands() {
        var n = ++asking;
        return C.apiFetch(base + '/dm-screen/hands').then(function (r) {
          if (!r.ok) throw new Error('status ' + r.status);
          return r.json();
        }).then(function (body) {
          // An older answer must not undo a newer one.
          if (!alive || n !== asking) return;
          var was = hands.map(function (h) { return h.userId; });
          hands = (body && Array.isArray(body.hands)) ? body.hands : [];
          drawHands();
          var fresh = hands.filter(function (h) { return was.indexOf(h.userId) < 0; });
          if (fresh.length) say(fresh.map(function (h) { return who(h) + ' has a hand up.'; }).join(' '));
        }).catch(function () { /* the next hand or reconnect asks again */ });
      }

      // ---- The player --------------------------------------------------

      function setMine(up) { mine.up = up; paint(); }

      function askMine() {
        return C.apiFetch(base + '/player-screen/hand').then(function (r) {
          if (!r.ok) throw new Error('status ' + r.status);
          return r.json();
        }).then(function (b) { if (alive && !mine.busy) setMine(!!(b && b.up)); }).catch(function () { /* stays as it was */ });
      }

      function tellPlayer(words, ms) {
        ensureBox();
        clearTimeout(goTimer);
        Array.prototype.forEach.call(box.querySelectorAll('.rh-pill'), remove);
        var p = pill('me', words, []);
        box.appendChild(p);
        say(words);
        goTimer = setTimeout(function () { remove(p); }, ms);
      }

      function toggleMine() {
        if (mine.busy) return;
        var up = !mine.up;
        mine.busy = true;
        setMine(up);
        send(base + '/player-screen/hand', { up: up }).then(function () {
          mine.busy = false;
          ensureBox();
          say(up ? 'Your hand is up.' : 'Your hand is down.');
        }).catch(function () {
          mine.busy = false;
          setMine(!up);
          tellPlayer(up ? 'Your hand didn’t go up. Try again.' : 'Your hand is still up. Try again.', GO_MS);
        });
      }

      function onClick(e) {
        var b = e.target.closest && e.target.closest('[data-hand-raise]');
        if (b) toggleMine();
      }

      // ---- News --------------------------------------------------------

      function onChanged(e) {
        var d = e.detail;
        if (director) { askHands(); return; }
        if (!d || d.userId !== uid) return;
        setMine(!!d.up);
        if (!d.up && d.go) tellPlayer('Go ahead, the ' + gm() + ' is listening', GO_MS);
      }
      // The socket was down for a while: read again what may have moved.
      function onBack() { if (director) askHands(); else askMine(); }

      W.addEventListener('chronicle:hand-changed', onChanged);
      W.addEventListener('chronicle:hands-stale', onBack);
      if (director) askHands();
      else {
        mine.on = true;
        // The button is in the page before its pill is ever needed.
        loadCSS(host.getAttribute('data-css-src'));
        document.addEventListener('click', onClick);
        // The Table may have drawn its line before this script arrived.
        var grab = document.querySelector('.tt-grab');
        if (grab && !document.querySelector('.tt-raise')) grab.insertAdjacentHTML('afterend', C.raisedHand.html('tt-raise'));
        paint();
        askMine();
      }

      host._rhOff = function () {
        alive = false;
        clearTimeout(goTimer);
        W.removeEventListener('chronicle:hand-changed', onChanged);
        W.removeEventListener('chronicle:hands-stale', onBack);
        document.removeEventListener('click', onClick);
        mine.on = false;
        if (box) box.remove();
        if (live) live.remove();
        box = live = null;
      };
    },
    destroy: function (host) {
      if (host._rhOff) host._rhOff();
      host._rhOff = null;
    }
  });
})();
