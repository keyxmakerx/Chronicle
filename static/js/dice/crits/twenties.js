// Five natural 20s. Each one dims the room, lights the table with its own light and shadows, and acts on the other 20s.
import { registerCrit } from '../engine.js';
import { stage, echoStage, TEN, G2, rnd, UP, T, smooth, out3, spray, spriteTex, tintDie, shadeDie, hump, at, ADD, glowNumeral, clamp01, backOut, addMat, glowSprite, shade, decal } from './stage3d.js';
import { PIC, cloud } from './fx3d.js';
import { pictures } from './kit.js';

var BEAT = 0.55 + 0.4;
var COIN = (await pictures('fx3d', ['coin'])).coin;

// ---- Coins: a heap that piles up where they land, each one tumbling until it settles flat.
// o.gems throws cut gems instead; o.heap lets coins and gems stack on one pile.
function coins(x, n, o) {
  o = o || {};
  // Stamped faces (a painted coin, also read as its relief) and a plain milled edge, so each coin shades
  // like a coin and not a flat yellow disc.
  var s = x.s, geo, mat;
  if (o.gems) { geo = new T.OctahedronGeometry(0.24 * s, 0); geo.scale(1, 0.75, 1); mat = new T.MeshPhysicalMaterial({ color: '#ffffff', roughness: 0.05, metalness: 0, clearcoat: 1, emissive: '#000000', envMapIntensity: 2, flatShading: true }); }
  else { geo = new T.CylinderGeometry(0.2 * s, 0.2 * s, 0.05 * s, 20);
    var face = new T.MeshStandardMaterial({ map: COIN, bumpMap: COIN, bumpScale: 2.5, color: '#ffffff', metalness: 0.9, roughness: 0.38, envMapIntensity: 0.9 });
    mat = [new T.MeshStandardMaterial({ color: '#b88420', metalness: 1, roughness: 0.45, envMapIntensity: 0.8 }), face, face]; }
  var mesh = new T.InstancedMesh(geo, mat, n); mesh.castShadow = true; mesh.receiveShadow = true; mesh.frustumCulled = false; x.add(mesh);
  if (o.gems) { var GC = ['#e0103a', '#14b85a', '#1a5aff', '#b030ff'], cc = new T.Color(); for (var gi = 0; gi < n; gi++) mesh.setColorAt(gi, cc.set(GC[gi % GC.length])); }
  var list = [], heap = o.heap || {}, M = new T.Matrix4(), Q = new T.Quaternion(), S = new T.Vector3(1, 1, 1), flat = new T.Quaternion(), ax = new T.Vector3();
  for (var i = 0; i < n; i++) { M.makeScale(0, 0, 0); mesh.setMatrixAt(i, M); }
  return { mesh: mesh, throwAt: function (i, p, v, delay) { list[i] = { p: p.clone(), v: v.clone(), q: new T.Quaternion().setFromEuler(new T.Euler(rnd() * 6, rnd() * 6, rnd() * 6)), w: new T.Vector3(rnd() - 0.5, rnd() - 0.5, rnd() - 0.5).normalize().multiplyScalar(8 + rnd() * 10), age: -delay, rest: false, yaw: rnd() * 6 }; },
    step: function (dt, k) {
      for (var i = 0; i < list.length; i++) { var c = list[i]; if (!c) continue; c.age += dt;
        if (c.age < 0) { M.makeScale(0, 0, 0); mesh.setMatrixAt(i, M); continue; }
        if (!c.rest) {
          c.v.y -= 16 * s * dt; c.p.addScaledVector(c.v, dt);
          ax.copy(c.w).multiplyScalar(dt); Q.setFromAxisAngle(ax.clone().normalize(), ax.length()); c.q.premultiply(Q);
          var key = Math.round(c.p.x / (0.32 * s)) + ',' + Math.round(c.p.z / (0.32 * s)), floor = 0.025 * s + (heap[key] || 0) * 0.045 * s;
          if (c.p.y < floor && c.v.y < 0) {
            if (c.v.y > -2.2 * s) { c.rest = true; c.p.y = floor; heap[key] = (heap[key] || 0) + 1; flat.setFromEuler(new T.Euler((rnd() - 0.5) * 0.7, c.yaw, (rnd() - 0.5) * 0.7)); c.q.copy(flat); }
            else { c.p.y = floor; c.v.y *= -0.35; c.v.x *= 0.6; c.v.z *= 0.6; c.w.multiplyScalar(0.6); }
          }
        }
        S.setScalar(k); M.compose(c.p, c.q, S); mesh.setMatrixAt(i, M);
      }
      mesh.instanceMatrix.needsUpdate = true;
    } };
}

