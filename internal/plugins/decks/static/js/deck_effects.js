/**
 * Deck effects
 *
 * What a card that acts on a hero tells the page. A card's effect is a
 * Homebrew rule, so what a play changed and its Undo belong to the Workshop's
 * runs (internal/plugins/homebrew, "Undo"); this file only reads that list for
 * one hero and says it. It is not a widget: it puts one small hook on Chronicle
 * for the decks' own screens and for a game system's sheet, which core cannot
 * edit, to draw marks on its own numbers:
 *
 *   Chronicle.deckEffects.marks(campaignId, heroId)   -> Promise<{plays, truncated}>
 *   Chronicle.deckEffects.undo(campaignId, playId, heroId?) -> Promise<{lines}>
 *   Chronicle.deckEffects.announce({...})             the short notice with Undo after a play
 *
 * Every play or undo then dispatches `chronicle:deck-effects-changed` on the
 * document with `{heroId}`, so whatever shows a hero's marks reads them again.
 * The server decides who may read the list and who may undo; this file only asks
 * and says what came back. Text from the server reaches the page through the
 * toast helper or textContent, never as markup.
 */
(function () {
  'use strict';

  var C = (window.Chronicle = window.Chronicle || {});

  var CHANGED = 'chronicle:deck-effects-changed';
  var NOTICE_MS = 10000; // long enough to read the lines and reach Undo
  // A rule runs a moment after the play's own answer, so the notice reads the
  // list again after this wait.
  var SETTLE_MS = 1000;
  var RECENT_MS = 30000; // with no earlier read to compare to, a change this new is the play's

  // ---- Pure helpers (unit-tested in test/js/deck_effects.test.mjs) ----

  /** lineText: one line of a change as the server wrote it ("Tam's Stamina 17 → 20"). */
  function lineText(line) { return typeof line === 'string' ? line : ''; }

  /** markText: a change's line in a list; the same words the notice uses. */
  function markText(line) { return lineText(line); }

  /** noticeText: what a play did, led by the card's name when it is known. */
  function noticeText(cardName, lines) {
    var said = (lines || []).map(lineText).filter(Boolean).join(', ');
    if (!said) return '';
    return cardName ? cardName + ': ' + said : said;
  }

  /** undoneText: what an undo gave back, in plain words. The card itself stays where it is. */
  function undoneText() { return 'Undone. The card stays where it is.'; }

  /** words: a refusal as a sentence, never a status code. */
  function words(err) {
    var m = err && err.message ? String(err.message) : '';
    if (!m || /^request failed|^status \d|Failed to fetch|NetworkError|Load failed/i.test(m)) return 'That did not go through. Check your connection and try again.';
    m = m.charAt(0).toUpperCase() + m.slice(1);
    return /[.!?]$/.test(m) ? m : m + '.';
  }

  /** cardOf: the card's name out of a change's source ("card: Tonic"); the whole text otherwise. */
  function cardOf(source) { return String(source || '').replace(/^card:\s*/i, ''); }

  function listUrl(campaignId, heroId) {
    return '/campaigns/' + encodeURIComponent(campaignId) + '/homebrew/sheet-changes?hero=' + encodeURIComponent(heroId);
  }
  function undoUrl(campaignId, runId) {
    return '/campaigns/' + encodeURIComponent(campaignId) + '/homebrew/runs/' + encodeURIComponent(runId) + '/undo';
  }

  // ---- The hook ----

  var known = {}; // heroId -> ids already read, so a new one is the play's

  function changed(heroId) {
    document.dispatchEvent(new CustomEvent(CHANGED, { detail: { heroId: heroId || '' } }));
  }

  /** marks: a hero's recent undoable changes, newest first; a card's are the ones whose source says so. */
  function marks(campaignId, heroId) {
    return C.apiAction(listUrl(campaignId, heroId), { method: 'GET' }).then(function (d) {
      var plays = ((d && d.changes) || []).map(function (c) {
        return { id: c.id, lines: c.lines || [], cardName: cardOf(c.source), canUndo: !!c.canUndo, at: c.at };
      });
      known[heroId] = plays.map(function (p) { return p.id; });
      return { plays: plays, truncated: !!(d && d.truncated) };
    });
  }

  /** undo: takes one change back; the change event follows whatever the answer. */
  function undo(campaignId, playId, heroId) {
    return C.apiAction(undoUrl(campaignId, playId), { method: 'POST', body: {} }).then(function (d) {
      changed(heroId);
      return { lines: (d && d.lines) || [] };
    }, function (e) { changed(heroId); throw e; });
  }

  /**
   * announce: the notice after a card is played. The rule's change lands a
   * moment later, so it reads the hero's list once more and says the change
   * that was not there before, with Undo for ten seconds. opts: campaignId,
   * heroId, cardName.
   */
  function announce(opts) {
    if (!opts || !C.notify || !opts.heroId) return;
    var before = known[opts.heroId];
    setTimeout(function () {
      marks(opts.campaignId, opts.heroId).then(function (d) {
        changed(opts.heroId);
        var now = Date.now();
        var fresh = d.plays.filter(function (p) {
          if (before) return before.indexOf(p.id) < 0;
          return now - Date.parse(p.at) < RECENT_MS;
        });
        fresh.forEach(function (p) {
          var text = noticeText(opts.cardName || p.cardName, p.lines);
          if (!text) return;
          var run = p.canUndo ? function () {
            undo(opts.campaignId, p.id, opts.heroId).then(function () {
              C.notify(undoneText(), 'success');
            }, function (e) { C.notify(words(e), 'error'); });
          } : null;
          C.notify(text, 'success', run ? { duration: NOTICE_MS, undo: run } : { duration: NOTICE_MS });
        });
      }, function () { /* a list that cannot be read says nothing; the sheet's numbers stay true */ });
    }, SETTLE_MS);
  }

  C.deckEffects = {
    EVENT: CHANGED, marks: marks, undo: undo, announce: announce, changed: changed,
    lineText: lineText, markText: markText, noticeText: noticeText, undoneText: undoneText, words: words, cardOf: cardOf
  };
})();
