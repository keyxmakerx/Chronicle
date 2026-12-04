/**
 * Deck effects
 *
 * What a card that acts on a hero tells the page (internal/plugins/decks,
 * "Cards that say what they do"). It is not a widget: it puts one small hook on
 * Chronicle for the decks' own screens and for a game system's sheet, which core
 * cannot edit, to draw marks on its own numbers:
 *
 *   Chronicle.deckEffects.marks(campaignId, heroId)   -> Promise<{plays, truncated}>
 *   Chronicle.deckEffects.undo(campaignId, playId)    -> Promise<{lines, cardBack}>
 *   Chronicle.deckEffects.announce({...})             the short notice with Undo after a play
 *
 * Every play or undo then dispatches `chronicle:deck-effects-changed` on the
 * document with `{heroId}`, so whatever shows a hero's marks reads them again.
 * The server decides who may read marks and who may undo; this file only asks
 * and says what came back. Text from the server reaches the page through the
 * toast helper or textContent, never as markup.
 */
(function () {
  'use strict';

  var C = (window.Chronicle = window.Chronicle || {});

  var CHANGED = 'chronicle:deck-effects-changed';
  var NOTICE_MS = 10000; // long enough to read the lines and reach Undo

  // ---- Pure helpers (unit-tested in test/js/deck_effects.test.mjs) ----

  /** num: a number without a trailing fraction of zeros, as a sheet shows it. */
  function num(n) {
    var x = Math.round(Number(n) * 100) / 100;
    return String(isFinite(x) ? x : n);
  }

  function upperFirst(s) { s = String(s || ''); return s.charAt(0).toUpperCase() + s.slice(1); }

  /** lineText: one effect line of a play's reply, "Stamina 20 → 25" or "Dazed". */
  function lineText(line) {
    if (!line) return '';
    if (line.condition) return upperFirst(line.condition) + (line.already ? ' (already on)' : '');
    if (line.from == null || line.to == null) return line.label || '';
    return (line.label || line.field) + ' ' + num(line.from) + ' → ' + num(line.to);
  }

  /** markText: one effect line of a mark, by how far it moved the number: "+5 Stamina". */
  function markText(line) {
    if (!line) return '';
    if (line.condition) return upperFirst(line.condition) + (line.already ? ' (already on)' : '');
    if (line.from == null || line.to == null) return line.label || '';
    var by = Math.round((Number(line.to) - Number(line.from)) * 100) / 100;
    var name = line.label || line.field;
    if (by === 0) return name + ' unchanged';
    return (by < 0 ? '−' : '+') + num(Math.abs(by)) + ' ' + name;
  }

  /** noticeText: what a play did, led by the card's name when it is known. */
  function noticeText(cardName, lines) {
    var said = (lines || []).map(lineText).filter(Boolean).join(', ');
    if (!said) return '';
    return cardName ? cardName + ': ' + said : said;
  }

  /** undoneText: what an undo gave back, in plain words. */
  function undoneText(res, own) {
    if (res && res.cardBack) return 'Undone. The card is back in ' + (own ? 'your' : 'the hero’s') + ' hand.';
    return 'Undone. The card had moved on, so it stays where it is.';
  }

  /** words: a refusal as a sentence, never a status code. */
  function words(err) {
    var m = err && err.message ? String(err.message) : '';
    if (!m || /^request failed|^status \d|Failed to fetch|NetworkError|Load failed/i.test(m)) return 'That did not go through. Check your connection and try again.';
    m = m.charAt(0).toUpperCase() + m.slice(1);
    return /[.!?]$/.test(m) ? m : m + '.';
  }

  function url(campaignId, tail) {
    return '/campaigns/' + encodeURIComponent(campaignId) + '/decks/effects' + tail;
  }

  // ---- The hook ----

  function changed(heroId) {
    document.dispatchEvent(new CustomEvent(CHANGED, { detail: { heroId: heroId || '' } }));
  }

  /** marks: a hero's plays of cards with effects, newest first, not yet undone. */
  function marks(campaignId, heroId) {
    return C.apiAction(url(campaignId, '?hero=' + encodeURIComponent(heroId)), { method: 'GET' }).then(function (d) {
      return { plays: (d && d.plays) || [], truncated: !!(d && d.truncated) };
    });
  }

  /** undo: takes one play back; the change event follows whatever the answer. */
  function undo(campaignId, playId, heroId) {
    return C.apiAction(url(campaignId, '/' + encodeURIComponent(playId) + '/undo'), { method: 'POST', body: {} }).then(function (d) {
      changed(heroId);
      return { lines: (d && d.lines) || [], cardBack: !!(d && d.cardBack) };
    }, function (e) { changed(heroId); throw e; });
  }

  /**
   * announce: the notice right after a play whose reply carried an effect. The
   * lines and Undo for ten seconds; a failed effect is its sentence as an error
   * with no Undo. opts: campaignId, heroId, cardName, effect (the reply's),
   * own (the player is the hero's own, so the card goes back to "your" hand).
   */
  function announce(opts) {
    var ef = opts && opts.effect;
    if (!ef || !C.notify) return;
    changed(opts.heroId);
    if (ef.failed) { C.notify(ef.failed, 'error'); return; }
    var text = noticeText(opts.cardName, ef.lines);
    if (!text) return;
    var run = ef.id ? function () {
      undo(opts.campaignId, ef.id, opts.heroId).then(function (res) {
        C.notify(undoneText(res, opts.own), 'success');
      }, function (e) { C.notify(words(e), 'error'); });
    } : null;
    C.notify(text, 'success', run ? { duration: NOTICE_MS, undo: run } : { duration: NOTICE_MS });
  }

  C.deckEffects = {
    EVENT: CHANGED, marks: marks, undo: undo, announce: announce, changed: changed,
    lineText: lineText, markText: markText, noticeText: noticeText, undoneText: undoneText, words: words
  };
})();
