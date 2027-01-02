// ---------- The Warded dice's crits ----------
// On a 20 the armillary ward, where rings of sigils spin round the die like a gyroscope and lock flat
// into one great circle on the table, or the rune heart, where the die opens into floating plates round
// a blazing rune-cut core and snaps shut. On a 1 the broken ward, where a ward sputters round the die
// and shatters onto the table, or the misfire, where a spell gathers over the die, curdles black and
// bursts in its face.
import { registerCrit, splitDie, wholeDie } from '../engine.js';
import { stage, echoStage, rnd, UP, T, smooth, hump, glowNumeral, clamp01, backOut, shade, spray, shadeDie, tintDie, underMask } from './stage3d.js';
import { cloud, PIC } from './fx3d.js';
import { annulus, arcPiece, wardMat, tileGeo, tileMat, shardGeo, shardMat, setGlow, glowOf } from './wardkit.js';

var FLAT = new T.Quaternion();
function axisQ(x, y, z) { return new T.Quaternion().setFromUnitVectors(UP, new T.Vector3(x, y, z).normalize()); }
function lerp(a, b, f) { return a + (b - a) * f; }
function ease3(f) { f = clamp01(f); return f * f * (3 - 2 * f); }
// A ward ring: dark worked metal, its glyphs lit. Returns the pivot (place and turn it) and the mesh
// inside it (spin it about its own axis).
function ring(x, r, w, glow, seed, rep, th) {
  var s = x.s, mat = wardMat(T, glow, seed, rep); mat.emissiveIntensity = 0;
  var m = new T.Mesh(annulus(T, (r - w) * s, r * s, (th || 0.12) * s, 96), mat); m.castShadow = true; m.receiveShadow = true;
  var piv = new T.Group(); piv.add(m); piv.scale.setScalar(0.001); x.add(piv);
  return { piv: piv, m: m, mat: mat };
}
// On a pale die the number is dark ink, and light added over it only washes it out: there the number
// glows in the colour's own dark burn, faintly, and stays dark.
function numGlow(die, fi, col, a) { if (die.th && die.th.light) glowNumeral(die, fi, die.th.burn, a * 0.5); else glowNumeral(die, fi, col, a); }
function wstage(o) {
  var b = o.build;
  o.build = function (x) { var tick = b(x); return function (x) { if (x.t > 0.08 && x.die.th && x.die.th.light) x.once('pale', function () { numGlow(x.die, x.fi, '', 1); }); tick(x); }; };
  return stage(o);
}
// Soft grey dust where something heavy lands.
function dust(x, p, n, s) {
  x.fx(spray(x.st, { n: n || 10, colors: ['#6a6470', '#8a8490'], size: s * 0.5, life: [0.6, 1.1], g: -0.15, drag: 2.5, smoke: true, blend: 'normal', alpha: 0.35,
    spawn: function (j, r) { var a = r() * 6.283; return { p: [p.x + Math.cos(a) * 0.2 * s, 0.08 * s, p.z + Math.sin(a) * 0.2 * s], v: [Math.cos(a) * 1.2 * s, 0.35 * s, Math.sin(a) * 1.2 * s] }; } }));
}

