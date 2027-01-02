/*
 * coming_up.js — answering a game night on Home's "Coming up" card.
 *
 * A press shows at once and is saved behind it; a failed save puts the last
 * saved answer back. The row stays where it is. The bell's count and the
 * banner are asked to look again, so they do not wait for their next poll.
 */
(function () {
  'use strict';

  var FAILED = 'Your answer could not be saved. Try again.';

  function show(group, status) {
    var buttons = group.querySelectorAll('[data-cu-status]');
    for (var i = 0; i < buttons.length; i++) {
      buttons[i].setAttribute('aria-pressed', String(buttons[i].getAttribute('data-cu-status') === status));
    }
  }

  function pressedIn(group) {
    var b = group.querySelector('[data-cu-status][aria-pressed="true"]');
    return b ? b.getAttribute('data-cu-status') : '';
  }

  function say(el, text) {
    var live = el.querySelector('[data-cu-live]');
    if (live) live.textContent = text;
  }

  // reload re-asks for a polled fragment through htmx, so the swap runs the
  // same listeners as its own poll.
  function reload(url, selector) {
    var target = document.querySelector(selector);
    if (target && window.htmx) window.htmx.ajax('GET', url, { source: target, target: target, swap: 'innerHTML' });
  }

  function refreshAsks() {
    reload('/notifications/badge', '[data-widget="notification-bell"] [data-notif-badge]');
    reload('/notifications/call-to-action', '[data-widget="callout"]');
  }

  // save sends the group's wanted answer. Presses made while one is on its
  // way are sent after it, in order, so the last press is the one kept.
  function save(el, group) {
    var status = group._cuWant;
    var label = group.querySelector('[data-cu-status="' + status + '"]').textContent.trim();
    var body = { status: status };
    var date = group.getAttribute('data-cu-date');
    if (date) body.occurrenceDate = date;
    group._cuBusy = true;
    Chronicle.apiFetch(group.getAttribute('data-cu-url'), { method: 'POST', body: body })
      .then(function (resp) {
        if (!resp.ok) throw new Error('not saved');
        group._cuSaved = status;
        group._cuBusy = false;
        if (group._cuWant !== status) { save(el, group); return; }
        say(el, label + '. Answer saved.');
        // The answer is current again, so the note saying otherwise goes.
        var around = group.closest('.cu-date, .lb-ask');
        var moved = around && around.querySelector('[data-cu-moved]');
        if (moved) moved.remove();
        // A page that words who is coming draws that sentence again.
        el.dispatchEvent(new CustomEvent('chronicle:answer-saved', { bubbles: true }));
        refreshAsks();
      })
      .catch(function () {
        group._cuBusy = false;
        group._cuWant = group._cuSaved;
        show(group, group._cuSaved);
        say(el, FAILED);
        if (Chronicle.notify) Chronicle.notify(FAILED, 'error');
      });
  }

  function answer(el, button) {
    var group = button.closest('[data-cu-url]');
    if (!group) return;
    var status = button.getAttribute('data-cu-status');
    if (!group._cuBusy) group._cuSaved = pressedIn(group);
    if (status === pressedIn(group)) return;
    group._cuWant = status;
    show(group, status);
    if (!group._cuBusy) save(el, group);
  }

  function unfold(el, button) {
    var list = el.querySelector('[id="' + button.getAttribute('aria-controls') + '"]');
    if (!list) return;
    var open = button.getAttribute('aria-expanded') !== 'true';
    button.setAttribute('aria-expanded', String(open));
    list.hidden = !open;
  }

  Chronicle.register('coming-up', {
    init: function (el) {
      el._cuClick = function (e) {
        var b = e.target.closest('button');
        if (!b) return;
        if (b.hasAttribute('data-cu-status')) answer(el, b);
        else if (b.hasAttribute('data-cu-later')) unfold(el, b);
      };
      el.addEventListener('click', el._cuClick);
    },
    destroy: function (el) {
      if (el._cuClick) el.removeEventListener('click', el._cuClick);
    },
  });
})();
