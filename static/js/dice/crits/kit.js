// ---------- What the crits share ----------
// The start and the end every crit owes the die, flat pictures laid on the page, and the painted
// pictures the crits lay on the table. A crit's own file holds only what is its own.
import {
  canvas, drop, glowNumeral, libs, mulberry, numberOnto, paintNumeral, shadeDie, smooth, strokePaths, strokeW, strokesFor, tintDie
} from '../engine.js';

// The frame round a crit: where the die landed, a list of everything the crit adds, and one way out
// that puts the die back exactly as it was with its number lit. A skipped crit takes the same way out.
function critScene(st, die, fi) {
  var T = st.T, g = die.group;
  var x = { T: T, hd: st.q.detail !== 'basic', g: g, s: die.size, p0: g.position.clone(), q0: g.quaternion.clone(),
    c: new T.Vector3(g.position.x, 0, g.position.z), own: [], rnd: mulberry(1 + Math.floor(Math.random() * 1e6)), done: false };
  x.add = function (o) { st.scene.add(o); x.own.push(o); return o; };
  // Cuts the die with planes: what lies behind one is not drawn. A material other dice use too is cut
  // only while this die's own meshes draw with it, so the planes never reach the other dice. Parts whose
  // own shader cannot be cut (set stones) are listed in x.loose, for the crit to hide when the cut passes.
  var clipped = [], hooks = []; x.loose = [];
  x.showLoose = function (on) { x.loose.forEach(function (ob) { ob.visible = on; }); };
  function matsOf(ob) { return ob.material ? (Array.isArray(ob.material) ? ob.material : [ob.material]) : []; }
  x.clip = function (planes) {
    var others = [];
    st.dice.forEach(function (d) { if (d !== die) d.group.traverse(function (ob) { matsOf(ob).forEach(function (m) { others.push(m); }); }); });
    g.traverse(function (ob) {
      var shared = [];
      matsOf(ob).forEach(function (m) {
        if (m.isShaderMaterial && !m.clipping) { if (x.loose.indexOf(ob) < 0) x.loose.push(ob); return; }
        if (clipped.indexOf(m) >= 0 || shared.indexOf(m) >= 0) return;
        if (others.indexOf(m) >= 0) shared.push(m); else { m.clippingPlanes = planes; clipped.push(m); }
      });
      if (!shared.length) return;
      var h = { ob: ob, bOwn: Object.prototype.hasOwnProperty.call(ob, 'onBeforeRender'), aOwn: Object.prototype.hasOwnProperty.call(ob, 'onAfterRender'), b: ob.onBeforeRender, a: ob.onAfterRender };
      ob.onBeforeRender = function (r, sc, cam, geo, mat) { if (shared.indexOf(mat) >= 0) mat.clippingPlanes = planes; h.b.apply(this, arguments); };
      ob.onAfterRender = function (r, sc, cam, geo, mat) { h.a.apply(this, arguments); if (shared.indexOf(mat) >= 0) mat.clippingPlanes = null; };
      hooks.push(h);
    });
  };
  x.end = function (color) {
    g.position.copy(x.p0); g.quaternion.copy(x.q0); g.scale.setScalar(1); g.visible = true;
    clipped.forEach(function (m) { m.clippingPlanes = null; }); clipped = []; x.showLoose(true);
    hooks.forEach(function (h) {
      if (h.bOwn) h.ob.onBeforeRender = h.b; else delete h.ob.onBeforeRender;
      if (h.aOwn) h.ob.onAfterRender = h.a; else delete h.ob.onAfterRender;
    }); hooks = [];
    shadeDie(die, 1); tintDie(die, color, 0);
    die.faces.forEach(function (fc, i) { if (i !== fi && fc.mat) fc.mat.emissiveIntensity = 0; });
    glowNumeral(die, fi, color);
    drop(st, x.own); x.done = true;
  };
  return x;
}

