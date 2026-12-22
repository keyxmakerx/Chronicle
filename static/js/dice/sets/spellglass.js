// ==================== Spellglass ====================
// Clear glass lit by a dark room, with something burning, crawling or drifting in the middle. The
// engine's crystal shader bends light through the glass, so copies of the magic show in the other
// faces. Most looks are painted on a flat sheet through the die's middle that always faces the eye:
// a volume read as a blob from above, and a sheet reads the same from every side. The glass must stay
// dark, or the magic is no longer the brightest thing in it.
import { hexA, mix, registerSet } from '../engine.js';
import { inkedStone } from './stones.js';

var COMMON = `
float h2( vec2 p ) { return fract( sin( dot( p, vec2( 127.1, 311.7 ) ) ) * 43758.5453 ); }
float n2( vec2 p ) { vec2 i = floor( p ), f = fract( p ); f = f * f * ( 3.0 - 2.0 * f );
  return mix( mix( h2( i ), h2( i + vec2( 1, 0 ) ), f.x ), mix( h2( i + vec2( 0, 1 ) ), h2( i + vec2( 1, 1 ) ), f.x ), f.y ); }
float b2( vec2 p ) { float a = 0.5, s = 0.0; for ( int i = 0; i < 5; i++ ) { s += a * n2( p ); p = p * 2.03 + vec2( 1.7, 9.2 ); a *= 0.5; } return s; }
float h3( vec3 p ) { return fract( sin( dot( p, vec3( 127.1, 311.7, 74.7 ) ) ) * 43758.5453 ); }
float n3( vec3 p ) { vec3 i = floor( p ), f = fract( p ); f = f * f * ( 3.0 - 2.0 * f );
  return mix( mix( mix( h3( i ), h3( i + vec3( 1, 0, 0 ) ), f.x ), mix( h3( i + vec3( 0, 1, 0 ) ), h3( i + vec3( 1, 1, 0 ) ), f.x ), f.y ),
              mix( mix( h3( i + vec3( 0, 0, 1 ) ), h3( i + vec3( 1, 0, 1 ) ), f.x ), mix( h3( i + vec3( 0, 1, 1 ) ), h3( i + vec3( 1, 1, 1 ) ), f.x ), f.y ), f.z ); }
float b3( vec3 p ) { float a = 0.5, s = 0.0; for ( int i = 0; i < 4; i++ ) { s += a * n3( p ); p = p * 2.07 + vec3( 1.7, 9.2, 4.1 ); a *= 0.5; } return s; }
// A sheet through the die's middle that faces the eye, its up the screen's up.
bool sheet( vec3 p, vec3 dir, float len, out vec2 uv ) {
  vec3 ctr = modelMatrix[ 3 ].xyz, Pw = ( modelMatrix * vec4( p, 1.0 ) ).xyz, Dw = mat3( modelMatrix ) * dir;
  vec3 nrm = normalize( cameraPosition - ctr ); float dn = dot( Dw, nrm ); uv = vec2( 0.0 );
  if ( abs( dn ) < 1e-4 ) return false;
  float tt = dot( ctr - Pw, nrm ) / dn;
  if ( tt < 0.0 || tt > len ) return false;
  vec3 hit = Pw + Dw * tt - ctr, upw = vec3( 0.0, 0.0, -1.0 ) - nrm * dot( vec3( 0.0, 0.0, -1.0 ), nrm );
  upw = dot( upw, upw ) < 1e-3 ? vec3( 0.0, 1.0, 0.0 ) : normalize( upw );
  vec3 ax = normalize( cross( upw, nrm ) );
  uv = vec2( dot( hit, ax ), dot( hit, upw ) ) / uCrR;
  return true;
}
`;

