/*
 * waiting_list.js: "Waiting for you", the things somebody has to fix or answer.
 *
 * The lines are drawn by the server (plugins/waiting); this fetches them into a
 * [data-widget="waiting-list"] box and answers their buttons. The bell, the DM
 * Screen and the list's own page each hold a box. After a change every box and
 * the bell's count ask again, so none shows a line that is done.
 */
(function () {
  'use strict';

  var CHANGED = 'chronicle:waiting-changed';

  function load(el) {
    return Chronicle.apiFetch(el.getAttribute('data-url'))
      .then(function (r) { if (!r.ok) throw new Error('list'); return r.text(); })
      .then(function (html) {
        el.innerHTML = html;
        el.dispatchEvent(new CustomEvent('wfy:drawn', { detail: { count: el.querySelectorAll('[data-wfy]').length } }));
      })
      .catch(function () {
        el.innerHTML = '<p class="wfy-none">This list could not be read. Try again in a moment.</p>';
      });
  }

  function post(url, body) {
    var opt = { method: 'POST' };
    if (body) { opt.body = new FormData(); Object.keys(body).forEach(function (k) { opt.body.append(k, body[k]); }); }
    return Chronicle.apiFetch(url, opt).then(function (r) {
      if (r.ok) return;
      return r.json().catch(function () { return {}; }).then(function (j) {
        throw new Error(j.message || j.error || 'That did not work. Try again.');
      });
    });
  }

  function say(msg, kind) { if (Chronicle.notify) Chronicle.notify(msg, kind); }

  function act(el, btn) {
    var row = btn.closest('[data-wfy]');
    if (!row || btn.disabled) return;
    var kind = btn.getAttribute('data-wfy-act');
    var base = row.getAttribute('data-wfy-base');
    var more = row.querySelector('[data-wfy-more]');
    var key = { key: row.getAttribute('data-wfy') };
    var work;

    if (kind === 'putback-no') { more.hidden = true; more.innerHTML = ''; row.querySelector('[data-wfy-act="putback"]').focus(); return; }
    btn.disabled = true;
    if (kind === 'putback') {
      // Shows what will be written; nothing is written yet.
      work = Chronicle.apiFetch(btn.getAttribute('data-wfy-url')).then(function (r) {
        if (!r.ok) throw new Error('There is nothing left to put back.');
        return r.text();
      }).then(function (html) { more.innerHTML = html; more.hidden = false; btn.disabled = false; });
    } else if (kind === 'putback-yes') {
      work = post(btn.getAttribute('data-wfy-url')).then(function () { say('Put back.', 'success'); changed(); });
    } else if (kind === 'remind') {
      work = post(base + '/remind', key).then(function () { say('Asked.', 'success'); changed(); });
    } else {
      work = post(base + '/hide', key).then(changed);
    }
    work.catch(function (e) { btn.disabled = false; say(e.message, 'error'); });
  }

  function changed() { document.dispatchEvent(new CustomEvent(CHANGED)); }

  Chronicle.register('waiting-list', {
    init: function (el) {
      el._wfyClick = function (e) {
        var btn = e.target.closest('[data-wfy-act]');
        if (!btn) return;
        // The bell shuts on a click outside it; a row this redraws would count
        // as outside by the time that is asked.
        e.stopPropagation();
        act(el, btn);
      };
      el._wfyLoad = function () { load(el); };
      el.addEventListener('click', el._wfyClick);
      el.addEventListener('wfy:load', el._wfyLoad);
      document.addEventListener(CHANGED, el._wfyLoad);
      if (!el.hasAttribute('data-lazy')) load(el);
    },
    destroy: function (el) {
      el.removeEventListener('click', el._wfyClick);
      el.removeEventListener('wfy:load', el._wfyLoad);
      document.removeEventListener(CHANGED, el._wfyLoad);
    }
  });
})();
