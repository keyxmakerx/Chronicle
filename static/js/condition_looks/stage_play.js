// stage_play.js: plays a hero ability's look on the Hero stage, from the hero
// to the stage's other token, with the Foundry module's own drawing (copied
// in by tools/copy-foundry-looks.sh), so the Effects tab shows what the table
// will see. The stage's foe is one grid square, as a token is on the board.
//
// It plays at Full motion only, as Foundry does for these looks; below that,
// or on a device without WebGL2, can() is false and the stage keeps its still.

import SpellStrike from './spell-fx-strike.js';
import { LEVEL1_PREFIX, BLOW_PREFIX } from './_spell-fx-strike-shader.js';
import { LEVEL1_LOOKS, LEVEL1_LENGTH, level1Clock, level1Frame, level1Uniforms } from './_spell-fx-level1.js';
import { BLOW_LENGTH, blowClock, blowFrame, blowProgram, blowUniforms } from './_spell-fx-blow.js';
import { backingScale, spellGeometry } from './_spell-fx.js';

const HERE = new URL('.', import.meta.url);
const VER = new URL(import.meta.url).search;
const PICTURES = new URL('../../img/fx/', HERE).pathname;

function motionLevel() {
  const m = document.documentElement.getAttribute('data-motion');
  if (m === 'off' || (window.matchMedia && matchMedia('(prefers-reduced-motion: reduce)').matches)) return 'off';
  return m === 'calm' ? 'calm' : 'full';
}

/** Whether a look name is one this stage can play. */
export function playable(look) {
  return LEVEL1_LOOKS.includes(look) || look === 'blade';
}

/** Whether this device and the person's motion setting let the stage play effects. */
export function can() {
  return motionLevel() === 'full' && typeof window.WebGL2RenderingContext === 'function';
}

let engine = null;
// The engine is a plain script; it is loaded once, on the first play.
function loadEngine() {
  if (window.FX) return Promise.resolve(window.FX);
  engine = engine || new Promise((resolve, reject) => {
    const s = document.createElement('script');
    s.src = '/static/js/fx/core.js' + VER;
    s.onload = () => (window.FX ? resolve(window.FX) : reject(new Error('no engine')));
    s.onerror = () => reject(new Error('the engine did not load'));
    document.head.appendChild(s);
  });
  engine.catch(() => { engine = null; });
  return engine;
}

/**
 * A player for one stage. play() resolves to false when the look could not be
 * drawn here, so the caller keeps its still picture.
 * @param {HTMLElement} scene  the stage, positioned, that the canvas covers
 */
