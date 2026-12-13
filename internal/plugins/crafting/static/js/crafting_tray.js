/**
 * crafting_tray.js -- the spoils tray's cards (window.CraftingTray)
 *
 * The Crafting block and the Director's Spoils tab draw the same tray, a card
 * per thing that dropped and a line per item, as the signed Crafting Spoils
 * mockup; only the buttons on each line differ, so each caller hands those
 * in. Everything shown comes from the server, which already put "An item you
 * haven't seen", "Something the party found" or "Something unidentified"
 * where a player may not look.
 */
window.CraftingTray = (function () {
  'use strict';
  var esc = window.CraftingLib.esc;
  var CHECK = '<svg viewBox="0 0 20 20" width="18" height="18" aria-hidden="true"><path d="M4 10.5l4 4 8-9" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/></svg>';
  var EYE = '<svg viewBox="0 0 20 20" width="18" height="18" aria-hidden="true"><path d="M2 10s3-5.5 8-5.5S18 10 18 10s-3 5.5-8 5.5S2 10 2 10z" fill="none" stroke="currentColor" stroke-width="1.6"/><circle cx="10" cy="10" r="2.2" fill="currentColor"/><path d="M3.5 16.5l13-13" stroke="currentColor" stroke-width="1.6" stroke-linecap="round"/></svg>';

  function plural(n, one, many) { return n + ' ' + (n === 1 ? one : many); }
  function signed(n) { return n < 0 ? '−' + (-n) : '+' + n; }

  /* How long ago, in the words a person uses. */
  function ago(iso, now) {
    var t = Date.parse(iso);
    if (!t) return '';
    var m = Math.max(0, Math.round(((now || Date.now()) - t) / 60000));
    if (m < 2) return 'just now';
    if (m < 60) return m + ' minutes ago';
    var h = Math.round(m / 60);
    if (h < 24) return plural(h, 'hour', 'hours') + ' ago';
    var d = Math.round(h / 24);
    return d === 1 ? 'yesterday' : d + ' days ago';
  }

  /* Where and when a spoil dropped: the fight's name, or by hand. A player
     who can't see the source gets only when. */
  function from(s, now) {
    return [s.origin || (s.byHand ? 'Put in by hand' : ''), ago(s.at, now)].filter(Boolean).join(', ');
  }

  /* How many lines wait in a tray. */
  function count(tray) {
    return (tray || []).reduce(function (n, s) { return n + s.lines.length; }, 0);
  }

  /* Outcomes as chips, the one the test landed in lit; a study's lowest is
     a miss, so it lights in the warning colour. */
  function chips(labels, values, hit, miss) {
    return '<div class="crs-tiers">' + labels.map(function (t, i) {
      return '<span class="crs-tier' + (i === hit ? ' is-hit' + (miss && !i ? ' is-miss' : '') : '') + '">' + esc(t) + ' <b>' + esc(values[i]) + '</b></span>';
    }).join('') + '</div>';
  }

  /* A harvest's three tiers, with what each pays. */
  function tiers(l, hit) {
    var ts = l.tiers || [];
    return chips(ts.map(function (t) { return t.label; }), ts.map(function (t) { return t.qty; }), hit);
  }

  /* A study's summary: "Study: 2d10 + Reason · medium test · Magic or
     Alchemy +2", the difficulty in bold. Each part is left out when the
     study has none. */
  function orWords(list) {
    return list.length < 2 ? list.join('') : list.slice(0, -1).join(', ') + ' or ' + list[list.length - 1];
  }
  function studySummary(st) {
    var skills = st.skills && st.skills.length ? orWords(st.skills) + (st.skillBonus ? ' ' + signed(st.skillBonus) : '') : '';
    return 'Study: ' + esc(st.roll) + (st.difficulty ? ' · <b>' + esc(String(st.difficulty).toLowerCase() + ' test') + '</b>' : '') + (skills ? ' · ' + esc(skills) : '');
  }

  /* A line waiting for a study shows the study's test instead of how it is
     taken; the Director, who sees the item, is told the party doesn't. */
  function how(l, hit) {
    var st = l.study;
    if (l.locked && st) {
      return '<div class="crs-how is-study"><span>' + studySummary(st) + (st.once ? ' · one chance' : '') + (l.itemId ? ' · <span class="crp-pill is-warn">Not identified yet</span>' : '') + '</span>' +
        chips(st.tiers || [], st.says || [], hit, true) + (st.tried && st.tried.length ? '<span class="crs-tried">' + esc(st.tried.join(', ')) + ', so not yet</span>' : '') + '</div>';
    }
    if (l.mode !== 'harvest') return '<div class="crs-how">Take as it is</div>';
    return '<div class="crs-how">Harvest: ' + esc(l.roll) + tiers(l, hit) + '</div>';
  }

  function item(l) {
    var qty = l.mode === 'harvest' || !l.qty ? '' : ' × ' + l.qty;
    if (l.locked && !l.itemId) {
      return '<div class="crs-it"><b class="is-unknown">' + esc(l.name) + qty + '</b><span class="cra-fine">' + (l.study && l.study.carried ? 'In ' + esc(l.study.carried) + '’s pack: it stays there' : l.study && l.study.once ? 'One chance: a miss loses it' : 'Study it to learn what it is') + '</span></div>';
    }
    if (l.unseen) return '<div class="crs-it"><b class="is-unseen">' + esc(l.name) + qty + '</b><span class="cra-fine">Whoever takes it gets to see it</span></div>';
    return '<div class="crs-it"><b>' + esc(l.name) + qty + '</b>' + (l.kinds ? '<span class="cra-fine">' + esc(l.kinds) + '</span>' : '') +
      (l.study && l.study.carried ? '<span class="cra-fine">In ' + esc(l.study.carried) + '’s pack: it stays there</span>' : '') +
      (l.identified ? '<span class="cra-fine crs-knew">' + CHECK + esc(l.identified) + '</span>' : '') +
      (l.usedIn && l.usedIn.length ? '<span class="cra-fine">Used in ' + esc(l.usedIn.join(', ')) + '</span>' : '') + '</div>';
  }

  /* One card. o.acts(line) gives a line's buttons, o.fold(line) anything
     unfolded under it, o.head(spoil) the card's own buttons, o.under(spoil)
     anything unfolded under its head, o.hit(line) the tier a harvest landed
     in. */
  function card(s, o) {
    var name = '<b>' + esc(s.source) + (s.copies > 1 ? '<small>(' + s.copy + ' of ' + s.copies + ')</small>' : '') + '</b>';
    return '<div class="crs-spoil" data-spoil="' + esc(s.id) + '"><div class="crs-head">' + name + '<span class="cra-fine">' + esc(from(s, o.now)) + '</span>' +
      (o.head ? o.head(s) : '') + '</div>' + (o.under ? o.under(s) : '') + '<ul class="crs-lines">' + s.lines.map(function (l) {
        var hit = o.hit ? o.hit(l) : -1;
        return '<li data-line="' + l.id + '"><div class="crs-line' + (l.locked && !l.itemId ? ' is-locked' : '') + '">' + item(l) + how(l, hit) + '<div class="crp-acts">' + o.acts(l, s) + '</div></div>' + (o.fold ? o.fold(l, s) : '') + '</li>';
      }).join('') + '</ul></div>';
  }

  /* A roll's terms as rows: the dice's sum, then each signed modifier. */
  function terms(res) {
    return (res.terms || []).map(function (t, i) { return {text: t.text, n: i === 0 || t.n === 0 ? String(t.n) : signed(t.n)}; });
  }

  /* A harvest's test as the server rolled it, unfolded under its line until
     Done: the dice, the terms, the tier it landed in and what reached the
     pack. title heads it ("Harvest: Troll hide"). */
  function result(R, lineId, title) {
    var tier = (R.tiers || [])[R.tier || 0], h = '<div class="crp-fold" aria-live="polite"><h4>' + esc(title) + '</h4><div class="crp-result">' +
      '<div class="crp-dice" aria-label="The dice show ' + esc(R.dice.join(' and ')) + '">' + R.dice.map(function (d) { return '<span class="crp-die">' + d + '</span>'; }).join('') + '</div>' +
      '<ul class="crp-terms">' + terms(R).map(function (t) { return '<li><span>' + esc(t.text) + '</span><span>' + esc(t.n) + '</span></li>'; }).join('') +
      '<li class="is-tot"><span>The test</span><span>' + R.total + '</span></li></ul><div class="crp-outcome"><p class="cra-fine">' + esc(tier ? tier.label : '') +
      (!R.tier && R.qty > 0 ? ': the poorest outcome, which still pays.' : '.') + '</p>';
    if (R.qty > 0) h += '<div class="crp-made">' + CHECK + '<span>' + esc(R.got) + ' went to ' + esc(R.hero) + '’s pack.</span></div>';
    else h += '<div class="crp-made is-warn"><span>That tier pays nothing for this one.</span></div>';
    return h + '</div></div><div class="crp-foot"><p class="cra-fine">' + esc((R.notes || []).filter(function (n) { return n.indexOf('pays nothing') < 0; }).concat(['The line leaves the tray for everyone.']).join(' ')) + '</p>' +
      '<button type="button" class="btn btn-secondary btn-sm" data-act="sdone" data-id="' + esc(String(lineId)) + '">Done</button></div></div>';
  }

  /* A study as the server rolled it, unfolded under its line until Done:
     the dice, the terms, and whether the party knows the item now. */
  function studied(R, lineId) {
    // A result from before the system's tests has no outcome: its tier says
    // what it was.
    var tier = (R.tiers || [])[R.tier || 0], out, top = R.outcome ? R.outcome === 'success_reward' : R.tier === 2;
    // A player's miss with a line from the Director reads as that line,
    // the answer the hero believes, with nothing that says it was wrong.
    var told = !!(R.player && !R.known && !R.lost && R.says);
    var said = R.says ? '<p class="crp-said">“' + esc(R.says) + '”</p>' : '';
    var again = R.retry === 'say' ? 'when the Director says something has changed' : 'after the next respite';
    var what = R.mode === 'harvest' ? 'harvested' : 'taken';
    if (R.known) {
      var uses = R.usedIn || [];
      out = '<div class="crp-made">' + CHECK + '<span>' + esc(R.hero) + ' knows it: ' + esc(R.item) + (R.kinds ? ' (' + esc(R.kinds) + ')' : '') + '.<small>Every player sees it now' +
        (R.mode === 'carried' ? ', and it stays in ' + esc(R.hero) + '’s pack.' : ', and it can be ' + what + '.') + (uses.length ? ' It’s used in ' + esc(uses.join(', ')) + (uses.length === 1 ? ', a recipe the party knows.' : ', recipes the party knows.') :
          top ? ' No recipe the party knows uses it.' : '') + '</small></span></div>' + said;
    } else if (R.lost) {
      out = '<div class="crp-made is-warn">' + EYE + '<span>' + esc(R.hero) + ' can’t make it out, and that was its one chance. The party leaves it behind.<small>Nobody will learn what it was. It leaves the tray for everyone.</small></span></div>' + said;
    } else if (told) {
      out = '<p class="cra-fine">' + esc(R.hero) + ' learns:</p>' + said;
    } else if (R.says) {
      out = said + '<div class="crp-made is-warn">' + EYE + '<span>' + esc(R.hero) + ' can’t be sure. It stays unidentified in the tray.<small>Another hero can still try, and ' + esc(R.hero) + ' can try again ' + again + '.</small></span></div>';
    } else {
      out = '<div class="crp-made is-warn">' + EYE + '<span>' + esc(R.hero) + ' can’t make it out. It stays unidentified.<small>Another hero can still try, and ' + esc(R.hero) + ' can try again ' + again + '.</small></span></div>';
    }
    return '<div class="crp-fold" aria-live="polite"><h4>Study</h4><div class="crp-result">' +
      '<div class="crp-dice" aria-label="The dice show ' + esc(R.dice.join(' and ')) + '">' + R.dice.map(function (d) { return '<span class="crp-die">' + d + '</span>'; }).join('') + '</div>' +
      '<ul class="crp-terms">' + terms(R).map(function (t) { return '<li><span>' + esc(t.text) + '</span><span>' + esc(t.n) + '</span></li>'; }).join('') +
      '<li class="is-tot"><span>The test</span><span>' + R.total + '</span></li></ul><div class="crp-outcome">' + (told ? '' : '<p class="cra-fine">' + esc(R.label || tier || '') + '.</p>') + out + '</div></div>' +
      '<div class="crp-foot"><p class="cra-fine">' + esc((R.notes || []).concat(['Rolled on Chronicle’s server, and listed in the Director’s Taken lately.']).join(' ')) + '</p>' +
      '<button type="button" class="btn btn-secondary btn-sm" data-act="sdone" data-id="' + esc(String(lineId)) + '">Done</button></div></div>';
  }

  /* The server's dice, thrown on screen over fold (a .crp-result): the terms
     and what they did wait until the dice land, and show anyway if the throw
     can't happen. */
  function throwDice(fold, res, name, said) {
    var dice = window.Chronicle && Chronicle.dice;
    if (!fold || !res.dice || !res.dice.length || !dice || typeof dice.roll !== 'function') return;
    var parts = fold.querySelectorAll('.crp-dice, .crp-terms, .crp-outcome'), shown = false;
    function show() { if (shown) return; shown = true; Array.prototype.forEach.call(parts, function (x) { x.style.visibility = ''; }); }
    Array.prototype.forEach.call(parts, function (x) { x.style.visibility = 'hidden'; });
    setTimeout(show, 8000);
    Promise.resolve().then(function () {
      return dice.roll([{label: name, dice: res.dice.map(function (v) { return {sides: res.sides, value: v, crit: 'none'}; })}], {
        from: fold,
        describe: function (g, values) { return name + ': ' + (values || []).join(' and ') + ', ' + (said || res.total + ' project points') + '.'; },
        onSettle: show
      });
    }).then(show, show);
  }

  /* A card drawn for a project, turned over with its deck's own turn. The
     decks scripts and card sheet load on first use; only the version token
     is read from the page, each path is fixed here. The terms wait for the
     face, and show anyway if the turn cannot play. */
  var CARD_ASSETS = {'data-dkd-cards-src': '/static/plugins/decks/js/deck_cards.js', 'data-dkd-card-css': '/static/css/decks_card.css'};
  var cardsLoad = null;
  function asset(attr) {
    var holder = document.querySelector('[' + attr + ']'), v = holder && holder.getAttribute(attr);
    var m = v && /\?v=([A-Za-z0-9._-]{1,80})$/.exec(v);
    return CARD_ASSETS[attr] + (m ? '?v=' + encodeURIComponent(m[1]) : '');
  }
  /* A page can turn the deck's card only where it can load the deck's look:
     Chronicle's own pages carry the asset holder; a copy of this block on
     another host (the Foundry module) has neither, and shows the name. */
  function cardsHere() {
    return !!(window.DeckCards || document.querySelector('[data-dkd-cards-src]'));
  }
  function loadCards() {
    if (window.DeckCards) return Promise.resolve(window.DeckCards);
    if (cardsLoad) return cardsLoad;
    if (!document.querySelector('link[href^="' + CARD_ASSETS['data-dkd-card-css'] + '"]')) {
      var link = document.createElement('link');
      link.rel = 'stylesheet';
      link.href = asset('data-dkd-card-css');
      document.head.appendChild(link);
    }
    cardsLoad = new Promise(function (resolve, reject) {
      var s = document.createElement('script');
      s.src = asset('data-dkd-cards-src');
      s.onload = function () { resolve(window.DeckCards); };
      s.onerror = function () { cardsLoad = null; reject(new Error('cards')); };
      document.head.appendChild(s);
    });
    return cardsLoad;
  }
  function throwCard(fold) {
    var card = fold && fold.querySelector('.crp-drawn [data-dk-card]');
    if (!card) return Promise.resolve();
    var parts = fold.querySelectorAll('.crp-terms, .crp-outcome'), shown = false;
    function show() { if (shown) return; shown = true; Array.prototype.forEach.call(parts, function (x) { x.style.visibility = ''; }); }
    Array.prototype.forEach.call(parts, function (x) { x.style.visibility = 'hidden'; });
    setTimeout(show, 8000);
    return loadCards().then(function (D) { return D && D.turnOver ? D.turnOver(card) : null; }).then(show, function () {
      // No turn could play: show the face as it is, so the card still reads.
      var tpl = fold.querySelector('.crp-drawn template.dk-face-tpl'), wrap = card.querySelector('.dk-faceslot');
      if (tpl && wrap) { wrap.innerHTML = tpl.innerHTML; card.setAttribute('data-state', 'up'); }
      show();
    });
  }

  /* How many lines wait for a study. */
  function locked(tray) {
    return (tray || []).reduce(function (n, s) { return n + s.lines.filter(function (l) { return l.locked; }).length; }, 0);
  }

  return {ago: ago, from: from, studySummary: studySummary, count: count, locked: locked, tiers: tiers, card: card, terms: terms, result: result, studied: studied, throwDice: throwDice, throwCard: throwCard, cardsHere: cardsHere};
})();