// ---------- Four flames ----------
// pal: the fire's colours from its cool edge to its white-hot heart.
function flame(pal) {
  return COMMON + `
vec3 fRamp( float h ) {
  vec3 c0 = vec3( ${pal[0]} ), c1 = vec3( ${pal[1]} ), c2 = vec3( ${pal[2]} ), c3 = vec3( ${pal[3]} );
  return mix( mix( mix( c0, c1, smoothstep( 0.0, 0.4, h ) ), c2, smoothstep( 0.4, 0.85, h ) ), c3, smoothstep( 0.9, 1.25, h ) );
}
// The fire is painted, not simulated: a flat flame drawn on a sheet through the middle of the die that
// always faces the eye, so it reads the same from every side. Light bending through the stone, and
// bouncing inside it, carries copies of it to the other faces.
vec4 crInner( vec3 p, vec3 dir, float len ) {
  vec2 uv; if ( !sheet( p, dir, len, uv ) ) return vec4( 0.0 );
  uv *= 0.8;
  float t = uCrTime;
  // One flame, the shape everyone reads as fire: a round base that narrows to a tip, swaying more
  // the higher it climbs, its edge torn into tongues that rise and break off.
  float y = uv.y + 0.26, yn = clamp( y / 0.7, 0.0, 1.0 );
  float x = uv.x - ( 0.05 * sin( y * 7.0 - t * 3.1 ) + 0.03 * sin( y * 13.0 - t * 5.3 ) ) * yn;
  float tear = b2( vec2( x * 5.0, y * 3.2 - t * 2.4 ) );
  float wid = 0.19 * pow( 1.0 - yn, 0.85 ) * sqrt( clamp( y / 0.1, 0.0, 1.0 ) ) * ( 0.45 + 1.05 * tear );
  float d = wid - abs( x ) - max( -y, 0.0 ) * 0.8;
  float body = smoothstep( 0.0, 0.01, d );
  // A second, smaller flame inside: the hot core, short and steadier.
  float cy = y + 0.02, cyn = clamp( cy / 0.36, 0.0, 1.0 );
  float core = smoothstep( 0.0, 0.02, 0.1 * pow( 1.0 - cyn, 0.9 ) * sqrt( clamp( cy / 0.06, 0.0, 1.0 ) ) - abs( x ) );
  float heat = clamp( 0.35 + 0.45 * ( 1.0 - yn ) + 0.5 * core - 0.25 * smoothstep( 0.5, 0.0, d / max( wid, 0.01 ) ) * ( 1.0 - core ), 0.0, 1.0 );
  float grain = b2( vec2( x * 9.0, y * 5.0 - t * 3.5 ) );
  vec3 col = fRamp( heat ) * body * ( 0.45 + 0.95 * grain );
  col += fRamp( 0.6 ) * exp( -pow( d / 0.012, 2.0 ) ) * 0.35 * smoothstep( 0.9, 0.2, yn );
  col += fRamp( 1.3 ) * exp( -dot( uv - vec2( 0.0, -0.17 ), uv - vec2( 0.0, -0.17 ) ) * 700.0 ) * 0.6;
  // Embers that rise off the tip, drift, and go out.
  for ( int k = 0; k < 7; k++ ) {
    float fk = float( k ), sp = 0.3 + 0.25 * h2( vec2( fk, 1.0 ) ), ph = t * sp + h2( vec2( fk, 2.0 ) ), life = fract( ph ), cyc = floor( ph );
    vec2 at = vec2( ( h2( vec2( fk, cyc ) ) - 0.5 ) * 0.16 + 0.05 * sin( life * 6.0 + fk ), 0.1 + life * 0.42 );
    col += fRamp( 0.95 - life * 0.5 ) * exp( -dot( uv - at, uv - at ) * 12000.0 ) * ( 1.0 - life ) * 1.4;
  }
  col *= 0.6;
  // A dark smoky hollow behind the flame, so it burns against shadow inside the clear glass.
  float soot = smoothstep( 0.42, 0.12, length( ( uv - vec2( 0.0, 0.05 ) ) * vec2( 1.3, 0.85 ) ) ) * 0.7;
  return vec4( col, max( body, soot ) );
}`;
}

