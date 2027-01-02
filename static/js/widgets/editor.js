/**
 * editor.js -- Chronicle Rich Text Editor Widget
 *
 * TipTap-based WYSIWYG editor with autosave, mounted on
 * data-widget="editor". Config: data-endpoint (required),
 * data-campaign-id (required for @mentions and pictures), data-editable
 * (default false), data-autosave seconds (default 30),
 * data-outline (an "On this page" outline, editor_outline.js),
 * data-local (the host keeps the text: always editing, no endpoint, no
 * saving, and a Hint button; read and set it through Chronicle.EditorText).
 *
 * Content is stored as ProseMirror JSON in `entry` and pre-rendered to
 * `entry_html` for display. When editor_mention.js is loaded and a
 * campaign ID is set, typing @ triggers entity-mention search, and typing
 * [[ links a Journal note or a page (editor_notelink.js). A note link is
 * stored by id only and labelled for each reader.
 */
(function () {
  'use strict';

  // Ensure TipTap bundle is loaded.
  if (!window.TipTap) {
    console.error('[Editor] TipTap bundle not loaded. Include tiptap-bundle.min.js before editor.js.');
    return;
  }

  var Editor = TipTap.Editor;
  var StarterKit = TipTap.StarterKit;
  var Placeholder = TipTap.Placeholder;
  var Underline = TipTap.Underline;

  // Use MentionLink (extended Link with entity mention attributes) if
  // available, otherwise fall back to standard Link. MentionLink preserves
  // data-mention-id and data-entity-preview through the ProseMirror JSON
  // round-trip so hover preview cards work after save/reload.
  var Link = (Chronicle && Chronicle.MentionLink) || TipTap.Link;
  var Table = TipTap.Table;
  var TableRow = TipTap.TableRow;
  var TableCell = TipTap.TableCell;
  var TableHeader = TipTap.TableHeader;
  var TaskList = TipTap.TaskList;
  var TaskItem = TipTap.TaskItem;
  var CodeBlockLowlight = TipTap.CodeBlockLowlight;
  var lowlight = TipTap.lowlight;

  // Store editor instances for cleanup.
  var editors = new WeakMap();

  // Template prompts: a hint carried on an empty line (data-prompt), shown
  // greyed while editing and dropped for good once the line has text. The
  // HTML sanitizer drops the attribute and players' copies lose it, so a
  // prompt is never page content.
  var TemplatePrompt = TipTap.Extension && TipTap.Extension.create({
    name: 'templatePrompt',
    addGlobalAttributes: function () {
      return [{
        types: ['paragraph', 'heading'],
        attributes: {
          prompt: {
            default: null,
            parseHTML: function (node) { return node.getAttribute('data-prompt'); },
            renderHTML: function (attrs) { return attrs.prompt ? { 'data-prompt': attrs.prompt } : {}; },
          },
        },
      }];
    },
    // A phone keyboard composes each word on the line, and redrawing the line
    // under it doubles letters, so the prompt waits for the word to be done.
    onCreate: function () {
      var editor = this.editor, storage = this.storage;
      editor.view.dom.addEventListener('compositionend', function () {
        setTimeout(function () {
          if (!editor.isDestroyed && !editor.view.composing) clearWrittenPrompts(editor, storage.cause);
        }, 50);
      });
    },
    onUpdate: function (p) {
      this.storage.cause = p && p.transaction;
      if (!this.editor.view.composing) clearWrittenPrompts(this.editor, this.storage.cause);
    },
  });

  /**
   * Drops the prompt from every line that now has text. It is tied to the
   * typing that caused it, so one undo takes the words out and brings the
   * prompt back.
   */
  function clearWrittenPrompts(editor, cause) {
    var tr = null;
    editor.state.doc.descendants(function (node, pos) {
      if (node.attrs && node.attrs.prompt && node.content.size > 0) {
        tr = tr || editor.state.tr;
        tr.setNodeMarkup(pos, undefined, Object.assign({}, node.attrs, { prompt: null }));
      }
    });
    if (tr) editor.view.dispatch(cause ? tr.setMeta('appendedTransaction', cause) : tr.setMeta('addToHistory', false));
  }

  function hintable(node) { return node.type.name === 'paragraph' || node.type.name === 'heading'; }

  /** A line's plain words, or null when it holds something a hint can't. */
  function hintWords(node) {
    var words = '', plain = true;
    node.forEach(function (child) {
      if (child.type.name === 'hardBreak') words += ' ';
      else if (child.isText) words += child.text;
      else plain = false;
    });
    return plain ? words.trim() : null;
  }

  function holdsMark(node, name) {
    var found = false;
    node.descendants(function (n) {
      if (n.marks.some(function (m) { return m.type.name === name; })) found = true;
    });
    return found;
  }

  /**
   * Turns the lines the selection touches into hints, or, when they all are
   * hints already, back into words. A line with a secret stays as it is: a
   * hint reaches everyone who writes, so it would tell them the secret. So
   * does one with a link: a hint is plain words, which would show the name of
   * a page some of them can't open.
   */
  function toggleHint(editor) {
    var state = editor.state, sel = state.selection;
    var words = [], hints = [], secret = false, link = false, mixed = false;
    state.doc.nodesBetween(sel.from, sel.to, function (node, pos) {
      if (!node.isTextblock) return true;
      if (!hintable(node)) { mixed = true; return false; }
      if (node.attrs.prompt && !node.content.size) hints.push({ node: node, pos: pos });
      else if (node.content.size) {
        var text = hintWords(node);
        if (holdsMark(node, 'secret')) secret = true;
        else if (holdsMark(node, 'link')) link = true;
        else if (text) words.push({ node: node, pos: pos, text: text });
        else if (text === null) mixed = true;
      }
      return false;
    });
    var tr = state.tr;
    if (words.length) {
      words.reverse().forEach(function (l) {
        tr.delete(l.pos + 1, l.pos + 1 + l.node.content.size);
        tr.setNodeMarkup(l.pos, undefined, Object.assign({}, l.node.attrs, { prompt: l.text }));
      });
    } else if (hints.length && !secret && !link && !mixed) {
      hints.reverse().forEach(function (l) {
        tr.setNodeMarkup(l.pos, undefined, Object.assign({}, l.node.attrs, { prompt: null }));
        tr.insertText(l.node.attrs.prompt, l.pos + 1);
      });
    }
    if (tr.docChanged) editor.view.dispatch(tr);
    editor.view.focus();
    if (secret) Chronicle.notify('That line has a secret in it, so it stays as words.', 'info');
    else if (link) Chronicle.notify('That line has a link in it, so it stays as words.', 'info');
    else if (mixed && !tr.docChanged) Chronicle.notify('Only plain lines and headings can be hints.', 'info');
    else if (!tr.docChanged) Chronicle.notify('Write a line first, then press Hint.', 'info');
  }

  function onHint(editor) {
    var node = editor.state.selection.$from.parent;
    return !!(node.attrs && node.attrs.prompt && !node.content.size);
  }

  Chronicle.register('editor', {
    /**
     * Initialize the editor widget on a DOM element.
     *
     * The editor starts in read-only "view" mode by default, even when the
     * user has edit permissions. An "Edit" button lets them enter edit mode
     * which reveals the toolbar and enables typing. This prevents accidental
     * edits and provides a cleaner reading experience.
     *
     * @param {HTMLElement} el - Mount point element.
     * @param {Object} config - Parsed data-* attributes.
     */
    init: function (el, config) {
      var endpoint = config.endpoint;
      var campaignId = config.campaignId || '';
      // The host keeps this text (a starting text in the Customizer).
      var local = config.local === true;
      if (local) endpoint = '';
      var canEdit = local || config.editable === true; // user has permission to edit
      var autosaveInterval = config.autosave || 30;
      // A mount may name its own header and empty-state text, and may say
      // that it holds no GM-only text (a game night's recap, which every
      // member reads), which drops the Secret button and GM-only pictures.
      var label = config.label || 'Entry';
      var placeholder = config.placeholder || 'Begin writing your entry...';
      var allowSecrets = config.secrets !== false;
      // Players read this text (an open page, a recap), so the link pickers
      // ask before linking a page they can't read.
      var hostOpen = config.openToPlayers === true;
      // The page may have sent the text with itself. It sits inside the mount,
      // which is cleared just below, so it is taken out first.
      var seed = Chronicle.firstPaint(el);
      // Create editor container structure.
      el.innerHTML = '';
      el.classList.add('chronicle-editor');

      // Header bar with title and edit/done toggle (visible when user can edit).
      var headerEl = null;
      if (canEdit && !local) {
        headerEl = document.createElement('div');
        headerEl.className = 'chronicle-editor__header';
        headerEl.dataset.label = label;
        el.appendChild(headerEl);
        renderHeader(headerEl, false);
      }

      var toolbar = null;
      var contentEl = document.createElement('div');
      contentEl.className = 'chronicle-editor__content';

      var statusEl = document.createElement('div');
      statusEl.className = 'chronicle-editor__status';
      statusEl.style.display = 'none'; // hidden in view mode

      // Toolbar is created but hidden until edit mode is activated.
      if (canEdit) {
        toolbar = createToolbar(allowSecrets, local);
        toolbar.style.display = 'none'; // hidden in view mode
        el.appendChild(toolbar);
      }
      el.appendChild(contentEl);
      if (canEdit && !local) {
        el.appendChild(statusEl);
      }

      // Configure TipTap extensions. StarterKit is configured to exclude Link
      // and Underline so we can provide our own configured versions without
      // triggering "Duplicate extension names" warnings.
      var extensions = [
        StarterKit.configure({
          heading: { levels: [1, 2, 3] },
          link: false,
          underline: false,
          codeBlock: false, // Replaced by CodeBlockLowlight for syntax highlighting.
        }),
        // Every empty line is checked so a template's prompts show at once,
        // list items included; CSS shows the general hint only on an empty page.
        Placeholder.configure({
          showOnlyCurrent: false,
          includeChildren: true,
          placeholder: function (p) { return (p.node.attrs && p.node.attrs.prompt) || placeholder; },
        }),
        Link.configure({
          openOnClick: true, // always clickable in view mode, reconfigured in edit mode
          HTMLAttributes: { class: 'text-accent hover:underline' },
        }),
        Underline,
      ];
      if (TemplatePrompt) extensions.push(TemplatePrompt);

      // Add table extensions if available in the bundle.
      if (Table) {
        extensions.push(
          Table.configure({ resizable: true, HTMLAttributes: { class: 'chronicle-table' } }),
          TableRow,
          TableCell,
          TableHeader
        );
      }

      // Checklists. In the schema for every reader so a page holding one loads
      // as a checklist. A reader can't tick a box: nothing keeps ticks per
      // player (TODO(#2388)).
      if (TaskList && TaskItem) {
        extensions.push(TaskList, TaskItem.configure({ nested: true }));
      }

      // Add code block with syntax highlighting if lowlight is available.
      if (CodeBlockLowlight && lowlight) {
        extensions.push(
          CodeBlockLowlight.configure({
            lowlight: lowlight,
            defaultLanguage: null, // Auto-detect.
          })
        );
      }

      // Add inline secrets mark if extension is loaded.
      if (Chronicle.SecretMark && allowSecrets) {
        extensions.push(Chronicle.SecretMark, Chronicle.SecretBlock);
      }

      // Pictures inside the text. Always in the schema so a page holding
      // one loads for every reader; only editors can add them.
      if (Chronicle.EditorImage) {
        extensions.push(Chronicle.EditorImage.extension);
      }

      // Rolling-table rollers. In the schema for everyone so a page holding
      // one loads; the server strips them before players get the page.
      if (Chronicle.EditorRollTable) {
        extensions.push(Chronicle.EditorRollTable.extension);
      }

      // Mermaid diagrams. In the schema for everyone so a page holding one
      // loads; the drawing library is fetched only when one is drawn.
      if (Chronicle.EditorDiagram && Chronicle.EditorDiagram.extension) {
        extensions.push(Chronicle.EditorDiagram.extension);
      }

      // [[links]] to notes. Always in the schema, so a body holding one
      // loads anywhere; reading, a click opens the Journal at the note,
      // unless this reader can't see it. While editing a click selects it.
      var editorRef = { current: null };
      if (Chronicle.NoteLink) {
        extensions.push(Chronicle.NoteLink.configure({
          campaignId: campaignId,
          onOpen: function (noteId) {
            var ed = editorRef.current;
            if (!ed || ed.isEditable || !campaignId) return;
            if (Chronicle.NoteLabels && Chronicle.NoteLabels.get(campaignId, noteId) === null) return;
            Chronicle.go('/campaigns/' + encodeURIComponent(campaignId) + '/journal/' + encodeURIComponent(noteId));
          },
        }));
      }

      // Foundry scene mentions. Always in the schema, so a body holding one
      // loads for every reader; the owner and co-DMs see whether the map
      // exists in Foundry, everyone else just the name.
      if (Chronicle.SceneMention) {
        extensions.push(Chronicle.SceneMention.configure({ campaignId: campaignId }));
      }

      // Build editor props. When mention extension is available and editor
      // is editable, intercept keydown events to let the mention popup
      // handle arrow keys, Enter, and Escape before ProseMirror processes them.
      var editorProps = {
        // ProseMirror gives the editable area role="textbox"; without a name a
        // screen reader announces only "edit text".
        attributes: {
          class: 'prose prose-sm max-w-none focus:outline-none min-h-[200px] p-4 text-fg-body',
          'aria-label': label,
          'aria-multiline': 'true',
        },
      };

      // We store references to extensions here so the keydown handler
      // closure can access them. They will be set after editor creation.
      var mentionExtRef = { current: null };
      var wikiExtRef = { current: null };
      var slashExtRef = { current: null };

      // Pasting or dropping picture files uploads them into the campaign.
      if (canEdit && campaignId && Chronicle.EditorImage) {
        var takeImages = function (view, files, pos) {
          if (!files.length || !view.editable) return false;
          Chronicle.EditorImage.uploadAndInsert(editorRef.current, campaignId, files, pos);
          return true;
        };
        editorProps.handlePaste = function (view, event) {
          return takeImages(view, Chronicle.EditorImage.imageFiles(event.clipboardData));
        };
        editorProps.handleDrop = function (view, event, slice, moved) {
          if (moved) return false;
          var files = Chronicle.EditorImage.imageFiles(event.dataTransfer);
          if (!files.length) return false;
          event.preventDefault();
          var at = view.posAtCoords({ left: event.clientX, top: event.clientY });
          return takeImages(view, files, at ? at.pos : undefined);
        };
      }

      if (canEdit) {
        editorProps.handleKeyDown = function (view, event) {
          // Let mention popup handle keys first (if active).
          if (mentionExtRef.current && mentionExtRef.current.onKeyDown(null, event)) {
            return true;
          }
          // Then the [[ picker.
          if (wikiExtRef.current && wikiExtRef.current.onKeyDown(null, event)) {
            return true;
          }
          // Then let slash command popup handle keys (if active).
          if (slashExtRef.current && slashExtRef.current.onKeyDown(null, event)) {
            return true;
          }
          return false;
        };
      }

      // Create TipTap editor instance -- always starts read-only.
      var editor = new Editor({
        element: contentEl,
        extensions: extensions,
        editable: false, // start in view mode
        content: '<p></p>',
        editorProps: editorProps,
      });
      editorRef.current = editor;
      // Read by the slash menu's Picture command.
      editor.chronicleCampaignId = campaignId;
      if (!allowSecrets) editor.chronicleNoGmOnly = true;

      // --- @Mention Extension ---
      // Initialize mention support if the extension module is loaded and we
      // have a campaign ID to search against. The mention extension hooks into
      // editor events to detect the @ trigger and manage the popup lifecycle.
      var mentionExt = null;
      if (canEdit && campaignId && Chronicle.MentionExtension) {
        mentionExt = Chronicle.MentionExtension({ campaignId: campaignId, systemId: config.systemId || '', hostOpen: hostOpen });
        mentionExt.onCreate(editor);
        // Set the ref so the editorProps.handleKeyDown closure can access it.
        mentionExtRef.current = mentionExt;
      }

      // --- [[ picker ---
      // Offers the reader's own Journal notes (visible and not archived),
      // then pages. The notes load once, on the first [[.
      var wikiExt = null;
      if (canEdit && campaignId && Chronicle.WikiLinkExtension) {
        var linkNotes = null;
        var loadLinkNotes = function () {
          if (linkNotes) return;
          linkNotes = [];
          Chronicle.apiFetch('/campaigns/' + encodeURIComponent(campaignId) + '/notes/index')
            .then(function (r) { return r.ok ? r.json() : { notes: [] }; })
            .then(function (idx) {
              linkNotes = ((idx && idx.notes) || []).filter(function (n) { return !n.isFolder && !n.archived; });
              if (Chronicle.NoteLabels) Chronicle.NoteLabels.prime(campaignId, linkNotes);
              if (wikiExt) wikiExt.refresh();
            })
            .catch(function () { /* pages are still offered */ });
        };
        wikiExt = Chronicle.WikiLinkExtension({
          campaignId: campaignId,
          hostOpen: hostOpen,
          notes: function (query) {
            loadLinkNotes();
            var q = (query || '').trim().toLowerCase();
            var starts = [];
            var within = [];
            linkNotes.forEach(function (n) {
              var t = (n.title || '').toLowerCase();
              if (!q || t.indexOf(q) === 0) starts.push(n);
              else if (t.indexOf(q) !== -1) within.push(n);
            });
            return starts.concat(within).slice(0, 6).map(function (n) {
              return { id: n.id, title: n.title || 'Untitled', sub: 'Journal note' };
            });
          },
        });
        wikiExt.onCreate(editor);
        wikiExtRef.current = wikiExt;
      }

      // --- Slash Command Extension ---
      // Initialize slash command menu if the module is loaded. Typing "/"
      // at the start of a line opens a command palette for block insertion.
      var slashExt = null;
      if (canEdit && Chronicle.SlashCommands) {
        slashExt = Chronicle.SlashCommands();
        slashExt.onCreate(editor);
        slashExtRef.current = slashExt;
      }

      // Track state.
      var state = {
        editor: editor,
        endpoint: endpoint,
        campaignId: campaignId,
        autosaveTimer: null,
        typingTimer: null,
        editSeq: 0,
        dirty: false,
        saving: false,
        statusEl: statusEl,
        toolbar: toolbar,
        headerEl: headerEl,
        mentionExt: mentionExt,
        wikiExt: wikiExt,
        slashExt: slashExt,
        canEdit: canEdit,
        isEditing: false, // tracks current edit mode state
        el: el,
        local: local,
        autosaveInterval: local ? 0 : autosaveInterval,
        contentEl: contentEl,
        rev: null, // text revision this editor is based on (see saveContent)
        conflict: null, // set while someone else's save is waiting on a choice
        startEditing: canEdit && config.startEditing === true,
      };

      editors.set(el, state);

      // Update toolbar active states on selection change.
      if (canEdit && toolbar) {
        editor.on('selectionUpdate', function () {
          updateToolbarState(editor, toolbar);
        });
        editor.on('transaction', function () {
          updateToolbarState(editor, toolbar);
          if (state.phoneRow) state.phoneRow.refresh();
        });
        // An editor in a dialog keeps its own short toolbar.
        if (!local && Chronicle.phoneRow) {
          state.phoneRow = Chronicle.phoneRow.attach({
            el: el, editor: editor, secrets: allowSecrets,
            run: function (cmd) { executeCommand(editor, cmd); },
            insert: function (action, anchor) { executeInsert(state, action, anchor); },
            paint: function (row) { updateToolbarState(editor, row); },
          });
          if (state.phoneRow) toolbar.classList.add('chronicle-editor__toolbar--desk');
        }
      }

      // Wire mention extension into editor update events so it can
      // detect the @ trigger and update the suggestion popup. Only fires
      // on content changes (update), NOT on cursor movement (selectionUpdate),
      // to prevent the popup from reappearing when clicking in the editor.
      if (mentionExt) {
        editor.on('update', function () {
          mentionExt.onUpdate(editor);
        });
      }

      if (wikiExt) {
        editor.on('update', function () {
          wikiExt.onUpdate(editor);
        });
      }

      // Wire slash command extension into editor update events to detect
      // the "/" trigger and show the command palette.
      if (slashExt) {
        editor.on('update', function () {
          slashExt.onUpdate(editor);
        });
      }

      // Track changes for autosave, highlight save button, and notify global dirty state.
      if (canEdit) {
        editor.on('update', function () {
          if (!state.isEditing) return; // ignore updates during content loading
          if (local) {
            el.dispatchEvent(new CustomEvent('chronicle:editor-text', { bubbles: true }));
            return;
          }
          state.dirty = true;
          state.editSeq++;
          setStatus(statusEl, 'unsaved');
          updateSaveButton(toolbar, true);
          Chronicle.markDirty('editor');
          scheduleTypingSave(state);
        });
      }

      // A phone can drop a page it has put in the background without another
      // word to it, so unsaved text goes out as the page is hidden.
      if (canEdit) {
        state.onHidden = function () {
          if (document.visibilityState !== 'hidden') return;
          if (!state.conflict && !state.dirty) return;
          // Put by first: the save may never land, and one that does drops it.
          if (state.conflict || !state.offered) stashDraft(state, textBody(state));
          if (!state.conflict && !state.saving) saveContent(state);
        };
        document.addEventListener('visibilitychange', state.onHidden);
        // Words that missed their save go out the moment the connection is back.
        state.onOnline = function () {
          if (state.isEditing && state.autosaveInterval > 0 && state.dirty && !state.saving) saveContent(state);
        };
        window.addEventListener('online', state.onOnline);
      }

      // "On this page" outline, for the main page entry only. It watches
      // the rendered headings, so it fills in once content loads.
      if (config.outline === true && Chronicle.EditorOutline) {
        state.outline = Chronicle.EditorOutline.attach(el, contentEl, editor.view.dom);
      }

      // Load initial content from API.
      if (endpoint) {
        loadContent(state, seed, el);
      } else if (local) {
        if (seed) {
          try { applyLoaded(state, seed); } catch (err) { console.error('[Editor] The text did not open:', err); }
        }
        state.opened = textBody(state).entry;
        enterEditMode(state);
        Chronicle.drawn(el);
      }
    },

    /**
     * Destroy the editor widget and clean up.
     *
     * @param {HTMLElement} el - Mount point element.
     */
    destroy: function (el) {
      var state = editors.get(el);
      if (!state) return;

      // Save unsaved changes before destroying. With a save already on its
      // way, the words typed since are kept aside and follow it.
      if (findBarState && findBarState.editorState === state) closeFindBar(true);
      // With a clash open nothing can save, and the choice goes with the
      // editor, so the words are put by.
      if (state.conflict) stashDraft(state, textBody(state));
      if (state.dirty && !state.saving) {
        saveContent(state);
      } else if (state.dirty && state.editSeq !== state.savingSeq) {
        state.lastWords = textBody(state);
      }
      if (state.phoneRow) state.phoneRow.detach();
      if (state.onHidden) document.removeEventListener('visibilitychange', state.onHidden);
      if (state.onOnline) window.removeEventListener('online', state.onOnline);

      if (state.autosaveTimer) {
        clearInterval(state.autosaveTimer);
      }
      clearTimeout(state.typingTimer);

      // Clean up mention extension popup and listeners.
      if (state.mentionExt) {
        state.mentionExt.onDestroy();
      }

      if (state.wikiExt) {
        state.wikiExt.onDestroy();
      }

      // Clean up slash command extension popup.
      if (state.slashExt) {
        state.slashExt.onDestroy();
      }

      // Clean up insert menu global click listener to prevent memory leaks.
      var insertMenu = el.querySelector('.chronicle-editor__insert-menu');
      if (insertMenu && insertMenu._closeDropdownHandler) {
        document.removeEventListener('click', insertMenu._closeDropdownHandler);
      }

      if (state.outline) {
        state.outline.destroy();
      }

      if (state.editor) {
        state.editor.destroy();
      }

      Chronicle.markClean('editor');
      editors.delete(el);
    },
  });

  // --- Edit Mode Toggle ---

  /**
   * Render the editor header bar with Edit/Done button.
   * @param {HTMLElement} headerEl - Header container.
   * @param {boolean} isEditing - Whether the editor is in edit mode.
   */
  function renderHeader(headerEl, isEditing) {
    headerEl.innerHTML = '';

    var label = document.createElement('span');
    label.className = 'chronicle-editor__header-label';
    label.textContent = headerEl.dataset.label || 'Entry';
    headerEl.appendChild(label);

    // Text with parts hidden from players reaches a Scribe without them, so
    // their save would erase those parts; the server refuses it, and the
    // header says why instead of offering Edit.
    if (headerEl.dataset.locked === 'true') {
      var note = document.createElement('span');
      note.className = 'chronicle-editor__locked';
      note.innerHTML = '<i class="fa-solid fa-lock" aria-hidden="true"></i>';
      note.appendChild(document.createTextNode('Parts are hidden from players. Only the ' + Chronicle.gmTerm() + ' can edit this text.'));
      headerEl.appendChild(note);
      return;
    }

    var btn = document.createElement('button');
    btn.type = 'button';

    if (isEditing) {
      btn.className = 'chronicle-editor__edit-btn chronicle-editor__edit-btn--done';
      btn.innerHTML = '<i class="fa-solid fa-check word-ic" style="font-size:11px"></i> Done';
      btn.title = 'Exit edit mode';
    } else {
      btn.className = 'chronicle-editor__edit-btn';
      btn.innerHTML = '<i class="fa-solid fa-pen word-ic" style="font-size:11px"></i> Edit';
      btn.title = 'Enter edit mode';
    }

    btn.addEventListener('click', function (e) {
      e.preventDefault();
      var el = headerEl.closest('.chronicle-editor');
      var state = editors.get(el);
      if (!state) return;

      if (state.isEditing) {
        exitEditMode(state);
      } else {
        enterEditMode(state);
      }
    });

    headerEl.appendChild(btn);
  }

  /**
   * Enter edit mode: show toolbar, enable editing, start autosave.
   */
  function enterEditMode(state) {
    if (state.locked) return;
    state.isEditing = true;
    // TipTap emits an update when editability changes; that is not an edit,
    // and letting it through marked an untouched page "Unsaved changes".
    state.editor.setEditable(true, false);

    // Show toolbar and status bar.
    if (state.toolbar) {
      state.toolbar.style.display = '';
    }
    if (state.statusEl) {
      state.statusEl.style.display = '';
    }

    // Update header to show "Done" button.
    if (state.headerEl) {
      renderHeader(state.headerEl, true);
    }

    // Add editing visual cue.
    state.el.classList.add('chronicle-editor--editing');

    // Start autosave timer.
    if (state.autosaveInterval > 0) {
      state.autosaveTimer = setInterval(function () {
        if (state.dirty && !state.saving) {
          saveContent(state);
        }
      }, state.autosaveInterval * 1000);
    }

    // Focus the editor. A host that keeps the text says where to start.
    if (!state.local) state.editor.commands.focus('end');
    if (state.phoneRow) state.phoneRow.sync();
  }

  /**
   * Exit edit mode: save changes, hide toolbar, make read-only.
   */
  function exitEditMode(state) {
    // The find bar's Replace would go on changing text that no longer saves.
    if (findBarState && findBarState.editorState === state) closeFindBar(true);

    // Save any unsaved changes first.
    if (state.dirty && !state.saving) {
      saveContent(state);
    }

    state.isEditing = false;
    state.editor.setEditable(false, false);
    if (state.phoneRow) state.phoneRow.sync();

    // Hide toolbar and status bar.
    if (state.toolbar) {
      state.toolbar.style.display = 'none';
    }
    if (state.statusEl) {
      state.statusEl.style.display = 'none';
    }

    // Update header to show "Edit" button.
    if (state.headerEl) {
      renderHeader(state.headerEl, false);
    }

    // Remove editing visual cue.
    state.el.classList.remove('chronicle-editor--editing');

    // Stop autosave timer.
    if (state.autosaveTimer) {
      clearInterval(state.autosaveTimer);
      state.autosaveTimer = null;
    }
    clearTimeout(state.typingTimer);
    state.typingTimer = null;
  }

  // The page saves shortly after typing stops, so "Saved" follows the words
  // rather than the 30-second timer, which stays as a backstop.
  var TYPING_SAVE_MS = 2000;
  function scheduleTypingSave(state) {
    if (!(state.autosaveInterval > 0)) return;
    clearTimeout(state.typingTimer);
    state.typingTimer = setTimeout(function () {
      state.typingTimer = null;
      if (state.isEditing && state.dirty && !state.saving) saveContent(state);
    }, TYPING_SAVE_MS);
  }

  // --- Toolbar ---

  /**
   * Create the editor toolbar with formatting buttons.
   * @returns {HTMLElement}
   */
  function createToolbar(allowSecrets, local) {
    var toolbar = document.createElement('div');
    toolbar.className = 'chronicle-editor__toolbar';

    var groups = [
      // Text formatting
      [
        { cmd: 'bold', icon: 'B', title: 'Bold (Ctrl+B)', style: 'font-weight:bold' },
        { cmd: 'italic', icon: 'I', title: 'Italic (Ctrl+I)', style: 'font-style:italic' },
        { cmd: 'underline', icon: 'U', title: 'Underline (Ctrl+U)', style: 'text-decoration:underline' },
        { cmd: 'strike', icon: 'S', title: 'Strikethrough', style: 'text-decoration:line-through' },
        { cmd: 'secret', icon: '<i class="fa-solid fa-eye-slash" style="font-size:11px"></i>', title: Chronicle.gmTerm() + ' Secret (Ctrl+Shift+S)' },
        { cmd: 'hint', icon: 'Hint', title: 'Hint: shows in grey until someone writes over it' },
      ].filter(function (b) { return b.cmd === 'secret' ? allowSecrets : b.cmd !== 'hint' || local; }),
      // Block formatting
      [
        { cmd: 'heading1', icon: 'H1', title: 'Heading 1' },
        { cmd: 'heading2', icon: 'H2', title: 'Heading 2' },
        { cmd: 'heading3', icon: 'H3', title: 'Heading 3' },
      ],
      // Lists
      [
        { cmd: 'bulletList', icon: '&#8226;', title: 'Bullet List' },
        { cmd: 'orderedList', icon: '1.', title: 'Numbered List' },
        { cmd: 'taskList', icon: '<i class="fa-regular fa-square-check" style="font-size:11px"></i>', title: 'Checklist' },
      ],
      // Misc
      [
        { cmd: 'blockquote', icon: '&#8220;', title: 'Quote' },
        { cmd: 'code', icon: '&lt;/&gt;', title: 'Code' },
        { cmd: 'horizontalRule', icon: '&#8212;', title: 'Horizontal Rule' },
      ],
      // Actions
      [
        { cmd: 'undo', icon: '&#x21B6;', title: 'Undo (Ctrl+Z)' },
        { cmd: 'redo', icon: '&#x21B7;', title: 'Redo (Ctrl+Shift+Z)' },
      ],
    ];

    groups.forEach(function (group, i) {
      if (i > 0) {
        var sep = document.createElement('span');
        sep.className = 'chronicle-editor__separator';
        toolbar.appendChild(sep);
      }
      group.forEach(function (btn) {
        var button = document.createElement('button');
        button.type = 'button';
        button.className = 'chronicle-editor__btn';
        button.innerHTML = btn.icon;
        button.title = btn.title;
        button.setAttribute('data-cmd', btn.cmd);
        if (btn.style) button.style.cssText = btn.style;
        if (btn.cmd === 'hint') button.classList.add('chronicle-editor__btn--word');
        toolbar.appendChild(button);
      });
    });

    // Handle toolbar button clicks.
    toolbar.addEventListener('click', function (e) {
      var button = e.target.closest('[data-cmd]');
      if (!button) return;
      e.preventDefault();

      var el = toolbar.closest('.chronicle-editor');
      var state = editors.get(el);
      if (!state || !state.editor) return;

      var cmd = button.getAttribute('data-cmd');
      executeCommand(state.editor, cmd);
    });

    // --- Insert menu (+ button with dropdown for discoverable features) ---
    var insertSep = document.createElement('span');
    insertSep.className = 'chronicle-editor__separator';
    toolbar.appendChild(insertSep);
    toolbar.appendChild(createInsertMenu());

    if (local) return toolbar;

    // Separator before save button.
    var saveSep = document.createElement('span');
    saveSep.className = 'chronicle-editor__separator';
    toolbar.appendChild(saveSep);

    // Save button -- prominent, highlights when there are unsaved changes.
    var saveBtn = document.createElement('button');
    saveBtn.type = 'button';
    saveBtn.className = 'chronicle-editor__btn chronicle-editor__btn--save';
    saveBtn.innerHTML = '<i class="fa-solid fa-floppy-disk word-ic" style="font-size:11px" aria-hidden="true"></i> Save';
    saveBtn.title = 'Save (Ctrl+S)';
    saveBtn.setAttribute('data-cmd', 'save');
    toolbar.appendChild(saveBtn);

    return toolbar;
  }

  /**
   * Create the Insert menu -- a "+" dropdown that surfaces discoverable
   * editor features like @mentions, links, and horizontal rules. Users who
   * know the keyboard shortcuts can type them directly; this menu is for
   * those who don't.
   * @returns {HTMLElement}
   */
  function createInsertMenu() {
    var wrapper = document.createElement('div');
    wrapper.className = 'chronicle-editor__insert-menu';

    // Trigger button.
    var trigger = document.createElement('button');
    trigger.type = 'button';
    trigger.className = 'chronicle-editor__btn chronicle-editor__insert-trigger';
    trigger.innerHTML = '<i class="fa-solid fa-plus" style="font-size:11px"></i>';
    trigger.title = 'Insert...';
    wrapper.appendChild(trigger);

    // Dropdown panel (hidden by default).
    var dropdown = document.createElement('div');
    dropdown.className = 'chronicle-editor__insert-dropdown';
    dropdown.style.display = 'none';

    // Menu items: each has an action key, icon, label, and shortcut hint.
    var items = [
      { action: 'mention',        icon: 'fa-diagram-project', label: 'Link Entity',     hint: 'Type @' },
      { action: 'notelink',       icon: 'fa-file-lines',      label: 'Link a Note',     hint: 'Type [[' },
      { action: 'link',           icon: 'fa-link',            label: 'Insert Link',     hint: '' },
      { action: 'horizontalRule', icon: 'fa-minus',           label: 'Horizontal Rule', hint: '---' },
      { action: 'blockquote',     icon: 'fa-circle-info',     label: 'Callout Block',   hint: '>' },
      { action: 'code',           icon: 'fa-code',            label: 'Code Block',      hint: '```' },
      { action: 'table',          icon: 'fa-table',           label: 'Insert Table',    hint: '' },
      { action: 'picture',        icon: 'fa-image',           label: 'Picture',         hint: '/picture' },
      { action: 'autolink',       icon: 'fa-wand-magic-sparkles', label: 'Auto-link Entities', hint: 'Ctrl+Shift+L' },
    ];

    items.forEach(function (item) {
      var row = document.createElement('button');
      row.type = 'button';
      row.className = 'chronicle-editor__insert-item';
      row.setAttribute('data-insert', item.action);

      row.innerHTML =
        '<i class="fa-solid ' + item.icon + ' chronicle-editor__insert-icon"></i>' +
        '<span class="chronicle-editor__insert-label">' + item.label + '</span>' +
        (item.hint ? '<kbd class="chronicle-editor__insert-hint">' + item.hint + '</kbd>' : '');

      dropdown.appendChild(row);
    });

    wrapper.appendChild(dropdown);

    // Toggle dropdown on trigger click.
    trigger.addEventListener('click', function (e) {
      e.preventDefault();
      e.stopPropagation();
      var isOpen = dropdown.style.display !== 'none';
      dropdown.style.display = isOpen ? 'none' : '';
      trigger.classList.toggle('chronicle-editor__btn--active', !isOpen);
    });

    // Handle item clicks.
    dropdown.addEventListener('click', function (e) {
      var row = e.target.closest('[data-insert]');
      if (!row) return;
      e.preventDefault();
      e.stopPropagation();

      var action = row.getAttribute('data-insert');
      var el = wrapper.closest('.chronicle-editor');
      var state = editors.get(el);
      if (!state || !state.editor) return;

      executeInsert(state, action, trigger);

      // Close dropdown.
      dropdown.style.display = 'none';
      trigger.classList.remove('chronicle-editor__btn--active');
    });

    // Close dropdown when clicking outside. Store handler reference on the
    // wrapper element so it can be removed in destroy() to prevent memory leaks
    // when the widget is re-mounted via HTMX swaps.
    wrapper._closeDropdownHandler = function (e) {
      if (!wrapper.contains(e.target)) {
        dropdown.style.display = 'none';
        trigger.classList.remove('chronicle-editor__btn--active');
      }
    };
    document.addEventListener('click', wrapper._closeDropdownHandler);

    return wrapper;
  }

  /**
   * Execute an insert menu action. For mention, inserts @ at cursor to trigger
   * the mention popup. For others, delegates to standard TipTap commands.
   */
  function executeInsert(state, action, anchor) {
    var editor = state.editor;

    switch (action) {
      case 'mention':
        // Insert @ character at cursor position to trigger the mention popup.
        // The mention extension watches for @ and opens the search dropdown.
        // Straight after a word an @ is part of an address, so it gets a space.
        var $at = editor.state.selection.$from;
        var glued = /\S$/.test($at.parent.textBetween(0, $at.parentOffset, ' ', ' '));
        editor.chain().focus().insertContent(glued ? ' @' : '@').run();
        // Manually nudge the mention extension to check for the trigger.
        if (state.mentionExt) {
          state.mentionExt.onUpdate(editor);
        }
        break;

      case 'notelink':
        // Types [[ at the cursor, which opens the note picker.
        if (state.wikiExt) state.wikiExt.begin();
        break;

      case 'link':
        // Prompt for URL and insert/update link on current selection.
        Chronicle.askName(anchor, {
          ask: 'Add a link', placeholder: 'https://', yes: 'Add link', type: 'url',
          onSave: function (url) {
            // A selection becomes the link text; otherwise the URL is inserted as text.
            if (editor.state.selection.empty) {
              editor.chain().focus().insertContent(
                '<a href="' + url + '">' + url + '</a>'
              ).run();
            } else {
              editor.chain().focus().setLink({ href: url }).run();
            }
          }
        });
        break;

      case 'horizontalRule':
        editor.chain().focus().setHorizontalRule().run();
        break;

      case 'blockquote':
        editor.chain().focus().toggleBlockquote().run();
        break;

      case 'code':
        editor.chain().focus().toggleCodeBlock().run();
        break;

      case 'table':
        // Insert a 3x3 table with header row.
        if (editor.can().insertTable) {
          editor.chain().focus().insertTable({ rows: 3, cols: 3, withHeaderRow: true }).run();
        }
        break;

      case 'picture':
        if (Chronicle.EditorImage) Chronicle.EditorImage.pickAndInsert(editor, state.campaignId);
        break;

      case 'autolink':
        // Auto-link entity names in the editor content.
        if (Chronicle.autoLinkEntities && state.campaignId) {
          Chronicle.autoLinkEntities(editor, state.campaignId).then(function (count) {
            if (count > 0) {
              if (!state.local && Chronicle.markDirty) Chronicle.markDirty('editor');
            }
          }).catch(function (err) {
            console.error('[Editor] Auto-link failed:', err);
            Chronicle.notify('Failed to auto-link entities', 'error');
          });
        }
        break;
    }
  }

  /**
   * Execute a toolbar command on the editor.
   */
  function executeCommand(editor, cmd) {
    var chain = editor.chain().focus();

    switch (cmd) {
      case 'bold': chain.toggleBold().run(); break;
      case 'italic': chain.toggleItalic().run(); break;
      case 'underline': chain.toggleUnderline().run(); break;
      case 'strike': chain.toggleStrike().run(); break;
      case 'hint': toggleHint(editor); break;
      case 'secret': if (editor.commands.toggleSecret) editor.commands.toggleSecret(); break;
      case 'heading1': chain.toggleHeading({ level: 1 }).run(); break;
      case 'heading2': chain.toggleHeading({ level: 2 }).run(); break;
      case 'heading3': chain.toggleHeading({ level: 3 }).run(); break;
      case 'bulletList': chain.toggleBulletList().run(); break;
      case 'orderedList': chain.toggleOrderedList().run(); break;
      case 'taskList': if (chain.toggleTaskList) chain.toggleTaskList().run(); break;
      case 'blockquote': chain.toggleBlockquote().run(); break;
      case 'code': chain.toggleCodeBlock().run(); break;
      case 'horizontalRule': chain.setHorizontalRule().run(); break;
      case 'undo': chain.undo().run(); break;
      case 'redo': chain.redo().run(); break;
      case 'save':
        var el = editor.options.element.closest('.chronicle-editor');
        var state = editors.get(el);
        if (state && state.dirty) saveContent(state);
        break;
    }
  }

  /**
   * Update toolbar button active states based on current editor state.
   */
  function updateToolbarState(editor, toolbar) {
    var buttons = toolbar.querySelectorAll('[data-cmd]');
    buttons.forEach(function (btn) {
      var cmd = btn.getAttribute('data-cmd');
      var active = false;

      switch (cmd) {
        case 'bold': active = editor.isActive('bold'); break;
        case 'italic': active = editor.isActive('italic'); break;
        case 'underline': active = editor.isActive('underline'); break;
        case 'strike': active = editor.isActive('strike'); break;
        case 'hint':
          active = onHint(editor);
          btn.setAttribute('aria-pressed', String(active));
          break;
        case 'secret': active = editor.isActive('secret'); break;
        case 'heading1': active = editor.isActive('heading', { level: 1 }); break;
        case 'heading2': active = editor.isActive('heading', { level: 2 }); break;
        case 'heading3': active = editor.isActive('heading', { level: 3 }); break;
        case 'bulletList': active = editor.isActive('bulletList'); break;
        case 'orderedList': active = editor.isActive('orderedList'); break;
        case 'taskList': active = editor.isActive('taskList'); break;
        case 'blockquote': active = editor.isActive('blockquote'); break;
        case 'code': active = editor.isActive('codeBlock'); break;
      }

      btn.classList.toggle('chronicle-editor__btn--active', active);
    });
  }

  // --- API ---

  /**
   * An address asks for "write this now" once. With the mark gone, a reload
   * or a copied link opens the page at rest like any other.
   */
  function forgetWriteNow() {
    try {
      var url = new URL(window.location.href);
      if (url.searchParams.get('write') !== '1') return;
      url.searchParams.delete('write');
      window.history.replaceState(window.history.state, '', url.pathname + url.search + url.hash);
    } catch (e) { /* the address stays as it is */ }
  }

  /**
   * Load content from the API endpoint.
   */
  function loadContent(state, seed, el) {
    // Said when the text is in, or could not be: a page that sent its text
    // with itself waits for this before it shows.
    function finished() { if (el) Chronicle.drawn(el); }
    if (seed && typeof seed === 'object') {
      try {
        applyLoaded(state, seed);
        finished();
        return;
      } catch (err) {
        console.error('[Editor] The page\'s own text did not open; fetching it:', err);
      }
    }
    Chronicle.apiFetch(state.endpoint)
      .then(function (res) {
        if (!res.ok) throw new Error('Failed to load: ' + res.status);
        return res.json();
      })
      .then(function (data) {
        applyLoaded(state, data);
        finished();
      })
      .catch(function (err) {
        console.error('[Editor] Load error:', err);
        Chronicle.notify('Failed to load editor content', 'error');
        setStatus(state.statusEl, 'error', 'Failed to load content');
        finished();
      });
  }

  /**
   * Opens stored text. It is where undo stops: counted as an edit, one undo
   * too many would empty the page and save it empty.
   */
  function openText(editor, content) {
    editor.chain().setMeta('addToHistory', false).setContent(content).run();
  }

  /**
   * Put what the entry endpoint answers into the editor. The page may send
   * the same answer with itself, so this is the one place it is read.
   */
  function applyLoaded(state, data) {
    if (data.entry) {
      // entry is ProseMirror JSON stored as a string.
      var content = typeof data.entry === 'string' ? JSON.parse(data.entry) : data.entry;
      openText(state.editor, content);
    } else if (data.entry_html) {
      // A body written as HTML (e.g. synced from Foundry) has no editor
      // JSON yet; open the HTML so editing starts from what the page shows.
      openText(state.editor, data.entry_html);
    }
    state.loaded = true;
    if (typeof data.rev === 'number') state.rev = data.rev;
    if (data.locked === true && state.headerEl) {
      state.locked = true;
      state.startEditing = false;
      state.headerEl.dataset.locked = 'true';
      renderHeader(state.headerEl, false);
    }
    state.dirty = false;
    if (state.editor.isEditable) {
      setStatus(state.statusEl, 'saved');
    }
    // A link that means "write this now" opens straight into editing.
    if (state.startEditing) {
      state.startEditing = false;
      enterEditMode(state);
      forgetWriteNow();
    }
    state.base = textBody(state).entry;
    offerDraft(state);
  }

  /** The text as the entry endpoints take it. */
  function textBody(state) {
    return { entry: JSON.stringify(state.editor.getJSON()), entry_html: state.editor.getHTML() };
  }

  /**
   * For the host of a data-local editor: the text as it stands, and putting
   * another in its place (one undo step). Both answer nothing until the
   * editor has mounted.
   */
  Chronicle.EditorText = {
    get: function (el) {
      var state = editors.get(el);
      if (!state) return null;
      var body = textBody(state);
      return { json: body.entry, html: body.entry_html, changed: body.entry !== state.opened, empty: isBlank(state.editor.state.doc) };
    },
    set: function (el, content) {
      var state = editors.get(el);
      if (!state) return false;
      state.editor.commands.setContent(typeof content === 'string' && content.charAt(0) === '{' ? JSON.parse(content) : content, { emitUpdate: true });
      return true;
    },
  };

  /**
   * For a page that takes the editor away: saves what is unsaved and answers
   * true once nothing is, false when it could not be, so the words stay put.
   */
  Chronicle.EditorFlush = function (el) {
    var state = editors.get(el);
    if (!state) return Promise.resolve(true);
    state.failed = false;
    return new Promise(function (done) {
      (function look() {
        if (state.conflict) return done(false);
        if (state.saving) return setTimeout(look, 50);
        if (!state.dirty) return done(true);
        if (state.failed) return done(false);
        saveContent(state);
        setTimeout(look, 50);
      })();
    });
  };

  /**
   * Adds stored HTML as its own paragraph after the one the caret is in, or in
   * its place when that one is empty. False until the text has loaded.
   */
  Chronicle.EditorInsertParagraph = function (el, html) {
    var state = editors.get(el);
    if (!state || !state.loaded || !state.editor.isEditable) return false;
    var editor = state.editor, $at = editor.state.selection.$to;
    var from = $at.depth ? $at.before(1) : $at.pos;
    var to = $at.depth ? $at.after(1) : $at.pos;
    var empty = $at.depth === 1 && $at.parent.type.name === 'paragraph' && !$at.parent.content.size;
    var box = document.createElement('div');
    box.innerHTML = String(html || '');
    if (!box.querySelector('p, ul, ol, blockquote, h1, h2, h3, pre')) box.innerHTML = '<p>' + box.innerHTML + '</p>';
    // The writer goes on from the end of it.
    editor.chain().insertContentAt(empty ? { from: from, to: to } : to, box.innerHTML)
      .focus(null, { scrollIntoView: false }).run();
    return true;
  };

  /** Nothing in it: no words, no hint, no picture or other piece. */
  function isBlank(doc) {
    var first = doc.firstChild;
    return !first || (doc.childCount === 1 && first.type.name === 'paragraph' && !first.content.size && !first.attrs.prompt);
  }

  /**
   * Save content to the API endpoint.
   */
  function saveContent(state) {
    // While a clash is open, nothing saves until the person picks an option.
    if (state.saving || state.conflict) return;
    state.saving = true;
    setStatus(state.statusEl, 'saving');
    var savedSeq = state.savingSeq = state.editSeq;

    // lastWords is set by an editor that closed while a save was on its way.
    var body = state.lastWords || textBody(state);
    state.lastWords = null;
    // base_rev makes the server refuse to overwrite text someone else saved
    // after this editor loaded; endpoints that don't send a rev skip it.
    if (state.rev !== null) body.base_rev = state.rev;

    Chronicle.apiFetch(state.endpoint, {
      method: 'PUT',
      body: body,
    })
      .then(function (res) {
        if (res.status === 409) {
          return res.json().then(function (data) {
            if (!data || data.error !== 'edit_conflict') throw new Error('Save failed: 409');
            state.saving = false;
            if (state.editor.isDestroyed) {
              // The editor is gone, so there is nowhere to show the choice.
              stashDraft(state, state.lastWords || body);
              Chronicle.notify('Your last changes were not saved: someone else saved this text first. Open it again to put them back.', 'error');
              return null;
            }
            showConflict(state, data);
            return null;
          });
        }
        if (!res.ok) {
          // "not_saved" carries words for the writer, who now holds the only
          // copy of the text.
          return res.json().catch(function () { return {}; }).then(function (data) {
            var err = new Error('Save failed: ' + res.status);
            if (data && (data.error === 'not_saved' || res.status === 401)) err.say = data.message;
            throw err;
          });
        }
        return res.json().catch(function () { return {}; });
      })
      .then(function (data) {
        if (data === null) return; // a clash; the bar is showing
        if (data && typeof data.rev === 'number' && state.rev !== null) state.rev = data.rev;
        state.base = body.entry;
        state.saving = false;
        // Words typed while this save was on its way are not in it yet.
        if (state.editSeq !== savedSeq) {
          if (state.isEditing && !state.editor.isDestroyed) scheduleTypingSave(state);
          else if (state.lastWords || !state.editor.isDestroyed) saveContent(state); // Done was pressed, or the editor closed
          return;
        }
        state.dirty = false;
        if (state.stashed) dropDraft(state);
        setStatus(state.statusEl, 'saved');
        updateSaveButton(state.toolbar, false);
        Chronicle.markClean('editor');
      })
      .catch(function (err) {
        state.failed = true;
        console.error('[Editor] Save error:', err);
        // A reload is often what follows, and it never closes the editor.
        stashDraft(state, state.lastWords || (state.editor.isDestroyed ? body : textBody(state)));
        Chronicle.notify(err.say || 'Failed to save content', 'error');
        state.saving = false;
        setStatus(state.statusEl, 'error', err.say || 'Failed to save');
      });
  }

  // --- Save clashes ---

  /**
   * Someone else saved this page while this editor had unsaved changes.
   * Nothing of ours is lost: the bar holds the save until the person
   * chooses to see their changes, keep both, or use theirs over ours.
   */
  function showConflict(state, data) {
    state.conflict = data;
    setStatus(state.statusEl, 'error', 'Not saved: someone else saved first');
    clearConflictBar(state);

    var who = data.by_name || 'Someone else';
    var bar = document.createElement('div');
    bar.className = 'chronicle-editor__conflict';
    bar.setAttribute('role', 'alert');

    var msg = document.createElement('p');
    msg.className = 'chronicle-editor__conflict-msg';
    msg.appendChild(document.createTextNode(who + ' saved this page while you were editing. '));
    var strong = document.createElement('strong');
    strong.textContent = "Your changes aren't saved yet.";
    msg.appendChild(strong);
    bar.appendChild(msg);

    var actions = document.createElement('div');
    actions.className = 'chronicle-editor__conflict-actions';
    var preview = document.createElement('div');
    preview.className = 'chronicle-editor__conflict-preview';
    preview.hidden = true;

    var see = conflictButton(data.by_name ? 'See ' + data.by_name + "'s changes" : 'See their changes', false);
    see.addEventListener('click', function () {
      if (preview.hidden && !preview.hasChildNodes()) {
        // entry_html was sanitized by the server when it was saved.
        preview.innerHTML = data.entry_html || '<p><em>The page is now empty.</em></p>';
      }
      preview.hidden = !preview.hidden;
      see.setAttribute('aria-expanded', String(!preview.hidden));
    });
    var both = conflictButton('Keep both (mine on top)', true);
    both.addEventListener('click', function () {
      var mine = state.editor.getJSON();
      var theirs = parseEntry(data.entry);
      var merged = (mine.content || []).slice();
      if (theirs && theirs.content && theirs.content.length) {
        merged.push({ type: 'horizontalRule' });
        merged = merged.concat(theirs.content);
      }
      state.editor.commands.setContent({ type: 'doc', content: merged });
      resolveConflict(state, data.rev);
    });
    var useMine = conflictButton('Use mine', false);
    useMine.addEventListener('click', function () {
      resolveConflict(state, data.rev);
    });
    actions.appendChild(see);
    actions.appendChild(both);
    actions.appendChild(useMine);
    bar.appendChild(actions);
    bar.appendChild(preview);

    state.el.insertBefore(bar, state.contentEl);
    state.conflictBar = bar;
  }

  function conflictButton(label, primary) {
    var b = document.createElement('button');
    b.type = 'button';
    b.className = 'chronicle-editor__conflict-btn' + (primary ? ' chronicle-editor__conflict-btn--primary' : '');
    b.textContent = label;
    return b;
  }

  function parseEntry(entry) {
    if (!entry) return null;
    if (typeof entry !== 'string') return entry;
    try { return JSON.parse(entry); } catch (e) { return null; }
  }

  /** Save the editor's content on top of the other person's revision. */
  function resolveConflict(state, rev) {
    state.rev = rev;
    state.conflict = null;
    clearConflictBar(state);
    state.dirty = true;
    saveContent(state);
  }

  function clearConflictBar(state) {
    if (state.conflictBar && state.conflictBar.parentNode) {
      state.conflictBar.parentNode.removeChild(state.conflictBar);
    }
    state.conflictBar = null;
  }

  // --- Words put by ---
  // Text that could not be saved is kept in this tab, under the endpoint and
  // the reader, and offered back when the same text is next opened. Signing
  // out clears it (boot.js); a session that ran out does not.

  function draftKey(state) {
    var reader = document.documentElement.getAttribute('data-signed-in') || '';
    return 'chronicle-draft:' + reader + ':' + state.endpoint;
  }

  function stashDraft(state, body) {
    if (!state.endpoint || Chronicle.signingOut) return;
    try {
      sessionStorage.setItem(draftKey(state), JSON.stringify({
        entry: body.entry, rev: body.base_rev !== undefined ? body.base_rev : state.rev, base: state.base
      }));
      state.stashed = true;
    } catch (e) { /* storage refused: the warning already said it is unsaved */ }
  }

  function dropDraft(state) {
    state.stashed = false;
    state.offered = false;
    try { sessionStorage.removeItem(draftKey(state)); } catch (e) { /* nothing to drop */ }
  }

  // changedSince: is the text here another than the one the kept words were
  // written over? Not every reader is sent a revision, and some endpoints have
  // none, so without one the texts themselves are compared.
  function changedSince(draft, state) {
    if (typeof draft.rev === 'number' && typeof state.rev === 'number') return draft.rev !== state.rev;
    return draft.base !== state.base;
  }

  function offerDraft(state) {
    if (!state.endpoint || state.locked || !state.canEdit) return;
    if (Chronicle.sameReader && !Chronicle.sameReader()) return;
    var draft = null;
    try { draft = JSON.parse(sessionStorage.getItem(draftKey(state))); } catch (e) { return; }
    var mine = draft && parseEntry(draft.entry);
    if (!mine) return;
    if (draft.entry === textBody(state).entry) { dropDraft(state); return; }

    var bar = document.createElement('div');
    bar.className = 'chronicle-editor__conflict chronicle-editor__draft';
    bar.setAttribute('role', 'alert');
    var msg = document.createElement('p');
    msg.className = 'chronicle-editor__conflict-msg';
    msg.textContent = 'You have words here that were not saved.';
    var actions = document.createElement('div');
    actions.className = 'chronicle-editor__conflict-actions';
    var back = conflictButton('Put it back', true);
    back.addEventListener('click', function () {
      var doc = mine;
      // Someone saved since these words were written: keep theirs below, as
      // "Keep both" does, rather than write over it.
      if (changedSince(draft, state) && !isBlank(state.editor.state.doc)) {
        doc = { type: 'doc', content: (mine.content || []).concat({ type: 'horizontalRule' }, state.editor.getJSON().content || []) };
      }
      bar.remove();
      dropDraft(state);
      if (!state.isEditing) enterEditMode(state);
      state.editor.commands.setContent(doc, { emitUpdate: true });
    });
    var away = conflictButton('Throw it away', false);
    away.addEventListener('click', function () {
      bar.remove();
      dropDraft(state);
    });
    actions.appendChild(back);
    actions.appendChild(away);
    bar.appendChild(msg);
    bar.appendChild(actions);
    state.el.insertBefore(bar, state.contentEl);
    state.offered = true;
  }

  // --- Status ---

  /**
   * Update the status bar message.
   */
  function setStatus(el, type, message) {
    if (!el) return;

    var text = '';
    var cls = 'chronicle-editor__status';

    switch (type) {
      case 'saved':
        text = 'All changes saved';
        cls += ' chronicle-editor__status--saved';
        break;
      case 'saving':
        text = 'Saving...';
        cls += ' chronicle-editor__status--saving';
        break;
      case 'unsaved':
        text = 'Unsaved changes';
        cls += ' chronicle-editor__status--unsaved';
        break;
      case 'error':
        text = message || 'Error';
        cls += ' chronicle-editor__status--error';
        break;
    }

    el.textContent = text;
    el.className = cls;
  }

  /**
   * Toggle the save button's visual highlight based on unsaved changes.
   */
  function updateSaveButton(toolbar, hasChanges) {
    if (!toolbar) return;
    var saveBtn = toolbar.querySelector('.chronicle-editor__btn--save');
    if (saveBtn) {
      saveBtn.classList.toggle('has-changes', hasChanges);
    }
  }

  // --- Keyboard Shortcuts ---

  // Ctrl+S to save (prevent browser default).
  document.addEventListener('keydown', function (e) {
    if ((e.ctrlKey || e.metaKey) && e.key === 's') {
      var editorEl = document.querySelector('.chronicle-editor');
      if (editorEl) {
        e.preventDefault();
        var state = editors.get(editorEl);
        if (state && state.dirty) saveContent(state);
      }
    }
    // Ctrl+Shift+L to auto-link entities.
    if ((e.ctrlKey || e.metaKey) && e.shiftKey && e.key === 'L') {
      var editorEl = document.querySelector('.chronicle-editor');
      if (editorEl) {
        e.preventDefault();
        var state = editors.get(editorEl);
        if (state && state.isEditing && state.campaignId && Chronicle.autoLinkEntities) {
          Chronicle.autoLinkEntities(state.editor, state.campaignId).then(function (count) {
            if (count > 0 && !state.local && Chronicle.markDirty) Chronicle.markDirty('editor');
          });
        }
      }
    }
  });

  // --- Find/Replace ---

  /**
   * Simple find/replace bar for the editor. Opens with Ctrl+F (find) or
   * Ctrl+H (find and replace). Uses ProseMirror's text search under the hood.
   */
  var findBarState = null;

  function openFindBar(editorEl, showReplace) {
    var state = editors.get(editorEl);
    if (!state || !state.isEditing) return;

    // If already open, just toggle replace visibility.
    if (findBarState && findBarState.bar.parentNode) {
      if (showReplace) {
        findBarState.replaceRow.style.display = '';
      }
      findBarState.findInput.focus();
      findBarState.findInput.select();
      return;
    }

    var bar = document.createElement('div');
    bar.className = 'chronicle-find-bar';

    // Find row.
    var findRow = document.createElement('div');
    findRow.className = 'chronicle-find-bar__row';

    var findInput = document.createElement('input');
    findInput.type = 'text';
    findInput.className = 'chronicle-find-bar__input';
    findInput.placeholder = 'Find...';
    findInput.setAttribute('autocomplete', 'off');

    var countLabel = document.createElement('span');
    countLabel.className = 'chronicle-find-bar__count';
    countLabel.textContent = '';

    var prevBtn = document.createElement('button');
    prevBtn.type = 'button';
    prevBtn.className = 'chronicle-find-bar__btn';
    prevBtn.innerHTML = '<i class="fa-solid fa-chevron-up"></i>';
    prevBtn.title = 'Previous (Shift+Enter)';

    var nextBtn = document.createElement('button');
    nextBtn.type = 'button';
    nextBtn.className = 'chronicle-find-bar__btn';
    nextBtn.innerHTML = '<i class="fa-solid fa-chevron-down"></i>';
    nextBtn.title = 'Next (Enter)';

    var closeBtn = document.createElement('button');
    closeBtn.type = 'button';
    closeBtn.className = 'chronicle-find-bar__btn chronicle-find-bar__close';
    closeBtn.innerHTML = '<i class="fa-solid fa-xmark"></i>';
    closeBtn.title = 'Close (Esc)';

    findRow.appendChild(findInput);
    findRow.appendChild(countLabel);
    findRow.appendChild(prevBtn);
    findRow.appendChild(nextBtn);
    findRow.appendChild(closeBtn);

    // Replace row.
    var replaceRow = document.createElement('div');
    replaceRow.className = 'chronicle-find-bar__row';
    if (!showReplace) replaceRow.style.display = 'none';

    var replaceInput = document.createElement('input');
    replaceInput.type = 'text';
    replaceInput.className = 'chronicle-find-bar__input';
    replaceInput.placeholder = 'Replace...';
    replaceInput.setAttribute('autocomplete', 'off');

    var replaceBtn = document.createElement('button');
    replaceBtn.type = 'button';
    replaceBtn.className = 'chronicle-find-bar__btn';
    replaceBtn.textContent = 'Replace';
    replaceBtn.title = 'Replace current match';

    var replaceAllBtn = document.createElement('button');
    replaceAllBtn.type = 'button';
    replaceAllBtn.className = 'chronicle-find-bar__btn';
    replaceAllBtn.textContent = 'All';
    replaceAllBtn.title = 'Replace all matches';

    replaceRow.appendChild(replaceInput);
    replaceRow.appendChild(replaceBtn);
    replaceRow.appendChild(replaceAllBtn);

    bar.appendChild(findRow);
    bar.appendChild(replaceRow);

    // Insert bar above the content area.
    var contentEl = editorEl.querySelector('.chronicle-editor__content');
    if (contentEl) {
      contentEl.parentNode.insertBefore(bar, contentEl);
    } else {
      editorEl.appendChild(bar);
    }

    // State for this find session.
    findBarState = {
      bar: bar,
      findInput: findInput,
      replaceInput: replaceInput,
      replaceRow: replaceRow,
      countLabel: countLabel,
      matches: [],
      currentIndex: -1,
      editorState: state,
    };

    // Event handlers.
    findInput.addEventListener('input', function () {
      doFind(findInput.value);
    });

    findInput.addEventListener('keydown', function (e) {
      if (e.key === 'Enter') {
        e.preventDefault();
        if (e.shiftKey) { findPrev(); } else { findNext(); }
      }
      if (e.key === 'Escape') {
        e.preventDefault();
        closeFindBar();
      }
    });

    replaceInput.addEventListener('keydown', function (e) {
      if (e.key === 'Escape') {
        e.preventDefault();
        closeFindBar();
      }
    });

    nextBtn.addEventListener('click', findNext);
    prevBtn.addEventListener('click', findPrev);
    closeBtn.addEventListener('click', closeFindBar);
    replaceBtn.addEventListener('click', doReplace);
    replaceAllBtn.addEventListener('click', doReplaceAll);

    findInput.focus();
  }

  function closeFindBar(quiet) {
    if (!findBarState) return;
    clearHighlights();
    if (findBarState.bar.parentNode) {
      findBarState.bar.parentNode.removeChild(findBarState.bar);
    }
    if (quiet !== true && findBarState.editorState && findBarState.editorState.editor) {
      findBarState.editorState.editor.commands.focus();
    }
    findBarState = null;
  }

  function doFind(query) {
    if (!findBarState) return;
    clearHighlights();
    findBarState.matches = [];
    findBarState.currentIndex = -1;

    if (!query) {
      findBarState.countLabel.textContent = '';
      return;
    }

    var editor = findBarState.editorState.editor;
    var doc = editor.state.doc;
    var queryLower = query.toLowerCase();
    var matches = [];

    // Walk through all text nodes in the ProseMirror document.
    doc.descendants(function (node, pos) {
      if (!node.isText) return;
      var text = node.text.toLowerCase();
      var idx = 0;
      while (true) {
        var found = text.indexOf(queryLower, idx);
        if (found === -1) break;
        matches.push({ from: pos + found, to: pos + found + query.length });
        idx = found + query.length; // no overlaps: replacing one would garble the next
      }
    });

    findBarState.matches = matches;

    if (matches.length > 0) {
      findBarState.currentIndex = 0;
      highlightMatches();
      scrollToMatch(0);
    }

    findBarState.countLabel.textContent = matches.length > 0
      ? (findBarState.currentIndex + 1) + '/' + matches.length
      : 'No results';
  }

  function findNext() {
    if (!findBarState || findBarState.matches.length === 0) return;
    findBarState.currentIndex = (findBarState.currentIndex + 1) % findBarState.matches.length;
    highlightMatches();
    scrollToMatch(findBarState.currentIndex);
    findBarState.countLabel.textContent =
      (findBarState.currentIndex + 1) + '/' + findBarState.matches.length;
  }

  function findPrev() {
    if (!findBarState || findBarState.matches.length === 0) return;
    findBarState.currentIndex =
      (findBarState.currentIndex - 1 + findBarState.matches.length) % findBarState.matches.length;
    highlightMatches();
    scrollToMatch(findBarState.currentIndex);
    findBarState.countLabel.textContent =
      (findBarState.currentIndex + 1) + '/' + findBarState.matches.length;
  }

  // Swaps a match for plain text that keeps the match's own marks, so what is
  // typed in the box is never read as HTML and a secret stays a secret.
  function replaceWith(match, text) {
    return function (props) {
      if (!props.dispatch) return true;
      if (text) props.tr.insertText(text, match.from, match.to);
      else props.tr.delete(match.from, match.to);
      return true;
    };
  }

  function doReplace() {
    if (!findBarState || findBarState.matches.length === 0 || findBarState.currentIndex < 0) return;
    var match = findBarState.matches[findBarState.currentIndex];
    var replacement = findBarState.replaceInput.value;
    var editor = findBarState.editorState.editor;

    editor.chain().focus()
      .command(replaceWith(match, replacement))
      .run();

    // Re-search after replacement.
    doFind(findBarState.findInput.value);
  }

  function doReplaceAll() {
    if (!findBarState || findBarState.matches.length === 0) return;
    var replacement = findBarState.replaceInput.value;
    var editor = findBarState.editorState.editor;
    var matches = findBarState.matches.slice().reverse(); // Replace from end to preserve positions.

    var chain = editor.chain().focus();
    matches.forEach(function (match) {
      chain = chain.command(replaceWith(match, replacement));
    });
    chain.run();

    doFind(findBarState.findInput.value);
  }

  function highlightMatches() {
    // Use ProseMirror decorations via CSS class on the editor content.
    // For simplicity, we use the editor's setTextSelection to move to the
    // current match. Full decoration-based highlighting would require a
    // ProseMirror plugin; instead we just select the current match.
    if (!findBarState || findBarState.matches.length === 0) return;
    var match = findBarState.matches[findBarState.currentIndex];
    var editor = findBarState.editorState.editor;
    editor.commands.setTextSelection({ from: match.from, to: match.to });
  }

  function scrollToMatch(index) {
    if (!findBarState || !findBarState.matches[index]) return;
    var editor = findBarState.editorState.editor;
    var view = editor.view;
    var match = findBarState.matches[index];
    var coords = view.coordsAtPos(match.from);
    var editorEl = view.dom.closest('.chronicle-editor__content');
    if (editorEl && coords) {
      var rect = editorEl.getBoundingClientRect();
      if (coords.top < rect.top || coords.bottom > rect.bottom) {
        editorEl.scrollTop += coords.top - rect.top - rect.height / 3;
      }
    }
  }

  function clearHighlights() {
    // No-op: we use selection-based highlighting rather than decorations.
  }

  // Ctrl+F / Ctrl+H to open find/replace.
  document.addEventListener('keydown', function (e) {
    if ((e.ctrlKey || e.metaKey) && (e.key === 'f' || e.key === 'h')) {
      var editorEl = document.querySelector('.chronicle-editor--editing');
      if (editorEl) {
        e.preventDefault();
        openFindBar(editorEl, e.key === 'h');
      }
    }
  });
})();
