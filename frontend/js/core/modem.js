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
      { key: 'sysDescr', label: 'sysDescr' },
      { key: 'cmts_hostname', label: 'CMTS' },
      { key: 'cmts_md_name', label: 'Mac-Domain Interface' },
      { key: 'cmts_us_name', label: 'US Channel' },
      { key: 'docsIfDocsisBaseCapability', label: 'Version' },
    ],
    detailed: [
      { key: 'modem_id', label: 'Modem ID' },
      { key: 'cm_mac', label: 'CM MAC' },
      { key: 'sysDescr', label: 'sysDescr' },
      { key: 'docsDevSerialNumber', label: 'docsDevSerialNumber' },
      { key: 'docsDevMaxCpe', label: 'docsDevMaxCpe' },
      { key: 'docsDevSwAdminStatus', label: 'docsDevSwAdminStatus' },
      { key: 'docsDevSwCurrentVers', label: 'docsDevSwCurrentVers' },
      { key: 'docsDevSwFilename', label: 'docsDevSwFilename' },
      { key: 'docsDevSwOperStatus', label: 'docsDevSwOperStatus' },
      { key: 'docsIfCmStatusValue', label: 'docsIfCmStatusValue' },
      { key: 'docsIfDocsisBaseCapability', label: 'docsIfDocsisBaseCapability' },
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

  // Replace a container with an error message (supports tables as well).
  function renderError(target, text) {
    const el = getElement(target);
    if (!el) return;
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
    el.innerHTML = text ? `<p class='text-danger'>${text}</p>` : '';
  }

  // Inject a centred spinner into a container while data loads.
  function showSpinner(target) {
    const el = getElement(target);
    if (!el || !window.dom || typeof window.dom.spinner !== 'function') return el;
    el.innerHTML = '';
    el.classList.add('position-relative');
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
    el.innerHTML = '';
    el.classList.remove('position-relative');
    const canvas = document.createElement('canvas');
    if (canvasId) canvas.id = canvasId;
    el.appendChild(canvas);
    return canvas;
  }

  // Fetch modem status once and wire the results into a supplied table.
  function loadStatus(modemId, { tableId, statusSet = 'basic', errorMessage = 'Error fetching modem status. Please try again.', silent = false } = {}) {
    if (!window.api || typeof window.api.getStatus !== 'function') {
      return Promise.reject(new Error('api.getStatus unavailable'));
    }
    const table = getElement(tableId);
    if (table) table.innerHTML = '';
    return window.api.getStatus(modemId)
      .then((data) => {
        if (table) window.dom.setTableRows(table, statusRows(data, statusSet));
        return data;
      })
      .catch((err) => {
        if (!silent && table) renderError(table, errorMessage);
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

    return function onSubmit(event) {
      if (event) event.preventDefault();
      const input = document.getElementById(inputId);
      const modemId = input ? input.value.trim() : '';
      if (!modemId) {
        window.alert(alertMessage);
        return;
      }
      if (updateUrl && typeof window.updateUrlWithModemID === 'function') {
        window.updateUrlWithModemID(modemId);
      }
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
    renderError,
  };
})();
