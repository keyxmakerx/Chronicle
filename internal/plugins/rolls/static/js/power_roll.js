/**
 * power_roll.js — Chronicle.powerRoll, the arithmetic of a power roll.
 *
 *   plan(rules, name, value, net)  what to ask the server for: { formula, label }
 *   read(roll, rules)              how a roll in the log reads: { tier, crit, total, what } or null
 *   net(edges, banes)              edges and banes cancel one for one
 *   bendOffers(roll, rules, cards, now)  which fate cards could change this roll
 *   edgePreview(roll, rules)       the tier a bane turned into an edge would give
 *   describe(offer)                the words the offer line says for one card
 *   lowerDie(dice)                 the die a reroll starts on
 *   breakdown(roll, rules)         the sum part by part, and why the tier is what it is
 *   nearMiss(b, rules)             how far a breakdown fell short of the next tier
 *   scale(b, rules)                the tier bar: three bands and where the total sits
 *   sumWords(b, n)                 "8 + 4 + 2 Might + 2 edge", with the first n parts
 *
 * The server rolls the dice and keeps the formula and label; the tier is worked
 * out here from those, so every viewer of the log reads the same one. One net
 * edge or bane is the system's +2 / -2 in the formula. Two or more move the
 * tier a step instead and add nothing. A natural 19 or 20 on the two dice is
 * always the top tier. A critical comes from the server (dice[i].crit); it is
 * never worked out here.
 */
