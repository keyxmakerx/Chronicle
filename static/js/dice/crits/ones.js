// Six natural 1s. Each one dims the room, lights the table with its own light and shadows, and drags the other 1s in.
import { registerCrit } from '../engine.js';
import { stage, echoStage, TEN, G2, rnd, UP, T, smooth, out3, spray, spriteTex, tintDie, shadeDie, hump, at, ADD, glowNumeral, clamp01, backOut, addMat, glowSprite, shade, decal, pit } from './stage3d.js';
import { PIC, cloud, frameTex, setFrame } from './fx3d.js';
import { grower, garden, bloom, vine, FEYTX } from './feybloom.js';

var BEAT = 0.55 + 0.9;
var BROWN = new T.Color('#4a2a18'), PINK = new T.Color('#d23a8c'), DRYLEAF = new T.Color('#4a3418'), LEAF = new T.Color('#7fa078'), WHITE = new T.Color('#ffffff'), DEAD = new T.Color('#3a2a1a');

// A reaching tendril (vine or tentacle) from a root to a die, ending in a coil round it.
function reach(root, Q, s, side, bend, lift, turns) {
  var pts = [root], d = root.distanceTo(Q);
  [0.3, 0.6, 0.85].forEach(function (f) { pts.push(root.clone().lerp(Q, f).addScaledVector(side, bend * Math.sin(f * Math.PI)).setY((0.2 + lift * Math.sin(f * Math.PI)) * Math.min(1.3, 0.4 + d / (5 * s)) + 0.1 * s)); });
  var a0 = Math.atan2(root.z - Q.z, root.x - Q.x);
  for (var i = 0; i <= 18; i++) { var u = i / 18, a = a0 + u * turns * 6.283 * (bend > 0 ? 1 : -1), r = (0.98 - 0.2 * Math.abs(u - 0.5) * 2) * s; pts.push(new T.Vector3(Q.x + Math.cos(a) * r, Q.y - 0.6 * s + u * 1.2 * s, Q.z + Math.sin(a) * r)); }
  return new T.CatmullRomCurve3(pts, false, 'centripetal');
}
// Drag a die toward a point: braced, then hauled, tipping as it goes; ends where it stops.
function drag(x, to, t0, dur, tip) {
  var u = smooth(t0, t0 + dur, x.t), P = x.p0.clone().lerp(to, u); P.y = x.rest - (x.sink || 0) * u;
  x.die.group.position.copy(P); x.die.group.quaternion.copy(x.q0).premultiply(new T.Quaternion().setFromAxisAngle(x.side, (tip || 0.3) * u + 0.1 * Math.sin(x.t * 7) * hump(x.t, t0, t0 + 0.1, t0 + dur - 0.1, t0 + dur)));
  return u;
}

// Wilting garden: the fey flower opens for a heartbeat, then browns, droops and dies; flies gather.
var wilt = stage({ sub: 'WILTING GARDEN', color: '#b8a888', ink: '#c8b890', fumble: true, key: '#b0b070', build: function (x) {
  var c = x.c, s = x.s, gr = grower(x.st);
  garden(x.st, gr, c, s, { t0: x.E0 - 0.2, leaves: 50, flowers: 10, r0: 1.0, r1: 3.3, f0: 1.8, f1: 3.0, spread: 0.12, scale: 1 });
  bloom(x.st, gr, c, s, { n: 10, r: 0.55, t0: x.E0, scale: 1 });
  x.drop(function () { gr.drop(); });
  var sh = x.add(shade(9 * s, '#060402')); sh.position.set(c.x, 0.003, c.z);
  // The rot spreads outward from the die across the garden, under a sickly light.
  var rot = x.add(shade(1, '#1a1206')); rot.position.set(c.x, 0.004, c.z);
  var sick = x.add(new T.PointLight('#b8c040', 0, 6 * s, 1.1));
  return function (x) {
    gr.step(x.t, x.LIFE);
    var w = smooth(x.E0 + 0.45, x.E0 + 2.2, x.t);
    rot.scale.setScalar(Math.max(0.01, 8 * s * out3(smooth(x.E0 + 0.35, x.E0 + 2.0, x.t)))); rot.material.opacity = 0.8 * x.k * w;
    sick.position.set(c.x, 0.8 * s, c.z); sick.intensity = 10 * x.k * w * (0.8 + 0.2 * Math.sin(x.t * 5.3) * Math.sin(x.t * 2.1));
    gr.list.forEach(function (o, i) {
      var ch = o.obj.children[0], m = o.obj.isGroup ? ch : o.obj; if (!m || !m.material) return;
      // Dying reads by shape as well as colour: petals droop flat and shrivel, the small flowers wither
      // to brown husks on the table, and the leaves shrink to dry slivers.
      if (m.material.map === FEYTX.petal) { ch.rotation.x += 1.3 * w + 0.2 * w * Math.sin(i); ch.scale.y *= 1 - 0.5 * w; ch.scale.x *= 1 - 0.4 * w; m.material.color.copy(PINK).lerp(BROWN, w); m.material.emissive.set('#000000'); }
      else if (o.obj.isGroup) { ch.scale.multiplyScalar(1 - 0.5 * w); m.material.color.copy(WHITE).lerp(DEAD, w); m.material.emissiveIntensity = 0.9 * (1 - w); o.obj.children.forEach(function (sp, j) { if (j) sp.material.opacity *= 1 - w; }); }
      else { m.material.color.copy(LEAF).lerp(DRYLEAF, w); m.scale.x *= 1 - 0.6 * w; m.scale.y *= 1 - 0.2 * w; }
    });
    x.die.group.position.y = x.rest - 0.12 * s * w; shadeDie(x.die, 1 - 0.35 * w);
    sh.material.opacity = 0.7 * x.night; x.key.position.set(c.x + 0.3 * s, 2.2 * s, c.z + 0.4 * s); x.key.intensity = x.night * (16 - 10 * w);
    // Dead petals flake off and fall as the flower dies.
    if (w > 0.2) x.once('p', function () { x.fx(spray(x.st, { n: 40, colors: ['#5a2a1e', '#7a3a2a', '#3a2418'], size: s * 0.08, life: [1.8, 2.8], drag: 1.2, g: 1.2, blend: 'normal',
      spawn: function (j, r) { var a = r() * 6.283, rr = (0.6 + r() * 1.4) * s; return { p: [c.x + Math.cos(a) * rr, (0.4 + r() * 0.6) * s, c.z + Math.sin(a) * rr], v: [Math.cos(a) * 0.4 * s, 0.2 * s, Math.sin(a) * 0.4 * s], delay: r() * 1.4 }; } })); });
    if (w > 0.4) x.once('f', function () { x.fx(spray(x.st, { n: 26, colors: ['#1a140c'], size: s * 0.07, life: [3.5, 4.5], drag: 0.3, g: 0, blend: 'normal', swirl: { x: c.x, z: c.z, k: 3 },
      spawn: function (j, r) { var a = r() * 6.283, rr = (0.8 + r() * 1.2) * s; return { p: [c.x + Math.cos(a) * rr, (0.4 + r() * 1.2) * s, c.z + Math.sin(a) * rr], v: [-Math.sin(a) * 1.5 * s, (r() - 0.5) * 0.4 * s, Math.cos(a) * 1.5 * s], delay: r() * 1.5 }; } })); });
  };
} });
// Another 1: a dead brown vine crawls out to it, coils, and drags it a little way toward the rot.
var wiltEcho = echoStage(function (x) {
  var s = x.s, mat = new T.MeshStandardMaterial({ map: FEYTX.bark, color: '#4a3a24', roughness: 0.85 }), v = vine(x.st, s, 120, mat);
  x.drop(function () { v.drop(); }); x.sink = 0.1 * s;
  var to = x.clearTo(x.p0.clone().addScaledVector(x.dir, -Math.max(0, x.dist - 2.6 * x.gs) * 0.5)), bend = (x.order % 2 ? 1 : -1) * 0.7 * x.gs;
  return function (x) {
    drag(x, to, 1.1, 1.4, 0.25);
    var grow = out3(clamp01(x.t / 1.1)), root = new T.Vector3(x.gc.x, 0.05 * x.gs, x.gc.z).addScaledVector(x.dir, 0.75 * x.gs);
    v.set(reach(root, x.die.group.position.clone(), s, x.side, bend, 0.6 * x.gs, 1.4), grow * x.k, 0.11 * x.gs);
    shadeDie(x.die, 1 - 0.3 * smooth(1, 2.5, x.t));
  };
}, BEAT);

