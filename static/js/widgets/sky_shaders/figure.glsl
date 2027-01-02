/* The wonders' own bodies, by kind: 0 a giant in the storm, 1 a raindrop hanging in the air, 2 a loose page turning over
   in the wind, 3 a fish or a ray under water, 4 a puff of pouring cloud. Drawn with the sprites' corners (sprite.vert). */
uniform sampler2D uTex;
uniform vec4 uDeep;  /* deep water's colour, and how much of it lies before a body */
in vec2 vQ, vU;
in vec4 vC;
flat in vec4 vK;
flat in vec2 vS;
vec2 turn(vec2 p, vec2 c, float a){ p -= c; float s = sin(a), k = cos(a); return vec2(p.x * k - p.y * s, p.x * s + p.y * k) + c; }
vec4 body(vec2 q){ return q.x < 0.0 || q.x > 1.792 || q.y < 0.0 || q.y > 1.0 ? vec4(0) : texture(uTex, vec2(q.x / 1.792, q.y)); }
void main(){
  int k = int(vK.y + .5);
  vec3 c = vec3(0); float a = 0.0;
  if (k == 0){
    /* One painting, bent at the shoulders; its cloak and hair stream. vC: arms' swing, lean, 0. */
    vec2 q0 = turn((vQ * .5 + .5) * vec2(1.792, 1.0), vec2(.85, 1.0), vC.g), q = q0;
    q = mix(q, turn(q, vec2(1.13, .32), vC.r * .06), smoothstep(1.10, 1.34, q.x) * smoothstep(.26, .44, q.y + (q.x - 1.2) * .18));
    float wl = max(smoothstep(.62, .36, q0.x) * smoothstep(.46, .66, q0.y), smoothstep(.95, .80, q0.x) * smoothstep(.56, .62, q0.y) * smoothstep(.86, .80, q0.y));
    q = mix(q, turn(q, vec2(.44, .52), -vC.r * .04), wl);
    float ck = smoothstep(.95, 1.7, q0.x) * smoothstep(.50, .30, q0.y);
    q += ck * .03 * vec2(sin(q0.x * 7.0 - uT * 2.1), sin(q0.x * 9.0 - uT * 2.6 + q0.y * 5.0));
    q.y += smoothstep(.66, .95, q0.x) * smoothstep(.34, .16, q0.y) * (1.0 - ck) * .01 * sin(q0.x * 22.0 - uT * 4.0);
    vec4 t = body(q); a = t.a * (1.0 - smoothstep(.40, .53, q.y) * smoothstep(1.02, 1.2, q.x)) * (1.0 - smoothstep(.8, 1.0, q.y));
    if (a < .004) discard;
    float v = t.r, e = .008, near = length(vP - uFlash.xy) / uP.y;
    vec2 n = -vec2(body(q + vec2(e, 0.0)).a - body(q - vec2(e, 0.0)).a, body(q + vec2(0.0, e)).a - body(q - vec2(0.0, e)).a);
    float rim = sat(dot(n, normalize(uFlash.xy - vP + .01))) * exp(-near * .9);
    vec3 L = uSkyAmb * 1.1 + uSunHi * .10 + uMoonL * 1.3 + vec3(.0016, .002, .0032) * uSunDir.w;
    c = mix(L * vec3(.62, .82, 1.15) * (.10 + 1.9 * v * v), hazeAt(vP.x) * .8, .10 + .25 * smoothstep(.3, .9, q.y));
    c += uFlash.z * (vec3(.55, .72, 1.1) * v * v * v * (.35 + 1.5 * exp(-near * 1.4)) + vec3(.8, .95, 1.3) * rim * .9) * .6;
    /* His eyes are the one light he carries. */
    float ey = exp(-pow(length((q - vec2(.50, .268)) * vec2(1.0, 1.6)) / .010, 2.0)) + .8 * exp(-pow(length((q - vec2(.545, .258)) * vec2(1.0, 1.8)) / .009, 2.0));
    c += vec3(.45, .75, 1.3) * ey * (.5 + .5 * uFlash.z);
    a *= vC.a;
  } else if (k == 1){
    /* A drop shows the view behind it upside down: sky in its foot, land in its head. vC: how far it has become a streak,
       how brightly it glints, daylight in it. */
    float r2 = dot(vQ, vQ); if (r2 > 1.0) discard;
    float st = vC.r, z = sqrt(1.0 - r2), s = vQ.y * .5 + .5;
    vec3 up = skyAt(vec2(vP.x - vQ.x * uP.y * .2, uP.z * (.95 - .8 * s))), dn = uSkyAmb * .10;
    c = mix(dn, up * 1.7 + uSkyAmb * .5 + vec3(.13, .15, .24) * uFlash.z, smoothstep(.18, .55, s)) * (1.0 - .45 * smoothstep(.6, 1.0, r2));
    vec2 to = normalize(uFlash.xy - vP + .01);
    c += vec3(.75, .85, 1.25) * pow(sat(dot(vQ, to)), 7.0) * uFlash.z * 1.6;
    c += (uSkyAmb * 6.0 + uMoonL * 9.0 + vec3(.02, .022, .028)) * exp(-dot(vQ - vec2(-.35, -.42), vQ - vec2(-.35, -.42)) * 14.0) * (1.0 + 4.0 * vC.g);
    c += (uSkyAmb * 1.6 + uFlash.z * vec3(.22, .26, .4)) * vC.g;
    c = mix(c, (uSkyAmb * 1.5 + uMoonL + vec3(.006)) * (1.0 + uFlash.z * .5), st);
    a = vC.a * mix(smoothstep(1.0, .8, r2), .38 * (1.0 - vQ.x * vQ.x) * (1.0 - vQ.y * vQ.y), st);
  } else if (k == 2){
    /* A sheet of paper bent about a slanting line and turned in space, found by walking from the glass to the sheet.
       vC: turn, tip, bend. vU.x: which page; vU.y: haze. */
    float cy = cos(vC.r), sy = sin(vC.r), cp = cos(vC.g), sp = sin(vC.g), z0 = 0.0, b = 0.0, u = 0.0, sl = 0.0;
    vec2 p = vQ * .9;
    for (int i = 0; i < 5; i++){ u = (p.x - z0 * sy) / cy; b = (p.y - u * sy * sp + z0 * cy * sp) / cp; sl = clamp(u * .94 + b * .34, -.8, .8); z0 = vC.b * sl * sl; }
    vec2 w = max(fwidth(vec2(u, b)), 1e-4), ed = smoothstep(vec2(0), w * 1.3, vec2(.5, .7) - abs(vec2(u, b)));
    a = ed.x * ed.y; if (a < .01) discard;
    float dz = 2.0 * vC.b * sl; vec3 n = normalize(vec3(-dz * .94, -dz * .34, 1.0));
    n = vec3(n.x * cy + n.z * sy, n.y, n.z * cy - n.x * sy); n = vec3(n.x, n.y * cp - n.z * sp, n.y * sp + n.z * cp);
    float face = n.z < 0.0 ? 1.0 : 0.0; n *= sign(n.z);
    float pg = floor(vU.x + .5); vec2 uv = clamp(vec2(u, b / 1.4) + .5, .012, .988);
    vec3 t = lin(textureGrad(uTex, (vec2(mod(pg, 4.0), floor(pg / 4.0)) + uv) * vec2(.25, .5), dFdx(uv) * vec2(.25, .5), dFdy(uv) * vec2(.25, .5)).rgb);
    /* Its back shows only a ghost of the writing. */
    t = mix(t, vec3(.72, .60, .38), face * .8);
    vec2 to = ((uSunDir.w > .5 ? uMoonD.xy : uSun.xy) - vP) / uP.y; vec3 L = normalize(vec3(to, .35));
    float d = dot(n, L); vec3 sun = uSunL * 1.3 + uSunHi * .10 * (1.0 - uSunDir.w) + uMoonL * 2.6;
    c = t * (uSkyAmb * (1.0 + .5 * n.z) + sun * (max(d, 0.0) + .4 * max(-d, 0.0)) + vec3(.0016, .002, .003) * uSunDir.w);
    c = mix(c, hazeAt(vP.x), vU.y); a *= vC.a;
  } else if (k == 4){
    /* Lit as a soft ball, its edge torn by the smoke picture, turned by vK.w. */
    float r2 = dot(vQ, vQ), s = sin(vK.w), z = cos(vK.w); if (r2 > 1.0) discard;
    vec2 q = vec2(vQ.x * z - vQ.y * s, vQ.x * s + vQ.y * z), cell = vec2(floor(vU.x * 4.0) / 4.0, 0.0);
    vec4 t = texture(uTex, cell + (q * .47 + .5) * vec2(.25, 1.0), 1.5);
    float g = luma(t.rgb), thick = t.a * (1.0 - smoothstep(.15, 1.0, r2));
    vec2 to = ((uSunDir.w > .5 ? uMoonD.xy : uSun.xy) - vP) / uP.y; float far = length(to);
    float side = sat(.5 + .45 * dot(vQ, to / max(far, .01)) - .25 * vQ.y + .5 * (g - .5)), lowS = 1.0 - smoothstep(.05, .5, uSunDir.y);
    c = uSkyAmb * mix(.55, 1.0, side) + (uSunHi * mix(.20, .34, lowS) + uSunL * .45) * side * side * (.45 + .9 * exp(-far * .5)) + uMoonL * side * 2.4 + vec3(.0016, .002, .003) * uSunDir.w;
    c = mix(c, hazeAt(vP.x), .12); a = thick * vC.a;
  } else {
    /* The head is at the left; the tail swings most. vK.z: how fast it swims (0: a ray, whose wings beat instead). */
    vec2 u = vU; float tl = vQ.x * .5 + .5, wing = abs(vQ.y), beat = sin(uT * 1.5 + vK.w * 6.3 - wing * 1.7);
    if (vK.z > .01) u.y += sin(tl * 3.6 - uT * 8.0 * vK.z + vK.w * 6.3) * .15 * tl * tl;
    else u.x += beat * wing * wing * .05;
    vec4 t = textureGrad(uTex, u, dFdx(vU), dFdy(vU)); a = t.a * (u.y < 0.0 || u.y > 1.0 ? 0.0 : vC.a);
    c = lin(t.rgb) * vC.rgb; if (vK.z < .01) c *= 1.0 + .5 * beat * wing;
    c = mix(c, uDeep.rgb * (.7 + .6 * sat(1.0 - vP.y / uP.z)), uDeep.a);
  }
  if (a < .003) discard;
  o = vec4(max(c, 0.0) * a, a);
}
