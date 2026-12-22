/* The baked sky, and the Milky Way from a picture laid along its band. */
uniform sampler2D uTex;
uniform vec4 uStars;   /* strength, sidereal turn (degrees), the Milky Way's gain, 1 when its picture is in */
void main(){
  vec3 c = skyAt(vP);
  if (uStars.w > .5 && uStars.x > 0.0){
    /* A narrow sky takes a shorter piece of the band, or the picture would be squeezed into upright streaks. */
    float n = clamp(uP.x / (uP.z - uP.w) / 5.0, .2, 1.0), lon = (vP.x / uP.x - .5) * 270.0 * n + uStars.y, a = radians(lon), v = skyV(vP.y);
    float dy = (v - (.46 + .3 * sin(a + 1.1) + .05 * sin(a * 2.0 + .3))) / (.13 + .05 * sin(a * 1.5 + 2.0));
    vec3 m = lin(textureGrad(uTex, vec2(lon / 360.0 * 2.0, .5 - dy / 3.6), vec2(1.5 * n * uPx / uP.x, 0.0), vec2(0.0, 2.0 * uPx / (uP.z - uP.w))).rgb);
    c += mix(vec3(luma(m)), m, .6) * (1.0 - smoothstep(1.0, 1.8, abs(dy))) * smoothstep(-.02, .2, v) * uStars.x * uStars.z;
  }
  o = vec4(c, 1.0);
}
