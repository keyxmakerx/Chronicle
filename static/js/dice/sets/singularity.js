// ==================== Singularity ====================
// Smoked glass framed in dark metal, with a black hole sealed in its heart. The space inside is one
// ray march per pixel: each ray bends round the hole, so the accretion disc's far side shows above and
// below it and a thin photon ring hugs the dark. The disc keeps its tilt in the world while the die
// tumbles, and spills out past the glass as a ring of glowing dust that turns round the die at rest.
import { mix, paintNumeral, registerSet, strokeW } from '../engine.js';

// disc: [white-hot inner edge, middle, cool outer edge]; frame: the metal; sky: the far nebula.
var SING = [
  { key: 'ember', name: 'Ember disc', note: 'Smoked glass in blackened gold, a white-gold disc', disc: ['#fff6e0', '#ffae3a', '#b8280e'],
    frame: '#d9a548', frameDark: '#3a2610', sky: ['#2a0c3a', '#07101e'], ink: '#fff4dc', keyline: 'rgba(14,6,2,.95)', burn: '#ffc35a',
    tint: '#1a1420', alpha: 0.08, base: { grad: ['#3a2a40', '#05040a'], rough: 0.05 } },
  { key: 'violet', name: 'Violet disc', note: 'Smoked glass in gunmetal, a blue-violet disc', disc: ['#f2f0ff', '#9a6bff', '#3a10a0'],
    frame: '#b8c2e0', frameDark: '#1c2030', sky: ['#0c1440', '#05030e'], ink: '#f2f0ff', keyline: 'rgba(4,2,14,.95)', burn: '#b89cff',
    tint: '#14121e', alpha: 0.08, base: { grad: ['#2a2a4a', '#04040a'], rough: 0.05 } },
  { key: 'crimson', name: 'Red giant', note: 'Smoked glass in dark copper, a red disc eating a star', disc: ['#ffe8d8', '#ff4a2a', '#6a0a1a'],
    frame: '#d0805a', frameDark: '#30120a', sky: ['#300a12', '#06040a'], ink: '#ffece4', keyline: 'rgba(16,2,4,.95)', burn: '#ff7a5a',
    tint: '#1c1214', alpha: 0.08, base: { grad: ['#40202a', '#06030a'], rough: 0.05 } }
];

