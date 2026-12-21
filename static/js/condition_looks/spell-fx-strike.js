// Copied unchanged from the Chronicle Sync Foundry module (scripts/spell-fx-strike.mjs), only the
// import paths ending in .js; change it there and copy it again (tools/copy-foundry-looks.sh).
/**
 * Draws a comet, a lance, the painted bolt, a blast or a spray (_spell-fx-strike-shader.mjs) through Chronicle's
 * effects engine: one picture pass, one pass of instanced sprites for embers,
 * smoke and chips laid over it, a dark hole kept black against its
 * own glow, then the engine's finish with the alpha kept, so the board shows
 * through. Nothing here knows Foundry: spell-fx.mjs places it on the board,
 * and tools/render-spell-fx.mjs draws it the same way in a headless browser.
 */

import { NOISE_BAKE, VOID_CUT, VOID_FIX, strikeShaders } from './_spell-fx-strike-shader.js';
import { MAX_TEXTURE_PARTS, textureFlags, texturePaths, texturesReady } from './_spell-fx-textures.js';

/** The finish the approved page used, less its vignette, grain and fringe, which belong to a framed picture. */
const FINISH = { alpha: true, bloom: 0.085, vig: 0, grain: 0, fringe: 0 };


/**
 * A picture onto the GPU as its bytes are: no colour-space conversion and no
 * premultiplying, because packed masks keep one mask per channel and either
 * would bleed them together. Mipmapped, because fine veins shimmer without.
 */
function uploadPicture(gl, img, repeat) {
  const t = gl.createTexture();
  gl.bindTexture(gl.TEXTURE_2D, t);
  gl.pixelStorei(gl.UNPACK_COLORSPACE_CONVERSION_WEBGL, gl.NONE);
  gl.pixelStorei(gl.UNPACK_PREMULTIPLY_ALPHA_WEBGL, false);
  gl.pixelStorei(gl.UNPACK_FLIP_Y_WEBGL, false);
  gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, gl.RGBA, gl.UNSIGNED_BYTE, img);
  gl.pixelStorei(gl.UNPACK_COLORSPACE_CONVERSION_WEBGL, gl.BROWSER_DEFAULT_WEBGL);
  const wrap = repeat ? gl.REPEAT : gl.CLAMP_TO_EDGE;
  gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_S, wrap);
  gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_T, wrap);
  gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.LINEAR);
  gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.LINEAR_MIPMAP_LINEAR);
  gl.generateMipmap(gl.TEXTURE_2D);
  return t;
}

export default class SpellStrike {
  /**
   * @param {object} fx  an FX engine on the canvas the spell is drawn to
   * @param {string} NOISE  the engine's noise functions (FX.NOISE)
   * @param {{pictureUrl?: (name: string) => string}} [opts]  where a picture
   *   file is fetched from; Chronicle plays these looks too and serves them
   *   from its own folder, the module from its own.
   */
  constructor(fx, NOISE, opts = {}) {
    this.fx = fx;
    this.NOISE = NOISE;
    this.pictureUrl = typeof opts.pictureUrl === 'function' ? opts.pictureUrl : null;
    this.progs = {};
    this.nz = null;
    this.spare = null;
    // Pictures by file name, shared by every look that names them; each look keeps its slot list.
    this.files = new Map();
    this.slots = {};
    this.blank = null;
  }

  /** Build a look's programs now, so the first frame of a cast doesn't stall on them. */
  prepare(look) {
    const fx = this.fx;
    if (!this.nz) {
      this.nz = fx.target(512, 512, { bytes: true, repeat: true });
      fx.draw(fx.prog(this.NOISE + NOISE_BAKE), this.nz, {});
    }
    if (!this.progs[look]) {
      const s = strikeShaders(look, this.NOISE);
      this.progs[look] = { scene: fx.prog(s.scene), parts: fx.prog(s.partFS, s.partVS), count: s.count, textures: s.textures, voidFix: s.voidFix };
      this.loadPictures(look, s.textures);
    }
    return this.progs[look];
  }

  /**
   * Start loading a look's picture textures, once per file. Never awaited and
   * never throwing: a slot reads as loaded only when its image is on the GPU,
   * so until then (or if it fails) the effect draws its code-only version.
   */
  loadPictures(look, names) {
    const paths = texturePaths(names).map((p) => (p && this.pictureUrl ? { ...p, url: this.pictureUrl(p.name) } : p));
    this.slots[look] = paths;
    for (const path of paths) {
      if (!path || this.files.has(path.name)) continue;
      const file = { tex: null, done: false, waiters: [] };
      this.files.set(path.name, file);
      const settle = () => { file.done = true; for (const w of file.waiters.splice(0)) w(); };
      if (typeof Image === 'undefined') { settle(); continue; }
      try {
        const img = new Image();
        img.decoding = 'async';
        img.onload = () => {
          try {
            // A free() while the file was loading drops it; don't resurrect it.
            if (this.files.get(path.name) === file) file.tex = uploadPicture(this.fx.gl, img, path.repeat);
          } catch { /* slot stays has=0 */ }
          settle();
        };
        img.onerror = settle;
        img.src = path.url;
      } catch { settle(); }
    }
  }

