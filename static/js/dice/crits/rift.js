// ---------- Crit fail: Rift ----------
// The die lands hard enough to split the ground: cracks race out from under it, glowing blood-red
// from far below, the die shudders, and the heat slowly dies out of the cracks.
import { dimmer, glowNumeral, out3, registerCrit, smooth, spray, wave } from '../engine.js';
import { critScene, once, paint, pictures, pool } from './kit.js';

var P = await pictures('grim', ['cracks']), BLOOD = '#e0412a';

function fxRift(st, die, fi) {
  var x = critScene(st, die, fi), s = x.s, c = x.c, t = 0, END = 4.6, state = {}, rnd = x.rnd;
  var dim = dimmer(st, c, 9 * s); x.own.push(dim);
  var cr = paint(x, P.cracks, 7 * s, 'add', 0.015, 1); cr.uFloor.value = 0.2; cr.uRev.value = 0; cr.uRad.value = 0.95; cr.uOp.value = 1; cr.uTint.value.set('#ff5a3a');
  var glow = pool(x, '#a3160f', 4 * s, true);
  return { update: function (dt) {
    if (x.done) return false;
    t += dt; cr.uTime.value = t;
    dim.material.opacity = 0.55 * smooth(0, 0.4, t) * (1 - smooth(3.9, 4.6, t));
    cr.uRev.value = 1.2 * out3(Math.max(0, Math.min(1, (t - 0.3) / 0.7)));
    // The heat breathes slowly, then dies.
    cr.uGain.value = (1.1 + 0.25 * Math.sin(t * 2.2)) * (1 - smooth(2.8, 4.3, t));
    glow.opacity = 0.3 * smooth(0.3, 0.9, t) * (1 - smooth(2.8, 4.3, t));
    var shake = 0.05 * s * (1 - smooth(0.3, 1.2, t)) * smooth(0.25, 0.32, t);
    x.g.position.set(x.p0.x + (rnd() - 0.5) * shake, x.p0.y, x.p0.z + (rnd() - 0.5) * shake);
    if (t >= 0.3) once(state, 'burst', function () {
      st.fx.push(wave(st, { x: c.x, z: c.z }, '#6b2a1a', s * 0.6, s * 3.6, 0.8));
      st.fx.push(spray(st, { n: x.hd ? 180 : 70, colors: ['#4a3f36', '#2a241f', '#ff6a2a'], size: s * 0.055, life: [0.6, 1.3], drag: 0.4, g: 2.2, blend: 'normal',
        spawn: function (j, r) { var a = r() * 6.28, sp = 1 + r() * 3; return { p: [c.x + Math.cos(a) * s * 0.9, 0.1, c.z + Math.sin(a) * s * 0.9], v: [Math.cos(a) * sp, 1.5 + r() * 2, Math.sin(a) * sp], delay: r() * 0.15 }; } })); });
    if (t >= 1.1) once(state, 'lit', function () { glowNumeral(die, fi, BLOOD); });
    if (t >= END) { x.end(BLOOD); return false; }
    return true;
  } };
}

// The echo: a few short cracks split out from under the die, glow red and cool.
function fxRiftEcho(st, die, fi) {
  var x = critScene(st, die, fi), s = x.s, t = 0, END = 2.0, lit = false;
  var cr = paint(x, P.cracks, 3.2 * s, 'add', 0.015, 1); cr.uFloor.value = 0.2; cr.uRev.value = 0; cr.uRad.value = 0.9; cr.uOp.value = 1; cr.uTint.value.set('#ff5a3a'); cr.uRot.value = 1.3;
  return { update: function (dt) {
    if (x.done) return false;
    t += dt; cr.uTime.value = t;
    cr.uRev.value = 1.1 * out3(Math.min(1, t / 0.45)); cr.uGain.value = 0.9 * (1 - smooth(1.0, 1.9, t));
    if (!lit && t >= 0.3) { lit = true; glowNumeral(die, fi, BLOOD); }
    if (t >= END) { x.end(BLOOD); return false; }
    return true;
  } };
}

registerCrit('rift', { name: 'Rift', kind: 'fail', what: 'The ground splits under the die, glowing blood-red from below, and the heat slowly dies.',
  fx: fxRift, beat: 0.4, peak: 1.6, echo: fxRiftEcho, echoWhat: 'A few short cracks split out from under the die, glow red and cool.' });
