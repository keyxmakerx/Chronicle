export const nativeFields = {
  style: ['timber', 'stone', 'plaster', 'painted'],
  awning: ['none', 'plain', 'stripe'],
  sign: ['hang', 'board', 'banner'],
  icon: ['', 'bottle', 'sword', 'scroll', 'gem', 'bread', 'shield', 'hammer', 'herb'],
  closed: ['shutters', 'curtains', 'boards', 'board', 'dark'],
};

export const architectureFields = {
  layout: ['market', 'canal', 'corner'],
  roof: ['hipped', 'gable', 'parapet'],
  windows: ['sash', 'leaded', 'plate'],
  entry: ['arch', 'square', 'double'],
  masonry: ['sandstone', 'brick', 'limewash', 'timber'],
};

const descriptions = {
  market: {
    label: 'Market Bakery',
    detail: 'Low stone eaves, a broad display window, and a recessed side door.',
  },
  canal: {
    label: 'Canal Apothecary',
    detail: 'A narrow canal-side house with a tall gable and timber upper floor.',
  },
  corner: {
    label: 'Corner Ironmonger',
    detail: 'A brick corner shop with loading doors and a deeper return wall.',
  },
};

export const designSchema = 'chronicle-storefront-workbench';
export const designVersion = 1;

function preset(layout, front, architecture) {
  return {
    schema: designSchema,
    version: designVersion,
    front: {
      ...front,
      lamp: true,
      closed: 'shutters',
      shutterColour: front.trim,
    },
    architecture: {layout, ...architecture},
  };
}

export const presets = {
  market: preset('market', {
    style: 'stone', colour: '#a68562', trim: '#75463d',
    awning: 'stripe', awningColour: '#713f3b', sign: 'board',
    words: 'Hearth & Grain', icon: 'bread', wares: ['bread', 'bread', 'bottle'],
  }, {roof: 'hipped', windows: 'sash', entry: 'arch', masonry: 'sandstone'}),
  canal: preset('canal', {
    style: 'timber', colour: '#a59b76', trim: '#375d52',
    awning: 'none', awningColour: '#41685a', sign: 'hang',
    words: 'Moss & Mortar', icon: 'herb', wares: ['bottle', 'herb', 'scroll'],
  }, {roof: 'gable', windows: 'leaded', entry: 'square', masonry: 'timber'}),
  corner: preset('corner', {
    style: 'stone', colour: '#985d52', trim: '#365e6a',
    awning: 'plain', awningColour: '#415b65', sign: 'board',
    words: 'Needle & Nail', icon: 'hammer', wares: ['hammer', 'shield'],
  }, {roof: 'parapet', windows: 'plate', entry: 'double', masonry: 'brick'}),
};

export const presetInfo = descriptions;
const nativeColourFields = ['colour', 'trim', 'awningColour', 'shutterColour', 'curtainColour'];
const colour = /^#[0-9a-f]{6}$/i;
const controls = /\p{Cc}/u;
const acceptedWares = nativeFields.icon.slice(1);
const nativeKeys = new Set([
  ...Object.keys(nativeFields), ...nativeColourFields, 'words', 'closedNote', 'wares', 'lamp',
]);

function objectLike(value) {
  return Boolean(value) && typeof value === 'object' && !Array.isArray(value);
}

function pick(string, options, field) {
  if (!options.includes(string)) throw new Error(`Choose a supported value for ${field}.`);
  return string;
}

function colourValue(raw, field, required = false) {
  if (!required && (raw === undefined || raw === '')) return '';
  if (typeof raw !== 'string' || !colour.test(raw)) throw new Error(`Use a six-digit hex colour for ${field}.`);
  return raw.toLowerCase();
}

function plainText(raw, limit, field) {
  if (raw === undefined) return '';
  if (typeof raw !== 'string') throw new Error(`Use plain text for ${field}.`);
  const text = raw.trim();
  if ([...text].length > limit || controls.test(text)) throw new Error(`${field} must be ${limit} plain characters or fewer.`);
  return text;
}

// Mirrors the public ShopFront payload. The renderer-only architecture never
// leaks into this export, whose Go decoder rejects unknown fields.
export function nativeFront(input) {
  if (!objectLike(input) || Object.keys(input).some(key => !nativeKeys.has(key))) throw new Error('Invalid storefront fields.');
  const front = {};
  for (const [field, options] of Object.entries(nativeFields)) {
    front[field] = pick(input[field] ?? (field === 'icon' ? '' : null), options, field);
  }
  for (const field of nativeColourFields) {
    const value = colourValue(input[field], field, field === 'colour');
    if (value) front[field] = value;
  }
  const words = plainText(input.words, 24, 'Sign text');
  const note = plainText(input.closedNote, 26, 'Closed note');
  if (words) front.words = words;
  if (note) front.closedNote = note;
  if (!Array.isArray(input.wares) || input.wares.length > 3 || input.wares.some(ware => !acceptedWares.includes(ware))) {
    throw new Error('Choose up to three supported wares.');
  }
  if (typeof input.lamp !== 'boolean') throw new Error('Lamp visibility must be true or false.');
  front.wares = [...input.wares];
  front.lamp = input.lamp;
  return front;
}

export function normalizeDesign(input) {
  if (!objectLike(input) || input.schema !== designSchema || input.version !== designVersion) {
    throw new Error('Choose a storefront designer JSON preset.');
  }
  if (!objectLike(input.architecture) ||
      Object.keys(input.architecture).some(key => !Object.hasOwn(architectureFields, key))) {
    throw new Error('Invalid architectural fields.');
  }
  const architecture = {};
  for (const [field, options] of Object.entries(architectureFields)) {
    architecture[field] = pick(input.architecture[field], options, field);
  }
  return {schema: designSchema, version: designVersion, front: nativeFront(input.front), architecture};
}

export function parsePreset(text) {
  if (new TextEncoder().encode(text).length > 4096) throw new Error('The designer preset exceeds 4 KB.');
  let input;
  try {
    input = JSON.parse(text);
  } catch {
    throw new Error('The file could not be read as JSON.');
  }
  return normalizeDesign(input);
}
