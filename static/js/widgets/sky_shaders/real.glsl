/* ══ The realistic sky's own drawing, joined into painted.glsl just before main(): clouds from side-view photographs, an
   overcast underside, a photographic sun and the sea. ══ */
uniform sampler2D uCloudSide; /* four strips of side-view cloud: R shading, G opacity, B thickness */
uniform sampler2D uDeckTex;   /* R, G two overcast undersides, B cirrus; tileable */
uniform float uSideReady;     /* 1 once the side-view and deck pictures have arrived */
uniform vec3 uSunHi;          /* sunlight at cloud height, exposed: it lingers on cloud after the land has lost it */

const float EARTH_R = 6371.0;
/* Screen height of a point h km up and d km out, on the curved Earth (the pane's own projection). */
float yOfElev(float e){ float s = sign(e); return uView.x - s * pow(abs(e) / 1.5707963, 1.0 / projInv()) * (uView.x - uView.y); }
float elevAt(float h, float d){ return atan((h - d * d / (2.0 * EARTH_R)) / d); }

/* The light on a cloud from where its slope faces: sun direction in the cloud's own frame (x right, y up, z toward
   the viewer), the face's normal from the picture's thickness. */
vec3 sunLocal(float az, vec4 dirAlt){
  float da = dirAlt.x - az, ca = cos(dirAlt.y);
  return vec3(sin(da) * ca, sin(dirAlt.y), -cos(da) * ca);
}

/* One strip of side-view cloud at distance d (km), its base at hb: lit by its own photograph's shading, turned by the
   slope of its thickness toward the sun, silvered at thin edges when the sun is behind, hazed by distance. */
