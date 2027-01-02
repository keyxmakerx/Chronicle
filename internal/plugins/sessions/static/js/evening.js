/**
 * The evening
 *
 * How a Director ends a game night from its page (logbookEvening in
 * logbook.templ): what happened that evening in order of time, a question on
 * anything Chronicle doesn't know the end of, where the party stopped, and the
 * button that ends the night. Chronicle keeps all of it; this draws what the
 * server sent and decides nothing about who may see it. Foundry's own panel
 * (scripts/screen-night.mjs in the module) is the same evening, so either can
 * end it and the other shows that.
 *
 * The moments stand one under another, and lie across when there is room. It
 * reads the evening the first time it has a width, so a folded one costs
 * nothing. Text reaches the page only through textContent.
 */
(function () {
  'use strict';

  var WIDE = 560;
  var ROOMY = 900;
  var GAP = 8;
  var SAVE_MS = 600;

  // ---- Pure helpers (unit-tested in test/js/evening.test.mjs) ----

  /** asks: whether a moment has a question on how it ended. */
  function asks(m) { return !!(m && m.choices && m.choices.length); }
  function unanswered(m) { return asks(m) && !m.answer; }

  /** askedNow: the moment to ask about; the chosen one, else the first without an answer. */
  function askedNow(moments, chosen) {
    var list = moments.filter(asks);
    var at = list.filter(function (m) { return m.key === chosen; })[0] || list.filter(unanswered)[0];
    return at ? at.key : '';
  }

  /** askedNext: after an answer, the next without one, or the same when none is left. */
  function askedNext(moments, key) {
    var next = moments.filter(function (m) { return unanswered(m) && m.key !== key; })[0];
    return next ? next.key : key;
  }

  /**
   * layAcross: where each moment stands on a line lying across `width`, by its
   * time, above and below in turn, moved apart only as far as the words need.
   * null when they don't fit, and the line stands up instead.
   */
  function layAcross(moments, width) {
    if (!(width >= WIDE) || !moments.length) return null;
    var size = width >= ROOMY ? 160 : 118;
    var step = size + GAP;
    var min = size / 2;
    var max = width - size / 2;
    var first = Date.parse(moments[0].at);
    var span = Date.parse(moments[moments.length - 1].at) - first;
    var x = moments.map(function (m, i) {
      return min + (max - min) * (span > 0 ? (Date.parse(m.at) - first) / span : (i + 0.5) / moments.length);
    });
    for (var side = 0; side < 2; side++) {
      var lane = [];
      for (var i = side; i < moments.length; i += 2) lane.push(i);
      if (min + (lane.length - 1) * step > max) return null;
      for (var n = 0; n < lane.length; n++) x[lane[n]] = Math.max(x[lane[n]], n ? x[lane[n - 1]] + step : min);
      for (n = lane.length - 1; n >= 0; n--) x[lane[n]] = Math.min(x[lane[n]], n === lane.length - 1 ? max : x[lane[n + 1]] - step);
    }
    return { size: size, places: x.map(function (v, k) { return { x: Math.round(v), down: k % 2 === 1 }; }) };
  }

  function clock(iso) {
    return new Date(iso).toLocaleTimeString(document.documentElement.lang || undefined, { hour: 'numeric', minute: '2-digit' });
  }

  function nameOf(m) {
    if (m.kind !== 'lines') return m.name;
    return m.count === 1 ? 'A line from a player' : m.count + ' lines from players';
  }

  function question(m) { return m.kind === 'fight' ? 'How did “' + m.name + '” end?' : 'How did “' + m.name + '” go?'; }

  // ---- Drawing ----

  function el(tag, cls, text) {
    var e = document.createElement(tag);
    if (cls) e.className = cls;
    if (text) e.textContent = text;
    return e;
  }

  /** word: a quiet word. `data` names what it does, which also finds it again after a redraw. */
  function word(text, data, cls) {
    var b = el('button', 'quiet-word' + (cls ? ' ' + cls : ''), text);
    b.type = 'button';
    Object.keys(data).forEach(function (k) { b.dataset[k] = data[k]; });
    return b;
  }

  function outWord(m) { return word(m.leftOut ? 'Put it back in the recap' : 'Leave it out of the recap', { out: m.key }, 'evn-o'); }

  /** ask: the question and its answers. `under` is when it stands right under the moment's own name. */
  function ask(m, under) {
    var box = el('div', 'evn-ask');
    box.setAttribute('role', 'group');
    box.setAttribute('aria-label', question(m));
    box.appendChild(el('span', '', under ? (m.kind === 'fight' ? 'How did it end?' : 'How did it go?') : question(m)));
    var ws = el('div', 'evn-ws');
    m.choices.forEach(function (c, i) {
      var b = word(c, { answer: String(i), key: m.key }, 'evn-c');
      b.setAttribute('aria-pressed', String(m.answer === c));
      ws.appendChild(b);
    });
    box.appendChild(ws);
    return box;
  }

  function moment(m, chosen, at) {
    var q = asks(m);
    var open = unanswered(m);
    var li = el('li', ['evn-m', q && 'is-q', open && 'is-open', m.key === chosen && 'is-on', m.leftOut && 'is-out', at && at.down && 'is-down'].filter(Boolean).join(' '));
    if (at) li.style.left = at.x + 'px';
    var b = el('button', 'evn-b');
    b.type = 'button';
    if (q) {
      b.dataset.pick = m.key;
      b.setAttribute('aria-expanded', String(m.key === chosen));
      // Lying across, a long name is cut after two lines.
      if (at) b.title = nameOf(m);
    } else {
      b.dataset.out = m.key;
      b.setAttribute('aria-pressed', String(!m.leftOut));
      b.title = m.leftOut ? 'Put it back in the recap' : 'Leave it out of the recap';
    }
    b.appendChild(el('i'));
    var time = el('time', '', clock(m.at));
    time.dateTime = m.at;
    b.appendChild(time);
    var words = el('span');
    words.appendChild(el('b', '', nameOf(m)));
    var sub = [q ? m.answer || 'How did it go?' : '', m.leftOut ? 'Left out' : ''].filter(Boolean).join(', ');
    if (sub) words.appendChild(el('em', '', sub));
    b.appendChild(words);
    li.appendChild(b);
    if (!at && q && m.key === chosen) {
      li.appendChild(ask(m, true));
      li.appendChild(outWord(m));
    }
    return li;
  }

  function field(key, name, hint, max, value) {
    var label = el('label');
    label.appendChild(el('span', '', name));
    var input = el('input');
    input.type = 'text';
    input.maxLength = max;
    input.placeholder = hint;
    input.value = value;
    input.dataset.field = key;
    label.appendChild(input);
    return label;
  }

  function mount(root) {
    var url = root.dataset.url;
    var date = root.dataset.date;
    var ev = null;
    var failed = false;
    var loading = false;
    var gone = false;
    var ending = false;
    var chosen = '';
    var width = 0;
    /** What is being typed, until Chronicle has it. */
    var typed = {};
    var timer = null;
    var queue = Promise.resolve();
    var box = el('div', 'evn');
    var say = el('span', 'sr-only');
    say.setAttribute('role', 'status');
    root.replaceChildren(box, say);

    function call(rest, method, body) {
      var opts = { method: method };
      var to = url + rest;
      if (method === 'GET') to += '?date=' + encodeURIComponent(date);
      else opts.body = Object.assign({ date: date }, body);
      return Chronicle.apiFetch(to, opts).then(function (res) {
        return res.json().catch(function () { return {}; }).then(function (got) {
          if (!res.ok) throw new Error(got.message || 'That could not be saved. Try again.');
          return got.evening;
        });
      });
    }

    function load() {
      if (loading) return Promise.resolve();
      loading = true;
      failed = false;
      return call('', 'GET').then(function (got) { ev = got; }, function () { failed = true; }).then(function () {
        loading = false;
        draw();
      });
    }

    /** change runs one thing at a time, and shows what came back. */
    function change(work) {
      queue = queue.then(function () { return gone ? null : work(); }).then(draw, function (err) {
        Chronicle.notify(err.message, 'error');
        return load();
      });
      return queue;
    }

    function saveTyped() {
      clearTimeout(timer);
      timer = null;
      var sent = Object.assign({}, typed);
      if (!Object.keys(sent).length) return Promise.resolve();
      return call('', 'PUT', sent).then(function (got) {
        Object.keys(sent).forEach(function (k) { if (typed[k] === sent[k]) delete typed[k]; });
        ev = got;
      });
    }

    function valueOf(key) { return key in typed ? typed[key] : ev[key] || ''; }

    function drawEnded() {
      box.appendChild(el('p', 'evn-h', 'Night ' + ev.number + ' is played'));
      box.appendChild(el('p', 'evn-mut', 'The evening is kept as it was. Anything left open can still be answered.'));
    }

    function drawEvening() {
      var ms = ev.moments;
      var across = layAcross(ms, width);
      chosen = chosen === 'none' ? chosen : askedNow(ms, chosen);
      var now = ms.filter(function (m) { return m.key === chosen; })[0];
      if (ev.endedAt) drawEnded();
      else box.appendChild(el('p', 'evn-h', 'Night ' + ev.number));
      var facts = [];
      if (ms.length) facts.push((ms.length > 1 ? clock(ms[0].at) + ' to ' + clock(ms[ms.length - 1].to || ms[ms.length - 1].at) : 'From ' + clock(ms[0].at)));
      if (ev.rolls) facts.push(ev.rolls === 1 ? '1 roll' : ev.rolls + ' rolls');
      if (ms.some(function (m) { return !asks(m); })) facts.push('press a moment to leave it out of the recap');
      if (facts.length) box.appendChild(el('p', 'evn-mut', facts.join(', ')));
      if (ms.length) {
        var line = el('ol', 'evn-line');
        if (across) line.style.setProperty('--w', across.size + 'px');
        ms.forEach(function (m, i) { line.appendChild(moment(m, chosen, across && across.places[i])); });
        box.appendChild(line);
      } else {
        box.appendChild(el('p', 'evn-mut evn-none', 'No fights, tests or players’ lines that evening.'));
      }
      box.classList.toggle('is-wide', !!across);
      box.classList.toggle('is-broad', width >= WIDE);
      if (across && ms.some(asks)) {
        var under = el('div', 'evn-under');
        if (now) {
          under.appendChild(ask(now));
          under.appendChild(outWord(now));
        }
        box.appendChild(under);
      }
      var f = el('div', 'evn-f');
      f.appendChild(field('where', 'The party is at', 'Where everyone stopped', 100, valueOf('where')));
      f.appendChild(field('forNextTime', 'For next time', 'One line to open the next game with', 240, valueOf('forNextTime')));
      box.appendChild(f);
      var go = el('div', 'evn-go');
      if (ev.endedAt) {
        go.appendChild(word('Keep playing after all', { act: 'keep' }));
      } else {
        var end = el('button', 'btn-primary', 'End the night');
        end.type = 'button';
        end.dataset.act = 'end';
        go.appendChild(end);
        var left = ms.filter(unanswered).length;
        if (left) go.appendChild(el('span', 'evn-mut', left + ' left open, that’s fine'));
        else if (ms.some(asks)) go.appendChild(el('span', 'evn-mut', 'Everything answered'));
      }
      box.appendChild(go);
    }

    /** where: how to find a control again once the evening is redrawn. */
    function where(e) {
      var d = e && e.dataset;
      if (!d) return '';
      var out = '';
      ['field', 'act', 'pick', 'out', 'answer', 'key'].forEach(function (k) { if (k in d) out += '[data-' + k + '="' + CSS.escape(d[k]) + '"]'; });
      return out;
    }

    function draw() {
      if (gone) return;
      var had = box.contains(document.activeElement) ? document.activeElement : null;
      var back = where(had);
      var sel = had && had.dataset.field ? [had.selectionStart, had.selectionEnd] : null;
      box.replaceChildren();
      if (ev) drawEvening();
      else if (failed) {
        box.appendChild(el('p', 'evn-mut', 'The evening could not be read.'));
        box.appendChild(word('Try again', { act: 'again' }));
      } else box.appendChild(el('p', 'evn-mut', 'Looking up the evening…'));
      if (!back) return;
      // An answer that moved on to the next question goes to its first choice.
      var to = box.querySelector(back) || ('act' in had.dataset && box.querySelector('[data-act]')) || box.querySelector('.evn-ask [data-answer]') || box.querySelector('[data-act]');
      if (!to) return;
      to.focus({ preventScroll: true });
      if (sel && to.setSelectionRange) to.setSelectionRange(sel[0], sel[1]);
    }

    function leaveOut(key) {
      return change(function () {
        var keys = ev.moments.filter(function (m) { return m.leftOut; }).map(function (m) { return m.key; });
        var at = keys.indexOf(key);
        if (at < 0) keys.push(key);
        else keys.splice(at, 1);
        return call('', 'PUT', { leftOut: keys }).then(function (got) { ev = got; });
      });
    }

    function answer(key, i) {
      return change(function () {
        var m = ev.moments.filter(function (x) { return x.key === key; })[0];
        var pick = m && m.choices[i];
        if (!pick) return null;
        var clearing = m.answer === pick;
        return call('/answer', 'POST', { key: key, answer: clearing ? '' : pick }).then(function (got) {
          ev = got;
          if (!clearing) chosen = askedNext(ev.moments, key);
        });
      });
    }

    function finish(rest, words) {
      return change(function () {
        return saveTyped().then(function () { return call(rest, 'POST', {}); }).then(function (got) {
          ev = got;
          say.textContent = words(got);
        });
      });
    }

    function onClick(e) {
      var b = e.target.closest('button');
      if (!b || !ev && b.dataset.act !== 'again') return;
      var d = b.dataset;
      if (d.pick) {
        chosen = chosen === d.pick ? 'none' : d.pick;
        draw();
      } else if (d.out) leaveOut(d.out);
      else if (d.answer) answer(d.key, Number(d.answer));
      else if (d.act === 'again') load();
      else if (d.act === 'end') {
        // Not disabled: that would drop the keyboard's place on it.
        if (ending) return;
        ending = true;
        b.setAttribute('aria-disabled', 'true');
        finish('/end', function (got) { return 'Night ' + got.number + ' is played'; }).then(function () { ending = false; });
      } else if (d.act === 'keep') finish('/keep-playing', function (got) { return 'Night ' + got.number + ' is open again'; });
    }

    function onInput(e) {
      var key = e.target.dataset.field;
      if (!key) return;
      typed[key] = e.target.value;
      clearTimeout(timer);
      timer = setTimeout(function () {
        queue = queue.then(saveTyped).catch(function () { Chronicle.notify('That line is not saved yet. It is still here.', 'error'); });
      }, SAVE_MS);
    }

    var size = new ResizeObserver(function (list) {
      var was = width;
      width = Math.round(list[0].contentRect.width);
      if (!width) return;
      if (!ev && !failed) { if (!loading) { draw(); load(); } } else if (was !== width && Math.max(was, width) >= WIDE) draw();
    });
    box.addEventListener('click', onClick);
    box.addEventListener('input', onInput);
    size.observe(root);

    return function () {
      gone = true;
      size.disconnect();
      box.removeEventListener('click', onClick);
      box.removeEventListener('input', onInput);
      if (timer) saveTyped().catch(function () { Chronicle.notify('The line for next time was not saved', 'error'); });
    };
  }

  if (typeof window !== 'undefined' && window.Chronicle && Chronicle.register) {
    Chronicle.register('evening', {
      init: function (root) { root._evening = mount(root); },
      destroy: function (root) { if (root._evening) root._evening(); root._evening = null; }
    });
  }
  if (typeof module !== 'undefined' && module.exports) {
    module.exports = { asks: asks, askedNow: askedNow, askedNext: askedNext, layAcross: layAcross, nameOf: nameOf };
  }
})();
