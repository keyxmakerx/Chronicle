/* A rectangle of the pane, in CSS pixels from its top left. */
uniform vec4 uP;
uniform vec4 uQ;
out vec2 vP;
void main(){
  vec2 c = vec2(gl_VertexID & 1, gl_VertexID >> 1);
  vP = mix(uQ.xy, uQ.zw, c);
  gl_Position = vec4(vP.x / uP.x * 2.0 - 1.0, 1.0 - vP.y / uP.y * 2.0, 0.0, 1.0);
}
