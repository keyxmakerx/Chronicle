/* ── Painted: a sky over layered hills. The light comes from a palette keyed to the sun's height (warmer at dusk than at
   dawn), the hills take the sky's colour with distance, and a very fine grain lies over all. */
uniform vec3 uZen, uMid, uHor, uGlow, uAnti, uCLit, uCShade, uFogC, uRim, uNight;
uniform vec3 uHill0, uHill1, uHill2, uHill3;
uniform vec4 uPal;  /* glow strength, dusk belt, darkness, moonlight on the land */
uniform sampler2D uLand;  /* ridge tops (row 0) and bases (row 1) of the four hills, as a share of the height */
uniform vec4 uFunnel;     /* a funnel cloud: x, strength, width, seed */
uniform vec3 uFunnelC;

float skyV(vec2 p){ return (uView.x - p.y) / (uView.x - uView.y); }

vec3 skyAir(vec2 p){
  float H = uSize.y, W = uSize.x, v = skyV(p);
  vec3 c = mix(uHor, uMid, smoothstep(-.05, .55, v));
  c = mix(c, uZen, smoothstep(.3, 1.05, v));
  /* A faint wash: broad, slow unevenness in the colour, never a pattern. */
  float w = fbm(p / H * vec2(.9, 1.8) + vec2(3.1, 7.7), 3);
  c *= 1.0 + .0175 * w;
  /* At night and dusk the sky falls toward black overhead, with a faint glow of air along the horizon. */
  float nk = max(uPal.z, uPal.y * .7);
  c *= mix(1.0, mix(.72, .42, smoothstep(.15, 1.0, v)), nk * smoothstep(-.02, .12, v));
  c += nk * vec3(.0035, .0052, .0045) * (1.0 - smoothstep(0.0, .3, v));
  /* The glow where the sun is, or where it has just gone under: wide along the horizon when the sun is low, a tight
     halo round it when it is high. */
  float low = 1.0 - smoothstep(2.0, 18.0, uSun.w);
  vec2 sp = vec2(uSun.x, max(uSun.y, uView.x - .1 * H));
  vec2 dg = (p - sp) / vec2(mix(H * 1.1, W * .2 + H * .8, low), mix(H * .5, H * .62, low));
  float g = exp(-dot(dg, dg));
  float band = exp(-pow((p.x - uSun.x) / (W * .5), 2.0)) * (1.0 - smoothstep(-.1, .5, v)) * low;
  c += uGlow * uPal.x * (g * mix(.45, 1.0, low) + .5 * band);
  /* At dusk and dawn, a rose belt on the far side of the sky, just above the horizon. */
  float far = smoothstep(.12, .45, abs(p.x - uSun.x) / W);
  float belt = smoothstep(-.02, .1, v) * (1.0 - smoothstep(.12, .38, v));
  c = mix(c, uAnti, belt * far * uPal.y * .6);
  /* A blood moon stains the sky like wet glass: a deep red close round the moon, fading with distance, and a faint
     red cast over the whole night. */
  if (uEv.x > 0.0){
    vec4 m = uMoon[int(uEv.y)];
    float d = length(p - m.xy), near = exp(-d / (H * .5)), close = exp(-pow(d / (H * .32), 1.5));
    c = mix(c, c * vec3(1.3, .55, .55), uEv.x * .5);
    c = mix(c, uEvC * (.05 + .08 * close) + c * .25, uEv.x * (.2 * near + .55 * close));
    /* Under a blood moon the whole sky turns to blood, darkest overhead and a deep crimson low down and round the moon. */
    vec3 blood = mix(vec3(.2, .01, .014), vec3(.03, .001, .003), smoothstep(-.05, .9, v)) + vec3(.16, .008, .01) * close;
    c = mix(c, blood, clamp(uEv.x * 1.6, 0.0, .92));
  }
  return c;
}

/* The moon that lights the clouds at night (position, strength) and its colour, set once per pixel. */
vec3 gMoonL = vec3(0);
vec3 gMoonC = vec3(0);
/* Clouds: soft heaps with flat-ish bases, lit on the side toward the sun and shaded under, with a bright rim when the
   sun is behind them. Two layers drift at different speeds. */
vec4 cloud(vec2 p, float scale, float speed, float v0, float v1, float cover, float seed, float soft){
  float H = uSize.y, v = skyV(p);
  float band = smoothstep(v0 - .1, v0 + .06, v) * (1.0 - smoothstep(v1 - .12, v1 + .14, v));
  if (band <= 0.0) return vec4(0);
  /* A strong wind draws the clouds out into long streaks. */
  vec2 q = p / H * vec2(scale / (1.0 + 2.4 * max(uWx.w - .35, 0.0)), scale * 2.4) + vec2(uT * speed + seed, seed * .37);
  float d = fbm(q, 5);
  float dens = (d + cover - .52) * band;
  float a = smoothstep(0.0, soft, dens);
  if (a <= 0.0) return vec4(0);
  vec2 toSun = uSun.xy - p; float ls = length(toSun);
  vec2 sd = toSun / max(ls, 1.0);
  float d2 = fbm(q + vec2(sd.x, -sd.y * 2.4) * .09, 3);
  float lit = clamp(.55 + (d - d2) * 3.2 + (v - v0) * .6, 0.0, 1.0);
  vec3 c = mix(uCShade, uCLit, lit) * (1.0 - .45 * uWx.y);
  /* Silver lining where the cloud is thin and the sun is close behind it. */
  float near = exp(-ls / (H * .9)) * uSunK.x * (1.0 - uSunK.y * .95);
  c += uGlow * near * (1.0 - a) * 1.6 + uCLit * near * .35 * (1.0 - lit);
  /* Storm cloud at night is darker, and the moon picks out its edges: bright where the cloud thins toward
     the moon, a faint silver on every billow facing it, so the deck has shape instead of being one grey sheet. */
  c *= 1.0 - .45 * uPrecip.z * uPal.z;
  /* A storm by day is darker too, with heavy dark bases and paler tops where the sun catches them, so the
     deck reads as many clouds at different depths rather than one grey sheet. */
  float dayStorm = uPrecip.z * (1.0 - uPal.z);
  c *= mix(1.0, mix(.3, 1.22, smoothstep(.2, .85, lit)) * (.72 + .45 * smoothstep(-.1, .25, d - .1)), dayStorm);
  if (gMoonL.z > 0.0){
    vec2 toM = gMoonL.xy - p; float lm = length(toM); vec2 md = toM / max(lm, 1.0);
    float d3 = fbm(q + vec2(md.x, -md.y * 2.4) * .09, 3);
    float edge = smoothstep(0.0, .14, d - d3), nearM = exp(-lm / (H * .8));
    c *= mix(.65, 1.0, edge);
    c += gMoonC * gMoonL.z * (edge * (.05 + .45 * nearM) + (1.0 - a) * nearM * .6);
  }
  c *= 1.0 + .06 * gn(q * 3.0);
  return vec4(c, a * (.72 + .28 * uWx.x));
}

/* The four ridges come from a small texture the page draws once per size: a far range with soft peaks, rolling hills,
   a wooded rise whose tree crowns stand above its ground line, and a low dark foreground. */
float landAt(int i, float x, int row){
  int n = textureSize(uLand, 0).x;
  float fx = clamp(x / uSize.x * float(n) - .5, 0.0, float(n - 1));
  int j0 = int(floor(fx));
  vec4 t = mix(texelFetch(uLand, ivec2(j0, row), 0), texelFetch(uLand, ivec2(min(j0 + 1, n - 1), row), 0), fx - float(j0));
  return (i == 0 ? t.x : i == 1 ? t.y : i == 2 ? t.z : t.w) * uSize.y;
}
float hillAt(int i, float x){ return landAt(i, x, 0); }
float hillBase(int i, float x){ return landAt(i, x, 1); }

