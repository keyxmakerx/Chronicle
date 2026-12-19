// ---------- Crit success: Dragon's eye ----------
// The table under the die is a lid: it opens on a vast eye, ember-lit, and the slit pupil narrows on
// the die. The eye holds its look, then closes and is gone.
import { dimmer, glowNumeral, registerCrit, smooth, spray } from '../engine.js';
import { critScene, hump, once, paint, pictures, pool } from './kit.js';

var P = await pictures('grim', ['eye']), EMBER = '#ffb35c';

function fxDragonEye(st, die, fi) {
  var x = critScene(st, die, fi), s = x.s, c = x.c, t = 0, END = 4.7, state = {};
  var dim = dimmer(st, c, 10 * s); x.own.push(dim);
  var eye = paint(x, P.eye, 6.2 * s, 'cover', 0.01, -1), warm = pool(x, '#ff7a2a', 7 * s, true);
  eye.uRad.value = 0.95; eye.uLid.value = 0;
  return { update: function (dt) {
    if (x.done) return false;
    t += dt; eye.uTime.value = t;
    dim.material.opacity = 0.6 * smooth(0, 0.5, t) * (1 - smooth(4.0, 4.7, t));
    eye.uOp.value = smooth(0.2, 0.5, t) * (1 - smooth(4.1, 4.7, t));
    // Opens slowly, half-closes for a heartbeat as it focuses, closes at the end.
    eye.uLid.value = 0.95 * smooth(0.4, 1.4, t) - 0.12 * hump(t, 2.0, 2.15, 2.25, 2.45) - 0.95 * smooth(3.4, 4.0, t);
    eye.uSquint.value = 1.4 * smooth(1.5, 2.0, t);
    eye.uGain.value = 0.85 + 0.45 * hump(t, 1.5, 1.9, 2.6, 3.4) + 0.06 * Math.sin(t * 5.1);
    warm.opacity = 0.18 * eye.uLid.value;
    if (t >= 1.7) once(state, 'lit', function () { glowNumeral(die, fi, EMBER); });
    if (t >= 1.6) once(state, 'embers', function () { st.fx.push(spray(st, { n: x.hd ? 120 : 50, colors: ['#ff9a3c', '#ffcf7a', '#c2410c'], size: s * 0.045, life: [0.9, 1.8], drag: 0.4, g: -0.6, blend: 'add',
      spawn: function (j, r) { var a = r() * 6.28, d = (0.8 + r()) * s; return { p: [c.x + Math.cos(a) * d * 1.4, 0.05, c.z + Math.sin(a) * d * 0.6], v: [0, 0.5 + r() * 0.8, 0], delay: r() * 1.4 }; } })); });
    if (t >= END) { x.end(EMBER); return false; }
    return true;
  } };
}

// The echo: the eye's ember glow wakes under the die and a few embers rise, as if it glanced over.
function fxDragonEyeEcho(st, die, fi) {
  var x = critScene(st, die, fi), s = x.s, c = x.c, t = 0, END = 1.8, state = {};
  var warm = pool(x, '#ff7a2a', 3.4 * s, true);
  return { update: function (dt) {
    if (x.done) return false;
    t += dt; warm.opacity = 0.32 * hump(t, 0, 0.3, 0.9, 1.7);
    if (t >= 0.2) once(state, 'embers', function () { glowNumeral(die, fi, EMBER); st.fx.push(spray(st, { n: x.hd ? 40 : 18, colors: ['#ff9a3c', '#ffcf7a'], size: s * 0.04, life: [0.7, 1.3], drag: 0.4, g: -0.6, blend: 'add',
      spawn: function (j, r) { var a = r() * 6.28, d = (0.6 + r() * 0.6) * s; return { p: [c.x + Math.cos(a) * d, 0.05, c.z + Math.sin(a) * d], v: [0, 0.4 + r() * 0.6, 0], delay: r() * 0.5 }; } })); });
    if (t >= END) { x.end(EMBER); return false; }
    return true;
  } };
}

registerCrit('dragoneye', { name: "Dragon's eye", kind: 'succ', what: 'The table opens on a vast ember-lit eye under the die; its slit pupil narrows on the die, then it closes.',
  fx: fxDragonEye, beat: 1.6, peak: 2.6, echo: fxDragonEyeEcho, echoWhat: 'An ember glow wakes under the die and a few embers rise, as if the eye glanced over.' });
