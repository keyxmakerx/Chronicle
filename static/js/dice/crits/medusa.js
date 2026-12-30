// Medusa's gaze: two serpent eyes open in the dark beside the die and flare twice; stone creeps up the
// die from the table, cracks glowing green, and then breaks away to show the 1.
import { registerCrit, share } from '../engine.js';
import { stage, echoStage, rnd, UP, T, smooth, hump, glowNumeral, shade, addMat, roomBeside } from './stage3d.js';

var NOISE = [
  'float mdH( vec3 p ) { return fract( sin( dot( p, vec3( 127.1, 311.7, 74.7 ) ) ) * 43758.5453 ); }',
  'float mdN( vec3 p ) { vec3 i = floor( p ), f = fract( p ); f = f * f * ( 3.0 - 2.0 * f );',
  '  return mix( mix( mix( mdH( i ), mdH( i + vec3( 1.0, 0.0, 0.0 ) ), f.x ), mix( mdH( i + vec3( 0.0, 1.0, 0.0 ) ), mdH( i + vec3( 1.0, 1.0, 0.0 ) ), f.x ), f.y ),',
  '    mix( mix( mdH( i + vec3( 0.0, 0.0, 1.0 ) ), mdH( i + vec3( 1.0, 0.0, 1.0 ) ), f.x ), mix( mdH( i + vec3( 0.0, 1.0, 1.0 ) ), mdH( i + vec3( 1.0, 1.0, 1.0 ) ), f.x ), f.y ), f.z ); }'
].join('\n');

var GRANITE = null;
function granite() {
  if (GRANITE) return GRANITE;
  var cv = document.createElement('canvas'); cv.width = cv.height = 256; var g = cv.getContext('2d');
  g.fillStyle = '#8a8a86'; g.fillRect(0, 0, 256, 256);
  for (var i = 0; i < 5000; i++) { var v = 70 + Math.floor(Math.random() * 110); g.fillStyle = 'rgba(' + v + ',' + v + ',' + (v - 6) + ',' + (0.25 + Math.random() * 0.5) + ')'; g.fillRect(Math.random() * 256, Math.random() * 256, 1 + Math.random() * 3, 1 + Math.random() * 3); }
  GRANITE = share(new T.CanvasTexture(cv)); GRANITE.wrapS = GRANITE.wrapT = T.RepeatWrapping; GRANITE.colorSpace = T.SRGBColorSpace; return GRANITE;
}

