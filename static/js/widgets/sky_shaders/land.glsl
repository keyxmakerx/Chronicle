/* One range of land from a photograph, lit by the sky, the sun and the moon, and lost in the air by its distance. */
uniform sampler2D uTex;
uniform vec4 uLx;    /* laps per CSS px, offset, picture's rows from and to */
uniform vec4 uLy;    /* top and bottom (CSS px), distance (km), how bright the ground is */
uniform vec4 uLk;    /* snow lying, water in this picture, heat shimmer, dimmed below */
uniform vec4 uLw;    /* waterline (CSS px), mist at its foot, wetness, town lights */
uniform float uFar;  /* how much of a fire's light reaches this side: little when it burns behind */
uniform vec4 uStain; /* a colour over the land */
void main(){
  float x = vP.x, y = vP.y, H = uP.y;
  if (uLk.z > 0.0) x += (n2(vec2(x / H * 1.7, y / H * 2.0 - uT * .35)) - .5) * uLk.z * 3.0 * exp(-pow((y - uP.z) / (H * .08), 2.0));
  float h = (y - uLy.x) / (uLy.y - uLy.x), v = mix(uLx.z, uLx.w, clamp(h, .002, .998));
  if (h < 0.0) discard;
  vec4 t = texture(uTex, vec2(x * uLx.x + uLx.y, v));
  float wat = uLk.y * (1.0 - smoothstep(.79, .92, t.a)) * step(.6, t.a) * smoothstep(uLw.x - 1.0, uLw.x + 2.0, y);
  float a = wat > 0.0 ? mix(t.a, 1.0, wat) : t.a;
  if (h > 1.0) a = 1.0;
  if (a < .004) discard;
  vec3 ph = lin(t.rgb);
  float g = luma(ph);
  if (uLk.x > 0.0){
    /* Snow lies on what faces up, thinner on the dark of trees and cliffs. */
    float s = uLk.x * smoothstep(.0, .55, uLk.x * .5 + g * 6.0 + (n2(vec2(x, y) / H * 1.9) - .5) * .9);
    ph = mix(ph, vec3(.62, .65, .7) * (.5 + 3.4 * min(g, .18)), sat(s) * .9);
  }
  float az = (x - uSun.x) / uP.x * 4.7, lowS = 1.0 - smoothstep(.05, .45, uSunDir.y);
  /* Toward a low sun the land is seen from its dark side; opposite, it takes the light full on. */
  float facing = mix(1.0, .35 + 1.1 * (.5 - .5 * cos(clamp(az, -PI, PI))), lowS);
  vec3 L = uSkyAmb * 1.15 + uSunL * .62 * facing + uMoonL * 1.7 + vec3(.0022, .0028, .004) * uSunDir.w;
  vec3 c = ph * L * uLy.w * (1.0 - uLk.w * smoothstep(.2, 1.0, h));
  c *= 1.0 - .3 * uLw.z;
  if (uFire.z > 0.0){ vec2 f = (vP - uFire.xy) / uFire.w; c += (ph + .02) * uFireC * uFire.z * exp(-dot(f, f)) * 2.5 * uFar; }
  if (uFlash.z > 0.0) c += ph * vec3(.75, .8, 1.0) * uFlash.z * (.5 + 1.6 * exp(-pow((x - uFlash.x) / (H * 1.4), 2.0)));
  if (wat > 0.0){
    /* Water mirrors the sky at the height a ripple tips it to, darker close by, with the light's path on it. */
    float dep = max(y - uLw.x, 0.0) / (H - uLw.x), sc = 1.0 / (.06 + dep);
    vec2 rq = vec2(x / H * .55 * sc, sc * .8);
    float r1 = n2(rq + vec2(uT * .006, uT * .011)) - .5, r2 = n2(rq * 2.7 + vec2(-uT * .013, uT * .02)) - .5, rip = r1 + r2;
    float ry = uLw.x - H * (.012 + dep * .42 + rip * .16 * (.3 + dep));
    vec3 s = skyAt(vec2(x + rip * H * .05, ry)) * mix(.66, .3, dep);
    s = mix(s, vec3(luma(uSkyAmb)) * .8 * (1.0 - .5 * uWx.y), smoothstep(.55, .95, uWx.x) * .8 * (1.0 - uSunDir.w));
    s += (ph * L * uLy.w * .55 + vec3(.002, .004, .005)) * (.35 + dep);
    float gl = smoothstep(.16, .42, rip + .12), wd = H * (.05 + .3 * dep);
    s += uSunL * exp(-pow((x - uSun.x) / (wd * 1.4), 2.0)) * gl * 2.2 * smoothstep(-.03, .03, uSunDir.y) * (1.0 - .6 * dep);
    s += uMoonL * exp(-pow((x - uMoonD.x) / wd, 2.0)) * gl * 16.0 * (1.0 - .6 * dep);
    c = mix(c, s, wat);
  }
  if (uLw.w > 0.0){
    /* A town's windows by night: warm points on its walls, a few going out and coming on. */
    vec2 w = vec2(x, y) / (H * .012), id = floor(w), f = fract(w) - .5;
    float r = fract(sin(dot(id, vec2(12.99, 78.23))) * 43758.5), on = step(.93, r) * smoothstep(.02, .09, g) * step(.25, h) * (1.0 - smoothstep(.72, .9, h));
    c += vec3(1.0, .52, .16) * on * exp(-dot(f, f) * 14.0) * uLw.w * (.6 + .4 * sin(uT * .3 + r * 90.0));
  }
  if (uStain.a > 0.0) c = mix(c, luma(c) * uStain.rgb, uStain.a);
  /* The air between: blue-white by day, thicker in fog, pooling low. */
  float fog = uWx.z, haze = 1.0 - exp(-uLy.z * (.017 + .3 * fog * fog)), low = smoothstep(.15, 1.0, h);
  haze = max(haze, uLw.y * low * (.55 + .9 * (n2(vec2(x / H * .22 + uT * .004, y / H * .6)))));
  /* After dark the glow along the horizon lies behind the hills: their air is no brighter than the sky just over them. Fog keeps
     its own glow, or its hills would sink into it. */
  vec3 air = hazeAt(x); air = mix(air, min(air, skyAt(vec2(x, uLy.x + (uP.z - uLy.x) * .15))), sat(uSunDir.w * 2.0) * (1.0 - smoothstep(.15, .6, uWx.z)));
  c = mix(c, air, sat(haze) * (1.0 - wat * .5));
  o = vec4(c * a, a);
}
