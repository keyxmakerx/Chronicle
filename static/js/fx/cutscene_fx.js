// cutscene_fx.js: the cut scene engine's layers drawn on the effects engine
// (window.ChronicleCutsceneFX). The scene engine still draws every layer it
// owns on its 2D canvas; this lays that picture into a float target, draws
// fire, embers, fog and rain and the new scene changes in its place, and
// puts the whole frame through the engine's finish. Where the effects engine
// cannot run, or motion is reduced, attach answers null and the scene engine
// draws everything itself, as before.
(function (root) {
  'use strict';
  if (!root.FX) return;
  var FX = root.FX;

  // The layers this draws instead of the scene engine, and the scene changes
  // it adds to the fade to black (its looks).
  var CLAIMS = { firelight: 1, embers: 1, fog: 1, rain: 1, dust: 1 };
  var CHANGES = ['burn', 'spill', 'sweep', 'dust'];

  var SRC = FX.NOISE + [
    'uniform sampler2D src;uniform float t,asp,letter,bgLook,bgP;',
    'uniform vec4 fire,ember,fog,rain,dust;uniform float fogRise;',
    'float lum(vec3 c){return dot(c,vec3(.3,.6,.1));}',
    // The colour of a heat in a chosen hue: the hue itself when cool,
    // rolling to near white when hot, so any colour burns like fire.
    'vec3 tintRamp(vec3 c,float h){h=max(h,0.);return c*1.7*h*h+vec3(1.,.93,.8)*1.5*pow(h,4.)+c*.25*smoothstep(0.,.2,h);}',
    // A scene change: how much of the black scene covers the page here (a),
    // and the light its edge gives off (rgb), premultiplied.
    'vec4 change(vec2 p){float k=bgP;if(k>=1.)return vec4(0,0,0,1);if(bgLook<.5)return vec4(0);',
    ' if(bgLook<1.5){',
    // Burns away: the edge follows a grain, glows like an ember and chars
    // the page just ahead of it.
    '  float n=fbm(p*3.2)*.5+.5+(uv.x-.5)*.45+fbm(p*17.)*.05;float e=n-mix(-.06,1.06,k);',
    '  float black=1.-smoothstep(0.,.004,e);float charr=(1.-smoothstep(0.,.07,e))*.85;',
    '  vec3 glow=heatRamp(1.-clamp(e/.03,0.,1.))*step(0.,e)*2.4*step(.001,k);',
    '  glow+=vec3(1.,.3,.06)*exp(-max(e,0.)*90.)*.25*step(.001,k);',
    '  float a=max(black,charr);return vec4(glow*(1.-black)+vec3(.06,.025,.006)*charr*(1.-black),max(a,lum(glow)));}',
    ' if(bgLook<2.5){',
    // Ink spills: from the middle, pushed out of round by a slow swirl, with
    // a wet stain spreading through the page ahead of it.
    '  vec2 c=vec2(p.x,p.y-.5);vec2 w=c+vec2(fbm3(c*2.3+3.+t*.05),fbm3(c*2.3+11.-t*.04))*.3;',
    '  float ang=atan(w.y,w.x);float fing=fbm3(vec2(ang*2.2,length(w)*3.-t*.2))*.09;',
    '  float e=length(w)*1.05+fbm(c*15.)*.03-fing-mix(-.1,1.35,k);',
    '  float ink=1.-smoothstep(-.004,.004,e);float stain=smoothstep(.09,0.,e)*step(0.,e)*.45;',
    '  vec3 sheen=vec3(.03,.04,.08)*smoothstep(.06,0.,-e)*step(e,0.);',
    '  return vec4(sheen*ink+vec3(.004,.006,.014)*stain,max(ink,stain));}',
    // A dust storm rolls in: a billowing wall from the left, its front lit
    // amber, grains streaking ahead of it, and the dark left behind it.
    ' if(bgLook>3.5){',
    // Billows: big heads of dust bulge out of the front and roll forward.
    '  vec2 w=vec2(p.x*1.8-t*.5,uv.y*2.2);w+=.8*vec2(fbm3(w*.8+vec2(-t*.2,0.)),fbm3(w*.8+5.+t*.1));',
    '  float roll=fbm(w)*.5+.5;float heads=fbm3(vec2(uv.y*1.7,t*.18))*.22+fbm3(vec2(uv.y*4.,t*.35+4.))*.07;',
    '  float e=uv.x-mix(-.35,1.9,k)+heads+(roll-.5)*.16;',
    '  float body=1.-smoothstep(-.03,.03,e);float deep=1.-smoothstep(-.6,-.05,e);',
    '  vec3 amber=vec3(.55,.28,.09);float end=1.-smoothstep(.85,1.,k);float on=step(.001,k);',
    // Lit from ahead: the billows facing the light glow, the folds stay dark.
    '  float face=clamp((roll-(fbm(w-vec2(.09,.04))*.5+.5))*5.+.5,0.,1.);',
    '  vec3 dc=amber*(.06+.5*face*roll)*(1.-deep)*end;',
    '  float rim=exp(-e*e/.0008)*(.35+.6*face)*on*end;',
    '  float gr=smoothstep(.82,1.,gnoise(vec2(p.x*26.-t*9.,uv.y*110.))*.5+.5)*(1.-smoothstep(0.,.3,abs(e)))*on*end;',
    '  vec3 l=amber*rim*.35+vec3(1.,.75,.45)*gr*.25;float haze=(1.-smoothstep(0.,.45,e))*.45*on;',
    '  return vec4(dc*body+amber*.05*haze*(1.-body)+l,clamp(max(max(body,haze*(1.-body)),lum(l)*.8),0.,1.));}',
    // Light sweeps: a band of light crosses the page and leaves the dark
    // scene behind it.
    ' float e=uv.x*.72+(1.-uv.y)*.25+fbm3(p*2.)*.05-mix(-.16,1.14,k);float s=sin(k*3.14159);',
    ' float black=max(1.-smoothstep(-.06,.02,e),.4*smoothstep(0.,.35,k));',
    ' vec3 l=vec3(1.,.78,.48)*(exp(-e*e/.0006)*1.8+exp(-e*e/.006)*.35)*s;',
    ' l*=.55+.9*fbm3(vec2((uv.x*.25-uv.y*.72)*28.,t*.4));l+=vec3(1.,.9,.75)*exp(-e*e/.0003)*exp(-pow((uv.y-.5)*3.,2.))*.8*s;',
    ' return vec4(l*(1.-black*.6),clamp(max(black,lum(l)*.8),0.,1.));}',
    'void main(){vec2 p=vec2((uv.x-.5)*asp,uv.y);vec3 col=vec3(0);float a=0.;',
    // Heat makes the air above a fire shimmer: what the scene engine drew
    // is read through it.
    ' vec2 off=vec2(gnoise(p*vec2(9.,5.)+vec2(0.,-t*2.2)),gnoise(p*vec2(8.,6.)+vec2(5.,-t*2.)))*.0035*fire.a*(1.-smoothstep(0.,.45,uv.y));',
    ' vec4 ch=change(p);col=ch.rgb;a=ch.a;',
    ' vec4 s=texture(src,uv+off);vec3 sl=s.a>0.?pow(s.rgb/s.a,vec3(2.2))*s.a:vec3(0);',
    // Bright parts of the old drawing are lifted so the finish can bloom them.
    ' float pk=max(sl.r,max(sl.g,sl.b))/max(s.a,.001);sl*=1.+2.2*smoothstep(.3,.95,pk);',
    ' col=sl+col*(1.-s.a);a=s.a+a*(1.-s.a);',
    // Firelight: dark gathers above, flame tips lick up from below the frame,
    // smoke above them catches their light.
    ' if(fire.a>0.){float d=fire.a;vec3 c=fire.rgb;',
    '  float top=.55*d*smoothstep(.3,1.,uv.y);col*=1.-top;a=a+(1.-a)*top;',
    '  float lean=(fbm3(vec2(t*.5,3.))*.5)*.12;float flick=.78+.3*fbm3(vec2(t*2.3,1.7))+.1*fbm3(vec2(t*7.,9.));',
    '  vec2 q=vec2(p.x*9.,uv.y*2.6-t*1.5);vec2 w=vec2(fbm3(q*.5+vec2(0.,t*.25)),fbm3(q*.5+vec2(7.3,-t*.2)));',
    '  float n=fbm(q+w*1.6),n2=fbm(q*2.6+w*2.4+3.1+vec2(0.,-t*.8));',
    // The bed rises in a few places and stays low between them, so tongues
    // stand apart instead of a wall of flame.
    '  float lick=fbm3(vec2(p.x*2.6+w.x,t*.55))*.5+.5;float bed=smoothstep(.2,.75,fbm3(vec2(p.x*1.5+t*.08,t*.12+2.))*.5+.5);',
    '  float y=uv.y/(.07+.2*bed*(.5+.5*lick));',
    '  float f=(1.-y)+(n*1.3+n2*.5)*(.65+.55*min(y,1.5));float vein=.62+.38*smoothstep(-.25,.35,n2+n*.4);float heat=smoothstep(0.,1.25,f)*.78*vein;',
    '  float skin=smoothstep(0.,.08,f)*(1.-smoothstep(.08,.35,f));',
    // Tips cool as they rise instead of carrying a bright rim, so the edge
    // reads as flame thinning into smoke, not a cut-out outline.
    '  float tip=1.-smoothstep(.0,.55,(1.-clamp(f,0.,1.))*smoothstep(.02,.3,uv.y));heat*=mix(.35,1.,tip)*smoothstep(0.,.35,f);',
    '  vec3 fl=(tintRamp(c,heat)*1.1+c*skin*.08)*d*(.8+.2*vein);',
    '  vec2 sm=vec2(p.x*1.3,uv.y*1.1-t*.18);sm+=.6*vec2(fbm3(sm*1.1+t*.05),fbm3(sm*1.1+4.+t*.04));',
    '  float smk=smoothstep(-.1,.55,fbm(sm*1.7))*smoothstep(.1,.3,uv.y)*(1.-smoothstep(.35,.85,uv.y));',
    '  float dd=length(vec2((p.x-lean)*.7,uv.y+.08));',
    '  vec3 glow=c*(exp(-dd*3.2)*.16+exp(-dd*8.)*.22)*flick*d+c*smk*exp(-dd*2.6)*.3*flick*d;',
    '  col+=fl+glow;a=max(a,clamp(lum(fl)*1.5+lum(glow)*1.2,0.,1.));}',
    // Fog: three banks of warped mist at three depths, densest low, lit warm
    // from below when a fire burns.
    ' if(fog.a>0.){float d=fog.a;vec3 c=fog.rgb;float veil=.2*d;col*=1.-veil;a=a+(1.-a)*veil;float tot=0.;vec3 lit=vec3(0);',
    '  for(int i=0;i<3;i++){float fi=float(i);float sp=(fi==1.?-.025:.018+fi*.012);',
    '   vec2 q=vec2(p.x*(1.1+fi*.55)+t*sp*(1.+fi),(uv.y-fogRise)*(2.2+fi*.9)+fi*3.1);',
    '   q+=.55*vec2(fbm3(q*.8+vec2(t*.03,fi)),fbm3(q*.8+vec2(4.2,-t*.025)));',
    '   float hgt=1.-smoothstep(.08+fi*.12,.42+fi*.17,uv.y-fogRise);',
    '   float m=smoothstep(-.15,.55,fbm(q)+.12)*hgt*(.45+fi*.18);',
    '   tot=1.-(1.-tot)*(1.-m*d);lit+=c*m*(.5+.25*fi);}',
    '  lit+=fire.rgb*fire.a*.8*(1.-smoothstep(0.,.5,uv.y))*tot;',
    '  col=col*(1.-tot*.7)+lit*d*.45;a=a+(1.-a)*tot*.7;}',
    // Dust storm: the light drops and turns amber, banks of dust roll past
    // at three depths, each lit on its upwind side and shadowed below, and
    // grains streak by on the wind.
    ' if(dust.a>0.){float d=dust.a;vec3 c=dust.rgb;float gust=.75+.25*fbm3(vec2(t*.3,7.));',
    '  col=mix(col,col*c*1.4,.6*d)*(1.-.65*d);a=a+(1.-a)*.6*d;',
    '  for(int i=0;i<3;i++){float fi=float(i);float sp=(.12+fi*.1)*gust;',
    '   vec2 q=vec2(p.x*(1.2+fi*.6)-t*sp*(2.+fi),uv.y*(1.6+fi*.8)+fi*2.7);',
    '   q+=.7*vec2(fbm3(q*.7+vec2(-t*.15,fi)),fbm3(q*.7+vec2(3.1,t*.1)));',
    '   float hgt=1.-smoothstep(.25+fi*.18,.85+fi*.15,uv.y);',
    '   float m=smoothstep(-.1,.6,fbm(q)+.15)*hgt*(.5+fi*.15);float sh=smoothstep(-.1,.6,fbm(q+vec2(.12,-.1))+.15)*hgt;',
    '   vec3 dc=c*(.18+.55*clamp(m-sh*.7+.3,0.,1.))*(.55+fi*.2);',
    '   col=mix(col,dc,m*d*.8);a=a+(1.-a)*m*d*.8;}',
    // Grains differ in length and brightness, tilt a little and come in
    // gusts, so they read as blown sand rather than an even grid of dashes.
    '  vec2 g=vec2(p.x*5.-t*6.*gust,uv.y*60.+p.x*1.5);vec2 id=floor(g);vec2 f=fract(g);float on=step(.93,hash12(id))*d*(.3+.7*hash12(id+5.))*smoothstep(-.2,.4,fbm3(vec2(p.x*1.5-t*.6,uv.y*3.)));f.x=fract(f.x*(1.+2.*hash12(id+9.)));',
    '  float st=exp(-pow(f.y-.5,2.)*40.)*smoothstep(0.,.7,f.x)*(1.-f.x)*on;',
    '  col+=c*st*.5;a=max(a,clamp(st*.5,0.,1.));}',
    // Rain: an overcast dimming, three depths of streaks (fine and far,
    // heavier and nearer, a few large and soft right at the lens), rings
    // where it lands and a mist low down.
    ' if(rain.a>0.){float d=rain.a;vec3 c=rain.rgb;float dim=.3*d;col*=1.-dim;a=a+(1.-a)*dim;vec3 st=vec3(0);',
    '  for(int i=0;i<3;i++){float fi=float(i);float cols=fi==0.?110.:fi==1.?52.:24.;float rows=fi==0.?7.:fi==1.?4.:2.6;',
    '   float spd=fi==0.?1.15:fi==1.?1.7:2.5;float wid=fi==0.?.06:fi==1.?.08:.07;',
    '   vec2 r=vec2((uv.x-.5)*asp+uv.y*.2,uv.y);vec2 g=vec2(r.x*cols/asp,(r.y+t*spd)*rows);vec2 id=floor(g);vec2 f=fract(g);',
    '   float h=hash12(id+fi*31.);float on=step(h,d*(fi==2.?.18:.75));',
    '   float x=f.x-.5-(hash12(id+7.)-.5)*.6;float y0=hash12(id+3.)*.5;float len=fi==2.?.6:.45;',
    '   float along=(f.y-y0)/len;float body=step(0.,along)*step(along,1.)*pow(1.-along,1.4)*(1.-exp(-along*12.));',
    '   float line=exp(-x*x/(wid*wid*(fi==2.?2.5:1.)));',
    '   st+=c*line*body*on*(fi==0.?.22:fi==1.?.45:.16);}',
    '  st+=fire.rgb*fire.a*.5*(1.-smoothstep(0.,.5,uv.y))*lum(st);',
    '  vec2 gq=vec2(p.x*9.,uv.y*60.);vec2 gid=floor(gq);float gh=hash12(gid);',
    '  float ph=fract(t*(.9+gh)+gh*7.);vec2 gc=fract(gq)-.5;gc.x+=(hash12(gid+2.)-.5)*.6;',
    '  float ring=exp(-pow(length(gc*vec2(1.,.28))-ph*.45,2.)*900.)*(1.-ph)*step(gh,d*.6)*(1.-smoothstep(0.,.1,uv.y));',
    '  float mist=(fbm3(vec2(p.x*3.+t*.2,uv.y*4.))*.5+.6)*(1.-smoothstep(0.,.3,uv.y))*.16;',
    '  vec3 add=st+c*(ring*.5+mist)*d;col+=add;a=max(a,clamp(lum(add)*1.4,0.,1.));}',
    // The glow embers rise out of, caught in slow smoke so it reads as light
    // on haze rather than a flat band.
    ' if(ember.a>0.){vec2 eq=vec2(p.x*2.2,uv.y*3.-t*.12);eq+=.5*vec2(fbm3(eq*.9+t*.05),fbm3(eq*.9+3.-t*.04));float smk=smoothstep(-.25,.45,fbm(eq)*1.2+.1*fbm3(eq*3.1));smk*=smk;vec3 g=ember.rgb*.24*ember.a*(1.-smoothstep(0.,.5-.12*smk,uv.y))*(.15+1.1*smk)*(.85+.15*fbm3(vec2(p.x*2.,t*.7)));col+=g;a=max(a,clamp(lum(g)*1.5,0.,1.));}',
    // Film bars stay black whatever is drawn over them.
    ' if(uv.y<letter||uv.y>1.-letter){col=sl;a=s.a;}',
    ' o=vec4(col,a);}'
  ].join('\n');

  // Embers are drawn one quad each, stretched along the way they move, and
  // added to the frame. A few are large, soft and dim: sparks right at the
  // lens, out of focus.
  var EMBER_VS = ['#version 300 es', 'precision highp float;',
    'uniform float t,asp,amt;out vec2 q;out float heat;out float fade;out float soft;',
    'float h1(float n){return fract(sin(n*127.1+.7)*43758.5453);}',
    'vec2 path(float id,float a,float lens){float r1=h1(id),r2=h1(id+.37),r3=h1(id+.71);',
    ' float x0=(r1-.5)*asp*1.1;float vy=mix(.07,.2,r2)*(1.+lens*.8);float w=a*mix(.9,2.6,r3);',
    ' float x=x0+.05*sin(w+r1*40.)*min(a,3.)+.018*sin(w*2.9+r2*50.)+(r3-.5)*.04*a;',
    ' return vec2(x,-.04+vy*a+.01*sin(w*1.7+r3*30.));}',
    'void main(){float id=float(gl_InstanceID);float lens=step(.93,h1(id+.81));float life=mix(3.,7.,h1(id+.11));',
    ' float tt=t+h1(id+.5)*life;float a=mod(tt,life);float gen=floor(tt/life);float uid=id+gen*977.;',
    ' vec2 p=path(uid,a,lens),p0=path(uid,a-.05,lens);vec2 d=p-p0;float len=length(d);',
    ' vec2 dir=d/max(len,1e-5),nr=vec2(-dir.y,dir.x);float k=a/life;',
    ' float size=lens>.5?mix(.012,.026,h1(uid+.23)):mix(.0018,.0045,h1(uid+.23)*h1(uid+.29))*(1.-.5*k);',
    ' vec2 c=vec2(float(gl_VertexID&1),float((gl_VertexID>>1)&1))*2.-1.;q=c;soft=lens;',
    ' vec2 pos=lens>.5?p+c*size:mix(p0,p,c.y*.5+.5)+dir*c.y*size+nr*c.x*size;',
    ' float tw=.6+.4*sin(tt*mix(8.,21.,h1(uid+.61))+uid);',
    ' heat=mix(1.,.28,pow(k,.7))*tw;fade=smoothstep(0.,.07,k)*(1.-smoothstep(.7,1.,k))*amt*(lens>.5?.07:size/(size+len*.5))*step(h1(uid+.9),amt);',
    ' gl_Position=vec4(pos.x/asp*2.,pos.y*2.-1.,0.,1.);}'].join('\n');
  var EMBER_FS = ['#version 300 es', 'precision highp float;uniform vec3 col;uniform float letter;uniform vec2 res;',
    'in vec2 q;in float heat;in float fade;in float soft;out vec4 o;',
    'void main(){float y=gl_FragCoord.y/res.y;if(y<letter||y>1.-letter)discard;',
    ' float r=length(q);float a=soft>.5?smoothstep(1.,.8,r)*(.6+.4*smoothstep(.5,.95,r)):exp(-q.x*q.x*3.5)*(1.-q.y*q.y);a*=a;',
    ' vec3 c=col*1.7*heat*heat+vec3(1.,.93,.8)*2.4*pow(heat,4.);c*=soft>.5?3.:8.;',
    ' vec3 v=c*a*fade;o=vec4(v,clamp(dot(v,vec3(.3,.6,.1)),0.,1.));}'].join('\n');

  function lin(hex) {
    var n = parseInt(String(hex || '#ffffff').slice(1), 16);
    return [n >> 16 & 255, n >> 8 & 255, n & 255].map(function (v) { return Math.pow(v / 255, 2.2); });
  }

  function Renderer(el, flat, opts) {
    var self = this;
    this.flat = flat;
    this.canvas = flat.ownerDocument.createElement('canvas');
    this.canvas.className = 'cs-cut-canvas';
    this.canvas.setAttribute('aria-hidden', 'true');
    // Built before it joins the page, so a failed build leaves nothing behind.
    this.fx = new FX(this.canvas, { alpha: true });
    try {
      this.pr = this.fx.prog(SRC);
      this.ep = this.fx.prog(EMBER_FS, EMBER_VS);
    } catch (e) {
      var lose = this.fx.gl.getExtension('WEBGL_lose_context');
      if (lose) lose.loseContext();
      throw e;
    }
    flat.parentNode.insertBefore(this.canvas, flat.nextSibling);
    this.srcTex = this.fx.tex(1, 1, { bytes: true });
    this.dead = false;
    this.canvas.addEventListener('webglcontextlost', function (e) { e.preventDefault(); self.lose(); });
    flat.style.visibility = 'hidden';
    this.begin();
  }
  Renderer.prototype.lose = function () {
    if (this.dead) return;
    this.dead = true;
    this.flat.style.visibility = '';
    if (this.canvas.parentNode) this.canvas.parentNode.removeChild(this.canvas);
  };
  Renderer.prototype.claims = function (kind) { return !this.dead && !!CLAIMS[kind]; };
  Renderer.prototype.claimsBackground = function (bg) {
    return !this.dead && bg.kind === 'fade-to-black' && CHANGES.indexOf(bg.params && bg.params.look) >= 0;
  };
  Renderer.prototype.begin = function () {
    this.u = { fire: [0, 0, 0, 0], ember: [0, 0, 0, 0], fog: [0, 0, 0, 0], rain: [0, 0, 0, 0], dust: [0, 0, 0, 0] };
    this.bgLook = 0; this.bgP = 0; this.letter = 0; this.fogRise = 0;
  };
  // A claimed layer for this frame: u is its build-up, alpha its fade.
  Renderer.prototype.layer = function (kind, u, alpha, hex) {
    var k = { firelight: 'fire', embers: 'ember', fog: 'fog', rain: 'rain', dust: 'dust' }[kind];
    var d = Math.max(0, Math.min(1, u)), c = lin(hex), slot = this.u[k];
    d = d * d * (3 - 2 * d) * alpha;
    // Two layers of one kind count as the stronger, in its colour.
    if (d > slot[3]) this.u[k] = [c[0], c[1], c[2], d];
    // Fog rises into place as it builds.
    if (k === 'fog') this.fogRise = -Math.pow(1 - Math.min(1, u), 3) * 0.18;
  };
  Renderer.prototype.background = function (look, p) { this.bgLook = CHANGES.indexOf(look) + 1; this.bgP = p; };
  Renderer.prototype.letterbox = function (frac) { this.letter = Math.max(this.letter, frac); };
  Renderer.prototype.render = function (t) {
    if (this.dead) return;
    var fx = this.fx, gl = fx.gl, W = this.flat.width, H = this.flat.height;
    if (!W || !H) return;
    if (this.canvas.width !== W || this.canvas.height !== H) { this.canvas.width = W; this.canvas.height = H; }
    // The float target is capped, so a large screen costs what a laptop does.
    var sc = Math.min(1, 1600 / W);
    if (!this.hdr || this.hdr.w !== Math.round(W * sc) || this.hdr.h !== Math.round(H * sc)) {
      if (this.hdr) { gl.deleteTexture(this.hdr.tex); gl.deleteFramebuffer(this.hdr.fbo); }
      this.hdr = fx.target(W * sc, H * sc);
    }
    gl.bindTexture(gl.TEXTURE_2D, this.srcTex);
    gl.pixelStorei(gl.UNPACK_PREMULTIPLY_ALPHA_WEBGL, true);
    gl.pixelStorei(gl.UNPACK_FLIP_Y_WEBGL, true);
    gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, gl.RGBA, gl.UNSIGNED_BYTE, this.flat);
    gl.pixelStorei(gl.UNPACK_FLIP_Y_WEBGL, false);
    gl.pixelStorei(gl.UNPACK_PREMULTIPLY_ALPHA_WEBGL, false);
    var u = this.u;
    fx.draw(this.pr, this.hdr, {
      src: this.srcTex, t: t, asp: W / H, letter: this.letter, bgLook: this.bgLook, bgP: this.bgP,
      fire: u.fire, ember: u.ember, fog: u.fog, rain: u.rain, dust: u.dust,
      fogRise: this.fogRise
    });
    if (u.ember[3] > 0) {
      fx.use(this.ep, this.hdr, { t: t, asp: W / H, amt: u.ember[3], col: u.ember.slice(0, 3), letter: this.letter, res: [this.hdr.w, this.hdr.h] });
      gl.enable(gl.BLEND); gl.blendFunc(gl.ONE, gl.ONE);
      gl.drawArraysInstanced(gl.TRIANGLE_STRIP, 0, 4, Math.round(Math.min(420, 160 + W * H * sc * sc / 6000)));
      gl.disable(gl.BLEND);
    }
    fx.finish(this.hdr, { t: t, alpha: true, bloom: 0.12, grain: 0.025, fringe: 0.005, vig: 0.3 });
    // Film bars are cut back to black after the finish, so no glow bleeds onto them.
    var bar = Math.ceil(this.letter * H);
    if (bar > 0) {
      gl.bindFramebuffer(gl.FRAMEBUFFER, null);
      gl.enable(gl.SCISSOR_TEST); gl.clearColor(0, 0, 0, 1);
      gl.scissor(0, 0, W, bar); gl.clear(gl.COLOR_BUFFER_BIT);
      gl.scissor(0, H - bar, W, bar); gl.clear(gl.COLOR_BUFFER_BIT);
      gl.disable(gl.SCISSOR_TEST);
    }
  };
  Renderer.prototype.destroy = function () {
    var lose = this.fx && this.fx.gl.getExtension('WEBGL_lose_context');
    this.dead = true;
    if (lose) lose.loseContext();
    if (this.canvas.parentNode) this.canvas.parentNode.removeChild(this.canvas);
    this.flat.style.visibility = '';
  };

  root.ChronicleCutsceneFX = {
    changes: CHANGES.slice(),
    // The renderer for one showing, or null when the scene engine should
    // draw everything itself: no WebGL2, or motion reduced.
    attach: function (el, flat, opts) {
      opts = opts || {};
      if (opts.reduced || !FX.can()) return null;
      try { return new Renderer(el, flat, opts); } catch (e) { return null; }
    }
  };
})(typeof window !== 'undefined' ? window : globalThis);
