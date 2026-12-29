// The black hole crits: Hawking radiation and the white hole on a 20, the hole getting out on a 1. They
// play on any dice; on a Singularity die they also drive the hole sealed inside it (its heart), so the
// moment starts from the die's own black hole.
import { registerCrit } from '../engine.js';
import { stage, echoStage, rnd, UP, T, smooth, spriteTex, tintDie, shadeDie, hump, ADD, glowNumeral, clamp01, backOut, addMat, glowSprite, shade } from './stage3d.js';
import { PIC, cloud } from './fx3d.js';

var N0 = new T.Vector3(-0.43, 0.42, -0.8).normalize(), E1 = new T.Vector3(1, 0, 0).projectOnPlane(N0).normalize(), E2 = new T.Vector3().crossVectors(N0, E1);
var VS = 'varying vec3 vW; varying vec3 vC;\nvoid main() { vec4 w = modelMatrix * vec4( position, 1.0 ); vW = w.xyz; vC = ( modelMatrix * vec4( 0.0, 0.0, 0.0, 1.0 ) ).xyz; gl_Position = projectionMatrix * viewMatrix * w; }';
// A hole loose on the table: the same bent-light march as the die's heart, but rays that get away
// leave the page showing (only the disc and the dark lens cover it). uWhite turns it into a white hole.
var FS = [
  'uniform vec3 uD0; uniform vec3 uD1; uniform vec3 uD2; uniform vec3 uCore; uniform vec3 uN; uniform vec3 uE1; uniform vec3 uE2;',
  'uniform float uR; uniform float uS; uniform float uT; uniform float uIn; uniform float uOut; uniform float uWhite; uniform float uK; uniform float uLum; uniform float uSteps;',
  'varying vec3 vW; varying vec3 vC;',
  'float hH( vec3 p ) { return fract( sin( dot( p, vec3( 127.1, 311.7, 74.7 ) ) ) * 43758.5453 ); }',
  'float hN( vec3 p ) { vec3 i = floor( p ), f = fract( p ); f = f * f * ( 3.0 - 2.0 * f );',
  '  return mix( mix( mix( hH( i ), hH( i + vec3( 1.0, 0.0, 0.0 ) ), f.x ), mix( hH( i + vec3( 0.0, 1.0, 0.0 ) ), hH( i + vec3( 1.0, 1.0, 0.0 ) ), f.x ), f.y ),',
  '    mix( mix( hH( i + vec3( 0.0, 0.0, 1.0 ) ), hH( i + vec3( 1.0, 0.0, 1.0 ) ), f.x ), mix( hH( i + vec3( 0.0, 1.0, 1.0 ) ), hH( i + vec3( 1.0, 1.0, 1.0 ) ), f.x ), f.y ), f.z ); }',
  'vec4 hDisc( vec3 q, vec3 v ) {',
  '  float r = length( q ), x = ( r - uIn ) / ( uOut - uIn );',
  '  if ( x < 0.0 || x > 1.0 ) return vec4( 0.0 );',
  '  float ph = atan( dot( q, uE2 ), dot( q, uE1 ) ) - uT * 2.2 / pow( r, 1.5 );',
  '  vec3 np = vec3( cos( ph ) * 2.2, sin( ph ) * 2.2, r * 1.9 - uWhite * uT * 1.5 );',
  '  float st = hN( np ) * 0.6 + hN( np * 2.7 + 5.0 ) * 0.4; st = 0.45 + 0.9 * smoothstep( 0.3, 0.85, st );',
  '  vec3 col = mix( uD0, uD1, smoothstep( 0.0, 0.3, x ) ); col = mix( col, uD2, smoothstep( 0.35, 0.95, x ) );',
  '  float lum = ( 5.5 * pow( 1.0 - x, 1.4 ) + 0.45 ) * st;',
  '  float dop = dot( normalize( cross( uN, q ) ), -v ); lum *= pow( 1.0 + 0.6 * dop, 2.6 ); col = mix( col, uD0, clamp( dop, 0.0, 1.0 ) * 0.35 );',
  '  float a = clamp( lum * 0.75, 0.0, 0.94 ) * smoothstep( 0.0, 0.06, x ) * ( 1.0 - smoothstep( 0.7, 1.0, x ) );',
  '  return vec4( col * lum * uLum, a );',
  '}',
  'void main() {',
  '  float k = uS / uR; vec3 p = ( vW - vC ) * k, v = normalize( vW - cameraPosition ), v0 = v;',
  '  vec3 L = cross( p, v ); float h2 = dot( L, L );',
  '  vec3 col = vec3( 0.0 ); float tr = 1.0, side = dot( p, uN ), mr = 1000.0; bool hit = false;',
  '  for ( int i = 0; i < 120; i++ ) {',
  '    if ( float( i ) >= uSteps ) break;',
  '    float r = length( p ); mr = min( mr, r );',
  '    if ( r < 1.0 ) { hit = true; break; }',
  '    float dt = clamp( 0.09 * r * r / ( 1.0 + r ), 0.03, 0.7 );',
  '    vec3 pp = p; v = normalize( v - 1.5 * h2 * p / pow( r, 5.0 ) * dt ); p += v * dt;',
  '    float s2 = dot( p, uN );',
  '    if ( s2 * side < 0.0 ) { vec3 q = mix( pp, p, side / ( side - s2 ) ); vec4 d = hDisc( q, v ); col += tr * d.rgb * min( d.a * 1.2, 1.0 ); tr *= 1.0 - d.a; }',
  '    side = s2;',
  '    if ( r > uS * 1.02 && dot( p, v ) > 0.0 ) break;',
  '    if ( tr < 0.02 ) break;',
  '  }',
  '  float a;',
  '  if ( hit ) { col += tr * uCore * 0.75 * uWhite; a = 1.0; }',
  '  else {',
  '    col += tr * uCore * uWhite * 0.9 * exp( -( mr - 1.0 ) * 2.2 );',
  // Light bent hard round the hole leaves a dark lens on the table round it.
  '    float bend = 1.0 - dot( v0, v );',
  '    a = max( 1.0 - tr, ( 1.0 - uWhite ) * 0.75 * smoothstep( 0.01, 0.35, bend ) );',
  '  }',
  '  col = min( col, vec3( 6.0 ) ) * uK;',
  '  gl_FragColor = vec4( col, max( a * uK, clamp( max( col.r, max( col.g, col.b ) ) * 0.6, 0.0, 0.85 ) ) );',
  '  #include <tonemapping_fragment>',
  '  #include <colorspace_fragment>',
  '}'
].join('\n');

