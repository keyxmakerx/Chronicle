/* Many small pictures and points of light in one draw. */
layout(location = 0) in vec4 aP;  /* centre and half size (CSS px) */
layout(location = 1) in vec4 aK;  /* turn, kind, adds (1) or covers (0), its own number */
layout(location = 2) in vec4 aU;  /* its rectangle in the picture */
layout(location = 3) in vec4 aC;  /* light and strength */
uniform vec4 uP;
out vec2 vP, vQ, vU;
out vec4 vC;
flat out vec4 vK;
flat out vec2 vS;
void main(){
  vec2 q = vec2(gl_VertexID & 1, gl_VertexID >> 1) * 2.0 - 1.0;
  float c = cos(aK.x), s = sin(aK.x);
  vec2 d = q * aP.zw;
  vP = aP.xy + vec2(c * d.x - s * d.y, s * d.x + c * d.y);
  vQ = q; vU = mix(aU.xy, aU.zw, q * .5 + .5); vC = aC; vK = aK; vS = aP.zw;
  gl_Position = vec4(vP.x / uP.x * 2.0 - 1.0, 1.0 - vP.y / uP.y * 2.0, 0.0, 1.0);
}
