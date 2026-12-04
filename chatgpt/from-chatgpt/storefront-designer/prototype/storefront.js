import {nativeFront, normalizeDesign, parsePreset, presetInfo, presets} from './presets.js';
import {drawStorefront} from './render.js';

const labels = {
  roof: {hipped: 'Low hipped roof', gable: 'Tall gable', parapet: 'Stepped parapet'},
  windows: {sash: 'Divided sash', leaded: 'Leaded diamonds', plate: 'Plate glass'},
  entry: {arch: 'Recessed arch', square: 'Framed door', double: 'Double doors'},
  masonry: {sandstone: 'Sandstone', brick: 'Brickwork', limewash: 'Limewashed plaster', timber: 'Half timbering'},
  sign: {hang: 'Hanging sign', board: 'Fascia board', banner: 'Cloth banner'},
  awning: {none: 'No awning', plain: 'Plain canvas', stripe: 'Striped canvas'},
  closed: {shutters: 'Shutters', curtains: 'Curtains', boards: 'Boards', board: 'Closed sign', dark: 'Dark window'},
  icon: {'': 'None', bottle: 'Bottle', sword: 'Sword', scroll: 'Scroll', gem: 'Gem', bread: 'Bread', shield: 'Shield', hammer: 'Hammer', herb: 'Herb'},
};

const materialMap = {sandstone: 'stone', brick: 'stone', limewash: 'plaster', timber: 'timber'};

function select(group, field, caption) {
  const choices = Object.entries(labels[field]).map(([value, text]) => `<option value="${value}">${text}</option>`).join('');
  return `<label class="sf-field"><span>${caption}</span><select data-sf-field="${group}.${field}">${choices}</select></label>`;
}

function color(field, caption) {
  return `<label class="sf-field sf-color"><span>${caption}</span><span class="sf-color-input"><input type="color" data-sf-field="front.${field}"><output aria-hidden="true"></output></span></label>`;
}

function markup(id) {
  const buttons = Object.entries(presets).map(([key, initial]) => `<button type="button" class="sf-preset" data-sf-preset="${key}" aria-pressed="false">
    <span class="sf-thumb" aria-hidden="true">${drawStorefront(initial, {id: id + '-thumb-' + key})}</span>
    <span>${presetInfo[key].label}</span>
  </button>`).join('');
  return `
    <div class="sf-presets" role="group" aria-label="Storefront presets">${buttons}</div>
    <div class="sf-designer">
      <div class="sf-board">
        <div class="sf-view" data-sf-open="true"><div data-sf-preview></div></div>
        <div class="sf-caption">
          <div><h3 data-sf-title></h3><p data-sf-description></p></div>
          <label class="sf-check"><input type="checkbox" data-sf-open-control checked><span>Shop open</span></label>
        </div>
        <div class="sf-downloads">
          <button type="button" class="small-action sf-main-download" data-sf-download="svg">Download SVG</button>
          <button type="button" class="small-action" data-sf-download="preset">Export preset</button>
          <button type="button" class="small-action" data-sf-download="native">Export Chronicle JSON</button>
        </div>
      </div>
      <form class="sf-form" autocomplete="off">
        <fieldset><legend>Architecture</legend>
          <div class="sf-fields">
            ${select('architecture', 'roof', 'Roof')}
            ${select('architecture', 'windows', 'Windows')}
            ${select('architecture', 'entry', 'Entry')}
            ${select('architecture', 'masonry', 'Masonry')}
          </div>
        </fieldset>
        <fieldset><legend>Shop fittings</legend>
          <label class="sf-field sf-word"><span>Sign text</span><input type="text" data-sf-field="front.words"></label>
          <div class="sf-fields">
            ${select('front', 'sign', 'Sign')}
            ${select('front', 'awning', 'Awning')}
            ${select('front', 'icon', 'Sign symbol')}
            ${select('front', 'closed', 'Closed look')}
          </div>
        </fieldset>
        <fieldset><legend>Palette</legend>
          <div class="sf-colors">
            ${color('colour', 'Wall')}
            ${color('trim', 'Trim')}
            ${color('awningColour', 'Canvas')}
          </div>
        </fieldset>
        <div class="sf-form-footer">
          <button type="button" class="small-action" data-sf-import>Import preset</button>
          <input type="file" accept=".json,application/json" data-sf-file hidden>
          <label class="sf-check"><input type="checkbox" data-sf-field="front.lamp"><span>Door lantern</span></label>
        </div>
      </form>
    </div>
    <p class="sf-status" role="status" data-sf-status></p>`;
}

function download(fileName, body, mime) {
  const url = URL.createObjectURL(new Blob([body], {type: mime}));
  const link = document.createElement('a');
  link.href = url;
  link.download = fileName;
  document.body.append(link);
  link.click();
  link.remove();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}

