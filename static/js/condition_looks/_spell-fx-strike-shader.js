// Copied unchanged from the Chronicle Sync Foundry module (scripts/_spell-fx-strike-shader.mjs), only the
// import paths ending in .js; change it there and copy it again (tools/copy-foundry-looks.sh).
/**
 * The comet and the lance: two spells drawn to a higher bar, each in fire,
 * frost and dark magic, approved on their own page (a stone floor, two drawn
 * tokens, lights that shade the floor and cast token shadows). This is that
 * page's shader text made into a see-through overlay for a Foundry board:
 * the floor, the tokens, their shadows, the lighting on the floor, the
 * floor's bending (it needs the map's pixels, which an overlay can't read)
 * and the grim grade that darkened the floor are left out. What the floor
 * showed (scorch, cracks, rime, ferns, the ice crown) is kept as a decal
 * worked out as "darken the map this much, then lay this colour on", and it
 * stays off the two tokens, as if it lay under them. The grim mood stays in
 * the spell's own colours (grimEm, cold). Positions are the page's own
 * pixels (a token's radius is TR); uOrg and uPx place them on the canvas.
 * The painted bolt (_spell-fx-painted-shader.mjs) shares this head, tail and
 * sprite pass, and so do the blast and the spray (_spell-fx-area-shader.mjs)
 * and the lightning comet and lance (_spell-fx-lightning-shader.mjs); the
 * weapon blows (_spell-fx-blow-shader.mjs) share the head and the sprites,
 * with a tail of their own. spell-fx-strike.mjs draws it; tools/render-spell-fx.mjs checks it.
 */

import { TEXTURE_UNIFORMS } from './_spell-fx-textures.js';
import { PAINTED_PART, PAINTED_SCENE, PAINTED_TEXTURES, paintedCommon } from './_spell-fx-painted-shader.js';
import { BLOW_PIECES, BLOW_TAIL, DUST_LIB } from './_spell-fx-blow-shader.js';
import { AREA_PIECES } from './_spell-fx-area-shader.js';
import { lightningPieces } from './_spell-fx-lightning-shader.js';
import { LEVEL1_PIECES, LEVEL1_TAIL, LEVEL1_TEXTURES } from './_spell-fx-level1-shader.js';

/** The noise plate every part reads: two smooth noises and a cell pattern, tiling. */
export const NOISE_BAKE = `
vec2 ph(vec2 p,float per){return hash22(mod(p,per));}
float pg(vec2 p,float per){vec2 i=floor(p),f=fract(p);vec2 u=f*f*f*(f*(f*6.-15.)+10.);
 float a=dot(ph(i,per)*2.-1.,f),b=dot(ph(i+vec2(1,0),per)*2.-1.,f-vec2(1,0)),c=dot(ph(i+vec2(0,1),per)*2.-1.,f-vec2(0,1)),d=dot(ph(i+vec2(1,1),per)*2.-1.,f-vec2(1,1));
 return mix(mix(a,b,u.x),mix(c,d,u.x),u.y)*1.4;}
float pf(vec2 p,float per){float a=.5,s=0.;for(int i=0;i<6;i++){s+=a*pg(p,per);p=p*2.+vec2(3.7,1.9);per*=2.;a*=.5;}return s;}
vec2 pw(vec2 p,float per){vec2 i=floor(p),f=fract(p);float d1=9.,d2=9.;for(int y=-1;y<=1;y++)for(int x=-1;x<=1;x++){vec2 g=vec2(x,y);vec2 r=g+ph(i+g+.5,per)-f;float d=dot(r,r);if(d<d1){d2=d1;d1=d;}else if(d<d2)d2=d;}return vec2(sqrt(d1),sqrt(d2));}
void main(){vec2 p=uv*8.;float a=pf(p,8.)*.5+.5,b=pf(p+vec2(31.4,17.2),8.)*.5+.5;
 vec2 wq=uv*16.+vec2(pg(p*1.5+5.,12.),pg(p*1.5+9.,12.))*.35;vec2 w=pw(wq,16.);
 o=vec4(a,b,w.x,w.y-w.x);}
`;

const HEAD = `
uniform sampler2D nz;uniform vec2 F,A,B,D,res,uOrg;uniform float t,rt,seed,el,uPx,rA,rB;
${TEXTURE_UNIFORMS}
const float PI=3.14159265,TAU=6.2831853,TR=34.;
// How much of the spell's light reaches the map round it, added as a soft pool.
const float POOL=.07;
vec3 g_em=vec3(0.);vec4 g_sm=vec4(0.);float g_void=0.;
vec4 nt(vec2 p){return texture(nz,p);}
mat2 rot(float a){float c=cos(a),s=sin(a);return mat2(c,-s,s,c);}
float sat(float x){return clamp(x,0.,1.);}
float seg(float x,float a,float b){return clamp((x-a)/(b-a),0.,1.);}
// Smoke goes on over what is there; light adds.
void smoke(vec3 c,float a){a=sat(a);g_sm=vec4(g_sm.rgb*(1.-a)+c*a,g_sm.a+(1.-g_sm.a)*a);}
// The floor's marks, kept as what they do to whatever is under them: the map
// is multiplied by dM, then dC is laid on.
vec3 dM=vec3(1.),dC=vec3(0.);
void dMul(float k){dM*=k;dC*=k;}
void dMix(vec3 c,float f){f=sat(f);dM*=1.-f;dC=dC*(1.-f)+c*f;}
void dAdd(vec3 c){dC+=c;}
`;

const TAIL = `
void main(){vec2 p=(vec2(uv.x,1.-uv.y)*res-uOrg)/uPx;setup();
 vec3 alb=vec3(1.),gem=vec3(0.),n=vec3(0.,0.,1.);float wet=0.;
 ground(p,0.,alb,gem,n,wet);
 // The marks lie under the tokens, none over either token's disc, and go with the spell's fade so the map is given back whole.
 float under=smoothstep(rA*.8,rA*.97,length(p-A))*smoothstep(rB*.8,rB*.97,length(p-B))*fd;
 vec3 l1p,l1c,l2p,l2c;lights(l1p,l1c,l2p,l2c);vec2 m1=p-l1p.xy,m2=p-l2p.xy;
 vec3 pool=(l1c*exp(-dot(m1,m1)/(l1p.z*l1p.z*2.5))+l2c*exp(-dot(m2,m2)/(l2p.z*l2p.z*2.5)))*POOL;
 body(p);
 float keep=mix(1.,dot(dM,vec3(.3,.55,.15)),under);
 vec3 col=(dC*.85+gem)*under*(1.-g_sm.a)+pool*(1.-g_sm.a*.7)+g_sm.rgb+g_em;
 float a=max(1.-keep*(1.-g_sm.a),clamp(max(col.r,max(col.g,col.b)),0.,1.));
 // Alpha above 1 marks a hole that must stay black: the bloom is taken back out of it.
 o=vec4(col,min(a,1.)+g_void);}`;

/** The grim mood in the spell's own colours: fire blood-red but for its heart, the dark bruised, frost drained. */
const GRIM = `
vec3 cold(vec3 c){return mix(vec3(dot(c,vec3(.3,.55,.15))),c,.5)*vec3(.78,.9,.94);}
vec3 grimEm(vec3 e){float l=dot(e,vec3(.3,.55,.15));e=mix(vec3(l),e,E==0?.96:E==1?.5:.82);
 // Fire keeps yellow only in its hottest heart and is blood-red everywhere else; the dark burns low and bruised.
 if(E==0){e.g*=mix(.58,1.,smoothstep(.45,1.5,l));e.b*=mix(.4,1.,smoothstep(.8,1.8,l));}else if(E==1)e*=vec3(.9,.98,.98);else e*=vec3(.62,.46,.8);
 return e*mix(.45,1.,smoothstep(.03,.55,l));}
`;

/** Ash and grit for the sprites: soot that still glows a moment, dull ice grit, flecks of shadow. */
const ASH = `
vec3 ashCol(float age,float pick){return E==0?mix(vec3(.022,.017,.014),vec3(.55,.06,.008),exp(-age*4.5)*step(.3,pick)):E==1?vec3(.2,.235,.27):vec3(.007,.0,.012);}
`;

