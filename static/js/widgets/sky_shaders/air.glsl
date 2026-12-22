/* The air itself: an even fog, up to two layers of haze with a colour, and shafts of light from the sun. */
uniform vec4 uFog;               /* its colour and how thick */
uniform vec4 uHz[2];             /* a haze's colour and strength */
uniform vec4 uHv[2];             /* its band, bottom and top (sky heights), its own light, 0 */
uniform vec4 uRay;               /* colour and strength */
uniform vec4 uRayP;              /* where they come from (CSS px), reach (CSS px), how fine */
void main(){
  float v = skyV(vP.y); vec3 c = vec3(0); float a = 0.0;
  for (int i = 0; i < 2; i++){
    if (uHz[i].a <= 0.0) continue;
    float mid = (uHv[i].x + uHv[i].y) * .5, hw = max(uHv[i].y - uHv[i].x, .05);
    float k = uHz[i].a * (1.0 - smoothstep(uHv[i].x + hw * .15, uHv[i].y, v)) * (.75 + .5 * n2(vec2(vP.x / uP.y * .09 + uT * .002, v * .2)));
    float e = uHv[i].z; k = sat(k);
    c = c * (1.0 - k * (1.0 - e)) + uHz[i].rgb * k; a = a + k * (1.0 - e) * (1.0 - a);
  }
  if (uFog.a > 0.0){
    float k = uFog.a * (.62 + .5 * n2(vec2(vP.x / uP.y * .12 + uT * .004, vP.y / uP.y * .22)) + .3 * smoothstep(.5, 1.0, vP.y / uP.y));
    k = sat(k); c = c * (1.0 - k) + uFog.rgb * k; a = a + k - a * k;
  }
  if (uRay.a > 0.0){
    /* Shafts spread from the sun: bright and dark spokes, broad and fine, fading with distance. */
    vec2 d = vP - uRayP.xy; float r = length(d), an = atan(d.x, max(d.y, -r)) * uRayP.w;
    float s = smoothstep(.42, .72, n2(vec2(an * .21 + uT * .0022, .13)) * .62 + n2(vec2(an * .57 - uT * .0031, .61)) * .38);
    float k = uRay.a * s * exp(-r / uRayP.z) * smoothstep(0.0, uP.y * .1, r) * smoothstep(-.25, .15, d.y / max(r, 1.0));
    c += uRay.rgb * k * (1.0 - smoothstep(.05, -.28, v) * .75);
  }
  if (a < .002 && luma(c) < .0008) discard;
  o = vec4(c, a);
}
