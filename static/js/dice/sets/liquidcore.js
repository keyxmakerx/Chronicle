// ==================== Liquid core ====================
// A clear glass shell with a ball of coloured liquid sealed in its heart. The liquid is a real volume:
// each pixel of the core marches a short ray through it, so it has depth, a lit side and a dark side, and
// curls of a second colour drifting through it. It keeps swirling while the die rests, and stirs faster
// when the die tumbles, then slows. The numbers are solid ink on the outer shell, keylined, so they read
// over the core and over the page.
import {
  canvas, hexA, mix, paintNumeral, registerSet, strokeW
} from '../engine.js';

// ---------- Colours ----------
// tint: the shell glass; liquid: [body, curls]; light: how much light the liquid gives off on its own.
var LIQUID = [
  { key: 'crimson', name: 'Crimson and gold', note: 'Clear shell, a deep red core with curls of gold, white numbers', tint: '#e8eef6', alpha: 0.06,
    liquid: ['#b0081e', '#ffc04a'], light: 0.5, ink: '#ffffff', keyline: 'rgba(20,4,8,.92)', burn: '#ffd06a', base: { grad: ['#ff6a6a', '#5a0610'], rough: 0.04 } },
  { key: 'abyss', name: 'Abyss teal', note: 'Clear shell, a dark teal core with curls of bright aqua, white numbers', tint: '#e6f2f2', alpha: 0.06,
    liquid: ['#03394a', '#3ff0e0'], light: 0.55, ink: '#ffffff', keyline: 'rgba(2,14,20,.92)', burn: '#7affef', base: { grad: ['#5ae0e0', '#032a38'], rough: 0.04 } },
  { key: 'violet', name: 'Violet smoke', note: 'Clear shell, violet smoke with silver wisps, white numbers', tint: '#eeeaf8', alpha: 0.06,
    liquid: ['#3a1580', '#e6dcff'], light: 0.45, ink: '#ffffff', keyline: 'rgba(14,6,30,.92)', burn: '#d7c2ff', base: { grad: ['#b89cff', '#25105a'], rough: 0.04 } }
];