/** Ice and frost shared by both: ferns of rime, hoar, the crown of ice daggers. */
const ICE = `
float seg1(vec2 p,float l){p.x-=clamp(p.x,0.,max(l,0.));return length(p);}
// A feather of frost: a stem along x with barbs off it. Nothing repeats: each barb has its own place,
// lean and length, the two sides are out of step, and the barbs swell and pinch along the stem. Pixels.
float fern(vec2 q,float L,float S,float bl,float sd){
 if(L<1.)return 99.;float d=seg1(q,L)-.5*sat(1.-q.x/L);if(abs(q.y)>bl*1.3+3.||q.x<-3.||q.x>L+bl)return d;
 float sg=q.y<0.?-1.:1.;float ay=abs(q.y);float off=sg>0.?0.:.5;float u=(q.x-ay*.75)/S-off;float c0=floor(u)-(fract(u)<.5?1.:0.);
 for(int j=0;j<2;j++){float ci=c0+float(j);vec2 hh=hash22(vec2(ci,sd+sg*3.7));float h3=hash12(vec2(ci+17.,sd-sg*1.3));
  float xi=(ci+off+.5+(hh.x-.5)*.7)*S;if(xi<S*.4||xi>L||hh.y<.1)continue;
  float env=min(.35+1.1*nt(vec2(xi*.0045+sd*.13,sd*.07+sg*.21)).g,1.25)*min(1.,xi/(bl*.5)+.3);
  float l1=min(bl*env*(.45+.55*hh.y),(L-xi)*.95);float ang=.86+(h3-.5)*.55;float ca=cos(ang),sa=sin(ang);
  vec2 b=vec2(q.x-xi,ay);b=vec2(b.x*ca+b.y*sa,-b.x*sa+b.y*ca);b.y+=b.x*b.x*.007*(hh.x-.35);
  d=min(d,seg1(b,l1)+.12);
  float S2=S*.44;float s2=b.y<0.?-1.:1.;float o2=s2>0.?0.:.5;float cj=floor((b.x-abs(b.y)*.7)/S2-o2);float h4=hash12(vec2(cj+ci*13.+sg*5.,sd+s2));
  float xj=(cj+o2+.5+(h4-.5)*.5)*S2;
  if(xj>S2*.4&&xj<l1&&h4>.12){float l2=min(l1*.5*(.35+.65*h4)*sin(PI*sat(xj/l1)),(l1-xj)*.8);vec2 c=vec2(b.x-xj,abs(b.y));c=vec2(c.x*.6+c.y*.8,-c.x*.8+c.y*.6);d=min(d,seg1(c,l2)+.42);}}
 return d;}
// Feathers racing out from a point: a few long ones, some middling, some short, each bent its own way.
float rimeAt(vec2 r0,float R,float sd){if(R<24.)return 99.;float an=atan(r0.y,r0.x);float d=99.;float i0=floor(an/TAU*7.+.5);
 vec2 wv=(nt(r0*.007+sd).rg-.5)*11.;
 for(int j=-1;j<=1;j++){float i=i0+float(j);float m=mod(i,7.);float h1=hash12(vec2(m,sd)),h2=hash12(vec2(m+31.,sd)),h3=hash12(vec2(m+57.,sd));
  float a=(i+(h1-.5)*.8)/7.*TAU;vec2 dv=vec2(cos(a),sin(a));vec2 q=vec2(dot(r0,dv),dot(r0,vec2(-dv.y,dv.x)));
  q.y+=(h3-.5)*q.x*q.x*.0042+sin(q.x*.03+h2*6.)*5.*smoothstep(0.,60.,q.x);q+=wv;
  d=min(d,fern(q-vec2(22.,0.),R*(.45+.55*h2*h2)-22.,6.5+3.5*h1,22.+30.*h2,m+sd));}
 return d;}
// Hoar between the feathers: fine needles lying outward, thick near the middle, eaten away at its edge.
float hoar(vec2 r,float R,float sd){float d=length(r);if(R<8.||d>R*1.25)return 0.;vec2 dir=r/(d+1e-3);
 float n=nt(r*.006+sd*.3).r;float g=1.-d/R+(n-.5)*1.2;
 float nd=nt(dir*1.1+sd+d*.0012).a,nd2=nt(dir*2.7+.4+sd-d*.001).r;
 return smoothstep(0.,.3,g)*smoothstep(14.,30.,d)*(smoothstep(.09,.0,nd)*.7+smoothstep(.6,.78,nd2)*.55);}
// One spike of ice in its own frame, x along it and y across: a dagger, widest near its foot and straight
// to the point. Four facets with a wide step of value between them: deep blue in the shade and inside,
// near white where a facet faces the light, white only on the edges and the ridge.
float spikeW(float x,float L,float w,float x0){return w*(x<x0?mix(.42,1.,sat((x+w*.6)/(x0+w*.6))):pow(max((L-x)/(L-x0),0.),.92));}
float spike(vec2 q,float L,float w,vec4 k,vec2 dv,vec2 wp,float glint,out vec3 col,out vec3 nrm){
 col=vec3(0.);nrm=vec3(0.,0.,1.);float x=q.x,y=q.y;if(x<-w*.6||x>L||abs(y)>w+1.)return 0.;
 float x0=L*(.14+.14*k.x);float ww=spikeW(x,L,w,x0);float d=ww-abs(y);float cov=smoothstep(-.6,.6,d);if(cov<=0.)return 0.;
 float ro=(k.y-.5)*.9;float ry=y-ro*ww;float sd=ry>0.?1.:-1.;vec2 nv=vec2(-dv.y,dv.x);
 float fx=x-x0-(1.-abs(y)/max(ww,.01))*w*1.3;float tipf=smoothstep(-1.,1.,fx);
 float ls=step(0.,sd*dot(nv,vec2(-.45,-.7)));
 vec3 N=normalize(vec3(nv*sd*.85+dv*(tipf*.75-.3),.62));nrm=N;
 float v=mix(mix(.03,.36,ls),mix(.13,.84,ls),tipf)+.14*x/L-.16*sat(d/w)*(1.-ls*.5);
 vec3 c=v<.3?mix(vec3(.004,.022,.13),vec3(.02,.16,.56),v/.3):v<.65?mix(vec3(.02,.16,.56),vec3(.24,.62,1.),(v-.3)/.35):mix(vec3(.24,.62,1.),vec3(.8,.93,1.),sat((v-.65)/.35));
 c+=vec3(.035,.0,.07)*(1.-ls)*(1.-tipf);
 c+=vec3(.012,.032,.072)*(.4-.3*v);
 vec4 fr=nt(vec2(x*.0045,y*.016)+k.zw*3.);c+=vec3(.4,.68,1.)*smoothstep(.04,.0,fr.a)*.32*(1.-ls*.6)+vec3(.6,.8,1.)*pow(fr.g,5.)*.3;
 float rim=smoothstep(1.5,.2,d),ridge=smoothstep(1.,.15,abs(ry)),chev=smoothstep(1.1,.2,abs(fx));
 c+=vec3(.7,.9,1.1)*(rim*(.3+.55*ls)+ridge*.8+chev*.35);
 float st=smoothstep(.9,.2,abs(abs(ry)-ww*.45))*ls*smoothstep(.42,.56,fr.r)*tipf;
 c+=vec3(1.2,1.3,1.4)*st*.6+vec3(1.6,1.8,2.)*glint*exp(-pow((x-L*.86)/3.5,2.)-ry*ry/7.);
 col=c;return cov;}
// A crown of spikes erupting round a point, each casting a shadow so it stands off the floor.
// prog raises them one after another; shat crazes them, then drops them out piece by piece.
void iceCrown(vec2 q,vec2 C,float prog,float stag,float shat,vec2 lean,float fade,inout vec3 alb,inout vec3 gem,inout vec3 n,inout float wet){
 vec2 r0=q-C;if(dot(r0,r0)>185.*185.||prog<=0.||fade<=0.)return;
 for(int i=0;i<15;i++){float fi=float(i);float big=step(fi,6.5);vec4 k=fract(sin(vec4(fi*12.99+seed,fi*78.23+seed*1.3,fi*37.72+seed*.7,fi*93.9+seed))*43758.5453);
  float an=big>.5?(fi+k.x*.9)/7.*TAU+seed:(fi-7.+k.x*.9)/8.*TAU+seed*1.7+.3;vec2 bd=vec2(cos(an),sin(an));vec2 dv=normalize(rot(-(k.z-.5)*.9)*bd+lean*.28),nv=vec2(-dv.y,dv.x);float fw=max(dot(dv,lean),0.);
  float t0=k.w*stag;float gk=seg(prog,t0,t0+(1.-stag));if(gk<.02)continue;float grow=gk*(1.+.35*sin(gk*PI));
  float L0=mix(28.+30.*k.y,52.+92.*pow(k.y,2.2)+34.*fw,big);float L=L0*grow,w=mix(6.+4.*k.z,(8.+6.*k.z)*(.75+.5*L0/100.),big)*min(grow,1.);float off=mix(24.,10.,big);
  vec2 rb0=r0-bd*off;vec2 ql=vec2(dot(rb0,dv),dot(rb0,nv));if(ql.x<-w-14.||ql.x>L+14.||abs(ql.y)>w+14.)continue;
  float sh2=sat(shat*1.35-k.x*.35);vec2 g2=vec2(ql.x*.06+ql.y*.07,ql.y*.13-ql.x*.04)+fi;vec2 gi=floor(g2),gf=fract(g2);float hv=hash12(gi+fi*3.+seed);
  float there=step(sh2,hv*.72+.28)*fade;
  vec2 rs=rb0-vec2(5.,7.)*(.4+.6*ql.x/max(L,1.));vec2 qs=vec2(dot(rs,dv),dot(rs,nv));
  float shd=smoothstep(-2.5,2.5,spikeW(qs.x,L,w,L*(.14+.14*k.x))-abs(qs.y))*step(-w*.6,qs.x)*step(qs.x,L)*.68*fade*(1.-sh2);
  dMul(1.-shd);gem*=1.-shd;
  vec3 c,N;float cov=spike(ql,L,w,k,dv,q,(1.-gk)*2.5+.5*pow(.5+.5*sin(rt*2.3+fi*2.),12.),c,N)*there;if(cov<=0.)continue;
  float crack=sat(1.-min(min(gf.x,1.-gf.x)/.07,min(gf.y,1.-gf.y)/.13));c+=vec3(.8,.95,1.1)*crack*smoothstep(0.,.2,sh2)*step(hv*.5,sh2*1.5);
  c=cold(c)*.9;dMix(c*.26,cov);gem=mix(gem,c*.62,cov);n=normalize(mix(n,N,cov));wet=mix(wet,1.,cov);}
}
// Rime on the stone from a distance to the nearest frond: a crisp white vein, a soft bloom of frost round it,
// and hz of hoar needles between the fronds.
void rimePaint(float dd,float film,float hz,vec4 f1,vec4 f2,float fade,inout vec3 alb,inout vec3 gem,inout vec3 n,inout float wet){
 float line=smoothstep(1.,.15,dd)*fade*(.45+.55*smoothstep(.25,.6,f1.r)),halo=exp(-dd*.3)*fade;float fm=sat(halo*(.2+.6*f2.b)+film*fade);hz*=fade;
 dMix(vec3(.27,.33,.38)*(.6+.6*f2.b),fm*.5);dMix(vec3(.44,.52,.57),hz*.5);dMix(vec3(.7,.77,.8),line*.85);wet+=sat(halo+film*fade+hz)*.9;n=normalize(n+vec3((f2.rg-.5)*1.1*fm,0.));
 gem+=vec3(.3,.42,.52)*line*.16+vec3(.5,.62,.7)*pow(f2.b,6.)*sat(halo+film+hz)*.3*(.6+.4*sin(rt*6.+f1.r*40.))*fade;}
`;

