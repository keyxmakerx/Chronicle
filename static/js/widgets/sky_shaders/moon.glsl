/* A moon: the moon view's own sprite, so an owner's design shows, turned so its lit side faces the sun. It hides the
   stars behind it and gives a soft light to the air round it. */
uniform sampler2D uTex;
uniform vec4 uM;    /* x, y, radius, turn */
uniform vec4 uMk;   /* how lit, blood, halo, covering the sun */
uniform vec3 uMc;   /* its colour */
uniform vec4 uMe;   /* the world's shadow: offset, radius, strength */
void main(){
  vec2 d = vP - uM.xy; float dist = length(d), R = uM.z, q = dist / R;
  float day = 1.0 - uSunDir.w, body = 1.0 - smoothstep(R - uPx, R + uPx * .3, dist);
  vec3 halo = mix(uMc, vec3(1.0, .11, .05), uMk.y);
  float og = max(q - 1.0, 0.0), rim = 1.0 - smoothstep(uP.y * 1.0, uP.y * 1.25, dist);
  /* The glow is the air's, so most of it lies over the moon's dark side too. */
  vec3 c = halo * uMk.z * (.12 * exp(-og * 2.2) + .05 * exp(-og * .55)) * (1.0 - .4 * body) * (.1 + .9 * uMk.x) * rim;
  /* An eclipsed moon lights the thin mist round it a dull red. */
  c += vec3(.19, .024, .015) * uMk.y * (exp(-og * 3.2) + .3 * exp(-og * 1.1)) * (1.0 - body) * rim * uMk.z;
  float a = 0.0;
  if (body > 0.0){
    float cs = cos(uM.w), sn = sin(uM.w);
    vec2 u = vec2(cs * d.x + sn * d.y, -sn * d.x + cs * d.y) / (2.0 * R) * .955 + .5;
    vec4 t = texture(uTex, clamp(u, 0.0, 1.0));
    vec3 s = lin(t.rgb / max(t.a, 1e-3)) * mix(.62, 1.5, day);
    /* Fine mottling and a darker limb, so a flat design still looks like a ball of rock. */
    s *= (.74 + .52 * n2(u * .62 + uMc.rb)) * (.86 + .28 * n2(u * 1.9)) * (.68 + .4 * sqrt(max(0.0, 1.0 - q * q)));
    if (uMe.w > 0.0){
      /* In the world's shadow a moon is never black but the copper of sunlight bent through the world's air. */
      float de = length(d - uMe.xy), umb = 1.0 - smoothstep(uMe.z - R * .16, uMe.z + R * .16, de), pen = 1.0 - smoothstep(uMe.z, uMe.z * 1.7, de);
      s *= mix(vec3(1.0), vec3(.2, .06, .035), umb * uMe.w) * (1.0 - pen * .35 * uMe.w);
    }
    /* An eclipsed moon is copper with its own seas: the moon view has already drawn it so. */
    if (uMk.y > 0.0) s = mix(s, lin(t.rgb / max(t.a, 1e-3)) * (.8 + .4 * n2(u * 1.9)) * vec3(1.5, 1.0, .8), uMk.y);
    /* By day the sky's light lies in front of the moon: only its lit side is added, pale, and its dark side is not
       seen at all. */
    a = body * (1.0 - day) * (1.0 - uMk.w);
    c += s * body * mix(1.0, .34, day) * (1.0 - uMk.w) + skyAt(vP) * a * .35;
  }
  o = vec4(c, a);
}
