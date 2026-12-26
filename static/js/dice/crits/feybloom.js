// Fey bloom: a natural 20 that grows a wild garden and reels in the other 20s.
// The camera never moves. Petals, leaves, flowers and vines are real meshes on the table, depth tested,
// so the petals in front of the die cover it and the vines wrap round the other dice.
import { glowNumeral, out3, registerCrit, shadeDie, smooth, spray, spriteTex, tintDie } from '../engine.js';
import { pictures } from './kit.js';
import { T, light, titleCard, hump, at, once, ADD } from './fx3d.js';

var TX = await pictures('fx3d', ['leaves', 'petal', 'bark', 'blossoms']);
var LIFE = 9, E0 = 0.55, BEAT = E0 + 0.35, rnd = Math.random, UP = new T.Vector3(0, 1, 0);
var bark = TX.bark.clone(); bark.wrapS = bark.wrapT = T.RepeatWrapping; bark.needsUpdate = true;

// One cell of a picture sheet: a clone shares the upload, only its window differs.
function cell(tex, n, i) { var t = tex.clone(); t.repeat.set(1 / n, 1 / n); t.offset.set((i % n) / n, 1 - (Math.floor(i / n) + 1) / n); t.needsUpdate = true; return t; }
function leafMat(t, glow, sheen) { return new T.MeshPhysicalMaterial({ map: t, color: sheen ? '#ffffff' : '#7fa078', emissive: '#ffffff', emissiveMap: t, emissiveIntensity: glow, alphaTest: 0.45, side: T.DoubleSide, roughness: 0.5, metalness: 0, sheen: sheen || 0.6, sheenRoughness: 0.35, sheenColor: new T.Color(sheen ? '#ffd2f2' : '#d8ff9a') }); }

function backOut(x) { var c = 1.9; x = Math.min(1, Math.max(0, x)) - 1; return 1 + (c + 1) * x * x * x + c * x * x; }
// A petal: a cupped, curled sheet hinged at its base.
function petalGeo(w, L) {
  var g = new T.PlaneGeometry(w, L, 6, 10); g.translate(0, L / 2, 0);
  var p = g.attributes.position;
  for (var i = 0; i < p.count; i++) { var x = p.getX(i), y = p.getY(i) / L; p.setZ(i, 0.42 * L * y * y - 0.55 * w * Math.pow(x / w, 2) * 2); }
  g.computeVertexNormals(); return g;
}

// Things that pop up on a schedule and wither at the end. Each has { obj, at, dur, size, put(u) }.
function grower(st) {
  var list = [];
  return { add: function (o) { st.scene.add(o.obj); o.obj.visible = false; list.push(o); return o; }, list: list,
    step: function (t, end) {
      list.forEach(function (o) {
        var u = (t - o.at) / o.dur; if (u <= 0) { o.obj.visible = false; return; }
        var k = out3(Math.min(1, u)) * (1 - smooth(end - 1.6 + (o.late || 0), end - 0.2, t));
        o.obj.visible = k > 0.002; o.put(k, t, Math.min(1, u));
      });
    },
    drop: function () { list.forEach(function (o) { st.scene.remove(o.obj); o.obj.traverse(function (m) { if (m.geometry) m.geometry.dispose(); if (m.material) { if (m.material.map && !m.material.map.userData.shared) m.material.map.dispose(); m.material.dispose(); } }); }); } };
}

