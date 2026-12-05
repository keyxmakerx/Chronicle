import * as THREE from 'three';
import {buildMaw,drawMawAbove,drawMawBelow,mawFire,mawPhase,mawTiming} from './dice-maw.js';

export const duration = {maw:mawTiming.end, crown:2.16};
const TAU = Math.PI*2;
const unit = value => Math.max(0,Math.min(1,value));
const smooth = x => unit(x)*unit(x)*(3-2*unit(x));
const beat = (time,a,b) => smooth((time-a)/(b-a));

export function criticalResults(results, flags = {}) {
  if (results.length !== 2 || !results.every(value => Number.isInteger(value) && value >= 1 && value <= 20)) return [];
  return results.flatMap((face,index) => {
    if (face === 1 && flags.maw !== false) return [{index,kind:'maw'}];
    if (face === 20 && flags.crown !== false) return [{index,kind:'crown'}];
    return [];
  });
}

export function mawPose(t, still) {
  if (still) return {lift:0,scale:1,spin:0,hidden:true};
  const {pullStart,pullEnd,returnStart,returnEnd}=mawTiming;
  const pulled = beat(t,pullStart,pullEnd);
  const returned = beat(t,returnStart,returnEnd);
  const seized=beat(t,.78,1.14)*(1-returned);
  const consumed = pulled*(1-returned);
  const struggle=Math.sin(t*41)*.045*seized*(1-pulled);
  return {
    lift:-1.34*consumed+.14*seized*(1-pulled)+struggle,
    scale:1-.61*consumed,
    spin:-.48*seized+.92*consumed+struggle,
    slide:.13*seized*(1-pulled)+struggle,
    pull:-.20*consumed,
    hidden:t>=pullEnd && t<returnStart,
  };
}

function phase(entry) {
  const {kind,t,still} = entry;
  if (kind==='maw') return mawPhase(t,still);
  return {
    gate:still ? .58 : beat(t,0,.25)*(1-beat(t,1.62,2.16)),
    rise:still ? 0 : beat(t,.08,.88),
    flame:still ? .78 : beat(t,.32,.57)*(1-beat(t,1.49,2.06)),
  };
}

function glyph(text,hot,tint) {
  const canvas = document.createElement('canvas');
  canvas.width=256;
  canvas.height=256;
  const ctx=canvas.getContext('2d');
  const heat=ctx.createRadialGradient(127,130,15,127,130,116);
  heat.addColorStop(0,hot ? tint+'42' : '#ffce6530');
  heat.addColorStop(1,'#00000000');
  ctx.fillStyle=heat;
  ctx.fillRect(0,0,256,256);
  ctx.font='bold 151px Georgia';
  ctx.textAlign='center';
  ctx.textBaseline='middle';
  ctx.shadowBlur=24;
  ctx.shadowColor=hot ? tint : '#ffca62';
  ctx.strokeStyle=hot ? tint : '#9e681b';
  ctx.lineWidth=3;
  ctx.strokeText(text,128,136);
  ctx.fillStyle=hot ? '#fff0a7' : '#ffedba';
  ctx.fillText(text,128,136);
  const map=new THREE.CanvasTexture(canvas);
  map.colorSpace=THREE.SRGBColorSpace;
  const material=new THREE.SpriteMaterial({map, transparent:true, opacity:0, depthWrite:false, toneMapped:false});
  const mark=new THREE.Sprite(material);
  mark.scale.setScalar(hot ? 1.73 : 1.75);
  mark.position.y=hot ? .66 : 1.53;
  return mark;
}

function circle(inside,outside,color,segments=70) {
  const mesh=new THREE.Mesh(new THREE.RingGeometry(inside,outside,segments),
    new THREE.MeshBasicMaterial({color,opacity:0,transparent:true,depthWrite:false,side:THREE.DoubleSide,blending:THREE.AdditiveBlending,toneMapped:false}));
  mesh.rotation.x=-Math.PI/2;
  mesh.position.y=.025;
  return mesh;
}

function plume(geometry,color,count) {
  const material=new THREE.MeshBasicMaterial({
    color, transparent:true, opacity:0, depthWrite:false, blending:THREE.AdditiveBlending, toneMapped:false,
  });
  const mesh=new THREE.InstancedMesh(geometry,material,count);
  mesh.frustumCulled=false;
  return {mesh, count, dummy:new THREE.Object3D()};
}

