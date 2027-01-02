// ==================== Warded ====================
// Keyed runestone: it took the plain Runestone set's place, so a saved pick of that set gets these dice,
// and a saved colour it no longer has plays its first colour (coloursOf).
// Dark polished stone with invented sigils inlaid in its corners and a warding line round every face,
// lit from inside; the numbers are solid and heavy so they read over the glow. When thrown, each die
// is conjured: a ring of sigils opens where it starts, the die comes out of it and the ring closes
// behind it. The rings only follow a die's own flight, so a throw's result is the same as any other.
import { hexA, mix, mulberry, paintNumeral, registerSet, strokeW } from '../engine.js';
import { sigil, annulus, wardMat, shardGeo, shardMat } from '../crits/wardkit.js';

// stone: [light, dark, vein]; glow: the light in the sigils; inlay: their colour with no light on them.
var WARD = [
  { key: 'violet', name: 'Violet ward', note: 'Black slate, violet sigils, white numbers', stone: ['#34303e', '#15131b', '#4a4458'], glow: '#9a62ff', inlay: '#8a5ee8', metal: '#8d8798',
    ink: '#f3eeff', keyline: 'rgba(6,3,14,.96)', burn: '#c8a6ff', base: { grad: ['#34303e', '#15131b'], rough: 0.4 } },
  { key: 'ivory', name: 'Ivory and gold', note: 'Pale chalkstone, gold sigils, black numbers', stone: ['#ece6d8', '#c9bea6', '#ddd2bc'], glow: '#ffa21f', inlay: '#d08e1a', metal: '#a8874a',
    ink: '#1a1420', keyline: 'rgba(255,236,190,.9)', burn: '#3a1a04', base: { grad: ['#ece6d8', '#c4b89e'], rough: 0.45 }, light: true },
  { key: 'jade', name: 'Jade ward', note: 'Deep green stone, jade sigils, pale numbers', stone: ['#22332e', '#0c1714', '#35504a'], glow: '#2fe0a8', inlay: '#2ab08a', metal: '#7f9590',
    ink: '#e8fff6', keyline: 'rgba(2,10,8,.96)', burn: '#7af2c8', base: { grad: ['#22332e', '#0c1714'], rough: 0.4 } }
];