// A stone skin over the die: it climbs from the table to uTop (world height), its front lit green,
// green cracks glowing in it, and it falls away in patches as uGone goes from 0 to 1. Over the face
// turned up it is a thin crust the number shows through, so the roll can always be read.
function stoneSkin(x) {
  var d = x.die, R = d.rest, U = { uTop: { value: -1e3 }, uGone: { value: 0 }, uCrack: { value: 0 }, uR: { value: R } };
  var m = new T.MeshStandardMaterial({ color: '#d8d6d0', map: granite(), bumpMap: granite(), bumpScale: 1.5, roughness: 0.92, metalness: 0, transparent: true });
  m.onBeforeCompile = function (s) {
    Object.assign(s.uniforms, U);
    s.vertexShader = 'varying vec3 vMdL; varying float vMdY; varying float vMdUp;\n' + s.vertexShader.replace('#include <begin_vertex>', '#include <begin_vertex>\nvMdL = position; vMdY = ( modelMatrix * vec4( position, 1.0 ) ).y; vMdUp = normalize( mat3( modelMatrix ) * objectNormal ).y;');
    s.fragmentShader = 'uniform float uTop; uniform float uGone; uniform float uCrack; uniform float uR; varying vec3 vMdL; varying float vMdY; varying float vMdUp;\n' + NOISE + '\n' +
      s.fragmentShader.replace('#include <clipping_planes_fragment>', [
        '#include <clipping_planes_fragment>',
        'float mdn = mdN( vMdL * 5.0 / uR ), mdEdge = vMdY - uTop + ( mdn - 0.5 ) * 0.5 * uR;',
        'if ( mdEdge > 0.0 ) discard;',
        'if ( mdN( vMdL * 3.1 / uR + 7.0 ) < uGone * 1.15 - 0.05 ) discard;'].join('\n'))
      .replace('#include <alphamap_fragment>', '#include <alphamap_fragment>\ndiffuseColor.a *= 1.0 - 0.7 * smoothstep( 0.8, 0.95, vMdUp );')
      .replace('#include <emissivemap_fragment>', [
        '#include <emissivemap_fragment>',
        'float mdc = abs( mdN( vMdL * 4.0 / uR + 3.0 ) - 0.5 );',
        'totalEmissiveRadiance += vec3( 0.35, 1.0, 0.3 ) * ( 1.6 * smoothstep( -0.12 * uR, 0.0, mdEdge ) + uCrack * 1.4 * ( 1.0 - smoothstep( 0.0, 0.035, mdc ) ) );'].join('\n'));
  };
  var sk = new T.Mesh(d.body.geo, m); sk.scale.setScalar(1.02); sk.castShadow = true; sk.receiveShadow = true; sk.renderOrder = 3;
  d.group.add(sk); x.drop(function () { d.group.remove(sk); m.dispose(); });
  return { U: U };
}
// Bits of the skin that break off and drop to the table.
function rubble(x, n) {
  var s = x.s, g = new T.DodecahedronGeometry(0.09 * s, 0), m = new T.MeshStandardMaterial({ color: '#8a8a84', roughness: 0.95, flatShading: true });
  var im = x.add(new T.InstancedMesh(g, m, n)); im.castShadow = true; im.frustumCulled = false;
  // Folded to nothing until thrown: the first frame draws before the first step.
  for (var j = 0; j < n; j++) im.setMatrixAt(j, new T.Matrix4().makeScale(0, 0, 0));
  var L = [], M = new T.Matrix4(), Q = new T.Quaternion(), E = new T.Euler(), S = new T.Vector3();
  for (var i = 0; i < n; i++) L.push({ p: new T.Vector3(), v: new T.Vector3(), a: new T.Vector3(), w: new T.Vector3(rnd(), rnd(), rnd()).multiplyScalar(8), sz: 0.5 + rnd() * 1.1, live: false, rest: false });
  return { burst: function (c) { L.forEach(function (r) { var a = rnd() * 6.283, u = rnd() * 2 - 1, rr = Math.sqrt(1 - u * u); r.p.set(c.x + Math.cos(a) * rr * 0.9 * s, c.y + u * 0.8 * s, c.z + Math.sin(a) * rr * 0.9 * s); r.v.set(Math.cos(a) * (0.6 + rnd()) * s, (0.5 + rnd()) * s, Math.sin(a) * (0.6 + rnd()) * s); r.live = true; }); },
    step: function (dt, fade) { L.forEach(function (r, i) {
      if (!r.live) { M.makeScale(0, 0, 0); im.setMatrixAt(i, M); return; }
      if (!r.rest) { r.v.y -= 9 * s * dt; r.p.addScaledVector(r.v, dt); r.a.addScaledVector(r.w, dt); var fl = 0.07 * s * r.sz; if (r.p.y < fl) { r.p.y = fl; if (r.v.y < -1 * s) { r.v.multiplyScalar(0.35); r.v.y = -r.v.y; } else r.rest = true; } }
      M.compose(r.p, Q.setFromEuler(E.set(r.a.x, r.a.y, r.a.z)), S.setScalar(r.sz * fade)); im.setMatrixAt(i, M); });
      im.instanceMatrix.needsUpdate = true; } };
}