// ---------- The core ----------
var LQ_VS = [
  'varying vec3 vP; varying vec3 vE;',
  'void main() {',
  '  vP = position; vE = ( inverse( modelMatrix ) * vec4( cameraPosition, 1.0 ) ).xyz;',
  '  gl_Position = projectionMatrix * modelViewMatrix * vec4( position, 1.0 );',
  '}'
].join('\n');
// The ray enters the ball where this pixel sits and leaves where it exits the sphere; between, density is
// a domain-bent noise that turns with time, so the curls fold into one another rather than slide.
var LQ_FS = [
  'uniform vec3 uA; uniform vec3 uB; uniform float uR; uniform float uT; uniform float uLight; uniform float uSteps; uniform vec3 uSun;',
  'varying vec3 vP; varying vec3 vE;',
  'float lqH( vec3 p ) { return fract( sin( dot( p, vec3( 127.1, 311.7, 74.7 ) ) ) * 43758.5453 ); }',
  'float lqN( vec3 p ) { vec3 i = floor( p ), f = fract( p ); f = f * f * ( 3.0 - 2.0 * f );',
  '  return mix( mix( mix( lqH( i ), lqH( i + vec3( 1.0, 0.0, 0.0 ) ), f.x ), mix( lqH( i + vec3( 0.0, 1.0, 0.0 ) ), lqH( i + vec3( 1.0, 1.0, 0.0 ) ), f.x ), f.y ),',
  '    mix( mix( lqH( i + vec3( 0.0, 0.0, 1.0 ) ), lqH( i + vec3( 1.0, 0.0, 1.0 ) ), f.x ), mix( lqH( i + vec3( 0.0, 1.0, 1.0 ) ), lqH( i + vec3( 1.0, 1.0, 1.0 ) ), f.x ), f.y ), f.z ); }',
  'mat2 lqRot( float a ) { float c = cos( a ), s = sin( a ); return mat2( c, -s, s, c ); }',
  'float lqCurl( vec3 p ) {',
  '  p.xz *= lqRot( uT * 0.35 + p.y * 1.6 );',
  '  vec3 q = vec3( lqN( p * 1.7 + uT * 0.12 ), lqN( p * 1.7 + 4.3 - uT * 0.1 ), lqN( p * 1.7 + 9.1 ) );',
  '  float n = lqN( p * 2.4 + ( q - 0.5 ) * 2.6 ) * 0.65 + lqN( p * 5.0 + q * 1.5 ) * 0.35;',
  '  return smoothstep( 0.56, 0.8, n );',
  '}',
  'void main() {',
  '  vec3 rd = normalize( vP - vE ), ro = vP / uR;',
  '  float b = dot( ro, rd ), c = dot( ro, ro ) - 1.0, h = b * b - c;',
  '  float far = h > 0.0 ? -b + sqrt( h ) : 0.0;',
  '  float n = uSteps, dt = far / n, tr = 1.0; vec3 col = vec3( 0.0 );',
  '  for ( int i = 0; i < 12; i++ ) {',
  '    if ( float( i ) >= n ) break;',
  '    vec3 p = ro + rd * ( ( float( i ) + 0.5 ) * dt );',
  '    float k = lqCurl( p * 1.3 );',
  // The liquid is denser toward the middle of the ball; the curls are a brighter, thinner second fluid.
  '    float dens = ( 0.35 + 2.2 * ( 1.0 - dot( p, p ) ) ) * dt;',
  '    float lit = 0.55 + 0.45 * dot( normalize( p + 0.0001 ), uSun );',
  '    vec3 here = mix( uA * ( 0.45 + 0.6 * lit ), uB * ( 0.9 + 0.5 * lit ), k );',
  '    float a = 1.0 - exp( -dens * ( 1.8 + 3.0 * k ) );',
  '    col += tr * a * here; tr *= 1.0 - a;',
  '  }',
  // Clamped before pow: a dot a hair over 1 would make NaN, and the glow pass spreads a NaN into a square.
  '  float rim = pow( clamp( 1.0 - abs( dot( normalize( vP ), rd ) ), 0.0, 1.0 ), 2.5 );',
  '  col += uB * rim * 0.12 * ( 1.0 - tr );',
  '  float cover = clamp( 1.0 - tr, 0.0, 1.0 );',
  '  gl_FragColor = vec4( min( col * ( 1.0 + uLight * 0.5 ) / max( cover, 0.02 ), vec3( 4.0 ) ), cover );',
  '  #include <tonemapping_fragment>',
  '  #include <colorspace_fragment>',
  '}'
].join('\n');

// Light scattered out of the core tints the glass round it: a soft halo of the liquid's colour.
var lqHalo = null;
function haloTex(T) {
  if (lqHalo) return lqHalo;
  var cv = canvas(128), g = cv.getContext('2d'), gr = g.createRadialGradient(64, 64, 0, 64, 64, 64);
  gr.addColorStop(0, 'rgba(255,255,255,1)'); gr.addColorStop(0.45, 'rgba(255,255,255,.45)'); gr.addColorStop(1, 'rgba(255,255,255,0)');
  g.fillStyle = gr; g.fillRect(0, 0, 128, 128);
  lqHalo = new T.CanvasTexture(cv); return lqHalo;
}
function liquidBuild(T, die, q) {
  var c = die.th, hd = q.detail !== 'basic', R = die.rest * 0.7;
  var mat = new T.ShaderMaterial({
    uniforms: { uA: { value: new T.Color(c.liquid[0]) }, uB: { value: new T.Color(c.liquid[1]) }, uR: { value: R }, uT: { value: Math.random() * 50 },
      uLight: { value: c.light }, uSteps: { value: hd ? 12 : 6 }, uSun: { value: new T.Vector3(-0.4, 0.8, -0.3).normalize() } },
    vertexShader: LQ_VS, fragmentShader: LQ_FS, transparent: true, depthWrite: false
  });
  var geo = new T.SphereGeometry(R, hd ? 40 : 24, hd ? 28 : 16), mesh = new T.Mesh(geo, mat);
  mesh.renderOrder = 1.5; mesh.frustumCulled = false;
  var hm = new T.SpriteMaterial({ map: haloTex(T), color: new T.Color(mix(c.liquid[0], c.liquid[1], 0.25)), transparent: true, depthWrite: false, opacity: 0.4 });
  var halo = new T.Sprite(hm); halo.scale.setScalar(R * 3.1); halo.renderOrder = 1.4;
  var stir = 0;
  return { parts: [halo, mesh],
    // The liquid drifts on its own; a tumbling die stirs it faster, and the stir dies away once it rests.
    tick: function (dt, spin) {
      dt = Math.min(dt, 0.05); stir = Math.max(stir * Math.exp(-dt * 1.4), Math.min(1, (spin || 0) / 12));
      mat.uniforms.uT.value += dt * (0.6 + 3.2 * stir);
    },
    dispose: function () { geo.dispose(); mat.dispose(); hm.dispose(); } };
}

