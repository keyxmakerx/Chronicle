/**
 * customize_templates.js: a category's Starting text tab in Customize.
 *
 * Lists the campaign's content templates (the text a new page can start
 * with) with the draft's "templates" section laid over them. Nothing is
 * written until the owner presses Save on the one save bar. Section shape,
 * applied by internal/app/customize_templates.go:
 *
 *   { items: { "<id>": { name, description, icon, content_json, content_html, delete },
 *              "new-<slug>": { new, name, description, icon, content_json, content_html } },
 *     _changes: [{ label, href }] }
 *
 * An existing template's item holds only what differs from what is saved.
 *
 * Writing one uses the page editor itself (editor.js, data-local): the words
 * go into the draft as they are typed, so there is nothing to lose by
 * leaving, and the bar's Undo and Discard change the open text too.
 *
 * Config attributes:
 *   data-campaign-id  -- the campaign
 *   data-href         -- this tab's address, for the save bar's lines
 */
(function () {
  'use strict';

  var SECTION = 'templates';
  var ICONS = [
    ['fa-file-lines', 'File'], ['fa-scroll', 'Scroll'], ['fa-user', 'Person'], ['fa-location-dot', 'Location'],
    ['fa-list-check', 'Checklist'], ['fa-dragon', 'Dragon'], ['fa-shield-halved', 'Shield'], ['fa-book', 'Book'],
    ['fa-map', 'Map'], ['fa-crown', 'Crown'], ['fa-skull', 'Skull'], ['fa-wand-magic-sparkles', 'Magic']
  ];
  var BLANK_JSON = '{"type":"doc","content":[{"type":"paragraph"}]}';
  var BLANK_HTML = '<p></p>';
  var UNTITLED = 'Untitled starting text';
  // What the server takes: bytes of the text's JSON and of its HTML.
  var MAX_JSON = 102400, MAX_HTML = 65535;
  // A pause this short still counts as the same typing.
  var KEEP_MS = 150;
  var KEYS = ['name', 'description', 'icon', 'content_json', 'content_html'];

  function esc(s) { return Chronicle.escapeHtml(s); }
  function clone(o) { return JSON.parse(JSON.stringify(o)); }
  function bytes(t) { return new TextEncoder().encode(t).length; }
  function icon(i) { return /^fa-[a-z0-9-]+$/.test(i || '') ? esc(i) : 'fa-file-lines'; }

  Chronicle.register('customize-templates', {
    init: function (el, config) {
      var campaignId = config.campaignId || el.getAttribute('data-campaign-id') || '';
      var HREF = el.getAttribute('data-href') || '';
      var saved = [], loading = true, failed = false;
      // The text being written, or null: { key: its key ('' until a new one
      // has something in it), json and html: its text as it was opened }.
      var open = null;
      var alive = true;
      var keepT = 0, findT = 0, findSeq = 0;
      // Set while a Save's answer is read, when a new text gets its real id.
      var settling = null;

      function draft() { return Chronicle.customizeDraft ? Chronicle.customizeDraft() : {}; }
      function items() { var s = draft()[SECTION]; return clone((s && s.items) || {}); }
      function savedById(id) { return saved.filter(function (t) { return String(t.id) === id; })[0]; }

      // The templates as the draft has them.
      function model() {
        var its = items();
        var list = saved.map(function (t) {
          var it = its[String(t.id)] || {};
          return {
            key: String(t.id), isNew: false, isGlobal: !!t.is_global, deleted: !!it.delete, changed: Object.keys(it).length > 0,
            name: it.name !== undefined ? it.name : t.name, description: it.description !== undefined ? it.description : (t.description || ''),
            icon: it.icon || t.icon, content_json: it.content_json !== undefined ? it.content_json : t.content_json,
            content_html: it.content_html !== undefined ? it.content_html : t.content_html, typeName: t.entity_type_name || ''
          };
        });
        Object.keys(its).forEach(function (k) {
          if (!/^new-/.test(k)) return;
          var it = its[k];
          list.push({ key: k, isNew: true, isGlobal: false, deleted: false, changed: true, name: it.name || '', description: it.description || '',
            icon: it.icon || 'fa-file-lines', content_json: it.content_json || BLANK_JSON, content_html: it.content_html || BLANK_HTML, typeName: '' });
        });
        return list;
      }

      function changes(its) {
        return Object.keys(its).map(function (k) {
          var it = its[k], s = savedById(k), nm = it.name || (s && s.name) || 'Starting text';
          return { label: (it.new ? 'New starting text ' : it.delete ? 'Delete starting text ' : 'Starting text ') + nm, href: HREF };
        });
      }
      function commit(its, step) {
        if (!Chronicle.customizeSet) return;
        Chronicle.customizeSet(SECTION, Object.keys(its).length ? { items: its, _changes: changes(its) } : null, step ? { step: true } : undefined);
      }
      // prune takes out of an item what the saved text already says.
      function prune(its, key) {
        var it = its[key], s = savedById(key);
        if (s) {
          KEYS.forEach(function (k) { if (it[k] !== undefined && it[k] === (s[k] === undefined || s[k] === null ? '' : s[k])) delete it[k]; });
          if (it.delete === false) delete it.delete;
          // The preview HTML only goes with a changed body.
          if (it.content_json === undefined) delete it.content_html;
        }
        if (!Object.keys(it).length) delete its[key];
      }
      // put keeps only what differs from what is saved, then hands the
      // section to the frame.
      function put(key, patch, step) {
        var its = items(), it = clone(its[key] || {});
        Object.keys(patch).forEach(function (k) { if (patch[k] === undefined) delete it[k]; else it[k] = patch[k]; });
        var was = JSON.stringify(its[key] || {});
        its[key] = it;
        prune(its, key);
        if (JSON.stringify(it) !== was || step) commit(its, step);
      }
      function newKey() {
        var its = items(), n = 1;
        while (its['new-t' + n]) n++;
        return 'new-t' + n;
      }

      function draw() {
        if (!alive) return;
        if (loading) { el.innerHTML = '<div class="space-y-3" aria-busy="true"><div class="skeleton h-4 w-1/3"></div><div class="skeleton h-40"></div></div>'; return; }
        if (failed) { el.innerHTML = '<p class="text-sm text-fg-secondary">The starting text could not be loaded. Reload the page to try again.</p>'; return; }
        var list = model();
        el.innerHTML = '<div class="space-y-4"><div><h1 class="czs-h1">Starting text</h1>' +
          '<p class="czs-lede">Pre-fill the page editor when creating new pages. Templates appear in the create form and the page editor’s “/” menu.</p></div>' +
          '<div class="space-y-2">' + (list.length ? list.map(row).join('') : '<div class="card p-6 text-center"><p class="text-sm text-fg-secondary">No starting text yet.</p></div>') + '</div>' +
          '<button type="button" class="btn-primary text-sm" data-new><i class="fa-solid fa-plus word-ic" aria-hidden="true"></i> New starting text</button></div>';
      }
      function row(t) {
        var tag = t.isGlobal ? '<span class="text-[10px] text-fg-muted bg-surface-alt px-2 py-0.5 rounded-full">Built-in</span>' : '';
        if (t.isNew) tag += '<span class="czs-pill is-new">New</span>';
        else if (t.deleted) tag += '<span class="czs-pill is-warn">Deleted when you save</span>';
        else if (t.changed) tag += '<span class="czs-pill is-new">Changed</span>';
        var acts = '';
        if (!t.isGlobal) {
          acts = t.deleted
            ? '<button type="button" class="btn-secondary btn-sm" data-keep="' + esc(t.key) + '">Keep it</button>'
            : '<button type="button" class="w-7 h-7 flex items-center justify-center rounded text-fg-muted hover:text-accent hover:bg-accent/10" data-edit="' + esc(t.key) + '" aria-label="Edit ' + esc(t.name) + '" title="Edit"><i class="fa-solid fa-pen text-xs" aria-hidden="true"></i></button>' +
              '<button type="button" class="w-7 h-7 flex items-center justify-center rounded text-fg-muted hover:text-red-500" data-del="' + esc(t.key) + '" aria-label="Delete ' + esc(t.name) + '" title="Delete"><i class="fa-solid fa-trash text-xs" aria-hidden="true"></i></button>';
        }
        return '<div class="card p-4 flex items-center gap-3' + (t.deleted ? ' opacity-60' : '') + '"><span class="w-8 h-8 rounded-lg bg-accent/10 flex items-center justify-center shrink-0"><i class="fa-solid text-accent text-sm ' + icon(t.icon) + '" aria-hidden="true"></i></span>' +
          '<div class="flex-1 min-w-0"><div class="font-medium text-sm text-fg truncate">' + esc(t.name) + '</div>' +
          (t.description ? '<div class="text-xs text-fg-secondary truncate">' + esc(t.description) + '</div>' : '') +
          (t.typeName ? '<div class="text-[10px] text-fg-muted mt-0.5">' + esc(t.typeName) + '</div>' : '') + '</div>' +
          '<div class="flex items-center gap-2 shrink-0">' + tag + acts + '</div></div>';
      }

      function $(sel) { return el.querySelector(sel); }
      function byKey(k) { return model().filter(function (x) { return x.key === k; })[0]; }

      function drawForm(m, quietly) {
        open = { key: m ? m.key : '', json: m ? m.content_json : BLANK_JSON, html: m ? m.content_html : BLANK_HTML };
        var ic = m ? m.icon : 'fa-file-lines';
        var known = ICONS.some(function (i) { return i[0] === ic; });
        el.innerHTML = '<div class="czs-st"><button type="button" class="czs-st-word" data-done>‹ All starting texts</button>' +
          '<div class="czs-st-top"><input class="czs-st-name" data-f="name" maxlength="200" aria-label="Name" placeholder="Name it" autocomplete="off" value="' + esc(m ? m.name : '') + '">' +
          '<button type="button" class="btn-primary text-sm" data-done>Done</button></div>' +
          '<input class="czs-st-desc" data-f="description" maxlength="500" aria-label="Description" placeholder="What it is for" autocomplete="off" value="' + esc(m ? m.description : '') + '">' +
          '<button type="button" class="czs-st-word" data-findpage aria-expanded="false" aria-controls="czs-st-find">Start from a page you like</button>' +
          '<div class="czs-st-find" id="czs-st-find" hidden><input type="search" class="input w-full" data-find-q aria-label="Find a page" placeholder="Find a page" autocomplete="off"><div data-find-hits aria-live="polite"></div></div>' +
          '<p class="czs-st-help">Write it as you would a page. Turn a line into a hint, and it shows in grey until someone writes over it.</p>' +
          '<p class="czs-st-note" data-note role="status" hidden></p>' +
          '<div data-text data-widget="editor" data-local="true" data-open-to-players="true" data-campaign-id="' + esc(campaignId) + '" data-label="What a new page starts with" data-placeholder="Write what a new page starts with"></div>' +
          '<p class="czs-err" data-long role="alert" hidden>This is too long for a starting text. Take some out before you save.</p>' +
          '<label class="czs-st-icon">Icon <select class="input" data-f="icon">' +
          (known ? '' : '<option value="' + esc(ic) + '" selected>Its own</option>') +
          ICONS.map(function (i) { return '<option value="' + i[0] + '"' + (i[0] === ic ? ' selected' : '') + '>' + i[1] + '</option>'; }).join('') + '</select></label></div>';
        // The editor reads its first text from inside its mount.
        var seed = document.createElement('template');
        seed.setAttribute('data-first-paint-data', '');
        seed.content.appendChild(document.createTextNode(JSON.stringify({ entry: open.json })));
        $('[data-text]').appendChild(seed);
        Chronicle.mountWidgets(el);
        if (!quietly) $('[data-f="name"]').focus();
      }

      // What is written, as the draft holds it. Null while a new one has
      // nothing in it yet.
      function written() {
        var name = $('[data-f="name"]').value.trim(), t = Chronicle.EditorText && Chronicle.EditorText.get($('[data-text]'));
        var v = { name: name, description: $('[data-f="description"]').value.trim(), icon: $('[data-f="icon"]').value };
        // The editor writes the same text its own way, so words nobody
        // changed go back exactly as they came.
        var changed = !!(t && t.changed);
        v.content_json = changed ? t.json : open.json;
        v.content_html = changed ? t.html : open.html;
        if (open.key) return v;
        return name || v.description || (t && !t.empty) ? v : null;
      }
      // keep puts what is written into the draft.
      function keep() {
        clearTimeout(keepT); keepT = 0;
        if (!open || settling || !$('[data-f="name"]')) return;
        var v = written();
        if (!v) return;
        var over = bytes(v.content_json) > MAX_JSON || bytes(v.content_html || '') > MAX_HTML;
        $('[data-long]').hidden = !over;
        if (!open.key) open.key = newKey();
        if (/^new-/.test(open.key)) {
          var its = items(), was = its[open.key] || {};
          its[open.key] = { new: true, name: v.name || UNTITLED, description: v.description, icon: v.icon, content_json: v.content_json, content_html: v.content_html };
          if (JSON.stringify(its[open.key]) !== JSON.stringify(was)) commit(its);
          return;
        }
        // A name wiped clean keeps the saved one: a starting text needs a name.
        if (!v.name) v.name = undefined;
        put(open.key, v);
      }
      function keepSoon() { clearTimeout(keepT); keepT = setTimeout(keep, KEEP_MS); }

      function close() {
        if (settling) { settling.then(close); return; }
        if (!open) return;
        keep();
        var key = open.key;
        open = null;
        clearForm();
        draw();
        var back = key && $('[data-edit="' + key + '"]') || $('[data-new]');
        if (back) back.focus();
      }
      function clearForm() {
        clearTimeout(keepT); clearTimeout(findT); findSeq++;
        var t = $('[data-text]');
        if (t) Chronicle.destroyWidget(t);
      }

      /* ---------- Start from a page ---------- */
      function find(q) {
        clearTimeout(findT);
        var seq = ++findSeq;
        q = q.trim();
        if (q.length === 1) return;
        findT = setTimeout(function () {
          Chronicle.apiFetch('/campaigns/' + encodeURIComponent(campaignId) + '/entities/search?pages=1&' + (q ? 'q=' + encodeURIComponent(q) : 'peek=1'), { headers: { Accept: 'application/json' } })
            .then(function (r) { if (!r.ok) throw new Error(String(r.status)); return r.json(); })
            .then(function (b) {
              var box = $('[data-find-hits]');
              if (!alive || seq !== findSeq || !box) return;
              var hits = ((b && b.results) || []).slice(0, 8);
              box.innerHTML = hits.length ? hits.map(function (h) {
                var sub = [h.type_name, h.restricted ? 'hidden from players' : ''].filter(Boolean).join(', ');
                return '<button type="button" class="czs-st-hit" data-page="' + esc(h.id) + '" data-name="' + esc(h.name) + '"' + (h.restricted ? ' data-hidden' : '') + '>' + esc(h.name) + (sub ? '<small>' + esc(sub) + '</small>' : '') + '</button>';
              }).join('') : '<p class="czs-st-none">' + (q ? 'No page matches “' + esc(q) + '”.' : 'No pages yet.') + '</p>';
            })
            .catch(function () {
              var box = $('[data-find-hits]');
              if (alive && seq === findSeq && box) box.innerHTML = '<p class="czs-st-none">The search didn’t answer. Try again in a moment.</p>';
            });
        }, q ? 200 : 0);
      }
      function toggleFind(show) {
        var box = $('#czs-st-find'), on = show !== undefined ? show : box.hidden;
        box.hidden = !on;
        $('[data-findpage]').setAttribute('aria-expanded', String(on));
        if (on) { var q = $('[data-find-q]'); q.value = ''; q.focus(); find(''); }
      }
      function copyPage(b) {
        var name = b.getAttribute('data-name'), hidden = b.hasAttribute('data-hidden'), mine = open;
        b.disabled = true;
        Chronicle.apiFetch('/campaigns/' + encodeURIComponent(campaignId) + '/entities/' + encodeURIComponent(b.getAttribute('data-page')) + '/entry')
          .then(function (r) { if (!r.ok) throw new Error(String(r.status)); return r.json(); })
          .then(function (d) {
            if (!alive || open !== mine) return;
            b.disabled = false;
            var box = $('[data-text]'), was = Chronicle.EditorText.get(box);
            if (!was) return;
            if (d.entry || d.entry_html) Chronicle.EditorText.set(box, d.entry || d.entry_html);
            if (!(d.entry || d.entry_html) || Chronicle.EditorText.get(box).empty) {
              if (Chronicle.EditorText.get(box).json !== was.json) Chronicle.EditorText.set(box, was.json);
              Chronicle.notify('“' + name + '” has no text yet.', 'info');
              return;
            }
            var note = $('[data-note]');
            note.textContent = '“' + name + '” is copied in; the page itself stays as it is.' + (hidden ? ' It is hidden from players, and they can read a starting text, so take out what they shouldn’t know.' : '');
            note.hidden = false;
            toggleFind(false);
            $('[data-findpage]').focus();
            if (!was.empty) Chronicle.notify('“' + name + '” replaced what was written.', 'info', { duration: 8000, undo: function () {
              if (open !== mine) return;
              Chronicle.EditorText.set(box, was.json);
              note.hidden = true;
            } });
          })
          .catch(function () { b.disabled = false; if (alive && open === mine) Chronicle.notify('That page’s text could not be read. Try again in a moment.', 'error'); });
      }

      function onClick(e) {
        var t = e.target.closest('[data-new],[data-edit],[data-del],[data-keep],[data-done],[data-findpage],[data-page]');
        if (!t || !el.contains(t)) return;
        if (t.hasAttribute('data-new')) drawForm(null);
        else if (t.hasAttribute('data-edit')) {
          var m = byKey(t.getAttribute('data-edit'));
          if (m) drawForm(m);
        } else if (t.hasAttribute('data-del')) {
          var k = t.getAttribute('data-del');
          if (/^new-/.test(k)) { var its = items(); delete its[k]; commit(its, true); } else put(k, { delete: true }, true);
        } else if (t.hasAttribute('data-keep')) put(t.getAttribute('data-keep'), { delete: false }, true);
        else if (t.hasAttribute('data-done')) close();
        else if (t.hasAttribute('data-findpage')) toggleFind();
        else if (t.hasAttribute('data-page')) copyPage(t);
      }
      function onInput(e) {
        if (!open) return;
        if (e.target.hasAttribute('data-find-q')) find(e.target.value);
        else if (e.target.hasAttribute('data-f')) keepSoon();
      }
      function onText() {
        if (open) keepSoon();
      }
      // A click keeps what was just typed first, so a press on Save has every
      // word. It waits for the click itself: keeping at the press would redraw
      // the bar and move Save from under the pointer.
      function onLeave() { if (keepT) keep(); }
      function onKey(e) {
        if (e.key === 'Escape' && open && e.target.closest('#czs-st-find')) { e.stopPropagation(); toggleFind(false); $('[data-findpage]').focus(); }
      }
      function onDraft(e) {
        var d = e.detail || {};
        if (d.reason === 'publish' && d.sent && d.sent[SECTION]) { settle(d.sent[SECTION].items || {}); return; }
        if (!open) { draw(); return; }
        if (d.reason === 'publish' || (d.keys || []).indexOf(SECTION) < 0) return;
        // The bar's Undo, Redo or Discard changed the text being written.
        clearTimeout(keepT); keepT = 0;
        var m = open.key && byKey(open.key);
        var inside = el.contains(document.activeElement);
        clearForm();
        if (m && !m.deleted) drawForm(m, !inside); else { open = null; draw(); }
      }

      function fetchSaved() {
        return Chronicle.apiFetch('/campaigns/' + campaignId + '/content-templates').then(function (r) {
          if (!r.ok) throw new Error('load');
          return r.json();
        }).then(function (list) { return Array.isArray(list) ? list : []; });
      }
      // After a Save the open text stays as it is under the writer's hands.
      // The draft can still hold what was just stored: the frame keeps a
      // section somebody changed while the Save was on its way, and one that
      // was refused part way through. Left there, a stored new text would be
      // made a second time, so what the campaign's own list shows is stored
      // comes out of the draft.
      function settle(sent) {
        var had = saved.map(function (t) { return String(t.id); });
        settling = again(fetchSaved, 3).then(function (list) {
          if (!alive) return;
          saved = list; failed = false;
          var its = items(), was = JSON.stringify(its);
          var made = list.filter(function (t) { return !t.is_global && had.indexOf(String(t.id)) < 0; });
          Object.keys(sent).sort().forEach(function (k) {
            var it = sent[k];
            if (it.delete) { if (its[k] && !savedById(k)) delete its[k]; return; }
            if (!it.new) { if (its[k]) prune(its, k); return; }
            var at = -1;
            made.some(function (t, i) { if (t.name === it.name && t.content_json === it.content_json) at = i; return at >= 0; });
            if (at < 0) return;
            var id = String(made.splice(at, 1)[0].id), late = its[k];
            if (open && open.key === k) open.key = id;
            if (!late) return;
            delete its[k]; delete late.new;
            its[id] = late;
            prune(its, id);
          });
          if (JSON.stringify(its) !== was) commit(its);
        }).catch(function () { /* the words stay on screen and in the draft */ })
          .then(function () {
            settling = null;
            if (!alive) return;
            if (open) keep(); else draw();
          });
      }
      function again(get, left) {
        return get().catch(function (e) {
          if (!left || !alive) throw e;
          return new Promise(function (ok) { setTimeout(ok, 1000); }).then(function () { return again(get, left - 1); });
        });
      }

      function load() {
        loading = true; failed = false; draw();
        fetchSaved().then(function (list) {
          saved = list;
          loading = false; draw();
        }).catch(function () { loading = false; failed = true; draw(); });
      }

      el.addEventListener('click', onClick);
      el.addEventListener('input', onInput);
      el.addEventListener('keydown', onKey);
      document.addEventListener('click', onLeave, true);
      el.addEventListener('chronicle:editor-text', onText);
      // Ctrl+S saves the draft, so what was just typed goes in first.
      window.addEventListener('chronicle:save', onLeave, true);
      document.addEventListener('chronicle:customize-draft', onDraft);
      el._cstDestroy = function () {
        alive = false;
        el.removeEventListener('click', onClick);
        el.removeEventListener('input', onInput);
        el.removeEventListener('keydown', onKey);
        document.removeEventListener('click', onLeave, true);
        el.removeEventListener('chronicle:editor-text', onText);
        window.removeEventListener('chronicle:save', onLeave, true);
        clearForm();
        document.removeEventListener('chronicle:customize-draft', onDraft);
      };
      load();
    },
    destroy: function (el) {
      if (el._cstDestroy) el._cstDestroy();
      el.innerHTML = '';
    }
  });
})();