let nextId = 1;

export function mountStorefront(root) {
  const id = 'designer' + nextId++;
  root.innerHTML = markup(id);
  const form = root.querySelector('form');
  const fields = [...root.querySelectorAll('[data-sf-field]')];
  const preview = root.querySelector('[data-sf-preview]');
  const openToggle = root.querySelector('[data-sf-open-control]');
  const upload = root.querySelector('[data-sf-file]');
  const status = root.querySelector('[data-sf-status]');
  const presetButtons = [...root.querySelectorAll('[data-sf-preset]')];
  let design = normalizeDesign(presets.market);
  let open = true;

  function draw() {
    preview.innerHTML = drawStorefront(design, {id: id + '-preview', open});
    preview.parentElement.dataset.sfOpen = String(open);
    root.querySelector('[data-sf-title]').textContent = design.front.words || presetInfo[design.architecture.layout].label;
    root.querySelector('[data-sf-description]').textContent = presetInfo[design.architecture.layout].detail;
  }

  function populate() {
    for (const element of fields) {
      const [section, key] = element.dataset.sfField.split('.');
      const value = design[section][key];
      if (element.type === 'checkbox') element.checked = value;
      else if (element.type === 'color') {
        element.value = value || (key === 'awningColour' ? design.front.trim || '#694f43' : '#694f43');
        element.nextElementSibling.textContent = element.value;
      } else element.value = value ?? '';
    }
    for (const button of presetButtons) {
      button.setAttribute('aria-pressed', String(button.dataset.sfPreset === design.architecture.layout));
    }
    openToggle.checked = open;
    draw();
  }

  function filenames() {
    return (design.front.words || presetInfo[design.architecture.layout].label)
      .trim().toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '') || 'storefront';
  }

  // Text input and colour drags draw immediately. Other inputs commit once.
  function updateFromField(element) {
    if (!fields.includes(element)) return;
    const [section, key] = element.dataset.sfField.split('.');
    let value = element.type === 'checkbox' ? element.checked : element.value;
    if (key === 'words') {
      const fixed = [...value].slice(0, 24).join('');
      if (fixed !== value) element.value = fixed;
      value = fixed;
    }
    const candidate = {...design, [section]: {...design[section], [key]: value}};
    if (key === 'masonry') candidate.front = {...design.front, style: materialMap[value]};
    if (key === 'trim') candidate.front.shutterColour = value;
    try {
      design = normalizeDesign(candidate);
      if (element.type === 'color') element.nextElementSibling.textContent = value;
      status.textContent = '';
      draw();
    } catch (error) {
      status.textContent = error.message;
    }
  }

  form.addEventListener('submit', event => event.preventDefault());
  form.addEventListener('input', event => {
    if (event.target.type === 'text' || event.target.type === 'color') updateFromField(event.target);
  });
  form.addEventListener('change', event => {
    if (event.target.type !== 'text') updateFromField(event.target);
  });

  openToggle.addEventListener('change', () => {
    open = openToggle.checked;
    draw();
  });
  presetButtons.forEach(button => button.addEventListener('click', () => {
    design = normalizeDesign(presets[button.dataset.sfPreset]);
    status.textContent = `Loaded ${presetInfo[design.architecture.layout].label}.`;
    populate();
  }));

  root.querySelector('[data-sf-import]').addEventListener('click', () => upload.click());
  upload.addEventListener('change', async () => {
    const file = upload.files[0];
    if (!file) return;
    try {
      if (file.size > 4096) throw new Error('The designer preset exceeds 4 KB.');
      design = parsePreset(await file.text());
      populate();
      status.textContent = 'Storefront preset loaded.';
    } catch (error) {
      status.textContent = error.message;
    } finally {
      upload.value = '';
    }
  });
  root.querySelector('[data-sf-download="svg"]').addEventListener('click', () => {
    download(filenames() + '.svg', drawStorefront(design, {open}), 'image/svg+xml');
    status.textContent = 'Storefront SVG downloaded.';
  });
  root.querySelector('[data-sf-download="preset"]').addEventListener('click', () => {
    download(filenames() + '-preset.json', JSON.stringify(design, null, 2) + '\n', 'application/json');
    status.textContent = 'Designer preset downloaded.';
  });
  root.querySelector('[data-sf-download="native"]').addEventListener('click', () => {
    download(filenames() + '-chronicle.json', JSON.stringify(nativeFront(design.front), null, 2) + '\n', 'application/json');
    status.textContent = 'Chronicle storefront JSON downloaded.';
  });

  populate();
}

const mount = document.querySelector('#storefront-mount');
if (mount) mountStorefront(mount);
