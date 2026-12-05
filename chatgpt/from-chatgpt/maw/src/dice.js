import * as THREE from 'three';
import {RoomEnvironment} from 'three/addons/environments/RoomEnvironment.js';
import {mergeGeometries} from 'three/addons/utils/BufferGeometryUtils.js';
import {Body, Box, ContactMaterial, ConvexPolyhedron, Material, Quaternion, Vec3, World} from 'cannon-es';
import {dieMaterial, edgeInlay, faceInlay, finishes, gems, innerLight, numeral} from './dice-finishes.js';
import {makeCelebrations} from './dice-celebrations.js';
import {makeCriticalEffects} from './dice-critical.js';
import {createOrrery} from './dice-orrery.js';
import {createPorcelain} from './dice-porcelain.js';
import {createSpecter} from './dice-specter.js';
import {heightAboveTray, trayLift} from './dice-ground.js';

const concepts={orrery:createOrrery,tideware:createPorcelain,specter:createSpecter};

const radius = .78;
const ico = new THREE.IcosahedronGeometry(radius, 0);
const vertex = ico.getAttribute('position');
const vertices = [];
const faces = [];
const keys = new Map();
for (let i = 0; i < vertex.count; i += 3) {
  faces.push([i, i + 1, i + 2].map(index => {
    const point = new THREE.Vector3().fromBufferAttribute(vertex, index);
    const key = point.toArray().map(value => value.toFixed(5)).join(',');
    if (!keys.has(key)) {
      keys.set(key, vertices.length);
      vertices.push(point);
    }
    return keys.get(key);
  }));
}
const normals = faces.map(face => face.reduce((normal, index) => normal.add(vertices[index]), new THREE.Vector3()).normalize());
const numbers = Array(20).fill(0);
for (let i = 0, label = 1; i < faces.length; i++) {
  if (numbers[i]) continue;
  const opposite = normals.findIndex(normal => normal.dot(normals[i]) < -.999);
  numbers[i] = label;
  numbers[opposite] = 21 - label;
  label++;
}

const trayHalfW = 4.9;
const trayHalfD = 2.5;
const world = new World({gravity: new Vec3(0, -16, 0), allowSleep: true});
world.solver.iterations = 24;
const felt = new Material('felt');
const maple = new Material('maple');
const stone = new Material('stone');
world.addContactMaterial(new ContactMaterial(felt, stone, {friction: .54, restitution: .32}));
world.addContactMaterial(new ContactMaterial(maple, stone, {friction: .29, restitution: .61}));
world.addContactMaterial(new ContactMaterial(stone, stone, {friction: .34, restitution: .69}));

function obstacle(x, y, z, w, h, d, material) {
  const body = new Body({mass: 0, shape: new Box(new Vec3(w, h, d)), material, position: new Vec3(x, y, z)});
  world.addBody(body);
}
obstacle(0, -.16, 0, trayHalfW + .5, .16, trayHalfD + .4, felt);
for (const side of [-1, 1]) {
  obstacle(0, .64, side * (trayHalfD + .11), trayHalfW + .26, .68, .11, maple);
  obstacle(side * (trayHalfW + .11), .64, 0, .11, .68, trayHalfD + .23, maple);
}

const dice = ['orrery', 'tideware'].map((name, index) => {
  const body = new Body({
    mass: 1,
    linearDamping: .13,
    angularDamping: .22,
    sleepSpeedLimit: .30,
    sleepTimeLimit: .7,
    material: stone,
    position: new Vec3((index ? 1.35 : -1.4), .66, 0),
    shape: new ConvexPolyhedron({vertices: vertices.map(v => new Vec3(v.x, v.y, v.z)), faces}),
  });
  world.addBody(body);
  const flat = new THREE.Quaternion().setFromUnitVectors(normals[numbers.indexOf(index ? 14 : 20)], new THREE.Vector3(0, 1, 0));
  body.quaternion.set(flat.x, flat.y, flat.z, flat.w);
  return {body, finish: finishes[name], mesh: null};
});