// ---------- On a 20: the armillary ward ----------
var ARM_LOCK = 1.15, ARM_BEAT = 0.55 + ARM_LOCK;
var armillary = wstage({ sub: 'THE ARMILLARY WARD', color: '#e4d6ff', ink: '#e6dcff', key: '#e8e0ff', dark: 0.85, life: 7.6, build: function (x) {
  var c = x.c, s = x.s, die = x.die, glow = glowOf(die), hover = x.rest + 0.55 * s, rings = [];
  underMask(x, 30 * s);
  var sh = x.add(shade(8 * s)); sh.position.set(c.x, 0.003, c.z);
  // Three rings, each on its own tilt, turning its own way; the widest is slowest.
  [{ r: 1.5, w: 0.3, ax: [1, 0.35, 0.3], sp: 3.2, rep: 2, pr: 0.9 }, { r: 2.0, w: 0.34, ax: [-0.35, 0.5, 1], sp: -2.4, rep: 3, pr: -0.7 }, { r: 2.55, w: 0.38, ax: [0.9, 0.9, -0.8], sp: 1.6, rep: 4, pr: 0.5 }].forEach(function (o, i) {
    var rg = ring(x, o.r, o.w, glow, 11 + i * 5, o.rep); rg.o = o; rg.tilt = axisQ(o.ax[0], o.ax[1], o.ax[2]); rg.ang = rnd() * 6; rg.piv.position.set(c.x, 0.05 * s, c.z); rings.push(rg);
  });
  // Five warding shards orbit outside the rings, then drive down into the table round the circle.
  var sg = shardGeo(T), sm = shardMat(T, glow), shards = [];
  for (var i = 0; i < 5; i++) { var m = x.add(new T.Mesh(sg, sm)); m.castShadow = true; m.scale.setScalar(0.001); shards.push({ m: m, a: i / 5 * 6.283 + rnd() * 0.5, lean: 0.25 + rnd() * 0.2, land: null, t0: ARM_LOCK + 0.04 + i * 0.035 + rnd() * 0.03 }); }
  var tint = x.add(new T.PointLight(glow, 0, 9 * s, 1.3));
  var q = new T.Quaternion(), pre = new T.Quaternion(), wob = new T.Quaternion(), yaw0 = 0, spun = 0;
  x.key.color.set('#f0eaff');
  return function (x) {
    var e = x.e, k = x.k, L0 = x.LIFE - x.E0, rise = ease3((e + 0.45) / 0.8), gyro = ease3((e + 0.25) / 0.6);
    var lock = ease3((e - ARM_LOCK) / 0.2), after = e - ARM_LOCK - 0.2, sink = ease3((e - (L0 - 2.0)) / 1.2);
    rings.forEach(function (rg, i) {
      var o = rg.o;
      // Spin up through the wind-up, then the lock takes the spin out as the ring drops flat.
      rg.ang += x.dt * o.sp * (0.4 + 1.6 * smooth(-0.2, ARM_LOCK, e)) * (1 - 0.85 * lock);
      pre.setFromAxisAngle(UP, e * o.pr * 1.4);
      q.copy(FLAT).slerp(rg.tilt, gyro); q.premultiply(pre); q.slerp(FLAT, lock);
      // A small heavy wobble as it seats, gone in half a second.
      if (after > 0) { wob.setFromAxisAngle(new T.Vector3(Math.cos(i * 2), 0, Math.sin(i * 2)), 0.09 * Math.sin(after * 22 + i) * Math.exp(-after * 6)); q.premultiply(wob); }
      rg.piv.quaternion.copy(q); rg.m.rotation.y = rg.ang;
      var y = lerp(0.05 * s, hover, rise) + (0.08 * s - hover) * lock - 0.3 * s * sink;
      rg.piv.position.set(c.x, y, c.z); rg.piv.scale.setScalar(Math.max(0.001, (0.35 + 0.65 * rise) * (1 - 0.1 * sink)));
      rg.mat.emissiveIntensity = (1.5 * rise + 0.3 * smooth(0, ARM_LOCK, e) + 0.5 * hump(e, ARM_LOCK + 0.1, ARM_LOCK + 0.2, ARM_LOCK + 0.3, ARM_LOCK + 0.9) - 0.6 * smooth(ARM_LOCK + 0.9, ARM_LOCK + 1.6, e)) * (1 - sink) * k;
    });
    // The die lifts into the rings and turns slowly on the spot, then drops back as they lock.
    var lift = rise * (1 - lock) * 0.5 * s;
    die.group.position.y = x.rest + lift;
    spun = 0.9 * smooth(-0.3, ARM_LOCK, e); die.group.rotateOnWorldAxis(UP, (spun - yaw0)); yaw0 = spun;
    shards.forEach(function (o, i) {
      var f = e - o.t0, m = o.m;
      if (f < 0) {
        var a = o.a + e * 1.8, r = 3.2 * s;
        m.position.set(c.x + Math.cos(a) * r, hover + 0.35 * s + 0.15 * s * Math.sin(e * 3 + i), c.z + Math.sin(a) * r);
        m.rotation.set(0, -a, 0.2); m.scale.setScalar(Math.max(0.001, 0.3 * s * rise * k));
        o.land = { a: a };
      } else {
        // Down hard into the table, leaning out, half buried.
        var d = ease3(f / 0.12), a2 = o.land.a, r2 = 3.05 * s, tx = c.x + Math.cos(a2) * r2, tz = c.z + Math.sin(a2) * r2;
        m.position.set(tx, lerp(hover + 0.35 * s, 0.05 * s, d) - 0.5 * s * sink, tz);
        m.quaternion.setFromUnitVectors(UP, new T.Vector3(Math.cos(a2) * o.lean, 1, Math.sin(a2) * o.lean).normalize());
        m.scale.setScalar(0.3 * s * k);
        if (d >= 1) x.once('s' + i, function () { dust(x, m.position, 6, s); });
      }
    });
    sm.emissiveIntensity = (0.8 + 1.6 * hump(e, ARM_LOCK, ARM_LOCK + 0.15, ARM_LOCK + 0.3, ARM_LOCK + 1.2)) * (1 - sink);
    setGlow(die, 1 + 0.6 * smooth(-0.3, ARM_LOCK, e) * (1 - 0.6 * lock) + 0.4 * hump(e, ARM_LOCK, ARM_LOCK + 0.15, ARM_LOCK + 0.3, ARM_LOCK + 1.5));
    if (e > ARM_LOCK + 0.15) x.once('lock', function () {
      numGlow(die, x.fi, '#e6dcff', 0.75);
      // Motes thrown up off the circle as it seats: few, and quick.
      x.fx(spray(x.st, { n: 40, colors: [glow, '#ffffff'], size: s * 0.07, life: [0.5, 1.0], g: 2.5, drag: 1.5,
        spawn: function (j, r) { var a = r() * 6.283, rr = (1.2 + r() * 1.4) * s; return { p: [c.x + Math.cos(a) * rr, 0.1 * s, c.z + Math.sin(a) * rr], v: [Math.cos(a) * 0.8 * s, (1.2 + r() * 1.4) * s, Math.sin(a) * 0.8 * s] }; } }));
    });
    tint.position.set(c.x, 0.9 * s, c.z); tint.intensity = (3 * rise + 5 * hump(e, ARM_LOCK, ARM_LOCK + 0.15, ARM_LOCK + 0.3, ARM_LOCK + 1.4)) * (1 - sink) * k;
    sh.material.opacity = 0.5 * x.night;
    x.key.position.set(c.x - 1.8 * s, 7 * s, c.z + 2.4 * s); x.key.intensity = 34 * x.night; x.key.distance = 0; x.key.shadow.camera.far = 60 * s;
  };
} });
var armEcho = echoStage(function (x) {
  // Another 20 gets a ward ring of its own, which spins up round it and locks flat a moment later.
  var s = x.s, glow = glowOf(x.die), rg = ring(x, 1.5, 0.3, glow, 29 + x.order * 3, 2), tilt = axisQ(0.8, 0.6, 0.4 - x.order * 0.3), q = new T.Quaternion(), ang = 0;
  underMask(x, 12 * s);
  return function (x) {
    var t = x.t, k = x.k, rise = ease3(t / 0.3), lock = ease3((t - 0.45) / 0.18), sink = 1 - k;
    ang += x.dt * 3 * (1 - 0.85 * lock);
    q.copy(FLAT).slerp(tilt, rise).slerp(FLAT, lock); rg.piv.quaternion.copy(q); rg.m.rotation.y = ang;
    rg.piv.position.set(x.p0.x, lerp(x.rest + 0.2 * s, 0.07 * s, lock) - 0.3 * s * sink, x.p0.z); rg.piv.scale.setScalar(Math.max(0.001, 0.4 + 0.6 * rise));
    rg.mat.emissiveIntensity = (1.6 * rise + 0.9 * hump(t, 0.5, 0.6, 0.7, 1.4)) * k;
    setGlow(x.die, 1 + 0.5 * hump(t, 0.3, 0.6, 1.0, 2.5));
    if (t > 0.6) x.once('n', function () { numGlow(x.die, x.fi, '#e6dcff', 0.6); });
  };
}, ARM_BEAT);
registerCrit('armillary', { name: 'The armillary ward', kind: 'succ', fx: armillary, beat: ARM_BEAT, peak: ARM_BEAT + 1.2, echo: armEcho,
  what: 'Rings of glowing sigils rise round the die and spin like a gyroscope while it turns in the air, then lock flat into one great circle on the table as warding shards drive down round it. The other 20s get rings of their own.',
  echoWhat: 'A ring of sigils spins up round this die and locks flat.' });

