// ==================== Opal ====================
// Polished opal: a milky or dark body with patches of pure spectral colour in it, the play of colour.
// Each patch is a cell of a net laid through the die's own space, so a patch that reaches an edge carries
// on round it. A patch's colour and brightness depend on how its surface faces the eye, so as the die
// turns patches flare up, change colour and go dark, the way real opal does under a lamp. A finer net of
// pinfire flecks sits under the big patches. The number is engraved and filled, never coloured over.
import {
  hexA, isLight, mix, mulberry, paintNumeral, registerSet, strokeW
} from '../engine.js';

// ---------- Colours ----------
// body: [heart, edge]; fire: how strongly the colour plays; glow: how much light the colour adds on its own
// (a dark stone needs it, a pale one would only go chalky); gate: how squarely a patch must face the eye
// to light; warm: shifts the play toward reds and oranges; cut and cutW: the engraving's colour and width.
var OPAL = [
  { key: 'white', name: 'White opal', note: 'Milky white with soft green, blue and pink fire, navy numbers', burn: '#ff7a1a', ink: '#16234f',
    body: ['#eef1f4', '#c4ccd8'], fire: 1.0, glow: 0.16, gate: 0.12, warm: 0.0, cut: 'rgba(10,16,40,.92)', base: { grad: ['#f4f5f7', '#c7cfdb'], rough: 0.14 } },
  { key: 'black', name: 'Black opal', note: 'Near-black stone with vivid green, blue and red fire, silver numbers', burn: '#6fffd0', ink: '#eef2f8',
    body: ['#1b1e2a', '#07080d'], fire: 1.0, glow: 0.9, gate: 0.35, warm: 0.0, cut: 'rgba(0,0,0,.95)', cutW: 2.0, base: { grad: ['#2a2e3c', '#07080d'], rough: 0.12 } },
  { key: 'fire', name: 'Fire opal', note: 'Glowing orange stone with green and gold flashes, dark brown numbers', burn: '#2fe6a0', ink: '#2a0a02',
    body: ['#ffc24a', '#a8260a'], fire: 0.75, glow: 0.35, gate: 0.25, warm: 1.0, cut: 'rgba(255,236,200,.92)', cutW: 1.75, base: { grad: ['#ffa24a', '#b8380a'], rough: 0.12 } }
];

var OP_GLSL = [
  'vec3 opH( vec3 p ) { p = vec3( dot( p, vec3( 127.1, 311.7, 74.7 ) ), dot( p, vec3( 269.5, 183.3, 246.1 ) ), dot( p, vec3( 113.5, 271.9, 124.6 ) ) ); return fract( sin( p ) * 43758.5453 ); }',
  'float opN( vec3 p ) { vec3 i = floor( p ), f = fract( p ); f = f * f * ( 3.0 - 2.0 * f );',
  '  return mix( mix( mix( opH( i ).x, opH( i + vec3( 1.0, 0.0, 0.0 ) ).x, f.x ), mix( opH( i + vec3( 0.0, 1.0, 0.0 ) ).x, opH( i + vec3( 1.0, 1.0, 0.0 ) ).x, f.x ), f.y ),',
  '    mix( mix( opH( i + vec3( 0.0, 0.0, 1.0 ) ).x, opH( i + vec3( 1.0, 0.0, 1.0 ) ).x, f.x ), mix( opH( i + vec3( 0.0, 1.0, 1.0 ) ).x, opH( i + vec3( 1.0, 1.0, 1.0 ) ).x, f.x ), f.y ), f.z ); }',
  // The nearest cell: its random id and how far inside it the point sits (0 at a wall).
  'vec4 opCell( vec3 p ) { vec3 i = floor( p ), f = fract( p ); float a = 8.0, b = 8.0; vec3 id = vec3( 0.0 );',
  '  for ( int x = -1; x <= 1; x++ ) for ( int y = -1; y <= 1; y++ ) for ( int z = -1; z <= 1; z++ ) {',
  '    vec3 o = vec3( float( x ), float( y ), float( z ) ); vec3 r = opH( i + o ); vec3 d = o + r - f; float q = dot( d, d );',
  '    if ( q < a ) { b = a; a = q; id = r; } else if ( q < b ) { b = q; } }',
  '  return vec4( id, sqrt( b ) - sqrt( a ) ); }',
  'vec3 opSpec( float h ) { return clamp( 0.5 + 0.5 * cos( 6.2832 * ( h + vec3( 0.0, 0.33, 0.67 ) ) ), 0.0, 1.0 ); }'
].join('\n');

