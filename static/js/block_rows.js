/**
 * block_rows.js - a dashboard row never keeps a column of empty space.
 *
 * Blocks load their own content, and a block with nothing for this viewer
 * (a Director's block, one with nothing to show yet) answers with nothing. A
 * column left with no element in it is marked .col-void (hidden by CSS), and a
 * row left with a single column marks it .row-solo so that column takes the
 * full width. The rule is the row's, so it holds for any row, not one page.
 */
(function () {
  'use strict';

  var watched = typeof WeakSet === 'function' ? new WeakSet() : null;
  var pending = false;

  function sweepRow(row) {
    var cols = row.children, shown = 0, i;
    for (i = 0; i < cols.length; i++) {
      var empty = cols[i].children.length === 0;
      cols[i].classList.toggle('col-void', empty);
      if (!empty) shown++;
    }
    row.classList.toggle('row-solo', shown === 1 && cols.length > 1);
  }

  function sweep() {
    pending = false;
    var rows = document.querySelectorAll('.block-row'), i;
    for (i = 0; i < rows.length; i++) {
      sweepRow(rows[i]);
      if (watched && !watched.has(rows[i])) {
        watched.add(rows[i]);
        new MutationObserver(schedule).observe(rows[i], { childList: true, subtree: true });
      }
    }
  }
  function schedule() {
    if (pending) return;
    pending = true;
    requestAnimationFrame(sweep);
  }

  document.addEventListener('DOMContentLoaded', schedule);
  document.addEventListener('htmx:afterSettle', schedule);
  if (document.readyState !== 'loading') schedule();
})();