// Leaves and flowers spreading over the table from a point, a wave outward.
function garden(st, gr, c, s, o) {
  var t0 = o.t0, n = o.leaves, nf = o.flowers;
  for (var i = 0; i < n; i++) (function () {
    var a = rnd() * 6.283, r = (o.r0 + rnd() * (o.r1 - o.r0)) * s, fern = rnd() < 0.18, f = fern ? 4 + (rnd() < 0.5 ? 1 : 0) : [0, 1, 2, 3, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15][Math.floor(rnd() * 14)];
    var sz = (fern ? 0.75 : 0.5 + rnd() * 0.45) * s * o.scale, m = new T.Mesh(new T.PlaneGeometry(1, 1), leafMat(cell(TX.leaves, 4, f), 0.1));
    m.geometry.translate(0, 0.5, 0); m.receiveShadow = true; m.castShadow = fern;
    var yaw = a + Math.PI / 2 + (rnd() - 0.5) * 0.8, lie = fern ? 0.15 + rnd() * 0.3 : 1.05 + rnd() * 0.4;
    m.position.set(c.x + Math.cos(a) * r, 0.004 + rnd() * 0.01, c.z + Math.sin(a) * r);
    m.rotation.set(0, 0, 0); m.rotateY(-a + Math.PI / 2); m.rotateX(lie);
    gr.add({ obj: m, at: t0 + (r / s - o.r0) * o.spread + rnd() * 0.12, dur: 0.5, put: function (k, t, u) { m.scale.setScalar(sz * k * (u < 1 ? backOut(u) / Math.max(0.05, out3(u)) : 1)); } });
  })();
  for (i = 0; i < nf; i++) (function (i) {
    var a = (i / nf) * 6.283 + rnd() * 0.5, r = (o.f0 + rnd() * (o.f1 - o.f0)) * s, sz = (0.55 + rnd() * 0.35) * s * o.scale;
    var grp = new T.Group(), m = new T.Mesh(new T.PlaneGeometry(1, 1), leafMat(cell(TX.blossoms, 2, i % 4), 0.9));
    m.rotation.x = -Math.PI / 2 + (rnd() - 0.5) * 0.5; grp.add(m);
    var glow = new T.Sprite(new T.SpriteMaterial({ map: spriteTex(T), color: ['#8a3aff', '#ff1a9a', '#ffaa10', '#10ffd0'][i % 4], transparent: true, depthWrite: false, toneMapped: false }));
    Object.assign(glow.material, ADD); glow.position.y = 0.05 * s; grp.add(glow);
    var hot = new T.Sprite(new T.SpriteMaterial({ map: spriteTex(T), color: '#fff6e8', transparent: true, depthWrite: false, toneMapped: false }));
    Object.assign(hot.material, ADD); hot.position.y = 0.09 * s; grp.add(hot);
    grp.position.set(c.x + Math.cos(a) * r, (0.08 + rnd() * 0.12) * s, c.z + Math.sin(a) * r);
    var spin = (rnd() - 0.5) * 2;
    gr.add({ obj: grp, at: t0 + 0.15 + (r / s - o.f0) * o.spread + rnd() * 0.15, dur: 0.6, late: 0.3, put: function (k, t, u) {
      var b = u < 1 ? backOut(u) / Math.max(0.05, out3(u)) : 1; m.scale.setScalar(sz * k * b); m.rotation.z = spin * (1 - k) + 0.05 * Math.sin(t * 1.3 + i); glow.scale.setScalar(sz * 1.15 * k); glow.material.opacity = 0.42 * k * (0.8 + 0.2 * Math.sin(t * 3 + i)); hot.scale.setScalar(sz * 0.32 * k); hot.material.opacity = 0.9 * k; } });
  })(i);
}

// A big flower opening round a die: petals hinged on a ring at its foot, cupping it.
function bloom(st, gr, c, s, o) {
  var n = o.n, geo = petalGeo(1.05 * s * o.scale, 1.95 * s * o.scale);
  for (var i = 0; i < n; i++) (function (i) {
    var a = (i / n) * 6.283 + (o.turn || 0), piv = new T.Group(), m = new T.Mesh(geo.clone(), leafMat(TX.petal, 0.16, 1)); m.material.color.set(o.tint || '#d23a8c'); m.material.emissive.set('#8a1a5a'); m.castShadow = true; m.receiveShadow = true;
    piv.add(m); piv.position.set(c.x + Math.cos(a) * o.r * s, 0.02 * s, c.z + Math.sin(a) * o.r * s); piv.rotation.y = -a + Math.PI / 2;
    var open = 0.95 + (i % 2) * 0.22 + rnd() * 0.1, wob = rnd() * 6;
    gr.add({ obj: piv, at: o.t0 + (i % 2) * 0.06, dur: 0.6, late: 0.5, put: function (k, t) {
      // Opens from a closed bud standing round the die to a cup leaning out, then breathes.
      var jolt = 1 - 0.07 * (st._feyHit || 0) * Math.cos((1 - (st._feyHit || 0)) * 18), bud = Math.min(1, k * 2.2) * jolt, op = backOut((k - 0.2) / 0.8) * (k > 0.2 ? 1 : 0), uf = 1 - op;
      m.scale.set(0.35 + 0.65 * bud, (0.35 + 0.65 * bud) * (0.85 + 0.15 * Math.min(1, op)), 0.35 + 0.65 * bud); m.rotation.x = open * op + 0.04 * Math.sin(t * 1.4 + wob) * k - 0.16 * (st._feyHit || 0) * Math.sin(t * 22 + wob); m.rotation.y = 0.5 * uf * (i % 2 ? 1 : -1);
    } });
  })(i);
}