/* A funnel cloud: a twisting column from the cloud base down to the land, narrowest at the ground, swaying slowly. */
vec4 funnel(vec2 p, float ground){
  if (uFunnel.y <= 0.0) return vec4(0);
  float H = uSize.y, W = uSize.x, y0 = H * .16, s = (p.y - y0) / (ground - y0);
  if (s < -.05 || s > 1.02) return vec4(0);
  float sc = clamp(s, 0.0, 1.0), w = W * uFunnel.z * mix(.075, .01, pow(sc, .55));
  float cx = uFunnel.x + sin(sc * 3.1 + uT * .45 + uFunnel.w) * W * .018 * sc + gn(vec2(sc * 3.0, uT * .25 + uFunnel.w)) * W * .012;
  float d = abs(p.x - cx) / w;
  float body = 1.0 - smoothstep(.55, 1.0, d + .28 * fbm(vec2(sc * 7.0 - uT * .9, (p.x - cx) / w * 1.8), 3));
  float twist = .5 + .5 * sin((p.x - cx) / w * 3.2 + sc * 16.0 - uT * 3.6);
  vec3 c = uFunnelC * (.72 + .4 * twist) * (1.0 - .35 * sc);
  return vec4(c, body * uFunnel.y * smoothstep(-.05, .12, s) * smoothstep(1.02, .95, s));
}

/* ══ The realistic sky (sky_real.js) ══ */

/* Twilight's colours, laid over the scattering table by hue (its brightness is kept): single scattering gets the
   light right but its hues come out grey, while a real clear dusk has a warm fan centred on the sun (red-orange at the
   horizon, gold above it, pale yellow, then blue), the Earth's shadow rising blue-grey opposite with the rose Belt of
   Venus above it, and a deeper blue overhead. A notch less saturated than a postcard, for the house's grim mood. */
float gDusk = 0.0;
vec3 hueOf(vec3 c){ return c / max(luma(c), 1e-4); }
/* Pull c toward a designed colour: its hue fully, its brightness most of the way (the table's own variation stays). */
vec3 toward(vec3 c, vec3 tgt, float k){ float L = luma(c), Lt = mix(L, luma(tgt), .75); return mix(c, hueOf(tgt) * Lt, clamp(k, 0.0, 1.0)); }
vec3 duskSky(vec3 s, float az, float e){
  float alt = degrees(uSunDir.y);
  float k = smoothstep(-11.0, -2.0, alt) * (1.0 - smoothstep(5.0, 16.0, alt)) * (1.0 - smoothstep(.3, .85, uWx.x));
  gDusk = k;
  if (k <= 0.0) return s;
  float da = abs(mod(az - uSunDir.x + PI, TAU) - PI), ed = degrees(e);
  /* set: how far below the horizon the sun has gone. The fan narrows and drops toward the horizon as it sinks. */
  float set = smoothstep(1.0, -8.0, alt), up = smoothstep(2.0, 12.0, alt);
  float w = mix(mix(1.4, .95, set), .55, smoothstep(0.0, 30.0, ed));
  float g = exp(-pow(da / w, 2.0));
  float top = mix(mix(24.0, 13.0, set), 30.0, up);
  /* Designed in linear light, pre-grade: deep red-orange on the horizon, orange-gold, pale gold, then the sky. */
  float fade = mix(1.0, .45, set);
  vec3 deep = vec3(.62, .085, .014) * fade, gold = vec3(.58, .22, .045) * fade, pale = vec3(.36, .27, .17) * mix(1.0, .6, set);
  /* Straight over the sun the colours climb higher than at the fan's sides. */
  float lift = mix(.55, 1.5, g * g) * mix(1.0, .7, set);
  vec3 warm = mix(deep, gold, smoothstep(.3, (3.0 + 3.0 * set) * lift, ed));
  warm = mix(warm, pale, smoothstep(4.0 * lift, top * .7 * lift, ed));
  /* A higher sun: the fan is a yellow-white glow, mostly the table's own. */
  warm = mix(warm, mix(pale, vec3(.75, .62, .45), .6), up * smoothstep(2.0, 8.0, ed));
  float band = exp(-pow(ed / (top * .75 * lift), 1.6));
  s = toward(s, warm, g * band * k * mix(.92, .55, up));
  /* Opposite the sun: the Earth's shadow, a blue-grey band growing up from the horizon as the sun sinks, and the
     Belt of Venus over it; a sun still up gives only the faint rose of the antitwilight arch. */
  float ga = exp(-pow((PI - da) / 1.75, 2.0)) * k;
  float es = max(-alt, 0.0) * 1.15 + .3, below = smoothstep(1.0, -2.0, alt);
  float belt = smoothstep(es - .5, es + 2.0, ed) * (1.0 - smoothstep(es + 6.0, es + 16.0, ed));
  float shad = (1.0 - smoothstep(es - 1.0, es + 1.0, ed)) * below;
  vec3 rose = vec3(.36, .2, .22) * mix(1.0, .55, set), eshad = vec3(.075, .09, .15) * mix(1.0, .5, set);
  s = toward(s, rose, ga * belt * mix(.5, .85, below) * (1.0 - up * .7));
  s = toward(s, eshad, ga * shad * .9);
  /* Between the fan and the shadow the low sky is a dusty peach going lilac. */
  float side = (1.0 - g * band) * (1.0 - ga * max(belt, shad)) * (1.0 - smoothstep(8.0, 30.0, ed));
  s = toward(s, mix(mix(vec3(.36, .23, .18), vec3(.22, .2, .24), smoothstep(2.0, 16.0, ed)), vec3(.2, .15, .2), set), side * k * .65 * (1.0 - up * .6));
  /* Overhead the dusk sky deepens to blue (ozone takes the orange out of light that has come far). */
  float hi = smoothstep(9.0, 45.0, ed) * (1.0 - g * band);
  s = toward(s, mix(vec3(.11, .12, .16), vec3(.042, .052, .088), smoothstep(12.0, 60.0, ed)) * mix(1.3, .7, set), hi * k * .8);
  return s;
}

/* The sky from the scattering table, carrying the weather's own colour as a ratio by height. */
vec3 skyPhys(vec2 p, float v){
  /* The pane is wider per degree across than up, so the glow round the sun is narrowed across to read round; at dusk
     the glow is a horizon-wide fan and is left wide. */
  float da = mod(azOf(p.x) - uSunDir.x + PI, TAU) - PI;
  float q = mix(clamp(1.25 / max(cos(uSunDir.y), .3), 1.0, 3.5), 1.0, 1.0 - smoothstep(4.0, 14.0, degrees(uSunDir.y)));
  vec3 s = skyLut(uSunDir.x + sign(da) * PI * (1.0 - pow(1.0 - abs(da) / PI, q)), elevOf(v));
  s = duskSky(s, azOf(p.x), elevOf(v));
  vec3 tint = mix(uTintH, uTintM, smoothstep(.0, .45, v));
  tint = mix(tint, uTintZ, smoothstep(.45, 1.0, v));
  s *= tint;
  return mix(s, vec3(luma(s)), smoothstep(.2, .8, uWx.x) * .7);
}
/* The horizon's colour toward x: what distant land and cloud fade into. */
vec3 hazeAt(float x){
  vec3 d = skyLut(azOf(x), .015) * uTintH;
  /* Under cloud the distance fades into the cloud's own grey light, not the clear sky's glare. */
  d = mix(d, vec3(luma(uSkyAmb)) * vec3(.92, .96, 1.04) * .8 * (1.0 - .45 * uPrecip.z - .3 * uWx.y), smoothstep(.35, .9, uWx.x));
  return mix(d, uHor * .8, uSunDir.w);
}
/* The Milky Way from a picture laid along the band's centre line, faded at its edges into the dark. */
vec3 milky(vec2 sky){
  float dy = galaxyDy(sky);
  if (abs(dy) > 1.8) return vec3(0);
  vec2 uv = vec2(sky.x / 360.0 * 1.6, .5 - dy / 3.6);
  vec3 c = toLin(textureGrad(uMilky, uv, vec2(3.0 / (uSize.x * uDpr), 0.0), vec2(0.0, 2.5 / (.54 * (uView.x - uView.y) * uDpr))).rgb);
  c = mix(vec3(luma(c)), c, .55);
  return c * (1.0 - smoothstep(1.1, 1.8, abs(dy))) * .5;
}

/* Clouds: a density picture seen from above, laid on a layer of the curved sky (low cumulus at 1.6 km, a high thin
   layer at 6.5 km), so it shrinks and crowds toward the horizon as real cloud does. Two copies at different scales
   and turns break the repeat; cover moves from scattered heaps to a deck. Lit from the picture's own shape: density
   toward the sun shades it (Beer), thin edges catch light (powder), forward scattering silvers it round the sun. */