const stage = document.querySelector('#tray');
const button = document.querySelector('#roll');
const surfaces = [...document.querySelectorAll('[data-die-finish]')];
const studyButtons = [...document.querySelectorAll('[data-dice-study]')];
const inspect = document.querySelector('#inspect-dice');
const lampToggle = document.querySelector('#dice-inner-light');
const force = document.querySelector('#throw-style');
const status = document.querySelector('#roll-result');
const replay = document.querySelector('#replay');
const stopMotion = matchMedia('(prefers-reduced-motion: reduce)');
const previewOneNormal=normals[numbers.indexOf(1)];
const faceUp=new THREE.Vector3(0,1,0);
const previewOne=new THREE.Quaternion().setFromUnitVectors(previewOneNormal,faceUp);
const numeralUp=new THREE.Vector3(0,1,0).applyQuaternion(
  new THREE.Quaternion().setFromUnitVectors(new THREE.Vector3(0,0,1),previewOneNormal),
).applyQuaternion(previewOne);
previewOne.premultiply(new THREE.Quaternion().setFromUnitVectors(numeralUp,new THREE.Vector3(0,0,-1)));
const canvasPose=new THREE.Quaternion();
const scene = new THREE.Scene();
const camera = new THREE.OrthographicCamera(-5.7, 5.7, 3, -3, .1, 50);
camera.position.set(0, 7.8, 7.2);
camera.lookAt(0, .02, 0);
const brass = new THREE.MeshStandardMaterial({color: '#765a38', metalness: .77, roughness: .29});
const wood = new THREE.MeshStandardMaterial({color: '#573327', roughness: .46});
const baize = new THREE.MeshStandardMaterial({color: '#24392f', roughness: 1});
let draw;
let running = false;
let inspecting = false;
let armed = null;
let lastLaunch = null;
let beforeFrame = 0;
let throwStart = 0;
let decorating = 0;
let trayInView = true;
let previousDecorativeFrame = 0;

const celebrations = makeCelebrations({
  scene, dice, reduced:stopMotion, render, isRolling:() => running,
  preparePreview:() => {criticals.clear(false);setInspection(false);},
});
const criticals = makeCriticalEffects({
  scene, dice, stage, reduced:stopMotion, render, isRolling:() => running,
  preparePreview:() => {celebrations.clear(false);setInspection(false);},
});

function buildDie(die) {
  if (die.mesh) {
    scene.remove(die.mesh);
    const geometry = new Set();
    const materials = new Set();
    die.mesh.traverse(part => {
      if (part.geometry && part.geometry !== ico) geometry.add(part.geometry);
      if (Array.isArray(part.material)) part.material.forEach(item=>materials.add(item));
      else if (part.material && part.material !== brass) materials.add(part.material);
    });
    for (const item of geometry) item.dispose();
    for (const item of materials) {
      for (const texture of Object.values(item)) if (texture?.isTexture) texture.dispose();
      item.dispose();
    }
  }
  const mesh = new THREE.Group();
  die.luminous=null;
  die.decorator=null;
  die.mesh=mesh;
  const make = concepts[die.finish.concept];
  if (make) {
    die.decorator=make(mesh,{vertices,faces,normals,numbers});
    scene.add(mesh);
    return;
  }
  const stoneMesh = new THREE.Mesh(ico, dieMaterial(die.finish));
  stoneMesh.castShadow = !die.finish.glass;
  stoneMesh.receiveShadow = true;
  mesh.add(stoneMesh);
  const lines = [];
  const inlay = new THREE.MeshStandardMaterial({color:die.finish.trim, roughness:die.finish.motif ? .24 : .32, metalness:.72});
  for (let i = 0; i < faces.length; i++) {
    const rim = faces[i].map(index => vertices[index].clone());
    const center = rim.reduce((sum, point) => sum.add(point), new THREE.Vector3()).multiplyScalar(1 / 3);
    const normal = normals[i];
    const lift = center.clone().addScaledVector(normal, .002);
    faceInlay(rim,center,normal,die.finish,lines);
    const label = numeral(numbers[i],die.finish);
    label.position.copy(lift);
    label.quaternion.setFromUnitVectors(new THREE.Vector3(0, 0, 1), normal);
    mesh.add(label);
  }
  const edges = new THREE.EdgesGeometry(ico);
  const points = edges.getAttribute('position');
  for (let j = 0; j < points.count; j += 2) {
    lines.push(edgeInlay(new THREE.Vector3().fromBufferAttribute(points,j),new THREE.Vector3().fromBufferAttribute(points,j+1),die.finish));
  }
  edges.dispose();
  mesh.add(new THREE.Mesh(mergeGeometries(lines), inlay));
  lines.forEach(line => line.dispose());
  const stones = gems(vertices,die.finish);
  if (stones) mesh.add(stones);

  die.luminous = innerLight(die.finish);
  if (die.luminous) {
    mesh.add(die.luminous.crystal,die.luminous.lamp);
  }
  scene.add(mesh);
  die.mesh = mesh;
}