// Broken table: the table splits open into a glowing hole, slabs break off its rim and fall in,
// and the die drops in after them, half swallowed.
// Solid slabs of tabletop round the hole: two rings of jagged wedges with small gaps between them, so the
// glow underneath shows through the cracks. Each one tilts about its outer edge.
function slabs(x, c, R, s) {
  var mat = new T.MeshStandardMaterial({ color: '#25222e', roughness: 0.95, metalness: 0 }), list = [];
  var rings = [[R, 1.65 * R, 9], [1.65 * R, 2.3 * R, 13]];
  rings.forEach(function (rg, ri) { var n = rg[2], off = rnd() * 6.283;
    for (var i = 0; i < n; i++) { var a0 = off + i / n * 6.283 + (rnd() - 0.5) * 0.12, a1 = off + (i + 1) / n * 6.283 + (rnd() - 0.5) * 0.12, am = (a0 + a1) / 2;
      var r0 = rg[0] * (ri ? 1 : 1.02), r1 = rg[1] * (0.96 + rnd() * 0.06), pts = [], k;
      for (k = 0; k <= 4; k++) { var a = a0 + (a1 - a0) * k / 4; pts.push([Math.cos(a) * r0 * (1 + (rnd() - 0.5) * 0.08), Math.sin(a) * r0 * (1 + (rnd() - 0.5) * 0.08)]); }
      for (k = 4; k >= 0; k--) { a = a0 + (a1 - a0) * k / 4; pts.push([Math.cos(a) * r1, Math.sin(a) * r1]); }
      var cx = 0, cz = 0; pts.forEach(function (p) { cx += p[0]; cz += p[1]; }); cx /= pts.length; cz /= pts.length;
      // Shrink toward its own middle so a crack shows between neighbours; pivot on the outer edge.
      var px = Math.cos(am) * r1, pz = Math.sin(am) * r1;
      var shp = new T.Shape(pts.map(function (p) { return new T.Vector2(cx + (p[0] - cx) * 0.93 - px, cz + (p[1] - cz) * 0.93 - pz); }));
      var g = new T.ExtrudeGeometry(shp, { depth: 0.2 * s, bevelEnabled: true, bevelThickness: 0.02 * s, bevelSize: 0.02 * s, bevelSegments: 1 }); g.rotateX(Math.PI / 2);
      var m = new T.Mesh(g, mat); m.castShadow = true; m.receiveShadow = true; m.position.set(c.x + px, 0.02 * s, c.z + pz); x.add(m);
      list.push({ m: m, ring: ri, a: am, t: new T.Vector3(-Math.sin(am), 0, Math.cos(am)), tilt: ri ? 0.04 + rnd() * 0.06 : 0.25 + rnd() * 0.35, at: 0.05 + rnd() * 0.25, fall: !ri && rnd() < 0.25, fd: 0.5 + rnd() * 0.9, spin: (rnd() - 0.5) * 2, base: m.position.clone() }); } });
  return list;
}
var broken = stage({ sub: 'BROKEN TABLE', color: '#c89a88', ink: '#ff8a6a', fumble: true, key: '#ff6a3a', build: function (x) {
  var c = x.c, s = x.s, R = 1.4 * s, D = 2.6 * s;
  var fl = new T.MeshStandardMaterial({ color: '#120604', emissive: '#ff3a0a', emissiveIntensity: 0, roughness: 1 });
  var h = pit(x, R, D, { wall: '#5a4a40', glow: '#ff3a0a', floor: fl }); h.group.position.set(c.x, 0, c.z);
  var sl = slabs(x, c, R, s), Q = new T.Quaternion(), Q2 = new T.Quaternion();
  // The glow under the slabs: it shows only through the cracks and round tipped edges.
  var under = x.add(decal(spriteTex(T), 4.2 * R, true)); under.material.color.set('#ff4a12'); under.position.set(c.x, 0.004, c.z);
  var lava = x.add(new T.PointLight('#ff5a1a', 0, 6 * s, 1.1));
  // Chunks of the table's edge that break away and tumble into the hole.
  var N = 12, cg = new T.DodecahedronGeometry(1, 0), cm = new T.MeshStandardMaterial({ color: '#2a2420', roughness: 0.9, flatShading: true }), chunks = new T.InstancedMesh(cg, cm, N);
  chunks.castShadow = true; chunks.receiveShadow = true; chunks.frustumCulled = false; x.add(chunks);
  var list = []; for (var i = 0; i < N; i++) list.push({ a: i / N * 6.283 + rnd() * 0.3, sz: new T.Vector3(0.24 + rnd() * 0.2, 0.16 + rnd() * 0.1, 0.18 + rnd() * 0.14).multiplyScalar(s), drop: 0.25 + rnd() * 1.4, spin: new T.Vector3(rnd() - 0.5, rnd() - 0.5, rnd() - 0.5).normalize(), w: 2 + rnd() * 4 });
  var dust = cloud(x.st, { n: 22, tex: PIC.mist, color: '#6a5a4e', center: 0.5, drag: 0.6, g: 0.2 * s, fade: 0.5, op: 0.55,
    spawn: function () { var a = rnd() * 6.283, r = R * (1 + rnd() * 0.5); return { p: [c.x + Math.cos(a) * r, 0.15 * s, c.z + Math.sin(a) * r], v: [Math.cos(a) * 0.9 * s, 0.4 * s, Math.sin(a) * 0.9 * s], size: (0.9 + rnd() * 0.6) * s, grow: 1.5, life: 2 + rnd(), delay: rnd() * 0.6, spin: (rnd() - 0.5) * 0.5, f0: rnd() * 16, rate: 0 }; } });
  x.drop(function () { dust.drop(); });
  var sh = x.add(shade(10 * s, '#040202')); sh.position.set(c.x, 0.003, c.z);
  var M = new T.Matrix4(), Q = new T.Quaternion(), P = new T.Vector3();
  return function (x) {
    var e = x.e, k = x.k, open = backOut(clamp01(e / 0.35)), glow = smooth(0.1, 0.8, e) * k * (0.85 + 0.15 * Math.sin(x.t * 3.1));
    h.group.scale.set(Math.max(0.001, open * k), 1, Math.max(0.001, open * k)); fl.emissiveIntensity = 1.6 * glow; h.wall.material.emissiveIntensity = 0.12 * glow;
    under.material.opacity = 0.4 * glow;
    sl.forEach(function (q) { var u = backOut(clamp01((e - q.at) / 0.35)), jolt = 0.02 * Math.sin(x.t * 31 + q.a * 5) * hump(e, q.at, q.at + 0.05, q.at + 0.4, q.at + 0.8);
      Q.setFromAxisAngle(q.t, -(q.tilt * u + jolt) * k); q.m.position.copy(q.base);
      if (q.fall && e > q.fd) { var f = clamp01((e - q.fd) / 0.8); q.m.position.x += (c.x - q.base.x) * 0.45 * f; q.m.position.z += (c.z - q.base.z) * 0.45 * f; q.m.position.y -= f * f * 2.4 * s; Q2.setFromAxisAngle(q.t, -q.spin * f * 2); Q.multiply(Q2); }
      q.m.quaternion.copy(Q); q.m.visible = e > -0.05 && !(q.fall && e > q.fd + 0.8); });
    list.forEach(function (q, i) { var fall = clamp01((e - q.drop) / 0.9), r = R * (1.05 - 0.4 * fall);
      P.set(c.x + Math.cos(q.a) * r, 0.05 * s - fall * fall * D * 0.8, c.z + Math.sin(q.a) * r); Q.setFromAxisAngle(q.spin, fall * q.w).multiply(new T.Quaternion().setFromAxisAngle(UP, -q.a));
      M.compose(P, Q, q.sz.clone().multiplyScalar(e > 0 ? k * (fall < 1 ? 1 : 0) : 0)); chunks.setMatrixAt(i, M); }); chunks.instanceMatrix.needsUpdate = true;
    // The die drops in a beat after the floor goes, catches, and settles half swallowed.
    var f = smooth(0.2, 0.75, e), catchUp = hump(e, 0.7, 0.78, 0.82, 1.0) * 0.12 * s;
    x.die.group.position.y = x.rest - (1.05 * s * f - catchUp) * k;
    x.die.group.quaternion.copy(x.q0).premultiply(new T.Quaternion().setFromAxisAngle(new T.Vector3(1, 0, 0.5).normalize(), 0.5 * f + 0.06 * Math.sin(x.t * 8) * hump(e, 0.7, 0.8, 1.2, 1.6)));
    lava.position.set(c.x, -0.9 * s, c.z); lava.intensity = 26 * glow;
    dust.step(x.dt, e > 0 ? k : 0, false); sh.material.opacity = 0.75 * x.night;
    x.key.position.set(c.x + 1.5 * s, 3 * s, c.z + 1.5 * s); x.key.intensity = 6 * x.night; shadeDie(x.die, 1 - 0.2 * f);
    if (e > 0.2) x.once('m', function () { x.fx(spray(x.st, { n: 70, colors: ['#ff8a3a', '#ffb05a', '#ff4a1a'], size: s * 0.045, life: [1.2, 2.4], drag: 0.6, g: -0.8, blend: 'add',
      spawn: function (j, r) { var a = r() * 6.283, rr = r() * R * 0.8; return { p: [c.x + Math.cos(a) * rr, -0.6 * s, c.z + Math.sin(a) * rr], v: [(r() - 0.5) * 0.6 * s, (1.4 + r() * 1.6) * s, (r() - 0.5) * 0.6 * s], delay: r() * 2.5 }; } })); });
  };
} });
// Another 1: the table tilts toward the hole; it slides to the broken rim and teeters on the edge.
var brokenEcho = echoStage(function (x) {
  var s = x.s, to = x.clearTo(x.p0.clone().addScaledVector(x.dir, -Math.max(0, x.dist - 3.3 * x.gs - 1.1 * s)));
  var groove = x.add(shade(1, '#000000'));
  return function (x) {
    var u = smooth(0.15, 0.85, x.t), P = x.p0.clone().lerp(to, u), teeter = hump(x.t, 0.8, 0.9, 2.6, 3.6);
    x.die.group.position.set(P.x, x.rest - 0.12 * s * u, P.z);
    x.die.group.quaternion.copy(x.q0).premultiply(new T.Quaternion().setFromAxisAngle(x.side, 0.6 * u + 0.18 * Math.sin(x.t * 5) * teeter * Math.exp(-(x.t - 0.8) * 0.5)));
    var mid = x.p0.clone().lerp(to, 0.5); groove.position.set(mid.x, 0.004, mid.z); groove.rotation.z = Math.atan2(to.z - x.p0.z, -(to.x - x.p0.x)); groove.scale.set(x.p0.distanceTo(to) * u + 0.01, 0.5 * s, 1); groove.material.opacity = 0.35 * u * x.k;
    shadeDie(x.die, 1 - 0.2 * u);
  };
}, BEAT);

