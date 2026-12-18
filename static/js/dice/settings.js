// ==================== Settings ====================
// Metal and small stones built onto a crystal die to hold it, the way jewellery holds a gem: claws,
// caps, cups, pavé, chain, straps, vines, wire, or crystals grown from the corners. Each is built in
// the die's own space over the plain die's corners and edges, from the engine's kit, whose metal and
// stones see the jeweller's tents. A set names one with setting: { kind, ...options }.
import { registerSetting } from './engine.js';

function geom(T, die) {
  var s = die.size, sd = die.sd;
  var V = sd.v.map(function (p) { return new T.Vector3(p.x, p.y, p.z).multiplyScalar(s); });
  var nb = V.map(function () { return new Set(); });
  sd.faces.forEach(function (f) { for (var i = 0; i < f.idx.length; i++) { var a = f.idx[i], b = f.idx[(i + 1) % f.idx.length]; nb[a].add(b); nb[b].add(a); } });
  var E = []; nb.forEach(function (set, a) { set.forEach(function (b) { if (a < b) E.push([a, b]); }); });
  var F = sd.faces.map(function (f) { return { idx: f.idx, n: new T.Vector3(f.n.x, f.n.y, f.n.z), c: new T.Vector3(f.c.x, f.c.y, f.c.z).multiplyScalar(s) }; });
  return { V: V, nb: nb.map(function (x) { return Array.from(x); }), E: E, s: s, F: F };
}
function rnd(seed) { return function () { seed |= 0; seed = seed + 0x6D2B79F5 | 0; var t = Math.imul(seed ^ seed >>> 15, 1 | seed); t = t + Math.imul(t ^ t >>> 7, 61 | t) ^ t; return ((t ^ t >>> 14) >>> 0) / 4294967296; }; }
function merge(T, list) {
  var n = 0; list = list.map(function (g) { g = g.index ? g.toNonIndexed() : g; if (!g.attributes.normal) g.computeVertexNormals(); n += g.attributes.position.count; return g; });
  var pos = new Float32Array(n * 3), nor = new Float32Array(n * 3), o = 0;
  list.forEach(function (g) { pos.set(g.attributes.position.array, o * 3); nor.set(g.attributes.normal.array, o * 3); o += g.attributes.position.count; g.dispose(); });
  var geo = new T.BufferGeometry(); geo.setAttribute('position', new T.BufferAttribute(pos, 3)); geo.setAttribute('normal', new T.BufferAttribute(nor, 3));
  return geo;
}
function mesh(T, list, mat) { var m = new T.Mesh(merge(T, list), mat); m.castShadow = true; m.receiveShadow = true; return m; }
function place(T, g, X, Y, Z, at) { g.applyMatrix4(new T.Matrix4().makeBasis(X, Y, Z).setPosition(at)); return g; }
function frameAt(T, X0) { var X = X0.clone().normalize(), Y = Math.abs(X.y) < 0.9 ? new T.Vector3(0, 1, 0) : new T.Vector3(1, 0, 0), Z = new T.Vector3().crossVectors(X, Y).normalize(); Y.crossVectors(Z, X); return [X, Y, Z]; }
// A tube along points, its radius running from r0 to r1.
function tube(T, pts, r0, r1, rad) {
  var curve = new T.CatmullRomCurve3(pts), seg = Math.max(8, pts.length * 6), g = new T.TubeGeometry(curve, seg, 1, rad || 8, false);
  var p = g.attributes.position, k = 0;
  for (var i = 0; i <= seg; i++) {
    var c = curve.getPointAt(i / seg), r = r0 + (r1 - r0) * (i / seg);
    for (var j = 0; j <= (rad || 8); j++, k++) { var v = new T.Vector3().fromBufferAttribute(p, k).sub(c).multiplyScalar(r).add(c); p.setXYZ(k, v.x, v.y, v.z); }
  }
  g.computeVertexNormals(); return g;
}
function ball(T, at, r, out, flat) { var g = new T.SphereGeometry(r, 16, 12); if (flat) g.scale(flat, 1, 1); var f = frameAt(T, out || at); return place(T, g, f[0], f[1], f[2], at); }
// Faces meeting at vertex vi, each with its two edges at that corner.
function corner(G, vi) {
  var out = [];
  G.F.forEach(function (f, fi) { var k = f.idx.indexOf(vi); if (k < 0) return; out.push({ f: f, a: f.idx[(k + f.idx.length - 1) % f.idx.length], b: f.idx[(k + 1) % f.idx.length] }); });
  return out;
}
// A faceted metal cap over a corner: one plate per face, raised d, reaching t along each edge, with walls.
function cap(T, G, vi, t, d, list, rivet) {
  var V = G.V, P = V[vi], apex = P.clone().add(P.clone().normalize().multiplyScalar(d * 1.25));
  corner(G, vi).forEach(function (c) {
    var n = c.f.n, pa = P.clone().lerp(V[c.a], t), pb = P.clone().lerp(V[c.b], t);
    var A = pa.clone().addScaledVector(n, d), B = pb.clone().addScaledVector(n, d);
    var pos = [apex, A, B, A, pa, pb, A, pb, B].map(function (v) { return [v.x, v.y, v.z]; }).flat();
    var g = new T.BufferGeometry(); g.setAttribute('position', new T.BufferAttribute(new Float32Array(pos), 3));
    // keep every triangle facing out
    var a = new T.Vector3(), b = new T.Vector3(), cc = new T.Vector3(), arr = g.attributes.position.array;
    for (var i = 0; i < 9; i += 3) {
      a.fromArray(arr, i * 3); b.fromArray(arr, i * 3 + 3); cc.fromArray(arr, i * 3 + 6);
      var nn = new T.Vector3().crossVectors(b.clone().sub(a), cc.clone().sub(a)), mid = a.clone().add(b).add(cc).multiplyScalar(1 / 3);
      if (nn.dot(mid) < 0) { arr.set([b.x, b.y, b.z], i * 3); arr.set([a.x, a.y, a.z], i * 3 + 3); }
    }
    g.computeVertexNormals(); list.push(g);
    if (rivet) { var m = apex.clone().add(A).add(B).multiplyScalar(1 / 3).lerp(pa.clone().add(pb).multiplyScalar(0.5).addScaledVector(n, d), 0.35); rivet.push(ball(T, m.addScaledVector(n, d * 0.1), d * 0.75, n, 0.45)); }
  });
}

