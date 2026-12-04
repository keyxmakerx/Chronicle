// Isolated proof of a renderer-owned Stage integration. A caller owns the art
// profile and sampler. Persist only an allowlisted profile identifier.
const TAU = Math.PI * 2;
const clamp = (number, low = 0, high = 1) => Math.max(low, Math.min(high, number));

function rgba(hex, alpha) {
  const n = parseInt(hex.slice(1), 16);
  return 'rgba(' + [n >> 16 & 255, n >> 8 & 255, n & 255, clamp(alpha)].join(',') + ')';
}

function radial(g, x, y, radius, color, power) {
  const r = Math.max(1, radius);
  const gradient = g.createRadialGradient(x, y, 0, x, y, r);
  gradient.addColorStop(0, rgba(color, power));
  gradient.addColorStop(.34, rgba(color, power * .48));
  gradient.addColorStop(.73, rgba(color, power * .09));
  gradient.addColorStop(1, rgba(color, 0));
  g.fillStyle = gradient;
  g.fillRect(x - r, y - r, r * 2, r * 2);
}

function mote(g, point) {
  radial(g, point.x, point.y, point.radius, point.c, point.k * .83);
  g.fillStyle = rgba(point.c, point.k);
  g.beginPath();
  g.arc(point.x, point.y, Math.max(.6, point.radius * .15), 0, TAU);
  g.fill();
}

function makeSurface(width, height) {
  const canvas = document.createElement('canvas');
  canvas.width = width;
  canvas.height = height;
  return canvas.getContext('2d');
}

function ready(image) {
  return image && image.width > 0 && image.height > 0 && (!('complete' in image) || image.complete && image.naturalWidth > 0);
}

function validate(profile) {
  if (!profile || !ready(profile.body) || !Array.isArray(profile.display) || profile.display.length !== 2 ||
      profile.display.some(size => !Number.isFinite(size) || size <= 0)) return false;
  const {width, height} = profile.body;
  if (width > 512 || height > 512) return false;
  const same = image => ready(image) && image.width === width && image.height === height;
  if (profile.aperture && !same(profile.aperture)) return false;
  return (profile.receivers || []).length <= 4 && (profile.receivers || []).every(
    ({mask, normal, at}) => same(mask) && normal?.length === 2 && at?.length === 2 &&
      normal.every(Number.isFinite) && at.every(Number.isFinite),
  );
}

function clear(g) {
  g.globalCompositeOperation = 'source-over';
  g.globalAlpha = 1;
  g.clearRect(0, 0, g.canvas.width, g.canvas.height);
}

export function createItemScene(profile, emit) {
  if (!validate(profile) || typeof emit !== 'function') return null;
  const {width, height} = profile.body;
  const [displayWidth, displayHeight] = profile.display;
  const object = makeSurface(width, height);
  const scratch = makeSurface(width, height);
  const irradiance = makeSurface(width, height);

  function drawPass(g, state, plane) {
    g.save();
    g.globalCompositeOperation = 'lighter';
    state.motes.filter(point => point.plane === plane).forEach(point => mote(g, point));
    g.restore();
  }

  function drawGround(g, state) {
    const {floorY} = state;
    if (!state.lights.length) return;
    g.save();
    g.beginPath();
    g.rect(0, floorY, state.width, Math.max(0, state.height - floorY));
    g.clip();
    g.globalCompositeOperation = 'lighter';
    for (const light of state.lights) {
      const y = floorY + 15;
      const spread = clamp(47 + Math.abs(floorY - light.y) * .54, 45, 118);
      g.save();
      g.translate(light.x, y);
      g.scale(1, .24);
      radial(g, 0, 0, spread, light.c, light.k * .23);
      g.restore();
    }
    g.restore();
  }

  function drawItem(g, state) {
    clear(object);
    object.drawImage(profile.body, 0, 0);
    clear(irradiance);

    for (const light of state.lights) {
      const local = state.local(light.x, light.y);
      for (const receiver of profile.receivers || []) {
        const [cx, cy] = receiver.at;
        const dx = local.x - cx;
        const dy = local.y - cy;
        const length = Math.hypot(dx, dy);
        const cosine = clamp((dx * receiver.normal[0] + dy * receiver.normal[1]) / Math.max(length, 1));
        const attenuation = 1 / (1 + length * length / (width * width * .36));
        const power = light.k * cosine * attenuation * 1.15;
        if (power < .01) continue;
        // The authored side mask says where light may strike. Its intensity is
        // recomputed from the current emitter, including falloff and facing.
        clear(scratch);
        radial(scratch, local.x, local.y, width * 1.3, light.c, power);
        scratch.globalCompositeOperation = 'destination-in';
        scratch.drawImage(receiver.mask, 0, 0);
        irradiance.globalCompositeOperation = 'lighter';
        irradiance.drawImage(scratch.canvas, 0, 0);
      }
    }
    object.globalCompositeOperation = 'source-atop';
    object.drawImage(irradiance.canvas, 0, 0);
    object.globalCompositeOperation = 'source-over';

    // The aperture is an artist mask for the cavity, distinct from the frame's
    // exterior transparency. Inside motes can't leak onto the ribs or backdrop.
    if (profile.aperture && state.motes.some(point => point.plane === 'inside')) {
      clear(scratch);
      scratch.globalCompositeOperation = 'lighter';
      for (const point of state.motes) {
        if (point.plane !== 'inside') continue;
        const local = state.local(point.x, point.y);
        mote(scratch, {...point, ...local, radius: point.radius * width / (displayWidth * state.scale)});
      }
      scratch.globalCompositeOperation = 'destination-in';
      scratch.drawImage(profile.aperture, 0, 0);
      object.globalCompositeOperation = 'lighter';
      object.drawImage(scratch.canvas, 0, 0);
    }

    g.drawImage(object.canvas, -displayWidth / 2, -displayHeight / 2, displayWidth, displayHeight);
    return true;
  }

  return {
    sample(stage, pose, target, motion) {
      const scale = pose.s * 1.45;
      const angle = pose.rot + (pose.spin ? pose.spin * Math.sin(stage.t * 6) * .15 : 0);
      const sn = Math.sin(angle);
      const cs = Math.cos(angle);
      const local = (x, y) => {
        const dx = (x - pose.x) / scale;
        const dy = (y - pose.y) / scale;
        return {x: width * (.5 + (dx * cs + dy * sn) / displayWidth),
          y: height * (.5 + (-dx * sn + dy * cs) / displayHeight)};
      };
      const frame = {
        anchor: stage.anchor(), target, x: pose.x, y: pose.y, motion,
        mode: stage.mode, age: stage.mt, time: stage.t, timing: stage.timing(),
        tint: stage.look?.color || '#ffd096',
      };
      const drawn = motion === 'off' ? null : emit(frame);
      const lights = (drawn?.lights || []).slice(0, 3);
      const motes = (drawn?.motes || []).slice(0, 32);
      return {lights, motes, local, scale, width: stage.W, height: stage.H, floorY: 392};
    },
    drawGround,
    drawRear(g, state) { drawPass(g, state, 'rear'); },
    drawItem,
    drawFront(g, state) { drawPass(g, state, 'front'); },
  };
}