// ---------- The face ----------
function inset(lay, k) { var cx = lay.cv / 2, cy = lay.cv / 2; return lay.inner.map(function (p) { return [cx + (p[0] - cx) * k, cy + (p[1] - cy) * k]; }); }
// Where the corner sigils go: in each corner clear of the number, as big as the corner allows.
function corners(lay) {
  var out = [], P = inset(lay, 0.9), n = P.length, cx = lay.cx, cy = lay.cy;
  if (lay.sub) return out;
  var hw = lay.h * (lay.label.length > 1 ? 0.55 : 0.36), hh = lay.h * 0.5;
  P.forEach(function (p, i) {
    var a = P[(i + n - 1) % n], b = P[(i + 1) % n];
    var ux = a[0] - p[0], uy = a[1] - p[1], vx = b[0] - p[0], vy = b[1] - p[1], la = Math.hypot(ux, uy), lb = Math.hypot(vx, vy);
    ux /= la; uy /= la; vx /= lb; vy /= lb;
    var bx = ux + vx, by = uy + vy, bl = Math.hypot(bx, by); bx /= bl; by /= bl;
    var half = Math.acos(Math.max(-1, Math.min(1, ux * vx + uy * vy))) / 2, sn = Math.sin(half);
    // Step in along the bisector until a circle of radius d*sin(half) clears the number's box.
    for (var d = lay.cv * 0.05; d < lay.cv * 0.6; d += lay.cv * 0.01) {
      var x = p[0] + bx * d, y = p[1] + by * d, r = d * sn / (1 + sn);
      var gx = Math.max(Math.abs(x - cx) - hw, 0), gy = Math.max(Math.abs(y - cy) - hh, 0);
      if (Math.hypot(gx, gy) < r * 0.75) break;
      var cand = { x: x, y: y, r: r };
    }
    if (cand && cand.r > lay.cv * 0.04) out.push({ x: cand.x, y: cand.y, r: Math.min(cand.r, lay.cv * 0.16), i: i });
  });
  return out;
}
// The warding line: one inlaid band round the face, broken where a corner sigil sits, with a few
// studs along it. Returns the studs so they can glow.
function wardLine(g, lay, cs, w, studsOnly) {
  var P = inset(lay, 0.9), n = P.length, studs = [];
  g.lineWidth = w; g.lineCap = 'round';
  for (var i = 0; i < n; i++) {
    var a = P[i], b = P[(i + 1) % n], ca = cs.filter(function (c) { return c.i === i; })[0], cb = cs.filter(function (c) { return c.i === (i + 1) % n; })[0];
    var L = Math.hypot(b[0] - a[0], b[1] - a[1]), t0 = ca ? Math.min(0.45, (ca.r * 1.6) / L) : 0.05, t1 = cb ? 1 - Math.min(0.45, (cb.r * 1.6) / L) : 0.95;
    if (t1 <= t0) continue;
    if (!studsOnly) { g.beginPath(); g.moveTo(a[0] + (b[0] - a[0]) * t0, a[1] + (b[1] - a[1]) * t0); g.lineTo(a[0] + (b[0] - a[0]) * t1, a[1] + (b[1] - a[1]) * t1); g.stroke(); }
    // One or two studs on each stretch, off centre so no two edges match.
    var ns = L * (t1 - t0) > lay.cv * 0.35 ? 2 : 1;
    for (var j = 0; j < ns; j++) { var u = t0 + (t1 - t0) * (ns === 1 ? 0.5 : j ? 0.7 : 0.3); studs.push([a[0] + (b[0] - a[0]) * u, a[1] + (b[1] - a[1]) * u]); }
  }
  return studs;
}
function faceSeed(lay) { return lay.cell ? lay.cell.x * 13 + lay.cell.y * 7 + lay.cv : lay.cv; }
// The inlaid metal line, drawn with the current stroke.
function lineMarks(g, lay, k) { wardLine(g, lay, corners(lay), 5 * k, false); }
// Everything that glows: the corner sigils and the studs on the line, drawn with whatever stroke and
// fill are set, so the colour, glow, height and surface images agree.
function glowMarks(g, lay, k) {
  var cs = corners(lay), s = faceSeed(lay);
  wardLine(g, lay, cs, 6 * k, true).forEach(function (p) { g.beginPath(); g.moveTo(p[0], p[1] - 7 * k); g.lineTo(p[0] + 5 * k, p[1]); g.lineTo(p[0], p[1] + 7 * k); g.lineTo(p[0] - 5 * k, p[1]); g.closePath(); g.fill(); });
  cs.forEach(function (c, j) { sigil(g, c.x, c.y, c.r * 1.7, s + j * 5, Math.max(5 * k, c.r * 0.16)); });
}

