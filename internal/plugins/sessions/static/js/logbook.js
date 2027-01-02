/**
 * The logbook
 *
 * Every recap on one page (internal/plugins/sessions/logbook.templ) beside a
 * rail of nights. The rail's rows are plain links and work without this file,
 * which adds two things:
 *
 *   - The marker on the rail follows the reading: it slides from one night's
 *     dot towards the next as that night is read, and the dots behind it fill.
 *     Under Calm and Off it steps from dot to dot.
 *   - On a narrow page the rail folds into one line that names the night being
 *     read and drapes the list when pressed.
 *
 * It also runs what an open chapter offers: opening another night in place,
 * writing the recap, the party's margin lines, who came, and the folds under a
 * chapter. A night is re-drawn by swapping in its own fragment, never the
 * whole page, and never over an editor that holds unsaved words.
 *
 * The page scrolls inside #main-content, so that is what is watched. Measuring
 * happens once a frame at most, and only while something scrolls or resizes:
 * there is no loop to rest.
 */
(function () {
  'use strict';

  // ---- Pure helpers (unit-tested in test/js/logbook.test.mjs) ----

  /** motionOf: how much motion the page allows ('full' | 'calm' | 'off'). */
  function motionOf(attr, reduced) {
    if (reduced) return 'off';
    return attr === 'calm' || attr === 'off' ? attr : 'full';
  }

  /**
   * reading: which night is being read and how far through it, from the
   * nights' tops and the last one's bottom (px from the top of the page area).
   * At the very end of the page it is the last night, even when that one is too
   * short to reach the line; between nights `part` runs 0 to 1.
   */
  function reading(tops, end, atEnd, line) {
    if (!tops.length) return { index: -1, part: 0 };
    if (atEnd) return { index: tops.length - 1, part: 0 };
    var i = 0;
    for (var k = 0; k < tops.length; k++) if (tops[k] <= line) i = k;
    var stop = i + 1 < tops.length ? tops[i + 1] : end;
    var part = stop > tops[i] ? (line - tops[i]) / (stop - tops[i]) : 0;
    return { index: i, part: Math.max(0, Math.min(1, part)) };
  }

  /**
   * readingLine: where on the page a night counts as being read. It is `base`,
   * but a night near the page's end can stop short of that: `rest` is where the
   * last one stops, `left` the scrolling still to go. So over the last `span`
   * of scrolling the line moves down to `rest`, and each short night gets its turn.
   */
  function readingLine(base, rest, left, span) {
    if (rest <= base || left >= span) return base;
    return base + (rest - base) * (1 - Math.max(0, left) / span);
  }

  /**
   * markTop: where the marker sits on the rail, from the dots' offsets. Only
   * full motion slides between dots, and the last night has no dot to slide to.
   */
  function markTop(stops, at, motion) {
    if (at.index < 0 || !stops.length) return 0;
    var here = stops[at.index];
    var next = stops[at.index + 1];
    if (motion !== 'full' || next === undefined) return here;
    return here + (next - here) * at.part;
  }

  /**
   * keepInView: the rail's scroll position that shows the row from top to
   * bottom with some air around it, or its present one when it already does.
   */
  function keepInView(scroll, height, top, bottom, air) {
    if (top - air < scroll) return Math.max(0, top - air);
    if (bottom + air > scroll + height) return bottom + air - height;
    return scroll;
  }

  /** plainWords: text as compared, without case, punctuation or spacing. */
  function plainWords(text) {
    return String(text || '').toLowerCase().normalize('NFKC')
      .replace(/[\u2018\u2019']/g, '')
      .replace(/[^\p{L}\p{N}]+/gu, ' ')
      .trim();
  }

  /** holdsWords: whether the recap's text says the line's words, whole. */
  function holdsWords(recap, line) {
    var want = plainWords(line);
    return !!want && (' ' + plainWords(recap) + ' ').indexOf(' ' + want + ' ') >= 0;
  }

  /** htmlText: a fragment's words, with its blocks kept apart. */
  function htmlText(html) {
    var spaced = String(html || '').replace(/<\/(p|h[1-6]|li|pre|blockquote|td|th|div)>|<br\s*\/?>/gi, '$& ');
    return new DOMParser().parseFromString('<body>' + spaced + '</body>', 'text/html').body.textContent || '';
  }

  /** wordsOf: a line's own markup, without the marks on hidden pages' names. */
  function wordsOf(say) {
    var copy = say.querySelector('[data-lb-words]').cloneNode(true);
    [].forEach.call(copy.querySelectorAll('[data-lb-known]'), function (m) { m.replaceWith(m.textContent); });
    copy.normalize();
    return copy.innerHTML;
  }

  /** editableText: a line's words as typed, a link written as its @name. */
  function editableText(html) {
    var doc = new DOMParser().parseFromString('<body>' + String(html || '') + '</body>', 'text/html');
    var links = doc.querySelectorAll('a[data-mention-id]');
    for (var i = 0; i < links.length; i++) links[i].textContent = '@' + links[i].textContent.replace(/^@/, '');
    return (doc.body.textContent || '').trim();
  }

  if (typeof module !== 'undefined' && module.exports) {
    module.exports = { motionOf: motionOf, reading: reading, readingLine: readingLine, markTop: markTop, keepInView: keepInView, plainWords: plainWords, holdsWords: holdsWords };
  }
  if (typeof document === 'undefined') return;

  // What a reader does to scroll by hand; pointerdown is the scroll bar.
  var BY_HAND = ['wheel', 'touchmove', 'keydown', 'pointerdown'];

  function level() {
    var reduced = window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    return motionOf(document.documentElement.getAttribute('data-motion'), reduced);
  }

  function mount(root) {
    var area = root.closest('#main-content') || document.scrollingElement;
    var rail = root.querySelector('.lb-rail');
    var panel = root.querySelector('.lb-panel');
    var mark = root.querySelector('[data-lb-mark]');
    var fill = root.querySelector('[data-lb-fill]');
    var now = root.querySelector('[data-lb-now]');
    var nowName = root.querySelector('[data-lb-now-name]');
    var nowDay = root.querySelector('[data-lb-now-day]');
    var stops = [].slice.call(root.querySelectorAll('[data-lb-stop]'));
    // Sections are replaced as they open and are written in, so always asked for.
    var nights = [];
    function gather() { nights = [].slice.call(root.querySelectorAll('section[data-lb-night]')); }
    gather();
    var current = -1;
    var counts = false;
    var frame = 0;
    // The night just pressed, until the reader scrolls by hand: the marker stays
    // on it even where the page ends too soon to bring it to the top.
    var pressed = -1;
    var campaign = root.getAttribute('data-campaign');
    var gone = false;
    if (!nights.length) return function () {};

    function scroller() {
      if (!rail) return null;
      return panel.scrollHeight > panel.clientHeight + 1 ? panel : rail;
    }

    function draw() {
      frame = 0;
      drawUsed();
      if (!rail) return;
      // The rail's rows and the sections are one list in the same order.
      gather();
      var top = area.getBoundingClientRect().top;
      var tops = nights.map(function (n) { return n.getBoundingClientRect().top - top; });
      var last = nights[nights.length - 1];
      var atEnd = area.scrollTop > 0 && area.scrollTop + area.clientHeight >= area.scrollHeight - 2;
      // The line is where a pressed row lands its night, so the marker then
      // rests exactly on that night's dot.
      var base = (parseFloat(getComputedStyle(nights[0]).scrollMarginTop) || 0) + 2;
      var room = area.scrollHeight - area.clientHeight;
      var left = Math.max(0, room - area.scrollTop);
      var line = pressed >= 0 ? Math.max(base, tops[pressed] - left + 1)
        : readingLine(base, tops[tops.length - 1] - left, left, Math.min(area.clientHeight, room));
      var at = reading(tops, last.getBoundingClientRect().bottom - top, atEnd && pressed < 0, line);
      var y = markTop(stops.map(function (s) { return s.offsetTop; }), at, level());
      mark.style.transform = 'translateY(' + y + 'px)';
      fill.style.transform = 'scaleY(' + (fill.offsetHeight ? y / fill.offsetHeight : 0) + ')';
      // While the night's own heading shows, the line above it counts the
      // nights instead of saying the same name again.
      var head = nights[at.index].querySelector('.lb-h');
      var counting = !!head && head.getBoundingClientRect().bottom > now.getBoundingClientRect().bottom;
      if (at.index === current && counting === counts) return;
      current = at.index;
      counts = counting;
      now.toggleAttribute('data-counting', counting);
      stops.forEach(function (s, i) {
        s.classList.toggle('is-read', i <= current);
        if (i === current) s.setAttribute('aria-current', 'location');
        else s.removeAttribute('aria-current');
      });
      var stop = stops[current];
      // Copies of the elements themselves, since dates.js may still be about to
      // rewrite a date. A night named by its date has no separate day.
      if (counting) nowName.textContent = 'Night ' + (current + 1) + ' of ' + nights.length;
      else nowName.innerHTML = stop.querySelector('.lb-name').innerHTML;
      var day = stop.querySelector('[data-lb-day]');
      nowDay.innerHTML = day ? day.innerHTML : '';
      var box = scroller();
      box.scrollTop = keepInView(box.scrollTop, box.clientHeight, stop.offsetTop, stop.offsetTop + stop.offsetHeight, 24);
    }

    function release(e) {
      if (e.type === 'pointerdown' && rail && rail.contains(e.target)) return;
      pressed = -1;
    }

    function later() { if (!frame) frame = requestAnimationFrame(draw); }

    function open(on) {
      if (!rail) return;
      rail.classList.toggle('is-open', on);
      now.setAttribute('aria-expanded', String(on));
    }

    function onNow() { open(!rail.classList.contains('is-open')); }

    function onStop(e) {
      var stop = e.target.closest('[data-lb-stop]');
      if (!stop || e.defaultPrevented || e.button || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
      var night = nights[stops.indexOf(stop)];
      if (!night) return;
      e.preventDefault();
      open(false);
      pressed = nights.indexOf(night);
      later();
      night.scrollIntoView({ behavior: level() === 'full' ? 'smooth' : 'auto', block: 'start' });
      // The address keeps the night, so the page can be shared or reloaded there.
      history.replaceState(history.state, '', location.pathname + '#' + night.id);
      var h = night.querySelector('.lb-h a');
      if (h) h.focus({ preventScroll: true });
    }

    function onKey(e) {
      if ((e.key === 'Enter' || e.key === ' ') && e.target.matches('span[data-lb-known]')) {
        e.preventDefault();
        reveal(e.target);
        return;
      }
      if (e.key === 'Enter' && e.target.classList.contains('lb-add-in') && !e.isComposing) {
        e.preventDefault();
        addLine(e.target.closest('[data-lb-add]'));
        return;
      }
      if (e.key === 'Enter' && e.target.classList.contains('lb-edit-in') && !e.shiftKey && !e.isComposing) {
        e.preventDefault();
        saveLine(e.target.closest('[data-lb-say]'));
        return;
      }
      if (e.key !== 'Escape') return;
      if (rail && rail.classList.contains('is-open')) {
        open(false);
        now.focus();
        return;
      }
      var say = e.target.closest('[data-lb-say]');
      if (say && say.querySelector('.lb-editline, .lb-sure')) {
        closeAsk(say);
        return;
      }
      var section = e.target.closest('section[data-lb-night]');
      if (!section) return;
      var folds = section.querySelectorAll('[data-lb-fold][aria-expanded="true"]');
      // Escape inside a fold shuts that one; elsewhere in the chapter, the last.
      var one = [].filter.call(folds, function (b) {
        var f = foldOf(section, b);
        return f && f.contains(e.target);
      })[0] || folds[folds.length - 1];
      if (!one) return;
      fold(section, one, false);
      one.focus();
    }

    function onOutside(e) {
      if (rail && !rail.contains(e.target) && !now.contains(e.target)) open(false);
    }

    // ---- What an open chapter offers ----

    function nightURL(section, write) {
      return section.getAttribute('data-url') + (write ? '&write=1' : '');
    }

    function address(section) {
      var q = '?night=' + encodeURIComponent(section.getAttribute('data-session'));
      var date = section.getAttribute('data-date');
      if (date) q += '&date=' + encodeURIComponent(date);
      history.replaceState(history.state, '', location.pathname + q);
    }

    function notify(text) {
      if (Chronicle.notify) Chronicle.notify(text, 'error');
    }

    // ask sends one request and fails with the server's own words.
    function ask(url, options, failed) {
      return Chronicle.apiFetch(url, options).then(function (res) {
        if (res.ok) return res;
        return res.json().catch(function () { return {}; }).then(function (body) {
          throw new Error(body.message || failed);
        });
      }, function () { throw new Error(failed); });
    }

    function sessionURL(section, rest) {
      return '/campaigns/' + encodeURIComponent(campaign) + '/sessions/' + encodeURIComponent(section.getAttribute('data-session')) + rest;
    }

    // fresh fetches one night as it stands now.
    function fetchNight(section, write) {
      return ask(nightURL(section, write), {}, 'That night could not be loaded. Try again.')
        .then(function (res) { return res.text(); })
        .then(function (html) {
          var box = document.createElement('template');
          box.innerHTML = html;
          var next = box.content.querySelector('section[data-lb-night]');
          if (!next) throw new Error('That night could not be loaded. Try again.');
          return next;
        });
    }

    function wake(el) {
      if (window.htmx) window.htmx.process(el);
      if (Chronicle.mountWidgets) Chronicle.mountWidgets(el);
      // What dresses new content (dates.js) listens for this.
      el.dispatchEvent(new CustomEvent('htmx:load', { bubbles: true }));
    }

    function rest(el) {
      if (!Chronicle.destroyWidget) return;
      [].forEach.call(el.querySelectorAll('[data-widget]'), function (w) { Chronicle.destroyWidget(w); });
    }

    // carry moves what the reader has typed and not sent from a drawing of a
    // night into the one replacing it: the adding row with its audience, and an
    // open line edit. The elements themselves move, so they stay as they were.
    function carry(old, neu) {
      var held = document.activeElement;
      var had = held && old.contains(held) ? held : null;
      var row = old.querySelector('[data-lb-add]'), slot = neu.querySelector('[data-lb-add]');
      if (row && slot) slot.replaceWith(row);
      [].forEach.call(old.querySelectorAll('.lb-editline'), function (form) {
        var id = form.closest('[data-lb-say]').getAttribute('data-lb-say');
        var say = neu.querySelector('[data-lb-say="' + id + '"]');
        if (!say) return;
        say.querySelector('[data-lb-words]').after(form);
        say.classList.add('is-asking');
      });
      return function () {
        if (had && had.isConnected) had.focus({ preventScroll: true });
      };
    }

    // swap puts the fetched night in the old one's place, holding the page where
    // the reader has it.
    function swap(section, next) {
      if (gone || !section.isConnected) return null;
      var top = section.getBoundingClientRect().top;
      // A night fetched alone is drawn as the one asked for; only the night the
      // address named stays so, or ids meant for it would repeat.
      if (!section.hasAttribute('data-lb-asked')) {
        next.removeAttribute('data-lb-asked');
        var recap = next.querySelector('#session-recap');
        if (recap) recap.removeAttribute('id');
      }
      var refocus = carry(section, next);
      rest(section);
      section.replaceWith(next);
      wake(next);
      refocus();
      unsent();
      area.scrollTop += next.getBoundingClientRect().top - top;
      current = -1;
      gather();
      later();
      return next;
    }

    function focusHead(section) {
      var h = section && section.querySelector('.lb-h a');
      if (h) h.focus({ preventScroll: true });
    }

    var busy = false;

    // show opens a night, or starts writing it. Only one night is written at a
    // time: the page's unsaved mark is one, and so is the reader.
    function show(section, write) {
      if (busy) return;
      busy = true;
      var other = write ? root.querySelector('section[data-lb-writing]') : null;
      var first = other && other !== section ? finish(other) : Promise.resolve(true);
      first.then(function (ok) {
        if (!ok) return null;
        return fetchNight(section, write).then(function (next) {
          var shown = swap(section, next);
          if (!shown) return;
          address(shown);
          if (!write) focusHead(shown);
        });
      }).catch(function (err) {
        notify(err.message);
      }).then(function () { busy = false; });
    }

    // finish saves what is being written and draws the night for reading. It
    // answers false, leaving the words where they are, when the save failed.
    function finish(section) {
      var editor = section.querySelector('.lb-editor .chronicle-editor');
      var saved = editor && Chronicle.EditorFlush ? Chronicle.EditorFlush(editor) : Promise.resolve(!editor);
      return saved.then(function (ok) {
        if (!ok) {
          notify('Your words are not saved yet. They are still here.');
          return false;
        }
        return fetchNight(section, false).then(function (next) {
          var shown = swap(section, next);
          var again = shown && shown.querySelector('[data-lb-write]');
          if (again) again.focus({ preventScroll: true });
          return true;
        });
      });
    }

    function done(section, button) {
      if (busy) return;
      busy = true;
      button.disabled = true;
      finish(section).catch(function (err) { notify(err.message); return false; }).then(function (ok) {
        busy = false;
        button.disabled = false;
        // Disabling it dropped focus; a failed press keeps the reader on it.
        if (!ok && button.isConnected) button.focus({ preventScroll: true });
      });
    }

    // refresh redraws parts of a night around what must not be disturbed: an
    // editor, a half-typed line, an open fold.
    function refresh(section, parts) {
      return fetchNight(section, section.hasAttribute('data-lb-writing')).then(function (next) {
        if (gone || !section.isConnected) return;
        parts(section, next);
        later();
      }).catch(function () { /* the page still shows what it did */ });
    }

    function sentence(section, next) {
      var old = section.querySelector('[data-lb-sub]'), neu = next.querySelector('[data-lb-sub]');
      if (!old || !neu) return;
      old.replaceWith(neu);
      wake(neu);
    }

    function margin(section, next) {
      var old = section.querySelector('[data-lb-margin]'), neu = next.querySelector('[data-lb-margin]');
      if (!old || !neu) return;
      var refocus = carry(old, neu);
      old.replaceWith(neu);
      refocus();
      section.classList.toggle('has-margin', next.classList.contains('has-margin'));
      wake(neu);
    }

    // picture redraws the night's opening picture and its box, nothing else.
    function picture(section, next) {
      var text = section.querySelector('.lb-text'), nextText = next.querySelector('.lb-text');
      var old = section.querySelector(':scope > .lb-open'), neu = next.querySelector(':scope > .lb-open');
      var head = text.querySelector(':scope > .lb-head');
      if (old) old.remove();
      if (head) head.remove();
      if (neu) section.insertBefore(neu, section.firstChild);
      else text.insertBefore(nextText.querySelector(':scope > .lb-head'), text.firstChild);
      var id = 'lb-' + section.id + '-pic';
      var box = section.querySelector('[id="' + id + '"]'), nextBox = next.querySelector('[id="' + id + '"]');
      var button = section.querySelector('[aria-controls="' + id + '"]'), nextButton = next.querySelector('[aria-controls="' + id + '"]');
      if (box && nextBox) {
        nextBox.hidden = box.hidden;
        rest(box);
        box.replaceWith(nextBox);
        wake(nextBox);
      }
      if (button && nextButton) button.textContent = nextButton.textContent.trim();
      wake(neu || text);
    }

    // ---- The margin ----

    function addLine(row) {
      var input = row.querySelector('.lb-add-in');
      var section = row.closest('section[data-lb-night]');
      var text = input.value.trim();
      if (!text || row.hasAttribute('data-sending')) return;
      row.setAttribute('data-sending', '');
      input.readOnly = true;
      ask(sessionURL(section, '/lines'), {
        method: 'POST',
        body: { date: row.getAttribute('data-lb-add'), text: text, audience: row.querySelector('.lb-add-aud').value }
      }, 'Your line could not be added. Try again.').then(function () {
        input.value = '';
        unsent();
        return refresh(section, margin);
      }).catch(function (err) {
        notify(err.message);
      }).then(function () {
        row.removeAttribute('data-sending');
        input.readOnly = false;
      });
    }

    // unsent tells the page whether a line typed here has not been sent, so
    // leaving asks first. The recap's editor keeps its own mark.
    function unsent() {
      if (!Chronicle.markDirty) return;
      var any = !gone && ([].some.call(root.querySelectorAll('.lb-add-in'), function (i) { return i.value.trim() !== ''; }) ||
        [].some.call(root.querySelectorAll('.lb-edit-in'), function (i) { return i.value !== i.defaultValue; }));
      if (any) Chronicle.markDirty('logbook-line');
      else Chronicle.markClean('logbook-line');
    }

    function lineURL(say) {
      return sessionURL(say.closest('section[data-lb-night]'), '/lines/' + encodeURIComponent(say.getAttribute('data-lb-say')));
    }

    // back puts focus where a finished change to a line was made: that line's
    // own control, or the adding box when the line has gone.
    function back(section, id, control) {
      var say = section.querySelector('[data-lb-say="' + id + '"]');
      var to = (say && (say.querySelector(control) || say.querySelector('[data-lb-edit]'))) ||
        section.querySelector('.lb-add-in');
      if (to) to.focus({ preventScroll: true });
    }

    function changeLine(say, options, failed) {
      var section = say.closest('section[data-lb-night]');
      var id = say.getAttribute('data-lb-say');
      var body = options.body || {};
      var control = body.audience ? '[data-lb-aud]' : '[data-lb-edit]';
      if (say.hasAttribute('data-sending')) return;
      say.setAttribute('data-sending', '');
      ask(lineURL(say), options, failed).then(function () {
        // The saved edit is done with, so it is not carried into the redraw.
        var form = body.text && say.querySelector('.lb-editline');
        if (form) form.remove();
        unsent();
        return refresh(section, margin).then(function () { back(section, id, control); });
      }).catch(function (err) {
        notify(err.message);
      }).then(function () { say.removeAttribute('data-sending'); });
    }

    function make(tag, cls, text) {
      var el = document.createElement(tag);
      if (cls) el.className = cls;
      if (text) el.textContent = text;
      return el;
    }

    function quiet(text, attr) {
      var b = make('button', 'quiet-word', text);
      b.type = 'button';
      b.setAttribute(attr, '');
      return b;
    }

    function closeAsk(say) {
      var open = say.querySelector('.lb-editline, .lb-sure');
      if (!open) return;
      var back = open.classList.contains('lb-sure') ? '[data-lb-remove]' : '[data-lb-edit]';
      open.remove();
      unsent();
      say.classList.remove('is-asking');
      var b = say.querySelector(back);
      if (b) b.focus({ preventScroll: true });
    }

    function editLine(say) {
      closeAsk(say);
      var words = say.querySelector('[data-lb-words]');
      var form = make('div', 'lb-editline');
      var input = make('textarea', 'lb-edit-in');
      input.rows = 2;
      input.maxLength = 500;
      input.defaultValue = editableText(wordsOf(say));
      input.setAttribute('aria-label', 'Edit this line');
      form.appendChild(input);
      form.appendChild(quiet('Save', 'data-lb-save'));
      form.appendChild(quiet('Cancel', 'data-lb-cancel'));
      say.classList.add('is-asking');
      words.after(form);
      input.focus();
    }

    function saveLine(say) {
      var text = say.querySelector('.lb-edit-in').value.trim();
      if (text) changeLine(say, { method: 'PUT', body: { text: text } }, 'Your line could not be saved. Try again.');
    }

    function removeLine(say) {
      closeAsk(say);
      var sure = make('div', 'lb-sure');
      sure.setAttribute('role', 'group');
      sure.appendChild(make('span', '', 'Remove this line?'));
      sure.appendChild(quiet('Remove it', 'data-lb-yes'));
      sure.appendChild(quiet('Keep it', 'data-lb-cancel'));
      say.classList.add('is-asking');
      say.appendChild(sure);
      sure.querySelector('[data-lb-cancel]').focus();
    }

    // ---- From the margin into the recap ----

    function recapEditor(section) {
      return section.querySelector('.lb-editor .chronicle-editor');
    }

    function use(button) {
      var say = button.closest('[data-lb-say]');
      var editor = recapEditor(button.closest('section[data-lb-night]'));
      if (button.getAttribute('aria-disabled') === 'true' || !editor || !Chronicle.EditorInsertParagraph) return;
      if (!Chronicle.EditorInsertParagraph(editor, wordsOf(say))) {
        notify('The recap is not ready yet. Try again in a moment.');
        return;
      }
      later();
    }

    // drawUsed says which lines the recap already holds, from its own text, and
    // puts a rule beside a paragraph that is one of them.
    function drawUsed() {
      var section = root.querySelector('section[data-lb-writing]');
      if (!section) return;
      var editor = recapEditor(section);
      var text = editor && editor.querySelector('.ProseMirror');
      var uses = section.querySelectorAll('[data-lb-use]');
      if (!text) return;
      var blocks = [].slice.call(text.children);
      var whole = blocks.map(function (b) { return htmlText(b.outerHTML); }).join(' ');
      var lines = [];
      [].forEach.call(uses, function (button) {
        var words = htmlText(button.closest('[data-lb-say]').querySelector('[data-lb-words]').innerHTML);
        var used = holdsWords(whole, words);
        var label = used ? 'In the recap' : 'Use';
        if (button.textContent !== label) button.textContent = label;
        if (used) {
          button.setAttribute('aria-disabled', 'true');
          lines.push(plainWords(words));
        } else {
          button.removeAttribute('aria-disabled');
        }
      });
      var holder = section.querySelector('.lb-editor');
      var from = holder.getBoundingClientRect().top;
      var rules = blocks.filter(function (b) { return lines.indexOf(plainWords(b.textContent)) >= 0; });
      var drawn = [].slice.call(holder.querySelectorAll(':scope > .lb-usedrule'));
      rules.forEach(function (b, i) {
        var rule = drawn[i] || holder.appendChild(make('span', 'lb-usedrule'));
        var box = b.getBoundingClientRect();
        rule.style.top = (box.top - from) + 'px';
        rule.style.height = box.height + 'px';
      });
      drawn.slice(rules.length).forEach(function (r) { r.remove(); });
    }

    // ---- Folds, who came, a longer note ----

    function foldOf(section, button) {
      return section.querySelector('[id="' + button.getAttribute('aria-controls') + '"]');
    }

    function dur(name, fallback) {
      var v = getComputedStyle(document.documentElement).getPropertyValue(name).trim();
      var n = parseFloat(v);
      return isNaN(n) ? fallback : (/ms$/.test(v) ? n : n * 1000);
    }

    // fold is Fold: the measured height opens, and shuts a little quicker.
    function fold(section, button, on) {
      var box = foldOf(section, button);
      if (!box) return;
      button.setAttribute('aria-expanded', String(on));
      if (box._lbAnim) box._lbAnim.cancel();
      var moves = level() === 'full' && box.animate;
      box.hidden = false;
      if (!moves) {
        box.hidden = !on;
        return;
      }
      var full = box.scrollHeight + 'px';
      var shut = { height: '0px', overflow: 'hidden', marginTop: '0px', opacity: 0 };
      var openAt = { height: full, overflow: 'hidden', opacity: 1 };
      var anim = box.animate(on ? [shut, openAt] : [openAt, shut], {
        duration: on ? dur('--dur-standard', 200) : dur('--dur-micro', 120) + 40,
        easing: getComputedStyle(document.documentElement).getPropertyValue('--ease-out').trim() || 'ease-out'
      });
      box._lbAnim = anim;
      anim.onfinish = function () {
        box._lbAnim = null;
        box.hidden = !on;
      };
    }

    // Only the pressed member is sent, so two people correcting different
    // names both stick.
    function came(button) {
      var list = button.closest('[data-lb-came-list]');
      var section = button.closest('section[data-lb-night]');
      // One press at a time per name, so an older one can't land over a newer.
      if (button.hasAttribute('data-sending')) return;
      var was = button.getAttribute('aria-pressed');
      var there = was !== 'true';
      button.setAttribute('aria-pressed', String(there));
      button.setAttribute('data-sending', '');
      ask(list.getAttribute('data-url'), { method: 'PUT', body: { date: list.getAttribute('data-date'), user: button.getAttribute('data-lb-came'), there: there } },
        'Who came could not be saved. Try again.').then(function () {
        return refresh(section, sentence);
      }).catch(function (err) {
        button.setAttribute('aria-pressed', was);
        notify(err.message);
      }).then(function () { button.removeAttribute('data-sending'); });
    }

    function longer(button) {
      var section = button.closest('section[data-lb-night]');
      button.disabled = true;
      ask(sessionURL(section, '/entry'), { method: 'POST', body: { date: button.getAttribute('data-lb-note') } },
        'The note could not be started. Try again.')
        .then(function (res) { return res.json(); })
        .then(function (data) {
          var to = '/campaigns/' + encodeURIComponent(campaign) + '/journal/' + encodeURIComponent(data.noteId);
          if (Chronicle.go) Chronicle.go(to);
          else location.assign(to);
        })
        .catch(function (err) {
          button.disabled = false;
          notify(err.message);
        });
    }

    // Caught on the way down, ahead of the boosted link's own listener.
    function onPress(e) {
      var el = e.target.closest('a[data-lb-open], a[data-lb-write]');
      if (!el || !root.contains(el) || e.button || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
      e.preventDefault();
      e.stopPropagation();
      show(el.closest('section[data-lb-night]'), el.hasAttribute('data-lb-write'));
    }

    // ---- A hidden page's name in what a player wrote ----

    // reveal asks, naming who will see the page, then saves through the page's
    // own sharing route. The name becomes its link wherever it was marked.
    function reveal(mark) {
      var id = mark.getAttribute('data-lb-known');
      var page = '/campaigns/' + encodeURIComponent(campaign) + '/entities/' + encodeURIComponent(id);
      if (mark.hasAttribute('data-sending')) return;
      Chronicle.askHere(mark, {
        ask: 'Show ' + mark.textContent + ' to your players?',
        detail: mark.closest('[data-lb-margin]').getAttribute('data-lb-sees') + ' Parts marked for the ' + Chronicle.gmTerm() + ' stay hidden.',
        yes: 'Reveal the page',
        keep: 'Not yet',
        danger: false,
        onYes: function () {
          mark.setAttribute('data-sending', '');
          ask(page + '/permissions', { method: 'PUT', body: { visibility: 'default', is_private: false } },
            'The page could not be revealed. It is still hidden.').then(function () {
            [].forEach.call(root.querySelectorAll('[data-lb-known]'), function (m) {
              if (m.getAttribute('data-lb-known') !== id) return;
              var link = make('a', '', m.textContent);
              link.href = page;
              link.setAttribute('data-lb-known', id);
              m.replaceWith(link);
              if (m === mark) link.focus({ preventScroll: true });
            });
          }).catch(function (err) {
            mark.removeAttribute('data-sending');
            notify(err.message);
          });
        }
      });
    }

    function onClick(e) {
      var known = e.target.closest('span[data-lb-known]');
      if (known) return reveal(known);
      var b = e.target.closest('button');
      var section = b && b.closest('section[data-lb-night]');
      if (!section) return;
      var say = b.closest('[data-lb-say]');
      if (b.hasAttribute('data-lb-done')) done(section, b);
      else if (b.hasAttribute('data-lb-use')) use(b);
      else if (b.hasAttribute('data-lb-edit')) editLine(say);
      else if (b.hasAttribute('data-lb-save')) saveLine(say);
      else if (b.hasAttribute('data-lb-remove')) removeLine(say);
      else if (b.hasAttribute('data-lb-cancel')) closeAsk(say);
      else if (b.hasAttribute('data-lb-yes')) changeLine(say, { method: 'DELETE' }, 'Your line could not be removed. Try again.');
      else if (b.hasAttribute('data-lb-aud')) changeLine(say, { method: 'PUT', body: { audience: b.getAttribute('data-lb-aud') } }, 'That could not be changed. Try again.');
      else if (b.hasAttribute('data-lb-came')) came(b);
      else if (b.hasAttribute('data-lb-note')) longer(b);
      else if (b.hasAttribute('data-lb-fold')) fold(section, b, b.getAttribute('aria-expanded') !== 'true');
    }

    function onAnswered(e) {
      var section = e.target.closest('section[data-lb-night]');
      if (section) refresh(section, sentence);
    }

    function onPicture(e) {
      var section = e.target.closest('section[data-lb-night]');
      if (!section) return;
      e.preventDefault();
      refresh(section, picture);
    }

    // A link from elsewhere names a night, in the address (?night=, which the
    // page marks) or as a place on the page. The browser may go there before
    // the stylesheet that lays the page out is in, so it is done again once it is.
    function arrive() {
      var asked = root.querySelector('section[data-lb-asked]');
      var named = nights.filter(function (n) { return '#' + n.id === location.hash; })[0];
      var to = named || asked;
      if (!to) return;
      pressed = nights.indexOf(to);
      var go = function () { to.scrollIntoView({ block: 'start' }); };
      go();
      // The name itself, not its link: a keyboard starts here, and nothing the
      // reader didn't press shows a ring.
      var head = to.querySelector('.lb-h');
      if (head) {
        head.tabIndex = -1;
        head.focus({ preventScroll: true });
      }
      var css = document.querySelector('link[href*="logbook.css"]');
      if (css && !css.sheet) css.addEventListener('load', function () { go(); later(); }, { once: true });
    }

    if (rail) {
      now.addEventListener('click', onNow);
      rail.addEventListener('click', onStop);
    }
    root.addEventListener('click', onPress, true);
    root.addEventListener('click', onClick);
    root.addEventListener('keydown', onKey);
    root.addEventListener('input', unsent);
    root.addEventListener('chronicle:answer-saved', onAnswered);
    root.addEventListener('chronicle:picture-saved', onPicture);
    document.addEventListener('pointerdown', onOutside);
    area.addEventListener('scroll', later, { passive: true });
    BY_HAND.forEach(function (type) { document.addEventListener(type, release, { passive: true }); });
    // A picture that loads, a panel that docks and a turned phone all move the nights.
    var sizes = window.ResizeObserver ? new ResizeObserver(later) : null;
    if (sizes) sizes.observe(root);
    // The recap changes by typing, by Use and by undo alike.
    var typing = window.MutationObserver ? new MutationObserver(function (list) {
      var inText = list.some(function (m) {
        var el = m.target.nodeType === 1 ? m.target : m.target.parentNode;
        return !!(el && el.closest && el.closest('.ProseMirror'));
      });
      if (inText) later();
    }) : null;
    if (typing) typing.observe(root, { childList: true, characterData: true, subtree: true });
    root.classList.add('is-on');
    arrive();
    draw();

    return function () {
      gone = true;
      if (typing) typing.disconnect();
      if (rail) {
        now.removeEventListener('click', onNow);
        rail.removeEventListener('click', onStop);
      }
      root.removeEventListener('click', onPress, true);
      root.removeEventListener('click', onClick);
      root.removeEventListener('keydown', onKey);
      root.removeEventListener('input', unsent);
      unsent();
      root.removeEventListener('chronicle:answer-saved', onAnswered);
      root.removeEventListener('chronicle:picture-saved', onPicture);
      document.removeEventListener('pointerdown', onOutside);
      area.removeEventListener('scroll', later);
      BY_HAND.forEach(function (type) { document.removeEventListener(type, release); });
      if (sizes) sizes.disconnect();
      if (frame) cancelAnimationFrame(frame);
    };
  }

  if (window.Chronicle && window.Chronicle.register) {
    window.Chronicle.register('logbook', {
      init: function (el) { el.__logbook = mount(el); },
      destroy: function (el) { if (el.__logbook) { el.__logbook(); el.__logbook = null; } }
    });
  }
})();
