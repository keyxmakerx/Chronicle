/**
 * attributes.js -- Chronicle Attributes Widget
 *
 * Displays entity custom fields (attributes) with inline editing support.
 * Shows field values in a read-only card by default; clicking "Edit" reveals
 * editable inputs that match the field type definitions (text, number, select,
 * textarea, checkbox, url). Auto-mounted by boot.js on elements with
 * data-widget="attributes".
 *
 * Config (from data-* attributes):
 *   data-endpoint   - Fields API endpoint (GET/PUT),
 *                     e.g. /campaigns/:id/entities/:eid/fields
 *   data-editable   - "true" if user can modify fields (Scribe+)
 *   (The claimed owner of a page gets owner_fields in the GET response: the
 *   keys they may change, which the form is then limited to and saves as a
 *   patch.)
 *   data-era        - "true" when the endpoint is a page's era version: the
 *                     per-page field settings (the gear) belong to the usual
 *                     page, so they are left out
 *   data-era-highlight - "true" to mark the fields the version changes, with
 *                     their usual value (the response's era_changed, GM only)
 */
Chronicle.register('attributes', {
  init: function (el, config) {
    var state = {
      fields: [],            // Effective (merged) field definitions
      typeFields: [],        // Original type-level fields (for override reference)
      fieldsData: {},        // Current field values
      fieldOverrides: null,  // Per-entity overrides (added, hidden, modified)
      isEditing: false,      // Whether the edit form is shown
      isCustomizing: false,  // Whether the field override panel is shown
      isSaving: false,
      loadingChoices: false, // Edit clicked, pick lists still arriving
      choiceLists: {},       // fieldKey -> {systemName, choices} for text fields
      eraChanged: null,      // fieldKey -> usual value, for an era version's changes
      sheetMarks: false,     // the viewer may read this hero's recent changes (the Director, the owner)
      marks: {},             // fieldKey -> grouped recent changes (sheet_marks.js)
      marksSig: '',          // the ids last drawn, so an unchanged read redraws nothing
      marksOpen: '',         // the field whose mark is showing its detail
      error: null
    };

    // Campaign and entity ids for the pick-from-the-system control.
    var idMatch = config.endpoint.match(/\/campaigns\/([^/]+)\/entities\/([^/]+)\/fields$/);
    var campaignId = idMatch ? idMatch[1] : String(config.campaignId || '');
    var entityId = idMatch ? idMatch[2] : '';

    // Fields people commonly expect a system list for; when the system has
    // none we say so instead of leaving a bare text box unexplained.
    var LISTABLE = ['ancestry', 'race', 'species', 'heritage', 'class', 'subclass',
      'kit', 'career', 'culture', 'background'];

    // Fetches the pick list for every text field before the form opens, so the
    // form renders once. A failed fetch leaves that field a plain text box.
    function loadChoiceLists() {
      if (!campaignId || !Chronicle.fetchChoices) return Promise.resolve();
      var jobs = state.fields.filter(function (f) { return f.type === 'text'; }).slice(0, 40)
        .map(function (f) {
          return Chronicle.fetchChoices(campaignId, f.key).then(function (l) {
            state.choiceLists[f.key] = l;
          }).catch(function () { /* plain text box */ });
        });
      return Promise.all(jobs);
    }

    el._attributesState = state;

    // Derive the overrides endpoint from the fields endpoint.
    var overridesEndpoint = config.endpoint.replace(/\/fields$/, '/field-overrides');

    // A url field is typed by a person, so only an http or https address
    // becomes a link; anything else (a script address above all) stays text.
    function webAddress(val) {
      var u;
      try { u = new URL(String(val), window.location.href); } catch (e) { return ''; }
      return u.protocol === 'http:' || u.protocol === 'https:' ? u.href : '';
    }

    // Takes what the fields endpoint answers, which the page may also have
    // sent with itself, and draws it.
    function take(data) {
      // An answer that lands after the box was taken down (the reader left
      // quickly) draws nothing and starts nothing: destroy has already run,
      // so listeners added now would never come off and keep the old page.
      if (el._attributesState !== state) return;
      state.fields = data.fields || [];
      state.typeFields = data.type_fields || data.fields || [];
      state.fieldsData = data.fields_data || {};
      state.fieldOverrides = data.field_overrides || null;
      state.eraChanged = data.era_changed || null;
      state.shown = data.shown || {};
      state.calendar = data.dateBook || null;
      state.climates = data.climateBook || null;
      state.terrains = data.terrainBook || [];
      state.skies = data.skyBook || [];
      state.ownerFields = data.owner_fields || null;
      // Whether gm_only values were sent to this viewer; absent on an era
      // version's answer, which is read as "unknown".
      state.seesGM = data.sees_gm;
      // The Director's hero-choice rules, for the player's page: what the
      // hero keeps that is no longer offered, and picks waiting for an answer.
      state.choiceBreaks = data.choice_breaks || [];
      state.choiceWaiting = data.choice_waiting || [];
      // What a game system's field switch took off this page. The server
      // sends it to the GM side only.
      state.setAside = data.set_aside || null;
      state.sheetMarks = !!data.sheet_marks && !config.era && !!entityId && !!campaignId && !!(Chronicle.sheetMarks);
      render();
      startMarks();
    }

    // Load field definitions and current values.
    function reload() {
      return Chronicle.apiFetch(config.endpoint)
        .then(function (r) {
          if (!r.ok) throw new Error('Failed to load fields');
          return r.json();
        })
        .then(take)
        .catch(function (err) {
          console.error('[attributes] Failed to load:', err);
          state.error = 'Failed to load attributes.';
          render();
        });
    }

    // Declared before the first draw: take() starts the marks, and a later
    // declaration would reset marksOn after that, so the next reload added
    // a second set of listeners that destroy never took off.
    var marksOn = false, marksTimer = 0;

    // A page that sent the fields with itself draws them at once, so the box
    // never lands late and pushes the page down.
    var first = Chronicle.firstPaint(el);
    if (first && Array.isArray(first.fields)) {
      take(first);
      Chronicle.drawn(el);
    } else {
      reload().then(function () { Chronicle.drawn(el); });
    }

    // --- Marks: what a rule changed on this hero's numbers ---
    // Asked for only when the page's own answer said the viewer may read them
    // (sheet_marks: the Director and the hero's owner), so no one else's page
    // makes a request. Anything that goes wrong is no mark: the numbers are
    // still true.
    function drawMarksIfIdle() {
      if (!state.isEditing && !state.isCustomizing) render();
    }

    function readMarks(reloadValues) {
      if (!state.sheetMarks) return Promise.resolve();
      return Chronicle.apiFetch(Chronicle.sheetMarks.listUrl(campaignId, entityId)).then(function (r) {
        if (!r.ok) return { changes: [] };
        return r.json();
      }).then(function (d) {
        var changes = (d && d.changes) || [];
        var sig = Chronicle.sheetMarks.signature(changes);
        if (sig === state.marksSig) return;
        state.marksSig = sig;
        state.marks = Chronicle.sheetMarks.group(changes);
        // The numbers moved with the change, so read them again, unless a
        // form is open: that would wipe what is being typed.
        if (reloadValues && !state.isEditing && !state.isCustomizing) return reload();
        drawMarksIfIdle();
      }).catch(function () {
        if (state.marksSig) { state.marksSig = ''; state.marks = {}; drawMarksIfIdle(); }
      });
    }

    function marksSoon() {
      clearTimeout(marksTimer);
      // A rule runs a moment after the play that set it off.
      marksTimer = setTimeout(function () { readMarks(true); }, 1000);
    }

    function onMarksChanged(e) {
      var h = e && e.detail && e.detail.heroId;
      if (h && h !== entityId) return;
      readMarks(true);
      marksSoon();
    }

    function startMarks() {
      if (marksOn || !state.sheetMarks) return;
      marksOn = true;
      document.addEventListener(Chronicle.sheetMarks.EVENT, onMarksChanged);
      window.addEventListener('chronicle:decks-changed', marksSoon);
      el._attributesMarks = { onMarksChanged: onMarksChanged, marksSoon: marksSoon, stop: function () { clearTimeout(marksTimer); } };
      readMarks(false);
    }

    // addMark puts the field's mark after its number, inside the value row.
    function addMark(value, field) {
      var g = state.marks[field.key];
      if (!g || !g.items.length) return;
      value.classList.add('sm-val');
      value.setAttribute('data-mark-field', field.key);
      var b = Chronicle.sheetMarks.build(g, {
        open: state.marksOpen === field.key,
        onToggle: function (open) {
          if (open) state.marksOpen = field.key;
          else if (state.marksOpen === field.key) state.marksOpen = '';
        },
        onUndo: function (runId, btn) { undoMark(g, runId, btn, b); }
      });
      (state.builds = state.builds || []).push(b);
      value.appendChild(b.frag);
    }

    function undoMark(g, runId, btn, built) {
      var item = g.items.filter(function (i) { return i.id === runId; })[0];
      btn.disabled = true;
      btn.textContent = 'Undoing\u2026';
      built.setError('');
      Chronicle.sheetMarks.undo(campaignId, runId, entityId).then(function () {
        state.marksOpen = '';
        if (Chronicle.notify) Chronicle.notify(Chronicle.sheetMarks.undoneText(item && item.isCard), 'success');
      }, function (err) {
        btn.disabled = false;
        btn.textContent = 'Undo';
        built.setError(Chronicle.sheetMarks.words(err));
      });
    }

    // The token maker writes this page's token field by itself. Take the new
    // value in, so the form shows it and its next save does not count the
    // old value as a change.
    function tokenSaved(e) {
      var d = e.detail || {};
      if (config.era || !d.field || !entityId || d.entityId !== entityId) return;
      state.fieldsData[d.field] = d.mediaId;
      if (state.draft) state.draft[d.field] = d.mediaId;
      var input = el.querySelector('[data-field-key="' + d.field + '"]');
      if (input) input.value = d.mediaId;
      if (!state.isEditing && !state.isCustomizing) render();
    }
    document.addEventListener('chronicle:token-saved', tokenSaved);
    el._attributesTokenSaved = tokenSaved;

    // ownerMode is a claimed owner on their own page: they change only the
    // keys the server listed, never the box's settings.
    function ownerMode() {
      return !config.editable && !config.era && !!state.ownerFields && state.ownerFields.length > 0;
    }

    function canEdit() {
      return !!config.editable || ownerMode();
    }

    // --- Render ---

    function render() {
      // A redraw drops the marks' own listeners with their old nodes.
      (state.builds || []).forEach(function (b) { b.detach(); });
      state.builds = [];
      el.innerHTML = '';

      // Nothing to show if no fields defined.
      if (state.fields.length === 0 && !state.error) {
        return;
      }

      var card = document.createElement('div');
      card.className = 'card cb-card cb-facts p-4';

      // Header with title and edit toggle.
      var header = document.createElement('div');
      header.className = 'flex items-center justify-between mb-3';

      var title = document.createElement('h3');
      title.className = 'cb-head text-xs font-semibold uppercase tracking-wider';
      title.style.color = 'var(--color-text-secondary)';
      title.textContent = 'Attributes';
      header.appendChild(title);

      if (canEdit()) {
        var btnGroup = document.createElement('div');
        btnGroup.className = 'flex items-center gap-1.5';

        // Gear icon for field customization (per-entity overrides).
        var gearBtn = document.createElement('button');
        gearBtn.type = 'button';
        gearBtn.className = 'chronicle-editor__edit-btn';
        gearBtn.title = 'Customize fields for this page';
        gearBtn.innerHTML = '<i class="fa-solid fa-gear" style="font-size:11px"></i>';
        gearBtn.addEventListener('click', function () {
          state.isCustomizing = !state.isCustomizing;
          state.isEditing = false;
          render();
        });
        if (config.editable && !config.era) btnGroup.appendChild(gearBtn);

        var editBtn = document.createElement('button');
        editBtn.type = 'button';

        if (state.isEditing) {
          editBtn.className = 'chronicle-editor__edit-btn chronicle-editor__edit-btn--done';
          editBtn.innerHTML = '<i class="fa-solid fa-check word-ic" style="font-size:11px"></i> Done';
          editBtn.addEventListener('click', function () {
            saveFields();
          });
        } else {
          editBtn.className = 'chronicle-editor__edit-btn';
          editBtn.setAttribute('data-part-start', 'press');
          editBtn.innerHTML = '<i class="fa-solid fa-pen word-ic" style="font-size:11px"></i> Edit';
          editBtn.addEventListener('click', function () {
            if (state.loadingChoices) return;
            state.loadingChoices = true;
            editBtn.disabled = true;
            editBtn.innerHTML = '<i class="fa-solid fa-spinner fa-spin" style="font-size:11px"></i> Loading';
            loadChoiceLists().then(function () {
              state.loadingChoices = false;
              state.draft = null;
              state.isEditing = true;
              state.isCustomizing = false;
              render();
            });
          });
        }
        btnGroup.appendChild(editBtn);
        header.appendChild(btnGroup);
      }

      card.appendChild(header);
      renderChoiceNotes(card);
      var hasNotes = card.childElementCount > 1;

      // Error display.
      if (state.error) {
        var errorEl = document.createElement('div');
        errorEl.className = 'text-sm text-red-500 mb-2';
        errorEl.textContent = state.error;
        card.appendChild(errorEl);
      }

      // Fields content.
      var content = document.createElement('div');
      content.className = 'space-y-3';

      if (state.isCustomizing) {
        renderCustomizePanel(content);
      } else if (state.isEditing) {
        renderEditForm(content);
      } else if (!renderReadOnly(content)) {
        // A player or visitor gets no empty box, nor does an owner looking
        // at the page as one. A note to the reader is something to show.
        if (!state.error && !card.querySelector('.ag-rules')) {
          if (!canEdit()) return;
          card.setAttribute('data-empty-box', '');
          card.setAttribute('data-part-empty', 'attributes');
        }
      }

      card.appendChild(content);

      // An empty box is noise on a page: with nothing to show, an editor gets
      // one quiet line that opens the form, and a reader gets nothing at all.
      if (state.emptyView && !state.isEditing && !state.isCustomizing && !state.error && !hasNotes) {
        if (canEdit()) el.appendChild(emptyLine(editBtn));
        return;
      }
      el.appendChild(card);
    }

    // emptyLine is the empty attributes block as one line: "No attributes yet"
    // and a quiet Add word that does what the Edit button does.
    function emptyLine(editBtn) {
      var line = document.createElement('p');
      line.className = 'attr-empty-line';
      var words = document.createElement('span');
      words.textContent = 'No attributes yet';
      line.appendChild(words);
      var add = document.createElement('button');
      add.type = 'button';
      add.className = 'attr-empty-add';
      add.textContent = 'Add';
      add.addEventListener('click', function () {
        add.disabled = true;
        add.textContent = 'Opening';
        editBtn.click();
      });
      line.appendChild(add);
      return line;
    }

    // --- The Director's hero-choice rules, as the hero's player reads them ---

    function labelOf(key) {
      var f = state.fields.filter(function (x) { return x.key === key; })[0];
      return f ? f.label : key;
    }
    function failedNote(b) {
      var keys = (b && b.requestFailed) || [];
      if (!keys.length) return '';
      return 'Your pick for ' + keys.map(function (k) { return labelOf(k).toLowerCase(); }).join(', ') +
        ' could not be sent to your Director. Pick it again.';
    }
    function renderChoiceNotes(card) {
      var lines = [];
      (state.choiceBreaks || []).forEach(function (b) {
        lines.push((b.value || 'That') + (b.kind === 'off_list' ? ' isn\u2019t on the ' + labelOf(b.fieldKey).toLowerCase() + ' list any more.' : ' isn\u2019t offered any more.') +
          ' You keep it; a new pick must be on the list.' + (b.reason ? ' Your Director says: \u201c' + b.reason + '\u201d' : ''));
      });
      (state.choiceWaiting || []).forEach(function (w) {
        lines.push((w.entryName || 'Your pick') + ' is waiting for your Director, for ' + labelOf(w.fieldKey).toLowerCase() + '.');
      });
      if (state.notice) lines.push(state.notice);
      if (!lines.length) return;
      var box = document.createElement('div');
      box.className = 'ag-rules';
      box.setAttribute('role', 'status');
      lines.forEach(function (t) {
        var p = document.createElement('p');
        p.className = 'ag-note';
        p.textContent = t;
        box.appendChild(p);
      });
      card.appendChild(box);
    }

    // --- Stance pair ---

    // stancePair returns the two field definitions when the page has both a
    // stance (what players believe) and the GM's true stance, so they are
    // drawn as one row. An era version keeps the plain rows: its marks work
    // per field. An owner's own stance field of another type keeps its row,
    // since the pair draws selects.
    function stancePair() {
      if (config.era) return null;
      var s = null, t = null;
      state.fields.forEach(function (f) {
        if (f.key === 'stance') s = f;
        if (f.key === 'stance_truth') t = f;
      });
      if (!s || !t || s.type !== 'select' || t.type !== 'select') return null;
      return { stance: s, truth: t };
    }

    // revealStance sets the stance players believe to the true one. A patch
    // of that one key, so nothing else on the page is rewritten.
    function revealStance(btn) {
      var truth = state.fieldsData.stance_truth;
      if (!truth || btn.disabled) return;
      btn.disabled = true;
      btn.setAttribute('aria-busy', 'true');
      btn.textContent = 'Revealing\u2026';
      Chronicle.apiFetch(config.endpoint, { method: 'PUT', body: { fields_patch: { stance: truth } } })
        .then(function (r) {
          if (!r.ok) throw new Error('Failed to reveal');
          state.fieldsData.stance = truth;
          state.error = null;
          render();
        })
        .catch(function (err) {
          console.error('[attributes] Reveal failed:', err);
          state.error = 'Could not reveal the stance. Please try again.';
          render();
        });
    }

    // renderStanceRow draws the pair as one row: "Friendly", and for the GM,
    // when the truth is set and differs, "truly Hostile" with a Reveal word.
    // The truth never arrives for a player, so its absence is the player view.
    // Returns whether it drew anything.
    function renderStanceRow(group, pair) {
      var stance = state.fieldsData.stance;
      var truth = state.fieldsData.stance_truth;
      var hasStance = stance !== undefined && stance !== null && stance !== '';
      var differs = !!truth && truth !== stance;
      if (!hasStance && !differs) return false;

      var row = document.createElement('div');
      row.className = 'cb-fact';
      var label = document.createElement('dt');
      label.className = 'cb-fact-l text-xs font-medium uppercase tracking-wider';
      label.style.color = 'var(--color-text-secondary)';
      label.textContent = pair.stance.label;
      row.appendChild(label);

      var value = document.createElement('dd');
      value.className = 'cb-fact-v text-sm mt-0.5 ag-stance';
      value.style.color = 'var(--color-text-primary)';
      var shown = document.createElement('span');
      shown.textContent = hasStance ? String(stance) : 'Not set';
      if (!hasStance) shown.style.color = 'var(--color-text-muted)';
      value.appendChild(shown);

      if (differs) {
        // One wrapper so the owner's view-as-player preview hides all of it.
        var gm = document.createElement('span');
        gm.className = 'ag-truth';
        gm.setAttribute('data-dm-only', '');
        gm.appendChild(document.createTextNode(' \u00b7 '));
        var who = Chronicle.gmTerm ? Chronicle.gmTerm() : 'GM';
        var mark = document.createElement('i');
        mark.className = 'cb-dm fa-solid fa-eye-slash';
        mark.setAttribute('role', 'img');
        mark.setAttribute('aria-label', 'Only the ' + who + ' sees this');
        mark.title = 'Only the ' + who + ' sees this';
        gm.appendChild(mark);
        var truly = document.createElement('span');
        truly.textContent = 'truly ' + String(truth);
        gm.appendChild(truly);
        if (config.editable && state.seesGM !== false) {
          var reveal = document.createElement('button');
          gm.appendChild(document.createTextNode(' '));
          reveal.type = 'button';
          reveal.className = 'ag-reveal';
          reveal.textContent = 'Reveal';
          reveal.title = 'Show players the true stance';
          reveal.addEventListener('click', function () { revealStance(reveal); });
          gm.appendChild(reveal);
        }
        value.appendChild(gm);
      }
      row.appendChild(value);
      group.appendChild(row);
      return true;
    }

    // --- Read-only view ---

    // Returns whether the page has a value to show.
    function renderReadOnly(container) {
      var hasValues = false;
      state.emptyView = false;
      // Fields are grouped by section in the edit form's order. Each group is
      // a cb-section; its heading shows only in a page look that draws it.
      var groups = {};
      var order = [];
      state.fields.forEach(function (field) {
        var sec = field.section || 'General';
        if (!groups[sec]) {
          groups[sec] = document.createElement('div');
          groups[sec].className = 'cb-section space-y-3';
          order.push(sec);
        }
      });

      var pair = stancePair();
      state.fields.forEach(function (field) {
        if (pair && field === pair.truth) return;
        if (pair && field === pair.stance) {
          if (renderStanceRow(groups[field.section || 'General'], pair)) hasValues = true;
          return;
        }
        var val = state.fieldsData[field.key];
        var marked = isMarked(field.key);
        // shown is how a field reads when that isn't its stored value: a
        // link's page name, a rule's result, a local word.
        var sh = shownOf(field.key);
        // hidden is a value only tools read, such as a token's media id.
        if (sh && sh.hidden) return;
        var blank = sh ? !sh.text : (val === undefined || val === null || val === '');
        if (blank && !marked) return;

        hasValues = true;
        var group = groups[field.section || 'General'];
        if (!group.childNodes.length && order.length > 1) {
          var head = document.createElement('div');
          head.className = 'cb-section-h';
          head.textContent = field.section || 'General';
          group.appendChild(head);
        }
        var row = document.createElement('div');
        row.className = 'cb-fact';

        var label = document.createElement('dt');
        label.className = 'cb-fact-l text-xs font-medium uppercase tracking-wider';
        label.style.color = 'var(--color-text-secondary)';
        label.textContent = (sh && sh.label) || field.label;
        row.appendChild(label);

        var value = document.createElement('dd');
        value.className = 'cb-fact-v text-sm mt-0.5';
        value.style.color = 'var(--color-text-primary)';

        if (field.type === 'calendar_date' && sh && !blank && !marked) {
          renderDate(group, row, value, sh);
          return;
        }
        if (field.type === 'climate' && sh && !blank && !marked) {
          renderClimate(group, row, value, sh);
          return;
        }
        if (sh && sh.items && sh.items.length && !marked) {
          row.classList.add('cb-fact-stack');
          renderListItems(value, sh.items);
          row.appendChild(value);
          group.appendChild(row);
          return;
        }

        // Format value based on field type.
        if (field.type === 'checkbox') {
          value.textContent = val === true || val === 'true' || val === 'on' ? 'Yes' : 'No';
        } else if (field.type === 'url' && val && !webAddress(val)) {
          // Not a web address: shown as words, never as something to click.
          value.textContent = String(val);
        } else if (field.type === 'url' && val) {
          var link = document.createElement('a');
          link.href = webAddress(val);
          link.textContent = String(val);
          link.className = 'text-accent hover:underline';
          link.target = '_blank';
          link.rel = 'noopener noreferrer';
          value.appendChild(link);
        } else if (blank) {
          value.textContent = 'Cleared in this era';
          value.style.color = 'var(--color-text-muted)';
        } else if (sh && sh.href) {
          var page = document.createElement('a');
          page.href = sh.href;
          page.textContent = sh.text;
          page.className = 'text-accent hover:underline';
          page.setAttribute('hx-boost', 'true');
          value.appendChild(page);
        } else if (sh) {
          value.textContent = sh.text;
          if (sh.usual) value.title = 'Usually called ' + sh.usual;
        } else {
          value.textContent = plainRefText(field, val);
        }
        addMark(value, field);
        if (sh && sh.byHand && sh.ruleGives) {
          row.appendChild(value);
          var hand = document.createElement('div');
          hand.className = 'era-was';
          hand.textContent = 'Set by hand. The rule gives ' + sh.ruleGives + '.';
          row.appendChild(hand);
          group.appendChild(row);
          return;
        }

        if (marked) {
          value.classList.add('era-hl-field');
          row.appendChild(value);
          var was = document.createElement('div');
          was.className = 'era-was';
          was.textContent = 'Usually ' + usualText(field);
          row.appendChild(was);
          group.appendChild(row);
          return;
        }
        row.appendChild(value);
        group.appendChild(row);
      });
      order.forEach(function (sec) {
        if (groups[sec].childNodes.length) container.appendChild(groups[sec]);
      });
      renderSetAside(container);

      if (!hasValues) {
        state.emptyView = !(state.setAside && state.setAside.length);
        var empty = document.createElement('div');
        empty.className = 'text-sm';
        empty.style.color = 'var(--color-text-muted)';
        empty.textContent = canEdit()
          ? 'No attributes set. Click Edit to add values.'
          : 'No attributes set.';
        container.appendChild(empty);
      }
      return hasValues;
    }

    // renderSetAside draws the GM's fold of the values a field switch took off
    // this page, under its facts, closed until asked.
    function renderSetAside(container) {
      var list = state.setAside;
      if (!list || !list.length) return;
      var fold = document.createElement('details');
      fold.className = 'fs-aside';
      fold.setAttribute('data-dm-only', '');
      var sum = document.createElement('summary');
      var q = document.createElement('span');
      q.className = 'fs-aside-q';
      q.textContent = 'Set aside from the old fields';
      sum.appendChild(q);
      var tag = document.createElement('span');
      tag.className = 'fs-aside-tag';
      tag.textContent = 'Only you see this';
      sum.appendChild(tag);
      fold.appendChild(sum);
      var dl = document.createElement('dl');
      dl.className = 'fs-aside-list';
      list.forEach(function (v) {
        var row = document.createElement('div');
        var dt = document.createElement('dt');
        dt.textContent = v.label || v.key;
        var dd = document.createElement('dd');
        dd.textContent = v.value;
        row.appendChild(dt);
        row.appendChild(dd);
        dl.appendChild(row);
      });
      fold.appendChild(dl);
      container.appendChild(fold);
    }

    // renderDate shows a calendar date field: its date, how long ago it was,
    // and a row per countdown as of the calendar's today. The server has
    // already left out what this viewer may not see.
    function renderDate(group, row, value, sh) {
      value.textContent = sh.text;
      var d = sh.date || {};
      if (d.ago) value.appendChild(whenSpan(d.ago));
      row.appendChild(value);
      group.appendChild(row);
      (d.countdowns || []).forEach(function (cd) {
        var r = document.createElement('div');
        r.className = 'cb-fact';
        var l = document.createElement('dt');
        l.className = 'cb-fact-l text-xs font-medium uppercase tracking-wider';
        l.style.color = 'var(--color-text-secondary)';
        l.textContent = cd.name;
        if (cd.directorOnly) {
          var dm = document.createElement('i');
          dm.className = 'fa-solid fa-eye-slash cd-dm';
          dm.title = 'Only you see this countdown';
          dm.setAttribute('aria-label', 'Only you see this countdown');
          l.appendChild(dm);
        }
        r.appendChild(l);
        var v = document.createElement('dd');
        v.className = 'cb-fact-v text-sm mt-0.5';
        v.style.color = 'var(--color-text-primary)';
        var len = cd.days + (cd.days === 1 ? ' day' : ' days') + (cd.length ? ', ' + cd.length : '');
        if (cd.state === 'before') {
          v.textContent = len + ' from the date';
        } else if (cd.state === 'ended') {
          var e = document.createElement('b');
          e.textContent = 'Ended';
          v.appendChild(e);
          v.appendChild(whenSpan('on ' + cd.last));
        } else {
          var left = document.createElement('span');
          left.className = 'cd-left';
          var b = document.createElement('b');
          b.textContent = cd.state === 'last' ? 'Last day today' : cd.left + (cd.left === 1 ? ' day left' : ' days left');
          left.appendChild(b);
          left.appendChild(ticks(cd));
          v.appendChild(left);
          if (cd.state === 'running') v.appendChild(whenSpan('Last day ' + cd.last));
        }
        if (cd.length && cd.state !== 'before') v.appendChild(whenSpan(len));
        r.appendChild(v);
        group.appendChild(r);
      });
    }

    // renderClimate shows a place's climate: its name, the page it comes
    // from when this page has none of its own, today's weather there, and
    // that the pages inside follow it. The server has already left out the
    // weather a player may not see and any page they may not open.
    function renderClimate(group, row, value, sh) {
      var c = sh.climate || {};
      value.textContent = sh.text;
      if (!c.own) {
        var from = document.createElement('span');
        from.className = 'cd-when';
        if (c.from && c.fromHref) {
          from.appendChild(document.createTextNode('From '));
          var a = document.createElement('a');
          a.href = c.fromHref;
          a.textContent = c.from;
          a.className = 'text-accent hover:underline';
          a.setAttribute('hx-boost', 'true');
          from.appendChild(a);
        } else {
          from.textContent = 'From the place around it';
        }
        value.appendChild(from);
      }
      row.appendChild(value);
      group.appendChild(row);
      if (c.today) {
        var words = c.today.words || 'No weather yet';
        var t = factRow('Today, ' + c.today.date, words);
        if (!c.today.words) t.lastChild.style.color = 'var(--color-text-muted)';
        if (c.today.partyHere && canEdit()) t.lastChild.appendChild(whenSpan('The party is here'));
        group.appendChild(t);
      }
      if (c.own && c.covers) {
        group.appendChild(factRow('Places here', 'Use ' + (c.here ? c.here + '’s' : 'this') + ' climate unless they set their own'));
      }
    }

    // A list field (a creature's traits or abilities) as entries: the name,
    // a short line of its type, keywords, distance and target, its own text,
    // then its labelled parts. The server has already read the stored JSON.
    function renderListItems(value, items) {
      value.classList.add('cb-list');
      items.forEach(function (it) {
        var box = document.createElement('div');
        box.className = 'cb-list-item';
        var name = document.createElement('div');
        name.className = 'cb-list-name';
        name.textContent = it.name;
        box.appendChild(name);
        if (it.meta) {
          var meta = document.createElement('div');
          meta.className = 'cb-list-meta';
          meta.textContent = it.meta;
          box.appendChild(meta);
        }
        if (it.text) {
          var text = document.createElement('div');
          text.className = 'cb-list-text';
          text.textContent = it.text;
          box.appendChild(text);
        }
        if (it.parts && it.parts.length) {
          var dl = document.createElement('dl');
          dl.className = 'cb-list-parts';
          it.parts.forEach(function (p) {
            var dt = document.createElement('dt');
            dt.textContent = p.label;
            var dd = document.createElement('dd');
            dd.textContent = p.text;
            dl.appendChild(dt);
            dl.appendChild(dd);
          });
          box.appendChild(dl);
        }
        value.appendChild(box);
      });
    }

    // factRow is one label and value pair in the facts' own look.
    function factRow(label, text) {
      var r = document.createElement('div');
      r.className = 'cb-fact';
      var l = document.createElement('dt');
      l.className = 'cb-fact-l text-xs font-medium uppercase tracking-wider';
      l.style.color = 'var(--color-text-secondary)';
      l.textContent = label;
      r.appendChild(l);
      var v = document.createElement('dd');
      v.className = 'cb-fact-v text-sm mt-0.5';
      v.style.color = 'var(--color-text-primary)';
      v.textContent = text;
      r.appendChild(v);
      return r;
    }

    function whenSpan(text) {
      var w = document.createElement('span');
      w.className = 'cd-when';
      w.textContent = text;
      return w;
    }

    // ticks draws a short countdown's days, lit while still to come.
    function ticks(cd) {
      var t = document.createElement('span');
      t.className = 'cd-ticks';
      t.setAttribute('aria-hidden', 'true');
      if (cd.days > 12) return t;
      for (var i = 1; i <= cd.days; i++) {
        var tick = document.createElement('i');
        if (i > cd.done) tick.className = 'on';
        t.appendChild(tick);
      }
      return t;
    }

    function shownOf(key) {
      return state.shown && Object.prototype.hasOwnProperty.call(state.shown, key) ? state.shown[key] : null;
    }

    // plainRefText is how a stored value reads on the page. A game system's
    // text can carry {@category term} or {@category term|shown} cross-reference
    // markers that only that system's own renderer resolves; here they would
    // print as raw braces, so a text or textarea value shows the words the
    // marker stands for. The stored value and the edit form keep the markers,
    // so editing never loses them. The pattern matches the server's
    // reference-marker rule in internal/systems.
    function plainRefText(field, val) {
      if (typeof val !== 'string' || (field.type !== 'text' && field.type !== 'textarea')) return String(val);
      return val.replace(/\{@[a-zA-Z]+\s+([^}|]*)(?:\|([^}]*))?\}/g, function (m, term, shown) {
        return shown ? shown : term;
      });
    }

    // isMarked reports whether a field is one the shown era version changes
    // and highlights are on.
    function isMarked(key) {
      return !!(config.eraHighlight && state.eraChanged &&
        Object.prototype.hasOwnProperty.call(state.eraChanged, key));
    }

    // usualText is a changed field's value on the usual page, as shown.
    function usualText(field) {
      var u = state.eraChanged ? state.eraChanged[field.key] : null;
      if (u === undefined || u === null || u === '') return 'empty';
      if (field.type === 'checkbox') return u === true || u === 'true' || u === 'on' ? 'Yes' : 'No';
      return String(u);
    }

    // --- Edit form ---

    function renderEditForm(container) {
      // Group fields by section.
      var sections = {};
      var sectionOrder = [];

      if (ownerMode()) {
        var gm = document.documentElement.getAttribute('data-gm-term') || 'GM';
        var ownNote = document.createElement('p');
        ownNote.className = 'ag-note';
        ownNote.textContent = 'These are yours to change. The rest of your hero is your ' + gm + '\u2019s.';
        container.appendChild(ownNote);
      }

      // Drawn as one row only when the viewer may see the true stance; a Scribe
      // gets the plain Stance select.
      var pair = stancePair();
      if (pair && state.seesGM === false) {
        pair = null;
      }
      editableFields().forEach(function (field) {
        if (!pair && state.seesGM === false && field.key === 'stance_truth' && stancePair()) return;
        var sec = field.section || 'General';
        if (!sections[sec]) {
          sections[sec] = [];
          sectionOrder.push(sec);
        }
        sections[sec].push(field);
      });

      sectionOrder.forEach(function (sectionName) {
        // Section header (only if more than one section).
        if (sectionOrder.length > 1) {
          var secHeader = document.createElement('div');
          secHeader.className = 'text-xs font-semibold uppercase tracking-wider pt-2 pb-1';
          secHeader.style.color = 'var(--color-text-muted)';
          secHeader.textContent = sectionName;
          container.appendChild(secHeader);
        }

        sections[sectionName].forEach(function (field) {
          // The pair shares one row; a viewer who is never sent the truth has
          // no control for it.
          if (pair && field === pair.truth) return;
          if (pair && field === pair.stance) {
            container.appendChild(buildStancePair(pair));
            return;
          }
          var row = document.createElement('div');

          var label = document.createElement('label');
          label.className = 'block text-xs font-medium mb-1';
          label.style.color = 'var(--color-text-secondary)';
          label.textContent = field.label;
          label.htmlFor = 'attr-' + field.key;
          row.appendChild(label);

          // A refused save keeps what was typed (state.draft) so it can be fixed.
          var currentVal = (state.draft || state.fieldsData)[field.key];
          if (currentVal === undefined || currentVal === null) currentVal = '';

          var input;

          switch (field.type) {
            case 'textarea':
              input = document.createElement('textarea');
              input.className = 'input';
              input.rows = 3;
              input.value = String(currentVal);
              break;

            case 'select':
              input = document.createElement('select');
              input.className = 'input';
              var emptyOpt = document.createElement('option');
              emptyOpt.value = '';
              emptyOpt.textContent = 'Select...';
              input.appendChild(emptyOpt);
              (field.options || []).forEach(function (opt) {
                var option = document.createElement('option');
                option.value = opt;
                option.textContent = opt;
                if (String(currentVal) === opt) option.selected = true;
                input.appendChild(option);
              });
              break;

            case 'link':
              row.appendChild(buildPagePicker(field, String(currentVal)));
              container.appendChild(row);
              return;

            case 'calendar_date':
              row.appendChild(buildDatePicker(field, String(currentVal)));
              container.appendChild(row);
              return;

            case 'climate':
              input = buildClimatePicker(String(currentVal));
              break;

            case 'terrain':
              input = buildLookPicker(String(currentVal), state.terrains, 'None (the climate decides)');
              break;

            case 'sky':
              input = buildLookPicker(String(currentVal), state.skies, 'None (as around it)');
              break;

            case 'rule':
              // Empty follows the rule; anything typed wins over it.
              var sh = shownOf(field.key);
              var gives = sh ? (sh.byHand ? sh.ruleGives || '' : sh.text) : '';
              input = document.createElement('input');
              input.type = 'text';
              input.className = 'input';
              input.value = String(currentVal);
              input.placeholder = gives ? gives + ' (worked out)' : 'Worked out by its rule';
              var ruleNote = document.createElement('p');
              ruleNote.className = 'ag-note';
              ruleNote.textContent = 'Leave empty to follow the rule, or type a value to set it by hand.';
              row.appendChild(ruleNote);
              break;

            case 'checkbox':
              input = document.createElement('input');
              input.type = 'checkbox';
              input.className = 'h-4 w-4 rounded border-edge text-accent focus:ring-accent';
              input.checked = currentVal === true || currentVal === 'true' || currentVal === 'on';
              break;

            default: // text, number, url
              var pl = field.type === 'text' ? state.choiceLists[field.key] : null;
              if (pl && pl.choices.length > 0) {
                row.appendChild(buildPicker(field, pl, String(currentVal)));
                container.appendChild(row);
                return;
              }
              if (pl && (field.choices || LISTABLE.indexOf(field.key) >= 0)) {
                var note = document.createElement('p');
                note.className = 'ag-note';
                note.textContent = (pl.systemName || 'This game system') + ' doesn\u2019t list these yet, type it in.';
                row.appendChild(note);
              }
              input = document.createElement('input');
              input.type = field.type === 'number' ? 'number' : (field.type === 'url' ? 'url' : 'text');
              input.className = 'input';
              input.value = String(currentVal);
              break;
          }

          input.id = 'attr-' + field.key;
          input.setAttribute('data-field-key', field.key);
          row.appendChild(input);
          if (state.eraChanged && Object.prototype.hasOwnProperty.call(state.eraChanged, field.key)) {
            row.appendChild(usualButton(field, input));
          }

          container.appendChild(row);
        });
      });
    }

    // buildStancePair is the edit form's one row for the pair: what players
    // see beside what is true, two selects that wrap on a narrow screen. Each
    // keeps its own data-field-key, so a save sends only the one that changed.
    function buildStancePair(pair) {
      var wrap = document.createElement('div');
      wrap.className = 'ag-pair';
      var who = Chronicle.gmTerm ? Chronicle.gmTerm() : 'GM';
      [[pair.stance, 'Players see', false], [pair.truth, 'Truly (only you)', true]].forEach(function (spec) {
        var field = spec[0];
        var cell = document.createElement('div');
        var label = document.createElement('label');
        label.className = 'block text-xs font-medium mb-1';
        label.style.color = 'var(--color-text-secondary)';
        label.htmlFor = 'attr-' + field.key;
        if (spec[2]) {
          var mark = document.createElement('i');
          mark.className = 'cb-dm fa-solid fa-eye-slash ag-truth-mark';
          mark.setAttribute('aria-hidden', 'true');
          label.appendChild(mark);
          label.title = 'Only the ' + who + ' sees this';
        }
        label.appendChild(document.createTextNode(spec[1]));
        cell.appendChild(label);
        var cur = (state.draft || state.fieldsData)[field.key];
        if (cur === undefined || cur === null) cur = '';
        var input = document.createElement('select');
        input.className = 'input';
        var empty = document.createElement('option');
        empty.value = '';
        empty.textContent = 'Select...';
        input.appendChild(empty);
        (field.options || []).forEach(function (opt) {
          var o = document.createElement('option');
          o.value = opt;
          o.textContent = opt;
          if (String(cur) === opt) o.selected = true;
          input.appendChild(o);
        });
        input.id = 'attr-' + field.key;
        input.setAttribute('data-field-key', field.key);
        cell.appendChild(input);
        wrap.appendChild(cell);
      });
      return wrap;
    }

    // buildLookPicker lists the lands or the skies a place can have. Empty is
    // "none of its own", and noneText says what the sky shows then.
    function buildLookPicker(cur, list, noneText) {
      var sel = document.createElement('select');
      sel.className = 'input';
      var none = document.createElement('option');
      none.value = '';
      none.textContent = noneText;
      sel.appendChild(none);
      var known = false;
      (list || []).forEach(function (t) {
        var o = document.createElement('option');
        o.value = t.id;
        o.textContent = t.name;
        if (t.id === cur) { o.selected = true; known = true; }
        sel.appendChild(o);
      });
      // A stored id the list no longer has stays selectable, so a save of
      // other fields never drops it silently.
      if (cur && !known) {
        var keep = document.createElement('option');
        keep.value = cur;
        keep.textContent = cur;
        keep.selected = true;
        sel.appendChild(keep);
      }
      return sel;
    }

    // buildClimatePicker lists the calendar's climates. Empty is "the same
    // as around it": the nearest parent's climate, else the world's, so the
    // first choice says which that would be.
    function buildClimatePicker(cur) {
      var book = state.climates || {};
      var sel = document.createElement('select');
      sel.className = 'input';
      var none = document.createElement('option');
      none.value = '';
      var inh = book.inherits, world = book.world;
      none.textContent = inh ? 'Same as around it (' + (inh.name || inh.climate) + (inh.from ? ', from ' + inh.from : '') + ')'
        : (world ? 'The world\u2019s climate (' + world.name + ')' : 'None');
      sel.appendChild(none);
      var groups = [['Natural', false], ['Magic', true]];
      var known = false;
      groups.forEach(function (g) {
        var og = document.createElement('optgroup');
        og.label = g[0];
        (book.choices || []).forEach(function (c) {
          if (!!c.magic !== g[1]) return;
          var o = document.createElement('option');
          o.value = c.id;
          o.textContent = c.name;
          if (c.id === cur) { o.selected = true; known = true; }
          og.appendChild(o);
        });
        if (og.children.length) sel.appendChild(og);
      });
      // A stored id the list no longer has stays selectable, so a save of
      // other fields never drops it silently.
      if (cur && !known) {
        var keep = document.createElement('option');
        keep.value = cur;
        keep.textContent = cur;
        keep.selected = true;
        sel.appendChild(keep);
      }
      return sel;
    }

    // usualButton puts a field the era version changes back to its usual
    // value; the version then stops changing it once saved.
    function usualButton(field, input) {
      var b = document.createElement('button');
      b.type = 'button';
      b.className = 'era-usual-val';
      b.textContent = 'Use the usual value (' + usualText(field) + ')';
      b.addEventListener('click', function () {
        var u = state.eraChanged[field.key];
        if (field.type === 'checkbox') input.checked = u === true || u === 'true' || u === 'on';
        else input.value = u === undefined || u === null ? '' : String(u);
        b.remove();
      });
      return b;
    }

    // --- Pick a date for a calendar date field ---

    // The hidden input holds "year-month-day|picks", the stored form
    // (field_dates.go); the visible year, month and day boxes and each
    // countdown's length choice write it. Without the campaign calendar the
    // month is a number.
    function buildDatePicker(field, currentVal) {
      var wrap = document.createElement('div');
      wrap.className = 'cd-pick';
      var hidden = document.createElement('input');
      hidden.type = 'hidden';
      hidden.setAttribute('data-field-key', field.key);
      hidden.value = currentVal;
      var m = /^(-?\d+)-(\d+)-(\d+)(?:\|([\d,]+))?$/.exec(currentVal.trim());
      var today = state.calendar ? state.calendar.today : null;
      var cur = m ? { y: m[1], m: m[2], d: m[3] } : { y: '', m: '', d: '' };
      var picks = m && m[4] ? m[4].split(',').map(Number) : [];

      var row = document.createElement('div');
      row.className = 'flex flex-wrap items-center gap-2';
      var day = numBox('Day', cur.d, 'w-16');
      var month;
      if (state.calendar && state.calendar.months && state.calendar.months.length) {
        month = document.createElement('select');
        month.className = 'input w-auto';
        month.setAttribute('aria-label', 'Month');
        var none = document.createElement('option');
        none.value = '';
        none.textContent = 'Month';
        month.appendChild(none);
        state.calendar.months.forEach(function (mo, i) {
          var o = document.createElement('option');
          o.value = String(i + 1);
          o.textContent = mo.name;
          if (String(i + 1) === cur.m) o.selected = true;
          month.appendChild(o);
        });
      } else {
        month = numBox('Month', cur.m, 'w-16');
      }
      var year = numBox('Year', cur.y, 'w-24');
      row.appendChild(day);
      row.appendChild(month);
      row.appendChild(year);
      if (today) {
        var t = document.createElement('button');
        t.type = 'button';
        t.className = 'btn-secondary text-xs';
        t.textContent = 'Today';
        t.addEventListener('click', function () {
          day.value = today.day; month.value = String(today.month); year.value = today.year;
          write();
        });
        row.appendChild(t);
      }
      var clear = document.createElement('button');
      clear.type = 'button';
      clear.className = 'btn-secondary text-xs';
      clear.textContent = 'Clear';
      clear.addEventListener('click', function () {
        day.value = ''; month.value = ''; year.value = '';
        write();
      });
      row.appendChild(clear);
      wrap.appendChild(row);

      // A countdown with more than one length lets this page pick one.
      var lens = [];
      (field.countdowns || []).forEach(function (cd, i) {
        if (!cd.lengths || cd.lengths.length < 2) { lens.push(null); return; }
        var lab = document.createElement('label');
        lab.className = 'flex flex-wrap items-center gap-2 text-xs mt-2';
        lab.style.color = 'var(--color-text-secondary)';
        lab.appendChild(document.createTextNode(cd.name));
        var sel = document.createElement('select');
        sel.className = 'input w-auto text-xs';
        cd.lengths.forEach(function (l, li) {
          var o = document.createElement('option');
          o.value = String(li);
          o.textContent = (li === 0 ? 'Usually' : l.name) + ', ' + l.days + (l.days === 1 ? ' day' : ' days');
          if ((picks[i] || 0) === li) o.selected = true;
          sel.appendChild(o);
        });
        sel.addEventListener('change', write);
        lab.appendChild(sel);
        wrap.appendChild(lab);
        lens.push(sel);
      });

      [day, month, year].forEach(function (b) { b.addEventListener('input', write); b.addEventListener('change', write); });

      function write() {
        if (!day.value || !month.value || !year.value) { hidden.value = ''; return; }
        var v = parseInt(year.value, 10) + '-' + parseInt(month.value, 10) + '-' + parseInt(day.value, 10);
        var p = lens.map(function (s) { return s ? parseInt(s.value, 10) : 0; });
        while (p.length && !p[p.length - 1]) p.pop();
        hidden.value = p.length ? v + '|' + p.join(',') : v;
      }

      function numBox(label, value, cls) {
        var i = document.createElement('input');
        i.type = 'number';
        i.className = 'input ' + cls;
        i.placeholder = label;
        i.setAttribute('aria-label', label);
        i.value = value;
        return i;
      }

      wrap.appendChild(hidden);
      return wrap;
    }

    // --- Pick a page for a link field ---

    // The hidden input holds the page id the save step reads; the visible box
    // searches the field's category by name. Pages the viewer can't open
    // never come back from the search, so none can be picked.
    function buildPagePicker(field, currentVal) {
      var wrap = document.createElement('div');
      var hidden = document.createElement('input');
      hidden.type = 'hidden';
      hidden.value = currentVal;
      hidden.setAttribute('data-field-key', field.key);
      wrap.appendChild(hidden);

      var listId = 'attr-' + field.key + '-pages';
      var box = document.createElement('input');
      box.type = 'search';
      box.className = 'input';
      box.id = 'attr-' + field.key;
      box.setAttribute('list', listId);
      box.placeholder = 'Type a page name';
      var sh = shownOf(field.key);
      box.value = sh && sh.text ? sh.text : '';
      var list = document.createElement('datalist');
      list.id = listId;
      wrap.appendChild(box);
      wrap.appendChild(list);

      var found = {}, timer = null, seq = 0;
      function search() {
        var q = box.value.trim(), mine = ++seq;
        var url = '/campaigns/' + encodeURIComponent(campaignId) + '/entities/search?q=' + encodeURIComponent(q) +
          (field.link_to ? '&type=' + encodeURIComponent(field.link_to) : '');
        Chronicle.apiFetch(url).then(function (r) { return r.ok ? r.json() : { results: [] }; }).then(function (d) {
          if (mine !== seq) return;
          list.innerHTML = '';
          found = {};
          (d.results || []).forEach(function (p) {
            if (p.id === entityId) return;
            found[p.name.toLowerCase()] = p.id;
            var o = document.createElement('option');
            o.value = p.name;
            list.appendChild(o);
          });
          pick();
        }).catch(function () {});
      }
      // An exact name sets the link; an emptied box clears it; anything else
      // keeps the page already linked until a name matches.
      function pick() {
        var name = box.value.trim().toLowerCase();
        if (!name) hidden.value = '';
        else if (found[name]) hidden.value = found[name];
      }
      box.addEventListener('input', function () {
        pick();
        clearTimeout(timer);
        timer = setTimeout(search, 200);
      });
      search();
      return wrap;
    }

    // --- Pick from the system's list ---

    // A hidden input keeps the value the save step already reads
    // (data-field-key); the visible button opens the shared picker, which
    // only hands the chosen NAME back. Nothing is saved until Done.
    function buildPicker(field, list, currentVal) {
      var wrap = document.createElement('div');

      var hidden = document.createElement('input');
      hidden.type = 'hidden';
      hidden.id = 'attr-' + field.key;
      hidden.value = currentVal;
      hidden.setAttribute('data-field-key', field.key);
      wrap.appendChild(hidden);

      var btn = document.createElement('button');
      btn.type = 'button';
      btn.className = 'ag-pick';
      btn.setAttribute('aria-expanded', 'false');
      function paint() {
        btn.innerHTML = '';
        var span = document.createElement('span');
        if (hidden.value) {
          span.textContent = hidden.value;
        } else {
          span.className = 'ph';
          span.textContent = 'Pick ' + field.label.toLowerCase();
        }
        btn.appendChild(span);
        var chev = document.createElement('i');
        chev.className = 'fa-solid fa-chevron-down chev';
        btn.appendChild(chev);
      }
      paint();
      btn.addEventListener('click', function () {
        Chronicle.pickChoice({
          campaignId: campaignId,
          fieldKey: field.key,
          label: field.label,
          current: hidden.value,
          anchorEl: btn,
          save: false,
          choices: list
        }).then(function (res) {
          if (res) { hidden.value = res.value; paint(); }
        });
      });
      wrap.appendChild(btn);
      return wrap;
    }

    // --- Customize panel (per-entity field overrides) ---

    function renderCustomizePanel(container) {
      var overrides = state.fieldOverrides || { added: [], hidden: [], modified: {} };

      // Header.
      var info = document.createElement('div');
      info.className = 'text-xs mb-3';
      info.style.color = 'var(--color-text-muted)';
      info.textContent = 'Toggle fields on/off or add custom fields for this page only.';
      container.appendChild(info);

      // Toggle list for type-level fields.
      var toggleLabel = document.createElement('div');
      toggleLabel.className = 'text-[10px] font-semibold uppercase tracking-wider mb-1.5';
      toggleLabel.style.color = 'var(--color-text-muted)';
      toggleLabel.textContent = 'Category Fields';
      container.appendChild(toggleLabel);

      var hiddenSet = {};
      (overrides.hidden || []).forEach(function (k) { hiddenSet[k] = true; });

      state.typeFields.forEach(function (field) {
        var row = document.createElement('div');
        row.className = 'flex items-center justify-between py-1';

        var lbl = document.createElement('span');
        lbl.className = 'text-sm';
        lbl.style.color = hiddenSet[field.key] ? 'var(--color-text-muted)' : 'var(--color-text-primary)';
        lbl.textContent = field.label;
        if (hiddenSet[field.key]) {
          lbl.style.textDecoration = 'line-through';
        }
        row.appendChild(lbl);

        var toggle = document.createElement('button');
        toggle.type = 'button';
        toggle.className = 'text-xs px-2 py-0.5 rounded border';
        if (hiddenSet[field.key]) {
          toggle.textContent = 'Hidden';
          toggle.style.color = 'var(--color-text-muted)';
          toggle.style.borderColor = 'var(--color-border)';
        } else {
          toggle.textContent = 'Visible';
          toggle.style.color = 'var(--color-accent)';
          toggle.style.borderColor = 'var(--color-accent)';
        }
        toggle.addEventListener('click', function () {
          if (hiddenSet[field.key]) {
            delete hiddenSet[field.key];
          } else {
            hiddenSet[field.key] = true;
          }
          overrides.hidden = Object.keys(hiddenSet);
          render();
        });
        row.appendChild(toggle);
        container.appendChild(row);
      });

      // Added fields section.
      var addedLabel = document.createElement('div');
      addedLabel.className = 'text-[10px] font-semibold uppercase tracking-wider mb-1.5 mt-4';
      addedLabel.style.color = 'var(--color-text-muted)';
      addedLabel.textContent = 'Custom Fields (this page only)';
      container.appendChild(addedLabel);

      var addedFields = overrides.added || [];
      addedFields.forEach(function (f, idx) {
        var row = document.createElement('div');
        row.className = 'flex items-center gap-2 mb-1';

        var nameInput = document.createElement('input');
        nameInput.type = 'text';
        nameInput.className = 'input text-sm flex-1';
        nameInput.placeholder = 'Field name';
        nameInput.value = f.label || '';
        nameInput.addEventListener('input', function () {
          f.label = nameInput.value;
          f.key = nameInput.value.toLowerCase().replace(/[^a-z0-9]+/g, '_').replace(/^_|_$/g, '') || 'custom_field';
        });
        row.appendChild(nameInput);

        var typeSelect = document.createElement('select');
        typeSelect.className = 'input text-sm w-24';
        ['text', 'number', 'textarea', 'url', 'checkbox', 'select'].forEach(function (t) {
          var opt = document.createElement('option');
          opt.value = t;
          opt.textContent = t.charAt(0).toUpperCase() + t.slice(1);
          if (f.type === t) opt.selected = true;
          typeSelect.appendChild(opt);
        });
        typeSelect.addEventListener('change', function () { f.type = typeSelect.value; });
        row.appendChild(typeSelect);

        var delBtn = document.createElement('button');
        delBtn.type = 'button';
        delBtn.className = 'text-red-400 hover:text-red-600 text-xs p-1';
        delBtn.innerHTML = '<i class="fa-solid fa-xmark"></i>';
        delBtn.addEventListener('click', function () {
          addedFields.splice(idx, 1);
          overrides.added = addedFields;
          render();
        });
        row.appendChild(delBtn);

        container.appendChild(row);
      });

      // Add field button.
      var addBtn = document.createElement('button');
      addBtn.type = 'button';
      addBtn.className = 'text-xs text-accent hover:text-accent-hover mt-1';
      addBtn.innerHTML = '<i class="fa-solid fa-plus word-ic mr-1"></i> Add Field';
      addBtn.addEventListener('click', function () {
        addedFields.push({ key: '', label: '', type: 'text', section: 'Custom' });
        overrides.added = addedFields;
        render();
      });
      container.appendChild(addBtn);

      // Button row: Save + Reset.
      var btnRow = document.createElement('div');
      btnRow.className = 'flex items-center gap-2 mt-4';

      // Save button.
      var saveBtn = document.createElement('button');
      saveBtn.type = 'button';
      saveBtn.className = 'chronicle-editor__edit-btn chronicle-editor__edit-btn--done flex-1';
      saveBtn.innerHTML = '<i class="fa-solid fa-check word-ic" style="font-size:11px"></i> Save Customizations';
      saveBtn.addEventListener('click', function () {
        saveOverrides(overrides);
      });
      btnRow.appendChild(saveBtn);

      // Reset to template button (only shown if overrides exist).
      if (state.fieldOverrides) {
        var resetBtn = document.createElement('button');
        resetBtn.type = 'button';
        resetBtn.className = 'chronicle-editor__edit-btn flex-shrink-0';
        resetBtn.style.color = 'var(--color-text-muted)';
        resetBtn.title = 'Reset to category template';
        resetBtn.innerHTML = '<i class="fa-solid fa-rotate-left word-ic" style="font-size:11px"></i> Reset';
        resetBtn.addEventListener('click', function () {
          askReset(btnRow);
        });
        btnRow.appendChild(resetBtn);
      }

      container.appendChild(btnRow);
    }

    // askReset puts the question in the button row's place, so it sits right
    // where the person clicked. The row is only hidden, not rebuilt, because
    // rebuilding would throw away customizations not saved yet.
    function askReset(btnRow) {
      if (btnRow.querySelector('[data-reset-ask]')) return;
      var ask = document.createElement('div');
      ask.className = 'ag-confirm flex-1';
      ask.setAttribute('data-reset-ask', '1');
      ask.setAttribute('role', 'alertdialog');
      ask.setAttribute('aria-label', 'Reset to the category template');
      var p = document.createElement('p');
      p.textContent = 'Reset to the category template?';
      var small = document.createElement('small');
      small.textContent = 'Custom fields and visibility changes on this page will be lost.';
      var row = document.createElement('div');
      row.className = 'flex items-center gap-2 mt-2';
      var yes = document.createElement('button');
      yes.type = 'button';
      yes.className = 'chronicle-editor__edit-btn';
      yes.style.color = 'var(--color-danger-strong, #dc2626)';
      yes.textContent = 'Reset';
      var keep = document.createElement('button');
      keep.type = 'button';
      keep.className = 'chronicle-editor__edit-btn';
      keep.textContent = 'Keep my changes';
      row.appendChild(yes);
      row.appendChild(keep);
      ask.appendChild(p);
      ask.appendChild(small);
      ask.appendChild(row);

      var shown = Array.prototype.slice.call(btnRow.children);
      shown.forEach(function (c) { c.hidden = true; });
      btnRow.appendChild(ask);
      yes.focus();

      function close() {
        ask.remove();
        shown.forEach(function (c) { c.hidden = false; });
      }
      keep.addEventListener('click', close);
      ask.addEventListener('keydown', function (e) {
        if (e.key === 'Escape') { e.stopPropagation(); close(); }
      });
      yes.addEventListener('click', function () {
        yes.disabled = true;
        keep.disabled = true;
        yes.textContent = 'Resetting\u2026';
        resetOverrides();
      });
    }

    function resetOverrides() {
      if (state.isSaving) return;
      state.isSaving = true;

      Chronicle.apiFetch(overridesEndpoint, {
        method: 'DELETE'
      })
        .then(function (r) {
          if (!r.ok) throw new Error('Failed to reset overrides');
          state.fieldOverrides = null;
          state.isCustomizing = false;
          state.isSaving = false;
          // Reload to get type-level fields without overrides.
          return Chronicle.apiFetch(config.endpoint);
        })
        .then(function (r) {
          if (!r.ok) throw new Error('Failed to reload fields');
          return r.json();
        })
        .then(function (data) {
          state.fields = data.fields || [];
          state.typeFields = data.type_fields || data.fields || [];
          state.fieldsData = data.fields_data || {};
          state.fieldOverrides = data.field_overrides || null;
          render();
        })
        .catch(function (err) {
          console.error('[attributes] Reset overrides failed:', err);
          state.error = 'Failed to reset customizations.';
          state.isSaving = false;
          render();
        });
    }

    function saveOverrides(overrides) {
      if (state.isSaving) return;
      state.isSaving = true;

      Chronicle.apiFetch(overridesEndpoint, {
        method: 'PUT',
        body: overrides
      })
        .then(function (r) {
          if (!r.ok) throw new Error('Failed to save overrides');
          state.fieldOverrides = overrides;
          state.isCustomizing = false;
          state.isSaving = false;
          // Reload to get merged fields.
          return Chronicle.apiFetch(config.endpoint);
        })
        .then(function (r) {
          if (!r.ok) throw new Error('Failed to reload fields');
          return r.json();
        })
        .then(function (data) {
          state.fields = data.fields || [];
          state.fieldsData = data.fields_data || {};
          state.fieldOverrides = data.field_overrides || null;
          render();
        })
        .catch(function (err) {
          console.error('[attributes] Save overrides failed:', err);
          state.error = 'Failed to save customizations.';
          state.isSaving = false;
          render();
        });
    }

    // --- Save ---

    // editableFields is what the edit form shows: every field, or for a
    // claimed owner only the ones they may change.
    function editableFields() {
      if (!ownerMode()) return state.fields;
      return state.fields.filter(function (f) { return state.ownerFields.indexOf(f.key) >= 0; });
    }

    // changedFields reads the edit form and returns only the keys whose value
    // differs from what was loaded; an emptied field becomes emptyAs. Sending
    // just these keeps every value the form never showed (a hidden field,
    // one another tool wrote) as it is.
    function changedFields(emptyAs) {
      var patch = {};
      editableFields().forEach(function (field) {
        var input = el.querySelector('[data-field-key="' + field.key + '"]');
        if (!input) return;
        var was = state.fieldsData[field.key];
        var now = field.type === 'checkbox' ? input.checked : input.value;
        // An unset checkbox shows unticked, so leaving it so is no change.
        if (was === undefined || was === null) was = field.type === 'checkbox' ? false : '';
        if (String(was) === String(now)) return;
        patch[field.key] = now === '' ? emptyAs : now;
      });
      return patch;
    }

    // saveOwnFields sends a claimed owner's changes as a patch: only the keys
    // they changed, an emptied one as null, since the server refuses them a
    // whole-map write.
    function saveOwnFields() {
      var patch = changedFields(null);
      if (!Object.keys(patch).length) {
        state.isSaving = false;
        state.isEditing = false;
        state.draft = null;
        render();
        return;
      }
      Chronicle.apiFetch(config.endpoint, { method: 'PUT', body: { fields_patch: patch } })
        .then(function (r) {
          if (!r.ok) {
            return r.json().catch(function () { return {}; }).then(function (b) {
              var e = new Error('Failed to save fields');
              e.said = b && b.message;
              throw e;
            });
          }
          return r.json().catch(function () { return {}; }).then(function (b) {
            state.draft = null;
            state.isEditing = false;
            state.isSaving = false;
            state.notice = failedNote(b);
            // Changing a pick can clear what was bought with the old one, and
            // an Ask first pick is held for the Director, so read the page
            // back rather than guess.
            return reload();
          });
        })
        .catch(function (err) {
          console.error('[attributes] Save failed:', err);
          var draft = {};
          Object.keys(state.fieldsData).forEach(function (k) { draft[k] = state.fieldsData[k]; });
          Object.keys(patch).forEach(function (k) { draft[k] = patch[k] === null ? '' : patch[k]; });
          state.draft = draft;
          state.error = err.said || 'Failed to save. Please try again.';
          state.isSaving = false;
          render();
        });
    }

    function saveFields() {
      if (state.isSaving) return;
      state.isSaving = true;
      state.error = null;
      if (ownerMode()) {
        saveOwnFields();
        return;
      }

      // Only the changed keys go, as a patch: a whole map built from the form
      // would erase every value the form does not show. An emptied field is
      // stored as an empty string.
      var patch = changedFields('');
      if (!Object.keys(patch).length) {
        state.isSaving = false;
        state.isEditing = false;
        state.draft = null;
        render();
        return;
      }
      var newData = {};
      Object.keys(state.fieldsData).forEach(function (k) { newData[k] = state.fieldsData[k]; });
      Object.keys(patch).forEach(function (k) { newData[k] = patch[k]; });

      Chronicle.apiFetch(config.endpoint, {
        method: 'PUT',
        body: { fields_patch: patch }
      })
        .then(function (r) {
          if (!r.ok) {
            return r.json().catch(function () { return {}; }).then(function (b) {
              var e = new Error('Failed to save fields');
              e.said = b && b.message;
              throw e;
            });
          }
          return r.json().catch(function () { return {}; }).then(function (b) {
          state.fieldsData = newData;
          state.draft = null;
          state.isEditing = false;
          state.isSaving = false;
          state.notice = failedNote(b);
          if (b.requests && b.requests.length) { reload(); return; }
          render();
          // An era version keeps only what differs from the usual page, so
          // read back which fields it now changes.
          // Links, rules and local words are worked out by the server, so
          // they are read back too.
          if (config.era || Object.keys(state.shown || {}).length ||
            state.fields.some(function (f) { return f.type === 'link' || f.type === 'rule' || f.type === 'calendar_date' || f.type === 'climate' || f.type === 'terrain' || f.type === 'sky'; })) reload();
          });
        })
        .catch(function (err) {
          console.error('[attributes] Save failed:', err);
          state.draft = newData;
          state.error = err.said || 'Failed to save. Please try again.';
          state.isSaving = false;
          render();
        });
    }
  },

  destroy: function (el) {
    if (el._attributesTokenSaved) document.removeEventListener('chronicle:token-saved', el._attributesTokenSaved);
    if (el._attributesMarks) {
      el._attributesMarks.stop();
      document.removeEventListener('chronicle:deck-effects-changed', el._attributesMarks.onMarksChanged);
      window.removeEventListener('chronicle:decks-changed', el._attributesMarks.marksSoon);
    }
    el.innerHTML = '';
    delete el._attributesState;
    delete el._attributesTokenSaved;
    delete el._attributesMarks;
  }
});