// A picture drawn once and used as a texture.
function picture(T, w, h, draw) {
  var c = canvas(w, h), g = c.getContext('2d'); draw(g, w, h);
  var t = new T.CanvasTexture(c); t.colorSpace = T.SRGBColorSpace; t.anisotropy = 4; return t;
}
// A picture lying flat on the page. Light pictures add to the page; the rest cover it.
function flat(T, tex, w, h, o) {
  o = o || {};
  var m = new T.Mesh(new T.PlaneGeometry(w, h), new T.MeshBasicMaterial({ map: tex, color: o.color == null ? 0xffffff : o.color, transparent: true, opacity: o.opacity == null ? 1 : o.opacity, depthWrite: false,
    side: T.DoubleSide, blending: o.add ? T.AdditiveBlending : T.NormalBlending, toneMapped: false }));
  m.rotation.x = -Math.PI / 2; m.position.y = o.y == null ? 0.02 : o.y; if (o.order != null) m.renderOrder = o.order;
  return m;
}
// The landed face's number as a picture of its own, upright on the page: for a crit that takes the die
// away and still owes the table its result. It glows the way the die's own number does; o.solid draws
// it in one flat colour instead, for a dark number on a pale ground.
function numeral(T, die, fi, color, o) {
  var lay = die.faces[fi].lay;
  // A d4's face carries three small numbers, none of them the roll: its picture is the roll alone.
  if (lay.sub) { var h = lay.r * 0.96; lay = Object.assign({}, lay, { sub: null, h: h, strokes: strokesFor(lay.label, lay.cx, lay.cy, h) }); }
  var tex = picture(T, lay.cv, lay.cv, function (g) {
    if (!(o && o.solid)) numberOnto(g, lay, color);
    else if (lay.style === 'classic') { g.fillStyle = color; paintNumeral(g, lay, 'classic'); }
    else { g.lineJoin = 'round'; g.lineCap = 'round'; g.strokeStyle = color; g.lineWidth = strokeW(lay) * 1.2; strokePaths(g, lay.strokes); }
  }), size = lay.cv / lay.s * die.size;
  return flat(T, tex, size, size, o);
}
// A soft round patch, for glows, pools and shadows.
var SOFT = null;
function softTex(T) {
  if (SOFT) return SOFT;
  SOFT = picture(T, 128, 128, function (g) { var gr = g.createRadialGradient(64, 64, 0, 64, 64, 64); gr.addColorStop(0, 'rgba(255,255,255,1)'); gr.addColorStop(0.5, 'rgba(255,255,255,.55)'); gr.addColorStop(1, 'rgba(255,255,255,0)'); g.fillStyle = gr; g.fillRect(0, 0, 128, 128); });
  SOFT.userData.shared = true; return SOFT;
}

// ---------- Painted pictures on the table ----------
// The crits' pictures are painted ones, kept in ../tex/<folder>/. A crit's file loads its own before
// it registers (pictures() is awaited at the top of the file), so a crit never starts on a blank one.
// They are shared by every throw, so drop() leaves them be.
var PICS = {};
function pictures(folder, names) {
  return libs().then(function (L) {
    var T = L.T;
    return Promise.all(names.map(function (k) {
      var id = folder + '/' + k;
      if (!PICS[id]) PICS[id] = new Promise(function (ok, fail) {
        new T.TextureLoader().load(new URL('../tex/' + id + '.webp', import.meta.url).href, function (t) {
          t.colorSpace = T.SRGBColorSpace; t.anisotropy = 4; t.userData.shared = true; ok(t);
        }, undefined, function () { delete PICS[id]; fail(new Error('dice: no picture ' + id)); });
      });
      return PICS[id];
    })).then(function (list) { var out = {}; names.forEach(function (k, i) { out[k] = list[i]; }); return out; });
  });
}

