// change.js: going from one scene to the next. Both scenes are drawn every
// frame and a third step decides, point by point, which one shows, so the
// change can burn through like paper, spread like ink, or sweep like light,
// instead of only fading.
(function (root) {
  'use strict';
  var CYCLE = 7.2;
  var SRC = FX.NOISE + [
    'uniform float t,k;uniform int kind;uniform vec2 res;',
    // Scene one: a hearth in a dark room.
    'vec3 hearth(vec2 p){vec3 c=vec3(.016,.01,.008);vec2 q=(p-vec2(0.,-.46))*vec2(.75,1.);float r=length(q);',
    ' float f=clamp(.85-r*3.1+fbm(p*vec2(4.,2.6)+vec2(0.,-t*.6))*.38,0.,1.);c+=heatRamp(f)*smoothstep(.6,0.,r)*.8;',
    ' c+=vec3(.5,.2,.06)*exp(-r*r*5.)*.16;float wl=fbm(vec2(p.x*2.,p.y*30.))*.5+.5;c+=vec3(.16,.07,.03)*wl*exp(-r*r*3.)*smoothstep(-.2,.1,p.y)*.5;vec2 g=vec2(p.x*26.,p.y*26.-t*1.6);vec2 id=floor(g);float h=hash12(id);',
    ' float sp=smoothstep(.16,0.,length(fract(g)-.5-.3*(hash22(id)-.5)))*step(.93,h)*smoothstep(.1,-.4,p.y);c+=vec3(1.,.55,.2)*sp*2.5;return c;}',
    // Scene two: a cold clear night over hills.
    'vec3 night(vec2 p){vec3 c=mix(vec3(.02,.05,.09),vec3(.004,.008,.03),smoothstep(-.3,.5,p.y));',
    ' vec2 g=p*46.;vec2 id=floor(g);float h=hash12(id);float tw=.6+.4*sin(t*(1.+3.*h)+h*40.);',
    ' c+=vec3(.8,.88,1.)*smoothstep(.1,0.,length(fract(g)-.5-.35*(hash22(id+7.)-.5)))*step(.8,h)*tw*(.5+3.*step(.985,h));',
    ' vec2 m=p-vec2(.48,.2);float mr=length(m);float moon=smoothstep(.085,.08,mr);c=mix(c,vec3(.9,.93,1.)*(1.6-.5*smoothstep(-.3,.6,fbm(m*22.))),moon);c+=vec3(.35,.5,.8)*exp(-mr*mr*18.)*.5;',
    ' float ridge=-.27+fbm3(vec2(p.x*1.6,2.))*.09,ridge2=-.36+fbm3(vec2(p.x*2.4,9.))*.07;',
    ' c=mix(c,vec3(.012,.02,.04)+vec3(.05,.08,.14)*smoothstep(.03,0.,ridge-p.y),smoothstep(.003,-.003,p.y-ridge));',
    ' c=mix(c,vec3(.006,.01,.02),smoothstep(.003,-.003,p.y-ridge2));return c;}',
    'void main(){float asp=res.x/res.y;vec2 p=(uv-.5)*vec2(asp,1.);vec3 a=hearth(p),b=night(p),col;float pi=3.14159265;',
    ' if(kind==0){',
    // Burn through: the edge follows a grain, glows like an ember, and chars what it has not reached yet.
    '  float n=fbm(p*3.2)*.5+.5+(uv.x-.5)*.5+fbm(p*17.)*.05;float e=n-mix(-.35,1.45,k);',
    '  col=mix(b,a*smoothstep(0.,.14,e),smoothstep(0.,.004,e));col+=heatRamp(1.-clamp(e/.05,0.,1.))*step(0.,e)*step(.001,k)*step(k,.999)*2.2;}',
    ' else if(kind==1){',
    // Ink: it spreads from the middle, pushed out of round by a slow swirl, with a dark wet edge.
    '  vec2 w=p+vec2(fbm3(p*2.3+3.),fbm3(p*2.3+11.))*.28;float e=length(w)*1.05+fbm(p*15.)*.035-mix(-.12,1.5,k);',
    '  col=mix(b,a,smoothstep(-.004,.004,e));col*=1.-.92*smoothstep(.09,0.,abs(e))*step(.001,k)*step(k,.999);col*=1.-.4*smoothstep(.3,0.,e)*step(0.,e)*sin(k*pi);}',
    ' else{',
    // Light: a band of light crosses the picture and the new scene is what it leaves behind.
    '  float e=uv.x*.7+(1.-uv.y)*.25+fbm3(p*2.)*.05-mix(-.3,1.25,k);float s=sin(k*pi);',
    '  col=mix(b,a,smoothstep(-.12,.12,e));col*=1.+1.3*exp(-e*e/.02)*s;col+=vec3(1.,.85,.6)*exp(-e*e/.0016)*1.5*s;}',
    ' o=vec4(col,1.);}'
  ].join('\n');

  function SceneChange(fx, w, h) { this.fx = fx; this.hdr = fx.target(w, h); this.pr = fx.prog(SRC); this.kind = 0; this.picked = false; }
  SceneChange.KINDS = ['Burn through', 'Ink', 'Light'];
  SceneChange.prototype.pick = function (i) { this.kind = i; this.picked = true; };
  SceneChange.prototype.frame = function (t) {
    var c = t % CYCLE, k, e = function (x) { x = Math.max(0, Math.min(1, x)); return x * x * (3 - 2 * x); };
    k = c < 1.2 ? 0 : c < 2.9 ? e((c - 1.2) / 1.7) : c < 4.8 ? 1 : c < 6.5 ? 1 - e((c - 4.8) / 1.7) : 0;
    // Left alone, it shows each kind of change in turn.
    if (!this.picked) this.kind = Math.floor(t / CYCLE) % 3;
    this.fx.draw(this.pr, this.hdr, { t: t, k: k, res: [this.hdr.w, this.hdr.h] });
    var gl = this.fx.gl; gl.useProgram(this.pr.p); gl.uniform1i(gl.getUniformLocation(this.pr.p, 'kind'), this.kind);
    this.fx.draw(this.pr, this.hdr, { t: t, k: k, res: [this.hdr.w, this.hdr.h] });
    this.fx.finish(this.hdr, { t: t, bloom: 0.1, vig: 0.5, fringe: 0.006 });
  };
  root.SceneChange = SceneChange;
})(window);