(function () {
  'use strict';

  var W = window;
  W.Chronicle = W.Chronicle || {};

  var PLAIN = 'Power roll';
  var WORDS = { '-2': 'double bane', '-1': 'bane', '1': 'edge', '2': 'double edge' };

  // Net edges: each edge cancels one bane.
  function net(edges, banes) { return (Number(edges) || 0) - (Number(banes) || 0); }

  function clampNet(n) { n = Math.trunc(Number(n) || 0); return n > 2 ? 2 : n < -2 ? -2 : n; }

  // The tier a total falls in, from the system's two breaks (11 and 16).
  function baseTier(total, tiers) {
    return total <= tiers[0] ? 1 : total <= tiers[1] ? 2 : 3;
  }

  // tierOf is the tier of dice that fell as `dice`, for a total and a net edge.
  function tierOf(dice, total, n, tiers) {
    var sum = 0;
    for (var i = 0; i < dice.length; i++) sum += Number(dice[i].value) || 0;
    if (dice.length === 2 && sum >= 19) return 3;
    var t = baseTier(total, tiers);
    if (n >= 2) t += 1;
    else if (n <= -2) t -= 1;
    return t > 3 ? 3 : t < 1 ? 1 : t;
  }

  // plan: the formula the server rolls and the label it keeps. A single edge or
  // bane is added into the bonus; a double one is only named in the label.
  function plan(rules, name, value, n) {
    n = clampNet(n);
    var mod = Math.trunc(Number(value) || 0);
    if (n === 1) mod += rules.edge;
    else if (n === -1) mod += rules.bane;
    var formula = rules.dice + (mod > 0 ? '+' + mod : mod < 0 ? '-' + Math.abs(mod) : '');
    return { formula: formula, label: (name || PLAIN) + (n ? ', ' + WORDS[n] : '') };
  }

  // read: null when the roll is not one of this system's power rolls (the
  // label names a characteristic or "Power roll", on two d10s) or is hidden.
  function read(r, rules) {
    if (!r || r.hidden || !rules || !r.dice || r.dice.length !== 2 || r.total == null) return null;
    if (r.dice[0].sides !== 10 || r.dice[1].sides !== 10) return null;
    var m = /^(.+?)(?:, (double )?(edge|bane))?$/.exec(String(r.label || ''));
    if (!m) return null;
    var known = m[1] === PLAIN;
    for (var i = 0; !known && i < (rules.characteristics || []).length; i++) known = rules.characteristics[i].label === m[1];
    if (!known) return null;
    var n = m[3] ? (m[2] ? 2 : 1) * (m[3] === 'bane' ? -1 : 1) : 0;
    var crit = r.dice.some(function (d) { return d.crit === 'succ'; });
    return { tier: tierOf(r.dice, Number(r.total), n, rules.tiers), crit: crit, total: Number(r.total), what: String(r.label) };
  }

  // headline: "Tier 2 · 14", or "Critical · Tier 3 · 20".
  function headline(p) { return (p.crit ? 'Critical · ' : '') + 'Tier ' + p.tier + ' · ' + p.total; }

  // A card may be played on a roll made in the last ten minutes, the same
  // window the server holds to; the server decides, this only hides an offer
  // that would be refused.
  var BEND_WINDOW_MS = 10 * 60 * 1000;

  // parse: the characteristic (or "Power roll") and net edge a label names.
  function parse(label) {
    var m = /^(.+?)(?:, (double )?(edge|bane))?$/.exec(String(label || ''));
    if (!m) return null;
    return { name: m[1], net: m[3] ? (m[2] ? 2 : 1) * (m[3] === 'bane' ? -1 : 1) : 0 };
  }

  function bonusOf(rules, n) { return n === 1 ? Number(rules.edge) || 0 : n === -1 ? Number(rules.bane) || 0 : 0; }

  function sumOf(dice) {
    var s = 0;
    for (var i = 0; i < dice.length; i++) s += Number(dice[i].value) || 0;
    return s;
  }

  // edgePreview: what a bane turned into an edge would read as, worked the way
  // plan builds a roll, so the offer can name the tier. It is shown before a
  // card is played and never after: the result on screen is the server's.
  function edgePreview(r, rules) {
    var p = r && r.dice && rules ? parse(r.label) : null;
    if (!p || p.net >= 0 || r.modifier == null) return null;
    var next = Math.min(p.net + 2, 2);
    var total = sumOf(r.dice) + Number(r.modifier) - bonusOf(rules, p.net) + bonusOf(rules, next);
    return { net: next, total: total, tier: tierOf(r.dice, total, next, rules.tiers) };
  }

  // bendOffers: the cards (each { deckId, copyId, name, how }) that could change
  // this roll now. A roll that is hidden, not a power roll, already bent or older
  // than the window has none. An edge is only offered against a bane.
  function bendOffers(r, rules, cards, now) {
    var out = [];
    var read_ = read(r, rules);
    if (!read_ || r.bent || !cards) return out;
    var at = Date.parse(r.createdAt);
    if (isFinite(at) && (now == null ? Date.now() : now) - at > BEND_WINDOW_MS) return out;
    var tier = read_.tier;
    cards.forEach(function (c) {
      if (c.how === 'reroll') out.push({ card: c, kind: 'reroll' });
      else if (c.how === 'edge') {
        var pv = edgePreview(r, rules);
        if (pv) out.push({ card: c, kind: 'edge', tier: pv.tier, from: tier, net: parse(r.label).net });
      }
    });
    return out;
  }

  // describe: the offer's own words after the card's name.
  function describe(o) {
    if (o.kind === 'reroll') return 'rerolls a die';
    return (o.net <= -2 ? 'takes the double bane away' : 'turns the bane into an edge') + ' (tier ' + o.tier + ')';
  }

  // lowerDie: the index of the lowest die, the first on a tie; a reroll starts there.
  function lowerDie(dice) {
    var at = 0;
    for (var i = 1; i < dice.length; i++) if ((Number(dice[i].value) || 0) < (Number(dice[at].value) || 0)) at = i;
    return at;
  }

  function stepOf(n) { return n >= 2 ? 1 : n <= -2 ? -1 : 0; }

  // breakdown: a power roll's sum as the reveal and the details show it, or
  // null when the stored numbers don't add up (a roll reported from elsewhere).
  // plan folded a single edge or bane into the bonus, so the characteristic's
  // own number is the bonus less what that edge or bane added. A double edge
  // or bane adds nothing; moved is the tier step it made. top is a natural 19
  // or 20, which is the top tier whatever the bonus.
  function breakdown(r, rules) {
    var rd = read(r, rules);
    if (!rd || r.modifier == null || !isFinite(Number(r.modifier))) return null;
    var mod = Math.trunc(Number(r.modifier)), nat = sumOf(r.dice);
    if (nat + mod !== rd.total) return null;
    var p = parse(r.label), add = bonusOf(rules, p.net), own = mod - add;
    var plain = p.name === PLAIN, parts = [];
    if (!plain || own) parts.push({ value: own, word: plain ? '' : p.name });
    if (add) parts.push({ value: add, word: WORDS[p.net] });
    var base = baseTier(rd.total, rules.tiers), top = r.dice.length === 2 && nat >= 19;
    return {
      dice: r.dice.map(function (d) { return Math.trunc(Number(d.value) || 0); }),
      natural: nat, parts: parts, total: rd.total, tier: rd.tier, base: base, crit: rd.crit,
      net: p.net, top: top, moved: top ? 0 : rd.tier - base
    };
  }

  // nearMiss: { short, tier } when one or two more would have reached a
  // higher tier, else null. The step a double edge or bane makes applies to
  // the higher total too.
  function nearMiss(b, rules) {
    if (!b || b.top || b.tier >= 3 || b.base >= 3) return null;
    var short = rules.tiers[b.base - 1] + 1 - b.total;
    if (short < 1 || short > 2) return null;
    var next = Math.max(1, Math.min(3, b.base + 1 + stepOf(b.net)));
    return next > b.tier ? { short: short, tier: next } : null;
  }

  // scale: the tier bar from the system's breaks. Each band's share is the
  // totals it covers between the lowest and highest the dice alone can make
  // (at least three each, so a band is never a sliver); at is where the total
  // sits, 0 to 1, held inside the bar.
  function scale(b, rules) {
    // read only accepts d10s, so the dice alone make lo to ten times lo.
    var t = rules.tiers, lo = b.dice.length, hi = lo * 10;
    var w = [Math.max(3, t[0] - lo + 1), Math.max(3, t[1] - t[0]), Math.max(3, hi - t[1])];
    var all = w[0] + w[1] + w[2];
    var labels = ['Tier 1 · ' + t[0] + ' or less', 'Tier 2 · ' + (t[0] + 1) + '–' + t[1], 'Tier 3 · ' + (t[1] + 1) + '+'];
    var at = (b.total - lo + 0.5) / all;
    return {
      bands: labels.map(function (l, k) { return { tier: k + 1, label: l, share: w[k] / all }; }),
      at: at < 0.01 ? 0.01 : at > 0.99 ? 0.99 : at
    };
  }

  // signed: "+2", "−1" (a real minus sign).
  function signed(v) { return (v < 0 ? '−' : '+') + Math.abs(v); }

  // partWord: one added part as its chip reads, "+2 Might", "−2 bane", "+3".
  function partWord(p) { return signed(p.value) + (p.word ? ' ' + p.word : ''); }

  // sumWords: the dice and the first n parts, "8 + 4 + 2 Might + 2 edge".
  function sumWords(b, n) {
    var s = b.dice.join(' + ');
    var k = n == null ? b.parts.length : Math.min(n, b.parts.length);
    for (var i = 0; i < k; i++) {
      var v = b.parts[i].value;
      s += (v < 0 ? ' − ' : ' + ') + Math.abs(v) + (b.parts[i].word ? ' ' + b.parts[i].word : '');
    }
    return s;
  }

  W.Chronicle.powerRoll = { breakdown: breakdown, nearMiss: nearMiss, scale: scale, sumWords: sumWords, partWord: partWord, bendOffers: bendOffers, edgePreview: edgePreview, describe: describe, lowerDie: lowerDie, parse: parse, BEND_WINDOW_MS: BEND_WINDOW_MS, net: net, plan: plan, read: read, tierOf: tierOf, headline: headline, WORDS: WORDS, PLAIN: PLAIN };
})();
