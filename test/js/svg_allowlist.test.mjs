// svg_allowlist.test.mjs — the reader the picture builders use
// (tools/_svg-allowlist.mjs) must refuse anything but nested, allowed drawing
// tags, so a hostile file from the ChatGPT exchange stops the build.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readTags, allow, writeTags, wraps } from '../../tools/_svg-allowlist.mjs';

const EL = new Set(['svg', 'g', 'path', 'rect']);
const AT = new Set(['d', 'fill', 'x', 'y', 'width', 'height', 'viewBox']);
const read = (s) => { const t = readTags('t', s); allow('t', t, EL, AT, (k, v) => !/url\(/i.test(v)); return writeTags(t); };

test('plain drawing tags pass and are written back from what was read', () => {
  assert.equal(read('<svg viewBox="0 0 10 10">\n  <g><path d="M0 0h4"/><rect x="1" y="1" width="2" height="2" /></g>\n</svg>'),
    '<svg viewBox="0 0 10 10"><g><path d="M0 0h4"/><rect x="1" y="1" width="2" height="2"/></g></svg>');
});
test('script, events, text, comments, entities and broken nesting are refused', () => {
  for (const bad of [
    '<svg><script>alert(1)</script></svg>',
    '<svg><path d="M0 0" onload="alert(1)"/></svg>',
    '<svg><scr<script>ipt>alert(1)</script></svg>',
    '<svg>hello</svg>',
    '<svg><!-- x --></svg>',
    '<!DOCTYPE svg><svg></svg>',
    '<svg><path d="M0 0&#x3c;"/></svg>',
    "<svg><path d='M0 0'/></svg>",
    '<svg><path fill="javascript:alert(1)"/></svg>',
    '<svg><path fill="url(https://x)"/></svg>',
    '<svg><g></svg>',
    '<svg><g></g>',
    '<svg></g></svg>',
    '<svg><path d="M0 0" / ></svg>x',
  ]) assert.throws(() => read(bad), Error, bad);
});
test('one element has to hold the whole drawing', () => {
  const w = (s, n = 'svg') => wraps(readTags('t', s), n);
  assert.equal(w('<svg><g><path d="M0 0"/></g></svg>'), true);
  assert.equal(w('<svg/>'), false);
  assert.equal(w('<svg></svg><svg></svg>'), false);
  assert.equal(w('<svg/><path d="M0 0"/>'), false);
  assert.equal(w('<g></g>'), false);
  assert.equal(w('<g></g><path d="M0 0"/>', 'g'), false);
});
