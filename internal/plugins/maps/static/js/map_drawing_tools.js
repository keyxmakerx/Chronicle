/**
 * map_drawing_tools.js -- Chronicle Map Drawing Tools
 *
 * Renders saved drawings for everyone and, for Scribe+, provides the drawing
 * tools (freehand, arrow, rectangle, ellipse, polygon, highlighter, numbered
 * step, speech bubble, text, shadow) and pictures on Leaflet's native APIs
 * (no Leaflet.Draw dependency). The four annotations are drawn, and the in-map
 * text editor and delete confirm built, by map_annotations.js. The Shapes palette
 * (rooms, areas, water, walls, arrows, bubbles) places shapes here, and
 * map_shapes.js makes them selectable, movable and resizable. It owns no UI: the map page's floating tool rail
 * drives it through `window.chronicleMap.draw`, so there is one control surface.
 *
 * Expects a global `window.chronicleMap` object set by the map show page:
 *   { map, campaignID, mapID, imageW, imageH, isScribe,
 *     onDrawingsChange(count), onUndoChange(count) }
 * and publishes `window.chronicleMap.draw` =
 *   { start(shape) (a drawing tool, or 'pal:' + a palette key such as 'pal:room'), cancel(),
 *     setStyle({color,width,picked}), setShadowStrength(alpha), undo(),
 *     setVisible(bool), count(), addPicture({id}), pictureSelectMode(bool),
 *     escape(), deleteSelected(), nextStep() }
 * and `window.chronicleMap.pictures` (when the picture module is present), which
 * the hex layer reads: { ready(), get(id), list(), subscribe(fn), straighten(id) }.
 *
 * Drawings are persisted via the REST API:
 *   POST /campaigns/:id/maps/:mid/drawings
 *   PUT  /campaigns/:id/maps/:mid/drawings/:did
 *   DELETE /campaigns/:id/maps/:mid/drawings/:did
 *
 * Coordinate system: percentage-based (0-100) in API, pixel-based in Leaflet.
 */