function box(w, h, d, x, y, z, mat) {
  const mesh = new THREE.Mesh(new THREE.BoxGeometry(w, h, d), mat);
  mesh.position.set(x, y, z);
  mesh.receiveShadow = true;
  scene.add(mesh);
}

function trayTexture(kind) {
  const canvas=document.createElement('canvas');
  canvas.width=canvas.height=320;
  const ctx=canvas.getContext('2d');
  ctx.fillStyle=kind==='felt' ? '#203b32' : '#432b26';
  ctx.fillRect(0,0,320,320);
  let seed=37812;
  const noise=()=>((seed=(Math.imul(seed,1664525)+1013904223)>>>0)/4294967296);
  if (kind==='felt') {
    for (let i=0;i<32000;i++) {
      const x=noise()*320,y=noise()*320,light=noise();
      ctx.fillStyle=light>.64 ? '#b5bca725' : '#050f1322';
      ctx.fillRect(x,y,.60+light,light>.64 ? .5 : 1.3);
    }
  } else {
    for (let i=0;i<230;i++) {
      const y=noise()*320;
      const rough=noise();
      ctx.strokeStyle=rough>.47 ? '#8c603d40' : '#210d133b';
      ctx.lineWidth=rough>.85 ? 1.8 : .52;
      ctx.beginPath();ctx.moveTo(0,y);
      ctx.bezierCurveTo(107,y+rough*17,201,y-rough*13,320,y+rough*5);
      ctx.stroke();
    }
  }
  const map=new THREE.CanvasTexture(canvas);
  map.colorSpace=THREE.SRGBColorSpace;
  map.anisotropy=4;
  return map;
}

function glassContact() {
  const canvas=document.createElement('canvas');
  canvas.width=canvas.height=128;
  const ctx=canvas.getContext('2d');
  const shadow=ctx.createRadialGradient(64,64,2,64,64,64);
  shadow.addColorStop(0,'#061611a8');
  shadow.addColorStop(.36,'#0616116b');
  shadow.addColorStop(1,'#06161100');
  ctx.fillStyle=shadow;
  ctx.fillRect(0,0,128,128);
  const map=new THREE.CanvasTexture(canvas);
  map.colorSpace=THREE.SRGBColorSpace;
  const mesh=new THREE.Mesh(new THREE.PlaneGeometry(1.77,1.77),
    new THREE.MeshBasicMaterial({map,transparent:true,depthWrite:false}));
  mesh.rotation.x=-Math.PI/2;
  scene.add(mesh);
  return mesh;
}