var BH_VS = [
  'varying vec3 vW; varying vec3 vC; varying vec3 vNW;',
  'void main() {',
  '  vec4 w = modelMatrix * vec4( position, 1.0 ); vW = w.xyz; vC = ( modelMatrix * vec4( 0.0, 0.0, 0.0, 1.0 ) ).xyz;',
  '  vNW = normalize( mat3( modelMatrix ) * normal );',
  '  gl_Position = projectionMatrix * viewMatrix * w;',
  '}'
].join('\n');
// Shader units: the hole's radius is 1 and the glass sphere's is uS. A ray steps through bent space,
// pulled toward the hole; each time it crosses the disc's plane it picks up the disc's light there, so
// the same disc shows directly, bent over the top of the hole, and again in the thin ring round it.
var BH_FS = [
  'uniform vec3 uD0; uniform vec3 uD1; uniform vec3 uD2; uniform vec3 uK0; uniform vec3 uK1;',
  'uniform vec3 uN; uniform vec3 uE1; uniform vec3 uE2; uniform float uR; uniform float uS; uniform float uT; uniform float uSteps; uniform float uIn; uniform float uOut;',
  'varying vec3 vW; varying vec3 vC; varying vec3 vNW;',
  'float bhH( vec3 p ) { return fract( sin( dot( p, vec3( 127.1, 311.7, 74.7 ) ) ) * 43758.5453 ); }',
  'float bhN( vec3 p ) { vec3 i = floor( p ), f = fract( p ); f = f * f * ( 3.0 - 2.0 * f );',
  '  return mix( mix( mix( bhH( i ), bhH( i + vec3( 1.0, 0.0, 0.0 ) ), f.x ), mix( bhH( i + vec3( 0.0, 1.0, 0.0 ) ), bhH( i + vec3( 1.0, 1.0, 0.0 ) ), f.x ), f.y ),',
  '    mix( mix( bhH( i + vec3( 0.0, 0.0, 1.0 ) ), bhH( i + vec3( 1.0, 0.0, 1.0 ) ), f.x ), mix( bhH( i + vec3( 0.0, 1.0, 1.0 ) ), bhH( i + vec3( 1.0, 1.0, 1.0 ) ), f.x ), f.y ), f.z ); }',
  // The far sky: a faint nebula and pin stars, looked up by the ray's last direction so they bend too.
  'vec3 bhSky( vec3 d ) {',
  '  float n = bhN( d * 2.6 + 3.0 ) * 0.6 + bhN( d * 6.0 ) * 0.4;',
  '  vec3 col = mix( uK1, uK0, smoothstep( 0.3, 0.8, n ) ) * 1.1;',
  '  vec3 c = floor( d * 46.0 ); float h = bhH( c );',
  '  vec3 f = fract( d * 46.0 ) - 0.5; float s = step( 0.9, h ) * ( 1.0 - smoothstep( 0.0, 0.32, length( f ) ) ) * ( 0.6 + 2.4 * fract( h * 91.0 ) );',
  '  return col + vec3( s ) * mix( vec3( 1.0, 0.85, 0.7 ), vec3( 0.75, 0.85, 1.0 ), fract( h * 17.0 ) );',
  '}',
  'vec4 bhDisc( vec3 q, vec3 v ) {',
  '  float r = length( q ), x = ( r - uIn ) / ( uOut - uIn );',
  '  if ( x < 0.0 || x > 1.0 ) return vec4( 0.0 );',
  // Inner rings turn faster (Kepler), so the streaks wind into a spiral over time.
  '  float ph = atan( dot( q, uE2 ), dot( q, uE1 ) ) - uT * 2.2 / pow( r, 1.5 );',
  '  vec3 np = vec3( cos( ph ) * 2.2, sin( ph ) * 2.2, r * 1.9 );',
  '  float streak = bhN( np ) * 0.6 + bhN( np * 2.7 + 5.0 ) * 0.4;',
  '  streak = 0.45 + 0.9 * smoothstep( 0.3, 0.85, streak );',
  '  vec3 col = mix( uD0, uD1, smoothstep( 0.0, 0.3, x ) ); col = mix( col, uD2, smoothstep( 0.35, 0.95, x ) );',
  '  float lum = ( 5.5 * pow( 1.0 - x, 1.4 ) + 0.45 ) * streak;',
  // The side turning toward the eye is brighter and whiter, the side turning away dimmer and redder.
  '  float dop = dot( normalize( cross( uN, q ) ), -v );',
  '  lum *= pow( 1.0 + 0.6 * dop, 2.6 ); col = mix( col, uD0, clamp( dop, 0.0, 1.0 ) * 0.35 );',
  '  float a = clamp( lum * 0.75, 0.0, 0.94 ) * smoothstep( 0.0, 0.06, x ) * ( 1.0 - smoothstep( 0.7, 1.0, x ) );',
  '  return vec4( col * lum, a );',
  '}',
  'void main() {',
  '  float k = uS / uR; vec3 p = ( vW - vC ) * k, v = normalize( vW - cameraPosition );',
  '  vec3 L = cross( p, v ); float h2 = dot( L, L );',
  '  vec3 col = vec3( 0.0 ); float tr = 1.0, side = dot( p, uN ); bool out_ = false;',
  '  for ( int i = 0; i < 160; i++ ) {',
  '    if ( float( i ) >= uSteps ) break;',
  '    float r = length( p );',
  '    if ( r < 1.0 ) { tr = 0.0; break; }',
  '    float dt = clamp( 0.09 * r * r / ( 1.0 + r ), 0.03, 0.7 );',
  '    vec3 pp = p;',
  '    v = normalize( v - 1.5 * h2 * p / pow( r, 5.0 ) * dt ); p += v * dt;',
  '    float s2 = dot( p, uN );',
  '    if ( s2 * side < 0.0 ) {',
  '      vec3 q = mix( pp, p, side / ( side - s2 ) ); vec4 d = bhDisc( q, v );',
  '      col += tr * d.a * d.rgb / max( d.a, 0.001 ) * min( d.a * 1.2, 1.0 ); tr *= 1.0 - d.a;',
  '    }',
  '    side = s2;',
  '    if ( r > uS * 1.02 && dot( p, v ) > 0.0 ) { out_ = true; break; }',
  '    if ( tr < 0.02 ) break;',
  '  }',
  '  if ( out_ || tr > 0.0 && length( p ) >= 1.0 ) col += tr * bhSky( v );',
  // Soft limb, so the sphere never shows as a hard circle inside the facets.
  '  float limb = smoothstep( 0.0, 0.35, -dot( normalize( vNW ), normalize( vW - cameraPosition ) ) );',
  '  gl_FragColor = vec4( min( col, vec3( 6.0 ) ), limb );',
  '  #include <tonemapping_fragment>',
  '  #include <colorspace_fragment>',
  '}'
].join('\n');