uniform vec4 uStripA[9];  /* per strip, worked out once a frame in sky_real.js: top y, height (px), distance (km), picture */
uniform vec4 uStripB[9];  /* cover, widening, underside shade, seed */
uniform float uStripN;
vec4 cloudStrip(vec2 p, float y0, float hp, float d, float pic, float seed, float cov, float wide, float under){
  if (p.y < y0 - 1.0 || p.y > y0 + hp) return vec4(0);
  float wp = hp * 8.0 * 1.35 * wide;
  float drift = uT * (1.2 + 6.0 * uWx.w) * 8.0 / d;
  float u = (p.x + drift) / wp + seed, vv = (p.y - y0) / hp;
  float lod = max(log2(2048.0 / (wp * uDpr)), 0.0);
  float row = (pic + clamp(vv, .004, .996)) * .25;
  vec3 t = textureLod(uCloudSide, vec2(u, row), lod).rgb;
  /* Cover picks which clouds of the picture stand: a broad noise along the strip drops whole clouds, not their edges. */
  /* Cover erodes the clouds by their thickness: thin and small ones go first, the big heaps stay, and no cloud is cut. */
  float a = t.g * smoothstep(.0, .06, cov * 1.8 - t.b) * smoothstep(.02, .12, cov);
  if (a < .004) return vec4(0);
  float e1 = 1.0 / (wp * uDpr) * 6.0, e2 = .25 / (hp * uDpr) * 6.0 * 4.0;
  /* The slope of the cloud's mass (its opacity, blurred by a coarser level) gives each heap a direction to face. */
  /* Far strips are a few pixels tall: their slope is not seen, so they skip its four lookups. */
  vec3 N = vec3(0.0, 0.0, 1.0);
  if (hp > 9.0){
    float tx = textureLod(uCloudSide, vec2(u + e1, row), lod + 3.0).g - textureLod(uCloudSide, vec2(u - e1, row), lod + 3.0).g;
    float ty = textureLod(uCloudSide, vec2(u, row - e2 * .25), lod + 3.0).g - textureLod(uCloudSide, vec2(u, row + e2 * .25), lod + 3.0).g;
    N = normalize(vec3(-tx * 2.0, -ty * 2.0, .6));
  }
  float az = azOf(p.x);
  vec3 Ls = sunLocal(az, uSunDir);
  float back = smoothstep(-.1, .9, -Ls.z);
  float dif = clamp(dot(N, Ls) * .55 + .45, 0.0, 1.0);
  float sh = pow(t.r, 1.6);
  /* The photograph's own light, turned toward where the sun stands; a backlit cloud shows its shaded side. */
  float lowS = 1.0 - smoothstep(.05, .5, uSunDir.y);
  /* A low sun lights only the faces turned to it: the rest of a sunset cloud is in its own blue-violet shade. */
  float lit = mix(sh, .45 + .3 * sh, lowS * .6) * mix(mix(.35, 1.25, dif), mix(.03, 1.7, dif * dif * dif), lowS) * mix(1.0, .4, back);
  vec3 dv = dirOf(az, elevOf(clamp((uView.x - p.y) / (uView.x - uView.y), 0.0, 1.0)));
  float cosT = dot(dv, dirOf(uSunDir.x, uSunDir.y));
  float rim = a * (1.0 - a) * 4.0 * min(hg(cosT, .75) * 4.0 * PI, 4.0) * .08;
  float hh = clamp(1.0 - vv / .8, 0.0, 1.0);
  /* A cloud overhead shows its flat underside, in its own shade. */
  lit *= 1.0 - under * .55 * smoothstep(.25, 1.0, hh);
  /* Under a deck the low cloud gets no sun of its own. */
  vec3 sunC = mix(uSunL, uSunHi, .6) * (lit * .66 + rim + .04) * (1.0 - smoothstep(.45, .7, uWx.x) * .92);
  vec3 amb = uSkyAmb * (.42 + .5 * hh) * (.7 + .3 * sh) * mix(vec3(1.0), vec3(.85, .88, 1.25), lowS);
  /* Scud under a deck is grey: no blue sky lights it. */
  amb = mix(amb, vec3(luma(amb)) * vec3(.95, .97, 1.02), smoothstep(.55, .75, uWx.x));
  vec3 c = sunC + amb;
  /* By night: the moon, the same way, over the procedural night cloud colours. */
  if (uSunDir.w > 0.0){
    vec3 Lm = sunLocal(az, vec4(uMoonD.x, uMoonD.y, 0, 0));
    float difm = clamp(dot(N, Lm) * .55 + .45, 0.0, 1.0);
    vec3 nc = mix(uCShade, uCLit, .25 + .3 * sh) * .34 + uMoonL * sh * mix(.3, 1.1, difm) * 1.6;
    c = mix(c, nc, uSunDir.w);
  }
  float storm = uPrecip.z * .6 + uWx.y * .35;
  c *= 1.0 - storm * (.35 + .4 * (1.0 - sh));
  c = mix(c, hazeAt(p.x), (1.0 - exp(-d / 55.0)) * .9);
  return vec4(c, a * (1.0 - smoothstep(.95, 1.0, vv)));
}

