// Copied unchanged from the Chronicle Sync Foundry module (scripts/_spell-fx-textures.mjs), only the
// import paths ending in .js; change it there and copy it again (tools/copy-foundry-looks.sh).
/**
 * Picture textures for the strike spells: which files a recipe may name, where
 * they live, and the has-flags the shaders read. Pure, so the rules are tested
 * without a browser; spell-fx-strike.mjs does the loading.
 */

import { MODULE_ID } from './constants.js';

/** Sampler slots a recipe can fill: fxTex0..fxTex5 with fxHas0..fxHas5. */
export const MAX_TEXTURE_PARTS = 6;

/** Folder inside the module that holds the pictures. */
export const TEXTURE_DIR = 'assets/fx';

// Lowercase words joined by dashes, so a recipe can't reach outside the folder.
const NAME = /^[a-z0-9]+(?:-[a-z0-9]+)*\.(?:webp|png)$/;

/** Whether a recipe's part name is allowed: a plain file name ending .webp or .png. */
export function validTextureName(name) {
  return typeof name === 'string' && name.length <= 64 && NAME.test(name);
}

/** The module's URL for a texture file. */
export function textureUrl(name, moduleId = MODULE_ID) {
  return `modules/${moduleId}/${TEXTURE_DIR}/${name}`;
}

/**
 * The slots a recipe declares: one entry per slot, 0 to 5, with a URL where the
 * name is allowed and null where it isn't (that slot stays has=0). A part is a
 * file name, or {name, clamp: true} for an atlas whose cells must not wrap into
 * each other; plain names repeat, so tiling masks join up. Names past the
 * sixth are ignored.
 * @param {unknown} names  the recipe's list of parts
 * @returns {Array<{name: string, url: string, repeat: boolean}|null>}
 */
export function texturePaths(names, moduleId = MODULE_ID) {
  if (!Array.isArray(names)) return [];
  return names.slice(0, MAX_TEXTURE_PARTS).map((n) => {
    const name = typeof n === 'string' ? n : n?.name;
    if (!validTextureName(name)) return null;
    return { name, url: textureUrl(name, moduleId), repeat: !(typeof n === 'object' && n?.clamp === true) };
  });
}

/** fxHas0..fxHas5: 1 for a slot whose texture is loaded, 0 for a missing, failed or unloaded one. */
export function textureFlags(loaded) {
  const out = {};
  for (let i = 0; i < MAX_TEXTURE_PARTS; i++) out[`fxHas${i}`] = loaded?.[i] ? 1 : 0;
  return out;
}

function slots(prefix) {
  return Array.from({ length: MAX_TEXTURE_PARTS }, (_, i) => `${prefix}${i}`).join(',');
}

/** The uniform declarations every strike shader carries. */
export const TEXTURE_UNIFORMS = `uniform sampler2D ${slots('fxTex')};uniform float ${slots('fxHas')};`;

/**
 * Whether every picture a recipe declares is on the GPU, so a look drawn
 * from pictures can play. A slot whose name was refused never loads, so it
 * counts as missing; a recipe with no pictures is always ready.
 * @param {unknown} names  the recipe's list of parts
 * @param {unknown[]} loaded  per slot, truthy once that picture is on the GPU
 */
export function texturesReady(names, loaded) {
  return texturePaths(names).every((p, i) => !!p && !!loaded?.[i]);
}