// Dragon talons: a knuckle at each corner and a curved, tapering claw hooked over each face.
registerSetting('talon', function (T, die, kit, o) {
  var G = geom(T, die), r = (o.width || 0.03) * G.s, list = [];
  G.V.forEach(function (P, vi) {
    var out = P.clone().normalize();
    list.push(ball(T, P.clone().addScaledVector(out, r * 0.5), r * 1.9));
    corner(G, vi).forEach(function (c) {
      var tip = P.clone().lerp(c.f.c, o.reach || 0.34), n = c.f.n, pts = [];
      for (var i = 0; i <= 6; i++) { var t = i / 6, p = P.clone().lerp(tip, t); p.addScaledVector(n, r * (0.5 + 1.3 * Math.sin(Math.PI * Math.min(1, t * 0.9)) * (1 - t * 0.55))); p.addScaledVector(out, r * (1 - t) * 0.6); pts.push(p); }
      pts[6].addScaledVector(n, -r * 0.9);
      list.push(tube(T, pts, r * 1.2, r * 0.1, 10));
    });
  });
  return { parts: [mesh(T, list, kit.metal(o.mat))] };
});

// Jeweller's V-prong caps: a polished faceted shell over each point.
registerSetting('vcap', function (T, die, kit, o) {
  var G = geom(T, die), d = (o.width || 0.025) * G.s, list = [], riv = [];
  G.V.forEach(function (P, vi) { cap(T, G, vi, o.reach || 0.2, d, list, o.rivets ? riv : null); });
  var parts = [mesh(T, list, kit.metal(o.mat))];
  if (riv.length) parts.push(mesh(T, riv, kit.metal(o.rivetMat || o.mat)));
  return { parts: parts };
});