// The disc keeps one tilt in the world for every die on the table, as if they all share a sky.
var TILT = null;
// Every Singularity die in play, so crowded ones can make room for each other's rings.
var LIVE = [];
function tiltOf(T) {
  if (TILT) return TILT;
  var n = new T.Vector3(-0.43, 0.42, -0.8).normalize(), e1 = new T.Vector3(1, 0, 0).projectOnPlane(n).normalize(), e2 = new T.Vector3().crossVectors(n, e1);
  TILT = { n: n, e1: e1, e2: e2, q: new T.Quaternion().setFromUnitVectors(new T.Vector3(0, 1, 0), n) };
  return TILT;
}

// The dust outside the glass: points laid on the disc's own plane, each turning at its radius's speed.
var DUST_VS = [
  'attribute float aR; attribute float aA; attribute float aY; attribute float aS; attribute float aK;',
  'uniform float uT; uniform float uPx; uniform float uRest; uniform vec3 uD1; uniform vec3 uD2; uniform float uFade;',
  'varying vec3 vCol; varying float vA; varying float vWy;',
  'void main() {',
  '  float r = aR, ph = aA + uT * 2.6 / pow( r / uRest, 1.5 );',
  '  vec3 p = vec3( cos( ph ) * r, aY, sin( ph ) * r );',
  '  vec4 mv = modelViewMatrix * vec4( p, 1.0 ); vWy = ( modelMatrix * vec4( p, 1.0 ) ).y;',
  '  float x = clamp( ( r / uRest - 1.55 ) / 0.95, 0.0, 1.0 );',
  '  vCol = mix( uD1, uD2, x ) * ( 1.6 - 1.1 * x ) * aK;',
  '  vA = uFade * ( 1.0 - x * 0.7 );',
  '  gl_PointSize = aS * uPx * projectionMatrix[ 1 ][ 1 ] / -mv.z;',
  '  gl_Position = projectionMatrix * mv;',
  '}'
].join('\n');
var DUST_FS = [
  'uniform float uFloor; uniform float uSide;',
  'varying vec3 vCol; varying float vA; varying float vWy;',
  'void main() {',
  '  if ( ( vWy - uFloor ) * uSide < 0.0 ) discard;',
  '  vec2 d = gl_PointCoord - 0.5; float f = 1.0 - smoothstep( 0.0, 0.5, length( d ) );',
  '  vec3 o = vCol * f * vA;',
  '  gl_FragColor = vec4( o, clamp( max( o.r, max( o.g, o.b ) ) * 0.6, 0.0, 0.85 ) );',
  '}'
].join('\n');

