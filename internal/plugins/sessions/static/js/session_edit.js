/**
 * Session edit dialog
 *
 * Save in a game night's edit dialog (editSessionModal in sessions.templ):
 * reads the form, sends the partial update to the night's data-url and reloads
 * on success. Mounted by data-widget="session-edit" on the
 * dialog and loaded on sight, so it works whether the page was loaded directly
 * or reached by a boosted swap, where a script tag in the page is stripped.
 */
(function () {
  'use strict';

  function val(root, id) {
    var el = root.querySelector('[data-se="' + id + '"]');
    return el ? el.value : '';
  }

  function save(root, btn) {
    var name = val(root, 'name').trim();
    if (!name) {
      Chronicle.notify('Session name is required', 'error');
      return;
    }
    var recurring = root.querySelector('[data-se="recurring"]');
    var recType = root.querySelector('[data-se="recurrence-type"]');
    var recInterval = root.querySelector('[data-se="recurrence-interval"]');
    var recEnd = root.querySelector('[data-se="recurrence-end"]');

    var body = {
      name: name,
      summary: val(root, 'summary') || null,
      scheduled_date: val(root, 'date') || null,
      scheduled_time: val(root, 'time') || null,
      status: val(root, 'status'),
      is_recurring: !!(recurring && recurring.checked)
    };
    if (body.is_recurring && recType) {
      body.recurrence_type = recType.value || null;
      body.recurrence_interval = recInterval ? parseInt(recInterval.value, 10) || 0 : 0;
      body.recurrence_end_date = recEnd ? (recEnd.value || null) : null;
    }

    btn.disabled = true;
    btn.innerHTML = '<i class="fa-solid fa-spinner fa-spin text-xs mr-1"></i> Saving...';
    Chronicle.apiFetch(root.getAttribute('data-url'), { method: 'PUT', body: body })
      .then(function (res) {
        if (res.ok) {
          location.reload();
          return;
        }
        res.json().then(function (d) {
          Chronicle.notify(d.message || d.error || 'Failed to update session', 'error');
        }).catch(function () {
          Chronicle.notify('Failed to update session', 'error');
        });
      })
      .catch(function () {
        Chronicle.notify('Failed to update session', 'error');
      })
      .finally(function () {
        btn.disabled = false;
        btn.innerHTML = '<i class="fa-solid fa-check mr-1"></i> Save changes';
      });
  }

  Chronicle.register('session-edit', {
    init: function (root) {
      var btn = root.querySelector('[data-se="save"]');
      if (!btn) return;
      root._sessionEditSave = function () { save(root, btn); };
      btn.addEventListener('click', root._sessionEditSave);
    },
    destroy: function (root) {
      var btn = root.querySelector('[data-se="save"]');
      if (btn && root._sessionEditSave) btn.removeEventListener('click', root._sessionEditSave);
      root._sessionEditSave = null;
    }
  });
})();
