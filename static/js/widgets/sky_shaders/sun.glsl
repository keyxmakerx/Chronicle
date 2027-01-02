/* The sun as a camera records it: a small core too bright to hold any colour but the air's, a tight bloom and a broad
   glare; near the horizon a deep orange disc one could look at. In an eclipse the disc is seen as through dark glass,
   full size, with the moon's bite out of it and the glare coming only from what is left; a black sun is a hole with a crown of light. */
uniform sampler2D uTex;  /* a photographed corona */
uniform vec4 uSunK;      /* how much shows, how much is covered, totality, blackness */
uniform vec4 uSunS;      /* a white rim, 1 when the corona is in, low cloud over it, how far it is seen through cloud */
uniform vec3 uStar;      /* the owner's sun colour */
uniform vec4 uEcl;       /* the moon crossing it: x, y, radius, 1 */
vec3 hueOf(vec3 c){ return c / max(max(c.r, max(c.g, c.b)), 1e-4); }
/* A bitten sun through an overcast, laid over the cloud: a pale, soft-edged disc one could look at, the cloud lit thinly
   round it, and the moon only as the piece that is missing. Cloud of uneven thickness crosses it. */
void veiled(){
  float R = uSun.z, r0 = length(vP - uSun.xy), dm = length(vP - uEcl.xy), soft = max(R * .1, uPx);
  float sun1 = 1.0 - smoothstep(R - soft, R + soft, r0), moon1 = 1.0 - smoothstep(uEcl.z - soft, uEcl.z + soft, dm);
  vec2 q = vP / R * vec2(.045, .1);
  float thick = smoothstep(.36, .66, n2(q - vec2(uT * .006, 0.0)) * .6 + n2(q * 2.3 - vec2(uT * .011, .3)) * .4);
  float thin = mix(1.0, .3, thick), sd = max(max(r0 - R, uEcl.z - dm), 0.0) / R, left = 1.0 - smoothstep(.97, 1.0, uSunK.y);
  float glow = exp(-sd * 2.6) * .3 + exp(-max(r0 - R, 0.0) / R * .7) * .1, ring = uSunK.z * .5 * exp(-max(dm - uEcl.z, 0.0) / uEcl.z * 2.2) * step(uEcl.z * .97, dm);
  vec3 pale = mix(vec3(1.0), vec3(1.0, .95, .86), .6) * uStar;
  float near = 1.0 - smoothstep(R * 3.2, R * 6.0, r0);
  vec3 c = pale * left * thin * (sun1 * (1.0 - moon1) * .95 + glow * (1.0 - moon1 * sun1 * .9)) + vec3(.8, .86, 1.0) * ring * thin;
  float a = max(sun1 * (1.0 - moon1) * .6, moon1 * (sun1 * .45 + .5 * uSunK.z)) * thin;
  float k = uSunS.w;
  o = vec4(c * k * near, a * k);
}
void main(){
  if (uSunS.w > 0.0){ veiled(); return; }
  vec2 d = vP - uSun.xy;
  float R = uSun.z, low = 1.0 - smoothstep(0.0, 12.0, uSun.w), rc = max(R * .28, 3.0) * (1.0 + .5 * low);
  float ek = smoothstep(.001, .03, uSunK.y), vis = uSunK.x, black = uSunK.w;
  vec2 q = d * vec2(1.0, 1.0 + .3 * low * low * low);
  float r = length(q), r0 = length(d);
  vec3 hue = mix(vec3(1.0), hueOf(uSunL + 1e-5), mix(.25, 1.0, low)) * uStar, ghue = mix(vec3(1.0), hueOf(uSunL + 1e-5), mix(.6, 1.0, low)) * uStar;
  vec3 c = vec3(0); float a = 0.0;
  float edge = 1.0 - smoothstep(uP.y * 1.3, uP.y * 1.6, r0);
  float plain = (1.0 - ek) * (1.0 - black) * (1.0 - uSunS.x);
  if (plain > 0.0){
    float ob = r / rc, disc = 1.0 - smoothstep(rc - uPx, rc + uPx, r);
    c += plain * hue * ((.9 + 29.0 * pow(1.0 - low, 3.0)) * disc * (1.0 - uSunS.z) * mix(1.0, .72 + .28 * sqrt(max(0.0, 1.0 - ob * ob)), low) + (exp(-ob * ob * .7) * 1.1 + exp(-ob * 1.3) * .3) * mix(2.0, .35, low));
  }
  float glare = (1.0 - ek * .92) * (1.0 - black * .97) * (1.0 - .5 * uSunS.x), og = r0 / max(R * .28, 3.0);
  c += ghue * glare * (exp(-og * .3) * .2 + exp(-og * .075) * .045);
  if (uSunS.x > 0.0){
    /* A white-rimmed sun: an amber face, a hard rim brighter than the disc, a tight white glow outside. */
    float in1 = 1.0 - smoothstep(R - uPx, R + uPx, r0), rw = max(R * .07, uPx), k = uSunS.x * (1.0 - ek);
    a = max(a, in1 * k);
    c += k * uStar * (mix(vec3(1.0, .3, .05), vec3(1.0, .6, .22), sqrt(max(0.0, 1.0 - r0 * r0 / (R * R)))) * .8 * in1);
    c += k * vec3(1.0) * (4.0 * exp(-pow((r0 - R * .97) / rw, 2.0)) + .5 * exp(-max(r0 - R, 0.0) / max(R * .22, 1.0)) * step(R, r0));
  }
  if (ek > 0.0 && uEcl.w > .5){
    float dm = length(vP - uEcl.xy), in1 = 1.0 - smoothstep(R - uPx * .8, R + uPx * .8, r0), out1 = smoothstep(uEcl.z - uPx * .8, uEcl.z + uPx * .8, dm);
    float mu = sqrt(max(0.0, 1.0 - r0 * r0 / (R * R)));
    vec3 face = mix(vec3(1.0, .52, .16), vec3(1.0, .82, .48), mu) * uStar * (2.6 + 3.0 * uSunK.y);
    c += ek * face * in1 * out1;
    /* What is left of the sun still dazzles, and its glare spills over the moon's edge. */
    float sd = max(max(r0 - R, uEcl.z - dm), 0.0) / R, left = 1.0 - smoothstep(.93, 1.0, uSunK.y);
    c += ek * left * hue * mix(vec3(1.0), vec3(1.0, .86, .66), uSunK.y) * (1.5 * exp(-sd * 16.0) + .34 * exp(-sd * 4.2) + .1 * exp(-sd * 1.1)) * mix(1.0, .5, uSunK.y);
    /* The moon's own disc: as dark as the sky round it lets a silhouette be. */
    float mo = 1.0 - out1;
    a = max(a, ek * max(in1 * out1, mo * smoothstep(.55, 1.0, uSunK.y)) * mix(.2, .985, uSunK.y * uSunK.y));
    /* The last bead of sun before and after totality. */
    vec2 lp = normalize(uSun.xy - uEcl.xy + 1e-4) * uEcl.z + uEcl.xy;
    float dia = smoothstep(.955, .985, uSunK.y) * (1.0 - smoothstep(.9985, 1.0, uSunK.y)), dl = length(vP - lp) / R;
    c += dia * vec3(1.0, .97, .92) * (3.0 * exp(-dl * dl * 9.0) + .5 * exp(-dl * 1.6));
  }
  float crown = max(uSunK.z, black * .8);
  if (crown > 0.0){
    vec2 cc = black > 0.0 ? uSun.xy : uEcl.xy; float cr = black > 0.0 ? R : uEcl.z;
    vec2 u = (vP - cc) / (cr * 6.59);
    float e2 = length(u), pic = uSunS.y > .5 && e2 < .5 ? pow(texture(uTex, u + .5).r, 1.5) * (1.0 - smoothstep(.4, .5, e2)) : 0.0;
    vec3 tint = mix(vec3(.9, .94, 1.0), vec3(1.0, .42, .2), black);
    float dd = length(vP - cc);
    c += crown * tint * (pic * 1.7 + .12 * exp(-max(dd - cr, 0.0) / (cr * 1.4))) * step(cr * .96, dd);
    c += crown * vec3(1.0, .2, .22) * exp(-pow((dd - cr * 1.01) / max(cr * .04, uPx), 2.0)) * 1.1;
    a = max(a, black * (1.0 - smoothstep(cr - uPx, cr + uPx, dd)) * .985);
  }
  o = vec4(c * vis * edge, a * vis);
}
