// Copied unchanged from the Chronicle Sync Foundry module (scripts/_spell-fx-painted-shader.mjs), only the
// import paths ending in .js; change it there and copy it again (tools/copy-foundry-looks.sh).
/**
 * The painted bolt: the comet's staging drawn like a painted animated film,
 * its fire, frost and shadow built from five painted picture atlases
 * (assets/fx/painted-a.png .. painted-e.png) that are scrolled, stretched and
 * eaten away. This is the approved page's shader made into a see-through
 * overlay the way the comet was: the page's floor, its two drawn tokens and
 * their shadows, the floor lighting, the floor's bending and the repainting
 * of the whole floor are left out, because an overlay can't read or redraw
 * the map. What the page painted on the floor (the splash, the rime, the ink
 * stain) is kept as a decal (mark: darken the map, then lay the colour on),
 * and the shared tail keeps it off both token discs. Ice stays in low linear
 * values, the grim mood the page was approved with.
 *
 * Atlas slots, as the page packed them: fxTex0 A (tiles: cracks, erosion,
 * smoke puffs), fxTex1 B (clamped: ember sheet, trail streak and cores),
 * fxTex2 C (tiles: rime, ice shard sheet, ice burst), fxTex3 D (clamped: ice
 * lance and ink whips, mist and ink puffs), fxTex4 E (clamped: dark orb, ink
 * splatter, runes). Sprite kinds 10 to 14 read them in _spell-fx-strike-shader.mjs.
 */

/** The recipe's pictures, in slot order; B, D and E hold cells that must not wrap into each other. */
export const PAINTED_TEXTURES = Object.freeze([
  'painted-a.png',
  { name: 'painted-b.png', clamp: true },
  'painted-c.png',
  { name: 'painted-d.png', clamp: true },
  { name: 'painted-e.png', clamp: true },
]);

/**
 * Timing, palettes and lights. `variant` picks the fire in flight: 0 the
 * cracked-lava teardrop, 1 the long comet.
 * @param {0|1} variant
 */
export function paintedCommon(variant) {
  return `const float TG=.5,TH=.8,TF=2.2,AMB=.62;
// Which painted fire: 0 cracked lava, 1 the long comet. Frost and shadow ignore it.
const int V=${variant === 1 ? 1 : 0};
vec2 Nn,P;float fk,h,g,fd,tq;int E;
vec2 headAt(float tt){float k=seg(tt,TG,TH);return mix(F,B-D*12.,k*(.3+.7*k));}
void setup(){Nn=vec2(-D.y,D.x);P=headAt(t);fk=seg(t,TG,TH);h=t-TH;g=seg(t,0.,TG);fd=1.-smoothstep(TF,2.8,t);E=int(el+.5);tq=floor(rt*12.)/12.;}
// Seven paints per magic: core, hot, mid, deep, then smoke light, mid and shadow.
vec3 pal(int i){
 if(E==0)return i==0?vec3(1.,.86,.5):i==1?vec3(1.,.36,.02):i==2?vec3(.82,.06,.012):i==3?vec3(.22,.004,.02):i==4?vec3(.2,.085,.13):i==5?vec3(.055,.018,.055):vec3(.012,.004,.022);
 // Grim ice: steel and slate, pale only on the lit edges.
 if(E==1)return i==0?vec3(.4,.5,.56):i==1?vec3(.07,.13,.2):i==2?vec3(.018,.04,.075):i==3?vec3(.002,.006,.016):i==4?vec3(.1,.12,.15):i==5?vec3(.035,.05,.07):vec3(.006,.01,.018);
 return i==0?vec3(1.,.78,1.):i==1?vec3(1.,.1,.72):i==2?vec3(.3,.04,.85):i==3?vec3(.03,.002,.1):i==4?vec3(.085,.02,.2):i==5?vec3(.02,.004,.06):vec3(.003,.0,.012);}
vec3 accent(){return E==0?vec3(.03,.55,.5):E==1?vec3(.62,.6,1.):vec3(.05,.85,.95);}
vec3 lcol(){return E==0?vec3(1.,.42,.12):E==1?vec3(.18,.34,.5):vec3(.62,.25,1.);}
void lights(out vec3 l1p,out vec3 l1c,out vec3 l2p,out vec3 l2c){
 if(h<0.){l1p=vec3(P,28.);l1c=lcol()*(t<TG?1.5*g*g:2.8);}
 else{l1p=vec3(B,50.);l1c=lcol()*(4.5*exp(-h*5.)+1.6*exp(-h*1.6))*fd;}
 l2p=vec3(F,24.);l2c=lcol()*1.2*exp(-max(t-TG,0.)*7.)*step(TG,t);}

`;
}