// Pavé: a row of small brilliant stones along every edge between two fine rails, beads at the corners.
registerSetting('pave', function (T, die, kit, o) {
  var G = geom(T, die), r = (o.width || 0.022) * G.s, rails = [], gems = [];
  var prof = [[0, -r * 1.1], [r * 1.0, -r * 0.1], [r * 1.0, 0], [r * 0.55, r * 0.45], [0, r * 0.45]].map(function (p) { return new T.Vector2(p[0], p[1]); });
  G.E.forEach(function (e) {
    var A = G.V[e[0]], B = G.V[e[1]], L = A.distanceTo(B), out = A.clone().add(B).normalize(), dir = B.clone().sub(A).normalize();
    var side = new T.Vector3().crossVectors(dir, out).normalize();
    [-1, 1].forEach(function (sg) { var off = side.clone().multiplyScalar(sg * r * 1.25).addScaledVector(out, -r * 0.1); rails.push(tube(T, [A.clone().add(off), A.clone().lerp(B, 0.5).add(off), B.clone().add(off)], r * 0.28, r * 0.28, 6)); });
    var n = Math.floor(L / (r * 2.25));
    for (var i = 1; i < n; i++) {
      var at = A.clone().lerp(B, i / n).addScaledVector(out, r * 0.2), g = new T.LatheGeometry(prof, 8);
      gems.push(place(T, g, dir, out, side, at));
      // tiny claws between stones
      if (i > 1) rails.push(ball(T, A.clone().lerp(B, (i - 0.5) / n).addScaledVector(out, r * 0.55), r * 0.3));
    }
  });
  G.V.forEach(function (P) { rails.push(ball(T, P.clone().addScaledVector(P.clone().normalize(), r * 0.2), r * 1.25)); });
  return { parts: [mesh(T, rails, kit.metal(o.mat)), mesh(T, gems, kit.stone(o.gem))] };
});

// Crown prongs: tapered claws along the edges from each corner, which holds a round cabochon.
registerSetting('crown', function (T, die, kit, o) {
  var G = geom(T, die), r = (o.width || 0.03) * G.s, list = [], gems = [];
  G.V.forEach(function (P, vi) {
    var out = P.clone().normalize();
    G.nb[vi].forEach(function (b) {
      var B = G.V[b], m = P.clone().lerp(B, o.reach || 0.24);
      list.push(tube(T, [P.clone().addScaledVector(out, r), P.clone().lerp(m, 0.5).addScaledVector(out, r * 0.9), m.clone().addScaledVector(out, r * 0.2)], r * 0.85, r * 0.25, 8));
    });
    list.push(ball(T, P.clone().addScaledVector(out, r * 0.6), r * 1.55));
    gems.push(ball(T, P.clone().addScaledVector(out, r * 1.7), r * 1.05, out, 0.75));
  });
  return { parts: [mesh(T, list, kit.metal(o.mat)), mesh(T, gems, kit.stone(o.gem))] };
});

// Gold tendrils that grow from each corner and twine round the edges, ending in a leaf.
registerSetting('vine', function (T, die, kit, o) {
  var G = geom(T, die), r = (o.width || 0.018) * G.s, list = [], leaves = [], R = rnd(7);
  G.E.forEach(function (e) {
    [[e[0], e[1]], [e[1], e[0]]].forEach(function (ab, half) {
      var A = G.V[ab[0]], B = G.V[ab[1]], dir = B.clone().sub(A).normalize(), out = A.clone().add(B).normalize();
      var side = new T.Vector3().crossVectors(dir, out).normalize(), pts = [], turns = 1.25 + R() * 0.5, ph = R() * 6.28, end = 0.46 + R() * 0.06;
      for (var i = 0; i <= 14; i++) {
        var t = i / 14, a = ph + t * turns * Math.PI * 2, rr = r * (2.4 - 1.2 * t);
        var p = A.clone().lerp(B, t * end).addScaledVector(out, Math.max(0, Math.cos(a)) * rr + r * 0.6).addScaledVector(side, Math.sin(a) * rr);
        pts.push(p);
      }
      list.push(tube(T, pts, r * 1.05, r * 0.3, 6));
      var tip = pts[14], g = new T.SphereGeometry(r * 2.2, 10, 6); g.scale(1, 0.25, 0.55);
      leaves.push(place(T, g, dir, out, side, tip.clone().addScaledVector(out, r * 0.3)));
    });
  });
  G.V.forEach(function (P) { list.push(ball(T, P.clone().addScaledVector(P.clone().normalize(), r * 0.8), r * 2)); });
  return { parts: [mesh(T, list, kit.metal(o.mat)), mesh(T, leaves, kit.metal(o.leafMat || o.mat))] };
});

