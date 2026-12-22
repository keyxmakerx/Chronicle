in vec4 vC;
void main(){ vec2 d = gl_PointCoord * 2.0 - 1.0; o = vec4(vC.rgb * exp(-dot(d, d) * 3.2), 0.0); }
