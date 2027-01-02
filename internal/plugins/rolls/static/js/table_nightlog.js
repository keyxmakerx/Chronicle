/**
 * table_nightlog.js — the table log on the Tonight card: the short lines
 * members jot down during play, on tonight's game night.
 *
 * The server decides everything that matters. GET /sessions/tonight/lines
 * names the night that counts as tonight for this member and the lines they
 * may read (the party's, and their own Just me ones); the line writes are the
 * night page's own routes. This script only draws them and sends what the
 * member types. A line's html arrives sanitised by the server and is the one
 * thing set unescaped; every other string is escaped here.
 *
 * With no night tonight, or a night the member cannot write on, or a read
 * that fails before anything was shown, the card is left as it was.
 *
 * table.js owns the card and calls in: html() to draw, load() when the card
 * opens, click/key/input for the events it already listens to. There is no
 * polling and the night has no live channel, so other members' lines show the
 * next time the card opens or after the member's own write.
 */
(function () {
  'use strict';

  var W = window;
  var C = W.Chronicle = W.Chronicle || {};

  function esc(s) { return C.escapeHtml(s); }

  // "9:12pm": when a line was written, in the viewer's own zone.
  function clock(iso) {
    var d = new Date(iso);
    if (isNaN(d.getTime())) return '';
    return new Intl.DateTimeFormat('en-US', { hour: 'numeric', minute: '2-digit' }).format(d).replace(/\s+/g, '').toLowerCase();
  }

  // A stored line back to what was typed, so editing starts from the words:
  // each page mention reads as @Name again and the server links it again on
  // save. The html goes into an inert document that is never attached.
  function lineText(h) {
    var doc = new W.DOMParser().parseFromString('<body>' + String(h || '') + '</body>', 'text/html');
    var links = doc.querySelectorAll('a[data-mention-id]');
    for (var i = 0; i < links.length; i++) links[i].textContent = '@' + links[i].textContent;
    return doc.body.textContent || '';
  }

  // Only a party line reads as Party; one the card does not know is said to
  // be narrower, never wider.
  function audWords(a) {
    if (a === 'party') return { icon: 'fa-users', text: 'Party' };
    if (a === 'me') return { icon: 'fa-eye-slash', text: 'Just me' };
    if (a === 'gm') return { icon: 'fa-user-shield', text: 'For ' + C.gmTerm() };
    return { icon: 'fa-user-group', text: 'Specific people' };
  }

  // Oldest first, compared as instants; the id breaks ties so a redraw never
  // reorders two lines written in the same second.
  function byTime(list) {
    var t = function (x) { var n = Date.parse(x.at); return isNaN(n) ? 0 : n; };
    return list.slice().sort(function (a, b) {
      return (t(a) - t(b)) || (String(a.id) < String(b.id) ? -1 : String(a.id) > String(b.id) ? 1 : 0);
    });
  }

  function failText(res, fallback) {
    return res.json().then(function (b) { return (b && (b.message || b.error)) || fallback; }, function () { return fallback; });
  }

  // opts: campaignId, onChange (redraw the card), after (focus a control once
  // the card is redrawn).
  function Log(opts) {
    this.base = '/campaigns/' + encodeURIComponent(opts.campaignId) + '/sessions';
    this.onChange = opts.onChange || function () {};
    this.night = null;
    this.items = [];
    this.draft = '';
    this.aud = 'party';
    this.edit = '';
    this.editText = '';
    this.sure = '';
    this.err = '';
    this.busy = false;
    this.focus = '';
    this.seq = 0;
    this.sig = '';
  }

  // active says whether the card shows a log: there is a night tonight and the
  // member may write on it.
  Log.prototype.active = function () {
    return !!(this.night && this.night.canWrite);
  };

  // load reads tonight's night and lines. A reply that arrives after a newer
  // read was asked for is dropped, so a slow answer never undoes a fresh one.
  Log.prototype.load = function () {
    var self = this, seq = ++this.seq;
    return C.apiFetch(this.base + '/tonight/lines').then(function (res) {
      if (!res.ok) throw new Error('status ' + res.status);
      return res.json();
    }).then(function (out) {
      if (seq !== self.seq) return;
      out = out || {};
      if (!out.sessionId) {
        self.night = null;
        self.items = [];
      } else {
        self.night = { sessionId: out.sessionId, date: out.date, name: out.name || '', canWrite: out.canWrite === true };
        self.items = byTime(Array.isArray(out.items) ? out.items : []);
        if (self.edit && !self.items.some(function (x) { return x.id === self.edit && x.mine; })) self.edit = '';
        if (self.sure && !self.items.some(function (x) { return x.id === self.sure && x.mine; })) self.sure = '';
      }
      var cleared = /refreshed/.test(self.err);
      if (cleared) self.err = '';
      // A read that found nothing new leaves the card alone, so a redraw
      // never costs the member their place in a field.
      var sig = JSON.stringify([self.night, self.items]);
      if (sig === self.sig && !cleared) return;
      self.sig = sig;
      self.onChange();
    }).catch(function () {
      if (seq !== self.seq || !self.night) return;
      self.err = 'The table log could not be refreshed. Try again in a moment.';
      self.onChange();
    });
  };

  Log.prototype.itemHTML = function (x) {
    var id = esc(x.id), aw = audWords(x.audience), dis = this.busy ? ' disabled' : '';
    var h = '<li class="tt-nl-it' + (x.mine ? ' tt-nl-mine' : '') + '" data-nl-item="' + id + '"><time class="tt-nl-t" datetime="' + esc(x.at) + '">' + esc(clock(x.at)) + '</time>';
    if (x.mine && this.edit === x.id) {
      return h + '<span class="tt-nl-edit"><input type="text" class="tt-field" id="tt-nl-edit" data-nl-edit-in maxlength="500" autocomplete="off" aria-label="Edit this line" value="' + esc(this.editText) + '"' + dis + '>' +
        '<span class="tt-nl-acts"><button type="button" class="tt-quiet" data-nl-act="save" data-nl-id="' + id + '"' + dis + '>Save</button>' +
        '<button type="button" class="tt-quiet" data-nl-act="cancel"' + dis + '>Cancel</button></span></span></li>';
    }
    h += '<span class="tt-nl-x">' + x.html + '</span>' +
      '<span class="tt-nl-vis"><i class="fa-solid ' + aw.icon + '" aria-hidden="true"></i> ' + esc(aw.text) + '</span>' +
      '<span class="tt-nl-by">' + esc(x.mine ? 'You' : (x.authorName || 'A member')) + '</span>';
    if (x.mine) {
      if (this.sure === x.id) {
        h += '<span class="tt-nl-acts tt-nl-sure"><span>Remove this line?</span>' +
          '<button type="button" class="tt-quiet tt-nl-danger" data-nl-act="delyes" data-nl-id="' + id + '"' + dis + '>Remove</button>' +
          '<button type="button" class="tt-quiet" data-nl-act="delno"' + dis + '>Keep</button></span>';
      } else {
        h += '<span class="tt-nl-acts">' +
          '<button type="button" class="tt-nl-ib" data-nl-act="edit" data-nl-id="' + id + '" aria-label="Edit line" title="Edit line"' + dis + '><i class="fa-solid fa-pen" aria-hidden="true"></i></button>' +
          '<button type="button" class="tt-nl-ib" data-nl-act="del" data-nl-id="' + id + '" aria-label="Remove line" title="Remove line"' + dis + '><i class="fa-solid fa-xmark" aria-hidden="true"></i></button></span>';
      }
    }
    return h + '</li>';
  };

  Log.prototype.html = function () {
    if (!this.active()) return '';
    var self = this, dis = this.busy ? ' disabled' : '', aw = audWords(this.aud);
    var list = this.items.length
      ? '<ul class="tt-nl-list" aria-label="Table log">' + this.items.map(function (x) { return self.itemHTML(x); }).join('') + '</ul>'
      : '<p class="tt-nl-none">No lines yet tonight.</p>';
    return '<div class="tt-nl" data-tt-nl><span class="tt-nl-k">Table log</span>' + list +
      '<div class="tt-nl-add"><input type="text" class="tt-field" id="tt-nl-in" data-nl-in maxlength="500" enterkeyhint="send" autocomplete="off" placeholder="Add a line…" aria-label="Add a line" value="' + esc(this.draft) + '"' + dis + '>' +
      '<label class="tt-nl-pick"><i class="fa-solid ' + aw.icon + '" aria-hidden="true" data-nl-aud-icon></i>' +
      '<select id="tt-nl-aud" data-nl-aud aria-label="Who can read this line"' + dis + '><option value="party"' + (this.aud === 'party' ? ' selected' : '') + '>Party</option>' +
      '<option value="me"' + (this.aud === 'me' ? ' selected' : '') + '>Just me</option></select>' +
      '<i class="fa-solid fa-chevron-down tt-nl-chev" aria-hidden="true"></i></label></div>' +
      '<p class="tt-nl-err" role="alert"' + (this.err ? '' : ' hidden') + '>' + esc(this.err) + '</p>' +
      '<p class="tt-nl-hint">Lines go to tonight’s game night. Party lines feed the recap; Just me lines stay yours.</p></div>';
  };

  // controls are the log's own fields and buttons, wherever the card is drawn.
  function controls() {
    return Array.prototype.slice.call(document.querySelectorAll('[data-tt-nl] button, [data-tt-nl] input, [data-tt-nl] select'));
  }

  // setBusy disables the log's controls while a request runs, without a
  // redraw, so the field the member is typing in is not replaced.
  Log.prototype.setBusy = function (on) {
    this.busy = on;
    controls().forEach(function (c) { c.disabled = on; });
  };

  Log.prototype.fail = function (msg) {
    this.err = msg;
    this.setBusy(false);
    this.onChange();
  };

  // done redraws after a write and puts the cursor back where it was.
  Log.prototype.done = function (focus) {
    this.busy = false;
    this.focus = focus || '';
    this.onChange();
  };

  // afterPaint puts focus back on the control the last action named.
  Log.prototype.afterPaint = function () {
    if (this.focus) this.refocus(this.focus);
    this.focus = '';
  };

  // refocus focuses a control by selector, with the cursor at the end of a field.
  Log.prototype.refocus = function (sel) {
    var el = document.querySelector('[data-tt-nl] ' + sel);
    if (!el || el.disabled) return;
    el.focus({ preventScroll: true });
    if (el.setSelectionRange && el.value) { try { el.setSelectionRange(el.value.length, el.value.length); } catch (e) { /* not a text field */ } }
  };

  Log.prototype.add = function () {
    var self = this, text = this.draft.trim();
    if (!this.active() || this.busy || !text) return;
    this.err = '';
    this.setBusy(true);
    C.apiFetch(this.base + '/' + encodeURIComponent(this.night.sessionId) + '/lines',
      { method: 'POST', body: { date: this.night.date, text: text, audience: this.aud } }).then(function (res) {
      if (!res.ok) return failText(res, 'That line didn’t save. Try again.').then(function (m) { throw new Error(m); });
      return res.json();
    }).then(function (item) {
      self.items = byTime(self.items.concat([item]));
      self.draft = '';
      self.done('[data-nl-in]');
      // The member's own write is a reason to read the log again: lines
      // others wrote meanwhile arrive with it.
      self.load();
    }).catch(function (e) {
      self.fail(e && e.message && e.message !== 'Failed to fetch' ? e.message : 'That line didn’t save. Check your connection and try again.');
    });
  };

  Log.prototype.save = function (id) {
    var self = this, text = this.editText.trim();
    if (this.busy) return;
    if (!text) { this.err = 'A line needs some words.'; this.onChange(); return; }
    this.err = '';
    this.setBusy(true);
    C.apiFetch(this.base + '/' + encodeURIComponent(this.night.sessionId) + '/lines/' + encodeURIComponent(id),
      { method: 'PUT', body: { text: text } }).then(function (res) {
      if (!res.ok) return failText(res, 'That line didn’t save. Try again.').then(function (m) { throw new Error(m); });
      return res.json();
    }).then(function (item) {
      self.items = byTime(self.items.map(function (x) { return x.id === item.id ? item : x; }));
      self.edit = '';
      self.done('[data-nl-act="edit"][data-nl-id="' + item.id + '"]');
      self.load();
    }).catch(function (e) {
      self.fail(e && e.message && e.message !== 'Failed to fetch' ? e.message : 'That line didn’t save. Check your connection and try again.');
    });
  };

  Log.prototype.remove = function (id) {
    var self = this;
    if (this.busy) return;
    this.err = '';
    this.setBusy(true);
    C.apiFetch(this.base + '/' + encodeURIComponent(this.night.sessionId) + '/lines/' + encodeURIComponent(id), { method: 'DELETE' }).then(function (res) {
      // A line already gone is the outcome the member asked for.
      if (!res.ok && res.status !== 404) throw new Error('status ' + res.status);
      self.items = self.items.filter(function (x) { return x.id !== id; });
      self.sure = '';
      self.done('[data-nl-in]');
      self.load();
    }).catch(function () {
      self.fail('That line couldn’t be removed. Try again.');
    });
  };

  // click handles a press on one of the log's buttons; it reports whether it
  // was one.
  Log.prototype.click = function (b) {
    var act = b.getAttribute('data-nl-act'), id = b.getAttribute('data-nl-id') || '';
    if (!act || !b.closest('[data-tt-nl]')) return false;
    var self = this;
    var line = function (i) { return self.items.filter(function (x) { return x.id === i; })[0]; };
    if (act === 'edit') {
      var x = line(id);
      if (!x) return true;
      this.edit = id; this.sure = ''; this.err = '';
      this.editText = lineText(x.html);
      this.focus = '[data-nl-edit-in]';
      this.onChange();
    } else if (act === 'cancel') {
      var was = this.edit;
      this.edit = ''; this.err = '';
      this.focus = '[data-nl-act="edit"][data-nl-id="' + was + '"]';
      this.onChange();
    } else if (act === 'save') {
      this.save(id);
    } else if (act === 'del') {
      this.sure = id; this.edit = ''; this.err = '';
      this.focus = '[data-nl-act="delyes"]';
      this.onChange();
    } else if (act === 'delno') {
      var kept = this.sure;
      this.sure = '';
      this.focus = '[data-nl-act="del"][data-nl-id="' + kept + '"]';
      this.onChange();
    } else if (act === 'delyes') {
      this.remove(id);
    }
    return true;
  };

  // key handles Enter in the add field and in an edit, and Escape in an edit.
  // It reports whether the key was the log's, so the Table's own Escape does
  // not also close the card.
  Log.prototype.key = function (ev) {
    var t = ev.target;
    if (!t || !t.matches || !t.closest || !t.closest('[data-tt-nl]')) return false;
    if (t.matches('[data-nl-in]') && ev.key === 'Enter' && !ev.isComposing) {
      ev.preventDefault();
      this.add();
      return true;
    }
    if (t.matches('[data-nl-edit-in]')) {
      if (ev.key === 'Enter' && !ev.isComposing) {
        ev.preventDefault();
        this.save(this.edit);
        return true;
      }
      if (ev.key === 'Escape') {
        ev.preventDefault();
        ev.stopPropagation();
        var was = this.edit;
        this.edit = ''; this.err = '';
        this.focus = '[data-nl-act="edit"][data-nl-id="' + was + '"]';
        this.onChange();
        return true;
      }
    }
    return false;
  };

  // input keeps what is typed in the state, so a redraw for another reason
  // (something shown, a cut scene) never loses it.
  Log.prototype.input = function (t) {
    if (!t || !t.matches || !t.closest || !t.closest('[data-tt-nl]')) return;
    if (t.matches('[data-nl-in]')) this.draft = t.value;
    else if (t.matches('[data-nl-edit-in]')) this.editText = t.value;
    else if (t.matches('[data-nl-aud]')) {
      this.aud = t.value === 'me' ? 'me' : 'party';
      var ic = t.parentNode && t.parentNode.querySelector('[data-nl-aud-icon]');
      if (ic) ic.className = 'fa-solid ' + audWords(this.aud).icon;
    }
  };

  C.tableNightLog = { Log: Log, clock: clock, lineText: lineText, audWords: audWords };
})();