// A vine: a tapered tube along a curve, rebuilt each frame, growing from its root to its tip.
function vine(st, s, segs, mat0) {
  var R = 7, N = segs, pos = new Float32Array((N + 1) * (R + 1) * 3), uv = new Float32Array((N + 1) * (R + 1) * 2), idx = [];
  for (var i = 0; i < N; i++) for (var j = 0; j < R; j++) { var a = i * (R + 1) + j, b = a + R + 1; idx.push(a, b, a + 1, b, b + 1, a + 1); }
  var geo = new T.BufferGeometry(); geo.setAttribute('position', new T.BufferAttribute(pos, 3)); geo.setAttribute('uv', new T.BufferAttribute(uv, 2)); geo.setIndex(idx);
  var mat = mat0 || new T.MeshStandardMaterial({ map: bark, emissive: '#ffffff', emissiveMap: bark, emissiveIntensity: 0.55, color: '#9ac080', roughness: 0.55 });
  var mesh = new T.Mesh(geo, mat); mesh.frustumCulled = false; mesh.castShadow = true; mesh.receiveShadow = true; st.scene.add(mesh);
  var P = new T.Vector3(), Tn = new T.Vector3(), Nn = new T.Vector3(), Bn = new T.Vector3(), prevN = new T.Vector3(1, 0, 0);
  return { mesh: mesh, set: function (curve, grow, r0) {
    var len = curve.getLength(); prevN.set(0, 1, 0);
    for (var i = 0; i <= N; i++) {
      var u = i / N; curve.getPointAt(u, P); curve.getTangentAt(u, Tn);
      Bn.crossVectors(Tn, prevN).normalize(); if (Bn.lengthSq() < 1e-6) Bn.set(0, 0, 1); Nn.crossVectors(Bn, Tn).normalize(); prevN.copy(Nn);
      // Thick at the root, a fine curling tip at the growing end.
      var tip = Math.max(0, grow - u), r = r0 * (0.3 + 0.7 * Math.pow(1 - u, 0.6)) * Math.min(1, Math.pow(tip * 7, 0.8));
      for (var j = 0; j <= R; j++) { var th = j / R * 6.283, cs = Math.cos(th) * r, sn = Math.sin(th) * r, o = (i * (R + 1) + j) * 3;
        pos[o] = P.x + Nn.x * cs + Bn.x * sn; pos[o + 1] = P.y + Nn.y * cs + Bn.y * sn; pos[o + 2] = P.z + Nn.z * cs + Bn.z * sn;
        uv[(i * (R + 1) + j) * 2] = j / R; uv[(i * (R + 1) + j) * 2 + 1] = u * len / (0.7 * s); }
    }
    geo.attributes.position.needsUpdate = true; geo.attributes.uv.needsUpdate = true; geo.computeVertexNormals();
    geo.setDrawRange(0, Math.ceil(N * Math.min(1, grow)) * R * 6);
  }, drop: function () { st.scene.remove(mesh); geo.dispose(); mat.dispose(); } };
}