// From the void: a round hole opens onto nothing under the die. Tentacles rise out of it, sway over
// the die, then slap down across its top and drag it half into the dark. Nothing passes through a die:
// tentacles rest on the top of the die, never through it.
// Wet green skin with a bright rim where it turns away from the eye, so a tentacle stands out against a dark
// die and the dark pit instead of melting into them.
var tentMat = function () { var t = TEN.tentacle.clone(); t.wrapS = t.wrapT = T.RepeatWrapping; t.needsUpdate = true;
  var m = new T.MeshPhysicalMaterial({ map: t, color: '#3f9a66', emissive: '#5aff6a', emissiveMap: t, emissiveIntensity: 0.3, roughness: 0.4, metalness: 0, clearcoat: 0.6, clearcoatRoughness: 0.3 });
  m.onBeforeCompile = function (sh) { sh.fragmentShader = sh.fragmentShader.replace('#include <emissivemap_fragment>', '#include <emissivemap_fragment>\n float tRim = pow(1.0 - abs(dot(normalize(normal), normalize(vViewPosition))), 2.5); totalEmissiveRadiance += vec3(0.45, 1.0, 0.5) * tRim * 0.65;'); };
  m.customProgramCacheKey = function () { return 'tentRim'; };
  return m; };
var voidF = stage({ sub: 'FROM THE VOID', color: '#b8a4d8', ink: '#9aff8a', fumble: true, key: '#8aff7a', build: function (x) {
  var c = x.c, s = x.s, R = 2.2 * s, D = 1.4 * s;
  var vt = TEN.void.clone(); vt.needsUpdate = true; var fm = new T.MeshBasicMaterial({ map: vt, color: '#ffffff' });
  var h = pit(x, R, D, { wall: '#000000', glow: '#2a1a3a', floor: fm, jag: 0.25 }); h.group.position.set(c.x, 0, c.z); h.wall.material.roughness = 1; h.wall.material.envMapIntensity = 0;
  var edge = new T.Mesh(new T.TorusGeometry(1, 0.02, 8, 96), addMat({ color: '#8aff7a', opacity: 0 })); edge.rotation.x = Math.PI / 2; x.add(edge); edge.position.set(c.x, 0.01, c.z);
  var sh = x.add(shade(11 * s, '#04020a')); sh.position.set(c.x, 0.003, c.z);
  var below = x.add(new T.PointLight('#7aff6a', 0, 6 * s, 1.0));
  var N = 4, ts = [];
  for (var i = 0; i < N; i++) { var v = vine(x.st, 2.6 * s, 90, tentMat()); x.drop(v.drop); ts.push({ v: v, a: i / N * 6.283 + 0.6, ph: rnd() * 6, h: (2.4 + rnd() * 0.6) * s, at: 0.2 + i * 0.12, land: 1.05 + i * 0.06 }); }
  return function (x) {
    var e = x.e, k = x.k, open = backOut(clamp01(e / 0.45)), d = x.die.group.position;
    h.group.scale.set(Math.max(0.001, open * k), 1, Math.max(0.001, open * k)); h.floor.rotation.z = x.t * 0.3; h.wall.material.emissiveIntensity = 0.6 * open * k;
    edge.scale.set(R * open + 0.001, R * open + 0.001, 1); edge.material.opacity = 0.7 * open * k * (0.8 + 0.2 * Math.sin(x.t * 2.3));
    var sink = smooth(1.5, 3.4, e), slap = hump(e, 1.2, 1.28, 1.32, 1.5);
    d.y = x.rest - (1.0 * s * sink + 0.06 * s * slap) * k;
    x.die.group.quaternion.copy(x.q0).premultiply(new T.Quaternion().setFromAxisAngle(new T.Vector3(1, 0, 0.3).normalize(), 0.3 * sink));
    var topY = d.y + 1.0 * s;
    ts.forEach(function (q, i) {
      var g = out3(clamp01((e - q.at) / 0.6)), down = smooth(q.land - 0.25, q.land, e), ca = Math.cos(q.a), sa = Math.sin(q.a);
      var root = new T.Vector3(c.x + ca * 1.4 * s, -1.3 * s, c.z + sa * 1.4 * s), sway = Math.sin(x.t * 1.6 + q.ph) * 0.35 * s * (1 - down);
      // Up: a tall curve standing in the hole. Down: it bends over and its tip lies across the die's top.
      var mid = new T.Vector3(c.x + ca * 1.7 * s - sa * sway, 0.2 * s + 0.4 * q.h * (1 - down), c.z + sa * 1.7 * s + ca * sway);
      var upTip = new T.Vector3(c.x + ca * 1.9 * s - sa * sway * 2, q.h, c.z + sa * 1.9 * s + ca * sway * 2);
      var arch = new T.Vector3(d.x + ca * 1.25 * s, topY + 0.55 * s, d.z + sa * 1.25 * s), rest = new T.Vector3(d.x + ca * 0.25 * s, topY + 0.12 * s, d.z + sa * 0.25 * s);
      var tip = upTip.clone().lerp(rest, down), crest = upTip.clone().lerp(arch, down);
      var pts = [root, new T.Vector3(c.x + ca * 1.6 * s, -0.6 * s, c.z + sa * 1.6 * s), mid, crest, tip];
      q.v.set(new T.CatmullRomCurve3(pts, false, 'centripetal'), g * k, 0.36 * s);
    });
    below.position.set(c.x, -0.4 * s, c.z); below.intensity = 10 * open * k * (0.85 + 0.15 * Math.sin(x.t * 1.6));
    sh.material.opacity = 0.85 * x.night; x.key.position.set(c.x + 1 * s, 2.6 * s, c.z + 1.2 * s); x.key.intensity = 9 * x.night; shadeDie(x.die, 1 - 0.3 * sink);
  };
} });
// Another 1: a tentacle rises out of the hole, arches high over the table, lands on top of it and drags it
// to the rim, stopping short of the other dice.
var voidEcho = echoStage(function (x) {
  var s = x.s, v = vine(x.st, 2.6 * s, 110, tentMat()), to = x.clearTo(x.p0.clone().addScaledVector(x.dir, -Math.max(0, x.dist - 2.2 * x.gs - 1.15 * s)));
  x.drop(v.drop);
  return function (x) {
    var u = drag(x, to, 0.95, 1.0, 0.4), p = x.die.group.position, reach = out3(clamp01(x.t / 0.8));
    var root = new T.Vector3(x.gc.x, -1.2 * x.gs, x.gc.z).addScaledVector(x.dir, 1.4 * x.gs);
    var rim = new T.Vector3(x.gc.x, 0.3 * x.gs, x.gc.z).addScaledVector(x.dir, 2.0 * x.gs);
    var top = new T.Vector3(p.x, p.y + 1.05 * s, p.z), high = rim.clone().lerp(top, 0.5); high.y = Math.max(rim.y, top.y) + 1.6 * s;
    var pts = [root, rim, high, top.clone().addScaledVector(x.dir, 0.6 * s).setY(top.y + 0.35 * s), top];
    v.set(new T.CatmullRomCurve3(pts, false, 'centripetal'), reach * x.k, 0.24 * x.gs);
    shadeDie(x.die, 1 - 0.3 * u);
  };
}, BEAT);