// The gas: a flat band on the disc's plane, streaked by a noise that winds faster toward the die,
// brightest at its inner edge where it pours into the glass.
var GAS_VS = [
  'varying vec3 vL; varying float vWy;',
  'void main() { vL = position; vWy = ( modelMatrix * vec4( position, 1.0 ) ).y; gl_Position = projectionMatrix * modelViewMatrix * vec4( position, 1.0 ); }'
].join('\n');
var GAS_FS = [
  'uniform float uT; uniform float uRest; uniform vec3 uD0; uniform vec3 uD1; uniform vec3 uD2; uniform float uFade; uniform float uFloor; uniform float uSide;',
  'varying vec3 vL; varying float vWy;',
  'float gH( vec3 p ) { return fract( sin( dot( p, vec3( 127.1, 311.7, 74.7 ) ) ) * 43758.5453 ); }',
  'float gN( vec3 p ) { vec3 i = floor( p ), f = fract( p ); f = f * f * ( 3.0 - 2.0 * f );',
  '  return mix( mix( mix( gH( i ), gH( i + vec3( 1.0, 0.0, 0.0 ) ), f.x ), mix( gH( i + vec3( 0.0, 1.0, 0.0 ) ), gH( i + vec3( 1.0, 1.0, 0.0 ) ), f.x ), f.y ),',
  '    mix( mix( gH( i + vec3( 0.0, 0.0, 1.0 ) ), gH( i + vec3( 1.0, 0.0, 1.0 ) ), f.x ), mix( gH( i + vec3( 0.0, 1.0, 1.0 ) ), gH( i + vec3( 1.0, 1.0, 1.0 ) ), f.x ), f.y ), f.z ); }',
  'void main() {',
  '  float r = length( vL.xz ) / uRest, x = clamp( ( r - 1.5 ) / 1.0, 0.0, 1.0 );',
  '  float ph = atan( vL.z, vL.x ) + uT * 2.6 / pow( r, 1.5 );',
  '  vec3 np = vec3( cos( ph ) * 3.0, sin( ph ) * 3.0, r * 5.0 );',
  '  float n = gN( np ) * 0.55 + gN( np * 2.3 + 7.0 ) * 0.3 + gN( np * 5.1 ) * 0.15;',
  '  float band = smoothstep( 0.0, 0.3, x ) * pow( 1.0 - x, 1.6 ) * 1.6 + exp( -pow( ( x - 0.3 ) / 0.035, 2.0 ) ) * 1.4;',
  '  float lane = 0.35 + 1.3 * smoothstep( 0.35, 0.75, n );',
  '  vec3 col = mix( uD0, uD1, smoothstep( 0.0, 0.25, x ) ); col = mix( col, uD2, smoothstep( 0.3, 0.9, x ) );',
  '  if ( ( vWy - uFloor ) * uSide < 0.0 ) discard;',
  '  vec3 o = col * band * lane * 1.5 * uFade;',
  '  gl_FragColor = vec4( o, clamp( max( o.r, max( o.g, o.b ) ) * 0.6, 0.0, 0.85 ) );',
  '}'
].join('\n');