/** The comet's frost and dark flights and hits. */
const COMET_FROST_DARK = `
vec3 iceCol(vec2 q,float sh,float ed,float glint){vec4 fr=nt(vec2(q.x*.007,q.y*.013)+.31);
 vec3 ice=mix(vec3(.006,.045,.2),vec3(.1,.33,.68),sh)*(.4+1.*fr.b);
 ice+=vec3(.4,.7,1.)*smoothstep(.05,.0,fr.a)*.4*sh+vec3(.7,.9,1.1)*ed*.75+vec3(1.2)*glint;return ice;}
void frostMist(vec2 p){
 vec2 r=p-P;float a=dot(r,D),c=dot(r,Nn);float len=distance(P,F);float L=clamp(len*1.2+30.,30.,250.);float bk=max(-a,0.),s=bk/L;
 float n3=nt(vec2(a*.0021+rt*.8,c*.0056+.3)).g,n4=nt(vec2(a*.005+rt*1.3,c*.013)).r;
 float cc=c+(n3-.5)*34.*s;float w=9.+30.*sqrt(s);float sb=1.-abs(cc)/w;
 float sm=smoothstep(.1,.7,sb*(.55+1.1*n3)+(n4-.5)*.55)*smoothstep(8.,-18.,a)*(1.-smoothstep(.6,1.,s));
 smoke(vec3(.42,.6,.82)*(.45+.8*n4),sm*.62);g_em+=vec3(.1,.3,.6)*sm*(1.-s)*.5;
 // Hard streaks of cold air drawn straight back off the edges of the lance.
 float st=smoothstep(.62,.8,nt(vec2(a*.0012+rt*1.2,c*.03)).r)*smoothstep(15.,5.,abs(c))*smoothstep(0.,-20.,a)*smoothstep(-150.,-40.,a);g_em+=vec3(.5,.8,1.)*st*.8;
}
void frostAll(vec2 p){
 if(h<0.){
  float rel=seg(t,TG,TG+.12);
  // Cold gathers: a ring of mist closes on the hand while the lance grows out of it.
  if(t<TG+.25){vec2 q=p-F;float r=length(q);vec2 tw=rot(rt*3.+r*.06)*q;float n=nt(tw*.007).r,n2=nt(tw*.015+rt*.2).g;
   float rin=mix(62.,16.,g*g);float ring=exp(-pow((r-rin)/(9.+10.*(1.-g)),2.))*g*(1.-rel);
   smoke(vec3(.45,.62,.85)*(.5+.7*n2),ring*smoothstep(.35,.75,n)*.55);g_em+=vec3(.15,.4,.8)*ring*n*.5;
   if(t>TG){float k=seg(t,TG,TG+.3);float rr=12.+44.*(1.-pow(1.-k,3.));float pf=exp(-pow((r-rr+(n-.5)*22.)/(7.+9.*k),2.))*(1.-k)*smoothstep(.3,.7,n2+n*.4);smoke(vec3(.5,.68,.9),pf*.5);g_em+=vec3(.2,.45,.8)*pf*.5;}}
  if(fk>0.)frostMist(p);
  float gr=t<TG?g*g*(3.-2.*g)*(1.+.25*sin(g*PI)*step(g,1.)):1.;
  vec2 c=t<TG?F-D*7.*smoothstep(.7,1.,g):P;vec2 q=vec2(dot(p-c,D),dot(p-c,Nn));
  float st=1.+.35*fk;float sh,ed;float cov=shard(q,46.*gr*st,30.*gr*st,11.5*gr,sh,ed);
  float gl=exp(-pow((q.x-46.*gr*st*(fract(rt*1.3)*1.6-.5))/5.,2.))*.5+exp(-dot(q-vec2(40.*gr*st,0.),q-vec2(40.*gr*st,0.))/16.)*1.5;
  vec3 ice=iceCol(q+seed,sh,ed,gl)*(.75+.5*g);
  for(int i=0;i<2;i++){float sg=i==0?1.:-1.;vec2 q2=rot(sg*.2)*(q-vec2(-16.*gr*st,sg*8.5*gr));float s2,e2;float c2=shard(q2,24.*gr*st,16.*gr*st,6.*gr,s2,e2);smoke(iceCol(q2+7.+seed,s2*.8,e2,0.)*(.75+.5*g),c2);}
  smoke(ice*1.1,cov);g_em+=vec3(.2,.5,1.)*exp(-dot(q,q)/(900.*gr+1.))*.3*gr;
 }else{
  vec2 r0=p-B;float d=length(r0);vec2 dir=r0/(d+1e-3);
  // Mist is thrown out in a ring and hangs.
  float R=24.+118.*(1.-exp(-h*3.6))+h*12.;vec2 cur=(nt(r0*.004+vec2(rt*.06,-rt*.04)).rg-.5);float n=nt(r0*.0046/(.5+R/150.)+seed*.1+cur*.03).r,n2=nt(r0*.011-dir*h*.05+cur*.04).g;
  float rr=d/R;float prof=mix(1.-rr,1.-abs(rr-.72)/.4,smoothstep(.05,.3,h));float dens=prof+(n-.5)*1.5+(n2-.5)*.5;
  float sm=smoothstep(.35,1.1,dens-h*.55)*smoothstep(1.1,.8,rr)*(1.-smoothstep(.5,1.6,h))*smoothstep(.2,.75,rr+h*.4);
  sm*=smoothstep(44.,100.,d);smoke(vec3(.4,.56,.78)*(.45+.8*n2),sm*.34*fd);g_em+=vec3(.2,.5,1.)*sm*exp(-h*3.)*.4;
  g_em+=vec3(1.3,1.7,2.)*exp(-h*18.)*smoothstep(34.,6.,d);g_em+=vec3(.2,.5,1.)*exp(-d*d/2600.)*exp(-h*7.)*.6;
 }
}
float tendril(vec2 p,float a,float cc,float s,out float edge){
 float n3=nt(vec2(a*.0022+rt*1.3,cc*.0062+.3)).g,n4=nt(vec2(a*.0052+rt*2.,cc*.013)).r;
 float sb=1.-abs(cc+(n3-.5)*40.*s)/(13.+34.*s);float v=sb*(.55+1.1*n3)+(n4-.5)*.6;
 float sm=smoothstep(.22,.5,v);edge=smoothstep(.16,.26,v)*(1.-smoothstep(.26,.48,v));return sm;}
void arcAll(vec2 p){
 if(h<0.){
  vec2 c=t<TG?F:P;vec2 r=p-c;float d=length(r);float rel=seg(t,TG,TG+.12);
  float R=t<TG?14.*g*g*(1.-.22*smoothstep(.8,1.,g)):12.5;
  if(t<TG+.3){vec2 q=p-F;float rq=length(q);
   // Threads of light are drawn in and wound round the dark as it grows.
   vec2 sp=rot(-rt*4.-log(rq+3.)*3.2)*q;float v=abs(nt(sp*.0052).r-.5)*2.,v2=abs(nt(sp*.011+.4).g-.5)*2.;
   float fil=(smoothstep(.07,.0,v)+.6*smoothstep(.06,.0,v2))*smoothstep(72.*g+6.,16.,rq)*smoothstep(R*.8,R*1.6,rq)*g*(1.-rel);
   g_em+=ramp(.72)*fil*1.15;smoke(vec3(.006,.0,.012),exp(-rq*rq/(1400.*g+1.))*g*.6*(1.-rel));
   if(t>TG){float k=seg(t,TG,TG+.28);float rr=12.+46.*(1.-pow(1.-k,3.));float nn=nt(q*.012+rt).r;g_em+=ramp(.7)*exp(-pow((rq-rr+(nn-.5)*14.)/(2.+5.*k),2.))*(1.-k)*smoothstep(.35,.6,nn)*1.4;}}
  if(fk>0.){float a=dot(r,D),cc=dot(r,Nn);float len=distance(P,F);float L=clamp(len*1.2+30.,30.,235.);float bk=max(-a,0.),s=min(bk/L,1.);
   float edge;float sm=tendril(p,a,cc,s,edge);float msk=smoothstep(6.,-16.,a)*(1.-smoothstep(.65,1.,s))*step(bk,L);
   smoke(vec3(.012,.003,.022),sm*msk*.93);g_em+=ramp(.62)*edge*msk*(1.-s*.6)*1.3;
   float v=abs(nt(vec2(a*.0036+rt*1.7,cc*.011)).r-.5)*2.;float fil=smoothstep(.055,.0,v)*smoothstep(26.-6.*s,6.,abs(cc))*smoothstep(0.,-14.,a)*(1.-s);
   g_em+=ramp(.9)*fil*1.5;}
  // The orb: nothing inside, a hard bright rim, brighter where it meets the air.
  float bow=t<TG?1.:1.+1.3*max(dot(r/(d+.01),D),0.);float n=nt(rot(rt*2.5)*r*.012).r;
  float disc=smoothstep(R+1.2,R-1.2,d);smoke(vec3(0.),disc);
  g_em+=ramp(.5)*pow(n,3.)*disc*1.2*smoothstep(R*.2,R,d);
  g_em+=ramp(.97)*exp(-pow((d-R)/(1.6+.6*bow),2.))*1.7*bow*step(.5,R);
  g_em+=ramp(.55)*exp(-max(d-R,0.)/(7.+8.*n))*.8*(.5+n)*step(R,d)*step(.5,R);
 }else{
  vec2 r=p-B;float d=length(r);vec2 dir=r/(d+1e-3);float ib=.085;
  if(h<ib){float k=h/ib;float R=12.5+26.*sin(k*PI*.5);smoke(vec3(0.),smoothstep(R+1.5,R-1.5,d));g_em+=ramp(.97)*exp(-pow((d-R)/2.,2.))*2.2;
   float v=abs(nt(dir*.16+seed).r-.5)*2.;g_em+=ramp(.8)*smoothstep(.1,.0,v)*smoothstep(120.*(1.-k)+R,R,d)*step(R,d)*k;}
  else{float hb=h-ib;float R=40.+100.*(1.-exp(-hb*5.));
   // Shadow bursts out in spikes, edged with light, and frays to nothing.
   float n=nt(dir*.13+d*.0011+seed*.3).r,n2=nt(dir*.55+d*.0016-hb*.03+seed).g,n3=nt(r*.011+dir*hb*.04).r,n4=nt(dir*1.3+d*.002).r;
   float rr=d/R;float dens=(1.-rr)*1.5+(n-.5)*1.3+(n2-.5)*1.5+(n4-.5)*.6+(n3-.5)*.5-hb*.6-smoothstep(.5,1.5,hb)*1.1;
   float sm=smoothstep(.1,.22,dens);float edge=smoothstep(.02,.1,dens)*(1.-smoothstep(.1,.2,dens));
   smoke(vec3(.004,.0,.01),sm*.97*fd);g_em+=ramp(.7)*edge*(.6+2.*exp(-hb*3.))*fd;
   // Inside the dark, thin veins of light crawl outward.
   float v=abs(nt(dir*.7+d*.004-hb*.1).g-.5)*2.;g_em+=ramp(.9)*smoothstep(.045,.0,v)*sm*smoothstep(R*.9,R*.25,d)*exp(-hb*2.6)*1.6*(.6+.4*sin(rt*23.+d*.3))*fd;
   g_em+=ramp(.42)*sm*pow(n3,4.)*.25*exp(-hb*1.5)*fd;
   float rs=30.+170.*(1.-exp(-hb*5.5));g_em+=ramp(.8)*exp(-pow((d-rs+(n2-.5)*10.)/(1.2+hb*6.),2.))*exp(-hb*8.)*.3*smoothstep(.42,.6,n);
   float R0=18.*exp(-hb*2.2);smoke(vec3(0.),smoothstep(R0+1.5,R0-1.5,d)*fd);g_em+=ramp(.97)*exp(-pow((d-R0)/1.8,2.))*1.6*exp(-hb*1.6)*fd;
   g_em+=vec3(1.8,1.1,2.4)*exp(-hb*20.)*smoothstep(50.,10.,d);}
 }
}
`;

