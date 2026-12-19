// ---------- Crit fail: Rot ----------
// Black rot creeps out from under the die like roots, the die greys and sickens, spores drift up.
// Then the rot draws back into the die and the die is itself again, its number a sickly green.
import { dimmer, glowNumeral, registerCrit, shadeDie, smooth, spray, tintDie } from '../engine.js';
import { critScene, hump, once, paint, pictures, pool } from './kit.js';

var P = await pictures('grim', ['rot']), SICK = '#b8c46a';

function fxRot(st, die, fi) {
  var x = critScene(st, die, fi), s = x.s, c = x.c, t = 0, END = 4.6, state = {};
  var dim = dimmer(st, c, 9 * s); x.own.push(dim);
  var rot = paint(x, P.rot, 7.5 * s, 'dark', 0.015, 1); rot.uRev.value = 0; rot.uRad.value = 0.95; rot.uOp.value = 1;
  var sick = pool(x, '#6f7f2a', 3.2 * s, true);
  return { update: function (dt) {
    if (x.done) return false;
    t += dt; rot.uTime.value = t;
    dim.material.opacity = 0.45 * smooth(0, 0.6, t) * (1 - smooth(3.9, 4.6, t));
    rot.uRev.value = 1.15 * smooth(0.2, 2.2, t) * (1 - smooth(3.0, 4.2, t));
    var sicken = hump(t, 0.6, 1.8, 3.0, 4.0);
    shadeDie(die, 1 - 0.45 * sicken); tintDie(die, '#7d8a2e', 0.22 * sicken); sick.opacity = 0.14 * sicken;
    if (t >= 1.0) once(state, 'spores', function () { st.fx.push(spray(st, { n: x.hd ? 140 : 60, colors: ['#a3b14a', '#6b7a2a', '#cfd68a'], size: s * 0.04, life: [1.5, 2.6], drag: 0.8, g: -0.15, blend: 'normal',
      spawn: function (j, r) { var a = r() * 6.28, d = r() * 2.2 * s; return { p: [c.x + Math.cos(a) * d, 0.05 + r() * 0.4 * s, c.z + Math.sin(a) * d], v: [(r() - 0.5) * 0.25, 0.15 + r() * 0.3, (r() - 0.5) * 0.25], delay: r() * 1.6 }; } })); });
    if (t >= 2.0) once(state, 'lit', function () { glowNumeral(die, fi, SICK); });
    if (t >= END) { x.end(SICK); return false; }
    return true;
  } };
}

// The echo: a little rot reaches out from under the die and draws back; the die greys for a moment.
function fxRotEcho(st, die, fi) {
  var x = critScene(st, die, fi), s = x.s, t = 0, END = 2.2, lit = false;
  var rot = paint(x, P.rot, 3.4 * s, 'dark', 0.015, 1); rot.uRev.value = 0; rot.uRad.value = 0.95; rot.uOp.value = 0.9;
  return { update: function (dt) {
    if (x.done) return false;
    t += dt; rot.uTime.value = t;
    rot.uRev.value = 1.1 * smooth(0, 0.9, t) * (1 - smooth(1.3, 2.1, t));
    var sicken = hump(t, 0.2, 0.8, 1.3, 2.0);
    shadeDie(die, 1 - 0.3 * sicken); tintDie(die, '#7d8a2e', 0.15 * sicken);
    if (!lit && t >= 0.8) { lit = true; glowNumeral(die, fi, SICK); }
    if (t >= END) { x.end(SICK); return false; }
    return true;
  } };
}

registerCrit('rot', { name: 'Rot', kind: 'fail', what: 'Black rot creeps out from under the die like roots and sickens it, then draws back.',
  fx: fxRot, beat: 1.8, peak: 3.0, echo: fxRotEcho, echoWhat: 'A little rot reaches out from under the die and draws back, and the die greys for a moment.' });