// ---- Chains: iron links laid along a curve, each turned a quarter from the last.
function chain(x, n, s) {
  // Thick, pale iron, so the links catch the light and hold their shape at board size.
  var geo = new T.TorusGeometry(0.17 * s, 0.058 * s, 8, 16), mat = new T.MeshStandardMaterial({ color: '#a4a8b4', metalness: 1, roughness: 0.3, envMapIntensity: 1.8 });
  var mesh = new T.InstancedMesh(geo, mat, n); mesh.castShadow = true; mesh.frustumCulled = false; x.add(mesh);
  var M = new T.Matrix4(), Q = new T.Quaternion(), Q2 = new T.Quaternion(), P = new T.Vector3(), Tn = new T.Vector3(), S = new T.Vector3(1, 1, 1), Z = new T.Vector3(1, 0, 0);
  return { set: function (curve, shown) {
    for (var i = 0; i < n; i++) { var u = (i + 0.5) / n; if (u > shown) { M.makeScale(0, 0, 0); mesh.setMatrixAt(i, M); continue; }
      curve.getPointAt(u, P); curve.getTangentAt(u, Tn); Q.setFromUnitVectors(Z, Tn); Q2.setFromAxisAngle(Tn, (i % 2) * Math.PI / 2 + 0.3); Q.premultiply(Q2); S.set(1.25, 1, 1); M.compose(P, Q, S); mesh.setMatrixAt(i, M); }
    mesh.instanceMatrix.needsUpdate = true;
  } };
}
function span(a, b, sag) { var m = a.clone().lerp(b, 0.5); m.y -= sag; return new T.QuadraticBezierCurve3(a, m, b); }
// Bound in chains: iron stakes punch up round the die and chains lash it down tight.
var chains = stage({ sub: 'BOUND IN CHAINS', color: '#b0b4c0', ink: '#ff5a4a', fumble: true, key: '#c0c8e0', build: function (x) {
  var c = x.c, s = x.s, n = 4, cs = [], stakes = [];
  var sg = new T.ConeGeometry(0.24 * s, 1.3 * s, 6); sg.translate(0, 0.65 * s, 0); var sm = new T.MeshStandardMaterial({ color: '#7a7c86', metalness: 0.95, roughness: 0.35, emissive: '#ff3a10', emissiveIntensity: 0 });
  for (var i = 0; i < n; i++) { var a = i / n * 6.283 + 0.4; cs.push({ ch: chain(x, 16, s), a: a, at: 0.15 + i * 0.1 }); var st = x.add(new T.Mesh(sg, sm)); st.castShadow = true; st.position.set(c.x + Math.cos(a) * 2.9 * s, 0, c.z + Math.sin(a) * 2.9 * s); st.scale.setScalar(0.001); stakes.push(st); }
  var sh = x.add(shade(9 * s)); sh.position.set(c.x, 0.003, c.z);
  var red = x.add(new T.PointLight('#ff2a1a', 0, 4 * s, 1.2));
  // A heavy iron shackle snaps shut round the die where the chains meet, red-hot from the forge, then cools.
  var shk = x.add(new T.Mesh(new T.TorusGeometry(1.0 * s, 0.11 * s, 10, 48), new T.MeshStandardMaterial({ color: '#8a8c96', metalness: 1, roughness: 0.32, emissive: '#ff3010', emissiveIntensity: 0 })));
  shk.rotation.x = Math.PI / 2; shk.castShadow = true; shk.scale.setScalar(0.001);
  return function (x) {
    var e = x.e, k = x.k, d = x.die.group.position, taut = smooth(0.9, 1.25, e);
    red.position.set(d.x, 0.15 * s, d.z); red.intensity = 14 * k * taut * (0.85 + 0.15 * Math.sin(x.t * 3));
    cs.forEach(function (q, i) { if (e > q.at - 0.05) x.once('hit' + i, function () { var P = stakes[i].position; x.fx(spray(x.st, { n: 26, colors: ['#4a4038', '#6a5c50', '#2a241e'], size: s * 0.06, life: [0.5, 1.0], drag: 1.5, g: 9, blend: 'normal',
      spawn: function (j, r) { var a = r() * 6.283, v = (0.6 + r() * 1.4) * s; return { p: [P.x, 0.05 * s, P.z], v: [Math.cos(a) * v, (1 + r() * 2) * s, Math.sin(a) * v] }; } })); }); });
    cs.forEach(function (q, i) { var g = out3(clamp01((e - q.at) / 0.4)), st = stakes[i];
      st.scale.setScalar(Math.max(0.001, backOut(clamp01((e - q.at + 0.15) / 0.25)) * k)); st.rotation.z = 0.25 * Math.cos(q.a); st.rotation.x = -0.25 * Math.sin(q.a);
      var top = st.position.clone().setY(1.1 * s), on = new T.Vector3(d.x + Math.cos(q.a) * 1.0 * s, d.y + 0.15 * s, d.z + Math.sin(q.a) * 1.0 * s);
      q.ch.set(span(top, on, (0.9 - 0.85 * taut) * s), g * k); });
    // Pulled down hard when the chains go tight, then shuddering against them.
    var lock = backOut(clamp01((e - 0.95) / 0.3)), heat = (1 - smooth(1.4, 4, e)) * lock;
    shk.position.set(d.x, d.y + 0.15 * s, d.z); shk.scale.setScalar(Math.max(0.001, (1.5 - 0.5 * lock) * lock * k)); shk.material.emissiveIntensity = 1.4 * heat;
    sm.emissiveIntensity = 0.5 * hump(e, 0.15, 0.3, 0.7, 1.6);
    d.y = x.rest - 0.1 * s * taut * k; var jig = Math.sin(x.t * 37) * 0.03 * hump(e, 1.2, 1.25, 2, 2.6) + Math.sin(x.t * 23) * 0.012 * smooth(2, 3, e) * k;
    x.die.group.quaternion.copy(x.q0).premultiply(new T.Quaternion().setFromAxisAngle(new T.Vector3(1, 0, 0), jig));
    sh.material.opacity = 0.7 * x.night; x.key.position.set(c.x - 0.6 * s, 3 * s, c.z + 0.8 * s); x.key.intensity = 26 * x.night; shadeDie(x.die, 1 - 0.3 * taut); tintDie(x.die, '#ff2a1a', 0.06 * taut);
    if (taut > 0.95) x.once('k', function () { x.fx(spray(x.st, { n: 60, colors: ['#ffd08a', '#ff8a3a'], size: s * 0.04, life: [0.3, 0.7], drag: 1, g: 8, blend: 'add',
      spawn: function (j, r) { var a = (Math.floor(r() * 4) / 4) * 6.283 + 0.4, v = (1 + r() * 2) * s; return { p: [d.x + Math.cos(a) * 1.0 * s, d.y + 0.15 * s, d.z + Math.sin(a) * 1.0 * s], v: [Math.cos(a) * v + (r() - 0.5) * s, (1 + r() * 2) * s, Math.sin(a) * v + (r() - 0.5) * s] }; } })); });
  };
} });
// Another 1: a chain shoots from the bound die, catches it and drags it in, shackled to the first.
var chainsEcho = echoStage(function (x) {
  var s = x.s, ch = chain(x, 22, s), to = x.clearTo(x.p0.clone().addScaledVector(x.dir, -Math.max(0, x.dist - 2.4 * x.gs)));
  return function (x) {
    var shot = out3(clamp01(x.t / 0.45)), u = drag(x, to, 0.65, 0.7, 0.35), a = new T.Vector3(x.gc.x, x.gs * 0.9, x.gc.z).addScaledVector(x.dir, 0.6 * x.gs), b = x.die.group.position.clone().addScaledVector(x.dir, -0.6 * s);
    ch.set(span(a, b, (0.5 - 0.45 * smooth(0.5, 0.75, x.t) + 0.2 * smooth(1.35, 1.8, x.t)) * s), shot * x.k);
    shadeDie(x.die, 1 - 0.25 * u);
  };
}, BEAT);