// Leaves that sprout along a vine as its growth passes them.
function vineLeaves(st, n, s) {
  var list = [];
  for (var i = 0; i < n; i++) { var m = new T.Mesh(new T.PlaneGeometry(1, 1), leafMat(cell(TX.leaves, 4, [0, 1, 3, 6, 9, 12, 14][i % 7]), 0.12)); m.geometry.translate(0, 0.5, 0); m.visible = false; st.scene.add(m);
    list.push({ m: m, u: 0.08 + 0.84 * (i + rnd() * 0.5) / n, side: i % 2 ? 1 : -1, sz: (0.35 + rnd() * 0.25) * s }); }
  var P = new T.Vector3(), Tn = new T.Vector3(), Sd = new T.Vector3();
  return { set: function (curve, grow, k) {
    list.forEach(function (l) {
      var a = Math.min(1, Math.max(0, (grow - l.u) * 6)) * k; l.m.visible = a > 0.01; if (!l.m.visible) return;
      curve.getPointAt(l.u, P); curve.getTangentAt(l.u, Tn); Sd.crossVectors(Tn, UP).normalize().multiplyScalar(l.side);
      l.m.position.copy(P); l.m.up.copy(UP); l.m.lookAt(P.clone().add(UP)); l.m.quaternion.setFromUnitVectors(new T.Vector3(0, 1, 0), Sd.clone().add(new T.Vector3(0, 0.6, 0)).normalize());
      l.m.scale.setScalar(l.sz * out3(a));
    });
  }, drop: function () { list.forEach(function (l) { st.scene.remove(l.m); l.m.geometry.dispose(); l.m.material.map.dispose(); l.m.material.dispose(); }); } };
}