function opalShader(s, c) {
  var m = this;
  s.uniforms.uOpFire = { value: c.fire }; s.uniforms.uOpGate = { value: c.gate }; s.uniforms.uOpGlow = { value: c.glow }; s.uniforms.uOpWarm = { value: c.warm };
  s.uniforms.uOpS = { value: m.userData.opScale || 1 }; s.uniforms.uOpOff = { value: m.userData.opOff || 0 }; s.uniforms.uOpHd = { value: m.userData.opHd ? 1 : 0 };
  s.vertexShader = 'varying vec3 vOpP; varying vec3 vOpE;\n' + s.vertexShader.replace('#include <begin_vertex>', '#include <begin_vertex>\n  vOpP = position; vOpE = ( inverse( modelMatrix ) * vec4( cameraPosition, 1.0 ) ).xyz - position;');
  s.fragmentShader = 'uniform float uOpGate, uOpFire, uOpGlow, uOpWarm, uOpS, uOpOff, uOpHd; varying vec3 vOpP; varying vec3 vOpE;\n' + OP_GLSL + '\n' +
    s.fragmentShader.replace('#include <lights_physical_fragment>', [
      'float opShow = 1.0 - smoothstep( 0.72, 0.94, sampledDiffuseColor.a );',
      // The fire lies a little under the polish: read it a step back along the line of sight, so it slides
      // against the surface as the die turns.
      'vec3 opP = ( vOpP - normalize( vOpE ) * 0.09 / uOpS * 3.4 ) * uOpS + uOpOff;',
      'vec3 opQ = opP + ( vec3( opN( opP * 1.9 ), opN( opP * 1.9 + 5.0 ), opN( opP * 1.9 + 11.0 ) ) - 0.5 ) * 0.55;',
      'vec4 opC = opCell( opQ );',
      'vec3 opV = normalize( vViewPosition );',
      // Each patch has its own direction it shines toward: only when the eye is near it does the patch
      // burn, and the hue walks along the spectrum as the angle changes. Most patches are dark at any one
      // moment, which is what makes the lit ones look like fire rather than paint.
      'vec3 opDir = normalize( opC.xyz * 2.0 - 1.0 + vec3( 0.0, 0.0, 0.5 ) );',
      'float opFace = dot( reflect( -opV, normal ), opDir );',
      'float opLit = smoothstep( uOpGate, uOpGate + 0.6, opFace * 0.5 + 0.5 + ( opC.x - 0.5 ) * 0.6 );',
      // On this spectrum 0.33 is blue, 0.67 green and 1.0 red. Opal fire runs blue to green with the odd
      // red patch; fire opal runs green to gold to red.
      'float opRaw = fract( opC.y + opFace * 0.45 );',
      'float opHue = opC.z > 0.86 ? 0.93 + opRaw * 0.06 : 0.3 + opRaw * 0.42;',
      'opHue = mix( opHue, 0.66 + opRaw * 0.28, uOpWarm );',
      'vec3 opCol = smoothstep( 0.08, 0.92, opSpec( opHue ) );',
      // Inside a patch the colour comes in ribbons, as the layers of silica stack; the patch melts into
      // the stone at its walls rather than ending in a line.
      'float opRib = 0.7 + 0.3 * sin( dot( opQ, opDir ) * 13.0 + opN( opP * 6.0 ) * 4.0 );',
      'float opIn = mix( 0.6, 1.0, smoothstep( 0.0, 0.3, opC.w ) ) * opRib;',
      // Pinfire: a much finer net of tiny flecks, only where the quality allows the detail.
      'vec4 opF = uOpHd > 0.5 ? opCell( opP * 5.5 + 3.0 ) : vec4( 0.5, 0.5, 0.5, 0.0 );',
      'float opPin = uOpHd > 0.5 ? smoothstep( 0.32, 0.5, opF.w ) * step( 0.8, fract( opF.z * 7.0 + opFace * 1.4 ) ) : 0.0;',
      'vec3 opPinCol = smoothstep( 0.08, 0.92, opSpec( mix( 0.3 + fract( opF.x + opFace * 0.8 ) * 0.42, 0.66 + fract( opF.x ) * 0.2, uOpWarm ) ) );',
      'float opAmt = clamp( opLit * opIn * uOpFire, 0.0, 1.0 ) * opShow;',
      'diffuseColor.rgb = mix( diffuseColor.rgb, opCol * ( 1.0 - 0.25 * uOpGate ), opAmt * 0.75 );',
      'diffuseColor.rgb = mix( diffuseColor.rgb, opPinCol, opPin * 0.35 * uOpFire * opShow );',
      'vec3 opGlow = ( opCol * opAmt + opPinCol * opPin * 0.3 * opShow ) * uOpGlow;',
      '#include <lights_physical_fragment>'].join('\n'))
    .replace('#include <opaque_fragment>', 'outgoingLight += opGlow;\n#include <opaque_fragment>');
}