function hole(x, o) {
  var u = { uD0: { value: new T.Color(o.d[0]) }, uD1: { value: new T.Color(o.d[1]) }, uD2: { value: new T.Color(o.d[2]) }, uCore: { value: new T.Color(o.core || '#ffffff') },
    uN: { value: N0 }, uE1: { value: E1 }, uE2: { value: E2 }, uR: { value: 1 }, uS: { value: 8.5 }, uT: { value: rnd() * 30 }, uIn: { value: o.inner || 2.4 }, uOut: { value: 7.6 },
    uWhite: { value: o.white ? 1 : 0 }, uK: { value: 0 }, uLum: { value: o.lum || 0.42 }, uSteps: { value: x.st.q && x.st.q.detail === 'basic' ? 50 : 120 } };
  var m = new T.ShaderMaterial({ uniforms: u, vertexShader: VS, fragmentShader: FS, transparent: true, depthWrite: false,
    blending: T.CustomBlending, blendSrc: T.OneFactor, blendDst: T.OneMinusSrcAlphaFactor, blendSrcAlpha: T.OneFactor, blendDstAlpha: T.OneMinusSrcAlphaFactor });
  var me = x.add(new T.Mesh(new T.SphereGeometry(1, 48, 32), m)); me.frustumCulled = false; me.renderOrder = 3;
  return { m: me, u: u, place: function (p, R) { me.position.copy(p); me.scale.setScalar(Math.max(1e-4, R)); u.uR.value = Math.max(1e-4, R); } };
}