var EYE_FS = [
  'uniform float uOpen; uniform float uGlow; uniform float uSlit;',
  'varying vec3 vP;',
  NOISE,
  'void main() {',
  '  vec2 q = vP.xz; float r = length( q * vec2( 1.0, 1.15 ) );',
  '  float lid = uOpen * sqrt( max( 0.0, 1.0 - q.x * q.x ) ) * 0.8;',
  '  vec3 skin = vec3( 0.05, 0.09, 0.05 ) * ( 0.6 + 0.8 * mdN( vec3( q * 14.0, 1.0 ) ) );',
  '  if ( abs( q.y ) > lid ) { gl_FragColor = vec4( skin, 1.0 ); return; }',
  '  float a = atan( q.y, q.x ), fib = mdN( vec3( a * 9.0, r * 3.0, 0.0 ) );',
  '  vec3 iris = mix( vec3( 1.0, 0.85, 0.25 ), vec3( 0.2, 0.9, 0.25 ), smoothstep( 0.1, 0.75, r ) ) * ( 0.6 + 0.6 * fib );',
  '  iris *= 1.0 - smoothstep( 0.72, 0.95, r );',
  '  float slit = uSlit * ( 1.0 - q.y * q.y / max( lid * lid, 0.01 ) * 0.7 );',
  '  iris *= smoothstep( slit, slit + 0.04, abs( q.x ) );',
  '  float spec = smoothstep( 0.1, 0.0, length( q - vec2( -0.25, -0.25 ) ) );',
  '  vec3 col = iris * ( 1.2 + 2.2 * uGlow ) + vec3( spec ) * 0.8;',
  '  col = mix( skin, col, smoothstep( lid, lid - 0.04, abs( q.y ) ) );',
  '  gl_FragColor = vec4( col, 1.0 );',
  '  #include <tonemapping_fragment>',
  '  #include <colorspace_fragment>',
  '}'
].join('\n');
function eye(x) {
  var U = { uOpen: { value: 0 }, uGlow: { value: 0 }, uSlit: { value: 0.12 } };
  var m = new T.ShaderMaterial({ uniforms: U, vertexShader: 'varying vec3 vP;\nvoid main() { vP = position; gl_Position = projectionMatrix * modelViewMatrix * vec4( position, 1.0 ); }', fragmentShader: EYE_FS });
  var g = new T.SphereGeometry(1, 32, 16, 0, 6.283, 0, Math.PI / 2), me = x.add(new T.Mesh(g, m)); me.scale.set(1, 0.45, 0.62);
  return { m: me, U: U };
}