function createWebGL() {
  const renderer = new THREE.WebGLRenderer({antialias: true, alpha: true, powerPreference: 'low-power'});
  renderer.setPixelRatio(Math.min(devicePixelRatio, 1.7));
  renderer.localClippingEnabled = true;
  renderer.shadowMap.enabled = true;
  renderer.shadowMap.type = THREE.PCFShadowMap;
  renderer.toneMapping = THREE.ACESFilmicToneMapping;
  renderer.toneMappingExposure = 1.25;
  renderer.transmissionResolutionScale = .80;
  const pmrem = new THREE.PMREMGenerator(renderer);
  const room = new RoomEnvironment();
  scene.environment = pmrem.fromScene(room, .10).texture;
  scene.environmentIntensity = .77;
  room.dispose();
  pmrem.dispose();

  wood.color.set('#f1dec4');
  wood.map=trayTexture('wood');
  baize.color.set('#dce7c9');
  baize.map=trayTexture('felt');
  baize.bumpMap=baize.map;
  baize.bumpScale=.013;
  box(10.16, .26, 5.35, 0, -.19, 0, wood);
  box(9.8, .10, 5, 0, -.051, 0, baize);
  for (const side of [-1, 1]) {
    box(10.26, .28, .25, 0, .095, side * 2.61, wood);
    box(.24, .28, 5.05, side * 5.02, .095, 0, wood);
    box(10.25, .025, .031, 0, .241, side * 2.69, brass);
    box(.031, .025, 5.35, side * 5.08, .242, 0, brass);
  }
  const ambient = new THREE.HemisphereLight('#eee7da', '#1a4038', 1.2);
  scene.add(ambient);
  const key = new THREE.DirectionalLight('#ffe0b0', 2.5);
  key.position.set(-3.1, 7, 4.5);
  key.castShadow = true;
  key.shadow.mapSize.set(1024, 1024);
  Object.assign(key.shadow.camera, {left: -6, right: 6, top: 5, bottom: -5, far: 18});
  key.shadow.normalBias = .035;
  scene.add(key);
  const rim = new THREE.DirectionalLight('#b8e9db', 1.5);
  rim.position.set(4, 5, -4);
  scene.add(rim);
  for (const die of dice) {
    die.contact=glassContact();
    buildDie(die);
  }
  stage.append(renderer.domElement);

  function resize() {
    const {width, height} = stage.getBoundingClientRect();
    renderer.setSize(width, height, false);
    const halfHeight = 5.65 * height / width;
    camera.left = -5.65;
    camera.right = 5.65;
    camera.top = halfHeight;
    camera.bottom = -halfHeight;
    camera.updateProjectionMatrix();
  }
  new ResizeObserver(() => { resize(); render(); }).observe(stage);
  resize();
  return () => {
    const dark=criticals.darkness();
    ambient.intensity=1.2*(1-.85*dark);
    key.intensity=2.5*(1-.963*dark);
    rim.intensity=1.5*(1-.84*dark);
    scene.environmentIntensity=.77*(1-.87*dark);
    for (const [i,{mesh,body,luminous,contact,decorator,finish}] of dice.entries()) {
      const pose = criticals.pose(i);
      if (luminous) {
        for (const part of mesh.children) if (part.isMesh) part.visible=!pose?.hidden;
      } else {
        mesh.visible=!pose?.hidden;
      }
      decorator?.step?.(stopMotion.matches ? 0 : performance.now()/1000,running);
      if (inspecting) {
        mesh.quaternion.copy(inspectionPose[i]);
        mesh.scale.setScalar(1.45);
        mesh.position.set(i ? 1.75 : -1.75,trayLift(vertices,mesh.quaternion,mesh.scale.x)+.018,0);
      } else {
        mesh.position.copy(body.position);
        mesh.position.x+=pose?.slide ?? 0;
        mesh.position.z+=pose?.pull ?? 0;
        mesh.quaternion.copy(body.quaternion);
        if(pose?.previewAmount)mesh.quaternion.slerp(previewOne,pose.previewAmount);
        mesh.rotateY(pose?.spin ?? 0);
        mesh.scale.setScalar(pose?.scale ?? 1);
        mesh.position.y = pose
          ? heightAboveTray(body.position.y,vertices,mesh.quaternion,1,.007)+pose.lift
          : heightAboveTray(body.position.y,vertices,mesh.quaternion,mesh.scale.x,.007);
      }
      if (luminous) {
        const isLit = lampToggle?.checked ?? true;
        luminous.lamp.intensity = isLit && !pose?.hidden ? 5.5 * (pose?.scale ?? 1)*(1-dark*.86) : 0;
        luminous.crystal.material.emissiveIntensity = isLit ? 2.75*(1-dark*.84) : 0;
      }
      contact.visible=Boolean(luminous || finish.concept==='specter') && !pose?.hidden;
      contact.position.set(mesh.position.x,.014,mesh.position.z);
      const gap=Math.max(0,mesh.position.y-trayLift(vertices,mesh.quaternion,mesh.scale.x));
      contact.scale.setScalar(mesh.scale.x*(.96+.27*gap));
      contact.material.opacity=Math.max(0,.89-gap*.45);
    }
    renderer.render(scene,camera);
  };
}