vec2 gCx = vec2(0), gCy = vec2(0);
/* One lookup of the cloud picture; a broad noise, not a second lookup, breaks up its repeats. The noise is so broad
   that the nearby lookups of one pixel share it (gNz), taken once. */
float gNz = 0.0;
bool gNzOn = false;
float cloudField(vec2 q, float deck, int layer){
  /* An explicit level, not gradients: one lookup level per pixel is all a soft cloud needs, and it is cheaper. */
  float lod = log2(max(max(length(gCx), length(gCy)) * float(textureSize(uCloudTex, 0).x), 1.0)) - 1.0;
  vec4 a = textureLod(uCloudTex, q, lod);
  float n = gNzOn ? gNz : gn(q * 1.7 + vec2(.31, .67));
  if (layer == 1) return mix(a.g, a.b, .45) + n * .14;
  return mix(a.r + n * .16, a.g + n * .14, deck);
}
struct CloudHit { vec2 w; float dist; float dens; float tile; float th; float deck; };
CloudHit cloudHit(vec2 p, float v, int layer){
  CloudHit h; h.dens = 0.0;
  float e = elevOf(v);
  h.dist = 0.0;
  float cov = uWx.x, hk = layer == 0 ? 1.6 : 6.5, R = 6371.0;
  float se = sin(max(e, .002));
  h.dist = (sqrt(R * R * se * se + 2.0 * R * hk + hk * hk) - R * se) * cos(e);
  float az = azOf(p.x) + uCam.x;
  vec2 wind = vec2(1.0, .35) * uT * (.006 + .03 * uWx.w) * (layer == 0 ? 1.0 : 1.7);
  h.w = vec2(sin(az), cos(az)) * h.dist + wind;
  h.deck = smoothstep(.5, .92, cov);
  h.tile = layer == 0 ? 7.0 : 26.0;
  float cover = layer == 0 ? cov * 1.02 : cov * .5;
  h.th = 1.0 - cover;
  h.dens = e <= .002 ? 0.0 : smoothstep(h.th - .06, h.th + .3, cloudField(h.w / h.tile, h.deck, layer));
  return h;
}
float cloudAlpha(float dens, float e, int layer){
  float tau = dens * (layer == 0 ? 2.4 : .6) / pow(max(sin(e), .05), .5);
  return 1.0 - exp(-tau);
}
/* The cloud picture's gradient at this pixel, for every lookup of this layer: taken once, while all pixels run. */
void cloudGrad(vec2 p, float v, int layer){
  float e = elevOf(v), hk = layer == 0 ? 1.6 : 6.5, R = 6371.0, se = sin(max(e, .002));
  float dist = (sqrt(R * R * se * se + 2.0 * R * hk + hk * hk) - R * se) * cos(e), az = azOf(p.x) + uCam.x;
  vec2 q = vec2(sin(az), cos(az)) * dist / (layer == 0 ? 7.0 : 26.0);
  gCx = dFdx(q); gCy = dFdy(q);
}
vec4 cloudReal(vec2 p, float v, int layer){
  cloudGrad(p, v, layer);
  CloudHit h = cloudHit(p, v, layer);
  if (h.dens <= 0.0) return vec4(0);
  float e = elevOf(v), az = azOf(p.x), H = uSize.y;
  /* Near the zenith every azimuth meets one point of the layer: fade it there, or it smears into a band. */
  float a = cloudAlpha(h.dens, e, layer) * (1.0 - smoothstep(1.05, 1.4, e));
  /* Sun: shade from the cloud between this point and the sun, along a path that lengthens as the sun sinks. */
  vec2 sd = vec2(sin(uSunDir.x + uCam.x), cos(uSunDir.x + uCam.x));
  float s1 = uSunDir.y > .35 ? h.dens * .8 : smoothstep(h.th - .06, h.th + .3, cloudField((h.w + sd * .6) / h.tile, h.deck, layer));
  float s2 = s1;
  float path = 1.0 / max(sin(max(uSunDir.y, 0.0)) + .1, .18);
  float Ts = exp(-(h.dens * .8 + s1 * 1.0 + s2 * .6) * (layer == 0 ? 1.3 : .35) * pow(path, .6) * (1.0 + 1.5 * h.deck));
  float powder = 1.0 - exp(-h.dens * 3.0);
  float cosT = dot(dirOf(az, e), dirOf(uSunDir.x, uSunDir.y));
  float phase = (.7 * hg(cosT, .62) + .3 * hg(cosT, -.2)) * 4.0 * PI;
  vec3 sunC = uSunL * Ts * mix(1.0, powder, .55) * phase * .55 * smoothstep(-.06, .02, uSunDir.y);
  /* Sky light from above and around; a thick deck's base sits in its own shade. */
  vec3 amb = uSkyAmb * (1.15 - .55 * h.dens * (.4 + .6 * h.deck)) * (1.0 - .2 * h.deck);
  /* Moonlight, the same way, toward the brightest moon. */
  vec3 moonC = vec3(0);
  if (uMoonD.z > 0.0){
    vec2 md = vec2(sin(uMoonD.x + uCam.x), cos(uMoonD.x + uCam.x));
    float m1 = smoothstep(h.th - .06, h.th + .3, cloudField((h.w + md * .5) / h.tile, h.deck, layer));
    float cm = dot(dirOf(az, e), dirOf(uMoonD.x, uMoonD.y));
    moonC = uMoonL * exp(-(h.dens * .7 + m1 * 1.2) * 1.4) * (.7 * hg(cm, .6) + .3 * hg(cm, -.2)) * 4.0 * PI * .9;
  }
  vec3 day = sunC + amb;
  /* By night the procedural cloud colours stand in for the faint sky light, shaded by the same density. */
  vec3 night = mix(uCShade, uCLit, .35 * (1.0 - h.dens)) * .55 + moonC;
  vec3 c = mix(day, night, uSunDir.w);
  float storm = uPrecip.z * .6 + uWx.y * .35;
  c *= 1.0 - storm * (.3 + .5 * h.dens);
  if (uMagic.x > 0.0){ vec2 rq = (p - vec2(uSize.x * .5, uView.y + (uView.x - uView.y) * .42)) / vec2(H * 1.1, H * .8); c += uMagicC0 * uMagic.x * exp(-dot(rq, rq) * 1.5) * .22 * (1.0 - h.dens * .4); }
  /* Far cloud fades into the horizon's haze. */
  c = mix(c, hazeAt(p.x), (1.0 - exp(-h.dist / (layer == 0 ? 75.0 : 140.0))) * .85);
  return vec4(c, a);
}
/* The low cloud: the picture laid on a layer 1.3 km up, read twice along the ray, at the layer's base and higher up,
   so a nearer cloud shows its side over the one behind (a parallax of its thickness, without stepping in slices).
   Lit from its own shape: where the cloud thins toward the sun it faces the sun; what lies toward the sun shades it,
   more as the sun sinks; thin edges near the sun silver. */