const COMET_COMMON = `
const float TG=.52,TH=.92,TF=2.2,AMB=.4;
vec2 Nn,P;float fk,h,g,fd;int E;
vec2 headAt(float tt){float k=seg(tt,TG,TH);return mix(F,B-D*12.,k*(.3+.7*k));}
void setup(){Nn=vec2(-D.y,D.x);P=headAt(t);fk=seg(t,TG,TH);h=t-TH;g=seg(t,0.,TG);fd=1.-smoothstep(TF,2.8,t);E=int(el+.5);}
vec3 ramp(float x){x=max(x,0.);
 if(E==0)return vec3(1.5*smoothstep(0.,.55,x)+1.5*x*x,1.75*pow(x,3.1),1.15*pow(x,7.));
 if(E==1)return vec3(.2*x+1.3*pow(x,2.6),.36*x+1.3*pow(x,2.),.6*smoothstep(0.,.5,x)+1.1*x);
 return vec3(.2*smoothstep(0.,.6,x)+1.05*x*x,.04*x+.9*pow(x,5.),.42*smoothstep(0.,.45,x)+.8*x);}
vec3 lcol(){return E==0?vec3(1.,.3,.07):E==1?vec3(.46,.6,.74):vec3(.36,.17,.62);}
void lights(out vec3 l1p,out vec3 l1c,out vec3 l2p,out vec3 l2c){
 float fl=.85+.15*sin(rt*31.)*sin(rt*17.3);
 if(h<0.){l1p=vec3(P,26.);l1c=lcol()*fl*(t<TG?1.6*g*g:3.2);}
 else{float R=1.-exp(-h*6.);l1p=vec3(B,30.+50.*R);l1c=lcol()*((E==0?5.:3.2)*exp(-h*5.)+(E==0?2.2:1.2)*exp(-h*1.6))*fl*fd;}
 l2p=vec3(F,24.);l2c=lcol()*1.4*exp(-max(t-TG,0.)*7.)*step(TG,t);}
`;
const COMET_SCENE = `
// Ice: a faceted shard along x, length l ahead and b behind, half-width w. Returns cover, writes shade.
float shard(vec2 q,float l,float b,float w,out float shade,out float edge){
 l=max(l,.01);float x=q.x,y=abs(q.y);float ww=x>0.?w*(1.-x/l):w*(1.+x/b);float d=ww-y;float sl=w/(x>0.?l:b);d*=inversesqrt(1.+sl*sl);
 edge=smoothstep(1.3,.3,d)+smoothstep(.9,.0,y)*.7;
 shade=(q.y>0.?.38:1.)*(x>0.?1.:.62);return smoothstep(-.6,.6,d);}

/*ICE*/
void ground(vec2 q,float hgt,inout vec3 alb,inout vec3 gem,inout vec3 n,inout float wet){
 vec2 r=q-B;float d=length(r);vec2 dir=r/(d+1e-3);
 if(E==0){
  // A soot line under the flight path, then a scorch with cracks that glow and cool.
  float a=dot(q-F,D),c=dot(q-F,Nn),fl=distance(P,F);
  float soot=smoothstep(16.,2.,abs(c)+nt(q*.01).r*12.)*step(0.,a)*smoothstep(fl,fl-30.,a)*.6*fd;dMul(1.-soot);
  if(h>0.){float gr=1.-exp(-h*9.);float rad=nt(dir*.11+d*.0012).r;float m=smoothstep(146.,30.,d+(rad-.5)*92.+(nt(q*.006).g-.5)*38.)*gr*fd;
   dMul(1.-m*.93);dAdd(vec3(.012,.01,.008)*m*nt(q*.02).b);
   // The floor breaks: wide cracks near the middle, hairlines further out, glowing and then going dark from the rim inward.
   float near=smoothstep(110.,10.,d);float cr=nt(q*.0034+.21+seed*.05).a,cr2=nt(q*.0081).a;
   float ck=smoothstep(.05+.07*near,.0,cr)+.5*smoothstep(.05,.0,cr2);float reach=smoothstep(118.,14.,d+(rad-.5)*56.)*gr;
   float heat=ck*reach*exp(-h*(.75+d*.011))*(1.2-.3*sin(rt*7.+d*.2));
   gem+=ramp(sat(heat)*.9)*1.5*fd;dMul(1.-sat(ck)*reach*.6);n=normalize(n+vec3((nt(q*.0034+.21+seed*.05).rg-.5)*1.4*reach*fd,0.));
   float pit=smoothstep(.2,.08,nt(q*.019+.4).b)*smoothstep(120.,30.,d)*step(.3,nt(q*.003).g);gem+=ramp(.45+.25*sin(rt*9.+d))*pit*exp(-h*1.1)*gr*.9*fd;}}
 else if(E==1){
  // Rime: a feather of frost grows under the lance as it passes, then ferns race out from the hit
  // and a crown of ice punches up round the target, under it, so the token stays on top.
  float a=dot(q-F,D),c=dot(q-F,Nn),fl=distance(P,F);vec4 f1=nt(q*.0046+.13),f2=nt(q*.011);
  float dd=fk>0.?fern(vec2(a-16.,c+(f1.r-.5)*14.+sin(a*.021+seed)*5.),min(fl,distance(B,F)-30.)-22.,9.5,20.,seed):99.;float film=0.;
  float hz=0.;
  if(h>0.){dd=min(dd,rimeAt(r,158.*(1.-exp(-h*3.2)),seed));film=smoothstep(86.,20.,d+(f1.g-.5)*40.)*(1.-exp(-h*5.))*.5*(smoothstep(.16,.0,f1.a)*.6+f2.b*.5);hz=hoar(r,112.*(1.-exp(-h*2.6)),seed);}
  rimePaint(dd,film,hz,f1,f2,fd,alb,gem,n,wet);
  if(h>0.)iceCrown(q,B,seg(h,0.,.17),.6,seg(h,1.05,1.6),D,fd,alb,gem,n,wet);}
 else{
  // A stain that drinks the light, with veins that pulse and die back.
  if(h>0.){float gr=1.-exp(-h*7.);float rad=nt(dir*.1+d*.001).g;float m=smoothstep(86.,20.,d+(rad-.5)*80.)*gr*fd;dMul(1.-m*.88);
   float v=abs(nt(q*.0042+.3).r-.5)*2.,v2=abs(nt(q*.0095).g-.5)*2.;float vein=smoothstep(.07,.0,v)+.6*smoothstep(.06,.0,v2);
   float pul=.55+.45*sin(rt*8.-d*.12);gem+=ramp(.62)*vein*smoothstep(100.,20.,d+(rad-.5)*50.)*exp(-h*1.3)*pul*1.1*fd;}}
}

void fireFlight(vec2 p){
 vec2 r=p-P;float a=dot(r,D),c=dot(r,Nn);float len=distance(P,F);float L=clamp(len*1.15+34.,34.,225.);
 float bk=max(-a,0.),s=min(bk/L,1.);float live=step(a,26.)*step(bk,L);
 float wv=(nt(vec2(a*.0034+rt*.9,.37)).g-.5)*2.;float cc=c+wv*s*30.;
 float w=mix(24.,9.,smoothstep(0.,.9,s))*(1.+.28*exp(-pow((bk-20.)/16.,2.)));
 float cap=a>0.?sqrt(max(1.-a*a/625.,0.)):1.;float base=1.-abs(cc)/(w*cap+.001);
 vec2 nq=vec2(a*.0024+rt*2.1,cc*.0078);float n=nt(nq).r*.6+nt(nq*2.3+vec2(rt*1.3,.2)).g*.4;
 float n2=nt(vec2(a*.0052+rt*3.3,cc*.017+.5)).r;
 // Tongues: the flame is cut by noise that streams back, harder the further down the tail.
 float dens=(base*(1.-s*.7)+(n-.5)*(.95+1.6*s)+(n2-.5)*.45-s*s*.6)*live;
 float heat=sat((dens-.1)*2.);
 g_em+=ramp(heat*(.86-.4*s))*smoothstep(.0,.2,heat)*1.05;
 // The smoky sheath: wider than the flame, lit from inside, peeling off in curls.
 float n3=nt(vec2(a*.0019+rt*1.05,cc*.0052+.3)).g,n4=nt(vec2(a*.0047+rt*1.6,cc*.012)).r;
 float sb=1.-abs(cc+(n3-.5)*34.*s)/(w*1.45+8.+52.*s);
 float sm=smoothstep(.1,.6,sb*(.5+1.15*n3)+(n4-.5)*.55)*smoothstep(4.,-22.,a)*(1.-smoothstep(.7,1.,s))*(1.-heat*.9)*live;
 smoke(mix(vec3(.014,.011,.01),vec3(.46,.07,.012),sat(base+.3)*(1.-s)*.8)*(.55+.9*n4),sm*.93);
 // The heart: a long white-hot coal with dark crust veins sliding back over it.
 vec2 ce=vec2(a>0.?a/21.:a/60.,c/12.5);float cd=1.-length(ce);float cm=smoothstep(0.,.25,cd+(n2-.5)*.5+(n-.5)*.3);
 vec2 vq=vec2(a*.0031+rt*.42,c*.0078)+(nt(vec2(a*.004+rt*.5,c*.01)).rg-.5)*.012;
 float e=nt(vq).a,e2=nt(vq*2.1+.3).a;
 float vein=max(smoothstep(.17,.04,e),.6*smoothstep(.1,.0,e2))*smoothstep(-.05,.25,cd)*(1.-smoothstep(.6,.95,cd)*.6);
 vec3 hot=mix(vec3(1.7,.34,.03),vec3(2.,1.45,.68),smoothstep(.2,.85,cd+(n-.5)*.4));
 g_em=mix(g_em,mix(hot,vec3(.13,.012,.0),vein),cm);
}
void fireGather(vec2 p){
 float rel=seg(t,TG,TG+.1);vec2 q=p-F;float r=length(q);
 float sq=g*g*(1.-.22*smoothstep(.82,1.,g))*(1.-rel);float R=3.+17.*sq;
 vec2 tw=rot(-rt*7.+r*.1)*q;float n=nt(tw*.0075+vec2(0.,rt*.5)).r,n2=nt(tw*.016-rt*.3).g;
 float d=1.-r/(R*(.75+(n-.5)*1.5));float heat=sat(d*1.5+(n2-.5)*.35);
 g_em+=ramp(heat*(.75+.3*g))*smoothstep(.0,.25,heat)*(1.-rel);
 // Arms of flame wind in toward the hand.
 vec2 sp=rot(rt*5.5+log(r+4.)*2.6)*q;float arms=nt(sp*.006).r;float fe=smoothstep(.56,.74,arms)*smoothstep(64.*g+8.,12.,r)*smoothstep(R*.7,R*1.5,r)*g*(1.-fk);
 g_em+=ramp(.42+.4*fe)*fe*1.1;
 float cd=1.-r/(R*.52);g_em=mix(g_em,vec3(2.8,1.9,.9),smoothstep(0.,.5,cd)*(1.-rel));
 // Let go: a ring of flame kicks back off the hand.
 if(t>TG){float k=seg(t,TG,TG+.3);float rr=14.+44.*(1.-pow(1.-k,3.));float ring=exp(-pow((r-rr)/(5.+8.*k),2.))*(1.-k)*smoothstep(-.8,.1,-dot(q/(r+.01),D));
  g_em+=ramp(.7*(1.-k)*(.6+.8*n))*ring*1.6;}
}
void fireHit(vec2 p){
 vec2 q=p-B-D*12.*(1.-exp(-h*4.));float r=length(q);vec2 dir=q/(r+1e-3);
 float R=16.+116.*(1.-exp(-h*5.2))+h*13.;float ex=.3+.7*R/140.;
 // The pattern is carried out with the blast and rolls, so billows grow rather than slide.
 vec2 nq=rot(h*.28)*q/ex;vec2 wq=nq*.0017+(nt(nq*.0030+seed*.1).rg-.5)*.03+seed*.07;
 vec4 w1=nt(wq),w2=nt(wq*2.7+.37-dir*h*.006);float fb=nt(nq*.0042+.5).r,ff=nt(q*.012+.2-dir*h*.03).g;
 float lobe=(1.-smoothstep(.12,.62,w1.b))*.5+smoothstep(.0,.3,w1.a)*.25+(1.-smoothstep(.1,.6,w2.b))*.25;lobe=sat(lobe*1.25+(ff-.5)*.5);
 float bump=(1.-w1.b)*.65+(1.-w2.b)*.35;
 float rr=r/R;float edge=rr-(bump-.45)*.34+(fb-.5)*.42;
 float cover=smoothstep(1.,.86,edge);
 cover*=mix(1.,smoothstep(.08,.46,rr+(fb-.5)*.5),smoothstep(.2,.6,h));
 // Hot in the creases, cooling to soot on the tops of the billows.
 float T0=1.28*exp(-h*1.9-max(h-.18,0.)*6.);float temp=T0-lobe*(1.-exp(-h*5.5))*(.75+.5*fb)+(ff-.5)*.28-rr*rr*.2*smoothstep(.05,.3,h);
 float fire=smoothstep(.05,.22,temp)*cover;
 g_em+=ramp(min(temp,1.12))*fire*1.12;
 // Smoke is its own thing: thick billows with a firm edge roll off the fire as it dies, lit from the upper
 // left, the last of the fire glowing in their creases. They are eaten away from the thin parts rather than
 // faded, and open in the middle so the broken floor and the target show.
 float sh=max(h-.07,0.);vec2 sq=p-B-D*(12.+24.*(1.-exp(-sh*2.)))-vec2(-16.,-34.)*sh;float sr=length(sq);
 float SR=40.+78.*(1.-exp(-sh*2.8))+sh*16.;float sx=.45+.55*SR/118.;
 vec2 sp=rot(sh*.22)*sq/sx;vec2 swq=sp*.00115+seed*.13+(nt(sp*.0022+vec2(0.,rt*.02)).rg-.5)*.014;vec2 lo=vec2(-.002,-.0031);
 float sbm=(1.-nt(swq).b)*.66+(1.-nt(swq*2.5+.37).b)*.34,sbL=(1.-nt(swq+lo).b)*.66+(1.-nt(swq*2.5+.37+lo*2.5).b)*.34;
 float er=smoothstep(.3,1.95,sh)*1.25;float sf=(1.-sr/SR)*.95+(sbm-.5)*1.05-er;
 sf=min(sf,mix(9.,(sr/SR-.2)*3.+(sbm-.5)*.9,smoothstep(.25,.8,sh)));
 float sm=smoothstep(0.,.1+.12*smoothstep(.3,1.2,sh),sf)*smoothstep(0.,.14,sh)*(1.-.7*smoothstep(1.3,1.9,sh));
 float tone=(sbm-sbL)*3.5+(sbm-.5)*2.4;float lit=smoothstep(-.3,.15,tone)*.45+smoothstep(.3,.7,tone)*.55;
 vec3 sc=mix(vec3(.005,.004,.004),mix(vec3(.014,.013,.012),vec3(.042,.039,.037),smoothstep(.45,1.,lit)),smoothstep(0.,.45,lit));
 sc*=mix(vec3(1.),vec3(2.4,.9,.4),exp(-sh*3.));sc*=.6+.4*smoothstep(0.,.3,sf);
 sc+=vec3(1.,.16,.02)*exp(-sh*4.5)*smoothstep(.56,.26,sbm)*sat(1.2-sr/(SR*.8))*.8;
 smoke(sc,sm*.93*fd);
 // First instant: a hard white heart.
 float fl=exp(-h*17.);g_em+=vec3(2.7,2.,1.15)*fl*smoothstep(R*.8,R*.15,r+(fb-.5)*16.);
}
/*ARC*/
void body0(vec2 p){
 if(E==0){if(t<TG+.3)fireGather(p);if(fk>0.&&h<0.)fireFlight(p);if(h>=0.)fireHit(p);}
 else if(E==1){frostAll(p);}
 else{arcAll(p);}
}
void body(vec2 p){body0(p);g_em=grimEm(g_em);if(E==1)g_sm.rgb=cold(g_sm.rgb);}
`;
const COMET_PART = `
vec3 smokeAlb(){return E==0?vec3(.03,.025,.022):E==1?vec3(.25,.29,.33):vec3(.012,.004,.02);}
void part(float id,out vec2 pos,out vec2 ax,out float hw,out float kind,out vec4 col,out vec4 prm){
 vec4 r=h4(id+1.),r2=h4(id+71.);vec3 l1p,l1c,l2p,l2c;lights(l1p,l1c,l2p,l2c);float lum=dot(l1c,vec3(.33));
 if(id<50.){kind=1.;float tb,life,sz;vec2 v,o;float k3;
  if(id<20.){tb=mix(TG+.05,TH-.03,(id+r.x)/20.);life=.8+r.y*.7;o=headAt(tb)-D*16.+Nn*(r.z-.5)*10.;v=Nn*(r.z-.5)*70.-D*30.*r.w;k3=2.5;sz=(6.+8.*r.w);}
  else{tb=TH+.03+r.x*.14;life=1.15+r.y*.9;float an=r.z*TAU;vec2 dv=vec2(cos(an),sin(an));o=B+dv*(10.+20.*r2.x);v=dv*(110.+260.*r.w)+D*70.;k3=3.2;sz=11.+10.*r2.y;}
  float age=t-tb;if(age<0.||age>life)return;float k=age/life;
  pos=o+v*(1.-exp(-age*k3))/k3;sz*=1.+1.9*(1.-exp(-age*2.2));ax=vec2(sz,0.);hw=sz;
  float a=smoothstep(0.,id<20.?.15:.22,k)*(1.-smoothstep(.35,1.,k))*(E==1?.2:.66)*fd;
  vec2 ld=l1p.xy-pos;float att=1./(1.+dot(ld,ld)/5000.);
  col=vec4(smokeAlb(),a);prm=vec4(r.x*6.28+age*(r.y-.5)*1.6,normalize(ld+1e-4),min(lum*att*.16,E==0?1.2:E==1?.3:.12));
  // Fire's blast smoke is thrown as billows: firm edge, lit from one side, glowing at first, eaten away as they age.
  if(E==0&&id>=20.){kind=9.;float ht=exp(-age*4.5);sz=(9.+17.*r2.y*r2.y)*(1.+1.5*(1.-exp(-age*2.2)));ax=vec2(sz,0.);hw=sz;
   col=vec4(mix(vec3(.036,.033,.032),vec3(.42,.07,.012),ht*ht),.06+k*k*1.25+(1.-fd));prm=vec4(r.x*6.28+age*(r.y-.5)*.5,mix(vec3(.003,.003,.003),vec3(.07,.008,.002),ht));}
  return;}
 if(id<66.){kind=2.;float an=r.x*TAU;vec2 dv=normalize(vec2(cos(an),sin(an))+D*.5);bool late=E==1&&fract(id*.5)>.1;float age=t-TH-(late?1.1+r2.x*.4:0.);if(age<0.)return;
  float sp=late?40.+110.*r.y:130.+330.*r.y;pos=B+dv*((late?30.+50.*r2.y:18.)+sp*(1.-exp(-age*3.6))/3.6);float sz=1.5+2.6*r.z*r.z;float ang=r.w*6.28+(1.-exp(-age*3.))*(r.x-.5)*9.;ax=vec2(cos(ang),sin(ang))*sz*1.3+dv*sp*exp(-age*3.6)*.012;hw=sz;
  vec3 glow=E==0?vec3(1.7,.26,.02)*exp(-age*1.8):E==1?vec3(.42,.52,.6)*(.4+.6*exp(-age*2.)):vec3(.55,.12,.75)*exp(-age*1.5);
  col=vec4(E==0?vec3(.02,.01,.006):E==1?vec3(.17,.24,.31):vec3(.012,.0,.022),fd*(late?1.-smoothstep(.5,.9,age):1.));prm=vec4(r.w*6.28,glow);return;}
 kind=0.;
 if(id<220.){float ash=step(r2.w,.56);float tb=mix(TG,TH,r.x);float age=t-tb;float life=(.35+.8*r.y*r.y)*(1.+ash*1.5);if(age<0.||age>life)return;float k=age/life;
  vec2 o=headAt(tb)+Nn*(r.z-.5)*22.-D*r.w*12.;vec2 v=-D*(10.+90.*r2.x)+Nn*(r2.y-.5)*210.;float kd=2.6;
  vec2 wob=(nt(vec2(id*.137,age*.35+r.x)).rg-.5)*26.*age;
  pos=o+v*(1.-exp(-age*kd))/kd+wob;vec2 vel=v*exp(-age*kd)+wob/(age+.05)*.3;
  hw=(.8+1.5*r2.z)*(1.-k*.5);ax=vel*.022+normalize(vel+1e-3)*hw;
  if(ash>.5){kind=3.;float sz=1.1+1.9*r2.z;float sp=id+age*(2.+6.*r.y);ax=vec2(cos(sp),sin(sp))*sz*(.45+.55*abs(sin(sp*.6+id)));hw=sz*.6;col=vec4(ashCol(age,r2.x),(1.-k*k)*.9);prm=vec4(1.,0.,0.,0.);return;}
  float tw=E==1?.8+.2*sin(rt*30.+id):1.;col=vec4(ramp(.86-.6*k),(1.-k)*tw*1.25);return;}
 if(id<460.){float ash=step(r2.w,.62);float age=t-TH-r.x*.03;float life=(.35+1.15*r.y*r.y)*(1.+ash*1.1);if(age<0.||age>life)return;float k=age/life;
  float an=r.z*TAU;vec2 dv=normalize(vec2(cos(an),sin(an))+D*.35);float sp=(60.+540.*r.w*r.w)*(1.-ash*.3);float kd=2.8+2.*r2.x;
  vec2 wob=(nt(vec2(id*.137,age*.3+r.x)).rg-.5)*30.*age;
  pos=B+dv*(14.+sp*(1.-exp(-age*kd))/kd)+wob;vec2 vel=dv*sp*exp(-age*kd)+wob/(age+.05)*.3;
  hw=(.9+1.7*r2.z)*(1.-k*.5);ax=vel*.02+normalize(vel+1e-3)*hw;
  if(ash>.5){kind=3.;float sz=1.2+2.4*r2.z*r2.z;float sp=id+age*(2.+7.*r.y);ax=vec2(cos(sp),sin(sp))*sz*(.45+.55*abs(sin(sp*.6+id)));hw=sz*.6;col=vec4(ashCol(age,r2.x),(1.-k*k)*.92*fd);prm=vec4(1.,0.,0.,0.);return;}
  float tw=E==1?.8+.2*sin(rt*34.+id):.8+.2*sin(rt*50.+id);col=vec4(ramp(.92-.62*k),(1.-k*k)*tw*1.3*fd);return;}
 {if(r2.w<.45)return;float tb=r.x*(TG-.16);float life=.22+.14*r.y;float age=t-tb;if(age<0.||age>life)return;float k=age/life;
  float an=r.z*TAU+(E==2?-1.:1.)*k*2.4;float rad=(34.+50.*r.w)*pow(1.-k,1.4)+6.;pos=F+vec2(cos(an),sin(an))*rad;
  float k1=k+.03;float an1=r.z*TAU+(E==2?-1.:1.)*k1*2.4;vec2 p1=F+vec2(cos(an1),sin(an1))*((34.+50.*r.w)*pow(max(1.-k1,0.),1.4)+6.);
  hw=.8+1.1*r2.z;ax=(p1-pos)*.9+normalize(p1-pos+1e-3)*hw;col=vec4(ramp(.55+.4*k),sin(k*PI)*1.2);return;}
}
`;

