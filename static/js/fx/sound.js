// sound.js: the sounds effects make (window.FXSound), built from tones and hiss when they are
// needed, so there are no sound files to download. Silent until switched on,
// and a browser only lets it start after a press or a tap.
(function (root) {
  'use strict';
  function Sound() { this.on = false; this.ctx = null; this.last = {}; }
  Sound.prototype._ctx = function () {
    if (!this.ctx) {
      var C = root.AudioContext || root.webkitAudioContext; if (!C) return null;
      this.ctx = new C(); this.out = this.ctx.createGain(); this.out.gain.value = 0.5; this.out.connect(this.ctx.destination);
    }
    if (this.ctx.state === 'suspended') this.ctx.resume();
    return this.ctx;
  };
  // A tone that starts at one pitch, may slide to another, and dies away.
  Sound.prototype.tone = function (hz, secs, gain, o) {
    var c = this.ctx, t = c.currentTime + ((o && o.at) || 0), osc = c.createOscillator(), g = c.createGain();
    osc.type = (o && o.type) || 'sine'; osc.frequency.setValueAtTime(hz, t);
    if (o && o.to) osc.frequency.exponentialRampToValueAtTime(o.to, t + secs);
    g.gain.setValueAtTime(0.0001, t); g.gain.exponentialRampToValueAtTime(gain, t + ((o && o.rise) || 0.004)); g.gain.exponentialRampToValueAtTime(0.0001, t + secs);
    osc.connect(g); g.connect(this.out); osc.start(t); osc.stop(t + secs + 0.02);
  };
  // Hiss through a filter that can sweep: wind, a blow landing, cloth.
  Sound.prototype.hiss = function (secs, gain, o) {
    var c = this.ctx, t = c.currentTime + ((o && o.at) || 0), n = Math.ceil(c.sampleRate * secs), buf = c.createBuffer(1, n, c.sampleRate), d = buf.getChannelData(0);
    for (var i = 0; i < n; i++) d[i] = Math.random() * 2 - 1;
    var s = c.createBufferSource(), f = c.createBiquadFilter(), g = c.createGain(); s.buffer = buf;
    f.type = (o && o.band) ? 'bandpass' : 'lowpass'; f.frequency.setValueAtTime((o && o.hz) || 2000, t);
    if (o && o.to) f.frequency.exponentialRampToValueAtTime(o.to, t + secs);
    g.gain.setValueAtTime(0.0001, t); g.gain.exponentialRampToValueAtTime(gain, t + ((o && o.rise) || 0.005)); g.gain.exponentialRampToValueAtTime(0.0001, t + secs);
    s.connect(f); f.connect(g); g.connect(this.out); s.start(t);
  };
  var MAKE = {
    clink: function (S, k) { var f = 2300 + Math.random() * 1900; S.tone(f, 0.09 + 0.05 * k, 0.07 * k); S.tone(f * 1.52, 0.06, 0.04 * k); },
    hit: function (S, k) { S.tone(120, 0.16, 0.5 * k, { to: 52 }); S.hiss(0.09, 0.3 * k, { hz: 2600, to: 700 }); },
    crit: function (S, k) {
      S.tone(95, 0.5, 0.8 * k, { to: 36 }); S.hiss(0.3, 0.45 * k, { hz: 4200, to: 500 });
      [880, 1320, 1760].forEach(function (f, i) { S.tone(f, 0.55, 0.05 * k, { at: 0.05 + i * 0.045, rise: 0.02 }); });
    },
    mend: function (S, k) { [523.25, 659.25, 783.99, 1046.5].forEach(function (f, i) { S.tone(f, 0.95, 0.07 * k, { at: i * 0.09, rise: 0.05 }); }); },
    whoosh: function (S, k) { S.hiss(0.3, 0.2 * k, { band: true, hz: 500, to: 2600, rise: 0.12 }); },
    gather: function (S, k) { S.hiss(0.42, 0.1 * k, { band: true, hz: 300, to: 1800, rise: 0.3 }); S.tone(220, 0.42, 0.05 * k, { to: 660, rise: 0.3 }); }
  };
  // play(name, strength 0..1, gap): gap is the least time in seconds between
  // two of the same sound, so a pile of coins does not become one long buzz.
  Sound.prototype.play = function (name, k, gap) {
    if (!this.on || !MAKE[name] || !this._ctx()) return false;
    var now = this.ctx.currentTime; if (gap && this.last[name] !== undefined && now - this.last[name] < gap) return false;
    this.last[name] = now; MAKE[name](this, Math.max(0.05, Math.min(1, k === undefined ? 1 : k)));
    return true;
  };
  Sound.NAMES = Object.keys(MAKE);
  root.FXSound = Sound;
})(typeof window !== 'undefined' ? window : globalThis);