// ---------- On a 20: the rune heart ----------
var HEART_OPEN = 0.0, HEART_SHUT = 2.9, HEART_BEAT = 0.55 + 0.35;
// The inside of a plate: dark stone, lit only by the heart.
var INSIDE = null;
function insideMat() { if (!INSIDE) { INSIDE = new T.MeshStandardMaterial({ color: '#15121a', roughness: 0.8, metalness: 0, side: T.BackSide }); INSIDE.userData.keep = true; } return INSIDE; }
function backs(die, on) {
  // Each face's shell is one-sided; while the die is open it needs an inside, or a plate seen from
  // behind would vanish.
  die.faces.forEach(function (fc) {
    if (on && !fc._back) { var src = fc.piece.children.filter(function (m) { return m.isMesh && m.material === die.mat; })[0]; if (src) { fc._back = new T.Mesh(src.geometry, insideMat()); fc._back.castShadow = true;
      // Set in and a touch smaller, so a plate seen edge on shows a dark slab, not a sheet.
      fc._back.position.copy(fc.n).multiplyScalar(-0.14 * die.size); fc._back.scale.setScalar(0.94); fc.piece.add(fc._back); } }
    if (!on && fc._back) { fc.piece.remove(fc._back); fc._back = null; }
  });
}
var runeheart = wstage({ sub: 'THE RUNE HEART', color: '#e4d6ff', ink: '#e6dcff', key: '#ffffff', dark: 0.93, life: 8.2, build: function (x) {
  var c = x.c, s = x.s, die = x.die, glow = glowOf(die), pieces = null, shut = false, axes = [];
  var heart = new T.Group(); heart.position.set(c.x, x.rest, c.z); heart.scale.setScalar(0.001); x.add(heart);
  // The heart: a dark cut crystal, its facets lit from inside, with a smaller bright one in it.
  var coreM = new T.MeshStandardMaterial({ color: '#1c1230', emissive: glow, emissiveIntensity: 0, roughness: 0.22, metalness: 0.55, flatShading: true });
  var core = new T.Mesh(new T.IcosahedronGeometry(0.62 * s, 0), coreM); heart.add(core);
  var innerM = new T.MeshStandardMaterial({ color: '#000000', emissive: '#ffffff', emissiveIntensity: 0, roughness: 1, flatShading: true });
  var inner = new T.Mesh(new T.OctahedronGeometry(0.22 * s, 0), innerM); heart.add(inner);
  // Sigil tiles on two crossing orbits round it.
  var tm = tileMat(T, glow), tiles = [];
  for (var i = 0; i < 10; i++) {
    var tl = new T.Mesh(tileGeo(T, 0.3 * s, 0.12 * s, i), tm); tl.castShadow = true; x.add(tl);
    tiles.push({ m: tl, orb: i % 2, a: i / 10 * 6.283 * 2 + rnd() * 0.3, r: (i % 2 ? 1.05 : 0.85) * s });
  }
  var orbQ = [axisQ(0.5, 1, 0.2), axisQ(-0.4, 1, -0.5)], P = new T.Vector3();
  // The heart's own light casts no shadow: from this low, shadows of the plates and the other dice
  // would fan right across the board. The room's key light keeps the shadows.
  var hl = x.add(new T.PointLight(new T.Color(glow).lerp(new T.Color('#ffffff'), 0.5), 0, 3.6 * s, 2)); hl.castShadow = false; hl.position.set(c.x, x.rest, c.z);
  core.castShadow = false; inner.castShadow = false;
  
  x.drop(function () { if (die._split) { backs(die, false); wholeDie(die); } });
  return function (x) {
    var e = x.e, k = x.k, open = backOut(clamp01((e - HEART_OPEN) / 0.45)), shutF = clamp01((e - HEART_SHUT) / 0.2), amt = open * (1 - shutF * shutF);
    if (e > HEART_OPEN - 0.02 && !pieces && !shut) {
      pieces = splitDie(x.st, die); backs(die, true);
      pieces.forEach(function (p) { axes.push({ ax: new T.Vector3(rnd() - 0.5, rnd() - 0.5, rnd() - 0.5).normalize(), ph: rnd() * 6, q0: p.m.quaternion.clone(), up: p.dir.y > 0.9 }); });
      dust(x, c, 8, s);
    }
    if (pieces) {
      pieces.forEach(function (p, i) {
        var o = axes[i], bob = 0.18 * s * Math.sin(x.t * 1.6 + o.ph), d = (0.85 * s + bob) * amt;
        // The plate with the number rises highest and stays level, so it still reads.
        if (o.up) d = (1.3 * s + 0.5 * bob) * amt;
        p.m.position.copy(p.home).addScaledVector(p.dir, d);
        p.m.quaternion.copy(o.q0); if (!o.up) p.m.quaternion.premultiply(new T.Quaternion().setFromAxisAngle(o.ax, 0.45 * amt * Math.sin(x.t * 0.9 + o.ph)));
      });
      if (shutF >= 1) { backs(die, false); wholeDie(die); pieces = null; shut = true;
        numGlow(die, x.fi, '#e6dcff', 0.75);
        x.fx(spray(x.st, { n: 36, colors: [glow, '#ffffff'], size: s * 0.07, life: [0.4, 0.9], g: -0.5, drag: 2,
          spawn: function (j, r) { var a = r() * 6.283, el = (r() - 0.3) * 1.2; return { p: [c.x, x.rest, c.z], v: [Math.cos(a) * 3 * s, el * 2 * s + 1, Math.sin(a) * 3 * s] }; } }));
      }
    }
    heart.scale.setScalar(Math.max(0.001, amt * (1 + 0.06 * Math.sin(x.t * 7))));
    core.rotation.set(x.t * 0.7, x.t * 1.1, 0); inner.rotation.set(-x.t * 1.3, x.t * 0.6, 0.3);
    coreM.emissiveIntensity = (0.4 + 0.15 * Math.sin(x.t * 4)) * amt; innerM.emissiveIntensity = 1.1 * amt;
    tiles.forEach(function (o) {
      var a = o.a + x.t * (o.orb ? -1.3 : 1.6); P.set(Math.cos(a) * o.r, 0, Math.sin(a) * o.r).applyQuaternion(orbQ[o.orb]);
      o.m.position.set(c.x + P.x * amt, x.rest + P.y * amt, c.z + P.z * amt); o.m.lookAt(c.x, x.rest, c.z); o.m.rotateX(Math.PI / 2);
      o.m.scale.setScalar(Math.max(0.001, amt));
    });
    tm.emissiveIntensity = 1.8 * amt;
    setGlow(die, 1 + 0.6 * smooth(-0.5, 0, e) * (1 - shutF) + 0.4 * hump(e, HEART_SHUT, HEART_SHUT + 0.2, HEART_SHUT + 0.4, HEART_SHUT + 1.6));
    tintDie(die, glow, 0.25 * smooth(-0.5, 0, e) * (1 - clamp01((e - 0.1) / 0.3)));
    // The key light sits in the heart, so the plates throw their shadows out across the table.
    hl.intensity = 60 * amt * x.night;
    x.key.position.set(c.x - 1.8 * s, 7 * s, c.z + 2.4 * s); x.key.intensity = 28 * x.night; x.key.shadow.camera.far = 60 * s; x.key.distance = 0;
  };
} });
var heartEcho = echoStage(function (x) {
  // Another 20 parts along its seams, just enough to show the light inside, and closes.
  var s = x.s, die = x.die, glow = glowOf(die), pieces = null, done = false;
  var l = x.add(new T.PointLight(glow, 0, 4 * s, 1.5));
  x.drop(function () { if (die._split) wholeDie(die); });
  return function (x) {
    var t = x.t, amt = backOut(clamp01(t / 0.35)) * (1 - ease3((t - 2.0) / 0.25));
    if (!pieces && !done && t > 0.01) pieces = splitDie(x.st, die);
    if (pieces) { pieces.forEach(function (p) { p.m.position.copy(p.home).addScaledVector(p.dir, 0.16 * s * amt); }); if (t > 2.25) { wholeDie(die); pieces = null; done = true; numGlow(die, x.fi, '#ffffff', 0.7); } }
    l.position.set(x.p0.x, x.rest, x.p0.z); l.intensity = 6 * amt;
    setGlow(die, 1 + 0.6 * amt);
  };
}, HEART_BEAT);
registerCrit('runeheart', { name: 'The rune heart', kind: 'succ', fx: runeheart, beat: HEART_BEAT, peak: HEART_BEAT + 2.4, echo: heartEcho,
  what: 'The die comes apart into floating plates round a blazing rune-cut heart, whose light throws their shadows across the table, then snaps shut. The other 20s part along their seams to show the light inside.',
  echoWhat: 'This die parts along its seams to show the light inside, then closes.' });

