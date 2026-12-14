(function () {
  const state = {
    containerId: null,
    noticeId: null,
    refreshButton: null,
    refreshHandler: null,
    loading: false,
    liveMode: false,
  };


  const domainModemIndex = new Map();
  const domainMeta = new Map(); // domainId -> { hostname, name }
  const modemInfoNodes = new Map();
  const modemDetailsCache = new Map();
  const modemDetailPromises = new Map();
  const renderedDomains = new Set();
  const domainFetchPromises = new Map();

  const CACHE_TTL_MS = 60 * 1000;

  const MODEM_PAGE_ACTIONS = [
    { page: 'modemStatus', label: 'Status' },
    { page: 'modemFirmware', label: 'Firmware' },
    { page: 'modemRfChannel', label: 'RF Channels' },
    { page: 'modemDsSpectrum', label: 'DS Spectrum' },
    { page: 'modemOfdmaPreEq', label: 'OFDMA PreEq' },
    { page: 'modemAtdmaPreEq', label: 'ATDMA PreEq' },
    { page: 'modemUsPreEq', label: 'Upstream PreEq' },
    { page: 'modemOfdmConst', label: 'OFDM Constellation' },
    { page: 'modemOfdmMer', label: 'OFDM MER' },
  ];

  function init({ containerId, noticeId, refreshButtonId } = {}) {
    state.containerId = containerId;
    state.noticeId = noticeId;
    attachRefreshButton(refreshButtonId);
    loadTree();
  }

  function attachRefreshButton(refreshButtonId) {
    if (state.refreshButton && state.refreshHandler) {
      state.refreshButton.removeEventListener('click', state.refreshHandler);
    }
    const button = refreshButtonId ? document.getElementById(refreshButtonId) : null;
    if (!button) {
      state.refreshButton = null;
      state.refreshHandler = null;
      return;
    }
    const handler = (event) => {
      event.preventDefault();
      if (window.api && typeof window.api.bumpScope === 'function') window.api.bumpScope();
      loadTree();
    };
    button.addEventListener('click', handler);
    state.refreshButton = button;
    state.refreshHandler = handler;
    // Add Live status switch next to the refresh button
    const parent = button.parentElement || button;
    if (parent && !parent.querySelector('#cmts-tree-live-toggle')) {
      const wrap = document.createElement('span');
      wrap.className = 'form-check form-switch d-inline-flex align-items-center me-3';
      const input = document.createElement('input');
      input.type = 'checkbox';
      input.className = 'form-check-input';
      input.id = 'cmts-tree-live-toggle';
      input.checked = !!state.liveMode;
      const label = document.createElement('label');
      label.className = 'form-check-label ms-1';
      label.setAttribute('for', 'cmts-tree-live-toggle');
      label.textContent = 'Live status';
      input.addEventListener('change', () => {
        state.liveMode = !!input.checked;
        if (state.liveMode) {
          renderedDomains.forEach((domainId) => { maybePrefetchDomain(domainId); });
        }
      });
      wrap.appendChild(input);
      wrap.appendChild(label);
      parent.insertBefore(wrap, button);
    }
  }

  async function loadTree() {
    if (!window.api || typeof window.api.getCmtsModemTreeSummary !== 'function') {
      showError('API helper unavailable.');
      return;
    }
    setLoading(true);
    try {
      const data = await window.api.getCmtsModemTreeSummary();
      renderTree(Array.isArray(data?.cmts) ? data.cmts : []);
    } catch (error) {
      if (window.api && typeof window.api.isAbort === 'function' && window.api.isAbort(error)) {
        // ignore cancellations
      } else {
        console.error('Failed to load CMTS modem tree', error);
        showError(error?.message || 'Failed to load CMTS modem tree.');
      }
    } finally {
      setLoading(false);
    }
  }

  function getContainer() {
    return state.containerId ? document.getElementById(state.containerId) : null;
  }

  function getNotice() {
    return state.noticeId ? document.getElementById(state.noticeId) : null;
  }

  function setLoading(isLoading) {
    state.loading = isLoading;
    const container = getContainer();
    const notice = getNotice();
    if (state.refreshButton) {
      state.refreshButton.disabled = isLoading;
    }
    if (notice) {
      notice.innerHTML = '';
    }
    if (!container) return;

    if (isLoading) {
      container.innerHTML = '';
      container.classList.add('position-relative');
      const wrapper = document.createElement('div');
      wrapper.className = 'd-flex justify-content-center py-4';
      if (window.dom && typeof window.dom.spinner === 'function') {
        wrapper.appendChild(window.dom.spinner({ small: false }));
      } else {
        wrapper.textContent = 'Loading…';
      }
      container.appendChild(wrapper);
    } else {
      container.classList.remove('position-relative');
    }
  }

  function showError(message) {
    const notice = getNotice();
    if (notice) {
      notice.innerHTML = '';
      const alert = window.dom && typeof window.dom.alert === 'function'
        ? window.dom.alert('danger', message, { dismissible: true })
        : document.createTextNode(message);
      notice.appendChild(alert);
    }
    const container = getContainer();
    if (container) container.innerHTML = '';
  }

  function showInfo(message) {
    const notice = getNotice();
    if (!notice) return;
    notice.innerHTML = '';
    const alert = window.dom && typeof window.dom.alert === 'function'
      ? window.dom.alert('info', message, { dismissible: true })
      : document.createTextNode(message);
    notice.appendChild(alert);
  }

  function renderTree(cmtsList) {
    const container = getContainer();
    if (!container) return;
    domainModemIndex.clear();
    modemInfoNodes.clear();
    renderedDomains.clear();
    container.innerHTML = '';
    
    // Live status toggle moved next to the page refresh button

    if (!cmtsList.length) {
      showInfo('No modem records found in the local database.');
      return;
    }

    if (state.noticeId) {
      const notice = getNotice();
      if (notice) notice.innerHTML = '';
    }

    const table = document.createElement('table');
    table.className = 'table table-sm table-hover tree-table';

    const thead = document.createElement('thead');
    const headerRow = document.createElement('tr');
    const th = document.createElement('th');
    th.textContent = 'CMTS / Mac-Domain / Modem';
    headerRow.appendChild(th);
    thead.appendChild(headerRow);
    table.appendChild(thead);

    const tbody = document.createElement('tbody');
    cmtsList.forEach((cmts, cmtsIndex) => {
      const cmtsId = `cmts-${cmtsIndex}`;
      const cmtsRow = createRow({
        level: 0,
        nodeId: cmtsId,
        cells: [
          createToggleCell(cmtsId, cmts.hostname, {
            count: cmts.modem_count,
            subtitle: formatPlural(cmts.domains.length, 'mac-domain'),
            expanded: false,
          }),
        ],
      });
      tbody.appendChild(cmtsRow);

      cmts.domains.forEach((domain, domainIndex) => {
        const domainId = `${cmtsId}-domain-${domain.ifindex}-${domainIndex}`;
        domainMeta.set(domainId, { hostname: cmts.hostname, name: domain.name || `Mac-Domain ${domain.ifindex}` });
        domainModemIndex.set(domainId, Array.isArray(domain.modems) ? domain.modems : []);
        const domainRow = createRow({
          level: 1,
          nodeId: domainId,
          parentId: cmtsId,
          cells: [
            createDomainCell(domainId, domain),
          ],
        });
        tbody.appendChild(domainRow);

        const placeholderRow = document.createElement('tr');
        placeholderRow.className = 'tree-row d-none';
        placeholderRow.dataset.node = `${domainId}__placeholder`;
        placeholderRow.dataset.parent = domainId;
        placeholderRow.dataset.placeholder = 'true';
        tbody.appendChild(placeholderRow);

      });
    });

    table.appendChild(tbody);
    attachTreeInteractions(table);
    container.appendChild(table);
  }

  function createRow({ level, nodeId, parentId, cells, isLeaf = false }) {
    const tr = document.createElement('tr');
    tr.className = 'tree-row';
    tr.dataset.level = String(level);
    tr.dataset.node = nodeId;
    if (parentId) {
      tr.dataset.parent = parentId;
      tr.classList.add('d-none');
    }
    if (isLeaf) {
      tr.classList.add('tree-leaf');
    }
    cells.forEach((cell) => tr.appendChild(cell));
    return tr;
  }

  function createToggleCell(targetId, label, { count, subtitle, expanded = false } = {}) {
    const td = document.createElement('td');
    const button = createToggleButton(targetId, label, { count, subtitle, expanded });
    td.appendChild(button);
    return td;
  }

  function renderDomainModems(domainId) {
    if (renderedDomains.has(domainId)) return;
    const container = getContainer();
    if (!container) return;
    const table = container.querySelector('table.table');
    if (!table) return;
    const placeholder = table.querySelector(`tr[data-placeholder="true"][data-parent="${domainId}"]`);
    if (!placeholder) {
      renderedDomains.add(domainId);
      maybePrefetchDomain(domainId);
      return;
    }
    renderedDomains.add(domainId);
    const fragment = document.createDocumentFragment();
    const modems = domainModemIndex.get(domainId) || [];
    if (!modems.length) {
      const meta = domainMeta.get(domainId);
      if (!meta) return;
      // show loading row
      const loadingRow = document.createElement('tr');
      loadingRow.className = 'tree-row';
      loadingRow.dataset.parent = domainId;
      const td = document.createElement('td');
      td.colSpan = 1;
      td.textContent = 'Loading…';
      loadingRow.appendChild(td);
      placeholder.replaceWith(loadingRow);
      fetchDomainModems(domainId, meta).then(() => {
        // remove old children rows
        const rows = table.querySelectorAll(`tr[data-parent='${domainId}']`);
        rows.forEach((row) => row.remove());
        // insert fresh placeholder and recurse to render
        const ph = document.createElement('tr');
        ph.className = 'tree-row d-none';
        ph.dataset.node = `${domainId}__placeholder`;
        ph.dataset.parent = domainId;
        ph.dataset.placeholder = 'true';
        const parentRow = table.querySelector(`tr[data-node='${domainId}']`);
        if (parentRow) parentRow.insertAdjacentElement('afterend', ph);
        // allow render to proceed
        renderedDomains.delete(domainId);
        renderDomainModems(domainId);
      }).catch((err) => {
        console.error('Failed to load domain modems', err);
        loadingRow.classList.add('text-danger');
        loadingRow.firstChild.textContent = 'Failed to load';
      });
      return;
    }
    modems.forEach((modem, modemIndex) => {
      const modemRow = createRow({
        level: 2,
        nodeId: `${domainId}-modem-${modemIndex}`,
        parentId: domainId,
        isLeaf: true,
        cells: [ createLeafCell(modem) ],
      });
      fragment.appendChild(modemRow);
    });
    placeholder.replaceWith(fragment);
    const renderedRows = table.querySelectorAll(`tr[data-parent="${domainId}"]`);
    renderedRows.forEach((row) => row.classList.remove('d-none'));
    maybePrefetchDomain(domainId);
  }

  function fetchDomainModems(domainId, { hostname, name }) {
    if (!window.api || typeof window.api.getCmtsDomainModems !== 'function') {
      return Promise.reject(new Error('api.getCmtsDomainModems unavailable'));
    }
    if (domainFetchPromises.has(domainId)) return domainFetchPromises.get(domainId);
    const p = window.api.getCmtsDomainModems(hostname, name)
      .then((data) => {
        const cmts = Array.isArray(data?.cmts) ? data.cmts[0] : null;
        const domain = cmts && Array.isArray(cmts.domains) ? cmts.domains[0] : null;
        const modems = domain && Array.isArray(domain.modems) ? domain.modems : [];
        domainModemIndex.set(domainId, modems);
        return modems;
      })
      .finally(() => {
        domainFetchPromises.delete(domainId);
      });
    domainFetchPromises.set(domainId, p);
    return p;
  }

  function createDomainCell(targetId, domain) {
    const td = document.createElement('td');
    const button = createToggleButton(targetId, buildDomainLabel(domain), {
      subtitle: domain.alias || '',
      count: domain.modem_count,
    });
    td.appendChild(button);
    return td;
  }

  function buildDomainLabel(domain) {
    if (domain.name) return domain.name;
    const idx = Object.prototype.hasOwnProperty.call(domain, 'ifindex') ? domain.ifindex : '?';
    return `Mac-Domain ${idx}`;
  }

  function createLeafCell(modem) {
    const mac = modem?.mac || '';
    const td = document.createElement('td');
    td.className = 'tree-leaf-cell';

    const wrapper = document.createElement('div');
    wrapper.className = 'tree-leaf-wrapper';

    const macButton = document.createElement('button');
    macButton.type = 'button';
    macButton.className = 'btn btn-link btn-sm tree-modem-link p-0';
    macButton.textContent = mac;
    macButton.addEventListener('click', (event) => {
      event.preventDefault();
      event.stopPropagation();
      if (typeof window.navigateToModemPage === 'function') {
        window.navigateToModemPage('modemStatus', mac, { autoFetch: true });
      }
    });

    wrapper.appendChild(macButton);

    const meta = document.createElement('span');
    meta.className = 'tree-modem-meta';
    wrapper.appendChild(meta);
    modemInfoNodes.set(mac, meta);
    const seeded = {};
    if (modem.vendor) seeded.vendor = modem.vendor;
    if (modem.model) seeded.model = modem.model;
    if (modem.docs_dev_sw_current_vers) seeded.docs_dev_sw_current_vers = modem.docs_dev_sw_current_vers;
    modemDetailsCache.set(mac, { data: seeded, fetchedAt: Date.now(), live: false });
    updateModemMeta(mac);

    const reloadBtn = document.createElement('button');
    reloadBtn.type = 'button';
    reloadBtn.className = 'tree-refresh-btn';
    reloadBtn.setAttribute('title', 'Reload modem info');
    reloadBtn.innerHTML = '<i class="bi bi-arrow-repeat" aria-hidden="true"></i>';
    reloadBtn.addEventListener('click', (event) => {
      event.preventDefault();
      event.stopPropagation();
      ensureModemDetails(mac, { force: true, live: true });
    });
    wrapper.appendChild(reloadBtn);

    const actions = createModemActionsDropdown(mac);
    if (actions) wrapper.appendChild(actions);

    td.appendChild(wrapper);
    return td;
  }

  function createModemActionsDropdown(mac) {
    if (!mac) return null;
    const container = document.createElement('div');
    container.className = 'tree-actions dropdown dropend';

    const toggle = document.createElement('button');
    toggle.type = 'button';
    toggle.className = 'btn btn-link btn-sm p-0 text-secondary dropdown-toggle';
    toggle.setAttribute('data-bs-toggle', 'dropdown');
    toggle.setAttribute('aria-expanded', 'false');
    toggle.setAttribute('aria-haspopup', 'menu');
    toggle.setAttribute('title', 'Open modem actions');
    toggle.setAttribute('aria-label', 'Open modem actions');
    toggle.innerHTML = '<i class="bi bi-three-dots-vertical" aria-hidden="true"></i><span class="visually-hidden">Open modem actions</span>';

    const menu = document.createElement('ul');
    menu.className = 'dropdown-menu';
    menu.setAttribute('role', 'menu');

    MODEM_PAGE_ACTIONS.forEach((action) => {
      const li = document.createElement('li');
      const item = document.createElement('button');
      item.type = 'button';
      item.className = 'dropdown-item';
      item.setAttribute('role', 'menuitem');
      item.textContent = action.label;
      item.addEventListener('click', (event) => {
        event.preventDefault();
        event.stopPropagation();
        if (typeof window.navigateToModemPage === 'function') {
          window.navigateToModemPage(action.page, mac, { autoFetch: true });
        }
      });
      li.appendChild(item);
      menu.appendChild(li);
    });

    container.appendChild(toggle);
    container.appendChild(menu);
    return container;
  }

  function maybePrefetchDomain(domainId) {
    const modems = domainModemIndex.get(domainId);
    if (!Array.isArray(modems) || modems.length === 0) return;
    if (!state.liveMode) return;
    modems.forEach((modem) => {
      const mac = modem?.mac;
      if (!mac) return;
      ensureModemDetails(mac, { force: true, live: true }).catch(() => {});
    });
  }

  function ensureModemDetails(mac, { force = false, live = false } = {}) {
    if (!mac) return Promise.resolve();
    const now = Date.now();
    const cached = modemDetailsCache.get(mac);
    if (!force && cached && now - cached.fetchedAt < CACHE_TTL_MS) {
      updateModemMeta(mac);
      return Promise.resolve(cached.data);
    }
    if (modemDetailPromises.has(mac)) {
      updateModemMeta(mac);
      return modemDetailPromises.get(mac);
    }
    if (!live) {
      if (cached) {
        updateModemMeta(mac);
        return Promise.resolve(cached.data);
      }
      return Promise.resolve();
    }
    if (!window.api || typeof window.api.getStatus !== 'function') {
      const err = new Error('api.getStatus unavailable');
      setModemError(mac, err.message);
      return Promise.reject(err);
    }
    const identifier = toColonMac(mac);
    const promise = window.api.getStatus(identifier)
      .then((data) => {
        modemDetailsCache.set(mac, { data: data || {}, fetchedAt: Date.now(), live: true });
        updateModemMeta(mac);
        return data;
      })
      .catch((error) => {
        if (window.api && typeof window.api.isAbort === 'function' && window.api.isAbort(error)) {
          // ignore cancellation, do not mark as error
          return Promise.reject(error);
        }
        console.error('Failed to load modem status', mac, error);
        modemDetailsCache.delete(mac);
        setModemError(mac, 'status error');
        throw error;
      })
      .finally(() => {
        modemDetailPromises.delete(mac);
      });
    modemDetailPromises.set(mac, promise);
    updateModemMeta(mac);
    return promise;
  }

  function updateModemMeta(mac) {
    const node = modemInfoNodes.get(mac);
    if (!node) return;
    node.className = 'tree-modem-meta';
    node.innerHTML = '';
    const entry = modemDetailsCache.get(mac);
    const data = entry?.data;
    if (data) {
      const details = [];
      if (data.vendor) details.push({ label: 'Vendor', value: data.vendor, hideLabel: true });
      if (data.model) details.push({ label: 'Model', value: data.model, hideLabel: true });
      if (data.docs_dev_sw_current_vers) details.push({ label: 'SW', value: data.docs_dev_sw_current_vers });
      renderModemDetails(node, details, { stale: Boolean(entry && Date.now() - entry.fetchedAt >= CACHE_TTL_MS), live: Boolean(entry && entry.live) });
      return;
    }
    if (modemDetailPromises.has(mac)) {
      node.classList.add('tree-meta-loading');
      node.textContent = '…';
      return;
    }
    node.textContent = '';
  }

  function setModemError(mac, message) {
    modemDetailsCache.delete(mac);
    const node = modemInfoNodes.get(mac);
    if (!node) return;
    node.className = 'tree-modem-meta tree-meta-error';
    node.textContent = message || 'error';
  }

  function renderModemDetails(node, details, { stale, live } = {}) {
    node.innerHTML = '';
    if (!details.length) {
      node.classList.add('text-muted');
      node.textContent = '';
    } else {
      details.forEach(({ label, value, hideLabel }) => {
        const badge = document.createElement('span');
        badge.className = 'badge text-bg-info tree-meta-badge';
        badge.textContent = hideLabel ? value : `${label}: ${value}`;
        node.appendChild(badge);
      });
    }
    if (live) {
      const liveBadge = document.createElement('span');
      liveBadge.className = 'badge bg-success tree-meta-badge ms-1';
      liveBadge.textContent = 'Live';
      node.appendChild(liveBadge);
    }
    if (stale) {
      const dot = document.createElement('span');
      dot.className = 'tree-meta-stale';
      dot.title = 'Cached > 60s';
      node.appendChild(dot);
    }
  }

  function toColonMac(mac) {    const clean = String(mac || '').replace(/[^0-9A-Fa-f]/g, '').toUpperCase();
    if (clean.length !== 12) return mac;
    return clean.match(/.{1,2}/g).join(':');
  }

  function createCountBadge(count) {
    if (typeof count !== 'number') return null;
    const badge = document.createElement('span');
    badge.className = 'badge text-bg-light tree-badge ms-2';
    badge.textContent = formatPlural(count, 'modem');
    return badge;
  }

  function createToggleButton(targetId, labelText, { count, subtitle, expanded = false } = {}) {
    const button = document.createElement('button');
    button.type = 'button';
    button.className = 'btn btn-link btn-sm tree-toggle px-0';
    button.dataset.target = targetId;
    button.setAttribute('aria-expanded', expanded ? 'true' : 'false');

    const caret = document.createElement('span');
    caret.className = 'tree-caret';
    caret.setAttribute('aria-hidden', 'true');
    button.appendChild(caret);

    const label = document.createElement('span');
    label.textContent = labelText;
    button.appendChild(label);

    if (subtitle) {
      const subtitleSpan = document.createElement('span');
      subtitleSpan.className = 'tree-subtitle text-muted small';
      subtitleSpan.textContent = subtitle;
      button.appendChild(subtitleSpan);
    }

    if (typeof count === 'number') {
      const badge = createCountBadge(count);
      if (badge) button.appendChild(badge);
    }

    return button;
  }

  function attachTreeInteractions(table) {
    table.addEventListener('click', (event) => {
      const button = event.target.closest('.tree-toggle');
      if (!button || button.disabled) return;
      const targetId = button.dataset.target;
      if (!targetId) return;
      const expanded = button.getAttribute('aria-expanded') === 'true';
      button.setAttribute('aria-expanded', expanded ? 'false' : 'true');
      toggleDescendants(table, targetId, !expanded);
    });
  }

  function toggleDescendants(table, targetId, show) {
    const safeId = typeof CSS !== 'undefined' && CSS && typeof CSS.escape === 'function'
      ? CSS.escape(targetId)
      : String(targetId).replace(/["'\\]/g, '');
    const rows = table.querySelectorAll(`tr[data-parent='${safeId}']`);
    rows.forEach((row) => {
      if (show) {
        row.classList.remove('d-none');
      } else {
        row.classList.add('d-none');
        const button = row.querySelector('.tree-toggle');
        if (button) button.setAttribute('aria-expanded', 'false');
        toggleDescendants(table, row.dataset.node, false);
      }
    });
    if (show) {
      renderDomainModems(targetId);
    }
  }

  // Removed legacy custom menu handlers in favor of Bootstrap dropdowns

  // Public API for page integration
  window.cmtsModemTree = {
    init,
    refresh: () => { if (typeof loadTree === 'function') loadTree(); },
    setLiveMode: (v) => {
      state.liveMode = !!v;
      if (state.liveMode) {
        renderedDomains.forEach((domainId) => { maybePrefetchDomain(domainId); });
      }
    },
  };

  function formatPlural(count, label) {
    const suffix = count === 1 ? label : `${label}s`;
    return `${count} ${suffix}`;
  }
})();