function singBuild(T, die, q) {
  var c = die.th, hd = q.detail !== 'basic', R = die.rest * 0.97, tl = tiltOf(T);
  var mat = new T.ShaderMaterial({
    uniforms: { uD0: { value: new T.Color(c.disc[0]) }, uD1: { value: new T.Color(c.disc[1]) }, uD2: { value: new T.Color(c.disc[2]) },
      uK0: { value: new T.Color(c.sky[0]) }, uK1: { value: new T.Color(c.sky[1]) },
      uN: { value: tl.n }, uE1: { value: tl.e1 }, uE2: { value: tl.e2 }, uR: { value: R }, uS: { value: 8.0 }, uT: { value: Math.random() * 40 },
      uSteps: { value: hd ? 150 : 70 }, uIn: { value: 2.7 }, uOut: { value: 7.8 } },
    vertexShader: BH_VS, fragmentShader: BH_FS, transparent: true, depthWrite: false
  });
  var geo = new T.SphereGeometry(R, hd ? 48 : 24, hd ? 32 : 16), core = new T.Mesh(geo, mat);
  core.renderOrder = 1.5; core.frustumCulled = false;

  var n = hd ? 1100 : 450, aR = new Float32Array(n), aA = new Float32Array(n), aY = new Float32Array(n), aS = new Float32Array(n), aK = new Float32Array(n);
  for (var i = 0; i < n; i++) {
    var u = Math.random();
    // Denser toward the band's inner edge, thinning outward.
    aR[i] = die.rest * (1.55 + 0.95 * Math.pow(u, 1.3)); aA[i] = Math.random() * 6.2832;
    aY[i] = (Math.random() - 0.5) * die.rest * (0.05 + 0.08 * u);
    aS[i] = die.rest * (0.05 + Math.random() * 0.07); aK[i] = 0.22 + Math.random() * 0.55;
  }
  var dg = new T.BufferGeometry();
  dg.setAttribute('position', new T.BufferAttribute(new Float32Array(n * 3), 3));
  dg.setAttribute('aR', new T.BufferAttribute(aR, 1)); dg.setAttribute('aA', new T.BufferAttribute(aA, 1));
  dg.setAttribute('aY', new T.BufferAttribute(aY, 1)); dg.setAttribute('aS', new T.BufferAttribute(aS, 1)); dg.setAttribute('aK', new T.BufferAttribute(aK, 1));
  // The ring is light laid over the page with its own alpha, so on a light page it keeps its colour
  // rather than adding up to white.
  var over = { transparent: true, depthWrite: false, depthTest: true, blending: T.CustomBlending,
    blendSrc: T.OneFactor, blendDst: T.OneMinusSrcAlphaFactor, blendSrcAlpha: T.OneFactor, blendDstAlpha: T.OneMinusSrcAlphaFactor };
  var floorY = { value: 0 }, sz = new T.Vector2();
  var dU = { uT: mat.uniforms.uT, uPx: { value: 400 }, uRest: { value: die.rest }, uD1: { value: new T.Color(c.disc[1]) }, uD2: { value: new T.Color(c.disc[2]) }, uFade: { value: 0 }, uFloor: floorY };
  var rg = new T.RingGeometry(die.rest * 1.5, die.rest * 2.5, hd ? 160 : 72, 6);
  rg.rotateX(-Math.PI / 2);
  var gU = { uT: mat.uniforms.uT, uRest: { value: die.rest }, uD0: mat.uniforms.uD0, uD1: dU.uD1, uD2: dU.uD2, uFade: dU.uFade, uFloor: floorY };
  // The tilted ring swings below the table, which is see-through but writes depth. So each piece is
  // drawn twice from the same buffers: the part above the table after the glass (it crosses in front
  // of the die there), the part below it before the table, which then cannot hide it.
  var mats = [], parts = [];
  [1, -1].forEach(function (side) {
    var order = side > 0 ? 2 : -2;
    var dm = new T.ShaderMaterial(Object.assign({ uniforms: Object.assign({}, dU, { uSide: { value: side } }), vertexShader: DUST_VS, fragmentShader: DUST_FS }, over));
    var dust = new T.Points(dg, dm); dust.frustumCulled = false; dust.renderOrder = order;
    dust.onBeforeRender = function (renderer) { renderer.getDrawingBufferSize(sz); dm.uniforms.uPx.value = sz.y * 0.5; };
    var rm = new T.ShaderMaterial(Object.assign({ uniforms: Object.assign({}, gU, { uSide: { value: side } }), vertexShader: GAS_VS, fragmentShader: GAS_FS, side: T.DoubleSide }, over));
    var gas = new T.Mesh(rg, rm); gas.frustumCulled = false; gas.renderOrder = order;
    mats.push(dm, rm); parts.push(gas, dust);
  });
  var me = { group: null, rest: die.rest }; LIVE.push(me);

  var stir = 1, still = 0, room = 1, wq = new T.Quaternion(), wp = new T.Vector3();
  return { parts: [core].concat(parts),
    tick: function (dt, spin) {
      dt = Math.min(dt, 0.05);
      var g = core.parent; me.group = g;
      // The ring scatters while the die tumbles and gathers a second after it settles (so a picker's
      // still, taken a moment in, shows the die alone: a small square would cut the ring off).
      stir = Math.max(stir * Math.exp(-dt * 1.8), Math.min(1, (spin || 0) / 6));
      still = (spin || 0) < 0.5 ? still + dt : 0;
      mat.uniforms.uT.value += dt * 0.9;
      // Two of these dice side by side would cross rings: each gives way to its nearest neighbour.
      var want = 1;
      if (g) LIVE.forEach(function (o) {
        if (o === me || !o.group || o.group.parent !== g.parent) return;
        var d = o.group.position.distanceTo(g.position) / die.rest;
        want = Math.min(want, Math.max(0.82, Math.min(1, (d - 1.4) / 2.9)));
      });
      room += (want - room) * Math.min(1, dt * 3);
      dU.uFade.value = (1 - stir) * Math.min(1, Math.max(0, still - 1)) * (0.55 + 0.45 * (room - 0.82) / 0.18);
      if (g) {
        g.getWorldQuaternion(wq); wq.invert().multiply(tl.q);
        parts.forEach(function (p) { p.quaternion.copy(wq); p.scale.setScalar(room); });
        // The table is where the die's lowest point rests.
        g.getWorldPosition(wp); floorY.value = wp.y - die.rest;
      }
    },
    dispose: function () {
      var at = LIVE.indexOf(me); if (at >= 0) LIVE.splice(at, 1);
      geo.dispose(); mat.dispose(); dg.dispose(); rg.dispose(); mats.forEach(function (m) { m.dispose(); });
    } };
}