function flecks(plumeFx,t,opacity,radius,floor,fire) {
  const {mesh,count,dummy}=plumeFx;
  mesh.material.opacity=opacity;
  for (let j=0; j<count; j++) {
    const a=j*2.39996323+t*(fire ? .72 : -.6);
    const u=((j*23)%37)/37;
    const cycle=(t*(fire ? 1.84 : .87)+u)%1;
    const r=radius*(.32+u*.67)*(fire ? 1-cycle*.46 : .32+cycle*.82);
    const h=floor+(fire ? Math.pow(cycle,.7)*1.18 : Math.sin(Math.PI*cycle)*( .42+u*.89));
    const size=(1-cycle)*(.37+u*.9);
    dummy.position.set(r*Math.cos(a),h,r*Math.sin(a));
    dummy.rotation.set(a,t+a,cycle);
    dummy.scale.set(size,size*(fire ? 2.6 : 1.9),size);
    dummy.updateMatrix();
    mesh.setMatrixAt(j,dummy.matrix);
  }
  mesh.instanceMatrix.needsUpdate=true;
}

function makeMaw(group) {
  const moveMaw=buildMaw(group);
  const remnant=new THREE.PointLight(mawFire,0,2.6,2);
  remnant.position.y=.42;
  const mark=glyph('1',true,mawFire);
  mark.scale.setScalar(1.55);
  mark.position.y=.51;
  group.add(remnant,mark);
  return {
    step(entry) {
      const {t,still}=entry;
      const state=phase(entry);
      moveMaw({...state,t,still});
      const flicker=still ? 1 : .92+.056*Math.sin(t*25)+.036*Math.sin(t*47);
      mark.material.opacity=state.flame*flicker;
      remnant.intensity=state.flame*3.3*flicker;
    },
  };
}

function makeCrown(group) {
  const crown=circle(.81,.84,'#ffd383',10);
  const gold=circle(.90,.917,'#f9e4a1');
  const orbit=circle(.93,.951,'#f6a55e',10);
  orbit.position.y=.385;
  const flare=new THREE.PointLight('#ffd181',0,4.5,2);
  flare.position.y=.87;
  const burst=plume(new THREE.OctahedronGeometry(.088,0),'#ffd584',36);
  const mark=glyph('20',false);
  group.add(crown,gold,orbit,flare,burst.mesh,mark);
  return {
    step(entry) {
      const {t,still}=entry;
      const {gate,rise,flame}=phase(entry);
      crown.material.opacity=gate*.83;
      gold.material.opacity=gate*.58;
      orbit.material.opacity=still ? 0 : gate*.7;
      crown.scale.setScalar(.71+rise*.74);
      gold.scale.setScalar(.64+rise*.72);
      crown.rotation.z=still ? 0 : t*.53;
      gold.rotation.z=still ? 0 : -t*.43;
      orbit.rotation.z=-t*.58;
      orbit.position.y=.28+rise*.36;
      orbit.scale.setScalar(.70+rise*.47);
      mark.material.opacity=flame;
      flare.intensity=gate*15;
      flecks(burst,t,still ? 0 : gate*.91,1.23,.19,false);
    },
  };
}

function dispose(group) {
  const geometries=new Set();
  const materials=new Set();
  group.traverse(obj=>{
    if (obj.geometry) geometries.add(obj.geometry);
    if (obj.material) materials.add(obj.material);
    if (obj.customDepthMaterial) materials.add(obj.customDepthMaterial);
  });
  for (const geometry of geometries) geometry.dispose();
  const textures=new Set([...materials].map(item=>item.map).filter(Boolean));
  for (const texture of textures) texture.dispose();
  for (const item of materials) item.dispose();
}