function createCanvas() {
  const canvas = document.createElement('canvas');
  const ctx = canvas.getContext('2d');
  stage.append(canvas);
  const factor = Math.min(devicePixelRatio, 2);
  function resize() {
    canvas.width = stage.clientWidth * factor;
    canvas.height = stage.clientHeight * factor;
  }
  new ResizeObserver(() => { resize(); render(); }).observe(stage);
  resize();
  return () => {
    const w = canvas.width;
    const h = canvas.height;
    const size = w / 11.35;
    const point = p => [w / 2 + p.x * size, h / 2 + (p.z*.71-p.y*.70)*size];
    const base = ctx.createLinearGradient(0, h * .18, w, h * .86);
    base.addColorStop(0, '#3a5142');
    base.addColorStop(1, '#17291f');
    ctx.clearRect(0, 0, w, h);
    ctx.fillStyle = base;
    const corner=point({x:-5.05,y:0,z:-2.54});
    ctx.fillRect(...corner, size*10.10, size*3.60);
    const dark=criticals.darkness();
    if(dark>0) {
      ctx.fillStyle=`rgba(9,5,12,${dark*.82})`;
      ctx.fillRect(...corner,size*10.10,size*3.60);
    }
    ctx.strokeStyle = '#795938';
    ctx.lineWidth = size * .16;
    ctx.strokeRect(...corner,size *10.10,size *3.60);
    celebrations.drawCanvas(ctx,point,size);
    criticals.canvasUnder(ctx,point,size);
    const polys = [];
    for (const [i,die] of dice.entries()) {
      const presentation = criticals.pose(i);
      if (presentation?.hidden) continue;
      const {body} = die;
      const pose=inspecting ? inspectionPose[i] : canvasPose.copy(body.quaternion);
      if(presentation?.previewAmount)pose.slerp(previewOne,presentation.previewAmount);
      const rotation=new Quaternion(pose.x,pose.y,pose.z,pose.w);
      const center = inspecting ? new Vec3(i ? 1.75 : -1.75,0,0) : body.position.clone();
      center.x+=presentation?.slide ?? 0;
      center.z+=presentation?.pull ?? 0;
      const magnification = inspecting ? 1.45 : presentation?.scale ?? 1;
      center.y = presentation
        ? heightAboveTray(center.y,vertices,rotation,1)+presentation.lift
        : heightAboveTray(center.y,vertices,rotation,magnification);
      const vec = v => rotation.vmult(new Vec3(v.x,v.y,v.z));
      const transformed = vertices.map(v => vec(v).scale(magnification).vadd(center));
      const shadow = point(new Vec3(center.x,0,center.z));
      ctx.fillStyle = '#0006';
      ctx.beginPath();
      ctx.ellipse(...shadow, size * .58 * magnification, size * .3 * magnification, 0, 0, Math.PI * 2);
      ctx.fill();
      if (die.finish.glass) {
        const glow=point(center);
        const isLit=lampToggle?.checked ?? true;
        ctx.fillStyle=isLit ? die.finish.core : die.finish.body;
        ctx.shadowColor=die.finish.core;
        ctx.shadowBlur=isLit ? size*.34 : 0;
        const r=size*.23*magnification;
        ctx.beginPath();
        ctx.moveTo(glow[0],glow[1]-r);
        ctx.lineTo(glow[0]+r*.82,glow[1]);ctx.lineTo(glow[0],glow[1]+r);
        ctx.lineTo(glow[0]-r*.82,glow[1]);ctx.fill();
        ctx.shadowBlur=0;
      }
      faces.forEach((face, i) => {
        const normal = vec(normals[i]);
        if (normal.y * .72 + normal.z * .69 <= 0) return;
        const verts = face.map(index => transformed[index]);
        const center = verts.reduce((sum, v) => sum.vadd(v), new Vec3()).scale(1 / 3);
        polys.push({die, verts, center, normal, label: numbers[i]});
      });
    }
    polys.sort((a, b) => (a.center.z * .69 + a.center.y * .72) - (b.center.z * .69 + b.center.y * .72));
    for (const {die, verts, center, normal, label} of polys) {
      ctx.beginPath();
      ctx.moveTo(...point(verts[0]));
      for (const v of verts.slice(1)) ctx.lineTo(...point(v));
      ctx.closePath();
      ctx.fillStyle = die.finish.glass ? die.finish.glass + '42' : die.finish.body;
      ctx.fill();
      ctx.fillStyle = normal.y > .45 ? '#fff2ca2b' : die.finish.glass ? '#050a142c' : '#050a1452';
      ctx.fill();
      if(dark>0) {
        ctx.fillStyle=`rgba(12,7,16,${dark*.81})`;
        ctx.fill();
      }
      ctx.globalAlpha=1-dark*.72;
      ctx.strokeStyle = die.finish.trim;
      ctx.lineWidth = Math.max(1, size * .025);
      ctx.stroke();
      ctx.textAlign = 'center';
      ctx.textBaseline = 'middle';
      ctx.fillStyle = die.finish.ink;
      ctx.font = 'bold ' + Math.max(8, size * (.24 + normal.y * .11)) + 'px Georgia';
      ctx.fillText(label, ...point(center));
      ctx.globalAlpha=1;
    }
    criticals.canvasOver(ctx,point,size);
  };
}

