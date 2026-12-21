// spells.js: spell effects on the live engine, seen from above as on a battle
// map. Every spell is a shape (bolt, beam, cone, ring, burst, aura) drawn in
// an element (fire, frost, lightning, shadow), so six shapes and four elements
// make twenty-four spells from ten pieces. A shape says where the spell is and
// how dense it is at each point; the element says what that density looks
// like. A look decides how the element is drawn: as matter (flame, ice, arcs,
// smoke), as crisp light, or as matter that first writes a sigil at the caster.
// The timing of each spell is a score, so a later thread edits notes, not maths.
(function (root) {
  'use strict';

  var ELEMENTS = ['fire', 'frost', 'lightning', 'shadow'];
  var SHAPES = ['bolt', 'beam', 'cone', 'ring', 'burst', 'aura'];
  var LOOKS = ['matter', 'light', 'sigil'];

  var FS = FX.NOISE + [
    'uniform sampler2D tokA,tokB;uniform float hasTok,t,look,el,flash,hurt,lift,uCone,uRing,uBurst,uCharge;uniform vec2 res,A,B,shake,uGather,uSigil,uBolt,uBeam,uAura,BP,AP;',
    'const float PI=3.14159265,TAU=6.2831853,R=.085;',
    'vec3 em=vec3(0.),gl=vec3(0.),gem=vec3(0.);float ab=0.,mk=0.,rime=0.;',
    'float eout(float x){x=clamp(x,0.,1.);return 1.-(1.-x)*(1.-x)*(1.-x);}',
    'float env(float age,float a,float b,float c){return smoothstep(0.,a,age)*(1.-smoothstep(b,c,age));}',
    'mat2 rot(float a){float c=cos(a),s=sin(a);return mat2(c,-s,s,c);}',
    'vec3 vor3(vec2 x){vec2 n=floor(x),f=fract(x);float d1=8.,d2=8.,id=0.;for(int j=-1;j<=1;j++)for(int i=-1;i<=1;i++){vec2 g=vec2(i,j);vec2 r=g+hash22(n+g)-f;float d=dot(r,r);if(d<d1){d2=d1;d1=d;id=hash12(n+g+.5);}else if(d<d2)d2=d;}return vec3(sqrt(d1),sqrt(d2),id);}',
    'vec2 vor(vec2 x){vec2 n=floor(x),f=fract(x);float d1=8.,d2=8.;for(int j=-1;j<=1;j++)for(int i=-1;i<=1;i++){vec2 g=vec2(i,j);vec2 r=g+hash22(n+g)-f;float d=dot(r,r);if(d<d1){d2=d1;d1=d;}else if(d<d2)d2=d;}return vec2(sqrt(d1),sqrt(d2));}',
    'float line(float d,float w){float aa=1.5/res.y;return smoothstep(w+aa,w-aa,abs(d));}',
    // Light-look colours: one per element, bright enough to bloom.
    'vec3 lcol(int e){return e==0?vec3(1.,.5,.16):e==1?vec3(.45,.82,1.):e==2?vec3(.72,.74,1.):vec3(.68,.36,1.);}',

    // Matter: what a density looks like as the element itself. q is the
    // noise position, already carried along the way the spell moves.
    'void matter(float d,vec2 q,float age,float fade){',
    ' if(d*fade<.003)return;int e=int(el+.5);',
    ' if(e==0){vec2 w=q*1.3+vec2(fbm3(q*.6+age*.8),fbm3(q*.6+4.-age*.7))*1.3;float n=fbm(w)*.5+.5,n2=gnoise(q*4.2+age*3.)*.5+.5;',
    '  float heat=clamp(d*(.3+1.25*n)-.42-(1.-fade)*1.25+.18*n2,0.,.92);em+=heatRamp(heat)*1.2;',
    '  float sm=clamp(d*1.5*n-.3,0.,1.)*smoothstep(.2,.8,age)*(1.-smoothstep(1.3,2.2,age));ab=max(ab,sm*.75*(1.-min(heat*2.,1.)));',
    '  gl+=vec3(1.,.42,.12)*min(d,1.)*fade*.3;}',
    ' else if(e==1){float n=fbm(q*.8)*.5+.5;vec3 v=vor3(q*2.1+vec2(fbm3(q*.5),0.)*.8);float edge=1.-smoothstep(0.,.06,v.y-v.x),fac=v.z;',
    '  float th=.46+(1.-fade)*.5,ice=smoothstep(th,th+.06,d*(.3+.9*n))*fade,mist=clamp(d*(.5+.7*n),0.,1.)*fade*(1.-ice*.6);',
    '  vec3 ic=mix(vec3(.05,.22,.55),vec3(.62,.9,1.),fac)*(.3+.7*fac);float gli=step(.96,fac)*(.6+.4*sin(t*9.+fac*90.));',
    '  em+=(ic*.75+vec3(.8,.95,1.)*edge*.85+vec3(1.)*gli*.8)*ice+vec3(.32,.55,.95)*mist*.22;',
    '  gl+=vec3(.3,.62,1.)*(ice*.3+mist*.16);}',
    ' else if(e==2){float sd=floor(t*14.);',
    '  float a1=smoothstep(.035,0.,abs(gnoise(q*1.1+sd*3.7))),a2=smoothstep(.025,0.,abs(gnoise(q*2.4-sd*1.3+9.)));',
    '  float body=clamp(d,0.,1.4)*fade,arcs=(a1+.5*a2)*smoothstep(.3,.8,d)*step(.5,fbm3(q*.4+sd*.7)*.5+.5+d*.3);',
    '  em+=(vec3(1.)*1.5+vec3(.45,.55,1.)*1.6)*arcs*body+vec3(.3,.36,1.)*body*.1;gl+=vec3(.45,.5,1.)*body*.28;}',
    ' else{vec2 w=q+vec2(fbm3(q*.7+age*.35),fbm3(q*.7+5.-age*.3))*1.25;float n=fbm(w)*.5+.5;',
    '  float sh=(1.-fade)*.7,s=smoothstep(.25+sh,.7+sh,d*(.35+.95*n));ab=max(ab,s*.92);float fr=smoothstep(.02,.12,s)*(1.-smoothstep(.14,.42,s));',
    '  em+=vec3(.42,.16,.85)*fr*.6+vec3(.85,.55,1.)*pow(n,10.)*s*.8;gl+=vec3(.28,.1,.5)*min(d,1.)*fade*.06;}',
    '}',
    // Light: the same density drawn as crisp lines, a contour and a pattern
    // that says which element it is, with no noise eating the shape.
    'void light(float d,vec2 q,float age,float fade){',
    ' if(d*fade<.003)return;int e=int(el+.5);vec3 c=lcol(e);float fw=max(fwidth(d),1e-4);',
    ' float iso=smoothstep(1.6,0.,abs(d-.5)/fw)+.55*smoothstep(1.2,0.,abs(d-.9)/fw),pat;',
    ' if(e==0)pat=abs(fract(q.x*.55+abs(fract(q.y*.18)-.5)*1.6)-.5);',
    ' else if(e==1){vec2 h=q*.42;vec2 r=vec2(1.,1.732);vec2 a=mod(h,r)-r*.5,b=mod(h-r*.5,r)-r*.5;vec2 g=dot(a,a)<dot(b,b)?a:b;g=abs(g);pat=.5-max(dot(g,normalize(r)),g.x);}',
    ' else if(e==2)pat=abs(q.y*.3-abs(fract(q.x*.3)-.5)*1.2-.3*floor(fract(t*7.)*3.)/3.)*1.4;',
    ' else pat=abs(fract(length(q)*.32-age*.5)-.5);',
    ' float pl=smoothstep(.07,.025,pat)*smoothstep(.45,.6,d);',
    ' em+=c*(iso*1.5+pl*.8+smoothstep(.3,1.,d)*.1)*fade;gl+=c*min(d,1.)*fade*.32;',
    ' if(e==3)ab=max(ab,smoothstep(.35,.65,d)*.55*fade);}',
    'void put(float d,vec2 q,float age,float fade){if(look>.5&&look<1.5)light(d,q,age,fade);else matter(d,q,age,fade);}',
    'float rough(){return look>.5&&look<1.5?0.:1.;}',
    // What a spell leaves on the floor: scorch, rime, a burnt branching
    // figure, a stain. It outlasts the spell and fades on its own.
    'void mark(float m,vec2 q){m*=rough();if(m<.002)return;int e=int(el+.5);',
    ' if(e==0){mk=max(mk,m*.72);float n=fbm(q*1.6)*.5+.5;gem+=heatRamp(smoothstep(.62,.95,n)*m*.75)*.35;}',
    ' else if(e==1){vec2 v=vor(q*1.6);float pt=smoothstep(.45,.75,fbm3(q*.35)*.5+.5);rime=max(rime,m*pt*(.12+.4*(1.-smoothstep(0.,.05,v.y-v.x))));}',
    ' else if(e==2){float l=smoothstep(.07,0.,abs(gnoise(q*.9+3.))),l2=smoothstep(.05,0.,abs(gnoise(q*2.1+7.)));mk=max(mk,m*(.06+(l+.5*l2)*.32));gem+=vec3(.4,.5,1.)*(l+.5*l2)*m*.05;}',
    ' else mk=max(mk,m*.3);}',

    // A forked line of lightning from a to b, as far as grow along it.
    'float bolt(vec2 p,vec2 a,vec2 b,float grow,float sd){vec2 v=b-a;float len=length(v);vec2 d=v/len,n=vec2(-d.y,d.x);float s=dot(p-a,d)/len,off=dot(p-a,n);',
    ' float tp=smoothstep(0.,.06,s)*smoothstep(1.,.94,s);float j=rough()>.5?(fbm3(vec2(s*6.,sd))*.075+gnoise(vec2(s*38.,sd*1.7))*.009)*tp:(abs(fract(s*7.+t*2.)-.5)-.25)*.06*tp;',
    ' float sc=clamp(s,0.,grow);float k=step(abs(s-sc),.0001),dist=abs(off-j)*k+length(p-a-d*sc*len-n*j)*(1.-k);',
    ' float be=min(grow,.62),br=smoothstep(.3,.36,s)*smoothstep(be,be-.1,s);float jb=j+(s-.32)*(s-.32)*.9*sign(fbm3(vec2(sd,3.))+.01)+gnoise(vec2(s*30.,sd+4.))*.008;',
    ' float db=abs(off-jb)+(1.-rough());return min(.0024/(dist+.0014),5.)+.45*min(.0012/(db+.0012),3.)*br;}',

    // Tokens: real token pictures from the token maker when the page has
    // them, rimmed discs when not. Either way the spell's light falls on them.
    'vec3 token(vec3 col,vec2 q,vec3 face,vec3 glow,float st,sampler2D tx){float td=length(q)-R;',
    ' if(hasTok>.5){float S=R*1.18;vec2 tc=q/(2.*S)+.5;col*=1.-smoothstep(.03,0.,td-.012)*.5*step(.0,td);',
    '  if(tc.x<0.||tc.y<0.||tc.x>1.||tc.y>1.)return col;vec4 c=texture(tx,vec2(tc.x,1.-tc.y));vec3 lin=pow(c.rgb,vec3(2.2));',
    '  return mix(col,lin*(1.+glow*2.4)+glow*.06,c.a);}',
    ' float tm=smoothstep(.002,-.002,td);float rm=smoothstep(.012,.008,abs(td+.008));',
    ' vec3 f=mix(face,face*.4,smoothstep(0.,R,length(q-vec2(-.025,.03))));f=mix(f,vec3(.55,.42,.2),rm);f*=.9+.1*st;',
    ' vec3 tk=f*(1.+glow*2.2)+glow*smoothstep(-.03,0.,td)*.45;col*=1.-smoothstep(.028,0.,td)*(1.-tm)*.5;return mix(col,tk,tm);}',

    'void main(){float asp=res.x/res.y;vec2 p=(uv-.5)*vec2(asp,1.)-shake;int e=int(el+.5);vec3 ec=lcol(e);',
    ' float st=fbm(p*7.)*.5+.5;vec3 ground=mix(vec3(.016,.018,.022),vec3(.05,.052,.05),st);ground*=.75+.25*smoothstep(-.1,.3,fbm(p*23.+3.));',
    ' vec2 gq=abs(fract(p/.18+.5)-.5);ground*=(1.-.35*smoothstep(.014,0.,min(gq.x,gq.y)))*.75;',
    ' vec3 sig=vec3(0.);',

    // Gather: a ring closing on the caster with the element drawn in along it.
    ' if(uGather.y>0.){vec2 q=p-A;float r=length(q),k=uGather.x;float rin=mix(3.2*R,1.25*R,k*k*(3.-2.*k));',
    '  float d=exp(-pow((r-rin)/(.012+.02*(1.-k)*rough()),2.))*(.6+.6*k)*smoothstep(R*.95,R*1.15,r);',
    '  put(d*1.1,q*16.-normalize(q+1e-5)*k*-4.,k,smoothstep(0.,.2,k));gl+=ec*exp(-r*r/(R*R*8.))*k*.35;}',

    // Sigil: written at the caster's feet first, then flares as the spell leaves it.
    ' if(uSigil.x>=0.){vec2 q=p-A;float r=length(q),a=atan(q.y,q.x),k=uSigil.x,rel=uSigil.y,RS=R*1.85;',
    '  float an=fract((a-PI*.5)/TAU+1.);float drawn=step(1.-an,k*1.15),drawn2=step(an,max(k*1.3-.3,0.));',
    '  float s=line(r-RS,.0016)*drawn+line(r-RS*.86,.0011)*drawn2;',
    '  float nside=e==0?3.:e==1?6.:e==2?4.:5.;float sa=TAU/nside,ang=a+t*.2*(e==3?-1.:1.);',
    '  float pd=cos(floor(.5+ang/sa)*sa-ang)*r-RS*.86*cos(PI/nside);s+=line(pd,.0012)*step(.55,k)*smoothstep(.55,.8,k)*step(R*1.02,r);',
    '  float sl=(ang+t*.0)/TAU*nside*2.;float cell=abs(fract(sl)-.5)*TAU/(nside*2.)*r;float rm=abs(r-RS*.93);',
    '  float gly=e==0?abs(cell*1.4+(r-RS*.93)*1.)-.006:e==1?min(abs(cell),abs(rm))-.0005:e==2?abs(cell-abs(fract((r-RS*.89)/.012)-.5)*.012)-.001:abs(length(vec2(cell,rm)+vec2(.004,0.))-.007)-.0001;',
    '  s+=line(gly,.0011)*step(rm,.012)*smoothstep(.7,.95,k);',
    '  float gone=rel<0.?0.:smoothstep(.15,.85,rel),fl=rel<0.?0.:exp(-rel*7.);float gr=fbm(q*11.)*.4+.5;',
    '  float keep=smoothstep(gone-.12,gone+.02,gr),burn=smoothstep(gone-.12,gone,gr)*(1.-smoothstep(gone,gone+.06,gr));',
    '  float pa=PI*.5+max(1.-k*1.15,0.)*TAU;vec2 pen=A+RS*vec2(cos(pa),sin(pa));float pk=step(k*1.15,1.)*step(.01,k);',
    '  sig=ec*(s*keep*(1.2+fl*3.)+s*burn*gone*3.)+mix(ec,vec3(1.),.5)*(exp(-dot(p-pen,p-pen)/.00003)*2.5+exp(-dot(p-pen,p-pen)/.0008)*.3)*pk;gl+=ec*exp(-r*r/(RS*RS*1.6))*(k*.25+fl*1.4)*(1.-gone);}',

    // Charge: the bolt's head swells at the caster's hand before it is thrown,
    // so the shot reads as made, then let go.
    ' if(uCharge>=0.&&e!=2){float k=uCharge;vec2 d=normalize(B-A);vec2 hq=p-(A+d*R*1.15);float sz=.00012+.0011*k*k;',
    '  float hd=exp(-dot(hq,hq)/sz)*(.5+1.1*k)*smoothstep(0.,.25,k);put(hd,hq*16.+vec2(sin(t*5.),cos(t*4.))*.8,k*.6,1.);gl+=ec*exp(-dot(hq,hq)*90.)*.35*k;}',

    // Bolt: a straight shot from caster to target, with a trail; it speeds up
    // as it goes rather than easing in to land.
    ' if(uBolt.y>0.){float k=uBolt.x;vec2 v=B-A;float len=length(v);vec2 d=v/len,n=vec2(-d.y,d.x);',
    '  float s=dot(p-A,d)/len,off=dot(p-A,n),ek=mix(R*1.15/len,1.,k*.7+k*k*.3);float arc=0.;',
    '  vec2 H=A+v*ek;vec2 hq=p-H;',
    '  if(e==2){float bl=bolt(p,A+d*R*1.1,B-d*R*1.05,ek,floor(t*14.));em+=(vec3(1.,.98,.95)*.9+vec3(.5,.6,1.)*.6)*bl*smoothstep(1.,.97,k)*1.;gl+=vec3(.45,.5,1.)*min(bl,1.5)*.12;}',
    '  else{float tail=smoothstep(ek-.42,ek,s)*step(s,ek)*step(R*1.1/len,s);float w=.02+.012*(ek-s)*4.;',
    '   float tr=exp(-pow((off-arc)/w,2.))*tail*(.65+.6*rough()*(fbm3(vec2(s*30.-t*9.,off*40.))));',
    '   float hd=exp(-dot(hq,hq)/(e==1?.0009:.0012))*1.6;if(e==1){vec2 hl=vec2(dot(hq,d),dot(hq,n));hd=exp(-(hl.x*hl.x/.0016+hl.y*hl.y/.00016))*1.7;}',
    '   put(tr+hd,(p-H)*16.-d*t*7.,k,1.);gl+=ec*exp(-dot(hq,hq)*55.)*.5;}}',

    // Beam: a steady line from caster to target, its head racing ahead.
    ' if(uBeam.y>0.){vec2 v=B-A;float len=length(v);vec2 d=v/len,n=vec2(-d.y,d.x);vec2 a0=A+d*R*1.1,b0=B-d*R*.9;float L=length(b0-a0);',
    '  float s=dot(p-a0,d)/L,off=dot(p-a0,n),g=uBeam.x,str=uBeam.y;',
    '  if(e==2){float bl=bolt(p,a0,b0,g,floor(t*16.))+.5*bolt(p,a0,b0,g,floor(t*16.)+7.);em+=(vec3(1.)*.65+vec3(.5,.58,1.)*.55)*bl*str;',
    '   float halo=exp(-off*off/.0025)*smoothstep(0.,.05,s)*smoothstep(g,g-.05,s);put(halo*.45,vec2(s*L,off)*16.-vec2(t*8.,0.),1.,str);gl+=vec3(.45,.5,1.)*halo*str*.18;}',
    '  else{float w=.026*(1.+.35*rough()*sin(s*40.-t*30.));float body=exp(-off*off/(w*w))*step(0.,s)*smoothstep(g,g-.04,s);',
    '   float core=exp(-off*off/(w*w*.12))*step(0.,s)*step(s,g);put(body*1.05+core*.4,vec2(s*L,off)*16.-vec2(t*9.,0.),1.,str);}',
    '  vec2 cq=p-b0;float cr=length(cq);if(g>.98)put(exp(-cr*cr/.0035)*1.2*str,cq*16.+vec2(sin(t*3.),cos(t*2.7))*2.,1.,str);',
    '  gl+=ec*exp(-cr*cr/.02)*str*.4*step(.98,g);}',

    // Cone: a wedge thrown out from the caster toward the target.
    ' if(uCone>=0.){float age=uCone;vec2 v=normalize(B-A);vec2 q=p-A;float r=length(q),ang=abs(atan(dot(q,vec2(-v.y,v.x)),dot(q,v)));',
    '  float f=.68*eout(age/.55),hw=.46,fade=1.-smoothstep(.75,1.35,age);',
    '  float wedge=smoothstep(hw,hw*.7,ang+rough()*(fbm3(q*7.-v*age*3.)*.2))*smoothstep(R*.9,R*1.3,r);',
    '  float body=wedge*smoothstep(f,f-.07,r)*(.55+.45*smoothstep(f-.25,f,r))*(1.+.25*smoothstep(R*2.,R,r));',
    '  put(body*1.15,q*15.-v*age*7.,age,fade);',
    '  mark(wedge*step(r,.68)*smoothstep(.2,.5,age)*(1.-smoothstep(1.4,2.4,age)),q*15.);}',

    // Ring: a nova thrown outward from the caster, washing over the target.
    ' if(uRing>=0.){float age=uRing;vec2 q=p-A;float r=length(q);vec2 dir=q/max(r,1e-4);float f=R*1.1+.78*eout(age/.75),th=.035+.035*age;',
    '  float wob=rough()*fbm3(q*8.+dir*age*2.)*.03;float body=exp(-pow((r-f+wob)/th,2.))+.15*smoothstep(f,R,r)*smoothstep(R,R*1.6,r)*exp(-age*2.8);',
    '  put(body*1.1,q*15.-dir*age*6.,age,1.-smoothstep(.75,1.3,age));',
    '  mark(smoothstep(f+.02,f-.05,r)*smoothstep(R,R*1.5,r)*smoothstep(.1,.4,age)*(1.-smoothstep(1.2,2.2,age))*.8,q*15.);}',

    // Burst: a blast at a point: flash, a ball that grows and rolls, a shock ring.
    ' if(uBurst>=0.){float age=uBurst;vec2 q=p-BP;float r=length(q);float f=.045+.17*eout(age/.4),fade=1.-smoothstep(.1,1.,age);',
    '  vec2 qs=rot(age*.4)*q*15./(1.+age*1.1);float n=rough()*(fbm(qs*.9+3.)*.5);float ball=clamp(1.-r/f+n*.9,0.,1.)*(1.-smoothstep(.9,1.6,age));',
    '  float sh=exp(-pow((r-(R+(1.-exp(-age*3.6))*.4))/(.005+age*.018),2.))*exp(-age*4.5)*(.6+.4*rough()*fbm3(q*30.));',
    '  put(ball*mix(1.,1.3,smoothstep(.05,.25,age))+sh*.6,qs,age,fade);',
    '  em+=mix(ec,vec3(1.),.6)*exp(-age*12.)*exp(-r*r/(R*R*1.5))*1.;gl+=ec*exp(-r*r/(R*R*8.))*exp(-age*3.)*.5;',
    '  mark(smoothstep(.25,.06,r+fbm3(q*25.)*.04*rough())*smoothstep(0.,.2,age)*(1.-smoothstep(1.3,2.,age)),q*15.);}',

    // Aura: the element clings to a token, licking, crusting, crawling or gripping.
    ' if(uAura.x>=0.){float age=uAura.x;vec2 q=p-AP;float r=length(q);vec2 dir=q/max(r,1e-4);float fade=env(age,.25,uAura.y-.45,uAura.y);',
    '  float sgn=e==3?-1.:1.,spin=e==2?2.2:e==3?-.5:.35;vec2 rq=rot(age*spin)*q;',
    '  float band=exp(-pow((r-R*1.22)/(R*(e==0?.42:.3)),2.))*smoothstep(R*.92,R*1.05,r);',
    '  float lick=e==0?(1.-smoothstep(R*1.05,R*1.9,r-rough()*fbm3(rq*14.-dir*age*3.)*.03)):1.;',
    '  put(band*lick*1.15+(e==3?smoothstep(R*1.6,R*1.,r)*.25:0.),rq*15.-dir*age*3.*sgn,age,fade);',
    '  gl+=ec*exp(-r*r/(R*R*5.))*fade*.35;}',

    ' ground=ground*(1.-mk)+vec3(.55,.75,.9)*rime*.35;',
    ' vec3 col=ground*(1.+gl*4.)+sig+gem;',
    ' col=token(col,p-A,vec3(.14,.2,.32),gl*.7+ec*lift,st,tokA);',
    ' col=token(col,p-B,vec3(.3,.12,.1),gl*.5+mix(ec,vec3(1.,.55,.45),.5)*hurt*1.4,st,tokB);',
    ' col=col*(1.-ab)+em+vec3(1.,.9,.75)*flash*.05;o=vec4(col,1.);}'
  ].join('\n');

  // The scores. g is when the spell leaves the caster: after the gather, or
  // after the sigil is written. Each note is one thing that happens. A sigil
  // is finished and held whole until the spell leaves it, so nothing is
  // thrown from a half-written circle and it never burns away early.
  function score(shape, sigil) {
    var g = sigil ? 0.95 : 0.34, n = [];
    if (shape === 'bolt' && !sigil) g = 0.52;
    if (sigil) n.push({ at: 0, for: 0.62, do: 'sigil' }, { at: 0.62, for: g - 0.62, do: 'sigilheld' }, { at: g, for: 1.2, do: 'release' });
    else n.push({ at: 0, for: g, do: 'gather' });
    if (shape === 'bolt') n.push({ at: g - 0.36, for: 0.36, do: 'charge' });
    if (shape === 'bolt') n.push({ at: g, for: 0.4, do: 'bolt' }, { at: g + 0.4, for: 2, do: 'burst', on: 'B' }, { at: g + 0.4, do: 'hold', for: 0.05 },
      { at: g + 0.4, do: 'shake', amount: 0.55 }, { at: g + 0.4, do: 'hit', amount: 0.8 });
    else if (shape === 'beam') n.push({ at: g, for: 1.15, do: 'beam' }, { at: g + 0.12, do: 'hit', amount: 0.5 }, { at: g + 0.12, do: 'shake', amount: 0.2 }, { at: g + 0.6, do: 'hit', amount: 0.5 });
    else if (shape === 'cone') n.push({ at: g, for: 2.4, do: 'cone' }, { at: g + 0.42, do: 'hit', amount: 0.7 }, { at: g + 0.42, do: 'shake', amount: 0.3 });
    else if (shape === 'ring') n.push({ at: g, for: 2.2, do: 'ring' }, { at: g + 0.4, do: 'hit', amount: 0.7 }, { at: g + 0.4, do: 'shake', amount: 0.3 });
    else if (shape === 'burst') n.push({ at: g + 0.12, for: 2, do: 'burst', on: 'B' }, { at: g + 0.12, do: 'hold', for: 0.05 }, { at: g + 0.12, do: 'shake', amount: 0.55 }, { at: g + 0.12, do: 'hit', amount: 0.8 });
    else n.push({ at: g, for: 1.9, do: 'aura', on: 'B' }, { at: g + 0.2, do: 'hit', amount: 0.45 });
    return new FXScore(n);
  }

  // The reel the comparison clips play: every shape once, every element at
  // least once, in an order where each spell reads on its own.
  var REEL = [['bolt', 'fire'], ['cone', 'frost'], ['beam', 'lightning'], ['ring', 'shadow'], ['aura', 'lightning'], ['burst', 'frost']];

  function SpellStage(fx, w, h, o) {
    o = o || {};
    this.fx = fx; this.hdr = fx.target(w, h); this.pr = fx.prog(FS); this.asp = w / h;
    // mix: each cast in the next look, the way a table where every hero picks
    // their own style would see it.
    this.mix = o.look === 'mix'; this.look = Math.max(0, LOOKS.indexOf(o.look));
    var one = SHAPES.indexOf(o.shape) >= 0 ? [[o.shape, ELEMENTS.indexOf(o.el) >= 0 ? o.el : 'fire']] : null;
    this.reel = one || REEL; this.slot = o.slot || (this.look === 2 || this.mix ? 3 : 2.3);
    this.player = new FXPlayer(); this.n = 0; this.nextAt = 0.25; this.el = 0;
    this.shake = 0; this.flash = 0; this.hurt = 0; this.kick = null; var self = this;
    this.player.fire = function (note) {
      if (note.do === 'shake') self.shake = Math.max(self.shake, note.amount * 0.014);
      else if (note.do === 'hit') { self.hurt = Math.max(self.hurt, note.amount); self.kick = { at: self.now, amount: note.amount }; }
    };
    this.scores = {};
    this.tok = tokens(fx);
  }
  // Two tokens made by the token maker's own engine, when the lab has loaded
  // it: the caster in a slim silver band, the target in rusted iron.
  function tokens(fx) {
    var F = root.ChronicleTokenFrames; if (!F) return null;
    var art = F.sample(), place = F.place(art);
    function one(frame, colour, flip) {
      var c = document.createElement('canvas'); c.width = c.height = 256;
      F.render(c.getContext('2d'), 256, 256, { img: art, place: place, frame: frame, colour: colour, shape: 'round', flip: flip, still: true });
      return fx.tex(256, 256, { source: c });
    }
    return { a: one('silverband', '#7aa7e8', false), b: one('rustiron', '', true) };
  }
  SpellStage.prototype.cast = function (shape, el) {
    var key = shape + (this.look === 2 ? '+' : '');
    if (!this.scores[key]) this.scores[key] = score(shape, this.look === 2);
    this.el = ELEMENTS.indexOf(el);
    this.player.runs = []; // one spell at a time on this stage, so a new cast takes the floor
    this.player.play(this.scores[key], {});
  };
  SpellStage.prototype.frame = function (t, dt) {
    dt = Math.min(dt || 1 / 60, 0.05); this.now = t;
    if (t >= this.nextAt) { if (this.mix) this.look = this.n % 3; var c = this.reel[this.n++ % this.reel.length]; this.cast(c[0], c[1]); this.nextAt = Math.max(this.nextAt + this.slot, t); }
    var u = { uGather: [0, 0], uSigil: [-1, -1], uBolt: [0, 0], uBeam: [0, 0], uCone: -1, uRing: -1, uBurst: -1, uCharge: -1, uAura: [-1, 1] }, lift = 0;
    this.player.step(dt).forEach(function (x) {
      var d = x.note.do, k = x.k, a = x.age;
      if (d === 'gather') { u.uGather = [k, 1]; lift = Math.max(lift, k * 0.5); }
      else if (d === 'sigil') { u.uSigil = [k, u.uSigil[1]]; lift = Math.max(lift, k * 0.4); }
      else if (d === 'sigilheld') { if (u.uSigil[1] < 0) u.uSigil = [1, -1]; }
      else if (d === 'release') u.uSigil = [1, a];
      else if (d === 'charge') u.uCharge = k;
      else if (d === 'bolt') u.uBolt = [k, k < 1 ? 1 : 0];
      else if (d === 'beam') u.uBeam = [Math.min(1, a / 0.12), 1 - Math.max(0, (a - 0.85) / 0.3)];
      else if (d === 'cone') u.uCone = a;
      else if (d === 'ring') u.uRing = a;
      else if (d === 'burst') u.uBurst = a;
      else if (d === 'aura') u.uAura = [a, x.note.for];
    });
    var kx = 0;
    if (this.kick) { var b = t - this.kick.at; kx = this.kick.amount * 0.03 * Math.exp(-b * 6) * Math.cos(b * 16); if (b > 1) this.kick = null; }
    if (!this.player.held) this.hurt *= Math.exp(-dt * 4);
    this.shake *= Math.exp(-dt * 9);
    var A = [-0.36, -0.02], B = [0.36 + kx, -0.02];
    u.hasTok = this.tok ? 1 : 0; if (this.tok) { u.tokA = this.tok.a; u.tokB = this.tok.b; }
    u.t = t; u.res = [this.hdr.w, this.hdr.h]; u.A = A; u.B = B; u.BP = B; u.AP = B; u.look = this.look; u.el = this.el;
    u.flash = this.flash; u.hurt = this.hurt; u.lift = lift; u.shake = [this.shake * Math.sin(t * 97), this.shake * Math.cos(t * 113)];
    this.fx.draw(this.pr, this.hdr, u);
    this.fx.finish(this.hdr, { t: t, bloom: 0.08, vig: 0.45 });
  };
  SpellStage.ELEMENTS = ELEMENTS; SpellStage.SHAPES = SHAPES; SpellStage.LOOKS = LOOKS; SpellStage.REEL = REEL;
  root.SpellStage = SpellStage;
})(window);