// ---------- The rest ----------
var WISPS = COMMON + `vec4 crInner( vec3 p, vec3 dir, float len ) {
  vec2 uv; if ( !sheet( p, dir, len, uv ) ) return vec4( 0.0 );
  float t = uCrTime; vec3 col = vec3( 0.0 );
  vec3 tints[ 3 ]; tints[ 0 ] = vec3( 0.3, 1.2, 1.1 ); tints[ 1 ] = vec3( 0.9, 0.5, 1.4 ); tints[ 2 ] = vec3( 1.4, 1.0, 0.4 );
  for ( int k = 0; k < 3; k++ ) {
    float fk = float( k );
    for ( int j = 0; j < 10; j++ ) {
      float fj = float( j ), tj = t - fj * 0.06, a = tj * ( 0.55 + 0.12 * fk ) + fk * 2.094 + 0.35 * sin( tj * 0.9 + fk );
      float rad = 0.24 + 0.07 * sin( tj * 1.3 + fk * 1.7 );
      vec2 at = vec2( cos( a ), sin( a ) * 0.75 ) * rad, d = uv - at; float d2 = dot( d, d ), fade = 1.0 - fj / 10.0;
      col += tints[ k ] * ( exp( -d2 * ( j == 0 ? 500.0 : 900.0 - fj * 40.0 ) ) * ( j == 0 ? 2.0 : 0.55 * fade ) + ( j == 0 ? exp( -d2 * 45.0 ) * 0.22 : 0.0 ) );
    }
  }
  float soot = smoothstep( 0.5, 0.15, length( uv ) ) * 0.5;
  return vec4( col * 0.7, soot );
}`;
var STORM = COMMON + `vec2 bolt( vec2 uv, vec2 a, vec2 b, float seed, float t ) {
  vec2 ab = b - a; float s = clamp( dot( uv - a, ab ) / dot( ab, ab ), 0.0, 1.0 );
  vec2 nrm = normalize( vec2( -ab.y, ab.x ) );
  float off = ( b2( vec2( s * 5.0 + seed, t * 0.8 + seed ) ) - 0.5 ) * 0.32 * sin( 3.1416 * s );
  float d = abs( dot( uv - a, nrm ) - off ) + max( abs( s - 0.5 ) - 0.5, 0.0 );
  return vec2( d, s );
}
vec4 crInner( vec3 p, vec3 dir, float len ) {
  vec2 uv; if ( !sheet( p, dir, len, uv ) ) return vec4( 0.0 );
  float t = uCrTime, ang = t * 0.15; mat2 R = mat2( cos( ang ), -sin( ang ), sin( ang ), cos( ang ) );
  vec2 a = R * vec2( -0.34, -0.22 ), b = R * vec2( 0.34, 0.22 );
  vec2 m = bolt( uv, a, b, 0.0, t ), br = bolt( uv, mix( a, b, 0.45 ), R * vec2( 0.05, -0.34 ), 7.3, t * 1.3 );
  float flick = 0.8 + 0.2 * n2( vec2( t * 2.2, 3.0 ) );
  vec3 core = vec3( 1.6, 1.4, 2.2 ), glow = vec3( 0.45, 0.25, 1.2 );
  vec3 col = ( core * exp( -m.x * m.x * 9000.0 ) + glow * exp( -m.x * m.x * 160.0 ) * 0.35 ) * flick;
  col += ( core * exp( -br.x * br.x * 14000.0 ) * 0.7 + glow * exp( -br.x * br.x * 260.0 ) * 0.2 ) * flick * smoothstep( 1.0, 0.3, br.y );
  // The two ends, where the bolt is held: small bright knots.
  col += core * ( exp( -dot( uv - a, uv - a ) * 1500.0 ) + exp( -dot( uv - b, uv - b ) * 1500.0 ) ) * 0.8;
  float soot = smoothstep( 0.55, 0.15, length( uv ) ) * 0.55;
  return vec4( col * 0.65, soot );
}`;
var SIGIL = COMMON + `float seg( vec2 p, vec2 a, vec2 b ) { vec2 pa = p - a, ba = b - a; float h = clamp( dot( pa, ba ) / dot( ba, ba ), 0.0, 1.0 ); return length( pa - ba * h ); }
vec4 crInner( vec3 p, vec3 dir, float len ) {
  vec2 uv; if ( !sheet( p, dir, len, uv ) ) return vec4( 0.0 );
  float t = uCrTime, ang = t * 0.22; uv = mat2( cos( ang ), -sin( ang ), sin( ang ), cos( ang ) ) * uv;
  float r = length( uv ), th = atan( uv.y, uv.x ), d = 1e3;
  d = min( d, abs( r - 0.37 ) ); d = min( d, abs( r - 0.31 ) );
  // Runes between the rings: short marks, each cell its own shape.
  float cell = floor( ( th + 3.1416 ) / 6.2832 * 18.0 ), fc = fract( ( th + 3.1416 ) / 6.2832 * 18.0 ), hh = h2( vec2( cell, 4.0 ) );
  float rr = ( r - 0.31 ) / 0.06;
  if ( rr > 0.15 && rr < 0.85 ) {
    float mk = abs( fc - 0.5 ) * 0.06 * 6.2832 * r / 0.35;
    float stroke = hh < 0.5 ? abs( fc - ( 0.3 + 0.4 * rr ) ) : min( abs( fc - 0.5 ), abs( rr - 0.5 ) * 0.4 );
    d = min( d, stroke * 0.05 + ( hh > 0.85 ? 1.0 : 0.0 ) );
  }
  // A seven-pointed star inside, each point joined to the third one on.
  for ( int i = 0; i < 7; i++ ) {
    float a0 = float( i ) * 6.2832 / 7.0 + 1.5708, a1 = float( i + 3 ) * 6.2832 / 7.0 + 1.5708;
    d = min( d, seg( uv, vec2( cos( a0 ), sin( a0 ) ) * 0.29, vec2( cos( a1 ), sin( a1 ) ) * 0.29 ) );
  }
  float burn = 0.75 + 0.25 * n2( vec2( th * 3.0 + t * 1.5, r * 20.0 ) );
  vec3 col = vec3( 2.0, 1.05, 0.35 ) * exp( -d * d * 30000.0 ) * burn + vec3( 1.2, 0.35, 0.05 ) * exp( -d * d * 900.0 ) * 0.22;
  col += vec3( 1.6, 0.7, 0.2 ) * exp( -r * r * 300.0 ) * ( 0.5 + 0.2 * sin( t * 1.7 ) );
  float soot = smoothstep( 0.52, 0.2, r ) * 0.6;
  return vec4( col * 0.7, soot );
}`;
var SMOKE = COMMON + `vec4 crInner( vec3 p, vec3 dir, float len ) {
  vec2 uv; if ( !sheet( p, dir, len, uv ) ) return vec4( 0.0 );
  float t = uCrTime, r = length( uv );
  vec2 q = uv * 3.2; float w = b2( q + vec2( t * 0.15, -t * 0.25 ) );
  float dens = b2( q * 1.2 + w * 2.2 + vec2( 0.0, -t * 0.35 ) );
  dens = smoothstep( 0.42, 0.78, dens ) * smoothstep( 0.5, 0.12, r );
  vec3 col = mix( vec3( 0.05, 0.25, 0.25 ), vec3( 0.6, 1.3, 1.1 ), dens ) * dens;
  col += vec3( 0.3, 1.0, 0.9 ) * exp( -r * r * 40.0 ) * 0.12;
  return vec4( col * 0.8, dens * 0.85 );
}`;
var HEART = COMMON + `vec4 crInner( vec3 p, vec3 dir, float len ) {
  float t = uCrTime, ph = fract( t * 1.05 );
  // A heartbeat, two beats and a rest, a little over once a second.
  float beat = exp( -pow( ( ph - 0.08 ) / 0.06, 2.0 ) ) + 0.6 * exp( -pow( ( ph - 0.3 ) / 0.07, 2.0 ) );
  float Rs = 0.33 * uCrR * ( 1.0 + 0.035 * beat );
  float bq = dot( p, dir ), cq = dot( p, p ) - Rs * Rs, disc = bq * bq - cq;
  // Heat haze round the coal, where the ray passes close by it.
  float tc = clamp( -bq, 0.0, len ); vec3 cp = p + dir * tc; float dm = length( cp );
  vec3 haze = vec3( 1.5, 0.45, 0.08 ) * exp( -max( dm - Rs, 0.0 ) / ( 0.1 * uCrR ) ) * ( 0.06 + 0.16 * beat );
  if ( disc < 0.0 ) return vec4( haze, 0.0 );
  float th = -bq - sqrt( disc );
  if ( th < 0.0 || th > len ) return vec4( haze, 0.0 );
  vec3 n = normalize( p + dir * th );
  float v = b3( n * 2.2 ), ridge = 1.0 - abs( v - 0.5 ) * 2.0;
  float crack = smoothstep( 0.94, 0.99, ridge ), pulse = 0.3 + 0.9 * beat + 0.12 * sin( t * 1.4 + b3( n * 1.7 + 4.0 ) * 7.0 );
  float rim = pow( 1.0 - abs( dot( n, dir ) ), 3.0 );
  vec3 rock = vec3( 0.03, 0.022, 0.02 ) * ( 0.6 + 0.8 * b3( n * 9.0 ) );
  vec3 col = rock + vec3( 2.2, 0.75, 0.12 ) * crack * pulse + vec3( 1.2, 0.3, 0.05 ) * smoothstep( 0.82, 0.95, ridge ) * pulse * 0.18 + vec3( 1.0, 0.3, 0.05 ) * rim * 0.25;
  return vec4( col * 0.8, 1.0 );
}`;
var BLOOD = COMMON + `vec4 bloodAt( vec2 uv, float ph, float flip ) {
  // One painted cloud of blood sinking through the water: it drops and swells over its life, bent a
  // little by the water, and fades in and out so a second copy can take over without a seam.
  float t = uCrTime;
  vec2 q = uv / ( 0.95 + 0.25 * ph ) + vec2( 0.0, 0.18 - ph * 0.3 );
  q.x *= flip;
  q += ( vec2( n2( q * 3.0 + t * 0.15 ), n2( q * 3.0 + 9.0 - t * 0.12 ) ) - 0.5 ) * 0.06;
  vec2 st = q * 0.95 + 0.5;
  if ( st.x < 0.0 || st.x > 1.0 || st.y < 0.0 || st.y > 1.0 ) return vec4( 0.0 );
  vec3 c = texture2D( uCrTex, vec2( st.x, 1.0 - st.y ) ).rgb;
  float m = max( c.r, max( c.g, c.b ) );
  float life = smoothstep( 0.0, 0.25, ph ) * smoothstep( 1.0, 0.7, ph );
  return vec4( c * 2.3, smoothstep( 0.02, 0.14, m ) * 0.92 ) * life;
}
vec4 crInner( vec3 p, vec3 dir, float len ) {
  vec2 uv; if ( !sheet( p, dir, len, uv ) ) return vec4( 0.0 );
  float t = uCrTime * 0.07;
  vec4 A = bloodAt( uv, fract( t ), 1.0 ), B = bloodAt( uv + vec2( 0.06, 0.0 ), fract( t + 0.5 ), -1.0 );
  float a = 1.0 - ( 1.0 - A.a ) * ( 1.0 - B.a );
  vec3 col = ( A.rgb + B.rgb * ( 1.0 - A.a ) );
  return vec4( col, a );
}`;