function paintFace(g, lay, c, seed) {
  var cv = lay.cv, k = cv / 256, w = strokeW(lay) * 1.18, rnd = mulberry(seed * 5 + 1);
  var gr = g.createRadialGradient(cv * 0.42, cv * 0.38, cv * 0.04, cv / 2, cv / 2, cv * 0.72); gr.addColorStop(0, c.stone[0]); gr.addColorStop(1, c.stone[1]);
  g.fillStyle = gr; g.fillRect(0, 0, cv, cv);
  // Soft clouds and a few veins in the stone, quiet enough to stay behind the sigils.
  g.save(); try { g.filter = 'blur(' + (8 * k) + 'px)'; } catch (e) {}
  for (var i = 0; i < 10; i++) { g.fillStyle = hexA(rnd() > 0.5 ? c.stone[2] : c.stone[1], 0.35); g.beginPath(); g.arc(rnd() * cv, rnd() * cv, (14 + rnd() * 30) * k, 0, 7); g.fill(); }
  g.restore();
  g.strokeStyle = hexA(c.stone[2], 0.5); g.lineWidth = 1.4 * k;
  for (i = 0; i < 3; i++) { var x = rnd() * cv, y = rnd() * cv; g.beginPath(); g.moveTo(x, y); for (var j = 0; j < 5; j++) { x += (rnd() - 0.5) * 60 * k; y += (rnd() - 0.3) * 50 * k; g.lineTo(x, y); } g.stroke(); }
  for (i = 0; i < 500; i++) { g.fillStyle = hexA(rnd() > 0.5 ? '#ffffff' : '#000000', 0.06 + rnd() * 0.06); g.fillRect(rnd() * cv, rnd() * cv, 1.5 * k, 1.5 * k); }
  // The cut the sigils sit in, then the inlay.
  g.strokeStyle = g.fillStyle = hexA(c.light ? '#5a4a30' : '#000000', 0.55); g.save(); g.translate(0, 1.6 * k); lineMarks(g, lay, k); glowMarks(g, lay, k); g.restore();
  g.strokeStyle = mix(c.inlay, c.metal, 0.35); lineMarks(g, lay, k);
  g.strokeStyle = g.fillStyle = c.inlay; glowMarks(g, lay, k);
  // The number: a keyline, then the ink, heavy enough to read from across the table.
  g.lineJoin = 'round';
  g.fillStyle = g.strokeStyle = c.keyline; paintNumeral(g, lay, lay.style, w * 1.75);
  g.fillStyle = g.strokeStyle = c.ink; paintNumeral(g, lay, lay.style, w);
  // Which pixels glow goes in the picture's alpha (1 - alpha), as the solid body never draws alpha:
  // the sigils and the line glow, the number never does.
  var mk = document.createElement('canvas'); mk.width = mk.height = cv; var mg = mk.getContext('2d');
  mg.fillStyle = '#000'; mg.fillRect(0, 0, cv, cv); mg.strokeStyle = '#6a6a6a'; lineMarks(mg, lay, k); mg.strokeStyle = mg.fillStyle = '#fff'; glowMarks(mg, lay, k);
  mg.fillStyle = mg.strokeStyle = '#000'; paintNumeral(mg, lay, lay.style, w * 1.75);
  var A = g.getImageData(0, 0, cv, cv), M = mg.getImageData(0, 0, cv, cv).data;
  for (var p = 0; p < A.data.length; p += 4) A.data[p + 3] = 255 - Math.round(M[p] * 0.5);
  g.putImageData(A, 0, 0);
}

// The sigils' light, added after the surface is lit: the picture's alpha says where, uWdK how much.
function wardShader(s, c) {
  var ud = this.userData.wd || (this.userData.wd = { k: { value: 1 }, col: { value: null } });
  if (!ud.col.value) ud.col.value = new (this.emissive.constructor)(c.glow);
  s.uniforms.uWdK = ud.k; s.uniforms.uWdCol = ud.col;
  // A dead sigil (uWdK under 1, as after a fumble) also loses its colour and goes ash dark.
  s.fragmentShader = 'uniform float uWdK; uniform vec3 uWdCol;\n' + s.fragmentShader.replace('#include <map_fragment>',
    '#include <map_fragment>\n#ifdef USE_MAP\n\tdiffuseColor.rgb *= mix( 1.0, 0.22, clamp( ( 1.0 - texture2D( map, vMapUv ).a ) * 2.0, 0.0, 1.0 ) * ( 1.0 - clamp( uWdK, 0.0, 1.0 ) ) );\n#endif').replace('#include <lights_fragment_begin>',
    '#ifdef USE_MAP\n\ttotalEmissiveRadiance += uWdCol * uWdK * ' + (c.light ? '1.1' : '1.8') + ' * ( 1.0 - texture2D( map, vMapUv ).a ) * 2.0;\n#endif\n#include <lights_fragment_begin>');
}