// The die's own heart and ring, when it is a Singularity die; their settings come back when the moment ends.
function heart(x) {
  var core = null, ring = [];
  x.die.group.traverse(function (m) { var u = m.material && m.material.uniforms; if (!u) return; if (u.uS && u.uSteps) core = m.material; else if (u.uFade && u.uSide) ring.push(m.material); });
  if (!core) return null;
  var U = core.uniforms, keep = { s: U.uS.value, d: [U.uD0.value.clone(), U.uD1.value.clone(), U.uD2.value.clone()], k: [U.uK0.value.clone(), U.uK1.value.clone()], rd: ring.length ? ring[0].uniforms.uD1.value.clone() : null, rd2: ring.length ? ring[0].uniforms.uD2.value.clone() : null };
  var fade = { value: 0 }, ownFade = ring.map(function (r) { return r.uniforms.uFade; });
  var h = { U: U, keep: keep, ring: ring, fade: fade, hold: false,
    // Takes the ring's brightness over from the die (set h.fade.value), or gives it back.
    take: function (on) { if (on === h.hold) return; h.hold = on; ring.forEach(function (r, i) { r.uniforms.uFade = on ? fade : ownFade[i]; }); },
    colours: function (d, f) { U.uD0.value.copy(keep.d[0]).lerp(new T.Color(d[0]), f); U.uD1.value.copy(keep.d[1]).lerp(new T.Color(d[1]), f); U.uD2.value.copy(keep.d[2]).lerp(new T.Color(d[2]), f); },
    sky: function (a, b, f) { U.uK0.value.copy(keep.k[0]).lerp(new T.Color(a), f); U.uK1.value.copy(keep.k[1]).lerp(new T.Color(b), f); },
    ringCol: function (a, b, f) { ring.forEach(function (r) { r.uniforms.uD1.value.copy(keep.rd).lerp(new T.Color(a), f); r.uniforms.uD2.value.copy(keep.rd2).lerp(new T.Color(b), f); }); },
    restore: function () { h.take(false); U.uS.value = keep.s; U.uD0.value.copy(keep.d[0]); U.uD1.value.copy(keep.d[1]); U.uD2.value.copy(keep.d[2]); U.uK0.value.copy(keep.k[0]); U.uK1.value.copy(keep.k[1]); if (keep.rd) h.ringCol(keep.rd, keep.rd2, 0); } };
  x.drop(h.restore);
  return h;
}
function dots(x, n, color, size) {
  var p = new Float32Array(n * 3), g = new T.BufferGeometry(); g.setAttribute('position', new T.BufferAttribute(p, 3));
  var m = new T.PointsMaterial({ map: spriteTex(T), color: color, size: x.st.ptSize(size), transparent: true, opacity: 0, depthWrite: false, toneMapped: false }); Object.assign(m, ADD);
  var pts = x.add(new T.Points(g, m)); pts.frustumCulled = false; return { p: p, g: g, m: m };
}
// Where the loose hole hovers: beside the die toward the middle of the table, never over its number.
function besideOf(x, dist, h) {
  var d = new T.Vector3(-x.c.x, 0, -x.c.z); if (d.length() < x.s) d.set(0, 0, -1); d.normalize();
  return new T.Vector3(x.c.x + d.x * dist, h, x.c.z + d.z * dist);
}