// burn: the landed number's light, against the magic's colour so the number stands clear of it; glow: the picker's swatch.
var SPELLS = [
  { key: 'arcane', name: 'Arcane flame', note: 'One blue flame burning upright, throwing sparks', burn: '#ffc53a', glow: '#2f6fe0', inner: flame(['0.16, 0.02, 0.55', '0.06, 0.32, 1.5', '0.35, 0.95, 1.9', '2.3, 2.4, 2.6']) },
  { key: 'ember', name: 'Ember flame', note: 'A warm orange flame, like a trapped candle', burn: '#4fb4ff', glow: '#d9661a', inner: flame(['0.35, 0.03, 0.0', '1.5, 0.38, 0.04', '2.0, 1.1, 0.3', '2.6, 2.4, 2.0']) },
  { key: 'fey', name: 'Fey flame', note: 'A green flame, for druids and forest magic', burn: '#ffc53a', glow: '#2fa052', inner: flame(['0.0, 0.2, 0.08', '0.15, 1.2, 0.35', '0.7, 2.0, 0.9', '2.4, 2.6, 2.2']) },
  { key: 'void', name: 'Void flame', note: 'A violet flame, for warlocks and shadow', burn: '#ffc53a', glow: '#9a2fb8', inner: flame(['0.25, 0.0, 0.3', '0.95, 0.1, 1.1', '1.7, 0.75, 1.9', '2.6, 2.3, 2.6']) },
  { key: 'wisps', name: 'Will-o\'-wisps', note: 'Three small lights circling with faint trails', burn: '#ffc53a', glow: '#3f9f98', inner: WISPS },
  { key: 'storm', name: 'Bottled storm', note: 'A violet bolt held between two bright knots', burn: '#ffc53a', glow: '#6a4fd0', inner: STORM },
  { key: 'sigil', name: 'Burning sigil', note: 'A turning rune circle, glowing like hot metal', burn: '#4fb4ff', glow: '#c9762a', inner: SIGIL },
  { key: 'smoke', name: 'Spirit smoke', note: 'Pale green smoke, like a ghost in a bottle', burn: '#ffc53a', glow: '#5fa898', inner: SMOKE },
  { key: 'heart', name: 'Ember heart', note: 'A black coal whose cracks beat like a heart', burn: '#4fb4ff', glow: '#b8501a', inner: HEART },
  { key: 'blood', name: 'Blood in water', note: 'A cloud of blood blooming through the glass', burn: '#ff9a8a', glow: '#9a1f22', inner: BLOOD, tex: 'stone/blood' }
];
SPELLS.forEach(function (c) {
  Object.assign(c, { tint: '#f3f6fa', ink: '#f6f8ff', inkBack: '#20222a', room: 'night', floor: '#2a2833', base: { grad: [c.glow, mix(c.glow, '#0c0b12', 0.75)], rough: 0.02 } });
});

registerSet(Object.assign(inkedStone(), {
  key: 'spellglass', name: 'Spellglass', show: 'enamel', colours: SPELLS, ior: 1.5,
  note: 'Clear glass with magic alive in the middle: flames, a bottled storm, a beating ember heart.',
  rim: function () { return { col: hexA('#f3f6fa', 0.2), rough: 0.02, metal: 0 }; }
}));
