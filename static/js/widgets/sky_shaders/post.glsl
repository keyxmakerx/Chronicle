/* The camera: exposure, the house's grim grade, a filmic curve and a fine dither, from the half-float picture to the
   screen. Weather with a colour of its own keeps it through the grade. */
uniform sampler2D uTex;
uniform vec4 uGr;    /* how much colour is kept, exposure, how far shadows go to steel, night */
uniform vec4 uHue;   /* the weather's own colour and how much */
uniform vec4 uRes;    /* the drawn picture's share of its texture per screen pixel, and where this sky starts on the canvas */
void main(){
  vec3 c = texture(uTex, (gl_FragCoord.xy - uRes.zw) * uRes.xy).rgb * uGr.y;
  float L = luma(c);
  c = mix(vec3(L), c, uGr.x);
  c *= mix(vec3(1.0), vec3(.88, .96, 1.1), uGr.z * (1.0 - smoothstep(.0, .25, L)));
  c = mix(c, vec3(luma(c)) * uHue.rgb, uHue.a * (1.0 - .8 * smoothstep(.3, 1.1, L))) * (1.0 - .6 * uHue.a);
  c = max(c, 0.0) * 1.25;
  c = clamp((c * (2.51 * c + .03)) / (c * (2.43 * c + .59) + .14), 0.0, 1.0);
  c += vec3(.0025, .003, .0045) * (1.0 - c);
  c = mix(c * 12.92, 1.055 * pow(c, vec3(1.0 / 2.4)) - .055, step(.0031308, c));
  vec2 f = floor(gl_FragCoord.xy);
  float d = fract(52.9829189 * fract(dot(f, vec2(.06711056, .00583715)))) - .5;
  o = vec4(clamp(c + d / 255.0, 0.0, 1.0), 1.0);
}