// Druzy: clusters of small quartz points grown out of each corner.
registerSetting('druzy', function (T, die, kit, o) {
  var G = geom(T, die), r = (o.width || 0.03) * G.s, list = [], R = rnd(11);
  G.V.forEach(function (P) {
    var out = P.clone().normalize(), f = frameAt(T, out);
    for (var k = 0; k < (o.count || 9); k++) {
      var a = R() * Math.PI * 2, spread = 0.15 + R() * 0.55, h = r * (1.4 + R() * 2.4), w = r * (0.4 + R() * 0.3);
      var dir = out.clone().addScaledVector(f[1], Math.cos(a) * spread).addScaledVector(f[2], Math.sin(a) * spread).normalize();
      var body = new T.CylinderGeometry(w, w, h, 6, 1, false); body.translate(0, h / 2, 0);
      var tipg = new T.ConeGeometry(w, w * 1.8, 6); tipg.translate(0, h + w * 0.9, 0);
      var ff = frameAt(T, dir), base = P.clone().addScaledVector(dir, -r * 1.2).addScaledVector(f[1], Math.cos(a) * r * spread).addScaledVector(f[2], Math.sin(a) * r * spread);
      [body, tipg].forEach(function (g) { g.rotateZ(-Math.PI / 2); list.push(place(T, g, ff[0], ff[1], ff[2], base)); });
    }
  });
  return { parts: [mesh(T, list, kit.stone(Object.assign({ ior: 1.55, flatShading: true, color: '#cfe0ff', transparent: true, opacity: 0.6, envMapIntensity: 3.2 }, o.gem)))] };
});

// Wire-wrapped: a few strands of fine wire wound round the stone the way crystal pendants are wrapped,
// each strand hugging the faces, with a tight coil where the strands cross.
registerSetting('wrap', function (T, die, kit, o) {
  var G = geom(T, die), r = (o.width || 0.012) * G.s, list = [], R = rnd(3);
  function surf(d) { var best = 1e9; G.F.forEach(function (f) { var k = d.dot(f.n); if (k > 1e-4) best = Math.min(best, f.c.dot(f.n) / k); }); return d.clone().multiplyScalar(best + r * 1.1); }
  var axes = o.axes || [[0.2, 1, 0.1], [1, 0.15, 0.4], [-0.5, 0.3, 1]];
  axes.forEach(function (ax, ai) {
    var A = new T.Vector3().fromArray(ax).normalize(), f = frameAt(T, A);
    for (var s3 = 0; s3 < (o.strands || 3); s3++) {
      var pts = [], tilt = (s3 - 1) * 0.045, ph = R() * 6.28;
      for (var i = 0; i <= 96; i++) {
        var a = i / 96 * Math.PI * 2, tw = Math.sin(a * 9 + ph) * 0.012;
        var d = f[1].clone().multiplyScalar(Math.cos(a)).addScaledVector(f[2], Math.sin(a)).addScaledVector(A, tilt + tw).normalize();
        pts.push(surf(d));
      }
      list.push(tube(T, pts, r, r, 6));
    }
  });
  // a coil where the first two wraps cross
  var X = new T.Vector3().fromArray(axes[0]).normalize().cross(new T.Vector3().fromArray(axes[1]).normalize()).normalize(), cf = frameAt(T, X), base = surf(X), cp = [];
  for (var i = 0; i <= 60; i++) { var a = i / 60 * Math.PI * 2 * 4, rr = r * (4.5 - 2.5 * i / 60); cp.push(base.clone().addScaledVector(cf[1], Math.cos(a) * rr).addScaledVector(cf[2], Math.sin(a) * rr).addScaledVector(X, r * (1 + i / 60 * 2))); }
  list.push(tube(T, cp, r * 1.1, r * 1.1, 6));
  return { parts: [mesh(T, list, kit.metal(o.mat))] };
});

// Silver prongs: a polished bead at each corner with claws along the edges.
registerSetting('prong', function (T, die, kit, o) {
  var G = geom(T, die), r = (o.width || 0.03) * G.s, list = [];
  G.V.forEach(function (P, vi) {
    var out = P.clone().normalize();
    G.nb[vi].forEach(function (b) { var m = P.clone().lerp(G.V[b], o.reach || 0.24); list.push(tube(T, [P.clone().addScaledVector(out, r * 0.6), P.clone().lerp(m, 0.5).addScaledVector(out, r * 0.7), m.clone().addScaledVector(out, r * 0.15)], r * 0.8, r * 0.22, 8)); });
    list.push(ball(T, P.clone().addScaledVector(out, r * 0.5), r * 1.45));
  });
  return { parts: [mesh(T, list, kit.metal(o.mat))] };
});

