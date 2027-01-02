/**
 * A night's picture
 *
 * The row under a night's recap (night_picture.templ). Uploading is the shared
 * image-upload widget's; this saves a picture chosen from the campaign and
 * takes the present one off. Taking it off deletes nothing: the picture stays
 * in the campaign, so there is no question to answer first.
 */
(function () {
  'use strict';

  function save(root, id, done) {
    if (root._npBusy) return;
    root._npBusy = true;
    Chronicle.apiFetch(root.getAttribute('data-url'), { method: 'PUT', body: { image_path: id } })
      .then(function (res) {
        if (res.ok) {
          Chronicle.notify(done, 'success');
          // A page that can redraw the night itself cancels the reload, which
          // would lose whatever is being written there.
          var redrawn = !root.dispatchEvent(new CustomEvent('chronicle:picture-saved', { bubbles: true, cancelable: true }));
          if (redrawn) root._npBusy = false;
          else setTimeout(function () { window.location.reload(); }, 700);
          return null;
        }
        return res.json().catch(function () { return {}; }).then(function (body) {
          throw new Error(body.message || 'The picture could not be saved.');
        });
      })
      .catch(function (err) {
        root._npBusy = false;
        Chronicle.notify((err && err.message) || 'The picture could not be saved.', 'error');
      });
  }

  Chronicle.register('night-picture', {
    init: function (root) {
      root._npPick = function (e) { if (e.detail && e.detail.id) save(root, e.detail.id, 'Picture changed.'); };
      root._npClick = function (e) {
        if (e.target.closest('[data-np-remove]')) save(root, '', 'Taken off this night. It is still in the campaign.');
      };
      var choose = root.querySelector('[data-np-choose]');
      if (choose) choose.addEventListener('media-picker:select', root._npPick);
      root.addEventListener('click', root._npClick);
    },
    destroy: function (root) {
      var choose = root.querySelector('[data-np-choose]');
      if (choose) choose.removeEventListener('media-picker:select', root._npPick);
      root.removeEventListener('click', root._npClick);
      root._npPick = root._npClick = null;
    }
  });
})();