export const PAINTED_SCENE = `
// A floor mark from the page, as a decal: what it darkens, then what it lays on.
void mark(vec3 c,float f){dMix(c*AMB,f);}
float brush(vec2 p){vec2 q=rot(.5)*p;return nt(vec2(q.x*.0028,q.y*.022)+tq*vec2(3.1,1.7)).r-.5;}
float dab(vec2 p){return nt(p*.006+tq*vec2(1.3,2.9)).g-.5;}
// Dry-brush: lighter and darker strokes dragged across a flat fill.
vec3 strokes(vec3 c,vec2 p){vec2 q=rot(.5)*p;float s1=nt(vec2(q.x*.0035,q.y*.05)+tq*vec2(1.7,3.3)).r,s2=nt(vec2(q.x*.006,q.y*.09)+.4+tq*vec2(2.3,.9)).g;
 return c*(1.+.3*smoothstep(.6,.66,s1)-.22*smoothstep(.62,.68,s2));}
// One painted shape: a field that is positive inside, cut into flat bands with an ink edge.
void paint(float f,float heat,vec2 p,float glow){float br=brush(p),db=dab(p);float ff=f+br*.07+db*.05;float aw=fwidth(ff)+.002;float a=smoothstep(0.,aw,ff);if(a<=0.)return;
 float x=heat+br*.16+db*.08;vec3 c=x>.8?pal(0):x>.52?pal(1):x>.25?pal(2):pal(3);c=strokes(c,p);
 float ink=1.-smoothstep(.0,.035+.03*(db+.5),ff);c=mix(c,pal(3)*.5,ink*.8);smoke(c,a);g_em+=c*a*glow*smoothstep(.25,.6,x);}
void ground(vec2 q,float hgt,inout vec3 alb,inout vec3 gem,inout vec3 n,inout float wet){
 if(E==1&&h>0.){float d=length(q-B);float gr=120.*(1.-exp(-h*3.));vec2 w2=(texture(fxTex0,q*.004+seed).gb-.5)*.35;float rm=max(texture(fxTex2,rot(seed)*q/170.+w2+seed*.2).r,texture(fxTex2,rot(seed+2.1)*q/110.-w2+.37).r*.85);
  float m=smoothstep(.5,.75,rm)*smoothstep(gr,gr*.5,d+(texture(fxTex0,q*.01).g-.5)*40.)*smoothstep(14.,24.,d)*fd;
  mark(vec3(.07,.09,.11),m*.6);gem+=pal(1)*m*.06*exp(-h*2.);return;}
 if(E==2&&h>.1){float hb=h-.1;float R=100.*(1.-exp(-hb*16.));vec2 qq=rot(seed*2.)*(q-B)/max(R,1.);float sv=step(abs(qq.x),1.)*step(abs(qq.y),1.)*texture(fxTex4,qq*.5+.5).g;
  float m=smoothstep(.18,.35,sv)*fd;mark(vec3(.01,0.,.02),m*.8);float ed=m*(1.-smoothstep(.35,.6,sv));gem+=pal(1)*ed*.4*exp(-hb*2.);return;}
 if(h>0.){vec2 r=q-B;float d=length(r);vec2 dir=r/(d+1e-3);float gr=1.-exp(-h*10.);
  // A painted mark: a flat dark splash with brushed rays, and a few hot strokes that cool.
  float ray=nt(dir*.9+seed).r,ray2=nt(dir*2.3+seed+.4).g;float R=(40.+70.*ray*ray2*2.)*gr;float f=1.-d/R+brush(q)*.25;
  float a=smoothstep(0.,.04,f)*fd;vec3 mc=E==1?vec3(.17,.3,.48):E==2?vec3(.004,.0,.012):pal(6)*1.5+vec3(.006);mark(mc*(1.+brush(q)*.5),a*(E==1?.75:.88));
  float st=smoothstep(.62,.7,nt(dir*1.7+seed*2.).r+brush(q)*.2)*smoothstep(R*.85,R*.2,d)*step(12.,d);
  gem+=pal(1)*st*a*(E==1?.5:1.2*exp(-h*1.8))*(.8+.2*sin(rt*7.+d*.2));}
}
float shard(vec2 q,float l,float b,float w){l=max(l,.01);float x=q.x,y=abs(q.y);float ww=x>0.?w*(1.-x/l):w*(1.+x/b);float d=ww-y;float sl=w/(x>0.?l:b);return d*inversesqrt(1.+sl*sl);}
float star(vec2 r,float k){float an=atan(r.y,r.x);float d=length(r);
 float R=20.+150.*pow(.5+.5*cos(an*5.+seed),22.)+95.*pow(.5+.5*cos(an*7.+seed*2.3),30.)+70.*pow(.5+.5*cos(an*3.+seed*.7+1.),40.)+12.*cos(an*13.+seed);
 return 1.-d/(R*k+.01);}
// ---- Fire in flight, built in layers from the back forward: streams of smoke with hot lumps,
// a see-through sheath with strands and dark holes, wisps peeling off it, clumps of rust smoke,
// a long pale core laced with branching veins, shards breaking off its back, and loose tongues
// of flame. The chunks, flakes and sparks left along the path are sprites.
// A tongue: round in front, drawn out to a point behind. q.x runs back from its front.
float tongue(vec2 q,float L,float w){float s=q.x/L;if(s<=0.||s>=1.)return -1.;return 1.-abs(q.y)/(w*pow(s,.45)*pow(1.-s,.9)*2.+.01);}
void clump(vec2 q,float R,vec2 p,vec3 lt,vec3 dk,float sd){float d=length(q);if(R<1.||d>R*1.5)return;float ci=mod(floor(sd*3.7),4.);vec2 cc=vec2(mod(ci,2.),floor(ci/2.));
 vec2 lq=rot(fract(sd*.37)*6.28)*q/(R*1.45);vec2 cu=cc*.5+.25+lq*.25;float v=(abs(lq.x)>1.||abs(lq.y)>1.)?0.:texture(fxTex0,cu).b;
 float er=texture(fxTex0,q*.012+sd).g;float f=v-.1-(er-.5)*.12+brush(p)*.03;float aw=fwidth(f)+.003;float a=smoothstep(0.,aw,f);if(a<=0.)return;
 vec3 c=v>.55?lt:v>.35?mix(dk,lt,.45):dk;c=strokes(c,p);smoke(c,a);}
void fireFly(vec2 p){
 float gr=smoothstep(0.,.12,fk);float sc=mix(.35,1.,gr)*.6;
 // On the hit it drives into the target: the length telescopes into the nose while the burst grows over it.
 float hk=sat(h/.075);float sq=1.-hk;
 vec2 O=P+D*8.*gr;vec2 r=(p-O)/sc;float x=-dot(r,D)/max(sq*sq,.02),v=dot(r,Nn)/(1.-.55*hk);
 if(x<-18.||x>400.||abs(v)>130.)return;
 // Nothing trails further back than the hand it left: the body draws out of the bead as it goes.
 float trav=(distance(P,F)+62.)/sc;float br=brush(p),db=dab(p);
 const float LC=122.,HW=32.;
 // Streams of smoke fanning out behind, each its own length, angle and beat.
 for(int i=0;i<6;i++){float fi=float(i);vec4 k=fract(sin(vec4(fi*12.99,fi*78.23,fi*37.72,fi*93.9)+seed*vec4(1.,1.3,.7,1.9))*43758.5453);
  float x0=70.+30.*k.y;float L=min(120.+200.*k.z*k.z+60.*step(.6,k.x),trav-x0);float xx=x-x0;if(L<8.||xx<0.||xx>L)continue;float s=xx/L;
  float th=(fi-2.5)*.17+(k.x-.5)*.13;float yc=(fi-2.5)*8.+(k.w-.5)*9.+th*xx+(k.z-.5)*40.*s*s+sin(xx*.035-rt*(7.+3.*k.x)+fi*1.7)*(3.+13.*s);
  float w=(8.+9.*k.w)*pow(1.-s,.6)*smoothstep(0.,.1,s)*(1.+.3*sin(xx*.09+fi*2.-rt*5.));
  float e=(v-yc)/max(w*1.6,.01);if(abs(e)>1.)continue;float stk=texture(fxTex1,vec2(1.-s,.25+e*.23)).g;float er=texture(fxTex0,vec2(xx*.005-rt*.7+fi*.31,e*.18+fi*.17)).g;
  float f=stk*1.15-.16-(er-.45)*.35*(.3+s)-s*s*.25+br*.05;float aw=fwidth(f)+.004;float m=smoothstep(0.,aw,f);if(m<=0.)continue;
  vec3 c=mix(mix(vec3(.19,.05,.03),vec3(.42,.12,.035),smoothstep(.35,.8,stk)),vec3(.09,.04,.05),smoothstep(.55,1.,s));
  smoke(strokes(c,p),m*mix(.9,.55,s));
  float hl=nt(vec2(xx*.009-rt*2.+fi*.37,e*.05+fi*.21+.1)).g-s*.2-abs(e+.1)*.12;float hm=step(.47,hl)*m;
  vec3 hc=hl>.6&&s<.6?vec3(1.,.7,.16):hl>.52?pal(1):vec3(.8,.17,.02);smoke(hc,hm);g_em+=hc*hm*.25;}
 // The sheath: a wide see-through shell thrown round the nose and streaming back in strands.
 float xs=x+15.;float Ws=(V==1?34.:68.)*pow(sat(xs/70.),.36)+max(xs-70.,0.)*.08+.01;
 {float vn=v/Ws;float n1=texture(fxTex0,vec2(x*.0042-rt*.9,vn*.4+.2)).g,n2=texture(fxTex0,vec2(x*.006-rt*1.6,vn*.8+.6)).g;
  float fs=(1.-abs(vn))*1.5+(n1-.5)*.85*smoothstep(4.,70.,xs)-smoothstep(min(70.,trav*.45),min(220.,max(trav,40.)),x)*1.6;
  fs=min(fs,xs/6.);float aw=fwidth(fs)+.004;float m=smoothstep(0.,aw,fs);
  if(m>0.){float st=smoothstep(.56,.6,n2),dkst=smoothstep(.4,.36,n2);
   vec3 c=mix(vec3(.3,.095,.035),vec3(.58,.2,.04),st);c=mix(c,vec3(.13,.04,.03),dkst*.8);
   float al=.46+.16*st+.14*dkst;
   // Dark smoke caught in the lee side of the shell.
   float hole=0.;
   // A bright line where the shell meets the air in front.
   float rim=(1.-smoothstep(.0,.13,fs))*smoothstep(50.,10.,xs);c=mix(c,vec3(.95,.42,.06),rim);al=mix(al,.85,rim);
   smoke(strokes(c,p),m*al);g_em+=c*m*(.03+.15*rim)*(1.-hole);}}
 // Wisps peel off the shell, each at its own angle, and curl away at the tip.
  if(V!=1)for(int i=0;i<5;i++){float fi=float(i);float sg=(i==0||i==2||i==4)?-1.:1.;float kx=fract(fi*.618+seed*.37);
  float x0=i==0?26.:i==1?44.:i==2?74.:i==3?96.:8.;float L=(i==0?84.:i==1?112.:i==2?104.:i==3?76.:46.)*(.85+.3*kx);float wd=i==0?9.:i==1?12.:i==2?10.:i==3?8.:6.;
  float sl=(i==0?20.:i==1?13.:i==2?26.:i==3?16.:11.)*(1.+.35*sin(rt*6.+fi*2.1));
  L=min(L,trav-x0);float xx=x-x0;float s=xx/max(L,1.);if(L<10.||s<=0.||s>=1.)continue;
  float y0=(68.*pow(sat((x0+15.)/70.),.36))*.9;float yc=sg*(y0-3.+sl*(1.-exp(-xx/(26.+20.*kx)))+(.05+.12*kx)*xx*xx/L)+sin(xx*.05-rt*10.+fi*1.3)*4.*s;
  float w=wd*pow(s,.4)*pow(1.-s,.55)*1.8;float n=nt(vec2(xx*.004-rt*1.5+fi*.21,(v-yc)*.035+fi*.4)).r;
  float f=1.-abs(v-yc)/max(w,.01)+(n-.5)*.95;float aw=fwidth(f)+.004;float m=smoothstep(0.,aw,f);if(m<=0.)continue;
  vec3 c=i==1||i==4?vec3(.24,.07,.035):i==2?vec3(.42,.13,.035):vec3(.34,.1,.035);
  float in2=smoothstep(.55,.55+aw,f+(n-.5)*.5);c=mix(c,vec3(.66,.23,.04),in2*.8);
  float ed=(1.-smoothstep(0.,.12,f))*step(0.,sg*(v-yc));c=mix(c,vec3(.9,.36,.05),ed);
  smoke(strokes(c,p),m*mix(.46,.62,max(in2,ed))*(1.-.35*s));g_em+=c*m*.04;}
 // Dark smoke caught in the lee of the shell, then clumps of rust smoke rolling off the back of the core.
 if(V!=1){float bob=sin(rt*9.)*2.;float c1=smoothstep(118.,150.,trav),c2=smoothstep(140.,176.,trav),c3=smoothstep(60.,120.,trav);vec3 d1=vec3(.075,.03,.035),d2=vec3(.03,.012,.02);float dr=fract(rt*.9)*14.;
  clump(vec2(x-24.-dr*.4,v-31.-bob*.4),8.*c3,p,d1,d2,seed+3.1);clump(vec2(x-57.-dr*.6,v-39.+bob*.6),13.*c3,p,d1,d2,seed+4.3);
  clump(vec2(x-101.-dr,v-35.-bob),9.*c1,p,d1,d2,seed+5.9);clump(vec2(x-70.-dr*.5,v+38.+bob*.5),6.5*c3,p,d1,d2,seed+2.2);
  clump(vec2(x-152.,v-13.-bob),20.*c2,p,vec3(.3,.085,.035),vec3(.14,.035,.03),seed+.7);
  clump(vec2(x-126.,v+12.+bob),27.*c1,p,vec3(.42,.115,.03),vec3(.21,.05,.025),seed);
  clump(vec2(x-113.,v-13.+bob*.5),18.*c1,p,vec3(.98,.36,.025),vec3(.72,.15,.015),seed+1.9);}
 // The core: the painted teardrop, stretched over the bolt; its greys become the bands of heat.
 float s=x/LC;float sway=sin(x*.03-rt*11.)*3.*s*s;float vv=v-sway;
 {float CL=V==1?300.:V==2?220.:210.,CH=V==1?40.:V==2?72.:58.;float cu=1.-(x+10.)/CL;float cw=(.5+vv/CH)*.5;if(V!=2)cw+=.5;
  float cv=(cu<0.||cu>1.||cw<0.||cw>1.||(V!=2&&cw<.5)||(V==2&&cw>.5))?0.:V==0?texture(fxTex1,vec2(cu,cw)).g:texture(fxTex1,vec2(cu,cw)).b;
  float er=texture(fxTex0,vec2(x*.006-rt*.5,vv*.012)+seed*.1).g;
  float ff=cv-.3+br*.04+db*.02-(er-.5)*.08*sat(x/120.);ff=min(ff,(trav-22.-x)/40.);float aw=fwidth(ff)+.003;float m=smoothstep(0.,aw,ff);
  if(m>0.){float hv=mix(cv,1.08-x/(V==1?220.:150.),V==0?.6:.35)+br*.08+(er-.5)*.14;
   vec3 c=hv>.86?vec3(1.,.8,.36):hv>.66?vec3(1.,.64,.14):hv>.44?vec3(1.,.42,.035):hv>.24?vec3(.82,.2,.015):vec3(.45,.08,.014);
   c=strokes(c,p);float glow=hv>.66?.12:.08;
   // Veins: the crack picture slid slowly back over the core, only where it is hot enough to show.
   vec2 vu=vec2(x/200.+rt*.05,vv/150.)+(nt(vec2(x,vv)*.004+seed*.13).rg-.5)*.05+seed*.17;float vt=texture(fxTex0,vu).r;
   float va=smoothstep(.42,.62,vt)*smoothstep(.36,.6,hv)*smoothstep(4.,22.,x)*(V==0?1.:0.);float vi=smoothstep(.75,.95,vt);
   vec3 vc=hv>.66?vec3(.85,.2,.01):vec3(.6,.09,.008);vec3 vc2=hv>.66?vec3(.5,.06,.006):vec3(.3,.03,.008);
   c=mix(c,strokes(mix(vc,vc2,vi),p),va);glow*=1.-va*.8;
   float ed=1.-smoothstep(0.,.05,ff);c=mix(c,hv>.4?vec3(.95,.34,.02):vec3(.4,.06,.012),ed*.7);
   smoke(c,m);g_em+=c*m*glow;}}
 // Shards break off the back of the core, slide away and burn down.
  if(V==0)for(int i=0;i<5;i++){float fi=float(i);vec4 k=fract(sin(vec4(fi*12.99,fi*78.23,fi*37.72,fi*93.9)+seed)*43758.5453);float ph=fract(rt*(1.6+.9*k.x)+k.y+fi*.23);
  float an=(k.x-.5)*1.3+(fi-2.)*.26+(k.z-.5)*ph*1.2;vec2 c0=vec2(98.+16.*k.y+34.*ph,((fi-2.)*10.+(k.z-.5)*8.)*(1.+.7*ph));if(c0.x+8.>trav)continue;
  vec2 q=rot(an)*(vec2(x,vv)-c0);float sz=sqrt(sin(ph*PI));
  float dd=shard(q,(10.+16.*k.w)*sz,(5.+4.*k.x)*sz,(3.+3.5*k.z)*sz)+br*.6;float a=smoothstep(-.5,.5,dd)*step(.15,sz);if(a<=0.)continue;
  vec3 c=q.y>0.?vec3(1.,.66,.16):vec3(1.,.42,.035);if(k.w<.3)c=q.y>0.?pal(1):vec3(.8,.17,.015);smoke(c,a);g_em+=c*a*.06;}
 // Loose tongues of flame riding in the sheath, sliding back and going out.
  if(V==0)for(int i=0;i<6;i++){float fi=float(i);float k=fract(fi*.618+seed*.71),k2=fract(fi*.371+seed*1.3);float ph=fract(rt*1.35+fi*.29+k*.2);float sg=mod(fi,2.)<.5?1.:-1.;
  float xt=mix(8.,150.,ph)+20.*k2;float yt=sg*(HW*.75+9.+12.*k2+26.*ph)+sin(rt*8.+fi*1.9)*2.;float life=sqrt(sin(ph*PI));
  float L=(20.+16.*k)*life,w=(4.6+3.2*k2)*life;if(L<3.||xt+L>trav)continue;vec2 q=vec2(x-xt,v-yt);q=rot(-sg*(.12+.3*ph))*q;q.y-=sin(q.x*.16-rt*14.+fi)*1.6*sat(q.x/L)+sg*q.x*q.x/L*.22;
  float f=tongue(q,L,w)+br*.08;float aw=fwidth(f)+.004;float a=smoothstep(0.,aw,f);if(a<=0.)continue;
  float in2=smoothstep(.45,.45+aw,f-q.x/L*.35);vec3 c=mix(mix(vec3(1.,.4,.03),vec3(.8,.16,.015),smoothstep(.5,.9,q.x/L)),vec3(1.,.72,.2),in2);
  smoke(c,a);g_em+=c*a*.14;}
}

// ---- Painted ice and shadow, built on painted pictures like the fire.
void impact(vec2 p,float hh){vec2 r0=p-B;float d=length(r0);vec2 dir=r0/(d+1e-3);float br=brush(p);
 float sk=exp(-hh*7.)*(1.-exp(-hh*90.))*(E==1?.6:1.);if(sk>.03){float fs=star(p-B,sk*1.1);float aw2=fwidth(fs)+.002;float sa=smoothstep(0.,aw2,fs);float sa2=smoothstep(0.,aw2,fs-.22);
  smoke(pal(1),sa);smoke(pal(0),sa2);g_em+=(pal(0)*sa2*.8+pal(1)*sa*.3)*(E==1?.35:1.);}
 float rs=24.+190.*(1.-exp(-hh*4.2));float gap=nt(dir*1.1+seed).r+br*.25;float wr=(5.*exp(-hh*4.5))*(.4+1.2*nt(dir*.6+seed).g);
 float fr=mix(-1.,1.-abs(d-rs+(nt(dir*.35+seed).r-.5)*18.)/max(wr,.01),step(.56,gap)*step(.35,wr));float ra=smoothstep(0.,fwidth(fr)+.01,fr);smoke(mix(pal(0),accent(),smoothstep(.1,.25,hh)),ra*.9);}
// A painted picture placed on the map: centred at c, half-size R, turned by an.
vec2 placed(vec2 p,vec2 c,float R,float an){return rot(an)*(p-c)/max(R,.01);}
float inBox(vec2 q){return step(abs(q.x),1.)*step(abs(q.y),1.);}

// Ice in flight: a painted crystal lance, a torn wake of cold mist and two hard white lines.
void iceFly(vec2 p){float gr=smoothstep(0.,.12,fk);float sc=mix(.35,1.,gr)*.6;float hk=sat(h/.075);float sq=1.-hk;
 vec2 O=P+D*8.*gr;vec2 r=(p-O)/sc;float x=-dot(r,D)/max(sq*sq,.02),v=dot(r,Nn);
 if(x<-18.||x>420.||abs(v)>110.)return;float trav=(distance(P,F)+62.)/sc;float br=brush(p);
 for(int i=0;i<3;i++){float fi=float(i);float sg=fi-1.;float x0=50.+24.*abs(sg);float L=min(190.+70.*fract(seed*1.3+fi*.37),trav-x0);float xx=x-x0;if(L<8.||xx<0.||xx>L)continue;float s=xx/L;
  float yc=sg*(8.+.16*xx)+sin(xx*.03-rt*9.+fi*2.)*4.*s;float e=(v-yc)/16.;if(abs(e)>1.)continue;
  float stk=texture(fxTex1,vec2(1.-s,.25+e*.23)).g;float er=texture(fxTex0,vec2(xx*.005-rt*.8+fi*.3,e*.2+fi*.2)).g;
  float f=stk*1.1-.18-(er-.45)*.4*(.3+s)-s*s*.3;float aw=fwidth(f)+.004;float m=smoothstep(0.,aw,f);if(m<=0.)continue;
  vec3 c=mix(pal(5),pal(4),smoothstep(.4,.85,stk));smoke(strokes(c,p),m*mix(.75,.35,s));}
 for(int i=0;i<2;i++){float sg=i==0?1.:-1.;float cc=sg*(9.+x*.1)+sin(x*.05-rt*15.+sg)*2.*sat(x/200.);float ww=2.6*(1.-sat(x/220.));
  float f=ww-abs(v-cc)+br;float gp=texture(fxTex0,vec2(x*.008+rt*1.5,sg*.3)).g;smoke(pal(0),smoothstep(-.5,.5,f)*step(30.,x)*step(x,min(220.,trav))*step(.42,gp));}
 {const float CL=176.,CH=30.;float cu=1.-(x+6.)/CL;float cw=(.5+v/CH)*.5;float cv=(cu<0.||cu>1.||cw<0.||cw>.5)?0.:texture(fxTex3,vec2(cu,cw)).r;
  float ff=cv-.22+br*.03;ff=min(ff,(trav-10.-x)/30.);float aw=fwidth(ff)+.003;float m=smoothstep(0.,aw,ff);
  if(m>0.){vec3 c=cv>.8?pal(0):cv>.58?pal(1):cv>.38?pal(2):pal(3);c=strokes(c,p);
   // Rime creeps over the shaded faces only.
   float rm=texture(fxTex2,vec2(x,v)/110.+seed*.1).r;c=mix(c,pal(0)*.92,smoothstep(.5,.8,rm)*step(cv,.58)*.55);
   float ed=1.-smoothstep(0.,.05,ff);c=mix(c,pal(3)*.6,ed*.8);smoke(c,m);g_em+=pal(1)*m*.04+pal(0)*m*.05*step(.8,cv);}}
}
// Ice on the hit: the painted crystal star punches out, overshoots, holds, cracks, then breaks away.
void iceHit(vec2 p){vec2 r0=p-B;float d=length(r0);float br=brush(p);
 float R=(62.+10.*sin(min(h*16.,PI)))*(1.-exp(-h*24.));vec2 wp=(texture(fxTex0,(p-B)*.006+seed*.3).gb-.5)*vec2(14.,14.);
 vec2 q=placed(p+wp,B,R,seed),q2=placed(p-wp*.7,B,R*.72,seed+1.9);vec2 rr=p-B;float an=atan(rr.y,rr.x);float stretch=.75+.5*texture(fxTex0,vec2(an*.25,seed)).g;q/=stretch;
 float bv=max(inBox(q)*texture(fxTex2,q*.5+.5).b,inBox(q2)*texture(fxTex2,q2*.5+.5).b*.8);
 float brk=seg(h,1.,1.6);float er=texture(fxTex0,r0*.011+seed).g;
 float ff=bv-.2-brk*1.2*(er+.25)+br*.03;float aw=fwidth(ff)+.003;float a=smoothstep(0.,aw,ff)*fd;
 if(a>0.){vec3 c=bv>.9?pal(0):bv>.68?pal(1):bv>.44?pal(2):pal(3);float fl=exp(-h*8.);c=mix(c,pal(0),fl*.5*smoothstep(.35,0.,d/max(R,1.)));
  float ck=smoothstep(.6,.7,texture(fxTex2,r0/80.+seed*.3).r)*seg(h,.6,1.)*step(bv,.85);c=mix(c,pal(3)*.7,ck);
  c=strokes(c,p);float ed=1.-smoothstep(0.,.05,ff);c=mix(c,pal(3)*.5,ed*.8);smoke(c,a);g_em+=pal(1)*a*.12*exp(-h*4.)+pal(0)*a*.15*fl*step(.9,bv);}
 impact(p,h);}

// Shadow: a black orb inside the painted rim, its corona licking off.
void orb2(vec2 c0,float R0,vec2 p,float spin){if(R0<.5)return;vec2 r=p-c0;float d=length(r);if(d>R0*1.05)return;vec2 q=rot(spin)*r/R0;float ov=inBox(q)*texture(fxTex4,q*.5+.5).r;float Ri=R0*.62;
 float cor=smoothstep(.12,.3,ov)*step(Ri,d);if(cor>0.){vec3 c=ov>.72?pal(0):ov>.45?pal(1):pal(2)*.75;smoke(c,cor*.92);g_em+=c*cor*.22;}
 float inside=smoothstep(Ri+.5,Ri-.5,d);if(inside>0.){vec3 c=vec3(.004,0.,.01);c=mix(c,pal(2)*.45,smoothstep(.25,.6,ov));float rim=smoothstep(Ri-2.5,Ri,d);c=mix(c,pal(0),rim);
  smoke(c,inside);g_em*=1.-inside*(1.-rim);g_em+=pal(0)*rim*inside*.6;}}
// Shadow in flight: the orb, and three painted whips of ink lashing behind it.
void darkFly2(vec2 p){float gr=smoothstep(0.,.12,fk);float sc=mix(.35,1.,gr)*.6;vec2 r=(p-P)/sc;float x=-dot(r,D),v=dot(r,Nn);
 float trav=(distance(P,F)+40.)/sc;float br=brush(p);
 if(x>-60.&&x<300.&&abs(v)<90.)for(int i=0;i<3;i++){float fi=float(i);float sg=fi-1.;float L=min(160.+60.*fract(seed*.7+fi*.41)-30.*abs(sg),trav);float xx=x-6.;if(xx<0.||xx>L)continue;float s=xx/L;
  float yc=sg*(5.+.2*xx)+sin(xx*.045-rt*(13.+3.*fi)+fi*2.)*(2.+12.*s);float e=(v-yc)/18.;if(abs(e)>1.)continue;
  float wv=texture(fxTex3,vec2(1.-s,.75+e*.23)).r;float f=wv-.1-s*s*.12+br*.03;float aw=fwidth(f)+.004;float m=smoothstep(0.,aw,f);if(m<=0.)continue;
  vec3 c=wv>.55?pal(2)*1.1:wv>.32?mix(pal(6),pal(2),.35):pal(6);float rim=1.-smoothstep(0.,.08,f);c=mix(c,pal(1),rim*.8*(1.-s));smoke(c,m*.97);g_em+=pal(1)*m*rim*.25*(1.-s);}
 orb2(P,34.*sc*gr,p,rt*1.3);}
// Shadow on the hit: the orb swells and caves in, then the ink is thrown out in a painted splatter whose edge burns and cools.
void darkHit2(vec2 p){vec2 r0=p-B;float d=length(r0);float br=brush(p);float ib=.1;
 if(h<ib){float k=h/ib;orb2(B,20.+14.*sin(k*PI*.5),p,rt*1.3+k*3.);impact(p,0.);return;}
 float hb=h-ib;float R=100.*(1.-exp(-hb*16.));vec2 q=placed(p,B,R,seed*2.);float sv=inBox(q)*texture(fxTex4,q*.5+.5).g;
 float er=texture(fxTex0,r0*.008+seed).g;float lift=seg(hb,.7,1.6);
 float ff=sv-.2-lift*(er+.3)*1.2+br*.03;float aw=fwidth(ff)+.003;float a=smoothstep(0.,aw,ff)*fd;
 if(a>0.){float ed=1.-smoothstep(0.,.12,ff);float hot=exp(-hb*2.5);vec3 c=mix(vec3(.006,0.,.014),pal(2)*.5,smoothstep(.85,1.,sv)*exp(-hb*3.));
  c=mix(c,mix(pal(0),pal(1),smoothstep(0.,.2,hb)),ed*hot);c=mix(c,pal(2)*.7,ed*(1.-hot)*.8);smoke(c,a);g_em=g_em*(1.-a*.6*(1.-ed))+pal(1)*ed*a*.5*hot;}
 float fl=exp(-hb*14.);if(fl>.05){float fs=1.-d/(36.*(1.-fl*.3)+1.)+(texture(fxTex0,r0*.02).g-.5)*.4;float fa=smoothstep(0.,.05,fs)*fl;smoke(pal(0),fa);g_em+=pal(1)*fa*.6;}
 impact(p,hb);orb2(B,20.*exp(-hb*5.),p,rt*1.3);}
void windup(vec2 p){float br=brush(p);
  // Wind-up: bold tapered strokes sweep in and wind onto a bright bead.
  vec2 q=p-F;float r=length(q),an=atan(q.y,q.x);float rel=seg(t,TG,TG+.1);float dirn=E==2?-1.:1.;
  for(int i=0;i<3;i++){float fi=float(i);float ph=fi*2.094+seed;float k=sat(g*1.25-fi*.08);float rad=mix(72.,14.,k*k);float a0=ph+dirn*k*5.5;
   float da=mod(an-a0+PI,TAU)-PI;float tailn=-da*dirn;float along=tailn/1.9;float msk=step(0.,tailn)*step(along,1.);
   float rr=rad+tailn*14.*(1.-k);float wd=(12.-7.*k)*(1.-along)*sin(sat(g*1.4)*PI)*(1.-rel);
   float f=mix(-1.,1.-abs(r-rr)/max(wd,.01),msk*step(.3,wd));paint(f*.8,1.05-along*1.2,p,.35);}
  float R=(4.+17.*g*g*(1.-.25*smoothstep(.8,1.,g)))*(1.-rel);float f=1.-r/(R*(1.+br*.5));paint(f,.35+f*.9,p,.5);
  if(t>TG){float k=seg(t,TG,TG+.28);float rr=10.+46.*(1.-pow(1.-k,3.));float gap=nt(q/(r+.01)*.8+seed).r;
   float f2=mix(-1.,1.-abs(r-rr)/(5.*(1.-k)+.3),step(.55,gap+br*.3)*step(dot(q/(r+.01),D),.3));paint(f2*.7,.9-k*.7,p,.3);}
 }
void body(vec2 p){
 float br=brush(p);
 if(E==0){
  if(t<TG+.28)windup(p);
  if(fk>0.&&h<.075)fireFly(p);
  if(h>=0.){
  vec2 r=p-B-D*10.*(1.-exp(-h*4.));float d=length(r);vec2 dir=r/(d+1e-3);
  // The cloud: big hard-edged lobes, bands of heat inside, three tones of smoke outside, breaking up as they go.
  float R=18.+100.*(1.-exp(-h*5.))+h*14.;float ex=.3+.7*R/130.;vec2 nq=rot(h*.2)*r/ex;vec2 wq=nq*.00135+seed*.07;
  float b0=1.-nt(wq).b,bi=1.-nt(wq-dir*.0035).b,bt=1.-nt(wq+vec2(-.0025,-.0035)).b;float sm2=1.-nt(wq*2.3+.4).b;
  float rr=d/R;float er=smoothstep(.35,1.9,h);float f=(1.-rr)*1.25+(b0-.55)*.95+(sm2-.5)*.22-er*1.3;
  f=min(f,mix(9.,(rr-.1)*3.+(b0-.5)*1.4,smoothstep(.5,1.2,h)));
  float ff=f+br*.04;float aw=fwidth(ff)+.002;float a=smoothstep(0.,aw,ff)*fd;
  if(a>0.){float T=1.2*exp(-h*2.8)+(1.-rr)*.62*exp(-h*2.7)+(b0-.62)*.5*exp(-h*2.2)+br*.08;float tone=(b0-bt)*7.+(b0-.5)*1.7;
   float inner=(b0-bi)*9.;
   vec3 c=T>.95?pal(0):T>.66?pal(1):T>.42?pal(2):T>.3?pal(3):tone>.5?pal(4):tone>-.05?pal(5):pal(6);
   if(T<=.3&&inner>.5&&h<.6)c=pal(2);
   c=strokes(c*(.86+.3*b0),p);float ink=1.-smoothstep(0.,.045,ff);c=mix(c,pal(6)*.35,ink*.85);smoke(c,a);g_em+=c*a*.4*smoothstep(.3,.66,T);}
  // Impact frame: a hard star, there for an instant.
  float sk=exp(-h*7.)*(1.-exp(-h*90.));float fs=star(p-B,sk*1.25);if(sk>.03){float aw2=fwidth(fs)+.002;float sa=smoothstep(0.,aw2,fs);float sa2=smoothstep(0.,aw2,fs-.22);
   smoke(pal(1),sa);smoke(pal(0),sa2);g_em+=pal(0)*sa2*.9+pal(1)*sa*.3;}
  // A brushed ring runs out and breaks.
  float rs=24.+210.*(1.-exp(-h*4.2));float gap=nt(dir*1.1+seed).r+br*.25;float wr=(5.5*exp(-h*4.5))*(.4+1.2*nt(dir*.6+seed).g);
  float fr=mix(-1.,1.-abs(d-rs+(nt(dir*.35+seed).r-.5)*18.)/max(wr,.01),step(.56,gap)*step(.35,wr));float ra=smoothstep(0.,fwidth(fr)+.01,fr);smoke(mix(pal(0),accent(),smoothstep(.1,.25,h)),ra*.95);
 }
 }else{if(t<TG+.28)windup(p);if(fk>0.&&h<.075){if(E==1)iceFly(p);else darkFly2(p);}if(h>=0.){if(E==1)iceHit(p);else darkHit2(p);}}
}
`;

