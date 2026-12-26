// cutscene_fx.js: the cut scene engine's layers drawn on the effects engine
// (window.ChronicleCutsceneFX). It draws the dark, every layer and the scene
// changes on one WebGL canvas and puts the frame through the engine's finish;
// the scene engine keeps only the words. Fire, three of the eyes, clouds, dust
// and the night sky start from pictures in cut_tex/ (filmed or painted, grey,
// and coloured here), so a phone looks pictures up instead of working them out;
// the other two eyes are worked out from one picture of an iris.
// Where the effects engine cannot run, or motion is reduced, attach answers
// null and the scene engine draws everything itself.
(function (root) {
  'use strict';
  if (!root.FX) return;
  var FX = root.FX;

  // Pictures sit beside this script, here and in the Foundry module's copy.
  var BASE = (function () {
    var s = root.document && document.currentScript && document.currentScript.src;
    return s ? s.replace(/[^/]*$/, 'cut_tex/') : '/static/js/fx/cut_tex/';
  })();
  var VER = (function () {
    var s = root.document && document.currentScript && document.currentScript.src, m = /\?v=[A-Za-z0-9._-]{1,80}$/.exec(s || '');
    return m ? m[0] : '';
  })();

  // What each layer needs: its switch in the shader, and its pictures. A
  // name ending in * has a half-size copy (_s) for small screens.
  var LAYERS = {
    firelight: { on: 'FIRE', tex: { fireT: 'fire*.webp', fireM: 'fire_m.png', bedT: 'fire_bed.webp' }, paint: 'ground' },
    embers: { on: 'EMBER', tex: {}, paint: 'coals' },
    fog: { on: 'FOG', tex: {}, paint: 'fog' },
    rain: { on: 'RAIN', tex: {} },
    snow: { on: 'SNOW', tex: {}, paint: 'fog' },
    dust: { on: 'DUST', tex: {}, paint: 'dust' },
    stars: { on: 'STARS', tex: { milkyT: 'milky.webp' } },
    lightning: { on: 'STORM', tex: { stormT: 'storm.webp' } },
    sigil: { on: 'SIGIL', tex: {}, paint: 'stone' },
    eye: { on: '', tex: {} },
    letterbox: { on: '', tex: {} }
  };
  // Painted grey pictures, all one size, held as the slices of one texture so
  // a full scene stays within the sixteen a phone can read at once. ALONE names
  // the layers that already give a scene its place: with one of them the
  // painted wall or ground is left out.
  var PAINTS = ['stone', 'ground', 'coals', 'char', 'dust', 'fog'];
  var ALONE = {
    stone: ['firelight', 'stars', 'lightning', 'embers', 'rain', 'snow', 'eye', 'film'],
    coals: ['firelight', 'eye', 'film'], ground: ['film']
  };
  // The scene changes that start from a painting.
  var CHANGE_PAINT = { burn: 'char', dust: 'dust' };
  // Which paintings a scene needs.
  function paintsOf(scene) {
    var kinds = (scene.overlays || []).map(function (o) { return o.kind; }), bg = scene.background || {}, out = [];
    kinds.forEach(function (k) {
      var n = LAYERS[k] && LAYERS[k].paint;
      if (n && !(ALONE[n] || []).some(function (x) { return kinds.indexOf(x) >= 0; })) out.push(n);
    });
    var c = bg.kind === 'fade-to-black' && CHANGE_PAINT[bg.params && bg.params.look];
    if (c) out.push(c);
    return PAINTS.filter(function (n) { return out.indexOf(n) >= 0; });
  }
  // The eyes: a number for the shader, and whether each is worked out in it
  // (DARK, from one picture of an iris) or starts from a film (FILM).
  var EYES = { original: [0, 'DARK'], sky: [1, 'DARK'], god: [2, 'FILM'], remnant: [3, 'FILM'], plain: [4, 'FILM'] };
  function eyeOf(o) { return EYES[o && o.eye] || EYES.original; }
  var POWER = { none: 0, steady: 1, overwhelming: 2.1 };
  var SPARKS = { none: 0, few: 14, many: 60 };
  // How lively an eye is: how long it holds a look, how far it glances, the
  // seconds between blinks, and how much its pupil moves.
  var LIFE = { calm: [2.2, 0.5, 7, 0.6], awake: [1, 1, 4.4, 1], restless: [0.5, 1.2, 2.9, 1.5] };
  var CHANGES = ['burn', 'spill', 'sweep', 'dust'];

  // The noise the scene shader reads: a seamless tile worked out once, so
  // mist and smoke cost a few look-ups a pixel instead of hundreds of sums.
  var TILE = FX.NOISE + [
    'float g(vec2 p,float n,float s){vec2 i=floor(p),f=fract(p);vec2 u=f*f*f*(f*(f*6.-15.)+10.);',
    '#define H(q) (hash22(mod(i+q,n)+s)*2.-1.)',
    ' return mix(mix(dot(H(vec2(0)),f),dot(H(vec2(1,0)),f-vec2(1,0)),u.x),mix(dot(H(vec2(0,1)),f-vec2(0,1)),dot(H(vec2(1)),f-vec2(1)),u.x),u.y)*1.4;}',
    'float f(vec2 p,float s,int k){float a=.5,v=0.,n=8.;p*=n;for(int i=0;i<k;i++){v+=a*g(p,n,s+float(i)*19.);p*=2.;n*=2.;a*=.5;}return v;}',
    'void main(){o=vec4(f(uv,1.,6),f(uv,71.,3),f(uv,131.,6),1.);}'
  ].join('\n');

  // The scene shader. Only the parts a scene uses are compiled (the #ifdefs),
  // so a scene with one fire on black does not pay for the rest.
  var SRC = FX.NOISE + [
    'uniform sampler2D nz,bedT,fireT,fireM,milkyT,stormT,eyeT,eyeM,eyeO,irisT,sigT,boltT;',
    'uniform float t,asp,letter,bgLook,bgP,dim,seed;',
    'uniform vec4 fire,ember,fog,rain,dust,snow,stars,storm,sigil,eye;uniform vec4 has,has2;',
    'uniform float fogRise,flash,boltOn,own,unseen;uniform vec4 fireBox;uniform vec4 eyeBox;uniform vec4 eyeSt;uniform vec4 eyeC;uniform vec4 eye2;uniform vec4 eyeK;uniform vec4 eyeP;uniform vec4 eyeG;uniform vec4 eyeH;uniform vec4 sigBox;uniform vec4 sigP;uniform float sigTurn;uniform vec4 fall;',
    '#ifdef PAINT',
    'precision highp sampler2DArray;uniform sampler2DArray paint;uniform vec4 drawnA,drawnB;',
    // A painting, tiled either as it is (P) or mirrored at each edge (PM).
    'float P(vec2 u,float l){return texture(paint,vec3(u,l)).r;}float PM(vec2 u,float l){return texture(paint,vec3(1.-abs(fract(u*.5)*2.-1.),l)).r;}float PB(vec2 u,float l,float b){return texture(paint,vec3(1.-abs(fract(u*.5)*2.-1.),l),b).r;}',
    '#endif',
    'float lum(vec3 c){return dot(c,vec3(.3,.6,.1));}',
    'float N(vec2 p){return texture(nz,p*.125).r;}float N3(vec2 p){return texture(nz,p*.125).g;}',
    // The colour of a heat in a chosen hue, as filmed fire has it: deep and
    // reddened when dim, the hue itself in the middle, paler when bright.
    'vec3 hot(vec3 c,float v){c/=max(max(c.r,c.g),max(c.b,.001));vec3 lo=c*c;return mix(mix(lo,c,smoothstep(.05,.45,v)),mix(c,vec3(1.,.95,.86),.62),smoothstep(.45,1.,v));}',
    // One picture of a flipbook, and the one between two: each is slid along
    // the movement saved for it, so few pictures still move smoothly.
    'vec2 cell(vec2 u,float i,vec2 g){float c=mod(i,g.x),r=floor(i/g.x);return vec2((c+u.x)/g.x,(g.y-1.-r+u.y)/g.y);}',
    'float flip(sampler2D T,sampler2D M,vec2 u,float f,vec2 g,float n,vec2 e){float i=floor(f),k=f-i,j=i+1.;if(n>0.){i=mod(i,n);j=mod(j,n);}else j=min(j,-n-1.);u=clamp(u,e,1.-e);',
    ' vec2 m=(textureLod(M,cell(clamp(u,.07,.93),i,g),0.).rg*255.-128.)/127.*.12;',
    ' return mix(textureLod(T,cell(clamp(u-m*k,e,1.-e),i,g),0.).r,textureLod(T,cell(clamp(u+m*(1.-k),e,1.-e),j,g),0.).r,k);}',
    // A scene change: how much of the black scene covers the page here (a),
    // and the light its edge gives off (rgb), premultiplied.
    'vec4 change(vec2 p){float k=bgP;if(k>=1.)return vec4(0,0,0,1);if(bgLook<.5)return vec4(0);',
    ' if(bgLook<1.5){',
    // Burns away: heavy paper chars ahead of a thin, broken line of fire. The
    // edge runs along the flakes of the painted char, and smoke lifts off it.
    '  float n=N(p*1.5)*.30+N(p*4.5+2.)*.13+.5+(uv.x-.5)*.62+N(p*23.)*.018;float fl=.5;',
    '#ifdef BURN',
    '  fl=mix(.5,P(p*.62+vec2(.1,.3),L_CHAR),drawnA.w);n+=(fl-.45)*.10*drawnA.w;',
    '#endif',
    '  float on=step(.001,k),e=n-mix(-.12,1.20,k);float black=1.-smoothstep(0.,.005,e);float patchy=smoothstep(-.35,.35,N(p*5.+vec2(0.,t*.35))+.35*N(p*19.-t*.4));',
    // Just ahead of the fire the page is black flakes; further out it browns.
    '  float charr=1.-smoothstep(.015,.085+.05*fl,e),scorch=1.-smoothstep(.03,.24,e);vec3 ash=vec3(.052,.040,.034)*pow(fl*1.7,2.6);',
    '  float heat=exp(-max(e,0.)*13.)*patchy;vec3 lit=ash+vec3(1.,.26,.05)*heat*fl*fl*.30;',
    '  float line=exp(-pow(e/(.0045+.006*patchy),2.))*(.25+1.1*patchy);float seam=exp(-pow((fl-.33)/.022,2.))*smoothstep(.11,.01,e)*step(0.,e)*patchy;',
    '  vec3 glow=(heatRamp(clamp(line*.86,0.,1.))*line*1.9+vec3(1.,.22,.03)*seam*.55)*on;',
    '  vec2 sq=vec2(p.x*2.1-t*.10,uv.y*1.5-t*.42);sq+=.5*vec2(N3(sq+t*.1),N3(sq+5.));float smo=smoothstep(-.05,.6,N(sq))*exp(-abs(e-.02)*5.5)*on*sin(min(k,1.)*3.1416);',
    '  float cover=max(charr*.97,scorch*.62)*on;vec3 page=mix(vec3(.030,.014,.006)*scorch*.5,lit,charr)*on;',
    '  vec3 c0=mix(page*(1.-black),vec3(.050,.045,.042)*(1.+1.3*heat),smo*.45*(1.-black*.55));float a=max(black,cover);a=a+(1.-a)*smo*.5;',
    '  return vec4(c0+glow*(1.-black*.7),max(a,min(lum(glow),1.)));}',
    ' if(bgLook<2.5){',
    // Ink spills: from the middle, pushed out of round by a slow swirl, with
    // a wet stain spreading through the page ahead of it.
    '  vec2 c=vec2(p.x,p.y-.5);vec2 w=c+vec2(N3(c*2.3+3.+t*.05),N3(c*2.3+11.-t*.04))*.3;',
    '  float ang=atan(w.y,w.x);float fing=N3(vec2(ang*2.5465,length(w)*3.-t*.2))*.09;',
    '  float e=length(w)*1.05+N(c*15.)*.03-fing-mix(-.1,1.35,k);',
    '  float ink=1.-smoothstep(-.004,.004,e);float stain=smoothstep(.09,0.,e)*step(0.,e)*.45;',
    '  vec3 sheen=vec3(.004,.004,.005)*smoothstep(.06,0.,-e)*step(e,0.);',
    '  return vec4(sheen*ink+vec3(.0006,.0004,.0004)*stain,max(ink,stain));}',
    // A dust storm rolls in: a billowing wall from the left, its front lit
    // amber, grains streaking ahead of it, and the dark left behind it.
    ' if(bgLook>3.5){',
    // The front is a wall of swelling heads, one above the other, painted
    // inside; nearer ones overtake it low down.
    '  float on=step(.001,k),end=1.-smoothstep(.86,1.,k),body=0.,face=0.,F=mix(-.12,1.,k)*(asp+1.15);',
    '#ifdef WALL',
    '  for(int i=0;i<2;i++){float fi=float(i),w=1.15+fi*.45,lob=-1.;float rows=6.5-fi*2.;for(int j=-1;j<2;j++){float c=floor(uv.y*rows)+float(j);vec2 h=hash22(vec2(c+3.,fi*7.+2.));float rr=(.60+.55*h.y)/rows*(1.+.06*sin(t*1.7+h.x*6.));float dy=uv.y-(c+.5+(h.x-.5)*.5)/rows;lob=max(lob,sqrt(max(rr*rr-dy*dy,0.))*.85+(h.x-.5)*.26-step(rr,abs(dy)));}',
    '   vec2 q=vec2((F-(p.x+asp*.5)-fi*.18*sin(k*3.1416))/w+.20+fi*.33,(uv.y*.62+fi*.10+.02-t*.03*(1.+fi))/w*1.1);q+=vec2(.022,.026)*vec2(N3(q*5.+vec2(t*.5,fi)),N3(q*5.+vec2(3.,-t*.6)));float s=PM(q,L_DUST)*drawnB.x;',
    '   float in_=F-(p.x+asp*.5)-fi*.18*sin(k*3.1416)-.14+lob+N(p*5.+vec2(-t*.6,fi))*.050+N(p*17.+vec2(-t*1.1,fi))*.016+(s-.4)*.12;float m=smoothstep(-.012,.045,in_)*drawnB.x;float up=i==0?1.:smoothstep(.62,.30,uv.y+.1*N3(vec2(p.x*3.,t*.3)));m*=up;',
    '   float rim=.55+.75*smoothstep(.0,.16,in_)*smoothstep(.75,.2,in_)+.25*smoothstep(.05,.0,in_);face=mix(face,(s*s*1.10+.16*s+.07)*rim,m);body=max(body,m);}',
    '#endif',
    '  float x=F-(p.x+asp*.5);float plain=smoothstep(-.02,.10,x+N3(vec2(uv.y*2.,t*.3))*.2);body=max(body,plain*smoothstep(.25,.6,x));float deep=smoothstep(.45,1.0,x);',
    '  vec3 amber=vec3(.50,.27,.115);vec3 dc=(amber*face*.62+amber*amber*.05)*(1.-deep)*end;',
    '  float ahead=exp(-max(-x,0.)*3.2)*.55*on*end;float gr=smoothstep(.86,1.,gnoise(vec2(p.x*22.-t*11.,uv.y*120.))*.5+.5)*exp(-max(-x,0.)*2.2)*on*end*(1.-deep);',
    '  float a=max(body,ahead*(1.-body));return vec4(dc*body+amber*.075*ahead*(1.-body)+vec3(1.,.75,.45)*gr*.16,clamp(max(a,step(1.,k)),0.,1.));}',
    // Light sweeps: a light crosses the page and leaves the dark behind it.
    // It is a shaft of light through dusty air: many uneven rays along its
    // length, dust turning in it, and motes that shine only while it passes.
    ' vec2 along=vec2(uv.x*.28-uv.y*.74,uv.x*.72+(1.-uv.y)*.25);float e=along.y+N3(p*1.4)*.035-mix(-.30,1.28,k);float s=sin(k*3.14159);',
    ' float black=max(1.-smoothstep(-.20,.02,e),.45*smoothstep(0.,.4,k));',
    ' float ray=.18+.95*smoothstep(-.3,.6,N3(vec2(e*13.+3.,along.x*.7+t*.05)))*(.45+.75*smoothstep(-.4,.5,N(vec2(e*41.,along.x*1.1-t*.04))));',
    ' vec2 dq=p*2.2+vec2(t*.10,-t*.06);dq+=.6*vec2(N3(dq+t*.08),N3(dq+6.));float dus=.40+.95*smoothstep(-.4,.6,N(dq)+.35*N(dq*3.1));',
    ' float env=exp(-e*e/.012)+.30*exp(-e*e/.06);vec3 l=vec3(1.,.80,.52)*env*ray*dus*.80*s;',
    ' if(env>.02)for(int i=0;i<2;i++){float fi=float(i);vec2 z=(p+vec2(t*.018,t*-.012)*(1.+fi)+.02*vec2(N3(p*3.+t*.12),N3(p*3.+4.+t*.1)))*(9.+fi*9.);vec2 id=floor(z),f=fract(z)-.5,h=hash22(id+fi*31.);f-=(h-.5)*.7;float b=hash12(id+9.+fi);l+=vec3(1.,.88,.68)*exp(-dot(f,f)/(.0010+.0022*b*b))*step(.66,b)*(.15+1.1*b*b)*env*s*(.6+.4*sin(t*2.+h.x*30.));}',
    ' return vec4(l,clamp(max(black,lum(l)*1.1),0.,1.));}',
    '#ifdef EYEFILM',
    // Where the lids meet the eye in the film, as (upper edge, lower edge) in
    // the picture, for how open it is: one curve shut, parting into two.
    'float P4(float x,vec4 k,float e){return k.x+x*(k.y+x*(k.z+x*(k.w+x*e)));}',
    'vec2 lids(float x,float o){x=x*2.-1.;float C,U,L,u,l;if(eyeC.w>.5){C=P4(x,vec4(.4406,-.0588,.2377,-.2685),-.4112);U=P4(x,vec4(.8027,-.1218,-.5655,-.0359),-1.4);L=P4(x,vec4(.2655,.0967,.4072,-1.2142),1.2516);u=1.-pow(1.-o,1.9);l=min(1.,o*1.7);}',
    ' else{C=P4(x,vec4(.3779,-.0649,.254,-.0754),-.4311);U=P4(x,vec4(.6806,.0047,-.5133,-.0149),-.1964);L=P4(x,vec4(.1883,.0054,.5881,-.3647),.262);u=min(1.,o*2.05);l=min(1.,o*1.9);}U=mix(C,max(U,C),u);L=mix(C,min(L,C),l);float k=smoothstep(.34,.548,x)*step(0.,x)+smoothstep(-.44,-.536,x),m=mix(U,L,.45);return vec2(mix(U,m,min(k*k,1.)),mix(L,m,min(k*k,1.)));}',
    'float slitD(vec2 e){float y=abs(e.y)/.108;return y<1.?(abs(e.x)-.021*(1.-y*y))*.95:length(vec2(e.x,(y-1.)*.108));}',
    '#endif',
    'void main(){vec2 p=vec2((uv.x-.5)*asp,uv.y);vec3 col=vec3(0),bolt=vec3(0);float a=dim;',
    ' vec4 ch=change(p);col=ch.rgb;a=max(a,ch.a);float flick=.8+.3*N3(vec2(t*2.3,1.7))+.12*N3(vec2(t*7.,9.));',
    // Night sky: a photographed Milky Way laid across the screen, and stars
    // on top that come out one at a time and twinkle; now and then one falls.
    '#ifdef STARS',
    ' {float d=stars.a;vec3 c=mix(vec3(1),stars.rgb,.5);float s=sqrt(asp*asp+1.);vec2 q=vec2(p.x,p.y-.55);float an=atan(asp<1.?1.1:.42);q=mat2(cos(an),-sin(an),sin(an),cos(an))*q;',
    '  vec3 m=texture(milkyT,vec2(q.x/2.9+.62+t*.0006,clamp(q.y/.95+.5,.01,.99))).rgb;m=pow(m,vec3(2.2))*has.z;m*=smoothstep(.5,.2,abs(q.y));m=mix(vec3(lum(m)),m,.55);',
    '  col+=m*c*.13*smoothstep(.35,1.,d);col+=vec3(.006,.009,.018)*d*(1.-uv.y*.4);',
    '  for(int i=0;i<3;i++){float fi=float(i),sc=fi==0.?9.:fi==1.?20.:38.;vec2 g=(p+vec2(t*.0009,0.))*sc+fi*7.3;vec2 id=floor(g),f=fract(g)-.5;vec2 r=hash22(id+3.1);float h=hash12(id+fi*9.);',
    '   f-=(r-.5)*.8;float on=smoothstep(h,h+.08,d*1.08)*step(fi==0.?.62:.45,hash12(id+21.));float b=pow(hash12(id+5.),fi==0.?1.5:4.);float z=(fi==0.?.022:.045)*(.6+b);',
    '   float tw=.65+.35*sin(t*(1.+4.*r.x)+r.y*40.)*sin(t*.7+r.x*30.);float l=exp(-dot(f,f)/(z*z));',
    '   if(fi==0.)l+=.05*b*(exp(-abs(f.x)*60.)*exp(-abs(f.y)*9.)+exp(-abs(f.y)*60.)*exp(-abs(f.x)*9.));',
    '   col+=mix(c,mix(vec3(1.,.75,.5),vec3(.6,.75,1.),r.x),.5)*l*(.12+1.6*b)*tw*on;}',
    '  if(fall.w>0.){vec2 dd=normalize(vec2(.88,-.47));vec2 e=p-fall.xy;float al=dot(e,dd),pe=dot(e,vec2(dd.y,-dd.x));float tr=smoothstep(-.26,0.,al)*step(al,.002);col+=vec3(.9,.95,1.)*tr*tr*exp(-pe*pe/3e-6)*2.5*fall.w*d;}',
    '  a=max(a,d*step(.0001,d));}',
    '#endif',
    // Storm: a painted cloud base stirring slowly overhead, almost black
    // until a strike lights it from inside, brightest round the bolt.
    '#ifdef STORM',
    ' {float d=storm.a;vec3 c=storm.rgb;float k=.9/max(1.,asp/1.79);vec2 q=vec2(.5+p.x*k/1.79+.02*sin(t*.05),.5+(uv.y-.5)*k);',
    '  q+=vec2(.012,.02)*vec2(N3(q*vec2(5.,3.)+t*.05),N3(q*vec2(5.,3.)+4.-t*.05));float cl=smoothstep(.04,.95,texture(stormT,q).r)*has.w;',
    '  float stir=.55+.45*N3(vec2(t*.6+seed,2.));float top=smoothstep(.05,.8,uv.y);',
    '  a=max(a,.94*d);col*=1.-.75*d;vec3 cold=c*(.016+.03*stir)*cl*(.25+.75*top);',
    '  float far=length((p-vec2(fall.x,.85))*vec2(.8,1.));float lit=flash*(.05+1.1*exp(-far*3.4));',
    '  col+=(cold+c*lit*cl*cl*(.2+.8*top)*.55+c*flash*.008)*d;',
    '  vec2 bu=vec2((p.x-fall.x)/1.1+.5,uv.y);float bi=smoothstep(.55,.4,abs(p.x-fall.x));float b=texture(boltT,bu).r,g=textureLod(boltT,bu,4.).r*.5+textureLod(boltT,bu,5.5).r*.6+textureLod(boltT,bu,7.).r*.5;bolt=(mix(c,vec3(1),.75)*b*b*5.+c*g*.75)*bi*boltOn*d;col+=bolt;}',
    '#endif',
    // Magic circle: lines cut into dark stone and filled with light. The
    // painted seal (drawn once, see paintSigil) holds its four parts in its
    // channels, so each can arrive and turn by itself.
    '#ifdef SIGIL',
    ' {vec2 q=(p-sigBox.xy)/sigBox.z;float rock=.5;',
    '#ifdef STONE',
    '  rock=mix(.5,P(p*.95+.13,L_STONE),drawnA.x);',
    '#endif',
    '  float r=length(q),an=atan(q.x,q.y)/6.28318+.5;float st=sin(sigTurn),ct=cos(sigTurn);',
    '  if(r<1.35){vec2 u1=mat2(ct,-st,st,ct)*q,u2=mat2(ct,st,-st,ct)*q;vec4 s0=texture(sigT,q/2.4+.5),s1=texture(sigT,u1/2.4+.5),s2=texture(sigT,u2/2.4+.5);',
    '   q+=.007*vec2(N(q*7.),N(q*7.+4.));',
    '   float w=.02;float k0=s0.r*smoothstep(an-w,an,sigP.x*1.03),k1=s1.g*smoothstep(an-w,an,sigP.w*1.03),k2=s2.b*smoothstep(r,r+.12,sigP.z*1.12);',
    '   float mol=.62+.55*N(q*5.+vec2(t*.09,-t*.13))+.35*N(q*17.-t*.2);float l=(k0+k1*(.75+.35*N3(vec2(an*40.,t*1.4)))+k2*.85)*clamp(mol,.12,1.3);',
    '   vec3 c=sigil.rgb/max(max(sigil.r,sigil.g),max(sigil.b,.001));l*=sigil.a;',
    // The lines are cut in the stone: they break at its chips and well up in
    // its hollows, and their light falls on the slabs around.
    '   l*=smoothstep(.12,.46,rock+.16*N(q*9.)+.05)*1.12;',
    '   col+=c*l*.95+mix(c,vec3(1),.7)*pow(l,3.)*1.5;',
    '   float sm=N(q*1.6+vec2(0.,-t*.12)+.5*N3(q*1.3+t*.04))*.5+.5;float ed=smoothstep(1.35,.95,r);col+=c*(sm*sm*exp(-abs(r-.86)*4.5)*.07*sigP.x+exp(-r*2.2)*.03*sigP.z)*ed*sigil.a;}',
    '#ifdef STONE',
    '  {vec3 c=sigil.rgb/max(max(sigil.r,sigil.g),max(sigil.b,.001));float near=exp(-abs(r-.88)*3.1)*.85*sigP.x+exp(-r*2.6)*.7*sigP.z+exp(-max(r-1.,0.)*1.25)*.22*sigP.x;float pul=.75+.35*N3(vec2(atan(q.y,q.x)*1.2732,t*.35));',
    '   float smk=smoothstep(-.1,.6,N(vec2(p.x*2.2+.3*N3(p*2.+t*.1),p.y*1.8-t*.16)))*exp(-r*.9)*sigP.x;col+=(mix(vec3(lum(c)),c,.72)*pow(rock*1.55,2.4)*near*pul*.17+c*smk*.030)*sigil.a*drawnA.x;}',
    '#endif',
    '  }',
    '#endif',
    '#ifdef EYEDARK',
    // The eye in the dark: two lids, a wet ball between them and an iris set
    // back in it, all worked out here so that every part can move. eyeG is
    // (where it looks, how wide the pupil is, how open the lids are); eyeH is
    // (the seam's reach, its light, how sharp the iris picture reads, flash).
    ' if(eyeK.x<1.5){vec2 e=(p-eyeBox.xy)/eyeBox.z;float d=eye.a;vec3 c=eye.rgb/max(max(eye.r,eye.g),max(eye.b,.001));vec3 c2=eye2.rgb/max(max(eye2.r,eye2.g),max(eye2.b,.001));',
    '  float A=.315,xn=e.x/A,ax=min(abs(xn),1.),op=eyeG.w;e.y-=.026*xn;float wn=.0016*N(vec2(e.x*26.,3.))+.0007*N(vec2(e.x*70.,8.));float pu=pow(1.-ax*ax,.80)*(1.-.20*xn),pl=pow(1.-ax*ax,1.05)*(1.+.22*xn),pf=1.-ax*ax;float Y0=-.046*pl;',
    '  float up=mix(Y0,(.128+wn*2.)*pu+eyeG.y*.34*pf,op),lo=mix(Y0,-(.112+wn)*pl+eyeG.y*.14*pf,smoothstep(0.,.75,op));',
    '  float sl=.30*ax*2.*(.75+.25*op);float gd=max(e.y-up,lo-e.y);float gs=mix(sqrt(1.+sl*sl*3.),1.,smoothstep(.0,.05,abs(gd)));gd/=gs;if(abs(xn)>1.)gd=length(vec2(abs(e.x)-A,e.y));float w=.0016;float ins=smoothstep(w,-w,gd);',
    // The ball. The iris sits a little behind the clear front, so it slides
    // less than the front does when the eye turns.
    '  vec2 g=eyeG.xy,v=e-g;float gl=length(g)+1e-4;vec2 gn=g/gl;float al=dot(v,gn);v+=gn*al*(1./(1.-gl*gl*9.)-1.)*.9;float RI=.137;v.y+=.004;vec2 q=v/RI;float r=length(q),th=atan(q.y,q.x),cs=cos(th),sn=sin(th);',
    '  float pw=mix(.075,.40,eyeG.z),ph=mix(.80,.66,eyeG.z);float k=pw*sn*sn/(ph*ph),ac=abs(cs)+1e-3;float b=eyeC.w>.5?2.*pw/(ac+sqrt(ac*ac+4.*k*pw)):mix(.20,.50,eyeG.z);',
    '  float ti=clamp((r-b)/(1.-b),0.,1.);float u=th/6.28318;',
    '  float te=textureLod(irisT,vec2(u,1.-ti*.96-.02),eyeH.z).r*has2.x,tb=textureLod(irisT,vec2(u+.004,1.-ti*.96+.03),eyeH.z+.6).r*has2.x;float fib=N(vec2(u*192.,ti*1.6+2.))*.5+N(vec2(u*448.,ti*2.5))*.5;',
    '  float relief=clamp(1.+(te-tb)*2.2,.3,2.);float I=pow(te,2.3)*relief*(1.+.45*fib);',
    // Light entering from above gathers on the far side of the iris.
    '  vec2 hl=vec2(-.050,.062)+g*.45;float ca=.55+.75*smoothstep(-.7,.9,dot(q,normalize(-hl)))*smoothstep(.1,.8,r);float wel=.5+.5*N(vec2(u*16.,ti*1.1-t*.22)+.4*N3(vec2(u*16.,t*.15)));',
    '  float rin=1.-smoothstep(.0,.30,ti),limb=smoothstep(1.02,.80,r);vec3 col0=mix(c,c2,rin*.75);vec3 ir;',
    '  if(eyeK.x<.5){float f=I*(.45+.75*wel)*ca*(1.+.9*eyeH.w)*.80+.012+.035*rin;ir=hot(col0,clamp(f*.95,0.,1.))*(f*.95+f*f*1.1);}',
    // The night-sky eye: a galaxy wound round the pupil. The fibres of the
    // iris comb it, so the sky is what this iris is made of.
    '  else{float wd=th*2.-log(r+.12)*3.4-t*.10;float arm=pow(.5+.5*cos(wd),1.6);vec2 sp=vec2(cos(th+.9*log(r+.12)-t*.05),sin(th+.9*log(r+.12)-t*.05))*r;float du=N(sp*3.2+3.)*.5+.5,df=N(sp*9.)*.5+.5;float dens=(arm*.85+.15)*mix(.35,1.25,du)*mix(.7,1.2,df);',
    '   float f=dens*(.20+1.05*I)*ca*.72;vec3 cc=mix(mix(c2,vec3(1.,.93,.82),.35),c,smoothstep(.12,.75,ti));cc=mix(cc,mix(c,vec3(.75,.25,.85),.45),smoothstep(.55,.9,du)*.5*smoothstep(.2,.6,ti));ir=cc*(f*.95+f*f*1.0)+cc*pow(rin,2.)*.35;',
    '   for(int i=0;i<3;i++){float fi=float(i),sc=i==0?7.:i==1?13.:23.;vec2 z=(sp-g*(.6+.5*fi))*sc+fi*4.7;vec2 id=floor(z),fr=fract(z)-.5;vec2 h=hash22(id+3.+fi);fr-=(h-.5)*.7;float bb=pow(hash12(id+7.),2.5);float tw=.75+.25*sin(t*(1.+2.*h.x)+h.y*30.);ir+=mix(vec3(1.),c,.25)*exp(-dot(fr,fr)/(.0022*(1.+fi*1.4)*(.6+bb)))*(.25+2.6*bb)*tw*step(.35,h.y)*smoothstep(1.,.86,r)*smoothstep(.0,.10,ti);}}',
    '  ir*=limb*limb;ir+=c*.05*smoothstep(1.12,.95,r)*(1.-limb);',
    // The pupil is a hole: black, soft at its rim, with a breath of colour.
    '  float hole=smoothstep(-.012,.030,r-b);ir*=hole;ir+=col0*exp(-abs(r-b)*38.)*.10*(1.+2.*eyeH.w)*hole;',
    // The white of the eye, dark and glassy: round, veined, lit by the iris.
    '  float sh=clamp(1.-dot(e/vec2(.36,.22),e/vec2(.36,.22)),0.,1.);vec2 vq=e*vec2(9.,14.)+.7*vec2(N3(e*12.),N3(e*12.+5.));float ve=(smoothstep(.07,.0,abs(N(vq)))+.6*smoothstep(.06,.0,abs(N(vq*2.3+4.))))*smoothstep(.12,.25,abs(e.x-g.x));vec3 scl=(mix(vec3(.5,.55,.55),c,.55)*(.008+.060*sh*sh)+c*exp(-max(r-1.,0.)*4.6)*.055)*(1.-.45*ve)+c*ve*(.020+.075*sh);',
    '  vec3 l=mix(scl,ir,smoothstep(1.06,.985,r));',
    // Shade under the upper lid, then what the wet front mirrors.
    '  float du_=(up-e.y),dl=(e.y-lo);l*=mix(.06,1.,smoothstep(-.004,.052,du_))*mix(.55,1.,smoothstep(-.002,.022,dl));',
    '  vec2 hv=(e-hl)*mat2(.94,-.34,.34,.94);hv+=.0030*vec2(N(e*30.+t*.15),N(e*30.+9.-t*.15));float hd=length(hv/vec2(.0165,.0098))-1.;float win=smoothstep(.10,-.16,hd)*(.70+.30*smoothstep(1.,-1.,hd))+.10*exp(-max(hd,0.)*1.6);',
    '  float s2=exp(-dot(e-(-hl*.9+g*.8),e-(-hl*.9+g*.8))/.00006)*.55;float arc=exp(-pow((length((e-g*.4)/vec2(1.,.92))-.118)/.006,2.))*smoothstep(-.02,-.10,e.y)*(.5+.5*N(vec2(e.x*30.,t*.3)))*.10;',
    '  vec3 wet=mix(vec3(1.),c,.12)*(win*1.15+s2)*smoothstep(.0,.012,du_)+c*arc;float tear=exp(-pow((dl-.0042)/.0022,2.))*(.35+.65*smoothstep(-.2,.6,N(vec2(e.x*38.+t*.12,1.))))*smoothstep(1.,.8,ax);wet+=mix(vec3(.8),c,.5)*tear*.30;l+=wet*op;',
    // The lids: a rim of light that thins and swells, a little of the skin
    // it falls on, and a breath of light lifting off it into the dark.
    '  float o_=max(gd,0.),top=step((up+lo)*.5,e.y);float th_=.0010+.0007*N(vec2(e.x*24.,t*.2));float rim=exp(-pow((gd-.0012)/th_,2.))*(.42+.55*smoothstep(-.35,.5,N(vec2(e.x*9.-t*.25,top*3.+t*.2))))*mix(.55,1.,smoothstep(1.,.55,ax));',
    // The lid has a thickness: a wet inner edge, then skin creased along it.
    '  float edge_=smoothstep(.0,.004,gd)*smoothstep(.0135,.0095,gd);vec2 cu=vec2(e.x*9.,gd*62.);float cr0=N(cu)*.6+N(cu*vec2(2.6,1.9)+3.)*.4,cr1=N(cu+vec2(.0,.45))*.6+N((cu+vec2(0.,.45))*vec2(2.6,1.9)+3.)*.4;float skin=clamp(.62+(cr0-cr1)*2.1+.25*N(e*110.),.08,1.8);',
    '  float fold=exp(-pow((gd-.036-.012*op*pf)/.0042,2.))*top*smoothstep(1.02,.7,ax),bul=exp(-pow((gd-.021-.006*op)/.012,2.))*top;float fall_=exp(-o_*31.)*mix(.75,1.,top);',
    '  vec3 lid=c*skin*fall_*(.105+.13*bul)*mix(.5,1.,min(eyeK.y,1.))*(1.-.85*fold)*(.85+.25*flick)*smoothstep(1.25,.85,abs(xn))+mix(c,vec3(.8),.25)*edge_*(.07+.05*N(vec2(e.x*50.,gd*200.)))*smoothstep(1.,.8,ax)+c*exp(-o_*9.)*.026;lid+=hot(c,.72)*rim*1.35;',
    '  vec2 bw=vec2(e.x*7.+.5*N3(vec2(e.x*5.,e.y*5.-t*.5)),o_*6.-t*.42);float br=smoothstep(-.05,.75,N(bw)*.6+N(bw*2.+3.)*.4+.10)*exp(-o_*15.)*mix(.35,1.,top)*smoothstep(1.25,.6,abs(xn));lid+=hot(c,.4)*br*.30*min(eyeK.y,1.4);',
    '  float show=eyeH.y*mix(1.,smoothstep(.0,.25,eyeSt.w*1.4-length(q)*.42),step(0.,eyeSt.w));float reach=1.-smoothstep(eyeH.x-.45,eyeH.x,length(vec2(e.x/A,o_/A*1.6))*.9+.05*N(vec2(e.x*24.,t*.4)));lid*=show*reach;l*=show;',
    // More power than the lids can hold: rays through the dark, and a ring of
    // light each time it surges.
    '  float ov=max(eyeK.y-1.,0.);if(ov>0.){float ga=atan(e.y,e.x)*2.5465;float ray=pow(smoothstep(-.2,.8,N(vec2(ga*2.5+t*.05,t*.09))*.6+N(vec2(ga*6.-t*.07,t*.12+5.))*.4),2.4);lid+=(hot(mix(c2,c,smoothstep(0.,.10,o_)),.45*exp(-o_*14.))*(ray*(exp(-o_*5.5)*.50+exp(-o_*22.)*.8)+exp(-o_*20.)*.10)*(1.+1.8*eyeP.y)*(.25+.75*min(op,1.))+hot(c2,.5)*eyeP.y*exp(-pow((o_-eyeP.x*.34)/.045,2.))*(.02+.09*ray))*ov*show*min(eyeH.x,1.);}',
    '  vec3 o2=mix(lid,l,ins);col=col*(1.-ins*d)+o2*d;a=max(a,ins*d*.95);}',
    '#endif',
    // The filmed eyes: a god, a remnant and a plain eye. The film holds how the
    // lids part; once open, a sharper still takes over and lives. eyeSt is
    // (film frame, still, how lit, sparks); eyeC is (pupil centre, iris
    // radius, slit); eyeK is (which eye, power, a narrow screen, the lesser
    // eyes' build-up); eyeP is (a surge's age, its strength, built, how much
    // the pupil moves): half-closed lids are built but never the still. Here
    // eyeH is (the seam's reach, how far the lids have come).
    '#ifdef EYEFILM',
    ' if(eyeK.x>1.5){vec2 q=(p-eyeBox.xy)/eyeBox.z+vec2(.5);q.y=(p.y-eyeBox.y)/eyeBox.w+.5;float d=eye.a;vec3 c=eye.rgb/max(max(eye.r,eye.g),max(eye.b,.001));',
    '  float hz=1.;if(q.x>0.&&q.x<1.&&q.y>0.&&q.y<1.){vec2 e=(q-eyeC.xy)*vec2(1.,eyeBox.w/eyeBox.z);vec2 gz=eyeG.xy*vec2(.42,.2)*exp(-dot(e,e)/.07)*eyeP.z;e-=gz;float r=length(e)/eyeC.z;',
    // The pupil: the iris is pulled in or let out round it.
    '   float br=(.5*sin(t*.9)+.35*N3(vec2(t*.8,5.)))*eyeP.w;vec2 qf=q-gz*vec2(1.,eyeBox.z/eyeBox.w);vec2 pull=eyeC.w>.5?vec2(e.x*.34,e.y*.04):e*.16;vec2 qo=qf-pull*br*exp(-r*r*5.)*vec2(1.,eyeBox.z/eyeBox.w)*eyeP.z;',
    '   float v=flip(eyeT,eyeM,qf,eyeSt.x,vec2(8.,5.),-40.,vec2(.002,.0032));v=mix(v,texture(eyeO,qo).r,eyeSt.y);v*=v*has2.x;',
    '   float iris=1.-smoothstep(.72,1.12,r);float lig=N(vec2(atan(e.y,e.x)*1.2732,r*1.5-t*.16)+3.)*.5+.5;',
    // A rift and gathered sparks show the eye only as they reveal it.
    '   float vis=mix(1.,smoothstep(.0,.25,eyeSt.w*1.4-r*.42),step(0.,eyeSt.w));',
    '   float edge=smoothstep(0.,.22,q.x)*smoothstep(1.,.78,q.x)*smoothstep(0.,.2,q.y)*smoothstep(1.,.8,q.y);edge*=1.-smoothstep(.35,.62,length((q-.5)*vec2(1.,.8)));',
    '   vec3 ci=mix(vec3(lum(c)),c,.82),l=vec3(0);',
    '   float K=eyeK.x;vec3 c2=eye2.rgb/max(max(eye2.r,eye2.g),max(eye2.b,.001));float hide=smoothstep(1.02,1.3,r)*eyeP.z;float ang=atan(e.y,e.x);float lit=eyeSt.z;float sd=(eyeC.w>.5?slitD(e):length(e)-.075)+(1.-eyeP.z)*.3;',
    '   float wide=textureLod(eyeO,qo,4.5).r;float crev=smoothstep(.0,.085,wide-textureLod(eyeO,qo,1.2).r);crev=pow(crev,1.6)*smoothstep(-.12,.42,N(e*6.+4.));vec2 rx=vec2(.0035,.0055);float rel=clamp(1.+(textureLod(eyeO,qo-rx,1.).r-textureLod(eyeO,qo+rx,1.).r)*-9.,.25,2.6);float hv=pow(max(v,0.),.6)*mix(1.,rel,eyeSt.y);',
    // Fire inside the iris: it wells up at the pupil and runs outward.
    '   vec2 fw=vec2(ang*2.5465,r*1.2-t*.42);fw+=.35*vec2(N3(fw*1.5+t*.1),N3(fw*1.5+7.));float fi=N(fw*vec2(1.,.8))*.6+N(fw*vec2(2.,1.6)+3.)*.4;fi=smoothstep(-.35,.75,fi);',
    // How far this is from the gap between the lids (below 0 inside it), and
    // the light that leaves it: a halo on the hide and rays through the dark.
    '   vec2 ld=lids(q.x,eyeSt.x/39.);float cy=max(q.y-ld.x,ld.y-q.y)*.625,cx=max(.232-q.x,q.x-.772);float gd=max(cy,cx);gd=gd>0.?length(max(vec2(cx,cy),0.)):gd;float opn=smoothstep(0.,.25,eyeSt.x/39.);float pw=eyeK.y;',
    '   float ga=atan((q.y-.5)*.625,q.x-.5);vec2 rn=vec2(ga*2.5465,0.);float ray=pow(smoothstep(-.25,.75,N(vec2(rn.x*1.5+t*.05,t*.09))*.6+N(vec2(rn.x*4.5-t*.07,t*.12+5.))*.4),2.2);',
    '   vec2 cw=vec2(rn.x,gd*5.-t*.6);cw+=.55*vec2(N3(cw+t*.12),N3(cw+9.));float cz=N(cw)*.6+N(cw*2.5+4.)*.4;float out_=smoothstep(-.006,.004,gd);float reach=.075+.05*pw+.10*eyeP.y;',
    '   float cor=smoothstep(-.12,.62,cz+.36-gd/reach*.62)*out_*exp(-gd/reach*.8);float halo=exp(-max(gd,0.)*(15.-4.*pw));float wave=eyeP.y*exp(-pow((gd-eyeP.x*.34)/.035,2.))*out_;',
    // A god: molten to the core, and the hide itself cracked with light.
    '   if(K<2.5){float f=(v*2.6+.10*eyeP.z)*(.25+1.7*fi*fi);vec3 cm=mix(c2,c,smoothstep(.35,1.,r));vec3 mol=hot(cm,clamp(f*.95,0.,1.))*(f*2.5+f*f*2.6);',
    '    mol+=hot(c2,.8)*(exp(-max(sd,0.)*150.)*1.3+exp(-max(sd,0.)*30.)*.12*(.3+fi))*smoothstep(.0,.004,sd);mol*=smoothstep(-.002,.004,sd);',
    '    float rim=exp(-pow((r-1.02)/.06,2.));mol+=c*rim*.35*(.4+fi);',
    '    float beat=.45+.75*smoothstep(-.3,.7,N(vec2(ang*2.5465,r*.9-t*.22)));float cr=crev*hide*(beat*exp(-r*.42)*1.4+wave*5.);',
    '    vec3 sk=hv*(vec3(.5,.4,.36)*.20+mix(c,c2,.55)*(halo*(2.1+2.2*eyeP.y)*flick+exp(-max(gd,0.)*5.)*.45+wave*1.6)*mix(.35,1.,opn));',
    '    l=mix(sk,mol,iris*lit*mix(smoothstep(.006,-.006,gd),1.,eyeSt.y))+hot(mix(c2,c,smoothstep(1.,2.4,r)),clamp(cr*.9,0.,1.))*cr*2.4*lit;}',
    // A remnant: one hide the whole way across. Toward one side it turns to
    // ash, then char split by embers, then breaks up and is gone.
    // The embers end in a ragged round (brk), so the picture's edge never shows.
    '   if(K>2.5&&K<3.5){float n=N(e*4.5+2.)*.5+N(e*13.)*.32+N(e*36.)*.18;float bn=e.x*2.1-e.y*.5+n*.75;float burn=smoothstep(-.30,.38,bn),lost=smoothstep(.62,.80,bn+N(e*20.+5.)*.3);float smo=.45+.75*smoothstep(-.35,.6,N(e*8.+vec2(-t*.05,-t*.16)));',
    '    vec3 cold=vec3(.46,.53,.60)*.30+c*(halo*(1.7+1.8*eyeP.y)*flick+exp(-max(gd,0.)*5.)*.4+wave*1.4);vec3 sk=hv*mix(cold,vec3(.30,.27,.25)*.42+c2*.30*smo,burn)*(1.-.45*burn);',
    '    float veins=pow(smoothstep(.0,.075,wide-textureLod(eyeO,qo,1.).r),1.4)*(1.-smoothstep(.95,1.15,1.15-gd*20.)*step(gd,0.));float eg=exp(-pow((lost-.5)/.30,2.))*step(.02,lost);sk*=1.-lost;float em=smoothstep(.40,.24,e.x+.13*N(e*7.+3.))*(veins*smoothstep(.25,.9,burn)*1.5+eg*.8)*smo*(1.+2.*wave)*eyeP.z*step(0.,gd);float brk=.355+.12*N(e*5.+9.)+.055*N(e*14.)-length(e*vec2(1.,1.12));em*=smoothstep(0.,.09,brk);sk*=mix(1.,smoothstep(-.06,.12,brk),burn);sk+=hot(c2,clamp(em*.75,0.,1.))*em*1.5;',
    '    float dead=smoothstep(.02,.34,bn);float g=v*2.6*(.3+1.0*fi)*(1.-.88*dead)+exp(-max(sd,0.)*120.)*.55*(.5+fi)*smoothstep(-.002,.001,sd)*(1.-.5*dead);g*=smoothstep(-.002,.006,sd);float ge=dead*pow(max(v,0.)*3.2,1.5)*smo*.9;',
    '    vec3 gh=hot(c,clamp(g*1.1,0.,1.))*(g*1.4+g*g)+hot(c2,clamp(ge,0.,1.))*ge;l=mix(sk,gh,(1.-smoothstep(.98,1.1,r))*smoothstep(.006,-.006,gd)*lit);}',
    // Just an eye: no hide, only smooth lids that the dark takes over.
    '   if(K>3.5){float up=step((ld.x+ld.y)*.5,q.y);float fold=exp(-pow((q.y-ld.x-.085-.03*eyeSt.y)/.012,2.))*up*smoothstep(.24,.36,q.x)*smoothstep(.76,.62,q.x);float dome=exp(-pow((gd-.035)/.035,2.));float pore=1.+.10*N(e*42.)+.05*N(e*90.);',
    '    vec3 sn=vec3(.30,.24,.215)*1.9*(.012+.075*dome*mix(.6,1.,up)*exp(-pow((q.x-.42)/.17,2.))-.025*fold+.05*exp(-max(gd,0.)*70.))*pore*exp(-max(gd,0.)*9.);sn+=c*halo*.012*lit;float wet=exp(-pow((gd-.004)/.0028,2.))*(1.-up)*(.5+.5*N(vec2(q.x*30.,1.)));sn+=vec3(.7,.75,.8)*wet*.10*opn;',
    '    float ins=smoothstep(.003,-.003,gd);hz=1.-.9*ins;float sh=smoothstep(0.,.05,(ld.x-q.y)*.625+.004);v=min(v,mix(.16,1.,eyeP.z));float f=v*4.2*(.62+.5*lig);vec3 ir=hot(ci,clamp(f*.85,0.,1.))*(f*1.05+f*f*.7);vec3 wh=vec3(.62,.60,.58)*(v*1.5+(.05*smoothstep(1.02,1.35,r)+.004)*exp(-pow((q.x-.42)/.3,2.)));vec3 lk=mix(wh,ir,iris)*mix(.18,1.,sh);l=mix(sn,lk,ins);}',
    // The power itself: light escaping round the lids, on top of the hide.
    '   {bool rem=K>2.5&&K<3.5;vec3 pc=mix(c2,c,smoothstep(.0,.14,gd));if(rem)pc=mix(vec3(1.),c,smoothstep(-.02,.06,gd));float jag=max(gd,-gd*opn*.55)+.0035*N(vec2(q.x*34.,q.y*20.))*(1.-opn);float ins=smoothstep(.002,-.004,gd);float crack=exp(-max(jag,0.)*mix(230.,55.,opn))*(.55+.6*N3(vec2(q.x*17.,t*.5))+.35)*mix(1.,min(v*9.+.015,1.2),ins*opn)*smoothstep(0.,.35,eyeH.x)*(1.-smoothstep(.25,.95,eyeH.y));crack*=smoothstep(-.1,.35,eyeH.x*1.4-abs(q.x-.49)*2.4+.25*N(vec2(q.x*24.,t*.4)));',
    '    float side=rem?1.-.9*smoothstep(-.1,.3,e.x):1.;float ex=cor*(.26+.30*eyeP.y)*pw*opn*side;vec3 add=hot(pc,clamp(ex*1.1,0.,1.))*(ex*.9+ex*ex*.8);add+=pc*ray*exp(-max(gd,0.)*3.6)*out_*.34*pw*(opn+.8*crack)*(1.+2.6*eyeP.y)*side;add+=hot(rem?c:c2,clamp(crack*.95,0.,1.))*crack*1.7*(.75+.4*N(vec2(q.x*14.-t*.5,t*.6)));add+=hot(rem?c:c2,.35)*wave*.05*side;',
    '    l+=add;l*=1.+(.9*eyeP.y)*iris*ins;hz=1.-.85*ins;}',
    ' a=max(a,edge*vis*d*.9);col+=l*edge*vis*d;}',
    // A god has more than one: lesser eyes, each a whole eye with its lids,
    // open one after another in the hide round the great one.
    '  if(eyeK.x<2.5){vec2 e=(p-eyeBox.xy)/eyeBox.z;vec3 c2=eye2.rgb/max(max(eye2.r,eye2.g),max(eye2.b,.001));for(int i=0;i<4;i++){float fi=float(i);vec4 o=eyeK.z>.5?(i==0?vec4(.16,.355,.34,.16):i==1?vec4(-.15,-.345,.33,.14):i==2?vec4(-.17,.375,.25,-.18):vec4(.17,-.375,.24,-.14)):i==0?vec4(.50,.13,.46,.30):i==1?vec4(-.51,.10,.40,-.34):i==2?vec4(-.44,-.225,.27,.22):vec4(.44,-.235,.33,-.26);',
    '    vec2 w=e-o.xy;w=mat2(cos(o.w),sin(o.w),-sin(o.w),cos(o.w))*w/o.z;if(i==1||i==2)w.x=-w.x;vec2 q=w*vec2(1.,1.6)+vec2(.496,.518);if(q.x<0.||q.x>1.||q.y<0.||q.y>1.)continue;',
    '    float op=smoothstep(.1+fi*.16,.38+fi*.16,eyeK.w);float bl=fract(t*.09+fi*.29+.2);op*=1.-.9*smoothstep(.95,.97,bl)*smoothstep(1.,.98,bl);',
    '    float full=smoothstep(.95,1.,op);float v=mix(flip(eyeT,eyeM,q,op*39.,vec2(8.,5.),-40.,vec2(.002,.0032)),texture(eyeO,q).r,full);v*=v*has2.x;float r=length(w)/.2,sl=eyeC.w>.5?slitD(w):length(w)-.06;float ring=1.-smoothstep(.75,1.08,r);',
    '    float fl=N(vec2(atan(w.y,w.x)*2.5465,r*1.2-t*.4+fi))*.5+.5;float g=v*2.6*(.5+1.2*fl)+exp(-max(sl,0.)*70.)*.35*full*smoothstep(-.002,.004,sl);vec3 ey=hot(mix(c2,c,smoothstep(.2,1.,r)),clamp(g,0.,1.))*(g*1.3+g*g);',
    '    vec3 sk=pow(v,.6)*(vec3(.5,.4,.36)*.10+mix(c,c2,.45)*exp(-(max(r,1.)-1.)*1.2)*.75*smoothstep(0.,.5,op))*flick;float ed=1.-smoothstep(.26,.47,length(w*vec2(1.,1.35)));',
    '    float on=smoothstep(0.,.3,eyeK.w);col=mix(col,max(col*.35,mix(sk,ey,ring*smoothstep(.1,.5,op))),ed*on*d);}}',
    '  col+=c*exp(-length((p-eyeBox.xy)/eyeBox.z)*7.)*.035*flick*eyeSt.z*d*hz;',
    ' }',
    '#endif',
    // Firelight. fireBox is the picture's box (centre x, foot y, width,
    // height); its light falls on the ground in front and the air above.
    '#ifdef FIRE',
    ' {float d=fire.a;vec3 c=fire.rgb/max(max(fire.r,fire.g),max(fire.b,.001));float top=.5*d*smoothstep(.3,1.,uv.y);col*=1.-top;a=a+(1.-a)*top;',
    '  vec2 q=vec2((p.x-fireBox.x)/fireBox.z+.5,(p.y-fireBox.y)/fireBox.w);float gy=fireBox.y+fireBox.w*.17;',
    '  vec2 dv=vec2(p.x-fireBox.x+.02*N3(vec2(t*.6,3.)),p.y-gy-fireBox.w*.12);float dd=length(dv*vec2(.8,1.));',
    // The ground: until its painting is in, broken earth seen low; then a
    // straw-strewn floor running back into the dark. Both are lit by nothing
    // but the fire, whose light shifts as the flames do.
    '  float z=max(gy-p.y+.012,.0)/.1;float gd=smoothstep(0.,.12,z);vec2 gp=vec2(dv.x*5./(.9+z*.6),2.2*log(z+.25));',
    '  float er=N(gp*2.6)*.6+N(gp*7.+3.)*.4,er2=N((gp+vec2(sign(dv.x)*.03,.05))*2.6)*.6+N((gp+vec2(sign(dv.x)*.03,.05))*7.+3.)*.4;float rel=clamp(.34+(er-er2)*2.6+er*.3,0.,1.);',
    '  vec3 lit=c*sqrt(c)*rel*exp(-length(dv*vec2(1.5,2.4))*3.8)*.34*flick*gd;',
    '#ifdef GROUND',
    '  {float hz=mix(.40,.52,unseen);vec2 gu=vec2(p.x/mix(1.5,1.9,unseen)+.5,uv.y/hz*.90);float on=drawnA.y*step(gu.y,.90);float g=P(vec2(clamp(gu.x,.0,1.),min(gu.y,.91)),L_GROUND);g=pow(g*1.5,2.1);',
    '   vec2 fp=vec2(fireBox.x+.05*N3(vec2(t*1.7,2.)),mix(gy,-.10,unseen)+.02*N3(vec2(t*2.1,6.)));vec2 gv=(p-fp)*vec2(1.,mix(2.3,1.7,unseen));float far=length(gv);',
    '   float ln=mix(exp(-far*2.9)*.44,exp(-far*2.0)*.46,unseen)*(.72+.4*flick)*(1.+.22*N3(vec2(t*3.1,4.)));float back=smoothstep(.90,.45,gu.y);',
    '   lit=mix(lit,c*sqrt(c)*g*ln*back,on);gd=mix(gd,back,on);}',
    '#endif',
    // The ground hides the sky behind it, more so near the fire.
    '  col*=1.-gd*d*.96;',
    // Smoke climbs off the flames and is lit from below.
    '  vec2 sq=vec2(dv.x*1.7+.12*N3(vec2(p.y*2.-t*.35,1.)),p.y*1.25-t*.17);sq+=.45*vec2(N3(sq*1.1+t*.05),N3(sq*1.1+4.));float sm=smoothstep(-.12,.6,N(sq*1.7));float wide=.12+.5*max(p.y-gy,0.);',
    '  sm*=exp(-dv.x*dv.x/(wide*wide))*smoothstep(gy+.12,gy+.42,p.y)*(1.-smoothstep(.55,1.05,p.y));',
    '  vec3 air=c*sqrt(c)*(exp(-dd*3.2)*.032+exp(-dd*8.)*.07)*flick+c*sm*exp(-dd*3.2)*.09*flick;air*=1.+5.5*unseen;',
    '  vec3 fl=vec3(0);if(q.x>0.&&q.x<1.&&q.y>0.&&q.y<1.){float in_=smoothstep(0.,.1,q.x)*smoothstep(1.,.9,q.x)*smoothstep(1.,.88,q.y);float v=flip(fireT,fireM,q,t*12.,vec2(8.),64.,vec2(.002,.0025))*has.x*in_;',
    // The logs and coals are a colour still under the filmed flames; the
    // coals breathe. In any hue but fire's own they take the chosen one.
    '   vec4 bd=texture(bedT,q)*has.x;vec3 bc=pow(bd.rgb,vec3(2.2));float bl=lum(bc);bc=mix(hot(c,sqrt(bl))*bl*1.6,bc,own);float br=.75+.5*N(q*9.+vec2(t*.13,-t*.21))+.25*(flick-.8);',
    '   float e=pow(v,2.2);fl=bc*br*1.35+hot(c,v*.92)*(e*2.+e*e*2.)*(.9+.15*flick);lit*=1.-bd.a;air*=1.-bd.a*.75;}',
    '  vec3 all=(fl+(lit+air)*smoothstep(0.,.7,d))*mix(d,1.,step(1.,d));col+=all;a=max(a,clamp(max(all.r,max(all.g,all.b))*1.3,0.,1.));}',
    '#endif',
    // Fog: banks of mist at three depths, densest low, lit warm from below
    // when a fire burns; worked-out mist stands in until the painting is here.
    '#ifdef FOG',
    ' {float d=fog.a;vec3 c=fog.rgb;float veil=.2*d;col*=1.-veil;a=a+(1.-a)*veil;float tot=0.;vec3 lit=vec3(0);',
    '  float ds=0.;',
    '#ifdef PAINT',
    // Painted banks at three depths: the far ones small, high and faint, the
    // near one wide and low, each drifting at its own pace and slowly turning.
    '  ds=drawnB.y;if(uv.y<.86+fogRise)for(int i=0;i<3;i++){float fi=float(i),w=1.05+fi*.62,h=(.62+fi*.16)*(1.+.30*N3(vec2(p.x*.9+fi*5.+t*.03,fi))),base=.17-fi*.16;float dr=(i==1?-.020:.016+fi*.017)*t+fi*.63;',
    '   vec2 q=vec2(p.x/w+dr,(uv.y-fogRise-base)/h);q+=vec2(.050,.045)*vec2(N3(vec2(q.x*3.+t*.05,q.y*3.+fi*5.)),N3(vec2(q.x*3.+4.-t*.04,q.y*4.+fi)));',
    '   float v=PM(vec2(q.x,clamp(q.y,.12,.985)),L_FOG);v*=smoothstep(1.,.72,q.y);float solid=smoothstep(.55,.1,q.y);float m=clamp(max(smoothstep(.02,.42,v),solid*.55),0.,1.)*(.50+fi*.17);',
    '   float lt=pow(v,1.25)*1.35+.035*solid;m*=d*ds;tot=1.-(1.-tot)*(1.-m);lit=lit*(1.-m*.75)+c*lt*(.24+.25*fi)*m*1.35;}',
    '#endif',
    '  for(int i=0;i<3;i++){if(ds>.999)break;float fi=float(i);float sp=(fi==1.?-.025:.018+fi*.012);',
    '   vec2 q=vec2(p.x*(1.1+fi*.55)+t*sp*(1.+fi),(uv.y-fogRise)*(2.2+fi*.9)+fi*3.1);',
    '   q+=.55*vec2(N3(q*.8+vec2(t*.03,fi)),N3(q*.8+vec2(4.2,-t*.025)));',
    '   float hgt=1.-smoothstep(.08+fi*.12,.42+fi*.17,uv.y-fogRise);float n=N(q);',
    // Each bank is lit from above: brighter where it thins toward the light.
    '   float m=smoothstep(-.15,.55,n+.12)*hgt*(.45+fi*.18)*(1.-ds);float up=clamp(.55+(n-N(q+vec2(.05,.16)))*1.7,.12,1.2);',
    '   tot=1.-(1.-tot)*(1.-m*d);lit+=c*m*up*(.42+.2*fi);}',
    '  lit+=fire.rgb*fire.a*.22*exp(-length(vec2(p.x*.8,p.y-.2))*3.6)*tot*flick;',
    '  col=col*(1.-tot*.7)+lit*d*.5;a=a+(1.-a)*tot*.7;}',
    '#endif',
    // Dust storm: the light drops and turns amber, and painted billows roll
    // past at three depths, the nearest fastest and darkest.
    '#ifdef DUST',
    ' {float d=dust.a;vec3 c=dust.rgb;float gust=.75+.25*N3(vec2(t*.3,7.));vec3 sky=c*c*(.03+.1*smoothstep(1.1,.2,uv.y));',
    '  col=mix(col,col*c*.8,d)*(1.-.75*d)+sky*d;a=a+(1.-a)*.92*d;',
    '  for(int i=0;i<3;i++){float fi=float(i);float w=1.55+fi*.55;',
    '   vec2 q=vec2((p.x-t*(.13+fi*.17)*gust-(uv.y-.3)*.3)/w+fi*.71,(uv.y+.03+fi*.10+p.x*.05*(1.-fi))/w);q+=vec2(.040,.050)*vec2(N3(q*4.+vec2(t*.30,fi*2.)),N3(q*4.+vec2(3.1+fi,-t*.34)));',
    '   float edge=1.,s=PM(vec2(-q.x,q.y),L_DUST)*drawnB.x;',
    '   float top=1.05-fi*.36+.16*N3(vec2(p.x*1.1-t*.12+fi*3.,fi));float low=1.-smoothstep(top-.42,top,uv.y);float m=smoothstep(.06,.34,s+.10*low)*low*(.72+.10*fi);',
    '   vec3 dc=mix(c,vec3(lum(c)),.18)*(.006+.30*s*s*s+.05*s)*(.95-.22*fi)*(1.-.35*exp(-dot(p*vec2(1.6,5.),p*vec2(1.6,5.))))+c*c*.018;',
    '#ifdef STORM',
    '   dc+=storm.rgb*flash*storm.a*.5*sh*exp(-length((p-vec2(fall.x,.7))*vec2(.9,.8))*2.6);',
    '#endif',
    '   col=mix(col,dc,m*d*edge);}',
    '  float ve=N(vec2(p.x*1.3-t*1.1*gust,uv.y*2.6+p.x*.2))*.5+.5;col+=c*ve*ve*.03*d;',
    // A bolt still burns through the dust in front of it.
    '#ifdef STORM',
    '  col+=bolt*.45*d;',
    '#endif',
    '  }',
    '#endif',
    // Rain and snow fall as sprites (BITS); here is only the air they fall in.
    '#ifdef RAIN',
    ' {float d=rain.a;float dk=.35*d;col*=1.-dk;a=a+(1.-a)*dk;float mist=(N(vec2(p.x*1.6+t*.12,uv.y*2.2-t*.05))*.5+.55)*(1.-smoothstep(0.,.42,uv.y));',
    '  float sheet=smoothstep(.1,.6,N3(vec2(p.x*1.1+uv.y*.35+t*.35,uv.y*.35+t*.8)));vec3 l=rain.rgb*(mist*.085+sheet*.022)*d;l+=fire.rgb*fire.a*mist*.12;',
    // Where it lands: rings opening on wet ground, smaller further back.
    '  if(uv.y<.27){float sp=0.;for(int i=0;i<3;i++){float fi=float(i),zz=1./(.06+uv.y+fi*.004);vec2 g=vec2(p.x*zz*2.1+fi*3.7,zz*1.5+fi*.41);vec2 id=floor(g),f=fract(g)-.5;vec2 h=hash22(id+fi*17.);float per=.55+.5*h.x,ph=t/per+h.y*9.,ag=fract(ph);vec2 j=(hash22(id+floor(ph)*3.1+fi)-.5)*.5;f-=j;float rr=length(f*vec2(1.,1.35));',
    '    float ring=exp(-pow((rr-ag*.30)/(.018+.02*ag),2.))*(1.-ag)*(1.-ag);float spk=exp(-dot(f*vec2(3.2,1.1),f*vec2(3.2,1.1))*90.)*smoothstep(.22,.0,ag);sp+=(ring*.55+spk*1.3)*step(.25,h.y);}',
    '   float back=smoothstep(.27,.12,uv.y);l+=rain.rgb*(sp*.17+.010*(1.+N(vec2(p.x*9.,40.*uv.y))))*back*d;}',
    '  col+=l;a=max(a,clamp(lum(l)*2.,0.,1.));}',
    '#endif',
    '#ifdef SNOW',
    ' {float d=snow.a;vec2 q=vec2(p.x*1.1+t*.05,uv.y*2.4);q+=.4*vec2(N3(q+t*.05),N3(q+3.));float m=(N(q)*.5+.5)*(1.-smoothstep(0.,.45,uv.y));vec3 l=snow.rgb*m*m*.05*d;',
    '#ifdef PAINT',
    // Spindrift: the wind lifts loose snow off the ground in long torn sheets.
    '  float gu=.55+.45*sin(t*.31+1.)+.25*sin(t*.83);if(uv.y<.50)for(int i=0;i<2;i++){float fi=float(i);vec2 s=vec2(p.x/(1.2+fi*.5)+t*(.13+.12*fi)+fi*.4,(uv.y+.10+fi*.10)/(.50+fi*.10));s+=vec2(.05,.05)*vec2(N3(s*vec2(3.,4.)+t*.14),N3(s*vec2(3.,4.)+vec2(5.,-t*.12)));float v=PB(vec2(s.x,clamp(s.y,.2,.98)),L_FOG,2.4)*smoothstep(1.,.6,s.y);l+=snow.rgb*pow(v,2.)*(.085+.06*fi)*gu*(.35+.9*smoothstep(-.4,.6,N3(vec2(p.x*1.6-t*.5,fi*4.+t*.1))))*d*drawnB.y;}',
    '#endif',
    '  col+=l;a=max(a,clamp(lum(l)*2.,0.,1.));}',
    '#endif',
    // The glow embers rise out of, caught in slow smoke so it reads as light
    // on haze rather than a flat band.
    '#ifdef EMBER',
    ' if(ember.a>0.){vec2 eq=vec2(p.x*2.2,uv.y*3.-t*.12);eq+=.5*vec2(N3(eq*.9+t*.05),N3(eq*.9+3.-t*.04));float smk=smoothstep(-.25,.45,N(eq)*1.2+.1*N(eq*3.1));smk*=smk;vec3 c=ember.rgb*mix(vec3(1),ember.rgb,.4);',
    '  vec3 g=c*.2*ember.a*(1.-smoothstep(0.,.5-.12*smk,uv.y))*(.1+1.1*smk)*(.85+.15*N3(vec2(p.x*2.,t*.7)));',
    '#ifdef COALS',
    // The burnt ground itself: crusts black against the cracks between them,
    // which brighten and dim as the air moves over them.
    '  {float hh=.46;vec2 cu=vec2(p.x/1.62+.5,uv.y/hh*.72+.0);cu.x+=.0022*N3(vec2(p.x*14.,uv.y*26.-t*1.6))*uv.y/hh;float v=PM(cu,L_COALS)*smoothstep(1.02,.90,cu.y);float on=drawnA.z;',
    '   float air=.62+.75*smoothstep(-.45,.6,N3(vec2(p.x*1.5-t*.22,uv.y*3.+t*.08))+.4*N(vec2(p.x*5.+t*.1,uv.y*9.)));float br=smoothstep(.40,.95,v);float crust=smoothstep(.02,.5,v)*(1.-br);',
    '   vec3 cr=ember.rgb/max(max(ember.r,ember.g),max(ember.b,.001));vec3 bed=hot(cr,clamp(br*air*.8,0.,1.))*br*br*air*.70+cr*cr*crust*crust*.055*(.5+air)+vec3(.30,.32,.36)*crust*crust*.018;',
    '   float land=smoothstep(.72+.06*N3(vec2(p.x*4.,2.)),.46,cu.y);bed*=ember.a*mix(.35,1.,smoothstep(0.,.10,uv.y));col=mix(col,col*.15,on*land*ember.a);g=mix(g,g*.55*(1.-land*.8)+bed,on);}',
    '#endif',
    '  col+=g;a=max(a,clamp(lum(g)*1.5,0.,1.));}',
    '#endif',
    ' if(uv.y<letter||uv.y>1.-letter){col=vec3(0);a=1.;}',
    ' o=vec4(col,a);}'
  ].join('\n');

  // Everything that flies is one quad each, placed from its number and the
  // time alone: embers (kind 0), snow (1), rain (2) and blown grains (3).
  // Each is stretched along the way it moves; a few are large, soft and dim,
  // right at the lens. src bends embers toward a fire they rise from.
  var BITS_VS = ['#version 300 es', 'precision highp float;',
    'uniform float t,asp,amt,kind,px;uniform vec4 src;out vec2 q;out float heat;out float fade;out float soft;',
    'float h1(float n){return fract(sin(n*127.1+.7)*43758.5453);}',
    'vec2 path(float id,float a,float lens){float r1=h1(id),r2=h1(id+.37),r3=h1(id+.71);',
    ' float x0=src.z>0.?src.x+(r1-.5)*src.z:(r1-.5)*asp*1.1;float vy=mix(.07,.2,r2)*(1.+lens*.8);float w=a*mix(.9,2.6,r3);',
    ' float x=x0+.05*sin(w+r1*40.)*min(a,3.)+.018*sin(w*2.9+r2*50.)+(r3-.5)*.04*a;',
    ' return vec2(x,(src.z>0.?src.y:-.04)+vy*a+.01*sin(w*1.7+r3*30.));}',
    'vec2 fly(float id,float t,float z){float r1=h1(id),r2=h1(id+.37),r3=h1(id+.71);vec2 v=kind<1.5?vec2(-.085,-.105)*(.45+1.7*z):kind<2.5?vec2(-.3,-1.75)*(.6+.75*z):vec2(1.25,-.07)*(.5+z);',
    ' float gust=kind<1.5?.09*sin(t*.31)+.04*sin(t*.83+1.):0.;vec2 m=kind>1.5&&kind<2.5?vec2(.12):vec2(.06);vec2 box=vec2(asp,1.)+2.*m;',
    ' vec2 s=kind<1.5?vec2(.024*sin(t*mix(.6,1.9,r3)+r1*40.)+gust*(.4+z),.016*sin(t*mix(.7,1.5,r2)+r1*31.)):kind<2.5?vec2(0):vec2(0.,.02*sin(t*3.+r2*40.));',
    ' return mod(vec2(r1,r2)*box+v*t+s,box)-m-vec2(asp*.5,0.);}',
    'void main(){float id=float(gl_InstanceID);vec2 c=vec2(float(gl_VertexID&1),float((gl_VertexID>>1)&1))*2.-1.;q=c;vec2 pos;',
    ' if(kind<.5){float lens=step(.95,h1(id+.81));float life=mix(3.,7.,h1(id+.11));',
    '  float tt=t+h1(id+.5)*life;float a=mod(tt,life);float gen=floor(tt/life);float uid=id+gen*977.;',
    '  vec2 p=path(uid,a,lens),p0=path(uid,a-.05,lens);vec2 d=p-p0;float len=length(d);',
    '  vec2 dir=d/max(len,1e-5),nr=vec2(-dir.y,dir.x);float k=a/life;',
    '  float size=lens>.5?mix(.008,.018,h1(uid+.23)):mix(.0014,.0042,h1(uid+.23)*h1(uid+.29))*(1.-.5*k);soft=lens;',
    '  pos=lens>.5?p+c*size:mix(p0,p,c.y*.5+.5)+dir*c.y*size+nr*c.x*size;',
    '  float tw=.6+.4*sin(tt*mix(8.,21.,h1(uid+.61))+uid);',
    '  heat=mix(1.,.28,pow(k,.7))*tw;fade=smoothstep(0.,.07,k)*(1.-smoothstep(.7,1.,k))*amt*(lens>.5?.035:size/(size+len*.5))*step(h1(uid+.9),amt);',
    ' }else{float z=h1(id+.13);z*=z;float lens=kind<1.5?step(.985,h1(id+.81)):kind<2.5?step(.975,h1(id+.81)):0.;z=mix(z,1.3,lens);vec2 p=fly(id,t,z);soft=lens;float on=step(h1(id+.9),amt);heat=1.;',
    '  if(kind<1.5){float s=lens>.5?mix(.014,.034,h1(id+.23)):mix(.001,.005,z*z+.12*h1(id+.29));pos=p+c*s*vec2(1.,mix(.62,1.25,h1(id+.5)));',
    // It comes in flurries: thick here, thin there, and the thick part moves.
    '   float fl=.35+.95*smoothstep(-.7,1.1,sin(p.x*2.1+t*.5+p.y*1.3)+.7*sin(p.y*3.7-t*.35+p.x*1.1));fade=on*fl*(lens>.5?.030:mix(.07,.6,z)*(.5+h1(id+.17)))*min(1.,s/px);}',
    '  else{vec2 dir=normalize(kind<2.5?vec2(-.3,-1.75):vec2(1.25,-.07+.12*(h1(id+.4)-.5)));vec2 nr=vec2(-dir.y,dir.x);float l=kind<2.5?mix(.018,.075,z)*(.6+.8*h1(id+.3)):mix(.002,.011,z)*(.5+h1(id+.3));float s=kind<2.5?mix(.0007,.0017,z):mix(.0007,.002,z);',
    '   float w=max(s,px*.75);pos=p+dir*c.y*l+nr*c.x*w;float g=kind<2.5?1.:smoothstep(-.3,.8,sin(p.x*3.1-t*2.7)+sin(p.y*7.+t*1.1+p.x*2.));fade=on*g*(s/w)*(kind<2.5?mix(.06,.40,z)*(.45+.75*smoothstep(-1.,1.,sin(p.x*1.7+t*1.3)+sin(p.y*1.1-t*2.1+p.x*.6))):mix(.25,.7,z));',
    // A few drops fall right past the eye: long, wide and soft.
    '   if(kind<2.5&&lens>.5){pos=p+dir*c.y*.16+nr*c.x*.006;fade=on*.045;}}',
    ' }gl_Position=vec4(pos.x/asp*2.,pos.y*2.-1.,0.,1.);}'].join('\n');
  var BITS_FS = ['#version 300 es', 'precision highp float;uniform vec3 col;uniform float letter,kind;uniform vec2 res;uniform vec4 warm;',
    'in vec2 q;in float heat;in float fade;in float soft;out vec4 o;',
    'void main(){vec2 u=gl_FragCoord.xy/res;if(u.y<letter||u.y>1.-letter)discard;float r=length(q);vec3 v;',
    ' if(kind<.5){float a=soft>.5?smoothstep(1.,.35,r):exp(-q.x*q.x*3.5)*(1.-q.y*q.y);a*=a;',
    '  vec3 c=col*1.7*heat*heat+vec3(1.,.93,.8)*2.4*pow(heat,4.);c*=soft>.5?3.:8.;v=c*a*fade;}',
    ' else{float a=kind<1.5?(soft>.5?smoothstep(1.,.55,r):exp(-r*r*2.6)*smoothstep(1.,.7,r)):exp(-q.x*q.x*2.5)*(kind<2.5?smoothstep(-1.,.7,q.y)*smoothstep(1.,.8,q.y):1.-q.y*q.y);',
    // Snow and rain near a fire catch its light.
    '  vec3 c=col+warm.rgb*warm.a*1.6*exp(-length(vec2((u.x-.5)*res.x/res.y*.8,u.y-.2))*2.6);v=c*a*fade;}',
    ' o=vec4(v,clamp(dot(v,vec3(.3,.6,.1)),0.,1.));}'].join('\n');

  function lin(hex) {
    var n = parseInt(String(hex || '#ffffff').slice(1), 16);
    return [n >> 16 & 255, n >> 8 & 255, n & 255].map(function (v) { return Math.pow(v / 255, 2.2); });
  }

  // Loads one picture; the browser's cache keeps it for the next scene.
  function load(file) {
    return new Promise(function (ok, no) {
      var im = new Image();
      im.onload = function () { ok(im); };
      im.onerror = function () { no(new Error('picture ' + file)); };
      im.src = BASE + file + VER;
    });
  }

  function seeded(seed) {
    var a = seed >>> 0;
    return function () { a = (a + 0x6d2b79f5) | 0; var z = Math.imul(a ^ (a >>> 15), 1 | a); z = (z + Math.imul(z ^ (z >>> 7), 61 | z)) ^ z; return ((z ^ (z >>> 14)) >>> 0) / 4294967296; };
  }
  function sm(a, b, x) { x = Math.max(0, Math.min(1, (x - a) / (b - a))); return x * x * (3 - 2 * x); }

  // The seal, drawn once: the outer rings in red, the ring of runes in
  // green, the star and inner work in blue. The runes are strokes on a
  // small grid, so they belong to no real alphabet.
  function paintSigil(doc, seed, size) {
    var cv = doc.createElement('canvas'), g = cv.getContext('2d'), r = seeded(seed), i, k, R = size / 2.4, T = Math.PI * 2;
    cv.width = cv.height = size;
    g.fillStyle = '#000'; g.fillRect(0, 0, size, size);
    g.globalCompositeOperation = 'lighter'; g.lineCap = 'round'; g.lineJoin = 'round';
    g.translate(size / 2, size / 2);
    // A chiselled line: a soft bed, then a core that varies along its way.
    function cut(col, w, path) {
      [[5, 0.10], [2.4, 0.22], [1, 0.8]].forEach(function (p) {
        g.strokeStyle = 'rgba(' + col + ',' + p[1] + ')'; g.lineWidth = Math.max(0.8, w * p[0] * size / 1024);
        g.beginPath(); path(); g.stroke();
      });
    }
    function ring(col, w, rad) { cut(col, w, function () { g.arc(0, 0, rad * R, 0, T); }); }
    function seg(a, r0, r1) { g.moveTo(Math.cos(a) * r0 * R, Math.sin(a) * r0 * R); g.lineTo(Math.cos(a) * r1 * R, Math.sin(a) * r1 * R); }
    var red = '255,0,0', green = '0,255,0', blue = '0,0,255';
    ring(red, 3.2, 1); ring(red, 1.1, 1.045); ring(red, 1.8, 0.79);
    cut(red, 1, function () { for (i = 0; i < 144; i++) seg(i * T / 144, 1.045, i % 6 ? 1.062 : 1.09); });
    cut(red, 1.1, function () { for (i = 0; i < 28; i++) seg((i + 0.5) * T / 28, 0.79, 0.765); });
    var n = 24, u = R * 0.05;
    for (i = 0; i < n; i++) {
      g.save(); g.rotate(i * T / n); g.translate(0, -0.892 * R);
      var pts = [];
      for (k = 0; k < 9; k++) pts.push([(k % 3 - 1) * u * 0.8, (Math.floor(k / 3) - 1) * u * 1.25]);
      var stem = Math.floor(r() * 3), hooks = 2 + Math.floor(r() * 2);
      cut(green, 2.2, function () {
        g.moveTo(pts[stem][0], pts[stem][1]); g.lineTo(pts[6 + stem][0], pts[6 + stem][1]);
      });
      for (k = 0; k < hooks; k++) {
        var a = pts[stem + 3 * Math.floor(r() * 3)], b = pts[(stem + 1 + Math.floor(r() * 2)) % 3 + 3 * Math.floor(r() * 3)], bend = (r() - 0.5) * u;
        cut(green, 1.9, function () { g.moveTo(a[0], a[1]); g.quadraticCurveTo((a[0] + b[0]) / 2 + bend, (a[1] + b[1]) / 2 - bend, b[0], b[1]); });
      }
      if (r() > 0.55) cut(green, 2.2, function () { g.arc((r() - 0.5) * u * 1.6, u * 1.7 * (r() > 0.5 ? 1 : -1), u * 0.13, 0, T); });
      g.restore();
      cut(green, 1, function () { seg((i + 0.5) * T / n - T / 4, 0.83, 0.845); seg((i + 0.5) * T / n - T / 4, 0.945, 0.96); });
    }
    function star(rad, step, w) {
      cut(blue, w, function () { for (var q = 0; q <= 7; q++) { var an = q * step * T / 7 - T / 4; g[q ? 'lineTo' : 'moveTo'](Math.cos(an) * rad * R, Math.sin(an) * rad * R); } });
    }
    star(0.762, 3, 2.4); star(0.762, 2, 0.8);
    ring(blue, 1.4, 0.56); ring(blue, 0.8, 0.535); ring(blue, 1.6, 0.2); ring(blue, 0.9, 0.17); ring(blue, 2, 0.06);
    cut(blue, 0.9, function () { for (i = 0; i < 56; i++) seg(i * T / 56, 0.535, i % 8 ? 0.52 : 0.48); });
    for (i = 0; i < 7; i++) {
      var an2 = i * T / 7 - T / 4;
      cut(blue, 1.3, function () { g.arc(Math.cos(an2) * 0.762 * R, Math.sin(an2) * 0.762 * R, R * 0.028, 0, T); });
      cut(blue, 1.1, function () { seg(an2 + T / 14, 0.2, 0.3); g.moveTo(0, 0); g.moveTo(Math.cos(an2 + T / 14) * 0.38 * R + R * 0.03, Math.sin(an2 + T / 14) * 0.38 * R); g.arc(Math.cos(an2 + T / 14) * 0.38 * R, Math.sin(an2 + T / 14) * 0.38 * R, R * 0.03, 0, T); });
    }
    // Chips and worn places along every line.
    g.globalCompositeOperation = 'multiply';
    for (i = 0; i < 420; i++) {
      var ra = r() * T, rr = Math.sqrt(r()) * R * 1.08, s = (1 + r() * r() * 9) * size / 1024, v = Math.floor(70 + r() * 130);
      g.fillStyle = 'rgb(' + v + ',' + v + ',' + v + ')';
      g.beginPath(); g.ellipse(Math.cos(ra) * rr, Math.sin(ra) * rr, s * 2.2, s, r() * T, 0, T); g.fill();
    }
    return cv;
  }

  // One bolt, drawn once a strike: a channel broken again and again by its
  // midpoints, forks that thin as they fall away, and
  // no glow: the shader takes that from the picture's own shrunk copies.
  function paintBolt(cv, seed) {
    var g = cv.getContext('2d'), W = cv.width, H = cv.height, r = seeded(seed);
    g.setTransform(1, 0, 0, 1, 0, 0);
    g.globalCompositeOperation = 'source-over'; g.fillStyle = '#000'; g.fillRect(0, 0, W, H);
    g.globalCompositeOperation = 'lighter'; g.lineCap = 'round'; g.lineJoin = 'round';
    function split(a, b, rough, n, out) {
      if (!n) { out.push(b); return; }
      var m = [(a[0] + b[0]) / 2 + (r() - 0.5) * rough, (a[1] + b[1]) / 2 + (r() - 0.5) * rough * 0.4];
      split(a, m, rough * 0.54, n - 1, out); split(m, b, rough * 0.54, n - 1, out);
    }
    function draw(path, w, bright) {
      var i;
      for (i = 1; i < path.length; i++) {
        var k = i / path.length, th = w * (1 - 0.72 * k);
        g.strokeStyle = 'rgba(255,0,0,' + bright * (1 - 0.55 * k) + ')'; g.lineWidth = Math.max(0.7, th);
        g.beginPath(); g.moveTo(path[i - 1][0], path[i - 1][1]); g.lineTo(path[i][0], path[i][1]); g.stroke();
      }
    }
    function grow(a, b, rough, n, w, bright, deep) {
      var path = [a]; split(a, b, rough, n, path); draw(path, w, bright);
      if (deep <= 0) return;
      var forks = deep === 3 ? 9 : deep === 2 ? 4 : 2;
      for (var i = 0; i < forks; i++) {
        var at = Math.floor((0.08 + 0.8 * r()) * path.length), from = path[at], len = H * (deep === 3 ? 0.13 + 0.24 * r() : 0.05 + 0.09 * r());
        var side = r() > 0.5 ? 1 : -1, an = side * (0.35 + 0.65 * r());
        grow(from, [from[0] + Math.sin(an) * len, from[1] + Math.cos(an) * len], len * 0.3, deep === 3 ? 5 : 4, w * 0.42, bright * (deep === 3 ? 0.5 : 0.55), deep - 1);
      }
    }
    grow([W * (0.44 + 0.12 * r()), -8], [W * (0.36 + 0.28 * r()), H * (0.8 + 0.12 * r())], W * 0.3, 7, 3.4, 1, 3);
  }

  // How sharp the scene is drawn: pixels on a side against the screen's own.
  // It starts within a budget a phone can fill and steps down when frames run
  // long; a step that does not help is taken back, since then the drawing was
  // not what was slow.
  var STEPS = [1, 0.75, 0.56, 0.42];
  function Pace(w, h) { this.i = 0; this.last = 0; this.took = []; this.best = 0; this.settled = false; this.budget = Math.min(w, h) < 700 ? 0.75e6 : 1.5e6; }
  Pace.prototype.size = function (w, h) {
    var k = Math.min(1, Math.sqrt(this.budget / (w * h))) * STEPS[this.i];
    return [Math.max(2, Math.round(w * k)), Math.max(2, Math.round(h * k))];
  };
  Pace.prototype.tick = function (now) {
    var d = now - this.last; this.last = now;
    if (this.settled || d <= 0 || d > 1500) return;
    this.took.push(d);
    if (this.took.length < 24) return;
    // The first few frames after a change build targets, so they don't count.
    var s = this.took.slice(6).sort(function (a, b) { return a - b; }), mid = s[Math.floor(s.length / 2)];
    this.took = [];
    if (this.best && mid > this.best * 0.88) { this.i--; this.settled = true; return; }
    if (mid <= 30) { this.best = 0; return; }
    if (this.i >= STEPS.length - 1) { this.settled = true; return; }
    this.best = mid; this.i++;
  };

  // The paintings sit in the last unit every device has, out of the way of
  // the pictures the engine hands out from the first.
  var PAINT_UNIT = 15;

  function Renderer(el, flat, scene) {
    var self = this, doc = flat.ownerDocument;
    this.flat = flat;
    this.canvas = doc.createElement('canvas');
    this.canvas.className = 'cs-cut-canvas cs-cut-gl';
    this.canvas.setAttribute('aria-hidden', 'true');
    // Built before it joins the page, so a failed build leaves nothing behind.
    this.fx = new FX(this.canvas, { alpha: true });
    var fx = this.fx, gl = fx.gl, kinds = (scene.overlays || []).map(function (o) { return o.kind; });
    try {
      if (!fx.float) throw new Error('no float targets');
      this.small = Math.min(el.clientWidth || 1280, el.clientHeight || 720) < 700 || gl.getParameter(gl.MAX_TEXTURE_SIZE) < 4096;
      var defs = '';
      kinds.forEach(function (k) { var on = LAYERS[k] && LAYERS[k].on; if (on && defs.indexOf('#define ' + on + '\n') < 0) defs += '#define ' + on + '\n'; });
      (scene.overlays || []).forEach(function (o) { var on = o.kind === 'eye' && '#define EYE' + eyeOf(o.params)[1] + '\n'; if (on && defs.indexOf(on) < 0) defs += on; });
      this.paints = paintsOf(scene);
      if (this.paints.length) defs += '#define PAINT\n';
      // Which slice each painting is in; only the ones the scene needs are held.
      this.paints.forEach(function (n, i) { defs += '#define L_' + n.toUpperCase() + ' ' + i + '.\n'; });
      // A painted ground is compiled in only where a scene has one.
      if (this.paints.indexOf('stone') >= 0) defs += '#define STONE\n';
      if (this.paints.indexOf('ground') >= 0) defs += '#define GROUND\n';
      if (this.paints.indexOf('coals') >= 0) defs += '#define COALS\n';
      var look = scene.background && scene.background.params && scene.background.params.look;
      if (look === 'burn' && this.paints.indexOf('char') >= 0) defs += '#define BURN\n';
      if (look === 'dust' && this.paints.indexOf('dust') >= 0) defs += '#define WALL\n';
      this.kinds = kinds;
      this.pr = fx.prog(defs + SRC);
      if (/embers|firelight|snow|rain|dust|eye/.test(kinds.join()) || look === 'burn') this.bp = fx.prog(BITS_FS, BITS_VS);
      this.nz = this.noise();
      this.blank = this.dot();
    } catch (e) {
      var lose = gl.getExtension('WEBGL_lose_context');
      if (lose) lose.loseContext();
      throw e;
    }
    flat.parentNode.insertBefore(this.canvas, flat);
    this.dead = false;
    this.canvas.addEventListener('webglcontextlost', function (e) { e.preventDefault(); self.lose(); });
    this.T = {}; this.ready = {}; this.painted = {};
    this.paints.forEach(function (n) { self.paint(n); });
    (scene.overlays || []).forEach(function (o) {
      var L = LAYERS[o.kind];
      if (!L) return;
      // A fire out of sight needs no picture of it.
      if (o.kind !== 'firelight' || o.params.look !== 'glow') for (var k in L.tex) self.fetch(k, L.tex[k]);
      if (o.kind === 'eye') {
        if (eyeOf(o.params)[1] === 'DARK') { self.fetch('irisT', 'iris.webp'); return; }
        // One scene holds one film: the first filmed eye's.
        if (self.pupil) return;
        var pup = self.pupil = o.params.pupil === 'slit' ? 'slit' : 'round';
        self.fetch('eyeT', 'eye_' + pup + '*.webp'); self.fetch('eyeM', 'eye_' + pup + '_m.png'); self.fetch('eyeO', 'eye_' + pup + '_open.webp');
      }
    });
    this.begin();
  }
  Renderer.prototype.noise = function () {
    var fx = this.fx, pr = fx.prog(TILE), t = fx.target(512, 512, { repeat: true });
    fx.draw(pr, t, {});
    fx.gl.deleteProgram(pr.p); fx.gl.deleteFramebuffer(t.fbo);
    return t.tex;
  };
  // What a picture reads as until it has loaded: black, or no movement.
  Renderer.prototype.dot = function () {
    var gl = this.fx.gl, t = gl.createTexture();
    gl.bindTexture(gl.TEXTURE_2D, t);
    gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, 1, 1, 0, gl.RGBA, gl.UNSIGNED_BYTE, new Uint8Array([0, 0, 0, 255]));
    gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.LINEAR);
    return t;
  };
  // A grey picture is stored in one channel, a quarter of the memory.
  // Movement maps hold exact numbers, so they are read with no colour change.
  Renderer.prototype.put = function (img, o) {
    var gl = this.fx.gl, t = gl.createTexture(), w = o.repeat ? gl.REPEAT : gl.CLAMP_TO_EDGE;
    gl.bindTexture(gl.TEXTURE_2D, t);
    gl.pixelStorei(gl.UNPACK_FLIP_Y_WEBGL, true);
    gl.pixelStorei(gl.UNPACK_COLORSPACE_CONVERSION_WEBGL, gl.NONE);
    if (o.colour) gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, gl.RGBA, gl.UNSIGNED_BYTE, img);
    else gl.texImage2D(gl.TEXTURE_2D, 0, gl.R8, gl.RED, gl.UNSIGNED_BYTE, img);
    gl.pixelStorei(gl.UNPACK_FLIP_Y_WEBGL, false);
    gl.pixelStorei(gl.UNPACK_COLORSPACE_CONVERSION_WEBGL, gl.BROWSER_DEFAULT_WEBGL);
    gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_S, w); gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_T, w);
    gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.LINEAR);
    gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, o.mips ? gl.LINEAR_MIPMAP_LINEAR : gl.LINEAR);
    if (o.mips) gl.generateMipmap(gl.TEXTURE_2D);
    return t;
  };
  Renderer.prototype.fetch = function (key, name) {
    var self = this;
    if (this.T[key] !== undefined) return;
    this.T[key] = null;
    // A picture that never comes leaves its layer with what needs none: a
    // fire still glows and smokes, the storm still flashes.
    load(name.replace(/\*/g, this.small ? '_s' : '')).then(function (im) {
      if (self.dead) return;
      self.T[key] = self.put(im, { colour: key === 'milkyT' || key === 'bedT' || /M$/.test(key), repeat: key === 'milkyT' || key === 'irisT', mips: key === 'eyeO' || key === 'irisT' || key === 'milkyT' });
    }).catch(function () { self.T[key] = false; });
  };
  // One painting, put in its slice when it arrives. A slice nobody asked for
  // stays empty and is never read.
  Renderer.prototype.paint = function (name) {
    var self = this, side = this.small ? 512 : 1024;
    load('paint_' + name + (this.small ? '_s' : '') + '.webp').then(function (im) {
      if (self.dead) return;
      var gl = self.fx.gl, A = gl.TEXTURE_2D_ARRAY, n = self.paints.indexOf(name);
      gl.activeTexture(gl.TEXTURE0 + PAINT_UNIT);
      if (!self.paintT) {
        self.paintT = gl.createTexture();
        gl.bindTexture(A, self.paintT);
        gl.texStorage3D(A, Math.round(Math.log2(side)) + 1, gl.R8, side, side, self.paints.length);
        gl.texParameteri(A, gl.TEXTURE_MIN_FILTER, gl.LINEAR_MIPMAP_LINEAR); gl.texParameteri(A, gl.TEXTURE_MAG_FILTER, gl.LINEAR);
      } else gl.bindTexture(A, self.paintT);
      gl.pixelStorei(gl.UNPACK_FLIP_Y_WEBGL, true);
      gl.pixelStorei(gl.UNPACK_COLORSPACE_CONVERSION_WEBGL, gl.NONE);
      gl.texSubImage3D(A, 0, 0, 0, n, side, side, 1, gl.RED, gl.UNSIGNED_BYTE, im);
      gl.pixelStorei(gl.UNPACK_FLIP_Y_WEBGL, false);
      gl.pixelStorei(gl.UNPACK_COLORSPACE_CONVERSION_WEBGL, gl.BROWSER_DEFAULT_WEBGL);
      gl.generateMipmap(A);
      gl.activeTexture(gl.TEXTURE0);
      self.painted[name] = true;
    }).catch(function () { /* the layer keeps what it draws without it */ });
  };
  // drawn is how far a painting has eased in, 0 until it is here.
  Renderer.prototype.drawn = function (name, dt) {
    if (!this.painted[name]) return 0;
    this.ready[name] = Math.min(1, (this.ready[name] || 0) + dt / 0.6);
    return sm(0, 1, this.ready[name]);
  };
  // has eases from 0 to 1 once a layer's pictures are in, so a slow line
  // makes a fire catch late rather than pop into view.
  Renderer.prototype.has = function (keys, dt) {
    for (var i = 0; i < keys.length; i++) if (!this.T[keys[i]]) return 0;
    var k = keys[0];
    this.ready[k] = Math.min(1, (this.ready[k] || 0) + dt / 0.9);
    return sm(0, 1, this.ready[k]);
  };
  Renderer.prototype.lose = function () {
    if (this.dead) return;
    this.dead = true;
    if (this.canvas.parentNode) this.canvas.parentNode.removeChild(this.canvas);
    if (this.onLost) this.onLost();
  };
  Renderer.prototype.claims = function (kind) { return !this.dead && !!LAYERS[kind]; };
  // Every background but falling asleep, whose looks the scene engine draws.
  Renderer.prototype.claimsBackground = function (bg) { return !this.dead && bg.kind !== 'fall-asleep'; };
  var SLOT = { firelight: 'fire', embers: 'ember', fog: 'fog', rain: 'rain', dust: 'dust', snow: 'snow', stars: 'stars', lightning: 'storm', sigil: 'sigil', eye: 'eye' };
  Renderer.prototype.begin = function () {
    this.u = {};
    for (var k in SLOT) this.u[SLOT[k]] = [0, 0, 0, 0];
    this.bgLook = 0; this.bgP = 0; this.dim = 0; this.letter = 0; this.fogRise = 0; this.at = {};
  };
  // A layer for this frame: u is its build-up (0 to 1), info what the scene
  // engine knows of it: colour, look, seed, since (seconds since it built)
  // and, for the eye and the circle, where it sits in CSS pixels.
  Renderer.prototype.layer = function (kind, u, info) {
    u = Math.max(0, Math.min(1, u));
    if (kind === 'letterbox') { this.letter = Math.max(this.letter, info.bar * (1 - Math.pow(1 - u, 3))); return; }
    var k = SLOT[kind], c = lin(info.color), d = u * u * (3 - 2 * u), slot = this.u[k];
    // The eye, the circle and a storm time their own arrival from u.
    if (kind === 'eye' || kind === 'sigil') d = sm(0, 0.12, u);
    // Two layers of one kind count as the stronger, in its colour.
    if (d < slot[3] || (d === slot[3] && slot[3] > 0)) return;
    this.u[k] = [c[0], c[1], c[2], d];
    this.at[kind] = { u: u, i: info };
    // Fog rises into place as it builds.
    if (kind === 'fog') this.fogRise = -Math.pow(1 - u, 3) * 0.18;
  };
  // The dark behind the layers: at once, an even fade, or a scene change.
  Renderer.prototype.background = function (bg, p) {
    if (bg.kind === 'none') return;
    this.bgLook = CHANGES.indexOf(bg.params && bg.params.look) + 1;
    if (bg.kind === 'black') this.dim = 1;
    else if (this.bgLook && bg.kind === 'fade-to-black') this.bgP = p;
    else this.dim = Math.max(this.dim, p < 0.5 ? 4 * p * p * p : 1 - Math.pow(-2 * p + 2, 3) / 2);
  };
  // The dark the scene engine has finished drawing itself.
  Renderer.prototype.dark = function () { this.dim = 1; };

  // The storm strikes once it has built, then every seven to eleven seconds,
  // and every other strike is further off: light in the clouds and no bolt.
  // One flash a strike, never a strobe.
  Renderer.prototype.storm = function (U) {
    var a = this.at.lightning;
    U.flash = 0; U.boltOn = 0; U.seed = 0;
    if (!a) return;
    var since = a.i.since, seed = a.i.seed, k = 0, s = 0, r;
    U.seed = seed % 97;
    if (since < 0) return;
    for (;;) { r = seeded(seed + k + 1)(); if (s + 7 + 4 * r > since) break; s += 7 + 4 * r; k++; }
    var age = since - s, far = k > 0 && k % 2 === 1;
    if (this.strike !== k) {
      this.strike = k;
      this.strikeX = seeded(seed * 31 + k * 7)() - 0.5;
      if (!far) {
        if (!this.boltCv) { this.boltCv = this.flat.ownerDocument.createElement('canvas'); this.boltCv.width = 1024; this.boltCv.height = 930; }
        paintBolt(this.boltCv, seed * 31 + k * 7 + 1);
        if (this.T.boltT) this.fx.gl.deleteTexture(this.T.boltT);
        this.T.boltT = this.put(this.boltCv, { mips: true });
      }
    }
    U.fall = [this.strikeX * U.asp * 0.55, 0, 0, 0];
    U.flash = (far ? 0.55 : 1) * (age < 0.05 ? age / 0.05 : Math.exp(-(age - 0.05) * 2.6));
    U.boltOn = far ? 0 : age < 0.09 ? 1 : Math.exp(-(age - 0.09) * 5.5);
  };

  // Where the eye's three looks differ is how it comes: the lids part, a
  // burning seam runs along them first, or sparks gather and the open eye
  // shows through. Built, it blinks and glances, and its power surges.
  Renderer.prototype.eyeState = function (U, W, H) {
    var a = this.at.eye;
    if (!a) return;
    var u = a.u, o = a.i, look = o.look, since = o.since, E = eyeOf(o), dark = E[1] === 'DARK', S = o.size * 1.86 / H;
    var slit = (dark ? o.pupil : this.pupil) === 'slit', pw = POWER[o.power] === undefined ? 1 : POWER[o.power], life = LIFE[o.life] || LIFE.awake;
    U.eyeBox = [(o.x - W / 2) / H, 1 - o.y / H, S, S * 0.625];
    U.eyeC = slit ? [0.496, 0.518, 0.2, 1] : [0.5, 0.5, 0.222, 0];
    U.eye = this.u.eye;
    U.eye2 = lin(o.glow || o.color).concat(1);
    // On a narrow screen a god's lesser eyes open above and below it.
    U.eyeK = [E[0], pw, W / H < S * 1.1 ? 1 : 0, sm(-0.5, 3.2, since)];
    var pa = since - 0.6, age = pa - Math.floor(pa / 6.5) * 6.5;
    U.eyeP = pa > 0 ? [age, Math.min(1, pw) * Math.exp(-age * 1.15) * Math.min(1, age / 0.12), 0, life[3]] : [0, 0, 0, life[3]];
    var gather = look === 'gather' ? sm(0.35, 1, u) * 2.2 : -1, reach = look === 'rift' ? sm(0.02, 0.42, u) : 0;
    if (look === 'gather') this.gather = { amt: sm(0, 0.3, u) * (1 - sm(0.75, 1, u)) };
    this.alive(U, a, life, H);
    if (dark) { U.eyeSt = [0, 0, 0, gather]; return; }
    // `way` is how far the lids have come of the way they will go; half
    // closed is the picture in each film where the pupil still reads.
    var way = look === 'gather' ? 1 : look === 'rift' ? sm(0.45, 1, u) : sm(0.08, 1, u), wide = o.lids === 'narrowed' ? (slit ? 0.52 : 0.34) : 1, open = way;
    if (since > 2.5) {
      var gap = life[2] * 1.9, n = Math.floor((since - 2.5) / gap), at = (since - 2.5) - n * gap - 0.5 - (gap - 1.5) * seeded(o.seed + n)();
      if (at > 0 && at < 0.62) open *= 1 - 0.86 * Math.sin(Math.PI * Math.min(1, at < 0.2 ? at / 0.4 : 0.5 + (at - 0.2) / 0.84));
    }
    U.eyeSt = [open * wide * 39, sm(0.955, 1, open * wide), sm(0.1, 0.6, open), gather];
    U.eyeH = [reach, way, 0, 0];
    U.eyeP[2] = sm(0.955, 1, way);
    U.eyeK[3] *= sm(0.955, 1, way);
  };

  // What makes an eye alive: it wakes, finds the viewer, and then its
  // glances, its blinks and its pupil go on without a pattern. eyeG is where
  // it looks, how wide its pupil is and how open its lids are; eyeH is how far
  // its lids are lit, how much of it shows, how sharp the iris picture reads
  // and a flash as it wakes.
  Renderer.prototype.alive = function (U, a, life, H) {
    var u = a.u, o = a.i, s = o.since, seed = o.seed, open = 1, i, n, T = u < 1 ? u * 4 - 4 : s;   // seconds, 0 when it has built
    // Waking: a crack of light, a first squint, then wide, then at rest.
    var wake = [[-2.5, 0], [-2, 0.16], [-1.55, 0.13], [-1, 0.62], [-0.72, 0.5], [-0.25, 1.1], [0.5, 1]];
    if (T < 0.5 && o.look !== 'gather') {
      open = 0;
      for (i = 1; i < wake.length; i++) if (T >= wake[i - 1][0] && T < wake[i][0]) open = wake[i - 1][1] + (wake[i][1] - wake[i - 1][1]) * sm(wake[i - 1][0], wake[i][0], T);
    }
    // Glances. Each holds for a while; the jump itself takes a blink of time.
    var gx = 0, gy = 0, t0 = -1.2, px = -0.055, py = -0.012, jump = 0;
    // Its looks repeat after a quarter of an hour, so a scene left open never
    // has more than that to count through.
    var G = T % 900;
    for (n = 0; n < 1500; n++) {
      var r = seeded(seed * 13 + n * 7 + 1), home = n % 2 === 0;
      var tx = home ? (r() - 0.5) * 0.006 : (((n >> 1) + seed) % 3 === 1 ? 1 : -1) * (0.036 + 0.05 * r()) * life[1], ty = home ? 0.003 : (r() - 0.55) * 0.035 * life[1];
      var hold = (home ? 1.2 + 1.7 * r() : 0.55 + 0.8 * r()) * life[0], dur = 0.05 + 0.6 * Math.abs(tx - px);
      if (G < t0) { gx = px; gy = py; break; }
      if (G < t0 + hold) { var j = sm(0, dur, G - t0); gx = px + (tx - px) * j; gy = py + (ty - py) * j; jump = G - t0; break; }
      t0 += hold; px = tx; py = ty;
    }
    // It never holds quite still.
    gx += 0.0011 * Math.sin(T * 1.9 + seed) + 0.0007 * Math.sin(T * 5.3); gy += 0.0009 * Math.sin(T * 2.3 + 1);
    // Blinks: down fast, up slower, now and then twice.
    if (T > 1.6) {
      var gap = life[2], bn = Math.floor((T - 1.6) / gap), br = seeded(seed + bn * 3), at = (T - 1.6) - bn * gap - 0.4 - (gap - 1.8) * br(), twice = br() < 0.35;
      var bl = function (x) { return x < 0 || x > 0.36 ? 0 : x < 0.09 ? sm(0, 0.09, x) : 1 - sm(0.12, 0.36, x); };
      open *= 1 - 0.985 * Math.max(bl(at), twice ? bl(at - 0.44) : 0);
    }
    open *= 1 + 0.012 * Math.sin(T * 0.9);
    // Now and then it narrows, as if to see you better.
    if (T > 3) open *= 1 - 0.3 * sm(0.55, 0.9, Math.sin(T * 0.62 - 0.9 + seed % 5));
    if (o.lids === 'narrowed') open *= 0.55;
    // The pupil: wide as it wakes, snaps tight on the viewer, then breathes,
    // and flinches at every jump of the eye.
    var tight = sm(-0.35, 0.05, T), pup = (0.95 - 0.75 * tight) + 0.16 * tight * Math.exp(-Math.max(0, T) * 2.2) * Math.sin(Math.max(0, T) * 9);
    pup += tight * (0.1 + life[3] * (0.15 * Math.sin(T * 0.83) + 0.05 * Math.sin(T * 2.1 + 1))) + 0.24 * life[3] * Math.exp(-jump * 2.4) * (1 - Math.exp(-jump * 18)) * tight;
    U.eyeG = [gx, gy, Math.max(0, Math.min(1, pup)), Math.max(0, open)];
    var ring = 2 * Math.PI * 0.6 * 0.128 * U.eyeBox[2] * (this.hdr ? this.hdr.h : H);
    // A burning seam runs along the shut lids; otherwise they are unseen
    // until they part.
    var rift = o.look === 'rift';
    U.eyeH = [rift ? 1.35 * sm(0.03, 0.42, u) : 1.35, rift ? sm(0.02, 0.2, u) : o.look === 'gather' ? 1 : sm(-2.5, -1.7, T), Math.max(0, Math.log(2048 / ring) / Math.LN2 - 0.6), Math.exp(-Math.pow((T + 0.1) / 0.45, 2)) + 0.6 * Math.max(0, U.eyeK[1] - 1) * U.eyeP[1]];
  };

  Renderer.prototype.bits = function (kind, n, amt, col, src, warm, t, W, H) {
    if (amt <= 0) return;
    var fx = this.fx, gl = fx.gl;
    fx.use(this.bp, this.hdr, { t: t, asp: W / H, amt: amt, kind: kind, px: 1 / this.hdr.h, col: col, src: src || [0, 0, 0, 0], warm: warm || [0, 0, 0, 0], letter: this.letter, res: [this.hdr.w, this.hdr.h] });
    gl.enable(gl.BLEND); gl.blendFunc(gl.ONE, gl.ONE);
    gl.drawArraysInstanced(gl.TRIANGLE_STRIP, 0, 4, Math.round(n));
    gl.disable(gl.BLEND);
  };
  Renderer.prototype.render = function (t, w, h) {
    if (this.dead || !w || !h) return;
    var fx = this.fx, gl = fx.gl, now = root.performance.now(), dt = Math.min(0.1, Math.max(0, t - (this.lastT || t)));
    this.lastT = t;
    var dpr = Math.min(2, root.devicePixelRatio || 1), px = [w * dpr, h * dpr];
    if (!this.pace) this.pace = new Pace(w, h);
    this.pace.tick(now);
    var size = this.pace.size(px[0], px[1]), W = size[0], H = size[1];
    if (this.canvas.width !== W || this.canvas.height !== H) { this.canvas.width = W; this.canvas.height = H; }
    if (!this.hdr || this.hdr.w !== W || this.hdr.h !== H) {
      if (this.hdr) { gl.deleteTexture(this.hdr.tex); gl.deleteFramebuffer(this.hdr.fbo); }
      this.dropBloom();
      this.hdr = fx.target(W, H);
    }
    var u = this.u, asp = w / h, U = { nz: this.nz, t: t, asp: asp, letter: this.letter, bgLook: this.bgLook, bgP: this.bgP, dim: this.dim, fogRise: this.fogRise, fall: [0, 0, 0, 0] };
    for (var k in u) U[k] = u[k];
    // The campfire sits low and centred, as wide as a phone allows; a fire
    // out of sight burns below the screen, and only its light and smoke rise.
    var out = !!this.at.firelight && this.at.firelight.i.look === 'glow';
    var fw = Math.min(0.62, asp * 1.15), box = [0, out ? -fw * 0.82 : 0.12, fw, fw * 0.8];
    U.unseen = out ? 1 : 0;
    U.fireBox = box;
    // How near the chosen colour is to fire's own orange.
    var fm = Math.max(u.fire[0], u.fire[1], u.fire[2], 1e-4);
    U.own = 1 - sm(0.15, 0.5, Math.abs(u.fire[0] / fm - 1) + Math.abs(u.fire[1] / fm - 0.35) + Math.abs(u.fire[2] / fm - 0.07));
    U.has = [this.has(['fireT', 'fireM', 'bedT'], dt), 0, this.has(['milkyT'], dt), this.has(['stormT'], dt)];
    U.has2 = [this.has(this.at.eye && eyeOf(this.at.eye.i)[1] === 'DARK' ? ['irisT'] : ['eyeT', 'eyeM', 'eyeO'], dt), 0, 0, 0];
    this.storm(U);
    if (this.at.stars && this.at.stars.i.since > 1) {
      var fs = this.at.stars.i.since - 1, q = Math.floor(fs / 8), age = fs - q * 8, r = seeded(this.at.stars.i.seed + q);
      if (age < 0.8) U.fall = [(r() * 0.7 - 0.5) * asp + 0.44 * age, 0.96 - 0.25 * r() - 0.235 * age, 0, Math.sin(Math.PI * age / 0.8)];
    }
    this.gather = null;
    this.eyeState(U, w, h);
    if (this.at.sigil) {
      var g = this.at.sigil, s = g.i.since, su = g.u;
      if (!this.T.sigT) this.T.sigT = this.put(paintSigil(this.flat.ownerDocument, g.i.seed, this.small ? 768 : 1280), { colour: true, mips: true });
      U.sigBox = [(g.i.x - w / 2) / h, 1 - g.i.y / h, g.i.size / h, 0];
      U.sigP = [sm(0, 0.45, su), 0, sm(0.3, 0.85, su), sm(0.45, 1, su)];
      U.sigTurn = s > 0 ? s * 0.035 : 0;
      U.sigil = [u.sigil[0], u.sigil[1], u.sigil[2], u.sigil[3] * (s > 0 ? 0.88 + 0.12 * Math.sin(s * 1.6 + 1.57) : 1)];
    }
    for (k in { bedT: 1, fireT: 1, fireM: 1, milkyT: 1, stormT: 1, eyeT: 1, eyeM: 1, eyeO: 1, irisT: 1, sigT: 1, boltT: 1 }) U[k] = this.T[k] || this.blank;
    U.drawnA = ['stone', 'ground', 'coals', 'char'].map(function (n) { return this.drawn(n, dt); }, this);
    U.drawnB = [this.drawn('dust', dt), this.drawn('fog', dt), 0, 0];
    if (this.paints.length) {
      gl.useProgram(this.pr.p);
      if (this.paintAt === undefined) this.paintAt = gl.getUniformLocation(this.pr.p, 'paint');
      gl.uniform1i(this.paintAt, PAINT_UNIT);
    }
    fx.draw(this.pr, this.hdr, U);
    var area = Math.min(1, w * h / 9e5), warm = [u.fire[0], u.fire[1], u.fire[2], u.fire[3]];
    if (u.ember[3] > 0) this.bits(0, 170 + 250 * area, u.ember[3], u.ember.slice(0, 3), null, null, t, w, h);
    // Sparks fly up while the page burns, and are gone with it.
    if (this.bgLook === 1 && this.bgP > 0 && this.bgP < 1) this.bits(0, 130, Math.sin(Math.PI * this.bgP), [1, 0.3, 0.06], [(this.bgP * 1.1 - 0.5) * asp, 0.02, 0.5 * asp, 0], null, t * 1.7, w, h);
    if (u.fire[3] > 0) this.bits(0, 34, u.fire[3] * U.has[0], u.fire.slice(0, 3), [box[0], box[1] + box[3] * 0.25, box[2] * 0.42, 0], null, t * 1.5, w, h);
    if (this.gather && this.gather.amt > 0) this.bits(0, 150, this.gather.amt, u.eye.slice(0, 3), [U.eyeBox[0], U.eyeBox[1] - U.eyeBox[3] * 0.55, U.eyeBox[2] * 0.5, 0], null, t, w, h);
    var sparks = this.at.eye ? SPARKS[this.at.eye.i.sparks] || 0 : 0;
    if (sparks) this.bits(0, sparks, sm(0.6, 1, this.at.eye.u) * u.eye[3], U.eye2.slice(0, 3), [U.eyeBox[0], U.eyeBox[1] + U.eyeBox[3] * 0.1, U.eyeBox[2] * 0.4, 0], null, t, w, h);
    if (u.snow[3] > 0) this.bits(1, 500 + 1100 * area, u.snow[3], u.snow.slice(0, 3), null, warm, t, w, h);
    if (u.rain[3] > 0) this.bits(2, 380 + 720 * area, u.rain[3], u.rain.slice(0, 3), null, warm, t, w, h);
    if (u.dust[3] > 0) this.bits(3, 160 + 420 * area, u.dust[3] * 0.9, u.dust.slice(0, 3), null, warm, t, w, h);
    fx.finish(this.hdr, { t: t, alpha: true, hue: true, bloom: 0.12, grain: 0.025, fringe: 0.005, vig: 0.3 });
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
  // The bloom's chain of shrunk pictures belongs to one size; a step in
  // sharpness makes a new one, so the old is given back.
  Renderer.prototype.dropBloom = function () {
    var gl = this.fx.gl, B = this.fx._bloom;
    if (!B) return;
    B.mips.forEach(function (m) { gl.deleteTexture(m.tex); gl.deleteFramebuffer(m.fbo); });
    gl.deleteProgram(B.down.p); gl.deleteProgram(B.up.p);
    this.fx._bloom = null;
  };
  Renderer.prototype.destroy = function () {
    var lose = this.fx && this.fx.gl.getExtension('WEBGL_lose_context');
    this.dead = true;
    if (lose) lose.loseContext();
    if (this.canvas.parentNode) this.canvas.parentNode.removeChild(this.canvas);
  };

  root.ChronicleCutsceneFX = {
    changes: CHANGES.slice(),
    Pace: Pace,
    // The renderer for one showing, or null when the scene engine should
    // draw everything itself: no WebGL2, or motion reduced. opts.scene is
    // the scene as the engine reads it, so only its layers are prepared;
    // opts.onLost is called if the device takes the WebGL context away.
    attach: function (el, flat, opts) {
      opts = opts || {};
      if (opts.reduced || !FX.can()) return null;
      try { var r = new Renderer(el, flat, opts.scene || {}); r.onLost = opts.onLost; return r; } catch (e) { if (root.console) root.console.warn('Cut scene effects:', e.message); return null; }
    }
  };
})(typeof window !== 'undefined' ? window : globalThis);