// ---------- On a 1: the broken ward ----------
// A ring of arcs that tumbles when it breaks: each falls, bounces once or twice and lies where it lands.
function arcs(x, n, r, w, glow, seed) {
  var s = x.s, cuts = [0], out = [];
  for (var i = 1; i < n; i++) cuts.push(i / n * 6.283 + (rnd() - 0.5) * 0.35);
  cuts.push(6.283);
  for (i = 0; i < n; i++) {
    var a0 = cuts[i] + 0.02, a1 = cuts[i + 1] - 0.02, mid = (a0 + a1) / 2, mat = wardMat(T, glow, seed, 1); mat.emissiveIntensity = 0;
    var g = arcPiece(T, (r - w) * s, r * s, 0.2 * s, a0 - mid, a1 - mid, 1);
    // Pieces are built about their own middle so each can tumble on its own.
    var m = new T.Mesh(g, mat); m.castShadow = true; m.receiveShadow = true; m.userData.mid = mid;
    out.push({ m: m, mat: mat, mid: mid, p: new T.Vector3(), v: new T.Vector3(), w: new T.Vector3(), q: new T.Quaternion(), hits: 0, rest: false, die: 0 });
  }
  return out;
}
var Q1 = new T.Quaternion(), V1 = new T.Vector3();
// Places arc o on the ring: centre c, the ring's turn q and spin ang.
function onRing(o, c, q, ang, r, s) {
  V1.set(Math.cos(o.mid + ang) * (r - 0.15) * s, 0, Math.sin(o.mid + ang) * (r - 0.15) * s).applyQuaternion(q);
  o.p.copy(c).add(V1);
  o.q.copy(q).multiply(Q1.setFromAxisAngle(UP, -(o.mid + ang)));
  o.m.position.copy(o.p); o.m.quaternion.copy(o.q);
}
// One step of a falling arc: gravity, a bounce off the table, spin that dies on each hit.
function fall(o, dt, s) {
  if (o.rest) return;
  o.v.y -= 16 * s * dt; o.p.addScaledVector(o.v, dt);
  if (o.w.lengthSq() > 1e-6) { var a = o.w.length() * dt; o.q.premultiply(Q1.setFromAxisAngle(V1.copy(o.w).normalize(), a)); }
  if (o.p.y < 0.1 * s && o.v.y < 0) {
    o.p.y = 0.1 * s; o.hits++; o.v.y *= -0.32; o.v.x *= 0.5; o.v.z *= 0.5; o.w.multiplyScalar(0.35);
    if (o.hits >= 2 || Math.abs(o.v.y) < 1.2 * s) { o.rest = true; o.v.set(0, 0, 0); o.w.set(0, 0, 0); o.flat = o.q.clone(); }
  }
  o.m.position.copy(o.p); o.m.quaternion.copy(o.q);
}
function layFlat(o, f) {
  // Once down, it settles flat on the table (keeping its turn), so no piece is left standing on edge.
  if (!o.rest) return;
  var e = new T.Euler().setFromQuaternion(o.flat, 'YXZ'); e.x = 0; e.z = 0;
  o.m.quaternion.copy(o.flat).slerp(Q1.setFromEuler(e), clamp01(f));
}
var BREAK = 1.25, BREAK_BEAT = 0.55 + BREAK;
var wardbreak = wstage({ sub: 'THE BROKEN WARD', color: '#cdbfe6', ink: '#8a7aa8', key: '#d8d0ff', fumble: true, dark: 0.9, life: 7.6, build: function (x) {
  var c = x.c, s = x.s, die = x.die, glow = glowOf(die), R = 1.5, hover = x.rest + 0.35 * s;
  var list = arcs(x, 7, R, 0.3, glow, 41), grp = new T.Group(); x.add(grp);
  list.forEach(function (o) { grp.add(o.m); });
  underMask(x, 30 * s);
  var sh = x.add(shade(7 * s)); sh.position.set(c.x, 0.003, c.z);
  var tilt = 0.32, ang = 0, prec = 0, broke = false, C = new T.Vector3(c.x, hover, c.z), q = new T.Quaternion(), tq = new T.Quaternion();
  var tint = x.add(new T.PointLight(glow, 0, 7 * s, 1.4));
  x.key.color.set('#e0dcf0');
  return function (x) {
    var e = x.e, k = x.k, L0 = x.LIFE - x.E0, rise = ease3((e + 0.45) / 0.6);
    // It falters before it fails: the spin stutters and slows, the tilt grows and wobbles like a coin
    // running down, and the glyphs dip twice.
    var falter = smooth(0.1, BREAK, e), dip = 1 - 0.45 * (hump(e, 0.45, 0.5, 0.58, 0.66) + hump(e, 0.88, 0.93, 1.0, 1.1));
    if (!broke) {
      ang += x.dt * (3.2 - 2.4 * falter) * (1 + 0.9 * falter * Math.sin(e * 17));
      prec += x.dt * (1 + 5 * falter);
      tq.setFromAxisAngle(new T.Vector3(Math.cos(prec), 0, Math.sin(prec)), tilt + 0.45 * falter);
      q.copy(FLAT).slerp(tq, rise);
      var sc = 0.5 + 0.5 * rise;
      list.forEach(function (o, i) {
        onRing(o, C, q, ang, R * sc, s); o.m.scale.setScalar(Math.max(0.001, sc));
        // Hairline gaps open between the arcs just before it goes.
        o.m.position.addScaledVector(V1.set(Math.cos(o.mid + ang), 0, Math.sin(o.mid + ang)).applyQuaternion(q), 0.12 * s * smooth(BREAK - 0.35, BREAK, e));
        o.mat.emissiveIntensity = 2.0 * rise * dip * k;
      });
      if (e >= BREAK) {
        broke = true;
        list.forEach(function (o, i) {
          o.p.copy(o.m.position); o.q.copy(o.m.quaternion);
          var out = V1.set(o.p.x - c.x, 0, o.p.z - c.z).normalize();
          o.v.set(out.x * (1.0 + rnd() * 1.3) * s, (1.6 + rnd() * 1.8) * s, out.z * (1.0 + rnd() * 1.3) * s);
          o.w.set(rnd() - 0.5, rnd() - 0.5, rnd() - 0.5).multiplyScalar(12);
          o.die = BREAK + 0.15 + rnd() * 0.9;
        });
        x.fx(spray(x.st, { n: 26, colors: [glow, '#d8d0e8'], size: s * 0.06, life: [0.3, 0.7], g: 6, drag: 1,
          spawn: function (j, r) { var a = r() * 6.283; return { p: [c.x + Math.cos(a) * R * s, hover, c.z + Math.sin(a) * R * s], v: [Math.cos(a) * 2 * s, r() * 2 * s, Math.sin(a) * 2 * s] }; } }));
      }
    } else {
      list.forEach(function (o, i) {
        var h0 = o.hits; fall(o, x.dt, s); if (o.hits > h0 && o.hits === 1) dust(x, o.p, 5, s);
        layFlat(o, (e - BREAK - 0.9) / 0.6);
        // Each piece's glyphs gutter out on their own, one after another: a flare as it cracks, then dark.
        o.mat.emissiveIntensity = (2.6 * hump(e, BREAK - 0.02, BREAK + 0.03, BREAK + 0.1, o.die) + 0.15 * (1 - smooth(o.die, o.die + 0.6, e))) * k;
        // At the end the dead pieces crumble where they lie.
        var cr = smooth(L0 - 2.2 + i * 0.12, L0 - 1.4 + i * 0.12, e);
        o.m.scale.setScalar(Math.max(0.001, 1 - cr));
        if (cr > 0.02) x.once('c' + i, function () { dust(x, o.p, 4, s); });
      });
    }
    // The die's own sigils sputter with the ward and die with it.
    setGlow(die, (1 + 0.6 * rise * (1 - falter)) * dip * (1 - smooth(BREAK, BREAK + 0.5, e)) + 0.04);
    shadeDie(die, 1 - 0.3 * smooth(BREAK, BREAK + 1, e) * k);
    tint.position.set(c.x, hover, c.z); tint.intensity = 4 * rise * dip * (1 - smooth(BREAK, BREAK + 0.4, e)) * k;
    sh.material.opacity = 0.55 * x.night;
    x.key.position.set(c.x - 2 * s, 7 * s, c.z + 2.6 * s); x.key.intensity = (30 - 10 * smooth(BREAK, BREAK + 1, e)) * x.night; x.key.distance = 0; x.key.shadow.camera.far = 60 * s;
  };
} });
var breakEcho = echoStage(function (x) {
  // Another 1's ward flickers up round it and breaks at once; its pieces drop and go dark.
  var s = x.s, die = x.die, glow = glowOf(die), R = 1.25, list = arcs(x, 4, R, 0.26, glow, 53 + x.order), broke = false, ang = rnd() * 6;
  var C = new T.Vector3(x.p0.x, x.rest + 0.25 * s, x.p0.z), q = axisQ(0.3, 1, 0.2);
  list.forEach(function (o) { x.add(o.m); });
  underMask(x, 12 * s);
  return function (x) {
    var t = x.t, k = x.k, rise = ease3(t / 0.25);
    if (!broke) {
      ang += x.dt * 2; list.forEach(function (o) { onRing(o, C, q, ang, R * (0.6 + 0.4 * rise), s); o.m.scale.setScalar(Math.max(0.001, 0.6 + 0.4 * rise)); o.mat.emissiveIntensity = 1.6 * rise * k; });
      if (t > 0.45) { broke = true; list.forEach(function (o) { var out = V1.set(o.p.x - C.x, 0, o.p.z - C.z).normalize(); o.v.set(out.x * 1.4 * s, 1.2 * s, out.z * 1.4 * s); o.w.set(rnd() - 0.5, rnd() - 0.5, rnd() - 0.5).multiplyScalar(10); o.die = 0.55 + rnd() * 0.5; }); }
    } else list.forEach(function (o, i) {
      fall(o, x.dt, s); layFlat(o, (t - 1.2) / 0.5);
      o.mat.emissiveIntensity = 2.2 * hump(t, 0.44, 0.48, 0.52, o.die) * k;
      o.m.scale.setScalar(Math.max(0.001, k));
    });
    setGlow(die, (1 - smooth(0.45, 0.9, t)) + 0.04);
    shadeDie(die, 1 - 0.25 * smooth(0.45, 1.2, t) * k);
  };
}, BREAK_BEAT);
registerCrit('wardbreak', { name: 'The broken ward', kind: 'fail', fx: wardbreak, beat: BREAK_BEAT, peak: BREAK_BEAT + 1.0, echo: breakEcho,
  what: 'A ward of sigils rises round the die and falters, its spin stuttering and its glyphs dipping, then cracks apart; the pieces clatter onto the table and go dark one by one, and the die\'s own sigils die with it.',
  echoWhat: 'A small ward flickers up round this die and breaks at once.' });

