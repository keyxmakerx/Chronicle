/**
 * editor_secret.js -- Chronicle Secrets Extensions
 *
 * TipTap mark extension for inline GM-only secrets, and the block that holds
 * whole lines of them. Text wrapped in this
 * mark is stored with a `data-secret` attribute and stripped server-side
 * for non-scribe users. Owners see secrets with a visual indicator;
 * players never receive the secret content.
 *
 * Uses TipTap.Underline.extend() to create a proper Mark type without
 * needing the raw Mark class (which isn't exported from the bundle).
 */
(function () {
  'use strict';

  if (!window.TipTap || !TipTap.Underline) {
    console.error('[Secret] TipTap Underline extension required.');
    return;
  }

  // Create a Secret mark by extending Underline (a Mark subclass).
  // Override name, parsing, rendering, keyboard shortcut, and commands.
  var SecretMark = TipTap.Underline.extend({
    name: 'secret',

    addOptions: function () {
      return {};
    },

    addAttributes: function () {
      return {};
    },

    parseHTML: function () {
      return [
        { tag: 'span[data-secret]' },
      ];
    },

    renderHTML: function (props) {
      return ['span', {
        'data-secret': 'true',
        'class': 'chronicle-secret',
      }, 0];
    },

    addCommands: function () {
      var self = this;
      return {
        toggleSecret: function () {
          return function (opts) {
            return opts.commands.toggleMark(self.name);
          };
        },
      };
    },

    addKeyboardShortcuts: function () {
      // TipTap calls each shortcut bare, so a plain function has no `this`
      // and throws; the arrow keeps the extension context captured here.
      return {
        'Mod-Shift-s': () => this.editor.commands.toggleSecret(),
      };
    },
  });

  function inBlock($pos) {
    for (var d = $pos.depth; d > 0; d--) if ($pos.node(d).type.name === 'secretBlock') return true;
    return false;
  }

  /**
   * Whether a change takes a block's edge away and leaves words from inside it
   * in the open: replacing a selection that starts above the block and ends in
   * it does, and so does lifting its lines out.
   */
  function opensBlock(tr) {
    return tr.steps.some(function (step, i) {
      var before = tr.docs[i], after = tr.docs[i + 1] || tr.doc, map = step.getMap(), gone = [], opens = false;
      map.forEach(function (from, to) { gone.push([from, to]); });
      if (!gone.length) return false;
      var from = gone[0][0], to = gone[gone.length - 1][1];
      function survivor(pos, end) {
        gone.forEach(function (g) { if (g[0] <= pos && pos < g[1]) pos = g[1]; });
        return pos < end ? pos : -1;
      }
      before.nodesBetween(from, Math.min(to + 1, before.content.size), function (block, start) {
        if (block.type.name !== 'secretBlock') return !block.isTextblock;
        // A change wholly inside leaves the edge alone.
        if (from <= start || to >= start + block.nodeSize) {
          block.descendants(function (n, offset) {
            if (!n.isLeaf) return;
            var pos = survivor(start + 1 + offset, start + 1 + offset + n.nodeSize);
            if (pos >= 0 && !inBlock(after.resolve(map.map(pos, 1)))) opens = true;
          });
        }
        return false;
      });
      return opens;
    });
  }

  // A secret that holds whole lines: headings, lists, pictures and tables
  // written or pasted inside it stay hidden with it, which a mark on words
  // can't promise. It is saved as a span like the mark, so everything that
  // hides a secret in the saved HTML hides the block. It is isolating, so
  // neither Enter nor Backspace carries a line out of it, and a change that
  // would break its edge is refused.
  var SecretBlock = TipTap.Node.create({
    name: 'secretBlock',
    group: 'block',
    content: 'block+',
    defining: true,
    isolating: true,
    // Ahead of the mark, which would take the span for a secret on words.
    priority: 1000,

    parseHTML: function () {
      return [{ tag: 'span.chronicle-secret-block', priority: 100 }];
    },

    renderHTML: function () {
      return ['span', { 'data-secret': 'true', 'class': 'chronicle-secret-block' }, 0];
    },

    onCreate: function () {
      // The bundle exports no Plugin class; the editor's own plugins have it.
      var editor = this.editor, Plugin = editor.state.plugins[0].constructor;
      editor.registerPlugin(new Plugin({
        filterTransaction: function (tr) {
          if (!opensBlock(tr)) return true;
          if (Chronicle.notify) Chronicle.notify('That reaches into the part only the ' + Chronicle.gmTerm() + ' sees and would leave some of it open. Select inside it, or all of it.', 'info');
          return false;
        },
      }));
    },

    addKeyboardShortcuts: function () {
      return {
        // An empty block goes with one Backspace, as an empty line would.
        Backspace: () => {
          var state = this.editor.state, $from = state.selection.$from, depth = $from.depth - 1;
          if (!state.selection.empty || depth < 1) return false;
          var block = $from.node(depth);
          if (block.type.name !== this.name || block.childCount > 1 || $from.parent.content.size) return false;
          var at = $from.before(depth), tr = state.tr;
          tr.replaceWith(at, $from.after(depth), state.schema.nodes.paragraph.create());
          tr.setSelection(state.selection.constructor.near(tr.doc.resolve(at + 1)));
          this.editor.view.dispatch(tr);
          return true;
        },
      };
    },
  });

  // Export for use in editor.js.
  window.Chronicle = window.Chronicle || {};
  Chronicle.SecretMark = SecretMark;
  Chronicle.SecretBlock = SecretBlock;
})();