// Dragon's hoard: gold bursts up out of the table and rains down into a heap round the die.
var hoard = stage({ sub: "DRAGON'S HOARD", color: '#ffd27a', ink: '#fff0c0', key: '#ffb050', build: function (x) {
  // Fewer, bigger coins read as coins at board size; thrown no higher than the key light, so they never
  // throw giant shadows across the table.
  var c = x.c, s = x.s, NC = 150, NG = 10, pile = {}, gold = coins(x, NC, { heap: pile }), gems = coins(x, NG, { gems: true, heap: pile }), sh = x.add(shade(9 * s)); sh.position.set(c.x, 0.003, c.z);
  var glow = x.add(decal(spriteTex(T), 4.5 * s, true)); glow.material.color.set('#ff9a2a'); glow.position.set(c.x, 0.006, c.z);
  // A tight, steep mound: most coins land close round the die, so the pile reads as one hoard.
  for (var i = 0; i < NC; i++) { var a = rnd() * 6.283, sp = (0.45 + rnd() * rnd() * 1.5) * s, up = (3.6 + rnd() * 2.4) * s;
    gold.throwAt(i, new T.Vector3(c.x + Math.cos(a) * 0.5 * s, 0.3 * s, c.z + Math.sin(a) * 0.5 * s), new T.Vector3(Math.cos(a) * sp, up, Math.sin(a) * sp), x.E0 + (i / NC) * 1.8); }
  for (i = 0; i < NG; i++) { var ga = rnd() * 6.283, gsp = (0.5 + rnd() * 1.2) * s;
    gems.throwAt(i, new T.Vector3(c.x + Math.cos(ga) * 0.5 * s, 0.3 * s, c.z + Math.sin(ga) * 0.5 * s), new T.Vector3(Math.cos(ga) * gsp, (4 + rnd() * 2) * s, Math.sin(ga) * gsp), x.E0 + 0.3 + (i / NG) * 1.4); }
  var warm = x.add(new T.PointLight('#ffb24a', 0, 5 * s, 1.2));
  var dust = cloud(x.st, { n: 26, tex: PIC.mist, color: '#ffc46a', add: true, center: 0.5, drag: 0.8, g: -0.1 * s, fade: 0.5, op: 0.3,
    spawn: function () { var a = rnd() * 6.283, v = (0.8 + rnd() * 1.6) * s; return { p: [c.x, 0.4 * s, c.z], v: [Math.cos(a) * v, (0.6 + rnd()) * s, Math.sin(a) * v], size: (0.8 + rnd() * 0.6) * s, grow: 2, life: 2 + rnd() * 1.5, delay: x.E0 + rnd() * 0.5, spin: (rnd() - 0.5) * 0.6, f0: rnd() * 16, rate: 0 }; } });
  x.drop(function () { dust.drop(); });
  return function (x) {
    dust.step(x.dt, x.k, false); warm.position.set(c.x, 1.4 * s, c.z); warm.intensity = 5 * x.k * smooth(0, 0.3, x.e) * (0.9 + 0.1 * Math.sin(x.t * 4.1));
    gold.step(x.dt, x.k); gems.step(x.dt, x.k); sh.material.opacity = 0.7 * x.night; glow.material.opacity = 0.18 * x.night * (0.85 + 0.15 * Math.sin(x.t * 3));
    x.key.intensity = 14 * x.night * (0.9 + 0.1 * Math.sin(x.t * 2.3)); x.key.position.y = 3.4 * s;
    if (x.e > 0) x.once('g', function () { x.fx(spray(x.st, { n: 60, colors: ['#fff2b0', '#ffd36a', '#ffffff'], size: s * 0.05, life: [0.6, 1.6], drag: 1, g: 2, blend: 'add',
      spawn: function (j, r) { var a = r() * 6.283, v = (1 + r() * 3) * s; return { p: [c.x, 0.4 * s, c.z], v: [Math.cos(a) * v, (3 + r() * 4) * s, Math.sin(a) * v], delay: r() * 1.2 }; } })); });
    tintDie(x.die, '#ffb040', 0.04 * x.night);
  };
} });
// Another 20: a stream of coins arcs over from the hoard and buries its feet; each one that lands jolts it.
var hoardEcho = echoStage(function (x) {
  var gold = coins(x, 48), s = x.s, gl = x.add(new T.PointLight('#ffc060', 0, 5 * s, 1.3));
  for (var i = 0; i < 48; i++) { var tgt = new T.Vector3(x.p0.x + (rnd() - 0.5) * 1.8 * s, 0, x.p0.z + (rnd() - 0.5) * 1.8 * s), from = new T.Vector3(x.gc.x, 0.6 * s, x.gc.z), T1 = 0.9 + rnd() * 0.3;
    var v = tgt.clone().sub(from).divideScalar(T1); v.y = (0 - 0.6 * s + 0.5 * 16 * s * T1 * T1) / T1; gold.throwAt(i, from, v, 0.1 + i * 0.03); }
  return function (x) {
    gold.step(x.dt, x.k); var j = Math.max(0, Math.sin(x.t * 31)) * hump(x.t, 1.0, 1.1, 2.2, 2.5) * 0.04 * s;
    x.die.group.position.y = x.rest + j; gl.position.set(x.p0.x, 1.4 * s, x.p0.z); gl.intensity = 8 * x.k * smooth(0.8, 1.3, x.t);
    if (x.t > 1) x.once('l', function () { glowNumeral(x.die, x.fi, '#fff0c0', 0.9); });
  };
}, BEAT);

