/**
 * empty_parts.js: the quiet line at the end of a page that names the parts
 * with nothing in them yet.
 *
 * On a page marked data-quiet-parts (someone who can write, reading rather
 * than arranging the page) CSS hides each part marked data-part-empty, and
 * this names them. The part says it is empty itself, since only it knows, and
 * takes the mark off once something is in it. data-part-start marks its first
 * control: "press" is pressed when the part is opened, anything else only
 * gets the focus, for a control that would save something at once.
 */
(function () {
  'use strict';

  // The names to offer, in the page's order, each once.
  function namesOf(parts) {
    var out = [];
    parts.forEach(function (p) {
      var n = p.getAttribute('data-part-empty');
      if (n && out.indexOf(n) < 0) out.push(n);
    });
    return out;
  }

  if (typeof module !== 'undefined' && module.exports) module.exports = { namesOf: namesOf };
  if (typeof window === 'undefined' || !window.Chronicle) return;

  Chronicle.register('empty-parts', {
    init: function (el) {
      var frame = el.closest('[data-quiet-parts]');
      var list = el.querySelector('[data-parts-names]');
      if (!frame || !list) return;
      var opened = {}, shown = '', queued = 0;

      function parts() { return Array.prototype.slice.call(frame.querySelectorAll('[data-part-empty]')); }

      function draw() {
        queued = 0;
        var shut = parts().filter(function (p) {
          // A part that redraws itself comes back without the mark.
          if (opened[p.getAttribute('data-part-empty')]) p.setAttribute('data-part-open', '');
          return !p.hasAttribute('data-part-open');
        });
        var names = namesOf(shut);
        if (names.join('|') === shown) return;
        shown = names.join('|');
        list.textContent = '';
        names.forEach(function (n) {
          var b = document.createElement('button');
          b.type = 'button';
          b.className = 'quiet-word';
          b.textContent = n;
          b.setAttribute('data-part-name', n);
          list.appendChild(b);
        });
        el.hidden = !names.length;
      }
      function queue() { if (!queued) queued = requestAnimationFrame(draw); }

      function open(name) {
        opened[name] = true;
        var part = parts().filter(function (p) { return p.getAttribute('data-part-empty') === name; })[0];
        draw();
        if (!part) return;
        var still = window.matchMedia && matchMedia('(prefers-reduced-motion: reduce)').matches || document.documentElement.getAttribute('data-motion') === 'off';
        part.scrollIntoView({ block: 'center', behavior: still ? 'auto' : 'smooth' });
        var start = part.querySelector('[data-part-start]') || part.querySelector('button, a[href], input');
        if (!start) return;
        start.focus({ preventScroll: true });
        if (start.getAttribute('data-part-start') !== 'press') return;
        var host = part.parentElement;
        start.click();
        // A part that redraws itself to be edited takes the focused button
        // with it; the first field is where the person was headed.
        [60, 250, 800].forEach(function (ms) {
          setTimeout(function () {
            if (document.activeElement && document.activeElement !== document.body) return;
            var f = host && host.querySelector('input:not([type="hidden"]):not([type="file"]), select, textarea');
            if (f && f.getClientRects().length) f.focus({ preventScroll: true });
          }, ms);
        });
      }

      el._partsClick = function (e) {
        var b = e.target.closest('[data-part-name]');
        if (b) open(b.getAttribute('data-part-name'));
      };
      el.addEventListener('click', el._partsClick);
      el._partsWatch = new MutationObserver(queue);
      el._partsWatch.observe(frame, { subtree: true, childList: true, attributes: true, attributeFilter: ['data-part-empty'] });
      draw();
    },
    destroy: function (el) {
      if (el._partsWatch) el._partsWatch.disconnect();
      if (el._partsClick) el.removeEventListener('click', el._partsClick);
      el._partsWatch = el._partsClick = null;
    }
  });
})();