// ---------- The throw: each die is conjured ----------
// The first die opens a ring big enough for the dice thrown with it; a die that starts clear of every
// open ring opens its own, up to three a throw. Two warding shards fly with the first die and peel off.
var OPEN = 0.14, HOLD = 0.32, CLOSE = 0.95, MAXRINGS = 3;
function wardBuild(T, die, q) {
  var hd = q.detail !== 'basic', R = die.size, c = die.th, own = null, shards = null, t = 0, done = false, last = null, vel = new T.Vector3();
  var ud = die.mat.userData.wd || (die.mat.userData.wd = { k: { value: 1 }, col: { value: new T.Color(c.glow) } });
  var Y = new T.Vector3(0, 1, 0), P = new T.Vector3(), side = new T.Vector3();
  function free() {
    if (own) { own.g.parent && own.g.parent.remove(own.g); own.geo.dispose(); own.mat.emissiveMap.dispose(); own.mat.dispose(); own = null; }
    if (shards) { shards.list.forEach(function (m) { m.parent && m.parent.remove(m); }); shards.geo.dispose(); shards.mat.dispose(); shards = null; }
    done = true;
  }
  return { parts: [],
    tick: function (dt, spin, skipped) {
      if (done) return;
      var g = die.group, scene = g.parent; if (!scene) return;
      // A skipped throw puts the die straight down where it lands, so the ring goes at once.
      if (skipped) { free(); return; }
      var wp = g.position;
      if (t === 0) {
        // Only a thrown die is conjured: one set down still (Calm, a portrait) never is.
        if (!(spin > 0.5)) return;
        var rings = scene.userData.wardRings = scene.userData.wardRings || [], near = rings.some(function (r) { return Math.hypot(r.x - wp.x, r.z - wp.z) < r.rad * 0.9; });
        if (!near && rings.length < MAXRINGS) {
          var first = !rings.length, rad = R * (first ? 2.3 : 1.7);
          rings.push({ x: wp.x, z: wp.z, rad: rad });
          var geo = annulus(T, rad * 0.8, rad, R * 0.1, hd ? 96 : 48), mat = wardMat(T, c.glow, 3 + rings.length * 7, first ? 3 : 2);
          mat.emissiveIntensity = 0; mat.transparent = false;
          var m = new T.Mesh(geo, mat); m.castShadow = hd; m.receiveShadow = true;
          var grp = new T.Group(); grp.position.set(wp.x, Math.max(R, wp.y * 0.8), wp.z); grp.add(m); scene.add(grp);
          own = { g: grp, m: m, geo: geo, mat: mat, ax: null, first: first };
          if (first) {
            var sg = shardGeo(T), sm = shardMat(T, c.glow); shards = { geo: sg, mat: sm, list: [], ph: [] };
            for (var i = 0; i < 3; i++) { var s = new T.Mesh(sg, sm); s.castShadow = hd; s.scale.setScalar(0); scene.add(s); shards.list.push(s); shards.ph.push({ a: i * 2.1 + Math.random(), side: i % 2 ? -1 : 1, lift: 0.8 + Math.random() * 0.6 }); }
          }
        }
        if (!own && !shards) { done = true; return; }
      }
      t += dt;
      if (last && t < HOLD) { var v = P.copy(wp).sub(last).divideScalar(Math.max(dt, 1e-3)); v.y = 0; vel.lerp(v, 0.5); }
      last = (last || new T.Vector3()).copy(wp);
      var heading = vel.lengthSq() > 1e-4 ? P.copy(vel).normalize() : P.set(0, 0, 1);
      if (own) {
        // The ring leans toward the throw, so from above it reads as an open circle the die leaves through.
        if (!own.ax && t > 0.04) own.ax = new T.Vector3().copy(heading).multiplyScalar(0.55).add(Y).normalize();
        var ax = own.ax || Y, open = 1 - Math.pow(1 - Math.min(1, t / OPEN), 3), shut = Math.max(0, (t - HOLD) / (CLOSE - HOLD)), sh = shut * shut;
        own.g.quaternion.setFromUnitVectors(Y, ax); own.m.rotation.y = t * (own.first ? 2.2 : -2.6) * (1 + 2 * sh);
        // Opens with a small overshoot, then draws shut to a point and is gone.
        var sc = (0.55 + 0.5 * open - 0.05 * Math.max(0, open - 0.9) * 10) * (1 - sh);
        own.g.scale.setScalar(Math.max(1e-3, sc));
        own.mat.emissiveIntensity = 2.2 * open * (1 - 0.5 * sh) + 1.2 * Math.max(0, 1 - Math.abs(t - OPEN) / 0.12);
        if (t >= CLOSE) { own.g.parent && own.g.parent.remove(own.g); own.geo.dispose(); own.mat.emissiveMap.dispose(); own.mat.dispose(); own = null; }
      }
      if (shards) {
        side.crossVectors(Y, heading);
        var fade = Math.min(1, t / 0.15) * (1 - Math.max(0, (t - 1.0) / 0.35));
        shards.list.forEach(function (s, i) {
          var ph = shards.ph[i], a = ph.a + t * 7;
          if (t < HOLD + 0.1) s.position.set(wp.x + Math.cos(a) * 1.5 * R, wp.y + ph.lift * R * 0.6 + Math.sin(a) * 0.5 * R, wp.z + Math.sin(a) * 1.5 * R);
          else { var f = t - HOLD - 0.1; s.position.addScaledVector(side, ph.side * 7 * R * dt * (0.6 + i * 0.3)).addScaledVector(heading, 6 * R * dt); s.position.y += 1.5 * R * dt; }
          s.rotation.set(t * 3 + i, t * 5, 0.4); s.scale.setScalar(0.22 * R * Math.max(0, fade));
        });
        shards.mat.emissiveIntensity = 0.9;
        if (t > 1.35) { shards.list.forEach(function (m) { m.parent && m.parent.remove(m); }); shards.geo.dispose(); shards.mat.dispose(); shards = null; }
      }
      // The die's own sigils flare as it comes through, then settle.
      ud.k.value = 1 + 1.2 * Math.max(0, 1 - t / 0.6);
      if (!own && !shards) done = true;
    },
    dispose: free };
}