/* How far out over the ground a ray at elevation e meets the layer at height hk (km), on the curved Earth. */
float distTo(float e, float hk){ float R = 6371.0, se = sin(max(e, .002)); return (sqrt(R * R * se * se + 2.0 * R * hk + hk * hk) - R * se) * cos(e); }
vec4 cloudLow(vec2 p, float v){
  float e = elevOf(v), az = azOf(p.x), H = uSize.y;
  float cov = uWx.x, deck = smoothstep(.5, .92, cov), tile = 12.0, th = 1.0 - min(cov * 1.8, 1.02);
  if (cov < .03 || e <= .002) return vec4(0);
  float hb = 1.3, T = mix(1.2, .45, deck);
  vec2 dir = vec2(sin(az + uCam.x), cos(az + uCam.x)), wind = vec2(1.0, .35) * uT * (.006 + .03 * uWx.w);
  float d0 = distTo(e, hb), d1 = distTo(e, hb + T * .55);
  vec2 q0 = dir * d0 / tile;
  gCx = dFdx(q0) * 1.6; gCy = dFdy(q0) * 1.6;
  gNz = gn((dir * d0 + wind) / tile * 1.7 + vec2(.31, .67)); gNzOn = true;
  float a0 = cloudField((dir * d0 + wind) / tile, deck, 0);
  float sc1 = d1 / d0; gCx *= sc1; gCy *= sc1;
  /* A full deck shows no parallax worth a second lookup. */
  float a1 = deck > .9 ? a0 + .08 : cloudField((dir * d1 + wind) / tile, deck, 0);
  gCx /= sc1; gCy /= sc1;
  /* The upper sample thickens a cloud only where it is denser than the base: added in part, so a cloud does not
     show as two flat sheets. */
  float raw = a0 + .45 * max(a1 - .05 - a0, 0.0), fh = clamp((a1 - .05 - a0) * 5.0 + .2, 0.0, 1.0);
  float dens = e <= .002 ? 0.0 : smoothstep(th - .14, th + .4, raw);
  if (dens <= .002){ gNzOn = false; return vec4(0); }
  vec2 wh = dir * mix(d0, d1, fh) + wind;
  float a = cloudAlpha(dens, e, 0) * (1.0 - smoothstep(1.05, 1.4, e) * (1.0 - deck));
  float salt = uSunDir.y, ss = max(sin(salt), .1);
  vec2 sd = vec2(sin(uSunDir.x + uCam.x), cos(uSunDir.x + uCam.x));
  /* The lookup toward the sun matters for a low sun's lit edges; a high sun lights the tops, which the upper
     parallax sample already describes. */
  float rs = deck > .9 ? raw : salt > .35 ? mix(raw, a1, .7) : cloudField((wh + sd * .5) / tile, deck, 0), ds = smoothstep(th - .14, th + .4, rs);
  float lit = clamp(.5 + (raw - rs) * 3.5 + fh * .25, 0.0, 1.0);
  /* Light reaching a base has crossed the cloud above it: thick middles go grey, thin edges stay bright. */
  float Ts = exp(-(dens * 1.6 * (1.0 - .5 * fh) + ds * .9) * (1.0 + 1.6 * deck) * (.5 + .45 / ss));
  float edge = 1.0 - smoothstep(.0, .6, dens);
  float cosT = dot(dirOf(az, e), dirOf(uSunDir.x, salt));
  float phase = mix(1.0, (.7 * hg(cosT, .6) + .3 * hg(cosT, -.2)) * 4.0 * PI, .3 + .7 * edge);
  vec3 sunC = uSunL * mix(.12, 1.0, lit) * Ts * phase * .6 * smoothstep(-.06, .02, salt);
  vec3 amb = uSkyAmb * (.5 + .35 * fh + .35 * edge) * (1.0 - .35 * deck);
  vec3 moonC = vec3(0);
  if (uMoonD.z > 0.0){
    vec2 md = vec2(sin(uMoonD.x + uCam.x), cos(uMoonD.x + uCam.x));
    float rm = deck > .9 ? raw : cloudField((wh + md * .45) / tile, deck, 0);
    float cm = dot(dirOf(az, e), dirOf(uMoonD.x, uMoonD.y));
    moonC = uMoonL * mix(.15, 1.0, clamp(.5 + (raw - rm) * 3.5, 0.0, 1.0)) * mix(.8, min((.7 * hg(cm, .45) + .3 * hg(cm, -.2)) * 4.0 * PI, 3.0), edge * .6);
  }
  vec3 night = mix(uCShade, uCLit, .2 + .4 * lit * (1.0 - deck)) * .55 + moonC;
  vec3 c = mix(sunC + amb, night, uSunDir.w);
  float storm = uPrecip.z * .6 + uWx.y * .35;
  c *= 1.0 - storm * (.35 + .45 * (1.0 - lit));
  if (uMagic.x > 0.0){ vec2 rq = (p - vec2(uSize.x * .5, uView.y + (uView.x - uView.y) * .42)) / vec2(H * 1.1, H * .8); c += uMagicC0 * uMagic.x * exp(-dot(rq, rq) * 1.5) * .22 * (1.0 - dens * .4); }
  c = mix(c, hazeAt(p.x), (1.0 - exp(-d0 / 70.0)) * .85);
  gNzOn = false;
  return vec4(c, a);
}
/* Shafts of sunlight through the gaps in the low cloud: how much of the way to the sun is open. */
float shafts(vec2 p){
  /* Rays fan from the sun: streaks by angle round it. The caller gates them by broken cover; sampling the cloud
     along each ray cost more than the whole sky. */
  vec2 dv = uSun.xy - p;
  float ang = atan(dv.y, dv.x);
  float st = .45 + .6 * gn(vec2(ang * 4.5, uT * .02)) + .3 * gn(vec2(ang * 12.0 + 4.0, uT * .03));
  return clamp(st, 0.0, 1.3);
}

/* Land from pictures: two copies, the nearer laid over the farther; lit by the sun (through the air), the sky and
   the moon, then hazed by its distance through the same air the sky is made of. */
