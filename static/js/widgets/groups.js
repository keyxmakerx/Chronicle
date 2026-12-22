/**
 * groups.js -- Chronicle Campaign Groups Management Widget
 *
 * Full CRUD for campaign groups: create, rename, delete groups and
 * add/remove members. Auto-mounted by boot.js on elements with
 * data-widget="groups".
 *
 * Config (from data-* attributes):
 *   data-campaign-id     - Campaign ID
 *   data-csrf            - CSRF token for mutating requests
 *   data-groups-endpoint - Groups API base URL, e.g. /campaigns/:id/groups
 *   data-members-json    - JSON array of campaign members
 */
Chronicle.register('groups', {
  init: function (el, config) {
    var state = {
      groups: [],
      members: [],
      loading: true,
      error: null,
      editingGroup: null, // group ID being edited
      expandedGroup: null // group ID whose members are shown
    };

    // apiFetch resolves to the raw Response: unwrap it, and turn an error
    // status into a rejection carrying the server's message.
    function readJSON(resp) {
      if (resp.status === 204) return null;
      return resp.json().catch(function () { return null; }).then(function (data) {
        if (!resp.ok) throw new Error((data && data.message) || 'Request failed (' + resp.status + ')');
        return data;
      });
    }

    try {
      state.members = JSON.parse(config.membersJson || '[]');
    } catch (e) {
      state.members = [];
    }

    var csrf = config.csrf || '';
    var endpoint = config.groupsEndpoint || '';

    function loadGroups() {
      state.loading = true;
      state.error = null;
      render();
      Chronicle.apiFetch(endpoint).then(readJSON).then(function (data) {
        state.groups = data.groups || [];
        state.loading = false;
        render();
      }).catch(function (err) {
        state.error = err.message;
        state.loading = false;
        render();
      });
    }

    // --- Render ---

    function render() {
      var html = '';

      if (state.loading) {
        html = '<div class="text-fg-muted text-sm py-8 text-center">Loading groups…</div>';
        el.innerHTML = html;
        return;
      }

      if (state.error) {
        html += '<div class="alert-error mb-4" role="alert">' + Chronicle.escapeHtml(state.error) + '</div>';
      }

      // Create group form.
      html += '<div class="card p-4 mb-4">';
      html += '<h2 class="text-sm font-semibold text-fg mb-3">New group</h2>';
      html += '<div class="flex flex-col items-stretch gap-3 sm:flex-row sm:items-end">';
      html += '<div class="flex-1">';
      html += '<label for="grp-new-name" class="block text-xs font-medium text-fg-body mb-1">Name</label>';
      html += '<input type="text" id="grp-new-name" class="input w-full" placeholder="The night watch" maxlength="100"/>';
      html += '</div>';
      html += '<div class="flex-1">';
      html += '<label for="grp-new-desc" class="block text-xs font-medium text-fg-body mb-1">Description <span class="text-fg-muted">(optional)</span></label>';
      html += '<input type="text" id="grp-new-desc" class="input w-full" maxlength="500"/>';
      html += '</div>';
      html += '<button type="button" class="btn-primary text-sm" data-action="create">Create group</button>';
      html += '</div>';
      html += '</div>';

      // Groups list.
      if (state.groups.length === 0) {
        html += '<p class="text-sm text-fg-muted">No groups yet.</p>';
      } else {
        for (var i = 0; i < state.groups.length; i++) {
          html += renderGroup(state.groups[i]);
        }
      }

      el.innerHTML = html;
      bindEvents();
    }

    function renderGroup(group) {
      var isExpanded = state.expandedGroup === group.id;
      var isEditing = state.editingGroup === group.id;
      var memberCount = group.members ? group.members.length : 0;

      var html = '<div class="card mb-3 overflow-hidden" data-group-id="' + group.id + '">';

      // Header row.
      html += '<div class="flex items-center justify-between px-4 py-3 bg-surface-alt border-b border-edge">';
      if (isEditing) {
        html += '<div class="flex items-center gap-2 flex-1">';
        html += '<input type="text" class="input text-sm flex-1" data-edit-name value="' + Chronicle.escapeAttr(group.name) + '" maxlength="100"/>';
        html += '<input type="text" class="input text-sm flex-1" data-edit-desc value="' + Chronicle.escapeAttr(group.description || '') + '" placeholder="Description"/>';
        html += '<button class="text-xs text-accent hover:text-accent-hover" data-action="save-edit" data-gid="' + group.id + '">Save</button>';
        html += '<button class="text-xs text-fg-muted hover:text-fg" data-action="cancel-edit">Cancel</button>';
        html += '</div>';
      } else {
        html += '<button type="button" class="flex flex-wrap items-baseline gap-x-3 gap-y-0.5 min-w-0 flex-1 text-left" aria-expanded="' + isExpanded + '" data-action="toggle" data-gid="' + group.id + '">';
        html += '<i class="fa-solid fa-chevron-' + (isExpanded ? 'down' : 'right') + ' text-xs text-fg-muted w-3" aria-hidden="true"></i>';
        html += '<span class="font-medium text-fg text-sm">' + Chronicle.escapeHtml(group.name) + '</span>';
        html += '<span class="text-xs text-fg-muted">' + memberCount + (memberCount === 1 ? ' member' : ' members') + '</span>';
        if (group.description) {
          html += '<span class="text-fg-secondary text-xs">' + Chronicle.escapeHtml(group.description) + '</span>';
        }
        html += '</button>';
        html += '<div class="flex items-center gap-3 shrink-0">';
        html += '<button type="button" class="text-xs text-fg-muted hover:text-fg" data-action="edit" data-gid="' + group.id + '" title="Rename" aria-label="Rename ' + Chronicle.escapeAttr(group.name) + '"><i class="fa-solid fa-pen text-xs"></i></button>';
        html += '<button type="button" class="text-xs text-fg-muted hover:text-fg" data-action="delete" data-gid="' + group.id + '" data-gname="' + Chronicle.escapeAttr(group.name) + '" title="Delete" aria-label="Delete ' + Chronicle.escapeAttr(group.name) + '"><i class="fa-solid fa-trash text-xs"></i></button>';
        html += '</div>';
      }
      html += '</div>';

      // Expanded member panel.
      if (isExpanded) {
        html += '<div class="px-4 py-3">';

        // Add member dropdown.
        var availableMembers = getAvailableMembers(group);
        if (availableMembers.length > 0) {
          html += '<div class="flex items-center gap-2 mb-3">';
          html += '<select class="input text-sm flex-1 min-w-0" data-member-select aria-label="Add a member">';
          html += '<option value="">Add a member…</option>';
          for (var j = 0; j < availableMembers.length; j++) {
            var am = availableMembers[j];
            html += '<option value="' + Chronicle.escapeAttr(am.user_id) + '">' + Chronicle.escapeHtml(am.display_name) + (am.email ? ' (' + Chronicle.escapeHtml(am.email) + ')' : '') + ', ' + Chronicle.escapeHtml(am.role) + '</option>';
          }
          html += '</select>';
          html += '<button class="btn-primary text-xs" data-action="add-member" data-gid="' + group.id + '">Add</button>';
          html += '</div>';
        }

        // Current members.
        if (memberCount > 0) {
          html += '<div class="divide-y divide-edge">';
          for (var k = 0; k < group.members.length; k++) {
            var gm = group.members[k];
            html += '<div class="flex items-center justify-between py-2">';
            html += '<div>';
            html += '<span class="text-sm text-fg">' + Chronicle.escapeHtml(gm.display_name) + '</span>';
            html += '<span class="text-xs text-fg-secondary ml-2">' + Chronicle.escapeHtml(gm.email) + '</span>';
            html += '<span class="ml-2 text-xs text-fg-muted">' + Chronicle.escapeHtml(roleName(gm)) + '</span>';
            html += '</div>';
            html += '<button type="button" class="text-xs text-fg-muted hover:text-fg" data-action="remove-member" data-gid="' + group.id + '" data-uid="' + Chronicle.escapeAttr(gm.user_id) + '" title="Remove from the group" aria-label="Remove ' + Chronicle.escapeAttr(gm.display_name) + ' from the group"><i class="fa-solid fa-xmark"></i></button>';
            html += '</div>';
          }
          html += '</div>';
        } else {
          html += '<div class="text-sm text-fg-muted py-2">No members in this group yet.</div>';
        }

        html += '</div>';
      }

      html += '</div>';
      return html;
    }

    // A group's members carry their role as a number; its name comes with the
    // campaign's member list.
    function roleName(member) {
      var hit = state.members.filter(function (m) { return m.user_id === member.user_id; })[0];
      return hit ? hit.role : '';
    }

    function getAvailableMembers(group) {
      var memberIds = {};
      if (group.members) {
        for (var i = 0; i < group.members.length; i++) {
          memberIds[group.members[i].user_id] = true;
        }
      }
      var available = [];
      for (var j = 0; j < state.members.length; j++) {
        if (!memberIds[state.members[j].user_id]) {
          available.push(state.members[j]);
        }
      }
      return available;
    }

    // --- Event binding ---

    function bindEvents() {
      el.addEventListener('click', handleClick);
    }

    function handleClick(e) {
      var btn = e.target.closest('[data-action]');
      if (!btn) return;

      var action = btn.getAttribute('data-action');
      var gid = btn.getAttribute('data-gid');

      switch (action) {
        case 'create':
          createGroup();
          break;
        case 'toggle':
          toggleGroup(parseInt(gid, 10));
          break;
        case 'edit':
          state.editingGroup = parseInt(gid, 10);
          render();
          break;
        case 'cancel-edit':
          state.editingGroup = null;
          render();
          break;
        case 'save-edit':
          saveGroupEdit(parseInt(gid, 10));
          break;
        case 'delete':
          deleteGroup(parseInt(gid, 10), btn.getAttribute('data-gname'), btn);
          break;
        case 'add-member':
          addMember(parseInt(gid, 10));
          break;
        case 'remove-member':
          removeMember(parseInt(gid, 10), btn.getAttribute('data-uid'));
          break;
      }
    }

    // --- Actions ---

    function createGroup() {
      var nameInput = el.querySelector('#grp-new-name');
      var descInput = el.querySelector('#grp-new-desc');
      var name = nameInput ? nameInput.value.trim() : '';
      if (!name) {
        state.error = 'Group name is required.';
        render();
        return;
      }
      var desc = descInput ? descInput.value.trim() : '';
      var body = { name: name };
      if (desc) body.description = desc;

      state.error = null;
      Chronicle.apiFetch(endpoint, { method: 'POST', body: body }).then(readJSON)
        .then(function () {
          loadGroups();
        })
        .catch(function (err) {
          state.error = err.message;
          render();
        });
    }

    function toggleGroup(gid) {
      if (state.expandedGroup === gid) {
        state.expandedGroup = null;
        render();
        return;
      }
      // Load members for this group.
      state.expandedGroup = gid;
      Chronicle.apiFetch(endpoint + '/' + gid).then(readJSON).then(function (data) {
        // Update group in state with members.
        for (var i = 0; i < state.groups.length; i++) {
          if (state.groups[i].id === gid) {
            state.groups[i].members = data.members || [];
            break;
          }
        }
        render();
      }).catch(function (err) {
        state.error = err.message;
        render();
      });
    }

    function saveGroupEdit(gid) {
      var card = el.querySelector('[data-group-id="' + gid + '"]');
      if (!card) return;
      var nameInput = card.querySelector('[data-edit-name]');
      var descInput = card.querySelector('[data-edit-desc]');
      var name = nameInput ? nameInput.value.trim() : '';
      if (!name) {
        state.error = 'Group name is required.';
        render();
        return;
      }
      var desc = descInput ? descInput.value.trim() : '';
      var body = { name: name };
      if (desc) body.description = desc;
      else body.description = null;

      state.editingGroup = null;
      Chronicle.apiFetch(endpoint + '/' + gid, { method: 'PUT', body: body }).then(readJSON)
        .then(function () {
          loadGroups();
        })
        .catch(function (err) {
          state.error = err.message;
          render();
        });
    }

    function deleteGroup(gid, gname, anchor) {
      Chronicle.askHere(anchor, {
        ask: 'Delete group “' + (gname || 'this group') + '”?',
        detail: 'Pages shared with this group will no longer be shared with its members. The members stay in the campaign.',
        yes: 'Delete the group',
        onYes: function () {
          Chronicle.apiFetch(endpoint + '/' + gid, { method: 'DELETE' }).then(readJSON)
            .then(function () {
              if (state.expandedGroup === gid) state.expandedGroup = null;
              loadGroups();
            })
            .catch(function (err) {
              state.error = err.message;
              render();
            });
        }
      });
    }

    function addMember(gid) {
      var card = el.querySelector('[data-group-id="' + gid + '"]');
      if (!card) return;
      var select = card.querySelector('[data-member-select]');
      if (!select || !select.value) return;
      var uid = select.value;

      Chronicle.apiFetch(endpoint + '/' + gid + '/members', {
        method: 'POST',
        body: { user_id: uid }
      }).then(readJSON).then(function (data) {
        // Update members in state.
        for (var i = 0; i < state.groups.length; i++) {
          if (state.groups[i].id === gid) {
            state.groups[i].members = data.members || [];
            break;
          }
        }
        render();
      }).catch(function (err) {
        state.error = err.message;
        render();
      });
    }

    function removeMember(gid, uid) {
      Chronicle.apiFetch(endpoint + '/' + gid + '/members/' + uid, { method: 'DELETE' }).then(readJSON)
        .then(function () {
          // Remove from local state.
          for (var i = 0; i < state.groups.length; i++) {
            if (state.groups[i].id === gid && state.groups[i].members) {
              state.groups[i].members = state.groups[i].members.filter(function (m) {
                return m.user_id !== uid;
              });
              break;
            }
          }
          render();
        })
        .catch(function (err) {
          state.error = err.message;
          render();
        });
    }

    // Initial load.
    loadGroups();

    // Store cleanup ref.
    el._groupsCleanup = function () {
      el.removeEventListener('click', handleClick);
    };
  },

  destroy: function (el) {
    if (el._groupsCleanup) {
      el._groupsCleanup();
      delete el._groupsCleanup;
    }
  }
});
