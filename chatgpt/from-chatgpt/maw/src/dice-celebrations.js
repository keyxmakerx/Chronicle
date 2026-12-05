import * as THREE from 'three';

const defaults = {when:'face', face:20, effect:'off', color:'#e6bf7a', intensity:70};
const triggers = ['face','pair','total'];
const effects = ['crown','rune','starfall','off'];
const configKey = 'chronicle-workbench-roll-effect-v1';

export function validateRule(value) {
  const input = value && typeof value === 'object' ? value : {};
  const when = triggers.includes(input.when) ? input.when : defaults.when;
  const min = when === 'total' ? 2 : 1;
  const max = when === 'total' ? 40 : 20;
  const integer = Number(input.face);
  return {
    when,
    face:Number.isInteger(integer) && integer >= min && integer <= max ? integer : Math.min(max, defaults.face),
    effect:effects.includes(input.effect) ? input.effect : defaults.effect,
    color:typeof input.color === 'string' && /^#[a-f0-9]{6}$/i.test(input.color) ? input.color : defaults.color,
    intensity:Number.isFinite(Number(input.intensity)) ? Math.min(100,Math.max(20,Number(input.intensity))) : defaults.intensity,
  };
}

export function matchingDice(rule, results) {
  if (rule.effect === 'off' || results.length !== 2 || !results.every(Number.isInteger)) return [];
  if (rule.when === 'face') return results.flatMap((face,index) => face === rule.face ? [index] : []);
  if (rule.when === 'pair') return results.every(face => face === rule.face) ? [0,1] : [];
  return results[0] + results[1] >= rule.face ? [0,1] : [];
}

function effectControls() {
  const field = document.querySelector('#celebration-controls');
  if (!field) return null;
  const controls = {
    when:field.querySelector('#roll-when'),
    face:field.querySelector('#roll-face'),
    effect:field.querySelector('#roll-effect'),
    color:field.querySelector('#roll-color'),
    intensity:field.querySelector('#roll-intensity'),
  };
  let stored;
  try { stored = JSON.parse(localStorage.getItem(configKey)); } catch { /* Stored rules are optional. */ }

  const title = field.querySelector('#roll-face-label');
  function threshold(normalize = true) {
    const total = controls.when.value === 'total';
    controls.face.min = total ? '2' : '1';
    controls.face.max = total ? '40' : '20';
    title.textContent = total ? 'Minimum total' : 'Face';
    if (normalize) controls.face.value = String(Math.max(Number(controls.face.min), Math.min(Number(controls.face.max), Number(controls.face.value))));
  }
  function read() {
    return validateRule(Object.fromEntries(Object.entries(controls).map(([name,el]) => [name,el.value])));
  }
  const rule = validateRule(stored);
  for (const [name,el] of Object.entries(controls)) el.value = String(rule[name]);
  threshold();
  controls.when.addEventListener('change', () => threshold());
  field.addEventListener('change', () => {
    try { localStorage.setItem(configKey, JSON.stringify(read())); } catch { /* The current rule still applies. */ }
  });
  field.querySelector('#download-roll-rule').addEventListener('click', () => {
    const file = new Blob([JSON.stringify({version:1,...read()},null,2)+'\n'],{type:'application/json'});
    const url = URL.createObjectURL(file);
    const link = document.createElement('a');
    link.href = url;
    link.download = 'chronicle-roll-effect.json';
    link.click();
    setTimeout(() => URL.revokeObjectURL(url),1000);
  });
  return {read, preview:field.querySelector('#preview-roll-effect'), message:field.querySelector('#celebration-status')};
}

const particleCount = 34;
const life = 1480;

function sparkPath(index,time) {
  return {
    angle:2*Math.PI*(index/particleCount)+.17*Math.sin(12.97*index),
    hop:.12+.84*((index*13)%31)/30,
    outward:.46+time*(.2+(index%9)*.115),
  };
}

function createHalo(flavour, tone, intensity) {
  const group = new THREE.Group();
  const mats = [];
  const ringDefs = flavour === 'crown' ? [[.64,.68,42,1],[.75,.77,42,.7],[.83,.845,14,.72]]
    : flavour === 'rune' ? [[.57,.60,6,1],[.72,.745,6,.63],[.83,.842,36,.42]]
      : [[.63,.66,54,.82],[.76,.775,54,.57]];
  for (const [inside,outside,segments,light] of ringDefs) {
    const mat = new THREE.MeshBasicMaterial({color:tone, transparent:true, opacity:0, depthWrite:false, blending:THREE.AdditiveBlending, side:THREE.DoubleSide});
    const band = new THREE.Mesh(new THREE.RingGeometry(inside,outside,segments),mat);
    band.rotation.x = -Math.PI/2;
    band.position.y = .026 + mats.length * .003;
    band.renderOrder = 2;
    group.add(band);
    mats.push([mat,light]);
  }

  const sparkGeometry = new THREE.BufferGeometry();
  const coords = new Float32Array(particleCount*3);
  sparkGeometry.setAttribute('position',new THREE.BufferAttribute(coords,3));
  const dot = new THREE.PointsMaterial({
    color:tone, size:flavour === 'starfall' ? .12 : .078, opacity:0, transparent:true,
    blending:THREE.AdditiveBlending, depthWrite:false,
  });
  const sparks = new THREE.Points(sparkGeometry,dot);
  sparks.frustumCulled = false;
  group.add(sparks);

  return {
    group,
    step(progress, still) {
      const t = Math.min(1,Math.max(0,progress));
      const bloom = still ? .50 : Math.pow(Math.sin(Math.PI*t),.85);
      const first = still ? 1 : .96+.85*(1-Math.pow(1-t,2));
      group.rotation.y = still ? 0 : (flavour === 'crown' ? .42 : -.76)*t;
      for (const [mat,light] of mats) mat.opacity = light * intensity * bloom;
      for (const band of group.children.slice(0,-1)) {
        band.scale.set(first,first,1);
      }
      dot.opacity = still ? 0 : intensity * Math.min(1,t*6) * (1-t) * .86;
      if (!still) {
        for (let i=0; i<particleCount; i++) {
          const {angle,hop,outward} = sparkPath(i,t);
          coords[i*3] = outward*Math.cos(angle);
          coords[i*3+1] = flavour === 'starfall' ? .17 + 1.52*(1-t)*hop : .046+Math.sin(Math.PI*t)*hop;
          coords[i*3+2] = outward*Math.sin(angle);
        }
        sparkGeometry.attributes.position.needsUpdate = true;
      }
    },
    dispose() {
      for (const child of group.children) {
        child.geometry.dispose();
        child.material.dispose();
      }
    },
  };
}

