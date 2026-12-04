/* Stage extensions for Chronicle's ItemLookFX.Stage. No network or audio capture. */
const TAU = Math.PI * 2;
const clamp = (number) => Math.max(0, Math.min(1, number));
const lerp = (a, b, t) => a + (b - a) * t;
const ease = (x) => 1 - (1 - x) ** 3;

function line(g, points, colour, width = 3) {
  g.beginPath();
  points.forEach(([x, y], i) => i ? g.lineTo(x, y) : g.moveTo(x, y));
  g.strokeStyle = colour;
  g.lineWidth = width;
  g.lineJoin = 'round';
  g.lineCap = 'round';
  g.stroke();
}
function ellipse(g, x, y, rx, ry, colour, width = 2, alpha = 1) {
  g.save();
  g.globalAlpha *= alpha;
  g.beginPath();
  g.ellipse(x, y, Math.max(.3, rx), Math.max(.3, ry), 0, 0, TAU);
  g.strokeStyle = colour;
  g.lineWidth = width;
  g.stroke();
  g.restore();
}
function polygon(g, points, fill, stroke, alpha = 1) {
  g.save();
  g.globalAlpha *= alpha;
  g.beginPath();
  points.forEach(([x, y], i) => i ? g.lineTo(x, y) : g.moveTo(x, y));
  g.closePath();
  g.fillStyle = fill;
  g.strokeStyle = stroke;
  g.lineWidth = 1.7;
  g.fill();
  g.stroke();
  g.restore();
}
function dot(g, x, y, radius, colour, alpha = 1) {
  g.save();
  g.globalAlpha *= alpha;
  g.beginPath();
  g.arc(x, y, radius, 0, TAU);
  g.fillStyle = colour;
  g.fill();
  g.restore();
}
function glow(g, x, y, radius, start) {
  const light = g.createRadialGradient(x, y, 0, x, y, radius);
  light.addColorStop(0, start);
  light.addColorStop(1, '#ffffff00');
  g.fillStyle = light;
  g.fillRect(x - radius, y - radius, radius * 2, radius * 2);
}

