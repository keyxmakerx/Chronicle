// ---------- Crit success: God-light ----------
// Storm smoke rolls in round the die and darkens the table; then it parts, and cold gold light falls
// through the gap onto the die, lifting it a little, with dust turning in the beam.
import { dimmer, glowNumeral, out3, registerCrit, smooth, spray, tintDie } from '../engine.js';
import { critScene, hump, once, paint, pictures, pool } from './kit.js';

var P = await pictures('grim', ['smoke', 'rays']), GOLD = '#f3dfae';

function fxGodlight(st, die, fi) {
  var x = critScene(st, die, fi), s = x.s, c = x.c, t = 0, END = 4.6, state = {};
  var dim = dimmer(st, c, 10 * s); x.own.push(dim);
  var smoke = paint(x, P.smoke, 7.5 * s, 'ink', 0.03, 3), rays = paint(x, P.rays, 7 * s, 'add', 0.02, 2), light = pool(x, '#e8c987', 4 * s, true);
  rays.uFloor.value = 0.16; rays.uTint.value.set(GOLD); rays.uRad.value = 0.9;
  return { update: function (dt) {
    if (x.done) return false;
    t += dt; smoke.uTime.value = rays.uTime.value = t;
    dim.material.opacity = 0.55 * smooth(0, 0.6, t) * (1 - smooth(3.9, 4.6, t));
    // The smoke gathers and turns, then is driven outward and thins.
    smoke.uOp.value = 0.95 * smooth(0.0, 0.7, t) * (1 - smooth(2.2, 3.4, t));
    smoke.uRot.value = 0.25 * t;
    smoke.mesh.scale.setScalar(0.75 + 0.15 * smooth(0, 1.4, t) + 0.6 * out3(Math.max(0, (t - 1.5) / 1.6)));
    rays.uOp.value = 0.85 * smooth(1.45, 2.1, t) * (1 - smooth(3.4, 4.3, t)); rays.uRot.value = -0.06 * t;
    light.opacity = 0.35 * smooth(1.5, 2.0, t) * (1 - smooth(3.4, 4.3, t));
    var lift = hump(t, 1.6, 2.3, 3.2, 3.9);
    x.g.position.set(x.p0.x, x.p0.y + 0.22 * s * lift, x.p0.z);
    tintDie(die, GOLD, 0.3 * lift);
    if (t >= 1.6) once(state, 'motes', function () { st.fx.push(spray(st, { n: x.hd ? 160 : 70, colors: [GOLD, '#c9a86a'], size: s * 0.05, life: [1.4, 2.4], drag: 0.6, g: -0.35, blend: 'add',
      spawn: function (j, r) { var a = r() * 6.28, d = r() * 1.6 * s; return { p: [c.x + Math.cos(a) * d, r() * 2 * s, c.z + Math.sin(a) * d], v: [(r() - 0.5) * 0.3, 0.2 + r() * 0.4, (r() - 0.5) * 0.3], delay: r() * 1.2 }; } })); });
    if (t >= 1.9) once(state, 'lit', function () { glowNumeral(die, fi, GOLD); });
    if (t >= END) { x.end(GOLD); return false; }
    return true;
  } };
}

// The echo: no smoke, only a narrow shaft of the same light falling on the die for a moment.
function fxGodlightEcho(st, die, fi) {
  var x = critScene(st, die, fi), s = x.s, t = 0, END = 1.8, lit = false;
  var rays = paint(x, P.rays, 3.2 * s, 'add', 0.02, 2), light = pool(x, '#e8c987', 2.2 * s, true);
  rays.uFloor.value = 0.16; rays.uTint.value.set(GOLD); rays.uRad.value = 0.85;
  return { update: function (dt) {
    if (x.done) return false;
    t += dt; rays.uTime.value = t;
    var on = hump(t, 0, 0.35, 1.0, 1.7);
    rays.uOp.value = 0.7 * on; light.opacity = 0.3 * on; tintDie(die, GOLD, 0.2 * on);
    if (!lit && t >= 0.3) { lit = true; glowNumeral(die, fi, GOLD); }
    if (t >= END) { x.end(GOLD); return false; }
    return true;
  } };
}

registerCrit('godlight', { name: 'God-light', kind: 'succ', what: 'Storm smoke rolls in round the die, then parts, and cold gold light falls through onto it.',
  fx: fxGodlight, beat: 1.6, peak: 2.6, echo: fxGodlightEcho, echoWhat: 'A narrow shaft of the same gold light falls on the die for a moment.' });