// ---- Fumble: the hole gets out. It swells till it fills the glass, tears loose beside the die, feeds
// on the table and on every other 1, then shuts, and the die is left dull with an angry number.
var OUT_BEAT = 0.55 + 1.2;
var breakout = stage({ sub: 'THE HOLE GETS OUT', color: '#d8b8ff', ink: '#ff6ad8', fumble: true, key: '#a070ff', dark: 1, life: 8.6, build: function (x) {
  var c = x.c, s = x.s, h = heart(x), dc = h ? [h.keep.d[0].getStyle(), h.keep.d[1].getStyle(), h.keep.d[2].getStyle()] : ['#f2f0ff', '#9a6bff', '#3a10a0'];
  var P = besideOf(x, 2.3 * s, 1.1 * s), H = hole(x, { d: dc }), R = 1.75 * s, Pv = new T.Vector3();
  x.st._singHole = { p: P, on: 0 };
  var under = x.add(shade(7 * s, '#000000')); under.position.set(P.x, 0.004, P.z);
  var feed = dots(x, 160, dc[1], 0.075 * s), fp = [];
  for (var i = 0; i < 160; i++) fp.push({ a: rnd() * 6.283, r: (1.0 + rnd() * 3.4) * s, o: rnd(), w: 0.5 + rnd() * 0.7 });
  var smoke = cloud(x.st, { n: 18, tex: PIC.mist, color: '#2a1838', center: 0.5, drag: 1.2, g: 0.15 * s, fade: 0.5, op: 0.6,
    spawn: function () { var a = rnd() * 6.283, v = (0.8 + rnd()) * s; return { p: [P.x, P.y, P.z], v: [Math.cos(a) * v, (rnd() - 0.3) * v, Math.sin(a) * v], size: (0.9 + rnd() * 0.6) * s, grow: 1.6, life: 1.6 + rnd() * 0.8, delay: 0, spin: (rnd() - 0.5), f0: rnd() * 16, rate: 9 }; } });
  x.drop(function () { smoke.drop(); x.st._singHole = null; });
  var q0 = x.q0.clone(), tip = new T.Quaternion(), ax = new T.Vector3(), SHUT = 3.9;
  return function (x) {
    var e = x.e, k = x.k;
    // Swell: the heart's hole grows till the glass is all dark.
    var sw = smooth(-0.1, 0.8, e), born = smooth(0.7, 1.4, e), shut = smooth(SHUT, SHUT + 0.35, e), gone = e > SHUT + 0.35;
    if (h) {
      h.U.uS.value = e < 0.9 ? 8 - 6.4 * sw : gone ? 8 : 40;
      h.sky('#0a080e', '#030205', e < 0.9 ? 0 : 1); h.colours(['#3a3040', '#2a2030', '#140c18'], born);
      h.take(true); h.fade.value = (1 - sw) * (1 - smooth(0, 0.3, e));
      if (gone) { h.colours(['#7a6070', '#5a2a40', '#2a0c18'], 1); h.sky(h.keep.k[0].getStyle(), h.keep.k[1].getStyle(), 0.4); }
    }
    // The die shudders while the hole tears loose, then leans toward it.
    var jit = hump(e, 0, 0.3, 0.9, 1.3) * 0.06;
    ax.set(P.x - c.x, 0, P.z - c.z).normalize(); ax.crossVectors(UP, ax);
    tip.setFromAxisAngle(ax, -0.22 * hump(e, 1.3, 2.2, SHUT, SHUT + 0.5) + jit * Math.sin(x.t * 47));
    x.die.group.quaternion.copy(q0).premultiply(tip);
    x.die.group.position.y = x.rest + 0.25 * s * hump(e, 1.4, 2.4, SHUT, SHUT + 0.4);
    // The hole: born in the die, out to its place beside it, then shut to nothing.
    Pv.copy(c).lerp(P, smooth(0.75, 1.5, e)); Pv.y += 0.06 * s * Math.sin(x.t * 1.7) * born;
    var r = R * (0.12 + 0.88 * born) * (1 - backOut(shut) * 0.999);
    H.place(Pv, r); H.u.uK.value = born * k * (gone ? 0 : 1); H.u.uT.value += x.dt * (1.2 + 2.5 * smooth(1.4, 3.6, e));
    x.st._singHole.on = born * (1 - shut); x.st._singHole.p = Pv;
    under.material.opacity = 0.7 * born * (1 - shut) * k;
    // Light from its disc, casting the die's shadow away from it.
    x.key.color.set(dc[1]); x.key.position.copy(Pv).add(new T.Vector3(0, 0.6 * s, 0)); x.key.intensity = 16 * born * (1 - shut) * k + 10 * hump(e, SHUT + 0.2, SHUT + 0.45, SHUT + 0.6, SHUT + 1.4) * k;
    // Dust off the table and the die's own ring spiralling in.
    for (var i = 0; i < fp.length; i++) { var q = fp[i], u = (q.o + x.t * 0.5 * q.w) % 1, rr = q.r * (1 - u) * (1 - u) + 0.25 * s, a = q.a + u * 9;
      feed.p[i * 3] = Pv.x + Math.cos(a) * rr; feed.p[i * 3 + 1] = Math.max(0.03 * s, Pv.y * (0.2 + 0.8 * u) + Math.sin(a * 0.7) * 0.2 * s * (1 - u)); feed.p[i * 3 + 2] = Pv.z + Math.sin(a) * rr; }
    feed.g.attributes.position.needsUpdate = true; feed.m.opacity = 0.85 * smooth(1.3, 2.0, e) * (1 - shut) * k;
    if (e > SHUT + 0.3) x.once('pop', function () { smoke.list.forEach(function (f) { f.age = 0; }); glowNumeral(x.die, x.fi, '#ff5ad0', 0.9); });
    smoke.step(x.dt, k * (e > SHUT + 0.3 ? 1 : 0), false);
    tintDie(x.die, '#000000', 0); shadeDie(x.die, 1 - 0.55 * smooth(0.8, 1.5, e));
  };
} });
// Another 1: dragged toward the loose hole, its own light pulled out of it in a stream.
var breakoutEcho = echoStage(function (x) {
  var s = x.s, h = heart(x), to = null, feed = dots(x, 70, h ? h.keep.d[1].getStyle() : '#b07aff', 0.06 * s), fp = [];
  for (var i = 0; i < 70; i++) fp.push({ o: rnd(), a: rnd() * 6.283, w: 0.6 + rnd() * 0.8 });
  return function (x) {
    var hs = x.st._singHole, on = hs ? hs.on : 0, go = smooth(0.2, 2.2, x.t) * x.k;
    if (hs && !to) { var d = new T.Vector3(hs.p.x - x.p0.x, 0, hs.p.z - x.p0.z), L = d.length(); to = x.clearTo(x.p0.clone().addScaledVector(d.normalize(), Math.max(0, L - 2.6 * s) * 0.5)); }
    if (to) { x.die.group.position.x = x.p0.x + (to.x - x.p0.x) * go; x.die.group.position.z = x.p0.z + (to.z - x.p0.z) * go; }
    var from = x.die.group.position;
    if (hs) for (var i = 0; i < fp.length; i++) { var q = fp[i], u = (q.o + x.t * 0.6 * q.w) % 1, rr = 0.35 * s * (1 - u), a = q.a + u * 10;
      feed.p[i * 3] = from.x + (hs.p.x - from.x) * u + Math.cos(a) * rr; feed.p[i * 3 + 1] = from.y + (hs.p.y - from.y) * u * u + Math.sin(a) * rr; feed.p[i * 3 + 2] = from.z + (hs.p.z - from.z) * u + Math.sin(a * 1.3) * rr; }
    feed.g.attributes.position.needsUpdate = true; feed.m.opacity = 0.8 * on * x.k;
    if (h) { h.take(true); h.fade.value = 1 - smooth(0, 0.6, x.t); h.U.uS.value = 8 - 5 * smooth(0, 1.5, x.t) * smooth(0, 0.3, on); h.colours(['#3a3040', '#2a2030', '#140c18'], smooth(0.5, 2.0, x.t)); }
    shadeDie(x.die, 1 - 0.45 * smooth(0.4, 1.8, x.t));
    if (x.t > 2.4) x.once('n', function () { glowNumeral(x.die, x.fi, '#ff5ad0', 0.7); });
  };
}, OUT_BEAT);

