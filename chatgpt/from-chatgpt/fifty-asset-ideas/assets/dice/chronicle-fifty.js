/* Install as static/js/dice/sets/chronicle-fifty.js. See the accompanying README. */
import { mix, mulberry, paintNumeral, polyPath, registerSet, strokeW } from '../engine.js';

const colours = (rows) => rows.map(([key,name,ground,ink,trim,light]) => ({
  key,name,ground,ink,trim,light,
  note: name + ' with ' + (light ? 'dark' : 'light') + ' numerals and a ' + (light ? 'dark' : 'metallic') + ' edge.',
  base: { grad: [ground,mix(ground,light?'#665c50':'#11191d',.36)], rough:.48, coat:.28 },
  burn: light?'#d59863':'#e9d4a6',
  pop: light?'#edd19b':'#ffedd0'
}));
const set = (key,name,note,pattern,rows,bev=.075,rough=.47) => ({
  key,name,note,pattern,bev,rough,colours:colours(rows)
});

export const workshopDice = [
  set('contour-slate','Contour Slate','Low, continuous relief on slate with an inset numeral.','contour',[
    ['ridge','Ridge','#364a50','#f2e5c8','#758a89',false],
    ['basin','Basin','#273c35','#d4eadf','#5c866f',false],
    ['plateau','Plateau','#c9bfad','#292f3a','#6a7067',true]
  ]),
  set('sealed-letter','Sealed Letter','Folded paper, a pressed wax corner and an upright stamp.','paper',[
    ['posthouse','Posthouse','#dbceae','#592b38','#9a514d',true],
    ['night-courier','Night Courier','#283747','#f2ecd6','#a46962',false],
    ['festival-post','Festival Post','#963d35','#fff0ca','#d8a060',false]
  ],.085),
  set('quarry-echo','Quarry Echo','Rough stone, a grazing mica glint and a filled numeral.','mica',[
    ['iron-vein','Iron Vein','#3f3d3a','#f5e4cc','#aa9273',false],
    ['green-schist','Green Schist','#3a554d','#eaf2da','#86a99a',false],
    ['red-quarry','Red Quarry','#623d3a','#f5d8b2','#b67964',false]
  ],.075,.69),
  set('threadbound','Threadbound','Dyed linen with large embroidered strokes set inside a double seam.','thread',[
    ['tailors-green','Tailor’s Green','#405239','#faeccb','#9caa74',false],
    ['indigo-thread','Indigo Thread','#30405b','#f1d59c','#8591af',false],
    ['field-linen','Field Linen','#cdbf9d','#273748','#866955',true]
  ],.09,.71),
  set('wind-tower-brass','Wind Tower Brass','Satin instrument plates with an enamel number and an index notch.','index',[
    ['soot-dial','Soot Dial','#b48a45','#251c1a','#715439',true],
    ['observatory-blue','Observatory Blue','#294d66','#f0d8a3','#ad8d50',false],
    ['silver-dial','Silver Dial','#bbc7c6','#203b3d','#597c80',true]
  ],.062,.38),
  set('rain-barrel-glaze','Rain Barrel Glaze','Fired clay with a clean glaze band that crosses the bevel.','glaze',[
    ['moss-slip','Moss Slip','#3a6a56','#f5ead3','#8bb697',false],
    ['river-slip','River Slip','#2a596f','#edf8f5','#7caec3',false],
    ['red-clay','Red Clay','#c5836b','#3b2432','#865951',true]
  ],.102,.4),
  set('frosted-window','Frosted Window','Mist at the rim with one clear, high-contrast patch.','frost',[
    ['winter-green','Winter Green','#a7c9c2','#173d39','#5a877d',true],
    ['lavender-ice','Lavender Ice','#b8b2c7','#302442','#786d9c',true],
    ['lantern-frost','Lantern Frost','#33525f','#f4d8a0','#8db5c1',false]
  ],.087,.32),
  set('ash-ring','Ash Ring','Kiln-fired clay, a broken cooling ring, and matte slip numbers.','ring',[
    ['kiln-black','Kiln Black','#34333b','#f3dbad','#bd755e',false],
    ['smoke-white','Smoke White','#dad6ca','#3e342d','#946e66',true],
    ['cinder-red','Cinder Red','#633b36','#ffe6d5','#cf8c76',false]
  ],.082,.59),
  set('pearl-gauge','Pearl Gauge','Fine shell bands kept clear of a broad, opaque reading plaque.','pearl',[
    ['oyster','Oyster','#c8bfa6','#283443','#828775',true],
    ['abalone','Abalone','#3a6265','#edf1d7','#93b1ad',false],
    ['night-shell','Night Shell','#4a4961','#e9e6ff','#a09ab7',false]
  ],.081,.33),
  set('brick-stamp','Brick Stamp','Made-up maker’s stamps on hand-pressed clay.','brick',[
    ['common-brick','Common Brick','#8d4d3e','#f6ddc1','#c88a73',false],
    ['canal-brick','Canal Brick','#574235','#eeda9d','#996e54',false],
    ['pale-brick','Pale Brick','#cdc0a2','#3a352f','#8d7760',true]
  ],.105,.65)
];

