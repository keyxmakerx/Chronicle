/**
 * table_limits.js: a member's own limits (internal/plugins/tablelimits/
 * limits.templ). Each pick is saved as it is made and put back, with the
 * reason, when the save fails. The panel beside the rows is redrawn from the
 * server's answer, so it says what the Director really sees. Text reaches the
 * page through textContent only.
 */
(function () {
  'use strict';
  var C = window.Chronicle;
  if (!C || !C.register) return;

  var SAVED_FOR = 1800; // ms the Saved word stays before it fades

  function one(sel, root) { return root.querySelector(sel); }
  function all(sel, root) { return Array.prototype.slice.call(root.querySelectorAll(sel)); }

  C.register('table-limits', {
    init: function (el) {
      var url = el.getAttribute('data-url');
      var list = one('[data-tl-list]', el), say = one('[data-tl-say]', el);
      var form = one('[data-tl-form]', el), open = one('[data-tl-open]', el), input = one('#tl-new', el);
      var addErr = one('[data-tl-adderr]', el);
      // Saves go one at a time, in the order they were picked, so the last
      // pick is the one kept and the last answer is the one drawn.
      var queue = Promise.resolve();

      function put(body) {
        var run = queue.then(function () {
          return C.apiFetch(url, { method: 'PUT', body: body }).then(function (res) {
            return res.json().catch(function () { return {}; }).then(function (data) {
              if (!res.ok) throw new Error(data.message || 'That was not saved. Try again.');
              return data;
            });
          }, function () { throw new Error('That was not saved. Check your connection and try again.'); });
        });
        queue = run.catch(function () {});
        return run;
      }

      function drawSees(sees) {
        ['no', 'fade'].forEach(function (k) {
          var box = one('[data-tl-sees="' + k + '"]', el), names = (sees && sees[k]) || [];
          one('dd', box).textContent = names.join(', ');
          box.hidden = !names.length;
        });
        one('[data-tl-nothing]', el).hidden = !!(sees && (sees.no.length || sees.fade.length));
      }

      function press(row, level) {
        all('[data-tl-level]', row).forEach(function (b) { b.setAttribute('aria-pressed', String(b.getAttribute('data-tl-level') === level)); });
      }
      function levelOf(row) {
        var on = one('[data-tl-level][aria-pressed="true"]', row);
        return on ? on.getAttribute('data-tl-level') : 'fine';
      }
      function clear(row) { all('.tl-ok, .tl-err', row).forEach(function (n) { n.remove(); }); }
      function saved(row) {
        clear(row);
        var ok = document.createElement('span');
        ok.className = 'tl-ok';
        ok.setAttribute('aria-hidden', 'true');
        ok.textContent = 'Saved';
        one('.tl-name', row).insertAdjacentElement('afterend', ok);
        setTimeout(function () { ok.setAttribute('data-gone', ''); setTimeout(function () { ok.remove(); }, 400); }, SAVED_FOR);
        say.textContent = row.getAttribute('data-name') + ': saved';
      }
      function failed(row, err) {
        clear(row);
        var p = document.createElement('p');
        p.className = 'tl-err';
        p.setAttribute('role', 'alert');
        p.textContent = err.message;
        row.appendChild(p);
      }
      function bodyOf(row, level) {
        return row.hasAttribute('data-own') ? { own: row.getAttribute('data-name'), level: level } : { topic: row.getAttribute('data-key'), level: level };
      }

      function pick(row, level) {
        if (level === levelOf(row)) return;
        // What the server last confirmed; a failed save goes back to it.
        if (row._kept === undefined) row._kept = levelOf(row);
        var turn = row._turn = (row._turn || 0) + 1;
        press(row, level);
        put(bodyOf(row, level)).then(function (out) {
          row._kept = level;
          drawSees(out.sees);
          if (turn === row._turn) saved(row);
        }).catch(function (err) {
          if (turn !== row._turn) return;
          press(row, row._kept);
          failed(row, err);
        });
      }

      function rowFor(out) {
        var name = String(out.name).toLowerCase();
        return all('[data-tl-row]', list).filter(function (r) {
          return out.key ? r.getAttribute('data-key') === out.key : r.hasAttribute('data-own') && r.getAttribute('data-name').toLowerCase() === name;
        })[0];
      }

      function closeAdd(focus) {
        form.hidden = true;
        open.hidden = false;
        input.value = '';
        addErr.hidden = true;
        if (focus) open.focus();
      }

      function add() {
        var words = input.value.trim(), btn = one('button[type="submit"]', form);
        var level = one('[data-tl-new][aria-pressed="true"]', form).getAttribute('data-tl-new');
        if (btn.disabled) return;
        if (!words) { addErr.textContent = 'Write what the limit is about first.'; addErr.hidden = false; input.focus(); return; }
        btn.disabled = true;
        put({ own: words, level: level }).then(function (out) {
          drawSees(out.sees);
          var row = rowFor(out);
          if (!row) {
            row = one('[data-tl-tpl]', el).content.firstElementChild.cloneNode(true);
            row.setAttribute('data-name', out.name);
            one('.tl-name', row).textContent = out.name;
            one('.tl-seg', row).setAttribute('aria-label', out.name);
            one('[data-tl-remove]', row).setAttribute('aria-label', 'Remove ' + out.name);
            list.appendChild(row);
          }
          press(row, level);
          row._kept = level;
          saved(row);
          closeAdd(true);
        }).catch(function (err) {
          addErr.textContent = err.message;
          addErr.hidden = false;
        }).then(function () { btn.disabled = false; });
      }

      function remove(row, btn) {
        btn.disabled = true;
        row._turn = (row._turn || 0) + 1;
        put(bodyOf(row, 'fine')).then(function (out) {
          var name = row.getAttribute('data-name');
          drawSees(out.sees);
          var next = row.nextElementSibling || row.previousElementSibling;
          row.remove();
          say.textContent = name + ': removed';
          var f = (next && one('[data-tl-remove], [data-tl-level]', next)) || open;
          f.focus();
        }).catch(function (err) { btn.disabled = false; failed(row, err); });
      }

      el._tlClick = function (ev) {
        var b = ev.target.closest('button');
        if (!b || !el.contains(b)) return;
        var row = b.closest('[data-tl-row]');
        if (row && b.hasAttribute('data-tl-level')) pick(row, b.getAttribute('data-tl-level'));
        else if (row && b.hasAttribute('data-tl-remove')) remove(row, b);
        else if (b === open) { open.hidden = true; form.hidden = false; input.focus(); }
        else if (b.hasAttribute('data-tl-cancel')) closeAdd(true);
        else if (b.hasAttribute('data-tl-new')) all('[data-tl-new]', form).forEach(function (o) { o.setAttribute('aria-pressed', String(o === b)); });
      };
      el._tlSubmit = function (ev) { ev.preventDefault(); add(); };
      el._tlKey = function (ev) { if (ev.key === 'Escape' && !form.hidden && form.contains(ev.target)) { ev.stopPropagation(); closeAdd(true); } };
      el.addEventListener('click', el._tlClick);
      el.addEventListener('keydown', el._tlKey);
      form.addEventListener('submit', el._tlSubmit);
    },
    destroy: function (el) {
      el.removeEventListener('click', el._tlClick);
      el.removeEventListener('keydown', el._tlKey);
      var form = one('[data-tl-form]', el);
      if (form) form.removeEventListener('submit', el._tlSubmit);
    }
  });
})();