// Candles snuffed: a ring of candles rises and lights round the die, then a cold wind puts them out one by one.
var candles = stage({ sub: 'CANDLES SNUFFED', color: '#a8b4c8', ink: '#ff4a3a', fumble: true, key: '#ffb060', build: function (x) {
  var c = x.c, s = x.s, N = 9, list = [], wax = new T.MeshStandardMaterial({ color: '#e8dcc4', roughness: 0.6, emissive: '#3a2410', emissiveIntensity: 0.4 });
  // Each candle is turned from a profile: a thick foot, a body, and a melted lip round a sunken top, with a
  // dark wick that glows as an ember for a moment after the flame goes out.
  var wick = new T.MeshStandardMaterial({ color: '#1a1410', roughness: 0.9, emissive: '#ff3a10', emissiveIntensity: 0 });
  for (var i = 0; i < N; i++) { var a = i / N * 6.283 + 0.2, h = (1.0 + rnd() * 0.8) * s, r = 0.22 * s;
    var prof = [[0, 0], [r * 1.12, 0], [r * 1.08, 0.06 * s], [r, 0.14 * s], [r * 0.98, h - 0.1 * s], [r * 1.04, h - 0.03 * s], [r * 0.9, h], [r * 0.55, h - 0.06 * s], [0, h - 0.07 * s]].map(function (q) { return new T.Vector2(q[0], q[1]); });
    var g = new T.LatheGeometry(prof, 16);
    var m = x.add(new T.Mesh(g, wax)); m.castShadow = true; m.receiveShadow = true; m.position.set(c.x + Math.cos(a) * 1.75 * s, 0, c.z + Math.sin(a) * 1.75 * s); m.scale.set(1, 0.001, 1);
    var wm = wick.clone(), wk = new T.Mesh(new T.CylinderGeometry(0.025 * s, 0.025 * s, 0.16 * s, 6), wm); wk.position.y = h - 0.02 * s; m.add(wk);
    var ft = frameTex(PIC.flame), fm = new T.SpriteMaterial({ map: ft, color: '#ffb04a', transparent: true, opacity: 0, depthWrite: false, toneMapped: false }); Object.assign(fm, ADD);
    var f = x.add(new T.Sprite(fm)); f.center.set(0.5, 0.08);
    var l = x.add(new T.PointLight('#ffa04a', 0, 3.2 * s, 1.3));
    list.push({ m: m, wm: wm, h: h + 0.06 * s, a: a, f: f, ft: ft, l: l, out: 0.9 + ((i * 4) % N) * 0.22, ph: rnd() * 16 }); }
  var smoke = cloud(x.st, { n: 54, tex: PIC.mist, color: '#8a8c94', center: 0.5, drag: 0.4, g: 0.2 * s, fade: 0.5, op: 0.32,
    spawn: function (j) { var q = list[j % N]; return { p: [q.m.position.x, q.h + 0.1 * s, q.m.position.z], v: [0.3 * s, 0.6 * s, 0.1 * s], size: (0.25 + rnd() * 0.2) * s, grow: 3, life: 2.4 + rnd(), delay: q.out + x.E0 + 0.05 + Math.floor(j / N) * 0.25, spin: (rnd() - 0.5), f0: rnd() * 16, rate: 0 }; } });
  var wind = cloud(x.st, { n: 26, tex: PIC.mist, color: '#9ab0d0', center: 0.5, add: true, drag: 0, fade: 0.4, op: 0.5,
    spawn: function () { return { p: [c.x - 4 * s, (0.3 + rnd() * 0.8) * s, c.z + (rnd() - 0.5) * 4 * s], v: [3.2 * s, 0, 0.4 * s], size: (1.2 + rnd() * 0.8) * s, grow: 0.6, life: 2.4, delay: 0.75 + rnd() * 1.6, spin: 0.2, f0: rnd() * 16, rate: 0 }; } });
  x.drop(function () { smoke.drop(); wind.drop(); });
  var sh = x.add(shade(10 * s)); sh.position.set(c.x, 0.003, c.z);
  return function (x) {
    var e = x.e, k = x.k, lit = 0;
    list.forEach(function (q) {
      var rise = backOut(clamp01((e + 0.3) / 0.4)) * k, on = smooth(0.1, 0.3, e) * (1 - smooth(q.out - 0.1, q.out + 0.1, e)) * k, fl = 0.85 + 0.15 * Math.sin(x.t * 13 + q.ph) * Math.sin(x.t * 7 + q.ph);
      q.m.scale.y = Math.max(0.001, rise); q.m.visible = rise > 0.02; q.f.position.set(q.m.position.x, q.h * rise, q.m.position.z);
      var lean = smooth(q.out - 0.35, q.out, e); q.f.material.rotation = -0.6 * lean; q.f.scale.set(0.42 * s * (1 - 0.3 * lean), 0.95 * s * fl * (1 - 0.5 * lean), 1);
      q.f.material.opacity = on; setFrame(q.ft, q.ph + x.t * 16); q.l.position.set(q.m.position.x, q.h * rise + 0.3 * s, q.m.position.z); q.l.intensity = 6 * on * fl; lit += on;
      q.wm.emissiveIntensity = 2.4 * hump(e, q.out, q.out + 0.1, q.out + 0.8, q.out + 2.2) * k * (0.75 + 0.25 * Math.sin(x.t * 9 + q.ph));
    });
    smoke.step(x.dt, k, false); wind.step(x.dt, k, false);
    sh.material.opacity = 0.8 * x.night; var left = lit / N;
    wax.emissiveIntensity = 0.25 + 0.5 * left * smooth(0.1, 0.3, e);
    x.key.position.set(c.x, 1.4 * s, c.z); x.key.intensity = 12 * x.night * left;
    shadeDie(x.die, 1 - 0.4 * (1 - left) * smooth(0, 1, e)); tintDie(x.die, '#ff2a1a', 0.08 * (1 - left) * smooth(1, 2, e));
  };
} });
// Another 1: the wind catches it too; it skids, and smoke from the dead candles coils round it.
var candlesEcho = echoStage(function (x) {
  var s = x.s, to = x.p0.clone().add(new T.Vector3(0.9 * s, 0, 0.15 * s));
  var sm = cloud(x.st, { n: 14, tex: PIC.mist, color: '#6a6c74', center: 0.5, drag: 0.5, g: 0.1 * s, fade: 0.5, op: 0.55,
    spawn: function (j) { var a = j / 14 * 6.283; return { p: [x.p0.x + 0.9 * s + Math.cos(a) * 0.9 * s, (0.2 + j * 0.05) * s, x.p0.z + Math.sin(a) * 0.9 * s], v: [-Math.sin(a) * 0.8 * s, 0.3 * s, Math.cos(a) * 0.8 * s], size: 0.5 * s, grow: 2, life: 3, delay: 0.6 + j * 0.06, spin: 0.5, f0: j, rate: 0 }; } });
  x.drop(function () { sm.drop(); });
  return function (x) {
    var u = smooth(0.2, 0.7, x.t), P = x.p0.clone().lerp(to, u); x.die.group.position.set(P.x, x.rest, P.z);
    x.die.group.quaternion.copy(x.q0).premultiply(new T.Quaternion().setFromAxisAngle(new T.Vector3(0, 0, -1), 0.25 * Math.sin(Math.PI * u)));
    sm.step(x.dt, x.k, false); shadeDie(x.die, 1 - 0.35 * smooth(0.6, 1.6, x.t));
  };
}, BEAT);

