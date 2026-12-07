// fluid.js: one small simulated fluid. Heat and smoke are carried by a moving
// field of air that rises where it is hot, curls where it shears and is
// pushed by the pointer. The live example runs it coarse; the asset maker
// runs the same code many times finer, offline, to bake plates.
(function (root) {
  'use strict';
  var N = FX.NOISE;
  var S = {
    advect: 'uniform sampler2D vel,src;uniform vec2 px;uniform float dt,keep;void main(){vec2 c=uv-dt*texture(vel,uv).xy*px;o=keep*texture(src,c);}',
    curl: 'uniform sampler2D vel;uniform vec2 px;void main(){float l=texture(vel,uv-vec2(px.x,0)).y,r=texture(vel,uv+vec2(px.x,0)).y,b=texture(vel,uv-vec2(0,px.y)).x,t=texture(vel,uv+vec2(0,px.y)).x;o=vec4(.5*(r-l-t+b),0,0,1);}',
    // Forces on the air: swirl kept alive where it curls, lift where it is
    // hot, a breath of wind, and the pointer.
    force: N + 'uniform sampler2D vel,curl,dye;uniform vec2 px,ptr,pv;uniform float dt,swirl,lift,t,pr,gust,asp,calm;void main(){' +
      'float l=abs(texture(curl,uv-vec2(px.x,0)).x),r=abs(texture(curl,uv+vec2(px.x,0)).x),b=abs(texture(curl,uv-vec2(0,px.y)).x),tp=abs(texture(curl,uv+vec2(0,px.y)).x),c=texture(curl,uv).x;' +
      'vec2 f=.5*vec2(tp-b,l-r);f=f/(length(f)+1e-4)*swirl*c;' +
      'vec2 v=texture(vel,uv).xy+f*dt;vec4 d=texture(dye,uv);' +
      'v.y+=(d.r*lift-d.g*lift*.04)*dt;' +
      'v.x+=gust*fbm3(vec2(uv.y*2.+t*.2,t*.3))*dt*smoothstep(.05,.5,uv.y);' +
      'vec2 dp=(uv-ptr)*vec2(asp,1.);v+=pv*exp(-dot(dp,dp)/pr);' +
      'v.x*=exp(-dt*calm);v*=smoothstep(0.,.012,uv.y);o=vec4(v,0,1);}',
    div: 'uniform sampler2D vel;uniform vec2 px;void main(){float l=texture(vel,uv-vec2(px.x,0)).x,r=texture(vel,uv+vec2(px.x,0)).x,b=texture(vel,uv-vec2(0,px.y)).y,t=texture(vel,uv+vec2(0,px.y)).y;if(uv.y-px.y<0.)b=-texture(vel,uv).y;o=vec4(.5*(r-l+t-b),0,0,1);}',
    jacobi: 'uniform sampler2D p,div;uniform vec2 px;void main(){float l=texture(p,uv-vec2(px.x,0)).x,r=texture(p,uv+vec2(px.x,0)).x,b=texture(p,uv-vec2(0,px.y)).x,t=texture(p,uv+vec2(0,px.y)).x;o=vec4((l+r+b+t-texture(div,uv).x)*.25,0,0,1);}',
    grad: 'uniform sampler2D p,vel;uniform vec2 px;void main(){float l=texture(p,uv-vec2(px.x,0)).x,r=texture(p,uv+vec2(px.x,0)).x,b=texture(p,uv-vec2(0,px.y)).x,t=texture(p,uv+vec2(0,px.y)).x;o=vec4(texture(vel,uv).xy-.5*vec2(r-l,t-b),0,1);}',
    // What burns: a bed of fuel along the bottom whose tongues come and go.
    // Heat cools as it rises and leaves smoke behind.
    burn: N + 'uniform sampler2D dye;uniform float dt,t,cool,width,amt,asp,cx;void main(){vec4 d=texture(dye,uv);' +
      'float x=(uv.x-cx)*asp/width;float bed=(1.-smoothstep(.3,1.,abs(x)))*(1.-smoothstep(.02,.11,uv.y));' +
      'float n=smoothstep(-.1,.45,fbm3(vec2(x*2.6,t*1.1))+.6*fbm3(vec2(x*8.,t*2.7+4.)));' +
      'float lost=d.r*(1.-exp(-dt*cool*(1.+2.2*uv.y)));d.r-=lost;d.g=d.g*exp(-dt*.35)+lost*.55;' +
      'd.r=mix(d.r,1.7*n*(1.-.5*x*x),clamp(bed*amt*dt*14.,0.,1.));o=d;}',
    show: N + 'uniform sampler2D dye;uniform vec2 res;uniform float t,amt;void main(){float asp=res.x/res.y;vec4 d=texture(dye,uv);' +
      'float h=d.r;float skin=smoothstep(.04,.16,h)*(1.-smoothstep(.16,.5,h));' +
      'vec3 col=heatRamp(smoothstep(.03,1.,h)*1.02)*1.55+heatRamp(.5)*skin*.22;' +
      'vec2 p=vec2((uv.x-.5)*asp,uv.y);float dd=length(vec2(p.x*.75,p.y));float flick=.8+.3*fbm3(vec2(t*2.3,1.7));' +
      'col+=vec3(1.,.4,.13)*min(d.g,1.5)*exp(-dd*2.3)*.42*flick;col+=vec3(1.,.33,.09)*exp(-dd*3.4)*.14*flick*amt;' +
      'o=vec4(col,1.);}',
    // For baking: the raw fields, not a picture. Left half heat and smoke,
    // right half how far each point moves in one saved frame.
    raw: 'uniform sampler2D dye,vel;uniform vec2 px;uniform float span;void main(){vec2 u=vec2(fract(uv.x*2.),uv.y);' +
      'if(uv.x<.5){vec4 d=texture(dye,u);o=vec4(clamp(d.r,0.,1.),clamp(d.g*.5,0.,1.),0.,1.);}' +
      'else{vec2 m=texture(vel,u).xy*px*span;o=vec4(clamp(m*8.+.5,0.,1.),0.,1.);}}'
  };

  function Sim(fx, w, h, o) {
    o = o || {};
    this.fx = fx; this.o = o;
    var vw = o.grid || 192, vh = Math.round(vw * h / w), k = o.fine || 2;
    this.asp = w / h;
    this.vel = fx.pair(vw, vh); this.dye = fx.pair(vw * k, vh * k); this.prs = fx.pair(vw, vh);
    this.cur = fx.target(vw, vh); this.dv = fx.target(vw, vh);
    this.px = [1 / vw, 1 / vh];
    this.p = {}; for (var n in S) this.p[n] = fx.prog(S[n]);
    this.ptr = [0.5, -1]; this.pv = [0, 0];
    this.iters = o.iters || 22;
  }
  Sim.prototype.step = function (t, dt, amt) {
    var fx = this.fx, p = this.p, px = this.px, o = this.o, i;
    fx.draw(p.curl, this.cur, { vel: this.vel.read, px: px });
    fx.draw(p.force, this.vel.write, {
      vel: this.vel.read, curl: this.cur, dye: this.dye.read, px: px, dt: dt, t: t, asp: this.asp,
      swirl: o.swirl === undefined ? 2.5 : o.swirl, lift: (o.lift || 3.6) / px[1], gust: (o.gust === undefined ? 0.012 : o.gust) / px[0],
      calm: o.calm === undefined ? 2.6 : o.calm, ptr: this.ptr, pv: [this.pv[0] / px[0], this.pv[1] / px[1]], pr: 0.004
    });
    this.vel.swap(); this.pv = [0, 0];
    fx.draw(p.div, this.dv, { vel: this.vel.read, px: px });
    for (i = 0; i < this.iters; i++) { fx.draw(p.jacobi, this.prs.write, { p: this.prs.read, div: this.dv, px: px }); this.prs.swap(); }
    fx.draw(p.grad, this.vel.write, { p: this.prs.read, vel: this.vel.read, px: px }); this.vel.swap();
    fx.draw(p.advect, this.vel.write, { vel: this.vel.read, src: this.vel.read, px: px, dt: dt, keep: Math.exp(-dt * (o.drag === undefined ? 0.9 : o.drag)) }); this.vel.swap();
    fx.draw(p.advect, this.dye.write, { vel: this.vel.read, src: this.dye.read, px: px, dt: dt, keep: 1 }); this.dye.swap();
    fx.draw(p.burn, this.dye.write, { dye: this.dye.read, dt: dt, t: t, cool: o.cool || 1.3, width: o.width || 0.5, amt: amt, asp: this.asp, cx: 0.5 }); this.dye.swap();
  };
  // The pointer pushes the air: where it is and how fast it moved, in
  // fractions of the stage.
  Sim.prototype.push = function (x, y, dx, dy) { this.ptr = [x, y]; this.pv = [this.pv[0] + dx * 6, this.pv[1] + dy * 6]; };

  function FluidFire(fx, w, h, o) {
    this.fx = fx; this.hdr = fx.target(w, h); this.sim = new Sim(fx, w, h, o); this.sparks = new Sparks(fx, 700);
    this.T = 0;
    var self = this, c = fx.canvas, last = null;
    c.addEventListener('pointermove', function (e) {
      var r = c.getBoundingClientRect(), x = (e.clientX - r.left) / r.width, y = 1 - (e.clientY - r.top) / r.height;
      if (last) self.sim.push(x, y, x - last[0], y - last[1]);
      last = [x, y];
    });
    c.addEventListener('pointerleave', function () { last = null; });
  }
  FluidFire.prototype.frame = function (t, dt) {
    var amt = Math.min(1, t / 1.5), n = Math.max(1, Math.min(3, Math.round(dt * 60))), i;
    for (i = 0; i < n; i++) { this.sim.step(this.T, 1 / 60, amt); this.T += 1 / 60; }
    this.fx.draw(this.sim.p.show, this.hdr, { dye: this.sim.dye.read, res: [this.hdr.w, this.hdr.h], t: t, amt: amt });
    this.sparks.draw(this.hdr, t, amt, this.sim.vel.read, [this.sim.px[0] * this.sim.asp * 0.12, this.sim.px[1] * 0.12]);
    this.fx.finish(this.hdr, { t: t, bloom: 0.09 });
  };
  root.FluidSim = Sim; root.FluidFire = FluidFire;
})(window);
