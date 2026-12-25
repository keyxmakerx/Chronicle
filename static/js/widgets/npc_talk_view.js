/**
 * npc_talk_view.js - draws a talk with an NPC.
 *
 *   Chronicle.talkView.player(campaignId, away)          a player's screen
 *   Chronicle.talkView.director(campaignId, entityId, o) the Director's screen
 *   data-widget="npc-talk-box" data-campaign-id data-entity-id
 *       the same Director's tools as a box on the NPC's page
 *
 * The server decides everything a talk does (internal/plugins/talks): this
 * file sends what was pressed and draws what comes back. No rules number is
 * written here; the rows, the meters' ends and the words come with the view.
 *
 * Interaction: a hero is dragged onto what they brought up, or tapped and then
 * the tile tapped, so touch and keyboard do the same. Dotted words and the
 * meters explain themselves in Chronicle's one hover card.
 */
(function () {
  'use strict';

  var W = window, C = W.Chronicle;
  if (!C || C.talkView) return;
  var esc = C.escapeHtml, at = C.escapeAttr || C.escapeHtml;

  function signed(n) { return n > 0 ? '+' + n : n < 0 ? '−' + -n : '0'; }
  function word(key, text) { return '<button type="button" class="tks-w" data-tkx="' + at(key) + '">' + esc(text) + '</button>'; }
  function link(act, text, cls) { return '<button type="button" class="tks-lk' + (cls ? ' ' + cls : '') + '" data-tka="' + at(act) + '">' + esc(text) + '</button>'; }
  function button(act, text, off) { return '<button type="button" class="tks-btn" data-tka="' + at(act) + '"' + (off ? ' disabled' : '') + '>' + esc(text) + '</button>'; }

  // delta says what a row does to the two meters.
  function delta(e) {
    var o = [];
    [['Interest', e.interest], ['Patience', e.patience]].forEach(function (m) {
      if (m[1]) o.push('<b class="' + (m[1] > 0 ? 'tks-up' : 'tks-dn') + '">' + m[0] + ' ' + signed(m[1]) + '</b>');
    });
    return o.join(' ') || '<span class="tks-mu">Nothing changes</span>';
  }

  function calm() { return !C.reducedMotion || C.reducedMotion(); }

  var seq = 0;
  function candleSVG() {
    var id = 'tks' + (++seq);
    return '<svg width="64" height="190" viewBox="0 0 64 190" aria-hidden="true"><defs>' +
      '<linearGradient id="w' + id + '"><stop offset="0" stop-color="#8d7a5c"/><stop offset=".35" stop-color="#efe0bd"/><stop offset=".6" stop-color="#dcc79c"/><stop offset="1" stop-color="#6e5b41"/></linearGradient>' +
      '<linearGradient id="b' + id + '"><stop offset="0" stop-color="#3b2c17"/><stop offset=".4" stop-color="#b8924f"/><stop offset="1" stop-color="#352713"/></linearGradient>' +
      '<radialGradient id="g' + id + '"><stop offset="0" stop-color="#ffcf7a" stop-opacity=".6"/><stop offset="1" stop-color="#ff9a3c" stop-opacity="0"/></radialGradient></defs>' +
      '<g class="tks-wax"><path d="M20 52q12-6 24 0v120H20z" fill="url(#w' + id + ')"/></g>' +
      '<g class="tks-flame"><circle cx="32" cy="34" r="62" fill="url(#g' + id + ')"/><path d="M32 52v-9" stroke="#2a1d10" stroke-width="2"/>' +
      '<path d="M32 10c9 13 9 20 7 26-2 7-12 7-14 0-2-7 2-14 7-26z" fill="#ffb347"/><path d="M32 23c4 7 4 11 3 14-1 4-6 4-7 0 0-4 2-7 4-14z" fill="#fff2cf"/></g>' +
      '<path d="M4 172h56q-3 14-18 14H22Q7 186 4 172z" fill="url(#b' + id + ')"/><ellipse cx="32" cy="172" rx="28" ry="4.5" fill="#cda662"/><ellipse cx="32" cy="171.4" rx="19" ry="2.8" fill="#6b5127"/></svg>';
  }

  // --- The scene: picture, light and candle, which stay while the rest is
  // redrawn over them, so they move to a new state rather than jump. ---
  var ZOOM = [1, 1.06, 1.14, 1.26, 1.4, 1.55], LIGHT = [0.5, 0.68, 0.85, 1, 1.08, 1.14];

  function scene(root) {
    root.innerHTML = '<div class="tks-art" aria-hidden="true"><div class="tks-back"></div><div class="tks-pic"></div></div><div class="tks-shade"></div>' +
      '<button type="button" class="tks-candle tks-w" data-tkx="candle" aria-label="The candle: how long they will listen">' + candleSVG() + '</button>' +
      '<div class="tks-ui"></div><p class="sr-only" role="status"></p>';
    var q = function (s) { return root.querySelector(s); };
    var art = q('.tks-art'), pic = q('.tks-pic'), back = q('.tks-back'), wax = q('.tks-wax'), flame = q('.tks-flame'), live = q('[role="status"]');
    var shown = null, said = null;
    return {
      ui: q('.tks-ui'),
      set: function (v) {
        if (v.picture !== shown) {
          shown = v.picture || '';
          root.classList.toggle('tks-nopic', !shown);
          var css = shown ? 'url("' + encodeURI(shown).replace(/["\\]/g, '') + '")' : '';
          pic.style.backgroundImage = back.style.backgroundImage = css;
          if (shown) {
            // A tall portrait stands whole in the middle; a wide picture fills
            // the screen. The stylesheet needs the shape to tell them apart.
            var img = new Image();
            img.onload = function () { if (img.naturalHeight) art.style.setProperty('--tks-ar', String(img.naturalWidth / img.naturalHeight)); };
            img.src = shown;
          }
        }
        var near = Math.max(0, Math.min(5, v.near | 0)), left = Math.max(0, Math.min(5, v.candle | 0));
        art.style.transform = 'scale(' + ZOOM[near] + ')';
        art.style.filter = 'brightness(' + LIGHT[left] + ')';
        var c = Math.max(0.06, left / 5);
        wax.style.transform = 'scaleY(' + c + ')';
        flame.style.transform = 'translateY(' + 120 * (1 - c) + 'px)';
        flame.style.opacity = left ? '1' : '0';
        // The first words are on the screen already; only a change is read out.
        if (said !== null && said !== v.manner) live.textContent = v.manner || '';
        said = v.manner;
      }
    };
  }

  // --- Explanations, in the one hover card. A word inside a card opens in the
  // same card, with a way back. ---
  var trail = null; // { owner, keys } of the card that is open
  function cardHTML(owner, key) {
    var x = owner.explain(key);
    if (!x) return null;
    var back = trail && trail.owner === owner && trail.keys.length > 1;
    return { title: x[0], extraHTML: '<div class="tks-x' + (owner.glass ? ' tks-gx' : '') + '">' + x[1] + (back ? '<button type="button" class="tks-lk" data-tkback>Back</button>' : '') + '</div>' };
  }
  document.addEventListener('click', function (e) {
    var t = e.target && e.target.closest ? e.target.closest('.chc .tks-w, .chc [data-tkback]') : null;
    if (!t || !trail) return;
    e.preventDefault();
    if (t.hasAttribute('data-tkback')) trail.keys.pop(); else trail.keys.push(t.getAttribute('data-tkx'));
    var c = cardHTML(trail.owner, trail.keys[trail.keys.length - 1]);
    if (c) C.hovercard.update(c);
  }, true);

  // Set by a redraw: a word that lands under a still pointer explains nothing
  // until the person moves.
  var still = false;
  ['pointermove', 'pointerdown', 'keydown'].forEach(function (n) { document.addEventListener(n, function () { still = false; }, true); });

  function explains(root, owner) {
    if (!C.hovercard) return function () {};
    var fn = function (t) {
      if (still || owner.quiet && owner.quiet()) return null;
      trail = { owner: owner, keys: [t.getAttribute('data-tkx')] };
      return cardHTML(owner, trail.keys[0]);
    };
    var off = [C.hovercard.bind(root, '.tks-w', fn, { pinOnClick: true }), C.hovercard.bind(root, '.tks-h', fn, { glance: true, beside: true })];
    return function () { off.forEach(function (f) { f(); }); };
  }
  function shutCard() { if (C.hovercard) C.hovercard.close(); }

  // redraw puts new markup in and hands focus back to the same control.
  function redraw(ui, html) {
    var f = document.activeElement, key = f && ui.contains(f) ? f.getAttribute('data-tka') || f.getAttribute('data-tkx') : null;
    var mid = ui.querySelector('.tks-mid'), top = mid ? mid.scrollTop : 0;
    shutCard();
    still = true;
    ui.innerHTML = html;
    mid = ui.querySelector('.tks-mid');
    if (mid) mid.scrollTop = top;
    if (!key) return;
    var next = Array.prototype.filter.call(ui.querySelectorAll('[data-tka],[data-tkx]'), function (n) {
      return !n.disabled && (n.getAttribute('data-tka') === key || n.getAttribute('data-tkx') === key);
    })[0] || ui.querySelector('h4[tabindex]') || ui.querySelector('.tks-btn:not(:disabled)') || ui.querySelector('button:not(:disabled)');
    if (next) next.focus({ preventScroll: true });
  }

  // --- A full screen under the header. ---
  function stageRoot(label, cls) {
    var root = document.createElement('section');
    root.className = 'tks tks-stage ' + cls;
    root.setAttribute('aria-label', label);
    document.body.appendChild(root);
    var held = [];
    function hold(n) { if (n && !n.inert) { n.inert = true; held.push(n); } }
    // What the stage covers can't be reached by keyboard either. The sidebar is
    // left alone where it is a drawer, which opens over the stage.
    hold(document.getElementById('beside-row'));
    var bar = document.getElementById('sidebar'), nav = document.querySelector('[data-nav-drawer-query]');
    var drawer = nav && W.matchMedia && W.matchMedia(nav.getAttribute('data-nav-drawer-query')).matches;
    if (!drawer) hold(bar);
    function place() {
      var head = document.getElementById('app-topbar');
      root.style.top = (head ? Math.max(0, Math.round(head.getBoundingClientRect().bottom)) : 0) + 'px';
    }
    place();
    W.addEventListener('resize', place);
    return {
      el: root,
      gone: function () {
        W.removeEventListener('resize', place);
        held.forEach(function (n) { n.inert = false; });
        shutCard();
        root.remove();
      }
    };
  }

  // --- A player's screen ---
  function die(n, i) {
    return '<span class="tks-die' + (i % 2 ? ' tks-rev' : '') + '"><svg viewBox="0 0 60 66" aria-hidden="true"><path d="M30 2 57 27 57 40 30 64 3 40 3 27Z" class="tks-d0"/><path d="M30 2 46 37 30 47 14 37Z" class="tks-d1"/><path d="M14 37 3 40M46 37 57 40M30 47V64M14 37 3 27M46 37 57 27" class="tks-d2"/></svg><b>' + esc(String(n)) + '</b></span>';
  }

  function player(campaignId, away) {
    var base = '/campaigns/' + encodeURIComponent(campaignId) + '/talk';
    var frame = stageRoot('A talk', 'tks-player'), root = frame.el, sc = scene(root);
    var d = null, stat = '', skill = '', askId = '', roll = null, busy = false, over = null, last = '', timers = [];
    var owner = { glass: true, explain: explain };
    var unbind = explains(root, owner);

    function explain(k) {
      var a = k.split(':');
      if (k === 'candle') return ['The candle', '<p>How much longer ' + esc(d.short) + ' will listen. It burns down when an argument tires them. When it goes out, they make a last offer.</p>'];
      if (k === 'manner') return ['How close they stand', '<p>' + esc(d.short) + ' comes closer as they warm to you, and draws back when you lose them.</p>'];
      if (a[0] === 'know') {
        var m = (d.known || [])[+a[1]];
        return m ? [m.name, '<p>' + (m.offends ? 'This offends ' : 'This matters to ') + esc(d.short) + '.</p><p>' + esc(m.text) + '</p>'] : null;
      }
      if (k === 'skill') return ['A skill', '<p>When a skill on your hero’s sheet fits the way they argue, it adds ' + esc(String(d.ask && d.ask.skillValue || '')) + ' to the roll.</p>'];
      if (k === 'stat') return ['How you argue', '<p>Pick what your hero leans on. The number comes from their sheet and is added to the dice.</p>'];
      return null;
    }

    function pickStat(a) {
      var best = '', n = -Infinity;
      a.stats.forEach(function (s) { if (s.value !== null && s.value !== undefined && s.value > n) { n = s.value; best = s.key; } });
      return best;
    }

    function tray() {
      var a = d.ask;
      if (roll) {
        var r = roll.roll;
        return '<div class="tks-tray tks-glass' + (roll.spin ? ' tks-spin' : '') + '"><div class="tks-tq"><h4 tabindex="-1">' + (roll.spin ? 'Rolling' : esc(roll.words)) + '</h4>' + (roll.spin ? '' : link('close', 'Close')) + '</div>' +
          '<div class="tks-dice" aria-hidden="' + !!roll.spin + '">' + r.dice.map(die).join('') + '<span>' + (r.statValue < 0 ? '− ' : '+ ') + Math.abs(r.statValue) + ' ' + esc(r.stat) + (r.skill ? ' + ' + r.skillValue + ' ' + esc(r.skill) : '') + '</span><b class="tks-tt">' + (roll.spin ? '' : '= ' + r.total) + '</b></div>' +
          rows(roll.rows, roll.spin ? 0 : roll.row) + '</div>';
      }
      if (!a) return '';
      var st = a.stats.filter(function (s) { return s.key === stat; })[0], known = st && st.value !== null && st.value !== undefined;
      var total = known ? st.value + (skill ? a.skillValue : 0) : 0;
      var talk = (a.skills || []).filter(function (s) { return s.talking; }), rest = (a.skills || []).filter(function (s) { return !s.talking; });
      return '<div class="tks-tray tks-glass"><div class="tks-tq"><h4 tabindex="-1">' + esc(a.hero) + ', how do you ' + (a.reading ? 'read them?' : 'win them over?') + '</h4></div>' +
        '<div class="tks-sts" role="group" aria-label="How you argue">' + word('stat', 'Lean on') + a.stats.map(function (s) {
          var has = s.value !== null && s.value !== undefined;
          return '<button type="button" class="tks-tb" data-tka="stat:' + at(s.key) + '" aria-pressed="' + (stat === s.key) + '"' + (has ? '' : ' disabled') + '>' + esc(s.label) + ' ' + (has ? signed(s.value) : 'not on the sheet') + '</button>';
        }).join('') + '</div>' +
        (a.skills && a.skills.length ? '<div class="tks-sts" role="group" aria-label="A skill that fits">' + word('skill', 'A skill that fits') +
          talk.map(function (s) { return '<button type="button" class="tks-tb" data-tka="skill:' + at(s.name) + '" aria-pressed="' + (skill === s.name) + '">' + esc(s.name) + ' ' + signed(a.skillValue) + '</button>'; }).join('') +
          (rest.length ? '<select class="tks-sel" aria-label="Another skill"><option value="">' + (talk.length ? 'Another skill' : 'No skill') + '</option>' + rest.map(function (s) {
            return '<option value="' + at(s.name) + '"' + (skill === s.name ? ' selected' : '') + '>' + esc(s.name) + '</option>';
          }).join('') + '</select>' : '') + '</div>' : '') +
        (d.paused ? '<p>The table is paused. Your roll waits.</p>' : '<button type="button" class="tks-btn tks-big" data-tka="roll"' + (known && !busy ? '' : ' disabled') + '>Roll the dice ' + (total < 0 ? '− ' + -total : '+ ' + total) + '</button>') +
        rows(a.rows, 0) + '</div>';
    }
    function rows(list, hit) {
      return '<div class="tks-trs">' + (list || []).map(function (r, i) {
        return '<span' + (hit === i + 1 ? ' class="tks-hit"' : '') + '><b>' + esc(r.range) + '</b>' + esc(r.words) + '</span>';
      }).join('') + '</div>';
    }

    function draw() {
      var t = tray();
      root.classList.toggle('tks-rolling', !!t);
      var name = d.link ? '<a class="tks-name" href="' + at(d.link) + '">' + esc(d.name) + '</a>' : '<span class="tks-name">' + esc(d.name) + '</span>';
      redraw(sc.ui, '<div class="tks-say"><h3>' + name + '</h3><button type="button" class="tks-manner tks-w" data-tkx="manner">' + esc(d.manner) + '</button>' +
        (d.known && d.known.length ? '<p class="tks-known">You have learned: ' + d.known.map(function (m, i) { return word('know:' + i, m.name); }).join(', ') + '</p>' : '') +
        (d.paused && !t ? '<p class="tks-known">The table is paused.</p>' : '') + '</div>' + t +
        (t ? '' : '<div class="tks-mine">' + (d.over || d.paused ? '' : (d.heroes || []).map(function (h) {
          var who = d.heroes.length > 1 ? ' for ' + h.name : '';
          return '<button type="button" class="tks-tb tks-hand" data-tka="hand:' + at(h.id) + '" aria-pressed="' + !!h.hand + '"' + (busy ? ' disabled' : '') + '>' + (h.hand ? 'Lower your hand' : 'Raise your hand to speak') + esc(who) + '</button>';
        }).join('')) + link('away', 'Step away') + '</div>'));
    }

    function say(err) { if (C.notify) C.notify(err.message, 'error'); }

    function act(a) {
      var i = a.indexOf(':'), k = i < 0 ? a : a.slice(0, i), v = i < 0 ? '' : a.slice(i + 1);
      if (k === 'away') { away(); return; }
      if (k === 'stat') { stat = v; draw(); return; }
      if (k === 'skill') { skill = skill === v ? '' : v; draw(); return; }
      if (k === 'close') { roll = null; if (over) { over(); return; } draw(); return; }
      if (busy) return;
      if (k === 'hand') {
        var h = d.heroes.filter(function (x) { return x.id === v; })[0];
        busy = true;
        C.apiAction(base + '/hand', { method: 'POST', body: { hero: v, up: !(h && h.hand) } }).then(function (n) { busy = false; show(n); }, function (e) { busy = false; say(e); draw(); });
        return;
      }
      if (k === 'roll') throwDice();
    }

    function throwDice() {
      var a = d.ask, list = a.rows;
      busy = true;
      draw();
      C.apiAction(base + '/roll', { method: 'POST', body: { ask: a.id, stat: stat, skill: skill } }).then(function (res) {
        busy = false;
        roll = { roll: res.roll, row: res.row, words: res.words, rows: list, spin: !calm() };
        if (!roll.spin) { put(res.talk); return; }
        // The picture answers when the dice have landed, not before.
        var held = res.talk, faces, end = res.roll.dice;
        draw();
        faces = root.querySelectorAll('.tks-die b');
        var n = 0, spin = setInterval(function () {
          faces.forEach(function (b, x) { b.textContent = n < 8 ? 1 + Math.floor(Math.random() * 10) : end[x]; });
          if (++n > 9) clearInterval(spin);
        }, 70);
        timers.push(spin, setTimeout(function () {
          clearInterval(spin);
          roll.spin = false;
          put(d.next || held);
        }, 1000));
      }, function (e) { busy = false; say(e); W.dispatchEvent(new CustomEvent('chronicle:talk-did')); draw(); });
    }

    function show(v) { over = null; put(v); }
    // put draws a view without deciding whether the talk is still on: a roll's
    // own answer can come after the talk has ended.
    function put(v) {
      if (roll && roll.spin) { d.next = v; return; }
      // A Director's page also carries which NPC is on; a player's never does.
      var a = v.ask;
      if (a && a.id !== askId) { askId = a.id; stat = pickStat(a); skill = ''; roll = null; }
      var text = JSON.stringify(v);
      if (text === last && d && !busy && !roll) return;
      last = text;
      d = v;
      sc.set(v);
      root.setAttribute('aria-label', 'A talk with ' + v.name);
      draw();
    }

    function onClick(e) {
      var a = e.target.closest('[data-tka]');
      if (a && !a.disabled) act(a.getAttribute('data-tka'));
    }
    root.addEventListener('click', onClick);
    root.addEventListener('change', function (e) { if (e.target.matches('.tks-sel')) { skill = e.target.value; draw(); } });

    return {
      show: show,
      // The talk ended. A roll on show, or on its way, stays until it is closed.
      ended: function (drop) { if (roll || busy && d.ask) over = drop; else drop(); },
      destroy: function () { timers.forEach(function (t) { clearTimeout(t); clearInterval(t); }); unbind(); frame.gone(); }
    };
  }

  // --- The Director's side, the same on the scene and on the NPC's page. ---
  var FACES = ['#8a3ffc', '#2563a8', '#0f766e', '#a8456b', '#8a5a00', '#4b5bd6'];

  function director(campaignId, entityId, o) {
    o = o || {};
    var base = '/campaigns/' + encodeURIComponent(campaignId) + '/talk', mine = base + '/npc/' + encodeURIComponent(entityId);
    var frame = o.host ? null : stageRoot('A talk you are running', 'tks-dir'), root = frame ? frame.el : o.host, sc = scene(root);
    var d = null, step = 'ask', who = '', pick = '', same = false, warn = false, busy = false, drag = null, later = null, last = '', loading = 0, dead = false, shownStep = 'ask';
    var owner = { glass: true, explain: explain, quiet: function () { return !!drag; } };
    var unbind = explains(root, owner);

    // --- words ---
    function mot(slug) { return d.rules.motivations.filter(function (m) { return m.slug === slug; })[0]; }
    function name(p) { var m = mot(p); return m ? m.name : p === 'read' ? 'Trying to read them' : 'Something else'; }
    function opt(p) { return d.options.filter(function (x) { return x.pick === p; })[0]; }
    function hero(id) { return d.heroes.filter(function (h) { return h.id === id; })[0]; }
    function heroName() { var h = hero(who); return h ? h.name : 'the hero'; }
    function range(t) { return d.rules.ranges[t - 1] || ''; }
    function begun() { return d.turns.some(function (t) { return t.k !== 'hand'; }); }

    // says is what the dice, or the Director, said about a turn.
    function says(t) {
      if (t.r) return t.n + ' rolled ' + t.r.total;
      if (t.g) return t.n + ' argued it so well that it counts as ' + range(3);
      return 'The roll was ' + (t.nat ? naturalText() + ' on the dice' : range(t.t));
    }
    // why explains one turn's change to interest (f 0) or patience (f 1).
    function why(t, f) {
      var gone = f ? t.b.patience - t.a.patience : t.b.interest - t.a.interest, m = name(t.m);
      if (t.k === 'hand') return t.m === 'language' ? 'For the heroes who speak their language.' : 'You set it by hand.';
      if (t.k === 'lie') return t.n + ' was caught in a lie.';
      if (t.k === 'pitfall') return f ? 'Being offended tires them too.' : m + ' offends them. No roll can save it.';
      if (t.k === 'reused') return 'They already heard about ' + m + '. Hearing it again only tires them.';
      if (t.k === 'read') return says(t) + '. They noticed someone trying to read them.';
      if (t.s) return f ? 'Hearing it twice tires them.' : 'It is the same argument as before, so it counts as ' + range(t.t) + '.';
      if (t.k === 'appeal') return f ? says(t) + '. That isn’t high enough to spare their patience.' : says(t) + '. They care about ' + m + ', so it won them over a little.';
      if (f) return 'A point they don’t care about costs time.';
      return says(t) + (gone > 0 ? '. That is high enough to win over even someone who doesn’t care.' : '. A low roll on a point they don’t care about puts them off.');
    }
    // ledger adds a meter up from where it began to where it stands.
    function ledger(f) {
      var key = f ? 'patience' : 'interest', first = d.turns[0], from = first ? first.a[key] : d[key], base0 = d.attitude[key];
      var li = function (n, text, cls) { return '<li><b' + (cls ? ' class="' + cls + '"' : '') + '>' + n + '</b><span>' + esc(text) + '</span></li>'; };
      var o2 = [li(from, from === base0 ? 'They started here because they are ' + d.attitude.name.toLowerCase() + ' toward the heroes.' :
        f && d.speakers && !d.turns.some(function (t) { return t.m === 'language'; }) ? 'They started here because they are ' + d.attitude.name.toLowerCase() + ', and heroes speak their language.' : 'Where it stood when this list begins.')];
      d.turns.forEach(function (t) {
        var x = t.b[key] - t.a[key];
        if (x) o2.push(li(signed(x), why(t, f), x > 0 ? 'tks-up' : 'tks-dn'));
      });
      return '<h6>Why it is ' + d[key] + '</h6><ul class="tks-lg">' + o2.join('') + '</ul>';
    }
    function naturalText() { return d.rules.natural.join(' or '); }
    function table(kind) {
      var rows = d.rules.effects[kind] || [];
      if (rows.length === 1) return '<p>' + delta(rows[0]) + '</p>';
      return '<ul class="tks-lg tks-rl">' + rows.map(function (e, i) {
        var r = kind === 'read' && i ? '<span class="tks-mu">' + (i === 2 ? 'They learn one thing' : 'They learn nothing') + '</span>' : delta(e);
        return '<li><b>' + esc(range(i + 1)) + '</b><span>' + r + '</span></li>';
      }).join('') + '</ul>' + (kind === 'none' && d.rules.natural.length ? '<p>' + esc(naturalText()) + ' on the dice alone spares their patience.</p>' : '');
    }
    var RULE = { appeal: 'argument-appeal-to-motivation', none: 'argument-no-motivation', reused: 'argument-motivation-reused', pitfall: 'argument-pitfall-used', read: 'uncovering-motivations', lie: 'argument-caught-in-lie' };

    function explain(k) {
      var a = k.split(':'), m = mot(a[1]), w = d.rules.words, p = function (t) { return t ? '<p>' + esc(t) + '</p>' : ''; };
      switch (a[0]) {
        case 'int': return ['Interest: ' + d.interest + ' of ' + d.max, p(w.interest) + ledger(0)];
        case 'pat': return ['Patience: ' + d.patience + ' of ' + d.max, p(w.patience) + '<p>Players see it as the candle.</p>' + ledger(1)];
        case 'motivation': return ['Motivation', p(w.motivations) + '<p>Each one works once. Players see it only when you let them know.</p>'];
        case 'pitfall': return ['Pitfall', p(w.pitfalls) + table('pitfall')];
        case 'roll': return ['The roll', '<p>The hero’s player picks a characteristic and a skill on their own screen, and Chronicle rolls. The total lands in one of the three rows.</p>'];
        case 'offer': return ['If they settle now: “' + d.offer.answer + '”', p(d.offer.text) + '<p>The answer comes from their ' + word('int', 'interest') + '.</p>'];
        case 'candle': return ['The candle', '<p>How players see ' + word('pat', 'patience') + '. It burns down when an argument tires ' + esc(d.short) + '.</p>'];
        case 'rule': return ['The rule', p(w[RULE[a[1]]]) + table(a[1])];
        case 'at': var t = d.rules.attitudes.filter(function (x) { return x.slug === a[1]; })[0];
          return t && [t.name, p(t.text) + '<p>Starts interest at ' + t.interest + ' and patience at ' + t.patience + '.</p>'];
        case 'set': return m && [m.name, '<p><b>If they care:</b> ' + esc(m.cares) + '</p><p><b>If it offends them:</b> ' + esc(m.offends) + '</p>'];
        case 'pick': var x = opt(a[1]);
          if (!x) return null;
          if (x.kind === 'none') return ['Something else', '<p>The argument touched nothing they care about or hate. The roll is harder.</p>' + table('none')];
          if (x.kind === 'read') return ['Trying to read them', p(w[RULE.read]) + table('read')];
          return [x.name, p(x.text) + '<p>' + { appeal: 'They care about this, so it is the easier roll.', reused: 'It worked once already. There is no roll.', pitfall: 'This offends them. There is no roll.' }[x.kind] + '</p>' + table(x.kind)];
      }
      return null;
    }

    // --- pieces ---
    function meter(f) {
      var key = f ? 'patience' : 'interest', v = d[key], t = step === 'done' || step === 'over' ? d.turns[d.turns.length - 1] : null, pips = '';
      var a = t ? Math.min(t.a[key], t.b[key]) : 0, b = t ? Math.max(t.a[key], t.b[key]) : 0;
      for (var n = d.min + 1; n <= d.max; n++) pips += '<i class="' + (n <= v ? 'on' : '') + (n > a && n <= b ? ' ch' : '') + '"></i>';
      return '<button type="button" class="tks-mt tks-m' + f + ' tks-w" data-tkx="' + (f ? 'pat' : 'int') + '"><span class="tks-ml">' + (f ? 'Patience' : 'Interest') + '</span><span class="tks-ps">' + pips + '</span><span class="tks-mv">' + v + ' of ' + d.max + '</span></button>';
    }
    function offer() { return '<p class="tks-ofr">If they settle now: ' + word('offer', '“' + d.offer.answer + '”') + '</p>'; }
    function top() {
      var bar = o.host ? (d.live ? link('end', 'End the talk') : '') : link('away', 'Step away') + link('end', 'End the talk');
      return '<div class="tks-top tks-glass"><div class="tks-tp"><span class="tks-dm">Only you see this</span><span>' + bar + '</span></div>' +
        (o.host ? '' : '<h3>' + esc(d.name) + '</h3>') + meter(0) + meter(1) + offer() + '</div>';
    }
    function heroes() {
      if (!d.heroes.length) return '<p>No one has a hero in this campaign yet.</p>';
      return '<div class="tks-hrs' + (d.heroes.length > 4 ? ' tks-many' : '') + '" role="group" aria-label="Who is speaking">' + d.heroes.map(function (h, i) {
        return '<button type="button" class="tks-hr' + (h.hand ? ' tks-hd' : '') + '" data-tka="who:' + at(h.id) + '" aria-pressed="' + (who === h.id) + '"><span class="tks-av" style="background:' + FACES[i % FACES.length] + '" aria-hidden="true">' + esc(Array.from(h.name)[0] || '') + '</span><span>' + esc(h.name) + '</span>' + (h.hand ? '<span class="tks-up1">hand up</span>' : '') + '</button>';
      }).join('') + '</div>';
    }
    function tile(x) {
      var sub = { appeal: 'They care about this', pitfall: 'This offends them', reused: 'Already used', none: 'Nothing they care about', read: x.off ? 'After the next argument' : 'Working out what they want' }[x.kind];
      return '<button type="button" class="tks-tl tks-h tks-t-' + at(x.kind) + ' tks-glass" data-tka="pick:' + at(x.pick) + '" data-tkx="pick:' + at(x.pick) + '"' + (x.off ? ' disabled' : '') + '><b>' + esc(name(x.pick)) + '</b><span>' + sub + (x.told ? ', and players know' : '') + '</span></button>';
    }
    function rowButton(t, e, label, nat) {
      var read = pick === 'read';
      return '<button type="button" class="tks-rw" data-tka="tier:' + t + (nat ? ':n' : '') + '"' + (busy ? ' disabled' : '') + '><span>' + esc(label) + '</span><span>' +
        (read && t === 3 ? '<b class="tks-up">They learn one thing</b>' : read && t === 2 ? '<span class="tks-mu">They learn nothing</span>' : delta(e)) + '</span></button>';
    }
    function check() {
      var x = opt(pick), h = hero(who), n = heroName(), wait = !!d.ask, p, title = name(pick), b;
      if (!x) { step = 'ask'; return ''; }
      if (x.kind === 'appeal') p = '<p>This is a ' + word('motivation', 'motivation') + ', so it is the easier ' + word('roll', 'roll') + '.</p>';
      else if (x.kind === 'pitfall') p = '<p>This is a ' + word('pitfall', 'pitfall') + ', so it fails without a roll.</p>';
      else if (x.kind === 'reused') { title += ', again'; p = '<p>They already heard this. Each ' + word('motivation', 'motivation') + ' works once, so there is no roll.</p>'; }
      else if (x.kind === 'read') p = '<p>' + esc(n) + ' wants to know what drives ' + esc(d.short) + '. It is a ' + word('roll', 'roll') + ', not an argument.</p>';
      else p = '<p>It touches nothing they care about, so it is the harder ' + word('roll', 'roll') + '.</p>';
      if (x.rows && x.rows.length && !same) {
        b = '<h5>What could happen</h5><div class="tks-rws">' + x.rows.map(function (e, i) { return rowButton(i + 1, e, range(i + 1)); }).join('') +
          (x.natural && naturalText() ? rowButton(3, x.natural, naturalText() + ' on the dice', true) : '') + '</div><p class="tks-mu tks-sm">Rolled real dice? Tap the row it landed on.</p>';
        if (wait) b += '<p class="tks-wt"><span class="tks-dot"></span>' + esc(d.ask.heroName) + ' is choosing how to roll, on their own screen.</p>' + link('unask', 'Take it back');
        else {
          b += h && h.asks ? button('ask', 'Ask ' + n + ' to roll', busy || d.paused) + (d.paused ? '<p>The table is paused, so nobody can roll.</p>' : '') :
            '<p>' + (d.live ? 'No player rolls for ' + esc(n) + ', so roll at the table.' : 'Start the talk to let ' + esc(n) + ' roll on their own screen.') + '</p>';
          b += '<div class="tks-qs">' + (x.kind !== 'read' ? link('great', 'So good it needs no roll') : '') + (x.kind === 'none' && d.repeat ? link('same', 'Same argument as before') : '') + '</div>';
        }
      } else {
        var e = same ? d.rules.effects.none[0] : x.effect;
        b = '<h5>What will happen</h5><p class="tks-wh">' + delta(e) + '</p>' + button('land', x.kind === 'pitfall' ? 'They take offense' : 'They have heard it before', busy);
        if (same) p = '<p>The same argument twice counts as the lowest row, with no roll.</p>';
      }
      return '<div class="tks-st"><div class="tks-sh">' + (wait ? '' : link('back', '‹ Pick again')) + '<span class="tks-mu">' + esc(n) + ' is speaking</span></div><h4 tabindex="-1">' + esc(title) + '</h4>' + p + b + '</div>';
    }
    function headline(t) {
      var i = t.b.interest - t.a.interest, p = t.b.patience - t.a.patience;
      if (t.k === 'hand') return 'Set by hand';
      if (t.k === 'lie') return 'Caught in a lie';
      if (t.k === 'read') return t.t === 3 ? 'They see through ' + d.short : t.t === 2 ? 'They can’t tell' : d.short + ' noticed';
      return i > 0 ? (p ? 'They are coming round' : 'That moved them') : i < 0 ? 'That went badly' : p ? 'They aren’t moved' : 'Nothing changed';
    }
    function summary(t) {
      var r = t.r, s = esc(t.n || '') + (t.k === 'read' ? ' tried to read them' : t.s ? ' made the same argument again' : t.k === 'none' ? ' tried something else' : t.k === 'lie' ? '’s argument was a lie' : ' brought up ' + esc(name(t.m)) + (t.k === 'reused' ? ' again' : ''));
      if (r) return s + '. ' + r.dice.join(' + ') + ' on the ' + word('roll', 'dice') + ', ' + (r.statValue < 0 ? '− ' + -r.statValue : '+ ' + r.statValue) + ' ' + esc(r.stat) + (r.skill ? ', + ' + r.skillValue + ' ' + esc(r.skill) : '') + ' = <b>' + r.total + '</b>.';
      if (t.k === 'none' && !t.s || t.k === 'appeal' || t.k === 'read') return s + '. ' + (t.g ? 'No roll needed.' : esc(says(t)) + '.');
      return s + '.';
    }
    function whys(t) {
      return [0, 1].map(function (f) {
        var k = f ? 'patience' : 'interest', a = t.a[k], b = t.b[k];
        return a === b ? '' : '<div class="tks-wy"><button type="button" class="tks-w" data-tkx="' + (f ? 'pat' : 'int') + '">' + (f ? 'Patience' : 'Interest') + ' went from ' + a + ' to ' + b + '</button><span>' + esc(why(t, f)) + '</span></div>';
      }).join('');
    }
    function after(t) {
      var b = '', x = opt(t.m);
      if (t.k === 'read' && t.t === 3) {
        var left = d.options.filter(function (y) { return mot(y.pick) && !y.told; });
        if (left.length) b += '<p class="tks-mu tks-sm">What do they learn? Players will see it.</p><div class="tks-qs">' + left.map(function (y) { return link('tell:' + y.pick, y.name); }).join('') + '</div>';
      } else if (x && mot(t.m)) b += x.told ? '<span class="tks-mu tks-sm">Players know about ' + esc(x.name) + '. ' + link('untell:' + t.m, 'Take that back') + '</span>' :
        link('tell:' + t.m, 'Let players know ' + (x.kind === 'pitfall' ? x.name.toLowerCase() + ' offends them' : 'they care about ' + x.name.toLowerCase()));
      if (d.lieFits) b += link('lie', 'It was a lie, and they caught it');
      return '<div class="tks-qs">' + b + (d.canUndo ? link('undo', 'Undo') : '') + (RULE[t.k] ? '<span class="tks-sm">' + word('rule:' + t.k, 'Which rule is this?') + '</span>' : '') + '</div>';
    }
    function done() {
      var t = d.turns[d.turns.length - 1];
      if (!t) { step = 'ask'; return ''; }
      return '<div class="tks-st"><h4 tabindex="-1">' + esc(headline(t)) + '</h4><p>' + summary(t) + '</p>' + whys(t) + button('next', 'Keep talking') + after(t) + '</div>';
    }
    function over() {
      var t = d.turns[d.turns.length - 1], lost = d.interest <= d.min;
      return '<div class="tks-st"><h4 tabindex="-1">' + (lost ? esc(d.short) + ' is done talking' : 'Their last word: “' + esc(d.offer.answer) + '”') + '</h4><p>' + esc(d.offer.text) + '</p>' +
        (t ? '<p>' + summary(t) + '</p>' + whys(t) : '') + '<p>It ended because ' + (lost ? word('int', 'interest') + ' ran out' : d.interest >= d.max ? word('int', 'interest') + ' is as high as it goes' : word('pat', 'patience') + ' ran out') + '.</p>' +
        (d.live ? button('end', 'End the talk') : '') + '<div class="tks-qs">' + (d.canUndo ? link('undo', 'Undo the last change') : '') + link('over', 'Start over') + '</div></div>';
    }
    function number(label, act, v, lo, hi, x) {
      return '<div class="tks-nu"><span>' + (x ? word(x, label) : esc(label)) + '</span><button type="button" class="tks-tb" data-tka="num:' + act + ':' + (v - 1) + '" aria-label="' + at(label) + ', one less"' + (v <= lo || busy ? ' disabled' : '') + '>−</button><b>' + v + '</b><button type="button" class="tks-tb" data-tka="num:' + act + ':' + (v + 1) + '" aria-label="' + at(label) + ', one more"' + (v >= hi || busy ? ' disabled' : '') + '>+</button></div>';
    }
    function setup() {
      var was = begun();
      return '<div class="tks-st"><div class="tks-sh"><h4 tabindex="-1">About ' + esc(d.short) + '</h4>' + link('back', 'Done') + '</div>' +
        '<h5>How they feel about the heroes</h5><div class="tks-ats">' + d.rules.attitudes.map(function (a) {
          return '<button type="button" class="tks-tb tks-h" data-tka="attitude:' + at(a.slug) + '" data-tkx="at:' + at(a.slug) + '" aria-pressed="' + (d.attitude.slug === a.slug) + '"' + (was ? ' disabled' : '') + '>' + esc(a.name) + '</button>';
        }).join('') + '</div>' + (was ? '<p class="tks-mu tks-sm">The talk has begun, so this stays until you start over.</p>' : '') +
        '<h5>What moves them</h5><p class="tks-mu tks-sm">Tap once for something they care about, twice for something that offends them.</p><div class="tks-grd">' + d.rules.motivations.map(function (m) {
          var x = opt(m.slug), k = !x ? '' : x.kind === 'pitfall' ? 'bad' : 'c';
          return '<button type="button" class="tks-gk tks-h ' + (k ? 'tks-g' + k : '') + '" data-tka="set:' + at(m.slug) + '" data-tkx="set:' + at(m.slug) + '"' + (busy ? ' aria-disabled="true"' : '') + '><b>' + esc(m.name) + '</b><span>' + (k === 'c' ? 'Cares' : k ? 'Offends' : 'Not set') + '</span></button>';
        }).join('') + '</div><h5>By hand</h5>' + number('Interest', 'interest', d.interest, d.min, d.max, 'int') + number('Patience', 'patience', d.patience, d.min, d.max, 'pat') +
        (d.rules.language.length ? number('Heroes who speak their language', 'speakers', d.speakers, 0, 99) : '') +
        '<div class="tks-qs">' + (d.canUndo ? link('undo', 'Undo') : '') + '</div></div>';
    }
    function startBox() {
      if (!o.host || d.live) return '';
      var n = '';
      if (d.elsewhere) n += '<p>' + esc(d.elsewhere) + ' is on players’ screens now. Starting this talk ends that one.</p>';
      if (warn && d.hidden) return '<div class="tks-start tks-glass">' + n + '<p>Players can’t open this page. If you start, they see the name and the picture, and nothing else from it.</p><div class="tks-qs">' + button('startok', 'Show them and start', busy) + link('startno', 'Not yet') + '</div></div>';
      return '<div class="tks-start tks-glass">' + n + '<p>Put ' + esc(d.short) + ' on everyone’s screen, and heroes can roll from theirs.</p>' + button('start', 'Start the talk', busy) + '</div>';
    }

    function draw() {
      if (d.ask) { step = 'check'; pick = d.ask.pick; who = d.ask.hero; same = false; }
      if (!hero(who)) who = ((d.heroes.filter(function (h) { return h.hand; })[0] || d.heroes[0]) || {}).id || '';
      if (d.over && step !== 'setup') step = 'over'; else if (step === 'over') step = 'ask';
      var panel = step === 'setup' ? setup() : step === 'over' ? over() : step === 'check' ? check() : step === 'done' ? done() : '';
      var set = d.options.filter(function (x) { return mot(x.pick); }), other = d.options.filter(function (x) { return !mot(x.pick); });
      var cut = Math.min(4, Math.ceil(set.length / 2)), left = set.slice(0, cut), right = set.slice(cut).concat(other);
      root.classList.toggle('tks-busy', !!panel);
      redraw(sc.ui, '<div class="tks-mid"><div class="tks-left">' + top() + (panel ? '' : '<div class="tks-mks">' + left.map(tile).join('') + '</div>') + '</div>' +
        '<div class="tks-right">' + (panel ? '<div class="tks-pop tks-glass">' + panel + '</div>' : startBox() + '<div class="tks-mks">' + right.map(tile).join('') + '</div>') + '</div></div>' +
        (panel ? '' : '<div class="tks-foot"><p>' + (set.length ? '<span class="tks-long">Drag the hero who spoke onto what they brought up. Or tap the hero, then tap that.</span><span class="tks-short">Drag a hero onto what they brought up, or tap both.</span>' : 'Nothing moves ' + esc(d.short) + ' yet. Set what they care about first.') + '</p>' + heroes() +
          '<div class="tks-qs">' + link('setup', set.length ? 'Change what moves them' : 'Set what moves them') + (d.canUndo ? link('undo', 'Undo') : '') + (begun() ? link('over', 'Start over') : '') + '</div></div>'));
      // On a phone this part scrolls: a new panel starts at its own top, and
      // the subjects at theirs.
      if (step !== shownStep) {
        var mid = sc.ui.querySelector('.tks-mid');
        mid.scrollTop = panel ? mid.querySelector('.tks-right').offsetTop - mid.offsetTop : 0;
        shownStep = step;
      }
    }

    // --- doing ---
    function fail(e) { if (C.notify) C.notify(e.message, 'error'); }
    function tellOthers() { W.dispatchEvent(new CustomEvent('chronicle:talk-did')); }
    function send(url, body, then) {
      if (busy) return;
      busy = true;
      C.apiAction(url, { method: 'POST', body: body }).then(function (v) {
        busy = false;
        if (dead) return;
        if (then) then(v);
        if (v && v.entityId) take(v); else load();
      }, function (e) { busy = false; if (dead) return; fail(e); load(true); });
    }
    function act(body, then) { body.rev = d.rev; send(mine, body, then); }

    function press(a) {
      var p = a.split(':'), v = p[1];
      switch (p[0]) {
        case 'away': o.away(); return;
        case 'end': send(base + '/end', {}, function () { step = 'ask'; tellOthers(); }); return;
        case 'start': if (d.hidden) { warn = true; break; } send(mine + '/start', {}, tellOthers); return;
        case 'startok': warn = false; send(mine + '/start', { showHidden: true }, tellOthers); return;
        case 'startno': warn = false; break;
        case 'who': who = v; break;
        case 'pick': if (!d.heroes.length) { fail(new Error('No one has a hero in this campaign yet.')); return; } pick = v; same = false; step = 'check'; break;
        case 'back': step = 'ask'; same = false; break;
        case 'next': step = 'ask'; break;
        case 'setup': step = 'setup'; break;
        case 'same': same = true; break;
        case 'ask': act({ do: 'ask', hero: who, pick: pick }); return;
        case 'unask': act({ do: 'unask' }, function () { step = 'ask'; }); return;
        case 'tier': argue({ tier: +v, natural: p[2] === 'n' }); return;
        case 'great': argue({ great: true }); return;
        case 'land': argue({ same: same }); return;
        case 'tell': act({ do: 'tell', pick: v, known: true }); return;
        case 'untell': act({ do: 'tell', pick: v, known: false }); return;
        case 'lie': act({ do: 'lie' }, function () { step = 'done'; }); return;
        case 'undo': act({ do: 'undo' }, function () { if (step !== 'setup') step = 'ask'; }); return;
        case 'over': act({ do: 'over' }, function () { step = 'ask'; }); return;
        case 'attitude': act({ do: 'attitude', pick: v }); return;
        case 'num': act({ do: v, number: +p[2] }); return;
        case 'set': var x = opt(v); act({ do: 'set', pick: v, as: !x ? 'cares' : x.kind === 'pitfall' ? '' : 'offends' }); return;
      }
      draw();
    }
    function argue(b) { b.do = 'argue'; b.hero = who; b.pick = pick; act(b, function () { step = 'done'; same = false; }); }

    // take puts a view on the screen. Nothing moves under a hero being dragged.
    function take(v) {
      if (drag && drag.ghost) { later = v; return; }
      var waited = d && d.ask, text = JSON.stringify(v);
      // The hero's player rolled: show what it did.
      if (waited && !v.ask && v.turns.length && (!d.turns.length || JSON.stringify(v.turns[v.turns.length - 1]) !== JSON.stringify(d.turns[d.turns.length - 1]))) step = 'done';
      else if (waited && !v.ask && step === 'check') step = 'ask';
      last = text;
      d = v;
      sc.set(v);
      draw();
      // Whatever holds the box can say the same in a line of its own.
      if (o.host) root.dispatchEvent(new CustomEvent('npc-talk-view', { bubbles: true, detail: { interest: v.interest, patience: v.patience, over: v.over, live: v.live } }));
    }
    function load(force) {
      var n = ++loading;
      return C.apiFetch(mine).then(function (res) {
        if (!res.ok) throw new Error('status ' + res.status);
        return res.json();
      }).then(function (v) {
        if (dead || n !== loading || busy) return;
        if (!force && JSON.stringify(v) === last) return;
        take(v);
      }, function () {
        if (dead || d) return;
        sc.ui.innerHTML = '<div class="tks-pop tks-glass"><p>This couldn’t be loaded.</p>' + button('retry', 'Try again') + '</div>';
      });
    }

    // --- dragging a hero onto a tile. A press that doesn't travel stays a tap. ---
    var dragged = false;
    function onDown(e) {
      var h = e.target.closest('.tks-hr');
      if (!h || e.button || drag) return;
      drag = { id: h.getAttribute('data-tka').slice(4), x: e.clientX, y: e.clientY, el: h, pointer: e.pointerId, ghost: null, over: null };
      W.addEventListener('pointermove', onMove);
      W.addEventListener('pointerup', onUp);
      W.addEventListener('pointercancel', onCancel);
    }
    function onMove(e) {
      if (!drag || e.pointerId !== drag.pointer) return;
      if (!drag.ghost) {
        if (Math.hypot(e.clientX - drag.x, e.clientY - drag.y) < 6) return;
        shutCard();
        drag.ghost = drag.el.querySelector('.tks-av').cloneNode(true);
        drag.ghost.classList.add('tks-ghost');
        document.body.appendChild(drag.ghost);
        drag.el.classList.add('tks-lifted');
        root.classList.add('tks-dragging');
      }
      drag.ghost.style.transform = 'translate(' + (e.clientX - 22) + 'px,' + (e.clientY - 22) + 'px)';
      drag.at = [e.clientX, e.clientY];
      aim();
      if (!drag.roll) drag.roll = requestAnimationFrame(roll);
    }
    function aim() {
      var u = document.elementFromPoint(drag.at[0], drag.at[1]), t = u && u.closest ? u.closest('.tks-tl:not([disabled])') : null;
      if (t && !root.contains(t)) t = null;
      if (t !== drag.over) {
        if (drag.over) drag.over.classList.remove('tks-over');
        if (t) t.classList.add('tks-over');
        drag.over = t;
      }
    }
    // roll brings the subjects past the edge into reach while a hero is held
    // near it, as a list does when a row is dragged.
    function roll() {
      if (!drag || !drag.ghost) return;
      var x = drag.at[0], y = drag.at[1];
      root.querySelectorAll('.tks-mid, .tks-mks').forEach(function (n) {
        var r = n.getBoundingClientRect(), was = n.scrollTop;
        if (n.scrollHeight <= n.clientHeight || x < r.left || x > r.right || y < r.top - 24 || y > r.bottom) return;
        n.scrollTop += y < r.top + 40 ? -7 : y > r.bottom - 40 ? 7 : 0;
        if (n.scrollTop !== was) aim();
      });
      drag.roll = requestAnimationFrame(roll);
    }
    function drop(land) {
      var g = drag;
      drag = null;
      W.removeEventListener('pointermove', onMove);
      W.removeEventListener('pointerup', onUp);
      W.removeEventListener('pointercancel', onCancel);
      if (!g || !g.ghost) return;
      cancelAnimationFrame(g.roll);
      g.ghost.remove();
      g.el.classList.remove('tks-lifted');
      root.classList.remove('tks-dragging');
      if (g.over) g.over.classList.remove('tks-over');
      dragged = true;
      setTimeout(function () { dragged = false; }, 0);
      var v = later;
      later = null;
      if (land && g.over) { who = g.id; pick = g.over.getAttribute('data-tka').slice(5); same = false; step = 'check'; }
      if (v) take(v); else draw();
    }
    function onUp(e) { if (drag && e.pointerId === drag.pointer) drop(true); }
    function onCancel(e) { if (drag && e.pointerId === drag.pointer) drop(false); }
    function onClick(e) {
      var a = e.target.closest('[data-tka]');
      if (dragged || !a || a.disabled) return;
      if (a.getAttribute('data-tka') === 'retry') { load(true); return; }
      if (d) press(a.getAttribute('data-tka'));
    }
    function onKey(e) {
      var card = document.getElementById('chc');
      if (e.key !== 'Escape' || e.defaultPrevented || card && card.classList.contains('chc--show') || !d || d.ask) return;
      if (step !== 'check' && step !== 'setup' && step !== 'done') return;
      e.preventDefault();
      step = 'ask';
      draw();
    }
    root.addEventListener('pointerdown', onDown);
    root.addEventListener('click', onClick);
    root.addEventListener('keydown', onKey);
    function reload() { load(); }
    if (o.host) W.addEventListener('chronicle:talk-changed', reload);
    if (o.host) load();

    return {
      show: reload,
      destroy: function () {
        dead = true;
        if (drag) drop(false);
        W.removeEventListener('chronicle:talk-changed', reload);
        unbind();
        shutCard();
        root.removeEventListener('pointerdown', onDown);
        root.removeEventListener('click', onClick);
        root.removeEventListener('keydown', onKey);
        if (frame) frame.gone(); else root.innerHTML = '';
      }
    };
  }

  C.talkView = { player: player, director: director };

  Chronicle.register('npc-talk-box', {
    init: function (el) {
      var cid = el.getAttribute('data-campaign-id'), eid = el.getAttribute('data-entity-id');
      if (!cid || !eid) return;
      var gone = false, view = null;
      (C.talkStyles ? C.talkStyles() : Promise.resolve()).then(function () {
        if (gone) return;
        el.classList.add('tks', 'tks-box', 'tks-dir');
        view = director(cid, eid, { host: el });
      });
      el._talkBox = function () { gone = true; if (view) view.destroy(); };
    },
    destroy: function (el) {
      if (el._talkBox) el._talkBox();
      el._talkBox = null;
    }
  });
})();
