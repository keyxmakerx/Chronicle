/**
 * page_questions.js: the Open question block.
 *
 * An open question is something the heroes don't understand yet, with true
 * layers under it that tries uncover a few at a time. The Director sees all
 * of it: the layers, the wrong answers a failed try can hand out, the
 * angles, the tries and who believes what. Anyone else sees only the
 * questions marked shown, and for each only what their party has learned
 * (the server sends nothing more), the angles still unused and their own
 * suggestions. Every piece of user text goes in with textContent, never as
 * markup.
 *
 * The block marks the shared block parts (cb-head, cb-section, cb-dm,
 * data-dm-only), so the page look and the style kit draw it;
 * page_questions.css sets out only the layout.
 *
 * The pure helpers at the top are exposed as window.QuestionsHelpers for
 * the node tests.
 */
(function () {
  'use strict';

  // The server's limits, mirrored so the editor can stop short of a refusal.
  var LIM = { name: 160, line: 300, angle: 120, note: 60, skill: 40, skills: 6, layers: 12, wrong: 6, angles: 12, perPage: 10 };

  // ---------- Pure helpers ----------
  function rid() { return 'q_' + Math.random().toString(36).slice(2, 10); }
  function clone(o) { return JSON.parse(JSON.stringify(o)); }
  function str(v, max) { return typeof v === 'string' ? v.slice(0, max) : ''; }
  function arr(v) { return Array.isArray(v) ? v : []; }

  // normalise fills what a short answer lacks, so drawing never meets an
  // undefined list. A player's answer has no layers or wrong answers, and
  // stays that way.
  function normalise(q) {
    q = q && typeof q === 'object' ? q : {};
    var t = q.test && typeof q.test === 'object' ? q.test : {};
    return {
      id: str(q.id, 64), name: str(q.name, LIM.name), shown: !!q.shown, version: q.version || 0,
      test: { characteristic: str(t.characteristic, 64), difficulty: str(t.difficulty, 64), skills: arr(t.skills).map(function (s) { return str(s, LIM.skill); }) },
      layers: arr(q.layers).map(function (l) { return { id: str(l && l.id, 64) || rid(), text: str(l && l.text, LIM.line), revealed: !!(l && l.revealed) }; }),
      wrong: arr(q.wrong).map(function (w) { return { id: str(w && w.id, 64) || rid(), text: str(w && w.text, LIM.line), handed: !!(w && w.handed), hero: str(w && w.hero, 120) }; }),
      angles: arr(q.angles).map(function (a) {
        return { id: str(a && a.id, 64) || rid(), text: str(a && a.text, LIM.angle), note: str(a && a.note, LIM.note),
          used: str(a && a.used, 64), pending: !!(a && a.pending), name: str(a && a.name, 120) };
      }),
      learned: arr(q.learned).map(function (l) {
        return { id: str(l && l.id, 64), text: str(l && l.text, LIM.line), hero: str(l && l.hero, 120), date: str(l && l.date, 120),
          kind: str(l && l.kind, 8), ref: str(l && l.ref, 64), dateLabel: str(l && l.dateLabel, 120) };
      }),
      tries: arr(q.tries).map(function (t2) {
        return { id: str(t2 && t2.id, 64), hero: str(t2 && t2.hero, 120), angle: str(t2 && t2.angle, LIM.angle), total: parseInt(t2 && t2.total, 10) || 0,
          result: str(t2 && t2.result, 24), label: str(t2 && t2.label, 60), reward: !!(t2 && t2.reward), found: arr(t2 && t2.learned).length,
          dateLabel: str(t2 && t2.dateLabel, 120) };
      }),
      more: !!q.more,
      mine: arr(q.mine).map(function (a) { return { id: str(a && a.id, 64), text: str(a && a.text, LIM.angle), note: str(a && a.note, LIM.note) }; }),
      roll: q.roll && typeof q.roll === 'object' ? {
        dice: str(q.roll.dice, 16), characteristic: str(q.roll.characteristic, 60),
        skills: arr(q.roll.skills).map(function (s) { return str(s, LIM.skill); }), skill: parseInt(q.roll.skill, 10) || 0
      } : { dice: '', characteristic: '', skills: [], skill: 0 }
    };
  }

  // starter is a new question's setup: empty lists the Director fills in.
  function starter() {
    return { name: 'New question', shown: false, test: { characteristic: '', difficulty: '', skills: [] }, layers: [], wrong: [], angles: [] };
  }

  // orList joins words with commas and a last "or".
  function orList(list) {
    if (list.length <= 1) return list.join('');
    return list.slice(0, -1).join(', ') + ' or ' + list[list.length - 1];
  }

  function label(list, key) {
    for (var i = 0; i < list.length; i++) if (list[i].key === key) return list[i].label;
    return '';
  }

  // metaLine is the Director's line beside the question: the roll, the
  // difficulty and the skills that add.
  function metaLine(q, rules) {
    rules = rules || {};
    var roll = [rules.dice || '2d10'];
    var stat = label(rules.characteristics || [], q.test.characteristic);
    var out = [stat ? roll[0] + ' + ' + stat : roll[0]];
    var diff = label(rules.difficulties || [], q.test.difficulty);
    if (diff) out.push(diff.toLowerCase());
    if (q.test.skills.length) out.push(orList(q.test.skills) + ' +' + (rules.skill || 0));
    return out.join(' · ');
  }

  // rollWords is the player's line under the angles.
  function rollWords(roll) {
    var s = 'You roll ' + (roll.dice || '2d10') + (roll.characteristic ? ' + ' + roll.characteristic : '') + '.';
    if (roll.skills.length && roll.skill) s += ' Your Director says if ' + orList(roll.skills) + ' adds +' + roll.skill + '.';
    else if (roll.skills.length) s += ' Your Director says if ' + orList(roll.skills) + ' helps.';
    return s;
  }

  // tryLine is one entry of the Director's record of tries.
  function tryLine(t) {
    var what = t.found ? (t.result === 'fail' || t.result === 'fail_cost' ? 'wrong answer' : 'found ' + t.found) : 'nothing learned';
    var tail = what + (t.reward ? ', earned a reward' : '') + (t.result === 'fail_cost' ? ', with a consequence' : '');
    return (t.dateLabel ? t.dateLabel + ' ' : '') + t.hero + ', ' + t.angle.toLowerCase() + ': ' + t.total + ', ' + tail;
  }

  // learnedNote is the line under what was learned: who found it and when.
  function learnedNote(l) {
    var date = l.date || l.dateLabel;
    if (l.hero && date) return l.hero + ', ' + date;
    return l.hero || date || '';
  }

  // move shifts item i of a list by one place, leaving the list alone when
  // it cannot go.
  function move(list, i, by) {
    var j = i + by;
    if (j < 0 || j >= list.length) return list;
    var out = list.slice();
    var t = out[i]; out[i] = out[j]; out[j] = t;
    return out;
  }

  // toSave is the PUT body: the setup only. What play recorded is kept by id
  // on the server; waiting suggestions are left out, since the Director
  // answers them on their own.
  function toSave(q) {
    function lines(list) {
      return list.filter(function (l) { return l.text.trim(); }).map(function (l) { return { id: l.id, text: l.text.trim() }; });
    }
    return {
      name: q.name.trim() || 'Untitled question', shown: q.shown,
      test: { characteristic: q.test.characteristic, difficulty: q.test.difficulty,
        skills: q.test.skills.map(function (s) { return s.trim(); }).filter(Boolean) },
      layers: lines(q.layers), wrong: lines(q.wrong),
      angles: q.angles.filter(function (a) { return !a.pending && a.text.trim(); }).map(function (a) { return { id: a.id, text: a.text.trim(), note: a.note.trim() }; }),
      version: q.version
    };
  }

  window.QuestionsHelpers = {
    LIM: LIM, normalise: normalise, starter: starter, metaLine: metaLine, rollWords: rollWords, tryLine: tryLine,
    learnedNote: learnedNote, move: move, toSave: toSave, orList: orList
  };

  if (typeof Chronicle === 'undefined' || typeof document === 'undefined') return;

  // ---------- DOM ----------
  // h builds an element. text goes in as textContent; on is a map of event
  // handlers attached to this element directly.
  function h(tag, cls, text, attrs, on) {
    var el = document.createElement(tag);
    if (cls) el.className = cls;
    if (text != null && text !== '') el.textContent = text;
    if (attrs) Object.keys(attrs).forEach(function (k) {
      if (attrs[k] === false || attrs[k] == null) return;
      el.setAttribute(k, attrs[k] === true ? '' : attrs[k]);
    });
    if (on) Object.keys(on).forEach(function (k) { el.addEventListener(k, on[k]); });
    return el;
  }
  function append(parent, kids) {
    kids.forEach(function (k) { if (k) parent.appendChild(k); });
    return parent;
  }
  // quiet is the lightest control: a word with no border.
  function quiet(text, onclick, attrs) {
    return h('button', 'pq-quiet', text, Object.assign({ type: 'button' }, attrs || {}), { click: onclick });
  }
  // icon is a monochrome control framed only on hover.
  function icon(fa, text, onclick, attrs) {
    var b = h('button', 'pq-icon', '', Object.assign({ type: 'button', 'aria-label': text, title: text }, attrs || {}), { click: onclick });
    b.appendChild(h('i', 'fa-solid ' + fa, '', { 'aria-hidden': 'true' }));
    return b;
  }
  function glyph(fa, cls) { return h('i', 'fa-solid ' + fa + (cls ? ' ' + cls : ''), '', { 'aria-hidden': 'true' }); }

  function api(S, method, url, body) {
    return Chronicle.apiFetch(url, { method: method, body: body, csrfToken: S.cfg.csrfToken }).then(function (res) {
      return res.text().then(function (txt) {
        var data = null;
        try { data = txt ? JSON.parse(txt) : null; } catch (err) { data = null; }
        if (!res.ok) {
          var e = new Error((data && (data.message || data.error)) || 'Something went wrong. Try again.');
          e.status = res.status;
          throw e;
        }
        return data;
      });
    });
  }
  function base(S) { return '/campaigns/' + encodeURIComponent(S.cfg.campaignId); }
  function qURL(S, id, tail) { return base(S) + '/questions/' + encodeURIComponent(id) + (tail || ''); }

  // ---------- The block ----------
  Chronicle.register('page_questions', {
    init: function (el, cfg) {
      var S = { el: el, cfg: cfg, list: [], heroes: [], rules: null, canEdit: false, editing: null, draft: null,
        busy: {}, msg: {}, said: {}, pick: null, suggesting: null, armed: '', loaded: false };
      el.classList.add('pq');
      el._pq = S;
      load(S);
    },
    destroy: function (el) { el._pq = null; }
  });

  // load fetches the page's questions. A first load that fails leaves the
  // block out; a reload that fails keeps what is on screen.
  function load(S) {
    return api(S, 'GET', base(S) + '/pages/' + encodeURIComponent(S.cfg.entityId) + '/questions').then(function (v) {
      v = v || {};
      S.canEdit = !!v.canEdit;
      S.list = (S.canEdit ? v.questions : v.player || []).map(normalise);
      S.heroes = (v.heroes || []).map(function (x) { return { id: str(x.id, 64), name: str(x.name, 120) }; });
      S.rules = v.rules || null;
      S.loaded = true;
      draw(S);
    }).catch(function () {
      if (!S.loaded) S.el.textContent = '';
    });
  }

  function find(S, id) { return S.list.filter(function (x) { return x.id === id; })[0]; }

  // replace puts one answered question back into the list. A player's
  // answer carries only what a player sees, and so does the list.
  function replace(S, raw) {
    var q = normalise(raw);
    S.list = S.list.map(function (x) { return x.id === q.id ? q : x; });
    return q;
  }

  // act runs one write for a question at a time, carrying the version the
  // last answer returned, so quick presses at the table never trip the
  // server's conflict check. A conflict reloads and says so.
  function act(S, id, method, path, body, done) {
    if (S.busy[id]) return;
    var cur = find(S, id);
    if (!cur) return;
    S.busy[id] = true;
    S.msg[id] = '';
    S.said[id] = false;
    body = body || {};
    body.version = cur.version;
    api(S, method, qURL(S, id, path), body).then(function (res) {
      S.busy[id] = false;
      done(res);
      draw(S);
    }).catch(function (err) {
      S.busy[id] = false;
      if (err.status === 409) {
        S.msg[id] = 'Someone else changed this question. Showing their version.';
        S.pick = null;
        load(S);
        return;
      }
      S.msg[id] = err.message;
      draw(S);
    });
  }

  function draw(S) {
    var el = S.el;
    var keep = document.activeElement && el.contains(document.activeElement) && document.activeElement.getAttribute('data-k');
    el.textContent = '';
    if (!S.list.length && !S.canEdit) return;
    // A question carries its own "Open question" label, so the block adds a
    // heading only while it is empty, and "Add a question" follows the last one.
    var add = S.canEdit && quiet('+ Add a question', function () { create(S); }, { 'data-k': 'add', disabled: S.list.length >= LIM.perPage || S.creating });
    if (S.canEdit && !S.list.length) {
      var title = h('h3', 'cb-head pq-title');
      append(title, [glyph('fa-circle-question'), document.createTextNode(' Open questions')]);
      el.appendChild(title);
      el.appendChild(h('p', 'pq-empty', S.msg._new || 'Something the heroes want to work out, like what a vial of black blood is. They find it layer by layer.'));
    }
    S.list.forEach(function (q) { el.appendChild(S.canEdit ? dmQuestion(S, q) : playerQuestion(S, q)); });
    if (add) {
      var foot = h('div', 'pq-addrow');
      foot.appendChild(add);
      if (S.list.length && S.msg._new) foot.appendChild(h('p', 'pq-err', S.msg._new, { role: 'status' }));
      el.appendChild(foot);
    }
    if (keep) {
      var f = el.querySelector('[data-k="' + keep + '"]');
      if (f) f.focus();
    }
  }

  function questionHead(q, side) {
    var top = h('div', 'pq-top');
    var t = h('h4', 'pq-name');
    append(t, [h('span', 'pq-kind', 'Open question'), document.createTextNode(' '), h('span', 'pq-q', q.name)]);
    append(top, [t, side]);
    return top;
  }

  function heroSelect(S, key, value, onSet) {
    var sel = h('select', 'pq-input pq-sel', '', { 'aria-label': 'Which hero tries', 'data-k': key }, {
      change: function () { onSet(sel.value); }
    });
    S.heroes.forEach(function (x) { sel.appendChild(h('option', '', x.name, { value: x.id, selected: x.id === value })); });
    return sel;
  }

  // tryRow is the confirm under an angle that was picked: who tries, and a
  // button that rolls. Nothing is rolled until it is pressed.
  function tryRow(S, q, angle) {
    var pick = S.pick;
    if (!pick.hero || !S.heroes.some(function (x) { return x.id === pick.hero; })) pick.hero = S.heroes[0].id;
    var row = h('div', 'pq-try', '', { role: 'group', 'aria-label': 'Try ' + angle.text });
    append(row, [
      h('span', 'pq-trying', 'Try “' + angle.text + '” as'),
      S.heroes.length > 1 ? heroSelect(S, 'hero-' + q.id, pick.hero, function (v) { pick.hero = v; }) : h('b', '', S.heroes[0].name),
      h('button', 'pq-btn', 'Roll', { type: 'button', 'data-k': 'roll-' + q.id, disabled: !!S.busy[q.id] }, {
        click: function () {
          act(S, q.id, 'POST', '/try', { hero: pick.hero, angle: angle.id }, function (res) {
            S.pick = null;
            var r = res.rolled || {};
            var parts = (r.dice || []).join(' + ') + (r.stat ? ' + ' + r.stat : '') + (r.skill ? ' + ' + r.skill : '');
            var who = S.heroes.filter(function (x) { return x.id === pick.hero; })[0];
            var name = who ? who.name : 'The hero';
            S.msg[q.id] = typeof r.total === 'number' ?
              name + ' rolled ' + r.total + ' (' + parts + ').' + (res.label ? ' The try ' + res.label + '.' : '') :
              name + ' rolled ' + (r.dice || []).join(' and ') + '.';
            S.said[q.id] = true;
            replace(S, res.question || res.player);
          });
        }
      }),
      quiet('Cancel', function () { S.pick = null; draw(S); }, { 'data-k': 'cancel-' + q.id })
    ]);
    return row;
  }

  function startTry(S, q, angle) {
    var hero = S.heroes[0];
    S.pick = { q: q.id, angle: angle.id, hero: hero && hero.id };
    draw(S);
  }

  // note is the line a try leaves under the question: what was rolled, or why
  // it could not be.
  function note(S, q) {
    var m = S.msg[q.id];
    if (!m) return null;
    return h('p', S.said[q.id] ? 'pq-said' : 'pq-err', m, { role: 'status' });
  }

  // ---------- A player's question ----------
  function playerQuestion(S, q) {
    var sec = h('section', 'pq-sec cb-section', '', { 'data-question': q.id });
    sec.appendChild(questionHead(q, null));
    sec.appendChild(h('p', 'pq-meta', q.learned.length ? 'What your party has worked out so far.' : 'Your party has not worked anything out yet.'));
    var ul = h('ul', 'pq-lines', '', { 'aria-label': 'What your party has learned' });
    q.learned.forEach(function (l) {
      var li = h('li', 'pq-line');
      var body = h('div', 'pq-body');
      append(body, [h('span', 'pq-text', l.text), learnedNote(l) ? h('span', 'pq-meta', learnedNote(l)) : null]);
      append(li, [glyph('fa-feather-pointed', 'pq-mark'), body]);
      ul.appendChild(li);
    });
    if (q.more) {
      var more = h('li', 'pq-line pq-locked');
      append(more, [glyph('fa-lock', 'pq-mark'), h('div', 'pq-body', 'There is more to find.')]);
      ul.appendChild(more);
    }
    sec.appendChild(ul);
    if (!S.heroes.length) {
      sec.appendChild(h('p', 'pq-meta', 'Claim a hero to try new angles.'));
    } else {
      sec.appendChild(playerAngles(S, q));
    }
    q.mine.forEach(function (a) {
      sec.appendChild(h('p', 'pq-meta', 'Waiting for your Director: ' + a.text + (a.note ? ' (' + a.note + ')' : '')));
    });
    if (S.heroes.length) sec.appendChild(h('p', 'pq-meta', rollWords(q.roll)));
    var n = note(S, q);
    if (n) sec.appendChild(n);
    return sec;
  }

  // playerAngles are the unused angles as quiet words, and one more to
  // suggest their own. Picking one asks which hero before anything rolls.
  function playerAngles(S, q) {
    var box = h('div', 'pq-angles');
    var chips = h('div', 'pq-chips');
    chips.appendChild(h('span', 'pq-meta', q.angles.length ? 'Try a new angle:' : 'No angles left to try.'));
    q.angles.forEach(function (a) {
      var chosen = S.pick && S.pick.q === q.id && S.pick.angle === a.id;
      var b = h('button', 'pq-chip' + (chosen ? ' on' : ''), a.text, { type: 'button', 'aria-pressed': chosen ? 'true' : 'false', title: a.note || null, 'data-k': 'chip-' + a.id }, {
        click: function () { if (chosen) { S.pick = null; draw(S); } else startTry(S, q, a); }
      });
      chips.appendChild(b);
    });
    chips.appendChild(h('button', 'pq-chip pq-suggest', 'Suggest your own...', { type: 'button', 'data-k': 'suggest-' + q.id, 'aria-expanded': S.suggesting === q.id ? 'true' : 'false' }, {
      click: function () { S.suggesting = S.suggesting === q.id ? null : q.id; draw(S); }
    }));
    box.appendChild(chips);
    if (S.pick && S.pick.q === q.id) {
      var angle = q.angles.filter(function (a) { return a.id === S.pick.angle; })[0];
      if (angle) box.appendChild(tryRow(S, q, angle));
    }
    if (S.suggesting === q.id) box.appendChild(suggestRow(S, q));
    return box;
  }

  function suggestRow(S, q) {
    var text = h('input', 'pq-input', '', { type: 'text', maxlength: String(LIM.angle), placeholder: 'What would your hero do?', 'aria-label': 'Your own angle', 'data-k': 'sug-text' });
    var row = h('div', 'pq-try', '', { role: 'group', 'aria-label': 'Suggest an angle' });
    append(row, [
      text,
      h('button', 'pq-btn', 'Send', { type: 'button', 'data-k': 'sug-send', disabled: !!S.busy[q.id] }, {
        click: function () {
          if (!text.value.trim()) return;
          act(S, q.id, 'POST', '/suggest', { text: text.value.trim() }, function (res) {
            S.suggesting = null;
            replace(S, res);
            S.msg[q.id] = 'Sent. Your Director will say yes or no.';
            S.said[q.id] = true;
          });
        }
      }),
      quiet('Cancel', function () { S.suggesting = null; draw(S); })
    ]);
    return row;
  }

  // ---------- The Director's question ----------
  // A question players don't see is marked Director-only as a whole; a shown
  // one marks only what players aren't told, so viewing as a player shows
  // exactly what they get.
  function dmQuestion(S, q) {
    var sec = h('section', 'pq-sec cb-section', '', { 'data-question': q.id, 'data-dm-only': !q.shown });
    var side = h('div', 'pq-side');
    append(side, [
      h('span', 'pq-meta pq-roll', metaLine(q, S.rules)),
      q.shown ? null : h('span', 'cb-dm pq-dm', 'Only you see this'),
      icon('fa-pen', 'Change ' + q.name, function () { openEditor(S, q.id); }, { 'data-k': 'edit-' + q.id, 'aria-expanded': S.editing === q.id ? 'true' : 'false' })
    ]);
    sec.appendChild(questionHead(q, side));
    sec.appendChild(h('p', 'pq-meta', 'Players find the layers from the top down. A good roll reveals the next one or two; a failed one hands out your next wrong answer.'));
    var ul = h('ul', 'pq-lines', '', { 'aria-label': 'Layers of ' + q.name });
    if (!q.layers.length) ul.appendChild(h('li', 'pq-meta', 'No layers yet. Open the editor to write what is true, from the surface down.'));
    q.layers.forEach(function (l) {
      var found = q.learned.filter(function (x) { return x.ref === l.id; })[0];
      var li = h('li', 'pq-line', '', { 'data-dm-only': q.shown && !l.revealed });
      var body = h('div', 'pq-body');
      append(body, [h('span', 'pq-text', l.text),
        h('span', 'pq-meta', l.revealed ? 'Found' + (found && learnedNote(found) ? ' by ' + learnedNote(found) : ' by you') : 'Not found yet')]);
      append(li, [glyph(l.revealed ? 'fa-feather-pointed' : 'fa-lock', 'pq-mark'), body,
        quiet(l.revealed ? 'Hide' : 'Reveal', function () {
          act(S, q.id, 'POST', '/reveal', { layer: l.id, revealed: !l.revealed }, function (res) { replace(S, res); });
        }, { 'data-k': 'rv-' + l.id, 'aria-label': (l.revealed ? 'Hide ' : 'Reveal ') + 'this layer', disabled: !!S.busy[q.id] })]);
      ul.appendChild(li);
    });
    sec.appendChild(ul);
    sec.appendChild(wrongBox(S, q));
    var cols = h('div', 'pq-cols');
    append(cols, [anglesCol(S, q), triesCol(S, q)]);
    sec.appendChild(cols);
    if (S.pick && S.pick.q === q.id) {
      var angle = q.angles.filter(function (a) { return a.id === S.pick.angle; })[0];
      if (angle) sec.appendChild(tryRow(S, q, angle));
    }
    var n = note(S, q);
    if (n) sec.appendChild(n);
    var foot = h('div', 'pq-foot');
    var armed = S.armed === 'reset-' + q.id;
    foot.appendChild(quiet(armed ? 'Start over? Press again' : 'Start over', function () {
      if (!armed) { S.armed = 'reset-' + q.id; draw(S); return; }
      S.armed = '';
      act(S, q.id, 'POST', '/reset', {}, function (res) { replace(S, res); });
    }, { 'data-k': 'reset-' + q.id, disabled: !(q.tries.length || q.learned.length) }));
    sec.appendChild(foot);
    if (S.editing === q.id) sec.appendChild(editor(S));
    return sec;
  }

  // wrongBox is the dashed panel of wrong answers: what a failed try hands
  // out, and who believes the ones already given.
  function wrongBox(S, q) {
    var box = h('div', 'pq-wrong', '', { 'data-dm-only': true });
    q.wrong.forEach(function (w) {
      var row = h('div', 'pq-wrow');
      append(row, [h('span', 'pq-tag', 'wrong answer'), h('span', 'pq-text', '“' + w.text + '”'),
        h('span', 'pq-meta', w.handed ? (w.hero || 'The party') + ' believes it' : 'Not handed out yet')]);
      if (w.handed) row.appendChild(h('span', 'pq-meta pq-true', 'Reads as true on the player’s page.'));
      box.appendChild(row);
    });
    box.appendChild(h('p', 'pq-meta', q.wrong.length ? 'A failed try hands out the next one. Players can’t tell it from a true layer.' : 'A failed try hands out one of your wrong answers. Add some in the editor.'));
    box.appendChild(quiet('+ Wrong answer', function () { openEditor(S, q.id, 'wrong'); }, { 'data-k': 'addw-' + q.id, disabled: q.wrong.length >= LIM.wrong }));
    return box;
  }

  function anglesCol(S, q) {
    var col = h('div', 'pq-col');
    col.appendChild(h('h5', 'pq-sub', 'New angles'));
    col.appendChild(h('p', 'pq-meta', 'Each try needs one. That’s the book’s “try again when something changes”.'));
    var ul = h('ul', 'pq-angles-l');
    q.angles.forEach(function (a) {
      var li = h('li', 'pq-angle' + (a.used ? ' used' : ''), '', { 'data-dm-only': a.pending });
      var text = h('span', 'pq-atext', a.text);
      append(li, [glyph(a.used ? 'fa-check' : 'fa-circle', 'pq-mark'), text, a.note ? h('span', 'pq-meta', a.note) : null]);
      if (a.pending) {
        li.appendChild(h('span', 'pq-meta', (a.name || 'A player') + ' suggests this'));
        li.appendChild(quiet('Yes', function () {
          act(S, q.id, 'POST', '/suggestion', { angle: a.id, accept: true }, function (res) { replace(S, res); });
        }, { 'data-k': 'yes-' + a.id }));
        li.appendChild(quiet('No', function () {
          act(S, q.id, 'POST', '/suggestion', { angle: a.id, accept: false }, function (res) { replace(S, res); });
        }, { 'data-k': 'no-' + a.id }));
      } else if (!a.used && S.heroes.length) {
        li.appendChild(quiet('Try', function () { startTry(S, q, a); }, { 'data-k': 'try-' + a.id, 'aria-label': 'Try ' + a.text }));
      }
      ul.appendChild(li);
    });
    col.appendChild(ul);
    if (!q.angles.length) col.appendChild(h('p', 'pq-meta', 'No angles yet.'));
    col.appendChild(quiet('+ Angle', function () { openEditor(S, q.id, 'angle'); }, { 'data-k': 'adda-' + q.id, disabled: q.angles.length >= LIM.angles }));
    return col;
  }

  function triesCol(S, q) {
    var col = h('div', 'pq-col');
    col.appendChild(h('h5', 'pq-sub', 'Tries'));
    if (!q.tries.length) col.appendChild(h('p', 'pq-meta', 'No tries yet.'));
    q.tries.forEach(function (t) { col.appendChild(h('p', 'pq-tryline', tryLine(t))); });
    col.appendChild(h('p', 'pq-meta', 'Players can suggest their own angle. It waits for your yes.'));
    return col;
  }

  // ---------- Making and changing a question ----------
  function create(S) {
    if (S.creating) return;
    S.creating = true;
    S.msg._new = '';
    draw(S);
    api(S, 'POST', base(S) + '/pages/' + encodeURIComponent(S.cfg.entityId) + '/questions', starter()).then(function (q) {
      S.creating = false;
      q = normalise(q);
      S.list.push(q);
      openEditor(S, q.id, '', true);
    }).catch(function (err) {
      S.creating = false;
      S.msg._new = err.message;
      draw(S);
    });
  }

  // openEditor opens the editor under a question; focus names a list to
  // start a new row in, when the Director came from "+ Angle" or the like.
  function openEditor(S, id, focus, fresh) {
    if (S.editing === id && !focus) { closeEditor(S, id); return; }
    var q = find(S, id);
    if (!q) return;
    if (S.editing !== id) {
      S.editing = id; S.draft = clone(q); S.armed = '';
      // Waiting suggestions are answered on the question, not edited here.
      S.draft.angles = S.draft.angles.filter(function (a) { return !a.pending; });
    }
    if (focus === 'wrong') S.draft.wrong.push({ id: rid(), text: '', handed: false });
    if (focus === 'angle') S.draft.angles.push({ id: rid(), text: '', note: '', used: '', pending: false });
    draw(S);
    var target = focus === 'wrong' ? S.draft.wrong[S.draft.wrong.length - 1] : focus === 'angle' ? S.draft.angles[S.draft.angles.length - 1] : null;
    var f = S.el.querySelector(target ? '[data-k="ed-t-' + target.id + '"]' : '[data-k="ed-name"]');
    if (f) { f.focus(); if (fresh && f.select) f.select(); }
  }

  function closeEditor(S, id) {
    S.editing = null; S.draft = null; S.armed = '';
    draw(S);
    var b = S.el.querySelector('[data-k="edit-' + id + '"]');
    if (b) b.focus();
  }

  function saveEditor(S) {
    var d = S.draft, id = S.editing;
    if (!d || S.busy[id]) return;
    var cur = find(S, id);
    if (!cur) return;
    var body = toSave(d);
    body.version = cur.version;
    S.busy[id] = true;
    api(S, 'PUT', qURL(S, id), body).then(function (q) {
      S.busy[id] = false; S.msg[id] = '';
      replace(S, q);
      closeEditor(S, id);
    }).catch(function (err) {
      S.busy[id] = false;
      S.msg[id] = err.status === 409 ? 'Someone else changed this question. Open it again to see their version.' : err.message;
      if (err.status === 409) { S.editing = null; S.draft = null; load(S); return; }
      draw(S);
    });
  }

  function removeQuestion(S, id) {
    if (S.busy[id]) return;
    S.busy[id] = true;
    api(S, 'DELETE', qURL(S, id)).then(function () {
      S.busy[id] = false;
      S.list = S.list.filter(function (x) { return x.id !== id; });
      S.editing = null; S.draft = null; S.armed = '';
      draw(S);
      var add = S.el.querySelector('[data-k="add"]');
      if (add) add.focus();
    }).catch(function (err) {
      S.busy[id] = false; S.msg[id] = err.message; draw(S);
    });
  }

  function field(text, control, hint) {
    var f = h('label', 'pq-field');
    append(f, [h('span', 'pq-flab', text), control, hint ? h('span', 'pq-meta', hint) : null]);
    return f;
  }

  function textBox(key, value, max, label, onSet, placeholder) {
    var t = h('input', 'pq-input', '', { type: 'text', maxlength: String(max), 'aria-label': label, placeholder: placeholder || null, 'data-k': key }, {
      input: function () { onSet(t.value); }
    });
    t.value = value;
    return t;
  }

  // shift moves a row of the draft in place, one place up or down.
  function shift(items, i, by) {
    var next = move(items, i, by);
    for (var k = 0; k < next.length; k++) items[k] = next[k];
  }

  // listEditor is one editable list: rename, reorder, remove with a confirm,
  // and add. Nothing is sent until Save.
  function listEditor(S, title, hint, items, max, noun, makeRow, blank) {
    var wrap = h('div', 'pq-elist');
    append(wrap, [h('p', 'pq-flab', title), hint ? h('p', 'pq-meta', hint) : null]);
    var rows = h('div', 'pq-erows', '', { role: 'list', 'aria-label': title });
    items.forEach(function (it, i) {
      var row = h('div', 'pq-erow', '', { role: 'listitem' });
      var key = 'ed-x-' + it.id;
      var armed = S.armed === key;
      append(row, makeRow(it, i));
      append(row, [
        icon('fa-arrow-up', 'Move ' + noun + ' ' + (i + 1) + ' up', function () { shift(items, i, -1); draw(S); }, { disabled: i === 0, 'data-k': 'ed-u-' + it.id }),
        icon('fa-arrow-down', 'Move ' + noun + ' ' + (i + 1) + ' down', function () { shift(items, i, 1); draw(S); }, { disabled: i === items.length - 1, 'data-k': 'ed-d-' + it.id }),
        armed ? quiet('Remove?', function () { S.armed = ''; items.splice(i, 1); draw(S); }, { 'data-k': key, 'aria-label': 'Confirm removing ' + noun + ' ' + (i + 1) })
          : icon('fa-xmark', 'Remove ' + noun + ' ' + (i + 1), function () { S.armed = key; draw(S); }, { 'data-k': key })
      ]);
      if (armed) row.classList.add('armed');
      rows.appendChild(row);
    });
    wrap.appendChild(rows);
    wrap.appendChild(quiet('Add ' + (noun === 'angle' ? 'an ' : 'a ') + noun, function () {
      var n = blank(); items.push(n); draw(S);
      var f = S.el.querySelector('[data-k="ed-t-' + n.id + '"]');
      if (f) f.focus();
    }, { disabled: items.length >= max, 'data-k': 'ed-add-' + noun.replace(/ /g, '-') }));
    return wrap;
  }

  // editor hangs under the question it changes. Nothing is sent until Save,
  // so a half-typed layer never reaches the table.
  function editor(S) {
    var d = S.draft, id = S.editing;
    var rules = S.rules || { characteristics: [], difficulties: [], skill: 0, dice: '2d10' };
    var box = h('div', 'pq-editor', '', { role: 'group', 'aria-label': 'Change ' + (d.name || 'this question') });
    var name = textBox('ed-name', d.name, LIM.name, 'Question', function (v) { S.draft.name = v; });

    var stat = h('select', 'pq-input pq-sel', '', { 'data-k': 'ed-stat' }, { change: function () { S.draft.test.characteristic = stat.value; } });
    stat.appendChild(h('option', '', 'None', { value: '' }));
    rules.characteristics.forEach(function (c) { stat.appendChild(h('option', '', c.label, { value: c.key, selected: c.key === d.test.characteristic })); });
    var testRow = h('div', 'pq-ends');
    testRow.appendChild(field('Roll ' + (rules.dice || '2d10') + ' plus', stat));
    if (rules.difficulties.length) {
      var diff = h('select', 'pq-input pq-sel', '', { 'data-k': 'ed-diff' }, { change: function () { S.draft.test.difficulty = diff.value; } });
      diff.appendChild(h('option', '', 'Not set', { value: '' }));
      rules.difficulties.forEach(function (c) { diff.appendChild(h('option', '', c.label, { value: c.key, selected: c.key === d.test.difficulty })); });
      testRow.appendChild(field('Difficulty', diff));
    }
    var skills = textBox('ed-skills', d.test.skills.join(', '), LIM.skills * (LIM.skill + 2), 'Skills that add', function (v) {
      S.draft.test.skills = v.split(',').map(function (x) { return x.trim(); }).filter(Boolean).slice(0, LIM.skills);
    }, 'Magic, Alchemy');
    testRow.appendChild(field('Skills that add' + (rules.skill ? ' +' + rules.skill : ''), skills, 'Separate with commas'));

    var shown = h('input', '', '', { type: 'checkbox', 'data-k': 'ed-shown' }, { change: function () { S.draft.shown = shown.checked; } });
    shown.checked = d.shown;
    var shownBox = h('label', 'pq-check');
    append(shownBox, [shown, h('span', '', 'Players see it')]);

    var line = function (it) {
      return [textBox('ed-t-' + it.id, it.text, LIM.line, 'Text', function (v) { it.text = v; })];
    };
    var angleRow = function (it) {
      return [textBox('ed-t-' + it.id, it.text, LIM.angle, 'Angle', function (v) { it.text = v; }, 'Heat a drop over the campfire'),
        textBox('ed-n-' + it.id, it.note, LIM.note, 'Note for this angle', function (v) { it.note = v; }, 'edge, in town')];
    };
    var acts = h('div', 'pq-eacts');
    var del = quiet(S.armed === 'del-' + id ? 'Delete for good?' : 'Delete', function () {
      if (S.armed === 'del-' + id) { removeQuestion(S, id); return; }
      S.armed = 'del-' + id; draw(S);
    }, { 'data-k': 'ed-del' });
    del.classList.add('pq-danger');
    append(acts, [
      h('button', 'pq-btn', 'Save', { type: 'button', 'data-k': 'ed-save', disabled: !!S.busy[id] }, { click: function () { saveEditor(S); } }),
      quiet('Cancel', function () { closeEditor(S, id); }, { 'data-k': 'ed-cancel' }),
      del
    ]);
    var msg = S.msg[id] ? h('p', 'pq-err', S.msg[id], { role: 'status' }) : null;

    append(box, [
      field('Question', name), testRow,
      listEditor(S, 'Layers', 'True facts, from the surface down to the deepest. Players find them in this order.', d.layers, LIM.layers, 'layer', line,
        function () { return { id: rid(), text: '', revealed: false }; }),
      listEditor(S, 'Wrong answers', 'Handed out in this order when a try fails. To the player it reads as true.', d.wrong, LIM.wrong, 'wrong answer', line,
        function () { return { id: rid(), text: '', handed: false }; }),
      listEditor(S, 'Angles', 'Ways to try. Each one can be used once. The note is for you and players, like \u201cedge, in town\u201d.', d.angles, LIM.angles, 'angle', angleRow,
        function () { return { id: rid(), text: '', note: '', used: '', pending: false }; }),
      shownBox, msg, acts
    ]);
    box.addEventListener('keydown', function (ev) {
      if (ev.key === 'Escape') { ev.stopPropagation(); closeEditor(S, id); }
    });
    return box;
  }
})();