vec3 gHill[4];
vec4 landReal(int i, vec2 p, float top, float ground){
  /* Nothing of a layer stands above its ridge line (the table holds both copies' tops). */
  if (p.y < top - 1.5) return vec4(0);
  vec4 A = uLandA[i], B = uLandB[i], K = uLandK[i];
  /* Texture gradients are given, not taken: a pixel may have left early while its neighbours sample. */
  vec2 ua = vec2(p.x * A.x + A.y, p.y * A.z + A.w), ub = vec2(p.x * B.x + B.y, p.y * B.z + B.w);
  /* Lookup levels from the layer's own scale (texels per pixel), not gradients: cheaper, and safe after early exits. */
  vec2 tsz = vec2(textureSize(uLandTex, 0));
  float la = log2(max(max(abs(A.x) * tsz.x, A.z * tsz.y) / uDpr, 1.0)), lb = log2(max(max(abs(B.x) * tsz.x, B.z * tsz.y) / uDpr, 1.0));
  float ma = pickC(textureLod(uLandM, ua, la), K.x), mb = pickC(textureLod(uLandM, ub, lb), K.x);
  /* A layer placed once shows each picture only over its own span: no repeat beside it. */
  vec4 O = uLandO[i];
  if (O.y > 0.0){ ma *= step(O.x, ua.x) * step(ua.x, O.y); mb *= step(O.z, ub.x) * step(ub.x, O.w); }
  if (K.w > .5){
    float clr = landAt(i, p.x, 2) / uSize.y, above = smoothstep(ground + .5, ground - 1.5, p.y);
    float cut = smoothstep(.35, .55, clr) * above;
    ma *= 1.0 - cut; mb *= 1.0 - cut;
  }
  /* An eruption's cone stands out of the far range: dark rock, nearer than the range, so less air hazes it. */
  float cw = 0.0;
  if (i == 0 && uMagic2.x > 0.0){
    cw = 1.0 - smoothstep(uSize.y * .45, uSize.y * .7, abs(p.x - uSize.x * .7));
    ma = max(ma, smoothstep(-.8, .8, p.y - top) * cw);
    cw *= uMagic2.x;
  }
  float cov = ma + mb * (1.0 - ma);
  if (cov <= .002) return vec4(0);
  float wa = ma / cov;
  float da = pickC(textureLod(uLandTex, ua, la), K.x), db = pickC(textureLod(uLandTex, ub, lb), K.x);
  float det = mix(db, da, wa), km = K.y * mix(1.7, 1.0, wa);
  /* The picture's grey is relief: its light and shade, around the layer's own mean. */
  float sh = K.w > .5 ? .5 + .7 * smoothstep(.0, .45, det) : clamp(pow(det, 1.9) * 4.0, .08, 2.8);
  /* A marsh picture's bright patches are its own water: the open water is drawn as water, so they stay dull. */
  if (uLand2.x > 4.5) sh = min(sh, .9);
  vec3 alb = mix(uLandAlb[i], vec3(.2, .18, .17), cw * .85);
  km *= 1.0 - .85 * cw;
  float salt = uSunDir.y, lit = smoothstep(-.03, .05, salt) * (.3 + .7 * sin(clamp(salt + .2, 0.0, 1.57)));
  /* A low sun reaches only the ridge tops; the slopes below lie in the shadow of the ranges in front. */
  lit *= mix(.12 + .8 * exp(-max(p.y - top, 0.0) / (uSize.y * .035)), 1.0, smoothstep(.04, .22, salt));
  /* The faces we see point back at us: a sun behind the land leaves them in their own shade (a silhouette with a lit
     rim), a sun behind the viewer lights them full. */
  float dAz = uSunDir.x - azOf(p.x);
  float face = clamp(-cos(dAz) * cos(salt) * .75 + sin(max(salt, 0.0)) * .55 + .35, 0.0, 1.0);
  lit *= face;
  /* Dunes: the photographs were lit from the left, so their light and shade (the picture against its own blurred
     mean) are kept when the sun stands to the left and turned over when it stands to the right; a high sun flattens
     them. So the face toward the sun is lit, the lee side lies in shade, and they swap as the sun crosses. */
  if (uLand2.x > 1.5 && uLand2.x < 2.5 && i > 0){
    float dmean = pickC(textureLod(uLandTex, wa > .5 ? ua : ub, (wa > .5 ? la : lb) + 4.0), K.x);
    float side = -sin(dAz) * cos(salt);
    float d2 = clamp(dmean + (det - dmean) * side * 2.2, 0.0, 1.0);
    sh = clamp(pow(d2, 1.9) * 4.0, .08, 2.8);
  }
  vec3 c = alb * .55 * (uSunL * lit * (.25 + .75 * sh) + uSkyAmb * (.55 + .45 * sh) * .9 + uMoonL * (.4 + .6 * sh) * .5);
  /* A low sun behind a ridge lights its edge. */
  float low = 1.0 - smoothstep(.05, .35, salt), facing = exp(-pow((p.x - uSun.x) / (uSize.x * .22), 2.0));
  c += uSunL * low * facing * exp(-max(p.y - top, 0.0) / 1.2) * .1 * (1.0 - .5 * float(i) / 3.0);
  /* By night the procedural hill colours, shaded by the picture. */
  vec3 nc = gHill[i] * (.55 + .6 * sh) * (1.0 - max(uPal.z, uPal.y) * (.25 + .15 * float(i)));
  c = mix(c, nc, uSunDir.w);
  /* Aerial perspective: Rayleigh's blue loss and the haze's grey, more in fog. */
  /* Air between the viewer and the land: Rayleigh (blue goes first, so the near distance turns blue) and a grey haze;
     a hazy day's visibility is a few tens of km, so the far range is pale and low in contrast. */
  vec3 ext = vec3(.0058, .0136, .0331) * 1.3 + (.02 + uWx.z * .9 + uWx.x * .02) * vec3(1.0);
  vec3 Tr = exp(-ext * km);
  vec3 hz = hazeAt(p.x);
  hz = mix(vec3(luma(hz)), hz, .85);
  /* Toward a low sun the horizon is a glare; the short air in front of the land carries only a little of it. */
  hz /= 1.0 + max(luma(hz) - .35, 0.0) * 3.0;
  /* A low sun's glare is mostly in the sky beyond the land: the air in front carries less of it, so ridges stay dark. */
  float lowSun = (1.0 - smoothstep(.04, .3, uSunDir.y)) * (1.0 - uSunDir.w);
  hz *= mix(1.0, mix(.6, .3, smoothstep(.3, 1.0, cos(dAz))), lowSun);
  /* Dusk air in front of the land is a grey-violet veil; the gold belongs to the sky band behind, not the slopes. */
  hz = mix(hz, vec3(luma(hz)) * vec3(.82, .86, 1.0), lowSun * .6);
  /* Open water in a marsh or on a shore: the bright parts of the picture are pools that mirror the sky. */
  if ((uLand2.x > 4.5 && i == 1) || (uLand2.x > .5 && uLand2.x < 1.5 && i == 2)){
    float wt = smoothstep(.62, .85, det);
    c = mix(c, hazeAt(p.x) * mix(mix(.8, .55, smoothstep(.2, .6, uSunDir.y)), .6, uSunDir.w) + uSunL * .02, wt);
  }
  c = c * Tr + hz * (1.0 - Tr);
  /* Lava down the cone's flanks, in runnels that spread from the crater; they show by night and smoulder by day. */
  if (cw > 0.0){
    float cy = hillAt(0, uSize.x * .7), dy = p.y - cy;
    float wob = (n1(dy * .12 + 4.0) - .5) * uSize.y * .025 * smoothstep(0.0, uSize.y * .05, dy);
    float r = (p.x - uSize.x * .7 + wob) / (dy + uSize.y * .02);
    float run = pow(max(sin(r * 7.0 + 1.3 + 2.0 * n1(r * 3.0)), 0.0), 8.0) * exp(-max(dy, 0.0) / (uSize.y * (.02 + .035 * n1(r * 5.0 + 2.0))));
    run *= .75 + .25 * sin(uT * .8 + r * 4.0);
    c += uMagicC2 * run * cw * (.15 + .85 * uMagic2.y) * .9;
  }
  /* A town's windows at night: a few warm lights in the dark of its walls, never on its skyline. */
  if (K.z > .5 && uSunDir.w > 0.0){
    vec2 cell = floor(ua * vec2(2048.0 / 5.0, 320.0 / 6.0)), f = fract(ua * vec2(2048.0 / 5.0, 320.0 / 6.0));
    float hw = h2(cell + 7.0), lit = step(.965, hw) * step(det, .4) * smoothstep(top + 4.0, top + 12.0, p.y) * step(.4, n1(ua.x * 60.0));
    float win = lit * smoothstep(.5, .2, abs(f.x - .5)) * smoothstep(.5, .25, abs(f.y - .5));
    c += vec3(1.0, .62, .28) * win * (.5 + .5 * h2(cell + 3.0)) * uSunDir.w * .9 * ma;
  }
  return vec4(c, cov);
}

/* ── The fantasy weathers, painted from masks ── */
/* A rift: a torn crack of light. The sky round it is pulled darker first, so its core reads against black and not
   against its own glow; the tear breathes and its edge crawls. */
vec3 riftOver(vec3 col, vec2 p){
  float k = uMagic.x;
  if (k <= 0.0 || uReady2.x < .5) return col;
  float H = uSize.y;
  vec2 c = vec2(uSize.x * .5, uView.y + (uView.x - uView.y) * .42);
  float hgt = H * .82;
  vec2 q = (p - c) / vec2(hgt * .667, hgt);
  float ang = .2; q = mat2(cos(ang), -sin(ang), sin(ang), cos(ang)) * q;
  float hl = length(q * vec2(2.4, 1.0));
  col *= 1.0 - .7 * exp(-hl * 2.6) * k;
  q += .01 * vec2(gn(q * 7.0 + vec2(uT * .25, 0.0)), gn(q * 7.0 + vec2(9.0, -uT * .2)));
  vec2 uv = q + .5;
  if (uv.x < 0.0 || uv.y < 0.0 || uv.x > 1.0 || uv.y > 1.0) return col;
  float g = 1.0 / (hgt * uDpr);
  float m = fxRift(uv, vec2(g * 1.5, 0.0), vec2(0.0, g));
  float breathe = .88 + .12 * sin(uT * .9) + .05 * gn(vec2(uT * .7, 3.0));
  vec3 core = mix(uMagicC0 * 1.1, mix(uMagicC0, vec3(.9, .84, 1.0), .55) * 1.7, smoothstep(.6, .97, m));
  col = mix(col, col * .25, smoothstep(.02, .2, m) * k * .6);
  col += core * pow(m, 1.7) * k * breathe;
  col += uMagicC0 * exp(-hl * 1.6) * .05 * k;
  return col;
}
/* Flames from a picture standing on a ridge: their base on its line, licking up through a warp that rises with
   time, in patches along it. */
float flames(vec2 p, float top, float hgt, float seed, float patchK){
  hgt *= .55 + .9 * n1(p.x / (uSize.y * .35) + seed * 7.0);
  float yy = (top + 1.0 - p.y) / hgt;
  if (yy < -.1 || yy > 1.15) return 0.0;
  float warp = gn(vec2(p.x / hgt * 1.3 + seed, yy * 2.5 - uT * 2.1)) + .5 * gn(vec2(p.x / hgt * 3.1, yy * 5.0 - uT * 3.3));
  vec2 uv = vec2(p.x / (hgt * 11.0) + seed + .01 * warp, .985 - yy * .55 + .05 * warp * yy);
  vec2 gx = vec2(1.0 / (hgt * 11.0 * uDpr), 0.0), gy = vec2(0.0, .55 / (hgt * uDpr));
  float f = textureGrad(uFxTex, uv, gx, gy).r;
  float f2 = textureGrad(uFxTex, vec2(uv.x * 1.6 + .37, .985 - yy * .55 * 1.25 + .04 * warp), gx * 1.6, gy * 1.25).r;
  float patchv = smoothstep(.12, .4, gn(vec2(p.x / (uSize.y * .9) + seed * 3.0, uT * .04 + seed)) + .5 * gn(vec2(p.x / (uSize.y * .25), seed)) + patchK);
  return max(f, f2 * .8) * patchv * smoothstep(-.1, .05, yy);
}
/* A flame's colour from its strength: the base hue dark and deep where it is thin, brightening toward its own hue,
   with a pale core only where it is densest. */
