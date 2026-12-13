/**
 * crafting_study.js -- how a study is set up (window.CraftingStudy)
 *
 * The Director's Spoils tab, the Drops panel on a page and the "Study
 * something a hero carries" fold all set up a study the same way: how hard it
 * is (when the game system has difficulties), the skills that add to the
 * roll, a line for each result, and who may try again after a miss. The
 * server judges every roll with the system's own table; this file only draws
 * the fields, keeps a line's study fields inside the server's limits and says
 * the study's summary in words. Fields are drawn from the server's `test`
 * (its difficulties, the results each comes to, the skill bonus and the
 * skills the sheets list), so nothing here knows a game system.
 */
window.CraftingStudy = (function () {
  'use strict';
  // The server's caps (spoils.go maxSaysLen, maxStudySkills, maxSkillLen).
  var MAX_SAYS = 500, MAX_SKILLS = 8, MAX_SKILL = 40;
  var FAILS = {fail: true, fail_cost: true};
  var seq = 0;

  function esc(s) { return String(s == null ? '' : s).replace(/[&<>"']/g, function (c) { return {'&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;'}[c]; }); }

  /* The stylesheet, once per page: entity pages don't link the crafting
     styles. */
  function styles() {
    if (typeof document === 'undefined' || document.querySelector('link[data-cst-css]')) return;
    var l = document.createElement('link');
    l.rel = 'stylesheet';
    l.href = '/static/plugins/crafting/css/study_tests.css';
    l.setAttribute('data-cst-css', '');
    document.head.appendChild(l);
  }

  /* ---------- What the system offers ---------- */

  function difficulties(test) { return (test && test.difficulties) || []; }
  function difficulty(test, key) {
    var all = difficulties(test);
    for (var i = 0; i < all.length; i++) if (all[i].key === key) return all[i];
    return null;
  }
  /* The results a line's study can come to: its difficulty's, or the plain
     tiers when it sets none. */
  function rows(test, key) {
    var d = difficulty(test, key);
    return d ? d.results : ((test && test.plain) || []);
  }
  /* A study line has set up anything beyond the original test. */
  function isSetUp(l) {
    return !!(l.difficulty || (l.skills && l.skills.length) || l.retry || (l.says && Object.keys(l.says).length));
  }

  /* ---------- Changing a line ---------- */

  /* Picks a difficulty; a line for a result it never comes to goes. */
  function setDifficulty(l, key, test) {
    if (key) l.difficulty = key; else delete l.difficulty;
    if (!l.says) return;
    var keep = {};
    rows(test, l.difficulty).forEach(function (r) { if (l.says[r.key]) keep[r.key] = l.says[r.key]; });
    if (Object.keys(keep).length) l.says = keep; else delete l.says;
  }
  /* Adds a skill by name: trimmed, once whatever its case, within the caps.
     Says whether it went in. */
  function addSkill(l, name) {
    name = String(name || '').replace(/\s+/g, ' ').trim().slice(0, MAX_SKILL);
    if (!name) return false;
    var have = l.skills || [];
    if (have.length >= MAX_SKILLS || have.some(function (k) { return k.toLowerCase() === name.toLowerCase(); })) return false;
    l.skills = have.concat([name]);
    return true;
  }
  function removeSkill(l, i) {
    if (!l.skills || !l.skills[i]) return;
    l.skills = l.skills.filter(function (_, j) { return j !== i; });
    if (!l.skills.length) delete l.skills;
  }
  /* What a result tells them; an empty line is no line. */
  function setSays(l, key, text) {
    text = String(text || '').slice(0, MAX_SAYS);
    if (!text.trim()) {
      if (l.says) { delete l.says[key]; if (!Object.keys(l.says).length) delete l.says; }
      return;
    }
    l.says = l.says || {};
    l.says[key] = text;
  }
  function setRetry(l, v) { if (v === 'say') l.retry = 'say'; else delete l.retry; }
  /* The study fields a save sends for a line, copied onto out. */
  function saveBits(l, out) {
    if (l.difficulty) out.difficulty = l.difficulty;
    if (l.skills && l.skills.length) out.skills = l.skills.slice();
    if (l.says && Object.keys(l.says).length) out.says = JSON.parse(JSON.stringify(l.says));
    if (l.retry === 'say') out.retry = 'say';
    return out;
  }
  /* A newly switched-on study picks the middle difficulty when the system
     has several, so "How hard" always reads as chosen. */
  function startingDifficulty(test) {
    var all = difficulties(test);
    return all.length ? all[Math.floor((all.length - 1) / 2)].key : '';
  }

  /* ---------- The fields ---------- */

  function tabs(label, name, options, value, attr) {
    return '<div class="cst-group"><span class="cst-h" id="' + name + '">' + esc(label) + '</span><div class="cst-tabs" role="radiogroup" aria-labelledby="' + name + '">' +
      options.map(function (o) {
        var on = o.value === value;
        return '<button type="button" role="radio" aria-checked="' + on + '" class="cst-tab' + (on ? ' is-on' : '') + '" data-s="' + attr + '" data-v="' + esc(o.value) + '">' + esc(o.label) + '</button>';
      }).join('') + '</div></div>';
  }

  /* The study's fields for a line l, drawn from the server's test. at is
     the attributes that tell the page which line it is (data-id and
     data-i); a fold holds one set of fields, so ids only need to differ
     between folds. */
  function fold(l, test, at) {
    styles();
    var id = 'cst' + (++seq), h = '<div class="cst" ' + (at || '') + '>', hard = difficulties(test);
    h += '<div class="cst-top">';
    if (hard.length) h += tabs('How hard', id + '-d', hard.map(function (d) { return {value: d.key, label: d.label}; }), l.difficulty || '', 'diff');
    if (test && test.skill) {
      h += '<div class="cst-group"><span class="cst-h" id="' + id + '-k">Skills that add +' + esc(test.skill) + '</span><div class="cst-skills" role="group" aria-labelledby="' + id + '-k">' +
        (l.skills || []).map(function (k, i) {
          return '<span class="cst-chip">' + esc(k) + '<button type="button" data-s="skill-rm" data-v="' + i + '" aria-label="Remove ' + esc(k) + '">×</button></span>';
        }).join('') +
        ((l.skills || []).length < MAX_SKILLS ? '<input type="text" class="cst-add" list="' + id + '-l" maxlength="' + MAX_SKILL + '" data-s="skill" placeholder="+ Skill" aria-label="Add a skill that adds +' + esc(test.skill) + '">' +
          '<datalist id="' + id + '-l">' + (test.skills || []).map(function (k) { return '<option value="' + esc(k) + '">'; }).join('') + '</datalist>' : '') +
        '</div></div>';
    }
    h += '</div><div class="cst-results"><span class="cst-h">What each result tells them</span>' +
      '<p class="cst-fine">You write these, and each is optional. A player only ever reads the line they landed on.</p>';
    rows(test, l.difficulty).forEach(function (r) {
      var fid = id + '-' + r.key, isFail = !!FAILS[r.key];
      h += '<div class="cst-row"><label for="' + fid + '"><b>' + esc(r.range) + '</b><small>' + esc(r.label) + '</small></label>' +
        '<textarea id="' + fid + '" rows="2" maxlength="' + MAX_SAYS + '" data-s="says" data-v="' + esc(r.key) + '">' + esc((l.says || {})[r.key] || '') + '</textarea>' +
        (isFail ? '<span class="cst-tag">reads as true</span>' : '<span></span>') + '</div>';
    });
    h += '</div>' + tabs('A hero who missed tries again', id + '-r', [{value: 'say', label: 'When you say something changed'}, {value: '', label: 'After a respite'}], l.retry === 'say' ? 'say' : '', 'retry');
    return h + '</div>';
  }

  /* Applies a click on one of the fold's controls to the line; says whether
     the fold has to be drawn again. */
  function click(l, target, test) {
    var s = target.getAttribute('data-s'), v = target.getAttribute('data-v');
    if (s === 'diff') { setDifficulty(l, v, test); return true; }
    if (s === 'skill-rm') { removeSkill(l, Number(v)); return true; }
    if (s === 'retry') { setRetry(l, v); return true; }
    return false;
  }
  /* Applies a typed or picked value; says whether to draw again, which only
     a new skill needs (the line's words follow without a redraw). */
  function change(l, target) {
    var s = target.getAttribute('data-s');
    if (s === 'skill') { var ok = addSkill(l, target.value); target.value = ''; return ok; }
    if (s === 'says') { setSays(l, target.getAttribute('data-v'), target.value); return false; }
    return false;
  }
  function handles(target) { return !!(target && target.getAttribute && target.getAttribute('data-s')); }

  return {fold: fold, click: click, change: change, handles: handles, rows: rows, difficulty: difficulty, isSetUp: isSetUp, setDifficulty: setDifficulty,
    addSkill: addSkill, removeSkill: removeSkill, setSays: setSays, setRetry: setRetry, saveBits: saveBits, startingDifficulty: startingDifficulty};
})();