function lantern(g, fx) {
  if (fx.idle) return glow(g, 274, 287, 62, '#ffc95636');
  const x = lerp(275, fx.x, ease(fx.t));
  g.globalAlpha = .34 + .66 * fx.fade;
  glow(g, x, fx.y, 88 + fx.t * 34, '#ffcf7d81');
  ellipse(g, x, fx.y, 28 + 34 * fx.t, 19 + 18 * fx.t, '#ffdc96', 2, .55);
  dot(g, x + 16, fx.y - 13, 2.9, '#fff1cc');
}
function stitches(g, fx) {
  if (fx.idle) return dot(g, 294, 324, 4, '#ffe8a2', .72);
  if (fx.made) {
    ellipse(g, fx.x, fx.y, 60 + 46 * fx.t, 23 + 13 * fx.t, '#efaa59', 3, fx.fade);
    for (let i = 0; i < 6; i++) {
      const angle = i * TAU / 6 + fx.t;
      dot(g, fx.x + 84 * Math.cos(angle), fx.y + 26 * Math.sin(angle), 2.7, '#ffe8ae', fx.fade);
    }
    return;
  }
  const point = lerp(302, 686, ease(clamp(fx.t * 2.15)));
  g.setLineDash([8, 8]);
  line(g, [[302,328], [point,lerp(328,fx.y+32,clamp(fx.t*2.15))]], '#efb96a', 2.3);
  g.setLineDash([]);
  for (let i = 0; i < 3; i++) {
    const reveal = clamp((fx.t - .38 - .13 * i) * 11);
    if (!reveal) continue;
    const x = fx.x - 42 + i * 31;
    line(g, [[x,fx.y+32], [x+14*reveal, fx.y+12]], '#ffe3a0', 4.8);
  }
}
function stone(g, fx) {
  if (fx.idle) return line(g, [[246,333],[267,330],[272,337],[292,331]], '#b6a288', 2);
  const gap = 20 * (1 - ease(fx.t)) + 1;
  const { x, y } = fx;
  polygon(g, [[x-72-gap,y+36],[x-65-gap,y-6],[x-gap,y-14],[x-7-gap,y+9],[x-gap,y+36]], '#778478', '#bca88a');
  polygon(g, [[x+gap,y-14],[x+61+gap,y-7],[x+72+gap,y+36],[x+gap,y+36],[x-7+gap,y+9]], '#68776e', '#bca88a');
  for (let i=0;i<7;i++) dot(g,x-66+i*22,y+fx.t*i*2+41,1.8,'#d0bca0',fx.fade*.76);
}
function echo(g, fx) {
  if (fx.idle) return ellipse(g,273,279,38,26,'#c5e1f0',2,.58);
  for (let i=0;i<3;i++) {
    const p=clamp(fx.t-i*.15);
    const x=fx.made?fx.x:lerp(275,fx.x,ease(p));
    const radius=fx.made?90-52*p:18+55*p;
    ellipse(g,x,fx.y,radius,radius*.59,'#d5ebef',3.1,(.8-i*.15)*fx.fade);
  }
}
function ink(g, fx) {
  if (fx.idle) return dot(g,268,286,5,'#799de9',.75);
  const {x,y}=fx;
  g.globalAlpha *= .35 + .65 * fx.fade;
  g.beginPath(); g.moveTo(x-111+fx.t*35,y+50);
  g.bezierCurveTo(x-65,y-54,x+98,y-99,x+66,y-19);
  g.bezierCurveTo(x+60,y+49,x-38,y+48,x-27,y-6);
  g.strokeStyle='#6283b7'; g.lineWidth=8+8*fx.t; g.stroke();
  if(fx.t>.38) {
    ellipse(g,x+10,y-9,19,24,'#d0e3ff',2.6,.85);
    line(g,[[x+8,y-22],[x+1,y-6],[x+12,y-6],[x+12,y+5],[x+20,y+5]],'#d0e3ff',2.7);
  }
}
function paper(g, fx) {
  if (fx.idle) return line(g,[[248,321],[276,313],[300,324]],'#d7c49b',2);
  const {x,y}=fx;
  const h=45+68*ease(fx.t);
  const base=y+54;
  for(const [i,fill] of ['#b7ac85','#d9c99a','#efe0b1'].entries()) {
    const x0=x-96+i*64;
    polygon(g,[[x0,base],[x0+13,base-h-i*3],[x0+72,base-h-12],[x0+64,base]],fill,'#f3e4bb',.52+.42*fx.fade);
  }
}
function dust(g, fx) {
  if(fx.idle) return ellipse(g,269,349,39,5,'#d5bb87',1.8,.60);
  const {x,y}=fx;
  const front=22+100*ease(fx.t);
  ellipse(g,x,y+58,front,front*.22,'#cfb78b',3.3,fx.fade*.85);
  for(let i=0;i<10;i++) dot(g,x-front+i*front*.22,y+57-Math.sin(i)*10,2,'#dbc99e',fx.fade*.56);
  if(fx.t>.30) line(g,[[x-55,y+49],[x+53,y+49],[x+32,y+34],[x+53,y+49],[x+31,y+64]],'#fff0c1',4.2);
}
function vine(g, fx) {
  const baseY=fx.y+(fx.idle?38:61);
  const heights=fx.idle?18:30+88*ease(fx.t);
  for(const direction of [-1,1]) {
    const x=fx.x+direction*(fx.idle?34:66);
    g.beginPath();
    g.moveTo(x,baseY);
    g.bezierCurveTo(x+direction*24,baseY-heights*.23,x+direction*11,baseY-heights*.9,x-direction*28,baseY-heights);
    g.strokeStyle='#a6d990'; g.lineWidth=4; g.stroke();
    polygon(g,[[x-direction*28,baseY-heights],[x-direction*47,baseY-heights-12],[x-direction*36,baseY-heights+10]],'#77b779','#aadb9c');
  }
}
function mirror(g, fx) {
  const image=fx.stage.thing?.img;
  if(!image?.naturalWidth) return;
  const width=fx.idle?86:109;
  const ratio=image.naturalHeight/image.naturalWidth;
  const count=fx.made?2:1;
  for(let i=0;i<count;i++) {
    const dx=(i?-1:1)*(fx.idle?13:19+87*Math.sin(fx.t*Math.PI));
    g.save();
    g.globalAlpha*=fx.idle?.24:.28+.35*fx.fade;
    g.filter='sepia(.2) hue-rotate(175deg) saturate(.8)';
    g.drawImage(image,fx.x+dx-width/2,fx.y-56,width,width*ratio);
    g.restore();
    ellipse(g,fx.x+dx,fx.y-11,45,51,'#c4b7e9',1.5,fx.idle?.2:fx.fade*.68);
  }
}
function ember(g, fx) {
  if(fx.idle) {
    glow(g,270,310,55,'#ff875042');
    return dot(g,270,310,3.5,'#ffad69',.72);
  }
  const {x,y}=fx;
  for(let i=0;i<3;i++) {
    const p=clamp(fx.t*(1.28+.4*i));
    const dx=(i-1)*54*p;
    dot(g,x+dx,y-(35+i*15)*p,5-i*.9,'#ffc182',1-p);
  }
  glow(g,x,y+24,53-27*fx.t,'#ff8f557d');
  dot(g,x,y+24,4.3,'#ffba79');
}