vec3 fireCol(vec3 base, float f){
  vec3 deep = base * base * 1.2;
  return mix(deep, base, smoothstep(.1, .6, f)) * f + mix(base, vec3(1.0, .9, .7), .45) * pow(f, 8.0) * .6;
}
/* Embers on the wind: short streaks blurred by their own speed, hot at the head, flickering. */
float embers(vec2 p, float cell, float speed, float seed){
  vec2 dir = normalize(vec2(1.0, -.32));
  vec2 q = vec2(dot(p, dir), dot(p, vec2(-dir.y, dir.x)));
  float lane = floor(q.y / cell);
  float hc = h1(lane * 1.37 + seed);
  if (hc > .45) return 0.0;
  float y0 = (lane + .3 + .4 * h1(lane + seed * 3.1)) * cell;
  float dy = abs(q.y - y0 - sin(q.x * .02 + lane) * cell * .2);
  float len = cell * (.6 + .8 * h1(lane * 2.1 + seed));
  float per = len * (6.0 + 9.0 * h1(lane * 3.7 + seed));
  float x = q.x - uT * speed * (.7 + .6 * hc) - hc * 977.0;
  float ph = mod(x, per) / len;
  if (ph > 1.0) return 0.0;
  float fl = .55 + .45 * sin(uT * (9.0 + 7.0 * hc) + lane);
  return exp(-dy * dy / .35) * pow(ph, 2.2) * fl;
}
/* A wall of smoke from a picture, lit from below by the fire, rolling slowly with the wind. */
vec4 smokeWall(vec2 p, float base){
  float H = uSize.y, yy = (base - p.y) / (H * .8);
  if (yy < -.05 || yy > 1.0) return vec4(0);
  vec2 uv = vec2(p.x / (H * 3.2) - uT * .004, .99 - yy * .9 + .02 * gn(vec2(p.x / H * 2.0, uT * .05)));
  vec2 gx = vec2(1.0 / (H * 3.2 * uDpr), 0.0), gy = vec2(0.0, .9 / (H * .95 * uDpr));
  float m = textureGrad(uFxTex, uv, gx, gy).g, m2 = textureGrad(uFxTex, vec2(uv.x * .63 + .41, uv.y), gx * .63, gy).g;
  m = max(m, m2 * .85);
  float a = smoothstep(.04, .35, m) * smoothstep(-.05, .08, yy);
  float low = pow(max(1.0 - yy, 0.0), 3.5);
  vec3 ash = vec3(.05, .045, .042) * (uSkyAmb * 2.0 + .02) + uCShade * .12;
  vec3 c = (ash * (.5 + .8 * m) + uMagicC2 * low * (.25 + .75 * m) * .9) * (.4 + .8 * m);
  return vec4(c, a * mix(.88, .6, yy));
}
/* An eruption: an ash column from a picture over the crater, lit by day from the sun's side and grey from the sky,
   by night from below by the crater; the crater glows on the cone's lip. */
vec4 plume(vec2 p, float k){
  float H = uSize.y, cx = uSize.x * .7, cy = hillAt(0, cx) + 1.0;
  float hgt = H * 1.5, bx = .28;
  /* The picture's column foot sits on the crater; the column rises off the top of the pane. */
  vec2 q = vec2((p.x - cx) / (hgt * 1.1) + bx, .92 + (p.y - cy) / hgt);
  q.x += .012 * gn(vec2(q.y * 6.0 - uT * .15, 1.0)) * (1.0 - q.y);
  if (q.x < 0.0 || q.x > 1.0 || q.y < 0.0 || q.y > .93) return vec4(0);
  vec2 uv = q;
  float g = 1.0 / (hgt * uDpr);
  float m = fxPlume(uv, vec2(g * 1.5, 0.0), vec2(0.0, g));
  float a = smoothstep(.05, .3, m);
  float night = uMagic2.y;
  vec3 ash = vec3(.06, .055, .05) * (uSkyAmb * 2.0 + uSunL * (.2 + .8 * m)) * (.3 + .9 * m);
  vec3 glowN = uMagicC2 * pow(q.y / .92, 6.0) * (.4 + .6 * m) * 1.1;
  vec3 c = mix(ash, uCShade * .3 * (.4 + m), night) + glowN * (.04 + .96 * night);
  return vec4(c, a * k);
}
/* The realistic sky's grade: lower exposure, colour pulled toward steel in the shade, a filmic shoulder, and nothing
   crushed to black. */
vec3 gradeLook(vec3 c){
  c *= uGradeR.y;
  float L = luma(c);
  c = mix(vec3(L), c, uGradeR.x * mix(1.0, .8, uSunDir.w));
  float sh = 1.0 - smoothstep(.0, .25, L);
  vec3 steel = vec3(.88, .96, 1.1);
  c *= mix(vec3(1.0), steel, uGradeR.z * sh);
  c = aces(c * 1.25);
  return c + vec3(.0025, .003, .0045) * (1.0 - c);
}

//@include real