// The grand die: a hush, then the flower bursts open round it and the garden runs out over the table.
function fx(st, die, fi, th) {
  var c = at(die), s = die.size, t = 0, gr = grower(st), lit = false;
  garden(st, gr, c, s, { t0: E0 - 0.25, leaves: 64, flowers: 14, r0: 1.0, r1: 3.6, f0: 1.9, f1: 3.4, spread: 0.16, scale: 1 });
  bloom(st, gr, c, s, { n: 10, r: 0.55, t0: E0, scale: 1 });
  bloom(st, gr, c, s, { n: 7, r: 0.45, t0: E0 + 0.12, scale: 0.72, turn: 0.45 });
  var l = light(st, { x: c.x, y: 1.6 * s, z: c.z }, '#ff8ae0', 12 * s), l2 = light(st, { x: c.x, y: 0.4 * s, z: c.z }, '#8aff9a', 8 * s);
  var halo = new T.Mesh(new T.PlaneGeometry(9 * s, 9 * s), new T.MeshBasicMaterial({ map: spriteTex(T), color: '#9aff7a', transparent: true, opacity: 0, depthWrite: false, toneMapped: false }));
  Object.assign(halo.material, ADD); halo.rotation.x = -Math.PI / 2; halo.position.set(c.x, 0.008, c.z); st.scene.add(halo);
  var ao = new T.Mesh(new T.PlaneGeometry(7.5 * s, 7.5 * s), new T.MeshBasicMaterial({ map: spriteTex(T), color: '#000000', transparent: true, opacity: 0, depthWrite: false })); ao.material.blendSrcAlpha = T.ZeroFactor; ao.material.blendDstAlpha = T.OneFactor; ao.material.blending = T.CustomBlending; ao.material.blendSrc = T.SrcAlphaFactor; ao.material.blendDst = T.OneMinusSrcAlphaFactor; ao.scale.setScalar(1.7); ao.rotation.x = -Math.PI / 2; ao.position.set(c.x, 0.003, c.z); st.scene.add(ao);
  var dimmed = [], floor = null;
  st.scene.children.forEach(function (o) { if (o.isLight && !o.userData.fey) dimmed.push({ l: o, i: o.intensity }); if (o.material && o.material.isShadowMaterial) floor = { m: o.material, o: o.material.opacity }; });
  var key = new T.PointLight('#ff9ad8', 0, 14 * s, 1.1); key.userData.fey = 1; key.castShadow = st.q.detail !== 'basic'; key.shadow.mapSize.set(512, 512); key.shadow.bias = -0.002; key.shadow.radius = 4;
  key.position.set(c.x + 0.35 * s, 2.3 * s, c.z + 0.5 * s); st.scene.add(key);
  var bugs = [0, 1, 2].map(function (i) { var b = new T.PointLight(['#d8ff7a', '#ffd36a', '#7affd8'][i], 0, 4 * s, 1.4); b.userData.fey = 1; st.scene.add(b); return b; });
  var card = titleCard(st, 'NATURAL 20', 'FEY BLOOM', '#e6a2d4', false), ev = { once: {} };
  // One soft flash as the flower breaks open, to hide the petals arriving.
  var fl = new T.Sprite(new T.SpriteMaterial({ map: spriteTex(T), color: '#fff0c8', transparent: true, opacity: 0, depthWrite: false, toneMapped: false })); Object.assign(fl.material, ADD); fl.position.set(c.x, 0.9 * s, c.z); st.scene.add(fl);
  // The fairy ring: lights on the table round the garden, waking one after another.
  var ring = [], RN = 30;
  for (var i = 0; i < RN; i++) { var a = i / RN * 6.283, rr = (3.9 + 0.15 * Math.sin(i * 2.7)) * s, sp = new T.Sprite(new T.SpriteMaterial({ map: spriteTex(T), color: i % 3 ? '#b8ff6a' : '#ffd36a', transparent: true, opacity: 0, depthWrite: false, toneMapped: false }));
    Object.assign(sp.material, ADD); sp.position.set(c.x + Math.cos(a) * rr, 0.08 * s, c.z + Math.sin(a) * rr); sp.userData.z = (0.3 + rnd() * 1.2) * 0.34 * s; sp.userData.f = 1.5 + rnd() * 4; sp.userData.p = rnd() * 6; st.scene.add(sp); ring.push(sp);
    var hc = new T.Sprite(new T.SpriteMaterial({ map: spriteTex(T), color: '#ffffff', transparent: true, opacity: 0, depthWrite: false, toneMapped: false })); Object.assign(hc.material, ADD); hc.position.copy(sp.position); st.scene.add(hc); sp.userData.hc = hc; }
  return { update: function (dt) {
    var rate = t > E0 && t < E0 + 0.14 ? 0.1 : 1, d = dt * rate; t += d;
    var k = smooth(0, 0.6, t) * (1 - smooth(LIFE - 1.2, LIFE, t)), up = hump(t, E0, E0 + 0.3, E0 + 2.2, E0 + 3.6);
    gr.step(t, LIFE);
    var fu = (t - E0) / 0.5; fl.material.opacity = fu > 0 && fu < 1 ? 0.8 * Math.sin(Math.PI * Math.min(1, fu * 2.2)) * (1 - fu) : 0; fl.scale.setScalar((2 + 5 * Math.max(0, fu)) * s);
    ring.forEach(function (sp, i) { var u = sp.userData, w = smooth(E0 + 0.5 + i * 0.03, E0 + 0.8 + i * 0.03, t), tw = 0.55 + 0.45 * Math.sin(t * u.f + u.p) * Math.sin(t * u.f * 0.37 + 2 * u.p);
      sp.material.opacity = 0.55 * w * k * tw; sp.scale.setScalar(u.z * (0.8 + 0.3 * tw)); u.hc.material.opacity = 0.9 * w * k * tw; u.hc.scale.setScalar(u.z * 0.28); });
    if (st._feyHit) st._feyHit = Math.max(0, st._feyHit - dt * 1.6);
    if (t > E0) once(ev, 'b', function () {
      st.fx.push(spray(st, { n: 320, colors: ['#ffd36a', '#ff9ae0', '#c8ff8a', '#ffffff'], size: s * 0.06, life: [1.4, 3.2], drag: 0.9, g: -0.5, blend: 'add', swirl: { x: c.x, z: c.z, k: 1.4 },
        spawn: function (j, r) { var a = r() * 6.283, v = 1 + r() * 2.6; return { p: [c.x + Math.cos(a) * 0.5 * s, (0.2 + r() * 0.6) * s, c.z + Math.sin(a) * 0.5 * s], v: [Math.cos(a) * v * s * 0.8, (1.2 + r() * 2.4) * s, Math.sin(a) * v * s * 0.8], delay: r() * 0.25 }; } }));
    });
    // Fireflies drifting through the garden for as long as it stands.
    if (t > E0 + 0.6) once(ev, 'f', function () {
      st.fx.push(spray(st, { n: 40, colors: ['#e8ff7a', '#ffe08a'], size: s * 0.07, life: [3, 5], drag: 0.2, g: -0.04, blend: 'add', swirl: { x: c.x, z: c.z, k: 0.5 },
        spawn: function (j, r) { var a = r() * 6.283, rr = (1 + r() * 2.4) * s; return { p: [c.x + Math.cos(a) * rr, (0.3 + r() * 1.6) * s, c.z + Math.sin(a) * rr], v: [(r() - 0.5) * 0.4 * s, 0, (r() - 0.5) * 0.4 * s], delay: r() * 2 }; } }));
    });
    l.l.intensity = 6 * k * smooth(E0 - 0.1, E0 + 0.4, t) * (1 + 1.5 * up); l2.l.intensity = 6 * k * smooth(E0 - 0.4, E0 + 0.6, t);
    ao.material.opacity = 0.78 * k * smooth(E0 - 0.2, E0 + 0.6, t);
    var night = k * smooth(E0 - 0.3, E0 + 0.7, t); dimmed.forEach(function (d) { d.l.intensity = d.i * (1 - 0.68 * night); }); if (floor) floor.m.opacity = floor.o + 0.4 * night;
    key.intensity = 26 * night * (0.88 + 0.12 * Math.sin(t * 2.1) * Math.sin(t * 3.7)) * (1 + 0.6 * up); key.position.x = c.x + (0.35 + 0.25 * Math.sin(t * 0.7)) * s;
    bugs.forEach(function (b, i) { var a = t * (0.5 + 0.2 * i) + i * 2.1, rr = (1.6 + 0.6 * Math.sin(t * 0.9 + i)) * s; b.position.set(c.x + Math.cos(a) * rr, (0.8 + 0.4 * Math.sin(t * 1.3 + i)) * s, c.z + Math.sin(a) * rr); b.intensity = 5 * night * smooth(E0 + 0.6, E0 + 1.4, t); }); halo.material.opacity = 0.05 * k * smooth(E0 - 0.3, E0 + 0.8, t) * (1 + 0.6 * up);
    tintDie(die, '#ff7ad8', 0.04 * k * (1 + 1.5 * up));
    card.set(Math.min(1, Math.max(0, (t - E0 - 0.2) / 3.4)));
    if (!lit && t > 0.05) { lit = true; glowNumeral(die, fi, '#ffe0f6', 1); }
    if (t >= LIFE) { dimmed.forEach(function (d) { d.l.intensity = d.i; }); if (floor) floor.m.opacity = floor.o; st.scene.remove(key); key.dispose(); bugs.forEach(function (b) { st.scene.remove(b); b.dispose(); }); ring.forEach(function (sp) { st.scene.remove(sp); st.scene.remove(sp.userData.hc); sp.material.dispose(); sp.userData.hc.material.dispose(); }); st._feyHit = 0; st.scene.remove(fl); fl.material.dispose(); gr.drop(); l.drop(); l2.drop(); card.drop(); st.scene.remove(halo); halo.geometry.dispose(); halo.material.dispose(); st.scene.remove(ao); ao.geometry.dispose(); ao.material.dispose(); tintDie(die, '#000000', 0); return false; }
    return true;
  } };
}