// Collets: each corner sits in a round metal cup with a beaded rim, the way a single stone is set in a ring.
registerSetting('collet', function (T, die, kit, o) {
  var G = geom(T, die), R = (o.width || 0.13) * G.s, list = [];
  G.V.forEach(function (P) {
    var out = P.clone().normalize(), f = frameAt(T, out), h = R * 0.75;
    var cup = new T.CylinderGeometry(R, R * 0.4, h * 1.4, 28, 1, true); cup.rotateZ(-Math.PI / 2);
    list.push(place(T, cup, f[0], f[1], f[2], P.clone().addScaledVector(out, -h * 0.75)));
    var ring = new T.TorusGeometry(R, R * 0.09, 8, 40); ring.rotateY(Math.PI / 2);
    list.push(place(T, ring, f[0], f[1], f[2], P.clone().addScaledVector(out, -h * 0.75 + h / 2)));
    for (var i = 0; i < 18; i++) { var a = i / 18 * Math.PI * 2; list.push(ball(T, P.clone().addScaledVector(out, -h * 0.75 + h / 2 + R * 0.08).addScaledVector(f[1], Math.cos(a) * R).addScaledVector(f[2], Math.sin(a) * R), R * 0.07)); }
  });
  return { parts: [mesh(T, list, kit.metal(Object.assign({ side: T.DoubleSide }, o.mat)))] };
});

// Crossed straps: two flat bands of steel buckled round the stone, riveted where they cross the faces.
registerSetting('strap', function (T, die, kit, o) {
  var G = geom(T, die), w = (o.width || 0.1) * G.s, th = w * 0.3, list = [], riv = [];
  function surf(d, off) { var best = 1e9; G.F.forEach(function (f) { var k = d.dot(f.n); if (k > 1e-4) best = Math.min(best, f.c.dot(f.n) / k); }); return d.clone().multiplyScalar(best + off); }
  (o.axes || [[0.15, 1, 0.2], [1, 0.1, -0.3]]).forEach(function (ax) {
    var A = new T.Vector3().fromArray(ax).normalize(), f = frameAt(T, A), pos = [], N = 160;
    var ring = function (a, off, side) { var d = f[1].clone().multiplyScalar(Math.cos(a)).addScaledVector(f[2], Math.sin(a)).addScaledVector(A, side * w / G.s * 0.5).normalize(); return surf(d, off); };
    for (var i = 0; i < N; i++) {
      var a0 = i / N * Math.PI * 2, a1 = (i + 1) / N * Math.PI * 2;
      var q4 = [[th, -1], [th, 1], [th * 0.2, 1], [th * 0.2, -1]];
      for (var k = 0; k < 4; k++) {
        var u = q4[k], v = q4[(k + 1) % 4];
        var p00 = ring(a0, u[0], u[1]), p01 = ring(a0, v[0], v[1]), p10 = ring(a1, u[0], u[1]), p11 = ring(a1, v[0], v[1]);
        [p00, p10, p11, p00, p11, p01].forEach(function (p) { pos.push(p.x, p.y, p.z); });
      }
      if (i % 20 === 10) { [-0.6, 0.6].forEach(function (sd) { var rp = ring(a0, th * 1.1, sd * 0.8); riv.push(ball(T, rp, w * 0.12, rp, 0.5)); }); }
    }
    var g = new T.BufferGeometry(); g.setAttribute('position', new T.BufferAttribute(new Float32Array(pos), 3)); g.computeVertexNormals(); list.push(g);
  });
  return { parts: [mesh(T, list, kit.metal(Object.assign({ side: T.DoubleSide, flatShading: true }, o.mat))), mesh(T, riv, kit.metal(o.rivetMat || o.mat))] };
});

// Chain: fine links laid along every edge, with a ring at each corner.
registerSetting('chain', function (T, die, kit, o) {
  var G = geom(T, die), r = (o.width || 0.016) * G.s, list = [];
  G.E.forEach(function (e) {
    var A = G.V[e[0]], B = G.V[e[1]], L = A.distanceTo(B), dir = B.clone().sub(A).normalize(), out = A.clone().add(B).normalize(), side = new T.Vector3().crossVectors(dir, out).normalize();
    var n = Math.floor(L / (r * 3.4));
    for (var i = 1; i < n; i++) {
      var g = new T.TorusGeometry(r * 1.5, r * 0.42, 6, 14); g.scale(1.35, 1, 1);
      var at = A.clone().lerp(B, i / n).addScaledVector(out, r * 0.9);
      if (i % 2) place(T, g, dir, out, side, at); else place(T, g, dir, side, out, at);
      list.push(g);
    }
  });
  G.V.forEach(function (P) { var out = P.clone().normalize(), f = frameAt(T, out), g = new T.TorusGeometry(r * 2.4, r * 0.55, 8, 20); g.rotateY(Math.PI / 2); list.push(place(T, g, f[0], f[1], f[2], P.clone().addScaledVector(out, r * 0.6))); });
  return { parts: [mesh(T, list, kit.metal(o.mat))] };
});