// Thin solid streaks of light flying straight out from a point, each one a short rod that stretches with its speed.
function streaks(x, n, color, wid) {
  var g = new T.CylinderGeometry(wid, wid * 0.4, 1, 5, 1, true); g.translate(0, -0.5, 0);
  var m = addMat({ color: '#ffffff', opacity: 1 }), im = x.add(new T.InstancedMesh(g, m, n)); im.frustumCulled = false;
  var C = new T.Color(color), K = new T.Color(), M = new T.Matrix4(), Q = new T.Quaternion(), S = new T.Vector3(), Pp = new T.Vector3(), list = [];
  for (var i = 0; i < n; i++) { list.push({ age: 9, life: 1, d: new T.Vector3(), r0: 0, v: 0 }); im.setColorAt(i, K.setRGB(0, 0, 0)); im.setMatrixAt(i, M.makeScale(0, 0, 0)); }
  return { fire: function (at, r0, v, life) { var f = null; for (var i = 0; i < n; i++) if (list[i].age >= list[i].life) { f = list[i]; break; } if (!f) return;
      f.d.set(rnd() - 0.5, rnd() * 0.9 - 0.1, rnd() - 0.5).normalize(); f.at = at.clone(); f.r0 = r0; f.v = v * (0.7 + rnd() * 0.6); f.life = life * (0.7 + rnd() * 0.6); f.age = 0; },
    step: function (dt, k) {
      for (var i = 0; i < n; i++) { var f = list[i]; f.age += dt; var u = f.age / f.life;
        if (u >= 1 || !f.at) { M.makeScale(0, 0, 0); im.setMatrixAt(i, M); continue; }
        var r = f.r0 + f.v * f.age, len = Math.min(f.v * 0.12, r - f.r0 + 1e-3);
        Pp.copy(f.at).addScaledVector(f.d, r); Q.setFromUnitVectors(UP, f.d); S.set(1, len, 1); M.compose(Pp, Q, S); im.setMatrixAt(i, M);
        im.setColorAt(i, K.copy(C).multiplyScalar(k * (1 - u) * (1 - u) * 1.6)); }
      im.instanceMatrix.needsUpdate = true; if (im.instanceColor) im.instanceColor.needsUpdate = true; } };
}