function orientation() {
  const a = Math.random(), b = Math.random() * Math.PI * 2, c = Math.random() * Math.PI * 2;
  return new Quaternion(Math.sqrt(1-a) * Math.sin(b), Math.sqrt(1-a) * Math.cos(b),
    Math.sqrt(a) * Math.sin(c), Math.sqrt(a) * Math.cos(c));
}

function launchConfig(direction) {
  const hard = force.value === 'firm';
  const speed = hard ? 7.2 : 4.8;
  const toss = direction ?? [1, -.63];
  return dice.map((_, j) => {
    const side = j ? 1 : -1;
    return {
      q: orientation(),
      position: [side * 1.5 - toss[0] * 1.45, .95 + .22 * j, side * .63 - toss[1] * .64],
      velocity: [toss[0] * speed - side * 1.45, 2.2 + Math.random(), toss[1] * speed - side * .72],
      spin: [4 + Math.random() * 7, side * (5 + Math.random() * 6), 7 + Math.random() * 5],
    };
  });
}

function top(body) {
  const heights = normals.map(n => body.quaternion.vmult(new Vec3(n.x, n.y, n.z)).y);
  const best = Math.max(...heights);
  return best > .86 ? numbers[heights.indexOf(best)] : null;
}

function settled() { return dice.every(({body}) => body.sleepState === Body.SLEEPING); }
function finish() {
  running = false;
  button.disabled = false;
  replay.disabled = false;
  const results = dice.map(({body}) => top(body));
  status.textContent = results.every(Boolean)
    ? results.join(' + ') + ' = ' + results.reduce((total, value) => total + value, 0)
    : 'A die is cocked. Roll again.';
  if (inspect) inspect.disabled = false;
  const occupied = criticals.afterRoll(results);
  celebrations.afterRoll(results,occupied);
  animateDecorations();
}
function render() { draw?.(); }

function run(config) {
  if (running) return;
  celebrations.clear(false);
  criticals.clear(false);
  stage.dispatchEvent(new Event('dice-roll-start'));
  setInspection(false);
  if (inspect) inspect.disabled = true;
  lastLaunch = config;
  config.forEach((launch, i) => {
    const {body} = dice[i];
    body.wakeUp();
    body.position.set(...launch.position);
    body.quaternion.copy(launch.q);
    body.velocity.set(...launch.velocity);
    body.angularVelocity.set(...launch.spin);
    body.aabbNeedsUpdate = true;
  });
  running = true;
  button.disabled = replay.disabled = true;
  status.textContent = 'Rolling…';
  if (stopMotion.matches) {
    for (let i = 0; i < 1440 && !settled(); i++) world.step(1 / 120);
    finish();
    return;
  }

  throwStart = beforeFrame = performance.now();
  function tick(time) {
    world.step(1 / 120, Math.min((time - beforeFrame) / 1000, .04), 8);
    beforeFrame = time;
    render();
    if (settled() || time - throwStart > 11500) finish();
    else requestAnimationFrame(tick);
  }
  requestAnimationFrame(tick);
}

