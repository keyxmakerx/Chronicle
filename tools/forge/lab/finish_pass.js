// finish_pass.js: a picture another script drew (source, a canvas or image),
// untouched, with one finishing pass laid over it: the bright parts are
// lifted, bloomed and graded.
(function (root) {
  'use strict';
  var LIFT = 'uniform sampler2D s;uniform float on;void main(){vec3 c=pow(texture(s,vec2(uv.x,1.-uv.y)).rgb,vec3(2.2));' +
    'float l=max(c.r,max(c.g,c.b));c*=1.+on*3.2*smoothstep(.25,.95,l);o=vec4(c,1.);}';
  function FinishPass(fx, w, h, source) {
    this.fx = fx; this.src = source; this.hdr = fx.target(w, h); this.pr = fx.prog(LIFT); this.on = 1;
    this.tex = fx.tex(1, 1, { bytes: true });
  }
  FinishPass.prototype.frame = function (t) {
    var gl = this.fx.gl;
    if (!this.src.width) return;
    gl.bindTexture(gl.TEXTURE_2D, this.tex);
    gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, gl.RGBA, gl.UNSIGNED_BYTE, this.src);
    this.fx.draw(this.pr, this.hdr, { s: this.tex, on: this.on });
    this.fx.finish(this.hdr, this.on ? { t: t, bloom: 0.13, fringe: 0.006 } : { t: t, bloom: 0, grain: 0, fringe: 0, vig: 0 });
  };
  root.FinishPass = FinishPass;
})(window);