function sgInset(lay, k) { var cx = lay.cv / 2, cy = lay.cv / 2; return lay.inner.map(function (p) { return [cx + (p[0] - cx) * k, cy + (p[1] - cy) * k]; }); }
function sgTrace(g, pts) { g.beginPath(); pts.forEach(function (p, i) { if (i) g.lineTo(p[0], p[1]); else g.moveTo(p[0], p[1]); }); g.closePath(); }
// The frame: a heavy band at the facet's edge and a fine line inside it, so every face has a clear outline.
function sgFrame(g, lay, k, heavy) {
  g.lineJoin = 'miter';
  g.lineWidth = (heavy ? 5 : 3.6) * k; sgTrace(g, sgInset(lay, 0.955)); g.stroke();
  g.lineWidth = 1.0 * k; sgTrace(g, sgInset(lay, 0.86)); g.stroke();
}
// Numbers heavier and a size up from the other sets, so they hold at play size over the dark.
function sgNum(g, lay, w) {
  if (lay.sub) { paintNumeral(g, lay, lay.style, w); return; }
  g.save(); g.translate(lay.cx, lay.cy); g.scale(1.06, 1.06); g.translate(-lay.cx, -lay.cy);
  paintNumeral(g, lay, lay.style, w); g.restore();
}

registerSet({
  key: 'singularity', name: 'Singularity', note: 'Smoked glass framed in dark metal, with a black hole inside. Its glowing disc spills out past the glass and turns round the die while it rests.',
  show: 'kindle', bev: 0.045, see: 'glass',
  colours: SING,
  paint: function (g, lay, c) {
    var cv = lay.cv, k = cv / 256, w = strokeW(lay) * 1.22;
    g.clearRect(0, 0, cv, cv);
    g.globalAlpha = c.alpha; g.fillStyle = c.tint; g.fillRect(0, 0, cv, cv); g.globalAlpha = 1;
    g.strokeStyle = c.frameDark; sgFrame(g, lay, k, true);
    g.strokeStyle = c.frame; sgFrame(g, lay, k, false);
    g.lineJoin = 'round';
    g.fillStyle = g.strokeStyle = c.keyline; sgNum(g, lay, w * 1.8);
    g.fillStyle = g.strokeStyle = c.ink; sgNum(g, lay, w);
  },
  surface: function (g, lay) {
    var cv = lay.cv, k = cv / 256, w = strokeW(lay) * 1.22;
    g.fillStyle = 'rgb(0,10,0)'; g.fillRect(0, 0, cv, cv);
    g.strokeStyle = 'rgb(0,80,240)'; sgFrame(g, lay, k, true);
    g.fillStyle = g.strokeStyle = 'rgb(0,70,0)'; sgNum(g, lay, w);
  },
  height: function (g, lay) {
    var cv = lay.cv, k = cv / 256, w = strokeW(lay) * 1.22;
    g.strokeStyle = '#e0e0e0'; sgFrame(g, lay, k, true);
    g.fillStyle = g.strokeStyle = '#c8c8c8'; sgNum(g, lay, w * 1.4);
  },
  rim: function (c) { return { col: mix(c.frame, '#000000', 0.35), rough: 0.28, metal: 1 }; },
  physical: function (c, q) { return { clearcoat: q.detail === 'basic' ? 0 : 1, clearcoatRoughness: 0.03, envMapIntensity: 1.5, specularIntensity: 1 }; },
  shader: function (s, c) {
    if (this.side !== 1) return;
    // Seen through the die, the far side's numbers are mirrored: they drop to a faint ghost.
    s.uniforms.uFarA = { value: c.alpha };
    s.fragmentShader = 'uniform float uFarA;\n' + s.fragmentShader.replace('float glassSpec',
      'float farKeep = smoothstep( uFarA + 0.12, uFarA + 0.4, diffuseColor.a );\ndiffuseColor.a = mix( diffuseColor.a, uFarA * 0.6, farKeep );\nfloat glassSpec');
  },
  build: singBuild,
  cover: function () { return 0.35; }
});