const inspectionPose = [20,12].map((label,index) => {
  const up = new THREE.Quaternion().setFromUnitVectors(normals[numbers.indexOf(label)],new THREE.Vector3(0,1,0));
  const view = new THREE.Quaternion().setFromEuler(new THREE.Euler(.29*(index ? 1 : -1),.32+index*.57,.16));
  return view.multiply(up);
});
function setInspection(value) {
  inspecting = value;
  if (!inspect) return;
  inspect.setAttribute('aria-pressed',String(value));
  inspect.textContent = value ? 'Back to the tray' : 'Inspect finishes';
  animateDecorations();
}

try {
  draw = createWebGL();
} catch {
  celebrations.useCanvas();
  criticals.useCanvas();
  const note=document.querySelector('#tray-rendering');
  if (note) note.hidden=false;
  draw = createCanvas();
}
render();

button.addEventListener('click', () => run(launchConfig()));
replay.addEventListener('click', () => lastLaunch && run(lastLaunch));
function animateDecorations() {
  const shouldAnimate=inspecting && trayInView && !running && !stopMotion.matches && dice.some(die=>die.decorator?.step);
  if (!shouldAnimate) {
    if (decorating) cancelAnimationFrame(decorating);
    decorating=0;
    return;
  }
  if (!decorating) {
    decorating=requestAnimationFrame(now=>{
      decorating=0;
      if (now-previousDecorativeFrame>=40) {
        previousDecorativeFrame=now;
        render();
      }
      animateDecorations();
    });
  }
}

if ('IntersectionObserver' in window) {
  new IntersectionObserver(entries => {
    trayInView=entries[0].isIntersecting;
    animateDecorations();
  }).observe(stage);
}
stopMotion.addEventListener?.('change',()=>{
  animateDecorations();
  render();
});

function setFinish(picker) {
  const die = dice[Number(picker.dataset.dieFinish)];
  const finish=finishes[picker.value];
  if (!finish) return;
  die.finish=finish;
  if (die.mesh) buildDie(die);
  if (picker.dataset.dieFinish==='0') {
    for (const study of studyButtons) study.setAttribute('aria-pressed',String(study.dataset.diceStudy===picker.value));
  }
  animateDecorations();
  render();
}
for (const picker of surfaces) picker.addEventListener('change',()=>setFinish(picker));
for (const study of studyButtons) {
  study.addEventListener('click',()=>{
    if (running) return;
    const picker=surfaces.find(field=>field.dataset.dieFinish==='0');
    if (!picker) return;
    picker.value=study.dataset.diceStudy;
    celebrations.clear(false);
    criticals.clear(false);
    setInspection(true);
    setFinish(picker);
    stage.scrollIntoView({block:'nearest',behavior:stopMotion.matches ? 'auto' : 'smooth'});
  });
}
inspect?.addEventListener('click', () => {
  celebrations.clear(false);
  criticals.clear(false);
  setInspection(!inspecting);
  render();
});
lampToggle?.addEventListener('change',render);
stage.addEventListener('pointerdown', event => {
  if (running || inspecting || event.button !== 0) return;
  armed = [event.clientX, event.clientY];
  stage.setPointerCapture(event.pointerId);
});
stage.addEventListener('pointercancel', () => { armed = null; });
stage.addEventListener('pointerup', event => {
  if (!armed) return;
  const x = event.clientX - armed[0];
  const y = event.clientY - armed[1];
  armed = null;
  const length = Math.hypot(x, y);
  if (length > 17) run(launchConfig([x / length, y / length]));
});
