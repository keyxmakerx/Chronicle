/**
 * quick_capture.js -- Quick Capture Modal (Ctrl+Shift+N)
 *
 * Ctrl+Shift+N opens a modal for instant note creation in the current
 * campaign (title pre-filled "Quick Note - YYYY-MM-DD HH:MM"), posting to
 * POST /campaigns/:id/notes. On a wiki page with Jot notes on it saves a jot
 * on that page and says so; elsewhere it saves a Journal note.
 */
(function () {
  'use strict';

  window.Chronicle = window.Chronicle || {};

  var overlay = null;
  var isOpen = false;
  var draftFor = ''; // the campaign the kept text was written in
  var draftPage = ''; // the page it will be a jot on, "" for a Journal note
  var draftPageName = '';

  // --- Campaign ID Extraction ---

  function getCampaignId() {
    var parts = window.location.pathname.split('/');
    if (parts.length >= 3 && parts[1] === 'campaigns' && parts[2] !== '' &&
        parts[2] !== 'new' && parts[2] !== 'picker') {
      return parts[2];
    }
    return '';
  }

  // --- Where it goes ---

  // The Jot notes tab is on the page only where the add-on is on for this
  // campaign, so its mount is what says jots can be taken.
  function jotPage(cid) {
    var mounts = document.querySelectorAll('[data-widget="notes"]');
    for (var i = 0; i < mounts.length; i++) {
      if (mounts[i].getAttribute('data-campaign-id') === cid && Chronicle.JotPlace) {
        return Chronicle.JotPlace.pageId(window.location.pathname);
      }
    }
    return '';
  }

  function labelSubmit() {
    document.getElementById('qc-submit').innerHTML = '<i class="fa-solid fa-check word-ic mr-1"></i> ' +
      (draftPage ? 'Save jot' : 'Create Note');
  }

  function showWhere() {
    var where = document.getElementById('qc-where');
    where.textContent = draftPage ? 'On ' + (draftPageName || 'this page') : '';
    where.style.display = draftPage ? '' : 'none';
  }

  function nameDraftPage(cid) {
    var page = draftPage;
    if (!page || draftPageName) return;
    Chronicle.apiFetch('/campaigns/' + encodeURIComponent(cid) + '/notes/page-names?ids=' + encodeURIComponent(page))
      .then(function (r) { return r.ok ? r.json() : {}; })
      .then(function (names) {
        if (page !== draftPage) return;
        draftPageName = (names && names[page]) || '';
        showWhere();
      })
      .catch(function () { /* the line says "On this page" */ });
  }

  // --- Date Formatting ---

  function formatDate(d) {
    var pad = function (n) { return n < 10 ? '0' + n : '' + n; };
    return d.getFullYear() + '-' + pad(d.getMonth() + 1) + '-' + pad(d.getDate());
  }

  function formatTime(d) {
    var pad = function (n) { return n < 10 ? '0' + n : '' + n; };
    return pad(d.getHours()) + ':' + pad(d.getMinutes());
  }

  // --- Modal Construction ---

  function buildModal() {
    overlay = document.createElement('div');
    overlay.className = 'fixed inset-0 z-[100] flex items-start justify-center pt-[20vh] bg-black/60';
    overlay.style.display = 'none';
    overlay.addEventListener('click', function (e) {
      if (e.target === overlay) close();
    });

    var modal = document.createElement('div');
    modal.className = 'w-full max-w-md bg-surface border border-edge rounded-lg shadow-2xl overflow-hidden';
    modal.addEventListener('click', function (e) { e.stopPropagation(); });

    // Header.
    var header = document.createElement('div');
    header.className = 'flex items-center justify-between px-4 py-3 border-b border-edge';
    header.innerHTML =
      '<div class="flex items-center gap-2">' +
        '<i class="fa-solid fa-bolt text-accent text-sm"></i>' +
        '<span class="text-sm font-semibold text-fg">Quick Capture</span>' +
      '</div>' +
      '<kbd class="text-[10px] text-fg-muted border border-edge rounded px-1.5 py-0.5 font-mono">ESC</kbd>';

    // Form body.
    var body = document.createElement('div');
    body.className = 'p-4 space-y-3';

    var where = document.createElement('p');
    where.className = 'text-xs text-fg-muted break-words';
    where.id = 'qc-where';

    // Title input.
    var titleLabel = document.createElement('label');
    titleLabel.className = 'block text-xs font-medium text-fg-secondary mb-1';
    titleLabel.textContent = 'Title';

    var titleInput = document.createElement('input');
    titleInput.type = 'text';
    titleInput.className = 'input w-full text-sm';
    titleInput.setAttribute('autocomplete', 'off');
    titleInput.id = 'qc-title';

    // Content textarea.
    var contentLabel = document.createElement('label');
    contentLabel.className = 'block text-xs font-medium text-fg-secondary mb-1';
    contentLabel.textContent = 'Content';

    var contentArea = document.createElement('textarea');
    contentArea.className = 'input w-full text-sm resize-none';
    contentArea.rows = 4;
    contentArea.placeholder = 'Write your note...';
    contentArea.id = 'qc-content';

    body.appendChild(where);
    body.appendChild(titleLabel);
    body.appendChild(titleInput);
    body.appendChild(contentLabel);
    body.appendChild(contentArea);

    // Footer with submit button.
    var footer = document.createElement('div');
    footer.className = 'flex items-center justify-end gap-2 px-4 py-3 border-t border-edge';

    var cancelBtn = document.createElement('button');
    cancelBtn.type = 'button';
    cancelBtn.className = 'btn-secondary text-sm px-3 py-1.5';
    cancelBtn.textContent = 'Cancel';
    cancelBtn.addEventListener('click', discard);

    var submitBtn = document.createElement('button');
    submitBtn.type = 'button';
    submitBtn.className = 'btn-primary text-sm px-4 py-1.5';
    submitBtn.id = 'qc-submit';
    submitBtn.addEventListener('click', submitNote);

    footer.appendChild(cancelBtn);
    footer.appendChild(submitBtn);

    modal.appendChild(header);
    modal.appendChild(body);
    modal.appendChild(footer);
    overlay.appendChild(modal);
    document.body.appendChild(overlay);

    // Keyboard handling.
    titleInput.addEventListener('keydown', function (e) {
      if (e.key === 'Escape') { e.preventDefault(); close(); }
      if (e.key === 'Enter') { e.preventDefault(); contentArea.focus(); }
    });

    contentArea.addEventListener('keydown', function (e) {
      if (e.key === 'Escape') { e.preventDefault(); close(); }
      // Ctrl+Enter to submit.
      if ((e.ctrlKey || e.metaKey) && e.key === 'Enter') {
        e.preventDefault();
        submitNote();
      }
    });
  }

  // --- Open / Close ---

  function open() {
    if (isOpen) return;
    var cid = getCampaignId();
    if (!cid) return;

    if (!overlay) buildModal();

    var now = new Date();
    var titleInput = document.getElementById('qc-title');
    var contentArea = document.getElementById('qc-content');

    // Escape or a stray click outside keeps what was typed; Cancel and a
    // saved note clear it.
    if (!contentArea.value.trim() || draftFor !== cid) {
      titleInput.value = 'Quick Note - ' + formatDate(now) + ' ' + formatTime(now);
      contentArea.value = '';
      // A new draft takes the page it is begun on; kept text keeps its own.
      draftPage = jotPage(cid);
      draftPageName = '';
    }
    draftFor = cid;
    showWhere();
    labelSubmit();
    nameDraftPage(cid);

    overlay.style.display = '';
    isOpen = true;

    requestAnimationFrame(function () {
      contentArea.focus();
    });
  }

  function close() {
    if (!isOpen) return;
    overlay.style.display = 'none';
    isOpen = false;
  }

  function discard() {
    document.getElementById('qc-content').value = '';
    close();
  }

  // --- Submit ---

  function submitNote() {
    var cid = getCampaignId();
    if (!cid) return;

    var titleInput = document.getElementById('qc-title');
    var contentArea = document.getElementById('qc-content');
    var submitBtn = document.getElementById('qc-submit');

    var title = titleInput.value.trim();
    var content = contentArea.value.trim();

    if (!title) {
      titleInput.focus();
      return;
    }

    // Build content blocks (text block with the note content).
    var blocks = [];
    if (content) {
      blocks.push({ type: 'text', value: content });
    }

    submitBtn.disabled = true;
    submitBtn.textContent = 'Saving...';

    var body = { title: title, content: blocks };
    var jot = !!draftPage;
    if (jot) body.entityId = draftPage;

    Chronicle.apiFetch('/campaigns/' + encodeURIComponent(cid) + '/notes', {
      method: 'POST',
      body: body,
    })
      .then(function (res) {
        if (!res.ok) throw new Error('Failed to create note: ' + res.status);
        return res.json();
      })
      .then(function (note) {
        discard();
        if (jot) {
          // Opens the jot in the panel, as a search result for it does.
          Chronicle.notify('Jot saved.', 'success', {
            duration: 6000,
            action: {
              label: 'Open the jot',
              dismiss: true,
              onClick: function () {
                window.dispatchEvent(new CustomEvent('chronicle:open-note', { detail: { noteId: note && note.id } }));
              }
            }
          });
        } else {
          // The link opens the Journal at the new note.
          var journalUrl = '/campaigns/' + encodeURIComponent(cid) + '/journal' +
            (note && note.id ? '/' + encodeURIComponent(note.id) : '');
          Chronicle.notify('Note created.', 'success', { duration: 6000, action: { label: 'View in Journal', href: journalUrl } });
        }
        // Dispatch event so the notes widget can refresh its list.
        window.dispatchEvent(new CustomEvent('chronicle:note-created'));
      })
      .catch(function (err) {
        console.error('[QuickCapture] Error:', err);
        Chronicle.notify('Failed to create note', 'error');
      })
      .finally(function () {
        submitBtn.disabled = false;
        labelSubmit();
      });
  }

  // --- Global Shortcut ---

  document.addEventListener('keydown', function (e) {
    // Ctrl+Shift+N: Quick capture.
    if ((e.ctrlKey || e.metaKey) && e.shiftKey && e.key === 'N') {
      e.preventDefault();
      open();
    }
  });

  // Close on navigation.
  window.addEventListener('chronicle:navigated', function () {
    if (isOpen) close();
  });

  // --- Public API ---

  Chronicle.openQuickCapture = open;
})();