// Void hunger: a point of nothing opens in the air beside the die. It drinks the light from the room, a ring of
// violet matter spins round it, dust and colour are dragged up into it, and the die is lifted toward it.
// Then it blinks shut and drops the die back on the table, grey and dead.
function discTex() {
  var cv = document.createElement('canvas'); cv.width = cv.height = 256; var g = cv.getContext('2d'), c = 128;
  var gr = g.createRadialGradient(c, c, 40, c, c, 128); gr.addColorStop(0, 'rgba(255,255,255,0)'); gr.addColorStop(0.08, 'rgba(255,255,255,1)'); gr.addColorStop(0.35, 'rgba(255,255,255,.45)'); gr.addColorStop(1, 'rgba(255,255,255,0)');
  g.fillStyle = gr; g.fillRect(0, 0, 256, 256); g.globalCompositeOperation = 'destination-out';
  for (var i = 0; i < 70; i++) { var r = 46 + Math.random() * 80, a = Math.random() * 6.283; g.strokeStyle = 'rgba(0,0,0,' + (0.2 + Math.random() * 0.5) + ')'; g.lineWidth = 1 + Math.random() * 3; g.beginPath(); g.arc(c, c, r, a, a + 0.4 + Math.random() * 1.6); g.stroke(); }
  var t = new T.CanvasTexture(cv); t.colorSpace = T.SRGBColorSpace; return t;
}
// A stream of motes torn off a die and wound into the eye along a tightening spiral.
function stream(x, n, color, size) {
  var pp = new Float32Array(n * 3), ph = [], g = new T.BufferGeometry(); for (var i = 0; i < n; i++) ph.push({ o: rnd(), a: rnd() * 6.283, w: 0.6 + rnd() * 0.8 });
  g.setAttribute('position', new T.BufferAttribute(pp, 3));
  var m = new T.PointsMaterial({ map: spriteTex(T), color: color, size: x.st.ptSize(size), transparent: true, opacity: 0, depthWrite: false, toneMapped: false }); Object.assign(m, ADD);
  var pts = x.add(new T.Points(g, m)); pts.frustumCulled = false; var A = new T.Vector3(), Bv = new T.Vector3(), side = new T.Vector3(), up = new T.Vector3();
  return function (from, to, t, op, r0) {
    Bv.subVectors(to, from); side.crossVectors(Bv, UP).normalize(); up.crossVectors(side, Bv).normalize();
    for (var i = 0; i < n; i++) { var q = ph[i], u = (q.o + t * 0.55 * q.w) % 1, rr = r0 * (1 - u) * (1 - u), a = q.a + u * 14;
      A.copy(from).lerp(to, u * u * (3 - 2 * u)).addScaledVector(side, Math.cos(a) * rr).addScaledVector(up, Math.sin(a) * rr); pp[i * 3] = A.x; pp[i * 3 + 1] = A.y; pp[i * 3 + 2] = A.z; }
    g.attributes.position.needsUpdate = true; m.opacity = op;
  };
}
var hunger = stage({ sub: 'VOID HUNGER', color: '#c8b0ff', ink: '#b07aff', fumble: true, key: '#7a4aff', dark: 1, build: function (x) {
  var c = x.c, s = x.s, H = 1.9 * s, eye = new T.Vector3(c.x + 0.4 * s, H, c.z - 2.6 * s), dt = discTex();
  var hole = x.add(new T.Mesh(new T.SphereGeometry(1, 40, 24), new T.MeshBasicMaterial({ color: '#000000' })));
  var rim = x.add(glowSprite('#9a5aff', 1)), disc = x.add(new T.Mesh(new T.PlaneGeometry(1, 1), addMat({ map: dt, color: '#b07aff', opacity: 0, side: T.DoubleSide })));
  var disc2 = x.add(new T.Mesh(new T.PlaneGeometry(1, 1), addMat({ map: dt, color: '#ff7ad8', opacity: 0, side: T.DoubleSide })));
  var under = x.add(shade(9 * s, '#000000')); under.position.set(c.x, 0.003, c.z);
  var glow = x.add(new T.PointLight('#a06aff', 0, 6 * s, 1.2));
  // Dust and motes torn up off the table and spiralling into the eye.
  var N = 140, pp = new Float32Array(N * 3), ps = [];
  for (var i = 0; i < N; i++) ps.push({ a: rnd() * 6.283, r: (1.2 + rnd() * 3.2) * s, d: rnd() * 1.6, sp: 0.9 + rnd() * 0.8 });
  var pg = new T.BufferGeometry(); pg.setAttribute('position', new T.BufferAttribute(pp, 3));
  var pm = new T.PointsMaterial({ map: spriteTex(T), color: '#c8a8ff', size: x.st.ptSize(s * 0.07), transparent: true, opacity: 0, depthWrite: false, toneMapped: false }); Object.assign(pm, ADD);
  var dust = x.add(new T.Points(pg, pm)); dust.frustumCulled = false;
  var shut = 3.0, own = stream(x, 140, '#e0c4ff', 0.08 * s), veins = x.add(decal(G2.burst_crack, 5 * s, true)); veins.material.color.set('#9a4aff');
  var pop = x.add(glowSprite('#c89aff', 1));
  return function (x) {
    var e = x.e, k = x.k, open = backOut(clamp01(e / 0.5)) * (1 - smooth(shut, shut + 0.12, e)) * k, pull = smooth(0.4, 2.6, e) * (1 - smooth(shut, shut + 0.05, e));
    var R = 0.42 * s * open * (1 + 0.04 * Math.sin(x.t * 9));
    hole.position.copy(eye); hole.scale.setScalar(Math.max(0.001, R)); hole.visible = R > 0.002;
    rim.position.copy(eye); rim.scale.setScalar(R * 4.5 + 0.001); rim.material.opacity = 0.75 * open;
    // The ring lies tilted toward the viewer and spins; a second, hotter one turns the other way.
    disc.position.copy(eye); disc.rotation.set(-1.15, 0.2, x.t * 1.6); disc.scale.setScalar(R * 6.5 + 0.001); disc.material.opacity = 0.85 * open;
    disc2.position.copy(eye); disc2.rotation.set(-1.25, -0.15, -x.t * 2.3); disc2.scale.setScalar(R * 4.2 + 0.001); disc2.material.opacity = 0.5 * open;
    for (var i = 0; i < N; i++) { var q = ps[i], u = ((e - q.d) * 0.45 * q.sp) % 1; if (e < q.d || open <= 0) { pp[i * 3 + 1] = -99; continue; }
      var r = q.r * (1 - u) * (1 - u) + 0.3 * R, a = q.a + u * u * 9, y = u * u * H; pp[i * 3] = eye.x + Math.cos(a) * r; pp[i * 3 + 1] = Math.min(y, H); pp[i * 3 + 2] = eye.z + Math.sin(a) * r; }
    pg.attributes.position.needsUpdate = true; pm.opacity = 0.85 * open;
    // Lifted toward the eye, turning slowly; dropped hard when it shuts.
    var d = x.die.group, lift = 0.95 * s * pull * k, fall = e > shut ? Math.min(1, (e - shut) / 0.22) : 0;
    var drift = 0.3 * pull * (1 - fall); d.position.x = c.x + (eye.x - c.x) * drift; d.position.z = c.z + (eye.z - c.z) * drift;
    d.position.y = x.rest + lift * (1 - fall * fall) + 0.03 * s * Math.sin(x.t * 13) * pull;
    if (fall >= 1) d.position.y = x.rest + 0.05 * s * hump(e, shut + 0.22, shut + 0.26, shut + 0.3, shut + 0.42);
    d.quaternion.copy(x.q0).premultiply(new T.Quaternion().setFromAxisAngle(new T.Vector3(0.4, 1, 0.2).normalize(), 1.6 * pull));
    if (fall >= 1) x.once('thud', function () { x.fx(spray(x.st, { n: 40, colors: ['#6a6070', '#3a3440'], size: s * 0.07, life: [0.5, 1.0], drag: 2, g: 3, blend: 'normal',
      spawn: function (j, r) { var a = r() * 6.283, v = (1 + r() * 1.5) * s; return { p: [c.x + Math.cos(a) * 0.6 * s, 0.1 * s, c.z + Math.sin(a) * 0.6 * s], v: [Math.cos(a) * v, 0.4 * s, Math.sin(a) * v] }; } })); });
    under.material.opacity = 0.85 * x.night; under.position.set(eye.x, 0.003, eye.z);
    own(new T.Vector3(d.position.x, d.position.y + 0.3 * s, d.position.z), eye, x.t, 0.9 * open * smooth(0.4, 0.9, e), 0.7 * s);
    // Violet cracks creep across the table under the die, pointing to the eye.
    veins.position.set(c.x + (eye.x - c.x) * 0.3, 0.006, c.z + (eye.z - c.z) * 0.3); veins.scale.setScalar(0.3 + 0.7 * smooth(0.3, 1.8, e)); veins.material.opacity = 0.6 * open * (0.8 + 0.2 * Math.sin(x.t * 4));
    // It shuts with one soft violet pop.
    var pk = hump(e, shut, shut + 0.06, shut + 0.1, shut + 0.45); pop.position.copy(eye); pop.scale.setScalar((1.5 + 4 * smooth(shut, shut + 0.45, e)) * s); pop.material.opacity = 0.8 * pk * k;
    glow.position.copy(eye); glow.intensity = 16 * open * (0.85 + 0.15 * Math.sin(x.t * 5));
    x.key.position.set(c.x, H + 0.3 * s, c.z + 0.2 * s); x.key.intensity = 3 * x.night * open;
    shadeDie(x.die, 1 - 0.55 * smooth(0.5, 2.5, e)); tintDie(x.die, '#5a2a9a', 0.1 * open);
  };
} });
// Another 1: it is dragged across the table toward the eye, tipping as it goes, and stops short of the others.
var hungerEcho = echoStage(function (x) {
  var s = x.s, to = x.clearTo(x.p0.clone().addScaledVector(x.dir, -Math.max(0, x.dist - 1.6 * x.gs - 1.1 * s)));
  var streak = x.add(glowSprite('#b08aff', 1.2 * s)), mine = stream(x, 80, '#e0c4ff', 0.07 * s), eye = new T.Vector3(x.gc.x + 0.4 * x.gs, 1.9 * x.gs, x.gc.z - 2.6 * x.gs);
  var shut = 3.0 - (BEAT - 0.55) - 0.1 * x.order;
  return function (x) {
    var u = drag(x, to, 0.2, 1.6, 0.45), p = x.die.group.position;
    mine(new T.Vector3(p.x, p.y + 0.3 * s, p.z), eye, x.t + x.order, 0.7 * x.k * smooth(0, 0.5, x.t) * (1 - smooth(shut, shut + 0.1, x.t)), 0.5 * s);
    streak.position.set(p.x, p.y + 0.3 * s, p.z); streak.material.opacity = 0.35 * hump(x.t, 0.2, 0.5, 1.4, 1.9) * x.k;
    shadeDie(x.die, 1 - 0.4 * u);
  };
}, BEAT);