const make = (name, item, paint, idle, colour, second, motif, light=.65, amount=.25) => ({
  name, item, paint, idle,
  preset: { name, color: colour, color2: second, motif, light, amount, flicker:.1, sound:'none' }
});

export const itemEffects = {
  'lantern-breath': make('Lantern Breath','borrowed-match',lantern,[270,286],'#ffb967','#ffe7ad','motes',.78),
  'thread-stitch': make('Thread Stitch','hushspool',stitches,[270,285],'#dfa45a','#ffe5a2','glints',.51),
  'stone-settling': make('Stone Settling','stonebloom-wedge',stone,[270,312],'#b4a083','#dec8a0','grit',.49),
  'borrowed-echo': make('Borrowed Echo','hushspool',echo,[270,279],'#92bac9','#e6f8fd','glints',.45),
  'underwater-ink': make('Underwater Ink','rainwright-s-cup',ink,[270,286],'#667faf','#c1d6fe','wisps',.48),
  'paper-shelter': make('Paper Shelter','waystone-chalk',paper,[270,290],'#cdb98a','#ffe6b8','motes',.52),
  'dust-compass': make('Dust Compass','sundial-shunt',dust,[270,285],'#c7a76a','#efdb9e','grit',.56),
  'vine-cradle': make('Vine Cradle','stonebloom-wedge',vine,[270,285],'#83bb6a','#d5edc0','leaves',.54),
  'mirror-slip': make('Mirror Slip','threshold-mirror',mirror,[270,281],'#a69fba','#d9cfff','glints',.42),
  'last-ember': make('Last Ember','crowstep-counterweight',ember,[270,307],'#d46b42','#ffd29e','embers',.44,.17)
};

/* Returns a disposer. The preceding onTick callback survives both attach and detach. */
export function attachItemEffect(stage, key, thing, options = {}) {
  const effect = itemEffects[key];
  if (!effect) throw new RangeError('Unknown item effect: ' + key);
  const preceding = stage.onTick;
  const reduced = options.reducedMotion ?? (() =>
    globalThis.matchMedia?.('(prefers-reduced-motion: reduce)').matches ?? false);
  stage.set(thing, effect.preset);
  const render = (current) => {
    preceding?.(current);
    const g=current.g;
    if(!g || !current.scale) return;
    const mode=current.mode;
    const idle=mode==='idle';
    const made=mode==='made';
    const target=mode==='use' ? current.targetPos() : current.anchor();
    const phase=idle ? 0 : reduced() ? .80 : clamp(current.mt / 1.25);
    const [x,y]=idle?effect.idle:[target.x,target.y-61];
    g.save();
    g.setTransform(current.scale,0,0,current.scale,0,0);
    g.globalAlpha=1;
    effect.paint(g,{stage:current,x,y,t:phase,fade:1-phase*.78,idle,made});
    g.restore();
  };
  stage.onTick=render;
  return () => { if(stage.onTick===render) stage.onTick=preceding; };
}
