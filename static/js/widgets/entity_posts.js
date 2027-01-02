/**
 * entity_posts.js -- Chronicle Entity Posts (Sub-Notes) Widget
 *
 * Displays and manages sub-notes/posts attached to an entity. Each post
 * has a name, TipTap rich text content, visibility toggle, and reorder support.
 * Auto-mounted by boot.js on elements with data-widget="entity-posts".
 *
 * Config (from data-* attributes):
 *   data-entity-id     - Entity ID
 *   data-campaign-id   - Campaign ID
 *   data-endpoint      - Posts API endpoint (GET/POST /campaigns/:id/entities/:eid/posts)
 *   data-editable      - "true" if user can create/edit/delete posts
 *   data-can-hide      - "true" for the owner and Co-DMs, who alone make posts GM-only
 */
(function () {
  'use strict';

  Chronicle.register('entity-posts', {
    init: function (el, config) {
      var endpoint = config.endpoint || '';
      var campaignId = config.campaignId || '';
      var entityId = config.entityId || '';
      var editable = config.editable === true;
      var canHide = config.canHide === true;

      // apiFetch resolves to the raw Response: unwrap it, and turn an error
      // status into a rejection carrying the server's message.
      function readJSON(resp) {
        if (resp.status === 204) return null;
        return resp.json().catch(function () { return null; }).then(function (data) {
          if (!resp.ok) throw new Error((data && data.message) || 'Request failed (' + resp.status + ')');
          return data;
        });
      }

      var state = {
        posts: [],
        loading: true,
        expandedPostId: null
      };

      // One text editor per opened post, kept while the list around it is
      // redrawn or the post is folded, so words being typed are never lost.
      var editors = {};
      el._postsEditorsOff = function () {
        Object.keys(editors).forEach(function (id) { Chronicle.destroyWidget(editors[id]); });
        editors = {};
      };

      // --- Load Posts ---

      function loadPosts() {
        state.loading = true;
        render();

        Chronicle.apiFetch(endpoint).then(readJSON)
          .then(function (posts) {
            state.posts = posts || [];
            state.loading = false;
            render();
          })
          .catch(function (err) {
            state.loading = false;
            console.error('[EntityPosts] Load error:', err);
            render();
          });
      }

      // --- Create Post ---

      function createPost(name) {
        Chronicle.apiFetch(endpoint, {
          method: 'POST',
          body: { name: name, isPrivate: false }
        }).then(readJSON)
          .then(function (post) {
            state.posts.push(post);
            state.expandedPostId = post.id;
            render();
          })
          .catch(function (err) {
            console.error('[EntityPosts] Create error:', err);
            Chronicle.notify('Failed to create post', 'error');
          });
      }

      // --- Update Post ---

      function updatePost(postId, data) {
        Chronicle.apiFetch(endpoint + '/' + postId, {
          method: 'PUT',
          body: data
        }).then(readJSON)
          .then(function (updated) {
            for (var i = 0; i < state.posts.length; i++) {
              if (state.posts[i].id === postId) {
                state.posts[i] = updated;
                break;
              }
            }
            render();
          })
          .catch(function (err) {
            console.error('[EntityPosts] Update error:', err);
            Chronicle.notify('Failed to update post', 'error');
          });
      }

      // --- Delete Post ---

      // The post leaves the list at once, so a redraw in the undo window
      // can't bring it back; the request waits until the window closes.
      function deletePost(postId) {
        var post = findPost(postId);
        if (!post) return;
        var at = state.posts.indexOf(post);
        var putBack = function () {
          if (findPost(postId)) return;
          state.posts.splice(Math.min(at, state.posts.length), 0, post);
          render();
        };
        Chronicle.holdForUndo({
          message: 'Post “' + post.name + '” deleted',
          hide: function () {
            state.posts = state.posts.filter(function (p) { return p.id !== postId; });
            if (state.expandedPostId === postId) state.expandedPostId = null;
            render();
          },
          restore: putBack,
          commit: function (leaving) {
            Chronicle.apiFetch(endpoint + '/' + postId, { method: 'DELETE', keepalive: !!leaving }).then(readJSON)
              .catch(function (err) {
                console.error('[EntityPosts] Delete error:', err);
                putBack();
                Chronicle.notify('Failed to delete post', 'error');
              });
          }
        });
      }

      // --- Reorder Posts ---

      function reorderPosts(postIds, before) {
        Chronicle.apiFetch(endpoint + '/reorder', {
          method: 'PUT',
          body: { postIds: postIds }
        }).then(readJSON)
          .catch(function (err) {
            console.error('[EntityPosts] Reorder error:', err);
            // Back to the old order, with any post made or renamed since.
            var at = function (p) { var i = before.indexOf(p.id); return i < 0 ? before.length : i; };
            state.posts.sort(function (a, b) { return at(a) - at(b); });
            render();
            Chronicle.notify('The new order was not saved', 'error');
          });
      }

      // Puts the post at index from at index to, on screen and on the server.
      function movePost(from, to) {
        if (from === to || !state.posts[from] || !state.posts[to]) return;
        var before = state.posts.map(function (p) { return p.id; });
        state.posts.splice(to, 0, state.posts.splice(from, 1)[0]);
        reorderPosts(state.posts.map(function (p) { return p.id; }), before);
        render();
      }

      // --- Render ---

      function render() {
        if (state.loading) {
          el.innerHTML = editable ? '<div class="text-sm text-fg-muted py-4">Loading posts...</div>' : '';
          return;
        }

        // Only the people who could add a post are told there are none.
        if (state.posts.length === 0 && !editable) {
          el.innerHTML = '';
          return;
        }

        var html = '';

        // Header with create button.
        // Same heading as Sub-pages above it, so the two line up.
        html += '<div class="ep-head mt-8 flex items-center justify-between mb-4">';
        html += '<h2 class="cb-head text-lg font-semibold text-fg">Posts';
        if (state.posts.length > 0) {
          html += ' <span class="cb-count cb-count-paren text-xs font-normal text-fg-muted">' + state.posts.length + '</span>';
        }
        html += '</h2>';
        if (editable) {
          html += '<button class="btn-secondary text-sm" data-action="create-post" data-part-start="focus">';
          html += '<i class="fa-solid fa-plus word-ic"></i>Add post';
          html += '</button>';
        }
        html += '</div>';

        // Post list.
        if (state.posts.length === 0) {
          html += '<div class="card p-6 text-center">';
          html += '<p class="text-sm text-fg-muted">No posts yet. Add a post for anything that needs its own section on this page.</p></div>';
        } else {
          html += '<div class="space-y-2">';
          for (var i = 0; i < state.posts.length; i++) {
            html += renderPost(state.posts[i], i);
          }
          html += '</div>';
        }

        // Taken out first: clearing the list would empty an editor left in it.
        Object.keys(editors).forEach(function (id) { if (editors[id].parentNode) editors[id].parentNode.removeChild(editors[id]); });
        el.innerHTML = html;
        el.toggleAttribute('data-empty-box', state.posts.length === 0);
        if (state.posts.length === 0) el.setAttribute('data-part-empty', 'a post');
        else el.removeAttribute('data-part-empty');
        placeEditor();
        if (Chronicle.EditorDiagram && Chronicle.EditorDiagram.hydrate) Chronicle.EditorDiagram.hydrate(el);
        // [[links]] to notes in a post's HTML are labelled for this reader.
        if (el._postsNoteLinksOff) el._postsNoteLinksOff();
        el._postsNoteLinksOff = Chronicle.hydrateNoteLinks ? Chronicle.hydrateNoteLinks(el, campaignId) : null;
        bindEvents();
      }

      // Puts the open post's editor in its place, making it the first time. A
      // reader gets one, read only, where a body has no HTML to show.
      function placeEditor() {
        var slot = el.querySelector('[data-post-text]');
        if (!slot) return;
        var id = slot.getAttribute('data-post-text');
        var mount = editors[id];
        if (!mount) {
          mount = editors[id] = document.createElement('div');
          mount.setAttribute('data-widget', 'editor');
          mount.setAttribute('data-endpoint', endpoint + '/' + id);
          mount.setAttribute('data-campaign-id', campaignId);
          mount.setAttribute('data-editable', String(editable));
          mount.setAttribute('data-label', 'Post');
          mount.setAttribute('data-placeholder', 'Begin writing this post...');
          mount.setAttribute('data-autosave', '30');
        }
        slot.appendChild(mount);
        Chronicle.mountWidgets(slot);
      }

      // Move up or down in a post's menu, for where a drag can't reach.
      function moveItem(post, by, off) {
        return '<button class="w-full text-left px-3 py-1.5 text-xs hover:bg-surface-alt' + (off ? ' opacity-50' : '') + '" data-action="move-post" data-by="' + by + '" data-post-id="' + esc(post.id) + '"' + (off ? ' disabled' : '') + '>' +
          '<i class="fa-solid fa-arrow-' + (by < 0 ? 'up' : 'down') + ' word-ic mr-2"></i>Move ' + (by < 0 ? 'up' : 'down') + '</button>';
      }

      function renderPost(post, index) {
        var isExpanded = state.expandedPostId === post.id;
        var h = '';

        // No clipping: the post's menu hangs below a folded card.
        h += '<div class="card" data-post-id="' + esc(post.id) + '"' + (post.isPrivate ? ' data-dm-only' : '');
        if (editable) {
          h += ' draggable="true" data-post-index="' + index + '"';
        }
        h += '>';

        // Post header (always visible, clickable to expand/collapse).
        h += '<div class="px-4 py-3 flex items-center gap-2 cursor-pointer select-none rounded-lg hover:bg-surface-alt/50 transition-colors" data-action="toggle-post" data-post-id="' + esc(post.id) + '">';

        // Drag handle.
        if (editable) {
          h += '<span class="text-fg-muted cursor-grab" title="Drag to reorder"><i class="fa-solid fa-grip-vertical text-xs"></i></span>';
        }

        // Expand chevron.
        h += '<i class="fa-solid fa-chevron-' + (isExpanded ? 'down' : 'right') + ' text-xs text-fg-muted w-3"></i>';

        // Post name.
        h += '<span class="text-sm font-medium text-fg flex-1">' + esc(post.name) + '</span>';

        // Badges.
        if (post.isPrivate) {
          h += '<span class="cb-dm text-xs text-amber-500" title="' + Chronicle.gmTerm() + ' only"><i class="fa-solid fa-lock"></i></span>';
        }

        // Actions dropdown.
        if (editable) {
          h += '<div class="relative" data-dropdown>';
          h += '<button class="text-fg-muted hover:text-fg text-xs p-1" data-action="post-menu" data-post-id="' + esc(post.id) + '" title="More actions"><i class="fa-solid fa-ellipsis-vertical"></i></button>';
          h += '<div class="hidden absolute right-0 top-full mt-1 bg-surface border border-edge rounded-lg shadow-elev-hover py-1 z-20 min-w-[180px]" data-menu="' + esc(post.id) + '">';
          h += '<button class="w-full text-left px-3 py-1.5 text-xs hover:bg-surface-alt" data-action="rename-post" data-post-id="' + esc(post.id) + '"><i class="fa-solid fa-pen word-ic mr-2"></i>Rename</button>';
          h += moveItem(post, -1, index === 0) + moveItem(post, 1, index === state.posts.length - 1);
          if (canHide) {
            h += '<button class="w-full text-left px-3 py-1.5 text-xs hover:bg-surface-alt" data-action="toggle-private" data-post-id="' + esc(post.id) + '"><i class="fa-solid fa-' + (post.isPrivate ? 'unlock' : 'lock') + ' mr-2"></i>' + (post.isPrivate ? 'Make Public' : 'Make ' + Chronicle.gmTerm() + ' Only') + '</button>';
          }
          h += '<button class="w-full text-left px-3 py-1.5 text-xs text-red-500 hover:bg-red-50 dark:hover:bg-red-900/20" data-action="delete-post" data-post-id="' + esc(post.id) + '"><i class="fa-solid fa-trash word-ic mr-2"></i>Delete</button>';
          h += '</div></div>';
        }

        h += '</div>';

        // Expanded content area.
        if (isExpanded) {
          h += '<div class="border-t border-edge">';
          if (editable) {
            h += '<div class="px-4 py-2" data-post-text="' + esc(post.id) + '"></div>';
          } else if (post.entryHtml) {
            // entryHtml is sanitized server-side via sanitize.HTML() before storage.
            h += '<div class="px-4 py-3 prose prose-sm dark:prose-invert max-w-none">' + post.entryHtml + '</div>';
          } else if (post.entry) {
            h += '<div class="px-4 py-3" data-post-text="' + esc(post.id) + '"></div>';
          } else {
            h += '<div class="px-4 py-3 text-sm text-fg-muted italic">No content yet.</div>';
          }

          h += '</div>';
        }

        h += '</div>';
        return h;
      }

      // --- Event Binding ---

      function bindEvents() {
        // Create post.
        var createBtn = el.querySelector('[data-action="create-post"]');
        if (createBtn) {
          createBtn.addEventListener('click', function (e) {
            e.stopPropagation();
            Chronicle.askName(createBtn, {
              ask: 'Name the new post', placeholder: 'Post name', yes: 'Create post',
              onSave: function (name) { createPost(name); }
            });
          });
        }

        // Toggle expand/collapse.
        var toggleBtns = el.querySelectorAll('[data-action="toggle-post"]');
        for (var i = 0; i < toggleBtns.length; i++) {
          toggleBtns[i].addEventListener('click', function (e) {
            var postId = this.getAttribute('data-post-id');
            // Don't toggle if clicking on a button inside.
            if (e.target.closest('[data-action="post-menu"]') || e.target.closest('[data-dropdown]')) return;
            state.expandedPostId = state.expandedPostId === postId ? null : postId;
            render();
          });
        }

        // Menu toggles.
        var menuBtns = el.querySelectorAll('[data-action="post-menu"]');
        for (var j = 0; j < menuBtns.length; j++) {
          menuBtns[j].addEventListener('click', function (e) {
            e.stopPropagation();
            var postId = this.getAttribute('data-post-id');
            var menu = el.querySelector('[data-menu="' + postId + '"]');
            if (menu) {
              // Close other menus.
              var allMenus = el.querySelectorAll('[data-menu]');
              for (var k = 0; k < allMenus.length; k++) {
                if (allMenus[k] !== menu) allMenus[k].classList.add('hidden');
              }
              menu.classList.toggle('hidden');
            }
          });
        }

        // Rename post.
        var renameBtns = el.querySelectorAll('[data-action="rename-post"]');
        for (var m = 0; m < renameBtns.length; m++) {
          renameBtns[m].addEventListener('click', function (e) {
            e.stopPropagation();
            var postId = this.getAttribute('data-post-id');
            var post = findPost(postId);
            if (!post) return;
            // The menu closes on this click, so the card is the anchor.
            var anchor = el.querySelector('.card[data-post-id="' + postId + '"]') || this;
            Chronicle.askName(anchor, {
              ask: 'Rename this post', value: post.name, placeholder: 'Post name', yes: 'Rename',
              onSave: function (name) {
                if (name !== post.name) updatePost(postId, { name: name });
              }
            });
          });
        }

        Array.prototype.forEach.call(el.querySelectorAll('[data-action="move-post"]'), function (btn) {
          btn.addEventListener('click', function (e) {
            e.stopPropagation();
            var id = btn.getAttribute('data-post-id'), at = state.posts.indexOf(findPost(id));
            movePost(at, at + Number(btn.getAttribute('data-by')));
            // The list was drawn again: the menu's button is where to go on from.
            var menu = el.querySelector('[data-action="post-menu"][data-post-id="' + id + '"]');
            if (menu) menu.focus();
          });
        });

        // Toggle private.
        var privateBtns = el.querySelectorAll('[data-action="toggle-private"]');
        for (var n = 0; n < privateBtns.length; n++) {
          privateBtns[n].addEventListener('click', function (e) {
            e.stopPropagation();
            var postId = this.getAttribute('data-post-id');
            var post = findPost(postId);
            if (!post) return;
            updatePost(postId, { isPrivate: !post.isPrivate });
          });
        }

        // Delete post.
        var deleteBtns = el.querySelectorAll('[data-action="delete-post"]');
        for (var p = 0; p < deleteBtns.length; p++) {
          deleteBtns[p].addEventListener('click', function (e) {
            e.stopPropagation();
            var postId = this.getAttribute('data-post-id');
            deletePost(postId);
          });
        }

        // Close menus on outside click. Named + stored on el (and guarded so
        // re-render doesn't stack listeners) so destroy() can remove it,
        // same pattern as tag_picker.js — otherwise an anonymous document
        // listener leaks a detached-DOM-holding handler per HTMX navigation.
        if (el._postsMenuClose) {
          document.removeEventListener('click', el._postsMenuClose);
        }
        el._postsMenuClose = function () {
          var allMenus = el.querySelectorAll('[data-menu]');
          for (var q = 0; q < allMenus.length; q++) {
            allMenus[q].classList.add('hidden');
          }
        };
        document.addEventListener('click', el._postsMenuClose);

        // Drag and drop reorder.
        if (editable) {
          bindDragDrop();
        }
      }

      // --- Drag & Drop ---

      function bindDragDrop() {
        var cards = el.querySelectorAll('[draggable="true"]');
        var dragSrcIndex = null;

        for (var i = 0; i < cards.length; i++) {
          cards[i].addEventListener('dragstart', function (e) {
            dragSrcIndex = parseInt(this.getAttribute('data-post-index'), 10);
            this.style.opacity = '0.5';
            e.dataTransfer.effectAllowed = 'move';
          });

          cards[i].addEventListener('dragover', function (e) {
            e.preventDefault();
            e.dataTransfer.dropEffect = 'move';
            this.classList.add('ring-2', 'ring-accent');
          });

          cards[i].addEventListener('dragleave', function () {
            this.classList.remove('ring-2', 'ring-accent');
          });

          cards[i].addEventListener('drop', function (e) {
            e.preventDefault();
            this.classList.remove('ring-2', 'ring-accent');
            var dropIndex = parseInt(this.getAttribute('data-post-index'), 10);
            if (dragSrcIndex !== null) movePost(dragSrcIndex, dropIndex);
          });

          cards[i].addEventListener('dragend', function () {
            this.style.opacity = '1';
          });
        }
      }

      // --- Helpers ---

      function findPost(id) {
        for (var i = 0; i < state.posts.length; i++) {
          if (state.posts[i].id === id) return state.posts[i];
        }
        return null;
      }

      function esc(s) { return Chronicle.escapeHtml(s); }

      // --- Init ---
      loadPosts();
    },

    destroy: function (el) {
      if (el._postsMenuClose) {
        document.removeEventListener('click', el._postsMenuClose);
        delete el._postsMenuClose;
      }
      if (el._postsEditorsOff) {
        el._postsEditorsOff();
        delete el._postsEditorsOff;
      }
      if (el._postsNoteLinksOff) {
        el._postsNoteLinksOff();
        delete el._postsNoteLinksOff;
      }
      el.innerHTML = '';
    }
  });
})();
