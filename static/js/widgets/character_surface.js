/**
 * character_surface.js — the generic box renderers for the `character_surface`
 * layout block (the "big widget" character sheet). It registers default box-body
 * renderers on the dynamic-surface frame so ANY entity renders as a sheet with
 * no game system installed; a System (e.g. Draw Steel) can later override these
 * by re-registering the same box names with richer renderers.
 *
 * The frame builds the boxes and mounts the seeded schema (emitted by the Go
 * `character_surface` block); these renderers just paint each box body from the
 * seed. Loaded globally after dynamic_surface.js; a surface the page already
 * mounted paints these boxes as each renderer registers.
 *
 * The description box does NOT inline entry HTML — it mounts the shared `editor`
 * widget (same as the standard entry block), so role-aware secrets and edit
 * gating are identical. Vanilla browser JS, esbuild-validated (es2015).
 */
(function () {
  'use strict';
  if (typeof window === 'undefined' || !window.Chronicle || !Chronicle.surface) return;
  var surface = Chronicle.surface;

  function esc(v) { return Chronicle.escapeHtml(v); }

  // Identity: portrait + type. The entity name rides the box title bar, so the
  // body shows the portrait and type only (no duplicate name). When the viewer
  // may change the picture (the seed carries `picture`), the portrait is the
  // shared image-upload widget's picker, and the whole row hosts its progress
  // and error bars, which need more room than the portrait.
  surface.registerBox('char-header', function (def, d) {
    d = d || {};
    var p = d.picture;
    var img = d.image ? '<img class="cs-ch__portrait" src="' + esc(d.image) + '" alt="">' : '';
    var portrait;
    if (p && p.endpoint) {
      portrait = d.image
        ? '<button type="button" class="cs-ch__pick" data-pick aria-label="Change picture">' + img +
          '<span class="fx-chip"><i class="fa-solid fa-camera"></i> Change</span></button>'
        : '<button type="button" class="cs-ch__pick cs-ch__portrait cs-ch__portrait--empty cs-ch__portrait--add" data-pick>' +
          '<i class="fa-solid fa-camera"></i><span>Add a picture</span></button>';
    } else {
      portrait = img || '<div class="cs-ch__portrait cs-ch__portrait--empty"><i class="fa-solid fa-user"></i></div>';
    }
    var sub = esc(d.typeName || '');
    if (d.typeLabel) sub += ' · ' + esc(d.typeLabel);
    // The token is a picture of its own, made from the portrait on the Hero
    // stage (boot.js opens it from [data-hero-stage]) and saved to the page's
    // token field, so Foundry gets a token and a portrait.
    var token = (p && p.endpoint && p.token && d.image)
      ? '<button type="button" class="fx-edtab is-inline" data-hero-stage data-hero="1" data-campaign-id="' + esc(d.campaignId || '') +
        '" data-entity-id="' + esc(d.entityId || '') + '" data-name="' + esc(d.name || '') + '" data-art="' + esc(d.image) + '" data-subtitle="' + sub +
        '" aria-label="' + esc('Open the editor for ' + (d.name || '') + ': token, picture and effects') + '">Editor</button>'
      : '';
    // Without a token of its own the portrait wears a dashed empty token, and
    // a line says what Foundry uses meanwhile.
    var none = token && p.noToken;
    if (none) portrait = portrait.replace('</button>', '<span class="cb-notoken" aria-hidden="true">No token<br>yet</span></button>');
    var inner = portrait +
      '<div class="cs-ch__id">' + (sub ? '<div class="cs-ch__sub">' + sub + '</div>' : '') + token +
      (none ? '<p class="cb-notoken-line">Foundry shows the generic token until one is made.</p>' : '') + '</div>';
    if (!(p && p.endpoint)) return '<div class="cs-ch__head">' + inner + '</div>';
    var head = document.createElement('div');
    head.className = 'cs-ch__head cs-ch__head--pick';
    head.setAttribute('data-widget', 'image-upload');
    head.setAttribute('data-endpoint', p.endpoint);
    head.setAttribute('data-upload-url', p.uploadUrl || '/media/upload');
    head.setAttribute('data-csrf-token', p.csrf || '');
    head.innerHTML = inner;
    return head;
  });

  // Details: the entity's custom fields, grouped by section.
  surface.registerBox('char-attributes', function (def, d) {
    d = d || {};
    if (!d.sections || !d.sections.length) {
      return '<p class="cs-ch__empty">No details yet.</p>';
    }
    return d.sections.map(function (s) {
      var head = s.title ? '<h4 class="cs-ch__sec">' + esc(s.title) + '</h4>' : '';
      var rows = (s.fields || []).map(function (f) {
        return '<div class="cs-ch__attr"><dt>' + esc(f.label) + '</dt><dd>' + esc(f.value) + '</dd></div>';
      }).join('');
      return head + '<dl class="cs-ch__attrs">' + rows + '</dl>';
    }).join('');
  });

  // Description: mount the shared editor widget (role-aware, autosaving). Return
  // a DOM element so the frame appends it and Chronicle.mountWidgets mounts it.
  surface.registerBox('char-entry', function (def, d) {
    d = d || {};
    var e = d.editor;
    if (!e || !e.endpoint) return '<p class="cs-ch__empty">No description yet.</p>';
    var div = document.createElement('div');
    div.setAttribute('data-widget', 'editor');
    div.setAttribute('data-endpoint', e.endpoint);
    if (e.campaignId) div.setAttribute('data-campaign-id', e.campaignId);
    if (e.canEdit) div.setAttribute('data-editable', 'true');
    div.setAttribute('data-autosave', '30');
    div.setAttribute('data-csrf-token', e.csrf || '');
    return div;
  });

  injectStyles();

  function injectStyles() {
    if (document.getElementById('cs-character-surface-styles')) return;
    var c = [
      '.cs-character-surface{display:block;}',
      '.cs-ch__head{display:flex;gap:16px;align-items:center;}',
      '.cs-ch__portrait{flex:none;width:84px;height:84px;border-radius:14px;object-fit:cover;' +
        'background:var(--surface-alt,#f3f4f6);}',
      '.cs-ch__portrait--empty{display:flex;align-items:center;justify-content:center;' +
        'color:var(--surface-text-muted,#9ca3af);font-size:30px;}',
      '.cs-ch__head--pick{position:relative;min-height:96px;}',
      '.cs-ch__pick{position:relative;flex:none;padding:0;border:0;background:none;border-radius:14px;cursor:pointer;font:inherit;}',
      // The chip only labels the picker; the whole portrait is the touch target.
      '.cs-ch__pick .fx-chip{bottom:6px;height:22px;padding:0 8px;font-size:11px;pointer-events:none;}',
      '.cs-ch__pick:focus-visible{outline:2px solid var(--color-accent,#6366f1);outline-offset:2px;}',
      '.cs-ch__pick .cb-notoken{width:46px;height:46px;right:4px;top:4px;font-size:8.5px;}',
      '.cs-ch__id .cb-notoken-line{margin:6px 0 0;font-size:12px;}',
      '.cs-ch__portrait--add{flex-direction:column;gap:4px;font-size:20px;border:1px dashed var(--surface-border,#d1d5db);' +
        'transition:border-color var(--dur-micro,120ms),color var(--dur-micro,120ms);}',
      '.cs-ch__portrait--add span{font-size:11px;font-weight:600;}',
      '.cs-ch__portrait--add:hover{border-color:var(--color-accent,#6366f1);color:var(--color-accent-link, var(--color-accent,#6366f1));}',
      '.cs-ch__name{font-size:20px;font-weight:700;color:var(--surface-text,#111827);line-height:1.2;}',
      '.cs-ch__sub{margin-top:3px;font-size:13px;color:var(--surface-text-muted,#6b7280);}',
      '.cs-ch__sec{margin:10px 0 6px;font-size:11px;font-weight:600;text-transform:uppercase;' +
        'letter-spacing:.05em;color:var(--surface-text-muted,#6b7280);}',
      '.cs-ch__sec:first-child{margin-top:0;}',
      '.cs-ch__attrs{margin:0;display:grid;grid-template-columns:repeat(auto-fill,minmax(180px,1fr));gap:8px 18px;}',
      '.cs-ch__attr{display:flex;flex-direction:column;gap:1px;border-bottom:1px solid var(--surface-border,#e5e7eb);padding-bottom:6px;}',
      '.cs-ch__attr dt{font-size:11px;text-transform:uppercase;letter-spacing:.04em;color:var(--surface-text-muted,#6b7280);}',
      '.cs-ch__attr dd{margin:0;font-size:14px;color:var(--surface-text,#111827);}',
      '.cs-ch__empty{margin:0;font-size:13px;color:var(--surface-text-muted,#6b7280);font-style:italic;}'
    ].join('');
    var style = document.createElement('style');
    style.id = 'cs-character-surface-styles';
    style.textContent = c;
    (document.head || document.documentElement).appendChild(style);
  }
})();
