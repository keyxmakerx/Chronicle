// cutscene_fx.js: the cut scene engine's layers drawn on the effects engine
// (window.ChronicleCutsceneFX). It draws the dark, every layer and the scene
// changes on one WebGL canvas and puts the frame through the engine's finish;
// the scene engine keeps only the words. Fire, the eye, clouds, dust and the
// night sky start from pictures in cut_tex/ (filmed or painted, grey, and
// coloured here), so a phone looks pictures up instead of working them out.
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
    firelight: { on: 'FIRE', tex: { fireT: 'fire*.webp', fireM: 'fire_m.png', bedT: 'fire_bed.webp' } },
    embers: { on: 'EMBER', tex: {} },
    fog: { on: 'FOG', tex: {} },
    rain: { on: 'RAIN', tex: {} },
    snow: { on: 'SNOW', tex: {} },
    dust: { on: 'DUST', tex: { smokeT: 'smoke.webp' } },
    stars: { on: 'STARS', tex: { milkyT: 'milky.webp' } },
    lightning: { on: 'STORM', tex: { stormT: 'storm.webp' } },
    sigil: { on: 'SIGIL', tex: {} },
    eye: { on: 'EYE', tex: {} },
    letterbox: { on: '', tex: {} }
  };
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
    'uniform sampler2D nz,bedT,fireT,fireM,smokeT,milkyT,stormT,eyeT,eyeM,eyeO,sigT,boltT;',
    'uniform float t,asp,letter,bgLook,bgP,dim,seed;',
    'uniform vec4 fire,ember,fog,rain,dust,snow,stars,storm,sigil,eye;uniform vec4 has,has2;',
    'uniform float fogRise,flash,boltOn,own,unseen;uniform vec4 fireBox;uniform vec4 eyeBox;uniform vec4 eyeSt;uniform vec4 eyeC;uniform vec4 sigBox;uniform vec4 sigP;uniform float sigTurn;uniform vec4 fall;',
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
    // Burns away: the edge follows a grain, glows like an ember and chars
    // the page just ahead of it.
    '  float n=N(p*3.2)*.5+.5+(uv.x-.5)*.45+N(p*17.)*.05;float e=n-mix(-.06,1.06,k);',
    '  float black=1.-smoothstep(0.,.004,e);float charr=(1.-smoothstep(0.,.07,e))*.85;',
    '  vec3 glow=heatRamp(1.-clamp(e/.03,0.,1.))*step(0.,e)*2.4*step(.001,k);',
    '  glow+=vec3(1.,.3,.06)*exp(-max(e,0.)*90.)*.25*step(.001,k);',
    '  float a=max(black,charr);return vec4(glow*(1.-black)+vec3(.06,.025,.006)*charr*(1.-black),max(a,lum(glow)));}',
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
    // Billows: big heads of dust bulge out of the front and roll forward.
    '  vec2 w=vec2(p.x*1.8-t*.5,uv.y*2.2);w+=.8*vec2(N3(w*.8+vec2(-t*.2,0.)),N3(w*.8+5.+t*.1));',
    '  float roll=N(w)*.5+.5;float heads=N3(vec2(uv.y*1.7,t*.18))*.22+N3(vec2(uv.y*4.,t*.35+4.))*.07;',
    '  float e=uv.x-mix(-.35,1.9,k)+heads+(roll-.5)*.16;',
    '  float body=1.-smoothstep(-.03,.03,e);float deep=1.-smoothstep(-.6,-.05,e);',
    '  vec3 amber=vec3(.55,.28,.09);float end=1.-smoothstep(.85,1.,k);float on=step(.001,k);',
    // Lit from ahead: the billows facing the light glow, the folds stay dark.
    '  float face=clamp((roll-(N(w-vec2(.09,.04))*.5+.5))*5.+.5,0.,1.);',
    '  vec3 dc=amber*(.06+.5*face*roll)*(1.-deep)*end;',
    '  float rim=exp(-e*e/.0008)*(.35+.6*face)*on*end;',
    '  float gr=smoothstep(.82,1.,gnoise(vec2(p.x*26.-t*9.,uv.y*110.))*.5+.5)*(1.-smoothstep(0.,.3,abs(e)))*on*end;',
    '  vec3 l=amber*rim*.35+vec3(1.,.75,.45)*gr*.25;float haze=(1.-smoothstep(0.,.45,e))*.45*on;',
    '  return vec4(dc*body+amber*.05*haze*(1.-body)+l,clamp(max(max(body,haze*(1.-body)),lum(l)*.8),0.,1.));}',
    // Light sweeps: a band of light crosses the page and leaves the dark
    // scene behind it.
    ' float e=uv.x*.72+(1.-uv.y)*.25+N3(p*2.)*.05-mix(-.16,1.14,k);float s=sin(k*3.14159);',
    ' float black=max(1.-smoothstep(-.06,.02,e),.4*smoothstep(0.,.35,k));',
    ' vec3 l=vec3(1.,.78,.48)*(exp(-e*e/.0006)*1.8+exp(-e*e/.006)*.35)*s;',
    ' l*=.55+.9*N3(vec2((uv.x*.25-uv.y*.72)*28.,t*.4));l+=vec3(1.,.9,.75)*exp(-e*e/.0003)*exp(-(uv.y-.5)*(uv.y-.5)*9.)*.8*s;',
    ' return vec4(l*(1.-black*.6),clamp(max(black,lum(l)*.8),0.,1.));}',
    '#ifdef EYE',
    // The line where the closed lids meet in each film, traced from its first
    // picture, so a seam of light lies in the real gap (0 to 1, y up).
    'float lidLine(float x){x=x*2.-1.;vec4 k=eyeC.w>.5?vec4(.4406,-.0588,.2377,-.2685):vec4(.3779,-.0649,.254,-.0754);return k.x+x*(k.y+x*(k.z+x*(k.w-x*(eyeC.w>.5?.4112:.4311))));}',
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
    ' {vec2 q=(p-sigBox.xy)/sigBox.z;float r=length(q),an=atan(q.x,q.y)/6.28318+.5;float st=sin(sigTurn),ct=cos(sigTurn);',
    '  if(r<1.35){vec2 u1=mat2(ct,-st,st,ct)*q,u2=mat2(ct,st,-st,ct)*q;vec4 s0=texture(sigT,q/2.4+.5),s1=texture(sigT,u1/2.4+.5),s2=texture(sigT,u2/2.4+.5);',
    '   float w=.02;float k0=s0.r*smoothstep(an-w,an,sigP.x*1.03),k1=s1.g*smoothstep(an-w,an,sigP.w*1.03),k2=s2.b*smoothstep(r,r+.12,sigP.z*1.12);',
    '   float mol=.62+.55*N(q*5.+vec2(t*.09,-t*.13))+.35*N(q*17.-t*.2);float l=(k0+k1*(.75+.35*N3(vec2(an*40.,t*1.4)))+k2*.85)*clamp(mol,.12,1.3);',
    '   vec3 c=sigil.rgb/max(max(sigil.r,sigil.g),max(sigil.b,.001));l*=sigil.a;',
    '   col+=c*l*.95+mix(c,vec3(1),.7)*pow(l,3.)*1.5;',
    '   float sm=N(q*1.6+vec2(0.,-t*.12)+.5*N3(q*1.3+t*.04))*.5+.5;float ed=smoothstep(1.35,.95,r);col+=c*(sm*sm*exp(-abs(r-.86)*4.5)*.07*sigP.x+exp(-r*2.2)*.03*sigP.z)*ed*sigil.a;}}',
    '#endif',
    // The eye: a filmed eye opening. The film holds how the lids part; once
    // open, a sharper still takes over and lives: the pupil tightens and
    // eases, light gutters inside the iris, and it blinks. eyeSt is (film
    // frame, still, seam, sparks); eyeC is (pupil centre, iris radius, slit).
    '#ifdef EYE',
    ' {vec2 q=(p-eyeBox.xy)/eyeBox.z+vec2(.5);q.y=(p.y-eyeBox.y)/eyeBox.w+.5;float d=eye.a;vec3 c=eye.rgb/max(max(eye.r,eye.g),max(eye.b,.001));',
    '  if(q.x>0.&&q.x<1.&&q.y>0.&&q.y<1.){vec2 e=(q-eyeC.xy)*vec2(1.,eyeBox.w/eyeBox.z);float r=length(e)/eyeC.z;',
    // The pupil: the iris is pulled in or let out round it.
    '   float br=.5*sin(t*.9)+.35*N3(vec2(t*.8,5.));vec2 pull=eyeC.w>.5?vec2(e.x*.34,e.y*.04):e*.16;vec2 qo=q-pull*br*exp(-r*r*5.)*vec2(1.,eyeBox.z/eyeBox.w)*eyeSt.y;',
    '   float v=flip(eyeT,eyeM,q,eyeSt.x,vec2(8.,5.),-40.,vec2(.002,.0032));v=mix(v,texture(eyeO,qo).r,eyeSt.y);v*=v*has2.x;',
    '   float iris=1.-smoothstep(.72,1.12,r);float lig=N(vec2(atan(e.y,e.x)*1.2732,r*1.5-t*.16)+3.)*.5+.5;',
    // A rift and gathered sparks show the eye only as they reveal it.
    '   float vis=mix(1.,smoothstep(.0,.25,eyeSt.w*1.4-r*.42),step(0.,eyeSt.w));',
    '   float edge=smoothstep(0.,.22,q.x)*smoothstep(1.,.78,q.x)*smoothstep(0.,.2,q.y)*smoothstep(1.,.8,q.y);edge*=1.-smoothstep(.35,.62,length((q-.5)*vec2(1.,.8)));',
    '   vec3 skin=mix(vec3(lum(c)),c,.45)*v*.85*(.55+.9*exp(-r*1.1)*flick*eyeSt.z);',
    '   vec3 ci=mix(vec3(lum(c)),c,.82);vec3 in_=hot(ci,clamp(v*2.4,0.,1.))*(v*2.6+v*v*3.)*(.5+.9*lig)*(.8+.25*flick);',
    '   vec3 l=mix(skin,in_,iris*eyeSt.z);a=max(a,edge*vis*d*.9);col+=l*edge*vis*d;}',
    '  col+=c*exp(-length((p-eyeBox.xy)/eyeBox.z)*7.)*.035*flick*eyeSt.z*d;',
    // The seam a rift burns across the closed lids before they part.
    '  if(sigP.y>0.&&q.x>.18&&q.x<.82){float x=abs(q.x-.5)/.275,y=(q.y-lidLine(q.x))*eyeBox.w/eyeBox.z+.002*N(vec2(q.x*34.,2.));float on=1.-smoothstep(sigP.y-.35,sigP.y,x*.88+.06*N(vec2(q.x*24.,t*.4)));',
    // It goes out as they part, so no line is left hanging in the gap.
    '   float s=on*sigP.w*(1.-smoothstep(.5,4.5,eyeSt.x))*d;',
    '   float th=.0021*(1.15-x*.8)*(1.+.5*N3(vec2(q.x*17.,t*.5)));float li=exp(-y*y/(th*th*2.))*2.4+exp(-abs(y)*60.)*.3;col+=hot(c,clamp(li*.5,0.,1.))*li*s*(.8+.35*N(vec2(q.x*9.-t*.5,t*.5)));',
    // Its light falls on the lids either side.
    '   float hv=flip(eyeT,eyeM,q,eyeSt.x,vec2(8.,5.),-40.,vec2(.002,.0032));col+=c*hv*sqrt(hv)*has2.x*exp(-abs(y)*13.)*smoothstep(1.25,.5,x)*s*1.1;}}',
    '#endif',
    // Firelight. fireBox is the picture's box (centre x, foot y, width,
    // height); its light falls on the ground in front and the air above.
    '#ifdef FIRE',
    ' {float d=fire.a;vec3 c=fire.rgb/max(max(fire.r,fire.g),max(fire.b,.001));float top=.5*d*smoothstep(.3,1.,uv.y);col*=1.-top;a=a+(1.-a)*top;',
    '  vec2 q=vec2((p.x-fireBox.x)/fireBox.z+.5,(p.y-fireBox.y)/fireBox.w);float gy=fireBox.y+fireBox.w*.17;',
    '  vec2 dv=vec2(p.x-fireBox.x+.02*N3(vec2(t*.6,3.)),p.y-gy-fireBox.w*.12);float dd=length(dv*vec2(.8,1.));',
    // The ground: broken earth seen low, lit by nothing but the fire.
    '  float z=max(gy-p.y+.012,.0)/.1;float gd=smoothstep(0.,.12,z);vec2 gp=vec2(dv.x*5./(.9+z*.6),2.2*log(z+.25));',
    '  float er=N(gp*2.6)*.6+N(gp*7.+3.)*.4,er2=N((gp+vec2(sign(dv.x)*.03,.05))*2.6)*.6+N((gp+vec2(sign(dv.x)*.03,.05))*7.+3.)*.4;float rel=clamp(.34+(er-er2)*2.6+er*.3,0.,1.);',
    '  vec3 lit=c*sqrt(c)*rel*exp(-length(dv*vec2(1.5,2.4))*3.8)*.34*flick*gd;',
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
    // Fog: three banks of warped mist at three depths, densest low, lit warm
    // from below when a fire burns.
    '#ifdef FOG',
    ' {float d=fog.a;vec3 c=fog.rgb;float veil=.2*d;col*=1.-veil;a=a+(1.-a)*veil;float tot=0.;vec3 lit=vec3(0);',
    '  for(int i=0;i<3;i++){float fi=float(i);float sp=(fi==1.?-.025:.018+fi*.012);',
    '   vec2 q=vec2(p.x*(1.1+fi*.55)+t*sp*(1.+fi),(uv.y-fogRise)*(2.2+fi*.9)+fi*3.1);',
    '   q+=.55*vec2(N3(q*.8+vec2(t*.03,fi)),N3(q*.8+vec2(4.2,-t*.025)));',
    '   float hgt=1.-smoothstep(.08+fi*.12,.42+fi*.17,uv.y-fogRise);float n=N(q);',
    // Each bank is lit from above: brighter where it thins toward the light.
    '   float m=smoothstep(-.15,.55,n+.12)*hgt*(.45+fi*.18);float up=clamp(.55+(n-N(q+vec2(.05,.16)))*1.7,.12,1.2);',
    '   tot=1.-(1.-tot)*(1.-m*d);lit+=c*m*up*(.42+.2*fi);}',
    '  lit+=fire.rgb*fire.a*.22*exp(-length(vec2(p.x*.8,p.y-.2))*3.6)*tot*flick;',
    '  col=col*(1.-tot*.7)+lit*d*.5;a=a+(1.-a)*tot*.7;}',
    '#endif',
    // Dust storm: the light drops and turns amber, and billows of filmed
    // smoke roll past at three depths, the nearest fastest and darkest.
    '#ifdef DUST',
    ' {float d=dust.a;vec3 c=dust.rgb;float gust=.75+.25*N3(vec2(t*.3,7.));vec3 sky=c*c*(.03+.1*smoothstep(1.1,.2,uv.y));',
    '  col=mix(col,col*c*.8,d)*(1.-.75*d)+sky*d;a=a+(1.-a)*.92*d;',
    '  for(int i=0;i<3;i++){float fi=float(i);float w=4.6-fi*.7;float off=t*(.1+fi*.11)+fi*.37;',
    '   vec2 q=vec2((p.x-off*3.-(uv.y-.3)*.55)/w,(uv.y+.12*fi-.02)/(1.15+fi*.15));q+=vec2(.05,.07)*vec2(N3(q*vec2(5.,3.)+vec2(t*.22,fi*2.)),N3(q*vec2(5.,3.)+vec2(3.1+fi,-t*.16)));',
    '   float edge=smoothstep(-.02,.1,q.y);float s=textureLod(smokeT,vec2(fi==1.?-q.x:q.x,clamp(q.y,.0,.985)),0.).r*has.y;',
    '   float low=1.-smoothstep(.35+.15*fi,1.05,uv.y);float m=smoothstep(.02,.5,s+.28*low)*(.62+.12*fi);float sh=smoothstep(.05,1.,s);',
    '   vec3 dc=c*(.012+.24*sh*sh)*(1.-.22*fi)+c*c*.03;',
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
    '  float sheet=smoothstep(.1,.6,N3(vec2(p.x*1.1+uv.y*.35+t*.35,uv.y*.35+t*.8)));vec3 l=rain.rgb*(mist*.085+sheet*.022)*d;l+=fire.rgb*fire.a*mist*.12;col+=l;a=max(a,clamp(lum(l)*2.,0.,1.));}',
    '#endif',
    '#ifdef SNOW',
    ' {float d=snow.a;vec2 q=vec2(p.x*1.1+t*.05,uv.y*2.4);q+=.4*vec2(N3(q+t*.05),N3(q+3.));float m=(N(q)*.5+.5)*(1.-smoothstep(0.,.45,uv.y));vec3 l=snow.rgb*m*m*.05*d;col+=l;a=max(a,clamp(lum(l)*2.,0.,1.));}',
    '#endif',
    // The glow embers rise out of, caught in slow smoke so it reads as light
    // on haze rather than a flat band.
    '#ifdef EMBER',
    ' if(ember.a>0.){vec2 eq=vec2(p.x*2.2,uv.y*3.-t*.12);eq+=.5*vec2(N3(eq*.9+t*.05),N3(eq*.9+3.-t*.04));float smk=smoothstep(-.25,.45,N(eq)*1.2+.1*N(eq*3.1));smk*=smk;vec3 c=ember.rgb*mix(vec3(1),ember.rgb,.4);',
    '  vec3 g=c*.2*ember.a*(1.-smoothstep(0.,.5-.12*smk,uv.y))*(.1+1.1*smk)*(.85+.15*N3(vec2(p.x*2.,t*.7)));col+=g;a=max(a,clamp(lum(g)*1.5,0.,1.));}',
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
    'vec2 fly(float id,float t,float z){float r1=h1(id),r2=h1(id+.37),r3=h1(id+.71);vec2 v=kind<1.5?vec2(-.035,-.115)*(.45+1.5*z):kind<2.5?vec2(-.3,-1.75)*(.6+.75*z):vec2(1.25,-.07)*(.5+z);',
    ' float gust=kind<1.5?.03*sin(t*.31)+.012*sin(t*.83+1.):0.;vec2 m=kind>1.5&&kind<2.5?vec2(.12):vec2(.06);vec2 box=vec2(asp,1.)+2.*m;',
    ' vec2 s=kind<1.5?vec2(.016*sin(t*mix(.6,1.6,r3)+r1*40.)+gust*(.5+z),.006*sin(t*1.3+r2*30.)):kind<2.5?vec2(0):vec2(0.,.02*sin(t*3.+r2*40.));',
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
    ' }else{float z=h1(id+.13);z*=z;float lens=kind<1.5?step(.982,h1(id+.81)):0.;z=mix(z,1.3,lens);vec2 p=fly(id,t,z);soft=lens;float on=step(h1(id+.9),amt);heat=1.;',
    '  if(kind<1.5){float s=lens>.5?mix(.014,.034,h1(id+.23)):mix(.001,.005,z*z+.12*h1(id+.29));pos=p+c*s*vec2(1.,mix(.8,1.15,h1(id+.5)));fade=on*(lens>.5?.035:mix(.07,.6,z)*(.5+h1(id+.17)))*min(1.,s/px);}',
    '  else{vec2 dir=normalize(kind<2.5?vec2(-.3,-1.75):vec2(1.25,-.07+.12*(h1(id+.4)-.5)));vec2 nr=vec2(-dir.y,dir.x);float l=kind<2.5?mix(.018,.075,z)*(.6+.8*h1(id+.3)):mix(.002,.011,z)*(.5+h1(id+.3));float s=kind<2.5?mix(.0007,.0017,z):mix(.0007,.002,z);',
    '   float w=max(s,px*.75);pos=p+dir*c.y*l+nr*c.x*w;float g=kind<2.5?1.:smoothstep(-.3,.8,sin(p.x*3.1-t*2.7)+sin(p.y*7.+t*1.1+p.x*2.));fade=on*g*(s/w)*(kind<2.5?mix(.1,.42,z):mix(.25,.7,z));}',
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
      this.kinds = kinds;
      this.pr = fx.prog(defs + SRC);
      if (/embers|firelight|snow|rain|dust|eye/.test(kinds.join())) this.bp = fx.prog(BITS_FS, BITS_VS);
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
    this.T = {}; this.ready = {};
    (scene.overlays || []).forEach(function (o) {
      var L = LAYERS[o.kind];
      if (!L) return;
      // A fire out of sight needs no picture of it.
      if (o.kind !== 'firelight' || o.params.look !== 'glow') for (var k in L.tex) self.fetch(k, L.tex[k]);
      if (o.kind === 'eye') {
        var pup = o.params.pupil === 'slit' ? 'slit' : 'round';
        // One scene holds one eye's pictures: the first eye's.
        if (self.pupil) return;
        self.pupil = pup;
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
    load(name.replace('*', this.small ? '_s' : '')).then(function (im) {
      if (self.dead) return;
      self.T[key] = self.put(im, { colour: key === 'milkyT' || key === 'bedT' || /M$/.test(key), repeat: key === 'smokeT' || key === 'milkyT', mips: key === 'eyeO' || key === 'milkyT' });
    }).catch(function () { self.T[key] = false; });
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
  // shows through. Built, it blinks now and then.
  Renderer.prototype.eyeState = function (U, W, H) {
    var a = this.at.eye;
    if (!a) return;
    var u = a.u, look = a.i.look, since = a.i.since, slit = this.pupil === 'slit', S = a.i.size * 1.86 / H;
    U.eyeBox = [(a.i.x - W / 2) / H, 1 - a.i.y / H, S, S * 0.625];
    U.eyeC = slit ? [0.496, 0.518, 0.2, 1] : [0.5, 0.5, 0.222, 0];
    var open = look === 'gather' ? 1 : look === 'rift' ? sm(0.45, 1, u) : sm(0.08, 1, u);
    if (since > 2.5) {
      var gap = 8.5, n = Math.floor((since - 2.5) / gap), at = (since - 2.5) - n * gap - 1 - 5 * seeded(a.i.seed + n)();
      if (at > 0 && at < 0.62) open = 1 - 0.86 * Math.sin(Math.PI * Math.min(1, at < 0.2 ? at / 0.4 : 0.5 + (at - 0.2) / 0.84));
    }
    var still = sm(0.955, 1, open), lit = sm(0.1, 0.6, open);
    U.eyeSt = [open * 39, still, lit, look === 'gather' ? sm(0.35, 1, u) * 2.2 : -1];
    U.sigP = [0, look === 'rift' ? sm(0.02, 0.4, u) : 0, 0, look === 'rift' ? 1 - sm(0.5, 0.68, u) : 0];
    U.eye = this.u.eye;
    if (look === 'gather') this.gather = { amt: sm(0, 0.3, u) * (1 - sm(0.75, 1, u)) };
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
    U.has = [this.has(['fireT', 'fireM', 'bedT'], dt), this.has(['smokeT'], dt), this.has(['milkyT'], dt), this.has(['stormT'], dt)];
    U.has2 = [this.has(['eyeT', 'eyeM', 'eyeO'], dt), 0, 0, 0];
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
    for (k in { bedT: 1, fireT: 1, fireM: 1, smokeT: 1, milkyT: 1, stormT: 1, eyeT: 1, eyeM: 1, eyeO: 1, sigT: 1, boltT: 1 }) U[k] = this.T[k] || this.blank;
    fx.draw(this.pr, this.hdr, U);
    var area = Math.min(1, w * h / 9e5), warm = [u.fire[0], u.fire[1], u.fire[2], u.fire[3]];
    if (u.ember[3] > 0) this.bits(0, 170 + 250 * area, u.ember[3], u.ember.slice(0, 3), null, null, t, w, h);
    if (u.fire[3] > 0) this.bits(0, 34, u.fire[3] * U.has[0], u.fire.slice(0, 3), [box[0], box[1] + box[3] * 0.25, box[2] * 0.42, 0], null, t * 1.5, w, h);
    if (this.gather && this.gather.amt > 0) this.bits(0, 150, this.gather.amt, u.eye.slice(0, 3), [U.eyeBox[0], U.eyeBox[1] - U.eyeBox[3] * 0.55, U.eyeBox[2] * 0.5, 0], null, t, w, h);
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