// Another natural 20: a vine lashes out from the bloom, coils round it and hauls it in beside the first.
function echo(st, die, fi, th, e) {
  var g = e.from, gc = at(g), gs = g.size, s = die.size, t = 0, end = LIFE - BEAT - 0.1 * e.order;
  var p0 = die.group.position.clone(), q0 = die.group.quaternion.clone(), rest = p0.y;
  var dir = new T.Vector3(p0.x - gc.x, 0, p0.z - gc.z), dist = dir.length(); dir.normalize();
  var side = new T.Vector3().crossVectors(UP, dir), stop = Math.min(dist, 2.15 * gs + 0.85 * s), qa = new T.Quaternion();
  // Stop short of any other die, counting dice already being pulled where they will end.
  (function () { var others = st.dice.filter(function (d) { return d !== die && d !== g; }), E = p0.clone().addScaledVector(dir, -(dist - stop));
    for (var n = 0; n < 24; n++) { if (others.every(function (d) { var q = d._pullTo || d.group.position; return Math.hypot(q.x - E.x, q.z - E.z) > 2.15 * s; })) break; E.lerp(p0, 0.12); }
    die._pullTo = E.clone(); stop = dist - p0.distanceTo(E); })();
  var v = vine(st, s, 160), lv = vineLeaves(st, 9, gs), gr = grower(st), small = false, lit = false, bend = (e.order % 2 ? 1 : -1) * (0.5 + rnd() * 0.4);
  var a0 = Math.atan2(-dir.z, -dir.x), thud = false, cv0 = null;
  var tip = new T.Sprite(new T.SpriteMaterial({ map: spriteTex(T), color: '#fff2a8', transparent: true, opacity: 0, depthWrite: false, toneMapped: false })); Object.assign(tip.material, ADD); st.scene.add(tip);
  var tl = new T.PointLight('#fff0a0', 0, 3.5 * gs, 1.4); tl.userData.fey = 1; st.scene.add(tl);
  var trail = []; for (var q = 0; q < 8; q++) { var tq = new T.Sprite(tip.material.clone()); st.scene.add(tq); trail.push(tq); }
  function curve(Q) {
    var root = new T.Vector3(gc.x, 0.06 * gs, gc.z).addScaledVector(dir, 0.75 * gs), d = Q.clone().setY(0).sub(root.clone().setY(0)).length(), pts = [root];
    // The lash: up off the table and across in a sideways arc.
    [0.3, 0.6, 0.85].forEach(function (f, i) { pts.push(root.clone().lerp(Q, f).addScaledVector(side, bend * gs * Math.sin(f * Math.PI)).setY((0.35 + 1.5 * Math.sin(f * Math.PI)) * gs * Math.min(1.4, 0.5 + d / (5 * gs)) + 0.1 * gs)); });
    // The coil: one and a half turns round the die, climbing it.
    for (var i = 0; i <= 22; i++) { var u = i / 22, a = a0 + u * 15.7 * (bend > 0 ? 1 : -1), r = (0.98 - 0.22 * Math.abs(u - 0.5) * 2) * s; pts.push(new T.Vector3(Q.x + Math.cos(a) * r, Q.y - 0.7 * s + u * 1.35 * s, Q.z + Math.sin(a) * r)); }
    return new T.CatmullRomCurve3(pts, false, 'centripetal');
  }
  return { update: function (dt) {
    t += dt;
    // The lash goes out fast and slows into the coil; the coil cinches; a beat; then a hard yank.
    var grow = out3(Math.min(1, t / 0.5)) * 0.72 + 0.28 * smooth(0.42, 0.78, t);
    var cinch = smooth(0.78, 0.92, t), brace = hump(t, 0.9, 1.0, 1.02, 1.1), pr = (t - 1.08) / 0.5;
    var pull = pr <= 0 ? 0 : backOut(pr), land = Math.min(1, Math.max(0, pr));
    // Hauled in: a lean away as it braces, then flung across in a low arc, rolling over once, and it lands with a bump.
    var P = p0.clone().addScaledVector(dir, -(dist - stop) * pull + 0.1 * s * brace);
    P.y = rest + Math.sin(Math.PI * land) * 0.9 * s * Math.min(1, (dist - stop) / (3 * s));
    die.group.position.copy(P);
    qa.setFromAxisAngle(side, -6.2832 * smooth(0, 1, land) + 0.15 * brace); die.group.quaternion.copy(q0).premultiply(qa);
    if (land >= 1 && !thud) { thud = true; st._feyHit = 1;
      st.fx.push(spray(st, { n: 50, colors: ['#e8ff7a', '#ffe08a'], size: gs * 0.07, life: [1.5, 2.8], drag: 0.8, g: -0.2, blend: 'add', swirl: { x: gc.x, z: gc.z, k: 0.9 },
        spawn: function (j, r) { var a = r() * 6.283, rr = (0.8 + r() * 1.6) * gs; return { p: [gc.x + Math.cos(a) * rr, 0.3 * gs, gc.z + Math.sin(a) * rr], v: [Math.cos(a) * 1.2 * gs, (0.8 + r()) * gs, Math.sin(a) * 1.2 * gs] }; } })); var c3 = at(die);
      st.fx.push(spray(st, { n: 60, colors: ['#e8ff9a', '#ffc8f0', '#ffffff'], size: s * 0.05, life: [0.5, 1.1], drag: 2.2, g: 1.2, blend: 'add',
        spawn: function (j, r) { var a = r() * 6.283, v = (1.5 + r() * 2) * s; return { p: [c3.x, 0.1 * s, c3.z], v: [Math.cos(a) * v, (0.4 + r()) * s, Math.sin(a) * v] }; } })); }
    tip.position.copy(cv0 ? cv0.getPointAt(Math.min(1, grow)) : P); tip.material.opacity = 0.9 * (1 - smooth(0.85, 1.0, t)) * smooth(0, 0.05, t); tip.scale.setScalar(0.55 * gs); tl.position.copy(tip.position); tl.intensity = 7 * tip.material.opacity;
    trail.forEach(function (tq, q) { var uu = Math.max(0, Math.min(1, grow) - (q + 1) * 0.022); if (cv0) tq.position.copy(cv0.getPointAt(uu)); tq.material.opacity = tip.material.opacity * 0.6 * (1 - q / 8); tq.scale.setScalar(0.42 * gs * (1 - q / 10)); });
    var k = 1 - smooth(end - 1.4, end - 0.1, t), cv = curve(P); cv0 = cv;
    v.set(cv, grow * k, (0.12 + 0.025 * cinch) * gs); lv.set(cv, grow, k);
    v.mesh.material.emissiveIntensity = 0.3 + 1.0 * hump(t, 0.95, 1.08, 1.4, 1.9); if (e.order === 0) bark.offset.y -= dt * 0.9;
    if (t > 0.8 && !lit) { lit = true; glowNumeral(die, fi, '#ffe0f6', 0.9); var cc = at(die);
      st.fx.push(spray(st, { n: 70, colors: ['#fff2a8', '#ff9ae0', '#c8ff8a'], size: s * 0.06, life: [0.5, 1.2], drag: 2, g: -0.3, blend: 'add',
        spawn: function (j, r) { var a = r() * 6.283, ph = r() * 3.14, v = (1.6 + r() * 2.2) * s; return { p: [cc.x, cc.y, cc.z], v: [Math.cos(a) * Math.sin(ph) * v, Math.cos(ph) * v, Math.sin(a) * Math.sin(ph) * v] }; } })); }
    // Once it arrives, a small flower of its own opens round it.
    if (land >= 1 && !small) { small = true; var c2 = at(die); bloom(st, gr, c2, s, { n: 7, r: 0.5, t0: t, scale: 0.62 }); garden(st, gr, c2, s, { t0: t, leaves: 12, flowers: 3, r0: 0.9, r1: 1.8, f0: 1.2, f1: 1.7, spread: 0.15, scale: 0.7 }); }
    gr.step(t, end);
    tintDie(die, '#ff7ad8', 0.1 * k * smooth(0.9, 1.4, t));
    if (t >= end) { die._pullTo = null; v.drop(); lv.drop(); gr.drop(); st.scene.remove(tip); tip.material.dispose(); st.scene.remove(tl); tl.dispose(); trail.forEach(function (tq) { st.scene.remove(tq); tq.material.dispose(); }); tintDie(die, '#000000', 0); return false; }
    return true;
  } };
}

registerCrit('feybloom', { name: 'Fey bloom', kind: 'succ', what: 'A wild flower bursts open round the die and the garden spreads over the table.', fx: fx, beat: BEAT, peak: E0 + 2,
  echo: echo, echoWhat: 'A vine lashes out from the bloom, coils round this die and pulls it in.' });
export { grower, cell, leafMat, backOut, vine, vineLeaves, garden, bloom, TX as FEYTX };