const LANCE_COMMON = `
const float TG=.5,TB=.5,TH=.58,TO=1.45,TF=2.2,AMB=.4;
vec2 Nn,I,HC;float g,fd,W,front,Lb,on,lng,tail,hR,pz,TS;int E;
void setup(){Nn=vec2(-D.y,D.x);E=int(el+.5);g=seg(t,0.,TG);fd=1.-smoothstep(TF,2.8,t);I=B-D*30.;Lb=distance(F,I);
 front=Lb*seg(t,TB,TH);float off=seg(t,TO,TO+.22);on=step(TB,t)*(1.-off);W=on*(1.+.6*exp(-max(t-TB,0.)*9.))*(1.-off*off*.3);lng=max(t-TO,0.);
 tail=0.;hR=0.;pz=0.;HC=I;TS=TO+.15;
 if(E==2){
  // Dark is one act. The beam tears a hole open where its tip lands and feeds it in beats; when the hand
  // lets go, the hole drinks the beam's tail, swells on the last of it, and shuts.
  tail=Lb*pow(seg(t,TO,TS),1.6);on=step(TB,t)*step(t,TS);W=on*(1.+.6*exp(-max(t-TB,0.)*9.));
  float x=max(t-TH,0.);float open=step(TH,t)*(1.-exp(-x*13.)*cos(x*20.));
  pz=exp(-fract(t*3.-.25)*5.)*step(TH+.1,t)*step(t,TO+.05);
  float gulp=sin(seg(t,TS-.04,TS+.05)*PI),shut=1.-pow(seg(t,TS+.03,TS+.13),2.);
  float h0=(17.+12.*seg(t,TH,TO))*open*(1.+.09*pz);HC=I+D*h0*.82;hR=h0*(1.+.24*gulp)*shut;}}
// A packet of energy riding the dark beam: it reaches the tip exactly when the hole beats.
float packet(float a){float u=fract(t*3.-.25-(a-Lb)/260.+.5)-.5;return exp(-u*u*110.);}
vec3 ramp(float x){x=max(x,0.);
 if(E==0)return vec3(1.5*smoothstep(0.,.55,x)+1.5*x*x,1.75*pow(x,3.1),1.15*pow(x,7.));
 if(E==1)return vec3(.2*x+1.3*pow(x,2.6),.36*x+1.3*pow(x,2.),.6*smoothstep(0.,.5,x)+1.1*x);
 return vec3(.2*smoothstep(0.,.6,x)+1.05*x*x,.04*x+.9*pow(x,5.),.42*smoothstep(0.,.45,x)+.8*x);}
vec3 lcol(){return E==0?vec3(1.,.3,.07):E==1?vec3(.46,.6,.74):vec3(.36,.17,.62);}
void lights(out vec3 l1p,out vec3 l1c,out vec3 l2p,out vec3 l2c){float fl=.8+.2*sin(rt*37.)*sin(rt*23.3);
 float hit=step(TH,t)*on*(1.+.3*pz);l1p=vec3(I,34.);l1c=lcol()*((E==2?1.5:3.4)*hit*fl+1.2*exp(-lng*2.5)*step(TO,t)*on*0.+.9*exp(-lng*2.2)*step(TO,t))*fd;
 l2p=vec3(F,24.);l2c=lcol()*(1.5*g*g*step(t,TB)+2.4*on*fl);}
`;
const LANCE_SCENE = `
void ground(vec2 q,float hgt,inout vec3 alb,inout vec3 gem,inout vec3 n,inout float wet){
 float a=dot(q-F,D),c=dot(q-F,Nn);vec2 r=q-I;float d=length(r);vec2 dir=r/(d+1e-3);
 float along=smoothstep(0.,14.,a)*smoothstep(front+6.,front-10.,a);float dose=seg(t,TB,TO);
 vec4 f1=nt(q*.0046+.13),f2=nt(q*.011);
 // The beam lights the stone to either side of it.
 float ds=length(q-F-D*clamp(a,0.,front));gem+=lcol()*W*step(.5,front)*(exp(-ds*ds/1100.)*2.4+exp(-ds*ds/7000.)*.7)*POOL;
 if(E==0){
  float wd=3.+9.*dose;float gr=smoothstep(wd+8.,wd*.3,abs(c)+(f1.r-.5)*14.)*along;
  float sc=max(gr,smoothstep(72.,14.,d+(f1.g-.5)*60.)*seg(t,TH,TH+.5))*fd;dMul(1.-sc*.93);
  float melt=smoothstep(wd*.9,.5,abs(c)+(f2.r-.5)*7.)*along;float cr=smoothstep(.08,.0,f1.a)+.6*smoothstep(.06,.0,f2.a);
  float cool=on>0.?1.:exp(-lng*1.9);gem+=ramp((melt*(.55+.45*f2.g)+cr*sc*.55)*cool*(.9+.1*sin(rt*8.+a*.2)))*1.3*fd*step(TB,t);
  float pit=smoothstep(.2,.08,nt(q*.019+.4).b)*sc;gem+=ramp(.5)*pit*cool*.7*fd;}
 else if(E==1){
  // Ferns of frost grow out sideways from the line for as long as the beam holds, and a crown of ice
  // climbs up round the target, on the floor and under the token.
  float bl=(5.+30.*sqrt(dose))*(.5+nt(vec2(a*.0035,.1)).g);
  float dd=t>TB?fern(vec2(a-10.,c+(f1.r-.5)*13.+sin(a*.019+seed)*4.),front-14.,9.5,bl,seed+2.):99.;float film=0.;vec2 rb=q-B;
  float hz=0.;
  if(t>TH){float sp=seg(t,TH,TH+.9);dd=min(dd,rimeAt(rb,134.*sqrt(sp),seed));film=smoothstep(78.,18.,length(rb)+(f1.g-.5)*40.)*sp*.5*(smoothstep(.16,.0,f1.a)*.6+f2.b*.5);hz=hoar(rb,100.*sqrt(sp),seed);}
  rimePaint(dd,film,hz,f1,f2,fd,alb,gem,n,wet);
  if(t>TH)iceCrown(q,B,seg(t,TH,TO-.12),.76,seg(t,TO+.5,TO+1.),D,fd,alb,gem,n,wet);}
 else{
  float wd=4.+8.*dose;float st=max(smoothstep(wd+10.,wd*.3,abs(c)+(f1.r-.5)*16.)*along,smoothstep(60.,14.,d+(f1.g-.5)*60.)*seg(t,TH,TH+.5))*fd;dMul(1.-st*.9);
  float v=abs(f1.r-.5)*2.,v2=abs(f2.g-.5)*2.;float vein=smoothstep(.07,.0,v)+.6*smoothstep(.06,.0,v2);
  gem+=ramp(.62)*vein*st*(.5+.5*sin(rt*8.-a*.1))*(on>0.?1.:exp(-lng*1.5))*.9*fd;}
}
void body0(vec2 p){
 vec2 q=p-F;float a=dot(q,D),c=dot(q,Nn);float rq=length(q);
 float n=nt(vec2(a*.0022-rt*3.6,c*.011)).r,n2=nt(vec2(a*.005-rt*6.,c*.024+.3)).g,n3=nt(vec2(a*.0016-rt*1.7,.4)).g;
 // Charge: the element is dragged into a hard knot at the hand.
 if(t<TB+.1){float rel=seg(t,TB,TB+.1);vec2 sp=rot((E==2?-1.:1.)*(rt*6.+log(rq+3.)*2.8))*q;float sw=nt(sp*.006).r;
  float R=(2.+9.*g*g)*(1.-rel);
  if(E==2){float v=abs(sw-.5)*2.;g_em+=ramp(.75)*smoothstep(.07,.0,v)*smoothstep(60.*g+6.,10.,rq)*smoothstep(R,R*2.,rq)*g*(1.-rel);
   smoke(vec3(0.),smoothstep(R+1.,R-1.,rq));g_em+=ramp(.97)*exp(-pow((rq-R)/1.6,2.))*1.8*step(.5,R);}
  else{float fe=smoothstep(.55,.75,sw)*smoothstep(56.*g+8.,10.,rq)*g*(1.-rel);g_em+=ramp(.45+.4*fe)*fe;
   float dd=1.-rq/(R*(.8+(nt(q*.02+rt).r-.5)));g_em+=ramp(sat(dd*1.6)*(.8+.3*g))*smoothstep(0.,.3,dd);g_em=mix(g_em,E==0?vec3(2.6,2.1,1.2):vec3(1.8,2.3,2.8),smoothstep(.3,.8,dd));}}
 // The beam.
 if(W>0.01){float m=step(tail,a)*smoothstep(front+2.,front-8.,a)*smoothstep(tail-2.,tail+8.,a);float thin=W*W;
  float cc=c+sin(a*.055-rt*34.)*1.6*W+(E==2?(nt(vec2(a*.011-rt*1.4,.7)).r-.5)*13.*smoothstep(0.,30.,a)*smoothstep(Lb,Lb-30.,a):0.)+(n3-.5)*(E==2?16.:7.)*smoothstep(0.,40.,a)*smoothstep(Lb,Lb-40.,a);
  if(E==0){float ws=(15.+8.*n3)*W;float dens=1.-abs(cc)/(ws*(.55+.9*n))+(n-.5)*1.3+(n2-.5)*.6;float heat=sat((dens-.1)*1.5)*m;
   g_em+=ramp(heat*(.42+.3*n2))*smoothstep(0.,.2,heat)*.95;
   float co=exp(-pow(cc/((2.4*thin+.5)*(.5+1.*n2)),2.))*m;float strk=nt(vec2(a*.0014-rt*4.5,cc*.03)).a;
   g_em=mix(g_em,mix(vec3(1.9,1.3,.5),vec3(1.5,.4,.04),smoothstep(.14,.02,strk)*.9),sat(co*1.2));
   float ss=smoothstep(.25,.8,(1.-abs(cc+(n3-.5)*20.)/(ws*2.2+6.))*(.4+1.2*n3)+(n2-.5)*.5)*m*(1.-heat);smoke(vec3(.02,.015,.012)+vec3(.42,.07,.012)*.42,ss*.62);}
  else if(E==1){float ws=(12.+5.*n3)*W;float dens=1.-abs(cc)/(ws*(.7+.7*n))+(n-.5)*.8;float mist=smoothstep(.1,.8,dens)*m;
   smoke(vec3(.3,.48,.78)*(.4+.8*n2),mist*.52);g_em+=vec3(.06,.22,.6)*mist*.6;
   // Needles of light shoot down the beam.
   float nd=smoothstep(.6,.8,nt(vec2(a*.0011-rt*5.,cc*.045)).r)*exp(-pow(cc/(9.*W),2.))*m;g_em+=vec3(.7,.9,1.1)*nd*1.4;
   float hx=sin(a*.07-rt*22.)*7.*W;g_em+=vec3(.25,.6,1.1)*(exp(-pow((cc-hx)/1.5,2.))+exp(-pow((cc+hx)/1.5,2.)))*m*(.5+.5*n2)*1.2;
   float co=exp(-pow(cc/((1.9*thin+.4)*(.6+.8*n2)),2.))*m;g_em=mix(g_em,vec3(1.1,1.7,2.4),sat(co*1.2));}
  else{float v=abs(n-.5)*2.,v2=abs(nt(vec2(a*.004-rt*2.5,c*.014+.6)).r-.5)*2.;float pk=packet(a)*step(TH,t);
   float arcs=(smoothstep(.05,.0,v)+.7*smoothstep(.045,.0,v2))*exp(-pow(c/(17.*W),2.))*m;g_em+=ramp(.85)*arcs*(1.4+pk);
   float wd=(4.5*thin+.4)*(1.+.55*pk);float bl=smoothstep(wd+1.,wd-1.,abs(cc))*m;
   float sh=smoothstep(.2,.7,(1.-abs(cc)/(wd*3.5+8.))*(.5+n3)+(n2-.5)*.5)*m;smoke(vec3(.01,.0,.02),sh*.7);
   // Two strands of shadow wind along the beam and are pulled down into the hole with it.
   float cv=smoothstep(Lb,Lb-70.,a)*smoothstep(tail,tail+40.,a);
   for(int i=0;i<2;i++){float sg=i==0?1.:-1.;float hy=sg*(16.*W*cv+1.5)*sin(a*.047-t*17.+(n3-.5)*2.);float hd=abs(cc-hy);float dp=cos(a*.047-t*17.+(n3-.5)*2.)*sg;
    float sw2=4.2+1.6*dp;float st=smoothstep(sw2+1.2,sw2-1.,hd)*m;smoke(vec3(.004,.0,.01),st*(.82+.18*dp));g_em*=1.-st*(.8+.2*dp);g_em+=ramp(.8)*exp(-pow((hd-sw2-.4)/.9,2.))*m*(.5+.5*dp)*1.;}
   g_em+=ramp(.95)*exp(-pow((abs(cc)-wd)/(1.2+.5*n2),2.))*m*(1.4+1.1*pk)+ramp(.5)*exp(-abs(cc)/8.)*m*.22;smoke(vec3(0.),bl);
   if(t>TO){vec2 te=q-D*tail;g_em+=ramp(.97)*exp(-dot(te,te)/70.)*on*1.6+ramp(.7)*exp(-pow(c/5.,2.))*smoothstep(tail-46.,tail,a)*step(a,tail)*on*.5;}}
  // Muzzle: a bright collar where the beam leaves the hand.
  g_em+=ramp(.9)*exp(-rq*rq/(90.*W+1.))*W*1.2*(E==2?.5*step(t,TO):1.);
 }
 // Where it lands.
 if(t>TH){vec2 r=p-(E==2?HC:I);float d=length(r);vec2 dir=r/(d+1e-3);float hk=seg(t,TH,TH+.25);float bw=dot(dir,-D);
  float nA=nt(dir*.33+vec2(d*.004-rt*1.5)).r,nB=nt(dir*.9+vec2(d*.007-rt*2.6)+.4).g,nC=nt(r*.012+rt*.2).r;
  if(E==0){
   // Fire splashes back off the target in sheets, and keeps boiling while the beam holds.
   float R=(34.+52.*hk)*(.55+.6*smoothstep(-1.,.6,bw))*(.75+.5*nA);float dens=(1.-d/R)*1.2+(nA-.5)*1.1+(nB-.5)*.7;
   float heat=sat(dens*1.4)*on;g_em+=ramp(heat*(.6+.3*nB))*smoothstep(0.,.2,heat)*1.05;g_em=mix(g_em,vec3(2.,1.5,.7),smoothstep(13.,3.,d+(nC-.5)*10.)*on);
   float after=step(TO,t);float sd=(1.-d/(70.+30.*lng))+(nC-.5)*1.1+(nt(r*.005+vec2(0.,-rt*.08)).g-.5);
   float sm=smoothstep(.1+lng*.5,.7+lng*.5,sd)*(on*.78*(1.-heat)+after*exp(-lng*1.)*1.1)*hk;smoke(vec3(.022,.019,.017)*(.6+.8*nC)+vec3(.42,.07,.012)*on*.26,sm*.86*fd);}
  else if(E==1){
   // Ice climbs over the target in a crown while the beam holds, then thaws.
      float R=44.+40.*hk;float mist=smoothstep(.2,.9,(1.-d/R)+(nA-.5)+(nC-.5)*.6)*(on*.6+exp(-lng*2.)*.4*step(TO,t));smoke(vec3(.4,.58,.84)*(.5+.7*nC),mist*.32*fd);
   // Cold air rolls out low over the floor and thins.
   {vec2 rb=p-B;float db=length(rb);float sp=seg(t,TH,TO);float RR=50.+90.*sp+26.*lng;vec2 cur=nt(rb*.004+vec2(rt*.06,-rt*.04)).rg-.5;float m1=nt(rb*.005+cur*.04-rb/(db+1.)*rt*.012).r,m2=nt(rb*.012+cur*.05).g;
    float rr=db/RR;float lm=smoothstep(.3,1.,(1.-abs(rr-.7)/.42)+(m1-.5)*1.5+(m2-.5)*.5)*sp*exp(-lng*1.3);smoke(vec3(.4,.56,.78)*(.45+.8*m2),lm*.26*fd);}
   g_em=mix(g_em,vec3(1.9,2.4,2.8),smoothstep(13.,3.,d+(nC-.5)*8.)*on);g_em+=vec3(.15,.4,.9)*exp(-d*d/1600.)*on*.8;}
  else{
   // The hole. It opens from the beam's tip, beats as each packet lands, and is closed by the beam's own tail.
   float R=hR;float live=step(.6,R);vec2 tp=p-(HC-D*R);float dt2=length(tp);
   float sp=abs(nt(rot(-rt*3.-log(d+3.)*2.5)*r*.007).r-.5)*2.;g_em+=ramp(.8)*smoothstep(.06,.0,sp)*smoothstep(R*3.2+1.,R,d)*step(R,d)*live*(1.1+.9*pz);
   float dens=(1.-d/(R*2.9))+(nA-.5)*1.+(nB-.5)*.6;float sm=smoothstep(.12,.24,dens)*live;float ed=smoothstep(.07,.12,dens)*(1.-smoothstep(.12,.2,dens))*live;
   smoke(vec3(.004,.0,.01),sm*.97);g_em*=1.-sm*.85;g_em+=ramp(.7)*ed*(1.1+.6*pz);
   // Where the beam pours over the lip: a fan of light, and at the first touch the rip itself.
   g_em+=ramp(.95)*exp(-dt2*dt2/(26.+50.*pz))*on*(1.+.9*pz)*live;
   {float k=seg(t,TH,TH+.16);vec2 td=tp/(dt2+1e-3);float rip=smoothstep(.1,.0,abs(nt(td*.42+seed).r-.5)*2.)+.6*smoothstep(.07,.0,abs(nt(td*.9+seed+.4).g-.5)*2.);
    g_em+=ramp(.9)*rip*smoothstep(12.+90.*k,4.,dt2)*(1.-k)*(1.-k)*2.2;}
   {float dk=smoothstep(R+1.3,R-1.3,d)*live;smoke(vec3(0.),dk);g_em*=1.-dk;g_void=smoothstep(R-.3,R-2.6,d)*live;}
   g_em+=ramp(.97)*exp(-pow((d-R)/1.5,2.))*(1.25+1.*pz)*live;
   // Light from behind is bent round it into a thin second ring.
   g_em+=ramp(.62)*exp(-pow((d-R*1.42-2.)/1.1,2.))*.55*live*(.6+.4*nA)*smoothstep(8.,14.,R);
   float TC=TS+.12;if(t>TC){float hb=t-TC;vec2 r2=p-(I+D*21.);float d2=length(r2);vec2 dr2=r2/(d2+1e-3);float RR=30.+86.*(1.-exp(-hb*5.));
    float nA2=nt(dr2*.33+vec2(d2*.004-rt*1.5)).r,n4=nt(dr2*.55+d2*.0016-hb*.03+seed).g;
    float dn=(1.-d2/RR)*1.5+(nA2-.5)*1.3+(n4-.5)*1.5-hb*.9-smoothstep(.4,1.2,hb)*1.2;float s2=smoothstep(.1,.22,dn);float e2=smoothstep(.02,.1,dn)*(1.-smoothstep(.1,.2,dn));
    smoke(vec3(.004,.0,.01),s2*.96*fd);g_em+=ramp(.7)*e2*(.6+2.*exp(-hb*3.))*fd;g_em+=vec3(1.6,1.,2.2)*exp(-hb*18.)*smoothstep(46.,8.,d2);}}
 }
 // After it stops, the groove smokes.
 if(t>TO&&E!=1){float sa=step(4.,a)*step(a,E==2?tail:Lb);vec2 dq=vec2(a*.004,c*.012-lng*.12);float s1=nt(dq).r,s2=nt(dq*2.2+.3).g;
  float sm=smoothstep(.3+lng*.35,.8+lng*.35,(1.-abs(c+(s2-.5)*20.)/(12.+22.*lng))*(.5+1.1*s1)+(s2-.5)*.4)*sa*exp(-lng*1.6)*smoothstep(0.,.15,lng);
  smoke(E==0?vec3(.026,.022,.02)*(.6+.8*s2):vec3(.009,.003,.016),sm*.82*fd);}
}
void body(vec2 p){body0(p);g_em=grimEm(g_em);if(E==1)g_sm.rgb=cold(g_sm.rgb);}
`;
const LANCE_PART = `
void part(float id,out vec2 pos,out vec2 ax,out float hw,out float kind,out vec4 col,out vec4 prm){
 vec4 r=h4(id+1.),r2=h4(id+71.);vec3 l1p,l1c,l2p,l2c;lights(l1p,l1c,l2p,l2c);
 if(id<30.){kind=1.;float tb=id<14.?TO+r.x*.2:TH+.1+r.x*(TO-TH);float life=.9+.8*r.y;float age=t-tb;if(age<0.||age>life||E==1&&id<14.)return;float k=age/life;
  vec2 o,v;if(id<14.){o=F+D*Lb*(.08+.9*(id+r.z)/14.)+Nn*(r.w-.5)*8.;v=Nn*(r.w-.5)*26.+D*8.;}else{float an=r.z*TAU;vec2 dv=normalize(vec2(cos(an),sin(an))-D*.5);o=I+dv*14.;v=dv*(50.+120.*r.w);}
  pos=o+v*(1.-exp(-age*2.5))/2.5;float sz=(7.+8.*r2.x)*(1.+1.8*(1.-exp(-age*2.)));ax=vec2(sz,0.);hw=sz;
  float a=smoothstep(0.,.2,k)*(1.-smoothstep(.35,1.,k))*(E==1?.24:.62)*fd;vec2 ld=l1p.xy-pos;float att=1./(1.+dot(ld,ld)/5000.);
  col=vec4(E==0?vec3(.03,.025,.022):E==1?vec3(.25,.29,.33):vec3(.012,.004,.02),a);prm=vec4(r.x*6.28+age*(r.y-.5)*1.6,normalize(ld+1e-4),min(dot(l1c,vec3(.33))*att*.16,E==0?1.:.15));return;}
 kind=0.;
 if(id<230.){ // shed along the beam
  float ash=step(r2.w,.52);float tb=mix(TB+.04,TO+.1,r.x);float age=t-tb;float life=(.3+.7*r.y*r.y)*(1.+ash*1.5);if(age<0.||age>life)return;float k=age/life;
  vec2 o=F+D*Lb*r.z+Nn*(r.w-.5)*10.;vec2 v=D*(60.+160.*r2.x)+Nn*(r2.y-.5)*260.;float kd=3.;
  vec2 wob=(nt(vec2(id*.137,age*.35+r.x)).rg-.5)*24.*age;pos=o+v*(1.-exp(-age*kd))/kd+wob;vec2 vel=v*exp(-age*kd);
  hw=(.8+1.4*r2.z)*(1.-k*.5);ax=vel*.022+normalize(vel+1e-3)*hw;if(ash>.5){kind=3.;float sz=1.1+1.9*r2.z;float sp=id+age*(2.+6.*r.y);ax=vec2(cos(sp),sin(sp))*sz*(.45+.55*abs(sin(sp*.6+id)));hw=sz*.6;col=vec4(ashCol(age,r2.x),(1.-k*k)*.9);prm=vec4(1.,0.,0.,0.);return;}
  float tw=E==1?.8+.2*sin(rt*30.+id):1.;col=vec4(ramp(.86-.6*k),(1.-k)*tw*1.2);return;}
 if(id<520.&&E==2){ // dark: motes fall into the hole in a tightening spiral for as long as it is open
  float tb=mix(TH,TO+.1,r.x);float age=t-tb;float life=.22+.3*r.y;if(age<0.||age>life)return;float k=age/life;vec2 hc=I+D*21.;
  float an=r.z*TAU-k*3.2;float rad=(34.+70.*r.w)*pow(1.-k,1.5)+6.;pos=hc+vec2(cos(an),sin(an))*rad;float k1=k+.04;float an1=r.z*TAU-k1*3.2;
  vec2 p1=hc+vec2(cos(an1),sin(an1))*((34.+70.*r.w)*pow(max(1.-k1,0.),1.5)+6.);hw=.8+1.3*r2.z;ax=(p1-pos)*.9+normalize(p1-pos+1e-3)*hw;col=vec4(ramp(.6+.4*k),sin(k*PI)*1.6);return;}
 if(id<520.){ // sprayed off the target for as long as the beam holds
  float ash=step(r2.w,.58);float tb=mix(TH,TO+.05,r.x);float age=t-tb;float life=(.3+.9*r.y*r.y)*(1.+ash*1.2);if(age<0.||age>life)return;float k=age/life;
  float an=(r.z-.5)*4.6;vec2 dv=rot(an)*(-D);float sp=120.+520.*r.w*r.w;float kd=3.+2.*r2.x;
  vec2 wob=(nt(vec2(id*.137,age*.3+r.x)).rg-.5)*30.*age;pos=I+dv*(10.+sp*(1.-exp(-age*kd))/kd)+wob;vec2 vel=dv*sp*exp(-age*kd);
  hw=(.9+1.6*r2.z)*(1.-k*.5);ax=vel*.02+normalize(vel+1e-3)*hw;if(ash>.5){kind=3.;float sz=1.2+2.4*r2.z*r2.z;float sp=id+age*(2.+7.*r.y);ax=vec2(cos(sp),sin(sp))*sz*(.45+.55*abs(sin(sp*.6+id)));hw=sz*.6;col=vec4(ashCol(age,r2.x),(1.-k*k)*.92*fd);prm=vec4(1.,0.,0.,0.);return;}
  float tw=E==1?.8+.2*sin(rt*34.+id):.8+.2*sin(rt*50.+id);col=vec4(ramp(.92-.62*k),(1.-k*k)*tw*1.25*fd);return;}
 {if(r2.w<.4)return;float tb=r.x*(TB-.14);float life=.18+.12*r.y;float age=t-tb;if(age<0.||age>life)return;float k=age/life;
  float an=r.z*TAU;vec2 dv=vec2(cos(an),sin(an));float rad=(40.+60.*r.w)*pow(1.-k,1.6)+5.;pos=F+dv*rad;
  hw=.7+.9*r2.z;ax=dv*(6.+14.*(1.-k));col=vec4(ramp(.6+.35*k),sin(k*PI)*1.15);return;}
}
`;

