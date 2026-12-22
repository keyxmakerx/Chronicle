/* The whole of the small sky picture: across in CSS pixels, up from just under the horizon to just past the zenith. */
uniform vec4 uP;
out vec2 vP;
void main(){
  vec2 c = vec2(gl_VertexID & 1, gl_VertexID >> 1);
  vP = vec2(c.x * uP.x, mix(-.1, 1.2, c.y));
  gl_Position = vec4(c * 2.0 - 1.0, 0.0, 1.0);
}
