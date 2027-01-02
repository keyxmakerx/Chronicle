// What the crits with creatures and forged things share: a body swept along a path every frame, lofted shapes, horns, and small textures
// drawn in code.
import { share } from '../engine.js';
import { T } from './stage3d.js';
export var V = function (x, y, z) { return new T.Vector3(x, y, z); };
export function table(curve, n) { var p = curve.getSpacedPoints(n), L = curve.getLength(); return { L: L, at: function (d) { var u = Math.max(0, Math.min(1, d / L)) * n, i = Math.min(n - 1, Math.floor(u)); return p[i].clone().lerp(p[i + 1], u - i); } }; }
// N rings of R points. set(point(u), radius(u), flat): v runs along the body, u round it from the belly.
export function body(N, R, mat) {
  var pos = new Float32Array((N + 1) * (R + 1) * 3), uv = new Float32Array((N + 1) * (R + 1) * 2), idx = [];
  for (var i = 0; i < N; i++) for (var j = 0; j < R; j++) { var a = i * (R + 1) + j, b = a + R + 1; idx.push(a, a + 1, b, b, a + 1, b + 1); }
  for (i = 0; i <= N; i++) for (j = 0; j <= R; j++) { uv[(i * (R + 1) + j) * 2] = j / R; uv[(i * (R + 1) + j) * 2 + 1] = i / N; }
  var g = new T.BufferGeometry(); g.setAttribute('position', new T.BufferAttribute(pos, 3)); g.setAttribute('uv', new T.BufferAttribute(uv, 2)); g.setIndex(idx);
  var m = new T.Mesh(g, mat); m.frustumCulled = false; m.castShadow = m.receiveShadow = true;
  var frames = [];
  m.set = function (pt, rad, squash) {
    var P = [], i; for (i = 0; i <= N; i++) P.push(pt(i / N));
    frames.length = 0;
    for (i = 0; i <= N; i++) { var t = P[Math.min(N, i + 1)].clone().sub(P[Math.max(0, i - 1)]); if (t.lengthSq() < 1e-10) t.set(1, 0, 0); t.normalize();
      var side = V(0, 1, 0).cross(t); if (side.lengthSq() < 1e-6) side.set(1, 0, 0); side.normalize(); var up = t.clone().cross(side).normalize(), r = rad(i / N);
      frames.push({ p: P[i], t: t, side: side, up: up, r: r });
      for (var j = 0; j <= R; j++) { var th = j / R * 6.28318 - 1.5708, cs = Math.cos(th) * r, sn = Math.sin(th) * r * (squash || 1), o = (i * (R + 1) + j) * 3;
        pos[o] = P[i].x + side.x * cs + up.x * sn; pos[o + 1] = P[i].y + side.y * cs + up.y * sn; pos[o + 2] = P[i].z + side.z * cs + up.z * sn; } }
    g.attributes.position.needsUpdate = true; g.computeVertexNormals();
    // Close the seam's normals so no line shows along the belly.
    var n = g.attributes.normal; for (i = 0; i <= N; i++) { var a = i * (R + 1), b = a + R, x = n.getX(a) + n.getX(b), y = n.getY(a) + n.getY(b), z = n.getZ(a) + n.getZ(b), l = Math.hypot(x, y, z) || 1; n.setXYZ(a, x / l, y / l, z / l); n.setXYZ(b, x / l, y / l, z / l); }
  };
  m.frame = function (u) { return frames[Math.max(0, Math.min(N, Math.round(u * N)))]; };
  return m;
}
// Kept for every throw on the page, so it is made with share().
export function canvasTex(w, h, draw, srgb) { var c = document.createElement('canvas'); c.width = w; c.height = h; draw(c.getContext('2d'), w, h); var t = new T.CanvasTexture(c); t.wrapS = t.wrapT = T.RepeatWrapping; t.anisotropy = 8; if (srgb) t.colorSpace = T.SRGBColorSpace; return share(t); }
// A shape lofted through ellipses [x along, half width, half height, centre height].
export function loft(secs, R) {
  R = R || 14; var c = new T.CatmullRomCurve3(secs.map(function (s) { return V(s[0], s[1], s[2]); }), false, 'centripetal'), y = new T.CatmullRomCurve3(secs.map(function (s) { return V(s[0], s[3], 0); }), false, 'centripetal'), N = secs.length * 5, pos = [], uv = [], idx = [];
  for (var i = 0; i <= N; i++) { var q = c.getPoint(i / N), h = y.getPoint(i / N); for (var j = 0; j <= R; j++) { var a = j / R * 6.28318 - 1.5708, cs = Math.cos(a), sn = Math.sin(a); pos.push(q.x, h.y + sn * Math.abs(q.z), cs * Math.abs(q.y)); uv.push(j / R, i / N); } }
  for (i = 0; i < N; i++) for (j = 0; j < R; j++) { a = i * (R + 1) + j; var b = a + R + 1; idx.push(a, b, a + 1, b, b + 1, a + 1); }
  var g = new T.BufferGeometry(); g.setAttribute('position', new T.Float32BufferAttribute(pos, 3)); g.setAttribute('uv', new T.Float32BufferAttribute(uv, 2)); g.setIndex(idx); g.computeVertexNormals(); return g;
}
// A bent, tapering horn or claw from the origin along +x, curling by the given amounts.
export function horn(len, r, up, out) { var c = new T.QuadraticBezierCurve3(V(0, 0, 0), V(len * .55, up * .2, out * .2), V(len, up, out)), g = new T.TubeGeometry(c, 14, r, 8), p = g.attributes.position; for (var i = 0; i <= 14; i++) { var q = c.getPointAt(i / 14), k = Math.pow(1 - i / 14, .8); for (var j = 0; j <= 8; j++) { var o = i * 9 + j; p.setXYZ(o, q.x + (p.getX(o) - q.x) * k, q.y + (p.getY(o) - q.y) * k, q.z + (p.getZ(o) - q.z) * k); } } g.computeVertexNormals(); return g; }
