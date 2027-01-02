/**
 * calendar_event_sky.js — what an event does to the sky, as the event editor
 * edits it: which sight it is, which moons it is for, and the few details that
 * sight reads. Pure apart from making markup, so calendar_event_sky.test.mjs
 * runs it as is; calendar_event_drawer.js owns the section and its events.
 *
 * The stored value is the event's payload (sky_event.go's SkyEventPayload).
 * form.base is the payload as it was read: a field this form does not offer
 * is kept, so opening and changing an event never loses what the AI or the
 * generator wrote in it.
 *
 * Security: every name is escaped with Chronicle.escapeHtml.
 */
(function () {
  'use strict';

  // one: the sight happens to a single moon. two: it needs a pair. moon
  // without either: any number of moons. The rest name the details it reads.
  var TYPES = [
    { id: 'blood', group: 'moon', label: 'Blood moon', moon: true, says: '{moons} full and blood red.' },
    { id: 'eclipse', group: 'moon', label: 'Eclipse of a moon', moon: true, says: 'A shadow crosses {moons}.' },
    { id: 'harvest', group: 'moon', label: 'Harvest moon', moon: true, says: '{moons} low, large and golden.' },
    { id: 'hunters-moon', group: 'moon', label: 'Hunter’s moon', moon: true, says: '{moons} full and amber, rising early.' },
    { id: 'blue-moon', group: 'moon', label: 'Blue moon', moon: true, says: '{moons} full, with a cold blue light.' },
    { id: 'magic', group: 'moon', label: 'Enchanted moon', moon: true, says: 'A strange light gathers around {moons}.' },
    { id: 'conjunction', group: 'moon', label: 'Moons meeting', moon: true, two: true, says: '{moons} full, side by side.' },
    { id: 'eclipse-solar', group: 'sun', label: 'Eclipse of the sun', moon: true, one: true, eclipse: true, says: '{moons} crossing the sun at midday.' },
    { id: 'dark-night', group: 'sun', label: 'Dark night', says: 'No moon at all, and every star out.' },
    { id: 'comet', group: 'sight', label: 'Comet', where: true, color: true, strength: true, says: 'A comet hangs in the sky all night.' },
    { id: 'shooting-star', group: 'sight', label: 'Falling star', where: true, color: true, strength: true, says: 'One bright star falls.' },
    { id: 'meteor-shower', group: 'sight', label: 'Meteor shower', where: true, color: true, rate: true, says: 'Falling stars through the small hours.' },
    { id: 'meteor-storm', group: 'sight', label: 'Meteor storm', where: true, color: true, says: 'More falling stars than anyone can count.' },
    { id: 'star-fall', group: 'sight', label: 'A star comes down', where: true, color: true, says: 'A star falls all the way to the ground.' },
    { id: 'aurora', group: 'sight', label: 'Northern lights', where: true, colors: true, strength: true, says: 'Curtains of light move across the sky.' },
    { id: 'arcane-aurora', group: 'sight', label: 'Arcane lights', where: true, colors: true, strength: true, says: 'Lights that follow no wind anyone knows.' },
    { id: 'custom', group: 'sight', label: 'A sight of your own', where: true, color: true, strength: true, shape: true, says: 'Pick a shape, a colour and where it stands.' }
  ];
  var GROUPS = [['moon', 'The moons'], ['sun', 'Sun and dark'], ['sight', 'In the night sky']];
  var COMPASS = [['N', 'North'], ['NE', 'North-east'], ['E', 'East'], ['SE', 'South-east'], ['S', 'South'], ['SW', 'South-west'], ['W', 'West'], ['NW', 'North-west']];
  var HEIGHTS = [['low', 'Low'], ['mid', 'Halfway up'], ['high', 'High']];
  var STRENGTHS = [[0.35, 'Faint'], [0.65, 'Clear'], [1, 'Brilliant']];
  var RATES = [[15, 'A few'], [60, 'Many'], [140, 'Countless']];
  var ECLIPSES = [['total', 'Total'], ['annular', 'Ring of fire'], ['partial', 'Partial']];
  var SHAPES = [['glow', 'A glow'], ['star', 'A new star'], ['ring', 'A ring'], ['streak', 'A streak'], ['comet', 'A comet'], ['curtain', 'A curtain'], ['veil', 'A veil'], ['doorway', 'A doorway']];
  var SIZES = [['small', 'Small'], ['medium', 'Medium'], ['large', 'Large']];
  var HEX = /^#[0-9a-fA-F]{6}$/;
  // What the colour field opens on, for a sight with none of its own yet.
  var START_COLOR = '#ffd9a0', START_COLORS = ['#7ee0b0', '#8f9bff'];

  function esc(s) { return Chronicle.escapeHtml(String(s == null ? '' : s)); }
  function typeOf(id) { return TYPES.filter(function (t) { return t.id === id; })[0] || null; }
  function clone(o) { return JSON.parse(JSON.stringify(o)); }

  // The form for a stored payload. Returns null when the payload belongs to
  // something else that must not be overwritten from here.
  function fromPayload(raw, moons) {
    var p = null;
    if (raw) { try { p = JSON.parse(raw); } catch (e) { return null; } }
    if (!p || typeof p !== 'object' || p.type === 'generated') return { type: '', base: null, touched: false };
    if (!typeOf(p.type)) return null;
    // A moon since deleted would have no chip to take it off and refuse the save.
    if (moons && Array.isArray(p.moons)) p.moons = p.moons.filter(function (id) { return moons.some(function (m) { return m.id === id; }); });
    return { type: p.type, base: p, touched: false };
  }

  // Moves the form to another sight, with moons that make sense for it: the
  // ones already chosen, else the moon the event repeats by, else the first.
  function setType(form, id, moons, hint) {
    var t = typeOf(id), ids = moons.map(function (m) { return m.id; });
    form.touched = true;
    form.type = t ? id : '';
    if (!t) return form;
    var b = form.base = form.base || {};
    b.type = id;
    if (t.strength && b.intensity == null) b.intensity = STRENGTHS[1][0];
    if (t.rate && b.rate_per_hour == null) b.rate_per_hour = RATES[1][0];
    if (!t.moon) { delete b.moons; return form; }
    var have = (b.moons || []).filter(function (m) { return ids.indexOf(m) >= 0; });
    if (!have.length && ids.length) have = [ids.indexOf(hint) >= 0 ? hint : ids[0]];
    if (t.one) have = have.slice(0, 1);
    if (t.two && have.length < 2) ids.forEach(function (m) { if (have.length < 2 && have.indexOf(m) < 0) have.push(m); });
    b.moons = have;
    return form;
  }
  function toggleMoon(form, id) {
    var t = typeOf(form.type), b = form.base;
    if (!t || !t.moon) return;
    var list = (b.moons || []).slice(), at = list.indexOf(id);
    form.touched = true;
    if (t.one) b.moons = [id];
    else if (at < 0) b.moons = list.concat(id).slice(-8);
    else if (list.length > (t.two ? 2 : 1)) { list.splice(at, 1); b.moons = list; }
  }
  function set(form, key, value) {
    var b = form.base;
    if (!b) return;
    form.touched = true;
    if (key === 'compass' || key === 'altitude') {
      b.direction = Object.assign({ compass: 'S', altitude: 'mid' }, b.direction);
      b.direction[key] = value;
    } else if (key === 'color') {
      if (HEX.test(value)) b.color = value; else delete b.color;
    } else if (key === 'color0' || key === 'color1') {
      if (!HEX.test(value)) { delete b.colors; return; }
      b.colors = (b.colors && b.colors.length === 2 ? b.colors : START_COLORS).slice();
      b.colors[key === 'color1' ? 1 : 0] = value;
    } else if (key === 'intensity' || key === 'rate_per_hour') b[key] = +value;
    else b[key] = value;
  }

  // What is wrong with the form, in words, or null.
  function validate(form, moons) {
    var t = typeOf(form.type);
    if (!form.touched || !t || !t.moon) return null;
    if (t.two && moons.length < 2) return 'Moons can only meet on a calendar with two moons or more.';
    if (!(form.base.moons || []).length) return 'Pick a moon for what happens in the sky, or choose “Nothing special”.';
    return null;
  }

  // The payload to save: undefined leaves the stored one alone, null clears
  // it. The generator's mark goes, since this event is now someone's own.
  function toPayload(form) {
    if (!form || !form.touched) return undefined;
    if (!form.type) return null;
    var p = clone(form.base);
    delete p.generated;
    return JSON.stringify(p);
  }

  function listed(names) {
    return names.length < 2 ? names.join('') : names.slice(0, -1).join(', ') + ' and ' + names[names.length - 1];
  }
  function sentence(form, moons) {
    var t = typeOf(form.type);
    if (!t) return '';
    var on = (form.base.moons || []).map(function (id) { return (moons.filter(function (m) { return m.id === id; })[0] || {}).name; }).filter(Boolean);
    return t.says.replace('{moons}', on.length ? listed(on) : 'The moon');
  }

  // ---- markup ----
  function segs(key, label, opts, cur) {
    return '<div class="fld">' + label + '<div class="segs" role="group" aria-label="' + label + '">' + opts.map(function (o) {
      return '<button type="button" data-sky="' + key + '" data-v="' + o[0] + '" aria-pressed="' + (String(o[0]) === String(cur)) + '">' + o[1] + '</button>';
    }).join('') + '</div></div>';
  }
  function pick(key, label, opts, cur) {
    return '<select data-skyf="' + key + '" aria-label="' + label + '">' + opts.map(function (o) {
      return '<option value="' + o[0] + '"' + (o[0] === cur ? ' selected' : '') + '>' + o[1] + '</option>';
    }).join('') + '</select>';
  }
  function nearest(opts, v) {
    return v == null ? null : opts.reduce(function (a, o) { return Math.abs(o[0] - v) < Math.abs(a[0] - v) ? o : a; })[0];
  }

  function html(form, moons) {
    var t = typeOf(form.type), b = form.base || {};
    var h = '<h4>In the sky</h4><label class="fld"><span class="sr">What happens in the sky</span><select class="erep" id="cal5-skyT">' +
      '<option value="">Nothing special</option>' + GROUPS.map(function (g) {
        var own = TYPES.filter(function (x) { return x.group === g[0] && (x.id === form.type || (!x.moon || moons.length >= (x.two ? 2 : 1))); });
        return own.length ? '<optgroup label="' + g[1] + '">' + own.map(function (x) {
          return '<option value="' + x.id + '"' + (x.id === form.type ? ' selected' : '') + '>' + x.label + '</option>';
        }).join('') + '</optgroup>' : '';
      }).join('') + '</select></label>';
    if (!t) return h;
    h += '<p class="rsum" aria-live="polite">' + esc(sentence(form, moons)) + '</p>';
    if (t.moon && moons.length > 1) {
      h += '<div class="fld">' + (t.one ? 'Which moon' : 'Which moons') + '<div class="chips" role="group" aria-label="Which moons">' + moons.map(function (m) {
        var c = Chronicle.calendarColor ? Chronicle.calendarColor(m.color) : '';
        return '<button type="button" data-sky="moon" data-v="' + m.id + '" aria-pressed="' + ((b.moons || []).indexOf(m.id) >= 0) + '">' +
          '<i class="skdot"' + (c ? ' style="background:' + c + '"' : '') + '></i>' + esc(m.name) +
          (m.hidden_from_players ? ' <i class="fa-solid fa-eye-slash" aria-label="hidden from players"></i>' : '') + '</button>';
      }).join('') + '</div></div>';
    }
    if (t.eclipse) h += segs('subtype', 'How much it covers', ECLIPSES, b.subtype || 'total');
    if (t.shape) h += '<div class="erow sk2"><span class="rl">Shape</span>' + pick('shape', 'Shape', SHAPES, b.shape || 'glow') + pick('size', 'Size', SIZES, b.size || 'medium') + '</div>';
    if (t.where) {
      var d = b.direction || {};
      h += '<div class="erow sk2"><span class="rl">Where</span>' + pick('compass', 'Direction', COMPASS, d.compass || 'S') + pick('altitude', 'Height', HEIGHTS, d.altitude || 'mid') + '</div>';
    }
    if (t.rate) h += segs('rate_per_hour', 'How many', RATES, nearest(RATES, b.rate_per_hour));
    if (t.strength) h += segs('intensity', 'How bright', STRENGTHS, nearest(STRENGTHS, b.intensity));
    if (t.color || t.colors) {
      var own = t.color ? HEX.test(b.color || '') : !!(b.colors && b.colors.length), cs = (b.colors || []).concat(START_COLORS.slice((b.colors || []).length));
      h += '<div class="fld">Colour<div class="skcol">' + (t.color
        ? '<input type="color" data-skyf="color" aria-label="Colour" value="' + (own ? b.color : START_COLOR) + '">'
        : '<input type="color" data-skyf="color0" aria-label="First colour" value="' + cs[0] + '"><input type="color" data-skyf="color1" aria-label="Second colour" value="' + cs[1] + '">') +
        (own ? '<button type="button" class="rlq" data-sky="' + (t.color ? 'color' : 'color0') + '" data-v="">Back to its natural colour</button>' : '<span class="rlhint">Its natural colour until you pick one</span>') + '</div></div>';
    }
    return h;
  }

  var api = { TYPES: TYPES, typeOf: typeOf, fromPayload: fromPayload, setType: setType, toggleMoon: toggleMoon, set: set, validate: validate, toPayload: toPayload, sentence: sentence, html: html };
  window.Chronicle = window.Chronicle || {};
  Chronicle.calendarEventSky = api;
  if (typeof module !== 'undefined' && module.exports) module.exports = api;
})();
