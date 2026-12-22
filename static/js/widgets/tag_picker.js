/**
 * tag_picker.js -- Chronicle Tag Picker Widget
 *
 * Displays entity tags as colored chips with a dropdown to add/remove/create tags.
 * Auto-mounted by boot.js on elements with data-widget="tag-picker".
 *
 * Config (from data-* attributes):
 *   data-tags-endpoint  - Tag list endpoint (GET), e.g. /campaigns/:id/tags
 *   data-entity-tags-endpoint - Entity tags endpoint (GET/PUT), e.g. /campaigns/:id/entities/:eid/tags
 *   data-editable        - "true" if user can modify tags (Scribe+)
 *   data-can-hide        - "true" if user can make a tag GM-only (owner, co-DM)
 *
 * Editable chips can be dragged (or moved with Alt+Arrow) into order, and the
 * order is saved: the first tag with a picture gives a page without its own
 * picture a stand-in. Clicking a chip opens its picture drawer, where the tag's
 * picture is uploaded or taken off.
 */
Chronicle.register('tag-picker', {
  init: function (el, config) {
    var state = {
      allTags: [],
      entityTags: [],
      isOpen: false,
      search: '',
      creating: false,
      createDmOnly: false,
      pictureFor: null, // id of the tag whose picture drawer is open
      busy: false
    };

    el._tagPickerState = state;

    // The page may have sent both lists with itself; then there is nothing
    // to wait for and nothing to land late. Otherwise fetch them in parallel.
    var first = Chronicle.firstPaint(el);
    if (first && Array.isArray(first.all) && Array.isArray(first.mine)) {
      state.allTags = first.all;
      state.entityTags = first.mine;
      render();
      Chronicle.drawn(el);
    } else {
      Promise.all([
        Chronicle.apiFetch(config.tagsEndpoint).then(function (r) { return r.json(); }),
        Chronicle.apiFetch(config.entityTagsEndpoint).then(function (r) { return r.json(); })
      ]).then(function (results) {
        state.allTags = results[0] || [];
        state.entityTags = results[1] || [];
        render();
        Chronicle.drawn(el);
      }).catch(function (err) {
        console.error('[tag-picker] Failed to load tags:', err);
        Chronicle.notify('Failed to load tags', 'error');
        Chronicle.drawn(el);
      });
    }

    function render() {
      el.innerHTML = '';
      // A page with no tags and nothing open is just an offer to add one;
      // the Annals page editor shows it only while editing.
      el.toggleAttribute('data-tp-empty', state.entityTags.length === 0 && !state.isOpen);

      var wrap = document.createElement('div');
      wrap.className = 'tp-wrap';

      // Render current tags as chips.
      state.entityTags.forEach(function (tag) {
        var chip = document.createElement('span');
        chip.className = 'tp-chip';
        if (window.ChronicleChip) window.ChronicleChip.paint(chip, tag.color);
        else chip.style.color = tag.color;
        if (tag.imagePath && tag.imageUrl) {
          var thumb = document.createElement('img');
          thumb.className = 'tp-chip-pic';
          thumb.src = tag.imageUrl;
          thumb.alt = '';
          chip.appendChild(thumb);
        }
        var label = document.createElement('span');
        label.textContent = tag.name;
        chip.appendChild(label);
        chip.setAttribute('data-tag-id', String(tag.id));

        // Show DM-only indicator for dm_only tags.
        if (tag.dmOnly) {
          chip.setAttribute('data-dm-only', '');
          var dmBadge = document.createElement('i');
          dmBadge.className = 'fa-solid fa-eye-slash tp-dm-badge cb-dm';
          dmBadge.title = (window.Chronicle && Chronicle.gmTerm ? Chronicle.gmTerm() : 'GM') + ' only';
          chip.appendChild(dmBadge);
        }

        if (config.editable) {
          chip.tabIndex = 0;
          chip.setAttribute('role', 'button');
          chip.setAttribute('aria-expanded', state.pictureFor === tag.id ? 'true' : 'false');
          chip.title = 'Drag to reorder. Click for its picture.';
          chip.addEventListener('click', function () {
            if (chip._dragged) { chip._dragged = false; return; }
            state.pictureFor = state.pictureFor === tag.id ? null : tag.id;
            render();
          });
          chip.addEventListener('keydown', function (e) {
            if (e.key === 'Enter' || e.key === ' ') {
              e.preventDefault();
              state.pictureFor = state.pictureFor === tag.id ? null : tag.id;
              render();
            } else if (e.altKey && (e.key === 'ArrowLeft' || e.key === 'ArrowRight')) {
              e.preventDefault();
              moveTag(tag.id, e.key === 'ArrowLeft' ? -1 : 1);
            }
          });
          dragChip(chip, wrap);
          var remove = document.createElement('span');
          remove.className = 'tp-chip-remove';
          remove.innerHTML = '&#10005;';
          remove.title = 'Remove tag';
          remove.addEventListener('click', function (e) {
            e.stopPropagation();
            removeTag(tag.id);
          });
          chip.appendChild(remove);
        }

        wrap.appendChild(chip);
      });

      // Add button (editable only).
      if (config.editable) {
        var addBtn = document.createElement('button');
        addBtn.className = 'tp-add-btn';
        addBtn.type = 'button';
        addBtn.innerHTML = '<i class="fa-solid fa-plus word-ic" style="font-size:10px"></i> ' + (state.entityTags.length === 0 ? 'Add a tag' : 'Tag');
        addBtn.addEventListener('click', function (e) {
          e.stopPropagation();
          state.isOpen = !state.isOpen;
          state.search = '';
          render();
          if (state.isOpen) {
            var input = el.querySelector('.tp-search');
            if (input) input.focus();
          }
        });
        wrap.appendChild(addBtn);
      }

      el.appendChild(wrap);

      if (config.editable && state.pictureFor !== null) {
        var open = state.entityTags.find(function (t) { return t.id === state.pictureFor; });
        if (open) el.appendChild(pictureDrawer(open));
        else state.pictureFor = null;
      }

      // Dropdown.
      if (state.isOpen && config.editable) {
        var dropdown = document.createElement('div');
        dropdown.className = 'tp-dropdown';

        var searchInput = document.createElement('input');
        searchInput.className = 'tp-search';
        searchInput.type = 'text';
        searchInput.placeholder = 'Search or create tag...';
        searchInput.value = state.search;
        searchInput.addEventListener('input', function () {
          state.search = searchInput.value;
          renderOptions();
        });
        searchInput.addEventListener('keydown', function (e) {
          if (e.key === 'Escape') {
            state.isOpen = false;
            render();
          } else if (e.key === 'Enter' && state.search.trim()) {
            e.preventDefault();
            // If search matches an existing tag, toggle it. Otherwise create.
            var match = filteredTags().find(function (t) {
              return t.name.toLowerCase() === state.search.trim().toLowerCase();
            });
            if (match) {
              toggleTag(match.id);
            } else {
              createTag(state.search.trim(), state.createDmOnly || false);
            }
          }
        });
        dropdown.appendChild(searchInput);

        var listEl = document.createElement('div');
        listEl.className = 'tp-list';
        dropdown.appendChild(listEl);

        wrap.appendChild(dropdown);

        renderOptions();

        function renderOptions() {
          listEl.innerHTML = '';
          var filtered = filteredTags();

          if (filtered.length === 0 && !state.search.trim()) {
            var empty = document.createElement('div');
            empty.className = 'tp-empty';
            empty.textContent = 'No tags yet';
            listEl.appendChild(empty);
          }

          filtered.forEach(function (tag) {
            var isSelected = state.entityTags.some(function (et) { return et.id === tag.id; });
            var option = document.createElement('div');
            option.className = 'tp-option';
            option.addEventListener('click', function () {
              toggleTag(tag.id);
            });

            var check = document.createElement('span');
            check.className = 'tp-option-check';
            check.innerHTML = isSelected ? '&#10003;' : '';
            option.appendChild(check);

            var dot = document.createElement('span');
            dot.className = 'tp-option-dot';
            dot.style.backgroundColor = tag.color;
            option.appendChild(dot);

            var label = document.createElement('span');
            label.textContent = tag.name;
            option.appendChild(label);

            // Show DM-only indicator in the option list.
            if (tag.dmOnly) {
              var dmLabel = document.createElement('span');
              dmLabel.className = 'tp-option-dm';
              dmLabel.innerHTML = '<i class="fa-solid fa-eye-slash"></i> ' + (window.Chronicle && Chronicle.gmTerm ? Chronicle.gmTerm() : 'GM');
              option.appendChild(dmLabel);
            }

            listEl.appendChild(option);
          });

          // "Create" option if search doesn't match any existing tag.
          var searchTerm = state.search.trim();
          if (searchTerm) {
            var exists = state.allTags.some(function (t) {
              return t.name.toLowerCase() === searchTerm.toLowerCase();
            });
            if (!exists) {
              // Only the owner and co-DMs may hide a tag; the server refuses
              // anyone else.
              if (config.canHide) {
                var dmRow = document.createElement('div');
                dmRow.className = 'tp-dm-row';
                var dmCheckLabel = document.createElement('label');
                var dmCheck = document.createElement('input');
                dmCheck.type = 'checkbox';
                dmCheck.checked = state.createDmOnly || false;
                dmCheck.addEventListener('change', function () {
                  state.createDmOnly = dmCheck.checked;
                });
                dmCheckLabel.appendChild(dmCheck);
                dmCheckLabel.appendChild(document.createTextNode(' ' + (window.Chronicle && Chronicle.gmTerm ? Chronicle.gmTerm() : 'GM') + ' only'));
                dmRow.appendChild(dmCheckLabel);
                listEl.appendChild(dmRow);
              }

              var createOption = document.createElement('div');
              createOption.className = 'tp-create';
              createOption.innerHTML = '<i class="fa-solid fa-plus word-ic" style="font-size:11px"></i> Create "' + Chronicle.escapeHtml(searchTerm) + '"';
              createOption.addEventListener('click', function () {
                createTag(searchTerm, state.createDmOnly || false);
              });
              listEl.appendChild(createOption);
            }
          }
        }

        // Close dropdown when clicking outside.
        setTimeout(function () {
          document.addEventListener('click', closeHandler);
        }, 0);
      }
    }

    function closeHandler(e) {
      if (!el.contains(e.target)) {
        state.isOpen = false;
        document.removeEventListener('click', closeHandler);
        el._tagPickerCloseHandler = null;
        render();
      }
    }

    // Store reference so destroy() can remove it if the widget is
    // torn down while the dropdown is still open.
    el._tagPickerCloseHandler = closeHandler;

    function filteredTags() {
      var term = state.search.toLowerCase();
      if (!term) return state.allTags;
      return state.allTags.filter(function (t) {
        return t.name.toLowerCase().indexOf(term) !== -1;
      });
    }

    function campaignId() {
      var m = (config.tagsEndpoint || '').match(/\/campaigns\/([^/]+)\//);
      return m ? m[1] : '';
    }

    // The drawer under the chips for one tag's picture.
    function pictureDrawer(tag) {
      var box = document.createElement('div');
      box.className = 'tp-pic-drawer';
      var head = document.createElement('div');
      head.className = 'tp-pic-head';
      if (tag.imagePath && tag.imageUrl) {
        var img = document.createElement('img');
        img.src = tag.imageUrl;
        img.alt = '';
        head.appendChild(img);
      }
      var words = document.createElement('div');
      var title = document.createElement('div');
      title.className = 'tp-pic-title';
      title.textContent = tag.imagePath ? 'Picture for “' + tag.name + '”' : '“' + tag.name + '” has no picture';
      words.appendChild(title);
      var line = document.createElement('div');
      line.className = 'tp-pic-line';
      line.textContent = 'Pages with this tag that have no picture of their own show it, here and on their Foundry token after its next sync. If a page has several tags with pictures, the first one is used.';
      words.appendChild(line);
      var acts = document.createElement('div');
      acts.className = 'tp-pic-acts';
      var file = document.createElement('input');
      file.type = 'file';
      file.accept = 'image/*';
      file.hidden = true;
      file.addEventListener('change', function () {
        if (file.files && file.files[0]) uploadPicture(tag, file.files[0]);
      });
      var up = document.createElement('button');
      up.type = 'button';
      up.className = 'tp-pic-word';
      up.textContent = state.busy ? 'Uploading…' : (tag.imagePath ? 'Change picture' : 'Upload a picture');
      up.disabled = state.busy;
      up.addEventListener('click', function () { file.click(); });
      acts.appendChild(up);
      acts.appendChild(file);
      if (tag.imagePath) {
        var rm = document.createElement('button');
        rm.type = 'button';
        rm.className = 'tp-pic-word';
        rm.textContent = 'Remove picture';
        rm.disabled = state.busy;
        rm.addEventListener('click', function () { setPicture(tag, ''); });
        acts.appendChild(rm);
      }
      words.appendChild(acts);
      head.appendChild(words);
      box.appendChild(head);
      return box;
    }

    function uploadPicture(tag, f) {
      state.busy = true;
      render();
      var fd = new FormData();
      fd.append('file', f);
      fd.append('usage_type', 'entity_image');
      if (campaignId()) fd.append('campaign_id', campaignId());
      var csrf = (Chronicle.getCsrf && Chronicle.getCsrf()) || config.csrfToken || '';
      fetch('/media/upload', { method: 'POST', body: fd, credentials: 'same-origin', headers: { 'Accept': 'application/json', 'X-CSRF-Token': csrf } })
        .then(function (r) {
          return r.json().catch(function () { return {}; }).then(function (b) {
            if (!r.ok || !b.id) throw new Error(b.message || 'The upload did not go through.');
            return b.id;
          });
        })
        .then(function (id) { setPicture(tag, id); })
        .catch(function (err) {
          state.busy = false;
          render();
          Chronicle.notify((err && err.message) || 'The upload did not go through.', 'error');
        });
    }

    // The tag update is partial: only the picture changes (name is required).
    function setPicture(tag, id) {
      state.busy = true;
      Chronicle.apiFetch(config.tagsEndpoint + '/' + tag.id, { method: 'PUT', body: { name: tag.name, imagePath: id } })
        .then(function (r) {
          return r.json().catch(function () { return {}; }).then(function (b) {
            if (!r.ok) throw new Error(b.message || 'The picture was not saved.');
            return b;
          });
        })
        .then(function (saved) {
          [state.entityTags, state.allTags].forEach(function (list) {
            list.forEach(function (t) {
              if (t.id === tag.id) { t.imagePath = saved.imagePath || ''; t.imageUrl = saved.imageUrl || ''; }
            });
          });
          state.busy = false;
          render();
          Chronicle.notify(id ? 'Picture saved. Reload to see it on pages without one.' : 'Picture removed.', 'success');
        })
        .catch(function (err) {
          state.busy = false;
          render();
          Chronicle.notify((err && err.message) || 'The picture was not saved.', 'error');
        });
    }

    function moveTag(tagId, step) {
      var ids = state.entityTags.map(function (t) { return t.id; });
      var i = ids.indexOf(tagId), j = i + step;
      if (i < 0 || j < 0 || j >= ids.length) return;
      ids.splice(j, 0, ids.splice(i, 1)[0]);
      saveEntityTags(ids, tagId);
    }

    // Drag a chip along the row with the pointer (mouse, pen or finger). A
    // move under 6px is a click; a drop saves the new order.
    function dragChip(chip, row) {
      chip.addEventListener('pointerdown', function (e) {
        if (e.button !== 0 || e.target.closest('.tp-chip-remove')) return;
        var sx = e.clientX, sy = e.clientY, moving = false;
        function move(ev) {
          if (!moving) {
            if (Math.abs(ev.clientX - sx) + Math.abs(ev.clientY - sy) < 6) return;
            moving = true;
            chip.classList.add('is-dragging');
            try { chip.setPointerCapture(e.pointerId); } catch (_) { /* older browsers */ }
          }
          ev.preventDefault();
          var others = Array.prototype.filter.call(row.querySelectorAll('.tp-chip'), function (c) { return c !== chip; });
          var before = null;
          for (var k = 0; k < others.length; k++) {
            var b = others[k].getBoundingClientRect();
            var sameLine = ev.clientY >= b.top && ev.clientY <= b.bottom;
            if ((sameLine && ev.clientX < b.left + b.width / 2) || ev.clientY < b.top) { before = others[k]; break; }
          }
          if (before) row.insertBefore(chip, before);
          else if (others.length) row.insertBefore(chip, others[others.length - 1].nextSibling);
        }
        function up() {
          document.removeEventListener('pointermove', move);
          document.removeEventListener('pointerup', up);
          document.removeEventListener('pointercancel', up);
          if (!moving) return;
          chip.classList.remove('is-dragging');
          chip._dragged = true;
          setTimeout(function () { chip._dragged = false; }, 0);
          var ids = Array.prototype.map.call(row.querySelectorAll('.tp-chip'), function (c) { return Number(c.getAttribute('data-tag-id')); });
          var was = state.entityTags.map(function (t) { return t.id; });
          if (ids.join(',') !== was.join(',')) saveEntityTags(ids);
        }
        document.addEventListener('pointermove', move);
        document.addEventListener('pointerup', up);
        document.addEventListener('pointercancel', up);
      });
    }

    function toggleTag(tagId) {
      var isSelected = state.entityTags.some(function (t) { return t.id === tagId; });
      var newIds;
      if (isSelected) {
        newIds = state.entityTags.filter(function (t) { return t.id !== tagId; }).map(function (t) { return t.id; });
      } else {
        newIds = state.entityTags.map(function (t) { return t.id; }).concat([tagId]);
      }
      saveEntityTags(newIds);
    }

    function removeTag(tagId) {
      var newIds = state.entityTags.filter(function (t) { return t.id !== tagId; }).map(function (t) { return t.id; });
      saveEntityTags(newIds);
    }

    function saveEntityTags(tagIds, focusId) {
      Chronicle.apiFetch(config.entityTagsEndpoint, {
        method: 'PUT',
        body: { tagIds: tagIds }
      })
        .then(function (r) {
          if (!r.ok) throw new Error('Failed to update tags');
          return r.json();
        })
        .then(function (updatedTags) {
          state.entityTags = updatedTags || [];
          render();
          if (focusId) {
            var again = el.querySelector('.tp-chip[data-tag-id="' + focusId + '"]');
            if (again) again.focus();
          }
        })
        .catch(function (err) {
          console.error('[tag-picker] Failed to save tags:', err);
          Chronicle.notify('Failed to save tags', 'error');
          // A dragged chip must not stay where the save didn't put it.
          render();
        });
    }

    function createTag(name, dmOnly) {
      if (state.creating) return;
      state.creating = true;

      // No colour: a new tag follows the campaign's Tags and marks colour,
      // and the server answers with that colour filled in.
      Chronicle.apiFetch(config.tagsEndpoint, {
        method: 'POST',
        body: { name: name, dmOnly: !!dmOnly }
      })
        .then(function (r) {
          if (!r.ok) throw new Error('Failed to create tag');
          return r.json();
        })
        .then(function (newTag) {
          state.allTags.push(newTag);
          state.search = '';
          state.creating = false;
          state.createDmOnly = false;
          // Immediately add the new tag to the entity.
          var newIds = state.entityTags.map(function (t) { return t.id; }).concat([newTag.id]);
          saveEntityTags(newIds);
        })
        .catch(function (err) {
          console.error('[tag-picker] Failed to create tag:', err);
          Chronicle.notify('Failed to create tag', 'error');
          state.creating = false;
        });
    }

  },

  destroy: function (el) {
    // Remove click-outside handler if dropdown was open during destroy.
    if (el._tagPickerCloseHandler) {
      document.removeEventListener('click', el._tagPickerCloseHandler);
      delete el._tagPickerCloseHandler;
    }
    el.innerHTML = '';
    delete el._tagPickerState;
  }
});