/* An overcast deck seen from below: a photograph of a cloud base laid on a layer and lit by the sky through it. */
vec4 deckUnder(vec2 p, float v, float cov){
  float e = elevOf(v);
  if (e <= .003) return vec4(0);
  float az = azOf(p.x) + uCam.x;
  float d = distTo(e, 1.1);
  /* The deck is laid across by azimuth and down by distance, not as a flat sheet round the viewer: across the pane's
     wide view a flat sheet bends every lump into bowl-shaped arcs. */
  const float AZK = 5.0;
  vec2 w = vec2(az * AZK, d) + vec2(1.0, .3) * uT * (.004 + .02 * uWx.w);
  /* The footprint of one pixel on the layer, across and down, given as gradients: toward the horizon a pixel covers
     kilometres of deck in depth, and a lookup sized by distance alone left a fine popcorn. */
  float e2 = elevOf(v + 1.0 / ((uView.x - uView.y) * uDpr)), dd = abs(distTo(e2, 1.1) - d) + .002;
  vec2 gx = vec2(AZK * 4.71238898 / (uSize.x * uDpr), 0.0), gy = vec2(0.0, dd);
  mat2 RT = mat2(.8, -.6, .6, .8);
  vec4 A = textureGrad(uDeckTex, w / 3.4, gx / 1.7, gy / 1.7), B = textureGrad(uDeckTex, RT * w / 2.1 + .37, RT * gx / .75, RT * gy / .75);
  float m = mix(A.r, B.g, .45);
  float storm = uPrecip.z * .65 + uWx.y * .4;
  /* A storm's base is lumpier: the same picture with its contrast pulled apart. */
  m = clamp((m - .5) * (1.0 + storm * .9) + .5, 0.0, 1.0);
  /* A storm's deck has no gaps. */
  float th = 1.25 - min(cov + storm * .35, 1.15) * 1.35;
  float a = smoothstep(th - .2, th + .25, m) * smoothstep(.003, .03, e);
  if (a <= .002) return vec4(0);
  /* Thin parts let the light through, thick lumps hang darker. */
  float thin = smoothstep(.25, .9, m);
  vec3 grey = vec3(luma(uSkyAmb)) * vec3(.93, .97, 1.03);
  /* A full overcast is soft, its lumps a little darker or lighter; broken cloud keeps the stronger relief. */
  float full = smoothstep(.75, .95, cov);
  vec3 c = grey * mix(mix(.55, 1.25, thin), mix(.78, 1.1, thin), full) + uSunL * .12 * thin * (1.0 - uWx.x * .6);
  c *= 1.0 - storm * mix(.62, .3, thin);
  /* By night a deck is never quite black: the faint sky glow above it and the land's own light below. */
  vec3 night = mix(uCShade, uCLit, .4 + .4 * thin) * (.85 + .5 * storm) * vec3(.85, .92, 1.1) + uMoonL * thin * 1.5;
  c = mix(c, night, uSunDir.w);
  c = mix(c, hazeAt(p.x), (1.0 - exp(-d / 40.0)) * .9);
  return vec4(c, a);
}

/* The cloud layers over col: high cirrus, the overcast deck, then strips far to near. */
vec3 cloudStrips(vec3 col, vec2 p, float v, out float aOut){
  float cov = uWx.x;
  aOut = 0.0;
  /* High thin cloud, from the cirrus picture laid high. */
  float hk = smoothstep(.1, .35, cov) * (1.0 - smoothstep(.5, .75, cov)) * .55;
  if (hk > 0.0 && v > .02){
    float e = elevOf(v), az = azOf(p.x) + uCam.x, d = distTo(e, 7.5);
    vec2 w = vec2(sin(az), cos(az)) * d + vec2(1.0, .3) * uT * .03;
    float ci = textureLod(uDeckTex, w / 30.0, clamp(log2(d * .08 + 1.0), 0.0, 6.0)).b;
    float a = smoothstep(.45, .95, ci) * hk * .28 * smoothstep(.0, .08, e);
    vec3 c = uSkyAmb * 2.6 + uSunHi * .12;
    c = mix(c, mix(uCShade, uCLit, .4) * .45 + uMoonL * 2.0, uSunDir.w);
    c = mix(c, hazeAt(p.x), 1.0 - exp(-d / 120.0));
    col = mix(col, c, a);
  }
  float dk = smoothstep(.45, .8, cov);
  if (dk > 0.0){
    vec4 D = deckUnder(p, v, cov);
    col = mix(col, D.rgb, D.a * dk);
    aOut = max(aOut, D.a * dk);
  }
  /* Strips on one cloud layer, far to near, so they stand in perspective: toward the horizon many small, flat clouds
     crowded together; overhead fewer, larger ones, spread apart and showing their shaded bases. The stratocumulus
     picture takes over as cover grows, the storm one in a storm. */
  for (int k = 0; k < 9; k++){
    if (float(k) >= uStripN) break;
    vec4 A = uStripA[k], B = uStripB[k];
    vec4 s = cloudStrip(p, A.x, A.y, A.z, A.w, B.w, B.x, B.y, B.z);
    col = mix(col, s.rgb, s.a);
    aOut = max(aOut, s.a);
  }
  return col;
}

/* ── The sun as a camera records it: a small core too bright to hold any colour but the air's, a tight bloom, and a
   broad faint glare; near the horizon the core reddens, dims to a disc one could look at, and flattens. Eclipses and
   the styled suns keep the procedural drawing. ── */
