// Advantage: the two dice square up, the higher one charges and knocks the lower one across the table, then wears the laurel. Not a crit:
// the engine plays it on a roll whose kept d20 beat the other (o.duel in engine.js), so it is on no picker's list.
import { registerCrit } from '../engine.js';
import { stage, rnd, T, smooth, out3, spray, spriteTex, tintDie, shadeDie, hump, clamp01, backOut, addMat, glowSprite, shade, decal, glowNumeral, at } from './stage3d.js';
import { PIC, cloud } from './fx3d.js';
import { V, body, canvasTex, loft } from './bodies.js';
var E0 = 1.75;
// Where the loser comes to rest: along the blow, bent if need be to stay on the table and miss every other die. Null when some die
// stands in the way, and then the duel is not played.
export function lane(st, A, B) {
  var s = A.size, a = A.group.position.clone().setY(0), b = B.group.position.clone().setY(0), dir = b.clone().sub(a).normalize(), hw = st.hw - 1.5 * s, hh = st.hh - 1.5 * s;
  var others = st.dice.filter(function (d) { return d !== A && d !== B; }).map(function (d) { return d.group.position; });
  function clear(p, q) { for (var u = 0; u <= 1; u += .1) if (others.some(function (o) { return Math.hypot(p.x + (q.x - p.x) * u - o.x, p.z + (q.z - p.z) * u - o.z) < 2.1 * s; })) return false; return true; }
  if (!clear(a.clone().addScaledVector(dir, -s), b)) return null;
  for (var L = 3.6; L > 1.7; L -= .6) for (var i = 0; i < 40; i++) {
    var an = (i % 2 ? 1 : -1) * Math.ceil(i / 2) * .08, p = b.clone().addScaledVector(dir.clone().applyAxisAngle(V(0, 1, 0), an), L * s);
    if (Math.abs(p.x) < hw && Math.abs(p.z) < hh && clear(b, p)) return p;
  }
  return null;
}
var duel = stage({ reach: 60, title: 'ADVANTAGE', sub: 'THE HIGHER DIE STANDS', color: '#ffd98a', ink: '#fff2c4', key: '#ffe2b0', e0: E0, slow: .3, dark: .75, life: 9.6, build: function (x) {
  var s = x.s, A = x.die, B = x.how.loser, a0 = A.group.position.clone(), b0 = B.group.position.clone(), qb = B.group.quaternion.clone(), dir = b0.clone().sub(a0).setY(0), D = dir.length(); dir.normalize(); var side = V(0, 1, 0).cross(dir).normalize(), c = x.c;
  // Where the loser ends (lane, below).
  var end = lane(x.st, A, B);
  var hitAt = b0.clone().addScaledVector(dir, -1.78 * s), fly = end.clone().sub(b0), fd = fly.clone().normalize(), roll = V(0, 1, 0).cross(fd).normalize();
  // The laurel: two boughs of gold leaves that close round the winner.
  var gold = new T.MeshStandardMaterial({ color: '#e4b04a', metalness: .92, roughness: .28, envMapIntensity: 1.6, side: T.DoubleSide, emissive: '#5a3200', emissiveIntensity: .25 }), lg = loft([[0, .02, .02, 0], [.12, .10, .035, .02], [.32, .145, .045, .05], [.55, .08, .03, .06], [.72, .005, .005, .04]], 10), NL = 44, lv = x.add(new T.InstancedMesh(lg, gold, NL)); lv.castShadow = lv.receiveShadow = true; lv.frustumCulled = false; var st = [-1, 1].map(function () { return x.add(body(40, 8, gold)); }), berry = x.add(new T.InstancedMesh(new T.SphereGeometry(.07, 10, 8), new T.MeshStandardMaterial({ color: '#b01c1c', roughness: .25, metalness: .2 }), 14)); berry.castShadow = true; berry.frustumCulled = false;
  var ringR = 1.62 * s, back = Math.PI / 2, M = new T.Matrix4(), Q = new T.Quaternion(), S = V(1, 1, 1);
  var sh = x.add(shade(10 * s)), gl = x.add(decal(spriteTex(T), 7 * s, true)); gl.material.color.set('#ffa838');
  var mid = hitAt.clone().lerp(b0, .5);
  var fla = x.add(new T.PointLight('#fff0d0', 0, 10 * s, 1.1)), wa = x.add(new T.PointLight('#ffb24a', 0, 6 * s, 1.2)), wb = x.add(new T.PointLight('#6a8cff', 0, 6 * s, 1.2));
  var skid = cloud(x.st, { n: 24, tex: PIC.mist, color: '#6e675e', center: .5, drag: 1.6, g: .15 * s, fade: .3, op: .30, spawn: function (i) { var u = rnd(), p = b0.clone().addScaledVector(fly, u * .9); return { p: [p.x, .15 * s, p.z], v: [(rnd() - .5) * s, .4 * s, (rnd() - .5) * s], size: (.6 + rnd() * .5) * s, grow: 1.6, life: .8 + rnd() * .6, delay: E0 + .05 + u * .7, spin: rnd() - .5, f0: rnd() * 16, rate: 0 }; } }); x.drop(function () { skid.drop(); });
  function sparks(P, n, v0, cols) { x.fx(spray(x.st, { n: n, colors: cols || ['#ffffff', '#ffe6a0', '#ffb040'], size: s * .08, life: [.3, 1.1], drag: 1.2, g: 13, blend: 'add', spawn: function (j, r) { var q = r() * 6.283, v = (1.5 + r() * 6) * s * v0; return { p: [P.x, P.y, P.z], v: [Math.cos(q) * v + dir.x * 2 * s, (1 + r() * 4.5) * s * v0, Math.sin(q) * v + dir.z * 2 * s] }; } })); }
  return function (x) {
    var e = x.e, t = x.t, d = A.group, tr = hump(t, .3, .8, E0 - .35, E0 - .15), wind = smooth(E0 - .75, E0 - .2, t), dash = clamp01((t - (E0 - .16)) / .16), home = smooth(.55, 1.5, e);
    // Winner: rises on a corner, draws back, charges.
    var P = a0.clone().addScaledVector(dir, -1.0 * s * wind); P.lerp(hitAt, dash * dash); if (e > 0) P.copy(hitAt).addScaledVector(dir, .22 * s * out3(clamp01(e / .1)) * (1 - smooth(.12, .5, e))).lerp(a0, home); P.y = x.rest + .10 * s * tr * Math.abs(Math.sin(t * 13)) + .25 * s * hump(e, .55, .8, 1.2, 1.5) + .22 * s * wind * (1 - dash); d.position.copy(P);
    d.quaternion.copy(x.q0).premultiply(new T.Quaternion().setFromAxisAngle(side, -.42 * wind * (1 - dash) + .30 * hump(e, -.1, 0, .1, .5) + .05 * tr * Math.sin(t * 21)));
    // Loser: shakes, then takes the blow, tumbling end over end and hopping to a stop.
    var u = out3(clamp01(e / 1.15)), hop = e < 0 ? 0 : e < .42 ? Math.sin(e / .42 * 3.1416) * 1.35 : e < .74 ? Math.sin((e - .42) / .32 * 3.1416) * .5 : e < .94 ? Math.sin((e - .74) / .2 * 3.1416) * .16 : 0, g = B.group; g.position.copy(b0).addScaledVector(fly, u); g.position.y = b0.y + hop * s + .04 * s * tr * Math.abs(Math.sin(t * 17 + 1)); g.position.addScaledVector(side, .03 * s * Math.sin(t * 40) * smooth(.8, E0, t) * (e < 0 ? 1 : 0));
    g.quaternion.copy(qb).premultiply(new T.Quaternion().setFromAxisAngle(roll, 6.283 * 2 * u)).premultiply(new T.Quaternion().setFromAxisAngle(V(0, 1, 0), 1.1 * u));
    var low = smooth(.2, 1.3, e) * x.k; shadeDie(B, 1 - .68 * low); if (e > 0) x.once('hit', function () { var m = hitAt.clone().lerp(b0, .5); m.y = x.rest + .3 * s; sparks(m, 260, 1.15); }); if (e > .42) x.once('h2', function () { sparks(V(g.position.x, .1 * s, g.position.z), 40, .45, ['#a8b8d8', '#ffffff']); }); if (e > 1.2) x.once('gn', function () { glowNumeral(B, faceUp(B), '#8a93a8', .35); });
    fla.position.set(mid.x, 1.6 * s, mid.z); fla.intensity = 26 * hump(e, 0, .03, .06, .45); skid.step(x.dt, 1, false);
    // Laurel, leaf by leaf, from the foot up both sides.
    var gr = smooth(1.5, 3.1, e), kk = x.k, ce = V(a0.x, .16 * s, a0.z), pt = function (sd, w) { var a = back + sd * (.10 + 2.62 * w); return V(ce.x + Math.cos(a) * ringR, ce.y + .10 * s * Math.sin(w * 3.14), ce.z + Math.sin(a) * ringR); };
    st.forEach(function (m, i) { var sd = i ? 1 : -1; m.visible = gr > .001; m.set(function (w) { return pt(sd, w * gr); }, function (w) { return s * kk * (.055 - .035 * w); }); });
    for (var i = 0; i < NL; i++) { var sd = i % 2 ? 1 : -1, q = Math.floor(i / 2), w = .06 + .94 * Math.floor(q / 2) / (NL / 4 - 1), io = q % 2 ? 1 : -1, o = backOut(clamp01((gr * 1.12 - w) * 7)), p = pt(sd, w), p2 = pt(sd, w + .02), ta = p2.sub(p).normalize(), an = Math.atan2(-ta.z, ta.x) + io * .55; Q.setFromEuler(new T.Euler(.35 * io, an, .22, 'YXZ')); S.setScalar(Math.max(.0001, s * 1.0 * o * kk * (1.08 - .3 * w))); M.compose(p, Q, S); lv.setMatrixAt(i, M); } lv.instanceMatrix.needsUpdate = true;
    for (i = 0; i < 14; i++) { var w1 = .1 + .85 * Math.floor(i / 2) / 6, o1 = backOut(clamp01((gr * 1.1 - w1) * 6)), p1 = pt(i % 2 ? 1 : -1, w1); p1.y += .07 * s; M.compose(p1, Q.identity(), S.setScalar(Math.max(.0001, s * o1 * kk))); berry.setMatrixAt(i, M); } berry.instanceMatrix.needsUpdate = true;
    if (e > 1.5) x.once('n', function () { glowNumeral(A, x.fi, '#fff0b8', 1); }); sh.position.set(a0.x, .003, a0.z); gl.position.set(a0.x, .006, a0.z); sh.material.opacity = .6 * x.night; gl.material.opacity = .07 * x.k * smooth(1.2, 2.6, e);
    wa.position.set(d.position.x, 1.8 * s, d.position.z + .4 * s); wa.intensity = x.k * (8 * smooth(.3, 1, t) + 6 * gr); wb.position.set(g.position.x, 1.9 * s, g.position.z); wb.intensity = 9 * x.k * smooth(.3, 1, t) * (1 - .7 * low); tintDie(A, '#ffb040', x.k * (.12 * smooth(.3, 1, t) + .25 * wind * (e < 0 ? 1 : 0)));
    x.key.position.set(a0.x - 2 * s, 5 * s, a0.z - 3.4 * s); x.key.intensity = 60 * x.night;
    if (t >= x.LIFE - .05) shadeDie(B, .5);
  };
} });
function faceUp(d) { var b = -9, f = 0; d.faces.forEach(function (q, i) { var n = V(q.f.c.x, q.f.c.y, q.f.c.z).normalize().applyQuaternion(d.group.quaternion).y; if (n > b) { b = n; f = i; } }); return f; }
registerCrit('duel', { name: 'Advantage', kind: 'duel', what: 'The higher die knocks the lower one across the table and takes the laurel.', beat: E0,
  fx: function (st, die, fi, th, o) { return lane(st, die, o.loser) ? duel(st, die, fi, th, o) : null; } });