const PART_VS_HEAD = `#version 300 es
precision highp float;precision highp sampler2D;
uniform sampler2D nz;uniform vec2 F,A,B,D,res,uOrg;uniform float t,rt,seed,el,uPx;
${TEXTURE_UNIFORMS}
out vec2 suv;flat out float vkind;flat out vec4 vcol;flat out vec4 vprm;
const float PI=3.14159265,TAU=6.2831853,TR=34.;
float sat(float x){return clamp(x,0.,1.);}
float seg(float x,float a,float b){return clamp((x-a)/(b-a),0.,1.);}
mat2 rot(float a){float c=cos(a),s=sin(a);return mat2(c,-s,s,c);}
float h11(float n){return fract(sin(n*127.1+seed*3.7)*43758.5453);}
vec4 h4(float n){return fract(sin(vec4(n*127.1,n*269.5,n*419.2,n*71.7)+seed*vec4(3.7,1.3,7.1,5.9))*vec4(43758.5453,22578.1459,19642.3490,31421.7731));}
vec4 nt(vec2 p){return textureLod(nz,p,0.);}
`;
const PART_VS_TAIL = `
void main(){float id=float(gl_InstanceID);vec2 c=vec2(float(gl_VertexID&1),float(gl_VertexID>>1))*2.-1.;setup();
 vec2 pos=vec2(0.),ax=vec2(0.);float hw=0.,kind=0.;vec4 col=vec4(0.),prm=vec4(0.);
 part(id,pos,ax,hw,kind,col,prm);
 if(hw<=0.||col.a<=0.){gl_Position=vec4(3.,3.,0.,1.);return;}
 vec2 n=normalize(vec2(-ax.y,ax.x)+1e-6);vec2 w=(pos+ax*c.x+n*hw*c.y)*uPx+uOrg;
 gl_Position=vec4(w.x/res.x*2.-1.,1.-w.y/res.y*2.,0.,1.);suv=c;vkind=kind;vcol=col;vprm=prm;}
`;