void main(){
  vec2 p = px();
  float W = uSize.x, H = uSize.y, sc = uView.z;
  float dark = uPal.z;
  bool LK = lookOn();
  float v = skyV(p);
  vec3 air = skyAir(p);
  /* Realistic sky: the scattering table's sky by day, the procedural night sky as the sun goes down past the blue hour. */
  if (LK) air = mix(skyPhys(p, v), air * .85, uSunDir.w);
  vec3 col = air;
  /* The far sky: galaxy, stars, auroras, comets, sun, corona. */
  if (v > -.02){
    vec2 sky = vec2(((p.x / W) - .5) * 270.0 + uStars.y, v);
    float pxDeg = W / 270.0, pxRow = uView.x - uView.y;
    float sv = uStars.x * (1.0 - smoothstep(.3, .85, uWx.x));
    if (sv > 0.0){
      if (LK && uReady.w > .5) col += milky(sky) * uStars.z * sv * .16 + galaxyStars(sky, pxDeg, pxRow, 1.0 - v) * uStars.z * sv * .4;
      else {
        col += galaxy(sky, pxRow) * uStars.z * sv * .05;
        col += galaxyStars(sky, pxDeg, pxRow, 1.0 - v) * uStars.z * sv;
      }
      col += starField(sky, pxDeg, pxRow, 1.0 - v) * sv * .85;
    }
    vec3 pa0, pa1;
    vec4 au0 = aurora(0, p, sky, pa0), au1 = aurora(1, p, sky, pa1);
    float through = 1.0 - uWx.x * .85;
    col += (au0.rgb + au1.rgb) * through;
    col = mix(col, pa0, clamp(au0.a, 0.0, 1.0) * through);
    col = mix(col, pa1, clamp(au1.a, 0.0, 1.0) * through);
    col += (comet(0, p, sc) + comet(1, p, sc)) * (1.0 - uWx.x * .9);
  }
  col += corona(p);
  col = mix(col, col * .1, sunVoid(p));
  col = mix(col, col * .15, sunFace(p));
  /* The grade would bleach a low sun white; its disc is held down so it keeps the orange of the long air. */
  {
    vec3 sdc = sunDisc(p, .45 + uWx.z * 1.2);
    /* In the realistic sky the disc takes the hue of the sunlight that reaches the ground (the air's transmittance), and a low
       sun is held down so the grade does not bleach it. */
    if (lookOn()){
      float lowS = 1.0 - smoothstep(1.0, 16.0, uSun.w);
      vec3 hueS = uSunL / max(luma(uSunL), 1e-4);
      sdc = mix(sdc, luma(sdc) * hueS, lowS) * mix(1.0, .3, lowS);
      if (sunPlain()) sdc = sunCoreReal(p);
    }
    col += sdc;
  }
  col = moonsOver(col, air, p, mix(1.0, .72, dark), .95 + .25 * dark, .9 + .6 * dark);
  col = fxOver(col);
  if (LK) col = riftOver(col, p);
  col += meteors(p) * (1.0 - uWx.x * .9);
  /* Clouds, far then near. */
  float cov = uWx.x;
  if (dark > .2){
    for (int i = 0; i < 4; i++){
      vec4 K = uMoonK[i];
      float s = K.x > 0.0 ? K.y * (1.0 - .9 * K.z) * smoothstep(.2, .7, dark) : 0.0;
      if (s > gMoonL.z){ gMoonL = vec3(uMoon[i].xy, s); gMoonC = uMoonC[i]; }
    }
  }
  bool LC = LK && uReady.y > .5;
  /* Sky the land hides entirely needs no cloud: below a layer's solid ground, nothing of the sky shows. */
  int first = 0;
  bool hid = false;
  if (LK && uReady.x > .5){
    for (int j = 3; j >= 0; j--){ if (p.y > hillBase(j, p.x) + 2.0){ first = j; hid = true; break; } }
  }
  vec4 c1;
  if (LC){
    /* The high layer first, then the low cloud in front of it; a full deck hides the high layer. */
    float hk = smoothstep(.15, .4, cov) * (1.0 - smoothstep(.62, .8, cov));
    if (uSideReady > .5){
      float ca = 0.0;
      if (!hid) col = cloudStrips(col, p, v, ca);
      c1 = vec4(col, ca);
    } else {
      vec4 hi = hk > 0.0 && !hid ? cloudReal(p, v, 1) : vec4(0);
      col = mix(col, hi.rgb, hi.a * hk);
      c1 = hid ? vec4(0) : cloudLow(p, v);
    }
  } else c1 = cloud(p, 1.1, .006, .1, .75, .38 + cov * .62, 3.0, .32 + cov * .5);
  col = mix(col, c1.rgb, c1.a);
  if (LK && sunPlain()) col += sunGlareReal(p, c1.a);
  /* Lightning lights the cloud from inside, close round the strike only: a large area never flashes. */
  if (uFlash.z > 0.0){
    vec2 fq = (p - uFlash.xy) / vec2(W * .07, H * .2);
    float fl = exp(-dot(fq, fq));
    col += vec3(.8, .84, 1.0) * uFlash.z * fl * (.05 + .34 * c1.a);
    /* A strike also lights the whole cloud deck from inside, so a storm is seen at night, not only heard. */
    vec2 fw = (p - uFlash.xy) / vec2(W * .45, H * .7);
    col += vec3(.7, .74, 1.0) * uFlash.z * (exp(-dot(fw, fw)) * (.02 + .3 * c1.a * c1.a) + .015 * c1.a);
  }
  vec4 c2 = LC ? vec4(0) : cloud(p, .62, .011, .28, 1.05, .28 + cov * .72, 11.0, .26 + cov * .5);
  col = mix(col, c2.rgb, c2.a * (.35 + .65 * cov) * (1.0 - .07 * cov));
  /* Shafts of light through broken cloud: for holy light, and for a low sun behind a broken deck. */
  if (LC && v > -.05){
    float rk = max(uMagic.y, (1.0 - smoothstep(.1, .45, uSunDir.y)) * smoothstep(.2, .45, cov) * (1.0 - smoothstep(.75, .95, cov)) * .6 * (uSideReady > .5 ? smoothstep(.45, .6, cov) : 1.0)) * smoothstep(-.05, .03, uSunDir.y);
    if (rk > .01){
      float dsun = length((p - uSun.xy) / vec2(1.0, .8));
      float fall = exp(-dsun / (H * (1.2 + uMagic.y))) * smoothstep(0.0, H * .06, dsun);
      if (uSideReady > .5){
        /* Rays only where the way to the sun runs through a gap in the cloud: the deck sampled along that line. */
        if (fall > .01) col += uSunL * shaftOpen(p) * fall * rk * (.5 + .9 * uMagic.y) * vec3(1.0, .93, .8) * (1.0 - c1.a * .5);
        col += uSunL * uMagic.y * exp(-dsun / (H * .5)) * .05 * vec3(1.0, .88, .6) * (1.0 - c1.a * .5);
      } else {
        if (fall > .01) col += uSunL * max(shafts(p) - .4, 0.0) * fall * rk * (.35 + .2 * uMagic.y) * vec3(1.0, .93, .78);
        col += uSunL * uMagic.y * exp(-dsun / (H * .9)) * .12 * vec3(1.0, .86, .55);
      }
    }
  }
  /* Storm clouds at night keep a faint light of their own, and a moon behind them glows through as a
     bright patch, so their shapes show in the dark. */
  float deck = max(c1.a, c2.a) * cov;
  col += vec3(.004, .005, .008) * deck * dark;
  for (int i = 0; i < 4; i++){
    vec4 K = uMoonK[i];
    if (K.y <= 0.0 || uMoon[i].z <= 0.0) continue;
    float dm = length(p - uMoon[i].xy);
    col += uMoonC[i] * deck * K.y * (.02 * exp(-dm / (H * .35)) + .08 * exp(-dm / (uMoon[i].z * 2.5))) * (1.0 - K.z);
  }
  /* A fire on the land (an eruption's crater) lights the underside of the cloud over it. */
  if (uGlowL.z > 0.0){
    vec2 gq = (p - uGlowL.xy) / vec2(W * uGlowL.w, H * .5);
    col += uGlowC * uGlowL.z * exp(-dot(gq, gq)) * deck * .45;
  }
  col += bolt(p);
  /* Air in the sky: veils, glowing fog, haze, shafts of light, smoke, in front of the clouds and behind the hills. */
  col = airOver(col, p, v, 0.0);
  if (LK){
    /* A firestorm's wall of smoke behind the hills, lit from below; an eruption's ash column over its crater. */
    if (uMagic.w > 0.0 && uReady2.z > .5){ vec4 sw = smokeWall(p, uView.x + H * .02); col = mix(col, sw.rgb, sw.a * uMagic.w); }
    if (uMagic2.x > 0.0 && uReady2.y > .5){ vec4 pl = plume(p, uMagic2.x); col = mix(col, pl.rgb, pl.a); }
  }
  /* Hills: four layers, far to near. Each takes more of the sky's colour the farther it is, and a soft light along
     its ridge from the sun (or the moon at night). */
  vec3 fogc = uFogC;
  float fog = uWx.z;
  vec3 hc[4];
  hc[0] = uHill0; hc[1] = uHill1; hc[2] = uHill2; hc[3] = uHill3;
  gHill[0] = uHill0; gHill[1] = uHill1; gHill[2] = uHill2; gHill[3] = uHill3;
  bool LL = LK && uReady.x > .5;
  if (LL && uLand2.x > .5 && uLand2.x < 1.5 && p.y > uView.x) col = sea(p, 0.0);
  /* A swamp's open water: still, so it mirrors the sky, the far shore and the dead trees about their waterlines. */
  if (LL && uLand2.x > 4.5 && p.y > uView.x){
    col = sea(p, 1.0);
    for (int j = 0; j < 2; j++){
      float yw = uLandWl[j];
      if (p.y <= yw) continue;
      vec2 q = vec2(p.x + (gn(vec2(p.x * .05, p.y * .7 - uT * .3)) - .5) * 1.6, 2.0 * yw - p.y);
      vec4 rf = landReal(j, q, hillAt(j, p.x), hillBase(j, p.x));
      col = mix(col, rf.rgb * .72 + col * .08, rf.a * .85 * smoothstep(yw, yw + 1.0, p.y));
    }
  }
  /* Desert heat: the air over hot ground shimmers, moving the far land's edge by a fraction of a pixel or two. */
  float shim = uLand2.z > 0.0 ? uLand2.z * exp(-pow((p.y - uView.x) / (H * .06), 2.0)) * (gn(vec2(p.x * .35, p.y * .5 - uT * 5.0)) - .5) * 2.4 : 0.0;
  /* A layer wholly behind a nearer layer's solid ground is not drawn: the land is most of the frame's cost. */
  for (int i = 0; i < 4; i++){
    if (i < first) continue;
    float top = hillAt(i, p.x), ground = hillBase(i, p.x);
    float dx = aa(), depth = float(i) / 3.0;
    float slope = hillAt(i, p.x + 1.0) - top;
    float dist = (p.y - top) / sqrt(1.0 + slope * slope);
    float a = LL ? 0.0 : smoothstep(-dx * .9, dx * .9, dist);
    if (LL){
      vec4 lr = landReal(i, i < 2 ? p + vec2(0.0, shim) : p, top, ground);
      col = mix(col, lr.rgb, lr.a);
      /* Fire on the land: witchfire over the hills and the wood, a firestorm's front along the far hills. */
      if (uReady2.z > .5){
        if (uMagic.z > 0.0 && (i == 1 || i == 2)){
          float f = flames(p, top, H * (i == 1 ? .07 : .11), float(i) * 2.3, i == 1 ? .2 : -.1);
          if (uSideReady > .5) gEmis += flameLight(vec3(.25, 1.0, .75), f) * uMagic.z * (i == 1 ? .8 : 1.1);
          else col += fireCol(uMagicC1, f) * uMagic.z * (i == 1 ? 1.1 : 1.6);
          col += uMagicC1 * uMagic.z * .05 * exp(-max(top - p.y, 0.0) / (H * .2)) * step(p.y, top + 2.0);
        }
        if (uMagic.w > 0.0 && i == 1){
          float f = flames(p, top, H * .1, 5.1, .35);
          if (uSideReady > .5) gEmis += flameLight(vec3(1.0, .36, .06), f) * uMagic.w * 1.2;
          else col += fireCol(uMagicC2, f) * uMagic.w * 1.4;
        }
      }
      if (i == 0 && uMagic2.x > 0.0){
        /* The crater's glow on the cone's lip. */
        vec2 cq = (p - vec2(W * .7, top)) / vec2(H * .03, H * .016);
        col += uMagicC2 * exp(-dot(cq, cq)) * uMagic2.x * (.2 + .6 * uMagic2.y) * step(abs(p.x - W * .7), H * .05);
      }
    }
    if (a > 0.0){
      float below = clamp((p.y - top) / (H * .25), 0.0, 1.0);
      /* The far range sinks into the sky's colour and the near land darkens, more so at dusk and night, so the layers
         stand apart. */
      vec3 base = mix(mix(uHor, hc[i], .7), hc[i] * (1.0 - .3 * depth), depth);
      base *= 1.0 - max(uPal.z, uPal.y) * (.25 + .45 * depth);
      vec3 c = base * (1.0 - .32 * below);
      /* Ridge light: brighter on the side facing the sun, fading down the slope. */
      float facing = exp(-pow((p.x - uSun.x) / (W * .35), 2.0));
      float gd = (p.y - ground) / sqrt(1.0 + pow(hillBase(i, p.x + 1.0) - ground, 2.0));
      float ridge = exp(-max(i == 2 ? gd : dist, 0.0) / (1.6 + 1.2 * depth)) * (.35 + .65 * facing) * (i == 2 ? step(0.0, gd) : 1.0);
      c += uRim * ridge * (.9 - .45 * depth);
      c *= 1.0 + .05 * gn(p / H * vec2(6.0, 3.0) + float(i) * 5.0);
      col = mix(col, c, a);
    }
    /* Valley fog: pooled low in front of each layer, drifting slowly; a marsh's morning mist thins by midday. */
    float fy = clamp((p.y - (ground - H * .06)) / (H * .22), 0.0, 1.0);
    float drift = .65 + .35 * fbm(vec2(p.x / H * .8 + uT * .01 * (1.0 + float(i)) * uPrecip.w, p.y / H * 2.0 + float(i)), 3);
    float fk = ((LL ? (uLand2.x > 4.5 ? .2 * (1.0 - .65 * smoothstep(.2, .6, uSunDir.y)) : .03) : .10) + fog * 1.05) * fy * drift * (1.0 - depth * .3) * (.35 + .65 * (1.0 - dark * .4));
    col = mix(col, fogc, clamp(fk * (i < 3 ? 1.0 : .6), 0.0, .95));
    /* A funnel and low air stand between the far hills and the near ones; rain, snow and hail fall between the
       layers too, so the far drops sit behind the near hills. */
    if (i == 1){
      vec4 fu = funnel(p, H * .86);
      col = mix(col, fu.rgb, fu.a);
      col = airOver(col, p, v, 1.0);
      col = mix(col, mix(col * 1.35 + fogc * .25 + .015, uPrecipC * (.1 + .55 * (1.0 - dark)) + col * .55, uPrecipK.x), rain(p, uPrecip.x * .7, sc * .7));
      col = mix(col, vec3(.9, .93, 1.0) * (.06 + .86 * (1.0 - dark)) + uRim * .1, snow(p, uPrecip.y * .7, sc * .6) * .8);
      col = mix(col, vec3(.92, .95, 1.0) * (.1 + .84 * (1.0 - dark)), hail(p, uPrecipK.w * .7, sc * .7) * .8);
    }
  }
  /* Particles near the viewer, then near air, near rain, snow and hail, and a last veil of fog over everything when
     it is thick. */
  if (LK && sunPlain() && uSun.w > -1.0){
    /* The lens's own veil round a sun still showing over the land: it bleeds a little over the ridge's edge. */
    float o = length(p - uSun.xy) / sunRc();
    col += mix(vec3(1.0), sunHue(), mix(.6, 1.0, 1.0 - smoothstep(0.0, 10.0, uSun.w))) * uStar * exp(-o * .55) * .35 * (1.0 - .7 * (1.0 - smoothstep(0.0, 10.0, uSun.w))) * sunOverLand() * uSunK.x;
  }
  col = nearOver(col);
  col = airOver(col, p, v, 2.0);
  if (LK && uMagic.w > 0.0){
    if (uSideReady > .5) gEmis += vec3(1.0, .45, .1) * (embers(p, 7.0 * sc, 140.0 * sc, 3.0) * .9 + embers(p + vec2(0.0, 3.0), 3.5 * sc, 90.0 * sc, 11.0) * .45) * uMagic.w;
    else col += uMagicC2 * (embers(p, 7.0 * sc, 140.0 * sc, 3.0) * 1.4 + embers(p + vec2(0.0, 3.0), 3.5 * sc, 90.0 * sc, 11.0) * .7) * uMagic.w * vec3(1.0, .85, .6);
  }
  col = mix(col, mix(col * 1.4 + fogc * .3 + .02, uPrecipC * (.12 + .6 * (1.0 - dark)) + col * .5, uPrecipK.x), rain(p + vec2(31.0, 0), uPrecip.x, sc));
  col = mix(col, vec3(.92, .95, 1.0) * (.08 + .89 * (1.0 - dark)) + uRim * .12, snow(p + vec2(0, 17.0), uPrecip.y, sc));
  col = mix(col, vec3(.94, .96, 1.0) * (.12 + .86 * (1.0 - dark)), hail(p + vec2(13.0, 5.0), uPrecipK.w, sc));
  col = mix(col, fogc, fog * .58 * (.6 + .4 * fbm(vec2(p.x / H * .6 + uT * .015 * uPrecip.w, p.y / H), 3)));
  /* A little more colour and a firmer mid-tone by day, so the sky never reads pastel; at night the colour is held back
     so the dark stays dark rather than purple. */
  col = max(mix(vec3(luma(col)), col, 1.0 + mix(.18, -.12, dark)), 0.0);
  /* Under a bleeding sky the land takes its red light too. */
  if (uEv.x > 0.0) col *= mix(vec3(1.0), vec3(1.3, .6, .6), clamp(uEv.x, 0.0, 1.0) * .7 * smoothstep(uView.x - .06 * H, uView.x + .04 * H, p.y));
  if (LK){
    /* A coloured weather (dust, spores, an acid sky) keeps its colour through the grade, which would grey it. */
    vec3 g = gradeLook(col);
    g = mix(g, vec3(luma(g)) * uWxHue.rgb, uWxHue.a);
    fragColor = finishS(toSrgb(g + (1.0 - exp(-gEmis * 1.6))), 1.0, uGrade.x * 1.2); return;
  }
  col = pow(col, vec3(1.08)) * 1.06;
  fragColor = finish(col, 1.0, uGrade.x);
}
