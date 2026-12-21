#!/usr/bin/env node
// build-sky-shaders.mjs regenerates static/js/widgets/sky_shaders.js from the
// readable GLSL in static/js/widgets/sky_shaders/ (common.glsl, painted.glsl
// and real.glsl, which painted.glsl includes). The page loads the .js
// (Chronicle has no JS build step, and the Foundry module vendors it
// unchanged), so the generated file stays committed.
//
// Usage: node tools/build-sky-shaders.mjs           rewrite sky_shaders.js
//        node tools/build-sky-shaders.mjs --check   exit 1 when it is stale
import { readFileSync, writeFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import path from 'node:path';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const dir = path.join(root, 'static/js/widgets');
const out = path.join(dir, 'sky_shaders.js');

const HEADER = `/*
 * sky_shaders.js — the painted sky's GLSL (window.SkyShaders): the signed
 * sky pane mockup's shaders (#763, #842) in the deeper look signed on #895
 * (darker nights, pinpoint twinkling stars, a grainy star band, rounder
 * moons, firmer colour), with the storms, sun and blood moon signed on
 * #929 (a photographic sun, real-looking lightning, moonlit storm cloud, a
 * blood moon made of blood). "common" holds the uniforms and shared helpers,
 * "painted" the sky itself, with real.glsl (the realistic sky) joined in;
 * sky_gl.js joins common and painted into one fragment shader.
 */
`;

// Non-ASCII is escaped so the generated file stays plain ASCII.
const lit = (s) => JSON.stringify(s).replace(/[^\x00-\x7f]/g, (c) =>
  '\\u' + c.charCodeAt(0).toString(16).padStart(4, '0'));
const glsl = (n) => readFileSync(path.join(dir, 'sky_shaders', n + '.glsl'), 'utf8');
// painted.glsl names where real.glsl (the realistic sky's own drawing) goes with
// one //@include line, since it needs the helpers above that line and is read by main().
const painted = glsl('painted').replace('//@include real', () => glsl('real'));

const built = HEADER + 'window.SkyShaders = {\n' +
  '  common: ' + lit(glsl('common')) + ',\n' +
  '  painted: ' + lit(painted) + '\n};\n';

if (process.argv.includes('--check')) {
  if (readFileSync(out, 'utf8') !== built) {
    console.error('static/js/widgets/sky_shaders.js is stale: run node tools/build-sky-shaders.mjs');
    process.exit(1);
  }
  console.log('sky_shaders.js is up to date');
} else {
  writeFileSync(out, built);
}