registerSet({
  key: 'runestone', name: 'Warded', note: 'Dark polished stone with glowing sigils inlaid in its corners and a warding line round every face. Each die is conjured through a ring of sigils when thrown.',
  show: 'inscribe', bev: 0.07, colours: WARD,
  paint: paintFace,
  surface: function (g, lay, c) {
    var cv = lay.cv, k = cv / 256, w = strokeW(lay) * 1.18;
    g.fillStyle = 'rgb(0,' + Math.round(c.base.rough * 255) + ',0)'; g.fillRect(0, 0, cv, cv);
    g.strokeStyle = 'rgb(0,90,230)'; lineMarks(g, lay, k); g.fillStyle = g.strokeStyle = 'rgb(0,80,200)'; glowMarks(g, lay, k);
    g.fillStyle = g.strokeStyle = 'rgb(0,110,0)'; paintNumeral(g, lay, lay.style, w);
  },
  height: function (g, lay) {
    var cv = lay.cv, k = cv / 256, w = strokeW(lay) * 1.18;
    g.fillStyle = '#a0a0a0'; g.fillRect(0, 0, cv, cv);
    g.strokeStyle = '#8a8a8a'; lineMarks(g, lay, k); g.fillStyle = g.strokeStyle = '#7c7c7c'; glowMarks(g, lay, k);
    g.fillStyle = g.strokeStyle = '#6a6a6a'; paintNumeral(g, lay, lay.style, w * 1.3);
  },
  relief: 0.8,
  rim: function (c) { return { col: mix(c.stone[1], c.light ? '#8a7a5a' : '#000000', 0.25), rough: 0.45, metal: 0 }; },
  physical: function () { return { specularIntensity: 0.6, envMapIntensity: 0.8 }; },
  shader: wardShader,
  build: wardBuild,
  cover: function (c) { return c.light ? 0.6 : 0; }
});
