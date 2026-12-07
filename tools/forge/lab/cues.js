// cues.js: "when this happens, play that". Two tokens on a map. A heal, a
// hit, a critical hit and a miss are each a rule that picks a score, and each
// score is a short list of notes: gather, strike, hold the frame an instant,
// shake, sound, a number. The drawing below only shows what the notes say.
(function (root) {
  'use strict';
  var RULES = [
    { when: 'heal', play: 'mend', say: 'When a hero is healed, play Mend.' },
    { when: 'damage', if: { crit: true }, play: 'smite', say: 'When a hit is critical, play Smite, and hold the frame as it lands.' },
    { when: 'damage', play: 'strike', say: 'When a hit lands, play Strike.' },
    { when: 'miss', play: 'whiff', say: 'When an attack misses, play Whiff, and the target steps aside.' }
  ];
  var SCORES = {
    mend: [{ at: 0, for: .45, do: 'gather', tint: [.25, 1, .5] }, { at: 0, do: 'sound', name: 'gather', k: .5 }, { at: .45, for: 2.7, do: 'seal' }, { at: .45, do: 'sound', name: 'mend' },
      { at: .5, do: 'number', on: 'A', say: '+{n}', tint: '#7dffb0' }],
    strike: [{ at: 0, for: .3, do: 'lunge' }, { at: .12, for: .34, do: 'slash' }, { at: .12, do: 'kick', amount: .5 }, { at: .12, do: 'shake', amount: .35 },
      { at: .12, do: 'sound', name: 'hit', k: .6 }, { at: .12, do: 'hold', for: .045 }, { at: .16, do: 'number', on: 'B', say: '−{n}', tint: '#ffd9c2' }],
    smite: [{ at: 0, for: .42, do: 'gather', tint: [1, .78, .3] }, { at: 0, do: 'sound', name: 'gather' }, { at: .42, for: .42, do: 'beam' }, { at: .5, for: 1.4, do: 'burst' },
      { at: .5, do: 'hold', for: .11 }, { at: .5, do: 'flash', amount: 1 }, { at: .5, do: 'kick', amount: 1 }, { at: .5, do: 'shake', amount: 1 }, { at: .5, do: 'sound', name: 'crit' },
      { at: .56, do: 'number', on: 'B', say: '−{n}', tint: '#ffe08a', big: true }],
    whiff: [{ at: 0, for: .3, do: 'lunge' }, { at: .06, do: 'dodge' }, { at: .12, for: .34, do: 'slash', off: 1 }, { at: .12, do: 'sound', name: 'whoosh' },
      { at: .22, do: 'number', on: 'B', say: 'Miss', tint: '#b9b4a8' }]
  };

  var STAGE = FX.NOISE + [
    'uniform float t,gather,seal,burst,flash,hurt,lift;uniform vec2 res,A,B,shake,beam,slash;uniform vec3 gcol;',
    'const float R=.085;const float PI=3.14159265;',
    'float line(float d,float w){float aa=1.5/res.y;return smoothstep(w+aa,w-aa,abs(d))+.35*exp(-abs(d)*90.);}',
    'float poly(vec2 p,float n,float rad,float rot){float a=atan(p.y,p.x)+rot,s=2.*PI/n;return cos(floor(.5+a/s)*s-a)*length(p)-rad;}',
    'vec3 token(vec3 col,vec2 q,vec3 face,vec3 glow,float st){float td=length(q)-R;float tm=smoothstep(.002,-.002,td);float rim=smoothstep(.012,.008,abs(td+.008));',
    ' vec3 f=mix(face,face*.4,smoothstep(0.,R,length(q-vec2(-.025,.03))));f=mix(f,vec3(.55,.42,.2),rim);f*=.9+.1*st;',
    ' vec3 tok=f*(1.+glow*2.2)+glow*smoothstep(-.03,0.,td)*.45;col*=1.-smoothstep(.028,0.,td)*(1.-tm)*.5;return mix(col,tok,tm);}',
    'void main(){float asp=res.x/res.y;vec2 p=(uv-.5)*vec2(asp,1.)-shake;',
    ' float st=fbm(p*7.)*.5+.5;vec3 ground=mix(vec3(.016,.018,.022),vec3(.05,.052,.05),st);ground*=.75+.25*smoothstep(-.1,.3,fbm(p*23.+3.));',
    ' vec2 gq=abs(fract(p/.18+.5)-.5);ground*=(1.-.35*smoothstep(.014,.0,min(gq.x,gq.y)))*.75;',
    ' vec3 em=vec3(0.),gl=vec3(0.);float scorch=0.;vec3 green=vec3(.22,1.,.5),gold=vec3(1.,.86,.45);',
    // Gather: a ring closes on the one acting, with light drawn in along it.
    ' if(gather>=0.){vec2 q=p-A;float r=length(q),a=atan(q.y,q.x),k=gather;float rin=mix(3.3*R,1.3*R,k*k*(3.-2.*k));',
    '  float g=line(r-rin,.0013)*k+pow(.5+.5*sin(a*7.+k*9.-r*46.),8.)*smoothstep(rin,1.15*R,r)*smoothstep(R,1.3*R,r)*k*.6;em+=gcol*g;gl+=gcol*exp(-r*r/(R*R*9.))*k*.3;}',
    // Seal: the mark a healing leaves, which burns out along a grain.
    ' if(seal>=0.){vec2 q=p-A;float r=length(q),a=atan(q.y,q.x);float gone=smoothstep(1.5,2.6,seal),fl=exp(-seal*9.),L=0.;',
    '  L+=fl*exp(-r*r/(R*R*4.))*3.5;float rs=1.3*R+(1.-exp(-seal*2.6))*.36;L+=exp(-pow((r-rs)/(.01+seal*.03),2.))*exp(-seal*2.4)*1.5;',
    '  float rot=t*.25,s=line(r-1.32*R,.0016)+line(r-1.62*R,.0011)+line(poly(q,3.,.66*R,rot),.0011)*step(r,1.32*R)+line(poly(q,3.,.66*R,rot+PI),.0011)*step(r,1.32*R);',
    '  float tk=abs(fract((a+rot*.6)*30./(2.*PI))-.5);s+=smoothstep(.09,.05,tk)*step(1.62*R,r)*step(r,1.72*R)*.9;',
    '  float gr=fbm(q*11.)*.4+.5;float keep=smoothstep(gone-.12,gone+.02,gr);float burn=smoothstep(gone-.12,gone,gr)*(1.-smoothstep(gone,gone+.06,gr));',
    '  float born=smoothstep(0.,.25,seal);L+=s*born*keep*1.25+s*burn*gone*3.;',
    '  vec2 w=q*6.+vec2(fbm3(q*5.+t*.15),fbm3(q*5.+7.-t*.12))*1.6;L+=pow(smoothstep(-.05,.6,fbm(w)),2.)*smoothstep(1.34*R,1.1*R,r)*born*(1.-gone)*.5;',
    '  em+=mix(green,gold,clamp(L*.35+fl,0.,1.))*L*.8;gl+=mix(green,gold,.25)*(exp(-r*r/(R*R*11.))*(born*(1.-gone)*.8+fl*3.)+L*.25);}',
    // Beam: a jagged line of light from one token to the other, its head racing ahead.
    ' if(beam.y>0.){vec2 ab=B-A;float len=length(ab);vec2 d=ab/len,n=vec2(-d.y,d.x);float s=dot(p-A,d),u=s/len,off=dot(p-A,n);',
    '  float jag=(fbm3(vec2(s*14.,t*30.))*.024+gnoise(vec2(s*60.,t*50.))*.003)*smoothstep(0.,.15,u)*smoothstep(1.,.85,u);',
    '  float sc=clamp(s,0.,beam.x*len);float dd=length(p-A-d*sc-n*jag*step(abs(s-sc),.0001));em+=(vec3(1.,.96,.85)*min(.0026/(dd+.0012),6.)+gcol*exp(-dd*dd/.0011)*1.3)*beam.y;gl+=gcol*exp(-dd*dd/.02)*beam.y*.2;}',
    // Burst: a flash, a ring thrown outward, streaks, and a scorch left behind.
    ' if(burst>=0.){vec2 q=p-B;float r=length(q),a=atan(q.y,q.x);em+=vec3(1.,.9,.7)*exp(-burst*8.)*exp(-r*r/(R*R*3.))*2.6;',
    '  float rs=R+(1.-exp(-burst*3.2))*.5;em+=gcol*exp(-pow((r-rs)/(.01+burst*.035),2.))*exp(-burst*2.6)*2.2;',
    '  float sa=abs(fract(a/6.2832*44.+.5)-.5),h=hash12(vec2(floor(a/6.2832*44.+.5),3.));float head=R+(1.-exp(-burst*(3.+4.*h)))*(.22+.4*h);',
    '  em+=mix(gcol,vec3(1.),.5)*smoothstep(.07,.0,sa*r/R)*smoothstep(head,head-.008,r)*smoothstep(head-.1-.12*h,head-.01,r)*exp(-burst*(2.2+2.*h))*2.4*step(.45,h);',
    '  scorch=smoothstep(R*2.7,R*.7,r+fbm3(q*30.)*.03)*smoothstep(0.,.15,burst)*(1.-smoothstep(.9,1.4,burst))*.6;gl+=gcol*exp(-r*r/(R*R*10.))*exp(-burst*3.)*.7;}',
    // Slash: one bright arc drawn across the target, thick at the head, gone in a moment.
    ' if(slash.x>=0.){vec2 q=p-B-vec2(0.,slash.y*.19);float r=length(q),a=atan(q.y,q.x);float a0=mix(2.7,-.7,clamp(slash.x/.13,0.,1.));',
    '  float da=mod(a-a0+PI,2.*PI)-PI;float tr=smoothstep(-.04,.08,da)*smoothstep(1.9,.1,da);float w=.014*tr;',
    '  em+=vec3(.9,.95,1.)*smoothstep(w+.003,w*.25,abs(r-1.4*R-.02*sin(a*1.3)))*tr*3.2*exp(-max(slash.x-.13,0.)*13.);}',
    ' vec3 col=ground*(1.-scorch)*(1.+gl*7.)+em;',
    ' col=token(col,p-A,vec3(.14,.2,.32),gl*.8+gcol*lift,st);',
    ' col=token(col,p-B,vec3(.3,.12,.1),gl*.5+vec3(1.,.5,.4)*hurt*1.6,st);',
    ' col+=vec3(1.,.85,.6)*flash*.05;o=vec4(col,1.);}'
  ].join('\n');

  var CSS = '.fx-num{position:absolute;transform:translate(-50%,-50%);font:700 clamp(18px,3.2vw,34px)/1 Georgia,serif;pointer-events:none;text-shadow:0 2px 10px rgba(0,0,0,.8);animation:fx-num 1.1s cubic-bezier(.2,.9,.3,1) forwards}' +
    '.fx-num.big{font-size:clamp(26px,5vw,54px)}@keyframes fx-num{0%{opacity:0;transform:translate(-50%,-20%) scale(.6)}15%{opacity:1;transform:translate(-50%,-80%) scale(1.15)}30%{transform:translate(-50%,-95%) scale(1)}100%{opacity:0;transform:translate(-50%,-190%) scale(1)}}' +
    '@media (prefers-reduced-motion:reduce){.fx-num{animation-duration:.01s}}';

  function CueStage(fx, w, h, o) {
    o = o || {}; var self = this;
    this.fx = fx; this.hdr = fx.target(w, h); this.pr = fx.prog(STAGE); this.asp = w / h;
    this.sound = o.sound || null; this.stage = o.stage || null; this.onRule = o.onRule || null;
    this.player = new FXPlayer(); this.cues = new FXCues(RULES); this.scores = {};
    Object.keys(SCORES).forEach(function (k) { self.scores[k] = new FXScore(SCORES[k]); });
    this.flash = 0; this.shake = 0; this.kick = null; this.dodge = null; this.hurt = 0; this.tint = [1, .8, .4];
    this.auto = ['heal', 'hit', 'crit', 'miss']; this.autoAt = 0.6; this.autoN = 0; this.quiet = -99; this.now = 0;
    this.player.fire = function (n, run) { self._once(n, run); };
    if (this.stage && !document.getElementById('fx-num-css')) { var s = document.createElement('style'); s.id = 'fx-num-css'; s.textContent = CSS; document.head.appendChild(s); }
  }
  CueStage.EVENTS = { heal: { type: 'heal', amount: 8 }, hit: { type: 'damage', amount: 7 }, crit: { type: 'damage', crit: true, amount: 19 }, miss: { type: 'miss' } };
  // Something happened in the game: find the rule for it and play its score.
  CueStage.prototype.happen = function (event, byHand) {
    var r = this.cues.match(event); if (!r) return null;
    if (byHand) this.quiet = this.now;
    this.player.play(this.scores[r.play], event);
    if (this.onRule) this.onRule(r);
    return r;
  };
  CueStage.prototype._once = function (n, run) {
    if (n.do === 'flash') this.flash = n.amount;
    else if (n.do === 'shake') this.shake = Math.max(this.shake, n.amount * .016);
    else if (n.do === 'kick') { this.kick = { at: this.now, amount: n.amount }; this.hurt = n.amount; }
    else if (n.do === 'dodge') this.dodge = { at: this.now };
    else if (n.do === 'sound') { if (this.sound) this.sound.play(n.name, n.k); }
    else if (n.do === 'number' && this.stage) {
      var el = document.createElement('div'), at = n.on === 'A' ? this.A : this.B;
      el.className = 'fx-num' + (n.big ? ' big' : ''); el.textContent = n.say.replace('{n}', run.about.amount); el.style.color = n.tint;
      el.style.left = ((at[0] / this.asp + .5) * 100) + '%'; el.style.top = ((.5 - at[1] - .11) * 100) + '%';
      this.stage.appendChild(el); setTimeout(function () { el.remove(); }, 1300);
    }
  };
  CueStage.prototype.frame = function (t, dt) {
    dt = Math.min(dt || 1 / 60, .05); this.now = t;
    if (t >= this.autoAt && t - this.quiet > 8) { this.happen(CueStage.EVENTS[this.auto[this.autoN++ % 4]]); this.autoAt = t + 3.4; }
    var now = this.player.step(dt), u = { gather: -1, seal: -1, burst: -1, beam: [0, 0], slash: [-1, 0] }, lunge = 0, lift = 0, self = this;
    now.forEach(function (x) {
      var d = x.note.do;
      if (d === 'gather') { u.gather = x.k; self.tint = x.note.tint; lift = Math.max(lift, x.k * .5); }
      else if (d === 'seal') { u.seal = x.age; self.tint = [.25, 1, .5]; lift = Math.max(lift, (1 - x.k) * .8); }
      else if (d === 'beam') u.beam = [Math.min(1, x.age / .09), 1 - Math.max(0, (x.age - .16) / (x.note.for - .16))];
      else if (d === 'burst') u.burst = x.age;
      else if (d === 'slash') u.slash = [x.age, x.note.off || 0];
      else if (d === 'lunge') lunge = Math.sin(x.k * Math.PI) * .07;
    });
    // What the notes started and the world carries on: a knock back that
    // springs home, a step aside, a shake and a flash that die away.
    var kx = 0, ky = 0;
    if (this.kick) { var a = t - this.kick.at; kx = this.kick.amount * .075 * Math.exp(-a * 5.5) * Math.cos(a * 15); if (a > 1.2) this.kick = null; }
    if (this.dodge) { var b = t - this.dodge.at; ky = .11 * Math.sin(Math.min(1, b / .55) * Math.PI); if (b > .55) this.dodge = null; }
    if (!this.player.held) { this.flash *= Math.exp(-dt * 12); this.hurt *= Math.exp(-dt * 5); }
    this.shake *= Math.exp(-dt * 9);
    this.A = [-.36 + lunge, -.02]; this.B = [.36 + kx, -.02 + ky];
    this.fx.draw(this.pr, this.hdr, { t: t, res: [this.hdr.w, this.hdr.h], A: this.A, B: this.B, gcol: this.tint, gather: u.gather, seal: u.seal, burst: u.burst, beam: u.beam, slash: u.slash,
      flash: this.flash, hurt: this.hurt, lift: lift, shake: [this.shake * Math.sin(t * 97), this.shake * Math.cos(t * 113)] });
    this.fx.finish(this.hdr, { t: t, bloom: 0.08, vig: 0.45 });
  };
  CueStage.RULES = RULES;
  root.CueStage = CueStage;
})(window);