var WHAT = {
  wilt: ['Wilting garden', 'A flower opens round the die for a heartbeat, then browns and dies as rot spreads under a sickly light.', 'A dead brown vine crawls out, coils round this die and drags it toward the rot.', wilt, wiltEcho],
  brokentable: ['Broken table', 'The tabletop breaks into solid slabs round the die; heat glows through the cracks and the die sinks into the hole.', 'This die slides toward the broken patch and teeters at its edge.', broken, brokenEcho],
  void: ['From the void', 'A hole to nowhere opens under the die; tentacles rise, slap down across it and drag it half into the dark.', 'A tentacle arches out of the hole, lands on this die and hauls it to the rim.', voidF, voidEcho],
  chains: ['Bound in chains', 'Iron stakes punch up round the die and chains lash it down tight under a red glow.', 'A chain shoots out, catches this die and drags it in, shackled to the first.', chains, chainsEcho],
  candles: ['Candles snuffed', 'A ring of candles rises and lights round the die, then a cold wind puts them out one by one.', 'The wind catches this die too; it skids, and smoke coils round it.', candles, candlesEcho],
  voidhunger: ['Void hunger', 'A point of nothing opens beside the die, drinks the light and lifts the die toward it, then shuts and drops it grey.', 'This die is dragged toward the dark, a stream of light torn off it.', hunger, hungerEcho]
};
Object.keys(WHAT).forEach(function (k) {
  var w = WHAT[k];
  registerCrit(k, { name: w[0], kind: 'fail', what: w[1], fx: w[3], beat: BEAT, peak: BEAT + 1.5, echo: w[4], echoWhat: w[2] });
});