// ---- Lightning: a forked bolt drawn as a hot core and a soft sheath, re-jagged every couple of frames.
function bolt(x, n, color, nb) {
  nb = nb || 0; var g = new T.CylinderGeometry(1, 1, 1, 6, 1, true); g.translate(0, 0.5, 0); g.rotateX(Math.PI / 2);
  var segs = [], total = n + nb * 4;
  for (var i = 0; i < total; i++) segs.push([x.add(new T.Mesh(g, addMat({ color: '#f4f8ff', opacity: 0 }))), x.add(new T.Mesh(g, addMat({ color: color, opacity: 0 })))]);
  var lines = [], last = -1;
  function jag(a, b, m, off) { var p = []; for (var i = 0; i <= m; i++) { var u = i / m, q = a.clone().lerp(b, u), o = (i === 0 || i === m) ? 0 : off; q.x += (rnd() - 0.5) * o; q.y += (rnd() - 0.5) * o * 0.4; q.z += (rnd() - 0.5) * o; p.push(q); } return p; }
  return { set: function (a, b, w, op, t, off, shown) {
    shown = shown == null ? 1 : shown;
    if (Math.floor(t * 25) !== last) { last = Math.floor(t * 25); lines = [jag(a, b, n, off)];
      var L = a.distanceTo(b), dir = b.clone().sub(a).normalize();
      for (var k = 0; k < nb; k++) { var at = 2 + Math.floor(rnd() * (n - 4)), from = lines[0][at], side = new T.Vector3(rnd() - 0.5, -0.2 - rnd() * 0.3, rnd() - 0.5).normalize();
        lines.push(jag(from, from.clone().addScaledVector(dir, L * 0.12).addScaledVector(side, L * (0.12 + rnd() * 0.1)), 4, off * 0.5)); } }
    var si = 0;
    lines.forEach(function (pts, li) { var m = pts.length - 1, ww = li ? w * 0.55 : w, oo = li ? op * 0.7 : op;
      for (var i = 0; i < m; i++) { var p = pts[i], q = pts[i + 1], vis = li ? shown >= 1 : (i + 1) / m <= shown + 1e-6, L = p.distanceTo(q);
        segs[si][0].position.copy(p); segs[si][0].lookAt(q); segs[si][0].scale.set(ww, ww, L); segs[si][0].material.opacity = vis ? oo : 0;
        segs[si][1].position.copy(p); segs[si][1].lookAt(q); segs[si][1].scale.set(ww * 3, ww * 3, L); segs[si][1].material.opacity = vis ? oo * 0.22 : 0; si++; } });
    for (; si < total; si++) { segs[si][0].material.opacity = 0; segs[si][1].material.opacity = 0; }
  }, point: function (u) { var pts = lines[0] || [], i = Math.min(pts.length - 2, Math.floor(u * (pts.length - 1))); return pts.length ? pts[Math.max(0, i)].clone().lerp(pts[Math.max(0, i) + 1], u * (pts.length - 1) - Math.max(0, i)) : new T.Vector3(); } };
}
var STORM_E0 = 1.1, STORM_BEAT = STORM_E0 + 0.6;
// Static charge: short arcs that snap between points just off a die's surface, each one living a few frames.
function charge(x, n, color) {
  var arcs = []; for (var i = 0; i < n; i++) arcs.push({ b: bolt(x, 5, color, 0), a: new T.Vector3(), z: new T.Vector3(), next: 0, on: 0 });
  function onShell(c, r) { var u = rnd() * 2 - 1, a = rnd() * 6.283, q = Math.sqrt(1 - u * u); return new T.Vector3(c.x + q * Math.cos(a) * r, c.y + u * r * 0.9, c.z + q * Math.sin(a) * r); }
  return function (c, r, t, amt, w) {
    arcs.forEach(function (q) {
      if (t >= q.next) { q.a = onShell(c, r); q.z = q.a.clone().lerp(onShell(c, r), 0.55); q.on = rnd() < amt ? 0.6 + rnd() * 0.4 : 0; q.next = t + 0.06 + rnd() * 0.14; }
      q.b.set(q.a, q.z, w, q.on, t, 0.35 * r);
    });
  };
}
// Thunderstruck: storm cloud wheels in low, one huge bolt hits the 20 and it shudders. Then it is
// live with static, and the charge leaps to the other 20s, which only jolt where they lie.
var storm = stage({ sub: 'THUNDERSTRUCK', color: '#cfe4ff', ink: '#e8f4ff', key: '#b8d4ff', e0: STORM_E0, build: function (x) {
  var c = x.c, s = x.s, top = new T.Vector3(c.x, 1.0 * s, c.z);
  var sky = cloud(x.st, { n: 40, tex: PIC.mist, color: '#262c3a', center: 0.5, drag: 0, fade: 0.7, op: 0.6,
    spawn: function () { var a = rnd() * 6.283, r = (0.5 + rnd() * 3.2) * s; return { p: [c.x + Math.cos(a) * r, (3.4 + rnd() * 1.4) * s, c.z + Math.sin(a) * r], v: [-Math.sin(a) * 0.9 * s, 0, Math.cos(a) * 0.9 * s], size: (2.4 + rnd() * 1.6) * s, grow: 0.2, life: 6 + rnd() * 2, delay: rnd() * 0.5, spin: 0.25, f0: rnd() * 16, rate: 0 }; } });
  x.drop(function () { sky.drop(); });
  var main = bolt(x, 18, '#7aa8ff', 6), core = bolt(x, 18, '#cfe0ff', 0), st = charge(x, 10, '#8ab4ff'), ground = charge(x, 5, '#6a9aff');
  var scorch = x.add(decal(G2.burst_crack, 6 * s, true)); scorch.material.color.set('#4a7aff'); scorch.position.set(c.x, 0.005, c.z);
  var sh = x.add(shade(10 * s, '#02030a')); sh.position.set(c.x, 0.003, c.z);
  var aura = x.add(glowSprite('#9ac0ff', 2.2 * s)), live0 = x.add(new T.PointLight('#9ac0ff', 0, 6 * s, 1.3));
  // Discharges: now and then the stored charge leaps from the die to the table, a thick arc with its own
  // light, never more than one a second, so the die stays alive after the strike.
  var arc = bolt(x, 9, '#8ab4ff', 2), arcCore = bolt(x, 9, '#e8f2ff', 0), pop = x.add(new T.PointLight('#b8d4ff', 0, 5 * s, 1.3)), dis = { next: 0.9, on: -1, to: new T.Vector3() };
  return function (x) {
    var e = x.e, k = x.k, gather = smooth(0, 1.0, x.t) * k;
    sky.step(x.dt, gather, true); sh.material.opacity = 0.8 * x.night;
    // One flash: the strike lights the clouds from inside and throws hard shadows from every die.
    var flash = hump(e, 0, 0.02, 0.06, 0.16), strike = e < 0 ? 0 : (e < 0.36 ? [1, 0.4, 0.95, 0.3, 0.8, 0.2][Math.floor(e * 20) % 6] : 0) * (1 - smooth(0.26, 0.36, e));
    sky.list.forEach(function (f) { f.sp.material.color.setRGB(0.15 + 0.6 * flash + 0.05 * strike, 0.17 + 0.65 * flash + 0.05 * strike, 0.23 + 0.8 * flash + 0.06 * strike); });
    var from = new T.Vector3(c.x + 0.8 * s, 7.5 * s, c.z - 1.6 * s);
    main.set(from, top, 0.06 * s, strike, x.t, 0.7 * s, smooth(0, 0.04, e)); core.set(from, top, 0.025 * s, strike, x.t, 0.7 * s, smooth(0, 0.04, e));
    // The hit: driven down hard, then a shudder that dies away. The die stays where it landed.
    var hit = e > 0 ? Math.exp(-e * 5) : 0, d = x.die.group;
    d.position.y = x.rest - 0.08 * s * hump(e, 0, 0.02, 0.05, 0.25) * k;
    d.quaternion.copy(x.q0).premultiply(new T.Quaternion().setFromEuler(new T.Euler(0.14 * hit * Math.sin(e * 61), 0.1 * hit * Math.sin(e * 47), 0.14 * hit * Math.sin(e * 53 + 1))));
    // Then it is live: arcs crawl over it, now and then one jumps down to the table.
    var live = k * smooth(0.15, 0.5, e), cp = new T.Vector3(c.x, d.position.y + 0.05 * s, c.z);
    st(cp, 1.05 * s, x.t, live * 0.9, 0.026 * s);
    ground(new T.Vector3(c.x, 0.25 * s, c.z), 1.9 * s, x.t, live * 0.5, 0.018 * s);
    var buzz = 0.75 + 0.25 * Math.sin(x.t * 37) * Math.sin(x.t * 23);
    aura.position.copy(cp); aura.material.opacity = 0.22 * live * buzz;
    if (e > dis.next && x.t < x.LIFE - 1.6) { var da = rnd() * 6.283, dr = (1.6 + rnd() * 0.9) * s; dis.to.set(c.x + Math.cos(da) * dr, 0.02 * s, c.z + Math.sin(da) * dr); dis.on = e; dis.next = e + 1.0 + rnd() * 0.5; }
    var dk = dis.on < 0 ? 0 : (1 - smooth(0.05, 0.16, e - dis.on)) * (e - dis.on < 0.03 ? 1 : 0.7) * live, dtop = new T.Vector3(c.x, d.position.y + 0.6 * s, c.z);
    arc.set(dtop, dis.to, 0.03 * s, dk, x.t, 0.5 * s, 1); arcCore.set(dtop, dis.to, 0.012 * s, dk, x.t, 0.5 * s, 1);
    pop.position.copy(dis.to).setY(0.5 * s); pop.intensity = 22 * dk;
    live0.position.set(c.x, d.position.y + 1.1 * s, c.z); live0.intensity = (14 + 10 * dk) * live * buzz;
    scorch.material.opacity = (0.75 + 0.25 * dk) * live * (0.8 + 0.2 * Math.sin(x.t * 6));
    x.key.position.set(c.x + 0.6 * s, 3.6 * s, c.z - 0.6 * s); x.key.intensity = x.night * (4 + 110 * flash + 4 * live);
    if (e > 0) x.once('s', function () { x.fx(spray(x.st, { n: 180, colors: ['#ffffff', '#cfe0ff', '#7aa8ff'], size: s * 0.045, life: [0.5, 1.2], drag: 2.4, g: 14, blend: 'add',
      spawn: function (j, r) { var a = r() * 6.283, v = (3 + r() * 5) * s; return { p: [c.x, 0.15 * s, c.z], v: [Math.cos(a) * v, (0.6 + r() * 2.2) * s, Math.sin(a) * v] }; } })); });
    tintDie(x.die, '#6a9aff', 0.14 * live * buzz);
  };
} });
// Another 20: the charge leaps from the first die and hits it. It jolts where it lies and does not move,
// then carries a smaller charge of its own; now and then a thin arc links it back to the first.
var stormEcho = echoStage(function (x) {
  var s = x.s, b = bolt(x, 12, '#7aa8ff', 2), link = bolt(x, 9, '#8ab4ff', 0), st = charge(x, 3, '#8ab4ff'), l = x.add(new T.PointLight('#a8c8ff', 0, 4 * s, 1.3)), run = x.add(glowSprite('#e8f2ff', 0.7 * s));
  return function (x) {
    var hit = x.t < 0.3 ? [1, 0.4, 0.85, 0.3, 0.6][Math.floor(x.t * 20) % 5] * (1 - smooth(0.22, 0.3, x.t)) : 0;
    var a = new T.Vector3(x.gc.x, x.gs * 0.9, x.gc.z), d = x.die.group, cp = new T.Vector3(x.p0.x, x.rest + 0.05 * s, x.p0.z);
    var jolt = Math.exp(-x.t * 6) * x.k;
    d.position.set(x.p0.x, x.rest + 0.05 * s * hump(x.t, 0, 0.02, 0.05, 0.18) * x.k, x.p0.z);
    d.quaternion.copy(x.q0).premultiply(new T.Quaternion().setFromEuler(new T.Euler(0.09 * jolt * Math.sin(x.t * 57 + x.order), 0, 0.09 * jolt * Math.sin(x.t * 49))));
    b.set(a, cp, 0.024 * s, hit * x.k, x.t, 0.7 * s, smooth(0, 0.06, x.t));
    run.position.copy(b.point(clamp01(x.t / 0.25))); run.material.opacity = hit * 0.9;
    var live = x.k * smooth(0.2, 0.6, x.t);
    st(cp, 0.95 * s, x.t + x.order * 3.1, live * 0.5, 0.009 * s);
    var cyc = (x.t + x.order * 0.53) % 1.7, arc = x.t > 1 && cyc < 0.14 ? (cyc < 0.05 ? 0.7 : 0.3) : 0;
    link.set(a, cp, 0.012 * s, arc * x.k, x.t, 0.6 * s);
    l.position.set(cp.x, cp.y + 0.9 * s, cp.z); l.intensity = x.k * (14 * hit + 2.5 * live * (0.7 + 0.3 * Math.sin(x.t * 29 + x.order)) + 6 * arc);
    tintDie(x.die, '#6a9aff', 0.06 * live);
    if (x.t > 0.2) x.once('n', function () { glowNumeral(x.die, x.fi, '#e8f4ff', 0.9); });
  };
}, STORM_BEAT);

