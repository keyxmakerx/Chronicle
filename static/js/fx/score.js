// score.js: when things happen (window.FXScore, FXPlayer, FXCues). A score is an effect written as a list of
// notes, each saying what to do, when, and for how long. A player runs scores
// on a clock that a note can hold still for an instant, which is what gives a
// heavy blow its weight. Cues are the rules that pick a score when something
// happens in the game. No drawing and no DOM here, so all of it runs in tests.
(function (root) {
  'use strict';

  // notes: [{ at: seconds, for: seconds (0 or absent: a single moment), do: 'name', ... }]
  function Score(notes) {
    this.notes = (notes || []).map(function (n) { return n; }).sort(function (a, b) { return a.at - b.at; });
    this.length = this.notes.reduce(function (m, n) { return Math.max(m, n.at + (n.for || 0)); }, 0);
  }

  function Player() { this.clock = 0; this.held = 0; this.runs = []; this.fire = null; }
  // Starts a score now. about: whatever the notes need to know (who cast it, at whom, how much).
  Player.prototype.play = function (score, about) {
    var run = { score: score, start: this.clock, about: about || {}, next: 0, ended: {} };
    this.runs.push(run); return run;
  };
  // Moves the clock on by dt and returns the notes sounding now, each with
  // how far through it is (k, 0 to 1) and its age in seconds. Every long note
  // is returned one last time at k = 1, even if a slow frame stepped clean
  // over it, so what it leaves behind is never skipped. A note that is
  // a single moment is handed to player.fire(note, run) once, in order. A
  // 'hold' note stops this clock for its length; the caller's own clock, and
  // so a shake or a sound, carries on.
  Player.prototype.step = function (dt) {
    var self = this, now = [];
    if (this.held > 0) { var h = Math.min(this.held, dt); this.held -= h; dt -= h; }
    this.clock += dt;
    this.runs = this.runs.filter(function (run) {
      var t = self.clock - run.start, N = run.score.notes;
      while (run.next < N.length && N[run.next].at <= t) {
        var n = N[run.next++];
        if (n.do === 'hold') self.held += n.for || 0;
        else if (!n.for && self.fire) self.fire(n, run);
      }
      for (var i = 0; i < run.next; i++) {
        var m = N[i]; if (!m.for || m.do === 'hold') continue;
        var age = t - m.at;
        if (age < m.for) now.push({ note: m, run: run, age: age, k: age / m.for });
        else if (!run.ended[i]) { run.ended[i] = true; now.push({ note: m, run: run, age: m.for, k: 1 }); }
      }
      return t <= run.score.length || run.next < N.length;
    });
    return now;
  };
  Player.prototype.busy = function () { return this.runs.length > 0; };

  // rules: [{ when: 'damage', if: { crit: true, amount: { min: 10 } }, play: 'smite' }]
  // The first rule that fits wins, so the particular goes above the general.
  function Cues(rules) { this.rules = rules || []; }
  function fits(want, have) {
    if (want && typeof want === 'object') return (want.min === undefined || have >= want.min) && (want.max === undefined || have <= want.max);
    return want === have;
  }
  Cues.prototype.match = function (event) {
    for (var i = 0; i < this.rules.length; i++) {
      var r = this.rules[i], ok = r.when === event.type;
      if (ok && r.if) for (var k in r.if) if (!fits(r.if[k], event[k])) { ok = false; break; }
      if (ok) return r;
    }
    return null;
  };

  root.FXScore = Score; root.FXPlayer = Player; root.FXCues = Cues;
})(typeof window !== 'undefined' ? window : globalThis);