bool sunPlain(){ return uSunK.w <= 0.0 && uSunS.y <= 0.0 && uSunS.x <= 0.0 && uSunK.y <= .01; }
vec3 sunHue(){ return uSunL / max(max(uSunL.r, max(uSunL.g, uSunL.b)), 1e-4); }
float sunRc(){ return max(uSun.z * .28, 3.0) * (1.0 + .35 * (1.0 - smoothstep(0.0, 8.0, uSun.w))); }
vec3 sunCoreReal(vec2 p){
  float low = 1.0 - smoothstep(0.0, 12.0, uSun.w), rc = sunRc();
  vec2 d = (p - uSun.xy) * vec2(1.0, 1.0 + .45 * low * low * low);
  float r = length(d), o = r / rc;
  vec3 hue = mix(vec3(1.0), sunHue(), mix(.25, 1.0, low)) * uStar;
  float disc = 1.0 - smoothstep(rc - .8, rc + .5, r);
  /* Near the horizon the disc is dim enough to hold its colour: orange-red, not a white hole. */
  float I = .8 + 29.2 * pow(1.0 - low, 3.0);
  vec3 c = hue * I * disc * mix(1.0, .75 + .25 * sqrt(max(0.0, 1.0 - o * o)), low);
  c += hue * (exp(-o * o * .7) * 1.1 + exp(-o * 1.3) * .3) * mix(2.0, .3, low);
  /* Behind a full deck or a storm the disc is gone; only the glare's brighter patch says where it is. */
  return c * uSunK.x * uSunK.x * (1.0 - smoothstep(.72, .9, uWx.x + uPrecip.z * .2));
}
/* Glare: the bright air round the sun, added over thin cloud so a hidden sun still glows through it. */
vec3 sunGlareReal(vec2 p, float cloudA){
  float rc = sunRc(), o = length(p - uSun.xy) / rc;
  float low = 1.0 - smoothstep(0.0, 10.0, uSun.w);
  vec3 hue = mix(vec3(1.0), sunHue(), mix(.6, 1.0, low)) * uStar;
  float k = smoothstep(-2.0, 1.0, uSun.w);
  return hue * (exp(-o * .3) * .16 + exp(-o * .07) * .035) * k * mix(1.0, .55, cloudA) * (.08 + .92 * uSunK.x) * (1.0 - .75 * smoothstep(.75, .95, uWx.x + uPrecip.z * .2));
}
/* How much of the core stands clear of the land: the ridges at the sun's x against its disc. */
float sunOverLand(){
  float rc = sunRc(), top = 1e5;
  for (int i = 0; i < 4; i++) top = min(top, hillAt(i, uSun.x));
  return clamp((top - uSun.y) / (2.0 * rc) + .5, 0.0, 1.0);
}

/* ── The sea (the coast land): a surface of small moving waves that mirrors the sky (Fresnel: darker close by, a
   mirror toward the horizon), with the sun's and the moon's glitter paths, hazed by distance. ── */
