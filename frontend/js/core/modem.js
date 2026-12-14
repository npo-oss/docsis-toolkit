// core/modem.js
// Aggregates helpers for modem pages (status rows, spinners, error rendering, form wiring).

(function () {
  // Resolve DOM nodes from either an element reference or an id string.
  function getElement(target) {
    if (!target) return null;
    if (typeof target === 'string') return document.getElementById(target);
    if (target instanceof Element) return target;
    return null;
  }

  const FIELD_SETS = {
    basic: [
      { key: 'modem_id', label: 'Modem ID' },
      { key: 'cm_mac', label: 'CM MAC' },
      { key: 'sys_descr', label: 'System description' },
      { key: 'cmts_hostname', label: 'CMTS' },
      { key: 'cmts_md_name', label: 'Mac-Domain Interface' },
      { key: 'cmts_us_name', label: 'US Channel' },
      { key: 'docs_if_docsis_base_capability', label: 'Version' },
    ],
    detailed: [
      { key: 'modem_id', label: 'Modem ID' },
      { key: 'cm_mac', label: 'CM MAC' },
      { key: 'sys_descr', label: 'System description' },
      { key: 'docs_dev_serial_number', label: 'Serial number' },
      { key: 'docs_dev_max_cpe', label: 'Maximum CPE' },
      { key: 'docs_dev_sw_admin_status', label: 'Firmware policy' },
      { key: 'docs_dev_sw_current_vers', label: 'Firmware version' },
      { key: 'docs_dev_sw_filename', label: 'Firmware file' },
      { key: 'docs_dev_sw_oper_status', label: 'Firmware status' },
      { key: 'docs_if_cm_status_value', label: 'Registration status' },
      { key: 'docs_if_docsis_base_capability', label: 'DOCSIS version' },
      { key: 'cmts_hostname', label: 'CMTS' },
      { key: 'cmts_md_name', label: 'Mac-Domain Interface' },
      { key: 'cmts_us_name', label: 'US Channel' },
    ],
  };

  function resolveFields(set) {
    if (Array.isArray(set)) return set;
    return FIELD_SETS[set] || FIELD_SETS.basic;
  }

  // Build [label, value] tuples for a given status field-set alias.
  function statusRows(data, set = 'basic') {
    if (!data) return [];
    return resolveFields(set).map((field) => {
      if (Array.isArray(field)) {
        const [label, key] = field;
        return [label, data[key]];
      }
      if (typeof field === 'string') {
        return [field, data[field]];
      }
      const key = field.key;
      const label = field.label || key;
      return [label, data[key]];
    });
  }

  // Destroy the Chart.js charts inside el before its content is replaced; Chart.js keeps them otherwise.
  function releaseCharts(el) {
    if (!el || !window.Chart) return;
    el.querySelectorAll('canvas').forEach((c) => {
      const chart = window.Chart.getChart(c);
      if (chart) chart.destroy();
    });
  }

  // Dispose the Bootstrap tooltips inside el before its content is replaced: Bootstrap keeps the instances,
  // and a shown tooltip sits in <body>, where it would stay on the page.
  function releaseTooltips(el) {
    const BS = window.bootstrap;
    if (!el || !BS || !BS.Tooltip) return;
    el.querySelectorAll('[data-bs-toggle="tooltip"]').forEach((e) => {
      const t = BS.Tooltip.getInstance(e);
      if (t) t.dispose();
    });
  }

  // Replace a container with an error message (supports tables as well).
  // err (optional): its message, e.g. the backend's error text, is appended to text.
  function renderError(target, text, err) {
    const el = getElement(target);
    if (!el) return;
    if (text && err && err.message) text = `${text} (${err.message.trim()})`;
    el.classList.remove('position-relative');
    if (el.tagName === 'TABLE') {
      const tbody = el.tBodies[0] || el.appendChild(document.createElement('tbody'));
      tbody.innerHTML = '';
      const tr = document.createElement('tr');
      const td = document.createElement('td');
      const colCount = (el.tHead && el.tHead.rows[0] && el.tHead.rows[0].cells.length) || 1;
      td.colSpan = colCount;
      td.className = 'text-danger';
      td.textContent = text || '';
      tr.appendChild(td);
      tbody.appendChild(tr);
      return;
    }
    releaseCharts(el);
    el.innerHTML = '';
    if (text) {
      const p = document.createElement('p');
      p.className = 'text-danger';
      p.textContent = text;
      el.appendChild(p);
    }
  }

  // Inject a centred loading state into a container while data loads.
  // For chart containers, show a skeleton placeholder; otherwise show a spinner.
  function showSpinner(target) {
    const el = getElement(target);
    if (!el || !window.dom || typeof window.dom.spinner !== 'function') return el;
    releaseCharts(el);
    el.innerHTML = '';
    el.classList.add('position-relative');

    const isChartContainer = el.classList.contains('chart-container');
    if (isChartContainer) {
      const skeleton = document.createElement('div');
      // glow on small screens; wave on md+ screens
      const prefersWave = typeof window !== 'undefined' && window.matchMedia && window.matchMedia('(min-width: 768px)').matches;
      skeleton.className = (prefersWave ? 'placeholder-wave' : 'placeholder-glow') + ' w-100 h-100';
      const bar = document.createElement('span');
      bar.className = 'placeholder w-100 h-100 d-block';
      skeleton.appendChild(bar);
      el.appendChild(skeleton);
      return skeleton;
    }

    const wrapper = document.createElement('div');
    wrapper.className = 'd-flex justify-content-center py-3';
    wrapper.appendChild(window.dom.spinner({ small: true }));
    el.appendChild(wrapper);
    return wrapper;
  }

  // Prepare a canvas inside a container (clearing any spinner/error markup first).
  function ensureCanvas(container, canvasId) {
    const el = getElement(container);
    if (!el) return null;
    releaseCharts(el);
    el.innerHTML = '';
    el.classList.remove('position-relative');
    const canvas = document.createElement('canvas');
    if (canvasId) canvas.id = canvasId;
    el.appendChild(canvas);
    return canvas;
  }

  // Fetch modem status once and wire the results into a supplied table.
  // isCurrent (optional): checked before the table is written, so a late response of a superseded fetch is dropped.
  function loadStatus(modemId, { tableId, statusSet = 'basic', errorMessage = 'Error fetching modem status. Please try again.', silent = false, isCurrent = () => true } = {}) {
    if (!window.api || typeof window.api.getStatus !== 'function') {
      return Promise.reject(new Error('api.getStatus unavailable'));
    }
    const table = getElement(tableId);
    if (table && !silent) {
      // Bootstrap 5 placeholder-based skeleton for a quick, lightweight loading state
      const tbody = table.tBodies[0] || table.appendChild(document.createElement('tbody'));
      tbody.innerHTML = '';
      for (let i = 0; i < 5; i++) {
        const tr = document.createElement('tr');
        const th = document.createElement('th');
        const td = document.createElement('td');
        th.innerHTML = '<span class="placeholder-glow"><span class="placeholder col-6"></span></span>';
        td.innerHTML = '<span class="placeholder-glow"><span class="placeholder col-8"></span></span>';
        tr.appendChild(th); tr.appendChild(td); tbody.appendChild(tr);
      }
    } else if (table) {
      table.innerHTML = '';
    }
    return window.api.getStatus(modemId)
      .then((data) => {
        if (table && isCurrent()) window.dom.setTableRows(table, statusRows(data, statusSet));
        return data;
      })
      .catch((err) => {
        // aborted: rethrow without an error in the table, so no caller goes on to capture after a cancel
        if (window.api && typeof window.api.isAbort === 'function' && window.api.isAbort(err)) throw err;
        if (!silent && table && isCurrent()) renderError(table, errorMessage, err);
        throw err;
      });
  }

  // Wrap handlers so every modem form does validation + URL updates consistently.
  function createSubmitHandler(handler, opts = {}) {
    const {
      inputId = 'modemId',
      alertMessage = 'Please enter a valid Modem ID.',
      updateUrl = true,
    } = opts;

    function normalizeModemId(value) {
      // Do not alter input; backend accepts multiple formats
      return String(value || '').trim();
    }

    return function onSubmit(event) {
      if (event) event.preventDefault();
      const input = document.getElementById(inputId);
      let modemId = input ? input.value.trim() : '';
      const normalized = normalizeModemId(modemId);
      // No input mutation to avoid triggering additional reloads
      modemId = normalized;
      if (!modemId) {
        window.alert(alertMessage);
        return;
      }
      if (window.api && typeof window.api.bumpScope === 'function') {
        // Cancel any in-flight requests for this page before issuing a new fetch
        window.api.bumpScope();
      }
      const before = window.location.hash;
      if (updateUrl && typeof window.updateUrlWithModemID === 'function') {
        window.updateUrlWithModemID(modemId);
      }
      // A changed URL re-renders the page and auto-fetches it (hashchange); fetching here too would capture twice.
      if (window.location.hash !== before) return;
      handler(modemId, { event, input });
    };
  }

  // Convenience helper to wire submit handlers on the rendered page.
  function attachForm(formId, handler, opts = {}) {
    if (typeof handler !== 'function') return null;
    const form = document.getElementById(formId);
    if (!form) return null;
    const listener = createSubmitHandler(handler, opts);
    form.addEventListener('submit', listener);
    return listener;
  }

  window.modemUi = {
    statusRows,
    createSubmitHandler,
    attachForm,
    loadStatus,
    showSpinner,
    ensureCanvas,
    releaseCharts,
    releaseTooltips,
    renderError,
  };
})();
