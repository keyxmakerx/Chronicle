/* The stars: points fixed to the turning sky, each a pixel or two of light. */
layout(location = 0) in vec4 aS;   /* longitude (degrees), height (0..1), brightness, phase */
uniform vec4 uP;
uniform vec4 uStars;
uniform float uT, uPx, uStill;
out vec4 vC;
void main(){
  float x = (mod(aS.x - uStars.y + 180.0, 360.0) - 180.0) / 270.0 + .5, y = uP.z - aS.y * (uP.z - uP.w);
  float mag = aS.z, hk = 1.0 - aS.y, ph = aS.w * 71.0;
  /* Twinkling is uneven flicker, stronger low in the sky, where the air is thicker. */
  float fl = sin(uT * (2.1 + 3.0 * aS.w) + ph) * .6 + sin(uT * (5.3 + 4.0 * fract(ph)) + ph * 3.0) * .4;
  float tw = max(1.0 + uStill * (.12 + .3 * mag) * (.4 + hk) * fl, .15);
  /* A narrow sky holds the same turn of the heavens, so it shows fewer stars, and smaller. */
  float size = (.75 + .85 * mag * mag) * clamp(uP.x / 300.0, .6, 1.0), keep = step(fract(ph * 13.7), clamp(uP.x / 400.0, .28, 1.0));
  vC = vec4(mix(vec3(.72, .82, 1.0), vec3(1.0, .86, .7), smoothstep(.55, 1.0, fract(ph * 7.0))) * (.05 + 1.1 * mag * mag) * tw * smoothstep(0.0, .16, aS.y) * uStars.x * keep, size);
  gl_PointSize = max(size / uPx * 1.6, 1.0);
  gl_Position = vec4(x * 2.0 - 1.0, 1.0 - y / uP.y * 2.0, 0.0, 1.0);
}