// ---- Crit A: Hawking radiation. The hole inside burns hotter as it shrinks, shedding light in thin
// rays (each one's twin falls back in), till it is gone in one swell and a small star is left in the glass.
var HAWK_BEAT = 0.55 + 1.4;
var hawking = stage({ sub: 'HAWKING RADIATION', color: '#d6ecff', ink: '#ffffff', key: '#cfe6ff', dark: 0.85, life: 8.8, build: function (x) {
  var c = x.c, s = x.s, h = heart(x), rays = streaks(x, 150, '#cfe6ff', 0.02 * s), fall = dots(x, 90, '#9ab8ff', 0.05 * s), fl = [];
  for (var i = 0; i < 90; i++) fl.push({ o: rnd(), a: rnd() * 6.283, y: rnd() * 1.4 - 0.2, w: 0.8 + rnd() * 0.6 });
  var pool = x.add(shade(6 * s, '#000000')); pool.position.set(c.x, 0.004, c.z);
  var glow = x.add(glowSprite('#bcd8ff', 2.6 * s)), acc = 0, BURST = 3.1, Cc = new T.Vector3();
  return function (x) {
    var e = x.e, k = x.k, heat = smooth(0.2, BURST, e), after = smooth(BURST, BURST + 0.5, e);
    var y = x.rest + 0.45 * s * smooth(0, 1.2, e) * k; x.die.group.position.y = y; Cc.set(c.x, y, c.z);
    if (h) {
      h.U.uS.value = e < BURST ? 8 + 26 * heat * heat : 400; h.U.uT.value += x.dt * 4 * heat;
      h.colours(['#ffffff', '#bfe0ff', '#5a7cff'], heat);
      h.sky('#f4f8ff', '#7aa0ff', smooth(BURST - 0.6, BURST + 0.3, e) * (1 - 0.45 * smooth(BURST + 0.8, BURST + 3, e)));
      h.take(true); h.fade.value = 1 - smooth(BURST - 0.4, BURST, e) + after * 0.8; h.ringCol('#e8f2ff', '#7a9cff', heat);
    }
    tintDie(x.die, '#bcd8ff', 0.3 * heat * (1 - after) + 0.1 * after + 0.35 * hump(e, BURST - 0.15, BURST + 0.15, BURST + 0.35, BURST + 1.2));
    // Radiation leaves faster as the hole gets smaller; the last of it goes in one burst.
    acc += x.dt * (e < BURST ? 4 + 70 * heat * heat : 6 * (1 - smooth(BURST + 1, BURST + 4, e)));
    while (acc > 1) { acc -= 1; rays.fire(Cc, 0.9 * s, (2.5 + 3 * heat) * s, 0.9); }
    if (e > BURST) x.once('b', function () { for (var j = 0; j < 90; j++) rays.fire(Cc, 0.8 * s, 7 * s, 1.1); glowNumeral(x.die, x.fi, '#ffffff', 1); });
    rays.step(x.dt, k);
    for (var i = 0; i < fl.length; i++) { var q = fl[i], u = (q.o + x.t * 0.9 * q.w) % 1, rr = (1.8 - 1.5 * u) * s, a = q.a + u * 5;
      fall.p[i * 3] = c.x + Math.cos(a) * rr; fall.p[i * 3 + 1] = y + q.y * s * (1 - u); fall.p[i * 3 + 2] = c.z + Math.sin(a) * rr; }
    fall.g.attributes.position.needsUpdate = true; fall.m.opacity = 0.7 * heat * (1 - after) * k;
    
    glow.position.set(c.x, y, c.z); glow.material.opacity = 0.18 * (heat * 0.6 + hump(e, BURST - 0.1, BURST + 0.2, BURST + 0.4, BURST + 1.4)) * k;
    pool.material.opacity = 0.5 * x.night;
    x.key.position.set(c.x, y + 1.6 * s, c.z + 0.6 * s); x.key.intensity = (6 + 14 * heat + 26 * hump(e, BURST - 0.1, BURST + 0.25, BURST + 0.5, BURST + 1.6)) * k;
  };
} });
var hawkingEcho = echoStage(function (x) {
  var s = x.s, h = heart(x), rays = streaks(x, 40, '#cfe6ff', 0.016 * s), acc = 0, P = new T.Vector3();
  return function (x) {
    var heat = smooth(0, 1.4, x.t) * x.k; P.copy(x.die.group.position);
    acc += x.dt * (2 + 18 * heat) * (1 - smooth(1.6, 3.5, x.t)); while (acc > 1) { acc -= 1; rays.fire(P, 0.85 * s, 3 * s, 0.7); }
    rays.step(x.dt, x.k);
    if (h) { h.U.uS.value = 8 + 14 * heat; h.colours(['#ffffff', '#bfe0ff', '#5a7cff'], heat); h.take(true); h.fade.value = 0.5 + 0.5 * heat; h.ringCol('#e8f2ff', '#7a9cff', heat); }
    tintDie(x.die, '#bcd8ff', 0.15 * heat);
    if (x.t > 1.2) x.once('n', function () { glowNumeral(x.die, x.fi, '#ffffff', 0.9); });
  };
}, HAWK_BEAT);

