/**
 * editor_phone.js -- the writing row on a phone
 *
 * On a phone the editor's toolbar takes three lines above the text and
 * scrolls away with it. While someone writes there, its most used tools stand
 * on one row on top of the keyboard instead, and the rest wait behind the
 * three dots. A computer keeps the toolbar, narrow window or not.
 *
 * Chronicle.phoneRow.attach(host) -> { detach, refresh }
 *   host: { el, editor, secrets, run(cmd), insert(action, anchor), paint(row) }
 * Chronicle.phoneRow.dock(menu) puts a list opened at the caret (@, /, [[) on
 *   top of the row, clear of the line being written. False with no row up.
 */
(function () {
  'use strict';

  var C = window.Chronicle = window.Chronicle || {};
  var PHONE = '(pointer: coarse) and (max-width: 767px)';
  var GAP = 6;

  // First what a table needs most and a phone keyboard can't type.
  var ROW = [
    { insert: 'mention', icon: '<span aria-hidden="true">@</span>', word: 'Link', title: 'Link a page' },
    { cmd: 'secret', icon: 'fa-eye-slash', word: 'Hide', secret: true },
    null,
    { cmd: 'bulletList', icon: 'fa-list-ul', title: 'List' },
    { cmd: 'heading2', icon: 'fa-heading', title: 'Heading' },
    { cmd: 'bold', icon: 'fa-bold', title: 'Bold' },
    null,
    { cmd: 'undo', icon: 'fa-rotate-left', title: 'Undo' }
  ];
  var MORE = [
    { cmd: 'italic', icon: 'fa-italic', word: 'Italic' },
    { cmd: 'underline', icon: 'fa-underline', word: 'Underline' },
    { cmd: 'strike', icon: 'fa-strikethrough', word: 'Strike out' },
    { cmd: 'redo', icon: 'fa-rotate-right', word: 'Redo' },
    { cmd: 'heading1', icon: 'fa-heading', word: 'Big heading' },
    { cmd: 'heading3', icon: 'fa-heading', word: 'Small heading' },
    { cmd: 'orderedList', icon: 'fa-list-ol', word: 'Numbered list' },
    { cmd: 'taskList', icon: 'fa-square-check', word: 'Checklist' },
    { cmd: 'blockquote', icon: 'fa-quote-left', word: 'Quote' },
    { cmd: 'horizontalRule', icon: 'fa-minus', word: 'Line across' },
    { insert: 'picture', icon: 'fa-image', word: 'Picture' },
    { insert: 'table', icon: 'fa-table', word: 'Table' },
    { insert: 'link', icon: 'fa-link', word: 'Web link' },
    { insert: 'notelink', icon: 'fa-file-lines', word: 'Link a note' },
    { insert: 'autolink', icon: 'fa-wand-magic-sparkles', word: 'Link every name' },
    { cmd: 'code', icon: 'fa-code', word: 'Code' }
  ];

  var up = null; // the attachment whose row is showing

  function button(t) {
    var b = document.createElement('button');
    b.type = 'button';
    b.className = 'wrow-btn' + (t.word ? ' wrow-word' : '');
    if (t.cmd) b.setAttribute('data-cmd', t.cmd); else b.setAttribute('data-insert', t.insert);
    var gm = t.secret && C.gmTerm ? 'Hide from players: only the ' + C.gmTerm() + ' reads it' : '';
    b.setAttribute('aria-label', gm || t.title || t.word);
    b.innerHTML = (t.icon.charAt(0) === '<' ? t.icon : '<i class="fa-solid ' + t.icon + '" aria-hidden="true"></i>') + (t.word ? '<span>' + t.word + '</span>' : '');
    return b;
  }

  function attach(host) {
    var media = window.matchMedia ? window.matchMedia(PHONE) : null;
    if (!media) return null;
    var vv = window.visualViewport, me = { host: host }, row = null, more = null, dots = null, frame = 0;

    function build() {
      row = document.createElement('div');
      row.className = 'wrow-row';
      row.setAttribute('role', 'toolbar');
      row.setAttribute('aria-label', 'Writing tools');
      var line = document.createElement('div');
      line.className = 'wrow-line';
      ROW.forEach(function (t) {
        if (t && t.secret && !host.secrets) return;
        if (t) { line.appendChild(button(t)); return; }
        var s = document.createElement('span');
        s.className = 'wrow-sep';
        line.appendChild(s);
      });
      dots = button({ insert: '', icon: 'fa-ellipsis', title: 'More tools' });
      dots.setAttribute('aria-expanded', 'false');
      line.appendChild(dots);
      more = document.createElement('div');
      more.className = 'wrow-more';
      more.hidden = true;
      MORE.forEach(function (t) { more.appendChild(button(t)); });
      row.appendChild(more);
      row.appendChild(line);
      // Taking the press off the text would fold the keyboard away.
      row.addEventListener('mousedown', function (e) { e.preventDefault(); });
      row.addEventListener('click', function (e) {
        var b = e.target.closest('.wrow-btn');
        if (!b) return;
        if (b === dots) { open(more.hidden); return; }
        open(false);
        if (b.hasAttribute('data-cmd')) host.run(b.getAttribute('data-cmd'));
        else host.insert(b.getAttribute('data-insert'), host.el);
      });
      document.body.appendChild(row);
    }

    function open(on) {
      more.hidden = !on;
      dots.setAttribute('aria-expanded', String(on));
      place();
    }

    /** The row sits on whatever the keyboard leaves showing. */
    function place() {
      frame = 0;
      if (up !== me) return;
      row.style.top = Math.round((vv ? vv.offsetTop + vv.height : window.innerHeight) - row.offsetHeight) + 'px';
      clear(8);
    }
    function soon() { if (!frame) frame = requestAnimationFrame(place); }

    function caret() {
      var v = host.editor.view;
      try { return v.coordsAtPos(host.editor.state.selection.head); } catch (e) { return null; }
    }

    /** Scrolls the page until the caret's line has `room` free under it. */
    function clear(room) {
      var at = caret();
      if (!at) return null;
      var over = at.bottom + room - lineTop();
      if (over <= 0) return at;
      var box = host.el.parentElement;
      while (box && box !== document.body && !(box.scrollHeight > box.clientHeight && /auto|scroll/.test(getComputedStyle(box).overflowY))) box = box.parentElement;
      if (box && box !== document.body) box.scrollTop += over; else window.scrollBy(0, over);
      return caret();
    }
    function lineTop() { return row.getBoundingClientRect().top; }

    function show() {
      if (up === me || !media.matches) return;
      if (up) up.hide();
      if (!row) build();
      up = me;
      row.hidden = false;
      document.documentElement.setAttribute('data-writing-row', '');
      host.paint(row);
      place();
    }

    me.hide = function () {
      if (up !== me) return;
      up = null;
      open(false);
      row.hidden = true;
      document.documentElement.removeAttribute('data-writing-row');
    };

    me.dock = function (menu) {
      // Half the space over the keyboard at most, so some of the page stays.
      var full = vv ? vv.height : window.innerHeight, want = Math.min(260, full * 0.5);
      menu.classList.add('wrow-docked');
      menu.style.maxHeight = want + 'px';
      var at = clear(Math.min(want, menu.scrollHeight + 2) + GAP * 2), top = lineTop() - GAP;
      menu.style.maxHeight = Math.max(96, Math.min(want, top - (at ? at.bottom + GAP : 0))) + 'px';
      // Held by its foot, so a list that grows as more is found grows upward.
      menu.style.top = 'auto';
      menu.style.bottom = Math.round(document.documentElement.clientHeight - top) + 'px';
      return true;
    };

    function focusin(e) { if (host.editor.isEditable && host.el.contains(e.target) && e.target.closest('.ProseMirror')) show(); }
    function focusout(e) { if (!row || !row.contains(e.relatedTarget)) me.hide(); }
    function turned() { if (!media.matches) me.hide(); }
    host.el.addEventListener('focusin', focusin);
    host.el.addEventListener('focusout', focusout);
    if (media.addEventListener) media.addEventListener('change', turned);
    if (vv) { vv.addEventListener('resize', soon); vv.addEventListener('scroll', soon); }
    window.addEventListener('resize', soon);

    return {
      refresh: function () { if (up === me) { host.paint(row); soon(); } },
      /** Edit mode began or ended with the text already focused. */
      sync: function () { if (host.editor.isEditable && host.el.contains(document.activeElement)) show(); else me.hide(); },
      detach: function () {
        me.hide();
        if (frame) cancelAnimationFrame(frame);
        if (row) row.remove();
        host.el.removeEventListener('focusin', focusin);
        host.el.removeEventListener('focusout', focusout);
        if (media.removeEventListener) media.removeEventListener('change', turned);
        if (vv) { vv.removeEventListener('resize', soon); vv.removeEventListener('scroll', soon); }
        window.removeEventListener('resize', soon);
      }
    };
  }

  C.phoneRow = {
    attach: attach,
    dock: function (menu) {
      if (up) return up.dock(menu);
      if (menu.classList.contains('wrow-docked')) { menu.classList.remove('wrow-docked'); menu.style.bottom = ''; }
      return false;
    }
  };
})();