// Constellation: the die floats up inside a turning star chart and stars rise into a dome over it.
var stars = stage({ sub: 'CONSTELLATION', color: '#d8e6ff', ink: '#f0f6ff', key: '#9ab8ff', dark: 1, build: function (x) {
  var c = x.c, s = x.s, N = 60, pos = new Float32Array(N * 3), seeds = [], lpos = new Float32Array(N * 6), lcol = new Float32Array(N * 6);
  for (var i = 0; i < N; i++) { var th = rnd() * 6.283, ph = Math.acos(1 - rnd() * 0.85), r = (2.6 + rnd() * 1.4) * s; seeds.push({ to: new T.Vector3(c.x + Math.sin(ph) * Math.cos(th) * r, 0.4 * s + Math.cos(ph) * r * 0.8, c.z + Math.sin(ph) * Math.sin(th) * r), d: rnd() * 0.8, f: 2 + rnd() * 4 }); }
  var pg = new T.BufferGeometry(); pg.setAttribute('position', new T.BufferAttribute(pos, 3));
  var pm = new T.PointsMaterial({ map: spriteTex(T), color: '#eaf2ff', size: x.st.ptSize(s * 0.12), transparent: true, opacity: 0, depthWrite: false, toneMapped: false }); Object.assign(pm, ADD);
  var pts = x.add(new T.Points(pg, pm)); pts.frustumCulled = false;
  // Each star links to its nearest neighbour, drawn in as the dome fills.
  var pairs = seeds.map(function (a, i) { var best = -1, bd = 1e9; seeds.forEach(function (b, j) { if (j !== i) { var d = a.to.distanceTo(b.to); if (d < bd) { bd = d; best = j; } } }); return best; });
  var lg = new T.BufferGeometry(); lg.setAttribute('position', new T.BufferAttribute(lpos, 3)); lg.setAttribute('color', new T.BufferAttribute(lcol, 3));
  var lm = new T.LineBasicMaterial({ vertexColors: true, transparent: true, opacity: 0, depthWrite: false, toneMapped: false }); Object.assign(lm, ADD);
  var lines = x.add(new T.LineSegments(lg, lm)); lines.frustumCulled = false;
  // Light running along each tether, and a soft halo layer so the stars glow rather than prick.
  var bp = new Float32Array(N * 3), bg = new T.BufferGeometry(); bg.setAttribute('position', new T.BufferAttribute(bp, 3));
  var bm = new T.PointsMaterial({ map: spriteTex(T), color: '#9ac0ff', size: x.st.ptSize(s * 0.22), transparent: true, opacity: 0, depthWrite: false, toneMapped: false }); Object.assign(bm, ADD);
  var beads = x.add(new T.Points(bg, bm)); beads.frustumCulled = false;
  var hm = new T.PointsMaterial({ map: spriteTex(T), color: '#5a7aff', size: x.st.ptSize(s * 0.5), transparent: true, opacity: 0, depthWrite: false, toneMapped: false }); Object.assign(hm, ADD);
  var halos = x.add(new T.Points(pg, hm)); halos.frustumCulled = false;
  var ring = x.add(decal(TEN.starring, 6.2 * s, true)), ring2 = x.add(decal(TEN.starring, 4 * s, true));
  ring.material.color.set('#c8dcff'); ring2.material.color.set('#ffe0a0');
  var sh = x.add(shade(10 * s, '#02040c')); sh.position.set(c.x, 0.003, c.z);
  return function (x) {
    var e = x.e, up = smooth(0, 1.4, e), k = x.k;
    for (var i = 0; i < N; i++) { var q = seeds[i], u = out3(clamp01((e - q.d) / 1.2)), P = new T.Vector3(c.x, 0.8 * s, c.z).lerp(q.to, u);
      pos[i * 3] = P.x; pos[i * 3 + 1] = P.y; pos[i * 3 + 2] = P.z; }
    pg.attributes.position.needsUpdate = true; pm.opacity = 0.95 * k * smooth(0, 0.3, e);
    for (i = 0; i < N; i++) { var j = pairs[i], w = smooth(1.4 + i * 0.012, 2.2 + i * 0.012, e);
      lpos.set([pos[i * 3], pos[i * 3 + 1], pos[i * 3 + 2], pos[i * 3] + (pos[j * 3] - pos[i * 3]) * w, pos[i * 3 + 1] + (pos[j * 3 + 1] - pos[i * 3 + 1]) * w, pos[i * 3 + 2] + (pos[j * 3 + 2] - pos[i * 3 + 2]) * w], i * 6);
      lcol.set([0.5, 0.65, 1, 0.5, 0.65, 1], i * 6); }
    lg.attributes.position.needsUpdate = true; lm.opacity = 0.75 * k;
    for (i = 0; i < N; i++) { var jj = pairs[i], f = (x.t * 0.6 + i * 0.137) % 1; bp[i * 3] = pos[i * 3] + (pos[jj * 3] - pos[i * 3]) * f; bp[i * 3 + 1] = pos[i * 3 + 1] + (pos[jj * 3 + 1] - pos[i * 3 + 1]) * f; bp[i * 3 + 2] = pos[i * 3 + 2] + (pos[jj * 3 + 2] - pos[i * 3 + 2]) * f; }
    bg.attributes.position.needsUpdate = true; bm.opacity = 0.7 * k * smooth(2.0, 2.6, e); hm.opacity = 0.18 * k * smooth(0, 0.5, e);
    // The rings stand round the die at its middle and tilt, so they pass in front of it and behind.
    ring.position.set(c.x, (0.55 + 0.5 * up) * s, c.z); ring.rotation.set(-Math.PI / 2 + 0.35 * Math.sin(x.t * 0.4), 0.25, x.t * 0.25); ring.material.opacity = 0.85 * k * up;
    ring2.position.set(c.x, (0.6 + 0.6 * up) * s, c.z); ring2.rotation.set(-Math.PI / 2 - 0.5, -0.3 * Math.cos(x.t * 0.5), -x.t * 0.4); ring2.material.opacity = 0.7 * k * up;
    ring.scale.setScalar(0.6 + 0.4 * backOut(e / 0.9)); ring2.scale.setScalar(0.6 + 0.4 * backOut((e - 0.15) / 0.9));
    x.die.group.position.y = x.rest + 0.55 * s * up * k + 0.06 * s * Math.sin(x.t * 1.7) * up;
    x.die.group.quaternion.copy(x.q0).premultiply(new T.Quaternion().setFromAxisAngle(UP, 0.35 * Math.sin(x.t * 0.6) * up));
    sh.material.opacity = 0.8 * x.night; x.key.position.set(c.x, 3.4 * s, c.z + 0.3 * s); x.key.intensity = 14 * x.night;
    tintDie(x.die, '#6a8aff', 0.08 * up * k);
  };
} });
// Another 20: a thread of starlight runs out to it, it floats up too, and a small chart turns beneath it.
var starsEcho = echoStage(function (x) {
  var s = x.s, g = new T.BufferGeometry(), lp = new Float32Array(6); g.setAttribute('position', new T.BufferAttribute(lp, 3));
  var m = new T.LineBasicMaterial({ color: '#cfe0ff', transparent: true, opacity: 0, depthWrite: false, toneMapped: false }); Object.assign(m, ADD);
  var ln = x.add(new T.Line(g, m)); ln.frustumCulled = false;
  var ring = x.add(decal(TEN.starring, 2.8 * s, true)); ring.material.color.set('#c8dcff'); var star = x.add(glowSprite('#eaf2ff', 0.6 * s));
  return function (x) {
    var up = smooth(0.4, 1.4, x.t), p = x.die.group.position, a = new T.Vector3(x.gc.x, 1.4 * x.gs, x.gc.z), w = out3(clamp01(x.t / 0.5));
    p.y = x.rest + 0.45 * s * up * x.k + 0.05 * s * Math.sin(x.t * 1.9 + x.order);
    lp.set([a.x, a.y, a.z, a.x + (p.x - a.x) * w, a.y + (p.y + 0.4 * s - a.y) * w, a.z + (p.z - a.z) * w]); g.attributes.position.needsUpdate = true; m.opacity = 0.7 * x.k;
    star.position.set(a.x + (p.x - a.x) * w, a.y + (p.y + 0.4 * s - a.y) * w, a.z + (p.z - a.z) * w); star.material.opacity = (1 - smooth(0.45, 0.7, x.t)) * x.k;
    ring.position.set(p.x, p.y - 0.4 * s, p.z); ring.rotation.z = x.t * 0.5; ring.material.opacity = 0.7 * up * x.k;
    if (x.t > 0.5) x.once('n', function () { glowNumeral(x.die, x.fi, '#f0f6ff', 0.9); });
  };
}, BEAT);