registerSet({
  key: 'opal', name: 'Opal', note: 'Polished opal with patches of colour that flare, shift and fade as it turns, and tiny flecks of fire under them.',
  show: 'kindle', bev: 0.1, see: null, relief: 1.2,
  colours: OPAL,
  paint: function (g, lay, c, seed) {
    var cv = lay.cv, k = cv / 256, w = strokeW(lay), rnd = mulberry(seed);
    g.clearRect(0, 0, cv, cv);
    var gr = g.createRadialGradient(lay.cx, lay.cy, lay.r * 0.1, lay.cx, lay.cy, lay.r * 1.4);
    gr.addColorStop(0, hexA(c.body[0], 0.6)); gr.addColorStop(1, hexA(c.body[1], 0.6));
    g.fillStyle = gr; g.fillRect(0, 0, cv, cv);
    // Soft clouds in the body: opal is never one flat colour under the fire.
    g.save(); try { g.filter = 'blur(' + (10 * k) + 'px)'; } catch (e) {}
    for (var i = 0; i < 6; i++) { g.fillStyle = hexA(rnd() > 0.5 ? c.body[0] : c.body[1], 0.3); g.beginPath(); g.arc(rnd() * cv, rnd() * cv, (14 + rnd() * 26) * k, 0, 7); g.fill(); }
    g.restore();
    // The number: engraved, then filled. The cut is wide enough on a busy stone to keep the fire off the
    // number's edges.
    g.lineJoin = 'round';
    g.fillStyle = g.strokeStyle = c.cut; paintNumeral(g, lay, lay.style, w * (c.cutW || 1.5));
    g.fillStyle = g.strokeStyle = c.ink; paintNumeral(g, lay, lay.style, w * 1.02);
  },
  surface: function (g, lay, c) {
    var w = strokeW(lay);
    g.fillStyle = 'rgb(0,' + Math.round(c.base.rough * 255) + ',0)'; g.fillRect(0, 0, lay.cv, lay.cv);
    g.fillStyle = g.strokeStyle = 'rgb(0,90,0)'; paintNumeral(g, lay, lay.style, w * 1.5);
  },
  height: function (g, lay) {
    var cv = lay.cv, k = cv / 256, w = strokeW(lay);
    g.fillStyle = '#c0c0c0'; g.fillRect(0, 0, cv, cv);
    g.save(); try { g.filter = 'blur(' + (0.9 * k) + 'px)'; } catch (e) {}
    g.fillStyle = g.strokeStyle = '#606060'; paintNumeral(g, lay, lay.style, w * 1.5); g.restore();
  },
  rim: function (c) { return { col: hexA(mix(c.body[0], c.body[1], 0.5), 0.6), rough: 0.12, metal: 0 }; },
  physical: function (c, q) {
    var hd = q.detail !== 'basic';
    return { clearcoat: hd ? 1 : 0, clearcoatRoughness: 0.05, envMapIntensity: 1.15, sheen: hd && isLight(c) ? 0.4 : 0, sheenColor: mix(c.body[1], '#9ab8ff', 0.5), sheenRoughness: 0.4,
      userData: { opHd: hd } };
  },
  shader: opalShader,
  build: function (T, die) {
    var off = Math.random() * 40;
    die.mats.forEach(function (m) { m.userData.opScale = 3.4 / die.size; m.userData.opOff = off; });
    return { parts: [], tick: null, dispose: function () {} };
  },
  cover: function (c) { return isLight(c) ? 0.7 : 0.2; }
});