// How a picture meets the table depends on what it is:
//   add    light (rays, a burning seal, glowing cracks): the dark stone it was painted on is taken away
//   cover  a solid thing (an eye, a pit) inside a soft round edge
//   ink    dark marks painted on a pale ground (smoke): the paler the picture, the clearer
//   dark   marks cut out ahead of time (rot): the picture's own see-through edges
// Every picture is cut to a soft circle, so no painted border or paper edge ever shows.
var PAINT_VS = 'varying vec2 vUv; void main() { vUv = uv; gl_Position = projectionMatrix * modelViewMatrix * vec4( position, 1.0 ); }';
var PAINT_FS = [
  'uniform sampler2D map; uniform int uMode; uniform float uOp, uFloor, uGain, uRad, uRev, uSweep, uRot, uLid, uSquint, uTime; uniform vec3 uTint;',
  'varying vec2 vUv;',
  'float h( vec2 p ) { return fract( sin( dot( p, vec2( 127.1, 311.7 ) ) ) * 43758.5453 ); }',
  'float n( vec2 p ) { vec2 i = floor( p ), f = fract( p ); f = f * f * ( 3.0 - 2.0 * f ); return mix( mix( h( i ), h( i + vec2( 1, 0 ) ), f.x ), mix( h( i + vec2( 0, 1 ) ), h( i + vec2( 1, 1 ) ), f.x ), f.y ); }',
  'void main() {',
  '  vec2 c = vUv - 0.5; float r = length( c ) * 2.0, a = atan( c.y, c.x );',
  '  vec2 q = mat2( cos( uRot ), -sin( uRot ), sin( uRot ), cos( uRot ) ) * c;',
  // A slit pupil narrows by pulling the middle of the picture apart sideways.
  '  q.x *= 1.0 + uSquint * exp( -q.x * q.x * 60.0 ) * smoothstep( 0.25, 0.0, abs( q.y ) );',
  '  vec4 tx = texture2D( map, q + 0.5 ); vec3 col = tx.rgb; float lum = dot( col, vec3( 0.3, 0.59, 0.11 ) );',
  // A ragged edge for anything that grows or opens, so nothing arrives as a clean disc.
  '  float rag = ( n( vec2( a * 3.0, uTime * 0.3 ) ) - 0.5 ) * 0.22 + ( n( c * 18.0 ) - 0.5 ) * 0.08;',
  '  float edge = smoothstep( uRad, uRad - 0.14, r + rag * 0.5 );',
  '  float grow = smoothstep( uRev, uRev - 0.16, r + rag );',
  '  float sweep = uSweep >= 1.0 ? 1.0 : smoothstep( uSweep * 6.2832, uSweep * 6.2832 - 0.6, mod( a + 3.1416 + 1.2, 6.2832 ) );',
  '  float m = edge * grow * sweep * uOp;',
  // Eyelids: an almond opening, dark lids above and below it.
  '  float lid = 1.0;',
  '  if ( uMode == 1 && uLid < 1.0 ) { float hgt = uLid * 0.36 * sqrt( max( 0.0, 1.0 - pow( c.x / 0.46, 2.0 ) ) ); lid = smoothstep( 0.0, 0.015, hgt - abs( c.y ) ); }',
  '  if ( uMode == 0 ) { gl_FragColor = vec4( max( col - uFloor, 0.0 ) / ( 1.0 - uFloor ) * uGain * uTint * m, 1.0 ); return; }',
  '  if ( uMode == 1 ) { gl_FragColor = vec4( col * uGain * uTint * lid, m ); return; }',
  '  if ( uMode == 2 ) { float k = smoothstep( 0.85, 0.25, lum ); gl_FragColor = vec4( col * 0.5 * uTint, k * m ); return; }',
  '  gl_FragColor = vec4( col * uTint, tx.a * m );',
  '}'].join('\n');
var MODES = { add: 0, cover: 1, ink: 2, dark: 3 };
// One painted picture flat on the table under a crit's die, size wide, y above the table. Returns the
// picture's uniforms; .mesh is the picture itself, for scaling it.
function paint(x, tex, size, mode, y, order) {
  var T = x.T, mat = new T.ShaderMaterial({ vertexShader: PAINT_VS, fragmentShader: PAINT_FS, transparent: true, depthWrite: false, toneMapped: false,
    // Light adds to what is under it but never to the canvas's own cover: the canvas is see-through over
    // the page, and light written as solid would show the picture's square as a black box.
    blending: mode === 'add' ? T.CustomBlending : T.NormalBlending, blendSrc: T.OneFactor, blendDst: T.OneFactor, blendSrcAlpha: T.ZeroFactor, blendDstAlpha: T.OneFactor,
    uniforms: { map: { value: tex }, uMode: { value: MODES[mode] }, uOp: { value: 0 }, uFloor: { value: 0.14 }, uGain: { value: 1 }, uRad: { value: 0.92 }, uRev: { value: 1.3 },
      uSweep: { value: 1 }, uRot: { value: 0 }, uLid: { value: 1 }, uSquint: { value: 0 }, uTime: { value: 0 }, uTint: { value: new T.Color(1, 1, 1) } } });
  var m = new T.Mesh(new T.PlaneGeometry(size, size), mat); m.rotation.x = -Math.PI / 2; m.position.set(x.c.x, y, x.c.z); m.renderOrder = order;
  x.add(m); Object.defineProperty(mat.uniforms, 'mesh', { value: m, enumerable: false }); return mat.uniforms;
}
// A soft pool of light (add) or shade on the table round the die.
function pool(x, color, size, add) {
  var m = x.add(flat(x.T, softTex(x.T), size, size, { color: color, opacity: 0, add: !!add, y: 0.012, order: -1 })); m.position.set(x.c.x, 0.012, x.c.z); return m.material;
}
// Runs fn the first time it is called with this key.
function once(state, k, fn) { if (!state[k]) { state[k] = 1; fn(); } }
// Up and back down: 0 before a, 1 between b and c, 0 after d.
function hump(t, a, b, c, d) { return smooth(a, b, t) * (1 - smooth(c, d, t)); }

export { critScene, flat, hump, numeral, once, paint, pictures, picture, pool, softTex };
