// Reads a drawing from the ChatGPT exchange tag by tag and writes it back out
// from what was read. Every character has to belong to a well-formed tag or to
// whitespace between tags, and tags have to nest; anything else stops the
// build. Nothing is stripped and then re-checked, because stripping is how a
// tag split across a removed piece slips through a filter.
const TAG = /<(\/?)([A-Za-z][\w:-]*)((?:\s+[\w:-]+="[^"<>]*")*)\s*(\/?)>/y;
const GAP = /\s+/y;
const ATTR = /\s+([\w:-]+)="([^"<>]*)"/g;

export function readTags(slug, svg) {
  const tags = [], open = [];
  let i = 0;
  while (i < svg.length) {
    GAP.lastIndex = i;
    if (GAP.test(svg)) { i = GAP.lastIndex; continue; }
    TAG.lastIndex = i;
    const m = TAG.exec(svg);
    if (!m) throw new Error(`${slug}: text or a malformed tag at character ${i}`);
    const tag = { close: m[1] === '/', name: m[2], attrs: [...m[3].matchAll(ATTR)].map((a) => [a[1], a[2]]), empty: m[4] === '/' };
    if (tag.close && (tag.attrs.length || tag.empty)) throw new Error(`${slug}: closing tag </${tag.name}> carries more than its name`);
    if (tag.close && open.pop() !== tag.name) throw new Error(`${slug}: </${tag.name}> does not close the open element`);
    if (!tag.close && !tag.empty) open.push(tag.name);
    tags.push(tag);
    i = TAG.lastIndex;
  }
  if (open.length) throw new Error(`${slug}: <${open[open.length - 1]}> is never closed`);
  return tags;
}

// Throws unless every element and attribute is on the lists and every value
// passes ok(name, value); quotes, ampersands and script schemes never pass.
export function allow(slug, tags, elements, attributes, ok = () => true) {
  for (const t of tags) {
    if (!elements.has(t.name)) throw new Error(`${slug}: element <${t.name}> is not allowed`);
    for (const [k, v] of t.attrs) {
      if (!attributes.has(k)) throw new Error(`${slug}: attribute ${k} is not allowed`);
      if (/['&\\]|javascript:|data:/i.test(v)) throw new Error(`${slug}: suspicious value in ${k}`);
      if (!ok(k, v)) throw new Error(`${slug}: ${k} points outside the drawing`);
    }
  }
}

export function writeTags(tags) {
  return tags.map((t) => t.close ? `</${t.name}>` : `<${t.name}${t.attrs.map(([k, v]) => ` ${k}="${v}"`).join('')}${t.empty ? '/' : ''}>`).join('');
}
