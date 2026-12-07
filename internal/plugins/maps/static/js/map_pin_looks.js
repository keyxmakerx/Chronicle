/**
 * map_pin_looks.js: the pin finishes a map can wear (Map settings, "Pin
 * finish"). Each finish draws a pin inside the same 30x38 box as a flat pin,
 * so a fancier pin never takes more room or moves the spot it marks.
 *
 * Tiny pieces draw a small game piece for the icons that have one (a castle
 * for a city, a cottage for a town, a banner-bearer for the party, a chest, a
 * scroll, a spirit for danger); any other icon stands on a round token so a
 * pin never loses the icon someone chose. The other finishes keep the icon
 * and change the body: enamel, a gold medallion, an inked stamp, a metal tack.
 *
 * Colours come from the pin (validated hex on the server); shading is laid
 * over them with shared, colour-free gradients, so one set of gradients
 * serves every pin and the kind colour stays the pin's own. "Flat" is not
 * here: the viewer draws it with its own shapes.
 */
(function () {
  'use strict';

  var FINISHES = ['piece', 'enamel', 'medal', 'stamp', 'metal'];

  // The gradients every finish shares, added to the page once. A zero-size
  // SVG rather than display:none, which stops some browsers painting them.
  var DEFS = '<svg xmlns="http://www.w3.org/2000/svg" width="0" height="0" style="position:absolute;width:0;height:0;overflow:hidden" aria-hidden="true" focusable="false"><defs>'
    + '<radialGradient id="cpl-shine" cx="35%" cy="28%" r="75%"><stop offset="0" stop-color="#fff" stop-opacity=".55"/><stop offset=".55" stop-color="#fff" stop-opacity="0"/><stop offset="1" stop-color="#000" stop-opacity=".35"/></radialGradient>'
    + '<linearGradient id="cpl-gold" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#f6e27a"/><stop offset=".5" stop-color="#c9970f"/><stop offset="1" stop-color="#7a5806"/></linearGradient>'
    + '<linearGradient id="cpl-steel" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#f8fafc"/><stop offset=".35" stop-color="#94a3b8"/><stop offset=".6" stop-color="#e2e8f0"/><stop offset="1" stop-color="#334155"/></linearGradient>'
    // Bands of light and dark across the head, the way polished metal
    // reflects a room, over the kind's colour.
    + '<linearGradient id="cpl-metal" x1="0" y1="0" x2=".35" y2="1"><stop offset="0" stop-color="#fff" stop-opacity=".7"/><stop offset=".3" stop-color="#fff" stop-opacity=".05"/><stop offset=".55" stop-color="#000" stop-opacity=".5"/><stop offset=".75" stop-color="#fff" stop-opacity=".3"/><stop offset="1" stop-color="#000" stop-opacity=".55"/></linearGradient>'
    // Light from the upper left on a piece: a lit face and a shaded one.
    + '<linearGradient id="cpl-side" x1="0" y1="0" x2="1" y2=".25"><stop offset="0" stop-color="#fff" stop-opacity=".28"/><stop offset=".5" stop-color="#fff" stop-opacity="0"/><stop offset=".52" stop-color="#000" stop-opacity=".18"/><stop offset="1" stop-color="#000" stop-opacity=".42"/></linearGradient>'
    + '</defs></svg>';

  function ensureDefs(doc) {
    doc = doc || (typeof document !== 'undefined' ? document : null);
    if (!doc || doc.getElementById('cpl-shine')) return;
    var holder = doc.createElement('div');
    holder.innerHTML = DEFS;
    doc.body.appendChild(holder.firstChild);
  }

  // Only a plain hex colour reaches the markup; anything else is grey.
  function safeColor(c) {
    return /^#([0-9a-f]{3}|[0-9a-f]{6})$/i.test(c || '') ? c : '#6b7280';
  }

  var EDGE = ' stroke="#0009" stroke-width=".7" stroke-linejoin="round"';
  function lit(d) { return '<path d="' + d + '" fill="url(#cpl-side)"/>'; }
  function body(d, c) { return '<path d="' + d + '" fill="' + c + '"' + EDGE + '/>' + lit(d); }
  // The plinth every piece stands on; its middle is the point on the map.
  function base(c) {
    return '<ellipse cx="15" cy="35.6" rx="11" ry="2.6" fill="#0006"/>'
      + '<ellipse cx="15" cy="34.4" rx="10.5" ry="2.7" fill="' + c + '"' + EDGE + '/>'
      + '<ellipse cx="15" cy="34.4" rx="10.5" ry="2.7" fill="#000" fill-opacity=".35"/>'
      + '<path d="M5.6 33.6a10.5 2.7 0 0 1 18.8 0" fill="none" stroke="#fff" stroke-opacity=".35" stroke-width=".6"/>';
  }

  // The drawn pieces, keyed by the shape; PIECE_OF maps catalog icons to them.
  var PIECES = {
    castle: function (c) {
      var keep = 'M6 34V15h2.6v2h2.2v-2H12v-5h1.8v2h2.4v-2H18v5h1.2v2h2.2v-2H24v19z';
      return body(keep, c)
        + '<path d="M12.6 34v-4.4a2.4 2.4 0 0 1 4.8 0V34z" fill="#0b0b0b" fill-opacity=".75"/>'
        + '<path d="M14.4 14.5h1.2v2.4h-1.2zM8.6 21h1.4v2.6H8.6zM20 21h1.4v2.6H20z" fill="#fde68a" fill-opacity=".85"/>';
    },
    cottage: function (c) {
      return body('M8 21h14v13H8z', c)
        + '<path d="M5.5 22L15 11.5 24.5 22z" fill="' + c + '"' + EDGE + '/><path d="M5.5 22L15 11.5 24.5 22z" fill="#000" fill-opacity=".38"/>'
        + '<path d="M19 15.6V12h2.4v6.2z" fill="#57534e"' + EDGE + '/>'
        + '<path d="M13.2 34v-6h3.6v6z" fill="#0b0b0b" fill-opacity=".7"/><path d="M9.8 25h2.4v2.4H9.8z" fill="#fde68a" fill-opacity=".9"/>';
    },
    spirit: function (c) {
      var hood = 'M7 34c0-12.5 3-21 8-21s8 8.5 8 21l-2.6-2-2.7 2-2.7-2-2.7 2-2.7-2z';
      return body(hood, c)
        + '<path d="M11 21.6c0-1.2 2.6-1.2 2.6 0s-.6 1.8-1.3 1.8-1.3-.6-1.3-1.8zM16.4 21.6c0-1.2 2.6-1.2 2.6 0s-.6 1.8-1.3 1.8-1.3-.6-1.3-1.8z" fill="#fef08a"/>';
    },
    scroll: function (c) {
      return body('M9.5 14h11v19h-11z', c)
        + '<rect x="7.5" y="11.6" width="15" height="3.4" rx="1.7" fill="' + c + '"' + EDGE + '/><rect x="7.5" y="11.6" width="15" height="3.4" rx="1.7" fill="#000" fill-opacity=".3"/>'
        + '<rect x="7.5" y="31" width="15" height="3.4" rx="1.7" fill="' + c + '"' + EDGE + '/><rect x="7.5" y="31" width="15" height="3.4" rx="1.7" fill="#000" fill-opacity=".3"/>'
        + '<path d="M12 18.5h6M12 22h6M12 25.5h4" stroke="#fff" stroke-opacity=".7" stroke-width="1"/>';
    },
    chest: function (c) {
      return body('M6.5 22h17v12h-17z', c)
        + '<path d="M6.5 22c0-6.5 17-6.5 17 0z" fill="' + c + '"' + EDGE + '/><path d="M6.5 22c0-6.5 17-6.5 17 0z" fill="#000" fill-opacity=".25"/>'
        + '<path d="M6.5 22h17M10 17.4V34M20 17.4V34" stroke="#c9970f" stroke-width="1.3"/>'
        + '<rect x="13.4" y="21" width="3.2" height="4.2" rx=".6" fill="url(#cpl-gold)" stroke="#5c4205" stroke-width=".4"/>';
    },
    // The party: a pawn carrying the banner.
    banner: function (c) {
      return '<path d="M20.5 6v28" stroke="#3f3f46" stroke-width="1.3" stroke-linecap="round"/>'
        + '<path d="M21 6.4h7l-2 3 2 3h-7z" fill="' + c + '"' + EDGE + '/><path d="M21 6.4h7l-2 3 2 3h-7z" fill="url(#cpl-side)"/>'
        + body('M8 34c0-4.5 1.6-7.5 3.4-9.4a5 5 0 1 1 5.2 0C18.4 26.5 20 29.5 20 34z', c);
    }
  };
  var PIECE_OF = {
    'fa-chess-rook': 'castle', 'fa-city': 'castle', 'fa-shield-halved': 'castle', 'fa-monument': 'castle',
    'fa-house': 'cottage', 'fa-building': 'cottage', 'fa-shop': 'cottage', 'fa-wine-glass': 'cottage',
    'fa-skull': 'spirit', 'fa-skull-crossbones': 'spirit',
    'fa-book-open': 'scroll', 'fa-scroll': 'scroll',
    'fa-gem': 'chest',
    'fa-flag': 'banner'
  };

  // A token for every other icon: a round piece standing on the plinth, its
  // face the kind's colour with the pin's own icon on it.
  function token(c) {
    return '<path d="M13.4 28h3.2v6h-3.2z" fill="#3f3f46"/>'
      + '<circle cx="15" cy="18.5" r="10" fill="url(#cpl-gold)"/>'
      + '<circle cx="15" cy="18.5" r="8.4" fill="' + c + '"/><circle cx="15" cy="18.5" r="8.4" fill="url(#cpl-shine)"/>';
  }

  var ICON_ON = {
    enamel: { cx: 15, cy: 15.5, fs: 11, color: '#fff' },
    medal: { cx: 15, cy: 15, fs: 11, color: '#fff3c4' },
    stamp: { cx: 15, cy: 22, fs: 11.5, color: '#3b2f1e' },
    metal: { cx: 15, cy: 11, fs: 9, color: '#fff' },
    token: { cx: 15, cy: 18.5, fs: 9.5, color: '#fff' }
  };

  var BODIES = {
    enamel: function (c) {
      var drop = 'M15 37s-12-12.5-12-22a12 12 0 0 1 24 0c0 9.5-12 22-12 22z';
      var inner = 'M15 34s-9.8-10.5-9.8-19a9.8 9.8 0 0 1 19.6 0c0 8.5-9.8 19-9.8 19z';
      return '<path d="' + drop + '" fill="url(#cpl-gold)" stroke="#5c4205" stroke-width=".8"/>'
        + '<path d="' + inner + '" fill="' + c + '"/><path d="' + inner + '" fill="url(#cpl-shine)"/>'
        + '<path d="M8.5 9.5a8 8 0 0 1 6-3.6" stroke="#fff" stroke-opacity=".8" stroke-width="1.6" fill="none" stroke-linecap="round"/>';
    },
    medal: function (c) {
      return '<path d="M15 37l-3.2-8h6.4z" fill="url(#cpl-gold)"/><circle cx="15" cy="15" r="13" fill="url(#cpl-gold)" stroke="#5c4205" stroke-width=".6"/>'
        + '<circle cx="15" cy="15" r="10.4" fill="' + c + '" stroke="#fff3c4" stroke-width=".8"/>'
        + '<circle cx="15" cy="15" r="11.8" fill="none" stroke="#fff3c4" stroke-width="1.2" stroke-dasharray=".1 3.1" stroke-linecap="round"/>';
    },
    stamp: function (c) {
      return '<path d="M14.3 33.5h1.4v4h-1.4z" fill="#3b2f1e"/><circle cx="15" cy="22" r="11.5" fill="#f3e9cf" stroke="#3b2f1e" stroke-width="1.6"/>'
        + '<circle cx="15" cy="22" r="9" fill="none" stroke="' + c + '" stroke-width="1.6" stroke-dasharray="2 1.4"/>';
    },
    // A push-pin: a steel needle under a polished head in the kind's colour.
    metal: function (c) {
      // The needle is a filled sliver, not a stroked line: a gradient on a
      // zero-width line has no box to fill and draws nothing.
      return '<path d="M13.9 19.5h2.2l-.7 17.3h-.8z" fill="url(#cpl-steel)" stroke="#334155" stroke-width=".35"/>'
        + '<ellipse cx="15" cy="20.6" rx="5.2" ry="1.6" fill="url(#cpl-steel)" stroke="#1e293b" stroke-width=".5"/>'
        + '<circle cx="15" cy="11" r="10" fill="' + c + '"/><circle cx="15" cy="11" r="10" fill="url(#cpl-metal)"/>'
        + '<circle cx="15" cy="11" r="10" fill="none" stroke="url(#cpl-steel)" stroke-width="1.6"/>'
        + '<ellipse cx="11" cy="6.4" rx="3.2" ry="1.6" transform="rotate(-30 11 6.4)" fill="#fff" fill-opacity=".75"/>';
    }
  };

  /**
   * look returns how one pin is drawn in a finish: the SVG body (viewBox
   * 0 0 30 38), where its icon sits (null when the piece is the icon), and
   * the point on the map (ax, ay) in the same box. null for an unknown or
   * flat finish, which the viewer draws itself.
   */
  function look(finish, icon, color) {
    var c = safeColor(color);
    var svg, ico, ay = 37;
    if (finish === 'piece') {
      var shape = PIECE_OF[icon];
      svg = base(c) + (shape ? PIECES[shape](c) : token(c));
      ico = shape ? null : ICON_ON.token;
      ay = 34.4;
    } else if (BODIES[finish]) {
      svg = BODIES[finish](c);
      ico = ICON_ON[finish];
    } else {
      return null;
    }
    return {
      svg: '<svg viewBox="0 0 30 38" aria-hidden="true" data-finish="' + finish + '">' + svg + '</svg>',
      ico: ico,
      ax: 15,
      ay: ay
    };
  }

  var api = { FINISHES: FINISHES, look: look, ensureDefs: ensureDefs, pieceOf: function (icon) { return PIECE_OF[icon] || null; } };
  if (typeof window !== 'undefined') window.ChronicleMapPinLooks = api;
  if (typeof module !== 'undefined' && module.exports) module.exports = api;
})();