// ---------- On a 1: the misfire ----------
var BURST = 1.7, MIS_BEAT = 0.55 + BURST;
var misfire = wstage({ sub: 'THE MISFIRE', color: '#c8e0b0', ink: '#8a9a78', key: '#ffffff', fumble: true, dark: 0.9, life: 7.6, build: function (x) {
  var c = x.c, s = x.s, die = x.die, glow = glowOf(die), up = x.rest + 1.35 * s, O = new T.Vector3(c.x, up, c.z);
  var sick = new T.Color('#5aa018'), gl = new T.Color(glow), tmpC = new T.Color();
  underMask(x, 30 * s);
  // The spell: a glowing ball that grows over the die, then curdles into black glass.
  var orbM = new T.MeshStandardMaterial({ color: '#1a1424', emissive: glow, emissiveIntensity: 0, roughness: 0.3, metalness: 0.1, envMapIntensity: 0.4 });
  var orb = x.add(new T.Mesh(new T.IcosahedronGeometry(0.5 * s, 3), orbM)); orb.position.copy(O); orb.scale.setScalar(0.001); orb.castShadow = true;
  // Eight sigil tiles peel up off the table and wind in to feed it.
  var tm = tileMat(T, glow), tiles = [];
  for (var i = 0; i < 8; i++) {
    var a = i / 8 * 6.283 + rnd() * 0.4, r0 = (2.2 + rnd() * 0.9) * s, m = x.add(new T.Mesh(tileGeo(T, 0.34 * s, 0.15 * s, 3 + i), tm)); m.castShadow = true;
    m.position.set(c.x + Math.cos(a) * r0, 0.04 * s, c.z + Math.sin(a) * r0);
    tiles.push({ m: m, a: a, r0: r0, t0: -0.4 + i * 0.07, p: new T.Vector3(), v: new T.Vector3(), w: new T.Vector3(), q: new T.Quaternion(), hits: 0, rest: false });
  }
  var scorch = x.add(shade(7.5 * s, '#0a0806')); scorch.position.set(c.x, 0.004, c.z);
  var tint = x.add(new T.PointLight(glow, 0, 8 * s, 1.3)), burst = false, smoke = null;
  x.key.color.set('#f0f0ff');
  return function (x) {
    var e = x.e, k = x.k, L0 = x.LIFE - x.E0, grow = ease3((e + 0.2) / 0.9), curdle = smooth(0.6, BURST - 0.3, e);
    if (!burst) {
      // It swells unevenly as it turns: the wobble grows until it bursts.
      var wob = 0.12 * curdle;
      orb.scale.set((1 + wob * Math.sin(e * 23)) * grow, (1 + wob * Math.sin(e * 29 + 1)) * grow, (1 + wob * Math.sin(e * 19 + 2)) * grow).multiplyScalar(1 + 0.25 * curdle);
      orb.rotation.set(e * 1.3, e * 2.1, 0);
      orbM.emissive.copy(gl).lerp(sick, smooth(0.55, 0.95, e)); orbM.emissiveIntensity = (0.6 * grow) * (1 - 0.3 * smooth(0.55, 0.9, e)) * (1 - 0.95 * smooth(0.95, BURST - 0.3, e));
      orbM.color.set(glow).multiplyScalar(0.25).lerp(tmpC.set('#030204'), curdle); orbM.roughness = 0.3 - 0.22 * curdle; orbM.metalness = 0.1 + 0.5 * curdle;
      tiles.forEach(function (o, i) {
        var f = ease3((e - o.t0) / 0.9), a = o.a + 2.6 * f + e * 2.2 * f, r = lerp(o.r0, 0.85 * s, f);
        o.m.position.set(c.x + Math.cos(a) * r, lerp(0.04 * s, up + 0.18 * s * Math.sin(e * 5 + i), f), c.z + Math.sin(a) * r);
        o.m.rotation.set(f * (2 + i), a, f * 1.3); o.m.scale.setScalar(Math.max(0.001, ease3((e - o.t0 + 0.25) / 0.3) * k));
      });
      tm.emissiveIntensity = 1.8 * (1 - 0.8 * curdle) * k;
      if (e >= BURST) {
        burst = true; orb.visible = false;
        tiles.forEach(function (o) {
          o.p.copy(o.m.position); o.q.copy(o.m.quaternion); var out = V1.set(o.p.x - c.x, 0, o.p.z - c.z).normalize();
          o.v.set(out.x * (2.5 + rnd() * 2) * s, (0.5 + rnd() * 1.5) * s, out.z * (2.5 + rnd() * 2) * s); o.w.set(rnd() - 0.5, rnd() - 0.5, rnd() - 0.5).multiplyScalar(14);
        });
        // Black soot, lit from above: thick where it bursts, rolling out and down over the die, with a
        // dense core of smoke puffs under it so it reads as soot, not haze.
        smoke = cloud(x.st, { n: 26, tex: PIC.mist, color: '#0e0c0e', op: 1, fade: 0.45, drag: 2.2, g: -0.3, spawn: function (j) {
          var a = j / 26 * 6.283 + rnd() * 0.4, sp = (0.8 + rnd() * 1.5) * s;
          return { p: [O.x + Math.cos(a) * 0.3 * s, up - 0.3 * s, O.z + Math.sin(a) * 0.3 * s], v: [Math.cos(a) * sp, -0.8 * s - rnd() * s, Math.sin(a) * sp], size: (1.7 + rnd() * 1.0) * s, grow: 1.3, life: 2.2 + rnd() * 1.0, delay: rnd() * 0.1, spin: (rnd() - 0.5), rate: 10 }; } });
        x.drop(function () { smoke.drop(); });
        x.fx(spray(x.st, { n: 40, colors: ['#151215', '#24201f'], size: s * 0.9, life: [1.4, 2.4], g: 0.15, drag: 2.4, smoke: true, blend: 'normal', alpha: 0.85,
          spawn: function (j, r) { var a = r() * 6.283, sp = (0.5 + r() * 1.6) * s; return { p: [O.x, up - 0.2 * s, O.z], v: [Math.cos(a) * sp, -0.6 * s * r(), Math.sin(a) * sp], delay: r() * 0.12 }; } }));
        x.fx(spray(x.st, { n: 34, colors: ['#b8ff60', '#7a40ff', '#ffffff'], size: s * 0.06, life: [0.5, 1.2], g: 5, drag: 0.6,
          spawn: function (j, r) { var a = r() * 6.283, sp = (1 + r() * 2.5) * s; return { p: [O.x, up, O.z], v: [Math.cos(a) * sp, r() * 2 * s, Math.sin(a) * sp] }; } }));
      }
    } else {
      tiles.forEach(function (o, i) {
        var h0 = o.hits; fall(o, x.dt, s); if (o.hits > h0 && o.hits === 1) dust(x, o.p, 4, s); layFlat(o, (e - BURST - 0.8) / 0.5);
        var cr = smooth(L0 - 2.2 + i * 0.1, L0 - 1.5 + i * 0.1, e); o.m.scale.setScalar(Math.max(0.001, 1 - cr));
      });
      tm.emissiveIntensity = 0;
      if (smoke) smoke.step(x.dt, k, false);
    }
    // The die takes the blast: it hops, is left sooty, and its sigils are dead.
    var hop = hump(e, BURST, BURST + 0.08, BURST + 0.12, BURST + 0.35);
    die.group.position.y = x.rest + 0.35 * s * hop;
    shadeDie(die, 1 - 0.55 * smooth(BURST, BURST + 0.1, e) * (1 - 0.4 * smooth(BURST + 1, L0 - 1, e)));
    setGlow(die, (1 + 0.8 * grow * (1 - curdle)) * (1 - smooth(BURST - 0.1, BURST + 0.05, e)) + 0.03);
    scorch.material.opacity = 0.8 * smooth(BURST, BURST + 0.2, e) * k;
    tint.position.copy(O); tmpC.copy(gl).lerp(sick, curdle); tint.color.copy(tmpC); tint.intensity = 6 * grow * (1 - curdle * 0.7) * (burst ? 0 : 1) * k;
    x.key.position.set(c.x - 1.8 * s, 7.5 * s, c.z + 2.4 * s); x.key.intensity = 32 * x.night; x.key.distance = 0; x.key.shadow.camera.far = 60 * s;
  };
} });
var misEcho = echoStage(function (x) {
  // Another 1 is caught by the blowback: a puff of soot, and its sigils go out.
  var s = x.s, die = x.die, smoke = cloud(x.st, { n: 6, tex: PIC.mist, color: '#2a2428', op: 0.9, fade: 0.35, drag: 2.5, g: -0.2, spawn: function (j) {
    var a = j / 6 * 6.283 + rnd(); return { p: [x.p0.x, x.rest + 0.6 * s, x.p0.z], v: [Math.cos(a) * 1.2 * s, -0.3 * s, Math.sin(a) * 1.2 * s], size: 0.8 * s, grow: 1.2, life: 1.4 + rnd() * 0.5, delay: 0.05 + rnd() * 0.1, rate: 10 }; } });
  x.drop(function () { smoke.drop(); });
  return function (x) {
    var t = x.t; smoke.step(x.dt, x.k, false);
    shadeDie(die, 1 - 0.45 * smooth(0.05, 0.15, t) * x.k);
    setGlow(die, (1 - smooth(0.0, 0.15, t)) + 0.03);
  };
}, MIS_BEAT);
registerCrit('misfire', { name: 'The misfire', kind: 'fail', fx: misfire, beat: MIS_BEAT, peak: MIS_BEAT + 1.0, echo: misEcho,
  what: 'Sigil tiles peel up off the table and wind in to feed a spell swelling over the die, which wobbles, curdles into black glass and bursts in its face, leaving the die sooty and its sigils dead.',
  echoWhat: 'A puff of soot catches this die and its sigils go out.' });
