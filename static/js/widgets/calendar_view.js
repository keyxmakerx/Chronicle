/**
 * calendar_view.js — the calendar's own page. Renders the month grid, the
 * day-card and era-card fold-outs, event icons/glance/full-detail, moons
 * (silhouette + moon view), and the calendar-switcher hub popover —
 * everything the read-only (Player) surface needs. Follows the signed
 * mockups' CSS and markup; see internal/plugins/calendar/.ai.md.
 *
 * Mount: data-widget="calendar_view"
 * Config (see view.templ's mount div):
 *   data-campaign-id, data-calendar-id, data-can-edit, data-can-author-dm-only,
 *   data-role (numeric campaigns.Role), data-api-base
 *
 * calendar_editor.js (active only where data-can-edit="true") augments this
 * widget after it mounts: it reads `el.calendarView` (the API this file
 * attaches to the mount element once init() finishes) or listens for the
 * 'calendarv5:ready' event if it runs first for any reason.
 */
(function () {
  'use strict';

  // ---------------------------------------------------------------------
  // Small date-math module, ported term-for-term from
  // internal/plugins/calendar/model.go so a recurring event's occurrence
  // days, the weekday grid column and moon phase can never disagree with
  // the server. dayIndex mirrors Calendar.absDayIndex exactly (a
  // real-time calendar's Gregorian JDN, the leap-aware absoluteDay
  // otherwise) and is the one day counter every
  // caller here goes through — recurrence base/target, the weekday
  // column, span containment, past/today comparison — the same
  // reconciliation Calendar.absDayIndex's own doc comment describes
  // server-side. weekdayCol additionally mirrors WeekdayIndex's
  // MonthStartsNewWeek branch (day 1 of every month restarts the week; a
  // day inside an intercalary month on such a calendar belongs to no
  // week at all, signaled -1 — see view_helpers.go's buildMonthGrid for
  // the server's own "place it from the first column" handling of that).
  // ---------------------------------------------------------------------
  var CalDate = {
    mod: function (a, n) { return ((a % n) + n) % n; },

    usesRealTime: function (cal) {
      // Mirrors Calendar.UsesRealTime exactly: Mode == reallife AND
      // TracksRealTime, not mode alone. A manual (non-real-time) reallife
      // calendar keeps its stored month/weekday geometry server-side (its
      // own doc comment: "behaves exactly as before real-time support
      // existed"), so mode alone would show a 29 February and JDN-based
      // weekdays the server never produces for that calendar.
      return cal.mode === 'reallife' && !!cal.tracks_real_time;
    },

    // countsGregorian mirrors Calendar.countsGregorian: the real day count,
    // for a calendar that follows the clock or a real-world one that carries
    // the Gregorian leap pair (4, 2000) and the real months.
    countsGregorian: function (cal) {
      if (CalDate.usesRealTime(cal)) return true;
      var ms = cal.months || [];
      return cal.mode === 'reallife' && cal.leap_year_every === 4 && cal.leap_year_offset === 2000 && ms.length === 12 &&
        [31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31].every(function (n, i) { return ms[i].days === n && (ms[i].leap_year_days || 0) === (i === 1 ? 1 : 0); });
    },

    monthDaysNative: function (year, month1) {
      return new Date(Date.UTC(year, month1, 0)).getUTCDate();
    },

    yearLength: function (cal) {
      var total = 0;
      (cal.months || []).forEach(function (m) { total += m.days; });
      return total;
    },

    isLeapYear: function (cal, year) {
      if (!cal.leap_year_every || cal.leap_year_every <= 0) return false;
      return CalDate.mod(year - cal.leap_year_offset, cal.leap_year_every) === 0;
    },

    yearLengthForYear: function (cal, year) {
      var total = 0, leap = CalDate.isLeapYear(cal, year);
      (cal.months || []).forEach(function (m) { total += m.days; if (leap) total += (m.leap_year_days || 0); });
      return total;
    },

    monthDays: function (cal, month0, year) {
      var months = cal.months || [];
      if (month0 < 0 || month0 >= months.length) return 0;
      if (CalDate.countsGregorian(cal)) return CalDate.monthDaysNative(year, month0 + 1);
      var days = months[month0].days;
      if (CalDate.isLeapYear(cal, year)) days += (months[month0].leap_year_days || 0);
      return days;
    },

    leapExtraDays: function (cal) {
      var total = 0;
      (cal.months || []).forEach(function (m) { total += (m.leap_year_days || 0); });
      return total;
    },

    leapYearsBefore: function (cal, year) {
      var e = cal.leap_year_every;
      if (!e || e <= 0 || year <= 0) return 0;
      var r = CalDate.mod(cal.leap_year_offset, e);
      if (year <= r) return 0;
      return Math.floor((year - 1 - r) / e) + 1;
    },

    // leapYearsFrom mirrors Calendar.leapYearsFrom: the leap years in
    // [year, 0) for a negative year, counted on -year so every division is
    // on non-negative operands.
    leapYearsFrom: function (cal, year) {
      var e = cal.leap_year_every;
      if (!e || e <= 0 || year >= 0) return 0;
      var s = CalDate.mod(e - CalDate.mod(cal.leap_year_offset, e), e), n = -year;
      if (s === 0) return Math.floor(n / e);
      if (n < s) return 0;
      return Math.floor((n - s) / e) + 1;
    },

    // absoluteDay mirrors Calendar.AbsoluteDay: leap-aware, and dayIndex's
    // count for every year after 0. Moon phases go through dayIndex, like
    // weekdays, because a real-time calendar's real Moon is anchored to the
    // Julian Day Number, not to this count.
    absoluteDay: function (cal, year, month1, day) {
      var total = 0;
      if (year > 0) {
        total = year * CalDate.yearLength(cal);
        var extra = CalDate.leapExtraDays(cal);
        if (extra) total += extra * CalDate.leapYearsBefore(cal, year);
      } else if (year < 0) {
        // Counts backwards from year 0, so a negative year is not folded
        // onto year 0 (the game-night real dates read this).
        total = year * CalDate.yearLength(cal);
        var back = CalDate.leapExtraDays(cal);
        if (back) total -= back * CalDate.leapYearsFrom(cal, year);
      }
      var months = cal.months || [];
      for (var i = 0; i < month1 - 1 && i < months.length; i++) total += CalDate.monthDays(cal, i, year);
      return total + day;
    },

    // gregorianJDN mirrors gregorian.go's gregorianJDN exactly (the
    // Fliegel-Van Flandern integer formula) — the real-time day counter
    // Calendar.absDayIndex switches to for a real-time-tracked calendar.
    // Math.floor mirrors Go's truncating integer division, which floors for
    // the non-negative operands every real calendar date produces here.
    gregorianJDN: function (y, m, d) {
      var a = Math.floor((14 - m) / 12);
      var yy = y + 4800 - a;
      var mm = m + 12 * a - 3;
      return d + Math.floor((153 * mm + 2) / 5) + 365 * yy + Math.floor(yy / 4) - Math.floor(yy / 100) + Math.floor(yy / 400) - 32045;
    },

    // dayIndex mirrors Calendar.absDayIndex exactly: the real-time branch
    // (JDN) for a real-time-tracked calendar, the leap-aware absoluteDay for
    // every other, which counts through year 0 and negative years one day at
    // a time. Every caller that needs "the" day
    // counter (recurrence base/target, the weekday column, span containment,
    // past/today comparison) goes through this, so none of them can drift
    // from what the server computes across an elapsed leap year.
    dayIndex: function (cal, year, month1, day) {
      if (CalDate.countsGregorian(cal)) return CalDate.gregorianJDN(year, month1, day);
      return CalDate.absoluteDay(cal, year, month1, day);
    },

    weekLen: function (cal) { return (cal.weekdays || []).length || 7; },

    // monthIsIntercalary mirrors Calendar.monthIsIntercalary: whether the
    // 1-based month index refers to an intercalary (festival) month. An
    // out-of-range month is not intercalary, matching the Go guard.
    monthIsIntercalary: function (cal, month1) {
      var months = cal.months || [];
      var i = month1 - 1;
      if (i < 0 || i >= months.length) return false;
      return !!months[i].is_intercalary;
    },

    // weekdayCol mirrors Calendar.WeekdayIndex exactly, including its
    // MonthStartsNewWeek branch: on such a calendar, day 1 of every month
    // restarts the week (it never inherits an offset from the month
    // before), and a day inside an INTERCALARY month belongs to no week at
    // all — -1, which a grid renderer must place from its own first column
    // (view_helpers.go's buildMonthGrid does exactly that for the server's
    // preview grid; _paintMonth below mirrors it).
    weekdayCol: function (cal, year, month1, day) {
      var wl = CalDate.weekLen(cal);
      if (wl <= 0) return 0;
      if (cal.month_starts_new_week && !CalDate.usesRealTime(cal)) {
        if (CalDate.monthIsIntercalary(cal, month1)) return -1;
        return CalDate.mod(day - 1, wl);
      }
      return CalDate.mod(CalDate.dayIndex(cal, year, month1, day), wl);
    },

    // gridFirst mirrors Calendar.GridFirstWeekday: the weekday a month grid
    // starts each row on. A real-world calendar starts on Sunday like a wall
    // calendar while its weekdays stay Monday to Sunday underneath.
    gridFirst: function (cal) {
      if (CalDate.weekLen(cal) !== 7 || cal.mode !== 'reallife') return 0;
      var w = cal.weekdays || [];
      return (CalDate.usesRealTime(cal) || (w.length === 7 && w[6].name === 'Sunday')) ? 6 : 0;
    },

    // gridWeekdays is the weekday list in grid column order.
    gridWeekdays: function (cal) {
      var w = cal.weekdays || [], f = CalDate.gridFirst(cal);
      return f ? w.slice(f).concat(w.slice(0, f)) : w;
    },

    // gridLead is how many blank cells come before day 1 of a month on the grid.
    gridLead: function (cal, year, month1) {
      var col = CalDate.weekdayCol(cal, year, month1, 1);
      if (col < 0) return 0;
      return CalDate.mod(col - CalDate.gridFirst(cal), CalDate.weekLen(cal));
    },

    monthCount: function (cal) { return (cal.months || []).length || 12; },

    // sharedRow says whether month b, the one right after month a, begins
    // in the week row where a ends, so the grid draws that row once. A band
    // (intercalary) month fills whole rows of its own, and a month that
    // starts in the first column or in another column than a's last day
    // leaves has no row in common.
    sharedRow: function (cal, a, b) {
      var mc = CalDate.monthCount(cal), defs = cal.months || [];
      var da = defs[((a.m - 1) % mc + mc) % mc], db = defs[((b.m - 1) % mc + mc) % mc];
      if ((da && da.is_intercalary) || (db && db.is_intercalary)) return false;
      var lead = CalDate.gridLead(cal, b.y, b.m);
      if (lead === 0) return false;
      var end = (CalDate.gridLead(cal, a.y, a.m) + CalDate.monthDays(cal, ((a.m - 1) % mc + mc) % mc, a.y)) % CalDate.weekLen(cal);
      return end === lead;
    },

    // addDays walks {y,m,d} (month 1-based) forward/backward by delta real
    // days, using the leap-aware month lengths — the same "add N days"
    // Calendar.AbsoluteDay's callers would use, just inverted by stepping
    // rather than closed-form (delta is always UI-scale here: a bulk shift
    // of a bounded day range, never attacker-controlled).
    addDays: function (cal, date, delta) {
      var y = date.y, m = date.m, d = date.d, mc = CalDate.monthCount(cal);
      var n = Math.abs(delta), step = delta > 0 ? 1 : -1, i;
      for (i = 0; i < n; i++) {
        if (step > 0) {
          var len = CalDate.monthDays(cal, m - 1, y);
          d++;
          if (d > len) { d = 1; m++; if (m > mc) { m = 1; y++; } }
        } else {
          d--;
          if (d < 1) { m--; if (m < 1) { m = mc; y--; } d = CalDate.monthDays(cal, m - 1, y); }
        }
      }
      return { y: y, m: m, d: d };
    },

    shiftMonth: function (cal, year, month1, delta) {
      var mc = CalDate.monthCount(cal), m = month1 - 1 + delta, y = year;
      while (m < 0) { m += mc; y--; }
      while (m >= mc) { m -= mc; y++; }
      return { y: y, m: m + 1 };
    },

    RECUR_WEEKLY: 'weekly', RECUR_BIWEEKLY: 'biweekly', RECUR_MONTHLY: 'monthly',
    RECUR_CUSTOM: 'custom', RECUR_YEARLY: 'yearly',

    recurrenceWeeks: function (rtype, interval) {
      if (rtype === CalDate.RECUR_BIWEEKLY) return 2;
      if (rtype === CalDate.RECUR_CUSTOM && interval && interval > 0) return interval;
      return 1;
    },

    monthsBetween: function (cal, y1, m1, y2, m2) {
      var mc = CalDate.monthCount(cal);
      if (!mc) return 0;
      return (y2 - y1) * mc + (m2 - m1);
    },

    // The month read gives each repeating event its own dates in
    // `occurrences` (rules, skips and moves already applied by the server).
    // When they are there they are the whole truth for that month; the
    // arithmetic below is only the fallback for an event that came without.
    hasExpansion: function (e) {
      return Array.isArray(e.occurrences) || e.occurrences_truncated === true;
    },

    // The occurrence of e on (year, month, day), or null. A skipped one is
    // returned (flagged) only to viewers the server sent it to. When the
    // server could not finish counting (occurrences_truncated) and sent no
    // list at all, the event keeps its own start date. Once a list is given
    // (even empty) the start date is never put back: a player's list has
    // skipped dates stripped out, and a moved start date lives elsewhere.
    occurrenceOn: function (e, year, month, day) {
      var list = Array.isArray(e.occurrences) ? e.occurrences : [];
      for (var i = 0; i < list.length; i++) {
        var o = list[i];
        if (o.year === year && o.month === month && o.day === day) return o;
      }
      if (e.occurrences_truncated === true && !Array.isArray(e.occurrences) && e.year === year && e.month === month && e.day === day) {
        var moved = list.some(function (o) { return o.moved_from && o.moved_from.year === year && o.moved_from.month === month && o.moved_from.day === day; });
        if (!moved) return { year: year, month: month, day: day };
      }
      return null;
    },

    // effectiveAnnounced mirrors Event.EffectiveAnnounced (model.go): the
    // event's own setting, else "ahead" when it repeats yearly, else its
    // kind's default, else "on_day".
    effectiveAnnounced: function (cal, e) {
      if (e.announced) return e.announced;
      if (e.is_recurring && e.recurrence_type === CalDate.RECUR_YEARLY) return 'ahead';
      var kinds = (cal && cal.event_kinds) || [];
      for (var i = 0; e.kind_id != null && i < kinds.length; i++) {
        if (kinds[i].id === e.kind_id) return kinds[i].default_announced || 'on_day';
      }
      return 'on_day';
    },

    // waitsForItsDay is true for an event players can see only once its
    // day arrives, the rule the server applies to every non-author read
    // (dropUnannouncedFutureEvents): shown to them eventually, start date
    // strictly after today, and held by "on the day". Hidden events are
    // not waiting; they stay hidden.
    waitsForItsDay: function (cal, e) {
      if (!e || e._draft || e.visibility === 'dm_only') return false;
      if (CalDate.effectiveAnnounced(cal, e) !== 'on_day') return false;
      return CalDate.dayIndex(cal, e.year, e.month, e.day) > CalDate.dayIndex(cal, cal.current_year, cal.current_month, cal.current_day);
    },

    // occursOn mirrors Event.OccursOn exactly (model.go), including its
    // early-outs and its "recurrence only moves forward" rule, for an event
    // that arrived without occurrences.
    occursOn: function (cal, e, year, month, day) {
      if (CalDate.hasExpansion(e)) return CalDate.occurrenceOn(e, year, month, day) !== null;
      var onBase = e.year === year && e.month === month && e.day === day;
      if (!e.is_recurring || !e.recurrence_type) return onBase;
      var rt = e.recurrence_type;
      var known = [CalDate.RECUR_WEEKLY, CalDate.RECUR_BIWEEKLY, CalDate.RECUR_MONTHLY, CalDate.RECUR_CUSTOM, CalDate.RECUR_YEARLY];
      if (known.indexOf(rt) === -1) return onBase;

      var base = CalDate.dayIndex(cal, e.year, e.month, e.day);
      var target = CalDate.dayIndex(cal, year, month, day);
      if (target < base) return false;
      if (e.recurrence_end_year != null && e.recurrence_end_month != null && e.recurrence_end_day != null) {
        if (target > CalDate.dayIndex(cal, e.recurrence_end_year, e.recurrence_end_month, e.recurrence_end_day)) return false;
      }

      if (rt === CalDate.RECUR_YEARLY) {
        if (month !== e.month || day !== e.day || day > CalDate.monthDays(cal, month - 1, year)) return false;
        var stepY = (e.recurrence_interval && e.recurrence_interval > 1) ? e.recurrence_interval : 1;
        var nY = year - e.year;
        if (nY < 0 || nY % stepY !== 0) return false;
        if (e.recurrence_max_occurrences != null && Math.floor(nY / stepY) >= e.recurrence_max_occurrences) return false;
        return true;
      }
      if (rt === CalDate.RECUR_MONTHLY) {
        if (day !== e.day || day > CalDate.monthDays(cal, month - 1, year)) return false;
        var stepM = (e.recurrence_interval && e.recurrence_interval > 1) ? e.recurrence_interval : 1;
        var nM = CalDate.monthsBetween(cal, e.year, e.month, year, month);
        if (nM < 0 || nM % stepM !== 0) return false;
        if (e.recurrence_max_occurrences != null && Math.floor(nM / stepM) >= e.recurrence_max_occurrences) return false;
        return true;
      }
      var weeks = CalDate.recurrenceWeeks(rt, e.recurrence_interval);
      if (cal.month_starts_new_week && !CalDate.usesRealTime(cal) && (cal.weekdays || []).length > 0) {
        return CalDate.occursOnGridWeek(cal, e, year, month, day, weeks);
      }
      var wl = CalDate.weekLen(cal);
      var stride = wl * weeks;
      if (stride <= 0) return onBase;
      var diff = target - base;
      if (diff % stride !== 0) return false;
      if (e.recurrence_max_occurrences != null && Math.floor(diff / stride) >= e.recurrence_max_occurrences) return false;
      return true;
    },

    // occursOnGridWeek mirrors Event.occursOnGridWeek: on a calendar where
    // each month starts a new week, a weekly repeat is a day in the base
    // date's weekday column every `weeks` grid rows, never a festival day.
    occursOnGridWeek: function (cal, e, year, month, day, weeks) {
      var baseCol = CalDate.weekdayCol(cal, e.year, e.month, e.day);
      if (baseCol < 0) return e.year === year && e.month === month && e.day === day;
      if (CalDate.weekdayCol(cal, year, month, day) !== baseCol) return false;
      var diff = CalDate.weekRowIndex(cal, year, month, day) - CalDate.weekRowIndex(cal, e.year, e.month, e.day);
      if (diff < 0 || diff % weeks !== 0) return false;
      return e.recurrence_max_occurrences == null || Math.floor(diff / weeks) < e.recurrence_max_occurrences;
    },

    // monthRows mirrors Calendar.monthRows: the week rows a month grid draws
    // for a month of `days` days; an intercalary month draws none.
    monthRows: function (cal, month0, days) {
      var wl = (cal.weekdays || []).length;
      if (wl <= 0 || cal.months[month0].is_intercalary) return 0;
      return Math.floor((days + wl - 1) / wl);
    },

    // weekRowIndex mirrors Calendar.weekRowIndex: grid week rows numbered
    // continuously, whole years in closed form, negative years counted back.
    weekRowIndex: function (cal, year, month1, day) {
      var months = cal.months || [], common = 0, leap = 0, i;
      for (i = 0; i < months.length; i++) {
        var base = months[i].days;
        common += CalDate.monthRows(cal, i, base);
        leap += CalDate.monthRows(cal, i, base + (months[i].leap_year_days || 0));
      }
      var total = year * common;
      if (year > 0) total += (leap - common) * CalDate.leapYearsBefore(cal, year);
      else if (year < 0) total -= (leap - common) * CalDate.leapYearsFrom(cal, year);
      for (i = 0; i < month1 - 1 && i < months.length; i++) total += CalDate.monthRows(cal, i, CalDate.monthDays(cal, i, year));
      return total + Math.floor((day - 1) / (cal.weekdays || []).length);
    },

    // Whole-range containment for a (possibly non-recurring) multi-day
    // event: is (y,m,d) within [event start, event end] inclusive.
    withinSpan: function (cal, e, year, month, day) {
      if (e.end_year == null || e.end_month == null || e.end_day == null) return false;
      var t = CalDate.dayIndex(cal, year, month, day);
      var lo = CalDate.dayIndex(cal, e.year, e.month, e.day);
      var hi = CalDate.dayIndex(cal, e.end_year, e.end_month, e.end_day);
      return t >= lo && t <= hi;
    }
  };

  // -----------------------------------------------------------------
  // Moon phase math, ported from Moon.MoonPhase/MoonPhaseName/MoonPhaseIcon
  // (model.go) so the client's phase reads agree with the values the
  // server itself would compute for the same absolute day.
  // -----------------------------------------------------------------
  // A moon set by hand (moon_marks.go) has no cycle: it holds the state of
  // its latest mark. index() gives each moon's marks their day counters once
  // the calendar is known; the reads below then work from (moon, day) alone.
  var MOON_STATE_PHASE = { full: 0.5, half: 0.25, crescent: 0.125, dark: 0, vanished: 0 };
  var MOON_STATE_WORD = { full: 'Full', half: 'Half', crescent: 'Crescent', dark: 'Dark', vanished: 'Vanished' };
  var MoonMath = {
    index: function (cal) {
      (cal.moons || []).forEach(function (mo) {
        mo._marks = (mo.phase_mode === 'manual' ? mo.marks || [] : []).map(function (k) {
          return { abs: CalDate.dayIndex(cal, k.year, k.month, k.day), k: k };
        }).sort(function (a, b) { return a.abs - b.abs; });
        mo._reveals = !mo.revealed_only ? null : (mo.reveals || []).filter(function (r) { return r && r.start; }).map(function (r) {
          var e = r.end || r.start;
          return { a: CalDate.dayIndex(cal, r.start.year, r.start.month, r.start.day), b: CalDate.dayIndex(cal, e.year, e.month, e.day) };
        });
      });
    },
    manual: function (moon) { return moon.phase_mode === 'manual'; },
    // revealed: a player's copy of a hidden moon (revealed_only) is there
    // only on its reveal days; every other copy is always there.
    revealed: function (moon, absoluteDay) {
      if (!moon.revealed_only) return true;
      return (moon._reveals || []).some(function (r) { return r.a <= absoluteDay && absoluteDay <= r.b; });
    },
    // markOn is the mark a day falls under, null before the first.
    markOn: function (moon, absoluteDay) {
      var list = moon._marks || [], lo = 0, hi = list.length;
      while (lo < hi) { var mid = (lo + hi) >> 1; if (list[mid].abs <= absoluteDay) lo = mid + 1; else hi = mid; }
      return lo ? list[lo - 1].k : null;
    },
    // state is a hand-set moon's state on a day, '' before its first mark.
    state: function (moon, absoluteDay) { var k = MoonMath.markOn(moon, absoluteDay); return k ? k.state : ''; },
    word: function (moon, state) {
      var w = moon.state_names && moon.state_names[state];
      return w && String(w).trim() ? String(w).trim() : MOON_STATE_WORD[state] || state;
    },
    // label names the moon's look on a day: a hand-set moon's word, or the
    // cycle's phase name.
    label: function (moon, absoluteDay) {
      if (!MoonMath.revealed(moon, absoluteDay)) return 'Not shown';
      if (!MoonMath.manual(moon)) return MoonMath.name(MoonMath.phase(moon, absoluteDay));
      var st = MoonMath.state(moon, absoluteDay);
      return st ? MoonMath.word(moon, st) : 'Not set';
    },
    // describe adds how lit a cycling moon is; a hand-set moon's word is
    // all there is to say.
    describe: function (moon, absoluteDay) {
      if (!MoonMath.revealed(moon, absoluteDay)) return 'Not shown';
      if (MoonMath.manual(moon)) return MoonMath.label(moon, absoluteDay);
      var p = MoonMath.phase(moon, absoluteDay);
      return MoonMath.name(p) + ' · ' + MoonMath.litPct(p) + '% lit';
    },
    // unseen: a moon outside its reveal days, or a hand-set moon that is
    // gone or not set yet, on that day.
    unseen: function (moon, absoluteDay) {
      if (!MoonMath.revealed(moon, absoluteDay)) return true;
      if (!MoonMath.manual(moon)) return false;
      var st = MoonMath.state(moon, absoluteDay);
      return !st || st === 'vanished';
    },
    phase: function (moon, absoluteDay) {
      if (MoonMath.manual(moon)) return MOON_STATE_PHASE[MoonMath.state(moon, absoluteDay)] || 0;
      if (!moon.cycle_days || moon.cycle_days <= 0) return 0;
      var raw = (absoluteDay + (moon.phase_offset || 0)) / moon.cycle_days;
      var phase = raw - Math.floor(raw);
      return phase < 0 ? phase + 1 : phase;
    },
    // Mirrors Moon.MoonPhaseName verbatim: each name is centered on its
    // turning point, so the night before a full moon already reads "Full
    // Moon" (test/js/moon_phase_names.test.mjs keeps the copies in step).
    name: function (phase) {
      if (phase < 0.0625 || phase >= 0.9375) return 'New Moon';
      if (phase < 0.1875) return 'Waxing Crescent';
      if (phase < 0.3125) return 'First Quarter';
      if (phase < 0.4375) return 'Waxing Gibbous';
      if (phase < 0.5625) return 'Full Moon';
      if (phase < 0.6875) return 'Waning Gibbous';
      if (phase < 0.8125) return 'Last Quarter';
      return 'Waning Crescent';
    },
    litPct: function (phase) { return Math.round(((1 - Math.cos(2 * Math.PI * phase)) / 2) * 100); },
    // litPath mirrors MoonLitPath (moon_silhouette.go) exactly: the limb's
    // half-disc on the lit side, closed by the terminator's half-ellipse, for
    // a disc of radius r at the origin. "" within 0.004 of new.
    litPath: function (phase, r) {
      if (phase < 0.004 || phase > 0.996) return '';
      var num = function (f) { return f === Math.trunc(f) ? String(f) : f.toFixed(2); };
      var waxing = phase < 0.5, k = Math.cos(2 * Math.PI * phase), rx = Math.abs(k) * r;
      return 'M0,' + num(-r) + ' A' + num(r) + ',' + num(r) + ' 0 0 ' + (waxing ? 1 : 0) + ' 0,' + num(r) +
        ' A' + num(rx) + ',' + num(r) + ' 0 0 ' + (waxing === (k > 0) ? 0 : 1) + ' 0,' + num(-r) + ' Z';
    }
  };

  // -----------------------------------------------------------------
  // Small generic helpers.
  // -----------------------------------------------------------------
  function $(sel, root) { return (root || document).querySelector(sel); }
  function $$(sel, root) { return Array.prototype.slice.call((root || document).querySelectorAll(sel)); }
  function esc(s) { return Chronicle.escapeHtml(s); }
  function dayKey(y, m, d) { return y + '_' + m + '_' + d; }
  // The viewer's own date today, as YYYY-MM-DD.
  function localIso(t) { return t.getFullYear() + '-' + pad2(t.getMonth() + 1) + '-' + pad2(t.getDate()); }

  // A week of hours to paint: [col 0..6, Monday first][hour 0..23].
  function emptyWeekGrid() {
    var g = [];
    for (var c = 0; c < 7; c++) { g.push([]); for (var h = 0; h < 24; h++) g[c].push(''); }
    return g;
  }
  function copyWeekGrid(g) { return g.map(function (col) { return col.slice(); }); }
  function weekGridEmpty(g) { return g.every(function (col) { return col.every(function (v) { return !v; }); }); }

  // A painted week as the availability API's blocks: one block per run of
  // same-state hours, dayOfWeek 0 = Sunday.
  function weekGridBlocks(g, cadence) {
    var out = [];
    for (var c = 0; c < 7; c++) {
      var run = null;
      for (var h = 0; h <= 24; h++) {
        var st = h < 24 ? g[c][h] : '';
        if (run && run.st === st) continue;
        if (run) out.push({ dayOfWeek: (c + 1) % 7, startMinute: run.h * 60, endMinute: h * 60, state: run.st, weekCadence: cadence });
        run = st ? { st: st, h: h } : null;
      }
    }
    return out;
  }

  // One week a month off: the availability API's monthly cadences, every
  // week except days 1-7, 8-14, 15-21, 22-28 or the month's last seven
  // (availability_cadence.go).
  var SKIP_WEEKS = [[11, '1st'], [12, '2nd'], [13, '3rd'], [14, '4th'], [15, 'Last']];
  function isSkipCadence(v) { return v >= 11 && v <= 15; }
  function skipWeekWords(v) {
    return { 11: 'the 1st week (the 1st to the 7th)', 12: 'the 2nd week (the 8th to the 14th)', 13: 'the 3rd week (the 15th to the 21st)',
      14: 'the 4th week (the 22nd to the 28th)', 15: 'the last seven days' }[v] || '';
  }

  // The Sundays that name the two alternating weeks, from the week holding
  // iso: { 1: week A's, 2: week B's }, whichever comes first. Weeks are
  // counted from Sunday 1970-01-04, as the server's WeekCadenceFor counts
  // them, so both sides agree which week is which.
  function cadenceWeeks(iso) {
    var p = iso.split('-'), d = new Date(Date.UTC(+p[0], +p[1] - 1, +p[2]));
    d.setUTCDate(d.getUTCDate() - d.getUTCDay());
    var days = Math.round((d.getTime() - Date.UTC(1970, 0, 4)) / 86400000);
    var week = Math.floor(days / 7), first = d.toISOString().slice(0, 10);
    d.setUTCDate(d.getUTCDate() + 7);
    var next = d.toISOString().slice(0, 10);
    return ((week % 2) + 2) % 2 === 0 ? { 1: first, 2: next } : { 1: next, 2: first };
  }
  function parseDayKey(k) { var p = k.split('_'); return { y: +p[0], m: +p[1], d: +p[2] }; }
  function pad2(n) { return (n < 10 ? '0' : '') + n; }
  // "Ana", "Ana and Bo", "Ana, Bo and Cy", "Ana, Bo, Cy and 2 more".
  function nameList(names) {
    if (names.length > 4) return names.slice(0, 3).join(', ') + ' and ' + (names.length - 3) + ' more';
    return names.length > 1 ? names.slice(0, -1).join(', ') + ' and ' + names[names.length - 1] : names[0] || '';
  }
  // realAnchor ties a world calendar to real dates by its own today: the
  // world's current date is the real today, and every other day's real
  // date follows by day count (AbsoluteDay). Game nights are real-life
  // dates, so tonight's night belongs on the world's today wherever the
  // story's clock has been moved to; a fixed link would drift off as soon
  // as the world's date moved faster or slower than the real one.
  // A real-time calendar needs none and returns null. now (ms) is for
  // tests; the real today is the viewer's own.
  function realAnchor(cal, now) {
    if (CalDate.usesRealTime(cal)) return null;
    if (cal.current_year == null || !cal.current_month || !cal.current_day) return null;
    var t = new Date(now == null ? Date.now() : now);
    return { abs: CalDate.absoluteDay(cal, cal.current_year, cal.current_month, cal.current_day), ms: Date.UTC(t.getFullYear(), t.getMonth(), t.getDate()) };
  }

  // Game-night times: a night is stored as a wall time in the zone it was
  // set in; these turn it into the same moment in another zone with Intl,
  // which knows each zone's daylight-saving rules.
  function zoneParts(zone, ms) {
    var o = {};
    new Intl.DateTimeFormat('en-US', { timeZone: zone, hourCycle: 'h23', year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', timeZoneName: 'short' })
      .formatToParts(new Date(ms)).forEach(function (p) { o[p.type] = p.value; });
    return o;
  }
  function zoneOffsetMin(zone, ms) {
    var p = zoneParts(zone, ms);
    return Math.round((Date.UTC(+p.year, +p.month - 1, +p.day, +p.hour % 24, +p.minute) - Math.floor(ms / 60000) * 60000) / 60000);
  }
  // zonedToMs: the instant a wall time in zone names. The second pass
  // settles a guess that landed across a daylight-saving change.
  function zonedToMs(dateIso, hm, zone) {
    var d = dateIso.split('-'), t = hm.split(':');
    var guess = Date.UTC(+d[0], +d[1] - 1, +d[2], +t[0], +t[1]);
    var off = zoneOffsetMin(zone, guess), off2 = zoneOffsetMin(zone, guess - off * 60000);
    return guess - off2 * 60000;
  }
  // zonedShow: a night set at dateIso hm in src, as seen in ref:
  // {hm, abbr, date}, or null when a zone is unknown to this browser.
  function zonedShow(dateIso, hm, src, ref) {
    try {
      var p = zoneParts(ref, zonedToMs(dateIso, hm, src));
      return { hm: pad2(+p.hour % 24) + ':' + p.minute, abbr: p.timeZoneName || '', date: p.year + '-' + p.month + '-' + p.day };
    } catch (e) { return null; }
  }
  // "America/Chicago" as people say it: "Chicago". "UTC" stays.
  function zoneCity(zone) {
    var s = String(zone || '').split('/').pop().replace(/_/g, ' ');
    return s || 'UTC';
  }
  function browserZone() {
    try { return Intl.DateTimeFormat().resolvedOptions().timeZone || ''; } catch (e) { return ''; }
  }
  // "Thu Oct 8" for a YYYY-MM-DD real date.
  // The full address a calendar app subscribes to. The server answers a
  // path; anything else (an absolute or protocol-relative URL) is refused,
  // so the field only ever holds this site's own link.
  function gnFeedURL(origin, path) {
    if (typeof path !== 'string' || !/^\/sessions\/feed\/[A-Za-z0-9_-]+\.ics$/.test(path)) return '';
    return String(origin || '').replace(/\/+$/, '') + path;
  }

  function realDateWords(iso) {
    try {
      return new Date(iso + 'T12:00:00Z').toLocaleDateString('en-US', { weekday: 'short', month: 'short', day: 'numeric', timeZone: 'UTC' }).replace(',', '');
    } catch (e) { return iso; }
  }
  // "6pm", "6:30pm", "12am": availability reads in the clock people say
  // out loud. m is minutes from midnight; 1440 is the next midnight.
  function ampm(m) {
    var h = Math.floor(m / 60) % 24, mm = m % 60, suf = h < 12 ? 'am' : 'pm', h12 = h % 12 || 12;
    return h12 + (mm ? ':' + pad2(mm) : '') + suf;
  }
  // Two letters for a page's round mark: "Brother Ansel" is "BA".
  function gnInitials(name) {
    return String(name || '').split(/\s+/).filter(Boolean).slice(0, 2).map(function (w) { return w.charAt(0).toUpperCase(); }).join('');
  }
  // Who can read an item on a night's log: the words a line can carry, and
  // for a note the sharing it already has. An item for the Director carries
  // the Director's amber.
  function gnAudWords(a) {
    if (a === 'party') return { icon: 'fa-users', text: 'Party' };
    if (a === 'me') return { icon: 'fa-eye-slash', text: 'Just me' };
    if (a === 'gm') return { icon: 'fa-user-shield', text: Chronicle.gmTerm() + ' only', dm: true };
    return { icon: 'fa-user-group', text: 'Specific people' };
  }
  // A line someone else wrote for the Director.
  function gnForGM(x) { return x.kind === 'line' && x.audience === 'gm' && !x.mine; }
  // "9:12pm": when an item was written, in the viewer's own zone. Something
  // written on another day than the night (and not in its small hours) shows
  // that day instead, "13 Dec", so a note from later doesn't read as played.
  function gnClock(iso, nightIso) {
    var d = new Date(iso);
    if (isNaN(d.getTime())) return '';
    if (nightIso) {
      var day = localIso(d), after = localIso(new Date(d.getTime() - 6 * 3600 * 1000));
      if (day !== nightIso && after !== nightIso) {
        return new Intl.DateTimeFormat('en-GB', { day: 'numeric', month: 'short' }).format(d);
      }
    }
    return new Intl.DateTimeFormat('en-US', { hour: 'numeric', minute: '2-digit' }).format(d).replace(/\s+/g, '').toLowerCase();
  }
  // Oldest first across kinds, compared as instants so a stray offset or
  // fraction in a stamp cannot reorder them; the id breaks ties so the order
  // is the same on every draw.
  function gnByTime(list) {
    var t = function (x) { var n = Date.parse(x.at); return isNaN(n) ? 0 : n; };
    return list.slice().sort(function (a, b) {
      return (t(a) - t(b)) || (String(a.id) < String(b.id) ? -1 : String(a.id) > String(b.id) ? 1 : 0);
    });
  }
  // A stored line back to what was typed, so editing it starts from the
  // words: each page mention reads as @Name again, and the server links it
  // again on save. The HTML is parsed into an inert document (scripts do not
  // run, nothing loads, it is never attached to the page), so every entity
  // the server wrote, such as &#34;, decodes the way a browser would.
  function gnLineText(h) {
    var doc = new DOMParser().parseFromString('<body>' + String(h || '') + '</body>', 'text/html');
    var links = doc.querySelectorAll('a[data-mention-id]');
    for (var i = 0; i < links.length; i++) links[i].textContent = '@' + links[i].textContent;
    return doc.body.textContent || '';
  }
  // "Oct 17", "Oct 17 and Oct 31", "Oct 3, Oct 17 and Oct 31".
  function listWords(a) {
    return a.length < 2 ? (a[0] || '') : a.slice(0, -1).join(', ') + ' and ' + a[a.length - 1];
  }
  // A player's whole days off from today on, as stretches of consecutive
  // dates: [{from, to}]. A date holding anything but one whole day off is a
  // day shaped by hand, not part of an away stretch.
  function awayStretches(excs, today) {
    var byDate = {};
    excs.forEach(function (e) { (byDate[e.onDate] = byDate[e.onDate] || []).push(e); });
    var days = Object.keys(byDate).filter(function (d) {
      var l = byDate[d];
      return d >= today && l.length === 1 && l[0].startMinute === 0 && l[0].endMinute === 1440 && l[0].state === 'unavailable';
    }).sort();
    var out = [];
    days.forEach(function (d) {
      var last = out[out.length - 1];
      if (last && isoAddDays(last.to, 1) === d) last.to = d;
      else out.push({ from: d, to: d });
    });
    return out;
  }
  // "19:30" as "7:30pm", the clock the rest of the calendar reads in.
  function hmWords(hm) {
    var p = /^(\d{1,2}):(\d{2})/.exec(String(hm || ''));
    return p ? ampm(+p[1] * 60 + +p[2]) : String(hm || '');
  }
  // Real-date arithmetic on YYYY-MM-DD strings, in UTC so no zone shifts
  // a day.
  function isoAddDays(iso, n) {
    var p = iso.split('-');
    return new Date(Date.UTC(+p[0], +p[1] - 1, +p[2] + n)).toISOString().slice(0, 10);
  }
  function isoMonday(iso) {
    var p = iso.split('-'), dow = new Date(Date.UTC(+p[0], +p[1] - 1, +p[2])).getUTCDay();
    return isoAddDays(iso, -((dow + 6) % 7));
  }
  // The short name of a zone on a date, like "CDT"; '' when unknown.
  function zoneAbbr(zone, iso) {
    if (!zone) return '';
    try { return zoneParts(zone, Date.parse(iso + 'T12:00:00Z')).timeZoneName || ''; } catch (e) { return ''; }
  }
  var FREE_KEY = 'chronicle.calendar.whosFree';
  // What the colours in a line mean, under every set of named lines.
  var FREE_LEGEND = '<div class="flegend" aria-hidden="true"><span><i class="f"></i>Free</span><span><i class="b"></i>Best time</span><span><i class="e"></i>Everyone free</span></div>';
  // The key under one day's lines, with "Off, usually free" when it is used.
  function freeLegend(members) {
    return members.some(function (mem) { return mem.off; }) ? FREE_LEGEND.replace('</div>', '<span><i class="o"></i>Off, usually free</span></div>') : FREE_LEGEND;
  }

  // Which zone a viewer reads game-night times in: 'mine' or the
  // calendar's. The browser remembers it; nothing breaks without storage.
  var GN_ZONE_KEY = 'chronicle.calendar.nightZone';
  function readZoneMode() {
    try { return window.localStorage.getItem(GN_ZONE_KEY) === 'mine' ? 'mine' : 'cal'; } catch (e) { return 'cal'; }
  }
  function writeZoneMode(mode) {
    try { window.localStorage.setItem(GN_ZONE_KEY, mode); } catch (e) { /* remembered for this page only */ }
  }
  // Off ends every move at its end state; Calm keeps only the cross-fade.
  function motionOff() {
    return document.documentElement.getAttribute('data-motion') === 'off' ||
      !!(window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches);
  }
  // A menu's open and close times come from the --dur-everyday tokens, read
  // when the move starts so the owner's Motion speed applies.
  function tokenMs(name, fallback) {
    return window.Chronicle && Chronicle.motionMs ? Chronicle.motionMs(name, fallback) : fallback;
  }
  function menuOpenMs() { return tokenMs('--dur-everyday', 120); }
  function menuCloseMs() { return tokenMs('--dur-everyday-out', menuOpenMs() * 2 / 3); }
  // The month roll and the day card's move are signed at 260 and 200 ms at
  // the standard speed; each scales with the token it sits beside.
  function rollMs() { return Math.round(260 * tokenMs('--dur-large', 280) / 280); }
  function travelMs() { return Math.round(tokenMs('--dur-standard', 200)); }
  function slideEase() {
    try {
      var v = window.getComputedStyle(document.documentElement).getPropertyValue('--ease-slide').trim();
      if (v) return v;
    } catch (e) { /* the default stands */ }
    return 'cubic-bezier(0.22, 0.8, 0.24, 1)';
  }
  // A key that opens or closes something skips the motion: the move would
  // only make the keyboard wait. A click fired by Enter or Space lands just
  // after its key, so the last key is remembered for a moment.
  var lastKeyAt = -1000;
  var MOVE_KEYS = { Enter: 1, ' ': 1, Escape: 1, ArrowLeft: 1, ArrowRight: 1, ArrowUp: 1, ArrowDown: 1, PageUp: 1, PageDown: 1 };
  function noteKey(e) { if (MOVE_KEYS[e.key]) lastKeyAt = Date.now(); }
  function byKey() { return Date.now() - lastKeyAt < 120; }
  if (typeof document !== 'undefined') {
    document.addEventListener('keydown', noteKey, true);
    document.addEventListener('keyup', noteKey, true);
  }
  // Calm and Off both count as reduced, read at call time so a My view change applies at once.
  function reducedMotion() { var h = document.documentElement; return !!(h.hasAttribute('data-motion') || h.hasAttribute('data-cz-reduce') || h.getAttribute('data-view-motion') === 'calm' || (window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches)); }

  // Event category icon: an event's own icon falls back to its kind's icon,
  // then a generic dot.
  function eventGlyph(e) {
    return e.icon || e.kind_icon || '●';
  }

  // What became of an event (the server's EventStatus*). An event nobody
  // answered is planned, and reads as happened once its day has passed, so
  // planned draws nothing new. Every state is a word and a mark, never a
  // colour alone.
  var STATUS_WORD = { happened: 'Happened', moved: 'Moved', called_off: 'Called off' };
  var STATUS_ICON = { happened: 'fa-check', moved: 'fa-arrow-right', called_off: 'fa-xmark' };
  function evStatus(e) { return (e && e.status) || 'planned'; }
  function movedFromOf(e) {
    if (!e || evStatus(e) !== 'moved' || e.moved_from_year == null || e.moved_from_month == null || e.moved_from_day == null) return null;
    return { y: e.moved_from_year, m: e.moved_from_month, d: e.moved_from_day };
  }
  function statusPillHTML(e, tail) {
    var st = evStatus(e);
    if (!STATUS_WORD[st]) return '';
    return '<span class="evst ' + st + '"><i class="fa-solid ' + STATUS_ICON[st] + '" aria-hidden="true"></i>' + esc(STATUS_WORD[st] + (tail || '')) + '</span>';
  }

  // An icon is stored either as a short glyph (an emoji, as the default
  // kinds use) or as a Font Awesome class name, which imports and the AI
  // page write. A class name printed as text shows as "fa-scroll", so it
  // becomes an <i>; anything else stays escaped text. The plain dot is drawn,
  // not typed: a "●" sits wherever the font puts it, off the centre of its
  // ring.
  var FA_TOKEN = /^(?:fa-(?:solid|regular|brands)\s+|fa[srb]?\s+)?(fa-[a-z0-9-]+)$/;
  function iconHTML(icon) {
    var s = String(icon || '').trim();
    if (s === '●') return '<span class="edot" aria-hidden="true"></span>';
    var m = FA_TOKEN.exec(s);
    return m ? '<i class="fa-solid ' + m[1] + '" aria-hidden="true"></i>' : esc(s);
  }

  // Allowlist for a color value read from server data (event/kind colors)
  // before it lands in a style="color:..." attribute: strips everything
  // but the characters a hex/rgb/oklch/named CSS color can legitimately
  // contain, so a crafted value can't close the attribute early or inject a
  // second declaration. Exposed on Chronicle so calendar_editor.js's kind
  // chips and era-manager rendering use this exact same allowlist rather
  // than a second copy that could drift from it — the same cross-file
  // sharing CalDate/growOpen/growClose already use below.
  function sanitizeColor(c) {
    return c ? String(c).replace(/[^#a-zA-Z0-9(),.% ]/g, '') : '';
  }

  // A weather reading's icon is one of the generator's six glyphs; anything
  // else (an older or imported reading) gets a neutral sun-and-cloud.
  var WEATHER_ICONS = { clear: 'fa-sun', cloud: 'fa-cloud', rain: 'fa-cloud-rain', snow: 'fa-snowflake', storm: 'fa-cloud-bolt', fog: 'fa-smog' };
  function weatherIcon(w) { return WEATHER_ICONS[w && w.icon] || 'fa-cloud-sun'; }
  function weatherLabel(w) { return w.preset_label || w.description || 'Weather recorded'; }
  // Colour is per reading, so supernatural weather (acid rain, an owner's
  // own fire rain) reads apart from plain rain with the same glyph.
  function weatherStyle(w) { var c = sanitizeColor(w.color); return c ? ' style="color:' + c + '"' : ''; }

  // The corner mark on a day cell. Future days only ever reach a Director
  // (the server filters them for everyone else), drawn faint.
  function weatherMarkHTML(w, future) {
    if (!w) return '';
    return '<span class="wxm' + (future ? ' fut' : '') + '" title="' + esc(weatherLabel(w)) + '"' + weatherStyle(w) + '>' +
      '<i class="fa-solid ' + weatherIcon(w) + '" aria-hidden="true"></i></span>';
  }

  // Edit mode's view of a day's stored reading (CSS shows it only while
  // .cal.wxon): the glyph, and a tint of the weather's own colour on a day
  // painted by hand. Generated readings show the glyph alone, so the
  // Director can tell what they set from what the generator set. ghost is a
  // Generate preview: faint, and not yet saved.
  function weatherPaintHTML(w, future, ghost) {
    if (!w) return '';
    var hand = !ghost && w.source !== 'generated', c = sanitizeColor(w.color), tone = hand ? ' hand' : (ghost ? ' ghost' : '');
    var locked = !ghost && w.locked === true;
    return ((hand || ghost) && c ? '<span class="cpt' + tone + '" style="--wxc:color-mix(in oklch,' + c + ' 26%,transparent)"></span>' : '') +
      '<span class="cwx' + tone + (future ? ' dir' : '') + (locked ? ' lkd' : '') + '"' + (c ? ' style="color:' + c + '"' : '') + (locked ? '' : ' aria-hidden="true"') + '>' +
      '<i class="fa-solid ' + weatherIcon(w) + ' i"' + (locked ? ' aria-hidden="true"' : '') + '></i>' +
      (locked ? '<i class="fa-solid fa-lock lk" aria-hidden="true"></i><span class="fcsr">locked</span>' : '') + '</span>';
  }

  // ---- Player forecast ----
  // A forecast entry's words (the server's own wording), or a neutral fallback.
  function forecastWords(e) { return String((e && e.words) || 'Forecast'); }

  // The grid/band mark for a forecast day: dashed outline always, faded when
  // the forecast is unsure. The words are visible; the sr text says it is a
  // forecast, not a reading.
  function forecastMarkHTML(e) {
    if (!e) return '';
    var words = forecastWords(e), faded = typeof e.confidence === 'number' && e.confidence < 0.55;
    return '<span class="wxm fc' + (faded ? ' faded' : '') + '" title="' + esc('Forecast: ' + words) + '">' +
      '<i class="fa-solid ' + weatherIcon({ icon: e.icon }) + '" aria-hidden="true"></i>' +
      '<span class="fcw" aria-hidden="true">' + esc(words) + '</span>' +
      '<span class="fcsr">' + esc('Forecast: ' + words) + '</span></span>';
  }

  // "8°C to 14°C · 70% chance of rain"; either part is left out when unknown.
  function forecastDetailText(e) {
    if (!e) return '';
    var parts = [], lo = e.temp_low, hi = e.temp_high;
    if (lo != null && hi != null) parts.push(lo + '°C to ' + hi + '°C');
    else if (lo != null || hi != null) parts.push((lo != null ? lo : hi) + '°C');
    var pc = Number(e.precip_chance);
    if (pc > 0) {
      var noun = e.icon === 'snow' ? 'snow' : (e.icon === 'storm' ? 'storms' : 'rain');
      parts.push(Math.round(pc) + '% chance of ' + noun);
    }
    return parts.join(' · ');
  }

  // The day card's forecast block for a player (never a real reading).
  function forecastFactHTML(e) {
    if (!e) return '';
    var detail = forecastDetailText(e);
    return '<div class="row wxf fcf"><i class="fa-solid ' + weatherIcon({ icon: e.icon }) + '" aria-hidden="true"></i><span class="tt"><b>' + esc(forecastWords(e)) + '</b>' +
      (detail ? '<small>' + esc(detail) + '</small>' : '') +
      '<small>A forecast, not a promise. The real weather shows on the day.</small></span></div>';
  }

  // The Director's one-line note of what players are told for the day.
  function playersSeeHTML(e) {
    return e ? '<div class="row wxf fcps"><span class="tt"><small>' + esc('Players see: ' + forecastWords(e)) + '</small></span></div>' : '';
  }

  var WIND_DIRS = { N: 'north', NNE: 'north', NE: 'northeast', ENE: 'east', E: 'east', ESE: 'east', SE: 'southeast', SSE: 'south',
    S: 'south', SSW: 'south', SW: 'southwest', WSW: 'west', W: 'west', WNW: 'west', NW: 'northwest', NNW: 'north' };
  function windWords(wind) {
    if (!wind || !wind.speed_tier) return '';
    var tier = String(wind.speed_tier);
    if (tier === 'calm') return 'Calm';
    var dir = WIND_DIRS[wind.direction];
    return tier.charAt(0).toUpperCase() + tier.slice(1) + ' wind' + (dir ? ' from the ' + dir : '');
  }

  // The day card's weather line. A future day is ghosted with a note that
  // players see it on the day.
  function weatherFactHTML(w, future) {
    if (!w) return '';
    var sub = windWords(w.wind);
    return '<div class="row wxf' + (future ? ' fut' : '') + '"><i class="fa-solid ' + weatherIcon(w) + '"' + weatherStyle(w) + '></i><span class="tt">' +
      esc(weatherLabel(w)) + (w.temperature_celsius != null ? ' · ' + esc(String(w.temperature_celsius)) + '°C' : '') +
      (sub ? '<small>' + esc(sub) + '</small>' : '') +
      (future ? '<span class="wxtag">Players see this on the day</span>' : '') +
      '</span></div>';
  }

  // Weather by place. A place with a climate of its own on its page keeps
  // its own weather; the party's marks say whose weather they have each day.
  // The Director reads every place's line; a player's day weather already
  // arrives as the party's, so these helpers are the Director's.

  // markOnOrBefore says a party mark applies on day (y, m, d).
  function markOnOrBefore(mk, y, m, d) {
    return mk.year < y || (mk.year === y && (mk.month < m || (mk.month === m && mk.day <= d)));
  }

  // partyMarkAt is the mark in force on a day (the latest on or before it),
  // or null before the first. Marks arrive in date order.
  function partyMarkAt(marks, y, m, d) {
    var at = null;
    (marks || []).forEach(function (mk) { if (markOnOrBefore(mk, y, m, d)) at = mk; });
    return at;
  }

  // placeRowsFor is the day's "Weather by place": each place with a climate
  // of its own, then everywhere else with the world's reading. Empty when
  // no place has one, so a campaign that never sets a climate sees no change.
  function placeRowsFor(pw, worldReading, y, m, d) {
    if (!pw || !pw.places || !pw.places.length) return [];
    var at = partyMarkAt(pw.party, y, m, d), region = (at && at.region_id) || '', key = m + '_' + d;
    var rows = pw.places.map(function (p) {
      return { id: p.id, name: p.name, climate: p.climate_name || p.climate, here: region === p.id, reading: ((pw.byDay || {})[p.id] || {})[key] || null };
    });
    rows.push({ id: '', name: 'Everywhere else', climate: (pw.world && pw.world.name) || '', here: region === '', reading: worldReading || null });
    return rows;
  }

  // The party's reading among the rows: what players see that day.
  function partyRowReading(rows) {
    for (var i = 0; i < rows.length; i++) if (rows[i].here) return rows[i].reading;
    return null;
  }

  function placeRowHTML(r) {
    var w = r.reading;
    var reading = w ? '<span class="wxpr"><i class="fa-solid ' + weatherIcon(w) + '"' + weatherStyle(w) + ' aria-hidden="true"></i>' +
      esc(weatherLabel(w)) + (w.temperature_celsius != null ? ' · ' + esc(String(w.temperature_celsius)) + '°' : '') + '</span>'
      : '<span class="wxpr none">No weather yet</span>';
    return '<li class="wxp' + (r.here ? ' party' : '') + '"><span class="wxpn"><b>' + esc(r.name) + '</b><small>' + esc(r.climate) +
      (r.here ? ' · <span class="wxph">the party is here</span>' : '') + '</small></span>' + reading + '</li>';
  }

  // The Director's list on the day card, with the one control that moves
  // the party, kept quiet: it changes what players see, so it is a word,
  // not a button that competes with the day's own actions.
  function placeListHTML(rows) {
    if (!rows.length) return '';
    return '<div class="sect">Weather by place</div><ul class="wxplist">' + rows.map(placeRowHTML).join('') + '</ul>' +
      '<p class="wxpfoot">Players see only the party’s line. <button type="button" class="wxmove" data-party-move>Move the party</button></p>';
  }

  // Event category color: an event's own color falls back to its kind's.
  // Rendered as a plain inline `color:` declaration (not the mockup's --h
  // oklch hue variable, which would need a hex->oklch-hue conversion this
  // port doesn't do) — an inline style declaration already wins over the
  // stylesheet's `.mk{color:oklch(var(--icL) var(--icC) var(--h,260))}`
  // regardless, so this is a complete override, not a partial one.
  function eventColorStyle(e) {
    var c = sanitizeColor(e.color || e.kind_color);
    return c ? ('color:' + c + ';') : '';
  }

  // ---------------------------------------------------------------
  // Generic "grow from anchor" panel open/close, shared by every fold-out
  // (day wing, era manager, event detail, moon view, hub popover). The panel
  // is laid out at full size first (server/JS builds its final DOM before
  // any animation starts, scrollbars included per the motion rules), and
  // only transform + opacity animate — never width/height, so text never
  // reflows mid-animation. Reduced motion drops straight to a plain
  // crossfade. Every panel restores focus to whatever opened it on close.
  // ---------------------------------------------------------------
  // positionPanel sets a panel's left/top (and, in 'cover' mode, its size)
  // relative to containerEl before growOpen measures/animates it — the
  // panel is laid out at its FINAL position and size first (motion rule:
  // never animate a moving clip or a reflow), so only transform/opacity
  // animate afterward. Every panel is also held to what is on screen: its
  // body scrolls inside it, since a panel running past the screen's edge
  // can't be scrolled into view while the pointer is over it.
  function positionPanel(panel, anchorEl, containerEl, opts) {
    opts = opts || {};
    panel.style.left = '0px';
    panel.style.top = '0px';
    panel.style.width = '';
    panel.style.minHeight = '';
    panel.style.maxHeight = '';
    var cr = containerEl.getBoundingClientRect();
    var ar = (anchorEl || containerEl).getBoundingClientRect();
    var B = visBand(containerEl);
    if (opts.cover) {
      var ct = ar.top - cr.top;
      panel.style.width = ar.width + 'px';
      // It covers the card's width and top edge but is only as tall as its
      // content (scrolling past the card's room), so a short event is not a
      // mostly empty sheet.
      panel.style.maxHeight = Math.max(ar.height, B.vbot - ct) + 'px';
      panel.style.left = (ar.left - cr.left) + 'px';
      panel.style.top = ct + 'px';
      return;
    }
    var x, y;
    if (opts.center) {
      var w = Math.min(700, cr.width - 16), room = Math.max(160, B.bot - B.top);
      panel.style.width = w + 'px';
      panel.style.maxHeight = room + 'px';
      var ph2 = panel.offsetHeight;
      x = Math.max(8, (cr.width - w) / 2);
      y = Math.max(8, B.top + (room - ph2) / 2);
    } else {
      var pw = panel.offsetWidth, ph = panel.offsetHeight;
      x = Math.min(Math.max(8, ar.left - cr.left), Math.max(8, cr.width - pw - 8));
      y = ar.bottom - cr.top + 8;
      if (y + ph > cr.height - 8) y = Math.max(8, ar.top - cr.top - ph - 8);
      panel.style.maxHeight = Math.max(160, B.vbot - y) + 'px';
    }
    panel.style.left = x + 'px';
    panel.style.top = y + 'px';
  }

  function growOpen(panel, anchorEl, containerEl, opts) {
    // A finished move holds its last frame; a new open starts clean.
    panel.getAnimations().forEach(function (a) { a.cancel(); });
    positionPanel(panel, anchorEl, containerEl, opts);
    panel.classList.add('live');
    // Force layout so the browser has committed the panel's final box
    // before we read its rect / start animating from it.
    void panel.offsetWidth;
    if (anchorEl) {
      var pr = panel.getBoundingClientRect(), ar = anchorEl.getBoundingClientRect();
      var ox = ar.left + ar.width / 2 - pr.left, oy = ar.top + ar.height / 2 - pr.top;
      panel.style.transformOrigin = ox + 'px ' + oy + 'px';
    }
    panel.classList.add('open');
    if ((opts && opts.instant) || byKey() || motionOff()) return Promise.resolve();
    var ms = menuOpenMs();
    if (reducedMotion()) {
      var fa = panel.animate([{ opacity: 0 }, { opacity: 1 }], { duration: ms, easing: 'cubic-bezier(0.16, 1, 0.3, 1)', fill: 'both' });
      return fa.finished.catch(function () {});
    }
    var anim = panel.animate(
      [{ opacity: 0, transform: 'scale(.82)' }, { opacity: 1, transform: 'none' }],
      { duration: ms, easing: 'cubic-bezier(0.16, 1, 0.3, 1)', fill: 'both' }
    );
    return anim.finished.catch(function () {});
  }

  // A card moves focus when its film ends, which can be well after it
  // started; only when focus is still with the card (or nowhere), so it
  // never pulls focus back from somewhere the person has since moved to.
  function focusStaysWith() {
    var a = document.activeElement;
    if (!a || a === document.body) return true;
    for (var i = 0; i < arguments.length; i++) if (arguments[i] && arguments[i].contains(a)) return true;
    return false;
  }
  // The panel keeps its "open" class until its motion ends, so whatever
  // reads that class (the phone's shade) is updated from the returned promise.
  function growClose(panel, opener, opts) {
    var had = panel.contains(document.activeElement);
    var finish = function () {
      panel.classList.remove('open', 'live');
      panel.removeAttribute('style');
      panel.innerHTML = '';
      if (had && opener && focusStaysWith(panel)) opener.focus({ preventScroll: true });
    };
    if ((opts && opts.instant) || byKey() || motionOff()) { panel.getAnimations().forEach(function (a) { a.cancel(); }); finish(); return Promise.resolve(); }
    var frames = reducedMotion()
      ? [{ opacity: 1 }, { opacity: 0 }]
      : [{ opacity: 1, transform: 'none' }, { opacity: 0, transform: 'scale(.88)' }];
    var anim = panel.animate(frames, { duration: menuCloseMs(), easing: 'cubic-bezier(0.4, 0, 1, 1)', fill: 'both' });
    return anim.finished.catch(function () {}).then(finish);
  }

  // ---------------------------------------------------------------
  // The day's card and the era's card (the signed calendar mockup).
  // On a desktop each is two leaves of paper, laid out at its
  // final size and place: the leaf nearer what was pressed turns out
  // from behind its edge, the other unfolds from behind that one, and
  // closing runs the film backwards. What was pressed gives a little
  // as the card leaves it. A phone's card is a sheet that grows whole
  // out of the tapped day; reduced motion cross-fades. Only transform
  // and opacity move, and a leaf only shows while its face is towards
  // us, so every frame shows each leaf whole or not at all.
  // ---------------------------------------------------------------
  // campaigns.RoleOwner: the sky's look (the horizon rail) is Owner only.
  var ROLE_OWNER = 3;
  var FOLD = { d: 1100, lead: [30, 330], trail: [100, 390], rest: 490, fade: 80, cut: 76, shut: 450, back: 0.86, pressBack: 250, shade: 0.3, leafMin: 170, leafRatio: 1.5, letDown: 300, takeUp: 180, eye: 2.4 };
  // How long the held part of a long card takes to let down (or take up):
  // the base time for an ordinary card, more for a longer drop, so the
  // paper moves at one speed whatever the card's length.
  function leafTime(h, base) { return Math.round(clampN(base * (0.6 + (h.full - h.cap) / 500), base * 0.75, base * 1.6)); }
  // The film plays this much faster than it was drawn; a card that is
  // genuinely tall is the only one that still holds its second leaf.
  var FOLD_SPEED = 1.65;
  var HOLD_ABOVE = 520;
  var SPRING = 'cubic-bezier(.34,1.3,.4,1)';
  var EASE = 'cubic-bezier(.22,.8,.24,1)';
  function isPhone() { return window.matchMedia('(max-width:600px)').matches; }
  function anim(el, frames, o) { return el.animate(frames, Object.assign({ fill: 'forwards' }, o)); }
  function stopAnims(el, deep) { (deep ? el.getAnimations({ subtree: true }) : el.getAnimations()).forEach(function (a) { a.cancel(); }); }
  function settleAll(list) { return Promise.all(list.map(function (a) { return a.finished; })); }
  function clampN(v, a, b) { return Math.max(a, Math.min(b, v)); }
  function relRect(el, box) { var b = box.getBoundingClientRect(), r = el.getBoundingClientRect(); return { x: r.left - b.left, y: r.top - b.top, w: r.width, h: r.height }; }

  // The part of the calendar a card may use: what is on screen, inside
  // whatever scrolls it.
  // vbot is the visible edge alone, past the calendar's own bottom.
  function visBand(calEl) {
    var cr = calEl.getBoundingClientRect(), top = 0, bot = window.innerHeight;
    for (var p = calEl.parentElement; p && p !== document.body; p = p.parentElement) {
      var oy = getComputedStyle(p).overflowY;
      if (oy === 'auto' || oy === 'scroll') { var pr = p.getBoundingClientRect(); top = Math.max(top, pr.top); bot = Math.min(bot, pr.bottom); }
    }
    return { cr: cr, top: Math.max(8, top - cr.top + 8), bot: Math.min(cr.height - 8, bot - cr.top - 8), vbot: bot - cr.top - 8 };
  }
  // A day's card goes beside its day where there is room (right, else
  // left), else under or over it, and never past the visible band.
  function wingGeometry(card, btn, calEl) {
    var B = visBand(calEl), cr = B.cr, cell = relRect(btn, calEl), isBand = btn.classList.contains('band');
    if (isBand) { cell.x += 8; cell.w = Math.min(220, cell.w - 16); }
    var W = Math.min(340, cr.width - 24), maxH = Math.max(160, Math.min(540, B.bot - B.top));
    card.style.width = W + 'px';
    var H = Math.min(maxH, card.offsetHeight);
    card.style.width = '';
    var L = cell.x, R = L + cell.w, T = cell.y, Bt = T + cell.h, side = null, x, y;
    if (!isBand && R + W <= cr.width - 8) { side = 'right'; x = R; }
    else if (!isBand && L - W >= 8) { side = 'left'; x = L - W; }
    if (side) {
      y = T + H <= B.bot ? T : Bt - H;
      // Beside its day it lines up with the day's top or bottom edge, but a
      // day cut off by the window's edge (lower on the page when a strip
      // sits above it) would carry the card past the edge with it, leaving
      // the card's last part reachable only by scrolling the page.
      y = Math.max(B.top, Math.min(y, B.bot - H));
    } else {
      x = Math.max(8, Math.min(L + cell.w / 2 - W / 2, cr.width - W - 8));
      if (Bt + H <= B.bot) { side = 'down'; y = Bt; } else if (T - H >= B.top) { side = 'up'; y = T - H; } else { side = 'down'; y = Math.max(B.top, B.bot - H); }
    }
    return { cell: cell, side: side, final: { x: x, y: y, w: W, h: H, room: Math.max(H, B.vbot - y) } };
  }
  // The era's card drops out of its button's bottom edge, or rises from
  // its top when the button sits low on the card (the deck's drawer).
  function eraGeometry(card, btn, calEl) {
    var B = visBand(calEl), cr = B.cr, cell = relRect(btn, calEl), W = Math.min(392, cr.width - 16), y = cell.y + cell.h;
    var up = B.bot - y < cell.y - B.top;
    var maxH = Math.max(160, Math.min(560, up ? cell.y - B.top : B.bot - y));
    card.style.width = W + 'px';
    var H = Math.min(maxH, card.offsetHeight);
    card.style.width = '';
    var x = Math.max(8, Math.min(cell.x + cell.w - W, cr.width - W - 8));
    if (up) return { cell: cell, side: 'up', final: { x: x, y: cell.y - H, w: W, h: H, room: maxH } };
    return { cell: cell, side: 'down', final: { x: Math.max(8, Math.min(cell.x, cr.width - W - 8)), y: y, w: W, h: H, room: Math.max(H, B.vbot - y) } };
  }
  // A card opens at its own height, inside the calendar; a form opened
  // in it later may grow it into the room below, to the visible edge.
  function placeCard(el, g) {
    el.dataset.side = g.side;
    el.style.left = g.final.x + 'px';
    el.style.top = g.final.y + 'px';
    el.style.width = g.final.w + 'px';
    el.style.maxHeight = g.final.room + 'px';
  }

  // Which leaf leads, on which hinge, and where the eye is: a card beside
  // its day turns out on the day's edge, a card under or over what was
  // pressed drops or rises from the edge nearer it. The eye is shared by
  // both leaves, so the crease between them stays joined. A card with no
  // second leaf to speak of folds out as one.
  function foldGeo(P, calEl) {
    var el = P.el, g = P.g, L1 = el.querySelector('.lf1'), L2 = el.querySelector('.lf2'), bx = relRect(el, calEl);
    if (L2 && !L2.offsetHeight) L2 = null;
    var W = el.offsetWidth, H = el.offsetHeight, h1 = L1.offsetHeight, cy = g.cell.y + g.cell.h / 2 - bx.y;
    var side = g.side, flat = side === 'right' || side === 'left', head = !L2 || (flat ? cy < h1 : side !== 'up' && cy <= H / 2);
    // The eye stands back in proportion to the span that turns, so a tall
    // card leans as far as a short one instead of ballooning towards us.
    var F = { el: el, d: Math.max(FOLD.d, Math.round(FOLD.eye * (flat ? W : H))), V: { x: W / 2, y: H / 2 }, ax: flat ? 'rotateY' : 'rotateX', B: { x: 0, y: h1 }, head: head, lead: head ? L1 : L2, trail: head ? L2 : L1, s2: head ? -1 : 1 };
    if (flat) { F.A = { x: side === 'left' ? W : 0, y: 0 }; F.s1 = side === 'right' ? 1 : -1; }
    else { F.A = { x: 0, y: head ? 0 : H }; F.s1 = head ? -1 : 1; }
    F.O = { lead: { x: 0, y: head ? 0 : h1 }, trail: { x: 0, y: head ? h1 : 0 } };
    return F;
  }
  // A card beside its day turns on a vertical hinge, and a tall second
  // leaf swinging through a turn reads as a stretched sheet rather than
  // paper. So a long card folds with its second leaf held to about the
  // head's proportions, then lets the rest down once it lies flat, and
  // takes it back up before folding away. A card raised to fit above a
  // low day would fold out of empty space above it, so the held card is
  // moved down beside its day (shift), and the move undoes itself as the
  // rest lets down. Returns the leaf, its heights and the shift, or null
  // when the card is short enough to fold whole.
  function foldShort(P) {
    var g = P.g, L1 = P.el.querySelector('.lf1'), L2 = P.el.querySelector('.lf2');
    if (!g || (g.side !== 'right' && g.side !== 'left') || !L1 || !L2) return null;
    var cap = Math.round(Math.max(FOLD.leafMin, L1.offsetHeight * FOLD.leafRatio)), full = L2.offsetHeight;
    return full > Math.max(cap + 24, HOLD_ABOVE) ? { el: P.el, L2: L2, cap: cap, full: full, shift: Math.round(clampN(g.cell.y - g.final.y, 0, full - cap)) } : null;
  }
  function holdLeaf(h, px) { h.L2.style.maxHeight = px + 'px'; h.L2.style.overflow = 'hidden'; h.el.style.transform = h.shift ? 'translateY(' + h.shift + 'px)' : ''; }
  function freeLeaf(h) { h.L2.style.maxHeight = ''; h.L2.style.overflow = ''; h.el.style.transform = ''; }
  // The leaf and the shift move on one curve, so the held edge stays put.
  function slideLeaf(h, from, to, dur) {
    var o = { duration: dur, easing: EASE, fill: 'none' }, s = function (px) { return 'translateY(' + Math.round(h.shift * (h.full - px) / (h.full - h.cap)) + 'px)'; };
    if (h.shift) anim(h.el, [{ transform: s(from) }, { transform: s(to) }], o);
    return anim(h.L2, [{ maxHeight: from + 'px' }, { maxHeight: to + 'px' }], o).finished;
  }
  function foldEase(u) { u = clampN(u, 0, 1); return 1 - Math.pow(1 - u, 3); }
  function foldRot(ax, a, v) {
    var c = Math.cos(a), s = Math.sin(a);
    return ax === 'rotateY' ? [v[0] * c + v[2] * s, v[1], v[2] * c - v[0] * s] : [v[0], v[1] * c - v[2] * s, v[1] * s + v[2] * c];
  }
  // One moment of the open, t ms in: both leaves' angles (180 is folded
  // flat behind, 0 is open); whether each faces the eye (the second only
  // once the first does); how dark each is by how far it is turned from
  // us; and whose shadow shows: the leaves' own while they fold, the
  // card's once flat.
  function foldAt(F, t) {
    var r = Math.PI / 180, a1 = F.s1 * 180 * (1 - foldEase((t - FOLD.lead[0]) / FOLD.lead[1])), a2 = F.s2 * 180 * (1 - foldEase((t - FOLD.trail[0]) / FOLD.trail[1]));
    var A = F.A, B = F.B, V = F.V, n1 = foldRot(F.ax, a1 * r, [0, 0, 1]), n2 = foldRot(F.ax, a1 * r, foldRot('rotateX', a2 * r, [0, 0, 1])), q = foldRot(F.ax, a1 * r, [B.x - A.x, B.y - A.y, 0]);
    var f1 = n1[0] * (V.x - A.x) + n1[1] * (V.y - A.y) + n1[2] * F.d, f2 = n2[0] * (V.x - A.x - q[0]) + n2[1] * (V.y - A.y - q[1]) + n2[2] * (F.d - q[2]);
    var k = clampN((t - FOLD.rest) / FOLD.fade, 0, 1);
    k = k * k * (3 - 2 * k);
    return { a1: a1, a2: a2, v1: f1 > 0, v2: f1 > 0 && f2 > 0, d1: FOLD.shade * Math.pow(clampN(1 - n1[2], 0, 1), 0.8), d2: FOLD.shade * Math.pow(clampN(1 - n2[2], 0, 1), 0.8), leaf: 1 - k, card: k };
  }
  function pxs(x, y) { return x.toFixed(2) + 'px,' + y.toFixed(2) + 'px'; }
  // A leaf's transform about its own top-left corner: the eye's
  // perspective, the first leaf's hinge, and for the second leaf also the
  // crease, which turns with the first.
  function foldTf(F, which, s) {
    var O = F.O[which], V = F.V, A = F.A, B = F.B;
    var t = 'translate(' + pxs(V.x - O.x, V.y - O.y) + ') perspective(' + F.d + 'px) translate(' + pxs(A.x - V.x, A.y - V.y) + ') ' + F.ax + '(' + s.a1.toFixed(3) + 'deg) ';
    if (which === 'lead') return t + 'translate(' + pxs(O.x - A.x, O.y - A.y) + ')';
    return t + 'translate(' + pxs(B.x - A.x, B.y - A.y) + ') rotateX(' + s.a2.toFixed(3) + 'deg) translate(' + pxs(O.x - B.x, O.y - B.y) + ')';
  }
  // The film as keyframes, sampled from foldAt, with a sample at every
  // moment a leaf passes edge-on: a leaf's opacity steps between 0 and 1
  // only there, when it is a line. Backwards the film runs from where the
  // leaves have all but settled to where both are hidden again, a little
  // quicker, and the card's one shadow parts into the leaves' own at once.
  function foldRun(F, back, sp) {
    var T = back ? FOLD.shut : FOLD.rest + FOLD.fade, t0 = back ? FOLD.cut : 0, ts = [], flips = [], prev = foldAt(F, t0), i, t;
    for (i = 0; i <= 40; i++) ts.push(t0 + (T - t0) * i / 40);
    for (t = t0 + 0.5; t <= T; t += 0.5) { var st = foldAt(F, t); if (st.v1 !== prev.v1 || st.v2 !== prev.v2) { flips.push(t); ts.push(t); } prev = st; }
    ts.sort(function (a, b) { return a - b; });
    var off = function (tt) { var o = (tt - t0) / (T - t0); return back ? 1 - o : o; };
    var fr = { lead: [], trail: [], d1: [], d2: [], leaf: [], card: [], o1: [], o2: [] };
    ts.forEach(function (tt) {
      var s = foldAt(F, tt), o = off(tt);
      if (back) { var k = clampN(o / 0.12, 0, 1); k = k * k * (3 - 2 * k); s.leaf = k; s.card = 1 - k; }
      fr.lead.push({ offset: o, transform: foldTf(F, 'lead', s) });
      fr.trail.push({ offset: o, transform: foldTf(F, 'trail', s) });
      fr.d1.push({ offset: o, opacity: s.d1 });
      fr.d2.push({ offset: o, opacity: s.d2 });
      fr.leaf.push({ offset: o, opacity: s.leaf });
      fr.card.push({ offset: o, opacity: s.card });
    });
    [['o1', 'v1'], ['o2', 'v2']].forEach(function (q) {
      var at = function (tt) { return foldAt(F, tt)[q[1]] ? 1 : 0; }, list = fr[q[0]];
      list.push({ offset: off(t0), opacity: at(t0) });
      flips.forEach(function (tt) { var a = at(tt - 0.5), b = at(tt); if (a !== b) { list.push({ offset: off(tt), opacity: a }); list.push({ offset: off(tt), opacity: b }); } });
      list.push({ offset: off(T), opacity: at(T) });
    });
    if (back) Object.keys(fr).forEach(function (k) { fr[k].reverse(); });
    var o = { duration: (T - t0) * (back ? FOLD.back : 1) / sp, fill: 'both', easing: 'linear' };
    var pe = function (p) { return Object.assign({ pseudoElement: p }, o); };
    var list = [anim(F.lead, fr.lead, o), anim(F.lead, fr.o1, o), anim(F.lead, fr.d1, pe('::after')), anim(F.lead, fr.leaf, pe('::before')), anim(F.el, fr.card, pe('::before'))];
    if (F.trail) list.push(anim(F.trail, fr.trail, o), anim(F.trail, fr.o2, o), anim(F.trail, fr.d2, pe('::after')), anim(F.trail, fr.leaf, pe('::before')));
    return list;
  }
  // What was pressed sinks a little and springs back. Wide things sink
  // less, so every press moves about as far.
  function pressIn(list, o) {
    o = o || {};
    (list || []).forEach(function (t) {
      if (!t || !t.el || !t.el.isConnected) return;
      var d = t.depth || 0.94, opt = { duration: o.dur || 420, delay: o.delay || 0, fill: 'none' };
      if (o.soft) d = 1 - (1 - d) * 0.5;
      if (t.pseudo) opt.pseudoElement = t.pseudo;
      t.el.animate([{ transform: 'scale(1)', easing: 'cubic-bezier(.3,0,.6,1)' }, { transform: 'scale(' + d.toFixed(3) + ')', offset: 0.22, easing: SPRING }, { transform: 'scale(1)' }], opt);
    });
  }
  function pressDepth(el) { return 1 - Math.min(0.06, 6 / Math.max(1, el.getBoundingClientRect().width)); }
  function originOn(el, src) {
    var r = el.getBoundingClientRect(), s = src.getBoundingClientRect();
    el.style.transformOrigin = (s.left + s.width / 2 - r.left).toFixed(1) + 'px ' + (s.top + s.height / 2 - r.top).toFixed(1) + 'px';
  }
  // A day's marks travel between its cell and its card: a mark leaves
  // the cell as it sets off and the card's icon appears as it lands, so
  // an event is only ever in one place. Only the rows the card shows
  // receive their mark; the rest fade out of the cell and back.
  function inCardView(el, card) {
    var r = el.getBoundingClientRect(), sc = (!isPhone() && el.closest('.lscroll')) || card, v = sc.getBoundingClientRect();
    return r.top >= v.top && r.bottom <= v.bottom - 4;
  }
  // Brings a row of a card into view by scrolling the card alone.
  // scrollIntoView scrolls every box around it too, the page and even
  // the shell's overflow-hidden column. Under reduced motion a card just
  // placed still reads at its old place (every change is a 0.01ms
  // transition), so its row looked off screen and the page moved after
  // the card was fitted to the window, carrying the card and the night's
  // page that opens over it past the window's bottom.
  function showInCard(el, card) {
    var sc = (!isPhone() && el.closest('.lscroll')) || card, r = el.getBoundingClientRect(), v = sc.getBoundingClientRect();
    if (r.top < v.top) sc.scrollTop -= v.top - r.top;
    else if (r.bottom > v.bottom) sc.scrollTop += Math.min(r.bottom - v.bottom, r.top - v.top);
  }
  function carryPairs(cell, card) {
    var out = [];
    $$('.mk[data-ev]', cell).forEach(function (m) {
      var to = card.querySelector('.evd[data-ev="' + m.dataset.ev + '"] .ric');
      if (to && m.getBoundingClientRect().width && inCardView(to, card)) out.push({ mk: m, ric: to, id: m.dataset.ev });
    });
    return out;
  }
  function packMarks(cell, pairs, back) {
    var going = pairs.map(function (p) { return p.mk; });
    $$('.mk, .more', cell).forEach(function (m) {
      stopAnims(m);
      if (going.indexOf(m) >= 0) { m.classList.add('away'); return; }
      // From and back to the mark's own opacity: a hidden event's is faded.
      var own = parseFloat(getComputedStyle(m).opacity);
      if (!(own >= 0)) own = 1;
      anim(m, back ? [{ opacity: 0 }, { opacity: own }] : [{ opacity: own }, { opacity: 0 }], { duration: 200, delay: back ? 200 : 60, easing: 'ease-out', fill: 'both' });
    });
  }
  function unpackMarks(cell) {
    cell.classList.remove('packed');
    $$('.mk, .more', cell).forEach(function (m) { stopAnims(m); m.classList.remove('away'); });
  }
  // Three motions added together: the straight trip, an arc up and down,
  // and the growth to the size it lands at. Each is kept when it ends, so
  // a flyer that lands early holds its place until it is taken away.
  function fly(P, back, o, calEl) {
    var cr = calEl.getBoundingClientRect();
    return (P.pairs || []).map(function (p, i) {
      var a = (back ? p.ric : p.mk).getBoundingClientRect(), b = (back ? p.mk : p.ric).getBoundingClientRect(), f = document.createElement('span');
      f.className = 'flyer';
      f.setAttribute('style', (p.mk.getAttribute('style') || '') + ';width:' + a.width.toFixed(1) + 'px;height:' + a.height.toFixed(1) + 'px');
      if (p.mk.classList.contains('gnm')) f.innerHTML = p.mk.innerHTML;
      else f.textContent = p.mk.textContent;
      P.carry.appendChild(f);
      p.f = f;
      var sx = a.left - cr.left, sy = a.top - cr.top, ex = b.left - cr.left, ey = b.top - cr.top, k = b.width / a.width;
      var lift = Math.min(26, 8 + Math.hypot(ex - sx, ey - sy) * 0.07), t = { duration: o.dur, delay: o.delay + i * o.stagger, fill: 'both' };
      // A hidden event's mark is faded in the cell and full in the card, so
      // its flyer brightens on the way in and dims on the way back.
      var faded = parseFloat(getComputedStyle(p.mk).opacity), fo = p.mk.classList.contains('dir') && faded < 1 ? (back ? [1, faded] : [faded, 1]) : [1, 1];
      var trip = anim(f, [{ transform: 'translate(' + sx.toFixed(1) + 'px,' + sy.toFixed(1) + 'px)', opacity: fo[0] }, { transform: 'translate(' + ex.toFixed(1) + 'px,' + ey.toFixed(1) + 'px)', opacity: fo[1] }], Object.assign({ easing: 'cubic-bezier(.45,0,.2,1)' }, t));
      [trip,
        anim(f, [{ transform: 'translateY(0px)', easing: 'cubic-bezier(.25,.6,.45,1)' }, { transform: 'translateY(' + (-lift).toFixed(1) + 'px)', offset: 0.42, easing: 'cubic-bezier(.55,0,.75,.4)' }, { transform: 'translateY(0px)' }], Object.assign({ composite: 'add' }, t)),
        anim(f, [{ transform: 'scale(1)' }, { transform: 'scale(' + (Math.max(k, 1) * 1.16).toFixed(3) + ')', offset: 0.45 }, { transform: 'scale(' + k.toFixed(3) + ')' }], Object.assign({ composite: 'add', easing: 'ease-in-out' }, t))
      ].forEach(function (x) { x.persist(); });
      return trip;
    });
  }
  // Flyers land: on the way in the card's icons appear, on the way back
  // the cell's marks do.
  function land(P, back) {
    (P.pairs || []).forEach(function (p) {
      if (p.f) { stopAnims(p.f); p.f.remove(); p.f = null; }
      if (!back) p.ric.classList.remove('wait');
    });
    if (P.src && P.carried) {
      if (back) unpackMarks(P.src);
      else { P.src.classList.add('packed'); $$('.mk, .more', P.src).forEach(function (m) { stopAnims(m); }); }
    }
  }
  function clearCarry(P) {
    if (!P.carry) return;
    stopAnims(P.carry, true);
    P.carry.innerHTML = '';
    $$('.ric.wait', P.el).forEach(function (r) { r.classList.remove('wait'); });
  }

  // A card's state: which element, what opened it, where it lies, the
  // marks it carries, and a token so a later open or close supersedes an
  // earlier one.
  function cardState(el, carry) { return { el: el, carry: carry || null, state: 'closed', seq: 0, next: null, g: null, src: null, press: null, pairs: null, carried: false, closing: null, moved: false, ghost: null }; }
  function resetCard(el) { stopAnims(el, true); el.classList.remove('live', 'open'); el.removeAttribute('style'); }
  // A card that moved to another day leaves a running slide and fade and,
  // under Calm, a ghost of where it was; closing starts from where it lies.
  function settleMoved(P) {
    if (P.ghost) { P.ghost.remove(); P.ghost = null; }
    if (P.moved) { stopAnims(P.el, true); P.moved = false; }
  }
  // Resolves true once the card is fully open, false if something
  // superseded it.
  function openCard(P, calEl) {
    var tok = ++P.seq, el = P.el, run;
    P.state = 'opening';
    el.classList.add('live');
    if (byKey() || motionOff()) {
      run = Promise.resolve();
    } else if (reducedMotion()) {
      run = anim(el, [{ opacity: 0 }, { opacity: 1 }], { duration: 180, easing: 'ease-out' }).finished;
    } else if (isPhone() || !P.g) {
      if (P.src) originOn(el, P.src);
      pressIn(P.press, { dur: 420 / FOLD_SPEED });
      var fl = fly(P, false, { delay: 60 / FOLD_SPEED, dur: 420 / FOLD_SPEED, stagger: 26 / FOLD_SPEED }, calEl);
      run = settleAll([anim(el, [{ transform: 'scale(.08)' }, { transform: 'scale(1)' }], { duration: 360 / FOLD_SPEED, delay: 40 / FOLD_SPEED, easing: EASE, fill: 'both' })].concat(fl));
      anim(el, [{ opacity: 0 }, { opacity: 1, offset: 0.08 }, { opacity: 1 }], { duration: 360 / FOLD_SPEED, delay: 40 / FOLD_SPEED, easing: 'linear', fill: 'both' });
    } else {
      // The marks are aimed at the card as it will lie, before its leaves
      // turn; each lands after its leaf lies flat.
      var held = foldShort(P);
      if (held) holdLeaf(held, held.cap);
      var F = foldGeo(P, calEl), marks = fly(P, false, { delay: 110 / FOLD_SPEED, dur: 390 / FOLD_SPEED, stagger: 30 / FOLD_SPEED }, calEl);
      pressIn(P.press, { dur: 420 / FOLD_SPEED });
      run = settleAll(foldRun(F, false, FOLD_SPEED).concat(marks));
    }
    return run.then(function () {
      if (tok !== P.seq) throw new Error('superseded');
      stopAnims(el, true);
      land(P, false);
      if (held) { freeLeaf(held); slideLeaf(held, held.cap, held.full, leafTime(held, FOLD.letDown) / FOLD_SPEED); }
      P.state = 'open';
      el.classList.add('open');
      return true;
    }).catch(function () { return false; });
  }
  function closeCard(P, calEl, o) {
    o = o || {};
    var tok = ++P.seq, el = P.el, sp = FOLD_SPEED * (o.fast ? 1.8 : 1), run;
    P.state = 'closing';
    settleMoved(P);
    el.classList.remove('open');
    // Marks still flying in are dropped; the ones in the card fly back
    // from where they are.
    clearCarry(P);
    if (!o.instant && (byKey() || motionOff())) o = Object.assign({}, o, { instant: true });
    var moving = !o.instant && P.src && P.src.isConnected && !reducedMotion();
    if (moving && P.carried) {
      P.pairs = carryPairs(P.src, el);
      P.src.classList.remove('packed');
      packMarks(P.src, P.pairs, true);
      P.pairs.forEach(function (p) { p.ric.classList.add('wait'); });
    } else {
      P.pairs = [];
    }
    if (o.instant || !P.src || !P.src.isConnected) {
      run = Promise.resolve();
    } else if (reducedMotion()) {
      run = anim(el, [{ opacity: 1 }, { opacity: 0 }], { duration: 160, easing: 'ease-in' }).finished;
    } else if (isPhone() || !P.g) {
      originOn(el, P.src);
      var fl = fly(P, true, { delay: 0, dur: 340 / sp, stagger: 22 / sp }, calEl);
      run = settleAll([anim(el, [{ transform: 'scale(1)' }, { transform: 'scale(.08)' }], { duration: 280 / sp, delay: 60 / sp, easing: 'cubic-bezier(.5,0,.75,0)', fill: 'both' })].concat(fl));
      anim(el, [{ opacity: 1 }, { opacity: 1, offset: 0.9 }, { opacity: 0 }], { duration: 280 / sp, delay: 60 / sp, easing: 'linear', fill: 'both' });
      pressIn(P.press, { delay: 300 / sp, dur: 280 / sp, soft: true });
    } else {
      var marks = fly(P, true, { delay: 0, dur: 340 / sp, stagger: 24 / sp }, calEl), held = foldShort(P);
      var up = held ? leafTime(held, FOLD.takeUp) / sp : 0;
      var folded = (held ? slideLeaf(held, held.full, held.cap, up).then(function () { holdLeaf(held, held.cap); }) : Promise.resolve())
        .then(function () { return settleAll(foldRun(foldGeo(P, calEl), true, sp)); });
      run = Promise.all([folded, settleAll(marks)]);
      // The card tucks back into what it came from, which gives a little.
      pressIn(P.press, { delay: up + FOLD.pressBack / sp, dur: 300 / sp, soft: true });
    }
    return run.then(function () { return true; }, function () { return false; }).then(function () {
      if (tok !== P.seq) return false;
      land(P, true);
      clearCarry(P);
      if (P.src && P.src.isConnected) unpackMarks(P.src);
      resetCard(el);
      P.carried = false;
      P.pairs = null;
      P.state = 'closed';
      P.g = null;
      P.src = null;
      return true;
    });
  }

  // ================================================================
  // EraMath: where each era sits on the day counter, which era a day
  // belongs to, and how an era's span reads. Pure, so the node suite can
  // pin it. Eras arrive already filtered for the viewer by the server: a
  // player never has an era hidden until it begins, and the era before one
  // reads as still going.
  // ================================================================
  // A page, drawn inline so the era panel's lore row never shows an empty
  // box when the icon font is slow or blocked.
  var PAGE_GLYPH = '<svg width="13" height="15" viewBox="0 0 13 15" fill="none" stroke="currentColor" stroke-width="1.3" stroke-linejoin="round" stroke-linecap="round"><path d="M2 1h6l3 3v10H2z"/><path d="M8 1v3h3M4.5 7.5h4M4.5 10h4"/></svg>';

  // The link to a lore page, the one markup an era's panel and a moon's
  // window share. Empty when the viewer was sent no page (the server blanks
  // one they may not see), so nothing here decides who may follow it.
  function lorePageLink(campaignId, id, name, extraClass) {
    if (!id || !name) return '';
    return '<a class="ep-lore' + (extraClass ? ' ' + extraClass : '') + '" href="/campaigns/' + encodeURIComponent(campaignId) + '/entities/' + encodeURIComponent(id) + '"><span class="li" aria-hidden="true">' + PAGE_GLYPH + '</span><span class="lt">' + esc(name) + '<small>Lore page</small></span><span class="lg" aria-hidden="true">›</span></a>';
  }

  var EraMath = {
    startOf: function (e) { return { y: e.start_year, m: e.start_month || 1, d: e.start_day || 1 }; },
    // An end year with no month/day is the whole year, as on the server.
    explicitEndOf: function (cal, e) {
      if (e.end_year == null) return null;
      if (e.end_month == null || e.end_day == null) {
        var mc = CalDate.monthCount(cal);
        return { y: e.end_year, m: mc, d: CalDate.monthDays(cal, mc - 1, e.end_year) };
      }
      return { y: e.end_year, m: e.end_month, d: e.end_day };
    },
    idx: function (cal, t) { return CalDate.dayIndex(cal, t.y, t.m, t.d); },
    // sorted returns the eras oldest first, each with its start and
    // (explicit or implied by the next era) end resolved.
    sorted: function (cal) {
      var list = (cal.eras || []).map(function (e) {
        var s = EraMath.startOf(e), x = EraMath.explicitEndOf(cal, e);
        return { era: e, start: s, startK: EraMath.idx(cal, s), end: x, endK: x ? EraMath.idx(cal, x) : null, explicitEnd: !!x };
      });
      list.sort(function (a, b) { return a.startK - b.startK || (a.era.sort_order || 0) - (b.era.sort_order || 0); });
      for (var i = 0; i < list.length; i++) {
        if (list[i].end || i + 1 >= list.length) continue;
        list[i].end = CalDate.addDays(cal, list[i + 1].start, -1);
        list[i].endK = list[i + 1].startK - 1;
      }
      return list;
    },
    // at returns the era a day belongs to: the latest-starting era that has
    // begun and has not explicitly ended (an implied end never cuts it off,
    // since the next era has taken over by then anyway).
    at: function (list, k) {
      var hit = null;
      for (var i = 0; i < list.length; i++) {
        var r = list[i];
        if (r.startK > k) continue;
        if (r.explicitEnd && r.endK < k) continue;
        hit = r;
      }
      return hit;
    },
    // month describes one month's eras: the one it opens in, the one it
    // closes in (when different, the day that one takes over), and any era
    // that begins inside it.
    month: function (cal, list, y, m) {
      var mc = CalDate.monthCount(cal), m0 = ((m - 1) % mc + mc) % mc;
      var days = CalDate.monthDays(cal, m0, y), k0 = CalDate.dayIndex(cal, y, m, 1), k1 = k0 + days - 1;
      var first = EraMath.at(list, k0), last = EraMath.at(list, k1);
      var info = { days: days, first: first, last: last, change: null, begins: [] };
      for (var i = 0; i < list.length; i++) {
        if (list[i].startK >= k0 && list[i].startK <= k1) info.begins.push({ day: list[i].startK - k0 + 1, row: list[i] });
      }
      if (first && last && first !== last) info.change = last.startK - k0 + 1;
      return info;
    },
    // span reads a day count as years, months and days of this calendar
    // (two parts at most; days only when under a year).
    span: function (cal, n) {
      var yl = CalDate.yearLength(cal) || 365, ml = yl / CalDate.monthCount(cal);
      var y = Math.floor(n / yl), rest = n - y * yl, mo = Math.floor(rest / ml), d = Math.round(rest - mo * ml), p = [];
      if (y) p.push(y.toLocaleString('en') + (y === 1 ? ' year' : ' years'));
      if (mo) p.push(mo + (mo === 1 ? ' month' : ' months'));
      if (d && !y) p.push(d + (d === 1 ? ' day' : ' days'));
      return p.slice(0, 2).join(', ') || 'one day';
    },
    fmt: function (cal, t) {
      var mo = (cal.months || [])[t.m - 1];
      return t.d + ' ' + (mo ? mo.name : 'Month ' + t.m) + ' ' + t.y;
    },
    // when is the era's dates and length, measured against the calendar's
    // current date ("today" in the world).
    when: function (cal, r) {
      var today = CalDate.dayIndex(cal, cal.current_year, cal.current_month, cal.current_day);
      if (r.startK > today) return { range: 'From ' + EraMath.fmt(cal, r.start), len: 'Begins in ' + EraMath.span(cal, r.startK - today) };
      if (r.end && r.endK < today) return { range: EraMath.fmt(cal, r.start) + ' – ' + EraMath.fmt(cal, r.end), len: 'Lasted ' + EraMath.span(cal, r.endK - r.startK + 1) };
      return { range: EraMath.fmt(cal, r.start) + ' – today', len: EraMath.span(cal, today - r.startK + 1) + ' so far' };
    },
    // ribbon gives each era's share of the ribbon: square-root lengths with
    // a floor, so a short recent era is still easy to hit.
    ribbon: function (cal, list) {
      var today = CalDate.dayIndex(cal, cal.current_year, cal.current_month, cal.current_day), yl = CalDate.yearLength(cal) || 365;
      var lens = list.map(function (r) {
        if (r.end) return Math.max(1, r.endK - r.startK + 1);
        return r.startK > today ? 5 * yl : Math.max(1, Math.round((today - r.startK + 1) / 0.72));
      });
      var roots = lens.map(Math.sqrt), sum = roots.reduce(function (a, b) { return a + b; }, 0) || 1, MIN = 18;
      var rest = Math.max(0, 100 - MIN * list.length);
      return list.map(function (r, i) {
        var here = r.startK <= today && (r.endK == null || r.endK >= today) ? Math.min(1, (today - r.startK + 1) / lens[i]) : null;
        return { flex: MIN + rest * roots[i] / sum, len: lens[i], here: here };
      });
    },
    // secret marks an era the Director sees but players don't yet.
    secret: function (cal, r) {
      return !!r.era.hidden_until_begins && r.startK > CalDate.dayIndex(cal, cal.current_year, cal.current_month, cal.current_day);
    }
  };

  // Exposed for calendar_editor.js (a separate script/closure loaded only
  // for a CanEdit viewer — see that file's header) so the date-math port
  // is written once and both files stay in agreement with the server, and
  // so a canEdit override of view.showFlap/etc. can open/close a panel with
  // the exact same grow-from-anchor motion as every other panel here.
  Chronicle.calendarDate = CalDate;
  Chronicle.calendarEras = EraMath;
  Chronicle.calendarPanel = { growOpen: growOpen, growClose: growClose };
  Chronicle.calendarColor = sanitizeColor;
  Chronicle.calendarIcon = iconHTML;
  // Shared with calendar_editor.js so the Director's moon controls read a
  // hand-set moon exactly as the grid draws it.
  Chronicle.calendarMoon = MoonMath;
  Chronicle.calendarPageGlyph = PAGE_GLYPH;
  Chronicle.calendarWeatherIcon = weatherIcon;
  Chronicle.calendarWindWords = windWords;
  Chronicle.calendarRealAnchor = realAnchor;

  // ================================================================
  Chronicle.register('calendar_view', {
    init: function (el, config) {
      var self = this;
      this.el = el;
      this.campaignId = config.campaignId;
      this.calendarId = config.calendarId;
      this.canEdit = config.canEdit === true;
      this.canAuthorDmOnly = config.canAuthorDmOnly === true;
      this.role = typeof config.role === 'number' ? config.role : parseInt(config.role, 10) || 0;
      this.userId = config.userId || '';
      // Game nights have their own switch; with it off the calendar shows
      // no nights, RSVP or free hours, since those routes are closed.
      this.gameNights = config.gameNights === true;
      this.apiBase = config.apiBase;
      this.engineSrc = config.engineSrc; // chronicle_gen.js, loaded only when an editor paints weather
      this.skyShowSrc = config.skyShowSrc; // calendar_sky_show.js, loaded only for the Director's side
      this.skyRailSrc = config.skyRailSrc; // calendar_sky_rail.js, loaded only for the owner's sky controls
      this.yearTrackSrc = config.yearTrackSrc; // calendar_year_track.js, loaded only when an editor opens Edit
      this.moonRevealsSrc = config.moonRevealsSrc; // calendar_moon_reveals.js: a hidden moon's reveal controls, loaded when an editor opens Edit
      this.outcomeSrc = config.outcomeSrc; // calendar_outcome.js: the day-passes sheet and the card's change form, loaded when first wanted

      var cfgEl = $('#calendar-config', el);
      try { this.cal = JSON.parse(cfgEl.dataset.calendar || '{}'); } catch (e) { this.cal = {}; }
      MoonMath.index(this.cal);
      var initialEvents;
      try { initialEvents = JSON.parse(cfgEl.dataset.events || '[]'); } catch (e2) { initialEvents = []; }
      if (!Array.isArray(initialEvents)) initialEvents = [];

      this.eventsByMonth = {};
      this.evPreview = null; // a draft's events on the grid, set by the editor's year track
      this.afterPaint = null; // the year track's hook, run at the end of each month paint
      this._players = false; // "See it as players do" is on
      this._pvPending = null; // its read, while one is in flight
      this._dmFlags = null; // what this viewer had before it went on
      this._audGen = 0; // bumped when it flips, so a read begun before is not cached
      this.forecastByDay = {};
      this.weatherByYear = {}; // year -> {'m_d': reading}, filled by fetchWeatherYear
      this.placeWxByYear = {}; // year -> places, party marks and each place's readings (the Director's)
      this.nightsByMonth = {}; // 'y_m' -> game nights, filled by fetchNights
      this.rollsByMonth = {}; // 'y_m' -> {events, byEvent}, filled by fetchRolls
      this._gnPages = {}; // session id + "|" + date -> its recap, linked pages and entries
      this._gnChk = {}; // session id + "|" + date -> the check-in's view state
      this._gnTab = {}; // session id + "|" + date -> the log tab the viewer chose while the panel is open
      this._gnLog = {}; // session id + "|" + date -> the log's draft line, audience pick and the line being edited
      this._evPages = {}; // event id -> the pages tied to it
      this._gnReminded = {}; // night id + "|" + user id -> reminded this visit
      this._gnRemindedAll = {}; // night id -> "remind everyone" sent
      this.polls = []; // open date polls, filled by fetchPolls
      this._pollsRead = null; // the first read of them
      this._pollDraft = null; // {dates} while a poll's days are being tapped
      this._pollPicking = null; // the poll date whose "Pick this date" is being confirmed
      this._gnChooseFor = null; // the day whose "Plan a game night" choices are open
      // Game nights are real-world dates, so only a real-world calendar
      // shows them; a world calendar keeps to the story. Only members see
      // who is coming.
      this._anchor = realAnchor(this.cal);
      this.showNights = this.gameNights && this.role >= 1 && CalDate.usesRealTime(this.cal);
      this.calZone = cfgEl.dataset.zone || ''; // the real-world calendar's zone, members only
      this._gnZoneMode = readZoneMode();
      // Who's free: members' painted hours (the sessions plugin's overlay),
      // on a real-world calendar only, since hours are real dates. The
      // Director and co-Directors get the per-player lines and Best times;
      // everyone else sees counts in a day's card.
      this.freeCan = this.showNights && CalDate.usesRealTime(this.cal);
      this.freeDirector = this.freeCan && this.canAuthorDmOnly;
      this.freeByDate = {}; // 'YYYY-MM-DD' -> {total, hours[24], members[], detail}
      this._freeWeeks = {}; // week start -> Promise of that week's read
      var freeOn = false;
      // On unless the Director turned the lines off: they are the reason
      // to open the calendar when planning, and a switch inside a panel is
      // easy never to find.
      try { freeOn = window.localStorage.getItem(FREE_KEY) !== '0'; } catch (e3) { freeOn = true; }
      this.showFree = this.freeDirector && freeOn;
      this._gnNoteFor = null; // the night whose note is being written
      this.eventsByMonth[this.cal.current_year + '_' + this.cal.current_month] = initialEvents;

      this.view = { y: this.cal.current_year || 1, m: this.cal.current_month || 1 };
      this.wingFor = null; // key of the day whose wing is open, or null
      this._roll = null;   // the open "Roll one" roller in the day card, or null
      this._wingStale = null; // the open day's card, redrawn once it finishes unfolding
      this.selection = {}; // edit-mode multi-select, keyed by dayKey -> true

      this._buildShell();
      this._pw = cardState(this.wingEl, this.carryEl);
      this._pf = cardState(this.flapEl);
      this._bindEvents();
      this._dockSky();
      this.renderMonth();
      this.renderToday();
      this.renderLegend();
      this._openFromLink();
      this.loadWaiting();
      this._loadLookBack();
      this._zoneCheck();

      // Hand the instance to calendar_editor.js (loaded only for an
      // Owner/co-Director viewer) without assuming load order.
      el.calendarView = this;
      el.dispatchEvent(new CustomEvent('calendarv5:ready', { detail: this, bubbles: false }));
    },

    destroy: function (el) {
      if (this._editor) this._editor.destroy();
      this._editor = null;
      this._editorEl = null;
      this.afterPaint = null;
      this._weatherSheet = null; // its panel lives in the dock just removed
      this._wxSettings = null;
      if (this._passes) this._passes.destroy();
      if (this.eraField) this.eraField.destroy();
      if (this._eraRO) this._eraRO.disconnect();
      // boot.js reuses this one object for every mount, so a remount must
      // build a fresh painter on the new stage, not reuse the dead one.
      this.eraField = null;
      this._eraRO = null;
      this._eraScene = null;
      this._eraOpen = null;
      this._eraOpener = null;
      if (this.skyRail) { this.skyRail.destroy(); this.skyRail = null; }
      if (this.skyShow) { this.skyShow.destroy(); this.skyShow = null; }
      if (this.skyDock) this.skyDock.destroy();
      if (this._unfollow) { this._unfollow(); this._unfollow = null; }
      if (this._eventDrawer) this._eventDrawer.destroy();
      if (window.Chronicle && Chronicle.calendarGameNight) Chronicle.calendarGameNight.destroy(this);
      if (this._resizeHandler) window.removeEventListener('resize', this._resizeHandler);
      if (this._escHandler) document.removeEventListener('keydown', this._escHandler);
      if (this._gnDragEnd) this._gnDragEnd();
      if (this._gnDragEsc) document.removeEventListener('keydown', this._gnDragEsc, true);
      if (this._rmObs) { this._rmObs.disconnect(); this._rmObs = null; }
      if (this._mvOffHandler) document.removeEventListener('pointerdown', this._mvOffHandler, true);
      if (this._plUp) document.removeEventListener('pointerup', this._plUp);
      if (this._gnRaf) cancelAnimationFrame(this._gnRaf);
      this._gnRaf = 0;
      if (this._gnWake && window.MotionRest) window.MotionRest.offWake(this._gnWake);
      this._gnWake = null;
    },

    // --------------------------------------------------------------
    // Shell: the header, grid containers and every fold-out's mount
    // point. Built once; renderMonth()/renderToday()/etc. only touch
    // their own pieces afterward.
    // --------------------------------------------------------------
    _buildShell: function () {
      var canEditAttr = this.canEdit ? ' data-can-edit="true"' : '';
      this.el.innerHTML =
        '<section class="cal" id="cal5-cal" aria-label="Calendar"' + canEditAttr + '>' +
          '<div class="skywrap" id="cal5-skywrap" hidden><div class="sky" role="img" aria-label="The sky"><canvas></canvas></div>' +
            (this.canAuthorDmOnly ? this._timeBarHTML() : '') +
          '</div>' +
          (this.role >= ROLE_OWNER ? '<div class="skyrail" id="cal5-skyrail" hidden></div>' : '') +
          '<header class="head">' +
            '<div class="h-row h-top">' +
              '<button type="button" class="hub" id="cal5-hub" aria-haspopup="dialog" aria-expanded="false"><span>' + esc(this.cal.name || 'Calendar') + '</span><i class="fa-solid fa-chevron-down"></i></button>' +
              '<div class="todaypill" id="cal5-todaypill"></div>' +
              '<div class="h-acts">' +
                '<button type="button" class="skybtn" id="cal5-skybtn" aria-expanded="false" aria-controls="cal5-skywrap" title="Fold or open the sky" hidden><span class="sw" aria-hidden="true"></span><span>Sky</span></button>' +
                (this.showNights ? '<button type="button" class="tbtn waitbtn" id="cal5-waitbtn" aria-haspopup="dialog" aria-expanded="false" aria-controls="cal5-waitpop" hidden><b class="wcount"></b><span>waiting on you</span></button>' +
                  '<div class="waitpop" id="cal5-waitpop" role="dialog" aria-label="Waiting on you" hidden></div>' : '') +
                (this.freeCan ? '<button type="button" class="tbtn" id="cal5-freebtn" aria-haspopup="dialog" aria-expanded="false" title="' + (this.freeDirector ? 'When players are free, and the best times to play' : 'Give your hours, and see who is free') + '"><i class="fa-solid fa-user-clock"></i><span>Who’s free</span></button>' : '') +
                // A real-world calendar is for game nights, so its header lists
                // them where a world calendar has its moons.
                (this.showNights ? '<button type="button" class="tbtn" id="cal5-gnbtn" aria-haspopup="dialog" aria-expanded="false" aria-controls="cal5-gnpop"><span class="gnico" aria-hidden="true"></span><span>Game nights</span></button>' +
                  '<div class="waitpop gnpop" id="cal5-gnpop" role="dialog" aria-label="Game nights" hidden></div>' : '') +
                '<button type="button" class="tbtn" id="cal5-moonbtn" aria-haspopup="dialog" aria-expanded="false"' + (this.showNights ? ' hidden' : '') + '><i class="fa-solid fa-moon"></i><span>Moons</span></button>' +
              '</div>' +
            '</div>' +
            (this.role >= ROLE_OWNER ? '<div class="h-look"><button type="button" class="lookback" id="cal5-lookback" aria-haspopup="dialog" hidden><b></b><i class="fa-solid fa-chevron-down" aria-hidden="true"></i></button></div>' : '') +
            '<div class="h-row h-mid">' +
              '<h2 class="mtitle" id="cal5-mtitle"></h2>' +
              '<nav class="mnav" aria-label="Change month">' +
                '<button type="button" class="ib" id="cal5-prev" aria-label="Previous month"><i class="fa-solid fa-chevron-up"></i></button>' +
                '<button type="button" class="tbtn plain" id="cal5-todaybtn">Today</button>' +
                '<button type="button" class="ib" id="cal5-next" aria-label="Next month"><i class="fa-solid fa-chevron-down"></i></button>' +
              '</nav>' +
            '</div>' +
            '<div class="h-row h-subw">' +
              '<div class="h-row h-sub" id="cal5-hsub">' +
                '<span class="erachips" id="cal5-erachips"></span>' +
                '<span class="season" id="cal5-season"></span>' +
              '</div>' +
            '</div>' +
          '</header>' +
          (this.freeCan ? '<div class="zstrip" id="cal5-zstrip" role="region" aria-label="Your hours’ time zone" hidden></div>' : '') +
          '<div class="eratip" id="cal5-eratip" role="tooltip" hidden></div>' +
          '<div class="erapanel" id="cal5-erapanel" role="region" aria-label="Era" hidden></div>' +
          '<div class="pollbar" id="cal5-pollbar" role="region" aria-label="New date poll" hidden></div>' +
          '<div class="dow" id="cal5-dow" aria-hidden="true"></div>' +
          '<div class="stage" id="cal5-stage"></div>' +
          '<div class="hc" id="cal5-hc" aria-hidden="true"></div>' +
          '<div class="wing" id="cal5-wing" role="dialog" aria-label="Day" tabindex="-1"></div>' +
          '<div class="evp" id="cal5-evp" role="dialog" aria-label="Event" tabindex="-1"></div>' +
          '<div class="mv" id="cal5-mv" role="dialog" aria-label="Moons" tabindex="-1"></div>' +
          (this.role >= ROLE_OWNER ? '<div class="skytray" id="cal5-skytray" role="dialog" aria-label="The sky’s look" tabindex="-1"></div>' : '') +
          '<div class="mv fv" id="cal5-fv" role="dialog" aria-label="Who’s free" tabindex="-1"></div>' +
          '<div class="flap" id="cal5-flap" role="dialog" aria-label="Era" tabindex="-1"></div>' +
          '<div class="pop" id="cal5-pop" role="dialog" aria-label="Calendars you can see" tabindex="-1"></div>' +
          '<div class="carry" id="cal5-carry" aria-hidden="true"></div>' +
          '<div class="scrim" id="cal5-scrim"></div>' +
          '<div class="dock" id="cal5-dock"></div>' +
        '</section>' +
        '<div class="caption" id="cal5-caption">' +
          '<p>Hover a day’s marks for a glance; click a day to open its card, then an event’s box for everything about it. Arrows move between days, T jumps to today, Page Up/Down change month.</p>' +
          '<ul class="legend" id="cal5-legend" aria-label="What the marks mean"></ul>' +
        '</div>' +
        '<div class="sr" id="cal5-live" aria-live="polite"></div>';

      // html.rm follows the page's motion level, so a My view change reaches
      // the stylesheet's reduced-motion rules without a reload.
      var self = this, syncRm = function () {
        self.rm = reducedMotion();
        document.documentElement.classList.toggle('rm', self.rm);
      };
      syncRm();
      if (window.MutationObserver) {
        this._rmObs = new MutationObserver(syncRm);
        this._rmObs.observe(document.documentElement, { attributes: true, attributeFilter: ['data-motion', 'data-cz-reduce', 'data-view-motion'] });
      }

      this.calEl = $('#cal5-cal', this.el);
      this.dowEl = $('#cal5-dow', this.el);
      this.stageEl = $('#cal5-stage', this.el);
      this.hcEl = $('#cal5-hc', this.el);
      this.wingEl = $('#cal5-wing', this.el);
      this.evpEl = $('#cal5-evp', this.el);
      this.mvEl = $('#cal5-mv', this.el);
      this.flapEl = $('#cal5-flap', this.el);
      this.popEl = $('#cal5-pop', this.el);
      this.scrimEl = $('#cal5-scrim', this.el);
      this.carryEl = $('#cal5-carry', this.el);
      this.dockEl = $('#cal5-dock', this.el);
      this.eraChipsEl = $('#cal5-erachips', this.el);
      this.eraTipEl = $('#cal5-eratip', this.el);
      this.eraPanelEl = $('#cal5-erapanel', this.el);
      this.fvEl = $('#cal5-fv', this.el);
    },

    // action, optional: {label, run} adds a button to the toast (Undo);
    // sticky keeps it up, with a close mark, until it is dismissed.
    say: function (msg, action) {
      this._announce(msg);
      this._toast(msg, action);
    },

    // Screen readers only: for things the eye already sees happen.
    _announce: function (msg) {
      var l = $('#cal5-live', this.el);
      l.textContent = '';
      setTimeout(function () { l.textContent = msg; }, 40);
    },

    // --------------------------------------------------------------
    // The sky over the month (#830): SkyPane.Dock (sky_pane.js) draws it
    // and folds it. Without the sky scripts or a canvas it stays missing.
    // The scripts are asked for once the calendar is up, so the month never
    // waits for its sky; the sky's room is held so nothing moves when it
    // arrives.
    // --------------------------------------------------------------
    _awaitSky: function (wrap) {
      var self = this, card = this.calEl;
      this.skyDock = null; // a last calendar's sky must not be given this one's day
      if (!window.Chronicle || !Chronicle.widgetReady) return;
      this._holdSkyRoom(wrap);
      Chronicle.widgetReady('sky-pane').then(function () {
        if (self.calEl !== card || !card.isConnected) return;
        if (window.SkyPane && SkyPane.Dock) self._dockSky();
        else { wrap.classList.remove('open'); wrap.hidden = true; }
      });
    },
    // The room a Dock would open with: its fold and trouble keys, and its
    // height for this width (paneHeight in sky_pane.js).
    _holdSkyRoom: function (wrap) {
      var shut = false;
      try { shut = window.localStorage.getItem('chronicle.calendar.sky') === 'folded' || !!window.sessionStorage.getItem('chronicle.calendar.sky.still'); }
      catch (e) { /* a private window: open */ }
      wrap.hidden = false;
      if (shut) return;
      wrap.style.setProperty('--skyH', Math.round(Math.max(100, Math.min(166, wrap.clientWidth * .14))) + 'px');
      wrap.classList.add('open');
    },
    _dockSky: function () {
      var self = this, wrap = $('#cal5-skywrap', this.el), chip = $('#cal5-skybtn', this.el);
      if (!window.SkyPane || !SkyPane.Dock) { this._awaitSky(wrap); return; }
      wrap.hidden = false;
      try {
        this.skyDock = new SkyPane.Dock({
          card: this.calEl, wrap: wrap, chip: chip, seed: this.calendarId, name: this.cal.name,
          campaignId: this.campaignId, calendarId: this.calendarId,
          followers: function () {
            var out = [], n;
            for (n = self.calEl.nextElementSibling; n; n = n.nextElementSibling) out.push(n);
            for (n = self.el.nextElementSibling; n; n = n.nextElementSibling) out.push(n);
            return out;
          },
          // The chip is outside every card, so pressing it puts them away.
          before: function () { self.closeAllPanels({ instant: true }); if (self.skyRail) self.skyRail.folding(); },
          overlay: function (ctx, st, dpr, y) { if (self.skyRail) self.skyRail.overlay(ctx, st, dpr, y); },
          travel: function () { return !self._fixedShowing(); },
          say: function (msg) { self._announce(msg); }
        });
      } catch (e) {
        wrap.hidden = true;
        this.skyDock = null;
        return;
      }
      chip.hidden = false;
      // boot.js reuses this object for every mount, so a fresh dock starts
      // with no day drawn, whatever the last calendar showed.
      this._skySig = null;
      this._skyPrev = null;
      this._timeUp = false;
      this._bindTimeBar();
      this._skyDay();
      this._mountSkyRail();
      this._mountSkyShow();
      if (!this._unfollow && SkyPane.Scene && SkyPane.Scene.follow) this._unfollow = SkyPane.Scene.follow(this.campaignId, function () { self._worldMoved(); });
    },

    // Someone moved the date or the weather, perhaps this page itself: what is
    // on screen is read again and drawn only if it differs. Never while the
    // calendar is being edited; the next re-read brings it then. A page
    // resting on today's month goes along with today; one that was turned
    // elsewhere, or has a card open, stays where it is.
    _worldMoved: function () {
      var self = this, was = this.cal, gen = this._audGen, view = this.view;
      var busy = function () { return gen !== self._audGen || self._pvPending || self._handsOn() || self.cal !== was || !self.calEl.isConnected; };
      if (!this.apiBase || busy()) return Promise.resolve();
      var read = function (path) {
        return Chronicle.apiFetch(self._aud(self.apiBase + path), { headers: { Accept: 'application/json' } }).then(function (r) { return r.ok ? r.json() : null; }, function () { return null; });
      };
      // A second change that came while the first was being read is read again on its own.
      var overtaken = function () { return gen === self._audGen && self.cal !== was && self.calEl.isConnected; };
      return read('').then(function (cal) {
        if (overtaken()) return self._worldMoved();
        if (!cal || !cal.id || busy()) return;
        var KEYS = ['current_year', 'current_month', 'current_day', 'current_hour', 'current_minute'];
        var moved = KEYS.some(function (k) { return (cal[k] || 0) !== (was[k] || 0); });
        var newDay = KEYS.slice(0, 3).some(function (k) { return cal[k] !== was[k]; });
        var atToday = view.y === was.current_year && view.m === was.current_month;
        var go = newDay && atToday && !self.wingFor && self.view === view ? { y: cal.current_year, m: cal.current_month } : self.view;
        return Promise.all([read('/events?year=' + go.y + '&month=' + go.m), read('/weather/days?year=' + go.y)]).then(function (got) {
          if (overtaken()) return self._worldMoved();
          if (busy()) return;
          var key = self.monthKey(go.y, go.m), by = null, same = function (a, b) { return JSON.stringify(a) === JSON.stringify(b); };
          if (Array.isArray(got[1])) { by = {}; got[1].forEach(function (w) { by[w.month + '_' + w.day] = w; }); }
          var evs = Array.isArray(got[0]) && !same(got[0], self.eventsByMonth[key]), wx = by && !same(by, self.weatherByYear[go.y]) || !same(cal.weather, was.weather);
          // What is shown to everyone, and where the party is: its land, its snow, a sky of its own.
          var skyMoved = ['sky_now', 'sky_place', 'sky_land', 'sky_seasons'].filter(function (k) { return !same(cal[k] || null, was[k] || null); });
          if (skyMoved.length) { skyMoved.forEach(function (k) { was[k] = cal[k]; }); self._skyDay(); }
          if (!moved && !evs && !wx) return;
          // A new day can show a player events, moons and weather that were not theirs to see yesterday.
          if (newDay || evs) self.eventsByMonth = {};
          if (newDay) { self.rollsByMonth = {}; self.nightsByMonth = {}; }
          if (newDay || wx) { self.weatherByYear = {}; if (self.canAuthorDmOnly) self.placeWxByYear = {}; }
          if (Array.isArray(got[0])) self.eventsByMonth[key] = got[0];
          if (by) self.weatherByYear[go.y] = by;
          if (moved) { MoonMath.index(cal); self.cal = cal; self._anchor = realAnchor(cal); }
          else was.weather = cal.weather;
          if (self.view !== go) { self.view = go; self._eraFade = true; }
          if (!self._players && (newDay || wx)) self.fetchForecast(true);
          self.renderMonth();
          self.renderToday(moved);
          self.refreshWing();
          if (wx) self.skyWeatherChanged();
          return self.fetchMonth(self.cal.current_year, self.cal.current_month).then(function () { self._skyDay(); });
        });
      });
    },
    // The calendar is being edited: nothing may change under the hand.
    _handsOn: function () { return !!(this._editor && this._editor.editing) || !!this.evPreview; },

    // The owner's hand controls for the sky's look (the horizon rail),
    // loaded on first use so no one else downloads them.
    _mountSkyRail: function () {
      var self = this;
      if (this.role < ROLE_OWNER || !this.skyDock || !$('#cal5-skyrail', this.el)) return;
      var mount = function () {
        if (!self.skyDock || self.skyRail || !Chronicle.calendarSkyRail) return;
        try { self.skyRail = Chronicle.calendarSkyRail.mount(self); } catch (e) { self.skyRail = null; }
      };
      if (Chronicle.calendarSkyRail) { mount(); return; }
      if (!this.skyRailSrc) return;
      var s = document.createElement('script');
      s.src = this.skyRailSrc;
      s.onload = mount;
      document.head.appendChild(s);
    },

    // "Show it now", loaded on its own so players never download it.
    _mountSkyShow: function () {
      var self = this;
      if (!this.canAuthorDmOnly || this.skyShow || !this.skyShowSrc) return;
      var mount = function () {
        if (!self.skyDock || self.skyShow || !Chronicle.calendarSkyShow) return;
        try { self.skyShow = Chronicle.calendarSkyShow.mount(self); } catch (e) { self.skyShow = null; }
      };
      if (Chronicle.calendarSkyShow) { mount(); return; }
      var s = document.createElement('script');
      s.src = this.skyShowSrc;
      s.onload = mount;
      document.head.appendChild(s);
    },

    // Today's sky, redrawn only when the moment or today's events change.
    // The calendar and events here are already what this viewer may see.
    _skyDay: function () {
      var c = this.cal, p = this._skyPrev;
      // A preview shows only that day's own weather, never today's.
      if (p) c = Object.assign({}, c, { current_year: p.y, current_month: p.m, current_day: p.d, current_hour: p.h, current_minute: p.min, weather: null, sky_now: null, sky_place: null });
      // A sky being picked for everyone shows here first.
      else if (this._showPick) c = Object.assign({}, c, { sky_now: this._showPick });
      this._paintTimeBar();
      if (!this.skyDock || !this.eventsByMonth[this.monthKey(c.current_year, c.current_month)]) return;
      var evs = this.eventsOnDay(c.current_year, c.current_month, c.current_day);
      var sig = [this.calendarId, c.current_year, c.current_month, c.current_day, c.current_hour, c.current_minute].join('/') + '|' +
        evs.map(function (e) { return e.id + ':' + (e.updated_at || ''); }).join(',') + '|' + JSON.stringify([c.sky_now, c.sky_place, c.sky_land, c.sky_seasons]);
      if (sig === this._skySig) return;
      this._skySig = sig;
      this.skyDock.setDay(c, evs);
    },

    // A private look at another day's sky, for viewers with DM access: only
    // this page's sky changes; the campaign's date and what players see stay.
    // A day with something in its sky opens at the hour it shows: a blood
    // moon looked at from noon would be under the horizon.
    previewSky: function (y, m, d) {
      if (!this.skyDock || !this.canAuthorDmOnly) return;
      var self = this, c = this.cal, p = this._skyPrev;
      var look = { y: y, m: m, d: d, h: p ? p.h : c.current_hour || 0, min: p ? p.min : c.current_minute || 0 };
      var show = function () {
        if (self._skyPrev !== look) return;
        var h24 = window.SkyEvents && self.eventsByMonth[self.monthKey(y, m)] ? SkyEvents.bestHour(c, self.eventsOnDay(y, m, d), y, m, d) : null;
        if (h24 != null) {
          var mph = self._minutesPerHour(), t = Math.round(h24 / 24 * self._hoursPerDay() * mph);
          look.h = Math.floor(t / mph); look.min = t % mph;
        }
        self._skyDay();
      };
      this._skyPrev = look;
      if (!this.skyDock.S.layout) this.skyDock.fold(true);
      this._timeUp = true;
      this.fetchMonth(y, m).then(show);
      show();
      this._announce('Showing the sky on ' + this._dateLabel(y, m, d) + '. Only you see this.');
    },
    // Saved weather redraws the sky: the dock reads the shown day again.
    skyWeatherChanged: function () {
      if (this.skyDock && this.skyDock.refreshWeather) this.skyDock.refreshWeather();
    },
    endSkyPreview: function () {
      if (!this._skyPrev) return;
      this._skyPrev = null;
      this._skyDay();
      this._announce('Showing the sky now.');
    },
    // --------------------------------------------------------------
    // The time bar rises from the sky's bottom edge for viewers with DM
    // access. Everything on it is a private look (the sky, and the day it
    // shows) until Set time writes the world's today; players never see a
    // look. A real-time calendar follows the clock, so it only looks.
    // --------------------------------------------------------------
    _timeBarHTML: function () {
      var set = this._canSetToday(), hpd = this._hoursPerDay();
      return '<div class="skytabs"><button type="button" class="timetab" id="cal5-timetab" aria-expanded="false" aria-controls="cal5-timebar" hidden><i class="fa-solid fa-clock" aria-hidden="true"></i>Time</button></div>' +
        '<div class="timebar" id="cal5-timebar" role="group" aria-label="Time" hidden>' +
          '<div class="tbr"><span class="tbl"></span><span class="tbw"></span><span class="tbd"></span><span class="tbsp"></span>' +
            (set ? '<button type="button" class="tbq" data-tb-date aria-haspopup="dialog">Pick a date</button>' : '') +
            '<button type="button" class="tbq" data-tb-now hidden>Back to now</button>' +
            (set ? '<button type="button" class="tbgo" data-tb-set disabled>Set time</button>' : '') +
            '<button type="button" class="tbx" data-tb-close aria-label="Put the time bar away" title="Put the time bar away"><i class="fa-solid fa-chevron-down" aria-hidden="true"></i></button></div>' +
          '<div class="tbr tbslide"><div class="tbtr" role="slider" tabindex="0" aria-label="Time of day"><span class="tbbd"></span><span class="tbtk" aria-hidden="true"></span><span class="tbnw"></span><span class="tbkb"><span class="tbbub" aria-hidden="true"></span></span></div>' +
            '<button type="button" class="tbq" data-tb-step="60">+1 hour</button>' +
            '<button type="button" class="tbq" data-tb-step="480">Long rest</button>' +
            '<button type="button" class="tbq" data-tb-step="day">+1 day</button>' +
            '<button type="button" class="tbq" data-tb-roll title="Roll a d' + hpd + ' for the hour"><i class="fa-solid fa-dice-d20" aria-hidden="true"></i>Roll the hour</button></div>' +
        '</div>';
    },

    _bindTimeBar: function () {
      var self = this, bar = $('#cal5-timebar', this.el), tab = $('#cal5-timetab', this.el);
      if (!bar || this._timeBound === bar) return;
      this._timeBound = bar;
      tab.addEventListener('click', function () { self.openTimeBar(); });
      bar.addEventListener('click', function (e) {
        var t = e.target;
        if (t.closest('[data-tb-close]')) { self.closeTimeBar(); return; }
        if (t.closest('[data-tb-now]')) { self.endSkyPreview(); return; }
        if (t.closest('[data-tb-set]')) { self._setLookedTime(t.closest('[data-tb-set]')); return; }
        if (t.closest('[data-tb-date]')) { self.showSetToday(t.closest('[data-tb-date]')); return; }
        if (t.closest('[data-tb-roll]')) { self._rollHour(); return; }
        var st = t.closest('[data-tb-step]');
        if (st) self._lookStep(st.dataset.tbStep === 'day' ? self._hoursPerDay() * self._minutesPerHour() : parseInt(st.dataset.tbStep, 10));
      });
      bar.addEventListener('keydown', function (e) {
        if (e.key === 'Escape') { e.stopPropagation(); self.closeTimeBar(); tab.focus({ preventScroll: true }); }
      });
      var tr = $('.tbtr', bar);
      var fromX = function (e) {
        var r = tr.getBoundingClientRect(), day = self._hoursPerDay() * self._minutesPerHour();
        var step = Math.max(1, Math.round(self._minutesPerHour() / 6));
        var v = Math.round(Math.max(0, Math.min(1, (e.clientX - r.left) / r.width)) * day / step) * step;
        self._lookMinute(Math.min(day - 1, v));
      };
      // While the knob is held the rest of the bar steps aside, so the
      // sky behind it shows the moment being dragged to.
      tr.addEventListener('pointerdown', function (e) {
        if (e.button) return;
        tr.setPointerCapture(e.pointerId);
        tr.classList.add('drag');
        bar.classList.add('dragging');
        fromX(e);
      });
      tr.addEventListener('pointermove', function (e) { if (tr.classList.contains('drag')) fromX(e); });
      var up = function () { tr.classList.remove('drag'); bar.classList.remove('dragging'); };
      tr.addEventListener('pointerup', up);
      tr.addEventListener('pointercancel', up);
      tr.addEventListener('keydown', function (e) {
        var hm = self._minutesPerHour(), fine = Math.max(1, Math.round(hm / 6));
        var delta = { ArrowRight: e.shiftKey ? fine : hm, ArrowUp: e.shiftKey ? fine : hm, ArrowLeft: -(e.shiftKey ? fine : hm), ArrowDown: -(e.shiftKey ? fine : hm),
          PageUp: self._hoursPerDay() * hm, PageDown: -self._hoursPerDay() * hm }[e.key];
        if (e.key === 'Home') self._lookMinute(0);
        else if (e.key === 'End') self._lookMinute(self._hoursPerDay() * hm - 1);
        else if (delta) self._lookStep(delta);
        else return;
        e.preventDefault();
      });
    },

    // openTimeBar opens the sky if it is folded and raises the bar. Without
    // a sky there is nothing to look at, so the date form stands in.
    openTimeBar: function (from) {
      var bar = $('#cal5-timebar', this.el);
      if (this.skyShow) this.skyShow.close();
      if (!bar || !this.skyDock) { if (this._canSetToday()) this.showSetToday(from || $('#cal5-todaypill .tdset', this.el)); return; }
      if (!this.skyDock.S.layout) this.skyDock.fold(true);
      this._timeUp = true;
      this._paintTimeBar();
      setTimeout(function () { var t = bar.querySelector('.tbtr'); if (t) t.focus({ preventScroll: true }); }, reducedMotion() ? 20 : 320);
    },

    // The bar is only there while the sky is open: folding the sky hides it
    // without forgetting it, and it is back when the sky opens.
    _timeShowing: function () {
      return !!this._timeUp && !!this.skyDock && !!this.skyDock.S.layout;
    },

    // Putting the bar away ends the look: what shows is today again.
    closeTimeBar: function () {
      if (!this._timeUp) return;
      this._timeUp = false;
      if (this._skyPrev) this.endSkyPreview();
      else this._paintTimeBar();
    },

    _lookAt: function () {
      var c = this.cal;
      return this._skyPrev || { y: c.current_year, m: c.current_month, d: c.current_day, h: c.current_hour || 0, min: c.current_minute || 0 };
    },

    // _lookTo shows a moment privately; the world's own now ends the look.
    _lookTo: function (p) {
      var c = this.cal, self = this;
      if (p.y === c.current_year && p.m === c.current_month && p.d === c.current_day && p.h === (c.current_hour || 0) && p.min === (c.current_minute || 0)) {
        this._skyPrev = null;
      } else {
        var was = this._skyPrev;
        this._skyPrev = p;
        if (!was || was.y !== p.y || was.m !== p.m) this.fetchMonth(p.y, p.m).then(function () { if (self._skyPrev === p) self._skyDay(); });
      }
      this._skyDay();
    },

    // The look's time of day, as minutes since midnight, on the same day.
    _lookMinute: function (v) {
      var p = this._lookAt(), mph = this._minutesPerHour();
      this._lookTo({ y: p.y, m: p.m, d: p.d, h: Math.floor(v / mph), min: v % mph });
    },

    // Moves the look by a number of minutes, carrying across days.
    _lookStep: function (minutes) {
      var p = this._lookAt(), mph = this._minutesPerHour(), day = this._hoursPerDay() * mph;
      var t = p.h * mph + p.min + minutes, carry = Math.floor(t / day);
      t -= carry * day;
      var d = carry ? CalDate.addDays(this.cal, { y: p.y, m: p.m, d: p.d }, carry) : p;
      this._lookTo({ y: d.y, m: d.m, d: d.d, h: Math.floor(t / mph), min: t % mph });
    },

    // A die as big as the day: a d24 on a 24-hour day, its top face midnight.
    _rollHour: function () {
      var hpd = this._hoursPerDay(), roll = 1 + Math.floor(Math.random() * hpd), p = this._lookAt();
      this._lookTo({ y: p.y, m: p.m, d: p.d, h: roll % hpd, min: 0 });
      this._announce('The d' + hpd + ' rolled ' + roll + ': ' + this._clockWords(roll % hpd, 0) + '.');
    },

    _setLookedTime: function (btn) {
      var self = this, p = this._skyPrev;
      if (!p || btn.disabled) return;
      btn.disabled = true;
      this._saveToday({ y: p.y, m: p.m, d: p.d, h: p.h, mi: p.min }).then(function (err) {
        if (err) { btn.disabled = false; self._toast(err); return; }
        self._skyPrev = null;
        self._skyDay();
      });
    },

    // "3:05pm" on a 24-hour day, "Hour 13:05" on any other.
    _clockWords: function (h, mm) {
      return this._hoursPerDay() === 24 && this._minutesPerHour() === 60 ? ampm(h * 60 + mm) : 'Hour ' + h + ':' + pad2(mm);
    },

    // "2 days 3 hours ahead", measured from the world's now.
    _lookGapWords: function (p) {
      var c = this.cal, mph = this._minutesPerHour(), day = this._hoursPerDay() * mph;
      var at = function (y, m, d, h, mi) { return CalDate.dayIndex(c, y, m, d) * day + h * mph + mi; };
      var gap = at(p.y, p.m, p.d, p.h, p.min) - at(c.current_year, c.current_month, c.current_day, c.current_hour || 0, c.current_minute || 0);
      var a = Math.abs(gap), dd = Math.floor(a / day), hh = Math.floor((a % day) / mph), mi = a % mph, out = [];
      if (dd) out.push(dd + (dd === 1 ? ' day' : ' days'));
      if (hh) out.push(hh + (hh === 1 ? ' hour' : ' hours'));
      if (mi && !dd) out.push(mi + ' min');
      return out.join(' ') + (gap > 0 ? ' ahead' : ' back');
    },

    // An hour tick under the band for each hour of the calendar's day,
    // taller at the quarters, which are named. Drawn again only when the
    // day's length changes.
    _timeTicks: function (tr) {
      var hpd = this._hoursPerDay(), box = $('.tbtk', tr);
      if (!box || box.dataset.hpd === String(hpd)) return;
      box.dataset.hpd = String(hpd);
      var h = '', q = hpd % 4 === 0 ? hpd / 4 : 0, every = hpd > 48 ? Math.ceil(hpd / 48) : 1;
      for (var i = 1; i < hpd; i++) {
        var major = q && i % q === 0;
        if (!major && i % every) continue;
        var left = (i / hpd * 100) + '%';
        h += '<i class="' + (major ? 'mj' : '') + '" style="left:' + left + '"></i>';
        if (major) h += '<b style="left:' + left + '">' + esc(this._hoursPerDay() === 24 ? (i === 12 ? 'noon' : ampm(i * 60)) : 'Hour ' + i) + '</b>';
      }
      box.innerHTML = h;
    },

    // Draws the bar for the moment being looked at, and marks that day on
    // the grid. Called on every sky redraw.
    _paintTimeBar: function () {
      var bar = $('#cal5-timebar', this.el), tab = $('#cal5-timetab', this.el);
      var stage = this.stageEl, old = stage && stage.querySelectorAll ? stage.querySelectorAll('.day.tblook') : [];
      for (var i = 0; i < old.length; i++) old[i].classList.remove('tblook');
      if (!bar) return;
      var up = !!this._timeUp && !!this.skyDock;
      bar.hidden = !up;
      tab.hidden = up || !this.skyDock || !!this._players || !!(this.skyShow && this.skyShow.up);
      if (this.skyShow) this.skyShow.paint();
      tab.setAttribute('aria-expanded', String(up));
      if (!up) return;
      var c = this.cal, p = this._lookAt(), away = !!this._skyPrev, mph = this._minutesPerHour(), day = this._hoursPerDay() * mph;
      $('.tbl', bar).textContent = away ? 'Looking at' : 'Now';
      $('.tbw', bar).textContent = this._dateLabel(p.y, p.m, p.d) + ' · ' + this._clockWords(p.h, p.min);
      $('.tbd', bar).textContent = away ? this._lookGapWords(p) + ' · only you see this' : '';
      $('[data-tb-now]', bar).hidden = !away;
      var go = $('[data-tb-set]', bar);
      if (go) go.disabled = !away;
      var at = p.h * mph + p.min, tr = $('.tbtr', bar);
      this._timeTicks(tr);
      $('.tbkb', tr).style.left = ((at + 0.5) / day * 100) + '%';
      $('.tbbub', tr).textContent = this._clockWords(p.h, p.min);
      var today = p.y === c.current_year && p.m === c.current_month && p.d === c.current_day;
      var nw = $('.tbnw', tr);
      nw.hidden = !today || !away;
      nw.style.left = (((c.current_hour || 0) * mph + (c.current_minute || 0) + 0.5) / day * 100) + '%';
      tr.setAttribute('aria-valuemin', '0');
      tr.setAttribute('aria-valuemax', String(day - 1));
      tr.setAttribute('aria-valuenow', String(at));
      tr.setAttribute('aria-valuetext', this._clockWords(p.h, p.min) + ', ' + this._dateLabel(p.y, p.m, p.d));
      if (away && stage) {
        var cell = stage.querySelector('.day[data-key="' + p.y + '_' + p.m + '_' + p.d + '"]');
        if (cell) cell.classList.add('tblook');
      }
    },

    // A transform on the card would carry its phone bars and sheets
    // (position:fixed) along with it, so while one shows the sky folds
    // without travelling.
    _fixedShowing: function () {
      var els = this.calEl.querySelectorAll('.bbar:not([hidden]), .btray:not([hidden]), .drawer.open, .toast.on');
      for (var i = 0; i < els.length; i++) {
        if (getComputedStyle(els[i]).position === 'fixed' && els[i].getClientRects().length) return true;
      }
      return false;
    },

    // Every say() call is also a visible, self-dismissing toast — calendar-view.css
    // already ships '.toast' (an "undo" style, scoped .cal-v5 .toast, with its
    // own reduced-motion handling) but nothing built or showed one, so a write's
    // outcome — success or failure, and a no-op explanation like "This calendar
    // has no moons." — was announced only to the #cal5-live aria-live region
    // above, invisible to a sighted viewer. aria-hidden here so it isn't a
    // second, redundant announcement on top of that live region.
    // A toast with an action keeps its button reachable and stays up
    // longer, so the button can be found and pressed.
    _toast: function (msg, action) {
      var el = this._toastEl;
      if (!el) {
        el = document.createElement('div');
        el.className = 'toast';
        el.innerHTML = '<span></span><button type="button" hidden></button>' +
          '<button type="button" class="tx" aria-label="Dismiss" title="Dismiss" hidden><i class="fa-solid fa-xmark" aria-hidden="true"></i></button>';
        this.calEl.appendChild(el);
        this._toastEl = el;
        el.addEventListener('click', function (e) {
          var b = e.target.closest('button');
          if (!b) return;
          var run = b.classList.contains('tx') ? null : el._run;
          el._run = null;
          el.classList.remove('on');
          if (run) run();
        });
      }
      var btn = el.querySelector('button');
      el.querySelector('.tx').hidden = !(action && action.sticky);
      el.querySelector('span').textContent = msg;
      btn.hidden = !action;
      btn.textContent = action ? action.label : '';
      el._run = action ? action.run : null;
      // Pinned to the window (see .cal-v5 .toast), it is centred on the card.
      var r = this.calEl.getBoundingClientRect();
      el.style.setProperty('--toastX', Math.round(r.left + r.width / 2) + 'px');
      el.style.setProperty('--toastW', Math.max(0, Math.round(r.width - 32)) + 'px');
      // On a phone it sits at the top of the screen, below the app's top bar
      // while that bar shows: the card is its own layer, under the bar's.
      var bar = document.getElementById('app-topbar');
      var barB = bar ? bar.getBoundingClientRect().bottom : 0;
      el.style.setProperty('--toastTop', Math.round(Math.max(0, barB) + 12) + 'px');
      // An editor's calendar has the deck along its bottom (and its drawer
      // above it while editing); the toast rises 12px clear of whatever of
      // them is on screen. The drawer is measured by its height, not its
      // box, since it slides in.
      var deck = this.calEl.querySelector('.deck');
      if (deck && deck.getClientRects().length) {
        var top = deck.getBoundingClientRect().top;
        var dr = deck.classList.contains('up') && deck.querySelector('.dkdrawer');
        if (dr) top -= dr.offsetHeight;
        el.style.setProperty('--toastB', Math.round(Math.max(0, innerHeight - top) + 12) + 'px');
      } else {
        el.style.removeProperty('--toastB');
      }
      // The live region already reads the message; with an action only the
      // button is exposed, so nothing is heard twice.
      if (action) el.removeAttribute('aria-hidden'); else el.setAttribute('aria-hidden', 'true');
      el.querySelector('span').setAttribute('aria-hidden', 'true');
      el.classList.add('on');
      clearTimeout(this._toastTimer);
      if (!(action && action.sticky)) this._toastTimer = setTimeout(function () { el.classList.remove('on'); el._run = null; }, action ? 8000 : 3200);
    },

    // --------------------------------------------------------------
    // Data access
    // --------------------------------------------------------------
    monthKey: function (y, m) { return y + '_' + m; },

    eventsFor: function (y, m) { return this.eventsByMonth[this.monthKey(y, m)] || []; },

    // fetchMonth loads (and caches) a month's events. Returns a Promise.
    fetchMonth: function (y, m) {
      var self = this, key = this.monthKey(y, m);
      if (this.eventsByMonth[key]) return Promise.resolve(this.eventsByMonth[key]);
      var gen = this._audGen;
      return Chronicle.apiFetch(this._aud(this.apiBase + '/events?year=' + y + '&month=' + m))
        .then(function (resp) { return resp.ok ? resp.json() : []; })
        .then(function (list) {
          if (!Array.isArray(list)) list = [];
          if (gen === self._audGen) self.eventsByMonth[key] = list;
          return list;
        })
        .catch(function () { return []; });
    },

    // fetchRolls loads a month's event roll results, by event id. They are
    // kept with the events list they were read beside, so a refetch of the
    // month's events (after a save) refetches them too. The server leaves
    // out what this viewer may not see: a player gets only told nights that
    // have arrived. Returns a Promise.
    fetchRolls: function (y, m) {
      var self = this, key = this.monthKey(y, m), evs = this.eventsByMonth[key], have = this.rollsByMonth[key];
      if (have && have.events === evs) return Promise.resolve(have.byEvent);
      var gen = this._audGen;
      return Chronicle.apiFetch(this._aud(this.apiBase + '/rolls?year=' + y + '&month=' + m))
        .then(function (resp) { return resp.ok ? resp.json() : {}; })
        .then(function (byEvent) {
          if (!byEvent || typeof byEvent !== 'object') byEvent = {};
          if (gen === self._audGen) self.rollsByMonth[key] = { events: self.eventsByMonth[key], byEvent: byEvent };
          return byEvent;
        })
        .catch(function () { return {}; });
    },

    // rollOn returns an event's roll result on one night, or null.
    rollOn: function (eventId, y, m, d) {
      var have = this.rollsByMonth[this.monthKey(y, m)], list = have && have.byEvent[eventId];
      if (!list) return null;
      for (var i = 0; i < list.length; i++) if (list[i].day === d && list[i].month === m && list[i].year === y) return list[i];
      return null;
    },

    // _rollArrived says the night is today or past, when told players have
    // actually seen it.
    _rollArrived: function (r) {
      var cal = this.cal;
      return CalDate.dayIndex(cal, r.year, r.month, r.day) <= CalDate.dayIndex(cal, cal.current_year, cal.current_month, cal.current_day);
    },

    _rollIsToday: function (r) {
      var cal = this.cal;
      return r.year === cal.current_year && r.month === cal.current_month && r.day === cal.current_day;
    },

    // _rollLineHTML is a night's result under its event: the Director sees
    // the total and result with the amber edge (only they see it), a player
    // the result they were told.
    _rollLineHTML: function (r) {
      if (!r) return '';
      if (this.canAuthorDmOnly) {
        return '<div class="evroll dm"><i class="fa-solid fa-dice-d20" aria-hidden="true"></i>' +
          (r.total != null ? '<b>' + esc(String(r.total)) + '</b> · ' : '') + esc(r.result || 'Rolled') +
          (r.told ? '<span class="told">' + (this._rollArrived(r) ? 'Players told' : 'Players told on the night') + '</span>' : '') + '</div>';
      }
      return '<div class="evroll"><b>' + esc(r.result || '') + '</b>' + (r.players && r.players !== r.result ? ' ' + esc(r.players) : '') + '</div>';
    },

    // _rollFactsHTML is the night's result on the event's full card.
    _rollFactsHTML: function (r) {
      if (!r) return '';
      if (!this.canAuthorDmOnly) {
        return '<div class="evrollc"><div class="lb">' + (this._rollIsToday(r) ? 'Tonight' : 'That night') + '</div><p><b>' + esc(r.result || '') + '.</b> ' + (r.players && r.players !== r.result ? esc(r.players) : '') + '</p></div>';
      }
      var faces = r.faces && r.faces.length ? ' (' + r.faces.join(' + ') + ')' : '';
      return '<div class="evrollc dm" data-dm-only><div class="lb"><i class="fa-solid fa-eye-slash" aria-hidden="true"></i> Only you see this roll</div>' +
        '<p><b>' + esc(r.result || 'Rolled') + '</b>' + (r.total != null ? ' · ' + esc(String(r.total)) + esc(faces) : '') + (r.locked ? ' · <i class="fa-solid fa-lock" aria-label="Locked"></i>' : '') + '</p>' +
        (r.director ? '<p>' + esc(r.director) + '</p>' : '') +
        '<p class="pl">' + (r.told ? (this._rollArrived(r) ? 'Players are told: ' : 'Players are told on the night: ') + esc(r.players || r.result || '') : 'Players aren’t told anything.') + '</p></div>';
    },

    // fetchWeatherYear loads (and caches) a year's day weather. The server
    // already leaves out days a viewer may not see yet. Returns a Promise.
    fetchWeatherYear: function (y) {
      var self = this;
      if (this.weatherByYear[y]) return Promise.resolve(this.weatherByYear[y]);
      var gen = this._audGen;
      return Chronicle.apiFetch(this._aud(this.apiBase + '/weather/days?year=' + y))
        .then(function (resp) { return resp.ok ? resp.json() : []; })
        .then(function (list) {
          var byDay = {};
          (Array.isArray(list) ? list : []).forEach(function (w) { byDay[w.month + '_' + w.day] = w; });
          if (gen === self._audGen) self.weatherByYear[y] = byDay;
          return byDay;
        })
        .catch(function () { return {}; });
    },

    // fetchPlaceWeather loads (and caches) the Director's weather by place
    // for a year: the places with a climate of their own, the party's marks
    // and each place's readings. Players never ask: their day weather is
    // already the party's. Returns a Promise.
    fetchPlaceWeather: function (y) {
      var self = this;
      if (!this.canAuthorDmOnly || !this.apiBase) return Promise.resolve(null);
      if (this.placeWxByYear[y]) return Promise.resolve(this.placeWxByYear[y]);
      var gen = this._audGen;
      return Chronicle.apiFetch(this.apiBase + '/weather/places?year=' + y)
        .then(function (resp) { return resp.ok ? resp.json() : null; })
        .then(function (pw) {
          if (!pw) return null;
          pw.byDay = {};
          Object.keys(pw.days || {}).forEach(function (id) {
            var by = pw.byDay[id] = {};
            (pw.days[id] || []).forEach(function (w) { by[w.month + '_' + w.day] = w; });
          });
          if (gen === self._audGen) self.placeWxByYear[y] = pw;
          return pw;
        })
        .catch(function () { return null; });
    },

    // refreshPlaceWeather drops every cached year (a party mark reaches
    // forward across years) and reloads the one on screen.
    refreshPlaceWeather: function () {
      this.placeWxByYear = {};
      var self = this;
      return this.fetchPlaceWeather(this.view.y).then(function () { self.refreshWing(); });
    },

    // The rows of the day's "Weather by place", empty when no place has a
    // climate of its own or this viewer is not the Director.
    placeRowsOn: function (y, m, d) {
      if (!this.canAuthorDmOnly) return [];
      return placeRowsFor(this.placeWxByYear[y], this.weatherOnDay(y, m, d), y, m, d);
    },

    // The day's weather reading, or null. Today falls back to the calendar's
    // single current reading, which predates per-day weather.
    // fetchForecast loads the player forecast once (again when force). An
    // empty list means the forecast is off.
    fetchForecast: function (force) {
      var self = this;
      if (this._forecastP && !force) return this._forecastP;
      this._forecastP = Chronicle.apiFetch(this._aud(this.apiBase + '/weather/forecast'))
        .then(function (resp) { return resp.ok ? resp.json() : []; })
        .then(function (list) {
          var by = {};
          (Array.isArray(list) ? list : []).forEach(function (e) { by[e.year + '_' + e.month + '_' + e.day] = e; });
          self.forecastByDay = by;
          return by;
        })
        .catch(function () { self.forecastByDay = {}; return {}; });
      return this._forecastP;
    },

    // The forecast entry for a day, or null.
    forecastOn: function (y, m, d) {
      return (this.forecastByDay && this.forecastByDay[y + '_' + m + '_' + d]) || null;
    },

    // What a player sees on a future day with no visible reading: the
    // forecast entry. The Director never gets this mark (real weather shows).
    forecastMarkOn: function (y, m, d, future) {
      if (this.canAuthorDmOnly || !future || this.weatherOnDay(y, m, d)) return '';
      return forecastMarkHTML(this.forecastOn(y, m, d));
    },

    weatherOnDay: function (y, m, d) {
      var byDay = this.weatherByYear[y], w = byDay && byDay[m + '_' + d];
      if (w) return w;
      var cal = this.cal;
      return y === cal.current_year && m === cal.current_month && d === cal.current_day && cal.weather ? cal.weather : null;
    },

    // --------------------------------------------------------------
    // Game nights: a real-world calendar shows the campaign's game nights
    // (the sessions plugin's), and members answer Going / Maybe / Can't
    // right here, in the day's card and on the night's own page. Silence
    // shows as "no answer yet", never as a no. Each night of a repeating
    // game night keeps its own answers.
    // --------------------------------------------------------------
    nightsFor: function (y, m) { return this.nightsByMonth[this.monthKey(y, m)] || []; },

    // _realIso is the real date (YYYY-MM-DD) a calendar day falls on: the
    // day itself on a real-world calendar, the anchor's count on an anchored
    // world calendar, '' when the calendar has no real dates.
    _realIso: function (y, m, d) {
      if (CalDate.usesRealTime(this.cal)) return y + '-' + pad2(m) + '-' + pad2(d);
      if (!this._anchor) return '';
      try {
        var iso = new Date(this._anchor.ms + (CalDate.absoluteDay(this.cal, y, m, d) - this._anchor.abs) * 86400000).toISOString().slice(0, 10);
        return /^\d{4}-\d{2}-\d{2}$/.test(iso) ? iso : '';
      } catch (e) { return ''; }
    },

    // fetchNights loads (and caches) a month's game nights. o.fresh skips
    // the cache, after an answer is saved. A world month longer than one
    // read allows is read in pieces. Returns a Promise.
    fetchNights: function (y, m, o) {
      var self = this, key = this.monthKey(y, m);
      if (!this.showNights) return Promise.resolve([]);
      if (this.nightsByMonth[key] && !(o && o.fresh)) return Promise.resolve(this.nightsByMonth[key]);
      // A fresh read follows a saved answer, which may settle something
      // the "waiting on you" button counts.
      if (o && o.fresh) this.loadWaiting();
      var last = CalDate.monthDays(this.cal, m - 1, y), reads = [];
      for (var start = 1; start <= last; start += 60) {
        var from = this._realIso(y, m, start), to = this._realIso(y, m, Math.min(last, start + 59));
        if (!from || !to) continue;
        reads.push(Chronicle.apiFetch('/campaigns/' + encodeURIComponent(this.campaignId) + '/sessions/nights?from=' + from + '&to=' + to)
          .then(function (resp) { return resp.ok ? resp.json() : []; })
          .then(function (list) { return Array.isArray(list) ? list : []; }));
      }
      return Promise.all(reads)
        .then(function (parts) {
          var list = [].concat.apply([], parts);
          self.nightsByMonth[key] = list;
          return list;
        })
        .catch(function () { return self.nightsByMonth[key] || []; });
    },

    nightsOnDay: function (y, m, d) {
      if (!this.showNights) return [];
      var iso = this._realIso(y, m, d);
      return iso ? this.nightsFor(y, m).filter(function (n) { return n.date === iso; }) : [];
    },

    // A game-night link (the RSVP card, the dashboard's list) lands here
    // with ?night=<session>&date=<day> and opens that night's day with its
    // box picked out. Without a night and day the calendar opens as usual,
    // on this month with no day open. Only a real-world calendar is linked
    // to, so the date is the grid's own.
    _linkTarget: function () {
      if (!this.showNights || !CalDate.usesRealTime(this.cal)) return null;
      var q;
      try { q = new URLSearchParams(window.location.search); } catch (e) { return null; }
      var night = q.get('night'), date = q.get('date') || '', poll = q.get('poll');
      if (poll) return { poll: poll, date: /^\d{4}-\d{2}-\d{2}$/.test(date) ? date : '' };
      return night && /^\d{4}-\d{2}-\d{2}$/.test(date) ? { sessionId: night, date: date } : null;
    },

    _openFromLink: function () {
      var self = this, t = this._linkTarget();
      if (!t) { this._openEventLink(); return; }
      if (t.poll) { this._openPollLink(t).catch(function () { /* the calendar still shows; only the jump is lost */ }); return; }
      this._openNight(t);
    },

    // A page's time line links here with ?event=<id>&date=<year>-<month>-<day>
    // (any calendar, fantasy months included): it opens that day's card on
    // the event, the way an era panel's event does.
    _openEventLink: function () {
      var q;
      try { q = new URLSearchParams(window.location.search); } catch (e) { return; }
      var id = q.get('event'), m = /^(-?\d+)-(\d{1,2})-(\d{1,2})$/.exec(q.get('date') || '');
      if (!id || !m) return;
      var self = this, y = +m[1], mo = +m[2], d = +m[3];
      if (mo < 1 || mo > (this.cal.months || []).length) return;
      this.view = { y: y, m: mo };
      this.renderMonth();
      this.fetchMonth(y, mo).then(function () {
        if (self.view.y !== y || self.view.m !== mo) return;
        self.openWing(dayKey(y, mo, d), id);
      });
    },

    // _openNight moves to a night's month and opens its day with the night
    // picked out. n needs sessionId and date (YYYY-MM-DD). Returns a Promise.
    _openNight: function (n) {
      var self = this, p = n.date.split('-'), y = +p[0], m = +p[1], d = +p[2];
      if (self.view.y !== y || self.view.m !== m) { self.view = { y: y, m: m }; self.renderMonth(); }
      return self.fetchNights(y, m).then(function () {
        self._paintMonth();
        self.openWing(dayKey(y, m, d), 'gn:' + n.sessionId + ':' + n.date);
      }).catch(function () { /* the calendar still shows; only the jump is lost */ });
    },

    // "Waiting on you": what this member owes the table (unanswered or moved
    // nights, open date polls, the confirm-your-times ask), read from the
    // same list the dashboard's Coming up card shows. The button appears
    // only while something is waiting.
    loadWaiting: function () {
      var self = this;
      if (!$('#cal5-waitbtn', this.el)) return;
      Chronicle.apiFetch('/campaigns/' + encodeURIComponent(this.campaignId) + '/coming-up/waiting')
        .then(function (resp) { return resp.ok ? resp.json() : []; })
        .then(function (list) { self.waiting = Array.isArray(list) ? list : []; self.renderWaiting(); })
        .catch(function () { /* the button simply stays as it was */ });
    },

    renderWaiting: function () {
      var btn = $('#cal5-waitbtn', this.el), pop = $('#cal5-waitpop', this.el);
      if (!btn || !pop) return;
      var list = this.waiting || [], n = list.length;
      btn.hidden = n === 0;
      $('.wcount', btn).textContent = String(n);
      btn.setAttribute('aria-label', n + ' waiting on you');
      if (n === 0) { this.closeWaiting(); pop.innerHTML = ''; return; }
      pop.innerHTML = '<ul class="wlist">' + list.map(function (w) {
        var tile = '<span class="wtile" aria-hidden="true"><small>' + esc(w.tileTop || '') + '</small>' +
          (w.tileIcon ? '<i class="' + esc(w.tileIcon) + '"></i>' : '<b>' + esc(w.tileBig || '') + '</b>') + '</span>';
        var body = tile + '<span class="wmain"><span class="wt">' + esc(w.title) + '</span><span class="ws">' + esc(w.sub) + '</span></span>' +
          '<span class="wact">' + esc(w.action || 'Open') + '</span>';
        // A night or a date poll opens here, on its day; anything else is
        // its own page.
        var poll = /\/proposals\/([^/?#]+)$/.exec(w.href || '');
        return '<li>' + (w.sessionId && /^\d{4}-\d{2}-\d{2}$/.test(w.date || '')
          ? '<button type="button" class="wrow" data-wait-night="' + esc(w.sessionId) + '" data-wait-date="' + esc(w.date) + '">' + body + '</button>'
          : poll ? '<a class="wrow" href="' + esc(w.href) + '" data-wait-poll="' + esc(decodeURIComponent(poll[1])) + '">' + body + '</a>'
          : '<a class="wrow" href="' + esc(w.href) + '">' + body + '</a>') + '</li>';
      }).join('') + '</ul>';
    },

    waitOpen: function () {
      var pop = $('#cal5-waitpop', this.el);
      return !!pop && !pop.hidden;
    },

    // The panel hangs from the right edge of the header's buttons, which on a
    // phone sit well inside the screen, so a full-width panel would start left
    // of it. Shift it sideways just enough to sit 12px inside both edges.
    _fitPop: function (pop) {
      if (!pop || !pop.style) return;
      var host = pop.offsetParent;
      pop.style.right = '';
      if (!host) return;
      var edge = host.getBoundingClientRect().right, w = pop.offsetWidth, vw = window.innerWidth, gap = 12, dx = 0;
      if (edge - w < gap) dx = gap - (edge - w);
      else if (edge > vw - gap) dx = (vw - gap) - edge;
      if (dx) pop.style.right = (-dx) + 'px';
    },

    openWaiting: function () {
      var btn = $('#cal5-waitbtn', this.el), pop = $('#cal5-waitpop', this.el);
      if (!btn || !pop || btn.hidden) return;
      this.closeGnList();
      pop.hidden = false;
      this._fitPop(pop);
      btn.setAttribute('aria-expanded', 'true');
      var first = $('.wrow', pop);
      if (first) first.focus();
    },

    closeWaiting: function (o) {
      var btn = $('#cal5-waitbtn', this.el), pop = $('#cal5-waitpop', this.el);
      if (!pop || pop.hidden) return;
      pop.hidden = true;
      if (btn) {
        btn.setAttribute('aria-expanded', 'false');
        if (o && o.refocus) btn.focus();
      }
    },

    // The header's "Game nights": the nights coming up, from today through
    // the next two months, and the last one played, each opening its day.
    // Game nights have no page of their own, so the panel also holds every
    // night ("All game nights") and the member's own calendar link ("Add to
    // your calendar", only while the owner's feed switch is on).
    gnListOpen: function () {
      var pop = $('#cal5-gnpop', this.el);
      return !!pop && !pop.hidden;
    },

    openGnList: function () {
      var self = this, btn = $('#cal5-gnbtn', this.el), pop = $('#cal5-gnpop', this.el);
      if (!btn || !pop) return;
      this.closeWaiting();
      pop.innerHTML = '<p class="gnempty">Loading game nights…</p>';
      pop.hidden = false;
      this._fitPop(pop);
      btn.setAttribute('aria-expanded', 'true');
      var y = this.cal.current_year, m = this.cal.current_month, months = [];
      for (var i = 0; i < 3; i++) {
        months.push({ y: y, m: m });
        if (++m > 12) { m = 1; y++; }
      }
      if (!this._gnFeedPromise) {
        this._gnFeedPromise = Chronicle.apiFetch('/campaigns/' + encodeURIComponent(this.campaignId) + '/sessions/feed-settings')
          .then(function (r) { return r.ok ? r.json() : {}; })
          .then(function (b) { return !!(b && b.enabled); }, function () { return false; });
      }
      Promise.all([Promise.all(months.map(function (o) { return self.fetchNights(o.y, o.m); })), this._gnFeedPromise, this._gnLoadCands()]).then(function (got) {
        if (pop.hidden) return;
        self._gnFeedOn = got[1];
        self._gnCands = got[2];
        self._gnNext = [].concat.apply([], got[0]);
        pop.innerHTML = self._gnListHTML(self._gnNext);
        var first = $('.wrow', pop);
        if (first) first.focus();
      }).catch(function () { pop.innerHTML = '<p class="gnempty">Could not load the game nights. Try again.</p>'; });
    },

    closeGnList: function (o) {
      var btn = $('#cal5-gnbtn', this.el), pop = $('#cal5-gnpop', this.el);
      if (!pop || pop.hidden) return;
      pop.hidden = true;
      if (btn) {
        btn.setAttribute('aria-expanded', 'false');
        if (o && o.refocus) btn.focus();
      }
    },

    _gnListHTML: function (all) {
      var self = this, seen = {};
      all = all.filter(function (n) { var k = self._gnId(n); if (seen[k]) return false; seen[k] = true; return true; });
      all.sort(function (a, b) { return a.date < b.date ? -1 : a.date > b.date ? 1 : 0; });
      var next = all.filter(function (n) { return !n.past; }).slice(0, 8), played = all.filter(function (n) { return n.past; }).pop();
      var row = function (n) {
        var dt = new Date(n.date + 'T12:00:00Z'), time = self._gnTime(n);
        var mon = isNaN(dt) ? '' : dt.toLocaleDateString('en-US', { month: 'short', timeZone: 'UTC' });
        var sub = [realDateWords(n.date).replace(/ \w+ \d+$/, ''), time].filter(Boolean).join(' · ');
        var ans = n.past ? 'Played' : n.mine ? self._gnAnswerWord(n.mine) : '';
        var k = n.mine && !n.past && !n.mine.carried ? ({ yes: 'y', maybe: 'm', no: 'n' }[n.mine.answer] || 'q') : '';
        return '<li><button type="button" class="wrow" data-gn-go="' + esc(n.sessionId) + '" data-gn-date="' + esc(n.date) + '">' +
          '<span class="wtile" aria-hidden="true"><small>' + esc(mon) + '</small><b>' + esc(String(+n.date.slice(8))) + '</b></span>' +
          '<span class="wmain"><span class="wt">' + esc(n.name) + '</span><span class="ws">' + esc(sub) + '</span></span>' +
          (ans ? '<span class="gnans' + (k ? ' ' + k : '') + '">' + esc(ans) + '</span>' : '') + '</button></li>';
      };
      var h = this._gnStripHTML();
      h += '<div class="gnhead">Coming up</div>';
      h += next.length ? '<ul class="wlist">' + next.map(row).join('') + '</ul>'
        : '<p class="gnempty">' + (this.role >= 2 ? 'Nothing planned yet. Open a day to plan a game night.' : 'Nothing planned yet.') + '</p>';
      if (played) h += '<div class="gnhead">Last played</div><ul class="wlist">' + row(played) + '</ul>';
      return h + this._gnFootHTML(false);
    },

    // The strip at the top of the panel: Session-kind calendar events that
    // have no game night, for whoever may make one. It is quiet words, not
    // buttons, and nothing is made until one is pressed. "Not this one" is
    // kept on the server per campaign (the list already leaves those out), so
    // it holds for everyone and on every device. At most three show at once so
    // the strip never pushes the nights away.
    //
    // _gnSkip swaps the row for a quiet "Hidden for everyone. Undo" line in the
    // panel, where the press happened: a toast sits in the calendar card, outside
    // the panel, so pressing it closes the panel and can be off-screen. The line
    // folds away after three seconds. A refused press brings the row back and
    // says so. Resolves true when stored.
    _gnSkip: function (id) {
      var self = this, row = (this._gnCands || []).filter(function (r) { return r.eventId === id; })[0];
      if (!row) return Promise.resolve(false);
      row._hid = true;
      // A refused Undo from an earlier hide must not colour this new line.
      row._err = false;
      this._gnRepaint('[data-gn-undo="' + id + '"]');
      // Kept so Undo can wait for the PUT: the two requests must reach the
      // server in order or the event stays hidden while the row shows.
      return row._put = Chronicle.apiFetch(this._gnDismissUrl(id), { method: 'PUT' })
        .then(function (r) { if (!r.ok) throw new Error('dismiss ' + r.status); return true; })
        .then(function () {
          self._announce('Hidden for everyone. Undo is available for a few seconds.');
          // Undo already pressed: the line must not fold under the DELETE.
          if (!row._undoing) self._gnUndoTimer(row, 3000);
          return true;
        }, function () {
          row._hid = false;
          self._gnRepaint('[data-gn-skip="' + id + '"]');
          self.say('Could not hide that one. Try again.');
          return false;
        });
    },
    _gnDismissUrl: function (id) {
      return '/campaigns/' + encodeURIComponent(this.campaignId) + '/sessions/event-dismissals/' + encodeURIComponent(id);
    },
    // Repaints the open panel and puts focus on the first match of focusSel,
    // else on the next strip link or row, so focus never lands on a removed node.
    _gnRepaint: function (focusSel) {
      var pop = $('#cal5-gnpop', this.el);
      if (!pop || pop.hidden) return;
      pop.innerHTML = this._gnListHTML(this._gnNext || []);
      var f = (focusSel && $(focusSel, pop)) || $('.gnstrip .lnk', pop) || $('.wrow', pop);
      if (f) f.focus();
    },
    _gnUndoTimer: function (row, ms) {
      var self = this;
      clearTimeout(row._t);
      row._t = setTimeout(function () { self._gnFold(row); }, ms);
    },
    // The line leaves the way a removed row does: it folds to nothing under Full
    // motion, only fades under Calm or reduced motion, and goes at once when
    // motion is Off. Focus moves on only if it was inside the line.
    _gnFold: function (row) {
      var self = this, pop = $('#cal5-gnpop', this.el);
      if (!row._hid) return;
      var el = pop && !pop.hidden ? $('[data-gn-undo-row="' + row.eventId + '"]', pop) : null;
      var done = function () {
        if (!row._hid) return;
        var held = el && el.contains(document.activeElement);
        self._gnCands = (self._gnCands || []).filter(function (r) { return r !== row; });
        if (pop && !pop.hidden) {
          pop.innerHTML = self._gnListHTML(self._gnNext || []);
          var f = held && ($('.gnstrip .lnk', pop) || $('.wrow', pop));
          if (f) f.focus();
        }
      };
      var mode = document.documentElement.getAttribute('data-motion');
      var calm = mode === 'calm' || (window.matchMedia && matchMedia('(prefers-reduced-motion: reduce)').matches);
      if (!el || mode === 'off') return done();
      if (!calm) el.style.height = el.offsetHeight + 'px';
      void el.offsetHeight;
      el.classList.add(calm ? 'gn-fade' : 'gn-fold');
      setTimeout(done, 170);
    },
    _gnUnskip: function (id) {
      var self = this, row = (this._gnCands || []).filter(function (r) { return r.eventId === id; })[0];
      if (!row) return;
      if (row._undoing) return;
      row._undoing = true;
      clearTimeout(row._t);
      // Wait for the hide to settle first. If it failed, the row is already
      // back and there is nothing to undo, so no DELETE is sent.
      var settled = (row._put || Promise.resolve(true)).then(function (ok) { return ok !== false; }, function () { return false; });
      settled.then(function (stored) {
        if (!stored) { row._undoing = false; return; }
        return Chronicle.apiFetch(self._gnDismissUrl(id), { method: 'DELETE' })
          .then(function (r) { if (!r.ok) throw new Error('restore ' + r.status); })
          .then(function () {
            row._undoing = false;
            row._err = false;
            row._hid = false;
            self._gnRepaint('[data-gn-make="' + id + '"]');
            self._announce('Back on the list.');
          })
          .catch(function () {
            // Still hidden on the server: say so in the line and keep Undo for another try.
            row._undoing = false;
            row._err = true;
            self._gnRepaint('[data-gn-undo="' + id + '"]');
            self._announce('That couldn’t be undone. Try again.');
            self._gnUndoTimer(row, 6000);
          });
      });
    },
    _gnLoadCands: function () {
      if (this.role < 2) return Promise.resolve([]);
      return Chronicle.apiFetch('/campaigns/' + encodeURIComponent(this.campaignId) + '/sessions/event-candidates')
        .then(function (r) { return r.ok ? r.json() : []; })
        .then(function (rows) { return Array.isArray(rows) ? rows : []; }, function () { return []; });
    },
    _gnStripHTML: function () {
      var rows = this._gnCands || [];
      if (!rows.length) return '';
      var h = rows.slice(0, 3).map(function (r) {
        var sub = [r.when, r.page].filter(Boolean).join(' · ');
        if (r._hid) {
          return '<div class="gnstrip gnstrip-undo" data-gn-undo-row="' + esc(r.eventId) + '"><p class="gnstrip-t">' +
            (r._err ? 'Could not undo that. ' : 'Hidden for everyone. ') +
            '<button type="button" class="lnk" data-gn-undo="' + esc(r.eventId) + '">Undo</button></p></div>';
        }
        return '<div class="gnstrip" role="group" aria-label="' + esc(r.name) + ' has no game night">' +
          '<p class="gnstrip-t"><b>' + esc(r.name) + '</b> is on your calendar with no game night.</p>' +
          (sub ? '<p class="gnstrip-s">' + esc(sub) + '</p>' : '') +
          '<p class="gnstrip-q"><button type="button" class="lnk" data-gn-make="' + esc(r.eventId) + '">Make a game night</button>' +
          '<button type="button" class="lnk" data-gn-skip="' + esc(r.eventId) + '">Not this one</button></p></div>';
      }).join('');
      if (rows.length > 3) {
        var more = rows.length - 3;
        h += '<p class="gnstrip-s gnstrip-more">' + more + (more === 1 ? ' more Session event has' : ' more Session events have') + ' no game night.</p>';
      }
      return h;
    },
    _gnMake: function (btn) {
      var self = this, id = btn.getAttribute('data-gn-make'), pop = $('#cal5-gnpop', this.el);
      var row = (this._gnCands || []).filter(function (r) { return r.eventId === id; })[0];
      btn.disabled = true;
      Chronicle.apiFetch('/campaigns/' + encodeURIComponent(this.campaignId) + '/sessions/from-event', { method: 'POST', body: { eventId: id } })
        .then(function (r) {
          return r.json().catch(function () { return {}; }).then(function (b) { return { ok: r.ok, status: r.status, body: b }; });
        })
        .then(function (res) {
          if (!res.ok && res.status !== 409) throw new Error((res.body && (res.body.message || res.body.error)) || 'Could not make the game night. Try again.');
          // A 409 means a night for it appeared meanwhile: the strip drops it either way.
          self._gnCands = (self._gnCands || []).filter(function (r) { return r.eventId !== id; });
          // Re-read the nights so the open panel lists the new one now, not after a reload.
          return self._gnReloadNights().then(function () {
            if (!pop.hidden) { pop.innerHTML = self._gnListHTML(self._gnNext || []); var first = $('.gnstrip .lnk', pop) || $('.wrow', pop); if (first) first.focus(); }
            return res;
          });
        })
        .then(function (res) {
          self.say(res.ok
            ? 'Made a game night for ' + (row ? row.name : 'the event') + '.' +
              // Only a story calendar's night lacks a real date; the server says which.
              (res.body && res.body.scheduledDate ? '' : ' It has no real date yet: open it under All game nights to set one.')
            : (row ? row.name : 'That event') + ' already has a game night.');
        })
        .catch(function (err) { btn.disabled = false; self.say(err && err.message ? err.message : 'Could not make the game night. Try again.'); });
    },

    // Fresh read of the three months the panel lists; a failed read keeps the
    // nights already shown rather than blanking the panel.
    _gnReloadNights: function () {
      var self = this, y = this.cal.current_year, m = this.cal.current_month, reads = [];
      for (var i = 0; i < 3; i++) {
        reads.push(this.fetchNights(y, m, { fresh: true }));
        if (++m > 12) { m = 1; y++; }
      }
      return Promise.all(reads).then(function (got) { self._gnNext = [].concat.apply([], got); }, function () {});
    },

    // The panel's foot: "Add to your calendar" and the switch between the
    // nights coming up and all of them.
    _gnFootHTML: function (all) {
      return '<div class="gnfoot">' +
        (this._gnFeedOn ? '<button type="button" class="lnk" data-gn-feed aria-expanded="false" aria-controls="cal5-gnfeed"><i class="fa-regular fa-calendar-plus" aria-hidden="true"></i> Add to your calendar</button>' : '') +
        (all ? '<button type="button" class="lnk" data-gn-next>Coming up</button>' : '<button type="button" class="lnk" data-gn-all>All game nights</button>') +
        '</div>' + (this._gnFeedOn ? this._gnFeedHTML() : '');
    },

    // Every night and series, as the server groups them: Upcoming, Played,
    // Completed, Cancelled. Planned nights open on their day; the rest are
    // not on the grid, so they open their own page.
    showAllNights: function () {
      var self = this, pop = $('#cal5-gnpop', this.el);
      if (!pop || pop.hidden) return;
      pop.innerHTML = '<p class="gnempty">Loading game nights…</p>';
      Chronicle.apiFetch('/campaigns/' + encodeURIComponent(this.campaignId) + '/sessions/all')
        .then(function (r) { if (!r.ok) throw new Error('all ' + r.status); return r.json(); })
        .then(function (groups) {
          if (pop.hidden) return;
          pop.innerHTML = self._gnAllHTML(Array.isArray(groups) ? groups : []);
          var first = $('.wrow', pop);
          if (first) first.focus();
        })
        .catch(function () { if (!pop.hidden) pop.innerHTML = '<p class="gnempty">Could not load the game nights. Try again.</p>' + self._gnFootHTML(true); });
    },

    _gnAllHTML: function (groups) {
      var self = this, word = { played: 'Played', completed: 'Completed', cancelled: 'Cancelled' };
      var row = function (n, key) {
        // A series shows its next night, not the day it started.
        var day = n.date || n.day, dt = day ? new Date(day + 'T12:00:00Z') : null;
        var mon = !dt || isNaN(dt) ? '' : dt.toLocaleDateString('en-US', { month: 'short', timeZone: 'UTC' });
        var sub = (n.repeat && n.date ? ['Next ' + realDateWords(n.date), n.repeat] : [n.when]).filter(Boolean).join(' · ');
        // A night with only an in-world day has no real date to put on the tile:
        // the server words it ("No real date yet · 14 Hammer, 1492") and the tile
        // shows a calendar rather than a dash.
        var tile = n.noRealDate || !day
          ? '<i class="fa-regular fa-calendar"></i>'
          : '<small>' + esc(mon) + '</small><b>' + esc(String(+day.slice(8))) + '</b>';
        var inner = '<span class="wtile" aria-hidden="true">' + tile + '</span>' +
          '<span class="wmain"><span class="wt">' + esc(n.name) + '</span><span class="ws">' + esc(sub) + '</span></span>' +
          (word[key] ? '<span class="gnans">' + esc(word[key]) + '</span>' : '');
        return '<li>' + (n.date
          ? '<button type="button" class="wrow" data-gn-go="' + esc(n.sessionId) + '" data-gn-date="' + esc(n.date) + '">' + inner + '</button>'
          : '<a class="wrow" href="' + esc(n.href || '#') + '">' + inner + '</a>') + '</li>';
      };
      var h = '';
      groups.forEach(function (g) {
        if (!g || !Array.isArray(g.nights) || !g.nights.length) return;
        h += '<div class="gnhead">' + esc(g.label) + '</div><ul class="wlist">' + g.nights.map(function (n) { return row(n, g.key); }).join('') + '</ul>';
      });
      if (!h) h = '<p class="gnempty">' + (self.role >= 2 ? 'No game nights yet. Open a day to plan one.' : 'No game nights yet.') + '</p>';
      return h + this._gnFootHTML(true);
    },

    // The member's private calendar link, made the first time it is shown,
    // with Copy and Replace link behind an inline confirm.
    _gnFeedHTML: function () {
      return '<div class="gnfeed" id="cal5-gnfeed" role="region" aria-label="Your game nights in your calendar" hidden>' +
        '<p>Add this link to your phone or computer calendar. New nights appear on their own, and a moved or cancelled night updates too.</p>' +
        '<div class="gnlinkrow"><input type="text" readonly data-gn-feed-url aria-label="Your private calendar link"' + (this._gnFeedLink ? ' value="' + esc(this._gnFeedLink) + '"' : '') + '>' +
        '<button type="button" class="btn sm" data-gn-copy>Copy</button></div>' +
        '<p class="gnfine"><i class="fa-solid fa-lock" aria-hidden="true"></i> Only you have this link. Anyone with it can see this campaign’s game night dates. <button type="button" class="lnk" data-gn-replace>Replace link</button></p>' +
        '<div class="gnconfirm" data-gn-confirm hidden><p>Replacing stops the old link at once, so any calendar using it stops updating until you add the new one.</p>' +
        '<button type="button" class="btn sm" data-gn-replace-yes>Replace it</button> <button type="button" class="lnk" data-gn-replace-no>Keep this link</button></div></div>';
    },

    toggleGnFeed: function (btn) {
      var pop = $('#cal5-gnpop', this.el), box = $('#cal5-gnfeed', pop);
      if (!box) return;
      var on = box.hidden;
      box.hidden = !on;
      btn.setAttribute('aria-expanded', String(on));
      if (!on) { $('[data-gn-confirm]', box).hidden = true; return; }
      if (!this._gnFeedLink) this._loadGnFeed(box, false);
    },

    _loadGnFeed: function (box, replace) {
      var self = this, field = $('[data-gn-feed-url]', box);
      if (this._gnFeedBusy) return;
      this._gnFeedBusy = true;
      if (!replace) field.placeholder = 'Making your link…';
      var fail = 'Your calendar link could not be made. Try again.';
      Chronicle.apiFetch('/campaigns/' + encodeURIComponent(this.campaignId) + '/sessions/feed/token' + (replace ? '/replace' : ''), { method: 'POST', body: {} })
        .then(function (r) { if (!r.ok) throw new Error(fail); return r.json(); })
        .then(function (b) {
          var full = gnFeedURL(window.location.origin, b && b.url);
          if (!full) throw new Error(fail);
          self._gnFeedLink = full;
          field.value = full;
          if (replace) self.say('New link made. The old one no longer works.');
        })
        .catch(function (err) { field.placeholder = ''; self.say((err && err.message) || fail); })
        .then(function () { self._gnFeedBusy = false; });
    },

    _copyGnFeed: function (btn, field) {
      var self = this;
      if (!field.value) return;
      var done = function () { btn.textContent = 'Copied'; setTimeout(function () { btn.textContent = 'Copy'; }, 1500); };
      var fallback = function () {
        field.focus();
        field.select();
        var ok = false;
        try { ok = document.execCommand('copy'); } catch (e) { ok = false; }
        if (ok) done(); else self.say('Press and hold the link to copy it.');
      };
      if (navigator.clipboard && navigator.clipboard.writeText) navigator.clipboard.writeText(field.value).then(done, fallback);
      else fallback();
    },

    // A game night's id in the grid and the cards: "gn:" + session + date,
    // so the day card's marks carry it like any event's.
    _gnId: function (n) { return 'gn:' + n.sessionId + ':' + n.date; },

    _findNight: function (id) {
      var self = this;
      return this.nightsFor(this.view.y, this.view.m).filter(function (n) { return self._gnId(n) === id; })[0] || null;
    },

    // _gnWhen is a night's start as this viewer reads it: in the calendar's
    // zone (or, on a calendar with none, the zone the night was set in),
    // labelled like "19:00 CDT", or in the viewer's own zone once they ask.
    // canSwitch is false when both read the same, so no switch is offered.
    // A night set without a zone shows its bare time: there is nothing to
    // convert from.
    _gnWhen: function (n) {
      if (!n.time) return null;
      var hm = String(n.time).slice(0, 5), src = n.tz || this.calZone;
      if (!src) return { text: hmWords(hm), canSwitch: false };
      var self = this, ref = this.calZone || src, mineZ = browserZone();
      function show(zone) {
        var o = zonedShow(n.date, hm, src, zone);
        if (!o) return null;
        var t = hmWords(o.hm) + (o.abbr ? ' ' + o.abbr : '');
        return o.date !== n.date ? realDateWords(o.date).split(' ')[0] + ' ' + t : t;
      }
      var calText = show(ref);
      if (calText == null) return { text: hmWords(hm), canSwitch: false };
      var mineText = mineZ ? show(mineZ) : null, canSwitch = mineText != null && mineText !== calText;
      var useMine = canSwitch && self._gnZoneMode === 'mine';
      return {
        text: useMine ? mineText : calText,
        mine: useMine,
        canSwitch: canSwitch,
        mineAbbr: canSwitch ? (zonedShow(n.date, hm, src, mineZ) || {}).abbr || '' : '',
        refLabel: this.calZone ? 'the calendar’s time' : 'the organiser’s time'
      };
    },

    _gnTime: function (n) {
      var w = this._gnWhen(n);
      return w ? w.text : '';
    },

    // The one-press switch between the calendar's time and the viewer's.
    _gnZoneHTML: function (n) {
      var w = this._gnWhen(n);
      if (!w || !w.canSwitch) return '';
      return '<div class="gnz">' + (w.mine
        ? '<span>Your time</span><button type="button" class="lnk" data-gn-zone="cal">Show ' + esc(w.refLabel) + '</button>'
        : '<span>' + esc(w.refLabel.charAt(0).toUpperCase() + w.refLabel.slice(1)) + '</span><button type="button" class="gnpill" data-gn-zone="mine">Show in my time' + (w.mineAbbr ? ' (' + esc(w.mineAbbr) + ')' : '') + '</button>') +
        '</div>';
    },

    _gnSetZoneMode: function (mode) {
      this._gnZoneMode = mode === 'mine' ? 'mine' : 'cal';
      writeZoneMode(this._gnZoneMode);
      var openId = this.evpEl.classList.contains('open') ? this.evpEl.dataset.ev : '';
      this.refreshWing();
      if (openId && openId.indexOf('gn:') === 0) {
        var n = this._findNight(openId);
        if (n) this.evpEl.innerHTML = this._gnPageHTML(n);
      }
      this._announce(this._gnZoneMode === 'mine' ? 'Times now show in your time.' : 'Times now show in the calendar’s time.');
    },

    // On an anchored world calendar the box says which real day the night
    // is, since the grid's date is the world's.
    _gnRealLine: function (n) {
      if (!this._anchor) return '';
      var t = this._gnTime(n);
      return '<div class="gnreal">Real date: ' + esc(realDateWords(n.date)) + (t ? ' · ' + esc(t) : '') + '</div>';
    },

    _gnTally: function (n) {
      var t = n.tally || {};
      return (t.going || 0) + ' going · ' + (t.maybe || 0) + ' maybe' + (t.cant ? ' · ' + t.cant + ' can’t' : '') + ' · ' + (t.noAnswer || 0) + ' no answer yet';
    },

    _gnAnswerWord: function (a) {
      if (a.excluded) return 'Not counted';
      if (a.carried) return 'Said yes to the time, not confirmed';
      return { yes: 'Going', maybe: 'Maybe', no: 'Can’t make it' }[a.answer] || 'No answer yet';
    },

    _gnRosterHTML: function (n) {
      var self = this, remind = this._gnCanRemind(n), id = this._gnId(n);
      return '<ul class="roster">' + (n.roster || []).map(function (a) {
        var me = n.mine && n.mine.userId === a.userId, bell = '';
        if (remind && !me && a.userId !== self.userId && self._gnRemindable(a)) {
          var sent = self._gnReminded[id + '|' + a.userId];
          bell = '<button type="button" class="ib gnbell" data-gn-remind="' + esc(a.userId) + '"' + (sent ? ' disabled' : '') +
            ' aria-label="' + esc((sent ? 'Reminded ' : 'Remind ') + (a.name || 'them')) + '" title="' + esc(sent ? 'Reminded' : 'Remind ' + (a.name || 'them') + ' to answer') + '">' +
            '<i class="fa-solid ' + (sent ? 'fa-check' : 'fa-bell') + '"></i></button>';
        }
        return '<li><span class="av" aria-hidden="true">' + esc((a.name || '?').charAt(0)) + '</span>' +
          '<span class="who">' + esc(a.name || 'A member') + (me ? ' (you)' : '') + (a.userId === n.organizerId ? ' · running it' : '') +
          (a.note ? '<span class="rn2">“' + esc(a.note) + '”</span>' : '') + '</span>' +
          '<span class="st' + (a.answer === 'yes' && !a.excluded ? ' yes' : '') + '">' + esc(self._gnAnswerWord(a)) + (a.recheck ? ' · to check' : '') + '</span>' + bell + '</li>';
      }).join('') + '</ul>';
    },

    // Whoever runs a night, the owner and a co-Director may remind players to
    // answer it; the server holds the same rule.
    _gnCanRemind: function (n) {
      return !n.past && !!this.userId && (n.organizerId === this.userId || this.canAuthorDmOnly);
    },

    // A player can be reminded until they give a firm answer: a maybe may be
    // asked to decide, someone left out of the count is not asked.
    _gnRemindable: function (a) {
      return !a.excluded && (a.carried || a.answer === '' || a.answer === 'maybe' || !a.answer);
    },

    // "Remind everyone" reaches only those with no answer at all.
    _gnSilent: function (n) {
      var self = this;
      return (n.roster || []).filter(function (a) { return a.userId !== self.userId && !a.excluded && (a.carried || !a.answer); });
    },

    _gnRemindClick: function (e) {
      var one = e.target.closest('[data-gn-remind]'), all = !one && e.target.closest('[data-gn-remind-all]');
      if (!one && !all) return false;
      var self = this, id = this.evpEl.dataset.ev, n = this._findNight(id);
      if (!n) return true;
      var btn = one || all, body = { date: n.date };
      if (one) body.userId = one.dataset.gnRemind;
      btn.disabled = true;
      Chronicle.apiFetch('/campaigns/' + encodeURIComponent(this.campaignId) + '/sessions/' + encodeURIComponent(n.sessionId) + '/remind', { method: 'POST', body: body })
        .then(function (resp) { return resp.ok ? resp.json() : resp.json().catch(function () { return {}; }).then(function (b) { return Promise.reject(b); }); })
        .then(function (res) {
          var names = (res && res.notified) || [];
          (one ? [{ userId: body.userId }] : self._gnSilent(n)).forEach(function (a) { self._gnReminded[id + '|' + a.userId] = true; });
          if (all) self._gnRemindedAll[id] = true;
          self.say(names.length ? 'Reminded ' + (names.length === 1 ? names[0] : names.length + ' players') + ' to answer.' : 'Everyone has answered already.');
          var box = self.evpEl.querySelector('.rsvp[data-gnr="' + id + '"]');
          if (box) box.outerHTML = self._gnRsvpHTML(n, true);
        })
        .catch(function (b) { btn.disabled = false; self.say((b && b.error) || 'That reminder could not be sent. Try again.'); });
      return true;
    },

    // Who answered what, as name chips: the day's card for whoever has no
    // answer of their own to give, and the full planner's list of nights.
    _gnChipsHTML: function (n) {
      var who = (n.roster || []).filter(function (a) { return !a.excluded; });
      if (!who.length) return '';
      return '<div class="plwho">' + who.map(function (a) {
        var k = a.carried ? 'q' : a.answer === 'yes' ? 'y' : a.answer === 'maybe' ? 'm' : a.answer === 'no' ? 'n' : 'q';
        return '<span class="plw ' + k + '" title="' + esc((a.name || 'A member') + ': ' + { y: 'going', m: 'maybe', n: 'can’t make it', q: 'no answer yet' }[k]) + '">' + esc(a.name || 'A member') + '</span>';
      }).join('') + '</div>';
    },

    // The answer block. The same markup serves the day's card (full=false:
    // buttons, note and count) and the night's page (full=true: plus who
    // answered what), so an answer looks and works the same in both.
    _gnRsvpHTML: function (n, full) {
      var id = this._gnId(n), mine = n.mine || {}, a = mine.carried ? '' : mine.answer, h = '<div class="rsvp" data-gnr="' + esc(id) + '">';
      if (!n.mine) return '<div class="rsvp glance" data-gnr="' + esc(id) + '"><div class="rcount">' + esc(this._gnTally(n)) + '</div>' + this._gnChipsHTML(n) + '</div>';
      if (mine.recheck && a) h += '<div class="rnote">The time changed after you answered. Is your answer still right?</div>';
      if (mine.carried) h += '<div class="rnote">You said yes to this time when it was proposed. Are you coming?</div>';
      h += '<div class="rq">' + (n.organizerId === mine.userId ? 'Are you playing?' : 'Are you coming?') + '</div>';
      h += '<div class="seg3" role="group" aria-label="' + esc('Your answer for ' + n.name + ', ' + n.date) + '">' + ['yes', 'maybe', 'no'].map(function (x) {
        return '<button type="button" data-ans="' + x + '" aria-pressed="' + (a === x) + '">' + { yes: 'Going', maybe: 'Maybe', no: 'Can’t' }[x] + '</button>';
      }).join('') + '</div>';
      if (this._gnNoteFor === id) {
        h += '<div class="gnnoteed"><label class="sr" for="gn-note-input">Your note for the table</label>' +
          '<input id="gn-note-input" data-gn-note-input maxlength="140" autocomplete="off" placeholder="Like “Might be late”" value="' + esc(mine.note || '') + '">' +
          '<button type="button" class="btn sm primary" data-gn-note="save">Save</button><button type="button" class="btn sm quiet" data-gn-note="cancel">Cancel</button></div>';
      } else if (mine.note) {
        h += '<div class="gnnote"><q>' + esc(mine.note) + '</q><button type="button" class="lnk" data-gn-note="edit">Edit note</button><button type="button" class="lnk" data-gn-note="clear">Clear note</button></div>';
      } else if (a) {
        h += '<div class="gnnote"><button type="button" class="lnk" data-gn-note="edit">Add a note</button></div>';
      }
      h += '<div class="rcount">' + esc(this._gnTally(n)) + '</div>';
      if (!full) return h + '</div>';
      h += this._gnRosterHTML(n);
      if (this._gnCanRemind(n) && this._gnSilent(n).length) {
        h += this._gnRemindedAll[id]
          ? '<div class="rnote"><i class="fa-solid fa-check"></i> Everyone without an answer was reminded.</div>'
          : '<button type="button" class="lnk" data-gn-remind-all><i class="fa-solid fa-bell"></i> Remind everyone who hasn’t answered</button>';
      }
      h += '<div class="rnote">A missing answer is never counted as a no.</div>';
      if (n.canExclude) {
        h += '<div class="sw"><span>Count me in the answers<small>Off leaves you out of the numbers, as the one running it.</small></span>' +
          '<button type="button" class="tog" role="switch" aria-checked="' + !mine.excluded + '" aria-label="Count me in the answers" data-gn-count></button></div>';
      }
      return h + '</div>';
    },

    _gnBoxHTML: function (n, highlightId) {
      var id = this._gnId(n), hl = highlightId === id ? ' hl' : '', time = this._anchor ? '' : this._gnTime(n);
      var h = '<div class="evd go gnb' + (n.played ? ' played' : '') + hl + '" data-ev="' + esc(id) + '">' +
        '<div class="evh"><span class="ric"><span class="gnart" aria-hidden="true"></span></span><span class="qt0">' + esc(n.name) + '</span></div>' +
        this._gnRealLine(n) +
        '<div class="evm">' + (n.past ? '<span class="mi">Played</span>' : '') + (time ? '<span class="mi">' + esc(time) + '</span>' : '') +
          (n.recurring ? '<span class="mi"><i class="fa-solid fa-rotate"></i> Repeats</span>' : '') + '</div>' +
        (n.past ? '' : this._gnZoneHTML(n)) +
        // The keyboard's way to move a night, beside the drag.
        (!n.past && this._gnCanMove() ? '<button type="button" class="lnk" data-gn-move>Move this night</button>' : '');
      if (n.summary) h += '<p class="brief">' + esc(n.summary) + '</p>';
      if (!n.past) h += this._gnRsvpHTML(n, false);
      else h += '<div class="rsvp"><div class="rcount">' + esc((n.tally && n.tally.going) || 0) + ' said they’d come</div></div>';
      // The box opens the night's page, which holds its recap and Journal.
      if (n.played) h += '<button type="button" class="lnk gnnotes">Recap and journal notes</button>';
      return h + '</div>';
    },

    _gnPageHTML: function (n) {
      var time = this._gnTime(n);
      var label = (this._anchor ? 'Real date: ' : '') + realDateWords(n.date) + (time ? ' · ' + time : '');
      return '<div class="grab" aria-hidden="true"></div>' +
        '<div class="ein"><div class="crease"><button type="button" class="back" data-close><i class="fa-solid fa-arrow-left"></i><span>Day</span></button>' +
          (this.role >= 2 ? '<button type="button" class="btn sm" data-gn-edit><i class="fa-solid fa-pen"></i> Edit</button>' : '') + '</div>' +
        '<div class="epb">' +
          '<h3 class="ept">' + esc(n.name) + ' <span class="dirnote">' + (n.past ? 'Played' : 'Game night') + '</span></h3>' +
          '<div class="espan">' + esc(label) + (n.recurring ? ' · repeats' : '') + '</div>' +
          (n.past ? '' : this._gnZoneHTML(n)) +
          (n.tz && time ? '<div class="espan">Set by ' + esc(n.organizerName || 'the organiser') + ' in ' + esc(n.tz.replace(/_/g, ' ')) + ' time.</div>' : '') +
          (n.summary ? '<div class="notes"><p>' + esc(n.summary) + '</p></div>' : '') +
          '<section class="eps"><h4>Who’s coming</h4>' + (n.past ? this._gnRosterHTML(n) : this._gnRsvpHTML(n, true)) + '</section>' +
          this._gnPageExtraHTML(n) +
        '</div></div>';
    },

    // A night's recap, linked pages and Journal entries sit below its
    // answers, with the Director's check-in first. They are read when the
    // page opens; until then the page says so. A repeating night's entries
    // are its own date's, so the page is kept per date.
    _gnPageExtraHTML: function (n) {
      var sid = n.sessionId;
      if (!this._gnPages[sid + '|' + n.date]) this._gnLoadPage(sid, n.date);
      return '<div data-gn-extra="' + esc(sid) + '" data-gn-date="' + esc(n.date) + '">' + this._gnExtraHTML(sid, n.date) + '</div>';
    },

    _gnLoadPage: function (sid, date) {
      var self = this, key = sid + '|' + date;
      return Chronicle.apiFetch('/campaigns/' + encodeURIComponent(this.campaignId) + '/sessions/' + encodeURIComponent(sid) + '/page?date=' + encodeURIComponent(date))
        .then(function (resp) { return resp.ok ? resp.json() : Promise.reject(); })
        .then(function (p) {
          var night = p.night || {};
          self._gnPages[key] = {
            recap: p.recap || '', recapHtml: p.recapHtml || '', links: Array.isArray(p.links) ? p.links : [],
            recapRev: p.recapRev,
            items: Array.isArray(night.items) ? gnByTime(night.items) : [],
            offers: Array.isArray(night.offers) ? night.offers : [],
            entryId: night.entryId || '',
            checkIn: Array.isArray(night.checkIn) ? night.checkIn : null,
            canStart: night.canStart === true,
            canWrite: night.canWrite === true
          };
        })
        .catch(function () { self._gnPages[key] = { failed: true, recap: '', recapHtml: '', links: [], items: [], offers: [], checkIn: null }; })
        .then(function () { self._gnRedrawExtra(sid); });
    },

    _gnRedrawExtra: function (sid, focusSel) {
      var box = this.evpEl.classList.contains('open') && this.evpEl.querySelector('[data-gn-extra="' + sid + '"]');
      if (!box) return;
      box.innerHTML = this._gnExtraHTML(sid, box.dataset.gnDate);
      var f = focusSel && box.querySelector(focusSel);
      if (f) f.focus({ preventScroll: true });
    },

    _gnExtraHTML: function (sid, date) {
      var p = this._gnPages[sid + '|' + date], scribe = this.role >= 2, cid = encodeURIComponent(this.campaignId);
      if (!p) return '<section class="eps"><h4>Recap</h4><div class="none">Loading…</div></section>';
      if (p.failed) return '<section class="eps"><h4>Recap</h4><div class="none">The recap, linked pages and entries could not be loaded.</div></section>';
      var h = this._gnCheckInHTML(sid, date, p);
      // As on the night's own page, a recap is asked for from the night's
      // day on; a night still to come (one about to be cancelled, say) has none.
      var showRecap = !!p.recapHtml || date <= (this._todayIso() || localIso(new Date()));
      h += this._gnLogHTML(sid, date, p, showRecap, scribe, cid);
      h += '<section class="eps gnlinks"><h4>Linked pages</h4>';
      h += p.links.length ? '<div class="gnchips">' + p.links.map(function (l) {
        return '<span class="gnchip"><a href="/campaigns/' + cid + '/entities/' + encodeURIComponent(l.slug) + '">' + esc(l.name) + '</a>' +
          (scribe ? '<button type="button" data-gn-unlink="' + esc(l.entityId) + '" aria-label="Unlink ' + esc(l.name) + '"><i class="fa-solid fa-xmark"></i></button>' : '') + '</span>';
      }).join('') + '</div>' : '<div class="none">No pages linked yet.</div>';
      if (scribe) {
        h += this._gnLinkFor === sid
          ? '<div class="gnfind"><input type="search" data-gn-link-q placeholder="Search pages to link" aria-label="Search pages to link" autocomplete="off"><ul class="lp-res" data-gn-link-res role="listbox" aria-label="Pages" hidden></ul></div>'
          : '<button type="button" class="lnk" data-gn-link-open><i class="fa-solid fa-plus"></i> Link a page</button>';
      }
      return h + '</section>';
    },

    _gnRecapHTML: function (sid, date, p, scribe, cid) {
      var h = '<section class="eps gnrecap"><h4>Recap</h4>';
      // Editing here is plain text, so a recap with formatting, or any recap
      // written in the page editor (stored as its JSON), is shown but never
      // edited here: saving it would drop the formatting.
      var rich = !!p.recapHtml && (/<(?!\/?p\b|br\b)[a-z]/i.test(p.recapHtml) || /^\s*\{/.test(p.recap || ''));
      if (this._gnRecapFor === sid + '|' + date && !rich) {
        h += '<label class="fld"><span class="sr">Recap</span><textarea data-gn-recap-input rows="6" placeholder="What happened this game night?">' + esc(p.recap) + '</textarea></label>' +
          '<p class="gperr" role="alert" hidden></p>' +
          '<div class="gpa"><button type="button" class="btn sm primary" data-gn-recap="save">Save the recap</button><button type="button" class="btn sm quiet" data-gn-recap="cancel">Cancel</button></div>';
      } else {
        // The server sanitizes recap HTML when it is saved.
        h += p.recapHtml ? '<div class="notes gnrtext">' + p.recapHtml + '</div>' : '<div class="none">No recap yet.</div>';
        if (scribe && rich) h += '<a class="lnk" href="/campaigns/' + cid + '/logbook?night=' + encodeURIComponent(sid) + '&date=' + encodeURIComponent(date) + '&write=1"><i class="fa-solid fa-pen"></i> Edit on the page</a>';
        else if (scribe) h += '<button type="button" class="lnk" data-gn-recap="edit"><i class="fa-solid fa-pen"></i> ' + (p.recapHtml ? 'Edit the recap' : 'Write the recap') + '</button>';
      }
      return h + '</section>';
    },

    // A night's log: the lines members jot down, the entries they write and
    // the notes they add, under three tabs. Recap is the recap section; Party
    // is everything shared with the party, from everyone, oldest first; Mine
    // is the viewer's own, each with who may read it, and where they add
    // more. The recap and the check-in read only what is shared with the
    // party. The tab the viewer picked is kept while the panel is open.
    _gnLogState: function (key) {
      this._gnLog = this._gnLog || {};
      return this._gnLog[key] = this._gnLog[key] || { draft: '', aud: 'party', edit: '', sure: '' };
    },

    _gnTabFor: function (key, p, showRecap, counts) {
      var tabs = this._gnTab = this._gnTab || {}, t = tabs[key];
      if (t === 'recap' && showRecap) return t;
      if (t === 'party' || (t === 'mine' && counts.mineTab)) return t;
      if (showRecap && p.recapHtml) return 'recap';
      if (counts.party || counts.forGM) return 'party';
      return counts.mineTab ? 'mine' : (showRecap ? 'recap' : 'party');
    },

    _gnLogHTML: function (sid, date, p, showRecap, scribe, cid) {
      var key = sid + '|' + date, items = p.items || [];
      var counts = { party: 0, mine: 0, forGM: 0 };
      items.forEach(function (x) { if (x.audience === 'party') counts.party++; if (x.mine) counts.mine++; if (gnForGM(x)) counts.forGM++; });
      counts.mineTab = !!p.canWrite || counts.mine > 0;
      var tab = this._gnTabFor(key, p, showRecap, counts);
      var defs = [];
      if (showRecap) defs.push(['recap', 'Recap', '']);
      defs.push(['party', 'Party', counts.party]);
      if (counts.mineTab) defs.push(['mine', 'Mine', counts.mine]);
      var h = '<div class="gnl-tabs" role="tablist" aria-label="This night">' + defs.map(function (d) {
        var on = d[0] === tab;
        return '<button type="button" role="tab" id="gnl-t-' + d[0] + '-' + esc(sid) + '" class="gnl-tab' + (on ? ' on' : '') + '" data-gn-tab="' + d[0] + '" aria-selected="' + on + '" aria-controls="gnl-p-' + esc(sid) + '" tabindex="' + (on ? 0 : -1) + '">' +
          d[1] + (d[2] === '' ? '' : '<small>' + esc(d[2]) + '</small>') + '</button>';
      }).join('') + '</div>';
      h += '<div class="gnl-panel" role="tabpanel" id="gnl-p-' + esc(sid) + '" aria-labelledby="gnl-t-' + tab + '-' + esc(sid) + '">';
      if (tab === 'recap') h += this._gnRecapHTML(sid, date, p, scribe, cid);
      else if (tab === 'party') h += this._gnPartyHTML(sid, date, p);
      else h += this._gnMineHTML(sid, date, p);
      return h + '</div>';
    },

    _gnPartyHTML: function (sid, date, p) {
      var self = this, st = this._gnLogState(sid + '|' + date);
      // Lines others wrote for the Director are only ever sent to whoever may
      // read them; they sit here, marked, as this is where others' lines are.
      var list = (p.items || []).filter(function (x) { return x.audience === 'party' || gnForGM(x); });
      if (!list.length) return '<div class="none gnl-none">Nothing has been shared with the party for this night yet.</div>';
      return '<div class="gnl-items">' + list.map(function (x) { return self._gnItemHTML(x, 'party', st, date); }).join('') + '</div>';
    },

    _gnMineHTML: function (sid, date, p) {
      var self = this, key = sid + '|' + date, st = this._gnLogState(key), cid = encodeURIComponent(this.campaignId);
      var list = (p.items || []).filter(function (x) { return x.mine; });
      var h = '<p class="gperr" role="alert" hidden></p>';
      h += list.length ? '<div class="gnl-items">' + list.map(function (x) { return self._gnItemHTML(x, 'mine', st, date); }).join('') + '</div>'
        : '<div class="none gnl-none">Nothing of yours is on this night yet.</div>';
      if (p.canWrite) {
        var aw = gnAudWords(st.aud);
        h += '<div class="gnl-add"><input type="text" class="gnl-in" data-gn-line-in maxlength="500" enterkeyhint="send" autocomplete="off" placeholder="Add a line…" aria-label="Add a line" value="' + esc(st.draft) + '">' +
          '<label class="gnl-pick"><i class="fa-solid ' + aw.icon + '" aria-hidden="true"></i><select data-gn-line-aud aria-label="Who can read this line">' +
          '<option value="party"' + (st.aud === 'party' ? ' selected' : '') + '>Party</option><option value="me"' + (st.aud === 'me' ? ' selected' : '') + '>Just me</option></select>' +
          '<i class="fa-solid fa-chevron-down gnl-chev" aria-hidden="true"></i></label></div>';
        // Their entry is an item above once it exists; until then a longer
        // note is started here, and after that the button only opens it.
        if (p.entryId) h += '<div class="gnl-more"><a class="gnl-qw" href="/campaigns/' + cid + '/journal/' + encodeURIComponent(p.entryId) + '"><i class="fa-regular fa-file-lines"></i> Open my longer note</a></div>';
        else if (p.canStart) h += '<div class="gnl-more"><button type="button" class="gnl-qw" data-gn-entry><i class="fa-regular fa-file-lines"></i> Write a longer note</button></div>';
        (p.offers || []).forEach(function (o) {
          h += '<p class="gnl-offer">You also wrote <b>' + esc(o.title || 'Untitled note') + '</b> that evening. ' +
            '<button type="button" class="lnk" data-gn-offer="' + esc(o.id) + '"><i class="fa-solid fa-plus" aria-hidden="true"></i> Add it to this night</button></p>';
        });
      }
      return h + '<p class="gnrule gnl-rule">Lines from the Tonight card land here too. The recap and the check-in read only what is shared with the party.</p>';
    },

    // One item. On the Party tab the third column names who wrote it; on
    // Mine it says who may read it, and a line's own words can be changed,
    // switched between Party and Just me, or removed.
    _gnItemHTML: function (x, tab, st, date) {
      var cid = encodeURIComponent(this.campaignId), id = esc(x.id), isLine = x.kind === 'line';
      var h = '<div class="gnl-it' + (tab === 'mine' ? ' mine' : '') + '" data-gn-item="' + id + '"><time datetime="' + esc(x.at) + '">' + esc(gnClock(x.at, date)) + '</time>';
      if (isLine && st.edit === x.id) {
        return h + '<span class="gnl-edit"><input type="text" class="gnl-in" data-gn-line-edit-in maxlength="500" autocomplete="off" aria-label="Edit this line" value="' + esc(gnLineText(x.html)) + '">' +
          '<span class="gnl-acts"><button type="button" class="btn sm primary" data-gn-line-save="' + id + '">Save</button><button type="button" class="btn sm quiet" data-gn-line-cancel>Cancel</button></span></span></div>';
      }
      if (isLine) h += '<span class="gnl-tx">' + x.html + '</span>';
      else h += '<span class="gnl-nt"><a href="' + esc(x.noteUrl || ('/campaigns/' + cid + '/journal/' + encodeURIComponent(x.id))) + '"><b><i class="fa-regular fa-file-lines" aria-hidden="true"></i>' + esc(x.title || 'Untitled note') + '</b></a>' +
        (x.excerpt ? '<span>' + esc(x.excerpt) + '</span>' : '') + '</span>';
      // A player's own line for the Director is read by them too.
      var aw = gnAudWords(x.audience);
      if (isLine && x.audience === 'gm' && x.mine && !this.canAuthorDmOnly) aw = { icon: aw.icon, text: 'You and ' + Chronicle.gmTerm(), dm: true };
      var hero = x.characterName ? '<small> · ' + esc(x.characterName) + '</small>' : '';
      if (tab === 'party') return h + '<span class="gnl-who">' + esc(x.mine ? 'You' : (x.authorName || 'A member')) + hero +
        (x.audience === 'party' ? '' : '<small> · ' + aw.text + '</small>') + '</span></div>';
      var chip = '<i class="fa-solid ' + aw.icon + '" aria-hidden="true"></i> ' + esc(aw.text);
      // Only Party and Just me are switched here: one press must not widen a
      // line written for the Director.
      if (isLine && (x.audience === 'party' || x.audience === 'me')) {
        var to = x.audience === 'party' ? 'me' : 'party';
        h += '<button type="button" class="gnl-vis" data-gn-aud="' + id + '" data-gn-to="' + to + '" title="' + esc('Switch to ' + gnAudWords(to).text) + '" aria-label="' + esc('Shared with: ' + aw.text + '. Switch to ' + gnAudWords(to).text) + '">' + chip + '</button>';
      } else {
        h += '<span class="gnl-vis' + (aw.dm ? ' dm' : '') + '">' + chip + '</span>';
      }
      var asking = isLine && st.sure === x.id;
      h += '<span class="gnl-acts' + (asking ? ' sure' : '') + '">';
      if (asking) {
        h += '<span class="gnl-sure">Remove this line?</span><button type="button" class="gnl-qw danger" data-gn-line-del-yes="' + id + '">Remove</button><button type="button" class="gnl-qw" data-gn-line-del-no>Keep</button>';
      } else if (isLine) {
        h += '<button type="button" class="gnl-ib" data-gn-line-edit="' + id + '" aria-label="Edit line" title="Edit line"><i class="fa-solid fa-pen" aria-hidden="true"></i></button>' +
          '<button type="button" class="gnl-ib" data-gn-line-del="' + id + '" aria-label="Remove line" title="Remove line"><i class="fa-solid fa-xmark" aria-hidden="true"></i></button>';
      } else if (x.added) {
        h += '<button type="button" class="gnl-ib" data-gn-note-remove="' + id + '" aria-label="Remove from night" title="Remove from night"><i class="fa-solid fa-xmark" aria-hidden="true"></i></button>';
      }
      return h + '</span></div>';
    },

    // Presses inside the log. Returns true when it was one of its own.
    _gnLogClick: function (t, box, sid, date) {
      var self = this, key = sid + '|' + date, p = this._gnPages[key], st = this._gnLogState(key);
      var base = '/campaigns/' + encodeURIComponent(this.campaignId) + '/sessions/' + encodeURIComponent(sid);
      if (!p) return false;
      var tab = t.dataset.gnTab;
      if (tab) {
        (this._gnTab = this._gnTab || {})[key] = tab;
        this._gnRedrawExtra(sid, '[data-gn-tab][aria-selected="true"]');
        return true;
      }
      var redraw = function (focus) { self._gnRedrawExtra(sid, focus); };
      var busy = function (on) { $$('button, input, select', box).forEach(function (c) { c.disabled = on; }); };
      var fail = function (msg) {
        busy(false);
        var err = box.querySelector('.gperr');
        if (err) { err.textContent = msg; err.hidden = false; } else self.say(msg);
      };
      var ok = function (resp) { return resp.ok ? resp : Promise.reject(); };
      var byId = function (id) { return (p.items || []).filter(function (x) { return x.id === id; })[0]; };
      var swap = function (item) {
        p.items = (p.items || []).map(function (x) { return x.id === item.id ? item : x; });
      };
      if (t.dataset.gnAud) {
        busy(true);
        Chronicle.apiFetch(base + '/lines/' + encodeURIComponent(t.dataset.gnAud), { method: 'PUT', body: { audience: t.dataset.gnTo } })
          .then(ok).then(function (r) { return r.json(); })
          .then(function (item) { swap(item); redraw('[data-gn-aud="' + t.dataset.gnAud + '"]'); })
          .catch(function () { fail('Who can read that line didn’t change. Try again.'); });
      } else if (t.dataset.gnLineEdit) {
        st.edit = t.dataset.gnLineEdit; st.sure = '';
        redraw('[data-gn-line-edit-in]');
      } else if (t.hasAttribute('data-gn-line-cancel')) {
        var was = st.edit; st.edit = '';
        redraw('[data-gn-line-edit="' + was + '"]');
      } else if (t.dataset.gnLineSave) {
        var input = box.querySelector('[data-gn-line-edit-in]'), text = input ? input.value.trim() : '';
        if (!text) { fail('A line needs some words.'); return true; }
        busy(true);
        Chronicle.apiFetch(base + '/lines/' + encodeURIComponent(t.dataset.gnLineSave), { method: 'PUT', body: { text: text } })
          .then(ok).then(function (r) { return r.json(); })
          .then(function (item) { swap(item); st.edit = ''; redraw('[data-gn-line-edit="' + item.id + '"]'); })
          .catch(function () { fail('That line didn’t save. Try again.'); });
      } else if (t.dataset.gnLineDel) {
        st.sure = t.dataset.gnLineDel; st.edit = '';
        redraw('[data-gn-line-del-yes]');
      } else if (t.hasAttribute('data-gn-line-del-no')) {
        var kept = st.sure; st.sure = '';
        redraw('[data-gn-line-del="' + kept + '"]');
      } else if (t.dataset.gnLineDelYes) {
        busy(true);
        Chronicle.apiFetch(base + '/lines/' + encodeURIComponent(t.dataset.gnLineDelYes), { method: 'DELETE' })
          .then(ok)
          .then(function () {
            p.items = (p.items || []).filter(function (x) { return x.id !== t.dataset.gnLineDelYes; });
            st.sure = '';
            redraw('[data-gn-line-in]');
            self._announce('Line removed.');
          })
          .catch(function () { fail('That line couldn’t be removed. Try again.'); });
      } else if (t.dataset.gnOffer) {
        busy(true);
        Chronicle.apiFetch(base + '/night-notes', { method: 'POST', body: { date: date, noteId: t.dataset.gnOffer } })
          .then(ok)
          .then(function () { self.say('Added to this night.'); return self._gnLoadPage(sid, date); })
          .catch(function () { fail('That note couldn’t be added. Try again.'); });
      } else if (t.dataset.gnNoteRemove) {
        busy(true);
        Chronicle.apiFetch(base + '/night-notes/' + encodeURIComponent(t.dataset.gnNoteRemove) + '?date=' + encodeURIComponent(date), { method: 'DELETE' })
          .then(ok)
          .then(function () { self.say('Taken off this night. The note is still in your Journal.'); return self._gnLoadPage(sid, date); })
          .catch(function () { fail('That note couldn’t be taken off. Try again.'); });
      } else {
        return false;
      }
      return true;
    },

    // Enter adds the line typed, or saves the one being edited; Escape puts
    // an edit away. Arrow keys move between the tabs.
    _gnLogKey: function (e) {
      var t = e.target, box = t.closest && t.closest('[data-gn-extra]');
      if (!box || !t.matches) return;
      var sid = box.dataset.gnExtra, date = box.dataset.gnDate, key = sid + '|' + date;
      if (t.matches('[data-gn-tab]')) {
        var tabs = $$('[data-gn-tab]', box), i = tabs.indexOf(t), to = -1;
        if (e.key === 'ArrowRight') to = (i + 1) % tabs.length;
        else if (e.key === 'ArrowLeft') to = (i - 1 + tabs.length) % tabs.length;
        else if (e.key === 'Home') to = 0;
        else if (e.key === 'End') to = tabs.length - 1;
        if (to < 0) return;
        e.preventDefault();
        (this._gnTab = this._gnTab || {})[key] = tabs[to].dataset.gnTab;
        this._gnRedrawExtra(sid, '[data-gn-tab][aria-selected="true"]');
      } else if (t.matches('[data-gn-line-edit-in]')) {
        if (e.key === 'Enter') { e.preventDefault(); var sv = box.querySelector('[data-gn-line-save]'); if (sv) sv.click(); }
        else if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); var cn = box.querySelector('[data-gn-line-cancel]'); if (cn) cn.click(); }
      } else if (t.matches('[data-gn-line-in]') && e.key === 'Enter' && !e.isComposing) {
        e.preventDefault();
        this._gnAddLine(box, sid, date);
      }
    },

    _gnAddLine: function (box, sid, date) {
      var self = this, key = sid + '|' + date, p = this._gnPages[key], st = this._gnLogState(key);
      var input = box.querySelector('[data-gn-line-in]'), text = input ? input.value.trim() : '';
      if (!p || !text) return;
      var ctl = $$('button, input, select', box);
      ctl.forEach(function (c) { c.disabled = true; });
      Chronicle.apiFetch('/campaigns/' + encodeURIComponent(this.campaignId) + '/sessions/' + encodeURIComponent(sid) + '/lines',
        { method: 'POST', body: { date: date, text: text, audience: st.aud } })
        .then(function (resp) { return resp.ok ? resp.json() : Promise.reject(); })
        .then(function (item) {
          p.items = gnByTime((p.items || []).concat([item]));
          st.draft = '';
          self._gnRedrawExtra(sid, '[data-gn-line-in]');
        })
        .catch(function () {
          ctl.forEach(function (c) { c.disabled = false; });
          var err = box.querySelector('.gperr');
          if (err) { err.textContent = 'That line didn’t save. Try again.'; err.hidden = false; } else self.say('That line didn’t save. Try again.');
        });
    },

    // The after-night check-in, for the Director only: the pages named in
    // the night's entries, each answered Seen or Not seen. The server sends it
    // only to someone who sees DM-only content, once the night has started.
    _gnCheckInHTML: function (sid, date, p) {
      if (!p.checkIn) return '';
      var cid = encodeURIComponent(this.campaignId), st = this._gnChk[sid + '|' + date] || {};
      var all = p.checkIn, pend = all.filter(function (x) { return !x.answer; });
      var names = all.map(function (x) { return x.name; });
      var fromEntries = all.every(function (x) { return x.noteId; });
      var fromShared = all.every(function (x) { return x.noteId || x.fromLine; });
      var where = fromEntries ? 'in this night’s entries.' : fromShared ? 'in what the party shared for this night.' : 'on this night.';
      var ask = all.length > 4 ? all.length + ' people came up ' + where : listWords(names) + ' came up ' + where;
      var h = '<section class="eps gnchk" data-dm-only aria-label="After-night check-in"><div class="gnchk-h"><p>' +
        (all.length ? esc(ask) + ' Did the players see them?' : 'Nobody was named in what the party shared, so there is no one to ask about.') +
        '</p><span class="dirnote"><i class="fa-solid fa-eye-slash"></i>' + Chronicle.gmTerm() + ' only</span></div>';
      if (!all.length) return h + '</section>';
      if (!pend.length && !st.change) {
        var seen = all.filter(function (x) { return x.answer === 'seen'; }).map(function (x) { return x.name; });
        var no = all.filter(function (x) { return x.answer === 'not_seen'; }).map(function (x) { return x.name; });
        h += '<p class="gndone"><i class="fa-solid fa-check"></i> Checked. ' +
          esc(seen.length ? listWords(seen) + (seen.length > 1 ? ' are' : ' is') + ' in their Last seen for this night.' : 'Nobody was added to Last seen.') +
          (no.length ? ' ' + esc(listWords(no)) + ' stayed unseen.' : '') + '</p>' +
          '<div class="gnchk-f"><button type="button" class="lnk" data-gn-chk="change">Change answers</button></div>';
        return h + '</section>';
      }
      var list = st.change ? all : pend, rows = (st.all || list.length <= 6) ? list : list.slice(0, 5);
      h += '<div class="gnchk-l">' + rows.map(function (x) {
        var open = st.open && st.open[x.entityId], src;
        if (x.noteId) {
          src = 'In <a href="/campaigns/' + cid + '/journal/' + encodeURIComponent(x.noteId) + '">' + esc(x.noteTitle || 'Untitled note') + '</a>' +
            (x.moreNotes ? ', and ' + x.moreNotes + (x.moreNotes === 1 ? ' more entry' : ' more entries') : '') + '.';
          if (x.line) src += ' <button type="button" class="lnk" data-gn-chk="line" data-gn-ent="' + esc(x.entityId) + '" aria-expanded="' + !!open + '">' + (open ? 'Hide the line' : 'Show the line') + '</button>';
        } else if (x.fromLine) {
          src = 'In a line the party shared.';
          if (x.line) src += ' <button type="button" class="lnk" data-gn-chk="line" data-gn-ent="' + esc(x.entityId) + '" aria-expanded="' + !!open + '">' + (open ? 'Hide the line' : 'Show the line') + '</button>';
        } else {
          src = x.answer ? 'Answered for this night.' : 'Linked to this game night as mentioned.';
        }
        return '<div class="gncrow"><span class="av" aria-hidden="true">' + esc(gnInitials(x.name)) + '</span>' +
          '<a class="nm" href="/campaigns/' + cid + '/entities/' + encodeURIComponent(x.entityId) + '">' + esc(x.name) + '</a>' +
          '<span class="seg3 gnpick" role="group" aria-label="' + esc('Did the players see ' + x.name + '?') + '">' +
            '<button type="button" data-gn-seen="seen" data-gn-ent="' + esc(x.entityId) + '" aria-pressed="' + (x.answer === 'seen') + '"><i class="fa-solid fa-check"></i>Seen</button>' +
            '<button type="button" data-gn-seen="not_seen" data-gn-ent="' + esc(x.entityId) + '" aria-pressed="' + (x.answer === 'not_seen') + '">Not seen</button></span>' +
          '<span class="gnsrc">' + src + '</span>' +
          (open && x.line ? '<q class="line">' + esc(x.line) + '</q>' : '') + '</div>';
      }).join('') + '</div><div class="gnchk-f">';
      if (rows.length < list.length) h += '<button type="button" class="lnk" data-gn-chk="all">Show all ' + list.length + '</button>';
      if (pend.length > 1) h += '<button type="button" class="lnk" data-gn-chk="rest">Mark the rest not seen</button>';
      if (st.change && !pend.length) h += '<button type="button" class="lnk" data-gn-chk="done">Done</button>';
      return h + '<span class="gnrule">Seen adds this night to their Last seen. Not seen is kept as an answer and adds nothing.</span></div></section>';
    },

    // Saves check-in answers, shown at once and undone from the toast. An
    // answer that was empty is undone by clearing it.
    _gnAnswer: function (sid, date, ids, state, msg) {
      var self = this, p = this._gnPages[sid + '|' + date];
      if (!p || !p.checkIn) return;
      var base = '/campaigns/' + encodeURIComponent(this.campaignId) + '/sessions/' + encodeURIComponent(sid) + '/sightings';
      var people = p.checkIn.filter(function (x) { return ids.indexOf(x.entityId) >= 0; });
      var before = people.map(function (x) { return x.answer || ''; });
      var put = function (x, s) {
        if (!s) return Chronicle.apiFetch(base + '?entity=' + encodeURIComponent(x.entityId) + '&date=' + encodeURIComponent(date), { method: 'DELETE' });
        return Chronicle.apiFetch(base, { method: 'PUT', body: { entityId: x.entityId, date: date, state: s, source: 'checkin' } });
      };
      var apply = function (states) {
        people.forEach(function (x, i) { x.answer = states[i]; });
        // The pressed row may be gone; keep focus in the check-in.
        self._gnRedrawExtra(sid, '[data-gn-seen], [data-gn-chk="change"]');
        return Promise.all(people.map(function (x, i) { return put(x, states[i]); })).then(function (rs) {
          if (rs.some(function (r) { return !r.ok; })) return Promise.reject();
        });
      };
      apply(people.map(function () { return state; }))
        .then(function () {
          self.say(msg, { label: 'Undo', run: function () {
            apply(before).then(function () { self._announce('Answer undone.'); })
              .catch(function () { self.say('That couldn’t be undone. Try again.'); self._gnLoadPage(sid, date); });
          } });
        })
        .catch(function () { self.say('That answer didn’t save. Try again.'); self._gnLoadPage(sid, date); });
    },

    _gnLinkSearch: function (input) {
      var self = this, q = input.value.trim(), res = input.parentNode.querySelector('[data-gn-link-res]'), seq = (this._gnLinkSeq || 0) + 1;
      this._gnLinkSeq = seq;
      if (q.length < 2) { res.hidden = true; res.innerHTML = ''; return; }
      Chronicle.apiFetch('/campaigns/' + encodeURIComponent(this.campaignId) + '/entities/search?q=' + encodeURIComponent(q), { headers: { Accept: 'application/json' } })
        .then(function (resp) { return resp.ok ? resp.json() : { results: [] }; })
        .then(function (body) {
          if (self._gnLinkSeq !== seq) return;
          // Only pages: the search also returns other kinds of result.
          var pages = (body.results || []).filter(function (r) { return r.id && /\/entities\//.test(r.url || ''); }).slice(0, 8);
          res.innerHTML = pages.length
            ? pages.map(function (r) { return '<li><button type="button" role="option" data-gn-link-id="' + esc(r.id) + '">' + esc(r.name) + (r.type_name ? '<small>' + esc(r.type_name) + '</small>' : '') + '</button></li>'; }).join('')
            : '<li class="none">No pages match.</li>';
          res.hidden = false;
        });
    },

    // Recap and link presses on a night's page. Returns true when handled.
    _gnExtraClick: function (e) {
      var self = this, box = e.target.closest('[data-gn-extra]');
      if (!box) return false;
      var sid = box.dataset.gnExtra, date = box.dataset.gnDate, base = '/campaigns/' + encodeURIComponent(this.campaignId) + '/sessions/' + encodeURIComponent(sid);
      var t = e.target.closest('button');
      if (!t) return true;
      var reload = function (msg) { self.say(msg); return self._gnLoadPage(sid, date); };
      if (t.dataset.gnSeen || t.dataset.gnChk) return this._gnCheckInClick(t, sid, date), true;
      if (this._gnLogClick(t, box, sid, date)) return true;
      var fail = function (msg) {
        var err = box.querySelector('.gperr');
        if (err) { err.textContent = msg; err.hidden = false; } else self.say(msg);
        $$('button, textarea, input', box).forEach(function (c) { c.disabled = false; });
      };
      var act = t.dataset.gnRecap;
      if (act === 'edit') { this._gnRecapFor = sid + '|' + date; this._gnRedrawExtra(sid, '[data-gn-recap-input]'); }
      else if (act === 'cancel') {
        this._gnRecapFor = null;
        var kept = this._gnPages[sid + '|' + date];
        // After a clash the page is read again, to show the other writer's text.
        if (kept && kept.clash) this._gnLoadPage(sid, date);
        else this._gnRedrawExtra(sid, '[data-gn-recap="edit"]');
      }
      else if (act === 'save') {
        var text = box.querySelector('[data-gn-recap-input]').value;
        // The same shape a night's own page saves: the text, and each line
        // as a paragraph.
        var html = text.split('\n').filter(function (l) { return l.trim(); }).map(function (l) { return '<p>' + esc(l) + '</p>'; }).join('');
        $$('button, textarea', box).forEach(function (c) { c.disabled = true; });
        // Each date of a repeating night has its own recap.
        var page = this._gnPages[sid + '|' + date], body = { recap: text, recap_html: html };
        // The version that was loaded, so a newer recap is not overwritten.
        if (page && typeof page.recapRev === 'number') body.base_rev = page.recapRev;
        Chronicle.apiFetch(base + '/recap?date=' + encodeURIComponent(date), { method: 'PUT', body: body })
          .then(function (resp) {
            if (!resp.ok) {
              // A refused date says where the night went.
              return resp.json().catch(function () { return {}; }).then(function (b) {
                if (b && b.error === 'edit_conflict') {
                  if (page) page.clash = true;
                  return Promise.reject('Someone else saved this recap while you were writing, so yours was not saved. Copy your text, then press Cancel to see theirs.');
                }
                return Promise.reject(b && b.error === 'not_saved' ? b.message : '');
              });
            }
            self._gnRecapFor = null;
            return reload('Recap saved.');
          })
          .catch(function (why) { fail(typeof why === 'string' && why ? why : 'The recap didn’t save. Try again.'); });
      } else if (t.hasAttribute('data-gn-entry')) {
        // The entry is made here, then opened where it is written.
        t.disabled = true;
        Chronicle.apiFetch(base + '/entry', { method: 'POST', body: { date: date } })
          .then(function (resp) { return resp.ok ? resp.json() : Promise.reject(); })
          .then(function (r) {
            if (!r || !r.noteId) return Promise.reject();
            window.location.href = '/campaigns/' + encodeURIComponent(self.campaignId) + '/journal/' + encodeURIComponent(r.noteId);
          })
          .catch(function () { t.disabled = false; self.say('Your entry couldn’t be started. Try again.'); });
      } else if (t.hasAttribute('data-gn-link-open')) {
        this._gnLinkFor = sid; this._gnRedrawExtra(sid, '[data-gn-link-q]');
      } else if (t.dataset.gnLinkId) {
        $$('button, input', box).forEach(function (c) { c.disabled = true; });
        Chronicle.apiFetch(base + '/entities', { method: 'POST', body: { entity_id: t.dataset.gnLinkId, role: 'mentioned' } })
          .then(function (resp) {
            if (!resp.ok) return Promise.reject();
            self._gnLinkFor = null;
            return reload('Page linked.');
          })
          .catch(function () { fail('That page could not be linked. Try again.'); });
      } else if (t.dataset.gnUnlink) {
        $$('button, input', box).forEach(function (c) { c.disabled = true; });
        Chronicle.apiFetch(base + '/entities/' + encodeURIComponent(t.dataset.gnUnlink), { method: 'DELETE' })
          .then(function (resp) { return resp.ok ? reload('Page unlinked.') : Promise.reject(); })
          .catch(function () { fail('That page could not be unlinked. Try again.'); });
      }
      return true;
    },

    _gnCheckInClick: function (t, sid, date) {
      var key = sid + '|' + date, st = this._gnChk[key] = this._gnChk[key] || {}, p = this._gnPages[key];
      if (!p || !p.checkIn) return;
      var id = t.dataset.gnEnt, act = t.dataset.gnChk;
      var person = p.checkIn.filter(function (x) { return x.entityId === id; })[0];
      if (t.dataset.gnSeen && person) {
        var state = t.dataset.gnSeen;
        this._gnAnswer(sid, date, [id], state, state === 'seen' ? person.name + ' added to Last seen for this night.' : person.name + ' marked not seen.');
      } else if (act === 'line') {
        st.open = st.open || {};
        st.open[id] = !st.open[id];
        this._gnRedrawExtra(sid, '[data-gn-chk="line"][data-gn-ent="' + id + '"]');
      } else if (act === 'all') {
        st.all = true;
        this._gnRedrawExtra(sid);
      } else if (act === 'rest') {
        var rest = p.checkIn.filter(function (x) { return !x.answer; }).map(function (x) { return x.entityId; });
        this._gnAnswer(sid, date, rest, 'not_seen', 'The rest marked not seen.');
      } else if (act === 'change') {
        st.change = true;
        this._gnRedrawExtra(sid, '[data-gn-seen]');
      } else if (act === 'done') {
        st.change = false;
        this._gnRedrawExtra(sid, '[data-gn-chk="change"]');
      }
    },

    // Redraws every visible copy of a night's answer block (day card and
    // page) from the current data, keeping keyboard focus on the button
    // that was pressed.
    _gnRefresh: function (id, focusSel) {
      var n = this._findNight(id);
      if (!n) { this.refreshWing(); return; }
      var box = this.wingEl.querySelector('.evd[data-ev="' + id + '"]');
      if (box) {
        var tmp = document.createElement('div');
        tmp.innerHTML = this._gnBoxHTML(n, box.classList.contains('hl') ? id : null);
        box.replaceWith(tmp.firstChild);
      }
      if (this.evpEl.classList.contains('open') && this.evpEl.dataset.ev === id) {
        var old = this.evpEl.querySelector('.rsvp[data-gnr]');
        if (old) {
          var t2 = document.createElement('div');
          t2.innerHTML = this._gnRsvpHTML(n, true);
          old.replaceWith(t2.firstChild);
        }
      }
      if (focusSel) {
        var scope = this.evpEl.classList.contains('open') ? this.evpEl : this.wingEl;
        var f = scope.querySelector('.rsvp[data-gnr="' + id + '"] ' + focusSel);
        if (f) f.focus({ preventScroll: true });
      }
    },

    // Applies an answer locally (so the press answers at once), saves it,
    // then reloads the month's nights so counts match the server.
    _gnSave: function (id, change) {
      var self = this, n = this._findNight(id);
      if (!n || !n.mine) return;
      var mine = n.mine, body = {};
      var status = { yes: 'accepted', maybe: 'tentative', no: 'declined' };
      if (change.answer) { mine.answer = change.answer; mine.carried = false; mine.recheck = false; }
      if (!mine.answer) return;
      body.status = status[mine.answer];
      if ('note' in change) { mine.note = change.note; body.note = change.note === '' ? null : change.note; }
      if (n.recurring) body.occurrenceDate = n.date;
      (n.roster || []).forEach(function (a) { if (a.userId === mine.userId) { a.answer = mine.answer; a.note = mine.note; a.carried = false; a.recheck = false; } });
      this._gnRetally(n);
      this._gnRefresh(id, change.answer ? '[data-ans="' + change.answer + '"]' : null);
      Chronicle.apiFetch('/campaigns/' + encodeURIComponent(this.campaignId) + '/sessions/' + encodeURIComponent(n.sessionId) + '/rsvp', { method: 'POST', body: body })
        .then(function (resp) {
          self._announce(resp.ok ? 'Answer saved.' : 'Your answer could not be saved.');
          if (!resp.ok) self._toast('Your answer could not be saved. Try again.');
          return self.fetchNights(self.view.y, self.view.m, { fresh: true });
        })
        // A note being typed meanwhile is left alone; its own save redraws.
        .then(function () { if (self._gnNoteFor !== id) self._gnRefresh(id); self._paintMonth(); })
        .catch(function () { self._toast('Your answer could not be saved. Try again.'); });
    },

    _gnSetCounted: function (id, counted) {
      var self = this, n = this._findNight(id);
      if (!n || !n.mine || !n.canExclude) return;
      n.mine.excluded = !counted;
      (n.roster || []).forEach(function (a) { if (a.userId === n.mine.userId) a.excluded = !counted; });
      this._gnRetally(n);
      this._gnRefresh(id, '[data-gn-count]');
      var body = { excluded: !counted };
      if (n.recurring) body.occurrenceDate = n.date;
      Chronicle.apiFetch('/campaigns/' + encodeURIComponent(this.campaignId) + '/sessions/' + encodeURIComponent(n.sessionId) + '/rsvp-exclude', { method: 'PUT', body: body })
        .then(function (resp) {
          if (!resp.ok) self._toast('That could not be saved. Try again.');
          return self.fetchNights(self.view.y, self.view.m, { fresh: true });
        })
        .then(function () { self._gnRefresh(id); })
        .catch(function () { self._toast('That could not be saved. Try again.'); });
    },

    _gnRetally: function (n) {
      var t = { going: 0, maybe: 0, cant: 0, noAnswer: 0 };
      (n.roster || []).forEach(function (a) {
        if (a.excluded) return;
        if (a.carried || !a.answer) t.noAnswer++;
        else if (a.answer === 'yes') t.going++;
        else if (a.answer === 'maybe') t.maybe++;
        else t.cant++;
      });
      n.tally = t;
    },

    // Handles a press inside a night's answer block, in the day's card or
    // on its page. Returns true when the press was one of these controls.
    _gnHandleClick: function (e) {
      var zone = e.target.closest('[data-gn-zone]');
      if (zone) { this._gnSetZoneMode(zone.dataset.gnZone); return true; }
      var box = e.target.closest('.rsvp[data-gnr]');
      if (!box) return false;
      var id = box.dataset.gnr;
      var ans = e.target.closest('[data-ans]');
      var note = e.target.closest('[data-gn-note]');
      var count = e.target.closest('[data-gn-count]');
      if (ans) this._gnSave(id, { answer: ans.dataset.ans });
      else if (count) this._gnSetCounted(id, count.getAttribute('aria-checked') !== 'true');
      else if (note) {
        var act = note.dataset.gnNote;
        if (act === 'edit') { this._gnNoteFor = id; this._gnRefresh(id, '[data-gn-note-input]'); }
        else if (act === 'cancel') { this._gnNoteFor = null; this._gnRefresh(id); }
        else if (act === 'clear') { this._gnNoteFor = null; this._gnSave(id, { note: '' }); }
        else if (act === 'save') {
          var input = box.querySelector('[data-gn-note-input]');
          this._gnNoteFor = null;
          this._gnSave(id, { note: input ? input.value.trim().slice(0, 140) : '' });
        }
      }
      // Any press inside the block stays inside it: it never opens the page.
      return true;
    },

    // --------------------------------------------------------------
    // Who's free: the hours members painted (the sessions plugin's
    // availability overlay, read one week at a time in the calendar's
    // zone). The Director and co-Directors see one line per player in each
    // day, green where that player is free, with a soft band where everyone
    // is; hovering names them, and a "Best times" box suggests slots.
    // Others see only counts, in a day's card: the overlay itself leaves
    // names out for them.
    // --------------------------------------------------------------
    setShowFree: function (on) {
      var self = this;
      this.showFree = !!on && this.freeDirector;
      try { window.localStorage.setItem(FREE_KEY, this.showFree ? '1' : '0'); } catch (e) { /* this page only */ }
      var go = this.showFree ? this.fetchFreeMonth(this.view.y, this.view.m) : Promise.resolve();
      go.then(function () { self._paintMonth(); self.refreshFreeView(); self.refreshWing(); });
      this._announce(this.showFree ? 'Showing when players are free.' : 'Hiding when players are free.');
    },

    // fetchFreeWeek reads one week (Monday first) and files it by date. A
    // failed read files nothing and is not retried until the page reloads,
    // so a card never asks again in a loop.
    fetchFreeWeek: function (monday) {
      var self = this;
      if (this._freeWeeks[monday]) return this._freeWeeks[monday];
      var url = '/campaigns/' + encodeURIComponent(this.campaignId) + '/availability/overlay?week=' + monday +
        (this.calZone ? '&tz=' + encodeURIComponent(this.calZone) : '');
      this._freeWeeks[monday] = Chronicle.apiFetch(url)
        .then(function (resp) { return resp.ok ? resp.json() : null; })
        .then(function (ov) { if (ov) self._fileFreeWeek(ov); })
        .catch(function () { /* the calendar shows without it */ });
      return this._freeWeeks[monday];
    },

    _fileFreeWeek: function (ov) {
      var self = this, members = Array.isArray(ov.members) ? ov.members : [];
      (ov.days || []).forEach(function (day, i) {
        self.freeByDate[day.date] = {
          total: ov.totalMembers || 0,
          detail: !!ov.includeDetail,
          hours: (day.hours || []).map(function (h) { return h.free || 0; }),
          members: members.map(function (m) {
            return {
              userId: m.userId, name: m.name || 'A player', answered: !!m.hasAnswered,
              // [start, end, best]: a run the player marked as their best
              // time keeps that mark, so the lines can show it apart.
              segs: (m.lanes || []).filter(function (l) { return l.day === i; }).map(function (l) { return [l.start, l.end, l.state === 'preferred']; }),
              // Marked this day off although their usual hours cover it.
              off: (m.offDays || []).indexOf(i) >= 0
            };
          })
        };
      });
    },

    // The weeks a month's days fall in, Monday first.
    _freeMondays: function (y, m) {
      var first = this._realIso(y, m, 1), last = this._realIso(y, m, CalDate.monthDays(this.cal, m - 1, y)), out = [];
      if (!first || !last) return out;
      for (var w = isoMonday(first); w <= last && out.length < 7; w = isoAddDays(w, 7)) out.push(w);
      return out;
    },

    fetchFreeMonth: function (y, m) {
      if (!this.freeCan) return Promise.resolve();
      return Promise.all(this._freeMondays(y, m).map(this.fetchFreeWeek, this));
    },

    _freeOn: function (y, m, d) {
      var iso = this._realIso(y, m, d);
      return iso ? this.freeByDate[iso] || null : null;
    },

    // Runs of hours (start, end hour) where at least k are free.
    _freeRuns: function (hours, k) {
      var runs = [], start = -1;
      for (var h = 0; h <= 24; h++) {
        var ok = h < 24 && k > 0 && (hours[h] || 0) >= k;
        if (ok && start < 0) start = h;
        if (!ok && start >= 0) { runs.push([start, h]); start = -1; }
      }
      return runs;
    },

    // The day's strongest window at least minLen hours long: the most
    // players free, then the longest run. null when nobody is free that long.
    _bestWindow: function (data, minLen) {
      for (var k = data.total; k > 0; k--) {
        var best = null;
        this._freeRuns(data.hours, k).forEach(function (r) {
          if (r[1] - r[0] >= minLen && (!best || r[1] - r[0] > best[1] - best[0])) best = r;
        });
        if (best) return { start: best[0], end: best[1], free: k };
      }
      return null;
    },

    // Who is not free for the whole window, top-of-hour like the server.
    _freeMissing: function (data, w) {
      return data.members.filter(function (mem) {
        for (var h = w.start; h < w.end; h++) {
          var top = h * 60;
          if (!mem.segs.some(function (sg) { return sg[0] <= top && top < sg[1]; })) return true;
        }
        return false;
      });
    },

    // off: the player marked this day off although they are usually free,
    // drawn as a broken line so the DM sees the change, not a blank.
    _lineHTML: function (segs, off) {
      if (off) return '<span class="ln off"></span>';
      return '<span class="ln">' + segs.map(function (sg) {
        return '<b' + (sg[2] ? ' class="p"' : '') + ' style="left:' + (sg[0] / 14.4).toFixed(2) + '%;width:' + ((sg[1] - sg[0]) / 14.4).toFixed(2) + '%"></b>';
      }).join('') + '</span>';
    },

    // The band is "everyone who has painted hours is free": a player who
    // never answered would otherwise hide it on every day of the month.
    _bandHTML: function (data, cls) {
      var k = data.detail ? data.members.filter(function (mem) { return mem.answered; }).length : data.total;
      if (!k) return '';
      return this._freeRuns(data.hours, k).map(function (r) {
        return '<span class="' + cls + '" style="left:' + (r[0] / 0.24).toFixed(2) + '%;width:' + ((r[1] - r[0]) / 0.24).toFixed(2) + '%"></span>';
      }).join('');
    },

    // The lines in a day of the month: the same players in the same order
    // every day, so the rows are learnt once.
    _freeCellHTML: function (y, m, d) {
      if (!this.showFree) return '';
      var data = this._freeOn(y, m, d);
      if (!data || !data.detail || !data.members.length) return '';
      var self = this, rows = data.members.slice(0, 12);
      return '<span class="avl' + (rows.length > 8 ? ' many' : '') + '" data-avl="' + esc(this._realIso(y, m, d)) + '" aria-hidden="true">' +
        this._bandHTML(data, 'fband') + rows.map(function (mem) { return self._lineHTML(mem.segs, mem.off); }).join('') + '</span>';
    },

    _segsWords: function (mem) {
      if (mem.off) return 'off this day, usually free';
      if (!mem.segs.length) return mem.answered ? 'not free' : 'hasn’t painted hours yet';
      if (mem.segs.length === 1 && mem.segs[0][0] === 0 && mem.segs[0][1] >= 1440) return 'free all day';
      return mem.segs.map(function (sg) { return ampm(sg[0]) + ' to ' + ampm(sg[1]) + (sg[2] ? ' (best)' : ''); }).join(', ');
    },

    _freeGlanceHTML: function (iso) {
      var data = this.freeByDate[iso];
      if (!data || !data.detail) return '';
      var self = this;
      return '<div class="gh"><b>' + esc(realDateWords(iso)) + '</b></div>' +
        '<ul class="gfree">' + data.members.map(function (mem) {
          return '<li><span>' + esc(mem.name) + '</span><span>' + esc(self._segsWords(mem)) + '</span></li>';
        }).join('') + '</ul>';
    },

    _windowWords: function (w, iso) {
      var z = zoneAbbr(this.calZone, iso);
      return ampm(w.start * 60) + ' to ' + ampm(w.end * 60) + (z ? ' ' + z : '');
    },

    // "Who's free" in a day's card. The Director sees the lines large, with
    // names; everyone else sees the count and a link to their own hours.
    _freeWingHTML: function (d) {
      if (!this.freeCan) return '';
      var self = this, iso = this._realIso(d.y, d.m, d.d), data = iso ? this.freeByDate[iso] : null;
      if (!data) {
        // Read the week, then redraw this card if it is still open on it.
        var key = dayKey(d.y, d.m, d.d);
        if (iso) this.fetchFreeWeek(isoMonday(iso)).then(function () { if (self.wingFor === key && self.freeByDate[iso]) self._refreshWingOnceOpen(); });
        return '';
      }
      var mine = this._myDayHTML(iso) + '<button type="button" class="lnk" data-pl-mine>Change my usual hours</button>';
      var h = '<div class="sect">Who’s free</div><div class="free">';
      if (!data.total) return h + '<div class="none">Nobody in the campaign yet.</div></div>';
      var all = this._freeRuns(data.hours, data.total)[0], w = all ? { start: all[0], end: all[1], free: data.total } : this._bestWindow(data, 1);
      var summary = !w ? 'Nobody is free this day.'
        : (w.free === data.total ? 'Everyone free ' : w.free + ' of ' + data.total + ' free ') + this._windowWords(w, iso);
      h += '<div class="fsum">' + esc(summary) + '</div>';
      if (data.detail && data.members.length) {
        h += '<div class="flines"><span class="bandwrap" aria-hidden="true">' + this._bandHTML(data, 'band2') + '</span>' + data.members.map(function (mem) {
          return '<div class="fr"><span class="nm">' + esc(mem.name) + '</span>' + self._lineHTML(mem.segs, mem.off) +
            '<span class="sr">' + esc(mem.name + ': ' + self._segsWords(mem)) + '</span></div>';
        }).join('') + '</div><div class="fticks" aria-hidden="true"><span>12am</span><span>6am</span><span>noon</span><span>6pm</span><span>12am</span></div>' + freeLegend(data.members);
      }
      if (w && this.role >= 2 && iso >= this._todayIso() && !this.nightsOnDay(d.y, d.m, d.d).length) {
        if (!(this._planFor && this._planFor.iso === iso)) h += '<button type="button" class="btn sm" data-plan="' + esc(iso) + '" data-plan-at="' + w.start + '"><i class="fa-solid fa-dice-d20"></i> Plan a game night at ' + esc(ampm(w.start * 60)) + '</button>';
      }
      return h + '<div class="fmine">' + mine + '</div></div>';
    },

    // Planning a game night, inside the day's card: a name, the start (in
    // the calendar's zone) and whether it repeats weekly. "More options"
    // carries what is filled in over to the game night editor.
    _planFormHTML: function (iso, startHour) {
      var z = zoneAbbr(this.calZone, iso);
      return '<form class="gnplan" data-plan-form="' + esc(iso) + '">' +
        '<div class="gph"><b>Plan a game night</b><span>' + esc(realDateWords(iso)) + '</span></div>' +
        '<label class="fld"><span>Name</span><input type="text" name="name" value="Game night" maxlength="200" required></label>' +
        '<div class="gprow"><label class="fld"><span>Starts' + (z ? ' (' + esc(z) + ')' : '') + '</span><input type="time" name="time" value="' + pad2(startHour) + ':00" required></label>' +
        '<label class="fld"><span>Repeats</span><select name="repeat"><option value="">Just this day</option><option value="weekly">Every week</option><option value="biweekly">Every 2 weeks</option></select></label></div>' +
        '<p class="gpwarn" role="status">' + esc(this._freeWarn(iso, pad2(startHour) + ':00')) + '</p>' +
        '<p class="gpn">Everyone in the campaign is asked if they can come.</p>' +
        '<div class="gpa"><button type="submit" class="btn sm primary">Plan it</button><button type="button" class="btn sm quiet" data-plan-cancel>Cancel</button>' +
        '<button type="button" class="lnk" data-plan-more>More options</button></div>' +
        '<p class="gperr" role="alert" hidden></p></form>';
    },

    // The plan form, at the top of the day's card, wherever it was opened
    // from: the day's own game night button, Who's free, or the best-times view.
    _planSlotHTML: function (d) {
      var iso = this._realIso(d.y, d.m, d.d);
      return iso && this._planFor && this._planFor.iso === iso ? this._planFormHTML(iso, this._planFor.start) : '';
    },

    // The day's own game night button, an icon in the card's top edge: plan a
    // night on any day from today on, at any time, whoever is free.
    _planIconHTML: function (d) {
      if (!this.showNights || this.role < 2) return '';
      var iso = this._realIso(d.y, d.m, d.d);
      if (!iso || iso < (this._todayIso() || localIso(new Date()))) return '';
      var open = !!(this._planFor && this._planFor.iso === iso);
      return '<button type="button" class="ico gnplanico" data-plan-icon="' + esc(iso) + '" aria-expanded="' + open + '" aria-label="Plan a game night on this day" title="Plan a game night"><span class="gnico" aria-hidden="true"></span></button>';
    },

    // Where planning starts on a day: its best free hour, else 7pm.
    _planStartFor: function (iso) {
      var data = this.freeByDate[iso], w = data && data.total ? this._bestWindow(data, 1) : null;
      return w ? w.start : 19;
    },

    // A warning, never a block: how many people said they're free at the
    // time picked. Empty when everyone is, or when Who's free isn't known.
    _freeWarn: function (iso, hhmm) {
      var data = this.freeByDate && this.freeByDate[iso], hour = parseInt(String(hhmm || '').slice(0, 2), 10);
      if (!data || !data.total || !data.hours || isNaN(hour)) return '';
      var n = data.hours[hour] || 0;
      if (n >= data.total) return '';
      var min = hour * 60 + (parseInt(String(hhmm).slice(3, 5), 10) || 0), at = ampm(min);
      if (!n) return 'Nobody has said they’re free at ' + at + '. You can still plan it.';
      // The Director's view knows who: name them rather than count them.
      if (data.detail && data.members.length) {
        var busy = [], quiet = [];
        data.members.forEach(function (mem) {
          if (!mem.answered) { quiet.push(mem.name); return; }
          var free = !mem.off && mem.segs.some(function (sg) { return sg[0] <= min && min < sg[1]; });
          if (!free) busy.push(mem.name);
        });
        var parts = [];
        if (busy.length) parts.push(nameList(busy) + (busy.length === 1 ? ' isn’t' : ' aren’t') + ' free at ' + at);
        if (quiet.length) parts.push(nameList(quiet) + (quiet.length === 1 ? ' hasn’t' : ' haven’t') + ' given hours');
        if (parts.length) return parts.join(', and ') + '. You can still plan it.';
      }
      return 'Only ' + n + ' of ' + data.total + ' are free at ' + at + '. You can still plan it.';
    },

    // What a planned night sends: the create route's own form fields.
    _planFields: function (iso, f) {
      var out = { name: (f.name || '').trim(), scheduled_date: iso, scheduled_time: f.time || '' };
      if (this.calZone && out.scheduled_time) out.scheduled_tz = this.calZone;
      if (f.repeat === 'weekly' || f.repeat === 'biweekly') { out.is_recurring = '1'; out.recurrence_type = f.repeat; }
      return out;
    },

    _planMore: function (form) {
      if (!form) return;
      var preset = { name: form.elements.name.value, time: form.elements.time.value, repeat: form.elements.repeat.value };
      this._planFor = null;
      this._gnOpenEditor(null, form.dataset.planForm, preset);
    },

    _openPlan: function (iso, startHour) {
      this._planFor = { iso: iso, start: startHour };
      this.refreshWing();
      var name = this.wingEl.querySelector('.gnplan input[name="name"]');
      if (name) { name.focus({ preventScroll: true }); name.select(); name.closest('.gnplan').scrollIntoView({ block: 'nearest' }); }
    },

    _closePlan: function () {
      this._planFor = null;
      var f = this.wingEl.querySelector('.gnplan');
      if (f) f.remove();
      this.refreshWing();
    },

    _submitPlan: function (form) {
      var self = this, iso = form.dataset.planForm, err = form.querySelector('.gperr');
      var fields = this._planFields(iso, { name: form.elements.name.value, time: form.elements.time.value, repeat: form.elements.repeat.value });
      if (!fields.name) { err.textContent = 'Give the game night a name.'; err.hidden = false; return; }
      var body = new FormData();
      Object.keys(fields).forEach(function (k) { body.append(k, fields[k]); });
      $$('button, input, select', form).forEach(function (c) { c.disabled = true; });
      // HX-Request asks the server for its no-redirect answer (204), so the
      // calendar stays where it is.
      Chronicle.apiFetch('/campaigns/' + encodeURIComponent(this.campaignId) + '/sessions', { method: 'POST', body: body, headers: { 'HX-Request': 'true' } })
        .then(function (resp) {
          if (!resp.ok) return resp.json().catch(function () { return {}; }).then(function (j) { return Promise.reject(j && j.error); });
          self._planFor = null;
          form.remove();
          self.say('Game night planned. Everyone has been asked if they can come.');
          return self.fetchNights(self.view.y, self.view.m, { fresh: true }).then(function () { self._paintMonth(); self.refreshWing(); });
        })
        .catch(function (msg) {
          $$('button, input, select', form).forEach(function (c) { c.disabled = false; });
          err.textContent = (typeof msg === 'string' && msg) || 'That game night could not be planned. Try again.';
          err.hidden = false;
        });
    },

    // Opens the game night editor drawer: night to change it, or null and
    // the day for a new one.
    _gnOpenEditor: function (night, iso, preset) {
      if (!window.Chronicle || !Chronicle.calendarGameNight) return;
      if (!night && !iso) return;
      Chronicle.calendarGameNight.open(this, night, iso, preset);
    },

    // "Plan a game night" in a day's card, for the Director team, on any
    // day from today on, whoever is free.
    _gnAddHTML: function (d) {
      if (!this.showNights || this.role < 2) return '';
      var iso = this._realIso(d.y, d.m, d.d);
      if (!iso || iso < (this._todayIso() || localIso(new Date()))) return '';
      var open = this._gnChooseFor === iso;
      return '<button type="button" class="addev" data-gn-choose="' + esc(iso) + '" aria-expanded="' + open + '"><i class="fa-solid fa-dice-d20"></i>Plan a game night</button>' +
        (open ? '<div class="gnchoose" role="group" aria-label="Plan a game night">' +
          '<button type="button" data-gn-new="' + esc(iso) + '"><b>One date</b><small>Set the night and ask who’s coming</small></button>' +
          '<button type="button" data-poll-new="' + esc(iso) + '"><b>Ask about a few dates</b><small>Tap up to five days, then send the poll</small></button></div>' : '');
    },

    // --------------------------------------------------------------
    // Date polls: whoever runs the game asks which of a few dates suit,
    // and members answer here. Each date a poll suggests shows on its day;
    // the day's card is where members answer and where whoever may pick
    // the date plans it, which closes the poll and makes it a game night.
    // --------------------------------------------------------------
    fetchPolls: function () {
      var self = this;
      if (!this.showNights) return Promise.resolve([]);
      var q = this.calZone ? '?tz=' + encodeURIComponent(this.calZone) : '';
      return Chronicle.apiFetch('/campaigns/' + encodeURIComponent(this.campaignId) + '/proposals/open' + q)
        .then(function (resp) { return resp.ok ? resp.json() : null; })
        .then(function (list) { if (Array.isArray(list)) self.polls = list; return self.polls; })
        .catch(function () { return self.polls; });
    },

    _pollsLoaded: function () {
      if (!this._pollsRead) this._pollsRead = this.fetchPolls();
      return this._pollsRead;
    },

    _pollId: function (p, o) { return 'poll:' + p.id + ':' + o.id; },

    // Each {p, o} whose suggested date is this day.
    pollsOnDay: function (y, m, d) {
      var iso = this.showNights ? this._realIso(y, m, d) : '', out = [];
      if (!iso) return out;
      (this.polls || []).forEach(function (p) {
        (p.options || []).forEach(function (o) { if (o.date === iso) out.push({ p: p, o: o }); });
      });
      return out;
    },

    _pollFind: function (id) {
      var parts = String(id).split(':'), hit = null;
      (this.polls || []).forEach(function (p) {
        if (p.id !== parts[1]) return;
        (p.options || []).forEach(function (o) { if (o.id === parts[2]) hit = { p: p, o: o }; });
      });
      return hit;
    },

    _pollTally: function (p, o) {
      var none = Math.max(0, (p.members || 0) - o.yes - o.maybe - o.no);
      return o.yes + ' can · ' + o.maybe + ' maybe · ' + o.no + ' can’t' + (none ? ' · ' + none + ' no answer yet' : '');
    },

    // The date most can make so far: most yeses, then fewest can'ts, then
    // the soonest. null until someone has said yes.
    _pollBest: function (p) {
      var best = null;
      (p.options || []).forEach(function (o) {
        if (!o.yes) return;
        if (!best || o.yes > best.yes || (o.yes === best.yes && o.no < best.no)) best = o;
      });
      return best;
    },

    _pollWhen: function (p, o) {
      var z = zoneAbbr(p.tz, o.date);
      return o.timeLabel + (z ? ' ' + z : '');
    },

    _pollBoxHTML: function (p, o, highlightId) {
      var self = this, id = this._pollId(p, o), past = o.date < this._todayIso(), best = this._pollBest(p);
      var h = '<div class="evd pollb' + (highlightId === id ? ' hl' : '') + '" data-ev="' + esc(id) + '">' +
        '<div class="evh"><span class="ric"><i class="fa-solid fa-square-poll-vertical"></i></span><span class="qt0">' + esc(p.title) + '</span></div>' +
        '<div class="evm"><span class="mi">' + esc(this._pollWhen(p, o)) + '</span><span class="mi">Asked by ' + esc(p.askedBy) + '</span></div>';
      if (p.note) h += '<p class="brief">' + esc(p.note) + '</p>';
      h += '<div class="rsvp">';
      if (past) h += '<div class="rnote">This date has passed.</div>';
      else {
        h += '<div class="rq">Can you make this date?</div><div class="seg3" role="group" aria-label="' + esc('Your answer for ' + p.title + ', ' + realDateWords(o.date)) + '">' +
          ['yes', 'maybe', 'no'].map(function (x) {
            return '<button type="button" data-poll-ans="' + x + '" aria-pressed="' + (o.mine === x) + '">' + { yes: 'Can make it', maybe: 'Maybe', no: 'Can’t' }[x] + '</button>';
          }).join('') + '</div>';
      }
      h += '<div class="rcount">' + esc(this._pollTally(p, o)) + (best === o ? ' · <b>most can make this one</b>' : '') + '</div>';
      var others = (p.options || []).filter(function (x) { return x.id !== o.id; });
      if (others.length) {
        h += '<div class="plother"><span>Other dates:</span>' + others.map(function (x) {
          return '<button type="button" class="plchip" data-poll-go="' + esc(self._pollId(p, x)) + '">' + esc(realDateWords(x.date)) +
            (best === x ? ' <b>· most can</b>' : '') + '</button>';
        }).join('') + '</div>';
      }
      if (p.canPick && !past) {
        h += this._pollPicking === id
          ? '<div class="plpick ask"><span>This closes the poll and plans a game night on ' + esc(realDateWords(o.date)) + '. Everyone is asked if they can come.</span>' +
            '<span class="plpa"><button type="button" class="btn sm primary" data-poll-pick-yes>Plan it</button><button type="button" class="btn sm quiet" data-poll-pick-no>Not yet</button></span></div>'
          : '<div class="plpick"><span>Only those running the game see this.</span><button type="button" class="btn sm primary" data-poll-pick>Pick this date</button></div>';
      }
      return h + '</div></div>';
    },

    // Clicks inside a poll's box in the day card. Returns true when the
    // click was in one, so it never opens the event page.
    _pollClick: function (e) {
      var box = e.target.closest('.pollb');
      if (!box) return false;
      var hit = this._pollFind(box.dataset.ev);
      if (!hit) return true;
      var ans = e.target.closest('[data-poll-ans]');
      if (ans) { this._pollVote(hit.p, hit.o, ans.dataset.pollAns); return true; }
      var go = e.target.closest('[data-poll-go]');
      if (go) {
        var to = this._pollFind(go.dataset.pollGo);
        if (to) this._openPollDate(to.o.date, go.dataset.pollGo);
        return true;
      }
      if (e.target.closest('[data-poll-pick]')) { this._pollPicking = box.dataset.ev; this.refreshWing(); return true; }
      if (e.target.closest('[data-poll-pick-no]')) { this._pollPicking = null; this.refreshWing(); return true; }
      if (e.target.closest('[data-poll-pick-yes]')) { this._pollPick(hit.p, hit.o, e.target.closest('.plpick')); return true; }
      return true;
    },

    _pollVote: function (p, o, ans) {
      var self = this, prev = o.mine || '';
      if (prev === ans) return;
      var bump = function (a, by) { if (a === 'yes') o.yes += by; else if (a === 'maybe') o.maybe += by; else if (a === 'no') o.no += by; };
      var redraw = function () { self.refreshWing(); self._paintMonth(); };
      bump(prev, -1); bump(ans, 1); o.mine = ans;
      redraw();
      Chronicle.apiFetch('/campaigns/' + encodeURIComponent(this.campaignId) + '/proposals/' + encodeURIComponent(p.id) + '/options/' + encodeURIComponent(o.id) + '/respond',
        { method: 'POST', body: { response: ans } })
        .then(function (resp) {
          if (!resp.ok) return resp.json().catch(function () { return {}; }).then(function (j) { return Promise.reject(j && j.error); });
          self._announce('Answer saved.');
          self.loadWaiting();
        })
        .catch(function (msg) {
          // A later answer already replaced this one; it has its own save.
          if (o.mine !== ans) return;
          bump(ans, -1); bump(prev, 1); o.mine = prev;
          redraw();
          self.say((typeof msg === 'string' && msg) || 'Your answer could not be saved. Try again.');
        });
    },

    // Picking a date closes the poll and plans the night in the calendar's
    // zone, so it lands on the day the poll showed.
    _pollPick: function (p, o, row) {
      var self = this, q = this.calZone ? '?tz=' + encodeURIComponent(this.calZone) : '';
      if (row) $$('button', row).forEach(function (b) { b.disabled = true; });
      Chronicle.apiFetch('/campaigns/' + encodeURIComponent(this.campaignId) + '/proposals/' + encodeURIComponent(p.id) + '/confirm' + q,
        { method: 'POST', body: { optionId: o.id } })
        .then(function (resp) {
          if (!resp.ok) return resp.json().catch(function () { return {}; }).then(function (j) { return Promise.reject(j && j.error); });
          self._pollPicking = null;
          self.polls = (self.polls || []).filter(function (x) { return x.id !== p.id; });
          self.say('Game night planned for ' + realDateWords(o.date) + '. Everyone has been asked if they can come.');
          self.loadWaiting();
          return self.reloadNights(o.date);
        })
        .catch(function (msg) {
          if (row && row.isConnected) $$('button', row).forEach(function (b) { b.disabled = false; });
          self.say((typeof msg === 'string' && msg) || 'That date could not be picked. Try again.');
        });
    },

    // Opens a real date's day card with one poll date picked out.
    _openPollDate: function (iso, id) {
      var self = this, p = iso.split('-'), y = +p[0], m = +p[1], d = +p[2];
      if (this.view.y !== y || this.view.m !== m) { this.view = { y: y, m: m }; this.renderMonth(); }
      return Promise.all([this.fetchNights(y, m), this._pollsLoaded()]).then(function () {
        self._paintMonth();
        self.openWing(dayKey(y, m, d), id || null);
      });
    },

    // A link to a poll (the bell, an email, Coming up) opens on the day the
    // server named. A poll that has closed since opens that day plainly:
    // its picked date is a game night there.
    _openPollLink: function (t) {
      var self = this;
      return this._pollsLoaded().then(function () {
        var hit = null;
        (self.polls || []).forEach(function (p) {
          if (p.id !== t.poll) return;
          (p.options || []).forEach(function (o) { if (!hit && o.date === t.date) hit = { p: p, o: o }; });
          // The link's date can be a day off when it was worked out in the
          // member's own zone; the poll's next date is the honest landing.
          if (!hit && self._pollLanding(p)) hit = { p: p, o: self._pollLanding(p) };
        });
        if (!hit && !t.date) return null;
        if (!hit) self.say('That date poll is closed.');
        return self._openPollDate(hit ? hit.o.date : t.date, hit ? self._pollId(hit.p, hit.o) : null);
      });
    },

    // The date a poll opens on from the waiting list: its next date, or its
    // first once all have passed.
    _pollLanding: function (p) {
      var today = this._todayIso(), opts = p.options || [];
      return opts.filter(function (o) { return o.date >= today; })[0] || opts[0] || null;
    },

    // Starting a poll: the days are tapped on the calendar itself, up to
    // five, while a bar above the month holds the name and start time.
    _pollStart: function (dates, startMin) {
      var today = this._todayIso();
      this._pollDraft = { dates: (dates || []).filter(function (d) { return d >= today; }).slice(0, 5).sort() };
      var self = this;
      this.closeAllPanels();
      var bar = $('#cal5-pollbar', this.el);
      bar.innerHTML = this._pollBarHTML(startMin == null ? 19 * 60 : startMin);
      bar.hidden = false;
      this.calEl.classList.add('picking');
      this._pollPaintPicks();
      var t = bar.querySelector('input[name="title"]');
      if (t) { t.focus({ preventScroll: true }); t.select(); }
      bar.scrollIntoView({ block: 'nearest' });
      if (!this._pollDraft.dates.length) self._announce('Tap up to five days on the calendar.');
    },

    _pollBarHTML: function (startMin) {
      var z = zoneAbbr(this.calZone, this._pollDraft.dates[0] || this._todayIso());
      return '<form class="pbar" data-poll-form>' +
        '<div class="gph"><b>Ask about a few dates</b><span>Tap up to five days on the calendar. Tap one again to take it off.</span></div>' +
        '<div class="pbdates">' + this._pollDatesHTML() + '</div>' +
        '<div class="gprow"><label class="fld"><span>Name</span><input type="text" name="title" value="Game night" maxlength="200" required></label>' +
        '<label class="fld"><span>Starts' + (z ? ' (' + esc(z) + ')' : '') + '</span><input type="time" name="time" value="' + pad2(Math.floor(startMin / 60) % 24) + ':' + pad2(startMin % 60) + '" required></label></div>' +
        '<p class="gpn">Everyone in the campaign is asked which dates they can make, here and by email.</p>' +
        '<div class="gpa"><button type="submit" class="btn sm primary">Send the poll</button><button type="button" class="btn sm quiet" data-poll-cancel>Cancel</button></div>' +
        '<p class="gperr" role="alert" hidden></p></form>';
    },

    _pollDatesHTML: function () {
      var dates = this._pollDraft ? this._pollDraft.dates : [];
      if (!dates.length) return '<span class="none">No days picked yet.</span>';
      return dates.map(function (iso) {
        return '<button type="button" class="plchip" data-poll-drop="' + esc(iso) + '">' + esc(realDateWords(iso)) + ' <i class="fa-solid fa-xmark" aria-hidden="true"></i><span class="sr">Take it off</span></button>';
      }).join('');
    },

    _pollPaintPicks: function () {
      var picked = {};
      ((this._pollDraft && this._pollDraft.dates) || []).forEach(function (d) { picked[d] = true; });
      var self = this;
      $$('.day[data-key]', this.stageEl).forEach(function (btn) {
        var k = parseDayKey(btn.dataset.key), on = !!picked[self._realIso(k.y, k.m, k.d)];
        btn.classList.toggle('ppick', on);
        if (self._pollDraft) btn.setAttribute('aria-pressed', String(on)); else btn.removeAttribute('aria-pressed');
      });
    },

    _pollToggle: function (key) {
      var k = parseDayKey(key), iso = this._realIso(k.y, k.m, k.d), dates = this._pollDraft.dates, at = dates.indexOf(iso);
      if (!iso) return;
      if (at >= 0) dates.splice(at, 1);
      else if (iso < this._todayIso()) { this.say('That day has passed.'); return; }
      else if (dates.length >= 5) { this.say('A poll can ask about five days at most.'); return; }
      else { dates.push(iso); dates.sort(); }
      $('#cal5-pollbar .pbdates', this.el).innerHTML = this._pollDatesHTML();
      this._pollPaintPicks();
      this._announce(at >= 0 ? realDateWords(iso) + ' taken off.' : realDateWords(iso) + ' added.');
    },

    _pollEnd: function () {
      this._pollDraft = null;
      var bar = $('#cal5-pollbar', this.el);
      bar.hidden = true;
      bar.innerHTML = '';
      this.calEl.classList.remove('picking');
      this._pollPaintPicks();
    },

    _pollSubmit: function (form) {
      var self = this, err = form.querySelector('.gperr'), dates = this._pollDraft.dates.slice();
      var title = form.elements.title.value.trim(), hm = (form.elements.time.value || '').split(':');
      var fail = function (msg) { err.textContent = msg; err.hidden = false; };
      if (!dates.length) return fail('Tap at least one day on the calendar.');
      if (!title) return fail('Give the poll a name.');
      if (hm.length < 2) return fail('Set a start time.');
      var start = (+hm[0]) * 60 + (+hm[1]), end = Math.min(1440, start + 240);
      var tz = this.calZone;
      if (!tz) { try { tz = Intl.DateTimeFormat().resolvedOptions().timeZone; } catch (e) { tz = 'UTC'; } }
      $$('button, input', form).forEach(function (c) { c.disabled = true; });
      Chronicle.apiFetch('/campaigns/' + encodeURIComponent(this.campaignId) + '/proposals', {
        method: 'POST',
        body: { title: title, note: '', tz: tz, options: dates.map(function (d) { return { date: d, startMinute: start, endMinute: end }; }) },
      })
        .then(function (resp) {
          if (!resp.ok) return resp.json().catch(function () { return {}; }).then(function (j) { return Promise.reject(j && j.error); });
          return resp.json();
        })
        .then(function (res) {
          self._pollEnd();
          self.say('Date poll sent. Everyone has been asked which days they can make.');
          self._pollsRead = self.fetchPolls();
          return self._pollsRead.then(function () {
            var p = (self.polls || []).filter(function (x) { return x.id === (res && res.id); })[0];
            return self._openPollDate(dates[0], p && p.options[0] ? self._pollId(p, p.options[0]) : null);
          });
        })
        .catch(function (msg) {
          $$('button, input', form).forEach(function (c) { c.disabled = false; });
          fail((typeof msg === 'string' && msg) || 'The poll could not be sent. Try again.');
        });
    },

    // reloadNights re-reads game nights after one is planned, changed or
    // cancelled. A change to a series reaches every month, so every month's
    // copy is dropped. On a real-world calendar the day card of iso (the
    // night's day) opens, so the result is in view.
    reloadNights: function (iso) {
      var self = this, openId = this.evpEl.classList.contains('open') ? this.evpEl.dataset.ev : '';
      this.nightsByMonth = {};
      this._gnPages = {};
      var target = null;
      if (iso && /^\d{4}-\d{2}-\d{2}$/.test(iso) && CalDate.usesRealTime(this.cal)) {
        var p = iso.split('-');
        target = { y: +p[0], m: +p[1], d: +p[2] };
        if (target.y !== this.view.y || target.m !== this.view.m) { this.view = { y: target.y, m: target.m }; this.renderMonth(); }
      }
      return this.fetchNights(this.view.y, this.view.m, { fresh: true }).then(function () {
        self._paintMonth();
        if (target && !self.anyPanelOpen()) { self.openWing(dayKey(target.y, target.m, target.d)); return; }
        if (self.wingFor) self.refreshWing();
        if (openId) {
          var n = self._findNight(openId);
          if (n) self.evpEl.innerHTML = self._gnPageHTML(n); else self.closeEventDetail();
        }
      });
    },

    // The real today: the real-world calendar's own date, or on a world
    // calendar the real day its today stands for.
    _todayIso: function () {
      var c = this.cal;
      if (CalDate.usesRealTime(c)) return c.current_year + '-' + pad2(c.current_month) + '-' + pad2(c.current_day);
      return this._anchor ? new Date(this._anchor.ms).toISOString().slice(0, 10) : '';
    },

    // Every day left in the month with a window of at least three hours,
    // each with its strongest window.
    _bestCandidates: function (y, m) {
      var out = [], today = this._todayIso(), last = CalDate.monthDays(this.cal, m - 1, y);
      for (var d = 1; d <= last; d++) {
        var iso = this._realIso(y, m, d), data = iso && this.freeByDate[iso];
        if (!data || !data.detail || iso < today) continue;
        var w = this._bestWindow(data, 3);
        if (w) out.push({ y: y, m: m, d: d, iso: iso, w: w, data: data, wd: new Date(iso + 'T12:00:00Z').getUTCDay() });
      }
      return out;
    },

    // How strong each weekday is across the month: the players free in its
    // best window, averaged over all of that weekday's days left, so a day
    // that is strong every week outranks one strong date among weak ones.
    _weekdayStrength: function (cands) {
      var sum = {}, n = {};
      cands.forEach(function (c) { sum[c.wd] = (sum[c.wd] || 0) + c.w.free; n[c.wd] = (n[c.wd] || 0) + 1; });
      var out = {};
      Object.keys(sum).forEach(function (k) { out[k] = sum[k] / n[k]; });
      return out;
    },

    // The three strongest slots of at least three hours left in the month:
    // most players first; then the window's length, counted only up to a
    // game night's four hours, so a whole free weekday never beats an
    // evening everyone can make; then the weekday that is strongest week
    // after week; then the soonest.
    bestTimes: function (y, m) {
      var cands = this._bestCandidates(y, m), str = this._weekdayStrength(cands);
      function len(c) { return Math.min(4, c.w.end - c.w.start); }
      cands.sort(function (a, b) {
        return (b.w.free - a.w.free) || (len(b) - len(a)) || ((str[b.wd] || 0) - (str[a.wd] || 0)) || (a.iso < b.iso ? -1 : a.iso > b.iso ? 1 : 0);
      });
      return cands.slice(0, 3);
    },

    // The weekday that is best overall, when the list of dates hides it:
    // a weekday that shows on most weeks but loses some dates to someone
    // who is away (often a player free every other week). Says who is
    // missing on which dates, so the shading and the list agree. null when
    // the list already leads with it, or no weekday stands out.
    bestWeekday: function (y, m) {
      var self = this, cands = this._bestCandidates(y, m), str = this._weekdayStrength(cands), top = this.bestTimes(y, m);
      // Only a weekday seen on two or more dates can be best "overall".
      var wd = null;
      Object.keys(str).forEach(function (k) {
        if (cands.filter(function (c) { return String(c.wd) === k; }).length < 2) return;
        if (wd == null || str[k] > str[wd]) wd = k;
      });
      if (wd == null) return null;
      var days = cands.filter(function (c) { return String(c.wd) === String(wd); });
      var bestFree = Math.max.apply(null, days.map(function (c) { return c.w.free; }));
      var weak = days.filter(function (c) { return c.w.free < bestFree; });
      var listed = top.filter(function (c) { return String(c.wd) === String(wd); }).length;
      if (listed >= Math.min(2, days.length) && !weak.length) return null;
      var strong = days.filter(function (c) { return c.w.free === bestFree; })[0];
      var away = {};
      weak.forEach(function (c) {
        self._freeMissing(c.data, strong.w).forEach(function (mem) {
          if (self._freeMissing(strong.data, strong.w).some(function (x) { return x.userId === mem.userId; })) return;
          (away[mem.name] = away[mem.name] || []).push(realDateWords(c.iso).replace(/^\w+ /, ''));
        });
      });
      var name = new Date(strong.iso + 'T12:00:00Z').toLocaleDateString('en-US', { weekday: 'long', timeZone: 'UTC' });
      return {
        weekday: name, window: strong.w, iso: strong.iso,
        away: Object.keys(away).map(function (k) { return { name: k, dates: away[k] }; })
      };
    },

    // --------------------------------------------------------------
    // The Who's free view: a panel over the month, opened from the
    // header, so everything about free hours stays inside the calendar
    // wherever it is shown. The Director gets Best times, who still has
    // to give hours (with a reminder), the switch for the lines on the
    // days and the way to the full planner; a player gets their own
    // hours, with the button that gives or changes them, and how many
    // are free at each game night this month.
    // --------------------------------------------------------------
    openFreeView: function () {
      var self = this, btn = $('#cal5-freebtn', this.el);
      if (!this.freeCan || !btn) return;
      if (this.wingFor) this.closeWing({ quiet: true });
      this.fvEl.innerHTML = this._fvHTML();
      growOpen(this.fvEl, btn, this.calEl, { center: true });
      btn.setAttribute('aria-expanded', 'true');
      this._updateScrim();
      this.fvEl.focus({ preventScroll: true });
      var reads = [this.fetchFreeMonth(this.view.y, this.view.m), this.fetchAnswers()];
      if (!this.freeDirector) reads.push(this.fetchMine(), this.fetchAway());
      Promise.all(reads).then(function () { self.refreshFreeView(); });
    },

    closeFreeView: function () {
      if (!this.fvEl.classList.contains('open')) return;
      var btn = $('#cal5-freebtn', this.el);
      if (btn) btn.setAttribute('aria-expanded', 'false');
      growClose(this.fvEl, btn).then(this._updateScrim.bind(this));
    },

    refreshFreeView: function () {
      if (!this.fvEl || !this.fvEl.classList.contains('open')) return;
      var body = this.fvEl.querySelector('.fvbody'), top = body ? body.scrollTop : 0;
      this.fvEl.innerHTML = this._fvHTML();
      body = this.fvEl.querySelector('.fvbody');
      if (body) body.scrollTop = top;
    },

    // --------------------------------------------------------------
    // Which zone are your hours in? Hours saved under a zone other than the
    // viewer's own (their account's, or failing that their browser's) are
    // asked about once: the boxes may have been meant in their own clock,
    // in which case the Director sees them shifted. A strip at the top of
    // the calendar names the hours in the viewer's clock; the hours panel
    // carries all three answers.
    // --------------------------------------------------------------
    _zoneAsk: function () {
      var mine = this.mine, to = mine && (mine.accountTz || browserZone());
      if (!mine || !mine.answered || mine.zoneConfirmed || !mine.tz || !to || to === mine.tz) return null;
      var blocks = mine.blocks || [];
      if (!blocks.length) return null;
      var now = Date.now(), shift;
      try { shift = zoneOffsetMin(to, now) - zoneOffsetMin(mine.tz, now); } catch (e) { return null; }
      if (!shift) return null;
      // The start most of their days share, and those days.
      var byStart = {};
      blocks.forEach(function (b) { (byStart[b.startMinute] = byStart[b.startMinute] || []).push(b); });
      var start = +Object.keys(byStart).sort(function (a, b) { return byStart[b].length - byStart[a].length || a - b; })[0];
      var group = byStart[start], ends = {}, days = {};
      group.forEach(function (b) { ends[b.endMinute] = 1; days[b.dayOfWeek] = 1; });
      var end = Object.keys(ends).length === 1 ? group[0].endMinute : null;
      var d = Object.keys(days).map(Number).sort(), part = start < 720 ? 'mornings' : start < 1020 ? 'afternoons' : 'evenings';
      var names = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday'];
      var when = d.join() === '1,2,3,4,5' ? 'weekday ' + part
        : d.join() === '0,6' ? 'weekend ' + part
        : d.length === 1 ? names[d[0]] + ' ' + part
        : part + ' on ' + d.length + ' days';
      var wrap = function (m) { return ((m % 1440) + 1440) % 1440; };
      var say = function (m) { m = wrap(m); return m === 720 ? 'noon' : m === 0 ? 'midnight' : ampm(m); };
      var seen = say(start + shift) + (end != null ? ' to ' + say(end + shift) : '');
      return { from: mine.tz, to: to, when: when, start: say(start), seen: seen };
    },

    _zoneCheck: function () {
      var self = this;
      if (!this.freeCan) return;
      this.fetchMine().then(function () { self._paintZoneStrip(); });
    },

    _zoneSkipKey: function () { return 'chronicle.calendar.zoneNotNow.' + this.campaignId; },

    _paintZoneStrip: function () {
      var el = this.el.querySelector('#cal5-zstrip');
      if (!el) return;
      var a = this._zoneAsk(), skipped = false;
      try { skipped = window.sessionStorage.getItem(this._zoneSkipKey()) === '1'; } catch (e) { /* asked again */ }
      if (!a || skipped) { el.hidden = true; el.innerHTML = ''; return; }
      var self = this, city = zoneCity(a.to);
      var who = this.role >= ROLE_OWNER ? 'Your calendar shows' : 'The ' + Chronicle.gmTerm() + ' sees';
      el.innerHTML = '<div><b>Are your hours in ' + esc(city) + ' time?</b>' +
        '<p>You painted ' + esc(a.when) + ' from ' + esc(a.start) + ', saved as ' + esc(zoneCity(a.from)) + ' time. ' + esc(who) + ' that as ' + esc(a.seen) + '.</p></div>' +
        '<div class="zacts"><button type="button" class="btn sm primary" data-zone-answer="relabel">Yes, ' + esc(city) + ' time</button>' +
        '<button type="button" class="btn sm" data-zone-more>Other answers</button>' +
        '<button type="button" class="btn sm quiet" data-zone-later>Not now</button></div>';
      el.hidden = false;
      if (!el._wired) {
        el._wired = true;
        el.addEventListener('click', function (e) {
          var t = e.target.closest('button');
          if (!t) return;
          if (t.hasAttribute('data-zone-later')) {
            try { window.sessionStorage.setItem(self._zoneSkipKey(), '1'); } catch (er) { /* this view only */ }
            self._paintZoneStrip();
          } else if (t.hasAttribute('data-zone-more')) {
            self.openPlanner({ paint: true });
          } else if (t.dataset.zoneAnswer) {
            self._zoneAnswer(t.dataset.zoneAnswer, t);
          }
        });
      }
    },

    // The three answers, at the top of the viewer's hours.
    _zoneAskHTML: function () {
      var a = this._zoneAsk();
      if (!a) return '';
      var city = zoneCity(a.to), from = zoneCity(a.from);
      return '<div class="zask" role="group" aria-labelledby="cal5-zaskh"><b id="cal5-zaskh">Which time zone are these hours in?</b>' +
        '<p>They were saved as ' + esc(from) + ' time, but you’re set to ' + esc(city) + '. Your ' + esc(a.when) + ' read as ' + esc(a.seen) + ' ' + esc(city) + ' time.</p>' +
        '<div class="zch">' +
          '<button type="button" class="rec" data-zone-answer="relabel"><span class="t">' + esc(city) + ' time: keep my boxes</span><span class="s">Your ' + esc(a.when) + ' stay from ' + esc(a.start) + ', now in ' + esc(city) + ' time</span></button>' +
          '<button type="button" data-zone-answer="convert"><span class="t">They were ' + esc(from) + ': convert them to ' + esc(city) + '</span><span class="s">The boxes move to ' + esc(a.seen) + '</span></button>' +
          '<button type="button" data-zone-answer="keep"><span class="t">Keep ' + esc(from) + '</span><span class="s">Nothing changes</span></button>' +
        '</div></div>';
    },

    _zoneAnswer: function (mode, btn) {
      var self = this, a = this._zoneAsk();
      if (!a || this._zoneBusy) return;
      this._zoneBusy = true;
      if (btn) btn.disabled = true;
      Chronicle.apiFetch('/campaigns/' + encodeURIComponent(this.campaignId) + '/availability/mine/zone', { method: 'POST', body: { mode: mode, tz: a.to } })
        .then(function (resp) {
          if (!resp.ok) return Promise.reject();
          // Everything that read the old hours reads them again.
          self._minePromise = null;
          self._freeWeeks = {};
          self.freeByDate = {};
          return self.fetchMine();
        })
        .then(function () {
          self._zoneBusy = false;
          self._paintZoneStrip();
          if (self.plannerOpen()) { self._plLoadGrid(); self.refreshPlanner(); }
          self.fetchFreeMonth(self.view.y, self.view.m).then(function () { self._paintMonth(); self.refreshWing(); });
          self.say(mode === 'keep' ? 'Your hours stay in ' + zoneCity(a.from) + ' time.' : 'Your hours are now in ' + zoneCity(a.to) + ' time.');
        })
        .catch(function () {
          self._zoneBusy = false;
          if (btn) btn.disabled = false;
          self.say('That could not be saved. Try again.');
        });
    },

    // The viewer's own painted hours (the Availability page's pattern),
    // read once per page; a player's view says whether they have given
    // them yet.
    fetchMine: function () {
      var self = this;
      if (this._minePromise) return this._minePromise;
      this._minePromise = Chronicle.apiFetch('/campaigns/' + encodeURIComponent(this.campaignId) + '/availability/mine')
        .then(function (resp) { return resp.ok ? resp.json() : null; })
        .then(function (mine) { self.mine = mine; })
        .catch(function () { self.mine = null; });
      return this._minePromise;
    },

    // fetchMyDays loads (once) the viewer's own one-day changes. Returns a
    // Promise.
    fetchMyDays: function (o) {
      var self = this;
      if (this._myDaysPromise && !(o && o.fresh)) return this._myDaysPromise;
      this._myDaysPromise = Chronicle.apiFetch('/campaigns/' + encodeURIComponent(this.campaignId) + '/availability/exceptions')
        .then(function (resp) { return resp.ok ? resp.json() : []; })
        .then(function (list) { self.myDays = Array.isArray(list) ? list : []; })
        .catch(function () { self.myDays = self.myDays || []; });
      return this._myDaysPromise;
    },

    // How the viewer's own hours read on one day: their usual hours, a
    // different window, or not at all. A day changed on the Availability
    // page into something more than one window reads as "changed".
    _myDayState: function (iso) {
      var rows = (this.myDays || []).filter(function (x) { return x.onDate === iso; });
      if (!rows.length) return { mode: 'usual' };
      if (rows.length === 1 && rows[0].state === 'unavailable' && rows[0].startMinute === 0 && rows[0].endMinute >= 1440) return { mode: 'cant' };
      var free = rows.filter(function (x) { return x.state !== 'unavailable'; });
      if (rows.length === 1 && free.length === 1) return { mode: 'diff', start: free[0].startMinute, end: free[0].endMinute };
      return { mode: 'diff', start: free.length ? free[0].startMinute : 18 * 60, end: free.length ? free[0].endMinute : 22 * 60, mixed: true };
    },

    // "Your hours this day" in a day's card, with the one-day change: keep
    // the usual hours, play a different window, or not play at all. The
    // change is the Availability page's own (a day's exceptions), in the
    // member's zone.
    _myDayHTML: function (iso) {
      var self = this;
      if (!iso || iso < (this._todayIso() || localIso(new Date()))) return '';
      // The member's zone comes with their hours, so both are read first.
      if (!this.myDays || this.mine === undefined) {
        Promise.all([this.fetchMyDays(), this.fetchMine()]).then(function () { if (self.wingFor) self.refreshWing(); });
        return '';
      }
      var st = this._myDayState(iso), zone = (this.mine && this.mine.tz) || browserZone() || '';
      var words = st.mode === 'usual' ? 'Your usual hours' : st.mode === 'cant' ? 'You can’t play' : (st.mixed ? 'Changed, starting ' : '') + ampm(st.start) + ' to ' + ampm(st.end % 1440);
      if (this._myDayFor !== iso) {
        return '<div class="myday"><span>This day: <b>' + esc(words) + '</b></span><button type="button" class="lnk" data-myday-edit="' + esc(iso) + '">Change this day</button></div>';
      }
      var f = this._myDayForm || st;
      var modes = [['usual', 'Usual hours'], ['diff', 'Different this day'], ['cant', 'Can’t play']];
      var hhmm = function (min) { min = min % 1440; return pad2(Math.floor(min / 60)) + ':' + pad2(min % 60); };
      // A form, so the card stays open around it (see _mvOffHandler).
      return '<form class="myday edit" data-myday="' + esc(iso) + '"><b>Your hours on ' + esc(realDateWords(iso)) + '</b>' +
        '<div class="segs" role="group" aria-label="Your hours this day">' + modes.map(function (o) {
          return '<button type="button" data-myday-mode="' + o[0] + '" aria-pressed="' + (f.mode === o[0]) + '">' + o[1] + '</button>';
        }).join('') + '</div>' +
        (f.mode === 'diff' ? '<div class="gprow"><label class="fld"><span>From</span><input type="time" step="1800" data-myday-from value="' + hhmm(f.start == null ? 18 * 60 : f.start) + '"></label>' +
          '<label class="fld"><span>To</span><input type="time" step="1800" data-myday-to value="' + hhmm(f.end == null ? 22 * 60 : f.end) + '"></label></div>' : '') +
        (zone ? '<p class="gpn">In ' + esc(zone.replace(/_/g, ' ')) + ' time. Only this day changes.</p>' : '<p class="gpn">Only this day changes.</p>') +
        '<p class="gperr" role="alert" hidden></p>' +
        '<div class="gpa"><button type="button" class="btn sm primary" data-myday-save>Save</button><button type="button" class="btn sm quiet" data-myday-cancel>Cancel</button></div></form>';
    },

    // Redraws just the one-day block: the card won't redraw around a form.
    _myDayRedraw: function (iso, focusSel) {
      var old = this.wingEl.querySelector('.myday');
      if (!old) { this.refreshWing(); return; }
      var tmp = document.createElement('div');
      tmp.innerHTML = this._myDayHTML(iso);
      var next = tmp.firstChild;
      if (next) old.replaceWith(next); else old.remove();
      var f = focusSel && next && next.querySelector(focusSel);
      if (f) f.focus({ preventScroll: true });
    },

    _myDayRead: function (box) {
      var f = this._myDayForm, from = box.querySelector('[data-myday-from]'), to = box.querySelector('[data-myday-to]');
      var mins = function (v) { var p = (v || '').split(':'); return p.length === 2 ? (+p[0]) * 60 + (+p[1]) : null; };
      if (from) f.start = mins(from.value);
      if (to) { f.end = mins(to.value); if (f.end === 0) f.end = 1440; }
    },

    // Wing presses on the one-day change. Returns true when handled.
    _myDayClick: function (e) {
      var self = this, edit = e.target.closest('[data-myday-edit]');
      if (edit) {
        this._myDayFor = edit.dataset.mydayEdit;
        var st = this._myDayState(this._myDayFor);
        this._myDayForm = { mode: st.mode, start: st.start, end: st.end };
        this._myDayRedraw(this._myDayFor, '[aria-pressed="true"]');
        return true;
      }
      var box = e.target.closest('[data-myday]');
      if (!box) return false;
      var mode = e.target.closest('[data-myday-mode]');
      if (mode) { this._myDayRead(box); this._myDayForm.mode = mode.dataset.mydayMode; this._myDayRedraw(box.dataset.myday, '[aria-pressed="true"]'); return true; }
      if (e.target.closest('[data-myday-cancel]')) { var was = box.dataset.myday; this._myDayFor = null; this._myDayForm = null; this._myDayRedraw(was, '[data-myday-edit]'); return true; }
      if (!e.target.closest('[data-myday-save]')) return true;
      this._myDayRead(box);
      var f = this._myDayForm, iso = box.dataset.myday, err = box.querySelector('.gperr'), blocks = [];
      if (f.mode === 'cant') blocks = [{ startMinute: 0, endMinute: 1440, state: 'unavailable' }];
      else if (f.mode === 'diff') {
        if (f.start == null || f.end == null || f.end <= f.start) { err.textContent = 'The end has to be after the start.'; err.hidden = false; return true; }
        blocks = [{ startMinute: f.start, endMinute: f.end, state: 'available' }];
      }
      var zone = (this.mine && this.mine.tz) || browserZone() || 'UTC';
      $$('button, input', box).forEach(function (c) { c.disabled = true; });
      Chronicle.apiFetch('/campaigns/' + encodeURIComponent(this.campaignId) + '/availability/exceptions', { method: 'PUT', body: { onDate: iso, tz: zone, blocks: blocks } })
        .then(function (resp) {
          if (!resp.ok) return resp.json().catch(function () { return {}; }).then(function (j) { return Promise.reject(j && j.error); });
          self._myDayFor = null;
          self._myDayForm = null;
          self._myDayRedraw(iso);
          // Everyone's lines include this viewer's, so the weeks are read again.
          self._freeWeeks = {};
          self.freeByDate = {};
          return self.fetchMyDays({ fresh: true }).then(function () {
            self.say('Saved. Only ' + realDateWords(iso) + ' changed.');
            return Promise.all([self.fetchFreeWeek(isoMonday(iso)), self.fetchFreeMonth(self.view.y, self.view.m)]);
          }).then(function () { self._paintMonth(); self.refreshWing(); });
        })
        .catch(function (msg) {
          $$('button, input', box).forEach(function (c) { c.disabled = false; });
          err.textContent = (typeof msg === 'string' && msg) || 'That day didn’t save. Try again.';
          err.hidden = false;
        });
      return true;
    },

    _availURL: function (tab) {
      return '/campaigns/' + encodeURIComponent(this.campaignId) + '/availability' + (tab ? '?tab=' + tab : '');
    },

    _fvHTML: function () {
      var y = this.view.y, m = this.view.m, monthName = ((this.cal.months || [])[m - 1] || {}).name || '';
      var sub = [monthName + ' ' + y, this.calZone ? 'times in ' + zoneAbbr(this.calZone, y + '-' + pad2(m) + '-15') : ''].filter(Boolean).join(' · ');
      return '<div class="grab" aria-hidden="true"></div>' +
        '<div class="mvcrease"><div class="crease"><span class="mvt">Who’s free</span><span class="mvsub">' + esc(sub) + '</span><button type="button" class="x" data-close aria-label="Close">✕</button></div></div>' +
        '<div class="fvbody">' + (this.freeDirector ? this._fvDirectorHTML(y, m, monthName) : this._fvPlayerHTML(y, m)) + '</div>';
    },

    // The month's roster as the overlay names it: everyone, in the same
    // order as the lines, and whether each has painted hours. null until
    // a week has been read.
    _freeRoster: function (y, m) {
      for (var d = 1; d <= CalDate.monthDays(this.cal, m - 1, y); d++) {
        var data = this._freeOn(y, m, d);
        if (data && data.detail) return data.members.map(function (mem) { return { userId: mem.userId, name: mem.name, answered: mem.answered }; });
      }
      return null;
    },

    _fvDirectorHTML: function (y, m, monthName) {
      var self = this, slots = this.bestTimes(y, m), roster = this._freeRoster(y, m);
      var h = '<section class="fvsec fvbest"><h4>Best times' + (monthName ? ' in ' + esc(monthName) : '') + '</h4>';
      if (!roster) h += '<p class="none">Loading who’s free…</p>';
      else if (!slots.length) h += '<p class="none">No three-hour slot left this month when most players are free.</p>';
      else h += '<ul class="slots">' + slots.map(function (s) {
        var night = self.nightsOnDay(s.y, s.m, s.d)[0], missing = self._freeMissing(s.data, s.w);
        var who = s.w.free === s.data.total ? 'All ' + s.data.total + ' free' : s.w.free + ' of ' + s.data.total + ' free';
        if (missing.length && missing.length <= 2) who += ' · ' + missing.map(function (mem) { return mem.name + (mem.answered ? ' away' : ' hasn’t painted hours'); }).join(', ');
        if (night) who += ' · already a game night';
        var act = night ? '<button type="button" class="btn sm" data-best-open="' + esc(dayKey(s.y, s.m, s.d)) + '" data-best-night="' + esc(self._gnId(night)) + '">Open</button>'
          : (self.role >= 2 ? '<button type="button" class="btn sm" data-best-open="' + esc(dayKey(s.y, s.m, s.d)) + '" data-best-plan="' + esc(s.iso) + '" data-plan-at="' + s.w.start + '"><i class="fa-solid fa-dice-d20"></i> Plan it</button>'
            : '<button type="button" class="btn sm" data-best-open="' + esc(dayKey(s.y, s.m, s.d)) + '">Open</button>');
        return '<li><span><b>' + esc(realDateWords(s.iso)) + '</b>, ' + esc(self._windowWords(s.w, s.iso)) + '<small>' + esc(who) + '</small></span>' + act + '</li>';
      }).join('') + '</ul>';
      // Two or more open best times can go to the players as a date poll.
      var open = slots.filter(function (s) { return !self.nightsOnDay(s.y, s.m, s.d).length; });
      if (open.length > 1 && this.role >= 2) {
        h += '<button type="button" class="btn sm fvpoll" data-best-poll="' + esc(open.map(function (s) { return s.iso; }).join(',')) + '" data-plan-at="' + open[0].w.start + '">' +
          '<i class="fa-solid fa-square-poll-vertical"></i> Ask the players about these days</button>';
      }
      var wk = roster ? this.bestWeekday(y, m) : null;
      if (wk) {
        h += '<p class="fvwk"><b>' + esc(wk.weekday) + 's</b> are best overall, ' + esc(this._windowWords(wk.window, wk.iso)) + '.' +
          (wk.away.length ? ' ' + wk.away.map(function (a) { return esc(a.name) + ' is away ' + esc(listWords(a.dates)); }).join('. ') + '.' : '') + '</p>';
      }
      h += '</section><section class="fvsec fvwho"><h4>Players</h4>';
      if (roster) h += this._fvRosterHTML(roster);
      h += '</section><section class="fvsec fvfoot">' +
        '<label class="fvsw"><input type="checkbox" role="switch" data-fv-lines' + (this.showFree ? ' checked' : '') + '><span class="fvtrk" aria-hidden="true"></span><span>Show who’s free on the days</span></label>' +
        '<span class="fvlinks"><button type="button" class="lnk" data-fv-planner="mine">Change my hours</button><button type="button" class="btn sm" data-fv-planner="team"><i class="fa-solid fa-up-right-and-down-left-from-center"></i> Open the full planner</button></span></section>';
      return h;
    },

    // The Director's players: each one's state, with a reminder for that
    // one player, and the ask that has everyone confirm their times. After
    // an ask, a player's state is whether they have confirmed since.
    _fvRosterHTML: function (roster) {
      var self = this, ans = this.answers || {}, asked = ans.askedAt || '', byId = {};
      (ans.members || []).forEach(function (a) { byId[a.userId] = a; });
      var done = 0, askedOf = 0, silent = 0;
      var rows = roster.map(function (mem) {
        var a = byId[mem.userId] || {}, st, cls;
        var conf = !!(asked && a.answeredAt && a.answeredAt >= asked);
        if (!mem.answered) { st = 'No hours yet'; cls = 'wait'; silent++; }
        else if (asked) { st = conf ? 'Confirmed' : 'Not confirmed yet'; cls = conf ? 'ok' : 'wait'; }
        else { st = 'Hours given'; cls = 'ok'; }
        if (asked && mem.userId !== self.userId) { askedOf++; if (conf) done++; }
        var sent = self._reminded && self._reminded[mem.userId];
        var act = mem.userId === self.userId ? '<span class="fvme">You</span>'
          : '<button type="button" class="ib fvbell" data-remind="' + esc(mem.userId) + '"' + (sent ? ' disabled' : '') + ' aria-label="' + esc((sent ? 'Reminded ' : 'Remind ') + mem.name) + '" title="' + esc(sent ? 'Reminded' : 'Remind ' + mem.name + ' to check their times') + '"><i class="fa-solid ' + (sent ? 'fa-check' : 'fa-bell') + '"></i></button>';
        return '<li><span class="nm">' + esc(mem.name) + '</span><span class="' + cls + '">' + st + '</span>' + act + '</li>';
      });
      var h = '<ul class="fvroster">' + rows.join('') + '</ul>';
      h += '<div class="fvask">';
      if (asked) {
        h += '<p><b>' + done + ' of ' + askedOf + '</b> confirmed since you asked on ' + esc(realDateWords(asked.slice(0, 10)).replace(/^\w+ /, '')) + '.</p>';
      } else {
        h += '<p>Ask everyone to check their times are still right, on the site and by email.</p>';
      }
      h += '<span class="fvaskb"><button type="button" class="btn sm" data-ask-confirm><i class="fa-solid fa-clipboard-check"></i> ' + (asked ? 'Ask again' : 'Ask everyone to confirm') + '</button>' +
        (silent ? '<button type="button" class="btn sm quiet" data-best-nudge><i class="fa-solid fa-bell"></i> Remind ' + (silent === 1 ? 'the 1 without hours' : 'the ' + silent + ' without hours') + '</button>' : '') + '</span></div>';
      return h;
    },

    fetchAnswers: function (fresh) {
      var self = this;
      if (this._answersPromise && !fresh) return this._answersPromise;
      this._answersPromise = Chronicle.apiFetch('/campaigns/' + encodeURIComponent(this.campaignId) + '/availability/answers')
        .then(function (resp) { return resp.ok ? resp.json() : null; })
        .then(function (a) { self.answers = a || { members: [], askedAt: '' }; })
        .catch(function () { self.answers = self.answers || { members: [], askedAt: '' }; });
      return this._answersPromise;
    },

    // The player's side of an ask: the DM asked, their hours are saved, and
    // they have not confirmed since.
    _confirmDue: function () {
      var a = this.answers || {}, mine = this.mine;
      return !!(a.askedAt && mine && mine.answered && !(mine.answeredAt && mine.answeredAt >= a.askedAt));
    },

    // --- Away: whole days a player can't play, set ahead of time ---------
    // Stored as the Availability page's own days off, one per date; read
    // back here as stretches of consecutive days.
    fetchAway: function (fresh) {
      var self = this;
      if (this._awayPromise && !fresh) return this._awayPromise;
      this._awayPromise = Chronicle.apiFetch('/campaigns/' + encodeURIComponent(this.campaignId) + '/availability/exceptions')
        .then(function (resp) { return resp.ok ? resp.json() : []; })
        .then(function (list) { self.away = awayStretches(Array.isArray(list) ? list : [], self._todayIso() || localIso(new Date())); })
        .catch(function () { self.away = self.away || []; });
      return this._awayPromise;
    },

    _awayHTML: function () {
      var away = this.away, h = '<div class="fvaway"><h5>Away</h5>';
      if (away === undefined) return h + '<p class="none">Loading…</p></div>';
      if (away.length) {
        h += '<ul class="fvawl">' + away.map(function (a) {
          var words = a.from === a.to ? realDateWords(a.from) : realDateWords(a.from) + ' to ' + realDateWords(a.to);
          return '<li><span>' + esc(words) + '</span><button type="button" class="lnk" data-away-clear="' + esc(a.from + '_' + a.to) + '" aria-label="' + esc('Clear away ' + words) + '">Clear</button></li>';
        }).join('') + '</ul>';
      }
      if (this._awayForm) {
        var f = this._awayForm;
        h += '<form class="fvawf" data-away-form novalidate>' +
          '<label class="fld"><span>First day</span><input type="date" name="from" value="' + esc(f.from) + '" required></label>' +
          '<label class="fld"><span>Last day</span><input type="date" name="to" value="' + esc(f.to) + '" required></label>' +
          '<p class="gperr" role="alert"' + (f.error ? '' : ' hidden') + '>' + esc(f.error || '') + '</p>' +
          '<span class="fvawa"><button type="submit" class="btn sm primary">Mark me away</button><button type="button" class="btn sm quiet" data-away-cancel>Cancel</button></span></form>';
      } else {
        h += (away.length ? '' : '<p class="fnote">Going somewhere? Mark the days and game nights and Best times leave you out.</p>') +
          '<button type="button" class="btn sm" data-away-new><i class="fa-solid fa-plane"></i> I’m away…</button>';
      }
      return h + '</div>';
    },

    // A press on any of the time tools in the Who's free view or the
    // planner's My hours. Returns true when it handled the press.
    _timeToolClick: function (e, redraw) {
      var self = this, t = e.target, base = '/campaigns/' + encodeURIComponent(this.campaignId) + '/availability';
      var remind = t.closest('[data-remind]');
      if (remind) {
        remind.disabled = true;
        Chronicle.apiFetch(base + '/nudge', { method: 'POST', body: { userId: remind.dataset.remind } })
          .then(function (resp) { return resp.ok ? resp.json() : Promise.reject(); })
          .then(function (res) {
            self._reminded = self._reminded || {};
            self._reminded[remind.dataset.remind] = true;
            self.say('Reminded ' + ((res && res.notified || [])[0] || 'them') + ' to check their times.');
            redraw();
          })
          .catch(function () { remind.disabled = false; self.say('That reminder could not be sent. Try again.'); });
        return true;
      }
      var ask = t.closest('[data-ask-confirm]');
      if (ask) {
        ask.disabled = true;
        Chronicle.apiFetch(base + '/nudge', { method: 'POST', body: { ask: 'confirm' } })
          .then(function (resp) { return resp.ok ? resp.json() : Promise.reject(); })
          .then(function (res) {
            var n = (res && res.notified || []).length;
            self.say(n ? 'Asked ' + n + (n === 1 ? ' player' : ' players') + ' to confirm their times.' : 'There is nobody to ask yet.');
            return self.fetchAnswers(true);
          })
          .then(redraw)
          .catch(function () { ask.disabled = false; self.say('That ask could not be sent. Try again.'); });
        return true;
      }
      var conf = t.closest('[data-confirm-mine]');
      if (conf) {
        conf.disabled = true;
        Chronicle.apiFetch(base + '/confirm', { method: 'POST' })
          .then(function (resp) { return resp.ok ? resp.json() : Promise.reject(); })
          .then(function () {
            if (self.mine) self.mine.answeredAt = new Date().toISOString().replace(/\.\d+Z$/, 'Z');
            self.say('Thanks. Your times are confirmed.');
            redraw();
          })
          .catch(function () { conf.disabled = false; self.say('That could not be saved. Try again.'); });
        return true;
      }
      if (t.closest('[data-away-new]')) {
        var from = this._todayIso() || localIso(new Date());
        this._awayForm = { from: from, to: isoAddDays(from, 6) };
        redraw();
        var first = this._awayFocus(); if (first) first.focus();
        return true;
      }
      if (t.closest('[data-away-cancel]')) { this._awayForm = null; redraw(); return true; }
      var clear = t.closest('[data-away-clear]');
      if (clear) {
        var p = clear.dataset.awayClear.split('_');
        clear.disabled = true;
        this._awaySend('/away/clear', 'POST', p[0], p[1]).then(function (err) {
          if (err) { clear.disabled = false; self.say(err); return; }
          self.say('Cleared. Those days follow your usual hours again.');
          redraw();
        });
        return true;
      }
      return false;
    },

    // An away form left open holds its panel against a stray press outside,
    // and says why. Returns true when it held.
    _awayHolds: function (redraw) {
      if (!this._awayForm) return false;
      var root = this.plannerOpen() ? this.plEl : this.fvEl, form = root && root.querySelector('[data-away-form]');
      if (form) { this._awayForm.from = form.elements.from.value; this._awayForm.to = form.elements.to.value; }
      this._awayForm.error = 'You haven’t marked these days yet. Press Mark me away, or Cancel.';
      redraw();
      return true;
    },

    _awayFocus: function () {
      var root = this.plannerOpen() ? this.plEl : this.fvEl;
      return root && root.querySelector('[data-away-form] input');
    },

    _awaySubmit: function (form, redraw) {
      var self = this, from = form.elements.from.value, to = form.elements.to.value;
      var bad = !/^\d{4}-\d{2}-\d{2}$/.test(from) || !/^\d{4}-\d{2}-\d{2}$/.test(to) ? 'Pick the first and last day.' : to < from ? 'The last day can’t be before the first.' : '';
      if (bad) { this._awayForm = { from: from, to: to, error: bad }; redraw(); return; }
      form.querySelector('[type="submit"]').disabled = true;
      this._awaySend('/away', 'PUT', from, to).then(function (err) {
        if (err) { self._awayForm = { from: from, to: to, error: err }; redraw(); return; }
        self._awayForm = null;
        self.say('Marked away ' + realDateWords(from) + (to !== from ? ' to ' + realDateWords(to) : '') + '.');
        redraw();
      });
    },

    // Writes or clears a stretch, then rereads what it changes: the
    // player's own days off and the free hours of the weeks shown.
    _awaySend: function (path, method, from, to) {
      var self = this, zone = (this.mine && this.mine.tz) || browserZone() || 'UTC';
      return Chronicle.apiFetch('/campaigns/' + encodeURIComponent(this.campaignId) + '/availability' + path, { method: method, body: { from: from, to: to, tz: zone } })
        .then(function (resp) {
          if (!resp.ok) return resp.json().then(function (j) { return (j && j.error) || 'That could not be saved.'; }, function () { return 'That could not be saved.'; });
          self.freeByDate = {};
          self._freeWeeks = {};
          return Promise.all([self.fetchAway(true), self.fetchFreeMonth(self.view.y, self.view.m)]).then(function () {
            if (self.showFree) self._paintMonth();
            return '';
          });
        })
        .catch(function () { return 'Could not reach Chronicle. Try again.'; });
    },

    _fvPlayerHTML: function (y, m) {
      var self = this, mine = this.mine, h = '<section class="fvsec fvmine"><h4>Your hours</h4>';
      if (mine === undefined) h += '<p class="none">Loading your hours…</p>';
      else if (!mine || !mine.answered) {
        h += '<p class="fvlead">You haven’t given your hours yet. The ' + Chronicle.gmTerm() + ' uses them to pick game nights.</p>' +
          '<button type="button" class="btn fvgo" data-fv-planner="mine"><i class="fa-solid fa-user-pen"></i> Give my hours</button>';
      } else {
        if (this._confirmDue()) h += '<p class="fvdue"><i class="fa-solid fa-clipboard-check"></i> The ' + Chronicle.gmTerm() + ' asked everyone to check their times are still right.</p>';
        h += this._mineWeekHTML(mine) + '<span class="fvmb">' +
          (this._confirmDue() ? '<button type="button" class="btn sm primary" data-confirm-mine><i class="fa-solid fa-check"></i> My times are still right</button>' : '') +
          '<button type="button" class="btn sm" data-fv-planner="mine"><i class="fa-solid fa-user-pen"></i> Change my hours</button></span>';
      }
      h += this._awayHTML();
      h += '</section><section class="fvsec fvnights"><h4>Game nights this month</h4>';
      var today = this._todayIso(), rows = [];
      for (var d = 1; d <= CalDate.monthDays(this.cal, m - 1, y); d++) {
        this.nightsOnDay(y, m, d).forEach(function (n) {
          if (n.date < today || n.played) return;
          var data = self.freeByDate[n.date], hr = /^\d{2}:\d{2}$/.test(n.time || '') ? parseInt(n.time, 10) : -1;
          var count = data && data.total && hr >= 0 ? (data.hours[hr] || 0) + ' of ' + data.total + ' free at ' + ampm(hr * 60) : '';
          rows.push('<li><button type="button" class="fvn" data-best-open="' + esc(dayKey(y, m, d)) + '" data-best-night="' + esc(self._gnId(n)) + '"><b>' + esc(realDateWords(n.date)) + '</b><span>' + esc(n.name) + '</span><small>' + esc(count) + '</small></button></li>');
        });
      }
      h += rows.length ? '<ul class="fvnl">' + rows.join('') + '</ul>' : '<p class="none">No game nights left this month.</p>';
      return h + '<p class="fnote">Click any day for how many are free that day.</p></section>';
    },

    // A player's week as they painted it, one line a day, Monday first, in
    // the zone they painted it in.
    _mineWeekHTML: function (mine) {
      var names = ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun'], dows = [1, 2, 3, 4, 5, 6, 0], self = this;
      var blocks = Array.isArray(mine.blocks) ? mine.blocks : [];
      return '<div class="flines">' + dows.map(function (dw, i) {
        var segs = blocks.filter(function (b) { return b.dayOfWeek === dw; }).map(function (b) { return [b.startMinute, b.endMinute]; });
        return '<div class="fr"><span class="nm">' + names[i] + '</span>' + self._lineHTML(segs) + '</div>';
      }).join('') + '</div><div class="fticks" aria-hidden="true"><span>12am</span><span>6am</span><span>noon</span><span>6pm</span><span>12am</span></div>' +
        (mine.tz ? '<p class="fnote">' + esc(this._repeatWords(blocks)) + ', in ' + esc(mine.tz.replace(/_/g, ' ')) + ' time.</p>' : '');
    },

    // How a member's weekly hours repeat, in words.
    _repeatWords: function (blocks) {
      var skip = 0, alt = false;
      blocks.forEach(function (b) { if (isSkipCadence(b.weekCadence)) skip = b.weekCadence; else if (b.weekCadence === 1 || b.weekCadence === 2) alt = true; });
      if (skip) return 'Repeats every week except ' + skipWeekWords(skip) + ' of each month';
      return alt ? 'Two weeks that take turns' : 'Repeats every week';
    },

    // --------------------------------------------------------------
    // The full planner: a drawer out of the calendar's right edge, like
    // the full event editor, so the whole of Who's free stays inside the
    // calendar. The Director sees a week of everyone's hours, day by day,
    // the month's game nights with who is coming, Best times and the
    // players; anyone can paint their own weekly hours here, which is the
    // Availability page's every-week pattern (alternating weeks and
    // one-off days stay on that page, and are kept as they are).
    // --------------------------------------------------------------
    openPlanner: function (o) {
      var self = this;
      o = o || {};
      if (!this.freeCan) return;
      var back = document.activeElement;
      this.closeAllPanels({ instant: true });
      if (!this.plEl) {
        var dock = this.dockEl;
        this.plScrim = $('.dscrim', dock);
        if (!this.plScrim) { this.plScrim = document.createElement('div'); this.plScrim.className = 'dscrim'; dock.appendChild(this.plScrim); }
        this.plEl = document.createElement('aside');
        this.plEl.className = 'drawer ded fvd';
        this.plEl.setAttribute('role', 'dialog');
        this.plEl.setAttribute('aria-label', 'Who’s free');
        this.plEl.tabIndex = -1;
        dock.appendChild(this.plEl);
        this.plEl.addEventListener('click', function (e) { self._plClick(e); });
        this.plEl.addEventListener('submit', function (e) {
          var form = e.target.closest('[data-away-form]');
          if (!form) return;
          e.preventDefault();
          self._awaySubmit(form, function () { self.refreshPlanner(); });
        });
        this.plEl.addEventListener('pointerdown', function (e) { self._paintStart(e); });
        this.plEl.addEventListener('pointerover', function (e) { self._paintMove(e); });
        this._plUp = function () { self._paintEnd(); };
        document.addEventListener('pointerup', this._plUp);
        this.plScrim.addEventListener('click', function () { if (self.plannerOpen() && !self._awayHolds(function () { self.refreshPlanner(); })) self.closePlanner(); });
      }
      this._plBack = back;
      this._plWeek = this._plWeek || isoMonday(this._todayIso() || (this.view.y + '-' + pad2(this.view.m) + '-01'));
      this._plPaint = o.paint || !this.freeDirector;
      this.plEl.innerHTML = this._plHTML();
      this.plEl.classList.add('open');
      this.dockEl.classList.add('on');
      setTimeout(function () { self.plEl.focus({ preventScroll: true }); }, reducedMotion() ? 20 : 260);
      var reads = [this.fetchFreeWeek(this._plWeek), this.fetchFreeMonth(this.view.y, this.view.m), this.fetchMine(), this.fetchAnswers(), this.fetchAway()];
      Promise.all(reads).then(function () { self._plLoadGrid(); self.refreshPlanner(); });
    },

    plannerOpen: function () { return !!(this.plEl && this.plEl.classList.contains('open')); },

    closePlanner: function (quiet) {
      if (!this.plannerOpen()) return;
      this.plEl.classList.remove('open');
      this.dockEl.classList.remove('on');
      this._painting = null;
      if (!quiet && this._plBack && this._plBack.isConnected) this._plBack.focus({ preventScroll: true });
    },

    refreshPlanner: function () {
      if (!this.plannerOpen()) return;
      var body = this.plEl.querySelector('.dbody'), top = body ? body.scrollTop : 0;
      this.plEl.innerHTML = this._plHTML();
      body = this.plEl.querySelector('.dbody');
      if (body) body.scrollTop = top;
    },

    _plWeekWords: function (monday) {
      var a = realDateWords(monday), b = realDateWords(isoAddDays(monday, 6));
      return a.replace(/^\w+ /, '') + ' – ' + b.replace(/^\w+ /, '');
    },

    _plHTML: function () {
      var dir = this.freeDirector, paint = this._plPaint;
      var tabs = dir ? '<div class="rseg fvtabs" role="tablist"><button type="button" role="tab" data-pl-tab="team" aria-pressed="' + !paint + '">Everyone</button>' +
        '<button type="button" role="tab" data-pl-tab="mine" aria-pressed="' + !!paint + '">My hours</button></div>' : '';
      return '<div class="crease"><span id="cal5-pltitle">Who’s free</span>' + tabs + '<button type="button" class="x" data-pl-close aria-label="Close">✕</button></div>' +
        '<div class="dbody">' + (paint ? this._plMineHTML() : this._plTeamHTML()) + '</div>';
    },

    _plTeamHTML: function () {
      var self = this, monday = this._plWeek, y = this.view.y, m = this.view.m, monthName = ((this.cal.months || [])[m - 1] || {}).name || '';
      var h = '<section class="dsec"><div class="plweek"><button type="button" class="ib" data-pl-week="-1" aria-label="Previous week"><i class="fa-solid fa-chevron-left"></i></button>' +
        '<h4>Week of ' + esc(this._plWeekWords(monday)) + '</h4><button type="button" class="ib" data-pl-week="1" aria-label="Next week"><i class="fa-solid fa-chevron-right"></i></button></div>';
      var any = false;
      for (var i = 0; i < 7; i++) {
        var iso = isoAddDays(monday, i), data = this.freeByDate[iso];
        if (!data || !data.detail) continue;
        any = true;
        var all = this._freeRuns(data.hours, data.members.filter(function (mem) { return mem.answered; }).length)[0];
        var w = all ? { start: all[0], end: all[1], free: data.total } : this._bestWindow(data, 1);
        var p = iso.split('-'), key = dayKey(+p[0], +p[1], +p[2]);
        h += '<div class="plday"><div class="pldh"><button type="button" class="lnk" data-pl-day="' + esc(key) + '"><b>' + esc(realDateWords(iso)) + '</b></button>' +
          '<span>' + esc(!w ? 'Nobody free' : (w.free === data.total ? 'Everyone ' : w.free + ' of ' + data.total + ' ') + this._windowWords(w, iso)) + '</span></div>' +
          '<div class="flines"><span class="bandwrap" aria-hidden="true">' + this._bandHTML(data, 'band2') + '</span>' + data.members.map(function (mem) {
            return '<div class="fr"><span class="nm">' + esc(mem.name) + '</span>' + self._lineHTML(mem.segs, mem.off) + '<span class="sr">' + esc(mem.name + ': ' + self._segsWords(mem)) + '</span></div>';
          }).join('') + '</div></div>';
      }
      if (!any) h += '<p class="none">Loading who’s free…</p>';
      else h += '<div class="fticks pltk" aria-hidden="true"><span>12am</span><span>6am</span><span>noon</span><span>6pm</span><span>12am</span></div>' + FREE_LEGEND;
      h += '</section>';
      // The month's game nights, with who is coming to each.
      var nights = [], today = this._todayIso();
      for (var d = 1; d <= CalDate.monthDays(this.cal, m - 1, y); d++) {
        this.nightsOnDay(y, m, d).forEach(function (n) { if (n.date >= today && !n.played) nights.push({ n: n, key: dayKey(y, m, d) }); });
      }
      h += '<section class="dsec"><h4>Game nights in ' + esc(monthName) + '</h4>';
      h += nights.length ? '<ul class="plnights">' + nights.map(function (x) {
        var n = x.n, t = n.tally || {};
        return '<li><button type="button" class="plnb" data-pl-day="' + esc(x.key) + '" data-pl-night="' + esc(self._gnId(n)) + '"><b>' + esc(realDateWords(n.date)) + '</b> · ' + esc(n.name) +
          '<small>' + (t.going || 0) + ' going · ' + (t.maybe || 0) + ' maybe · ' + (t.cant || 0) + ' can’t · ' + (t.noAnswer || 0) + ' no answer</small></button>' + self._gnChipsHTML(n) + '</li>';
      }).join('') + '</ul>' : '<p class="none">No game nights left this month.</p>';
      h += '</section>';
      // Best times and the players, as in the quick view.
      var quick = this._fvDirectorHTML(y, m, monthName).replace(/<section class="fvsec fvfoot">[\s\S]*$/, '');
      h += '<div class="plquick">' + quick + '</div>';
      h += '<section class="dsec plfoot"><label class="fvsw"><input type="checkbox" role="switch" data-fv-lines' + (this.showFree ? ' checked' : '') + '><span class="fvtrk" aria-hidden="true"></span><span>Show who’s free on the days</span></label>' +
        '<a class="lnk" href="' + esc(this._availURL('overlay')) + '">Date polls</a></section>';
      return h;
    },

    // --- Painting your own weekly hours ---------------------------------
    // Three grids, one per week cadence (0 every week, 1 and 2 the two
    // alternating weeks), each [col 0..6, Monday first][hour 0..23] =
    // '' | available | preferred, the Availability page's layers at the same
    // one-hour grain. Alternating mode paints grids 1 and 2; otherwise
    // grid 0. Every-week hours in a member who also has alternating ones
    // apply on both weeks, so they are painted into both. One week a month
    // off paints grid 0 too and saves it with the monthly cadence.
    _plLoadGrid: function () {
      var mine = this.mine || {}, grids = { 0: emptyWeekGrid(), 1: emptyWeekGrid(), 2: emptyWeekGrid() };
      var blocks = mine.blocks || [];
      var alt = blocks.some(function (b) { return b.weekCadence === 1 || b.weekCadence === 2; });
      var skip = 0;
      blocks.forEach(function (b) { if (isSkipCadence(b.weekCadence)) skip = b.weekCadence; });
      blocks.forEach(function (b) {
        var cad = b.weekCadence === 1 || b.weekCadence === 2 ? b.weekCadence : 0;
        var targets = alt && cad === 0 ? [1, 2] : [cad];
        var col = (b.dayOfWeek + 6) % 7;
        targets.forEach(function (g) {
          for (var hh = Math.floor(b.startMinute / 60); hh < Math.ceil(b.endMinute / 60) && hh < 24; hh++) grids[g][col][hh] = b.state || 'available';
        });
      });
      this._plGrids = grids;
      this._plMode = alt ? 'alt' : skip ? 'month' : 'week';
      this._plSkip = skip || 12;
      this._plTool = this._plTool || 'available';
      this._plDirty = false;
    },

    _plBlocks: function () {
      var g = this._plGrids;
      if (this._plMode === 'alt') return weekGridBlocks(g[1], 1).concat(weekGridBlocks(g[2], 2));
      return weekGridBlocks(g[0], this._plMode === 'month' ? this._plSkip : 0);
    },

    // Switching to alternating weeks starts both weeks from the usual
    // hours; switching back keeps the first week's hours as the usual ones.
    // Every week and one week a month off share the one usual week.
    _plSetMode: function (mode) {
      if (mode === this._plMode) return;
      var g = this._plGrids;
      if (mode === 'alt') {
        if (weekGridEmpty(g[1]) && weekGridEmpty(g[2])) { g[1] = copyWeekGrid(g[0]); g[2] = copyWeekGrid(g[0]); }
      } else if (this._plMode === 'alt' && weekGridEmpty(g[0])) {
        g[0] = copyWeekGrid(g[1]);
      }
      this._plMode = mode;
      this._plDirty = true;
      this._plStatus = '';
      this.refreshPlanner();
    },

    _plGridHTML: function (g, label) {
      // An alternating week starts on Sunday (the server counts the weeks
      // from a Sunday), so its grid does too.
      var names = ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun'], order = g === 0 ? [0, 1, 2, 3, 4, 5, 6] : [6, 0, 1, 2, 3, 4, 5];
      var grid = this._plGrids[g];
      var h = '<div class="plgrid" role="grid" aria-label="' + esc(label) + '"><div class="plgh" aria-hidden="true"><span></span><span>12am</span><span>6am</span><span>noon</span><span>6pm</span></div>';
      order.forEach(function (c) {
        h += '<div class="plrow" role="row"><span class="nm">' + names[c] + '</span><span class="plcells">';
        for (var hr = 0; hr < 24; hr++) {
          var st = grid[c][hr];
          h += '<button type="button" class="plc" role="gridcell" data-g="' + g + '" data-c="' + c + '" data-h="' + hr + '" data-st="' + st + '" aria-label="' + names[c] + ' ' + ampm(hr * 60) + (st ? ', ' + (st === 'preferred' ? 'best' : 'free') : '') + '"></button>';
        }
        h += '</span></div>';
      });
      return h + '</div>';
    },

    _plMineHTML: function () {
      if (!this._plGrids) return '<section class="dsec"><p class="none">Loading your hours…</p></section>';
      var self = this, zone = (this.mine && this.mine.tz) || browserZone() || '', mode = this._plMode, alt = mode === 'alt';
      var tools = [['available', 'Free'], ['preferred', 'Best'], ['', 'Clear']];
      var inZone = zone ? ', in ' + esc(zone.replace(/_/g, ' ')) + ' time' : '';
      var h = '<section class="dsec"><h4>Your hours</h4>' + this._zoneAskHTML() +
        '<div class="rseg plalt" role="group" aria-label="How your hours repeat">' +
          '<button type="button" data-pl-mode="week" aria-pressed="' + (mode === 'week') + '">Same every week</button>' +
          '<button type="button" data-pl-mode="alt" aria-pressed="' + alt + '">Alternating weeks</button>' +
          '<button type="button" data-pl-mode="month" aria-pressed="' + (mode === 'month') + '">One week a month off</button></div>' +
        (mode === 'month' ? this._plSkipHTML() : '') +
        '<p class="dnote">' + (alt ? 'Paint each of the two weeks. They take turns, every other week' :
          mode === 'month' ? 'Drag across the hours you can usually play. They repeat every week except ' + esc(skipWeekWords(this._plSkip)) + ' of each month' :
          'Drag across the hours you can usually play. They repeat every week') + inZone + '.</p>' +
        '<div class="rseg pltools" role="group" aria-label="Paint">' + tools.map(function (t) {
          return '<button type="button" data-pl-tool="' + t[0] + '" aria-pressed="' + (self._plTool === t[0]) + '"><span class="plsw ' + (t[0] || 'none') + '"></span>' + t[1] + '</button>';
        }).join('') + '</div>';
      if (alt) {
        var weeks = cadenceWeeks(this._todayIso() || localIso(new Date()));
        // The sooner week first.
        (weeks[1] < weeks[2] ? [1, 2] : [2, 1]).forEach(function (g) {
          var title = 'Week of ' + realDateWords(weeks[g]) + ' and every other week after';
          h += '<h5 class="plwk">' + esc(title) + '</h5>' + self._plGridHTML(g, title);
        });
      } else {
        h += this._plGridHTML(0, 'Your weekly hours');
      }
      h += '<div class="plsave"><button type="button" class="btn primary" data-pl-save' + (this._plDirty ? '' : ' disabled') + '>Save my hours</button><span class="plstat" role="status">' + esc(this._plStatus || '') + '</span></div>';
      h += '<p class="dnote">A day that’s different, or a day you can’t play: open that day in the calendar.</p></section>';
      h += '<section class="dsec">' + this._awayHTML() + '</section>';
      return h;
    },

    // Which week of the month the member is away, with the next real dates
    // it leaves out (from the server, which skips the same ones).
    _plSkipHTML: function () {
      var self = this, next = null;
      ((this.mine && this.mine.skipWeeks) || []).forEach(function (w) { if (w.cadence === self._plSkip) next = w; });
      var h = '<div class="rseg plskip" role="group" aria-label="Which week of the month you’re away">' + SKIP_WEEKS.map(function (w) {
        return '<button type="button" data-pl-skip="' + w[0] + '" aria-pressed="' + (self._plSkip === w[0]) + '">' + w[1] + '</button>';
      }).join('') + '</div>';
      if (next && next.from) {
        var a = realDateWords(next.from), b = realDateWords(next.to);
        h += '<p class="dnote plnext">Next week off: ' + esc(a) + (next.to !== next.from ? ' to ' + esc(b) : '') + '.</p>';
      }
      return h;
    },

    _paintStart: function (e) {
      var c = e.target.closest && e.target.closest('.plc');
      if (!c || !this._plGrids) return;
      e.preventDefault();
      var col = +c.dataset.c, hr = +c.dataset.h, cur = this._plGrids[+c.dataset.g || 0][col][hr];
      this._painting = { v: cur === this._plTool ? '' : this._plTool };
      this._paintCell(c);
    },
    _paintMove: function (e) {
      if (!this._painting) return;
      var c = e.target.closest && e.target.closest('.plc');
      if (c) this._paintCell(c);
    },
    _paintEnd: function () {
      if (!this._painting) return;
      this._painting = null;
      var btn = this.plEl && this.plEl.querySelector('[data-pl-save]');
      if (btn) btn.disabled = !this._plDirty;
    },
    _paintCell: function (c) {
      var col = +c.dataset.c, hr = +c.dataset.h, v = this._painting.v, grid = this._plGrids[+c.dataset.g || 0];
      if (grid[col][hr] === v) return;
      grid[col][hr] = v;
      c.dataset.st = v;
      this._plDirty = true;
      this._plStatus = '';
    },

    _plSave: function (btn) {
      var self = this, zone = (this.mine && this.mine.tz) || browserZone() || 'UTC';
      btn.disabled = true;
      this._setPlStatus('Saving…');
      Chronicle.apiFetch('/campaigns/' + encodeURIComponent(this.campaignId) + '/availability/mine', { method: 'PUT', body: { tz: zone, blocks: this._plBlocks() } })
        .then(function (resp) {
          if (!resp.ok) return Promise.reject();
          self._plDirty = false;
          self.mine = { answered: true, tz: zone, blocks: self._plBlocks() };
          // Everyone's lines include this viewer's, so the weeks are read again.
          self._freeWeeks = {};
          self.freeByDate = {};
          self._plStatus = 'Saved. The ' + Chronicle.gmTerm() + ' sees your new hours.';
          return Promise.all([self.fetchFreeWeek(self._plWeek), self.fetchFreeMonth(self.view.y, self.view.m)]);
        })
        .then(function () { self._paintMonth(); self.refreshPlanner(); self.say('Your hours are saved.'); })
        .catch(function () { btn.disabled = false; self._setPlStatus('Your hours could not be saved. Try again.'); });
    },
    _setPlStatus: function (msg) {
      this._plStatus = msg;
      var st = this.plEl && this.plEl.querySelector('.plstat');
      if (st) st.textContent = msg;
    },

    _plClick: function (e) {
      var self = this, t = e.target;
      if (t.closest('[data-pl-close]')) { this.closePlanner(); return; }
      var za = t.closest('[data-zone-answer]');
      if (za) { this._zoneAnswer(za.dataset.zoneAnswer, za); return; }
      var tab = t.closest('[data-pl-tab]');
      if (tab) { this._plPaint = tab.dataset.plTab === 'mine'; this.refreshPlanner(); return; }
      var tool = t.closest('[data-pl-tool]');
      if (tool) { this._plTool = tool.dataset.plTool; this.refreshPlanner(); return; }
      var mode = t.closest('[data-pl-mode]');
      if (mode) { this._plSetMode(mode.dataset.plMode); return; }
      var skip = t.closest('[data-pl-skip]');
      if (skip) {
        var v = +skip.dataset.plSkip;
        if (v !== this._plSkip) { this._plSkip = v; this._plDirty = true; this._plStatus = ''; this.refreshPlanner(); }
        return;
      }
      if (t.closest('[data-pl-save]')) { this._plSave(t.closest('[data-pl-save]')); return; }
      var wk = t.closest('[data-pl-week]');
      if (wk) {
        this._plWeek = isoAddDays(this._plWeek, 7 * +wk.dataset.plWeek);
        this.refreshPlanner();
        this.fetchFreeWeek(this._plWeek).then(function () { self.refreshPlanner(); });
        return;
      }
      var lines = t.closest('[data-fv-lines]');
      if (lines) { this.setShowFree(lines.checked); return; }
      var nudge = t.closest('[data-best-nudge]');
      if (nudge) { this._fvHandleClick(e); return; }
      if (this._timeToolClick(e, function () { self.refreshPlanner(); })) return;
      var go = t.closest('[data-pl-day], [data-best-open]');
      if (go) {
        var key = go.dataset.plDay || go.dataset.bestOpen, night = go.dataset.plNight || go.dataset.bestNight || null;
        var plan = go.dataset.bestPlan ? { iso: go.dataset.bestPlan, start: parseInt(go.dataset.planAt, 10) || 19 } : null;
        var k = parseDayKey(key);
        this.closePlanner(true);
        if (k.y !== this.view.y || k.m !== this.view.m) { this.view = { y: k.y, m: k.m }; this.renderMonth(); }
        this._planFor = plan;
        setTimeout(function () { self._planFor = plan; self.openWing(key, night); }, reducedMotion() ? 20 : 300);
      }
    },

    _fvHandleClick: function (e) {
      var self = this, open = e.target.closest('[data-best-open]'), nudge = e.target.closest('[data-best-nudge]');
      if (e.target.closest('[data-close]')) { this.closeFreeView(); return; }
      var redraw = this.plannerOpen() ? function () { self.refreshPlanner(); } : function () { self.refreshFreeView(); };
      if (this._timeToolClick(e, redraw)) return;
      var pl = e.target.closest('[data-fv-planner]');
      if (pl) { this.openPlanner({ paint: pl.dataset.fvPlanner === 'mine' }); return; }
      var bp = e.target.closest('[data-best-poll]');
      if (bp) { this._pollStart(bp.dataset.bestPoll.split(','), (parseInt(bp.dataset.planAt, 10) || 19) * 60); return; }
      if (open) {
        var key = open.dataset.bestOpen, night = open.dataset.bestNight || null;
        this._planFor = open.dataset.bestPlan ? { iso: open.dataset.bestPlan, start: parseInt(open.dataset.planAt, 10) || 19 } : null;
        this.closeFreeView();
        this.openWing(key, night);
        return;
      }
      if (!nudge) return;
      nudge.disabled = true;
      Chronicle.apiFetch('/campaigns/' + encodeURIComponent(this.campaignId) + '/availability/nudge', { method: 'POST' })
        .then(function (resp) { return resp.ok ? resp.json() : Promise.reject(); })
        .then(function (res) {
          var n = (res && res.notified || []).length;
          nudge.innerHTML = '<i class="fa-solid fa-check"></i> ' + (n ? 'Reminded' : 'Already asked');
          self.say(n ? 'Asked ' + n + (n === 1 ? ' player' : ' players') + ' to paint their hours.' : 'Everyone has already been asked.');
        })
        .catch(function () { nudge.disabled = false; self.say('That reminder could not be sent. Try again.'); });
    },

    // Every event touching (y,m,d): base-date match, recurrence expansion,
    // or a non-recurring multi-day span.
    eventsOnDay: function (y, m, d) {
      return this._occurringOn(this.eventsFor(y, m), y, m, d);
    },

    // The events moved away from (y,m,d): the month read brings them in
    // even when their new day is in another month, so the day they were
    // planned for keeps its dashed mark.
    _movedFromOn: function (y, m, d) {
      return this.eventsFor(y, m).filter(function (e) {
        var f = movedFromOf(e);
        return f && f.y === y && f.m === m && f.d === d;
      });
    },

    // The events of a list that touch (y,m,d). Shared by the saved events
    // and by a draft's marks (evPreview), so both follow one rule.
    _occurringOn: function (list, y, m, d) {
      var cal = this.cal;
      // Events based in the previous/next month can still span into this
      // one, or recur onto it; a full sweep of just this month's list
      // covers the overwhelming majority (ListEventsForMonth's own
      // recurring/spanning WHERE clause already includes those
      // candidates), so no extra fetch is needed here.
      return list.filter(function (e) {
        if (CalDate.hasExpansion(e)) return CalDate.occurrenceOn(e, y, m, d) !== null;
        if (e.year === y && e.month === m && e.day === d) return true;
        if (e.is_recurring && CalDate.occursOn(cal, e, y, m, d)) return true;
        if (!e.is_recurring && CalDate.withinSpan(cal, e, y, m, d)) return true;
        return false;
      });
    },

    mainMoon: function () {
      var moons = this.cal.moons || [];
      var visible = moons.filter(function (mo) { return !mo.hidden_from_players; });
      return visible[0] || moons[0] || null;
    },

    // Moon.ID round-trips as a JSON number, but every caller here resolves a
    // moon from a DOM dataset attribute (always a string) — String()
    // coerces both sides so a numeric id and its dataset string still match.
    moonById: function (id) {
      return (this.cal.moons || []).filter(function (mo) { return String(mo.id) === String(id); })[0] || null;
    },

    seasonForDate: function (month, day) {
      var seasons = this.cal.seasons || [];
      for (var i = 0; i < seasons.length; i++) {
        // The month's weight is above the longest month allowed (3660 days),
        // as in Season.ContainsDate.
        var s = seasons[i], startVal = s.start_month * 10000 + s.start_day, endVal = s.end_month * 10000 + s.end_day, dateVal = month * 10000 + day;
        var hit = startVal <= endVal ? (dateVal >= startVal && dateVal <= endVal) : (dateVal >= startVal || dateVal <= endVal);
        if (hit) return s;
      }
      return null;
    },

    // eraForDate is the era a day belongs to (EraMath.at): when eras
    // overlap, the one that began most recently.
    eraForDate: function (year, month, day) {
      var r = EraMath.at(EraMath.sorted(this.cal), CalDate.dayIndex(this.cal, year, month, day));
      return r ? r.era : null;
    },

    // --------------------------------------------------------------
    // Rendering: header + month grid
    // --------------------------------------------------------------
    renderHeader: function () {
      var cal = this.cal, mc = CalDate.monthCount(cal), m0 = ((this.view.m - 1) % mc + mc) % mc;
      var monthDef = (cal.months || [])[m0];
      var mtitle = $('#cal5-mtitle', this.el);
      mtitle.innerHTML = esc(monthDef ? monthDef.name : ('Month ' + this.view.m)) + ' <span class="myear">' + esc(this.view.y) + '</span>';

      this._renderEraChips();
      var season = this.seasonForDate(this.view.m, 15);
      $('#cal5-season', this.el).innerHTML = season ? ('<b>' + esc(season.name) + '</b>') : '';

      var dow = this.dowEl, weekdays = CalDate.gridWeekdays(cal);
      dow.innerHTML = weekdays.map(function (w) {
        return '<span><span class="f">' + esc(w.name) + '</span><span class="s">' + esc(w.name.slice(0, 1)) + '</span></span>';
      }).join('');
      this.calEl.style.setProperty('--cols', weekdays.length || 7);
      // The moons' count reads this: a long week's phone cell is narrower than a disc with its count beside it.
      this.calEl.classList.toggle('manycols', weekdays.length > 7);
    },

    renderToday: function (bump) {
      var cal = this.cal;
      var el = $('#cal5-todaypill', this.el);
      var mc = CalDate.monthCount(cal), m0 = ((cal.current_month - 1) % mc + mc) % mc;
      var monthDef = (cal.months || [])[m0];
      var label = (monthDef ? monthDef.name : cal.current_month) + ' ' + cal.current_day + ', ' + cal.current_year;
      if (!this._canSetToday()) {
        el.classList.remove('step');
        el.innerHTML = '<span class="tl">Today</span><span class="td">' + esc(label) + '</span>';
        return;
      }
      // The DM moves the world's time from the date itself: it raises the
      // time bar in the sky, or opens the date form where there is no sky.
      var t = this._todayTimeWords();
      el.classList.add('step');
      el.innerHTML = '<span class="tl">Today</span>' +
        '<button type="button" class="td tdset' + (bump ? ' bump' : '') + '" data-today-set aria-controls="cal5-timebar" title="Change the world’s time">' + esc(label) + (t ? '<span class="tt">' + esc(t) + '</span>' : '') + '</button>';
    },

    // --------------------------------------------------------------
    // Set today: the owner moves a world calendar's current date and time.
    // A real-world calendar follows the clock, so it has nothing to set.
    // --------------------------------------------------------------
    // Players never set the time, so the players' view does not either.
    _canSetToday: function () {
      return this.role >= 3 && !!this.apiBase && !CalDate.usesRealTime(this.cal) && !this._players;
    },

    _hoursPerDay: function () { return this.cal.hours_per_day > 0 ? this.cal.hours_per_day : 24; },
    _minutesPerHour: function () { return this.cal.minutes_per_hour > 0 ? this.cal.minutes_per_hour : 60; },

    _todayTimeWords: function () {
      var c = this.cal, h = c.current_hour || 0, mm = c.current_minute || 0;
      if (c.current_hour == null) return '';
      return this._clockWords(h, mm);
    },

    showSetToday: function (btn) {
      var self = this, c = this.cal, mc = CalDate.monthCount(c);
      this._popBtn = btn;
      var months = (c.months || []).map(function (mo, i) {
        return '<option value="' + (i + 1) + '"' + (i + 1 === c.current_month ? ' selected' : '') + '>' + esc(mo.name || 'Month ' + (i + 1)) + '</option>';
      }).join('') || Array.from({ length: mc }, function (_, i) { return '<option value="' + (i + 1) + '">' + (i + 1) + '</option>'; }).join('');
      this.popEl.innerHTML = '<div class="crease"><span>Today in the world</span><button type="button" class="x" data-close aria-label="Close">✕</button></div>' +
        '<form class="settoday" data-today-form novalidate>' +
          '<div class="strow3"><label class="fld"><span>Month</span><select name="month">' + months + '</select></label>' +
          '<label class="fld"><span>Day</span><input type="number" name="day" inputmode="numeric" min="1" value="' + esc(String(c.current_day)) + '"></label>' +
          '<label class="fld"><span>Year</span><input type="number" name="year" inputmode="numeric" value="' + esc(String(c.current_year)) + '"></label></div>' +
          '<div class="strow2"><label class="fld"><span>Hour</span><input type="number" name="hour" inputmode="numeric" min="0" max="' + (this._hoursPerDay() - 1) + '" value="' + (c.current_hour || 0) + '"></label>' +
          '<label class="fld"><span>Minute</span><input type="number" name="minute" inputmode="numeric" min="0" max="' + (this._minutesPerHour() - 1) + '" value="' + (c.current_minute || 0) + '"></label></div>' +
          '<p class="stn">Players see the new date at once.</p>' +
          '<p class="sterr" role="alert" hidden></p>' +
          '<div class="sta"><button type="submit" class="btn sm primary">Set today</button><button type="button" class="btn sm quiet" data-close>Cancel</button></div>' +
        '</form>';
      growOpen(this.popEl, btn, this.calEl);
      this._updateScrim();
      setTimeout(function () { var f = self.popEl.querySelector('select'); if (f) f.focus({ preventScroll: true }); }, reducedMotion() ? 20 : 230);
    },

    _readTodayForm: function (form) {
      var n = function (k) { var v = form.elements[k].value.trim(); return /^-?\d+$/.test(v) ? parseInt(v, 10) : NaN; };
      var d = { y: n('year'), m: n('month'), d: n('day'), h: n('hour'), mi: n('minute') };
      if ([d.y, d.m, d.d, d.h, d.mi].some(isNaN)) return { error: 'Fill in every box with a number.' };
      var len = CalDate.monthDays(this.cal, d.m - 1, d.y);
      if (d.d < 1 || d.d > len) return { error: 'That month has ' + len + ' days.' };
      if (d.h < 0 || d.h >= this._hoursPerDay()) return { error: 'The hour runs from 0 to ' + (this._hoursPerDay() - 1) + '.' };
      if (d.mi < 0 || d.mi >= this._minutesPerHour()) return { error: 'The minute runs from 0 to ' + (this._minutesPerHour() - 1) + '.' };
      return d;
    },

    // _saveToday writes the world's new today and, once it is stored,
    // redraws everything that hangs off it. Resolves to an error message or ''.
    // It uses the today route, not the settings save, because that is the
    // one an allowed app's frame (the Foundry calendar window) is served.
    // A failure shows the server's sentence, never its machine-readable code.
    _saveToday: function (d) {
      var self = this;
      var body = { year: d.y, month: d.m, day: d.d, hour: d.h, minute: d.mi };
      return Chronicle.apiFetch(this.apiBase + '/today', { method: 'PUT', body: body })
        .then(function (resp) {
          if (!resp.ok) return resp.json().then(function (j) { return (j && j.message) || 'Could not set today.'; }, function () { return 'Could not set today.'; });
          Object.assign(self.cal, { current_year: d.y, current_month: d.m, current_day: d.d, current_hour: d.h, current_minute: d.mi });
          self._loadLookBack();
          self._anchor = realAnchor(self.cal);
          self.nightsByMonth = {};
          self.renderToday(true);
          self.goToday();
          self.say('Today is now ' + self._dateLabel(d.y, d.m, d.d) + ', ' + self._clockWords(d.h, d.mi) + '.');
          return '';
        })
        .catch(function () { return 'Could not reach Chronicle. Try again.'; });
    },

    // --------------------------------------------------------------
    // Looking back. An event is silent unless its bell is rung in the day
    // card. Rung events whose day has passed wait as a quiet count under
    // today's date, which opens the list (calendar_outcome.js). A calendar
    // that asks at a game night's end opens the list by itself, once per
    // night. Only the owner is asked; the server decides what waits.
    // --------------------------------------------------------------
    _loadLookBack: function () {
      var self = this, gen = this._lbGen = (this._lbGen || 0) + 1;
      if (!this._canSetToday() || this.cal.ask_when_day_passes === false) { this._lookBack = null; this._paintLookBack(); return Promise.resolve(); }
      return Chronicle.apiFetch(this.apiBase + '/look-back').then(function (r) { return r.ok ? r.json() : null; }).catch(function () { return null; }).then(function (got) {
        if (gen !== self._lbGen || !self.el.isConnected || self._players) return;
        self._lookBack = got && Array.isArray(got.events) && got.events.length ? got : null;
        self._paintLookBack();
        // A night's page links here with ?look=back, which opens the list even
        // if it was put away once; later reads on this page do not.
        var asked = !self._lbLinked && /[?&]look=back(&|$)/.test(window.location.search);
        self._lbLinked = true;
        if (self._lookBack && ((self.cal.ask_at_night_end && !self._lbShown(got.to)) || asked)) self.openLookBack();
      });
    },

    _paintLookBack: function () {
      var b = $('#cal5-lookback', this.el), n = this._lookBack ? this._lookBack.events.length : 0;
      if (!b) return;
      b.hidden = !n;
      b.querySelector('b').textContent = n + ' to look back on';
    },

    openLookBack: function () {
      var self = this, got = this._lookBack;
      if (!got) return;
      this._withOutcome(function (O) {
        if (self._passes) self._passes.destroy();
        self._passes = O.open(self, got, self._passesKit());
      });
    },

    // Whether the list for the night that ended on day d has already opened
    // by itself in this browser; asking marks it.
    _lbShown: function (d) {
      var key = 'cal5-night-list:' + this.cal.id, v = d.year + '-' + d.month + '-' + d.day;
      try {
        if (localStorage.getItem(key) === v) return true;
        localStorage.setItem(key, v);
      } catch (e) { /* no storage: it opens again next visit */ }
      return false;
    },

    // The bell in a day card's event row. An answered event never asks again,
    // so it has none.
    _bellHTML: function (e) {
      if (!this._canSetToday() || this.cal.ask_when_day_passes === false || (e.status && e.status !== 'planned')) return '';
      var on = !!e.ask_after;
      return '<button type="button" class="evbell" data-bell aria-pressed="' + on + '" aria-label="Ask me what became of ' + esc(e.name) + '" title="' + (on ? 'Asks you once its day has passed. Press to silence it.' : 'Silent. Press to be asked what became of it.') + '">' +
        (on ? '<span>Asks you</span>' : '') + '<i class="' + (on ? 'fa-solid' : 'fa-regular') + ' fa-bell" aria-hidden="true"></i></button>';
    },

    _ringBell: function (btn) {
      var self = this, id = btn.closest('[data-ev]').dataset.ev, on = btn.getAttribute('aria-pressed') !== 'true', bad = 'Could not change the bell. Try again.';
      btn.disabled = true;
      Chronicle.apiFetch(this.apiBase + '/events/' + encodeURIComponent(id), { method: 'PUT', body: { ask_after: on } }).then(function (r) { return r.ok; }, function () { return false; }).then(function (ok) {
        if (!ok) { btn.disabled = false; self.say(bad); return; }
        Object.keys(self.eventsByMonth).forEach(function (k) {
          (self.eventsByMonth[k] || []).forEach(function (e) { if (e.id === id) e.ask_after = on; });
        });
        self.refreshWing();
        var again = self.wingEl.querySelector('.evd[data-ev="' + id + '"] [data-bell]');
        if (again) again.focus({ preventScroll: true });
        self._loadLookBack();
      });
    },

    // Runs fn with calendar_outcome.js once it has loaded; nothing without it.
    _withOutcome: function (fn) {
      var self = this;
      if (Chronicle.calendarOutcome) { fn(Chronicle.calendarOutcome); return; }
      if (!this.outcomeSrc) return;
      (this._outcomeWait = this._outcomeWait || []).push(fn);
      if (this._outcomeWait.length > 1) return;
      var s = document.createElement('script');
      s.src = this.outcomeSrc;
      s.onload = function () {
        var q = self._outcomeWait || [];
        self._outcomeWait = null;
        if (Chronicle.calendarOutcome && self.el.isConnected) q.forEach(function (f) { f(Chronicle.calendarOutcome); });
      };
      s.onerror = function () { self._outcomeWait = null; };
      document.head.appendChild(s);
    },

    // What the sheet borrows from this file: the shared moves and words.
    _passesKit: function () {
      return { CalDate: CalDate, esc: esc, reducedMotion: reducedMotion, motionOff: motionOff, byKey: byKey,
        isPhone: isPhone, openMs: function () { return tokenMs('--dur-standard', 200); }, closeMs: function () { return tokenMs('--dur-everyday-out', 80); } };
    },

    renderLegend: function () {
      var kinds = this.cal.event_kinds || [];
      $('#cal5-legend', this.el).innerHTML = kinds.slice(0, 8).map(function (k) {
        var color = sanitizeColor(k.color);
        return '<li><span class="mk" style="' + (color ? 'color:' + color + ';' : '') + '">' + iconHTML(k.icon || '●') + '</span>' + esc(k.name) + '</li>';
      }).join('');
    },

    renderMonth: function () {
      var self = this, cal = this.cal;
      // Any other change of month ends a roll; a refresh of the month it
      // is rolling to repaints into it.
      if (this._strip && !this._rollIn && (this._strip.view.y !== this.view.y || this._strip.view.m !== this.view.m)) this._endRoll();
      this.renderHeader();
      var vy = this.view.y, vm = this.view.m;
      Promise.all([this.fetchMonth(vy, vm).then(function () { return self.fetchRolls(vy, vm); }), this.fetchWeatherYear(this.view.y), this.fetchPlaceWeather(this.view.y), this.fetchForecast(), this.fetchNights(this.view.y, this.view.m),
        this._pollsLoaded(), this.showFree ? this.fetchFreeMonth(this.view.y, this.view.m) : null]).then(function () {
        self._paintMonth();
        self.refreshFreeView();
        // The open day's card shows what the fetch just brought.
        self.refreshWing();
      });
      // Paint immediately from cache too (avoids a blank grid while the
      // fetch above is in flight for a month already cached).
      this._paintMonth();
    },

    // The game-night dice's rainbow turns once every 24 seconds on the
    // page's rest clock (motion_rest.js), so it stops when the viewer steps
    // away and wakes with them; reduced motion holds it still. The angle is
    // set on the dice alone, so the rest of the grid is never restyled.
    _gnSpin: function () {
      var self = this, MR = window.MotionRest;
      if (this._gnRaf || !MR || reducedMotion()) return;
      var tick = function () {
        self._gnRaf = 0;
        var arts = self.el.querySelectorAll('.gnart');
        if (!arts.length || !self.el.isConnected) return;
        var a = ((MR.now() / 24000) * 360 + 200) % 360 + 'deg';
        for (var i = 0; i < arts.length; i++) arts[i].style.setProperty('--gnA', a);
        if (!MR.still()) self._gnRaf = requestAnimationFrame(tick);
      };
      if (!this._gnWake) { this._gnWake = function () { self._gnSpin(); }; MR.onWake(this._gnWake); }
      this._gnRaf = requestAnimationFrame(tick);
    },

    _paintMonth: function () {
      var cal = this.cal, y = this.view.y, m = this.view.m;
      var mc = CalDate.monthCount(cal), m0 = ((m - 1) % mc + mc) % mc;
      var monthDef = (cal.months || [])[m0];
      var weekLen = CalDate.weekLen(cal);
      var html = '';

      if (monthDef && monthDef.is_intercalary) {
        // An intercalary/festival month can be more than one day long
        // (Month.Days carries no upper bound) — a band per day, not just
        // day 1, or every day past the first would be unreachable: never
        // rendered, never clickable, and any event stored on it invisible.
        var interDays = CalDate.monthDays(cal, m0, y);
        for (var bd = 1; bd <= interDays; bd++) html += this._dayBandHTML(y, m, bd, monthDef, interDays);
      } else {
        var days = CalDate.monthDays(cal, m0, y);
        var firstCol = CalDate.gridLead(cal, y, m);
        this._gridOff = firstCol;
        var cells = [];
        for (var d = 1; d <= days; d++) cells.push(d);
        // The weeks' other cells show the neighbouring months' dates, faded,
        // so the grid reads as one run of days and the month's own stand out.
        var lead = this._outsideDays(y, m, -1, firstCol), trail = this._outsideDays(y, m, 1, (weekLen - (firstCol + days) % weekLen) % weekLen);
        cells = lead.concat(cells, trail);
        html += '<div class="wk">';
        for (var i2 = 0; i2 < cells.length; i2++) {
          if (i2 > 0 && i2 % weekLen === 0) html += '</div><div class="wk">';
          var c = cells[i2];
          html += typeof c === 'number' ? this._dayCellHTML(y, m, c) : this._outsideCellHTML(c);
        }
        html += '</div>';
      }
      var ri = this._rollIn;
      this._rollIn = null;
      if (this._strip && !ri) {
        // Marks, weather and the rest arrive mid-roll: they are drawn into
        // the month that is moving, which keeps moving.
        var live = this._strip.month;
        live.className = 'month';
        live.innerHTML = html;
      } else {
        if (ri && ri.old.parentNode === this.stageEl) this.stageEl.removeChild(ri.old);
        this.stageEl.innerHTML = '<div class="month">' + html + '</div>';
      }
      // An open day's card follows its day into the redrawn grid (not one
      // on its way out: that one is put away with its old cell).
      var ps = this._pw.state, open = (ps === 'open' || ps === 'opening') && this.stageEl.querySelector('.day[data-key="' + this.wingFor + '"]');
      if (open) {
        this._pw.src = open;
        this._markOpenDay(open);
        if (this._pw.carried) open.classList.add('packed');
      }
      this._paintEraField(this._eraFade ? { crossfade: true } : null);
      this._eraFade = false;
      this._skyDay();
      this._gnSpin();
      if (this._pollDraft) this._pollPaintPicks();
      if (ri) this._startRoll(ri);
      // The editor's year track dresses the fresh month (its draft's ink, what was just kept).
      if (this.afterPaint) this.afterPaint();
    },

    // _outsideDays lists the n dates of the month before (dir -1) or after
    // (dir 1) that share the shown month's first or last week, nearest last
    // or first. A festival month next door is not a run of weekdays, so its
    // cells stay blank ({n: 0}) rather than borrow another month's numbers.
    _outsideDays: function (y, m, dir, n) {
      var out = [], cal = this.cal, nb = CalDate.shiftMonth(cal, y, m, dir), mc = CalDate.monthCount(cal);
      var def = (cal.months || [])[((nb.m - 1) % mc + mc) % mc];
      var len = def && !def.is_intercalary ? CalDate.monthDays(cal, nb.m - 1, nb.y) : 0;
      for (var i = 0; i < n; i++) {
        var d = dir < 0 ? len - n + 1 + i : i + 1;
        out.push({ n: d >= 1 && d <= len ? d : 0 });
      }
      return out;
    },

    // A cell outside the shown month: only its date, faded. It is not a
    // button, since that day belongs to the month next door.
    _outsideCellHTML: function (c) {
      return '<div class="day out" aria-hidden="true">' + (c.n ? '<div class="dc"><span class="num">' + c.n + '</span></div>' : '') + '</div>';
    },

    _dayBandHTML: function (y, m, d, monthDef, totalDays) {
      var cal = this.cal;
      var isToday = y === cal.current_year && m === cal.current_month && d === cal.current_day;
      var marks = this._marksHTML(y, m, d);
      var isFuture = CalDate.dayIndex(cal, y, m, d) > CalDate.dayIndex(cal, cal.current_year, cal.current_month, cal.current_day);
      var label = esc(monthDef.name) + (totalDays > 1 ? ', day ' + d : '');
      return '<div class="band' + (isToday ? ' today' : '') + '">' +
        '<button type="button" class="day" data-key="' + dayKey(y, m, d) + '" style="width:100%">' +
          '<div class="dc"><span class="bn">' + label + '</span>' + weatherMarkHTML(this.weatherOnDay(y, m, d), isFuture) + this.forecastMarkOn(y, m, d, isFuture) + marks + this._eraStartHTML(y, m, d) + '</div>' +
          (this.canAuthorDmOnly ? this._paintMarkHTML(y, m, d, isFuture) : '') +
        '</button></div>';
    },

    // Edit mode's weather mark: a Generate preview (wxPreview, keyed like the
    // grid) shows as a faint ghost, except over a day painted by hand, which
    // a generated reading never replaces.
    _paintMarkHTML: function (y, m, d, future) {
      var stored = (this.weatherByYear[y] || {})[m + '_' + d];
      var pv = this.wxPreview && this.wxPreview[dayKey(y, m, d)];
      if (pv && !(stored && (stored.source !== 'generated' || stored.locked === true))) return weatherPaintHTML(pv, future, true);
      return weatherPaintHTML(stored, future);
    },

    _dayCellHTML: function (y, m, d) {
      var cal = this.cal, key = dayKey(y, m, d);
      var isToday = y === cal.current_year && m === cal.current_month && d === cal.current_day;
      var isPast = CalDate.dayIndex(cal, y, m, d) < CalDate.dayIndex(cal, cal.current_year, cal.current_month, cal.current_day);
      var moonHTML = this._dayMoonsHTML(key, CalDate.dayIndex(cal, y, m, d));
      return '<button type="button" class="day' + (isToday ? ' today' : '') + (isPast ? ' past' : '') + '" data-key="' + key + '">' +
        moonHTML + weatherMarkHTML(this.weatherOnDay(y, m, d), !isPast && !isToday) + this.forecastMarkOn(y, m, d, !isPast && !isToday) +
        (this.canAuthorDmOnly ? this._paintMarkHTML(y, m, d, !isPast && !isToday) : '') +
        '<div class="dc"><span class="num">' + d + '</span>' + this._marksHTML(y, m, d, true) + '</div>' +
        this._gnDiceHTML(y, m, d) +
        this._eraStartHTML(y, m, d) +
        this._freeCellHTML(y, m, d) +
        '</button>';
    },

    // --------------------------------------------------------------
    // Moving a game night by dragging its die to another day of the month.
    // Pointer events, so a finger works as well as a mouse; a press that
    // doesn't travel stays a click and opens the day as before. Dropping
    // opens a small card on the new day: the start time, a warning when
    // fewer people are free, and This night only / Every week for a
    // repeating night. Only those who may edit game nights can drag.
    // --------------------------------------------------------------
    _gnDragWire: function () {
      var self = this, drag = null;
      function dayAt(x, y) {
        var el = document.elementFromPoint(x, y), day = el && el.closest ? el.closest('.day[data-key]') : null;
        return day && self.stageEl.contains(day) ? day : null;
      }
      function mark(day) {
        if (drag.over === day) return;
        if (drag.over) drag.over.classList.remove('gndrop', 'gnnodrop');
        drag.over = day;
        if (day && day !== drag.from) day.classList.add(self._gnCanDropOn(day.dataset.key, drag.night) ? 'gndrop' : 'gnnodrop');
      }
      function end(e, drop) {
        if (!drag) return;
        var d = drag;
        drag = null;
        document.removeEventListener('pointermove', move, true);
        document.removeEventListener('pointerup', up, true);
        document.removeEventListener('pointercancel', cancel, true);
        if (!d.moving) return;
        if (d.over) d.over.classList.remove('gndrop', 'gnnodrop');
        self._gnDragDone = true;
        setTimeout(function () { self._gnDragDone = false; }, 400);
        var ok = drop && d.over && d.over !== d.from && self._gnCanDropOn(d.over.dataset.key, d.night);
        self._gnLand(d.ghost, ok ? d.over : d.from, function () { d.from.classList.remove('gndragfrom'); });
        if (ok) self._gnMoveOpen(d.night, d.over);
      }
      function move(e) {
        if (!drag) return;
        var dx = e.clientX - drag.x, dy = e.clientY - drag.y;
        if (!drag.moving) {
          if (dx * dx + dy * dy < 64) return;
          drag.moving = true;
          drag.from.classList.add('gndragfrom');
          drag.ghost = drag.mk.cloneNode(true);
          drag.ghost.className = 'gnghost';
          drag.ghost.removeAttribute('data-ev');
          self.calEl.appendChild(drag.ghost);
        }
        e.preventDefault();
        drag.ghost.style.transform = 'translate(' + (e.clientX - 19) + 'px,' + (e.clientY - 19) + 'px)';
        mark(dayAt(e.clientX, e.clientY));
      }
      function up(e) { end(e, true); }
      function cancel(e) { end(e, false); }
      this.stageEl.addEventListener('pointerdown', function (e) {
        if (e.button !== 0 || self._pollDraft || !self._gnCanMove()) return;
        var mk = e.target.closest('.gndie .gnm'), from = mk && mk.closest('.day[data-key]');
        if (!from || from.classList.contains('past')) return;
        var night = self._findNight(mk.dataset.ev);
        if (!night || night.past) return;
        drag = { mk: mk, from: from, night: night, x: e.clientX, y: e.clientY, moving: false, over: null };
        document.addEventListener('pointermove', move, true);
        document.addEventListener('pointerup', up, true);
        document.addEventListener('pointercancel', cancel, true);
      });
      // A die being dragged must not also start the browser's own drag.
      this.stageEl.addEventListener('dragstart', function (e) { if (e.target.closest && e.target.closest('.gndie')) e.preventDefault(); });
      // Escape ends only the drag; the open day card stays, so it is caught
      // before the card's own Escape handler sees it.
      this._gnDragEsc = function (e) {
        if (!drag || e.key !== 'Escape') return;
        e.preventDefault();
        e.stopImmediatePropagation();
        end(e, false);
      };
      document.addEventListener('keydown', this._gnDragEsc, true);
      // A widget torn down mid-drag lets go of the document listeners.
      this._gnDragEnd = function () {
        if (!drag) return;
        var d = drag;
        if (d.ghost) d.ghost.remove();
        d.from.classList.remove('gndragfrom');
        if (d.over) d.over.classList.remove('gndrop', 'gnnodrop');
        d.moving = false;
        end(null, false);
      };
    },

    // The ghost drops into place: onto the day it was let go over, or back
    // to where it came from, then goes. At once without motion, or when a
    // teardown has taken the day away.
    _gnLand: function (ghost, day, done) {
      var die = day && day.querySelector ? day.querySelector('.gndie') || day : null;
      var r = die && die.getBoundingClientRect ? die.getBoundingClientRect() : null;
      if (!ghost || !r || reducedMotion()) { if (ghost) ghost.remove(); done(); return; }
      ghost.classList.add('gnland');
      ghost.style.transform = 'translate(' + (r.left + r.width / 2 - 19) + 'px,' + (r.top + r.height / 2 - 19) + 'px)';
      setTimeout(function () { ghost.remove(); done(); }, 200);
    },

    _gnCanMove: function () { return this.showNights && this.role >= 2 && !this._players; },

    // A night can land on any day from today on that doesn't already hold
    // the same game night.
    _gnCanDropOn: function (key, night) {
      var d = parseDayKey(key), iso = d && this._realIso(d.y, d.m, d.d);
      if (!iso || iso < (this._todayIso() || localIso(new Date()))) return false;
      return !night || !this.nightsOnDay(d.y, d.m, d.d).some(function (n) { return n.sessionId === night.sessionId; });
    },

    // The move card. From a drop it moves to the day let go on; from the
    // keyboard ("Move this night") pick is set and the card asks for the day.
    _gnMoveOpen: function (night, dayEl, pick) {
      var d = !pick && parseDayKey(dayEl.dataset.key), to = pick ? night.date : this._realIso(d.y, d.m, d.d);
      var at = night.time ? String(night.time).slice(0, 5) : '', z = zoneAbbr(night.tz || this.calZone, to);
      var rep = !!night.recurring, every = this._gnEveryLabel(night);
      this._popBtn = dayEl;
      this.popEl.innerHTML = '<div class="crease"><span>Move ' + esc(night.name) + '</span><button type="button" class="x" data-close aria-label="Close">✕</button></div>' +
        '<form class="gnmove" data-gnmove-form data-sid="' + esc(night.sessionId) + '" data-from="' + esc(night.date) + '" data-to="' + esc(to) + '"' + (rep ? ' data-only="1"' : '') + ' novalidate>' +
          '<div class="gmh">To ' + esc(realDateWords(to)) + '</div>' +
          (pick ? '<label class="fld"><span>Day</span><input type="date" name="date" value="' + esc(to) + '" min="' + esc(this._todayIso() || localIso(new Date())) + '"></label>' : '') +
          '<label class="fld"><span>Starts' + (z ? ' (' + esc(z) + ')' : '') + '</span><input type="time" name="time" value="' + esc(at) + '"></label>' +
          '<p class="gpwarn" role="status">' + esc(this._freeWarn(to, at)) + '</p>' +
          '<p class="gpn">' + (rep ? 'This night only moves ' + esc(realDateWords(night.date)) + '; the rest of the series stays. ' + esc(every) + ' moves the whole series by the same number of days.'
            : 'Everyone who answered is asked to check again.') + '</p>' +
          '<p class="gperr" role="alert" hidden></p>' +
          '<div class="gpa">' + (rep
            ? '<button type="button" class="btn sm primary" data-gnmove="one" data-working-label="Moving…">This night only</button><button type="button" class="btn sm" data-gnmove="all" data-working-label="Moving…">' + esc(every) + '</button>'
            : '<button type="button" class="btn sm primary" data-gnmove="all" data-working-label="Moving…">Move it</button>') +
          '<button type="button" class="btn sm quiet" data-close>Cancel</button></div>' +
        '</form>';
      growOpen(this.popEl, dayEl, this.calEl);
      this._updateScrim();
      var self = this;
      setTimeout(function () { var b = self.popEl.querySelector(pick ? 'input[name="date"]' : '[data-gnmove]'); if (b) b.focus({ preventScroll: true }); }, reducedMotion() ? 20 : 230);
    },

    // The button that moves a whole series, named for how often it repeats.
    _gnEveryLabel: function (night) {
      var n = +night.recurrenceInterval || 0;
      switch (night.recurrenceType) {
        case 'biweekly': return 'Every 2 weeks';
        case 'monthly': return 'Every month';
        case 'custom': return n > 1 ? 'Every ' + n + ' weeks' : 'Every week';
        case 'weekly': return 'Every week';
        default: return 'Whole series';
      }
    },

    // Days between two real dates, for moving a whole series.
    _isoShift: function (iso, days) {
      var p = iso.split('-'), t = new Date(Date.UTC(+p[0], +p[1] - 1, +p[2] + days));
      return t.getUTCFullYear() + '-' + pad2(t.getUTCMonth() + 1) + '-' + pad2(t.getUTCDate());
    },
    _isoDays: function (a, b) {
      var pa = a.split('-'), pb = b.split('-');
      return Math.round((Date.UTC(+pb[0], +pb[1] - 1, +pb[2]) - Date.UTC(+pa[0], +pa[1] - 1, +pa[2])) / 86400000);
    },

    _gnMoveSave: function (form, how, btn) {
      if (!form || form.dataset.busy) return;
      var self = this, night = null, sid = form.dataset.sid, from = form.dataset.from, to = form.dataset.to;
      this.nightsFor(this.view.y, this.view.m).forEach(function (n) { if (n.sessionId === sid && n.date === from) night = n; });
      var time = form.elements.time.value, err = form.querySelector('.gperr');
      if (to < (this._todayIso() || localIso(new Date()))) {
        err.textContent = 'Pick today or a later day.';
        err.hidden = false;
        return;
      }
      var base = '/campaigns/' + encodeURIComponent(this.campaignId) + '/sessions/' + encodeURIComponent(sid), req;
      if (how === 'one') {
        req = Chronicle.apiFetch(base + '/move-night', { method: 'POST', body: { occurrenceDate: from, date: to, time: time } });
      } else {
        var start = night && night.recurring ? this._isoShift(night.seriesDate || from, this._isoDays(from, to)) : to;
        var body = { scheduled_date: start };
        if (time && time !== (night && night.time ? String(night.time).slice(0, 5) : '')) {
          body.scheduled_time = time;
          if (night && night.tz) body.scheduled_tz = night.tz;
        }
        req = Chronicle.apiFetch(base, { method: 'PUT', body: body });
      }
      form.dataset.busy = '1';
      var work = function (on) { if (btn && window.Chronicle && Chronicle.working) Chronicle.working(btn, on); };
      $$('button, input', form).forEach(function (c) { if (c !== btn) c.disabled = true; });
      work(true);
      req.then(function (resp) {
        if (!resp.ok) return resp.json().catch(function () { return {}; }).then(function (j) { return Promise.reject(j && j.error); });
        work(false);
        self.closePop();
        self.say(how === 'one' ? 'Moved this night. Everyone has been asked if they can come.' : 'Game night moved.');
        return self.reloadNights(to);
      }).catch(function (msg) {
        delete form.dataset.busy;
        work(false);
        $$('button, input', form).forEach(function (c) { c.disabled = false; });
        err.textContent = (typeof msg === 'string' && msg) || 'That game night could not be moved. Try again.';
        err.hidden = false;
      });
    },

    // A day's game nights: the d20 in the middle of the grid's cell (grey once played).
    _gnDiceHTML: function (y, m, d) {
      var self = this, nights = this.nightsOnDay(y, m, d);
      if (!nights.length) return '';
      // Only someone who can move a night loses the browser's touch scrolling on it.
      return '<div class="gndie' + (this._gnCanMove() ? ' gnmovable' : '') + '">' + nights.slice(0, 2).map(function (n) {
        return '<span class="mk gnm' + (n.played ? ' played' : '') + '" data-ev="' + esc(self._gnId(n)) + '" title="' + esc(n.name + (n.played ? ' (played)' : '')) + '"><span class="gnart" aria-hidden="true"></span></span>';
      }).join('') + '</div>';
    },

    // A draft from the editor's year track, in the way wxPreview holds a
    // weather draft: {events: [draft events], hide: {saved id: true}}. Its
    // events are drawn as ghosts after the saved ones, and the saved events
    // it would replace are left out, so the grid shows what Keep would write.
    _withPreview: function (y, m, d, evs) {
      var pv = this.evPreview;
      if (!pv) return evs;
      if (pv.hide) evs = evs.filter(function (e) { return !pv.hide[e.id]; });
      return evs.concat(this._occurringOn(pv.events || [], y, m, d));
    },

    // noNights leaves game nights out, for the grid's cell, which draws
    // them on their own (_gnDiceHTML).
    _marksHTML: function (y, m, d, noNights) {
      var evs = this._withPreview(y, m, d, this.eventsOnDay(y, m, d)).concat(this._movedFromOn(y, m, d)), nights = noNights ? [] : this.nightsOnDay(y, m, d), polls = this.pollsOnDay(y, m, d);
      if (!evs.length && !nights.length && !polls.length) return '';
      var self = this;
      // Game nights come first, then the dates polls suggest: they are the
      // marks a player acts on.
      var gn = nights.map(function (n) {
        return '<span class="mk gnm' + (n.played ? ' played' : '') + '" data-ev="' + esc(self._gnId(n)) + '" title="' + esc(n.name + (n.played ? ' (played)' : '')) + '"><span class="gnart" aria-hidden="true"></span></span>';
      }).concat(polls.map(function (x) {
        return '<span class="mk plm' + (x.o.mine ? ' mine' : '') + '" data-ev="' + esc(self._pollId(x.p, x.o)) + '" title="' + esc('Date poll: ' + x.p.title) + '"><i class="fa-solid fa-square-poll-vertical"></i></span>';
      }));
      var cap = Math.max(0, 4 - gn.length), shown = evs.slice(0, cap), extra = evs.length - shown.length;
      var html = '<div class="marks">' + gn.join('') + shown.map(function (e) {
        var dirRing = self.canAuthorDmOnly && e.visibility === 'dm_only' && !e._draft ? ' dir' : '';
        var waits = !dirRing && self.canAuthorDmOnly && CalDate.waitsForItsDay(self.cal, e);
        if (waits) dirRing = ' wait';
        var occ = CalDate.occurrenceOn(e, y, m, d), skipped = occ && occ.skipped;
        // A moved event keeps a dashed mark on the day it was planned for;
        // a called-off one stays on its day, struck through and faded.
        var from = movedFromOf(e), ghostOf = from && from.y === y && from.m === m && from.d === d;
        var off = !ghostOf && evStatus(e) === 'called_off';
        var note = skipped ? ' (skipped)' : ghostOf ? ', moved to ' + self._dateLabel(e.year, e.month, e.day) : off ? ' (called off)' : '';
        return '<span class="mk' + (e._draft ? ' ghost' + (e._pin ? ' yt-pin' : '') : '') + dirRing + (skipped ? ' skip' : '') + (off ? ' off' : '') + (ghostOf ? ' moved' : '') + '" data-ev="' + esc(e.id) + '" style="' + eventColorStyle(e) + '" title="' + esc(e.name + note + (waits ? ' (players see it on the day)' : '')) + '">' + iconHTML(eventGlyph(e)) + '</span>';
      }).join('');
      if (extra > 0) html += '<span class="more">+' + extra + '</span>';
      html += '</div>';
      return html;
    },

    // The moons a day's corner shows: those this viewer may see (the glance
    // names them all). A hand-set moon that players have
    // no mark for yet stays off their calendar.
    _gridMoons: function (abs) {
      var dm = this.canAuthorDmOnly;
      return (this.cal.moons || []).filter(function (mo) {
        return dm || (MoonMath.revealed(mo, abs) && !(MoonMath.manual(mo) && !MoonMath.state(mo, abs)));
      });
    },

    // A day's moons: one moon is its phase silhouette; two or more share one
    // disc, each moon's lit shape laid over it in its own colour and
    // screen-blended so overlap reads brighter. Three moons are laid on the
    // disc and a count stands for the rest; the title and glance name them all.
    _dayMoonsHTML: function (key, abs) {
      var moons = this._gridMoons(abs), dm = this.canAuthorDmOnly;
      if (!moons.length) return '';
      var unshown = function (mo) { var k = dm && MoonMath.manual(mo) ? MoonMath.markOn(mo, abs) : null; return !!(k && !k.shown); };
      var title = moons.map(function (mo) {
        return mo.name + ', ' + MoonMath.label(mo, abs) + (unshown(mo) ? ' (players don’t see this)' : '');
      }).join('; ');
      var attrs = ' data-moon-day="' + key + '" title="' + esc(title) + '">';
      if (moons.length === 1) return '<span class="msil' + (unshown(moons[0]) ? ' dim' : '') + '"' + attrs + this._moonSilFor(moons[0], abs) + '</span>';
      var drawn = moons.slice(0, 3);
      var shapes = drawn.map(function (mo) {
        if (MoonMath.unseen(mo, abs)) return '';
        var path = MoonMath.litPath(MoonMath.phase(mo, abs), 6);
        if (!path) return '';
        var tint = sanitizeColor(mo.color);
        return '<path class="dl' + (unshown(mo) ? ' dim' : '') + '"' + (tint ? ' style="--mc:' + tint + '"' : '') + ' d="' + path + '"/>';
      }).join('');
      var allGone = drawn.every(function (mo) { return MoonMath.unseen(mo, abs); });
      var disc = allGone
        ? this._moonSilFor(drawn[0], abs)
        : '<svg class="sil ov" width="14" height="14" viewBox="-7 -7 14 14" aria-hidden="true"><circle class="db" r="6"/><g class="ol">' + shapes + '</g></svg>';
      var more = moons.length > 3 ? '<span class="mn" aria-hidden="true">+' + (moons.length - 3) + '</span>' : '';
      return '<span class="msil over"' + attrs + disc + more + '</span>';
    },

    _moonSilSVG: function (phase) {
      // A flat lunar-phase disc: a silhouette circle with a lit crescent
      // clipped by an ellipse whose horizontal radius encodes phase —
      // simpler than the mockups' seeded crater/sea texture, with the
      // same --sil* custom properties for blood-moon tint.
      // width/height keep it small until the stylesheet sizes it (see
      // moon_silhouette.templ).
      var path = MoonMath.litPath(phase, 6);
      return '<svg class="sil" width="14" height="14" viewBox="-7 -7 14 14" aria-hidden="true"><circle class="db" r="6"/>' + (path ? '<path class="dl" d="' + path + '"/>' : '') + '</svg>';
    },

    // _moonSilFor draws a moon on a day: its phase disc, or a dashed ring
    // for a hand-set moon that is gone or not set yet.
    _moonSilFor: function (moon, abs) {
      if (MoonMath.unseen(moon, abs)) {
        return '<svg class="sil gone" width="14" height="14" viewBox="-7 -7 14 14" aria-hidden="true"><circle class="dg" r="5.5"/></svg>';
      }
      return this._moonSilSVG(MoonMath.phase(moon, abs));
    },

    // --------------------------------------------------------------
    // The era field: calendar_era_blend.js paints the eras' colours behind
    // the shown month's weeks, the neighbouring months' dates included.
    // Without that script it stays missing.
    // --------------------------------------------------------------
    _paintEraField: function (o) {
      var blend = Chronicle.calendarEraBlend, month = this.stageEl.querySelector('.month');
      if (!blend || !month) return;
      var self = this, cal = this.cal;
      if (!this.eraField) {
        this.eraField = blend.create(this.stageEl, {
          surface: function () { return getComputedStyle(self.calEl).backgroundColor; }
        });
        if ('ResizeObserver' in window) {
          this._eraRO = new ResizeObserver(function () { if (self.eraField && self._eraScene) self._paintEraField(); });
          this._eraRO.observe(this.stageEl);
        }
      }
      var info = EraMath.month(cal, EraMath.sorted(cal), this.view.y, this.view.m);
      var eras = [];
      if (info.first) eras.push(info.first.era);
      if (info.last && info.last !== info.first) eras.push(info.last.era);
      var band = !!month.querySelector('.band');
      var rowEls = $$(band ? '.band' : '.wk', month);
      var scene = {
        box: { left: month.offsetLeft, top: month.offsetTop, width: month.offsetWidth, height: month.offsetHeight },
        rows: rowEls.map(function (r) { return { top: r.offsetTop, height: r.offsetHeight }; }),
        cols: band ? 1 : CalDate.weekLen(cal),
        off: band ? 0 : (this._gridOff || 0),
        days: info.days,
        outside: !band,
        split: eras.length > 1 ? info.change : null,
        eras: eras.map(function (e) { return { key: e.id, color: e.color, color_2: e.color_2, style: e.style, feel: e.feel }; })
      };
      this._eraScene = scene;
      this.eraField.setLook(cal.era_look);
      this.eraField.setScene(scene, o);
    },

    // --------------------------------------------------------------
    // Eras in the header: the month's era is a chip (two, with an arrow,
    // when an era begins mid-month). Hover or focus shows a tooltip; a
    // press unfolds the era panel under the header, which pushes the grid
    // down rather than covering it.
    // --------------------------------------------------------------
    _eraRows: function () { return EraMath.sorted(this.cal); },
    _eraRow: function (id) { return this._eraRows().filter(function (r) { return String(r.era.id) === String(id); })[0] || null; },
    _eraSwatch: function (e) {
      var a = sanitizeColor(e.color) || '#888', b = sanitizeColor(e.color_2) || a;
      return 'background:linear-gradient(90deg,' + a + ',' + b + ')';
    },

    _renderEraChips: function () {
      var self = this, cal = this.cal, info = EraMath.month(cal, this._eraRows(), this.view.y, this.view.m);
      var chip = function (r, note) {
        var open = self._eraOpen != null && String(self._eraOpen) === String(r.era.id);
        return '<button type="button" class="erachip" data-era="' + esc(r.era.id) + '" aria-expanded="' + open + '" aria-controls="cal5-erapanel" aria-describedby="cal5-eratip">' +
          '<i class="esw" style="' + self._eraSwatch(r.era) + '"></i><span class="en">' + esc(r.era.name) + '</span>' +
          (EraMath.secret(cal, r) ? '<i class="fa-solid fa-eye-slash eh" aria-label="Hidden from players until it begins"></i>' : '') +
          (note ? '<small>' + esc(note) + '</small>' : '') +
          '<i class="fa-solid fa-chevron-down ev" aria-hidden="true"></i></button>';
      };
      var html = '';
      if (info.change) {
        html = chip(info.first, 'days 1–' + (info.change - 1)) + '<span class="earrow" aria-hidden="true">→</span>' + chip(info.last, 'from day ' + info.change);
      } else if (info.last) {
        html = chip(info.last, info.first ? '' : (info.begins.length ? 'from day ' + info.begins[0].day : ''));
      }
      this.eraChipsEl.innerHTML = html;
      this._markRibbon();
    },

    _bindEras: function () {
      var self = this, tipTimer = 0;
      var showTip = function (chip) {
        var r = self._eraRow(chip.dataset.era);
        if (!r) return;
        var w = EraMath.when(self.cal, r), tip = self.eraTipEl;
        tip.innerHTML = '<b>' + esc(r.era.name) + '</b><span>' + esc(w.range) + '</span><span>' + esc(w.len) +
          (EraMath.secret(self.cal, r) ? ' · hidden from players' : '') + '</span>';
        tip.hidden = false;
        var c = relRect(chip, self.calEl), cw = self.calEl.clientWidth, tw = tip.offsetWidth;
        tip.style.left = clampN(c.x, 8, Math.max(8, cw - tw - 8)) + 'px';
        tip.style.top = (c.y + c.h + 6) + 'px';
      };
      // A press or Escape puts the tooltip away until the pointer leaves the
      // chips: pressing re-renders the chips under a resting pointer, which
      // would otherwise bring it straight back over the opening panel.
      var tipMuted = false;
      this._hideEraTip = function (mute) { clearTimeout(tipTimer); self.eraTipEl.hidden = true; if (mute) tipMuted = true; };
      this.eraChipsEl.addEventListener('mouseover', function (e) {
        var chip = e.target.closest('.erachip');
        if (!chip || tipMuted) return;
        clearTimeout(tipTimer);
        tipTimer = setTimeout(function () { showTip(chip); }, 180);
      });
      this.eraChipsEl.addEventListener('mouseout', function (e) {
        if (!e.relatedTarget || !self.eraChipsEl.contains(e.relatedTarget)) { tipMuted = false; self._hideEraTip(); }
      });
      this.eraChipsEl.addEventListener('focusin', function (e) {
        var chip = e.target.closest('.erachip');
        // Focus handed back by Escape stays quiet; the next move shows it.
        if (tipMuted) { tipMuted = false; return; }
        if (chip && chip.matches(':focus-visible')) showTip(chip);
      });
      this.eraChipsEl.addEventListener('focusout', function () { self._hideEraTip(); });
      this.eraChipsEl.addEventListener('click', function (e) {
        var chip = e.target.closest('.erachip');
        if (!chip) return;
        self._hideEraTip(true);
        if (self._eraOpen != null && String(self._eraOpen) === chip.dataset.era) self.closeEraPanel({ refocus: chip });
        else self.openEraPanel(chip.dataset.era, chip);
      });
      this.eraPanelEl.addEventListener('click', function (e) {
        var t = e.target;
        if (t.closest('[data-era-close]')) { self.closeEraPanel({ refocus: true }); return; }
        var seg = t.closest('.rseg');
        if (seg) { self._eraJump(seg.dataset.era); return; }
        var ev = t.closest('[data-era-ev]');
        if (ev) { self._eraEventJump(ev); return; }
        if (t.closest('[data-era-all]')) { self._eraShowAll = true; self._renderEraEvents(); return; }
        if (t.closest('[data-era-manage]') && self.openEraManager) { self.closeEraPanel({ instant: true }); self.openEraManager(); }
      });
      var segTip = function (seg) {
        var r = self._eraRow(seg.dataset.era), tip = self.eraPanelEl.querySelector('.rtip');
        if (!r || !tip) return;
        tip.innerHTML = '<b>' + esc(r.era.name) + '</b><span>' + esc(EraMath.when(self.cal, r).range) + (EraMath.secret(self.cal, r) ? ' · hidden from players' : '') + '</span>';
        tip.hidden = false;
        var wrap = tip.parentNode, W = wrap.clientWidth, c = seg.offsetLeft + seg.offsetWidth / 2, tw = tip.offsetWidth;
        tip.style.left = clampN(c, tw / 2, Math.max(tw / 2, W - tw / 2)) + 'px';
      };
      var segHide = function () { var tip = self.eraPanelEl.querySelector('.rtip'); if (tip) tip.hidden = true; };
      this.eraPanelEl.addEventListener('mouseover', function (e) { var seg = e.target.closest('.rseg'); if (seg) segTip(seg); });
      this.eraPanelEl.addEventListener('mouseout', function (e) { if (e.target.closest('.rseg')) segHide(); });
      this.eraPanelEl.addEventListener('focusin', function (e) { var seg = e.target.closest('.rseg'); if (seg) segTip(seg); });
      this.eraPanelEl.addEventListener('focusout', segHide);
    },

    // openEraPanel unfolds the panel about one era, or switches an open
    // panel to it. The ribbon above the card shows every era the viewer may
    // see, with "you are here".
    openEraPanel: function (id, opener) {
      var r = this._eraRow(id), el = this.eraPanelEl, wasOpen = this._eraOpen != null;
      if (!r) return;
      this.hideGlance();
      if (this._hideEraTip) this._hideEraTip();
      this._eraOpen = r.era.id;
      this._eraOpener = opener || null;
      this._eraShowAll = false;
      var before = wasOpen ? el.offsetHeight : 0;
      el.innerHTML = this._eraPanelHTML(r);
      el.style.setProperty('--ea', sanitizeColor(r.era.color) || '#888');
      el.hidden = false;
      this._placeRibbonMarks();
      this._renderEraChips();
      this._loadEraEvents(r);
      var h = el.offsetHeight;
      stopAnims(el);
      if (!reducedMotion() && before !== h) {
        anim(el, [{ height: before + 'px', opacity: wasOpen ? 1 : 0 }, { height: h + 'px', opacity: 1 }], { duration: wasOpen ? 200 : 280, easing: 'cubic-bezier(.22,.8,.24,1)', fill: 'none' });
      }
      var head = el.querySelector('.ep-name');
      if (head && !wasOpen) head.focus({ preventScroll: true });
      if (this.eraField) this.eraField.wake();
      this._announce(r.era.name + ' era. ' + EraMath.when(this.cal, r).range + '.');
    },

    closeEraPanel: function (o) {
      o = o || {};
      var self = this, el = this.eraPanelEl;
      if (this._eraOpen == null) return;
      var opener = this._eraOpener, id = this._eraOpen;
      this._eraOpen = null;
      this._eraOpener = null;
      this._renderEraChips();
      var done = function () { el.hidden = true; el.innerHTML = ''; if (self.eraField) self._paintEraField(); };
      stopAnims(el);
      if (o.instant || reducedMotion()) done();
      else anim(el, [{ height: el.offsetHeight + 'px', opacity: 1 }, { height: '0px', opacity: 0 }], { duration: 220, easing: 'cubic-bezier(.22,.8,.24,1)' }).finished.then(done, done);
      if (o.refocus) {
        var back = o.refocus !== true ? o.refocus : (opener && opener.isConnected ? opener : this.eraChipsEl.querySelector('.erachip[data-era="' + id + '"]') || this.eraChipsEl.querySelector('.erachip'));
        if (back) back.focus({ preventScroll: true });
      }
    },

    _eraPanelHTML: function (r) {
      var self = this, cal = this.cal, list = this._eraRows(), shares = EraMath.ribbon(cal, list), w = EraMath.when(cal, r), e = r.era;
      var segs = list.map(function (x, i) {
        var a = sanitizeColor(x.era.color) || '#888', b = sanitizeColor(x.era.color_2) || a;
        return '<button type="button" class="rseg' + (EraMath.secret(cal, x) ? ' hid' : '') + (x === r ? ' cur' : '') + '" data-era="' + esc(x.era.id) + '" data-here="' + (shares[i].here == null ? '' : shares[i].here) + '"' +
          ' style="flex:' + shares[i].flex.toFixed(2) + ' 1 0px;--g:linear-gradient(90deg,' + a + ',' + b + ');--c:' + a + '"' +
          ' aria-label="' + esc(x.era.name + ', ' + EraMath.when(cal, x).range + '. Go to its first month.') + '"' + (x === r ? ' aria-current="true"' : '') + '></button>';
      }).join('');
      var desc = e.description ? String(e.description).split(/\n{2,}/).map(function (p) { return '<p>' + esc(p).replace(/\n/g, '<br>') + '</p>'; }).join('') : '';
      var lore = lorePageLink(this.campaignId, e.lore_entity_id, e.lore_entity_name);
      var note = e.dm_note ? '<div class="ep-note"><div class="nh"><i class="fa-solid fa-lock"></i>' + Chronicle.gmTerm() + '’s note, players never see this</div>' + esc(e.dm_note) + '</div>' : '';
      var manage = this.canAuthorDmOnly && this.openEraManager ? '<button type="button" class="ep-manage" data-era-manage><i class="fa-solid fa-pencil"></i>Edit eras</button>' : '';
      return '<div class="ep-ribbon"><div class="rtrack" role="group" aria-label="Eras, oldest to newest">' + segs + '</div><div class="raxis" aria-hidden="true"></div><div class="rtip" role="tooltip" hidden></div></div>' +
        '<div class="ep-card">' +
          '<div class="ep-head"><i class="esw" style="' + self._eraSwatch(e) + '"></i><div class="ep-main">' +
            '<h3 class="ep-name" tabindex="-1">' + esc(e.name) + '</h3>' +
            '<div class="ep-dates"><b>' + esc(w.range) + '</b><span>' + esc(w.len) + '</span></div>' +
            (EraMath.secret(cal, r) ? '<div class="ep-badge"><i class="fa-solid fa-eye-slash"></i>Hidden from players until it begins</div>' : '') +
          '</div><button type="button" class="ep-x" data-era-close aria-label="Close era"><i class="fa-solid fa-xmark"></i></button></div>' +
          '<div class="ep-body">' +
            '<div class="ep-col">' + (desc ? '<div class="ep-desc">' + desc + '</div>' : '') + lore + note + manage + '</div>' +
            '<div class="ep-col ep-events" aria-live="polite"><div class="ep-sh"><span>Key events</span><span class="cnt"></span></div><p class="ep-none">Loading…</p></div>' +
          '</div>' +
        '</div>';
    },

    // The ribbon's year labels and "you are here" need the laid-out widths.
    _placeRibbonMarks: function () {
      var wrap = this.eraPanelEl.querySelector('.ep-ribbon');
      if (!wrap) return;
      var cal = this.cal, ax = wrap.querySelector('.raxis'), W = wrap.clientWidth, prevRight = -99, self = this;
      ax.innerHTML = '';
      $$('.rhere', wrap).forEach(function (n) { n.remove(); });
      $$('.rseg', wrap).forEach(function (seg, p) {
        var r = self._eraRow(seg.dataset.era), x = seg.offsetLeft;
        if (!r) return;
        var lab = document.createElement('span');
        lab.textContent = (p === 0 ? 'Year ' : '') + r.start.y;
        ax.appendChild(lab);
        lab.style.left = x + 'px';
        if (x < prevRight + 8) lab.remove(); else prevRight = x + lab.offsetWidth;
        if (seg.dataset.here !== '') {
          var hx = x + seg.offsetWidth * +seg.dataset.here, h = document.createElement('div'), t = document.createElement('span');
          h.className = 'rhere'; t.textContent = 'you are here';
          h.appendChild(t); h.style.left = hx + 'px'; wrap.appendChild(h);
          t.style.left = Math.max(-hx, Math.min(W - hx - t.offsetWidth, -t.offsetWidth / 2)) + 'px';
        }
      });
      this._markRibbon();
    },
    // The eras the shown month belongs to are outlined on the ribbon.
    _markRibbon: function () {
      if (!this.eraPanelEl || this._eraOpen == null) return;
      var info = EraMath.month(this.cal, this._eraRows(), this.view.y, this.view.m), ids = {};
      if (info.first) ids[info.first.era.id] = 1;
      if (info.last) ids[info.last.era.id] = 1;
      $$('.rseg', this.eraPanelEl).forEach(function (s) { s.classList.toggle('showing', !!ids[s.dataset.era]); });
    },

    _eraJump: function (id) {
      var r = this._eraRow(id);
      if (!r) return;
      if (this.wingFor) this.closeWing({ instant: true, quiet: true });
      this.view = { y: r.start.y, m: r.start.m };
      this._eraFade = true;
      this.renderMonth();
      this.openEraPanel(r.era.id, this.eraChipsEl.querySelector('.erachip[data-era="' + r.era.id + '"]'));
      var seg = this.eraPanelEl.querySelector('.rseg[data-era="' + r.era.id + '"]');
      if (seg) seg.focus({ preventScroll: true });
    },

    _loadEraEvents: function (r) {
      var self = this, id = r.era.id;
      this._eraEvents = null;
      Chronicle.apiFetch(this._aud(this.apiBase + '/eras/' + encodeURIComponent(id) + '/events'))
        .then(function (resp) { return resp.ok ? resp.json() : null; })
        .then(function (body) {
          if (String(self._eraOpen) !== String(id)) return;
          self._eraEvents = body && Array.isArray(body.data) ? body : { data: [], total: 0, failed: !body };
          self._renderEraEvents();
        })
        .catch(function () {
          if (String(self._eraOpen) !== String(id)) return;
          self._eraEvents = { data: [], total: 0, failed: true };
          self._renderEraEvents();
        });
    },

    // Key events are the era's major-tier events; without any, its latest
    // events stand in. "Show all" lists everything the read returned.
    _renderEraEvents: function () {
      var box = this.eraPanelEl.querySelector('.ep-events'), body = this._eraEvents, cal = this.cal;
      if (!box || !body) return;
      var evs = body.data, keys = evs.filter(function (e) { return e.tier === 'major'; });
      var shown = this._eraShowAll ? evs : (keys.length ? keys : evs).slice(-4);
      var cnt = body.total + (body.total === 1 ? ' event' : ' events') + (keys.length ? ', ' + keys.length + ' key' : '');
      var h = '<div class="ep-sh"><span>Key events</span><span class="cnt">' + (body.failed ? '' : esc(cnt)) + '</span></div>';
      if (body.failed) h += '<p class="ep-none">Could not load this era’s events.</p>';
      else if (!evs.length) h += '<p class="ep-none">Nothing recorded in this era yet.</p>';
      else {
        h += '<ul class="ep-evs">' + shown.map(function (e) {
          return '<li><button type="button" data-era-ev="' + esc(e.id) + '" data-y="' + e.year + '" data-m="' + e.month + '" data-d="' + e.day + '">' +
            '<span class="t">' + esc(e.name) + (e.tier === 'major' ? '<span class="k" aria-label="key event">◆</span>' : '') + '</span>' +
            '<span class="w">' + esc(EraMath.fmt(cal, { y: e.year, m: e.month, d: e.day })) + '</span></button></li>';
        }).join('') + '</ul>';
        if (!this._eraShowAll && evs.length > shown.length) h += '<button type="button" class="ep-all" data-era-all>Show all ' + evs.length + ' events</button>';
        if (body.total > evs.length) h += '<p class="ep-none">Showing the first ' + evs.length + '.</p>';
      }
      box.innerHTML = h;
    },

    // An event in the panel goes to its day: the panel folds away and the
    // day's card opens on that event.
    _eraEventJump: function (btn) {
      var self = this, y = +btn.dataset.y, m = +btn.dataset.m, d = +btn.dataset.d, id = btn.dataset.eraEv;
      this.closeEraPanel({ instant: true });
      if (this.wingFor) this.closeWing({ instant: true, quiet: true });
      this.view = { y: y, m: m };
      this.renderMonth();
      this.fetchMonth(y, m).then(function () {
        if (self.view.y !== y || self.view.m !== m) return;
        self.openWing(dayKey(y, m, d), id);
      });
    },

    // The label on an era's first day: it opens the era panel too.
    _eraStartHTML: function (y, m, d) {
      var cal = this.cal, k = CalDate.dayIndex(cal, y, m, d);
      var r = this._eraRows().filter(function (x) { return x.startK === k; }).pop();
      if (!r) return '';
      var b = sanitizeColor(r.era.color_2) || sanitizeColor(r.era.color) || '#888';
      return '<span class="erastart" data-era-start="' + esc(r.era.id) + '" style="--es:' + b + '" title="' + esc(r.era.name) + ' begins"><span class="esl">' + esc(r.era.name) + ' begins</span><span class="ess" aria-hidden="true">New era</span></span>';
    },

    // --------------------------------------------------------------
    // Navigation
    // --------------------------------------------------------------
    goMonth: function (delta) {
      // A roll still running ends at once before the next step.
      this._endRoll();
      // A day's card belongs to its day; changing the month puts it away.
      if (this.wingFor) this.closeWing({ instant: true, quiet: true });
      var from = this.view, next = CalDate.shiftMonth(this.cal, this.view.y, this.view.m, delta);
      // One step rolls; a longer jump, a key and Off swap at once.
      var old = (delta === 1 || delta === -1) && !byKey() && !motionOff() ? this.stageEl.querySelector('.month') : null;
      if (old) {
        var rows = $$('.wk', old), last = rows[rows.length - 1];
        this._rollIn = { old: old, dir: delta, from: from, to: next, lastTop: last ? last.offsetTop : 0, stageH: this.stageEl.offsetHeight, oldH: old.offsetHeight };
      }
      this.view = next;
      this._eraFade = true;
      this.renderMonth();
      this._rollIn = null;
    },

    // The month changes as one strip: the earlier month sits above the later
    // one and the strip moves, so the months seem to join. The new month is
    // the grid itself, drawn at once and still fetching as ever; the old one
    // stays beside it only to leave. The week row both months share is drawn
    // once, where the two overlap. Calm cross-fades in place. A press while
    // it runs ends it first, so two months never stay on screen.
    _startRoll: function (ri) {
      var stage = this.stageEl, month = stage.querySelector('.month'), old = ri.old;
      if (!month || !old) return;
      var calm = reducedMotion(), dir = ri.dir, ms = rollMs(), ease = slideEase();
      var rows = $$('.wk', month), last = rows[rows.length - 1];
      var earlier = dir > 0 ? ri.from : ri.to, later = dir > 0 ? ri.to : ri.from;
      var shared = !calm && CalDate.sharedRow(this.cal, earlier, later);
      // How far the strip moves: the earlier month's height, less the row
      // the two share.
      var shift = dir > 0 ? (shared ? ri.lastTop : ri.oldH) : (shared && last ? last.offsetTop : month.offsetHeight);
      old.classList.add('leaving');
      old.classList.remove('dim');
      old.setAttribute('aria-hidden', 'true');
      old.inert = true;
      $$('[data-key]', old).forEach(function (n) { n.removeAttribute('data-key'); });
      stage.appendChild(old);
      // The stage clips while it rolls and is as tall as the taller month.
      if (ri.stageH > stage.offsetHeight) stage.style.minHeight = ri.stageH + 'px';
      stage.classList.add('rolling');
      var o = { duration: ms, easing: ease, fill: 'both' }, anims = [];
      var arrive = calm ? [{ opacity: 0 }, { opacity: 1 }] : [{ transform: 'translateY(' + (dir > 0 ? shift : -shift) + 'px)', opacity: 0 }, { transform: 'none', opacity: 1 }];
      anims.push(old.animate(calm ? [{ opacity: 1 }, { opacity: 0 }] : [{ transform: 'none', opacity: 1 }, { transform: 'translateY(' + (dir > 0 ? -shift : shift) + 'px)', opacity: 0 }], o), month.animate(arrive, o));
      // The era colours behind the days travel and arrive with the month;
      // the old month's colours are not carried along.
      var field = this.eraField;
      if (field && field.cv) anims.push(field.cv.animate(arrive, o));
      if (field && field.fade) { field.fade.style.transition = 'none'; field.fade.style.opacity = '0'; }
      var self = this, tok = (this._rollTok = (this._rollTok || 0) + 1);
      this._strip = { month: month, old: old, view: ri.to, anims: anims };
      Promise.all(anims.map(function (a) { return a.finished; })).then(function () { if (tok === self._rollTok) self._endRoll(); }, function () {});
    },

    _endRoll: function () {
      var r = this._strip;
      if (!r) return;
      this._strip = null;
      this._rollTok = (this._rollTok || 0) + 1;
      r.anims.forEach(function (a) { a.cancel(); });
      if (r.old.parentNode) r.old.parentNode.removeChild(r.old);
      this.stageEl.classList.remove('rolling');
      this.stageEl.style.minHeight = '';
    },

    goToday: function () {
      if (this.wingFor) this.closeWing({ instant: true, quiet: true });
      this.view = { y: this.cal.current_year, m: this.cal.current_month };
      this._eraFade = true;
      this.renderMonth();
      this.say('Jumped to today.');
    },

    // --------------------------------------------------------------
    // Event wiring
    // --------------------------------------------------------------
    _bindEvents: function () {
      var self = this;
      $('#cal5-prev', this.el).addEventListener('click', function () { self.goMonth(-1); });
      $('#cal5-next', this.el).addEventListener('click', function () { self.goMonth(1); });
      $('#cal5-todaybtn', this.el).addEventListener('click', function () { self.goToday(); });
      var lookback = $('#cal5-lookback', this.el);
      if (lookback) lookback.addEventListener('click', function () {
        // Read again first: an event may have been answered or deleted since.
        self._loadLookBack().then(function () { if (!self._passes || !self._passes.isOpen()) self.openLookBack(); });
      });
      $('#cal5-hub', this.el).addEventListener('click', function () { self.toggleHub(); });
      this._bindEras();
      // The owner's Moons button opens the sky's menu, which leads on to the phases.
      $('#cal5-moonbtn', this.el).addEventListener('click', function (e) {
        if (self.skyRail && !self._players) self.skyRail.toggle(e.detail === 0); else self.openMoonView();
      });
      var gnBtn = $('#cal5-gnbtn', this.el);
      if (gnBtn) {
        gnBtn.addEventListener('click', function () {
          if (self.gnListOpen()) self.closeGnList(); else self.openGnList();
        });
        $('#cal5-gnpop', this.el).addEventListener('click', function (e) {
          var pop = e.currentTarget, t = e.target;
          if (t.closest('[data-gn-all]')) { self.showAllNights(); return; }
          var mk = t.closest('[data-gn-make]');
          if (mk) { self._gnMake(mk); return; }
          var sk = t.closest('[data-gn-skip]');
          if (sk) { self._gnSkip(sk.getAttribute('data-gn-skip')); return; }
          var un = t.closest('[data-gn-undo]');
          if (un) { self._gnUnskip(un.getAttribute('data-gn-undo')); return; }
          if (t.closest('[data-gn-next]')) { pop.innerHTML = self._gnListHTML(self._gnNext || []); return; }
          var fb = t.closest('[data-gn-feed]');
          if (fb) { self.toggleGnFeed(fb); return; }
          var box = $('#cal5-gnfeed', pop);
          if (box && t.closest('[data-gn-copy]')) { self._copyGnFeed(t.closest('[data-gn-copy]'), $('[data-gn-feed-url]', box)); return; }
          if (box && t.closest('[data-gn-replace]')) { $('[data-gn-confirm]', box).hidden = false; return; }
          if (box && t.closest('[data-gn-replace-no]')) { $('[data-gn-confirm]', box).hidden = true; return; }
          if (box && t.closest('[data-gn-replace-yes]')) { $('[data-gn-confirm]', box).hidden = true; self._loadGnFeed(box, true); return; }
          var row = t.closest('[data-gn-go]');
          if (!row) return;
          self.closeGnList();
          self._openNight({ sessionId: row.getAttribute('data-gn-go'), date: row.getAttribute('data-gn-date') });
        });
      }
      var waitBtn = $('#cal5-waitbtn', this.el);
      if (waitBtn) {
        waitBtn.addEventListener('click', function () {
          if (self.waitOpen()) self.closeWaiting(); else self.openWaiting();
        });
        $('#cal5-waitpop', this.el).addEventListener('click', function (e) {
          var pr = e.target.closest('[data-wait-poll]');
          if (pr) {
            var p = (self.polls || []).filter(function (x) { return x.id === pr.dataset.waitPoll; })[0], o = p && self._pollLanding(p);
            if (!o) return; // not loaded here: its link opens it
            e.preventDefault();
            self.closeWaiting();
            self._openPollDate(o.date, self._pollId(p, o));
            return;
          }
          var row = e.target.closest('[data-wait-night]');
          if (!row) return;
          self.closeWaiting();
          self._openNight({ sessionId: row.getAttribute('data-wait-night'), date: row.getAttribute('data-wait-date') });
        });
      }
      var freeBtn = $('#cal5-freebtn', this.el);
      if (freeBtn) freeBtn.addEventListener('click', function () {
        if (self.fvEl.classList.contains('open')) self.closeFreeView(); else self.openFreeView();
      });
      this.fvEl.addEventListener('click', function (e) { self._fvHandleClick(e); });
      this.fvEl.addEventListener('submit', function (e) {
        var form = e.target.closest('[data-away-form]');
        if (!form) return;
        e.preventDefault();
        self._awaySubmit(form, function () { self.refreshFreeView(); });
      });
      this.fvEl.addEventListener('change', function (e) {
        if (e.target.matches('[data-fv-lines]')) self.setShowFree(e.target.checked);
      });
      this.scrimEl.addEventListener('click', function () { self.closeAllPanels(); });

      this._gnDragWire();
      this.stageEl.addEventListener('click', function (e) {
        // A game night just dropped on another day: its card opens, not the day.
        if (self._gnDragDone) { self._gnDragDone = false; return; }
        // While a poll's days are being picked, a day is picked, not opened.
        if (self._pollDraft) {
          var pick = e.target.closest('.day');
          if (pick && pick.dataset.key) self._pollToggle(pick.dataset.key);
          return;
        }
        var es = e.target.closest('[data-era-start]');
        if (es && !self.calEl.classList.contains('editing')) {
          e.stopPropagation();
          self.openEraPanel(es.dataset.eraStart, es.closest('.day'));
          return;
        }
        var mk = e.target.closest('.mk');
        var msil = e.target.closest('.msil');
        var day = e.target.closest('.day');
        if (mk) { self.openWing(day.dataset.key, mk.dataset.ev); return; }
        if (msil) { self.mvDay = msil.dataset.moonDay; self.openMoonView(); return; }
        if (day && day.dataset.key) self.openWing(day.dataset.key);
      });

      // Hover glance cards: ~140ms grow-from-anchor after a short rest,
      // gone the instant the pointer leaves (mousleave, not mouseout, so
      // moving onto a child doesn't retrigger). The card itself carries
      // pointer-events:none (calendar-view.css), so it can never "catch"
      // the pointer.
      var hoverTimer = null;
      this.stageEl.addEventListener('mouseover', function (e) {
        var mk = e.target.closest('.mk, .msil, .avl');
        if (!mk || mk === self._hoverAnchor) return;
        clearTimeout(hoverTimer);
        self._hoverAnchor = mk;
        hoverTimer = setTimeout(function () { self.showGlance(mk); }, 250);
      });
      this.stageEl.addEventListener('mouseleave', function () {
        clearTimeout(hoverTimer);
        self._hoverAnchor = null;
        self.hideGlance();
      }, true);

      var pollBar = $('#cal5-pollbar', this.el);
      pollBar.addEventListener('submit', function (e) {
        e.preventDefault();
        if (self._pollDraft) self._pollSubmit(e.target.closest('[data-poll-form]'));
      });
      pollBar.addEventListener('click', function (e) {
        if (e.target.closest('[data-poll-cancel]')) { self._pollEnd(); return; }
        var drop = e.target.closest('[data-poll-drop]');
        if (drop && self._pollDraft) {
          var p = drop.dataset.pollDrop.split('-');
          self._pollToggle(dayKey(+p[0], +p[1], +p[2]));
        }
      });
      pollBar.addEventListener('keydown', function (e) {
        if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); self._pollEnd(); }
      });
      this.wingEl.addEventListener('input', function (e) {
        var form = e.target.name === 'time' && e.target.closest('[data-plan-form]');
        if (!form) return;
        var warn = form.querySelector('.gpwarn');
        if (warn) warn.textContent = self._freeWarn(form.dataset.planForm, e.target.value);
      });
      this.wingEl.addEventListener('submit', function (e) {
        var form = e.target.closest('[data-plan-form]');
        if (form) { e.preventDefault(); self._submitPlan(form); return; }
        if (e.target.closest('[data-myday]')) e.preventDefault();
      });
      this.wingEl.addEventListener('click', function (e) {
        if (e.target.closest('[data-close]')) { if (!self._rollHolds()) self.closeWing(); return; }
        var roll = e.target.closest('[data-roll-one]');
        if (roll) { self._toggleRoll(roll); return; }
        var plan = e.target.closest('[data-plan]');
        if (plan) { self._openPlan(plan.dataset.plan, parseInt(plan.dataset.planAt, 10) || 19); return; }
        var mvWord = e.target.closest('[data-gn-move]'), mvBox = mvWord && mvWord.closest('[data-ev]');
        if (mvBox) { var mvNight = self._findNight(mvBox.dataset.ev); if (mvNight) self._gnMoveOpen(mvNight, mvWord, true); return; }
        var planIcon = e.target.closest('[data-plan-icon]');
        if (planIcon) { self._openPlan(planIcon.dataset.planIcon, self._planStartFor(planIcon.dataset.planIcon)); return; }
        if (e.target.closest('[data-plan-cancel]')) { self._closePlan(); return; }
        if (e.target.closest('[data-pl-mine]')) { self.openPlanner({ paint: true }); return; }
        if (self._myDayClick(e)) return;
        var gnNew = e.target.closest('[data-gn-new]');
        if (gnNew) { self._gnChooseFor = null; self._gnOpenEditor(null, gnNew.dataset.gnNew); return; }
        var choose = e.target.closest('[data-gn-choose]');
        if (choose) { self._gnChooseFor = self._gnChooseFor === choose.dataset.gnChoose ? null : choose.dataset.gnChoose; self.refreshWing(); return; }
        var pollNew = e.target.closest('[data-poll-new]');
        if (pollNew) { self._gnChooseFor = null; self._pollStart([pollNew.dataset.pollNew]); return; }
        if (self._pollClick(e)) return;
        var more = e.target.closest('[data-plan-more]');
        if (more) { self._planMore(more.closest('[data-plan-form]')); return; }
        if (self._gnHandleClick(e)) return;
        if (e.target.closest('[data-sky-day]')) { var sd = parseDayKey(self.wingFor); self.previewSky(sd.y, sd.m, sd.d); return; }
        var mv = e.target.closest('[data-party-move]');
        if (mv) { self.showPartyMove(mv); return; }
        var mr = e.target.closest('.mrow');
        if (mr) { self.mvMoonId = mr.dataset.moon; self.mvDay = self.wingFor; self.openMoonView(); return; }
        var bell = e.target.closest('[data-bell]');
        if (bell) { self._ringBell(bell); return; }
        var evd = e.target.closest('.evd');
        if (evd) self.openEventDetail(evd.dataset.ev);
      });
      this.flapEl.addEventListener('click', function (e) {
        if (e.target.closest('[data-close]')) self.closeFlap();
      });
      // A desktop card scrolls in its second leaf, so the wheel over its
      // head and the scrolling keys on the card itself move that leaf.
      [this.wingEl, this.flapEl].forEach(function (card) {
        var scroller = function () { return (!isPhone() && card.querySelector('.lscroll')) || card; };
        card.addEventListener('wheel', function (e) {
          var sc = scroller();
          if (sc === card || e.ctrlKey || sc.contains(e.target) || sc.scrollHeight <= sc.clientHeight) return;
          e.preventDefault();
          sc.scrollTop += e.deltaY * (e.deltaMode === 1 ? 16 : e.deltaMode === 2 ? sc.clientHeight : 1);
        }, { passive: false });
        card.addEventListener('keydown', function (e) {
          var sc = scroller();
          if (sc === card || e.target !== card || e.altKey || e.ctrlKey || e.metaKey) return;
          var k = e.key, pg = sc.clientHeight * 0.875;
          var d = k === 'ArrowDown' ? 40 : k === 'ArrowUp' ? -40 : k === 'PageDown' || (k === ' ' && !e.shiftKey) ? pg : k === 'PageUp' || k === ' ' ? -pg : k === 'End' ? sc.scrollHeight : k === 'Home' ? -sc.scrollHeight : 0;
          if (!d) return;
          e.preventDefault();
          sc.scrollBy({ top: d, behavior: reducedMotion() ? 'auto' : 'smooth' });
        });
      });
      this.evpEl.addEventListener('click', function (e) {
        if (e.target.closest('[data-close]')) { self.closeEventDetail(); return; }
        if (e.target.closest('[data-gn-edit]')) { self._gnOpenEditor(self._findNight(self.evpEl.dataset.ev)); return; }
        if (self._gnExtraClick(e)) return;
        if (self._evPagesClick(e)) return;
        if (self._evOutcomeClick(e)) return;
        if (self._gnRemindClick(e)) return;
        self._gnHandleClick(e);
      });
      this.evpEl.addEventListener('input', function (e) {
        var box = e.target.closest && e.target.closest('[data-gn-extra]');
        // The line being typed is kept when the log redraws around it.
        if (box && e.target.matches('[data-gn-line-in]')) self._gnLogState(box.dataset.gnExtra + '|' + box.dataset.gnDate).draft = e.target.value;
        if (e.target.matches('[data-gn-link-q]')) self._gnLinkSearch(e.target);
        else if (e.target.matches('[data-evp-link-q]')) self._evLinkSearch(e.target);
      });
      // Enter saves a game night's note; Escape puts the note away without
      // closing the card around it.
      [this.wingEl, this.evpEl].forEach(function (card) {
        card.addEventListener('keydown', function (e) {
          if (!e.target.matches || !e.target.matches('[data-gn-note-input]')) return;
          var box = e.target.closest('.rsvp[data-gnr]');
          if (e.key === 'Enter') { e.preventDefault(); box.querySelector('[data-gn-note="save"]').click(); }
          else if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); box.querySelector('[data-gn-note="cancel"]').click(); }
        });
      });
      this.evpEl.addEventListener('keydown', function (e) { self._gnLogKey(e); });
      this.evpEl.addEventListener('change', function (e) {
        var box = e.target.closest && e.target.closest('[data-gn-extra]');
        if (!box || !e.target.matches('[data-gn-line-aud]')) return;
        self._gnLogState(box.dataset.gnExtra + '|' + box.dataset.gnDate).aud = e.target.value;
        var ic = e.target.parentNode.querySelector('i'), aw = gnAudWords(e.target.value);
        if (ic) ic.className = 'fa-solid ' + aw.icon;
      });
      this.mvEl.addEventListener('click', function (e) {
        if (e.target.closest('[data-close]')) self.closeMoonView();
        var strip = e.target.closest('.msi');
        if (strip) self.selectMoon(strip.dataset.moon);
        var tick = e.target.closest('[data-mv-day]');
        if (tick) { self.mvDay = tick.dataset.mvDay; self._refreshMv(); }
        var rm = e.target.closest('[data-mv-remove]');
        if (rm) self._removePhaseEvent(rm.dataset.mvRemove, rm);
      });
      this.popEl.addEventListener('click', function (e) {
        if (e.target.closest('[data-close]')) { self.closePop(); return; }
        var how = e.target.closest('[data-gnmove]');
        if (how) { self._gnMoveSave(how.closest('[data-gnmove-form]'), how.dataset.gnmove, how); return; }
        var to = e.target.closest('[data-party-to]');
        if (to) { self._moveParty(to.dataset.partyTo, false); return; }
        if (e.target.closest('[data-party-clear]')) self._moveParty('', true);
      });
      this.popEl.addEventListener('input', function (e) {
        var form = e.target.closest && e.target.closest('[data-gnmove-form]');
        if (!form) return;
        if (e.target.name === 'date' && /^\d{4}-\d{2}-\d{2}$/.test(e.target.value)) {
          form.dataset.to = e.target.value;
          form.querySelector('.gmh').textContent = 'To ' + realDateWords(e.target.value);
        }
        form.querySelector('.gpwarn').textContent = self._freeWarn(form.dataset.to, form.elements.time.value);
      });
      this.popEl.addEventListener('submit', function (e) {
        var mv = e.target.closest('[data-gnmove-form]');
        if (mv) { e.preventDefault(); self._gnMoveSave(mv, mv.dataset.only ? 'one' : 'all'); return; }
        var form = e.target.closest('[data-today-form]');
        if (!form) return;
        e.preventDefault();
        var d = self._readTodayForm(form), err = form.querySelector('.sterr'), go = form.querySelector('[type="submit"]');
        if (d.error) { err.textContent = d.error; err.hidden = false; return; }
        go.disabled = true;
        self._saveToday(d).then(function (msg) {
          go.disabled = false;
          if (msg) { err.textContent = msg; err.hidden = false; return; }
          self.closePop();
        });
      });
      $('#cal5-todaypill', this.el).addEventListener('click', function (e) {
        var set = e.target.closest('[data-today-set]');
        if (!set) return;
        if (self.popEl.classList.contains('open')) { self.closePop(); return; }
        if (self._timeShowing()) { self.closeTimeBar(); return; }
        self.openTimeBar(set);
      });
      // While the time bar is up, a click on a day looks at that day, at the
      // same time of day, instead of opening its card. Editing picks days,
      // so there the editor keeps the click.
      this.stageEl.addEventListener('click', function (e) {
        if (!self._timeShowing() || (self._editor && self._editor.editing)) return;
        var day = e.target.closest('.day[data-key]');
        if (!day) return;
        e.stopPropagation();
        e.preventDefault();
        var k = parseDayKey(day.dataset.key), p = self._lookAt();
        self._lookTo({ y: k.y, m: k.m, d: k.d, h: p.h, min: p.min });
      }, true);

      // Keyboard: arrows move the roving day, T jumps to today, Page
      // Up/Down change month, Enter/Space open the focused day.
      this.stageEl.addEventListener('keydown', function (e) {
        var day = e.target.closest('.day');
        if (!day) return;
        var handled = true;
        switch (e.key) {
          case 'ArrowRight': self._moveRoving(1); break;
          case 'ArrowLeft': self._moveRoving(-1); break;
          case 'ArrowDown': self._moveRoving(CalDate.weekLen(self.cal)); break;
          case 'ArrowUp': self._moveRoving(-CalDate.weekLen(self.cal)); break;
          case 'Enter': case ' ': day.click(); break;
          case 't': case 'T': self.goToday(); break;
          case 'PageUp': self.goMonth(e.shiftKey ? -12 : -1); break;
          case 'PageDown': self.goMonth(e.shiftKey ? 12 : 1); break;
          default: handled = false;
        }
        if (handled) e.preventDefault();
      });

      this._resizeHandler = function () {
        if (self.wingFor) self.closeWing({ instant: true, quiet: true });
        if (self._pf.state !== 'closed') self.closeFlap({ instant: true, quiet: true });
        if (self._hideEraTip) self._hideEraTip();
        self._placeRibbonMarks();
      };
      window.addEventListener('resize', this._resizeHandler);

      // Escape closes whichever panel is open (motion rule #760: "every
      // panel works from the keyboard"), innermost first: the event detail
      // overlay before the day wing it grew out of, so Escape steps back
      // one layer at a time rather than closing everything at once.
      this._escHandler = function (e) {
        if (e.key !== 'Escape') return;
        if (self._hideEraTip) self._hideEraTip(true);
        if (self._passes && self._passes.isOpen()) { self._passes.notNow(); return; }
        if (self.waitOpen()) { self.closeWaiting({ refocus: true }); return; }
        if (self.gnListOpen()) { self.closeGnList({ refocus: true }); return; }
        if (self.plannerOpen()) { self.closePlanner(); return; }
        if (self.evpEl.classList.contains('open')) { self.closeEventDetail(); return; }
        if (self.mvEl.classList.contains('open')) { self.closeMoonView(); return; }
        if (self.fvEl.classList.contains('open')) { self.closeFreeView(); return; }
        if (self._pf.state !== 'closed') { self.closeFlap(); return; }
        if (self.popEl.classList.contains('open')) { self.closePop(); return; }
        if (self._roll) { if (!self._rollHolds()) self._roll.close(); return; }
        // Mid-fold, a queued close can be lost if the opening is superseded,
        // so a key closes at once, as other keyboard closes do.
        if (self.wingFor) { self.closeWing(self._pw.state === 'opening' ? { instant: true } : undefined); return; }
        if (self._eraOpen != null) { self.closeEraPanel({ refocus: true }); return; }
        if (self._timeShowing()) self.closeTimeBar();
      };
      document.addEventListener('keydown', this._escHandler);

      // The moon and Who's free views sit over the month, so a press
      // anywhere else in the calendar closes them, the way the day and era
      // cards give way to a press on the grid; presses that open them again
      // are left to do that. The day card also gives way to a press
      // outside the calendar, so it never traps the page, unless it holds
      // a form being filled in. A press on another day is the grid's own:
      // it moves the card.
      this._mvOffHandler = function (e) {
        var t = e.target;
        if (!(t instanceof Element) || self.evpEl.contains(t)) return;
        var inside = self.el.contains(t);
        if (self.waitOpen() && !t.closest('#cal5-waitpop, #cal5-waitbtn')) self.closeWaiting();
        if (self.gnListOpen() && !t.closest('#cal5-gnpop, #cal5-gnbtn')) self.closeGnList();
        if (inside && self.mvEl.classList.contains('open') && !self.mvEl.contains(t) && !t.closest('#cal5-moonbtn, .msil, .mrow')) self.closeMoonView();
        if (inside && self.fvEl.classList.contains('open') && !self.fvEl.contains(t) && !t.closest('#cal5-freebtn') && !self._awayHolds(function () { self.refreshFreeView(); })) self.closeFreeView();
        if (self.popEl.classList.contains('open') && !self.popEl.contains(t) && !t.closest('#cal5-hub, #cal5-todaypill')) self._popOff();
        if (!self.wingFor || self.wingEl.contains(t) || self.wingEl.querySelector('form')) return;
        if ((inside ? !t.closest('.day[data-key], #cal5-freebtn') :
            !t.closest('dialog, [role="dialog"], [aria-modal="true"]')) && !self._rollHolds()) self.closeWing();
      };
      document.addEventListener('pointerdown', this._mvOffHandler, true);
    },

    _moveRoving: function (delta) {
      var buttons = $$('.day[data-key]', this.stageEl);
      var idx = buttons.findIndex(function (b) { return b === document.activeElement; });
      var next = buttons[Math.max(0, Math.min(buttons.length - 1, (idx < 0 ? 0 : idx) + delta))];
      if (!next) return;
      next.focus({ preventScroll: false });
      // An open card goes with the focus, at once: it is a key.
      if (next.dataset.key && this.wingFor && next.dataset.key !== this.wingFor) this._followWing(next.dataset.key);
    },

    anyPanelOpen: function () {
      return !!this.wingFor || this._pf.state !== 'closed' || this.evpEl.classList.contains('open') ||
        this.mvEl.classList.contains('open') || this.popEl.classList.contains('open') || this.fvEl.classList.contains('open');
    },

    _updateScrim: function () {
      this.scrimEl.classList.toggle('on', this.anyPanelOpen() && window.matchMedia('(max-width:600px)').matches);
    },

    // o.instant takes them down without their motion.
    closeAllPanels: function (o) {
      if (this.wingFor) this.closeWing(o);
      this.closeEraPanel({ instant: o && o.instant });
      this.closeFlap(o);
      this.closeEventDetail();
      this.closeMoonView();
      this.closeFreeView();
      this.closePlanner(true);
      this.closePop();
      if (window.Chronicle && Chronicle.calendarGameNight) Chronicle.calendarGameNight.close(this, true);
    },

    // --------------------------------------------------------------
    // The day's card. A second press on its day folds it back; another
    // day's press folds this one away first. A press that comes while a
    // card is moving waits for the motion to finish.
    // --------------------------------------------------------------
    openWing: function (key, highlightEventId) {
      var self = this, P = this._pw;
      this.hideGlance();
      if (P.state === 'opening' || P.state === 'closing') { P.next = function () { self.openWing(key, highlightEventId); }; return; }
      if (this.wingFor === key) {
        if (highlightEventId) this._pickRow(highlightEventId); else if (!this._rollHolds()) this.closeWing();
        return;
      }
      if (this.wingFor && this._rollHolds()) return;
      // A press (not Enter or Space, which toggle) on another day while a
      // card lies open carries the card over instead of folding it away.
      if (this.wingFor && !highlightEventId && !byKey() && this._followWing(key)) return;
      var go = function () { if (!self.wingFor) self._showWing(key, highlightEventId); };
      if (this.wingFor) this.closeWing({ quiet: true, fast: true }).then(go);
      else if (this._pf.state !== 'closed') this.closeFlap({ quiet: true }).then(go);
      else go();
    },

    _showWing: function (key, highlightEventId) {
      var self = this, P = this._pw, btn = this.stageEl.querySelector('.day[data-key="' + key + '"]');
      if (!btn) return;
      resetCard(this.wingEl);
      this.wingEl.innerHTML = this._wingHTML(parseDayKey(key), highlightEventId);
      this.wingFor = key;
      this._markOpenDay(btn);
      var g = isPhone() ? null : wingGeometry(this.wingEl, btn, this.calEl);
      if (g) placeCard(this.wingEl, g);
      var row = highlightEventId ? this.wingEl.querySelector('.evd[data-ev="' + highlightEventId + '"]') : null;
      if (row) showInCard(row, this.wingEl);
      var depth = pressDepth(btn), dc = btn.querySelector('.dc');
      P.src = btn;
      P.g = g;
      P.press = [{ el: dc, depth: depth }, { el: btn, pseudo: '::before', depth: depth }];
      // The day's own marks go into its card, the pressed mark first; the
      // card's icons wait for them.
      P.pairs = [];
      P.carried = false;
      if (!reducedMotion() && !byKey() && btn.querySelector('.mk')) {
        P.pairs = carryPairs(btn, this.wingEl);
        if (highlightEventId) P.pairs.sort(function (a, b) { return (b.id === highlightEventId) - (a.id === highlightEventId); });
        P.pairs.forEach(function (p) { p.ric.classList.add('wait'); });
        packMarks(btn, P.pairs, false);
        P.carried = true;
      }
      this._updateScrim();
      openCard(P, this.calEl).then(function (ok) {
        if (!ok) return;
        if (self._wingStale === self.wingFor) { self._wingStale = null; self.refreshWing(); }
        // A close asked for while it opened runs next; the card keeps out of focus's way.
        if (!P.next && focusStaysWith(self.wingEl, btn)) self.wingEl.focus({ preventScroll: true });
        if (row && row.isConnected) row.classList.add('pulse');
        var n = P.next; P.next = null; if (n) n();
      });
    },

    // A card that is fully open, with nothing being filled in, moves to the
    // day pressed (or arrowed to) instead of folding away and out again.
    // False means it did not: the caller closes and opens as before.
    _canFollow: function () {
      var P = this._pw;
      return !!(this.wingFor && P.state === 'open' && P.g && !isPhone() && !this._roll && !this._awayForm &&
        !this.calEl.classList.contains('editing') && !this.wingEl.querySelector('form') && !this.evpEl.classList.contains('open') &&
        !(window.Chronicle && Chronicle.isDirty && Chronicle.isDirty()));
    },

    _followWing: function (key) {
      if (!this._canFollow()) return false;
      var P = this._pw, el = this.wingEl, calEl = this.calEl, btn = this.stageEl.querySelector('.day[data-key="' + key + '"]'), old = P.src;
      if (!btn || btn === old) return false;
      var instant = byKey() || motionOff(), calm = !instant && reducedMotion();
      var from = relRect(el, calEl), had = el.contains(document.activeElement), ghost = null;
      settleMoved(P);
      if (calm) {
        // The old place fades out under the new one fading in.
        ghost = el.cloneNode(true);
        ghost.removeAttribute('id');
        ghost.setAttribute('aria-hidden', 'true');
        ghost.inert = true;
        ghost.style.pointerEvents = 'none';
        calEl.insertBefore(ghost, el);
        P.ghost = ghost;
      }
      stopAnims(el, true);
      if (old && old.isConnected) { unpackMarks(old); old.classList.remove('sel'); old.removeAttribute('aria-expanded'); }
      this._planFor = null;
      this._gnChooseFor = null;
      this._pollPicking = null;
      el.innerHTML = this._wingHTML(parseDayKey(key));
      this.wingFor = key;
      this._markOpenDay(btn);
      el.style.maxHeight = '';
      var g = wingGeometry(el, btn, calEl), depth = pressDepth(btn);
      placeCard(el, g);
      P.src = btn;
      P.g = g;
      P.press = [{ el: btn.querySelector('.dc'), depth: depth }, { el: btn, pseudo: '::before', depth: depth }];
      P.pairs = [];
      P.carried = false;
      // The new day's marks are already in the card's icons: no flight.
      if (!instant && !calm && btn.querySelector('.mk')) {
        btn.classList.add('packed');
        $$('.mk, .more', btn).forEach(function (m) { stopAnims(m); });
        P.carried = true;
      }
      if (!instant) {
        var ms = travelMs();
        P.moved = true;
        if (calm) {
          el.animate([{ opacity: 0 }, { opacity: 1 }], { duration: ms, easing: 'ease-out' });
          ghost.animate([{ opacity: 1 }, { opacity: 0 }], { duration: ms, easing: 'ease-in', fill: 'forwards' }).finished.then(function () { if (P.ghost === ghost) P.ghost = null; ghost.remove(); }, function () {});
        } else {
          el.animate([{ transform: 'translate(' + (from.x - g.final.x).toFixed(1) + 'px,' + (from.y - g.final.y).toFixed(1) + 'px)' }, { transform: 'none' }], { duration: ms, easing: slideEase() });
          // The words change as the card sets off, dimmed and never blank:
          // an empty sheet in flight reads as a flash.
          var content = el.querySelectorAll('.lf1 > *, .lf2 > *'), fade = Math.round(ms * 0.6);
          for (var i = 0; i < content.length; i++) content[i].animate([{ opacity: 0.45 }, { opacity: 1 }], { duration: fade, easing: 'cubic-bezier(0.16, 1, 0.3, 1)' });
        }
      } else if (ghost) { ghost.remove(); P.ghost = null; }
      if (had) el.focus({ preventScroll: true });
      var d = parseDayKey(key), n = this.eventsOnDay(d.y, d.m, d.d).length;
      this._announce(this._dateLabel(d.y, d.m, d.d) + '. ' + (n ? n + (n === 1 ? ' event' : ' events') : 'Nothing on the calendar') + '.');
      return true;
    },

    // The open day turns to paper and the rest of the month recedes.
    _markOpenDay: function (btn) {
      btn.classList.add('sel');
      btn.setAttribute('aria-expanded', 'true');
      var m = btn.closest('.month');
      if (m) m.classList.add('dim');
    },

    // A mark of the day that is already open picks that event out.
    _pickRow: function (id) {
      $$('.evd.hl', this.wingEl).forEach(function (r) { r.classList.remove('hl', 'pulse'); });
      var row = this.wingEl.querySelector('.evd[data-ev="' + id + '"]');
      if (!row) return;
      row.classList.add('hl');
      showInCard(row, this.wingEl);
      void row.offsetWidth;
      row.classList.add('pulse');
    },

    // Redraws the open card's words in place (after an edit or a fetch
    // re-renders the month), keeping where its list was scrolled to.
    // A read that lands while the card is still unfolding would be dropped
    // by refreshWing, so it waits for the card to finish opening instead.
    _refreshWingOnceOpen: function () {
      if (this._pw.state === 'opening') this._wingStale = this.wingFor;
      else this.refreshWing();
    },

    refreshWing: function () {
      // Never under a form being filled in: its own save refreshes after.
      // Nor under an open roller: it refreshes when it closes.
      if (!this.wingFor || this._pw.state !== 'open' || this.wingEl.querySelector('form') || this._roll) return;
      var sc = this.wingEl.querySelector('.lscroll') || this.wingEl, top = sc.scrollTop;
      this.wingEl.innerHTML = this._wingHTML(parseDayKey(this.wingFor));
      (this.wingEl.querySelector('.lscroll') || this.wingEl).scrollTop = top;
      var btn = this.stageEl.querySelector('.day[data-key="' + this.wingFor + '"]');
      if (btn) { this._pw.src = btn; this._markOpenDay(btn); }
    },

    // Folds the card back into its day. o.fast when another day is
    // waiting, o.instant without motion, o.quiet to leave focus alone.
    closeWing: function (o) {
      o = o || {};
      var self = this, P = this._pw;
      if (!this.wingFor) return Promise.resolve();
      this._planFor = null;
      this._gnChooseFor = null;
      this._pollPicking = null;
      if (P.state === 'opening' && !o.instant) return new Promise(function (res) { P.next = function () { self.closeWing(o).then(res); }; });
      if (P.state === 'closing' && !o.instant) return P.closing || Promise.resolve();
      if (this.evpEl.classList.contains('open')) this.closeEventDetail();
      var btn = P.src, had = this.wingEl.contains(document.activeElement) || this.evpEl.contains(document.activeElement);
      P.closing = closeCard(P, this.calEl, o).then(function (ok) {
        if (!ok) return;
        if (btn) { btn.classList.remove('sel'); btn.removeAttribute('aria-expanded'); }
        $$('.day.sel', self.stageEl).forEach(function (d) { d.classList.remove('sel'); d.removeAttribute('aria-expanded'); });
        $$('.month.dim', self.stageEl).forEach(function (m) { m.classList.remove('dim'); });
        self.wingEl.innerHTML = '';
        self._roll = null;
        self.wingFor = null;
        P.closing = null;
        self._updateScrim();
        if (!o.quiet && had && btn && btn.isConnected && focusStaysWith(self.wingEl, self.evpEl)) btn.focus({ preventScroll: true });
        var n = P.next; P.next = null; if (n) n();
      });
      this._updateScrim();
      return P.closing;
    },

    // What an event's repeat says in words: a rule as its sentence, a plain
    // repeat as its type.
    repeatText: function (ev) {
      var R = Chronicle.calendarRule;
      if (ev.recurrence_type === 'rule') {
        if (!ev.recurrence_rule || !R) return 'Repeats by a rule';
        return 'Repeats: ' + R.summaryInline(R.fromRule(ev.recurrence_rule), this.ruleEnv(ev.id));
      }
      return 'Repeats ' + ev.recurrence_type;
    },

    // loadEventIndex fetches the calendar-wide event list (id, name, date;
    // the server applies the viewer's visibility) once per drawer open, so a
    // new event shows up the next time. Resolves true when the list was
    // read; on failure ruleEnv keeps using the months loaded so far.
    loadEventIndex: function () {
      var self = this, gen = this._audGen;
      return Chronicle.apiFetch(this._aud(this.apiBase + '/events/index'))
        .then(function (resp) { return resp.ok ? resp.json() : null; })
        .then(function (body) {
          if (!body || !Array.isArray(body.data) || gen !== self._audGen) return false;
          self._eventIndex = body.data;
          return true;
        })
        .catch(function () { return false; });
    },

    // A calendar read made while the DM looks as the players do asks for
    // the players' audience, so the server leaves out what they may not see.
    _aud: function (url) {
      return this._players ? url + (url.indexOf('?') < 0 ? '?' : '&') + 'audience=players' : url;
    },

    // setPlayersView reloads the calendar as any player sees it, or back as
    // this viewer sees it. Everything cached was read for the other audience,
    // so it is dropped and the open cards close. Resolves false if the
    // calendar could not be read, leaving the view as it was.
    setPlayersView: function (on) {
      on = !!on;
      if (on === this._players) return Promise.resolve(true);
      // Never under the editor: a form built from the players' calendar
      // would save over what they may not see.
      if (on && this._editor && this._editor.editing) return Promise.resolve(false);
      if (this._pvPending) return this._pvPending;
      var self = this;
      if (on) this._dmFlags = { canAuthorDmOnly: this.canAuthorDmOnly, freeDirector: this.freeDirector, showFree: this.showFree };
      var url = this.apiBase + (on ? '?audience=players' : '');
      this._pvPending = Chronicle.apiFetch(url, { headers: { Accept: 'application/json' } })
        .then(function (resp) { return resp.ok ? resp.json() : null; })
        .catch(function () { return null; })
        .then(function (cal) {
          self._pvPending = null;
          if (!cal || !cal.id) { self.say(on ? 'Could not load what players see.' : 'Could not load the calendar.'); return false; }
          self.closeAllPanels({ instant: true });
          if (self._timeUp) self.closeTimeBar();
          if (self.skyRail) self.skyRail.hide(true);
          self._players = on;
          self._audGen++;
          var dm = self._dmFlags;
          self.canAuthorDmOnly = on ? false : dm.canAuthorDmOnly;
          self.freeDirector = on ? false : dm.freeDirector;
          self.showFree = on ? false : dm.showFree;
          MoonMath.index(cal);
          self.cal = cal;
          self.eventsByMonth = {};
          self.rollsByMonth = {};
          self.weatherByYear = {};
          self.placeWxByYear = {};
          self.forecastByDay = {};
          self._forecastP = null;
          self._eventIndex = null;
          self._evPages = {};
          self._skySig = null;
          self.calEl.classList.toggle('pv', on);
          self.renderMonth();
          self.renderToday();
          self._loadLookBack();
          self.renderLegend();
          self.fetchMonth(self.cal.current_year, self.cal.current_month).then(function () { self._skyDay(); });
          self.say(on ? 'Showing the calendar as players see it.' : 'Showing everything again.');
          return true;
        });
      return this._pvPending;
    },

    // What the rule editor and sentences may name on this calendar: its
    // moons, seasons, weekdays, months and its events (the calendar-wide
    // index when it loaded, plus the months already read, whose rows carry
    // the rules). An event that repeats relative to another cannot be an
    // anchor, so it is not offered, and neither is the event being edited.
    ruleEnv: function (exceptId) {
      var self = this, seen = {}, all = [], names = this._eventNames || (this._eventNames = {});
      Object.keys(this.eventsByMonth).forEach(function (k) {
        (self.eventsByMonth[k] || []).forEach(function (e) {
          if (seen[e.id]) return;
          seen[e.id] = true;
          names[e.id] = e.name;
          all.push(e);
        });
      });
      (this._eventIndex || []).forEach(function (e) {
        if (seen[e.id]) return;
        seen[e.id] = true;
        names[e.id] = e.name;
        all.push(e);
      });
      var events = all.filter(function (e) {
        if (e.id === exceptId || e.anchorable === false) return false;
        var r = e.recurrence_type === 'rule' && e.recurrence_rule;
        return !(r && (r.match || []).some(function (c) { return c.kind === 'relative_to_event' || c.kind === 'after_event'; }));
      }).map(function (e) { return { id: e.id, name: e.name }; });
      return { cal: this.cal, events: events, hiddenOk: this.canAuthorDmOnly === true, eventName: function (id) { return names[id]; } };
    },

    // "14 Harvestide" (with the year when it is not the calendar's own).
    _dateLabel: function (y, m, d) {
      var cal = this.cal, mo = (cal.months || [])[m - 1];
      return d + ' ' + (mo ? mo.name : m) + (y !== cal.current_year ? ' ' + y : '');
    },

    // "Add an event", with "Roll one" beside it for the DM team: rolling a
    // happening onto a day makes a DM-only event, so only they get it.
    _addRowHTML: function () {
      var add = '<button type="button" class="addev" data-add-event><i class="fa-solid fa-plus"></i>Add an event</button>';
      if (!this.canAuthorDmOnly || !(window.Chronicle && Chronicle.RollTables)) return add;
      return '<div class="rtd-open">' + add + '<button type="button" class="addev" data-roll-one aria-expanded="false"><i class="fa-solid fa-dice"></i>Roll one</button></div>';
    },

    // _rollHolds keeps the day card open while it holds a roll not yet put
    // on the day: the roller asks first, in its slip, instead of closing.
    _rollHolds: function () {
      if (this._roll && this._roll.isDirty()) { this._roll.nag(); return true; }
      return false;
    },

    // _toggleRoll opens the roller under the day card's "Roll one", or puts
    // it away again (unless it holds a roll).
    _toggleRoll: function (btn) {
      var self = this;
      if (this._roll) { if (!this._rollHolds()) this._roll.close(); return; }
      var d = parseDayKey(this.wingFor), cal = this.cal;
      var mc = CalDate.monthCount(cal), monthDef = (cal.months || [])[((d.m - 1) % mc + mc) % mc];
      var label = (monthDef ? monthDef.name : d.m) + ' ' + d.d;
      var host = document.createElement('div');
      btn.closest('.rtd-open').insertAdjacentElement('afterend', host);
      btn.setAttribute('aria-expanded', 'true');
      var handle = Chronicle.RollTables.mountDay(host, {
        campaignId: this.campaignId,
        calendar: cal,
        date: { year: d.y, month: d.m, day: d.d },
        why: function (r) {
          var abs = CalDate.dayIndex(cal, d.y, d.m, d.d), w = '';
          var moon = (r.moon && (cal.moons || []).filter(function (mo) { return mo.name === r.moon; })[0]) || self.mainMoon();
          if (moon && (self.canAuthorDmOnly || MoonMath.revealed(moon, abs))) w += '<em><i class="fa-solid fa-moon"></i> ' + esc(moon.name) + ': ' + esc(MoonMath.label(moon, abs)) + '</em>';
          var season = self.seasonForDate(d.m, d.d);
          if (season) w += '<em><i class="fa-solid fa-leaf"></i> ' + esc(season.name) + '</em>';
          return w;
        },
        onPut: function (r) {
          var body = {
            name: r.name, description: r.brief || null,
            description_html: r.brief ? '<p>' + esc(r.brief) + '</p>' : null,
            year: d.y, month: d.m, day: d.d, all_day: true, visibility: r.visibility === 'everyone' ? 'everyone' : 'dm_only'
          };
          return Chronicle.apiFetch(self.apiBase + '/events', { method: 'POST', body: body }).then(function (resp) {
            if (!resp.ok) throw new Error('not saved');
            self.eventsByMonth = {};
            self.renderMonth();
            self.say('On ' + label + (body.visibility === 'everyone' ? '. Everyone can see it.' : '. Players won’t see it until you show it.'));
          });
        },
        onClose: function () {
          host.remove();
          if (self._roll !== handle) return;
          self._roll = null;
          self.refreshWing();
        }
      });
      this._roll = handle;
    },

    _wingHTML: function (d, highlightEventId) {
      var self = this, cal = this.cal;
      var mc = CalDate.monthCount(cal), m0 = ((d.m - 1) % mc + mc) % mc, monthDef = (cal.months || [])[m0];
      var label = (monthDef ? monthDef.name : d.m) + ' ' + d.d + ', ' + d.y;
      var isToday = d.y === cal.current_year && d.m === cal.current_month && d.d === cal.current_day;
      var isFuture = CalDate.dayIndex(cal, d.y, d.m, d.d) > CalDate.dayIndex(cal, cal.current_year, cal.current_month, cal.current_day);
      var reading = this.weatherOnDay(d.y, d.m, d.d), fc = this.forecastOn(d.y, d.m, d.d);
      var isForecast = !this.canAuthorDmOnly && isFuture && !reading && !!fc;
      // With places, the head shows the party's line (what players see) and
      // the scrolling leaf lists every place's.
      var placeRows = this.placeRowsOn(d.y, d.m, d.d);
      if (placeRows.length) reading = partyRowReading(placeRows);
      var weatherFact = isForecast ? forecastFactHTML(fc) : weatherFactHTML(reading, isFuture) + (this.canAuthorDmOnly && fc ? playersSeeHTML(fc) : '');
      if (!this.canAuthorDmOnly && reading && reading.place && !isForecast) {
        weatherFact += '<div class="row wxf wxat"><span class="tt"><small>' + esc('The party is in ' + reading.place) + '</small></span></div>';
      }
      var dmMoons = this.canAuthorDmOnly;
      var moonRows = (cal.moons || []).map(function (mo) {
        var abs = CalDate.dayIndex(cal, d.y, d.m, d.d);
        // A player learns of a hand-set moon only from a change shown to them.
        if (!dmMoons && (!MoonMath.revealed(mo, abs) || (MoonMath.manual(mo) && !MoonMath.state(mo, abs)))) return '';
        return '<button type="button" class="mrow" data-moon="' + esc(mo.id) + '"><span class="mt"><b>' + esc(mo.name) + '</b><small>' + esc(MoonMath.describe(mo, abs)) + '</small></span><i class="fa-solid fa-chevron-right chev"></i></button>';
      }).join('');

      var evs = this.eventsOnDay(d.y, d.m, d.d), gone = this._movedFromOn(d.y, d.m, d.d);
      var evHTML = evs.length || gone.length ? evs.map(function (e) {
        var hl = highlightEventId && e.id === highlightEventId ? ' hl' : '';
        var time = e.all_day ? '' : (e.start_hour != null ? pad2(e.start_hour) + ':' + pad2(e.start_minute || 0) : '');
        var occ = CalDate.occurrenceOn(e, d.y, d.m, d.d) || {};
        var from = movedFromOf(e), off = evStatus(e) === 'called_off';
        var note = occ.skipped ? 'Skipped. Players don’t see it.' : (occ.moved_from ? 'Moved from ' + self._dateLabel(occ.moved_from.year, occ.moved_from.month, occ.moved_from.day) :
          from ? 'planned for ' + self._dateLabel(from.y, from.m, from.d) : '');
        var pill = occ.skipped ? '' : statusPillHTML(e);
        return '<div class="evd go' + hl + (occ.skipped ? ' skip' : '') + (off ? ' off' : '') + '" data-ev="' + esc(e.id) + '">' +
          '<div class="evh"><span class="ric" style="' + eventColorStyle(e) + '">' + iconHTML(eventGlyph(e)) + '</span><span class="qt0">' + esc(e.name) + '</span>' + (occ.skipped ? '' : self._bellHTML(e)) + '</div>' +
          (time || note || pill ? '<div class="evm">' + pill + (time ? '<span>' + esc(time) + '</span>' : '') + (note ? '<span>' + esc(note) + '</span>' : '') + '</div>' : '') +
          (e.outcome && !occ.skipped ? '<div class="evm evwhy">' + esc(e.outcome) + '</div>' : '') +
          (occ.skipped ? '' : self._rollLineHTML(self.rollOn(e.id, d.y, d.m, d.d))) +
          '</div>';
      }).join('') + gone.map(function (e) {
        // The day a moved event was planned for: a dashed row that says
        // where it went, and opens the event like any other row.
        var hl = highlightEventId && e.id === highlightEventId ? ' hl' : '';
        return '<div class="evd go movedfrom' + hl + '" data-ev="' + esc(e.id) + '">' +
          '<div class="evh"><span class="ric" style="' + eventColorStyle(e) + '">' + iconHTML(eventGlyph(e)) + '</span><span class="qt0">' + esc(e.name) + '</span></div>' +
          '<div class="evm"><span>Moved to ' + esc(self._dateLabel(e.year, e.month, e.day)) + '</span></div></div>';
      }).join('') : '<div class="none">Nothing on the calendar today.</div>';
      var self = this, nights = this.nightsOnDay(d.y, d.m, d.d);
      var gnHTML = nights.length ? '<div class="sect">' + (nights.length > 1 ? nights.length + ' game nights' : 'Game night') + '</div>' +
        '<div class="evlist">' + nights.map(function (n) { return self._gnBoxHTML(n, highlightEventId); }).join('') + '</div>' : '';
      var polls = this.pollsOnDay(d.y, d.m, d.d);
      gnHTML += polls.length ? '<div class="sect">' + (polls.length > 1 ? polls.length + ' date polls' : 'Date poll') + '</div>' +
        '<div class="evlist">' + polls.map(function (x) { return self._pollBoxHTML(x.p, x.o, highlightEventId); }).join('') + '</div>' : '';
      if ((nights.length || polls.length) && !evs.length && !gone.length) evHTML = '';

      // Two leaves: the head (the date and the weather), which stays in
      // view, and the rest, which scrolls on a desktop: the day's events
      // first, then its moons.
      var moonCount = (cal.moons || []).filter(function (mo) { return dmMoons || MoonMath.revealed(mo, CalDate.dayIndex(cal, d.y, d.m, d.d)); }).length;
      return '<div class="leaf lf1"><div class="grab" aria-hidden="true"></div>' +
          '<div class="crease"><span>Day</span>' + this._planIconHTML(d) + '<button type="button" class="x" data-close aria-label="Close">✕</button></div>' +
          '<div class="wb wbh"><h3 class="wdate">' + esc(label) + '</h3>' + (isForecast ? '<span class="wxtag fctag">Forecast</span>' : '') +
          (this.canAuthorDmOnly && this.skyDock ? '<button type="button" class="skyday" data-sky-day><i class="fa-solid fa-cloud-sun"></i>See this day’s sky</button>' : '') +
          (weatherFact ? '<div class="facts">' + weatherFact + '</div>' : '') + '</div>' +
        '</div>' +
        '<div class="leaf lf2"><div class="lscroll"><div class="wb wbr">' + this._planSlotHTML(d) + placeListHTML(placeRows) + gnHTML + this._freeWingHTML(d) +
          (evHTML ? '<div class="sect">' + (evs.length + gone.length > 1 ? (evs.length + gone.length) + ' events' : 'Events') + '</div>' +
          '<div class="evlist">' + evHTML + '</div>' : '') +
          this._gnAddHTML(d) + (this.canEdit ? this._addRowHTML() : '') +
          (moonRows ? '<div class="sect">' + (moonCount > 1 ? 'Moons' : 'Moon') + '</div><div class="moonsec">' + moonRows + '</div>' : '') +
        '</div></div></div>';
    },

    // --------------------------------------------------------------
    // Event glance (hover) card
    // --------------------------------------------------------------
    showGlance: function (mk) {
      var self = this;
      var html;
      if (mk.classList.contains('msil')) {
        var d = parseDayKey(mk.dataset.moonDay);
        var abs = CalDate.dayIndex(this.cal, d.y, d.m, d.d);
        var moons = this._gridMoons(abs);
        if (!moons.length) return;
        html = moons.map(function (mo) {
          var c = sanitizeColor(mo.color);
          return '<div class="gm"><span class="gmd"' + (c ? ' style="background:' + c + '"' : '') + '></span><b>' + esc(mo.name) + '</b> ' + esc(MoonMath.describe(mo, abs)) + '</div>';
        }).join('');
      } else if (mk.classList.contains('avl')) {
        html = this._freeGlanceHTML(mk.dataset.avl);
        if (!html) return;
      } else if (String(mk.dataset.ev).indexOf('poll:') === 0) {
        var pl = this._pollFind(mk.dataset.ev);
        if (!pl) return;
        html = '<div class="gh"><b>' + esc(pl.p.title) + '</b></div><div class="gw">Date poll · ' + esc(this._pollWhen(pl.p, pl.o)) + '</div>' +
          '<div class="gb">' + esc((pl.o.mine ? 'You said ' + { yes: 'you can make it', maybe: 'maybe', no: 'you can’t' }[pl.o.mine] + '. ' : 'You haven’t answered yet. ') + this._pollTally(pl.p, pl.o)) + '</div>';
      } else if (String(mk.dataset.ev).indexOf('gn:') === 0) {
        var n = this._findNight(mk.dataset.ev);
        if (!n) return;
        var gt = this._gnTime(n);
        html = '<div class="gh"><b>' + esc(n.name) + '</b></div>' + (gt ? '<div class="gw">' + esc(gt) + '</div>' : '') +
          '<div class="gb">' + esc(n.past ? 'Played' : (n.mine && n.mine.answer ? 'You said ' + this._gnAnswerWord(n.mine) + '. ' : 'You haven’t answered yet. ') + this._gnTally(n)) + '</div>';
      } else {
        var ev = this._findEvent(mk.dataset.ev);
        if (!ev) return;
        var time = ev.all_day ? 'All day' : (ev.start_hour != null ? pad2(ev.start_hour) + ':' + pad2(ev.start_minute || 0) : '');
        var brief = (ev.description && !ev.description_html) ? ev.description : '';
        var pill = statusPillHTML(ev, evStatus(ev) === 'moved' ? ', ' + this._dateLabel(ev.year, ev.month, ev.day) : '');
        html = '<div class="gh"><b>' + esc(ev.name) + '</b></div>' +
          (time ? '<div class="gw">' + esc(time) + '</div>' : '') +
          (pill ? '<div class="gw">' + pill + '</div>' : '') +
          (ev.outcome ? '<div class="gb">' + esc(ev.outcome) + '</div>' : brief ? '<div class="gb">' + esc(brief) + '</div>' : '');
      }
      this.hcEl.innerHTML = html;
      var pr = this.calEl.getBoundingClientRect(), r = mk.getBoundingClientRect();
      this.hcEl.style.left = Math.max(8, r.left - pr.left) + 'px';
      this.hcEl.style.top = (r.bottom - pr.top + 6) + 'px';
      this.hcEl.classList.add('on');
    },

    hideGlance: function () { this.hcEl.classList.remove('on'); },

    _findEvent: function (id) {
      var all = this.eventsFor(this.view.y, this.view.m);
      return all.filter(function (e) { return e.id === id; })[0] || null;
    },

    // --------------------------------------------------------------
    // Event full detail (evp)
    // --------------------------------------------------------------
    openEventDetail: function (id) {
      var self = this, night = String(id).indexOf('gn:') === 0 ? this._findNight(id) : null, ev = night ? null : this._findEvent(id);
      if (!ev && !night) return;
      this.evpEl.innerHTML = night ? this._gnPageHTML(night) : this._evpHTML(ev, this.wingFor ? parseDayKey(this.wingFor) : null);
      // The full-detail overlay covers the day card it grew out of (the
      // motion this UI ports, per #741's rules): its final box matches the
      // wing's own rect, not the smaller event row that was clicked.
      growOpen(this.evpEl, this.wingEl, this.calEl, { cover: true });
      this.evpEl.dataset.ev = id;
      this._updateScrim();
    },

    closeEventDetail: function () {
      if (!this.evpEl.classList.contains('open')) return;
      var id = this.evpEl.dataset.ev;
      var anchor = id ? this.wingEl.querySelector('.evd[data-ev="' + id + '"]') : this.wingEl;
      growClose(this.evpEl, anchor).then(this._updateScrim.bind(this));
    },

    // --------------------------------------------------------------
    // Pages linked to an event: the same chips and search a game night's
    // page uses. Read like the event; a Scribe or above can link and
    // unlink (the server also requires the event be visible to them).
    // --------------------------------------------------------------
    _evPagesBox: function (eid) {
      if (!this._evPages[eid]) this._evPagesLoad(eid);
      return '<div data-ev-pages="' + esc(eid) + '">' + this._evPagesHTML(eid) + '</div>';
    },

    _evPagesBase: function (eid) {
      return '/campaigns/' + encodeURIComponent(this.campaignId) + '/calendars/' + encodeURIComponent(this.calendarId) +
        '/events/' + encodeURIComponent(eid) + '/pages';
    },

    _evPagesLoad: function (eid) {
      var self = this, gen = this._audGen, keep = function (v) { if (gen === self._audGen) self._evPages[eid] = v; };
      this._evPages[eid] = { loading: true, links: [] };
      return Chronicle.apiFetch(this._aud(this._evPagesBase(eid)), { headers: { Accept: 'application/json' } })
        .then(function (resp) { return resp.ok ? resp.json() : Promise.reject(); })
        .then(function (list) { keep({ links: Array.isArray(list) ? list : [] }); })
        .catch(function () { keep({ failed: true, links: [] }); })
        .then(function () { self._evPagesRedraw(eid); });
    },

    _evPagesRedraw: function (eid, focusSel) {
      var box = this.evpEl.classList.contains('open') && this.evpEl.querySelector('[data-ev-pages="' + eid + '"]');
      if (!box) return;
      box.innerHTML = this._evPagesHTML(eid);
      var f = focusSel && box.querySelector(focusSel);
      if (f) f.focus({ preventScroll: true });
    },

    _evPagesHTML: function (eid) {
      var p = this._evPages[eid], scribe = this.role >= 2, cid = encodeURIComponent(this.campaignId);
      // A player sees the list only when it has something in it.
      if (!p || p.loading) return scribe ? '<section class="eps gnlinks"><h4>Linked pages</h4><div class="none">Loading…</div></section>' : '';
      if (p.failed) return scribe ? '<section class="eps gnlinks"><h4>Linked pages</h4><div class="none">The linked pages could not be loaded.</div></section>' : '';
      if (!p.links.length && !scribe) return '';
      var h = '<section class="eps gnlinks"><h4>Linked pages</h4>';
      h += p.links.length ? '<div class="gnchips">' + p.links.map(function (l) {
        return '<span class="gnchip"><a href="/campaigns/' + cid + '/entities/' + encodeURIComponent(l.entity_id) + '">' + esc(l.entity_name) + '</a>' +
          (scribe ? '<button type="button" data-evp-unlink="' + esc(l.entity_id) + '" aria-label="Unlink ' + esc(l.entity_name) + '"><i class="fa-solid fa-xmark"></i></button>' : '') + '</span>';
      }).join('') + '</div>' : '<div class="none">No pages linked yet.</div>';
      if (scribe) {
        h += '<p class="gperr" role="alert" hidden></p>';
        h += this._evLinkFor === eid
          ? '<div class="gnfind"><input type="search" data-evp-link-q placeholder="Search pages to link" aria-label="Search pages to link" autocomplete="off"><ul class="lp-res" data-evp-link-res role="listbox" aria-label="Pages" hidden></ul></div>'
          : '<button type="button" class="lnk" data-evp-link-open><i class="fa-solid fa-plus"></i> Link a page</button>';
      }
      return h + '</section>';
    },

    _evLinkSearch: function (input) {
      var self = this, q = input.value.trim(), res = input.parentNode.querySelector('[data-evp-link-res]'), seq = (this._evLinkSeq || 0) + 1;
      this._evLinkSeq = seq;
      if (q.length < 2) { res.hidden = true; res.innerHTML = ''; return; }
      Chronicle.apiFetch('/campaigns/' + encodeURIComponent(this.campaignId) + '/entities/search?q=' + encodeURIComponent(q), { headers: { Accept: 'application/json' } })
        .then(function (resp) { return resp.ok ? resp.json() : { results: [] }; })
        .then(function (body) {
          if (self._evLinkSeq !== seq) return;
          // Only pages: the search also returns other kinds of result.
          var pages = (body.results || []).filter(function (r) { return r.id && /\/entities\//.test(r.url || ''); }).slice(0, 8);
          res.innerHTML = pages.length
            ? pages.map(function (r) { return '<li><button type="button" role="option" data-evp-link-id="' + esc(r.id) + '">' + esc(r.name) + (r.type_name ? '<small>' + esc(r.type_name) + '</small>' : '') + '</button></li>'; }).join('')
            : '<li class="none">No pages match.</li>';
          res.hidden = false;
        });
    },

    // Link and unlink presses on an event's page. Returns true when handled.
    _evPagesClick: function (e) {
      var self = this, box = e.target.closest('[data-ev-pages]');
      if (!box) return false;
      var eid = box.dataset.evPages, base = this._evPagesBase(eid), t = e.target.closest('button');
      if (!t) return true;
      var fail = function (msg) {
        var err = box.querySelector('.gperr');
        if (err) { err.textContent = msg; err.hidden = false; } else self.say(msg);
        $$('button, input', box).forEach(function (c) { c.disabled = false; });
      };
      var done = function (msg) { self.say(msg); return self._evPagesLoad(eid); };
      if (t.hasAttribute('data-evp-link-open')) {
        this._evLinkFor = eid; this._evPagesRedraw(eid, '[data-evp-link-q]');
      } else if (t.dataset.evpLinkId) {
        $$('button, input', box).forEach(function (c) { c.disabled = true; });
        Chronicle.apiFetch(base, { method: 'POST', body: { entity_id: t.dataset.evpLinkId } })
          .then(function (resp) {
            if (!resp.ok) return Promise.reject();
            self._evLinkFor = null;
            return done('Page linked.');
          })
          .catch(function () { fail('That page could not be linked. Try again.'); });
      } else if (t.dataset.evpUnlink) {
        $$('button, input', box).forEach(function (c) { c.disabled = true; });
        Chronicle.apiFetch(base + '/' + encodeURIComponent(t.dataset.evpUnlink), { method: 'DELETE' })
          .then(function (resp) { return resp.ok ? done('Page unlinked.') : Promise.reject(); })
          .catch(function () { fail('That page could not be unlinked. Try again.'); });
      }
      return true;
    },

    // day is the day card the detail opened from, when there is one: a
    // repeating event's roll result belongs to that night.
    _evpHTML: function (ev, day) {
      var cal = this.cal;
      var mc = CalDate.monthCount(cal), m0 = ((ev.month - 1) % mc + mc) % mc, monthDef = (cal.months || [])[m0];
      var label = (monthDef ? monthDef.name : ev.month) + ' ' + ev.day + ', ' + ev.year;
      if (ev.end_year != null) {
        var m0e = ((ev.end_month - 1) % mc + mc) % mc, monthDefE = (cal.months || [])[m0e];
        label += ' – ' + (monthDefE ? monthDefE.name : ev.end_month) + ' ' + ev.end_day + ', ' + ev.end_year;
      }
      var time = ev.all_day ? '' : (ev.start_hour != null ? pad2(ev.start_hour) + ':' + pad2(ev.start_minute || 0) +
        (ev.end_hour != null ? '–' + pad2(ev.end_hour) + ':' + pad2(ev.end_minute || 0) : '') : '');
      var recur = '';
      if (ev.is_recurring && ev.recurrence_type) {
        recur = '<div class="row"><i class="fa-solid fa-rotate"></i><span class="tt">' + esc(this.repeatText(ev)) + '</span></div>';
      }
      var entity = ev.entity_id ? '<div class="row"><i class="fa-solid fa-link"></i><a class="tt" href="/campaigns/' + esc(this.campaignId) + '/entities/' + esc(ev.entity_id) + '">' + esc(ev.entity_name || 'Linked page') + '</a></div>' : '';
      var visBadge = (this.canAuthorDmOnly && ev.visibility === 'dm_only') ? '<span class="dirnote"><i class="fa-solid fa-eye-slash"></i>' + Chronicle.gmTerm() + ' only</span>'
        : (this.canAuthorDmOnly && CalDate.waitsForItsDay(cal, ev)) ? '<span class="dirnote">Players see it on the day</span>' : '';
      var body = ev.description_html ? ev.description_html : (ev.description ? '<p>' + esc(ev.description) + '</p>' : '');

      return '<div class="grab" aria-hidden="true"></div>' +
        '<div class="ein"><div class="crease"><button type="button" class="back" data-close><i class="fa-solid fa-arrow-left"></i><span>Day</span></button></div>' +
        '<div class="epb">' +
          '<h3 class="ept">' + esc(ev.name) + (ev.kind_name ? ' <span class="dirnote">' + esc(ev.kind_name) + '</span>' : '') + '</h3>' +
          '<div class="espan">' + esc(label) + (time ? ' · ' + esc(time) : '') + ' ' + visBadge + '</div>' +
          this._evOutcomeHTML(ev) +
          (body ? '<div class="notes">' + body + '</div>' : '') +
          (day ? this._rollFactsHTML(this.rollOn(ev.id, day.y, day.m, day.d)) : '') +
          recur + entity + this._evPagesBox(ev.id) +
        '<!--EVP_FOOT--></div></div>';
    },

    // --------------------------------------------------------------
    // What became of an event, in its card: the status, the day a moved
    // event was planned for, and the line on what happened, for everyone
    // who can see the event. Someone who may change events gets a quiet
    // word that folds open the four states in place; like every other
    // write in the card it waits for Edit when the deck is on Look. A
    // repeating event answers each date with "Skip this one" and "Move
    // this one" instead, so it has none of this.
    // --------------------------------------------------------------
    _evOutcomeHTML: function (ev) {
      var st = evStatus(ev), from = movedFromOf(ev), repeating = !!(ev.is_recurring && ev.recurrence_type);
      var can = this.canEdit && !this._players && !repeating;
      var shown = st !== 'planned' || !!ev.outcome;
      if (!shown && !can) return '';
      var html = '<div class="evout" data-evout="' + esc(ev.id) + '">';
      if (shown) {
        var pill = statusPillHTML(ev, st === 'moved' ? ', ' + this._dateLabel(ev.year, ev.month, ev.day) : '');
        if (pill || from) html += '<div class="evost">' + pill + (from ? '<span class="evpl">planned for ' + esc(this._dateLabel(from.y, from.m, from.d)) + '</span>' : '') + '</div>';
        if (ev.outcome) html += '<div class="evwh"><b>What happened</b><p>' + esc(ev.outcome) + '</p></div>';
      }
      if (can) {
        html += '<button type="button" class="qword evochg" data-evout-open aria-expanded="false">' + (shown ? 'Change what became of it' : 'Say what became of it') + '</button>' +
          '<div class="evoform" data-evout-form hidden></div>';
      }
      return html + '</div>';
    },

    // Clicks inside the card's outcome part: the change form lives in
    // calendar_outcome.js, fetched the first time it is wanted.
    _evOutcomeClick: function (e) {
      var self = this, box = e.target.closest('[data-evout]'), t = e.target;
      if (!box || !t.closest('button')) return !!box;
      this._withOutcome(function (O) { if (box.isConnected) O.cardClick(self, box, t, self._passesKit()); });
      return true;
    },

    // --------------------------------------------------------------
    // The era manager's card. Everyone reads eras through the era panel
    // above; calendar_editor.js gives an Owner or co-Director an "Eras"
    // button in the deck's drawer (#cal5-erabtn) whose card manages them,
    // replacing showFlap below.
    // --------------------------------------------------------------
    toggleEra: function () {
      var self = this, P = this._pf;
      this.hideGlance();
      if (P.state === 'open') { this.closeFlap(); return; }
      if (P.state !== 'closed') return;
      if (this.wingFor) this.closeWing({ quiet: true }).then(function () { self.showFlap(); });
      else this.showFlap();
    },

    showFlap: function () {
      var era = this.eraForDate(this.view.y, this.view.m, 1);
      if (!era) { this.say('No era set for this month.'); return; }
      this.openEraPanel(era.id);
    },

    // Opens the era manager's card (calendar_editor.js) with the given
    // leaves, folding out of its Eras button like every other card here.
    _showFlapHTML: function (html) {
      var self = this, P = this._pf, btn = $('#cal5-erabtn', this.el);
      if (P.state !== 'closed' || !btn) return;
      resetCard(this.flapEl);
      this.flapEl.innerHTML = html;
      var g = isPhone() ? null : eraGeometry(this.flapEl, btn, this.calEl);
      if (g) placeCard(this.flapEl, g);
      P.src = btn;
      P.g = g;
      P.press = [{ el: btn, depth: pressDepth(btn) }];
      btn.setAttribute('aria-expanded', 'true');
      this._updateScrim();
      openCard(P, this.calEl).then(function (ok) {
        if (!ok) return;
        self.flapEl.focus({ preventScroll: true });
        var n = P.next; P.next = null; if (n) n();
      });
    },

    closeFlap: function (o) {
      o = o || {};
      var self = this, P = this._pf, btn = $('#cal5-erabtn', this.el);
      if (P.state === 'closed') return Promise.resolve();
      if (P.state === 'opening' && !o.instant) return new Promise(function (res) { P.next = function () { self.closeFlap(o).then(res); }; });
      if (P.state === 'closing' && !o.instant) return P.closing || Promise.resolve();
      var had = this.flapEl.contains(document.activeElement);
      P.closing = closeCard(P, this.calEl, o).then(function (ok) {
        if (!ok) return;
        btn.setAttribute('aria-expanded', 'false');
        self.flapEl.innerHTML = '';
        P.closing = null;
        self._updateScrim();
        if (!o.quiet && had && focusStaysWith(self.flapEl)) btn.focus({ preventScroll: true });
        var n = P.next; P.next = null; if (n) n();
      });
      this._updateScrim();
      return P.closing;
    },

    // --------------------------------------------------------------
    // Moon view: a day-tick strip. The signed ambient canvas graph is
    // not built.
    // --------------------------------------------------------------
    openMoonView: function () {
      var moons = this.cal.moons || [];
      if (!moons.length) { this.say('This calendar has no moons.'); return; }
      this.mvMoonId = this.mvMoonId || moons[0].id;
      this.mvRange = this.mvRange || 'month';
      var btn = this._mvBtn();
      this.mvEl.innerHTML = this._mvHTML();
      growOpen(this.mvEl, btn, this.calEl, { center: true });
      this._loadPhaseEvents();
      btn.setAttribute('aria-expanded', 'true');
      this._observeMvGraph();
      this._updateScrim();
    },

    // The month draws every moon's phase, so an event that only names one
    // ("Full moon of Selune") repeats it. The server flags those; an owner
    // sees them listed here to remove.
    _loadPhaseEvents: function () {
      var self = this;
      if (!this.canEdit) return;
      this.loadEventIndex().then(function (ok) {
        if (!ok) return;
        self._phaseEvents = (self._eventIndex || []).filter(function (e) { return e.phaseOnly; });
        if (self.mvEl.classList.contains('open')) self._refreshMv();
      });
    },

    _mvPhaseEventsHTML: function () {
      var list = this.canEdit && this._phaseEvents;
      if (!list || !list.length) return '';
      var self = this;
      return '<div class="mvclean"><div class="phead"><h4 class="plabel">Events that only mark a phase</h4></div>' +
        '<p class="mvcnote">The month already shows every moon’s phase, so these repeat it. Remove the ones you don’t need.</p>' +
        '<ul class="mvclist">' + list.map(function (e) {
          return '<li><span class="mvcn">' + esc(e.name) + '</span><span class="mvcd">' + esc(self._dateLabel(e.year, e.month, e.day)) + '</span>' +
            '<button type="button" class="mvcx" data-mv-remove="' + esc(e.id) + '" aria-label="Remove ' + esc(e.name) + '" title="Remove"><i class="fa-solid fa-trash-can" aria-hidden="true"></i></button></li>';
        }).join('') + '</ul></div>';
    },

    _removePhaseEvent: function (id, btn) {
      var self = this, ev = (this._phaseEvents || []).filter(function (e) { return e.id === id; })[0];
      if (!ev) return;
      Chronicle.askHere(btn, {
        ask: 'Remove “' + ev.name + '”?',
        detail: 'This can’t be undone.',
        yes: 'Remove the event',
        onYes: function () {
          btn.disabled = true;
          Chronicle.apiFetch(self.apiBase + '/events/' + encodeURIComponent(id), { method: 'DELETE' }).then(function (resp) {
            if (!resp.ok) { btn.disabled = false; self.say('Could not remove the event.'); return; }
            self._phaseEvents = self._phaseEvents.filter(function (e) { return e.id !== id; });
            self.eventsByMonth = {};
            self.renderMonth();
            self._refreshMv();
            self.say('Removed ' + ev.name + '.');
          }).catch(function () { btn.disabled = false; self.say('Could not remove the event.'); });
        }
      });
    },

    closeMoonView: function () {
      if (!this.mvEl.classList.contains('open')) return;
      var btn = this._mvBtn();
      btn.setAttribute('aria-expanded', 'false');
      var self = this;
      growClose(this.mvEl, btn).then(function () { self._updateScrim(); });
      if (this._mvObserver) this._mvObserver.disconnect();
      this._updateScrim();
    },

    // The moon view grows from the Moons button, or, where a real-world
    // calendar's header has Game nights instead, from the header's actions.
    _mvBtn: function () {
      var btn = $('#cal5-moonbtn', this.el);
      return btn.hidden ? $('.h-acts', this.el) : btn;
    },

    selectMoon: function (id) { this.mvMoonId = id; this._refreshMv(); },

    // mvDayDate is the day the moon view reads: the one picked from the
    // calendar or the panel, else today.
    mvDayDate: function () {
      var cal = this.cal;
      return this.mvDay ? parseDayKey(this.mvDay) : { y: cal.current_year, m: cal.current_month, d: cal.current_day };
    },

    // setMoon puts the moon as the server now has it into the calendar and
    // redraws everything that shows it.
    setMoon: function (moon) {
      var list = this.cal.moons || [];
      for (var i = 0; i < list.length; i++) if (String(list[i].id) === String(moon.id)) list[i] = moon;
      MoonMath.index(this.cal);
      this._paintMonth();
      if (this.wingFor) this.refreshWing();
      if (this.mvEl.classList.contains('open')) this._refreshMv();
    },

    _refreshMv: function () {
      this.mvEl.innerHTML = this._mvHTML();
      this._observeMvGraph();
    },

    _mvHTML: function () {
      var cal = this.cal, day = this.mvDayDate(), abs = CalDate.dayIndex(cal, day.y, day.m, day.d), dm = this.canAuthorDmOnly;
      var shown = (cal.moons || []).filter(function (mo) { return dm || MoonMath.revealed(mo, abs); });
      var moon = shown.filter(function (mo) { return String(mo.id) === String(this.mvMoonId); }, this)[0] || shown[0];
      var phase = moon ? MoonMath.phase(moon, abs) : 0;

      var strip = shown.map(function (mo) {
        return '<button type="button" class="msi' + (mo.id === (moon && moon.id) ? ' on' : '') + '" data-moon="' + esc(mo.id) + '" aria-pressed="' + (mo.id === (moon && moon.id)) + '">' +
          '<span class="msw">' + this._moonSilFor(mo, abs) + '</span><span class="mst"><b>' + esc(mo.name) + '</b></span></button>';
      }.bind(this)).join('');

      var graph = this._mvGraphHTML(moon);

      return '<div class="grab" aria-hidden="true"></div>' +
        '<div class="mvcrease"><div class="crease"><span class="mvt">Moons</span><span class="mvsub" id="cal5-mvsub"></span><button type="button" class="x" data-close aria-label="Close">✕</button></div></div>' +
        '<div class="mvbody">' +
          '<div class="mvl">' +
            '<div class="mvbig"><div class="mvhead">' +
              '<h3 class="mvname">' + esc(moon ? moon.name : 'No moons') + '</h3>' +
              (moon ? '<div class="mvlit">' + this._mvLitHTML(moon, abs, phase) +
                (day.y !== cal.current_year || day.m !== cal.current_month || day.d !== cal.current_day ? ' · ' + esc(this._dateLabel(day.y, day.m, day.d)) : '') + '</div>' : '') +
            '</div></div>' +
            '<div class="mvstrip">' + strip + '</div>' +
            (moon ? lorePageLink(this.campaignId, moon.lore_entity_id, moon.lore_entity_name, 'mv-lore') : '') +
          '</div>' +
          '<div class="mvr">' +
            '<div class="phead"><h4 class="plabel">This month</h4></div>' +
            graph +
            (moon && this._mvDirectorHTML ? this._mvDirectorHTML(moon, day) : '') +
            this._mvPhaseEventsHTML() +
          '</div>' +
        '</div>';
    },

    // The line under the moon's name. A hand-set moon with no mark yet on or
    // before the day has nothing to report, so it says so quietly instead of
    // printing a bold "Not set" where a figure would be.
    _mvLitHTML: function (moon, abs, phase) {
      if (!MoonMath.manual(moon)) return '<b>' + MoonMath.litPct(phase) + '%</b> lit · ' + esc(MoonMath.name(phase));
      if (!MoonMath.revealed(moon, abs)) return '<span class="mvnone">Not shown</span>';
      if (!MoonMath.state(moon, abs)) return '<span class="mvnone">No phase set yet</span>';
      return '<b>' + esc(MoonMath.label(moon, abs)) + '</b>';
    },

    // A day-tick strip standing in for the mockups' ambient canvas graph:
    // each day gets a small phase disc, today is marked, and a moon-night
    // payload on that day gets a small coloured badge above its tick.
    // Reduced motion / off-screen both freeze the ambient sweep via the
    // .still class (calendar-view.css already guards .gframe.still).
    _mvGraphHTML: function (moon) {
      if (!moon) return '';
      var sel = this.mvDayDate(), cal = this.cal, y = sel.y, m = sel.m;
      var mc = CalDate.monthCount(cal), m0 = ((m - 1) % mc + mc) % mc, days = CalDate.monthDays(cal, m0, y);
      var todayD = y === cal.current_year && m === cal.current_month ? cal.current_day : 0;
      // The Director picks a day here to set a hand-set moon on it.
      var pick = this.canAuthorDmOnly && MoonMath.manual(moon);
      var evs = this.eventsFor(y, m).filter(function (e) { return e.payload; });
      var self = this;
      var ticks = '';
      for (var d = 1; d <= days; d++) {
        var abs = CalDate.dayIndex(cal, y, m, d);
        var badge = '';
        evs.forEach(function (e) {
          if (!CalDate.withinSpan(cal, e, y, m, d) && !(e.year === y && e.month === m && e.day === d)) return;
          var payload = self._parsePayload(e);
          if (payload && payload.moons && payload.moons.indexOf(moon.id) >= 0) badge = ' data-night="' + esc(payload.type) + '"';
        });
        // .gtick, not the mockup's .gx: .gx is an absolutely-positioned
        // LABEL meant to overlay a canvas graph (position:absolute, no
        // flow height of its own). Reusing it collapses .gframe to zero
        // height (every child pulled out of flow, nothing left to size the
        // container). .gtick is this strip's own flow-layout class,
        // styled further down calendar-view.css.
        var tag = pick ? 'button type="button" data-mv-day="' + dayKey(y, m, d) + '" aria-pressed="' + (d === sel.d) + '"' : 'div';
        var marked = pick && MoonMath.markOn(moon, abs) && (moon._marks || []).some(function (x) { return x.abs === abs; });
        ticks += '<' + tag + ' class="gtick' + (d === todayD ? ' today' : '') + (pick && d === sel.d ? ' sel' : '') + (marked ? ' mkd' : '') + '"' + badge +
          ' title="' + esc(MoonMath.label(moon, abs)) + '">' + this._moonSilFor(moon, abs) + '<span>' + d + '</span></' + (pick ? 'button' : 'div') + '>';
      }
      return '<div class="gframe">' + ticks + '</div>';
    },

    _parsePayload: function (e) {
      if (!e.payload) return null;
      try { return JSON.parse(e.payload); } catch (err) { return null; }
    },

    _observeMvGraph: function () {
      var self = this, frame = this.mvEl.querySelector('.gframe');
      if (!frame || !('IntersectionObserver' in window)) return;
      this._mvObserver = new IntersectionObserver(function (entries) {
        entries.forEach(function (en) { frame.classList.toggle('still', !en.isIntersecting); });
      });
      this._mvObserver.observe(frame);
    },

    // --------------------------------------------------------------
    // Move the party: the Director says where the party is from the open
    // day on. Their weather, and what players see, follows from that day
    // until the next mark. The list holds the places with a climate of their
    // own; a town inside one shares its weather, so naming the region says
    // the same thing.
    // --------------------------------------------------------------
    showPartyMove: function (btn) {
      var d = parseDayKey(this.wingFor), pw = this.placeWxByYear[d.y];
      if (!d || !pw) return;
      this._popBtn = btn;
      this._partyDay = d;
      var at = partyMarkAt(pw.party, d.y, d.m, d.d), region = (at && at.region_id) || '';
      var onDay = at && at.year === d.y && at.month === d.m && at.day === d.d;
      var item = function (id, name, sub) {
        return '<button type="button" class="hubi" data-party-to="' + esc(id) + '"' + (region === id ? ' aria-current="true"' : '') + '>' +
          '<span class="hn">' + esc(name) + '</span><span class="hs">' + esc(sub) + '</span></button>';
      };
      this.popEl.innerHTML = '<div class="crease"><span>Where the party is from ' + esc(this._dateLabel(d.y, d.m, d.d)) + '</span><button type="button" class="x" data-close aria-label="Close">✕</button></div>' +
        '<div class="list">' + pw.places.map(function (p) { return item(p.id, p.name, p.climate_name || p.climate); }).join('') +
        item('', 'Everywhere else', 'The world’s climate' + (pw.world && pw.world.name ? ' · ' + pw.world.name : '')) +
        (onDay ? '<button type="button" class="hubi" data-party-clear><span class="hn">Take back this day’s move</span><span class="hs">Where they were before applies again</span></button>' : '') +
        '</div><p class="sterr" role="alert" hidden></p>';
      growOpen(this.popEl, btn, this.calEl);
      this._updateScrim();
    },

    // _moveParty stores the move (or takes it back) and redraws the card.
    _moveParty: function (placeID, clear) {
      var self = this, d = this._partyDay;
      if (!d) return;
      var body = { year: d.y, month: d.m, day: d.d };
      if (!clear) body.place_id = placeID;
      Chronicle.apiFetch(this.apiBase + '/weather/party' + (clear ? '/clear' : ''), { method: 'POST', body: body })
        .then(function (resp) {
          if (resp.ok) { self.closePop(); return self.refreshPlaceWeather(); }
          var err = self.popEl.querySelector('.sterr');
          if (err) { err.textContent = 'Could not move the party. Try again.'; err.hidden = false; }
        })
        .catch(function () { self.say('Could not move the party. Try again.'); });
    },

    // --------------------------------------------------------------
    // Calendar switcher (hub popover)
    // --------------------------------------------------------------
    toggleHub: function () {
      if (this.popEl.classList.contains('open')) { this.closePop(); return; }
      this.showHub();
    },

    showHub: function () {
      var self = this, btn = $('#cal5-hub', this.el);
      this._popBtn = btn;
      this.popEl.innerHTML = '<div class="crease"><span>Calendars</span><button type="button" class="x" data-close aria-label="Close">✕</button></div><div class="list"><p class="none" style="padding:10px">Loading…</p></div>';
      growOpen(this.popEl, btn, this.calEl);
      btn.setAttribute('aria-expanded', 'true');
      this._updateScrim();
      Chronicle.apiFetch('/campaigns/' + this.campaignId + '/calendars/list')
        .then(function (resp) { return resp.ok ? resp.json() : []; })
        .then(function (list) {
          if (!Array.isArray(list)) list = [];
          var body = self.popEl.querySelector('.list');
          if (!body) return;
          body.innerHTML = list.map(function (c) {
            var current = c.id === self.calendarId;
            return '<a class="hubi" href="/campaigns/' + esc(self.campaignId) + '/calendars/' + esc(c.id) + '/view"' + (current ? ' aria-current="true"' : '') + '>' +
              '<span class="hn">' + esc(c.name) + '</span>' +
              (c.is_default ? '<span class="hs">Default calendar</span>' : '') +
              '</a>';
          }).join('') || '<p class="none" style="padding:10px">No other calendars in this campaign.</p>';
        })
        .catch(function () {
          var body = self.popEl.querySelector('.list');
          if (body) body.innerHTML = '<p class="none" style="padding:10px">Could not load the calendar list.</p>';
        });
    },

    // A press outside the popover closes it, unless it holds a date being
    // set: then it stays and says so, so a stray press never loses it.
    _popOff: function () {
      var form = this.popEl.querySelector('[data-today-form]');
      if (form && this._todayFormDirty(form)) {
        var err = form.querySelector('.sterr');
        err.textContent = 'You haven’t set this date yet. Press Set today, or Cancel.';
        err.hidden = false;
        return;
      }
      this.closePop();
    },

    _todayFormDirty: function (form) {
      var c = this.cal, v = function (k) { return form.elements[k].value.trim(); };
      return v('year') !== String(c.current_year) || v('month') !== String(c.current_month) || v('day') !== String(c.current_day) ||
        v('hour') !== String(c.current_hour || 0) || v('minute') !== String(c.current_minute || 0);
    },

    closePop: function () {
      if (!this.popEl.classList.contains('open')) return;
      var btn = this._popBtn && this._popBtn.isConnected ? this._popBtn : $('#cal5-hub', this.el);
      $('#cal5-hub', this.el).setAttribute('aria-expanded', 'false');
      this._popBtn = null;
      growClose(this.popEl, btn).then(this._updateScrim.bind(this));
    }
  });

  // Test-only hook: exposes the pure date/moon-phase math so the node:test
  // contract suite (test/js/calendar_math.test.mjs) can check it against the
  // Go model's own values without a browser DOM. `module` is undefined when
  // loaded via <script>, so this is a no-op in the browser.
  if (typeof module !== 'undefined' && module.exports) {
    module.exports = { CalDate: CalDate, MoonMath: MoonMath, EraMath: EraMath, weatherMarkHTML: weatherMarkHTML, weatherFactHTML: weatherFactHTML, weatherPaintHTML: weatherPaintHTML, forecastMarkHTML: forecastMarkHTML, forecastFactHTML: forecastFactHTML, forecastDetailText: forecastDetailText, playersSeeHTML: playersSeeHTML, weatherIcon: weatherIcon, partyMarkAt: partyMarkAt, placeRowsFor: placeRowsFor, partyRowReading: partyRowReading, placeListHTML: placeListHTML, awayStretches: awayStretches, gnFeedURL: gnFeedURL };
  }
})();