// ---- Crystals: faceted shards that grow out of the table, coloured from inside.
function crystals(x, n, color, glow) {
  var geo = new T.OctahedronGeometry(1, 0); geo.scale(0.36, 1, 0.36); geo.translate(0, 0.8, 0);
  var mat = new T.MeshPhysicalMaterial({ color: color, emissive: glow, emissiveIntensity: 0.3, roughness: 0.12, metalness: 0.05, transmission: 0.2, thickness: 0.8, ior: 1.5, clearcoat: 1, envMapIntensity: 1.4, flatShading: true });
  var mesh = new T.InstancedMesh(geo, mat, n); mesh.castShadow = true; mesh.receiveShadow = true; mesh.frustumCulled = false; x.add(mesh);
  var M = new T.Matrix4(), Q = new T.Quaternion(), S = new T.Vector3();
  for (var i = 0; i < n; i++) { M.makeScale(0, 0, 0); mesh.setMatrixAt(i, M); }
  return { mesh: mesh, put: function (i, p, dir, len, w) { Q.setFromUnitVectors(UP, dir); S.set(w, Math.max(1e-4, len), w); M.compose(p, Q, S); mesh.setMatrixAt(i, M); }, done: function () { mesh.instanceMatrix.needsUpdate = true; } };
}
// Geode: the table splits into a ring of amethyst that lifts the die up on a crystal throne.
var geode = stage({ sub: 'GEODE', color: '#e2c4ff', ink: '#f4e8ff', key: '#b47aff', build: function (x) {
  var c = x.c, s = x.s, N = 46, cr = crystals(x, N, '#8a3aff', '#4a0aa0'), list = [];
  for (var i = 0; i < N; i++) { var a = rnd() * 6.283, inner = i < 10, r = (inner ? 0.2 + rnd() * 0.6 : 1.1 + rnd() * 1.6) * s;
    list.push({ p: new T.Vector3(c.x + Math.cos(a) * r, 0, c.z + Math.sin(a) * r), d: new T.Vector3(Math.cos(a) * (inner ? 0.15 : 0.35 + rnd() * 0.5), 1, Math.sin(a) * (inner ? 0.45 : 0.35 + rnd() * 0.5)).normalize(), len: (inner ? 0.42 : (0.6 + rnd() * 1.3) * (i % 6 === 0 ? 2.2 : 1)) * s, w: (inner ? 0.55 : (0.25 + rnd() * 0.25) * (i % 6 === 0 ? 1.8 : 1)) * s, at: (inner ? 0 : r / s * 0.12) + rnd() * 0.1 }); }
  var sh = x.add(shade(8 * s, '#08020e')); sh.position.set(c.x, 0.003, c.z);
  var glow = x.add(decal(spriteTex(T), 5 * s, true)); glow.material.color.set('#9a4aff'); glow.position.set(c.x, 0.006, c.z);
  var heart = x.add(new T.PointLight('#c08aff', 0, 4 * s, 1.2));
  return function (x) {
    var e = x.e; heart.position.set(c.x, 0.35 * s, c.z); heart.intensity = 18 * x.k * smooth(0, 0.4, e) * (0.85 + 0.15 * Math.sin(x.t * 2.2));
    list.forEach(function (q, i) { var g = backOut(clamp01((e - q.at) / 0.4)) * x.k; cr.put(i, q.p, q.d, q.len * g, q.w * Math.min(1, g)); }); cr.done();
    x.die.group.position.y = x.rest + 0.75 * s * backOut(clamp01(e / 0.45)) * x.k;
    x.die.group.quaternion.copy(x.q0).premultiply(new T.Quaternion().setFromAxisAngle(UP, 0.5 * smooth(0, 3, e)));
    cr.mesh.material.emissiveIntensity = 0.28 + 0.12 * Math.sin(x.t * 2.2);
    sh.material.opacity = 0.7 * x.night; glow.material.opacity = 0.35 * x.night; x.key.position.set(c.x + 0.4 * s, 2.8 * s, c.z + 0.6 * s); x.key.intensity = 22 * x.night * (0.9 + 0.1 * Math.sin(x.t * 1.6));
    if (e > 0) x.once('c', function () { x.fx(spray(x.st, { n: 90, colors: ['#f0e0ff', '#b47aff'], size: s * 0.05, life: [0.8, 1.8], drag: 1.2, g: 1, blend: 'add',
      spawn: function (j, r) { var a = r() * 6.283, v = (1 + r() * 2.5) * s; return { p: [c.x, 0.3 * s, c.z], v: [Math.cos(a) * v, (1.5 + r() * 2.5) * s, Math.sin(a) * v] }; } })); });
    tintDie(x.die, '#a060ff', 0.08 * x.night);
  };
} });
// Another 20: crystals sprout in a path from the throne to it, and a pillar grows under it and lifts it too.
var geodeEcho = echoStage(function (x) {
  var s = x.s, N = 24, cr = crystals(x, N, '#8a3aff', '#4a0aa0'), list = [], from = new T.Vector3(x.gc.x, 0, x.gc.z);
  for (var i = 0; i < N; i++) { var u = i < 18 ? (i + 1) / 19 : 1, P = from.clone().lerp(new T.Vector3(x.p0.x, 0, x.p0.z), u).addScaledVector(x.side, (rnd() - 0.5) * 0.9 * s);
    if (i >= 18) { var a = rnd() * 6.283; P = new T.Vector3(x.p0.x + Math.cos(a) * 0.3 * s, 0, x.p0.z + Math.sin(a) * 0.3 * s); }
    list.push({ p: P, d: new T.Vector3((rnd() - 0.5) * 0.6, 1, (rnd() - 0.5) * 0.6).normalize(), len: (i >= 18 ? 0.34 : 0.3 + rnd() * 0.5) * s, w: (i >= 18 ? 0.45 : 0.15 + rnd() * 0.12) * s, at: i >= 18 ? 0.75 : u * 0.7 }); }
  return function (x) {
    list.forEach(function (q, i) { var g = backOut(clamp01((x.t - q.at) / 0.3)) * x.k; cr.put(i, q.p, q.d, q.len * g, q.w * Math.min(1, g)); }); cr.done();
    x.die.group.position.y = x.rest + 0.6 * s * backOut(clamp01((x.t - 0.75) / 0.4)) * x.k;
    if (x.t > 0.8) x.once('n', function () { glowNumeral(x.die, x.fi, '#f4e8ff', 0.9); });
  };
}, BEAT);