/**
 * The sprites' picture: 0 a glowing streak, 1 a puff of smoke lit from one
 * side, 2 a solid chunk with a hot or bright edge, 3 a flat flake, 5 a
 * painted puff in three tones, 6 a painted chunk in two, 7 a four-point
 * glint, 8 a rune, 9 a billow of smoke, and for the painted bolt one cell of
 * a painted sheet: 10 an ember flake, 11 an ice shard, 12 a mist puff, 13 an
 * ink puff, 14 a rune; 15 is a leaf or petal, for a hero style's motes.
 */
export const PART_FS = `#version 300 es
precision highp float;precision highp sampler2D;
uniform sampler2D nz;uniform float rt,el;${TEXTURE_UNIFORMS}in vec2 suv;flat in float vkind;flat in vec4 vcol;flat in vec4 vprm;out vec4 o;
float sdS(vec2 p,vec2 a,vec2 b){vec2 pa=p-a,ba=b-a;return length(pa-ba*clamp(dot(pa,ba)/dot(ba,ba),0.,1.));}
void main(){float r2=dot(suv,suv);if(r2>1.){discard;}int k=int(vkind+.5);
 if(k==0){float d=exp(-r2*4.5)*(1.-r2);o=vec4(vcol.rgb*d*vcol.a,0.);}
 else if(k==1){vec2 q=mat2(cos(vprm.x),-sin(vprm.x),sin(vprm.x),cos(vprm.x))*suv;vec4 n=texture(nz,q*.085+vprm.x*vec2(.37,.61));
  float r=sqrt(r2);float sh=1.-r+(n.r-.5)*1.25+(n.g-.5)*.5;float a=smoothstep(.12,.5,sh)*vcol.a;
  vec3 nn=normalize(vec3(suv+(n.rg-.5)*1.6,.7));float ndl=dot(nn,normalize(vec3(vprm.yz,.45)))*.5+.5;
  vec3 c=vcol.rgb*(.55+.45*n.g)+ndl*ndl*vprm.w*(el<.5?vec3(1.,.42,.12):el<1.5?vec3(.6,.85,1.):vec3(.62,.25,1.));c*=.75+.5*smoothstep(.2,.8,sh);o=vec4(c*a,a);}
 else if(k==2){vec2 q=mat2(cos(vprm.x),-sin(vprm.x),sin(vprm.x),cos(vprm.x))*suv;vec4 n=texture(nz,q*.03+vprm.x*vec2(.17,.41));
  float sh=1.-max(abs(q.x)*.9+abs(q.y)*.55,max(abs(q.x),abs(q.y)*.8))+(n.b-.35)*.7;float a=smoothstep(0.,.12,sh);
  float facet=step(.5,fract(n.b*3.+q.x*.8));vec3 c=vcol.rgb*(.5+.6*facet)+vprm.yzw*(smoothstep(.3,.0,sh)*1.4+smoothstep(.12,.02,n.a)*1.2+facet*.25);o=vec4(c*a*vcol.a,a*vcol.a);}
 else if(k==3){float d=abs(suv.x)+abs(suv.y);float a=smoothstep(1.,.9,d);o=vec4(vcol.rgb*a*vcol.a,a*vcol.a*vprm.x);}
 else if(k==5){float ca=cos(vprm.x),sa=sin(vprm.x);mat2 M=mat2(ca,-sa,sa,ca);vec2 q=M*suv;vec2 nq=q*.034+vprm.x*vec2(.37,.61);float b0=1.-texture(nz,nq).b,bl=1.-texture(nz,nq+M*vec2(-.12,-.15)*.034).b;
  float r=sqrt(r2);float sh=(.82-r)*1.4+(b0-.55)*.8-vcol.a;float aw=fwidth(sh)+.001;float a=smoothstep(0.,aw,sh);
  vec3 dk=vprm.yzw;float tone=(b0-bl)*7.+(b0-.5)*1.7;vec3 c=tone>.5?vcol.rgb:tone>-.05?mix(dk,vcol.rgb,.4):dk;c=mix(dk*.4,c,smoothstep(.0,.07,sh));o=vec4(c*a,a);}
 else if(k==6){float ca=cos(vprm.x),sa=sin(vprm.x);vec2 q=mat2(ca,-sa,sa,ca)*suv;float n=texture(nz,q*.02+vprm.x*vec2(.17,.41)).b;
  float sh=1.-max(abs(suv.x)*.95+abs(suv.y)*.6,max(abs(suv.x),abs(suv.y)*.85))+(n-.4)*.45;float aw=fwidth(sh)+.001;float a=smoothstep(0.,aw,sh);
  vec3 c=suv.y-suv.x*.4+(n-.4)<0.?vcol.rgb:vprm.yzw;c=mix(vprm.yzw*.3,c,smoothstep(.02,.13,sh));o=vec4(c*a*vcol.a,a*vcol.a);}
 else if(k==7){float d=pow(abs(suv.x),.55)+pow(abs(suv.y),.55);float a=smoothstep(1.,1.-fwidth(d)-.001,d);o=vec4(vcol.rgb*a*vcol.a,a*vcol.a);}
 else if(k==8){int b=int(vprm.x+.5);float dd=sdS(suv,vec2(0.,-.78),vec2(0.,.78));
  if((b&1)!=0)dd=min(dd,sdS(suv,vec2(0.,-.78),vec2(.5,-.3)));if((b&2)!=0)dd=min(dd,sdS(suv,vec2(.5,-.3),vec2(0.,.1)));
  if((b&4)!=0)dd=min(dd,sdS(suv,vec2(0.,.78),vec2(-.5,.3)));if((b&8)!=0)dd=min(dd,sdS(suv,vec2(-.5,-.15),vec2(.5,.4)));
  if((b&16)!=0)dd=min(dd,sdS(suv,vec2(0.,.1),vec2(.5,.62)));if((b&32)!=0)dd=min(dd,sdS(suv,vec2(-.5,-.55),vec2(0.,-.1)));
  float aw=fwidth(dd)+.001;float a=smoothstep(.13+aw,.13,dd)+.25*smoothstep(.5,.13,dd);o=vec4(vcol.rgb*a*vcol.a,min(a,1.)*vcol.a*vprm.y);}
 else if(k==9){float ca=cos(vprm.x),sa=sin(vprm.x);mat2 M=mat2(ca,-sa,sa,ca);vec2 q=M*suv;vec2 nq=q*.026+vprm.x*vec2(.37,.61);
  float b0=1.-texture(nz,nq).b,bl=1.-texture(nz,nq+M*vec2(-.1,-.16)*.026).b;float r=sqrt(r2);float sh=(.8-r)*1.3+(b0-.55)*.7-vcol.a;float a=smoothstep(0.,.1+.14*clamp(vcol.a,0.,1.),sh)*(1.-.6*smoothstep(.7,1.3,vcol.a));
  float tone=(b0-bl)*3.+(b0-.5)*1.6-(suv.x*.45+suv.y*.7)*1.1;float lit=smoothstep(-.3,.15,tone)*.45+smoothstep(.3,.7,tone)*.55;
  vec3 c=mix(vprm.yzw,vcol.rgb,lit)*(.6+.4*smoothstep(0.,.3,sh));o=vec4(c*a,a);}
 else if(k==10){vec2 cu=(suv*.5+.5);cu.y=1.-cu.y;float ci=floor(vprm.x+.5);vec2 cc=vec2(mod(ci,4.),floor(ci/4.));float v=texture(fxTex1,(cc+.06+cu*.88)/4.).r;
  float a=smoothstep(.12,.3,v)*vcol.a;vec3 c=mix(vprm.yzw,vcol.rgb,smoothstep(.35,.85,v));o=vec4(c*a,a);}
 // Dark to light by the cell's own greys; a rune only adds light.
 else if(k>=11&&k<=14){vec2 cu=suv*.5+.5;cu.y=1.-cu.y;float n=(k==11||k==14)?4.:2.;float ci=floor(vprm.x+.5);vec2 cc=vec2(mod(ci,n),floor(ci/n));vec2 uv=(cc+.03+cu*.94)/n;
  float v=k==11?texture(fxTex2,uv).g:k==12?texture(fxTex3,uv).g:k==13?texture(fxTex3,uv).b:texture(fxTex4,uv).b;
  float a=smoothstep(.08,.22,v)*vcol.a;vec3 c=mix(vprm.yzw,vcol.rgb,smoothstep(.3,.85,v));
  if(k==14){a=smoothstep(.2,.45,v)*vcol.a;c=vcol.rgb*(.7+.5*v);o=vec4(c*a,0.);}else o=vec4(c*a,a);}
 // A leaf or petal, two-toned along its vein.
 else if(k==15){vec2 q=suv;float w=(1.-q.x*q.x)*.62*(1.+.25*q.x);float e=abs(q.y+.18*q.x*q.x*(vprm.x-.5))-w;float aw=fwidth(e)+.001;float a=smoothstep(aw,-aw,e);
  float vein=smoothstep(.07,.0,abs(q.y))*step(-.85,q.x);vec3 c=mix(vprm.yzw,vcol.rgb,smoothstep(-.1,.5,q.y+q.x*.3))*(1.-.4*vein);o=vec4(c*a*vcol.a,a*vcol.a);}
 else{float d=exp(-r2*3.)*(1.-r2);o=vec4(vcol.rgb*d*vcol.a,0.);}
 // Over a map, light that adds must also cover, or the finish clips it to nothing.
 o.a=max(o.a,min(max(o.r,max(o.g,o.b)),1.));
}
`;

