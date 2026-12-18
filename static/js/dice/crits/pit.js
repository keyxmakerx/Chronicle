// ---------- Crit fail: Grasping pit ----------
// The table opens into a black pit under the die and bony hands reach up out of it; the die is pulled
// down into the dark, holds there, and is let go as the pit closes over.
import { dimmer, glowNumeral, out3, registerCrit, shadeDie, smooth, spray } from '../engine.js';
import { critScene, hump, once, paint, pictures } from './kit.js';

var P = await pictures('grim', ['pit']), BONE = '#d9cfc0';

function fxPit(st, die, fi) {
  var x = critScene(st, die, fi), s = x.s, c = x.c, t = 0, END = 4.8, state = {};
  var dim = dimmer(st, c, 9 * s); x.own.push(dim);
  var pit = paint(x, P.pit, 5.2 * s, 'cover', 0.008, -1); pit.uRad.value = 0; pit.uOp.value = 1; pit.uGain.value = 0.85;
  return { update: function (dt) {
    if (x.done) return false;
    t += dt; pit.uTime.value = t;
    dim.material.opacity = 0.5 * smooth(0, 0.5, t) * (1 - smooth(4.1, 4.8, t));
    pit.uRad.value = 0.96 * out3(Math.max(0, Math.min(1, (t - 0.25) / 1.0))) * (1 - smooth(3.2, 4.1, t));
    pit.uRot.value = 0.04 * Math.sin(t * 0.9);
    // Dragged under: smaller and darker, with a small tug as the hands close, then let go.
    var under = hump(t, 1.0, 2.0, 3.0, 3.9), tug = 0.04 * Math.sin(t * 9) * hump(t, 1.2, 1.5, 2.2, 2.6);
    x.g.scale.setScalar(1 - 0.24 * under + tug); x.g.position.set(x.p0.x, x.p0.y - 0.45 * s * under, x.p0.z);
    shadeDie(die, 1 - 0.55 * under);
    if (t >= 0.3) once(state, 'dust', function () { st.fx.push(spray(st, { n: x.hd ? 160 : 70, colors: ['#5a5348', '#3a352e', '#8a8070'], size: s * 0.06, life: [0.6, 1.2], drag: 0.5, g: 1.2, blend: 'normal',
      spawn: function (j, r) { var a = r() * 6.28, d = (1.6 + r() * 0.8) * s; return { p: [c.x + Math.cos(a) * d, 0.05, c.z + Math.sin(a) * d], v: [Math.cos(a) * 1.2, 0.8 + r(), Math.sin(a) * 1.2], delay: r() * 0.6 }; } })); });
    if (t >= 3.9) once(state, 'lit', function () { glowNumeral(die, fi, BONE); });
    if (t >= END) { x.end(BONE); return false; }
    return true;
  } };
}

// The echo: a small dark hole opens under the die, tugs it down a little, and closes.
function fxPitEcho(st, die, fi) {
  var x = critScene(st, die, fi), s = x.s, t = 0, END = 2.0, lit = false;
  var pit = paint(x, P.pit, 2.4 * s, 'cover', 0.008, -1); pit.uRad.value = 0; pit.uOp.value = 1; pit.uGain.value = 0.7;
  return { update: function (dt) {
    if (x.done) return false;
    t += dt; pit.uTime.value = t;
    pit.uRad.value = 0.9 * out3(Math.min(1, t / 0.5)) * (1 - smooth(1.2, 1.8, t));
    var under = hump(t, 0.3, 0.8, 1.1, 1.6);
    x.g.position.set(x.p0.x, x.p0.y - 0.15 * s * under, x.p0.z); shadeDie(die, 1 - 0.35 * under);
    if (!lit && t >= 1.5) { lit = true; glowNumeral(die, fi, BONE); }
    if (t >= END) { x.end(BONE); return false; }
    return true;
  } };
}

registerCrit('pit', { name: 'Grasping pit', kind: 'fail', what: 'The table opens into a pit of bony hands that drag the die down into the dark, then let it go.',
  fx: fxPit, beat: 1.5, peak: 3.0, echo: fxPitEcho, echoWhat: 'A small dark hole opens under the die, tugs it down a little, and closes.' });