// A shaft of light: an open cone, brightest at its foot and fading up into the dark.
function shaft(x, rTop, rBot, h, color) {
  var cv = document.createElement('canvas'); cv.width = 4; cv.height = 128; var g = cv.getContext('2d'), gr = g.createLinearGradient(0, 0, 0, 128);
  gr.addColorStop(0, 'rgba(255,255,255,0)'); gr.addColorStop(0.75, 'rgba(255,255,255,.12)'); gr.addColorStop(1, 'rgba(255,255,255,1)'); g.fillStyle = gr; g.fillRect(0, 0, 4, 128);
  var tex = new T.CanvasTexture(cv), geo = new T.CylinderGeometry(rTop, rBot, h, 40, 1, true); geo.translate(0, h / 2, 0);
  var mat = addMat({ map: tex, color: color, opacity: 0, side: T.DoubleSide });
  // Fade the cone where it turns edge-on, so it reads as a soft volume of light, not a tube.
  mat.onBeforeCompile = function (sh) {
    sh.vertexShader = 'varying vec3 vSN; varying vec3 vSV;\n' + sh.vertexShader.replace('#include <project_vertex>', '#include <project_vertex>\n vSN = normalize(normalMatrix * normal); vSV = normalize(-mvPosition.xyz);');
    sh.fragmentShader = 'varying vec3 vSN; varying vec3 vSV;\n' + sh.fragmentShader.replace('#include <dithering_fragment>', 'float sF = pow(abs(dot(normalize(vSN), normalize(vSV))), 2.0); gl_FragColor *= sF;\n#include <dithering_fragment>');
  };
  var m = new T.Mesh(geo, mat); m.rotation.x = -0.75; return x.add(m);
}
// Dawn halo: a shaft of morning light falls on the die, it rises into it, and a halo forms above.
var dawn = stage({ sub: 'DAWN HALO', color: '#ffe6a8', ink: '#fff6dc', key: '#ffe2a0', build: function (x) {
  var c = x.c, s = x.s, sh = shaft(x, 1.6 * s, 1.5 * s, 12 * s, '#ffd78a'), core = shaft(x, 0.8 * s, 0.75 * s, 12 * s, '#fff2d0');
  sh.position.set(c.x, 0, c.z); core.position.set(c.x, 0, c.z);
  // The halo is a solid gold ring wider than the die, so from above it frames the die instead of covering
  // it; its glow stays a thin band on the ring, never a wash over the number.
  var halo = x.add(new T.Mesh(new T.TorusGeometry(1.2 * s, 0.09 * s, 14, 72), new T.MeshStandardMaterial({ color: '#ffcf5a', emissive: '#ffb83a', emissiveIntensity: 1.6, metalness: 0.8, roughness: 0.22 })));
  halo.rotation.x = Math.PI / 2; halo.castShadow = true;
  var band = x.add(new T.Mesh(new T.TorusGeometry(1.2 * s, 0.22 * s, 8, 72), addMat({ color: '#ffd890', opacity: 0 }))); band.rotation.x = Math.PI / 2;
  // Sparks that run round the ring.
  var SN = 24, sp = new Float32Array(SN * 3), sg = new T.BufferGeometry(); sg.setAttribute('position', new T.BufferAttribute(sp, 3));
  var sm = new T.PointsMaterial({ map: spriteTex(T), color: '#fff4d0', size: x.st.ptSize(s * 0.14), transparent: true, opacity: 0, depthWrite: false, toneMapped: false }); Object.assign(sm, ADD);
  var sparks = x.add(new T.Points(sg, sm)); sparks.frustumCulled = false;
  var pool = x.add(decal(spriteTex(T), 3.6 * s, true)); pool.material.color.set('#ffcf7a'); pool.position.set(c.x, 0.006, c.z);
  var sh2 = x.add(shade(10 * s)); sh2.position.set(c.x, 0.003, c.z);
  var fe = cloud(x.st, { n: 26, tex: PIC.feather, color: '#fff6e6', add: true, center: 0.5, drag: 0.4, g: -0.05 * s, fade: 0.6,
    spawn: function () { var a = rnd() * 6.283, r = rnd() * 2.2 * s; return { p: [c.x + Math.cos(a) * r, (3 + rnd() * 3) * s, c.z + Math.sin(a) * r], v: [(rnd() - 0.5) * 0.4 * s, -0.5 * s, (rnd() - 0.5) * 0.4 * s], size: (0.35 + rnd() * 0.25) * s, life: 4 + rnd() * 2, delay: rnd() * 2.5, spin: (rnd() - 0.5) * 1.2, f0: rnd() * 16, rate: 0 }; } });
  x.drop(function () { fe.drop(); });
  // Dust motes drifting in the light.
  var MN = 90, mp = new Float32Array(MN * 3), ms = [];
  for (var i = 0; i < MN; i++) ms.push({ r: Math.sqrt(rnd()) * 1.3 * s, a: rnd() * 6.283, h: rnd() * 5 * s, v: (0.05 + rnd() * 0.12) * s, w: (rnd() - 0.5) * 0.4 });
  var mg = new T.BufferGeometry(); mg.setAttribute('position', new T.BufferAttribute(mp, 3));
  var mm = new T.PointsMaterial({ map: spriteTex(T), color: '#fff0c8', size: x.st.ptSize(s * 0.05), transparent: true, opacity: 0, depthWrite: false, toneMapped: false }); Object.assign(mm, ADD);
  var motes = x.add(new T.Points(mg, mm)); motes.frustumCulled = false;
  var tilt = new T.Matrix4().makeRotationX(-0.75), V = new T.Vector3();
  return function (x) {
    var e = x.e, beam = smooth(-0.1, 0.5, e) * x.k, up = smooth(0.2, 1.6, e);
    sh.material.opacity = 0.3 * beam; core.material.opacity = 0.45 * beam * (0.9 + 0.1 * Math.sin(x.t * 2)); 
    var y = x.rest + 0.65 * s * up * x.k + 0.05 * s * Math.sin(x.t * 1.4) * up;
    x.die.group.position.y = y; x.die.group.quaternion.copy(x.q0).premultiply(new T.Quaternion().setFromAxisAngle(UP, 0.6 * smooth(0, 4, e)));
    var hk = backOut(clamp01((e - 0.6) / 0.6)) * x.k; halo.position.set(c.x, y + (0.95 + 0.06 * Math.sin(x.t * 1.8)) * s, c.z); halo.scale.setScalar(Math.max(0.001, hk)); halo.rotation.z = x.t * 0.4;
    band.position.copy(halo.position); band.scale.setScalar(Math.max(0.001, hk)); band.material.opacity = 0.16 * hk * (0.85 + 0.15 * Math.sin(x.t * 2.6));
    for (var j = 0; j < SN; j++) { var sa = j / SN * 6.283 + x.t * (j % 2 ? 1.1 : -0.7), sr = 1.2 * s * hk + 0.04 * s * Math.sin(x.t * 5 + j); sp[j * 3] = c.x + Math.cos(sa) * sr; sp[j * 3 + 1] = halo.position.y + 0.05 * s * Math.sin(x.t * 3 + j * 1.7); sp[j * 3 + 2] = c.z + Math.sin(sa) * sr; }
    sg.attributes.position.needsUpdate = true; sm.opacity = 0.9 * hk * smooth(0.9, 1.4, e);
    pool.material.opacity = 0.35 * beam; sh2.material.opacity = 0.75 * x.night;
    fe.step(x.dt, x.k * smooth(0.3, 1.2, e), true);
    ms.forEach(function (q, i) { var hh = (q.h + x.t * q.v) % (5 * s), aa = q.a + x.t * q.w; V.set(Math.cos(aa) * q.r, hh, Math.sin(aa) * q.r).applyMatrix4(tilt); mp[i * 3] = c.x + V.x; mp[i * 3 + 1] = V.y; mp[i * 3 + 2] = c.z + V.z; });
    mg.attributes.position.needsUpdate = true; mm.opacity = 0.8 * beam;
    x.key.position.set(c.x, 4 * s, c.z - 3 * s); x.key.intensity = 24 * beam;
    tintDie(x.die, '#ffd070', 0.05 * beam);
  };
} });
// Another 20: a thinner shaft finds it, and it rises into the light beside the first.
var dawnEcho = echoStage(function (x) {
  var s = x.s, sh = shaft(x, 1.0 * s, 0.95 * s, 11 * s, '#ffd78a'), l = x.add(new T.PointLight('#ffe2a0', 0, 6 * s, 1.2));
  var pool = x.add(decal(spriteTex(T), 3 * s, true)); pool.material.color.set('#ffcf7a');
  return function (x) {
    var beam = smooth(0, 0.5, x.t) * x.k, up = smooth(0.3, 1.5, x.t);
    sh.position.set(x.p0.x, 0, x.p0.z); sh.material.opacity = 0.24 * beam; pool.position.set(x.p0.x, 0.006, x.p0.z); pool.material.opacity = 0.22 * beam;
    x.die.group.position.y = x.rest + 0.5 * s * up * x.k + 0.05 * s * Math.sin(x.t * 1.6 + x.order);
    l.position.set(x.p0.x, 3 * s, x.p0.z); l.intensity = 7 * beam;
    if (x.t > 0.3) x.once('n', function () { glowNumeral(x.die, x.fi, '#fff6dc', 0.9); });
  };
}, BEAT);

