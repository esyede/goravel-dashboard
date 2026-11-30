/*
 * Glue between htmx, AdminLTE Lite and the server. Plain ES5, no build step.
 *
 * - CSRF: every htmx request sends X-CSRF-TOKEN from <meta name="csrf-token">.
 * - Flash: server-rendered <template data-flash="success|danger|…" data-message="…">
 *   and HX-Trigger {"toast": {...}} both become AdminLTE toasts.
 * - Swaps: AdminLTE widgets are wired again in swapped content; on boosted
 *   navigation (body swap) open modals are closed first and the toast
 *   container survives the swap.
 * - Errors: failed requests show a toast instead of failing silently.
 */
(function (w, d) {
  'use strict';

  function meta(name) {
    var m = d.querySelector('meta[name="' + name + '"]');
    return m ? m.getAttribute('content') : '';
  }

  function message(key) {
    return d.body.getAttribute('data-msg-' + key) || '';
  }

  function showFlashes(ctx) {
    Array.prototype.forEach.call((ctx || d).querySelectorAll('[data-flash]'), function (el) {
      w.AdminLTE.toast({ type: el.getAttribute('data-flash'), message: el.getAttribute('data-message') });
      el.remove();
    });
  }

  d.addEventListener('htmx:configRequest', function (e) {
    var token = meta('csrf-token');
    if (token) e.detail.headers['X-CSRF-TOKEN'] = token;
  });

  // HX-Trigger: {"toast": {"type": "success", "message": "…"}}
  d.addEventListener('toast', function (e) {
    if (e.detail && e.detail.message) w.AdminLTE.toast(e.detail);
  });

  var kept = [];
  d.addEventListener('htmx:beforeSwap', function (e) {
    if (e.detail.target !== d.body) return;
    Array.prototype.forEach.call(d.querySelectorAll('.modal.in'), function (m) { w.AdminLTE.closeModal(m); });
    kept = Array.prototype.slice.call(d.body.querySelectorAll(':scope > .toast-container'));
  });

  d.addEventListener('htmx:afterSwap', function (e) {
    if (e.detail.target !== d.body) return;
    kept.forEach(function (node) { d.body.appendChild(node); });
    kept = [];
  });

  // <div data-line-chart='{"labels":[…],"series":[…]}'> → AdminLTE.lineChart
  function initCharts(ctx) {
    Array.prototype.forEach.call((ctx || d).querySelectorAll('[data-line-chart]'), function (el) {
      if (el._chart) return;
      try { el._chart = w.AdminLTE.lineChart(el, JSON.parse(el.getAttribute('data-line-chart'))); } catch (err) { /* keep the data table */ }
    });
  }

  d.addEventListener('htmx:afterSettle', function (e) {
    var el = e.detail.elt && e.detail.elt.isConnected ? e.detail.elt : d.body;
    initCharts(el);
    w.AdminLTE.initForms(el);
    w.AdminLTE.initA11y(el);
    Array.prototype.forEach.call(el.querySelectorAll('[data-widget="datatable"]'), function (t) {
      if (!t._dataTable) w.AdminLTE.DataTable(t);
    });
    showFlashes(el);
  });

  // A request fired from inside a modal closes it once it succeeds.
  d.addEventListener('htmx:afterRequest', function (e) {
    if (!e.detail.successful) return;
    var modal = e.detail.elt.closest && e.detail.elt.closest('.modal.in');
    if (modal) w.AdminLTE.closeModal(modal);
  });

  d.addEventListener('htmx:responseError', function (e) {
    var status = e.detail.xhr ? e.detail.xhr.status : 0;
    w.AdminLTE.toast({ type: 'danger', message: message(status === 419 ? 'expired' : status === 403 ? 'forbidden' : 'error') });
  });

  d.addEventListener('htmx:sendError', function () {
    w.AdminLTE.toast({ type: 'danger', message: message('offline') });
  });

  // Switching off a feature marked data-confirm-off asks first; cancelling
  // restores the switch before htmx sees the change (capture phase).
  d.addEventListener('change', function (e) {
    var el = e.target;
    var question = el && el.getAttribute && el.getAttribute('data-confirm-off');
    if (!question || el.checked) return;
    if (!w.confirm(question)) {
      el.checked = true;
      e.stopPropagation();
    }
  }, true);

  function boot() { showFlashes(); initCharts(); }
  // <select data-autosubmit> submits its (boosted GET) form on change —
  // templ refuses inline on* handlers, and this keeps the CSP clean.
  d.addEventListener('change', function (e) {
    var el = e.target;
    if (el && el.hasAttribute && el.hasAttribute('data-autosubmit') && el.form) el.form.requestSubmit();
  });

  // Filter bars submit only the filters that are set: empty fields are
  // disabled for the moment htmx (or the browser) reads the form, so URLs
  // stay short (?status=active, not ?q=&status=active&team=…). Capture phase
  // runs before htmx's own submit handler on the form.
  d.addEventListener('submit', function (e) {
    var form = e.target;
    if (!form || !form.classList || !form.classList.contains('filter-bar')) return;
    var off = [];
    Array.prototype.forEach.call(form.elements, function (el) {
      if (el.name && !el.disabled && el.value === '') { el.disabled = true; off.push(el); }
    });
    setTimeout(function () { off.forEach(function (el) { el.disabled = false; }); }, 0);
  }, true);

  // <select data-remote="/url">: AdminLTE's select-box with options fetched
  // as the user types (JSON {items: [{value, label}]}), for lists too long
  // to render (every team). The "any" option and the current choice stay;
  // requests are debounced and a newer one cancels the older.
  function remoteSelect(input) {
    var root = input.closest && input.closest('.select-box');
    var sel = root && root.querySelector('select[data-remote]');
    if (!sel || !sel._select) return;
    clearTimeout(sel._remoteTimer);
    sel._remoteTimer = setTimeout(function () { loadRemote(sel, input.value.trim()); }, 200);
  }

  function loadRemote(sel, q) {
    if (sel._remoteQuery === q) return;
    sel._remoteQuery = q;
    if (sel._remoteAbort) sel._remoteAbort.abort();
    var ctl = w.AbortController ? new AbortController() : null;
    sel._remoteAbort = ctl;
    var url = sel.getAttribute('data-remote') + '?q=' + encodeURIComponent(q);
    fetch(url, { credentials: 'same-origin', headers: { Accept: 'application/json' }, signal: ctl && ctl.signal })
      .then(function (r) { return r.ok ? r.json() : { items: [] }; })
      .then(function (data) {
        var keep = Array.prototype.filter.call(sel.options, function (o) { return o.value === '' || o.selected; });
        sel.innerHTML = '';
        keep.forEach(function (o) { sel.appendChild(o); });
        (data.items || []).forEach(function (item) {
          if (keep.some(function (o) { return o.value === item.value; })) return;
          sel.appendChild(new Option(item.label, item.value));
        });
        sel._select.refresh();
      })
      .catch(function () { /* aborted or offline: keep what is shown */ });
  }

  // Typing in the dropdown's search box, and opening it (its search box
  // gets focus), both load matches.
  d.addEventListener('input', function (e) { remoteSelect(e.target); });
  d.addEventListener('focusin', function (e) { remoteSelect(e.target); });

  if (d.readyState === 'loading') d.addEventListener('DOMContentLoaded', boot);
  else boot();
})(window, document);