function stroke(g, s, points, colour, width) {
  g.strokeStyle=colour;
  g.lineWidth=s*width;
  g.beginPath();
  points.forEach(([x,y],index)=>index?g.lineTo(x*s,y*s):g.moveTo(x*s,y*s));
  g.stroke();
}
function fleck(g,size,rand,colour,amount,stretch=1) {
  g.fillStyle=colour;
  for(let i=0;i<amount;i++) {
    const x=rand()*size, y=rand()*size, radius=.6+rand()*size*.013;
    g.beginPath();
    g.ellipse(x,y,radius*stretch,radius,rand()*Math.PI,0,Math.PI*2);
    g.fill();
  }
}
function border(g,lay,colour,width) {
  polyPath(g,lay.inner);
  g.strokeStyle=colour;
  g.lineWidth=lay.cv*width;
  g.stroke();
}
function halo(g,x,y,radius,colour,fill,lower=0,upper=2*Math.PI) {
  g.beginPath(); g.arc(x,y,radius,lower,upper);
  if (fill) { g.fillStyle=colour; g.fill(); }
  else { g.strokeStyle=colour; g.stroke(); }
}

const drawings = {
  contour(g,lay,c,s) {
    for (let i=0;i<8;i++) {
      const y=(i-1)*s*.16;
      g.beginPath(); g.moveTo(-.12*s,y);
      g.bezierCurveTo(s*.38,y-s*.28,s*.55,y+s*.44,s*1.15,y+s*.12);
      g.strokeStyle=mix(c.ground,c.trim,i%2?.47:.68);
      g.lineWidth=s*(i%3===0?.010:.0055); g.stroke();
    }
  },
  paper(g,lay,c,s) {
    stroke(g,s,[[-.1,.12],[.53,.68],[1.08,.82]],mix(c.ground,'#31291f',.37),.011);
    stroke(g,s,[[-.1,.145],[.53,.703],[1.08,.845]],mix(c.ground,'#f2e2ae',.38),.006);
    g.lineWidth=s*.012;
    halo(g,lay.cx+lay.r*.95,lay.cy+lay.r*.50,s*.055,c.trim,true);
    halo(g,lay.cx+lay.r*.95,lay.cy+lay.r*.5,s*.037,mix(c.trim,c.ink,.35),false);
  },
  mica(g,lay,c,s,rand) {
    fleck(g,s,rand,mix(c.trim,c.ground,.33),75,1.9);
    fleck(g,s,rand,mix(c.trim,'#f4eee1',.25),14,1.6);
  },
  thread(g,lay,c,s) {
    g.setLineDash([s*.023,s*.020]);
    border(g,lay,c.trim,.022);
    g.setLineDash([]);
    for (let k=0;k<11;k++) {
      const x=.08+k*.084;
      stroke(g,s,[[x,.17],[x+.05,.20]],mix(c.trim,c.ground,.26),.006);
      stroke(g,s,[[x,.82],[x+.04,.84]],mix(c.trim,c.ground,.3),.006);
    }
  },
  index(g,lay,c,s) {
    g.lineWidth=s*.008;
    const radius=lay.r*.92;
    halo(g,lay.cx,lay.cy,radius,mix(c.trim,c.ground,.18),false,-2.55,-.58);
    for(let i=0;i<5;i++){
      const a=-2.48+i*.45, x=Math.cos(a),y=Math.sin(a);
      stroke(g,s,[[ (lay.cx+x*radius)/s,(lay.cy+y*radius)/s ],
        [ (lay.cx+x*(radius+(i===2?.12:.065)*lay.r))/s,(lay.cy+y*(radius+(i===2?.12:.065)*lay.r))/s ]],c.trim,.011);
    }
  },
  glaze(g,lay,c,s) {
    g.beginPath(); g.moveTo(0,s*.54);
    g.bezierCurveTo(s*.38,s*.42,s*.61,s*.69,s,s*.60);
    g.lineTo(s,s);g.lineTo(0,s);g.closePath();
    g.fillStyle=mix(c.ground,c.trim,.56);g.fill();
    g.beginPath();g.moveTo(0,s*.535);
    g.bezierCurveTo(s*.38,s*.415,s*.61,s*.685,s,s*.595);
    g.strokeStyle=mix(c.trim,c.ink,.20);g.lineWidth=s*.009;g.stroke();
  },
  frost(g,lay,c,s,rand) {
    border(g,lay,mix(c.ground,c.trim,.45),.20);
    fleck(g,s,rand,mix(c.trim,c.ground,.5),44,1);
    g.lineWidth=s*.006;
    halo(g,lay.cx,lay.cy,lay.r*.94,mix(c.trim,c.ground,.16),false);
  },
  ring(g,lay,c,s,rand) {
    g.lineWidth=s*.017;
    halo(g,lay.cx,lay.cy,lay.r*.91,c.trim,false,.21,4.45);
    halo(g,lay.cx,lay.cy,lay.r*1.03,mix(c.trim,c.ground,.42),false,.23,4.38);
    fleck(g,s,rand,mix(c.trim,c.ground,.73),39,1);
  },
  pearl(g,lay,c,s) {
    for(let i=0;i<6;i++) {
      const y=i*.095*s-s*.03;
      g.beginPath();g.moveTo(-s*.1,y+s*.23);
      g.quadraticCurveTo(s*.46,y+s*.09,s*1.2,y+s*.42);
      g.lineWidth=s*.034;
      g.strokeStyle=mix(c.trim,c.ground,.21+i*.09);g.stroke();
    }
  },
  brick(g,lay,c,s,rand) {
    fleck(g,s,rand,mix(c.trim,c.ground,.56),50,1.4);
    const x=lay.cx+lay.r*.86, y=lay.cy+lay.r*.60;
    g.lineWidth=s*.009;
    halo(g,x,y,s*.051,c.trim,false);
    stroke(g,s,[[x/s-.018,y/s+.026],[x/s,y/s-.024],[x/s+.018,y/s+.026]],c.trim,.010);
  }
};
function face(g,lay,c,seed,definition) {
  const s=lay.cv;
  const rand=mulberry(seed??31);
  const gradient=g.createLinearGradient(0,0,s*.8,s);
  gradient.addColorStop(0,c.base.grad[0]);
  gradient.addColorStop(1,c.base.grad[1]);
  g.fillStyle=gradient;
  g.fillRect(0,0,s,s);
  g.save();
  polyPath(g,lay.inner);
  g.clip();
  drawings[definition.pattern](g,lay,c,s,rand);
  border(g,lay,mix(c.trim,c.ground,.34),.014);
  if(!lay.sub && ['glaze','frost','pearl','thread','contour'].includes(definition.pattern)) {
    g.globalAlpha=.87;
    g.fillStyle=mix(c.ground,c.light?'#eee8d8':'#172225',.22);
    g.beginPath();
    g.ellipse(lay.cx,lay.cy,lay.r*.71,lay.r*.53,0,0,Math.PI*2);
    g.fill();
    g.globalAlpha=1;
  }
  g.restore();
  g.save();
  g.fillStyle=g.strokeStyle=c.ink;
  paintNumeral(g,lay,'classic',strokeW(lay));
  g.restore();
}
for (const definition of workshopDice) {
  registerSet({
    key:definition.key,name:definition.name,note:definition.note,bev:definition.bev,
    show:['sealed-letter','threadbound','brick-stamp'].includes(definition.key)?'enamel':'molten',
    colours:definition.colours,
    rim:(c)=>({col:c.trim,rough:definition.rough,metal:definition.pattern==='index'?.73:.23}),
    paint:(g,lay,c,seed)=>face(g,lay,c,seed,definition)
  });
}
export function drawFlatWorkshopDie(canvas, key, colour, value, sides = 20) {
  const definition=workshopDice.find((entry)=>entry.key===key);
  if(!definition) return false;
  const co=definition.colours.find((entry)=>entry.key===colour)||definition.colours[0];
  const g=canvas.getContext('2d');
  if(!g) return false;
  const s=canvas.width;
  const outlines = {
    4: [[.5,.06],[.92,.85],[.08,.85]],
    6: [[.14,.14],[.86,.14],[.86,.86],[.14,.86]],
    8: [[.5,.05],[.92,.5],[.5,.95],[.08,.5]],
    10: [[.5,.045],[.88,.36],[.76,.73],[.5,.95],[.24,.73],[.12,.36]],
    12: [[.5,.055],[.92,.37],[.76,.86],[.24,.86],[.08,.37]],
    20: [[.5,.048],[.89,.273],[.89,.727],[.5,.952],[.11,.727],[.11,.273]]
  };
  const outer=(outlines[sides]||outlines[20]).map(([x,y])=>[x*s,y*s]);
  g.clearRect(0,0,s,s);
  g.save();
  polyPath(g,outer);g.clip();
  g.fillStyle=co.trim;g.fillRect(0,0,s,s);
  g.save();
  const inside=outer.map(([x,y])=>[s*.5+(x-s*.5)*.962,s*.5+(y-s*.5)*.962]);
  polyPath(g,inside);g.clip();
  const lay={cv:s,cx:s*.5,cy:s*.485,h:s*.265,r:s*.333,inner:inside,label:String(value),strokes:[]};
  face(g,lay,co,value*47,definition);
  g.restore();
  g.globalAlpha=.34;
  if(sides===20) stroke(g,s,[[.5,.05],[.248,.345],[.11,.273],[.248,.345],[.247,.627],[.11,.727],[.247,.627],[.5,.952],[.754,.627],[.89,.727],[.754,.627],[.752,.345],[.89,.273],[.752,.345],[.5,.05]],co.ink,.012);
  g.restore();
  return true;
}