// ---- Crit B: White hole. The heart turns inside out: a white hole tears loose beside the die and
// throws out hot rock and light instead of eating it, then cools to a gold star that sinks back into the glass.
var WHITE_BEAT = 0.55 + 1.3;
var whitehole = stage({ sub: 'WHITE HOLE', color: '#fff2c8', ink: '#fffaf0', key: '#fff0c8', dark: 0.8, life: 8.8, build: function (x) {
  var c = x.c, s = x.s, h = heart(x), P = besideOf(x, 2.4 * s, 1.3 * s), H = hole(x, { d: ['#fff8e8', '#ffc04a', '#40b0ff'], core: '#fff2d8', white: true, inner: 1.6, lum: 0.26 }), Pv = new T.Vector3();
  x.st._singWhite = { p: P, on: 0 }; x.drop(function () { x.st._singWhite = null; });
  // Hot rock thrown out on arcs; it lands round the dice, rolls a little and cools.
  var RN = 46, rg = new T.IcosahedronGeometry(0.11 * s, 0), rm = new T.MeshStandardMaterial({ color: '#4a3a34', roughness: 0.7, metalness: 0.1, emissive: '#ffb060', emissiveIntensity: 2.4, flatShading: true });
  var rocks = x.add(new T.InstancedMesh(rg, rm, RN));
  for (var j = 0; j < RN; j++) rocks.setMatrixAt(j, new T.Matrix4().makeScale(0, 0, 0)); rocks.frustumCulled = false;
  var rl = [], M = new T.Matrix4(), Q = new T.Quaternion(), Sv = new T.Vector3(), E = new T.Euler();
  for (var i = 0; i < RN; i++) { var a = rnd() * 6.283, sp = (1.6 + rnd() * 2.6) * s; rl.push({ t0: 1.5 + rnd() * 1.9, p: new T.Vector3(), v: new T.Vector3(Math.cos(a) * sp, (1.4 + rnd() * 2.2) * s, Math.sin(a) * sp), sz: 0.5 + rnd() * 1.1, spin: new T.Vector3(rnd(), rnd(), rnd()).multiplyScalar(9), ang: new T.Vector3(), live: false, rest: false }); }
  var jets = streaks(x, 120, '#fff0c8', 0.022 * s), acc = 0;
  var flood = x.add(glowSprite('#fff0c8', 3.4 * s));
  var star = x.add(glowSprite('#ffd27a', 1.2 * s));
  return function (x) {
    var e = x.e, k = x.k, flip = smooth(0, 0.5, e), born = smooth(0.6, 1.3, e), back = smooth(3.7, 4.5, e), home = e > 4.5;
    if (h) {
      h.U.uS.value = e < 0.6 ? 8 + 40 * flip : home ? 300 : 300;
      h.sky('#fff2d0', '#ffcf7a', flip * (1 - born * 0.6) + (home ? 0.5 : 0) * smooth(4.5, 5.0, e));
      h.colours(['#ffffff', '#ffe08a', '#ff9a3a'], flip); h.U.uT.value -= x.dt * 3 * flip;
      h.take(true); h.fade.value = 1 - flip + smooth(4.6, 5.6, e); h.ringCol('#ffd27a', '#c08020', smooth(4.4, 5.0, e));
    }
    tintDie(x.die, '#fff0c8', 0.35 * flip * (1 - born) + 0.1 * smooth(4.4, 5, e));
    // The white hole: out of the die to its place beside it, then back as a star.
    Pv.copy(c).lerp(P, smooth(0.65, 1.35, e)).lerp(c, back); Pv.y += 0.06 * s * Math.sin(x.t * 1.5) * born;
    var R = 1.7 * s * (0.15 + 0.85 * born) * (1 - 0.9 * smooth(3.4, 4.0, e)) * (1 - back);
    H.place(Pv, R); H.u.uK.value = born * k * (home ? 0 : 1); H.u.uT.value -= x.dt * (1.5 + 2 * hump(e, 1.2, 1.8, 3.2, 3.8));
    H.u.uCore.value.set('#fff6e0').lerp(new T.Color('#ffc04a'), smooth(3.2, 4.0, e));
    x.st._singWhite.on = born * (1 - back); x.st._singWhite.p = Pv;
    star.position.copy(Pv); star.material.opacity = 0.35 * smooth(3.4, 3.9, e) * (1 - smooth(4.4, 4.7, e)) * k;
    flood.position.set(Pv.x, 0.02 * s, Pv.z); flood.material.opacity = 0.12 * born * (1 - back) * k;
    // Rock and light thrown out while it is open.
    rl.forEach(function (r, i) {
      if (!r.live && e > r.t0 && born > 0.9 && e < 3.6) { r.live = true; r.p.copy(Pv); }
      if (!r.live) { M.makeScale(0, 0, 0); rocks.setMatrixAt(i, M); return; }
      if (!r.rest) { r.v.y -= 9 * s * x.dt; r.p.addScaledVector(r.v, x.dt); r.ang.addScaledVector(r.spin, x.dt);
        var floor = 0.08 * s * r.sz; if (r.p.y < floor) { r.p.y = floor; if (r.v.y < -1.2 * s) { r.v.y *= -0.3; r.v.x *= 0.5; r.v.z *= 0.5; r.spin.multiplyScalar(0.4); } else r.rest = true; } }
      Q.setFromEuler(E.set(r.ang.x, r.ang.y, r.ang.z)); Sv.setScalar(r.sz * (1 - smooth(x.LIFE - 1.2, x.LIFE - 0.4, x.t))); M.compose(r.p, Q, Sv); rocks.setMatrixAt(i, M);
    });
    rocks.instanceMatrix.needsUpdate = true; rm.emissiveIntensity = 1.3 * (1 - smooth(2.5, 6.5, e)) + 0.05;
    acc += x.dt * 30 * hump(e, 1.2, 1.6, 3.2, 3.6); while (acc > 1) { acc -= 1; jets.fire(Pv, R * 0.25, 4 * s, 0.8); }
    jets.step(x.dt, k);
    x.key.position.copy(Pv).add(new T.Vector3(0, 0.8 * s, 0)); x.key.intensity = (8 + 26 * born * (1 - smooth(3.2, 4.2, e)) + 6 * smooth(4.4, 5, e)) * k;
    if (home) x.once('n', function () { glowNumeral(x.die, x.fi, '#fffaf0', 1); });
  };
} });
// Another 20: hot rock rains round it and its own heart flares white, then gold.
var whiteEcho = echoStage(function (x) {
  var s = x.s, h = heart(x), l = x.add(new T.PointLight('#fff0c8', 0, 5 * s, 1.2));
  return function (x) {
    var f = smooth(0, 0.6, x.t) * x.k, cool = smooth(1.6, 3.2, x.t);
    if (h) { h.U.uS.value = 8 + 50 * f; h.sky('#fff2d0', '#ffcf7a', f * (1 - 0.5 * cool)); h.colours(['#ffffff', '#ffe08a', '#ff9a3a'], f); h.take(true); h.fade.value = 0.4 + 0.6 * cool; h.ringCol('#ffd27a', '#c08020', cool); }
    tintDie(x.die, '#fff0c8', 0.25 * f * (1 - cool) + 0.06 * cool);
    l.position.set(x.p0.x, 1.2 * s, x.p0.z); l.intensity = 8 * f * (1 - 0.6 * cool);
    if (x.t > 0.5) x.once('n', function () { glowNumeral(x.die, x.fi, '#fffaf0', 0.9); });
  };
}, WHITE_BEAT);

registerCrit('hawking', { name: 'Hawking radiation', kind: 'succ', fx: hawking, beat: HAWK_BEAT, peak: HAWK_BEAT + 1.5, echo: hawkingEcho,
  what: 'The black hole in the die burns hotter as it shrinks, shedding thin rays of light, then is gone in one swell and leaves a small star in the glass.',
  echoWhat: 'This die sheds its own thinner rays, and its number burns white.' });
registerCrit('whitehole', { name: 'White hole', kind: 'succ', fx: whitehole, beat: WHITE_BEAT, peak: WHITE_BEAT + 1.5, echo: whiteEcho,
  what: 'The hole turns inside out: a white hole tears loose beside the die and throws out hot rock, then cools to a gold star and sinks back in.',
  echoWhat: 'Hot rock rains round this die and it flares white, then gold.' });
registerCrit('holeout', { name: 'The hole gets out', kind: 'fail', fx: breakout, beat: OUT_BEAT, peak: OUT_BEAT + 1.5, echo: breakoutEcho,
  what: 'The hole swells till the die is dark, tears loose beside it and feeds on the table, then snaps shut and leaves the die dull.',
  echoWhat: 'This die is dragged toward the loose hole and its light pulled out of it; with no hole on the table it just goes dark and dull.' });
