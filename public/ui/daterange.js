/*
 * Date range picker for list filters (views.DateRange). Plain ES5, no build
 * step; loaded before Alpine so the component exists when Alpine starts.
 *
 * Two months side by side, quick presets on the left, Cancel/Apply below.
 * Days are YYYY-MM-DD strings in the browser's local time; Apply writes them
 * to the hidden from/to inputs and submits the surrounding GET form.
 */
(function (d) {
  'use strict';

  function pad(n) { return (n < 10 ? '0' : '') + n; }
  function iso(date) { return date.getFullYear() + '-' + pad(date.getMonth() + 1) + '-' + pad(date.getDate()); }
  function parse(value) {
    var m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(value || '');
    return m ? new Date(+m[1], +m[2] - 1, +m[3]) : null;
  }
  function addDays(date, n) { return new Date(date.getFullYear(), date.getMonth(), date.getDate() + n); }
  function monthStart(date) { return new Date(date.getFullYear(), date.getMonth(), 1); }
  function addMonths(date, n) { return new Date(date.getFullYear(), date.getMonth() + n, 1); }

  // presets resolve to [from, to] relative to today.
  function presetRange(key) {
    var t = new Date();
    var today = new Date(t.getFullYear(), t.getMonth(), t.getDate());
    switch (key) {
      case 'today': return [today, today];
      case 'yesterday': return [addDays(today, -1), addDays(today, -1)];
      case 'last_30': return [addDays(today, -29), today];
      case 'last_90': return [addDays(today, -89), today];
      case 'this_month': return [monthStart(today), today];
      case 'this_year': return [new Date(today.getFullYear(), 0, 1), today];
      case 'last_year': return [new Date(today.getFullYear() - 1, 0, 1), new Date(today.getFullYear() - 1, 11, 31)];
    }
    return null;
  }

  function factory(from, to) {
    return {
      open: false,
      from: from || '',
      to: to || '',
      draftFrom: from || '',
      draftTo: to || '',
      hover: '',
      activePreset: '',
      view: monthStart(new Date()),
      weekdays: [],
      locale: 'en',
      field: '',

      init: function () {
        this.locale = this.$el.getAttribute('data-locale') || d.documentElement.lang || 'en';
        this.field = this.$el.getAttribute('data-field') || '';
        var fmt = new Intl.DateTimeFormat(this.locale, { weekday: 'narrow' });
        // 2026-11-29 is a Sunday: the week starts on Sunday.
        for (var i = 0; i < 7; i++) this.weekdays.push(fmt.format(new Date(2026, 10, 29 + i)));
      },

      // The right month shows the end of the range (or this month).
      focus: function () {
        var end = parse(this.draftTo) || parse(this.draftFrom) || new Date();
        this.view = addMonths(monthStart(end), -1);
      },

      toggle: function () {
        if (this.open) return this.cancel();
        this.draftFrom = this.from;
        this.draftTo = this.to;
        this.activePreset = '';
        this.focus();
        this.open = true;
      },

      cancel: function () {
        this.open = false;
        this.hover = '';
      },

      shift: function (months) { this.view = addMonths(this.view, months); },

      preset: function (key) {
        var range = presetRange(key);
        if (!range) return;
        this.draftFrom = iso(range[0]);
        this.draftTo = iso(range[1]);
        this.activePreset = key;
        this.focus();
      },

      // First click starts a range, the second ends it (in either order).
      pick: function (day) {
        this.activePreset = '';
        if (!this.draftFrom || this.draftTo) {
          this.draftFrom = day;
          this.draftTo = '';
        } else if (day < this.draftFrom) {
          this.draftTo = this.draftFrom;
          this.draftFrom = day;
        } else {
          this.draftTo = day;
        }
      },

      submit: function () {
        var form = this.$root.closest('form');
        this.$nextTick(function () { if (form) form.requestSubmit(); });
      },

      apply: function () {
        if (!this.draftFrom) return;
        this.from = this.draftFrom;
        this.to = this.draftTo || this.draftFrom;
        this.open = false;
        this.submit();
      },

      clear: function () {
        this.from = this.to = this.draftFrom = this.draftTo = '';
        this.open = false;
        this.submit();
      },

      format: function (value, noYear) {
        var date = parse(value);
        var opts = noYear ? { day: 'numeric', month: 'short' } : { day: 'numeric', month: 'short', year: 'numeric' };
        return date ? date.toLocaleDateString(this.locale, opts) : '';
      },

      range: function (from, to) {
        if (!from) return '';
        if (!to || to === from) return this.format(from);
        // Same year: write it once ("1 Nov – 30 Nov 2026").
        return this.format(from, from.slice(0, 4) === to.slice(0, 4)) + ' – ' + this.format(to);
      },

      // label: the trigger text, prefixed with what is filtered ("Joined: …").
      label: function () {
        var text = this.range(this.from, this.to);
        return text && this.field ? this.field + ': ' + text : text;
      },

      // draftLabel: the selection inside the open panel.
      draftLabel: function () { return this.range(this.draftFrom, this.draftTo); },

      title: function () {
        var right = addMonths(this.view, 1);
        var month = new Intl.DateTimeFormat(this.locale, { month: 'long' });
        if (this.view.getFullYear() === right.getFullYear()) {
          return month.format(this.view) + ' – ' + month.format(right) + ' ' + right.getFullYear();
        }
        return month.format(this.view) + ' ' + this.view.getFullYear() + ' – ' + month.format(right) + ' ' + right.getFullYear();
      },

      // months: the two visible months as 6 weeks of 7 days each.
      months: function () {
        var out = [];
        for (var m = 0; m < 2; m++) {
          var first = addMonths(this.view, m);
          var cursor = addDays(first, -first.getDay());
          var weeks = [];
          for (var w = 0; w < 6; w++) {
            var week = [];
            for (var i = 0; i < 7; i++) {
              week.push({ iso: iso(cursor), n: cursor.getDate(), out: cursor.getMonth() !== first.getMonth() });
              cursor = addDays(cursor, 1);
            }
            weeks.push(week);
          }
          out.push({ key: iso(first), weeks: weeks });
        }
        return out;
      },

      dayClass: function (day) {
        var from = this.draftFrom;
        var to = this.draftTo || (from && this.hover > from ? this.hover : '');
        return {
          'is-out': day.out,
          'is-today': day.iso === iso(new Date()),
          'is-start': !day.out && day.iso === from,
          'is-end': !day.out && day.iso === (to || from),
          'is-range': !day.out && from && to && day.iso > from && day.iso < to,
        };
      },
    };
  }

  d.addEventListener('alpine:init', function () {
    window.Alpine.data('dateRange', factory);
  });
})(document);