var WHAT = {
  goldhoard: ['Dragon\u2019s hoard', 'Gold bursts up out of the table and rains down into a heap round the die.', 'A stream of coins arcs over and buries this die; it jolts as they land.', hoard, hoardEcho, BEAT],
  thunder: ['Thunderstruck', 'A storm wheels in low and one huge bolt hits the die. It shudders, then stays live with crawling static.', 'The charge leaps over and hits this die. It jolts where it lies and keeps a smaller charge.', storm, stormEcho, STORM_BEAT],
  constellation: ['Constellation', 'The room goes to night. The die floats up inside turning star charts while stars rise into a dome and link up.', 'A thread of starlight runs to this die; it floats up too, over a small turning chart.', stars, starsEcho, BEAT],
  geode: ['Geode', 'Amethyst crystals burst out of the table and lift the die on a glowing throne.', 'Crystals sprout in a path to this die, and a pillar lifts it too.', geode, geodeEcho, BEAT],
  halo: ['Dawn halo', 'A soft shaft of morning light falls on the die; it rises into it, dust drifting, and a gold halo forms above.', 'A thinner shaft finds this die, and it rises into the light beside the first.', dawn, dawnEcho, BEAT]
};
Object.keys(WHAT).forEach(function (k) {
  var w = WHAT[k];
  registerCrit(k, { name: w[0], kind: 'succ', what: w[1], fx: w[3], beat: w[5], peak: w[5] + 1.5, echo: w[4], echoWhat: w[2] });
});