  /** Per slot of a look, its picture on the GPU, or null. */
  loaded(look) {
    return (this.slots[look] || []).map((p) => (p && this.files.get(p.name)?.tex) || null);
  }

  /** Whether every picture a look declares is loaded (true for a look with none). */
  picturesReady(look) {
    return texturesReady(this.progs[look]?.textures ?? [], this.loaded(look));
  }

  /**
   * Resolves once a look's pictures have all loaded or failed, or after `ms`,
   * whichever is first, to whether they are all ready.
   */
  whenPicturesReady(look, ms) {
    const pending = (this.slots[look] || []).map((p) => p && this.files.get(p.name)).filter((f) => f && !f.done);
    if (!pending.length) return Promise.resolve(this.picturesReady(look));
    return new Promise((resolve) => {
      let left = pending.length;
      const finish = () => { clearTimeout(timer); resolve(this.picturesReady(look)); };
      const timer = setTimeout(finish, ms);
      for (const f of pending) f.waiters.push(() => { if (--left === 0) finish(); });
    });
  }

  /** fxTex0..5 and fxHas0..5 for a look: a loaded picture, or a 1x1 stand-in with has=0. */
  pictureUniforms(look) {
    const slots = this.loaded(look);
    const u = textureFlags(slots);
    for (let i = 0; i < MAX_TEXTURE_PARTS; i++) {
      if (slots[i]) u[`fxTex${i}`] = slots[i];
      else {
        try { this.blank ??= this.fx.tex(1, 1, { bytes: true }); u[`fxTex${i}`] = this.blank; } catch { /* sampler stays unbound */ }
      }
    }
    return u;
  }

  /**
   * One frame into `hdr`, then finished onto the canvas.
   * @param {string} look  a program strikeShaders knows (strikeProgram names a spell's)
   * @param {object} u  the frame's uniforms: strikeFrame's, plus t, rt, seed, el and res
   * @param {{w: number, h: number}} hdr  a float target the canvas's size
   */
  draw(look, u, hdr) {
    const fx = this.fx, gl = fx.gl, pr = this.prepare(look);
    const uniforms = { ...u, nz: this.nz, ...this.pictureUniforms(look) };
    fx.draw(pr.scene, hdr, uniforms);
    fx.use(pr.parts, hdr, uniforms);
    gl.enable(gl.BLEND);
    gl.blendFunc(gl.ONE, gl.ONE_MINUS_SRC_ALPHA);
    // Alpha takes the larger of the two, so a sprite never wears away the mark above 1 that keeps a hole black.
    gl.blendEquationSeparate(gl.FUNC_ADD, gl.MAX);
    gl.drawArraysInstanced(gl.TRIANGLE_STRIP, 0, 4, pr.count);
    gl.blendEquation(gl.FUNC_ADD);
    gl.disable(gl.BLEND);
    if (pr.voidFix && u.el === 2) this.keepHoleBlack(hdr);
    fx.finish(hdr, { ...FINISH, t: u.rt });
  }

  /** A dark hole (the lance's, the blast's, the spray's): take out the glow its bright rim would bloom into it. */
  keepHoleBlack(hdr) {
    const fx = this.fx;
    if (!this.cut) { this.cut = fx.prog(VOID_CUT); this.fix = fx.prog(VOID_FIX); }
    if (!this.spare || this.spare.w !== hdr.w || this.spare.h !== hdr.h) {
      this.freeSpare();
      this.spare = fx.target(hdr.w, hdr.h);
    }
    fx.draw(this.cut, this.spare, { s: hdr });
    fx.draw(this.fix, hdr, { s: this.spare, b: fx.bloom(this.spare), bloom: FINISH.bloom });
  }

  freeSpare() {
    if (!this.spare) return;
    this.fx.gl.deleteTexture(this.spare.tex);
    this.fx.gl.deleteFramebuffer(this.spare.fbo);
    this.spare = null;
  }

  /** Let go of what this made; the context itself belongs to the caller. */
  free() {
    const gl = this.fx.gl;
    this.freeSpare();
    if (this.nz) { gl.deleteTexture(this.nz.tex); gl.deleteFramebuffer(this.nz.fbo); this.nz = null; }
    for (const p of Object.values(this.progs)) { gl.deleteProgram(p.scene.p); gl.deleteProgram(p.parts.p); }
    this.progs = {};
    for (const f of this.files.values()) if (f.tex) gl.deleteTexture(f.tex);
    this.files = new Map();
    this.slots = {};
    if (this.blank) { gl.deleteTexture(this.blank); this.blank = null; }
  }
}