var GAZE_BEAT = 0.55 + 1.3, CRUMBLE = 3.7;
var gaze = stage({ sub: 'MEDUSA\u2019S GAZE', color: '#b8ffa0', ink: '#a8ff7a', fumble: true, key: '#7aff6a', dark: 1, life: 8.6, build: function (x) {
  // The eyes sit side by side across the screen, on whichever side of the die has room for both.
  var c = x.c, s = x.s, side = new T.Vector3(1, 0, 0), base = roomBeside(x, 2.9 * s, 0.25 * s, 1.35 * s), ek = base.k;
  var eyes = [-1, 1].map(function (k) { var e = eye(x); e.m.position.copy(base).addScaledVector(side, k * 0.72 * s * ek); e.m.scale.multiplyScalar(0.6 * s * ek); e.h = e.m.scale.y; e.m.visible = false; return e; });
  var pool = x.add(shade(6 * s, '#000000')); pool.position.set(base.x, 0.004, base.z);
  // The gaze: a faint green beam from the eyes to the die.
  var beam = x.add(new T.Mesh(new T.CylinderGeometry(0.25 * s, 0.6 * s, 1, 20, 1, true), addMat({ color: '#7aff6a', opacity: 0 })));
  var mid = new T.Vector3().addVectors(base, c).multiplyScalar(0.5), dir = new T.Vector3().subVectors(c, base);
  beam.position.copy(mid); beam.scale.set(1, dir.length(), 1); beam.quaternion.setFromUnitVectors(UP, dir.clone().normalize());
  var skin = stoneSkin(x), bits = rubble(x, 40);
  return function (x) {
    var e = x.e, k = x.k, open = smooth(-0.3, 0.5, e) * (1 - smooth(CRUMBLE - 0.6, CRUMBLE - 0.1, e));
    // Two flares, a third of a second apart: the gaze.
    var flare = hump(e, 0.55, 0.7, 0.75, 0.95) + hump(e, 0.95, 1.1, 1.15, 1.4);
    // The eyes rise out of the table before they open and sink back once shut, so no dark dome pops in or out.
    var rise = smooth(-0.55, 0.05, e) * (1 - smooth(CRUMBLE - 0.1, CRUMBLE + 0.5, e)) * k;
    eyes.forEach(function (ey) { ey.m.visible = rise > 0.01; ey.m.scale.y = ey.h * Math.max(0.01, rise); ey.U.uOpen.value = open * k; ey.U.uGlow.value = flare + 0.25 * open; ey.U.uSlit.value = 0.12 - 0.07 * smooth(0.4, 0.9, e); });
    beam.material.opacity = 0.16 * (flare + 0.35 * hump(e, 0.6, 1.0, 2.2, 2.8)) * k;
    // Stone climbs from the table to over the top of the die, then breaks away.
    var R = x.die.rest; x.die.group.updateMatrixWorld(true);
    var cy = new T.Vector3().setFromMatrixPosition(x.die.group.matrixWorld).y;
    skin.U.uTop.value = cy - 1.3 * R + 2.8 * R * smooth(0.9, 2.3, e);
    skin.U.uCrack.value = smooth(2.4, 3.3, e); skin.U.uGone.value = smooth(CRUMBLE, CRUMBLE + 0.5, e);
    if (e > CRUMBLE) x.once('crumble', function () { bits.burst(new T.Vector3(c.x, cy, c.z)); glowNumeral(x.die, x.fi, '#a8ff7a', 1); });
    bits.step(x.dt, 1 - smooth(x.LIFE - 1.4, x.LIFE - 0.4, x.t));
    // The shudder as it cracks.
    x.die.group.position.x = c.x + 0.02 * s * Math.sin(x.t * 53) * hump(e, CRUMBLE - 0.5, CRUMBLE - 0.3, CRUMBLE, CRUMBLE + 0.1);
    pool.material.opacity = 0.6 * open * k;
    x.key.color.set('#7aff6a'); x.key.position.copy(base).lerp(c, 0.3).add(new T.Vector3(0, 4 * s, 0)); x.key.intensity = (8 + 22 * flare) * open * k + 8 * hump(e, CRUMBLE, CRUMBLE + 0.2, CRUMBLE + 0.4, CRUMBLE + 1.2) * k;
  };
} });
var gazeEcho = echoStage(function (x) {
  var skin = stoneSkin(x), bits = rubble(x, 22), R = x.die.rest, at = CRUMBLE + 0.55 - GAZE_BEAT - 0.1 * x.order;
  return function (x) {
    var cy = x.rest; skin.U.uTop.value = cy - 1.3 * R + 2.8 * R * smooth(0, 0.8, x.t);
    skin.U.uCrack.value = smooth(0.8, 1.6, x.t); skin.U.uGone.value = smooth(at, at + 0.5, x.t);
    if (x.t > 0.2) x.once('n', function () { glowNumeral(x.die, x.fi, '#a8ff7a', 0.6); });
    if (x.t > at) x.once('c', function () { bits.burst(new T.Vector3(x.p0.x, x.rest, x.p0.z)); glowNumeral(x.die, x.fi, '#a8ff7a', 0.8); });
    bits.step(x.dt, x.k);
  };
}, GAZE_BEAT + 0.3);

registerCrit('medusa', { name: 'Medusa\u2019s gaze', kind: 'fail', fx: gaze, beat: GAZE_BEAT + 0.3, peak: GAZE_BEAT + 1.8, echo: gazeEcho,
  what: 'Two serpent eyes open in the dark beside the die and flare twice. Stone creeps up the die, cracks glowing green, then breaks away.',
  echoWhat: 'The gaze turns this die to stone too, and the stone breaks away with the first.' });