vec3 skyAtDir(float az, float e){
  float vv = pow(clamp(e / 1.5707963, 0.0, 1.0), 1.0 / projInv());
  vec2 q = vec2((az / 4.71238898 + .5) * uSize.x, uView.x - vv * (uView.x - uView.y));
  return mix(skyPhys(q, vv), skyAir(q) * .85, uSunDir.w);
}
vec3 sea(vec2 p, float calm){
  float span = uView.x - uView.y, dv = (p.y - uView.x) / span;
  float dep = elevOf(max(dv, 1e-4));
  float dist = .02 / max(tan(dep), 1e-5);
  float az = azOf(p.x) + uCam.x;
  vec2 w = vec2(sin(az), cos(az)) * dist * 1000.0;
  float fp = dist * 1000.0 * dep / max(dv * span * uDpr, 1.0) + dist * 4.0;
  vec2 g = vec2(0);
  /* Swell: long crests rolling in toward the shore (two trains at an angle, their strength wandering), so the sea
     shows bands of light and shade that crowd and thin toward the horizon; still water has none. */
  for (int k = 0; k < 2; k++){
    float lam = k == 0 ? 70.0 : 38.0, kk = 6.2831853 / lam, ang = k == 0 ? 0.0 : .45;
    vec2 dir = vec2(sin(ang), cos(ang));
    float ph = dot(w, dir) * kk + uT * sqrt(9.81 * kk) * (k == 0 ? 1.0 : .9) + gn(w * .004 + float(k) * 3.1) * 2.5;
    float amp = (k == 0 ? .09 : .05) * (.55 + .9 * gn(w * .006 + 7.0 + float(k))) * clamp(1.0 / (fp * kk * .15 * 1.5), 0.0, 1.0);
    g += dir * amp * cos(ph) * (1.0 - calm);
  }
  for (int k = 0; k < 3; k++){
    float f = .12 * pow(2.1, float(k)), amp = .16 / pow(1.8, float(k)) * clamp(1.0 / (fp * f * 1.5), 0.0, 1.0) * mix(1.0, .1, calm);
    vec2 q = w * f * vec2(1.0, 2.2) + vec2(uT * .35 * f * 6.0, uT * .2) + float(k) * 7.3;
    float n0 = gn(q), nx = gn(q + vec2(.08, 0.0)), nz = gn(q + vec2(0.0, .08));
    g += amp * vec2(nx - n0, nz - n0) / .08 * .25;
  }
  vec3 N = normalize(vec3(-g.x, 1.0, -g.y));
  vec3 V = dirOf(az, -dep);
  vec3 R = reflect(V, N); R.y = abs(R.y) + .002;
  float er = asin(clamp(R.y, 0.0, 1.0)), ar = atan(R.x, R.z) - uCam.x;
  vec3 sky = skyAtDir(ar, er);
  float F = .02 + .98 * pow(1.0 - clamp(dot(-V, N), 0.0, 1.0), 5.0);
  vec3 deep = mix(vec3(.004, .011, .015), vec3(.006, .007, .004), calm) * (luma(uSkyAmb) * 3.0 + .03) + uMoonL * .02;
  vec3 c = mix(deep, sky * .9, clamp(F, 0.0, 1.0));
  vec3 Ls = dirOf(uSunDir.x + uCam.x, uSunDir.y);
  float sd = max(dot(R, Ls), 0.0);
  c += uSunL * (pow(sd, 1200.0) * 90.0 + pow(sd, 90.0) * .9) * F * smoothstep(-.03, .02, uSunDir.y) * uSunK.x;
  if (uMoonD.z > 0.0){
    float md = max(dot(R, dirOf(uMoonD.x + uCam.x, uMoonD.y)), 0.0);
    c += uMoonL * (pow(md, 1200.0) * 500.0 + pow(md, 90.0) * 6.0) * F;
  }
  return mix(c, hazeAt(p.x), (1.0 - exp(-dist / 16.0)) * .85);
}

/* Fire's own light: deep red where a flame is thin, through orange to a pale yellow core where it is dense, as a
   flame's temperature runs; never the grade's pink. */
vec3 flameLight(vec3 base, float f){
  vec3 deep = base * base * vec3(.9, .5, .4);
  vec3 c = mix(deep, base, smoothstep(.1, .55, f));
  c = mix(c, mix(base, vec3(1.0, .88, .55), .7), smoothstep(.55, .95, f));
  return c * f * 1.4;
}
/* How open the way to the sun is from p: the overhead deck's cover read at a few points along the line to it. */
float deckA(vec2 q){
  float v = skyV(q), e = elevOf(v);
  if (e <= .003) return 1.0;
  float az = azOf(q.x) + uCam.x, d = distTo(e, 1.1);
  vec2 w = vec2(sin(az), cos(az)) * d + vec2(1.0, .3) * uT * (.004 + .02 * uWx.w);
  float m = mix(textureLod(uDeckTex, w / 3.4, 2.0).r, textureLod(uDeckTex, mat2(.8, -.6, .6, .8) * w / 2.1 + .37, 2.5).g, .45);
  float th = 1.25 - uWx.x * 1.35;
  return smoothstep(th - .2, th + .25, m);
}
float shaftOpen(vec2 p){
  vec2 to = uSun.xy - p; float open = 0.0;
  for (int i = 1; i <= 8; i++) open += 1.0 - deckA(p + to * (float(i) / 9.0));
  open /= 8.0;
  return smoothstep(.3, .85, open);
}
