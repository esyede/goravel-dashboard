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

  // Boosted links only stay inside the server-rendered UI; pages still on
  // Svelte/Inertia need a full page load to boot their app.
  var migrated = (meta('ui-migrated') || '').split(',').filter(Boolean);
  function isMigrated(path) {
    var segments = path.split('/');
    return migrated.some(function (pattern) {
      var want = pattern.split('/');
      if (segments.length < want.length) return false;
      for (var i = 0; i < want.length; i++) if (want[i] !== '*' && want[i] !== segments[i]) return false;
      return true;
    });
  }
  d.addEventListener('htmx:confirm', function (e) {
    var el = e.detail.elt;
    if (e.detail.verb !== 'get' || !el || el.tagName !== 'A' || el.hasAttribute('hx-get')) return;
    var url = new URL(e.detail.path, w.location.href);
    if (url.origin === w.location.origin && !isMigrated(url.pathname)) {
      e.preventDefault();
      w.location.href = url.href;
    }
  });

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

  if (d.readyState === 'loading') d.addEventListener('DOMContentLoaded', boot);
  else boot();
})(window, document);
