/**
 * shop_inventory.js -- Chronicle Shop Inventory Widget
 *
 * Displays a shop's inventory as a list of items with price, quantity, and
 * stock controls. Items can be entity relations (type "sells") or custom
 * items (name stored in relation metadata, no linked entity page).
 *
 * Mount via:
 *   <div data-widget="shop_inventory"
 *        data-relations-endpoint="/campaigns/:id/entities/:eid/relations"
 *        data-entity-search-endpoint="/campaigns/:id/entities/search"
 *        data-quick-create-endpoint="/campaigns/:id/entities/quick-create"
 *        data-campaign-url="/campaigns/:id"
 *        data-editable="true"
 *        data-owner="true"
 *        data-director="true"
 *        data-csrf-token="..."
 *   ></div>
 */
Chronicle.register('shop_inventory', {
  init: function (el) {
    var relationsEndpoint = el.dataset.relationsEndpoint;
    var entitySearchEndpoint = el.dataset.entitySearchEndpoint;
    var quickCreateEndpoint = el.dataset.quickCreateEndpoint;
    var campaignUrl = el.dataset.campaignUrl;
    var editable = el.dataset.editable === 'true';
    // Only the campaign Owner sets how many places today's shelf has.
    var isOwner = el.dataset.owner === 'true';
    // The Director is the owner or a co-DM: they fill shelves and see which
    // goods are shop goods.
    var isDirector = el.dataset.director === 'true' || isOwner;
    var csrfToken = el.dataset.csrfToken || '';

    // Transaction endpoints derive from the campaign URL.
    var txEndpoint = campaignUrl + '/armory/transactions';
    var shopId = ((relationsEndpoint || '').match(/\/entities\/([^/]+)\/relations/) || [])[1] || '';
    var todayEndpoint = campaignUrl + '/armory/shops/' + shopId + '/today';

    // Internal state.
    var state = {
      items: [],
      loading: true,
      addMode: false,
      showTransactions: false,
      transactions: [],
      txLoading: false,
      searchQuery: '',
      searchResults: [],
      searchTimer: null,
      entityTypes: [],
      // The shop page's local words, so a reader sees the coin's local name.
      words: {},
      // Today's shelf from the armory ({spots, hoursToDawn, pool, today}),
      // or null when the armory is off or could not be read.
      today: null,
      // Fill the shelves: the open draft sheet, the last Keep (for Undo) and
      // the listings it made (they glow once).
      fill: null,
      kept: null,
      fresh: {},
    };
    el._shopState = state;

    // --- Render ---

    function render() {
      // Remove old content.
      while (el.firstChild) el.removeChild(el.firstChild);

      var wrapper = document.createElement('div');
      wrapper.className = 'shop-inv';

      // Header.
      var header = document.createElement('div');
      header.className = 'shop-inv-header';
      var title = document.createElement('h3');
      title.appendChild(document.createTextNode('Stock '));
      var pill = document.createElement('span');
      pill.className = 'shop-inv-pill';
      pill.textContent = String(state.items.length);
      title.appendChild(pill);
      header.appendChild(title);
      var spacer = document.createElement('span');
      spacer.className = 'shop-inv-sp';
      header.appendChild(spacer);

      if (editable) {
        var addBtn = document.createElement('button');
        addBtn.type = 'button';
        addBtn.className = 'shop-inv-link';
        addBtn.textContent = 'Add a good';
        addBtn.setAttribute('aria-expanded', state.addMode ? 'true' : 'false');
        addBtn.onclick = function () {
          state.addMode = !state.addMode;
          state.searchQuery = '';
          state.searchResults = [];
          render();
        };
        header.appendChild(addBtn);
      }
      // Only the Director fills shelves; the sheet drapes over the list.
      if (isDirector && !state.loading && !state.failed) {
        var fillBtn = document.createElement('button');
        fillBtn.type = 'button';
        fillBtn.className = 'btn-secondary shop-inv-fill-btn';
        fillBtn.textContent = 'Fill the shelves';
        fillBtn.setAttribute('aria-expanded', state.fill ? 'true' : 'false');
        fillBtn.onclick = function () { if (state.fill) closeFill(); else openFill(); };
        header.appendChild(fillBtn);
      }
      wrapper.appendChild(header);
      if (isDirector && state.kept) wrapper.appendChild(renderKept());
      if (state.fill) wrapper.appendChild(state.fill.slot);

      // Add item panel.
      if (state.addMode && editable) {
        wrapper.appendChild(renderAddPanel());
      }

      // Items list.
      if (state.loading) {
        var loading = document.createElement('div');
        loading.className = 'shop-inv-empty';
        loading.textContent = 'Loading stock\u2026';
        wrapper.appendChild(loading);
      } else if (state.failed) {
        // A failed read is not an empty shop: saying "no items" would invite
        // a Scribe to stock it again.
        var bad = document.createElement('div');
        bad.className = 'shop-inv-empty';
        bad.setAttribute('role', 'alert');
        bad.textContent = 'The stock couldn’t be loaded. ';
        var again = document.createElement('button');
        again.type = 'button';
        again.className = 'shop-inv-link';
        again.textContent = 'Try again';
        again.onclick = function () { state.loading = true; state.failed = false; render(); loadInventory(); };
        bad.appendChild(again);
        wrapper.appendChild(bad);
      } else if (state.items.length === 0) {
        var empty = document.createElement('div');
        empty.className = 'shop-inv-empty';
        empty.textContent = editable ? (isDirector ? 'Nothing for sale yet. Add a good, or fill the shelves.' : 'Nothing for sale yet. Add a good.') : 'This shop has no items.';
        wrapper.appendChild(empty);
      } else {
        if (editable) {
          var shelfRow = renderShelfRow();
          if (shelfRow) wrapper.appendChild(shelfRow);
        }
        var list = document.createElement('div');
        list.className = 'shop-inv-list';
        var shown = editable ? state.items : state.items.filter(function (it) { return todayState(it) !== 'away'; });
        for (var i = 0; i < shown.length; i++) {
          list.appendChild(renderItem(shown[i]));
        }
        wrapper.appendChild(list);
      }

      // Transaction history section.
      if (editable) {
        var txToggle = document.createElement('button');
        txToggle.type = 'button';
        txToggle.className = 'shop-inv-link';
        txToggle.textContent = state.showTransactions ? 'Hide transactions' : 'Transactions';
        txToggle.onclick = function () {
          state.showTransactions = !state.showTransactions;
          if (state.showTransactions && state.transactions.length === 0) {
            loadTransactions();
          }
          render();
        };
        header.appendChild(txToggle);
      }

      if (state.showTransactions) {
        wrapper.appendChild(renderTransactionSection());
      }

      el.appendChild(wrapper);
    }

    function renderTransactionSection() {
      var section = document.createElement('div');
      section.className = 'shop-inv-tx-section';

      var title = document.createElement('div');
      title.className = 'shop-inv-tx-title';
      title.textContent = 'Recent Transactions';
      section.appendChild(title);

      if (state.txLoading) {
        var loading = document.createElement('div');
        loading.className = 'shop-inv-empty';
        loading.textContent = 'Loading transactions...';
        section.appendChild(loading);
      } else if (state.transactions.length === 0) {
        var empty = document.createElement('div');
        empty.className = 'shop-inv-empty';
        empty.textContent = 'No transactions recorded.';
        section.appendChild(empty);
      } else {
        var list = document.createElement('div');
        list.className = 'shop-inv-tx-list';
        for (var i = 0; i < state.transactions.length; i++) {
          list.appendChild(renderTransactionRow(state.transactions[i]));
        }
        section.appendChild(list);
      }
      return section;
    }

    function renderTransactionRow(tx) {
      var row = document.createElement('div');
      row.className = 'shop-inv-tx-row';

      var typeSpan = document.createElement('span');
      typeSpan.className = 'shop-inv-tx-type ' + (tx.transaction_type || '');
      typeSpan.textContent = tx.transaction_type || 'unknown';
      row.appendChild(typeSpan);

      var detail = document.createElement('span');
      detail.className = 'shop-inv-tx-detail';
      var parts = [];
      if (tx.item_name) parts.push(tx.item_name);
      if (tx.quantity > 1) parts.push('x' + tx.quantity);
      if (tx.buyer_name) parts.push('\u2192 ' + tx.buyer_name);
      detail.textContent = parts.join(' ');
      row.appendChild(detail);

      if (tx.price_paid) {
        var price = document.createElement('span');
        price.className = 'shop-inv-tx-price';
        price.textContent = tx.price_paid;
        row.appendChild(price);
      }

      var date = document.createElement('span');
      date.className = 'shop-inv-tx-date';
      date.textContent = formatTxDate(tx.created_at);
      row.appendChild(date);

      return row;
    }

    function formatTxDate(isoStr) {
      if (!isoStr) return '';
      try {
        var d = new Date(isoStr);
        return d.toLocaleDateString(undefined, { month: 'short', day: 'numeric' });
      } catch (e) {
        return '';
      }
    }

    // 'out' for a good on today's shelf, 'away' for one that can turn up but
    // is not out today, '' for an everyday good or when the shelf is unknown.
    function todayState(item) {
      var t = state.today, id = Number(item.id);
      if (!t || !Array.isArray(t.pool) || t.pool.indexOf(id) < 0) return '';
      return (t.today || []).indexOf(id) >= 0 ? 'out' : 'away';
    }

    // The editors' line about today's shelf: how many places change each day
    // (the Owner can change it), shown once a good is marked for the shelf.
    function renderShelfRow() {
      var marked = state.items.some(function (it) { return it.metadata && it.metadata.today === true; });
      if (!marked) return null;
      var row = document.createElement('div');
      row.className = 'shop-inv-shelf';
      var spots = state.today ? state.today.spots : 2;
      var label = document.createElement('label');
      var lead = document.createElement('span');
      lead.textContent = 'Today’s shelf: ';
      label.appendChild(lead);
      if (isOwner && state.today) {
        var input = document.createElement('input');
        input.type = 'number'; input.min = '1'; input.max = '20'; input.value = String(spots);
        input.className = 'shop-inv-shelf-input';
        input.setAttribute('aria-label', 'Places on today’s shelf');
        input.onchange = function () { saveSpots(parseInt(input.value, 10)); };
        label.appendChild(input);
      }
      var rest = document.createElement('span');
      rest.textContent = (isOwner && state.today ? ' ' : spots + ' ') + 'of the marked goods are out each day.';
      label.appendChild(rest);
      row.appendChild(label);
      var help = document.createElement('div');
      help.className = 'shop-inv-item-meta';
      help.textContent = 'They change at dawn on the campaign calendar. Players see only the ones out today.';
      row.appendChild(help);
      return row;
    }

    function renderItem(item) {
      var meta = item.metadata || {};
      var isCustom = !item.targetEntityId;
      var row = document.createElement('div');
      row.className = 'shop-inv-item' + (state.fresh[item.id] ? ' is-new' : '');

      // Info.
      var info = document.createElement('div');
      info.className = 'shop-inv-item-info';

      if (isCustom) {
        // Custom item (no entity page) — plain text name, editable inline.
        var nameSpan = document.createElement('span');
        nameSpan.className = 'shop-inv-item-name-plain';
        nameSpan.textContent = meta.custom_name || 'Unnamed item';
        info.appendChild(nameSpan);
        var customBadge = document.createElement('div');
        customBadge.className = 'shop-inv-item-meta';
        customBadge.textContent = 'Sold by name';
        info.appendChild(customBadge);
      } else {
        var nameLink = document.createElement('a');
        nameLink.className = 'shop-inv-item-name';
        nameLink.href = campaignUrl + '/entities/' + item.targetEntityId;
        nameLink.setAttribute('data-hx-boost', 'true');
        nameLink.textContent = item.targetEntityName;
        info.appendChild(nameLink);

        if (item.targetEntityShopGood && isDirector) {
          // Kept out of lists and search; only the Director is told.
          var goodBadge = document.createElement('div');
          goodBadge.className = 'shop-inv-item-meta shop-inv-good';
          goodBadge.textContent = 'Shop good';
          info.appendChild(goodBadge);
        } else if (item.targetEntityType) {
          var typeBadge = document.createElement('div');
          typeBadge.className = 'shop-inv-item-meta';
          typeBadge.textContent = item.targetEntityType;
          info.appendChild(typeBadge);
        }
      }
      if (editable && !(meta.price > 0)) {
        var np = document.createElement('div');
        np.className = 'shop-inv-item-meta shop-inv-noprice';
        np.textContent = 'Set a price. Players can\u2019t buy it until you do.';
        info.appendChild(np);
      }
      var ts = todayState(item);
      if (ts || (editable && meta.today === true)) {
        var tb = document.createElement('div');
        tb.className = 'shop-inv-item-meta shop-inv-today-note';
        tb.textContent = !editable ? 'Only today' : ts === 'out' ? 'On today’s shelf, out today' : ts === 'away' ? 'On today’s shelf, not out today' : 'On today’s shelf';
        info.appendChild(tb);
      }
      row.appendChild(info);

      // Controls.
      var controls = document.createElement('div');
      controls.className = 'shop-inv-item-controls';

      // Price.
      if (editable) {
        var priceInput = document.createElement('input');
        priceInput.className = 'shop-inv-price-input';
        priceInput.type = 'number';
        priceInput.min = '0';
        priceInput.step = '0.01';
        priceInput.value = meta.price > 0 ? meta.price : '';
        priceInput.placeholder = 'Set a price';
        priceInput.setAttribute('aria-label', 'Price');
        priceInput.title = 'Price';
        priceInput.onchange = function () {
          meta.price = parseFloat(priceInput.value) || 0;
          updateMetadata(item.id, { price: meta.price });
        };
        var priceLabel = document.createElement('span');
        priceLabel.className = 'shop-inv-price';
        // The coin as stored; the editor sees the usual word it will save.
        priceLabel.textContent = meta.currency || 'gp';
        controls.appendChild(priceInput);
        controls.appendChild(priceLabel);
      } else {
        var priceSpan = document.createElement('span');
        priceSpan.className = 'shop-inv-price';
        var cur = meta.currency || 'gp';
        var coin = Chronicle.localName ? Chronicle.localName(state.words, cur) : { text: cur, usual: '' };
        priceSpan.textContent = (meta.price || 0) + ' ' + coin.text;
        if (coin.usual) priceSpan.title = (meta.price || 0) + ' ' + coin.usual;
        controls.appendChild(priceSpan);
      }

      // Quantity.
      if (editable) {
        var qtyWrap = document.createElement('div');
        qtyWrap.className = 'shop-inv-qty';
        var qtyLabel = document.createElement('span');
        qtyLabel.textContent = 'Count';
        qtyLabel.className = 'shop-inv-qty-label';
        var qtyInput = document.createElement('input');
        qtyInput.type = 'number';
        qtyInput.min = '0';
        qtyInput.value = meta.quantity != null ? meta.quantity : '';
        qtyInput.placeholder = '\u221E';
        qtyInput.onchange = function () {
          var val = qtyInput.value;
          meta.quantity = val === '' ? null : parseInt(val, 10);
          updateMetadata(item.id, { quantity: meta.quantity });
        };
        qtyWrap.appendChild(qtyLabel);
        qtyWrap.appendChild(qtyInput);
        controls.appendChild(qtyWrap);
      } else if (meta.quantity != null) {
        var qtySpan = document.createElement('span');
        qtySpan.className = 'shop-inv-qty-label';
        qtySpan.textContent = 'Count ' + meta.quantity;
        controls.appendChild(qtySpan);
      }

      // Stock toggle.
      if (editable) {
        var stockBtn = document.createElement('button');
        stockBtn.className = 'shop-inv-stock-toggle ' + (meta.in_stock !== false ? 'shop-inv-stock-in' : 'shop-inv-stock-out');
        stockBtn.textContent = meta.in_stock !== false ? 'In stock' : 'Out';
        stockBtn.onclick = function () {
          meta.in_stock = meta.in_stock === false;
          updateMetadata(item.id, { in_stock: meta.in_stock });
          render();
        };
        controls.appendChild(stockBtn);

        // Whether this good only turns up on some days' shelf.
        var todayBtn = document.createElement('button');
        todayBtn.type = 'button';
        todayBtn.className = 'shop-inv-stock-toggle ' + (meta.today === true ? 'shop-inv-today-on' : 'shop-inv-today-off');
        todayBtn.textContent = 'Today’s shelf';
        todayBtn.setAttribute('aria-pressed', meta.today === true ? 'true' : 'false');
        todayBtn.title = meta.today === true ? 'Sold only on days it is out. Press to sell it every day.' : 'Press to sell it only on days it turns up on today’s shelf.';
        todayBtn.onclick = function () {
          if (meta.today === true) delete meta.today; else meta.today = true;
          updateMetadata(item.id, { today: meta.today === true ? true : null }, loadToday);
          render();
        };
        controls.appendChild(todayBtn);

        // Remove button.
        var removeBtn = document.createElement('button');
        removeBtn.className = 'shop-inv-remove';
        removeBtn.innerHTML = '<i class="fas fa-trash-alt"></i>';
        removeBtn.title = 'Remove from shop';
        removeBtn.onclick = function () {
          removeItem(item.id);
        };
        controls.appendChild(removeBtn);
      } else if (meta.in_stock === false) {
        var outBadge = document.createElement('span');
        outBadge.className = 'shop-inv-stock-toggle shop-inv-stock-out';
        outBadge.textContent = 'Out of stock';
        controls.appendChild(outBadge);
      }

      row.appendChild(controls);
      return row;
    }

    function renderAddPanel() {
      var panel = document.createElement('div');
      panel.className = 'shop-inv-add-panel';

      // Single search input for finding existing entities.
      var searchInput = document.createElement('input');
      searchInput.className = 'shop-inv-search';
      searchInput.type = 'text';
      searchInput.placeholder = 'Search for an item page to add';
      searchInput.setAttribute('aria-label', 'Search for an item page to add');
      searchInput.value = state.searchQuery;
      searchInput.oninput = function () {
        state.searchQuery = searchInput.value;
        clearTimeout(state.searchTimer);
        if (state.searchQuery.length >= 2) {
          state.searchTimer = setTimeout(function () { searchItems(state.searchQuery); }, 300);
        } else {
          state.searchResults = [];
          renderSearchResults(resultsDiv);
        }
      };
      panel.appendChild(searchInput);

      // Search results.
      var resultsDiv = document.createElement('div');
      resultsDiv.className = 'shop-inv-search-results';
      renderSearchResults(resultsDiv);
      panel.appendChild(resultsDiv);

      // "Create new item" section — always visible below search results.
      // Creates a new entity page and adds it to the shop in one step.
      if (quickCreateEndpoint) {
        var createSection = document.createElement('div');
        createSection.className = 'shop-inv-create-section';

        var createLabel = document.createElement('div');
        createLabel.className = 'shop-inv-label';
        createLabel.textContent = 'Or make a new item page:';
        createSection.appendChild(createLabel);

        var createRow = document.createElement('div');
        createRow.className = 'shop-inv-create-row';

        var nameInput = document.createElement('input');
        nameInput.className = 'shop-inv-create-input';
        nameInput.type = 'text';
        nameInput.placeholder = 'Item name';
        nameInput.setAttribute('aria-label', 'Item name');

        // Entity type dropdown.
        var typeSelect = document.createElement('select');
        typeSelect.className = 'shop-inv-type-select';
        if (state.entityTypes.length === 0) {
          var defOpt = document.createElement('option');
          defOpt.value = '0';
          defOpt.textContent = 'Default';
          typeSelect.appendChild(defOpt);
        } else {
          for (var t = 0; t < state.entityTypes.length; t++) {
            var et = state.entityTypes[t];
            var opt = document.createElement('option');
            opt.value = et.id;
            opt.textContent = et.name;
            typeSelect.appendChild(opt);
          }
        }

        var createBtn = document.createElement('button');
        createBtn.className = 'shop-inv-action-btn green';
        createBtn.textContent = 'Create and add';
        createBtn.onclick = function () {
          var name = nameInput.value.trim();
          if (!name) return;
          var typeId = parseInt(typeSelect.value, 10) || 0;
          createBtn.disabled = true;
          createBtn.textContent = 'Creating\u2026';
          quickCreateItem(name, typeId, function () {
            createBtn.disabled = false;
            createBtn.textContent = 'Create and add';
          });
        };

        nameInput.onkeydown = function (e) {
          if (e.key === 'Enter') { e.preventDefault(); createBtn.click(); }
        };

        createRow.appendChild(nameInput);
        createRow.appendChild(typeSelect);
        createRow.appendChild(createBtn);
        createSection.appendChild(createRow);
        panel.appendChild(createSection);
      }

      // Auto-focus the search input.
      setTimeout(function () { searchInput.focus(); }, 50);

      return panel;
    }

    function renderSearchResults(container) {
      container.innerHTML = '';
      if (state.searchResults.length === 0 && state.searchQuery.length >= 2) {
        container.innerHTML = '<div class="shop-inv-empty">No items found</div>';
        return;
      }
      for (var i = 0; i < state.searchResults.length; i++) {
        var result = state.searchResults[i];
        // Skip items already in inventory.
        var alreadyAdded = state.items.some(function (item) { return item.targetEntityId === result.id; });
        if (alreadyAdded) continue;

        var row = document.createElement('div');
        row.className = 'shop-inv-search-item';
        row.dataset.entityId = result.id;

        var icon = document.createElement('span');
        icon.style.color = result.type_color || '#6b7280';
        icon.innerHTML = '<i class="fas ' + Chronicle.escapeHtml(result.type_icon || 'fa-box') + '"></i>';
        row.appendChild(icon);

        var name = document.createElement('span');
        name.textContent = result.name;
        row.appendChild(name);

        if (result.type_name) {
          var badge = document.createElement('span');
          badge.style.fontSize = '0.625rem';
          badge.style.color = '#9ca3af';
          badge.style.marginLeft = '0.25rem';
          badge.textContent = '(' + result.type_name + ')';
          row.appendChild(badge);
        }

        (function (entityId) {
          row.onclick = function () { addItem(entityId); };
        })(result.id);

        container.appendChild(row);
      }
    }

    // --- Fill the shelves ---

    function openFill() {
      if (!Chronicle.shopFill || !window.ShopStockGen) {
        Chronicle.notify('Fill the shelves could not load. Reload the page and try again.', 'error');
        return;
      }
      state.kept = null;
      var slot = document.createElement('div');
      slot.className = 'shop-inv-fillslot';
      state.fill = { slot: slot, handle: null };
      render();
      state.fill.handle = Chronicle.shopFill.open(slot, {
        campaignUrl: campaignUrl,
        shopId: shopId,
        words: state.words,
        spots: state.today ? state.today.spots : 2,
        onKept: function (res) {
          state.fresh = {};
          (res.relations || []).forEach(function (id) { state.fresh[id] = true; });
          state.kept = res;
        },
        onClose: function () {
          state.fill = null;
          render();
          // A Keep changed the list, so read it again; a Discard changed nothing.
          if (state.kept) loadInventory();
        },
      });
    }

    function closeFill() {
      if (state.fill && state.fill.handle) state.fill.handle.close(false);
    }

    // After a Keep: what was kept, and Undo for exactly that batch.
    function renderKept() {
      var k = state.kept;
      var line = document.createElement('p');
      line.className = 'shop-inv-kept';
      line.setAttribute('role', 'status');
      var n = (k.relations || []).length;
      var text = n + (n === 1 ? ' good' : ' goods') + ' kept.';
      if (k.skipped) text += ' ' + k.skipped + ' already on the shelves.';
      if (k.unpriced) text += ' ' + k.unpriced + (k.unpriced === 1 ? ' has' : ' have') + ' no price yet.';
      line.appendChild(document.createTextNode(text + ' '));
      var undo = document.createElement('button');
      undo.type = 'button';
      undo.className = 'shop-inv-link';
      undo.textContent = 'Undo';
      undo.onclick = function () {
        undo.disabled = true;
        Chronicle.apiFetch(campaignUrl + '/armory/shops/' + shopId + '/stock/undo', {
          method: 'POST', body: { batch: k.batch, relations: k.relations },
        }).then(function (res) {
          if (!res.ok) throw new Error('undo');
          return res.json().catch(function () { return {}; });
        }).then(function (j) {
          state.kept = null; state.fresh = {};
          // A good a player has already rolled for or bought from stays,
          // since taking it off would delete that record.
          var left = (j && j.kept && j.kept.length) || 0;
          if (left > 0) {
            Chronicle.notify(left + (left === 1 ? ' good stays' : ' goods stay') + ' on the shelves because a player has already rolled for or bought ' + (left === 1 ? 'it.' : 'them.'), 'info');
          }
          loadInventory();
        }).catch(function () {
          undo.disabled = false;
          Chronicle.notify('Could not undo that. The goods are still on the shelves.', 'error');
        });
      };
      line.appendChild(undo);
      var done = document.createElement('button');
      done.type = 'button';
      done.className = 'shop-inv-link';
      done.textContent = 'Done';
      done.onclick = function () { state.kept = null; state.fresh = {}; render(); };
      line.appendChild(document.createTextNode(' '));
      line.appendChild(done);
      return line;
    }

    // --- API Calls ---

    function loadInventory() {
      var ids = (relationsEndpoint || '').match(/\/campaigns\/([^/]+)\/entities\/([^/]+)\//) || [];
      if (Chronicle.localWords) {
        Chronicle.localWords(ids[1], ids[2]).then(function (w) { state.words = w || {}; if (!state.loading) render(); });
      }
      Chronicle.apiFetch(relationsEndpoint, { method: 'GET' })
        .then(function (res) {
          if (!res.ok) throw new Error('Failed to load inventory: ' + res.status);
          return res.json();
        })
        .then(function (data) {
          // Filter to only "sells" relations.
          state.failed = false;
          var list = Array.isArray(data) ? data : (data && data.data) || [];
          state.items = list.filter(function (r) {
            return r.relationType === 'sells';
          }).map(function (r) {
            // Parse metadata if it's a string.
            if (typeof r.metadata === 'string') {
              try { r.metadata = JSON.parse(r.metadata); } catch (e) { r.metadata = {}; }
            }
            r.metadata = r.metadata || {};
            return r;
          });
          // A reader waits for today's shelf, so a good that is not out
          // today never flashes up first.
          if (editable) { state.loading = false; render(); }
          loadToday();
        })
        .catch(function (err) {
          console.error('Shop inventory: failed to load', err);
          state.loading = false;
          state.failed = true;
          render();
        });
    }

    // Add an existing entity to the shop as an inventory item.
    function addItem(entityId) {
      return Chronicle.apiFetch(relationsEndpoint, {
        method: 'POST',
        body: {
          targetEntityId: entityId,
          relationType: 'sells',
          reverseRelationType: 'sold by',
          metadata: { price: 0, quantity: null, in_stock: true },
        },
      })
        .then(function (res) {
          if (!res.ok) throw new Error('Failed to add item: ' + res.status);
          state.addMode = false;
          state.searchQuery = '';
          state.searchResults = [];
          loadInventory();
        })
        .catch(function (err) {
          console.error('Shop inventory: failed to add item', err);
          Chronicle.notify('Could not add the item to the shop.', 'error');
        });
    }

    function removeItem(relationId) {
      Chronicle.apiFetch(relationsEndpoint + '/' + relationId, {
        method: 'DELETE',
      })
        .then(function (res) {
          if (!res.ok) throw new Error('Failed to remove: ' + res.status);
          loadInventory();
        })
        .catch(function (err) {
          console.error('Shop inventory: failed to remove item', err);
          Chronicle.notify('Could not remove the item from the shop.', 'error');
        });
    }

    // Sends only the keys that changed (null removes one): the rest may have
    // moved on since the page loaded, such as stock sold.
    function updateMetadata(relationId, changes, then) {
      Chronicle.apiFetch(relationsEndpoint + '/' + relationId + '/metadata', {
        method: 'PATCH',
        body: { metadata: changes },
      })
        .then(function (res) {
          if (!res.ok) throw new Error('Failed to save: ' + res.status);
          if (then) then();
        })
        .catch(function (err) {
          console.error('Shop inventory: failed to update metadata', err);
          Chronicle.notify('Could not save the change to this item.', 'error');
        });
    }

    // Today's shelf. A shop with the armory off has no such route, and then
    // every good simply shows.
    function loadToday() {
      var read = shopId ? Chronicle.apiFetch(todayEndpoint, { method: 'GET' })
        .then(function (res) { return res.ok ? res.json() : null; })
        .catch(function () { return null; }) : Promise.resolve(null);
      read.then(function (j) {
        state.today = j && Array.isArray(j.pool) ? j : null;
        state.loading = false;
        render();
      });
    }

    function saveSpots(n) {
      Chronicle.apiFetch(todayEndpoint, { method: 'PUT', body: { spots: n } })
        .then(function (res) {
          if (!res.ok) throw new Error('Failed to save: ' + res.status);
          return res.json();
        })
        .then(function (j) { state.today = j; render(); })
        .catch(function (err) {
          console.error('Shop inventory: failed to save today’s shelf', err);
          Chronicle.notify('Could not save the number of places on today’s shelf.', 'error');
        });
    }

    function searchItems(query) {
      Chronicle.apiFetch(entitySearchEndpoint + '?q=' + encodeURIComponent(query), { method: 'GET' })
        .then(function (res) {
          if (!res.ok) throw new Error('Search failed: ' + res.status);
          return res.json();
        })
        .then(function (data) {
          // Search also returns maps, timelines and events; only entity pages
          // can be stocked, since a relation needs an entity on both ends.
          var results = (data && data.results) || [];
          state.searchResults = results.filter(function (r) {
            return typeof r.url === 'string' && r.url.indexOf('/entities/') !== -1;
          });
          var resultsDiv = el.querySelector('.shop-inv-search-results');
          if (resultsDiv) renderSearchResults(resultsDiv);
        })
        .catch(function (err) {
          console.error('Shop inventory: search failed', err);
        });
    }

    // Create a new entity page and add it to the shop.
    function quickCreateItem(name, entityTypeId, onDone) {
      Chronicle.apiFetch(quickCreateEndpoint, {
        method: 'POST',
        body: { name: name, entity_type_id: entityTypeId },
      })
        .then(function (res) {
          if (!res.ok) {
            return res.json().catch(function () { return {}; }).then(function (body) {
              throw new Error(body.message || 'Create failed: ' + res.status);
            });
          }
          return res.json();
        })
        .then(function (data) {
          // Add the newly created entity to the shop.
          return addItem(data.id);
        })
        .then(function () {
          if (onDone) onDone();
        })
        .catch(function (err) {
          console.error('Shop inventory: failed to create item', err);
          Chronicle.notify('Failed to create item: ' + (err.message || 'Unknown error'), 'error');
          if (onDone) onDone();
        });
    }

    // Load entity types for the "Create entity page" dropdown.
    function loadEntityTypes() {
      // Use the search endpoint with empty query to discover available types.
      // The response includes type info per entity. We extract unique types.
      // Alternatively, fetch from a dedicated types endpoint if available.
      if (!quickCreateEndpoint) return;

      // Derive types endpoint from quick-create endpoint path.
      // quick-create: /campaigns/:id/entities/quick-create
      // types: /campaigns/:id/entities/types (if it exists), otherwise skip
      var typesUrl = quickCreateEndpoint.replace('/quick-create', '/types');
      Chronicle.apiFetch(typesUrl, { method: 'GET' })
        .then(function (res) {
          if (!res.ok) return;
          return res.json();
        })
        .then(function (data) {
          if (data && Array.isArray(data)) {
            state.entityTypes = data;
          }
        })
        .catch(function () {
          // Silently fail — dropdown will show "Default" fallback.
        });
    }

    // Load transaction history for this shop entity.
    function loadTransactions() {
      // Extract entity ID from the relations endpoint.
      // Format: /campaigns/:id/entities/:eid/relations
      var parts = relationsEndpoint.split('/');
      var eidIdx = parts.indexOf('entities');
      var entityId = eidIdx >= 0 ? parts[eidIdx + 1] : '';
      if (!entityId) return;

      state.txLoading = true;
      render();

      Chronicle.apiFetch(txEndpoint + '?shop=' + encodeURIComponent(entityId) + '&per_page=20', { method: 'GET' })
        .then(function (res) {
          if (!res.ok) throw new Error('Failed to load transactions');
          return res.json();
        })
        .then(function (data) {
          state.transactions = data.data || [];
          state.txLoading = false;
          render();
        })
        .catch(function (err) {
          console.error('Shop inventory: failed to load transactions', err);
          state.txLoading = false;
          render();
        });
    }

    // Initial load.
    loadInventory();
    loadEntityTypes();
  },

  destroy: function (el) {
    if (el._shopState && el._shopState.fill && el._shopState.fill.handle) {
      el._shopState.fill.handle.close(false);
    }
    if (el._shopState && el._shopState.searchTimer) {
      clearTimeout(el._shopState.searchTimer);
    }
    el.innerHTML = '';
    delete el._shopState;
  }
});