/** Where a hole is marked (alpha above 1), take its colour out before the bloom is measured. */
export const VOID_CUT = 'uniform sampler2D s;void main(){vec4 c=texture(s,uv);float v=clamp(c.a-1.,0.,1.);o=vec4(c.rgb*(1.-v),c.a);}';
/** Then take back the glow the bloom is about to lay over the hole, so it stays black beside its bright rim. */
export const VOID_FIX = 'uniform sampler2D s,b;uniform float bloom;void main(){vec4 c=texture(s,uv);float v=clamp(c.a-1.,0.,1.);o=vec4(c.rgb-texture(b,uv).rgb*bloom*.55*v,min(c.a,1.));}';

const PIECES = {
  comet: { common: COMET_COMMON, scene: GRIM + COMET_SCENE.replace('/*ICE*/', ICE).replace('/*ARC*/', COMET_FROST_DARK), part: COMET_PART, count: 560 },
  lance: { common: LANCE_COMMON, scene: GRIM + ICE + LANCE_SCENE, part: LANCE_PART, count: 620, voidFix: true },
  painted: { common: paintedCommon(0), scene: PAINTED_SCENE, part: PAINTED_PART, count: 520, textures: PAINTED_TEXTURES },
  'painted-comet': { common: paintedCommon(1), scene: PAINTED_SCENE, part: PAINTED_PART, count: 520, textures: PAINTED_TEXTURES },
  blast: { ...AREA_PIECES.blast, scene: GRIM + ICE + AREA_PIECES.blast.scene },
  spray: { ...AREA_PIECES.spray, scene: GRIM + ICE + AREA_PIECES.spray.scene },
  ...Object.fromEntries(Object.entries(lightningPieces(DUST_LIB)).map(([k, v]) => [k, { ...v, scene: GRIM + v.scene }])),
};

// A blow's sprites shake with its picture.
const BLOW_PART_VS_TAIL = PART_VS_TAIL.replace('n*hw*c.y)*uPx', 'n*hw*c.y+shk)*uPx');

/** The prefix a weapon blow's look carries here, so `blow-claw` never meets a spell's name. */
export const BLOW_PREFIX = 'blow-';

/** The prefix a level 1 look's program carries here, so `level1-mend` never meets a spell's name. */
export const LEVEL1_PREFIX = 'level1-';

/**
 * The shaders for one program: a strike spell (strikeProgram names it), or a
 * weapon blow as `blow-<name>`.
 * @param {string} look  'comet', 'lance', 'painted', 'painted-comet', 'blast', 'spray', 'comet-lightning', 'lance-lightning', `blow-` and one of BLOWS, or `level1-` and one of LEVEL1_LOOKS
 * @param {string} NOISE  the engine's shared noise functions (FX.NOISE)
 * @returns {{scene: string, partVS: string, partFS: string, count: number, textures: Array<string|{name: string, clamp: boolean}>, voidFix: boolean}}
 *   `textures` is the recipe's picture parts, for fxTex0..5; `voidFix` whether its dark marks a hole that must stay black
 */
export function strikeShaders(look, NOISE) {
  if (typeof look === 'string' && look.startsWith(BLOW_PREFIX)) {
    const name = look.slice(BLOW_PREFIX.length);
    const b = Object.hasOwn(BLOW_PIECES, name) ? BLOW_PIECES[name] : null;
    if (!b) throw new Error(`no blow ${name}`);
    return { scene: NOISE + HEAD + b.common + b.scene + BLOW_TAIL, partVS: PART_VS_HEAD + b.common + b.part + BLOW_PART_VS_TAIL, partFS: PART_FS, count: b.count, textures: b.textures, voidFix: false };
  }
  if (typeof look === 'string' && look.startsWith(LEVEL1_PREFIX)) {
    const name = look.slice(LEVEL1_PREFIX.length);
    const l = Object.hasOwn(LEVEL1_PIECES, name) ? LEVEL1_PIECES[name] : null;
    if (!l) throw new Error(`no level 1 look ${name}`);
    return { scene: NOISE + HEAD + l.common + l.scene + LEVEL1_TAIL, partVS: PART_VS_HEAD + l.common + l.part + BLOW_PART_VS_TAIL, partFS: PART_FS, count: l.count, textures: LEVEL1_TEXTURES, voidFix: false };
  }
  const p = Object.hasOwn(PIECES, look) ? PIECES[look] : null;
  if (!p) throw new Error(`no strike look ${look}`);
  return {
    scene: NOISE + HEAD + p.common + p.scene + TAIL,
    partVS: PART_VS_HEAD + p.common + ASH + p.part + PART_VS_TAIL,
    partFS: PART_FS,
    count: p.count,
    textures: p.textures ?? [],
    voidFix: !!p.voidFix,
  };
}