export const PAINTED_PART = `// Sprites. Fire trails clumps of brown smoke and chunks of ember; frost trails snow and
// throws flat chips of ice and four-point glints; dark trails ink and leaves runes hanging.
float backAt(float e){return TG+(TH-TG)*(-.3+sqrt(.09+2.8*e))/1.4;}
// Ice and shadow sprites: painted shards, mist and ink puffs, runes, and sparks spiralling in on the wind-up.
void partNew(float id,inout vec2 pos,inout vec2 ax,inout float hw,inout float kind,inout vec4 col,inout vec4 prm){
 vec4 r=h4(id+1.),r2=h4(id+71.);float TB2=TH+(E==2?.1:0.);kind=3.;prm=vec4(1.,0.,0.,0.);
 if(id<200.){float tb=r.x*(TG-.16);float life=.22+.14*r.y;float age=t-tb;if(id>=60.||age<0.||age>life)return;float k=age/life;float sg=E==2?-1.:1.;
  float an=r.z*TAU+sg*k*2.4;float rad=(34.+50.*r.w)*pow(1.-k,1.4)+6.;pos=F+vec2(cos(an),sin(an))*rad;
  hw=(1.+1.4*r2.z)*sin(k*PI);ax=vec2(-sin(an),cos(an))*sg*(hw*1.5+6.*(1.-k));col=vec4(pal(r2.w<.5?0:1)*1.3,1.);return;}
 float j=id-200.;
 if(E==1){
  if(j<36.){if(j>=18.)return;kind=11.;float tb=mix(TG+.04,TH-.02,r.x);float age=t-tb;float life=.3+.35*r.y;if(age<0.||age>life)return;float k=age/life;
   vec2 v=-D*(40.+80.*r2.x)+Nn*(r.z-.5)*160.;float kd=3.;pos=headAt(tb)-D*12.+v*(1.-exp(-age*kd))/kd;hw=(2.+3.*r2.z)*(1.-k*k);ax=normalize(v)*hw*(1.+1.5*r.y);
   col=vec4(pal(0),1.);prm=vec4(floor(r2.y*16.),pal(2));return;}
  if(j<100.){if(j>=70.)return;kind=11.;float tb=TB2+r.x*.05;float age=t-tb;float life=.5+.6*r.y;if(age<0.||age>life)return;float k=age/life;float an=r.z*TAU;vec2 dv=normalize(vec2(cos(an),sin(an))+D*.25);
   float sp=150.+330.*r.w;float kd=3.6;pos=B+dv*(18.+sp*(1.-exp(-age*kd))/kd);hw=(2.5+5.*r2.z*r2.z)*(1.-k*k);ax=dv*hw*(1.+1.6*r.y);col=vec4(pal(0)*(.7+.3*r2.x),fd);prm=vec4(floor(r2.y*16.),pal(2));return;}
  if(j<118.){if(j>=110.)return;kind=12.;float tb=TB2+.02+r.x*.1;float age=t-tb;float life=1.+.8*r.y;if(age<0.||age>life)return;float k=age/life;float an=r.z*TAU;vec2 dv=vec2(cos(an),sin(an));
   pos=B+dv*(20.+60.*(1.-exp(-age*3.))*(.5+r.w));float sz=(9.+10.*r2.x)*(1.+.6*(1.-exp(-age*2.)));ax=vec2(cos(r2.z*6.28),sin(r2.z*6.28))*sz;hw=sz;
   col=vec4(pal(4)*.8,(1.-k*k)*fd*.45);prm=vec4(floor(r2.y*4.),pal(6));return;}
  if(j<130.){kind=12.;float tb=mix(TG+.05,TH-.03,r.x);float age=t-tb;float life=.5+.3*r.y;if(age<0.||age>life)return;float k=age/life;
   pos=headAt(tb)-D*30.+Nn*(r.z-.5)*20.;float sz=(5.+4.*r2.x)*(1.+age*1.5);ax=vec2(sz,0.);hw=sz;col=vec4(pal(4),(1.-k)*.35);prm=vec4(floor(r2.y*4.),pal(5));return;}
  if(j<180.){kind=7.;float tb=TH+.06+r.x*1.4;float age=t-tb;float life=.25+.3*r.y;if(age<0.||age>life)return;float k=age/life;float an=r.z*TAU;
   pos=B+vec2(cos(an),sin(an))*(26.+80.*r.w);hw=(3.+4.*r2.z)*sin(k*PI);ax=vec2(hw,0.);col=vec4(pal(0)*1.25,fd);return;}
  return;}
 if(j<30.){if(j>=14.)return;kind=13.;float tb=mix(TG+.04,TH-.02,r.x);float age=t-tb;float life=.45+.4*r.y;if(age<0.||age>life)return;float k=age/life;
  vec2 v=-D*(20.+40.*r2.x)+Nn*(r.z-.5)*70.;pos=headAt(tb)-D*10.+v*age;float sz=(7.+7.*r2.x)*(1.+age*1.6);ax=vec2(cos(r2.z*6.28),sin(r2.z*6.28))*sz;hw=sz;
  col=vec4(pal(2)*.5,1.-k*k);prm=vec4(floor(r2.y*4.),vec3(.008,.0,.018));return;}
 if(j<60.){if(j>=46.)return;kind=13.;float tb=TB2+r.x*.06;float age=t-tb;float life=1.+.8*r.y;if(age<0.||age>life)return;float k=age/life;float an=r.z*TAU;vec2 dv=vec2(cos(an),sin(an));
  pos=B+dv*(26.+90.*(1.-exp(-age*3.5))*(.4+r.w));float sz=(9.+10.*r2.x)*(1.+.5*(1.-exp(-age*2.)));ax=vec2(cos(r2.z*6.28),sin(r2.z*6.28))*sz;hw=sz;
  col=vec4(pal(2)*.55,(1.-k*k)*fd);prm=vec4(floor(r2.y*4.),vec3(.008,.0,.018));return;}
 if(j<74.){kind=14.;float tb=TB2+.05+r.x*.1;float age=t-tb;float life=1.1+.6*r.y;if(age<0.||age>life)return;float k=age/life;float an=r.z*TAU;vec2 dv=vec2(cos(an),sin(an));
  pos=B+dv*(30.+80.*(1.-exp(-age*4.))*(.5+r.w))-vec2(0.,10.*age);hw=(6.+4.*r2.z)*smoothstep(0.,.08,k)*(1.-smoothstep(.6,1.,k));ax=vec2(0.,-1.)*hw;
  col=vec4(pal(1)*(1.2+.3*sin(rt*9.+id)),fd);prm=vec4(floor(r2.y*16.),0.,0.,0.);return;}
 if(j<84.){kind=14.;float tb=mix(TG+.06,TH-.04,r.x);float age=t-tb;float life=.35+.2*r.y;if(age<0.||age>life)return;float k=age/life;
  pos=headAt(tb)-D*20.+Nn*(r.z-.5)*50.;hw=(4.+2.5*r2.z)*sin(k*PI);ax=vec2(0.,-1.)*hw;col=vec4(pal(1)*1.3,1.);prm=vec4(floor(r2.y*16.),0.,0.,0.);return;}
 if(j<180.){float age=t-TB2-r.x*.03;float life=.3+.7*r.y*r.y;if(age<0.||age>life)return;float k=age/life;float an=r.z*TAU;vec2 dv=vec2(cos(an),sin(an));
  float sp=120.+500.*r.w*r.w;float kd=3.5;pos=B+dv*(16.+sp*(1.-exp(-age*kd))/kd);vec2 vel=dv*sp*exp(-age*kd);hw=(1.4+2.*r2.z)*(1.-k*k);ax=dv*(hw*1.6+length(vel)*.035);
  col=vec4(r2.w<.3?pal(1)*1.3:vec3(.01,0.,.02),fd);return;}
}
void partFire(float id,inout vec2 pos,inout vec2 ax,inout float hw,inout float kind,inout vec4 col,inout vec4 prm){
 vec4 r=h4(id+1.),r2=h4(id+71.);float TB2=TH+(E==2?.11:0.);
 if(id<26.){kind=5.;float tb,life,sz;vec2 o,v;float k3;vec3 lt=pal(4)*.55+pal(5)*.5,dk=pal(6)*1.5+pal(5)*.25;
  if(E==1){lt=vec3(.86,.94,1.);dk=mix(pal(5),pal(6),.5);}if(E==2){lt=pal(4)*.8;dk=pal(6);}
  if(id<12.){
   if(E==0){if(id<4.&&fract(id*.5)>.1)return;float d0=(id+r.x)/12.*185.;tb=backAt(min((d0+132.+30.*r.w)/242.,1.));life=.45+r.y*.5;o=F+D*d0+Nn*(r.z-.5)*50.;v=D*(70.+150.*r.w)+Nn*(r.z-.5)*110.;k3=2.5;sz=7.+13.*r2.x*r2.x;
    float hot=step(r2.z,.3)*exp(-max(t-tb,0.)*5.);lt=mix(mix(vec3(.42,.115,.035),vec3(.2,.06,.05),r2.y),vec3(1.,.4,.04),hot);dk=mix(mix(vec3(.17,.04,.025),vec3(.06,.02,.03),r2.y),vec3(.5,.07,.01),hot);}
   else{if(fract(id*.5)>.1)return;tb=mix(TG+.05,TH-.03,(id+r.x)/12.);life=.6+r.y*.5;o=headAt(tb)-D*50.+Nn*(r.z-.5)*18.;v=Nn*(r.z-.5)*60.-D*20.*r.w;k3=2.5;sz=E==1?5.+4.*r.w:4.+4.*r.w;}}
  else{tb=TB2+.05+r.x*.12;life=.9+r.y*.8;float an=r.z*TAU;vec2 dv=vec2(cos(an),sin(an));o=B+dv*(20.+26.*r2.x);v=dv*(130.+250.*r.w)+D*60.;k3=3.2;sz=E==0?13.+12.*r2.y:E==1?6.+14.*r2.y*r2.y:7.+11.*r2.y*r2.y;if(E==2)life=1.2+r.y*.9;}
  float age=t-tb;if(age<0.||age>life)return;float k=age/life;pos=o+v*(1.-exp(-age*k3))/k3;sz*=1.+.9*(1.-exp(-age*3.));ax=vec2(sz,0.);hw=sz;
  col=vec4(lt,.15+k*k*1.25+(1.-fd));prm=vec4(r.x*6.28,dk);return;}
 kind=3.;
 if(id<150.){if(r2.w>.55&&r2.x>.3)return;if(E==2&&r.w>.5)return;float d0=r.x*200.;float tb=E==0?backAt(min((d0+128.+50.*r.w)/242.,1.)):mix(TG,TH,r.x);float age=t-tb;float life=.25+.5*r.y*r.y;if(age<0.||age>life)return;float k=age/life;
  vec2 o=E==0?F+D*d0+Nn*(r.z-.5)*60.:headAt(tb)-D*14.+Nn*(r.z-.5)*20.;vec2 v=-D*(10.+90.*r2.x)+Nn*(r2.y-.5)*240.;
  if(E==0){life=.3+.7*r.y*r.y;k=age/life;v=D*(20.+160.*r2.x)+Nn*(r.z-.5)*(60.+200.*r2.y);}
  float kd=2.6;pos=o+v*(1.-exp(-age*kd))/kd;vec2 vel=v*exp(-age*kd);
  hw=(1.2+1.6*r2.z)*(1.-k);ax=normalize(vel+1e-3)*(hw*1.5+length(vel)*.03);col=vec4(r2.w<.1&&E!=0?accent():pal(r2.w<.55?0:1)*1.3,1.);prm=vec4(1.,0.,0.,0.);
  // Fire sheds flakes of black ash and small coals, not white sparks.
  if(E==0){float fl=fract(r2.w*7.3);hw=(fl<.4?1.5+2.4*r2.z:1.+1.5*r2.z)*(1.-k*k);float sn=r.x*40.+age*(r.y-.5)*14.;ax=vec2(cos(sn),sin(sn))*hw*(1.2+r2.x);
   col=vec4(fl<.4?vec3(.012,.006,.01):fl<.75?vec3(1.,.36,.02):vec3(1.,.72,.2),1.);
   if(fl>=.4){kind=10.;hw=(3.+5.*r2.z*r2.z)*(1.-k*k);ax=normalize(vel+1e-3)*hw;col=vec4(fl<.75?vec3(1.,.5,.06):vec3(1.,.8,.32),1.);prm=vec4(floor(r.y*16.),vec3(.75,.14,.01));}}
  if(E==1&&r2.z>.6){kind=7.;hw=(3.+4.*r.w)*sin(k*PI);ax=vec2(hw,0.);col=vec4(pal(0)*1.2,1.);}
  return;}
 if(id<340.){if(fract(id*.5)>.1&&r2.y>.6)return;if(E==2&&r2.x>.4)return;float age=t-TB2-r.x*.03;float life=.3+.9*r.y*r.y;if(age<0.||age>life)return;float k=age/life;
  float an=r.z*TAU;vec2 dv=normalize(vec2(cos(an),sin(an))+D*.3);float sp=90.+560.*r.w*r.w;float kd=3.+2.*r2.x;pos=B+dv*(16.+sp*(1.-exp(-age*kd))/kd);vec2 vel=dv*sp*exp(-age*kd);
  hw=(1.4+2.2*r2.z)*(1.-k*k);ax=dv*(hw*1.6+length(vel)*.035);col=vec4(r2.w<(E==2?.04:.1)?accent():pal(r2.w<.55?0:1)*1.3,fd);prm=vec4(1.,0.,0.,0.);return;}
 if(id<420.){float tb=r.x*(TG-.16);float life=.22+.14*r.y;float age=t-tb;if(age<0.||age>life)return;float k=age/life;float sg=E==2?-1.:1.;
  float an=r.z*TAU+sg*k*2.4;float rad=(34.+50.*r.w)*pow(1.-k,1.4)+6.;pos=F+vec2(cos(an),sin(an))*rad;
  hw=(1.+1.4*r2.z)*sin(k*PI);ax=vec2(-sin(an),cos(an))*sg*(hw*1.5+6.*(1.-k));col=vec4(pal(r2.w<.5?0:1)*1.3,1.);prm=vec4(1.,0.,0.,0.);
  if(E==2&&r2.x<.3){kind=8.;hw=(3.+2.5*r2.z)*sin(k*PI);ax=vec2(cos(an),sin(an))*hw;col=vec4(r2.w<.3?accent()*1.4:pal(1)*1.4,1.);prm=vec4(floor(r.y*64.),.3,0.,0.);}
  return;}
 float j=id-420.;
 if(E==0){if(j>=44.)return;kind=6.;float d0=(j+r.x)/44.*200.;float tb=backAt(min((d0+136.+60.*r.w)/242.,1.));float age=t-tb;float life=.22+.5*r.y;if(age<0.||age>life)return;float k=age/life;
  vec2 o=F+D*d0+Nn*(r.z-.5)*60.;vec2 v=D*(40.+230.*r2.x)+Nn*(r.z-.5)*210.;float kd=3.;pos=o+v*(1.-exp(-age*kd))/kd;
  float sz=(1.6+7.5*r2.z*r2.z*r2.z)*(1.-k*k*.7);float sn=r2.y*6.28+age*(r.x-.5)*9.;ax=vec2(cos(sn),sin(sn))*sz;hw=sz*.8;
  vec3 a1=r2.w<.14?vec3(1.,.7,.18):r2.w<.6?vec3(1.,.36,.025):vec3(.36,.07,.02),a2=r2.w<.14?vec3(1.,.36,.025):r2.w<.6?vec3(.62,.07,.01):vec3(.08,.02,.014);
  col=vec4(a1,1.);prm=vec4(r.x*6.28,a2);return;}
 if(E==1){
  if(j<70.){kind=6.;bool late=j>=34.;float an=r.z*TAU;vec2 dv=vec2(cos(an),sin(an));float tb=late?TH+1.2+r.x*.45:TH+r.x*.04;float age=t-tb;float life=late?.35+.4*r.y:.4+.6*r.y;if(age<0.||age>life)return;float k=age/life;
   float sp=late?40.+130.*r.w:140.+380.*r.w;float kd=3.4;pos=B+dv*((late?26.+64.*r2.x:16.)+sp*(1.-exp(-age*kd))/kd);
   float sz=(2.4+4.2*r2.z*r2.z)*(1.-k*k);float sn=r2.y*6.28+age*(r.x-.5)*8.;ax=vec2(cos(sn),sin(sn))*sz*1.2;hw=sz*.7;
   col=vec4(r2.w<.5?pal(0):pal(1),fd);prm=vec4(r.x*6.28,r2.w<.5?pal(1):pal(2));return;}
  kind=7.;float tb=TH+.08+r.x*1.5;float age=t-tb;float life=.25+.3*r.y;if(age<0.||age>life)return;float k=age/life;float an=r.z*TAU;
  pos=B+vec2(cos(an),sin(an))*(30.+90.*r.w);hw=(3.5+5.*r2.z)*sin(k*PI);ax=vec2(hw,0.);col=vec4(pal(0)*1.25,fd);return;}
 if(j<50.){if(j>=8.)return;kind=8.;float tb=TB2+r.x*.08;float age=t-tb;float life=1.+.7*r.y;if(age<0.||age>life)return;float k=age/life;
  float an=r.z*TAU+age*(r2.x-.5)*.9;vec2 dv=vec2(cos(an),sin(an));float sp=120.+330.*r.w;float kd=3.6;pos=B+dv*(18.+sp*(1.-exp(-age*kd))/kd);
  hw=(5.+4.*r2.z)*smoothstep(0.,.08,k)*(1.-smoothstep(.6,1.,k));float tl=(r2.y-.5)*.8;ax=vec2(-sin(tl),cos(tl))*hw*1.25;
  col=vec4(pal(1)*(1.1+.25*sin(rt*9.+id)),fd);prm=vec4(floor(r.y*64.),.25,0.,0.);return;}
 if(j<80.){kind=5.;float tb=TB2+r.x*.05;float age=t-tb;float life=.45+.5*r.y;if(age<0.||age>life)return;float k=age/life;float an=r.z*TAU;vec2 dv=vec2(cos(an),sin(an));
  float sp=200.+420.*r.w;float kd=4.;pos=B+dv*(20.+sp*(1.-exp(-age*kd))/kd);float sz=2.5+3.5*r2.z;ax=vec2(sz,0.);hw=sz;col=vec4(pal(2)*.7,.1+k*k*1.2+(1.-fd));prm=vec4(r.x*6.28,pal(6));return;}
 {if(r2.x>.3)return;kind=8.;float tb=mix(TG+.04,TH-.04,r.x);float age=t-tb;float life=.3+.25*r.y;if(age<0.||age>life)return;float k=age/life;
  pos=headAt(tb)-D*24.+Nn*(r.z-.5)*44.+Nn*(r.z-.5)*30.*age;hw=(3.+2.6*r2.z)*sin(k*PI);ax=vec2(0.,1.)*hw*1.25;col=vec4((r2.w<.35?accent():pal(1))*1.4,1.);prm=vec4(floor(r.y*64.),.25,0.,0.);return;}
}
void part(float id,out vec2 pos,out vec2 ax,out float hw,out float kind,out vec4 col,out vec4 prm){pos=vec2(0.);ax=vec2(0.);hw=0.;kind=0.;col=vec4(0.);prm=vec4(0.);if(E==0)partFire(id,pos,ax,hw,kind,col,prm);else partNew(id,pos,ax,hw,kind,col,prm);}

`;