registerSet({
  key: 'liquidcore', name: 'Liquid core', note: 'A clear glass shell with a ball of swirling coloured liquid sealed inside. It stirs when the die tumbles and keeps drifting while it rests.',
  show: 'kindle', bev: 0.07, see: 'glass',
  colours: LIQUID,
  paint: function (g, lay, c) {
    var cv = lay.cv, w = strokeW(lay) * 1.1;
    g.clearRect(0, 0, cv, cv);
    g.globalAlpha = c.alpha; g.fillStyle = mix(c.tint, '#000000', 0.55); g.fillRect(0, 0, cv, cv); g.globalAlpha = 1;
    g.lineJoin = 'round';
    g.fillStyle = g.strokeStyle = c.keyline; paintNumeral(g, lay, lay.style, w * 1.75);
    g.fillStyle = g.strokeStyle = c.ink; paintNumeral(g, lay, lay.style, w);
  },
  surface: function (g, lay) {
    var w = strokeW(lay) * 1.1;
    g.fillStyle = g.strokeStyle = 'rgb(0,90,0)'; paintNumeral(g, lay, lay.style, w);
  },
  height: function (g, lay) {
    var w = strokeW(lay) * 1.1;
    g.fillStyle = g.strokeStyle = '#d8d8d8'; paintNumeral(g, lay, lay.style, w * 1.5);
  },
  rim: function (c) { return { col: hexA(mix(c.tint, '#000000', 0.5), 0.3), rough: 0.03, metal: 0 }; },
  physical: function (c, q) { return { clearcoat: q.detail === 'basic' ? 0 : 1, clearcoatRoughness: 0.03, envMapIntensity: 1.4, specularIntensity: 1 }; },
  shader: function (s, c) {
    // Glass laid over the page darkens it wherever its colour is below the page's, so a grey shell went
    // muddy on a light page. The shell is held pale and half as dense instead, all but its rounded edges
    // (red in the surface map), which keep the die's outline.
    s.uniforms.uLqPale = { value: this.emissive.clone().set(mix(c.tint, '#ffffff', 0.4)) };
    s.fragmentShader = 'uniform vec3 uLqPale;\n' + s.fragmentShader.replace('#include <opaque_fragment>', [
      'float lqBody = ( 1.0 - smoothstep( 0.62, 0.9, sampledDiffuseColor.a ) ) * ( 1.0 - texture2D( emissiveMap, vEmissiveMapUv ).r );',
      'outgoingLight = mix( outgoingLight, max( outgoingLight, uLqPale ), lqBody );',
      'diffuseColor.a *= 1.0 - 0.5 * lqBody;',
      '#include <opaque_fragment>'].join('\n'));
    if (this.side !== 1) return;
    // Seen through the die, the far side's numbers are mirrored and would crowd the ones that matter: on
    // the far side's copy they drop to a faint ghost.
    s.uniforms.uFarA = { value: c.alpha };
    s.fragmentShader = 'uniform float uFarA;\n' + s.fragmentShader.replace('float glassSpec',
      'float farKeep = smoothstep( uFarA + 0.12, uFarA + 0.4, diffuseColor.a );\ndiffuseColor.a = mix( diffuseColor.a, uFarA * 0.6, farKeep );\nfloat glassSpec');
  },
  build: liquidBuild,
  cover: function () { return 0.4; }
});