export function player(scene) {
  let fx = null, strike = null, canvas = null, hdr = null, raf = 0, run = 0, broken = false;

  function ensure(FX) {
    if (fx) return;
    canvas = document.createElement('canvas');
    canvas.className = 'hs-play';
    canvas.setAttribute('aria-hidden', 'true');
    scene.appendChild(canvas);
    fx = new FX(canvas, { alpha: true });
    if (!fx.float) throw new Error('no float targets');
    strike = new SpellStrike(fx, FX.NOISE, { pictureUrl: (name) => PICTURES + name });
  }

  function size() {
    const r = scene.getBoundingClientRect();
    const scale = backingScale(r.width, r.height, window.devicePixelRatio || 1, 'full');
    const w = Math.max(2, Math.round(r.width * scale)), h = Math.max(2, Math.round(r.height * scale));
    if (canvas.width !== w || canvas.height !== h || !hdr) {
      if (hdr) { fx.gl.deleteTexture(hdr.tex); fx.gl.deleteFramebuffer(hdr.fbo); }
      for (const m of (fx._bloom && fx._bloom.mips) || []) { fx.gl.deleteTexture(m.tex); fx.gl.deleteFramebuffer(m.fbo); }
      fx._bloom = null;
      canvas.width = w; canvas.height = h;
      hdr = fx.target(w, h);
    }
    return { r, scale };
  }

  // Where the hero and the foe stand now, as the module reads two tokens on the board.
  function geometry(from, to, r, scale) {
    const a = from.getBoundingClientRect(), b = to.getBoundingClientRect();
    const centre = (e) => ({ x: e.left - r.left + e.width / 2, y: e.top - r.top + e.height / 2 });
    const grid = b.width || 1;
    const geo = spellGeometry({ gridSize: grid, caster: centre(a), target: centre(b), stage: { a: 1, d: 1, tx: 0, ty: 0 }, view: { w: r.width, h: r.height }, scale, rect: { left: 0, top: 0, width: r.width, height: r.height } });
    return { geo, radii: { caster: a.width / grid, target: 1 } };
  }

  function clear() {
    if (!fx) return;
    const gl = fx.gl;
    gl.bindFramebuffer(gl.FRAMEBUFFER, null);
    gl.clearColor(0, 0, 0, 0);
    gl.clear(gl.COLOR_BUFFER_BIT);
  }

  function stop() {
    run++;
    if (raf) cancelAnimationFrame(raf);
    raf = 0;
    clear();
  }

  /**
   * @param {{look: string, style: string, shape: string, from: HTMLElement, to: HTMLElement}} o
   * @returns {Promise<boolean>}
   */
  async function play(o) {
    stop();
    if (broken || !can() || !playable(o.look)) return false;
    const mine = run;
    const blade = o.look === 'blade';
    const program = blade ? BLOW_PREFIX + blowProgram('blade', o.shape) : LEVEL1_PREFIX + o.look;
    let FX;
    try { FX = await loadEngine(); } catch (err) {
      // The engine not loading may be the connection; the next play tries again.
      console.warn('Hero stage: the effects engine did not load', err);
      return false;
    }
    if (mine !== run) return true;
    try {
      ensure(FX);
      strike.prepare(program);
    } catch (err) {
      // A device that can't build the drawing won't on the next try either.
      broken = true;
      console.warn('Hero stage: the effect cannot be drawn here', err);
      return false;
    }
    await strike.whenPicturesReady(program, 4000);
    if (mine !== run) return true;
    const length = blade ? BLOW_LENGTH : LEVEL1_LENGTH, seed = 1 + Math.random() * 40;
    let last = performance.now(), t = 0;
    const frame = (now) => {
      if (mine !== run) return;
      t += Math.min((now - last) / 1000, 0.05);
      last = now;
      if (t >= length || !scene.isConnected) { stop(); return; }
      try {
        const { r, scale } = size();
        const { geo, radii } = geometry(o.from, o.to, r, scale);
        const u = blade
          ? blowUniforms(blowFrame(geo, hdr.h, radii, 'blade'), blowClock(blowProgram('blade', o.shape), t), o.style)
          : level1Uniforms(level1Frame(geo, hdr.h, radii), level1Clock(o.look, t), { look: o.look, style: o.style, shape: o.shape });
        strike.draw(program, { ...u, rt: t, seed, el: 0, res: [hdr.w, hdr.h] }, hdr);
      } catch (err) {
        console.warn('Hero stage: the effect stopped', err);
        stop();
        return;
      }
      raf = requestAnimationFrame(frame);
    };
    raf = requestAnimationFrame((now) => { last = now; frame(now); });
    return true;
  }

  function free() {
    stop();
    if (strike) strike.free();
    if (fx) {
      const gl = fx.gl;
      if (hdr) { gl.deleteTexture(hdr.tex); gl.deleteFramebuffer(hdr.fbo); }
      for (const m of (fx._bloom && fx._bloom.mips) || []) { gl.deleteTexture(m.tex); gl.deleteFramebuffer(m.fbo); }
      // Browsers keep only a few WebGL contexts; this one is let go at once rather than at collection.
      const lose = gl.getExtension('WEBGL_lose_context');
      if (lose) lose.loseContext();
    }
    if (canvas) canvas.remove();
    fx = strike = canvas = hdr = null;
  }

  return { play, stop, free };
}