export function makeCelebrations({scene,dice,reduced,render,isRolling,preparePreview}) {
  const controls = effectControls();
  let useWebGL = true;
  let active = [];
  let generation = 0;

  function clear(draw = true) {
    generation++;
    for (const entry of active) {
      if (!entry.halo) continue;
      scene.remove(entry.halo.group);
      entry.halo.dispose();
    }
    active = [];
    if (draw) render();
  }

  function show(indices, rule, preview = false) {
    clear(false);
    if (!indices.length || rule.effect === 'off') { render(); return; }
    const still = reduced.matches;
    const stamp = generation;
    const start = performance.now();
    active = indices.map(index => {
      const {x,z} = dice[index].body.position;
      const halo = useWebGL ? createHalo(rule.effect,rule.color,rule.intensity/100) : null;
      if (halo) { halo.group.position.set(x,0,z); scene.add(halo.group); }
      return {x,z,halo,rule,t:0,still};
    });
    if (controls) controls.message.textContent = preview ? 'Testing the effect. Roll result unchanged.' : 'Roll effect triggered.';
    if (still) {
      for (const entry of active) entry.halo?.step(.28,true);
      render();
      setTimeout(() => { if (stamp === generation) clear(); },life);
      return;
    }
    function frame(now) {
      if (stamp !== generation) return;
      const t = Math.min(1,(now-start)/life);
      for (const entry of active) {
        entry.t = t;
        entry.halo?.step(t,false);
      }
      render();
      if (t < 1) requestAnimationFrame(frame);
      else clear();
    }
    requestAnimationFrame(frame);
  }

  controls?.preview.addEventListener('click', () => {
    if (isRolling()) {
      controls.message.textContent = 'The dice are still rolling.';
      return;
    }
    const rule = controls.read();
    if (rule.effect === 'off') {
      controls.message.textContent = 'Choose an effect to preview.';
      return;
    }
    preparePreview();
    show([0,1],rule,true);
  });

  return {
    clear,
    useCanvas() { useWebGL = false; },
    afterRoll(results,occupied = []) {
      if (!controls) return;
      const rule = controls.read();
      controls.message.textContent = '';
      show(matchingDice(rule,results).filter(index=>!occupied.includes(index)),rule);
    },
    drawCanvas(ctx, point, size) {
      for (const {x,z,rule,t,still} of active) {
        const position = point({x,y:0,z});
        const scale = still ? 1 : 1+.8*t;
        ctx.save();
        ctx.globalAlpha = rule.intensity/100*(still ? .59 : Math.sin(Math.PI*t));
        ctx.strokeStyle = rule.color;
        ctx.lineWidth = Math.max(1,size*.029);
        for (const radius of [.69,.81]) {
          ctx.beginPath();
          if (rule.effect === 'rune') {
            for (let i=0; i<6; i++) {
              const a = 2*Math.PI*i/6+(still ? 0 : .45*t);
              const [px,py] = point({x:x+Math.cos(a)*radius*scale,y:0,z:z+Math.sin(a)*radius*scale});
              if (i === 0) ctx.moveTo(px,py);
              else ctx.lineTo(px,py);
            }
            ctx.closePath();
          } else {
            ctx.ellipse(...position,radius*size*scale,radius*.67*size*scale,0,0,2*Math.PI);
          }
          ctx.stroke();
        }
        if (!still) {
          ctx.fillStyle = rule.color;
          ctx.globalAlpha *= .86*(1-t);
          for (let i=0; i<particleCount; i+=2) {
            const {angle,hop,outward} = sparkPath(i,t);
            const y = rule.effect === 'starfall' ? .17+1.52*(1-t)*hop : .046+Math.sin(Math.PI*t)*hop;
            const [px,py] = point({x:x+outward*Math.cos(angle),y,z:z+outward*Math.sin(angle)});
            const width = Math.max(1,size*(rule.effect === 'starfall' ? .036 : .023));
            ctx.fillRect(px,py,width,width);
          }
        }
        ctx.restore();
      }
    },
  };
}