(function () {
  'use strict';

  // Wait for the map to be initialized.
  var checkInterval = setInterval(function () {
    if (!window.chronicleMap) return;
    clearInterval(checkInterval);
    initDrawingTools(window.chronicleMap);
  }, 100);

  // Auto-clear after 10s if map never initializes.
  setTimeout(function () { clearInterval(checkInterval); }, 10000);

  // The script loads once per page but a viewer can be mounted more than once
  // (the focus view over an entity page opens and closes), so a host calls
  // init for each mount. Both this and the load-time poll above may reach the
  // same context, hence the once-per-context guard.
  window.ChronicleMapDrawing = { init: initDrawingTools };

  function initDrawingTools(ctx) {
    if (!ctx || ctx.drawingInitialised) return;
    ctx.drawingInitialised = true;
    var map = ctx.map;
    var campaignID = ctx.campaignID;
    var mapID = ctx.mapID;
    var w = ctx.imageW;
    var h = ctx.imageH;
    // canDraw is the page's per-map draw gate; isScribe is the fallback for
    // embeds that predate it.
    var isScribe = ctx.canDraw !== undefined ? ctx.canDraw : ctx.isScribe;

    if (!map) return;

    var activeTool = null;
    var drawingLayer = L.layerGroup().addTo(map);
    // Shadowed areas are drawn by their own module (smoke, motion rules). It is
    // optional: without it a shadow is simply not drawn, and the server still
    // withholds what lies under it.
    var shadows = window.ChronicleMapShadow ? window.ChronicleMapShadow.attach(map, { toLatLng: toLatLng }) : null;
    // Pictures placed on the map (drawings of type "image"), likewise optional.
    // The registry of pictures the hex layer reads (ctx.pictures). It lives
    // here, not in the picture module, because a picture leaves the map layer
    // while drawings are hidden, and the hexes pinned to it must not go with it.
    var picReg = {};
    var picLive = {};
    var picSubs = [];
    var picSeq = 0;
    var picReady = false;
    function picNotify(kind, id) {
      picSubs.slice().forEach(function (fn) { try { fn(kind, id); } catch (e) { console.error('[map-drawing] picture listener failed:', e); } });
    }
    function pictureChanged(kind, id, points) {
      if (kind === 'geo') picLive[id] = points; else delete picLive[id];
      picNotify(kind, id);
    }
    // mayChange mirrors the server: owners and DM access change or delete any
    // drawing, a scribe only the ones they made.
    function mayChange(d) {
      return !!(ctx.isOwner || ctx.canDmOnly || (ctx.userID && d && d.created_by === ctx.userID));
    }
    var pictures = window.ChronicleMapPictures ? window.ChronicleMapPictures.attach(map, {
      mapW: w,
      mapH: h,
      toLatLng: toLatLng,
      // The server signs each picture's URL for this viewer; the bare path is
      // only a fallback for a response from an older server.
      mediaURL: function (d) { return d.image_url || (d.image_id ? '/media/' + encodeURIComponent(d.image_id) : ''); },
      // Signed URLs expire, so a failed load asks the server for a new one.
      refreshURL: function (d) {
        return Chronicle.apiFetch('/campaigns/' + campaignID + '/maps/' + mapID + '/drawings/' + d.id)
          .then(function (res) { return res.ok ? res.json() : null; })
          .then(function (fresh) { return fresh && fresh.image_url ? fresh.image_url : ''; });
      },
      // The server's rule for changing and deleting alike: owners and DM
      // access any picture, a scribe the ones they added.
      canEdit: function (d) { return !!isScribe && mayChange(d); },
      canDelete: mayChange,
      onPatch: patchDrawing,
      onDelete: confirmDelete,
      onChange: pictureChanged,
      hexCover: ctx.hexCover
    }) : null;
    // Diagram shapes (rooms, areas, water, walls, arrows, bubbles): drawn by
    // the annotation and shapes modules, selectable here. Optional like the
    // others; without it shapes simply cannot be picked up.
    var Shapes = window.ChronicleMapShapes || null;
    var shapes = Shapes ? Shapes.attach(map, {
      toLatLng: toLatLng,
      toPercent: toPercent,
      step: snapStep,
      canEdit: function (d) { return !!isScribe && mayChange(d); },
      canDelete: mayChange,
      canDmOnly: !!ctx.canDmOnly,
      replace: replaceDrawing,
      patch: patchDrawing,
      remove: confirmDelete,
      places: places,
      roadInfo: roadInfo,
      beforeSelect: function () { if (pictures) pictures.escape(); }
    }) : null;
    if (pictures) {
      // What the hex layer needs to know about pictures: which exist, where they
      // are right now (live while one is dragged), and when that changes.
      ctx.pictures = {
        ready: function () { return picReady; },
        get: function (id) {
          var d = picReg[id];
          if (!d) return null;
          return { id: d.id, points: picLive[id] || d.points, sort_order: d.sort_order || 0,
            visibility: d.visibility, rotation: Number(d.rotation) || 0, seq: d._seq };
        },
        // Pictures in stacking order, which is how they are numbered for people.
        list: function () {
          return Object.keys(picReg).map(function (id) { return ctx.pictures.get(id); }).sort(function (a, b) {
            return a.sort_order - b.sort_order || a.seq - b.seq;
          });
        },
        subscribe: function (fn) {
          picSubs.push(fn);
          return function () { var i = picSubs.indexOf(fn); if (i !== -1) picSubs.splice(i, 1); };
        },
        // straighten shows a picture upright after the server turned it so,
        // without waiting for a reload.
        straighten: function (id) {
          var d = picReg[id];
          if (!d) return;
          d.rotation = 0;
          var layer = layersByID[id];
          if (layer && layer.reload) layer.reload();
          picNotify('patch', id);
        }
      };
      if (ctx.hexes && ctx.hexes.bindPictures) ctx.hexes.bindPictures();
    }
    ctx.onDestroy = function () {
      picSubs = [];
      if (shapes) shapes.destroy();
      if (shadows) shadows.destroy();
      if (pictures) pictures.destroy();
    };
    // How much a new shadow hides: 0.5 "A hint", 0.85 "Almost nothing".
    var shadowStrength = 0.5;
    var currentPoints = [];
    var currentShape = null;
    var drawColor = '#2563eb';
    var drawWidth = 4;
    // Whether the person picked a colour; until they do, the highlighter is
    // the classic yellow rather than the rail's default blue.
    var colorPicked = false;
    var HIGHLIGHT_DEFAULT = '#facc15';
    // Step numbers being saved, counted as on the map so quick clicks never
    // reuse a number.
    var pendingSteps = [];
    var Ann = window.ChronicleMapAnnotations || null;
    // Roads through places (map_roads.js); optional like the others.
    var Roads = window.ChronicleMapRoads || null;
    // The road being clicked out, while the Road tool runs.
    var roadDraft = null;
    // Layers by drawing id, and the ids created in THIS page session in order.
    // Undo only ever walks the session stack, so it can never reach back and
    // delete a drawing someone else made earlier.
    var layersByID = {};
    var sessionStack = [];
    var drawingCount = 0;

    function notifyCount() {
      if (typeof ctx.onDrawingsChange === 'function') ctx.onDrawingsChange(drawingCount);
      if (typeof ctx.onUndoChange === 'function') ctx.onUndoChange(sessionStack.length);
    }

    // --- Coordinate Conversion ---

    function toPercent(latlng) {
      return {
        x: Math.max(0, Math.min(100, (latlng.lng / w) * 100)),
        y: Math.max(0, Math.min(100, ((h - latlng.lat) / h) * 100))
      };
    }

    function toLatLng(pt) {
      return L.latLng(h - (pt.y / 100) * h, (pt.x / 100) * w);
    }

    // One grid cell in map percent, which placed and moved shapes snap to. It
    // follows the map's grid size whether or not the grid is drawn, so a blank
    // map lays out on the same cells.
    function snapStep() {
      var D = typeof ctx.getDisplay === 'function' ? ctx.getDisplay() : null;
      return Shapes ? Shapes.gridStep(D && D.grid_size, w, h) : { x: 5, y: 5 };
    }

    // --- API ---

    function saveDrawing(type, points, opts) {
      opts = opts || {};
      var body = {
        drawing_type: type,
        points: points,
        stroke_color: opts.stroke_color || drawColor,
        stroke_width: opts.stroke_width || drawWidth,
        fill_color: opts.fill_color || null,
        fill_alpha: opts.fill_alpha || 0,
        visibility: 'everyone'
      };
      if (opts.text_content) body.text_content = opts.text_content;
      if (opts.font_size) body.font_size = opts.font_size;
      if (opts.image_id) body.image_id = opts.image_id;
      if (opts.sort_order) body.sort_order = opts.sort_order;

      return Chronicle.apiFetch('/campaigns/' + campaignID + '/maps/' + mapID + '/drawings', {
        method: 'POST',
        body: body
      }).then(function (res) {
        if (!res.ok) {
          // The server says why a picture is refused (not this campaign's
          // image, too many points); show that instead of a bare failure.
          return res.json().catch(function () { return {}; }).then(function (err) {
            Chronicle.notify(err.message || 'Failed to save drawing', 'error');
            return null;
          });
        }
        return res.json();
      }).catch(function () {
        // A dropped connection resolves to null like a refusal, so every tool
        // clears its preview and a step gives back its number.
        Chronicle.notify('Failed to save drawing', 'error');
        return null;
      });
    }

    // Sends only the fields that changed (the endpoint is a partial update),
    // so a picture nudge cannot touch its opacity, crop or visibility.
    function patchDrawing(drawingID, fields) {
      return Chronicle.apiFetch('/campaigns/' + campaignID + '/maps/' + mapID + '/drawings/' + drawingID, {
        method: 'PUT',
        body: fields
      }).then(function (res) {
        if (res.ok) return true;
        return res.json().catch(function () { return {}; }).then(function (err) {
          Chronicle.notify(err.message || 'Could not save that change', 'error');
          return false;
        });
      }).catch(function () {
        Chronicle.notify('Could not save that change', 'error');
        return false;
      });
    }

    // The same in-map confirm the right-click delete uses, beside the drawing
    // when there is a point to put it at; the server still decides who may
    // delete.
    function confirmDelete(id, latlng) {
      if (!Ann) return;
      Ann.confirmAt({
        map: map,
        latlng: latlng || null,
        title: 'Delete drawing',
        message: 'Delete this drawing? It cannot be brought back, except with Undo right after you drew it.',
        confirmLabel: 'Delete',
        onConfirm: function () {
          deleteDrawing(id).then(function (res) {
            if (res && res.ok) {
              forget(id);
              notifyCount();
              return;
            }
            Chronicle.notify(res && res.status === 403 ? 'You can only delete drawings you created' : 'Could not delete that drawing', 'error');
          });
        }
      });
    }

    function deleteDrawing(drawingID) {
      return Chronicle.apiFetch('/campaigns/' + campaignID + '/maps/' + mapID + '/drawings/' + drawingID, {
        method: 'DELETE'
      });
    }

    // A failed load still marks pictures ready: an anchored hex layer waits on
    // that, and would otherwise stay off for good instead of taking its
    // reload/fallback path.
    function loadFailed() {
      picReady = true;
      picNotify('list');
      Chronicle.notify('Could not load the drawings on this map', 'error');
    }

    // fetchDrawings rejects on any failure, so a caller can keep what is on
    // screen; the list is already filtered for this viewer by the server.
    function fetchDrawings() {
      return Chronicle.apiFetch('/campaigns/' + campaignID + '/maps/' + mapID + '/drawings')
        .then(function (res) {
          if (!res.ok) throw new Error('HTTP ' + res.status);
          return res.json();
        })
        .then(function (drawings) {
          if (!drawings || !Array.isArray(drawings)) throw new Error('unexpected response');
          return drawings;
        });
    }

    // applyDrawings replaces every drawing on the map with the given list.
    function applyDrawings(drawings) {
      if (shapes) shapes.reset();
      drawingLayer.clearLayers();
      layersByID = {};
      picReg = {};
      picLive = {};
      drawingCount = 0;
      drawings.forEach(function (d) { renderDrawing(d); });
      picReady = true;
      picNotify('list');
      notifyCount();
    }

    function loadDrawings() {
      fetchDrawings().then(applyDrawings).catch(loadFailed);
    }

    // A live refresh must not rebuild the layer under a tool in use: a shape
    // half drawn, a picture selected for moving, cropping or resizing.
    function drawingsBusy() {
      return !!(activeTool || currentShape || currentPoints.length ||
        (pictures && pictures.selectedId()) || (shapes && shapes.busy()));
    }

    // What the viewer's live refresh (map_live.js) drives for drawings,
    // pictures and shadows, which all come from the one list.
    ctx.liveDrawings = { fetch: fetchDrawings, apply: applyDrawings, busy: drawingsBusy };

    // --- Rendering ---

    // animate is true only for a drawing this person just made, so it arrives
    // with the quick ease; loaded and re-rendered drawings simply appear.
    function renderDrawing(d, animate) {
      var points = d.points || [];
      if (!points.length && d.drawing_type !== 'text') return;

      var opts = {
        color: d.stroke_color || '#000',
        weight: d.stroke_width || 2,
        fillColor: d.fill_color || d.stroke_color || '#000',
        fillOpacity: d.fill_alpha || 0,
        interactive: true
      };

      var layer;
      var latlngs = points.map(toLatLng);

      switch (d.drawing_type) {
        case 'rectangle':
          if (latlngs.length >= 2) {
            layer = L.rectangle([latlngs[0], latlngs[1]], opts);
          }
          break;
        case 'image':
          if (pictures && d.image_id) {
            layer = pictures.layer(d);
            d._seq = picSeq++;
            picReg[d.id] = d;
          }
          break;
        case 'shadow':
          // Only the owner and co-DMs see through it; scribes are hidden like players.
          if (shadows) layer = shadows.add(d, !!ctx.canShadow);
          break;
        case 'ellipse':
          if (latlngs.length >= 2) {
            var center = latlngs[0];
            var edge = latlngs[1];
            // map.distance measures in the map's own flat units; LatLng's
            // distanceTo is Earth's and makes a circle millions of pixels wide.
            var radius = map.distance(center, edge);
            layer = L.circle(center, Object.assign({}, opts, { radius: radius }));
          }
          break;
        case 'polygon':
          if (latlngs.length >= 3) {
            layer = L.polygon(latlngs, opts);
          }
          break;
        case 'text':
          if (latlngs.length >= 1 && d.text_content) {
            layer = L.marker(latlngs[0], {
              icon: L.divIcon({
                className: 'map-text-annotation',
                html: '<span style="color:' + Chronicle.escapeAttr(d.stroke_color || '#fff') +
                  ';font-size:' + (d.font_size || 14) + 'px;text-shadow:0 1px 3px rgba(0,0,0,0.7);white-space:nowrap;">' +
                  Chronicle.escapeHtml(d.text_content) + '</span>',
                iconSize: null,
                iconAnchor: [0, 0]
              }),
              interactive: true
            });
          }
          break;
        case 'room':
        case 'area':
        case 'water':
        case 'wall':
        case 'danger':
          if (shapes) layer = shapes.renderBox(d, { animate: !!animate });
          break;
        case 'arrow':
        case 'highlight':
        case 'step':
        case 'callout':
          if (Ann) layer = Ann.render(d, { map: map, toLatLng: toLatLng, animate: !!animate });
          break;
        case 'road':
        case 'trail':
        case 'river_route':
        case 'sea_lane':
          if (Roads) layer = Roads.render(d, { map: map, toLatLng: toLatLng, interactive: true, animate: !!animate });
          // Pointing at a road says what it is, for everyone who can see it.
          // Built as an element so the name is text, never markup.
          if (layer) layer.bindTooltip(function () {
            var tip = document.createElement('span');
            var D = typeof ctx.getDisplay === 'function' ? ctx.getDisplay() : null;
            tip.textContent = Roads.summary(Roads.readout(d, { mapW: w, mapH: h, scale: D && D.measure, places: places() }));
            return tip;
          }, { sticky: true, direction: 'top', className: 'mp-name' });
          break;
        default: // freehand / line
          if (latlngs.length >= 2) {
            layer = L.polyline(latlngs, opts);
          }
      }

      if (layer) {
        layer._drawingID = d.id;
        layer._drawingData = d;
        if (shapes) shapes.wire(layer, d);

        // Right-click to delete (Scribe+ sees the confirm; the server still
        // decides who may delete).
        if (isScribe) {
          layer.on('contextmenu', function (e) {
            L.DomEvent.stopPropagation(e);
            if (e.originalEvent) e.originalEvent.preventDefault();
            confirmDelete(d.id, e.latlng);
          });
          // Double-click a label or bubble to change its words, where the
          // server would let this person change it.
          if ((d.drawing_type === 'text' || d.drawing_type === 'callout') && mayChange(d)) {
            layer.on('dblclick', function (e) {
              L.DomEvent.stopPropagation(e);
              if (e.originalEvent) L.DomEvent.preventDefault(e.originalEvent);
              editWords(d);
            });
          }
        }

        layersByID[d.id] = layer;
        drawingCount++;
        drawingLayer.addLayer(layer);
      }
    }

    // Drops a drawing from the map and from the bookkeeping once it is gone
    // server-side.
    function forget(id) {
      var layer = layersByID[id];
      if (shapes) shapes.unwire(id);
      if (picReg[id]) { delete picReg[id]; delete picLive[id]; picNotify('list', id); }
      if (layer) {
        drawingLayer.removeLayer(layer);
        delete layersByID[id];
        drawingCount = Math.max(0, drawingCount - 1);
      }
      var i = sessionStack.indexOf(id);
      if (i !== -1) sessionStack.splice(i, 1);
    }

    // A freshly saved drawing: render it and remember it for undo.
    function addSaved(d) {
      if (!d) return;
      renderDrawing(d, true);
      if (picReg[d.id]) picNotify('list', d.id);
      sessionStack.push(d.id);
      notifyCount();
    }

    // Drops a chosen campaign picture onto the middle of the view. The picture
    // is measured first so it keeps its proportions.
    function addPicture(pick) {
      if (!pictures || !pick || !pick.id) return;
      var probe = new Image();
      probe.onload = function () { placePicture(pick.id, probe.naturalWidth, probe.naturalHeight); };
      // A picture the browser cannot measure still goes down, as a square.
      probe.onerror = function () { placePicture(pick.id, 1, 1); };
      probe.src = pick.url || '/media/' + encodeURIComponent(pick.id);
    }

    function placePicture(imageID, natW, natH) {
      var pts = pictures.placement(natW, natH);
      // New pictures land on top of the others.
      saveDrawing('image', pts, { image_id: imageID, fill_alpha: 1, sort_order: pictures.nextSortOrder() }).then(function (d) {
        if (!d) return;
        addSaved(d);
        pictures.select(d.id);
      });
    }

    // The drawings on the map now, for step numbering.
    function drawingsOnMap() {
      var out = Object.keys(layersByID).map(function (id) { return layersByID[id]._drawingData; });
      pendingSteps.forEach(function (n) { out.push({ drawing_type: 'step', text_content: String(n) }); });
      return out;
    }
    function nextStep() { return Ann ? Ann.nextStepNumber(drawingsOnMap()) : 1; }

    // replaceDrawing re-renders a drawing after its saved fields changed.
    function replaceDrawing(d) {
      var old = layersByID[d.id];
      if (old) {
        drawingLayer.removeLayer(old);
        delete layersByID[d.id];
        drawingCount = Math.max(0, drawingCount - 1);
      }
      renderDrawing(d, false);
      notifyCount();
    }

    // editWords opens the in-map editor on a label or bubble and saves only
    // the text (the endpoint is a partial update).
    function editWords(d) {
      if (!Ann) return;
      var bubble = d.drawing_type === 'callout';
      var pts = d.points || [];
      Ann.editText({
        map: map,
        latlng: pts.length ? toLatLng(pts[0]) : null,
        title: bubble ? 'Speech bubble' : 'Label',
        value: d.text_content || '',
        multiline: bubble,
        submitLabel: 'Save',
        onSubmit: function (text) {
          if (text === d.text_content) return true;
          return patchDrawing(d.id, { text_content: text }).then(function (ok) {
            if (!ok) return false;
            d.text_content = text;
            replaceDrawing(d);
            return true;
          });
        }
      });
    }

    function undoLast() {
      if (!sessionStack.length) return;
      var id = sessionStack[sessionStack.length - 1];
      deleteDrawing(id).then(function (res) {
        if (res && res.ok) {
          forget(id);
          notifyCount();
          return;
        }
        // The server lets a scribe delete only drawings they created (owners
        // delete any); say so rather than silently leaving the shape on the map.
        var msg = res && res.status === 403
          ? 'You can only delete drawings you created'
          : 'Could not undo that drawing';
        Chronicle.notify(msg, 'error');
      });
    }

    // --- Drawing Handlers ---

    function startFreehand() {
      setTool('freehand');
      currentPoints = [];
      var drawing = false;

      function onMouseDown(e) {
        if (activeTool !== 'freehand') return cleanup();
        drawing = true;
        currentPoints = [toPercent(e.latlng)];
        currentShape = L.polyline([e.latlng], {
          color: drawColor, weight: drawWidth, opacity: 0.7
        }).addTo(map);
        map.dragging.disable();
      }

      function onMouseMove(e) {
        if (!drawing || !currentShape) return;
        currentPoints.push(toPercent(e.latlng));
        currentShape.addLatLng(e.latlng);
      }

      function onMouseUp() {
        if (!drawing) return;
        drawing = false;
        map.dragging.enable();
        // Thinned like the highlighter: the server's limit is on the points'
        // JSON size, which a long stroke can exceed.
        var stroke = Ann ? Ann.fitStroke(currentPoints) : currentPoints;
        if (stroke.length >= 2) {
          saveDrawing('freehand', stroke).then(function (d) {
            if (currentShape) map.removeLayer(currentShape);
            currentShape = null;
            addSaved(d);
          });
        } else {
          if (currentShape) map.removeLayer(currentShape);
          currentShape = null;
        }
      }

      function cleanup() {
        map.off('mousedown', onMouseDown);
        map.off('mousemove', onMouseMove);
        map.off('mouseup', onMouseUp);
        map.dragging.enable();
      }

      map.on('mousedown', onMouseDown);
      map.on('mousemove', onMouseMove);
      map.on('mouseup', onMouseUp);
      map._drawCleanup = cleanup;
    }

    function startRectangle() {
      setTool('rectangle');
      var startLL = null;
      var rect = null;

      function onClick(e) {
        if (activeTool !== 'rectangle') return cleanup();
        if (!startLL) {
          startLL = e.latlng;
          rect = L.rectangle([startLL, startLL], {
            color: drawColor, weight: drawWidth, fillOpacity: 0.1, dashArray: '5,5'
          }).addTo(map);
        } else {
          var pts = [toPercent(startLL), toPercent(e.latlng)];
          saveDrawing('rectangle', pts, { fill_color: drawColor, fill_alpha: 0.15 }).then(function (d) {
            if (rect) map.removeLayer(rect);
            addSaved(d);
            startLL = null; rect = null;
          });
        }
      }

      function onMove(e) {
        if (rect && startLL) {
          rect.setBounds([startLL, e.latlng]);
        }
      }

      function cleanup() {
        map.off('click', onClick);
        map.off('mousemove', onMove);
        if (rect) { map.removeLayer(rect); rect = null; }
      }

      map.on('click', onClick);
      map.on('mousemove', onMove);
      map._drawCleanup = cleanup;
    }

    // Hide under shadow: drag a box. Unlike the rectangle tool this is one
    // press-drag-release, which is how a person sweeps an area to cover.
    function startShadow() {
      setTool('shadow');
      var startLL = null;
      var rect = null;

      function onDown(e) {
        if (activeTool !== 'shadow') return cleanup();
        startLL = e.latlng;
        rect = L.rectangle([startLL, startLL], {
          color: '#ffffff', weight: 1.5, fillColor: '#0a0c12', fillOpacity: 0.25, dashArray: '5,5', interactive: false
        }).addTo(map);
        map.dragging.disable();
      }

      function onMove(e) {
        if (rect && startLL) rect.setBounds([startLL, e.latlng]);
      }

      function onUp(e) {
        if (!startLL) return;
        var a = toPercent(startLL);
        var b = toPercent(e.latlng);
        startLL = null;
        map.dragging.enable();
        if (rect) { map.removeLayer(rect); rect = null; }
        // A click or a sliver is not a box worth saving.
        if (Math.abs(a.x - b.x) < 1 || Math.abs(a.y - b.y) < 1) return;
        saveDrawing('shadow', [a, b], { fill_color: '#0a0c12', fill_alpha: shadowStrength, stroke_width: 1 }).then(addSaved);
      }

      function cleanup() {
        map.off('mousedown', onDown);
        map.off('mousemove', onMove);
        map.off('mouseup', onUp);
        map.dragging.enable();
        if (rect) { map.removeLayer(rect); rect = null; }
        startLL = null;
      }

      map.on('mousedown', onDown);
      map.on('mousemove', onMove);
      map.on('mouseup', onUp);
      map._drawCleanup = cleanup;
    }

    function startPolygon() {
      setTool('polygon');
      var points = [];
      var preview = null;

      function onClick(e) {
        if (activeTool !== 'polygon') return cleanup();
        points.push(e.latlng);
        if (preview) map.removeLayer(preview);
        preview = L.polygon(points, {
          color: drawColor, weight: drawWidth, fillOpacity: 0.1, dashArray: '5,5'
        }).addTo(map);
      }

      function onDblClick(e) {
        L.DomEvent.stopPropagation(e);
        if (points.length >= 3) {
          var pts = points.map(toPercent);
          saveDrawing('polygon', pts, { fill_color: drawColor, fill_alpha: 0.2 }).then(function (d) {
            if (preview) map.removeLayer(preview);
            addSaved(d);
            points = []; preview = null;
          });
        }
      }

      function cleanup() {
        map.off('click', onClick);
        map.off('dblclick', onDblClick);
        if (preview) { map.removeLayer(preview); preview = null; }
        points = [];
      }

      map.on('click', onClick);
      map.on('dblclick', onDblClick);
      map._drawCleanup = cleanup;
    }

    function startCircle() {
      setTool('ellipse');
      var center = null;
      var circ = null;

      function onClick(e) {
        if (activeTool !== 'ellipse') return cleanup();
        if (!center) {
          center = e.latlng;
          circ = L.circle(center, {
            radius: 1, color: drawColor, weight: drawWidth, fillOpacity: 0.1, dashArray: '5,5'
          }).addTo(map);
        } else {
          var pts = [toPercent(center), toPercent(e.latlng)];
          saveDrawing('ellipse', pts, { fill_color: drawColor, fill_alpha: 0.15 }).then(function (d) {
            if (circ) map.removeLayer(circ);
            addSaved(d);
            center = null; circ = null;
          });
        }
      }

      function onMove(e) {
        if (circ && center) {
          circ.setRadius(map.distance(center, e.latlng));
        }
      }

      function cleanup() {
        map.off('click', onClick);
        map.off('mousemove', onMove);
        if (circ) { map.removeLayer(circ); circ = null; }
        center = null;
      }

      map.on('click', onClick);
      map.on('mousemove', onMove);
      map._drawCleanup = cleanup;
    }

    // Label and speech bubble: click where it goes, then type in the in-map
    // editor beside that point.
    function startWords(kind) {
      setTool(kind);
      var bubble = kind === 'callout';
      var editor = null;

      function onClick(e) {
        if (activeTool !== kind) return cleanup();
        if (!Ann) return;
        var pt = toPercent(e.latlng);
        editor = Ann.editText({
          map: map,
          latlng: e.latlng,
          title: bubble ? 'Speech bubble' : 'Label',
          placeholder: bubble ? 'Write something' : 'Here be dragons',
          multiline: bubble,
          submitLabel: bubble ? 'Add bubble' : 'Add label',
          onSubmit: function (text) {
            return saveDrawing(kind, [pt], { text_content: text, stroke_width: bubble ? 2 : undefined }).then(function (d) {
              if (!d) return false;
              addSaved(d);
              return true;
            });
          }
        });
      }

      function cleanup() {
        map.off('click', onClick);
        if (editor) { editor.close(); editor = null; }
      }

      map.on('click', onClick);
      map._drawCleanup = cleanup;
    }

    // Arrow: one press-drag-release from the tail to the tip.
    function startArrow() {
      setTool('arrow');
      var startLL = null;
      var preview = null;

      function onDown(e) {
        if (activeTool !== 'arrow') return cleanup();
        startLL = e.latlng;
        preview = L.polyline([startLL, startLL], { color: drawColor, weight: drawWidth, opacity: 0.7, dashArray: '6,6', interactive: false }).addTo(map);
        map.dragging.disable();
      }

      function onMove(e) {
        if (preview && startLL) preview.setLatLngs([startLL, e.latlng]);
      }

      function onUp(e) {
        if (!startLL) return;
        var a = startLL;
        startLL = null;
        map.dragging.enable();
        if (preview) { map.removeLayer(preview); preview = null; }
        // A click or a twitch is not an arrow.
        if (map.latLngToContainerPoint(a).distanceTo(map.latLngToContainerPoint(e.latlng)) < 8) return;
        saveDrawing('arrow', [toPercent(a), toPercent(e.latlng)]).then(addSaved);
      }

      function cleanup() {
        map.off('mousedown', onDown);
        map.off('mousemove', onMove);
        map.off('mouseup', onUp);
        map.dragging.enable();
        if (preview) { map.removeLayer(preview); preview = null; }
        startLL = null;
      }

      map.on('mousedown', onDown);
      map.on('mousemove', onMove);
      map.on('mouseup', onUp);
      map._drawCleanup = cleanup;
    }

    // Highlighter: a broad translucent freehand stroke.
    function startHighlight() {
      setTool('highlight');
      var pts = [];
      var preview = null;
      var color = HIGHLIGHT_DEFAULT;
      var width = 18;

      function onDown(e) {
        if (activeTool !== 'highlight') return cleanup();
        color = colorPicked ? drawColor : HIGHLIGHT_DEFAULT;
        width = Ann ? Ann.highlightWidth(drawWidth) : 18;
        pts = [toPercent(e.latlng)];
        preview = L.polyline([e.latlng], { color: color, weight: width, opacity: 0.35, lineCap: 'round', lineJoin: 'round', interactive: false }).addTo(map);
        map.dragging.disable();
      }

      function onMove(e) {
        if (!preview) return;
        pts.push(toPercent(e.latlng));
        preview.addLatLng(e.latlng);
      }

      function onUp() {
        if (!preview) return;
        map.dragging.enable();
        var stroke = Ann ? Ann.fitStroke(pts) : pts;
        var shown = preview;
        preview = null;
        if (stroke.length < 2) { map.removeLayer(shown); return; }
        saveDrawing('highlight', stroke, { stroke_color: color, stroke_width: width, fill_alpha: 0.35 }).then(function (d) {
          map.removeLayer(shown);
          addSaved(d);
        });
      }

      function cleanup() {
        map.off('mousedown', onDown);
        map.off('mousemove', onMove);
        map.off('mouseup', onUp);
        map.dragging.enable();
        if (preview) { map.removeLayer(preview); preview = null; }
      }

      map.on('mousedown', onDown);
      map.on('mousemove', onMove);
      map.on('mouseup', onUp);
      map._drawCleanup = cleanup;
    }

    // Numbered step: each click places the next number, counting on from the
    // highest step on the map.
    function startStep() {
      setTool('step');

      function onClick(e) {
        if (activeTool !== 'step') return cleanup();
        var n = nextStep();
        pendingSteps.push(n);
        saveDrawing('step', [toPercent(e.latlng)], { text_content: String(n), stroke_width: 2 }).then(function (d) {
          pendingSteps.splice(pendingSteps.indexOf(n), 1);
          addSaved(d);
          if (activeTool === 'step' && Ann && typeof ctx.setHint === 'function') ctx.setHint(Ann.stepHint(nextStep()));
        });
      }

      function cleanup() {
        map.off('click', onClick);
      }

      map.on('click', onClick);
      map._drawCleanup = cleanup;
    }

    // Shapes palette: a room, area, water or wall is dragged out as a box, an
    // arrow from its tail to its tip, and a bubble is one click. Every shape
    // snaps to the grid (hold Alt to place freely). The new shape is selected
    // with its name ready to type, and the Select tool takes over.
    function startPlace(key) {
      var kind = Shapes ? Shapes.kindOf(key) : null;
      if (!kind) return;
      setTool('pal:' + key);
      var isBox = Shapes.isBoxType(kind.type);
      var isArrow = kind.type === 'arrow';
      var startLL = null;
      var preview = null;
      var placing = false;

      function finish(points) {
        var body = Shapes.bodyFor(key, points, { color: drawColor, width: drawWidth });
        if (!body || placing) return;
        placing = true;
        saveDrawing(body.type, body.points, body.opts).then(function (d) {
          placing = false;
          if (!d) return;
          addSaved(d);
          if (typeof ctx.setTool === 'function') ctx.setTool('move');
          else { cancelTool(); if (shapes) shapes.selectMode(true); }
          if (shapes) shapes.select(d.id, { focus: true });
        });
      }

      function onDown(e) {
        if (activeTool !== 'pal:' + key) return cleanup();
        startLL = e.latlng;
        var dash = { color: '#6366f1', weight: 2, dashArray: '5,5', interactive: false };
        preview = isBox ? L.rectangle([startLL, startLL], Object.assign({ fillOpacity: 0.12 }, dash))
          : L.polyline([startLL, startLL], Object.assign({ opacity: 0.8 }, dash));
        preview.addTo(map);
        map.dragging.disable();
      }

      function onMove(e) {
        if (!preview || !startLL) return;
        if (isBox) preview.setBounds([startLL, e.latlng]); else preview.setLatLngs([startLL, e.latlng]);
      }

      function onUp(e) {
        if (!startLL) return;
        var a = startLL;
        startLL = null;
        map.dragging.enable();
        if (preview) { map.removeLayer(preview); preview = null; }
        var on = !(e.originalEvent && e.originalEvent.altKey);
        var tiny = map.latLngToContainerPoint(a).distanceTo(map.latLngToContainerPoint(e.latlng)) < 8;
        var step = snapStep();
        var pa = toPercent(a), pb = toPercent(e.latlng);
        if (isBox) finish(Shapes.pointsOfBox(Shapes.placeBox(kind.type, pa, pb, tiny, step, on)));
        else finish(Shapes.placeArrow(pa, pb, tiny, step, on));
      }

      // A bubble is placed where it is clicked.
      function onClick(e) {
        if (activeTool !== 'pal:' + key) return cleanup();
        var on = !(e.originalEvent && e.originalEvent.altKey);
        finish(Shapes.placePoint(toPercent(e.latlng), snapStep(), on));
      }

      function cleanup() {
        map.off('mousedown', onDown);
        map.off('mousemove', onMove);
        map.off('mouseup', onUp);
        map.off('click', onClick);
        map.dragging.enable();
        if (preview) { map.removeLayer(preview); preview = null; }
        startLL = null;
      }

      if (isBox || isArrow) {
        map.on('mousedown', onDown);
        map.on('mousemove', onMove);
        map.on('mouseup', onUp);
      } else {
        map.on('click', onClick);
      }
      map._drawCleanup = cleanup;
    }

    // The pins this viewer can see, as { x, y, name } in map percent: a road
    // stop snaps to one and the road reads out the places it passes.
    function places() { return typeof ctx.places === 'function' ? ctx.places() : []; }

    // roadInfo is the line the selected road's bar shows: its places, its
    // length from the map's scale and its days on foot. Without a scale it
    // says where to set one, to those who may.
    function roadInfo(d) {
      if (!Roads) return '';
      var D = typeof ctx.getDisplay === 'function' ? ctx.getDisplay() : null;
      var r = Roads.readout(d, { mapW: w, mapH: h, scale: D && D.measure, places: places() });
      var parts = [];
      if (r.via.length >= 2) parts.push(r.via.join(' → '));
      if (r.distance) parts.push(r.distance);
      if (r.days) parts.push(r.days);
      if (!r.distance && ctx.canSetScale) parts.push('Set the map\'s scale in Measure to see how far it is');
      return parts.join(' · ');
    }

    // Road: click each place in order and a curve joins them. Clicking the
    // last stop again (a double-click does) or Enter finishes; Backspace takes
    // back a stop; Esc drops the road. The new road is then selected so it can
    // be named and given a kind.
    function startRoad() {
      if (!Roads) return;
      setTool('road');
      var stops = [];
      var group = L.layerGroup().addTo(map);
      var line = L.polyline([], { className: 'mp-road-draft', interactive: false }).addTo(group);
      var saving = false;
      var cursor = null;
      roadDraft = { stops: stops, finish: finish, back: back, clear: clear, add: function (ll) { onClick({ latlng: ll }); } };

      function redraw() {
        var pts = cursor ? stops.concat([cursor]) : stops;
        line.setLatLngs(Roads.curve(pts).map(toLatLng));
        group.eachLayer(function (l) { if (l !== line) group.removeLayer(l); });
        stops.forEach(function (p) {
          group.addLayer(L.marker(toLatLng(p), {
            interactive: false, keyboard: false,
            icon: L.divIcon({ className: 'mp-road-stop-icon', html: '<div class="mp-road-stop"></div>', iconSize: [10, 10], iconAnchor: [5, 5] })
          }));
        });
      }

      function onClick(e) {
        if (activeTool !== 'road') return cleanup();
        if (saving) return;
        var hit = Roads.snap(map, e.latlng, places(), toLatLng, toPercent);
        var last = stops[stops.length - 1];
        if (last) {
          var a = map.latLngToContainerPoint(toLatLng(last)), b = map.latLngToContainerPoint(toLatLng(hit.pt));
          // Clicking the last stop again finishes the road.
          if (Math.hypot(a.x - b.x, a.y - b.y) < Roads.SNAP_PX / 2) { finish(); return; }
        }
        if (stops.length >= Roads.MAX_STOPS) { Chronicle.notify('A road has at most ' + Roads.MAX_STOPS + ' stops', 'error'); return; }
        stops.push(hit.pt);
        redraw();
      }

      function onMove(e) {
        if (!stops.length) return;
        cursor = toPercent(e.latlng);
        redraw();
      }

      function back() {
        if (!stops.length) return false;
        stops.pop();
        redraw();
        return true;
      }

      function clear() {
        if (!stops.length) return false;
        stops.length = 0;
        cursor = null;
        redraw();
        return true;
      }

      function finish() {
        if (saving) return true;
        if (stops.length < Roads.MIN_STOPS) {
          Chronicle.notify('Click at least two places for a road', 'info');
          return true;
        }
        saving = true;
        saveDrawing('road', stops.slice(), { stroke_color: '#8a5a2c', stroke_width: 4 }).then(function (d) {
          saving = false;
          if (!d) return;
          clear();
          addSaved(d);
          if (typeof ctx.setTool === 'function') ctx.setTool('move');
          else { cancelTool(); if (shapes) shapes.selectMode(true); }
          if (shapes) shapes.select(d.id, { focus: true });
        });
        return true;
      }

      function cleanup() {
        map.off('click', onClick);
        map.off('mousemove', onMove);
        map.removeLayer(group);
        roadDraft = null;
      }

      map.on('click', onClick);
      map.on('mousemove', onMove);
      map._drawCleanup = cleanup;
    }

    // --- Tool State ---

    function setTool(tool) {
      // Clean up previous tool.
      if (map._drawCleanup) {
        map._drawCleanup();
        map._drawCleanup = null;
      }
      activeTool = tool;
      map.getContainer().style.cursor = tool ? 'crosshair' : '';
      if (Ann) Ann.closePopover();
    }

    function cancelTool() {
      setTool(null);
    }

    // --- Public API (driven by the page's tool rail) ---

    var starters = {
      freehand: startFreehand,
      rectangle: startRectangle,
      ellipse: startCircle,
      polygon: startPolygon,
      text: function () { startWords('text'); },
      shadow: startShadow,
      arrow: startArrow,
      highlight: startHighlight,
      step: startStep,
      callout: function () { startWords('callout'); },
      road: startRoad
    };
    // The Shapes palette's tools are 'pal:' plus the palette key.
    if (Shapes) Shapes.KINDS.forEach(function (k) { starters['pal:' + k.key] = function () { startPlace(k.key); }; });

    ctx.draw = {
      start: function (shape) {
        if (shape === 'shadow' && !ctx.canShadow) return;
        if (isScribe && starters[shape]) starters[shape]();
      },
      cancel: cancelTool,
      setStyle: function (st) {
        if (st.color) drawColor = st.color;
        if (st.width) drawWidth = st.width;
        if (st.picked !== undefined) colorPicked = !!st.picked;
      },
      setShadowStrength: function (a) { shadowStrength = a >= 0.7 ? 0.85 : 0.5; },
      undo: undoLast,
      setVisible: function (on) {
        if (on) map.addLayer(drawingLayer); else map.removeLayer(drawingLayer);
      },
      count: function () { return drawingCount; },
      addPicture: addPicture,
      // Pictures can be picked only while the move tool is active; any other
      // tool gets every click.
      // Shapes are picked under the same tool, so this turns both.
      pictureSelectMode: function (on) {
        if (pictures) pictures.selectMode(on);
        if (shapes) shapes.selectMode(on);
      },
      // The Road tool's keys: Enter finishes the road, Backspace takes back the
      // last stop. True when the key was the road's.
      roadKey: function (e) {
        if (!roadDraft) return false;
        if (e.key === 'Enter') return roadDraft.finish();
        if (e.key === 'Backspace') return roadDraft.back();
        return false;
      },
      // A pin clicked while the Road tool runs is the road's next stop.
      roadAddPoint: function (latlng) { if (roadDraft) roadDraft.add(latlng); },
      // Esc: true when it only deselected a shape or picture (or left cropping),
      // or dropped a road being clicked out.
      escape: function () {
        if (roadDraft && roadDraft.clear()) return true;
        if (shapes && shapes.escape()) return true;
        return pictures ? pictures.escape() : false;
      },
      // Delete key: true when a shape or picture was selected (the confirm follows).
      deleteSelected: function () {
        if (shapes && shapes.deleteSelected()) return true;
        return pictures ? pictures.deleteSelected() : false;
      },
      // The number the step tool places next, for the hint.
      nextStep: nextStep
    };

    // --- Init ---

    loadDrawings();
  }
})();
