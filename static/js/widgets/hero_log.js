/**
 * hero_log.js -- the hero's log in the "Items and money" panel.
 *
 * Enter sends a line. The panel is drawn afresh afterwards, and whenever
 * anything else moves in the armory, so what the writer had set is taken from
 * the old box and put into the new one: who may read the line, the words not
 * sent yet and the cursor. It happens as the new box goes in, before anyone
 * can type there, so a line never goes to more people than its writer chose.
 */
(function () {
  'use strict';

  // What each hero's box held when it was last taken away, by hero id.
  var kept = {};
  // The hero whose line has just gone, until the new panel says so.
  var sent = null;

  function parts(el) {
    return {
      body: el.querySelector('[name="body"]'),
      audience: el.querySelector('select[name="audience"]'),
      only: el.querySelector('[name="director_only"]'),
      item: el.querySelector('[name="item_id"]')
    };
  }

  function logs() {
    return [].slice.call(document.querySelectorAll('[data-hero-log]'));
  }

  // readers is who may read a line from this box, in the list's words. A game
  // night starting or ending swaps the list for the GM-only tick or back, so
  // the choice is kept by its meaning: ticked is "gm", and "me" is ticked.
  function readers(p, before) {
    if (p.audience) return p.audience.value;
    if (!p.only) return before;
    if (!p.only.checked) return 'party';
    return before === 'me' ? 'me' : 'gm';
  }

  // A change of page carries only who may read: words and cursor belong to
  // the visit they were typed in.
  function keep(el, leaving) {
    var p = parts(el);
    if (!p.body) return;
    var hero = el.getAttribute('data-hero-id');
    kept[hero] = {
      body: leaving ? '' : p.body.value,
      audience: readers(p, kept[hero] && kept[hero].audience),
      item: !leaving && p.item && p.item.value,
      focus: !leaving && document.activeElement === p.body ? [p.body.selectionStart, p.body.selectionEnd] : null
    };
  }

  function choose(select, value) {
    if (select && value && [].some.call(select.options, function (o) { return o.value === value; })) select.value = value;
  }

  function putBack(el) {
    var p = parts(el), was = kept[el.getAttribute('data-hero-id')];
    if (!p.body || !was || el.hasAttribute('data-hl-kept')) return;
    el.setAttribute('data-hl-kept', '');
    choose(p.audience, was.audience);
    choose(p.item, was.item);
    if (p.only) p.only.checked = was.audience === 'gm' || was.audience === 'me';
    if (was.body) p.body.value = was.body;
    if (!was.focus) return;
    p.body.focus({ preventScroll: true });
    p.body.setSelectionRange(was.focus[0], was.focus[1]);
  }

  document.addEventListener('htmx:beforeSwap', function (e) {
    var to = e.detail && e.detail.target;
    var leaving = !!to && (to === document.body || to.id === 'main-content');
    logs().forEach(function (el) { keep(el, leaving); });
  });
  document.addEventListener('htmx:afterSwap', function () { logs().forEach(putBack); });

  function init(el) {
    var hero = el.getAttribute('data-hero-id');
    var form = el.querySelector('form');
    var p = parts(el);
    if (!form || !p.body) return;
    putBack(el);
    var going = null;
    p.body.addEventListener('keydown', function (e) {
      if (e.key !== 'Enter' || e.isComposing) return;
      e.preventDefault();
      // One line at a time: a second waits in the box until the first is in.
      if (going === null) form.requestSubmit();
    });
    form.addEventListener('htmx:beforeRequest', function (e) {
      if (e.target !== form) return;
      going = p.body.value;
      p.body.value = '';
      document.addEventListener('htmx:afterRequest', answered);
    });
    // Heard at the document too: the panel may have been drawn afresh while the
    // line was on its way, and a refused line goes back into the box now there.
    form.addEventListener('htmx:afterRequest', answered);
    function answered(e) {
      var asked = e.detail && e.detail.requestConfig;
      if (going === null || !asked || asked.elt !== form) return;
      document.removeEventListener('htmx:afterRequest', answered);
      var now = logs().filter(function (l) { return l.getAttribute('data-hero-id') === hero; })[0];
      if (e.detail.successful) {
        if (form.isConnected) sent = hero;
        if (p.item) p.item.value = '';
      } else if (now) {
        var box = parts(now).body;
        if (box) box.value = going + (box.value && ' ' + box.value);
      }
      going = null;
    }
    if (sent !== hero) return;
    sent = null;
    if (document.activeElement !== p.body) p.body.focus({ preventScroll: true });
    // Filled a moment after it is in the page, or nothing reads it out.
    var said = el.querySelector('[data-hl-said]');
    if (said) window.setTimeout(function () { said.textContent = 'Line added.'; }, 100);
  }

  if (window.Chronicle && Chronicle.register) Chronicle.register('hero-log', { init: init });
})();