export function makeCriticalEffects({scene,dice,stage,reduced,render,isRolling,preparePreview}) {
  const message=document.querySelector('#critical-status');
  const options={maw:document.querySelector('#enable-nat-one'),crown:document.querySelector('#enable-nat-twenty')};
  const slowPreview=document.querySelector('#maw-slow');
  let webGL=true;
  let active=[];
  let generation=0;

  function clear(draw=true) {
    generation++;
    for (const entry of active) if (entry.group) {scene.remove(entry.group); dispose(entry.group);}
    active=[];
    if (draw) render();
  }
  function launch(specs,preview=false) {
    clear(false);
    if (!specs.length) {render();return;}
    const still=reduced.matches;
    const marker=generation;
    const speed=preview && specs[0].kind==='maw' && slowPreview?.checked ? .52 : 1;
    let previous=null;
    let time=0;
    active=specs.map(spec=>{
      const {x,z}=dice[spec.index].body.position;
      const group=webGL ? new THREE.Group() : null;
      if (group) {group.position.set(x,0,z);scene.add(group);}
      const effect=group ? (spec.kind==='maw' ? makeMaw(group) : makeCrown(group)) : null;
      return {...spec,x,z,group,effect,t:0,still,preview};
    });
    if (message) {
      const shown=active.map(spec=>spec.kind === 'maw' ? 'Natural 1 · The Maw' : 'Natural 20 · Star Coronation');
      message.textContent=shown.join(' · ')+(preview ? ' · Preview' : '');
    }
    if (still) {
      for (const entry of active) entry.effect?.step(entry);
      render();
      setTimeout(()=>{if (marker===generation) clear();},1650);
      return;
    }
    function frame(now) {
      if (marker!==generation) return;
      // A slow first shader frame should still show the summon and the held numeral.
      if (previous!==null) time+=speed*Math.min(.067,Math.max(0,(now-previous)/1000));
      previous=now;
      for (const entry of active) {
        entry.t=Math.min(duration[entry.kind],time);
        entry.effect?.step(entry);
      }
      render();
      if (active.some(entry=>time<duration[entry.kind])) requestAnimationFrame(frame);
      else clear();
    }
    requestAnimationFrame(frame);
  }

  for (const button of document.querySelectorAll('[data-preview-critical]')) {
    button.addEventListener('click',()=>{
      if (isRolling()) {if (message) message.textContent='Preview is available after the dice settle.';return;}
      preparePreview();
      const kind=button.dataset.previewCritical;
      launch([{kind,index:kind==='maw' ? 0 : 1}],true);
    });
  }

  stage?.addEventListener('dice-roll-start',()=>{
    if (message) message.textContent='';
  });
  return {
    clear,
    useCanvas() {webGL=false;},
    afterRoll(results) {
      const flags=Object.fromEntries(Object.entries(options).map(([key,el])=>[key,el?.checked ?? true]));
      const triggered=criticalResults(results,flags);
      launch(triggered);
      return triggered.map(item=>item.index);
    },
    darkness() {
      const entry=active.find(item=>item.kind==='maw');
      return entry ? mawPhase(entry.t,entry.still).dark : 0;
    },
    pose(index) {
      const entry=active.find(entry=>entry.index===index && entry.kind==='maw');
      if(!entry)return null;
      const pose=mawPose(entry.t,entry.still);
      if(entry.preview){
        pose.previewAmount=entry.still ? 1 : beat(entry.t,0,.21)*(1-beat(entry.t,mawTiming.returnStart,mawTiming.returnEnd));
      }
      return pose;
    },
    canvasUnder(ctx,point,size) {
      for (const entry of active) {
        if(entry.kind==='maw'){
          drawMawBelow(ctx,point,size,entry);
          continue;
        }
        const {x,z}=entry;
        const {gate,rise}=phase(entry);
        const [px,py]=point({x,y:0,z});
        ctx.save();
        ctx.globalAlpha=gate;
        ctx.strokeStyle='#f6be66';
        ctx.lineWidth=Math.max(1,size*.034);
        ctx.beginPath();
        ctx.ellipse(px,py,size*(.8+rise*.58),size*(.51+rise*.41),0,0,TAU);
        ctx.stroke();
        ctx.restore();
      }
    },

    canvasOver(ctx,point,size) {
      for (const entry of active) {
        const {x,z,kind,t,still}=entry;
        const fire=kind==='maw' ? mawFire : '#fcab3a';
        const {flame}=phase(entry);
        if(kind==='maw') drawMawAbove(ctx,point,size,entry);
        ctx.save();
        if (flame>0) {
          ctx.globalAlpha=flame;
          ctx.shadowBlur=size*.22;
          ctx.shadowColor=fire;
          ctx.fillStyle='#ffebac';
          ctx.textAlign='center';ctx.textBaseline='middle';
          ctx.font='bold '+Math.max(22,size*.77)+'px Georgia';
          ctx.fillText(kind==='maw' ? '1' : '20',...point({x,y:kind==='maw'?.72:1.14,z}));
          if (!still && kind==='crown') {
            ctx.fillStyle='#ffd479';
            for (let i=0;i<17;i++) {
              const a=i*2.399+t;
              const u=(i*.171+t*1.7)%1;
              const r=.36+u;
              const [px,py]=point({x:x+Math.cos(a)*r,y:.2+u*1.08,z:z+Math.sin(a)*r});
              ctx.fillRect(px,py,Math.max(1,size*.036),Math.max(1,size*.065));
            }
          }
        }
        ctx.restore();
      }
    },
  };
}
