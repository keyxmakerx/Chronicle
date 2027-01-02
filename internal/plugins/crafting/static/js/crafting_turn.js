/**
 * crafting_turn.js -- "Your crafting turn", the slip a respite leaves at the
 * top of a hero's page (data-widget="crafting-turn", drawn by turn.templ)
 *
 * Both buttons hand the one project to the Crafting block, which plays the
 * bench and shows every result, so nothing here rolls or reads a roll. Take my
 * turn raises the bench on a sheet; Just roll shows its result under the slip.
 * While either is out the slip is marked busy, so a live update can't take the
 * result away; then the slip's slot reads itself again, and is empty or offers
 * the next project.
 */
(function () {
  'use strict';

  // Closing the bench redraws the slip, sometimes twice, so the new one takes
  // the keyboard back for a moment after.
  var closedAt = 0;

  function mount(el, cfg) {
    var out = el.querySelector('[data-crt-out]'), block = null, sheet = null, dead = false;

    function busy(on) {
      el.toggleAttribute('data-crt-busy', on);
      el.querySelectorAll('[data-crt]').forEach(function (b) { b.disabled = on; });
    }
    function over() {
      if (dead) return;
      busy(false);
      var slot = el.closest('[data-craft-turn]');
      if (!slot || !window.htmx) return;
      closedAt = Date.now();
      window.htmx.trigger(slot, 'craft-turn');
    }

    function work(from) {
      busy(true);
      sheet = window.CraftingBlock.openSheet({campaignId: cfg.campaignId, entityId: cfg.entityId, projectId: cfg.projectId, name: cfg.projectName, from: from,
        done: function () { sheet = null; over(); }});
    }
    function roll() {
      busy(true);
      block = document.createElement('div');
      block.setAttribute('data-widget', 'crafting-block');
      block.setAttribute('data-campaign-id', cfg.campaignId);
      block.setAttribute('data-entity-id', cfg.entityId);
      block.setAttribute('data-only', cfg.projectId);
      block.setAttribute('data-start', 'roll');
      out.appendChild(block);
      out.hidden = false;
      Chronicle.mountWidget(block);
    }

    function onClick(e) {
      var b = e.target.closest('[data-crt]');
      if (!b || el.hasAttribute('data-crt-busy')) return;
      if (b.getAttribute('data-crt') === 'work') work(b); else roll();
    }
    el.addEventListener('click', onClick);
    if (Date.now() - closedAt < 3000 && document.activeElement === document.body) {
      var first = el.querySelector('[data-crt]');
      if (first) first.focus({preventScroll: true});
    }
    // The roll it offered is made, so only the result speaks now.
    el.addEventListener('crafting:turn-rolled', function () { el.setAttribute('data-crt-rolled', ''); });
    el.addEventListener('crafting:turn-over', over);
    return {destroy: function () {
      dead = true;
      if (sheet) sheet.close();
      if (block && Chronicle.destroyWidget) Chronicle.destroyWidget(block);
      el.removeEventListener('click', onClick);
      el.removeEventListener('crafting:turn-over', over);
    }};
  }

  Chronicle.register('crafting-turn', {
    init: function (el, cfg) { if (window.CraftingBlock) el._crt = mount(el, cfg || {}); },
    destroy: function (el) { if (el._crt) { el._crt.destroy(); el._crt = null; } }
  });
})();
