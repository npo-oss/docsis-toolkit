// core/modem.js
// One selected modem per tab. Views own their DOM and charts, the session owns responses.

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
      { key: 'docs_if_docsis_base_capability', label: 'Version' },
    ],
    detailed: [
      { key: 'modem_id', label: 'Modem ID' },
      { key: 'cm_mac', label: 'CM MAC' },
      { key: 'sys_descr', label: 'System description' },
      { key: 'model', label: 'Model' },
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
    ],
  };

  // Destroy the Chart.js charts inside el before its content is replaced; Chart.js keeps them otherwise.
  function releaseCharts(el) {
    if (!el || !window.Chart) return;
    el.querySelectorAll('canvas').forEach((c) => {
      const chart = window.Chart.getChart(c);
      if (chart) chart.destroy();
    });
  }

  // Dispose the Bootstrap tooltips and tabs inside el before its content is replaced: Bootstrap keeps the
  // instances and with them the old page, and a shown tooltip sits in <body>, where it would stay on the page.
  function releaseTooltips(el) {
    const BS = window.bootstrap;
    if (!el || !BS || !BS.Tooltip) return;
    el.querySelectorAll('[data-bs-toggle="tooltip"]').forEach((e) => BS.Tooltip.getInstance(e)?.dispose());
    el.querySelectorAll('[data-bs-toggle="tab"]').forEach((e) => BS.Tab.getInstance(e)?.dispose());
  }

  // Prepare a canvas inside a container (clearing any spinner/error markup first).
  function ensureCanvas(container, canvasId) {
    const el = getElement(container);
    if (!el) return null;
    releaseCharts(el);
    el.innerHTML = '';
    el.hidden = false;
    const canvas = document.createElement('canvas');
    if (canvasId) canvas.id = canvasId;
    el.appendChild(canvas);
    return canvas;
  }

  const pages = {
    modemStatus: ['Status', 'status'],
    modemRfChannel: ['RF channels', 'rf'],
    modemDsSpectrum: ['Spectrum', 'spectrum'],
    modemUsPreEq: ['Upstream pre-EQ', 'atdma', 'ofdma'],
    modemOfdmMer: ['RxMER', 'mer'],
    modemOfdmConst: ['Constellation', 'constellation'],
    modemFirmware: ['Firmware', 'firmware'],
    modemEventLog: ['Event logs', 'cmlog', 'bcmlog'],
  };
  const labels = { status: 'Status', rf: 'RF channels', spectrum: 'Spectrum', atdma: 'ATDMA',
    ofdma: 'OFDMA', mer: 'RxMER', constellation: 'Constellation', firmware: 'Firmware',
    cmlog: 'CM log', bcmlog: 'BCM log' };
  let session;

  function select(id) {
    if (session?.id !== id) {
      session?.controller.abort();
      session = { id, controller: new AbortController(), records: {}, offset: 0 };
      window.usPreEqState = undefined;
    }
    return session;
  }

  function measure(key, request, refresh) {
    const { records, id, controller } = session;
    if (records[key] && (!refresh || records[key].pending)) return records[key];
    const record = records[key] ??= {};
    record.error = '';
    record.started = Date.now();
    const validID = /^[a-z0-9._:-]+$/i.test(id);
    const finish = activity.start(labels[key], validID ? id : 'Invalid modem ID', validID);
    record.pending = request(id, controller.signal).then(data => {
      const rows = data.channels || data.atdma_pre_eq_data || data.ofdma_pre_eq_data || [];
      const failures = rows.filter(r => r.error);
      const issues = failures.map(r => (r.ifindex ? 'Interface ' + r.ifindex : 'Channel ' + (r.analysis?.channel_id ?? '?')) + ' — ' + r.error);
      if (data.warning || data.unavailable) issues.push(data.warning || data.unavailable);
      if (failures.length && failures.length === rows.length) {
        record.error = issues.join(' · ');
        if (!record.data) record.failedRows = data;
        finish('Failed', issues, data);
        return;
      }
      if (data.unavailable && record.data && !record.data.unavailable && !['firmware', 'cmlog', 'bcmlog'].includes(key)) {
        record.error = data.unavailable;
        finish('Warning', issues, data);
        return;
      }
      if (key === 'atdma' || key === 'ofdma') {
        const summary = preeq.summaryRows(key === 'atdma' ? data : null, key === 'ofdma' ? data : null);
        for (const row of summary) if (row.warning) issues.push(row.label + ' — ' + row.warning);
      }
      record.data = data;
      record.failedRows = null;
      record.time = Date.now();
      record.warning = issues.join(' · ');
      finish(issues.length ? 'Warning' : 'Success', issues, data);
    }).catch(err => {
      record.error = api.isAbort(err) ? 'Request cancelled' : err.message;
      finish(api.isAbort(err) ? 'Warning' : 'Failed', [record.error], err);
    }).finally(() => {
      record.pending = null;
      indicators();
    });
    indicators();
    return record;
  }

  function indicators() {
    if (!session) return;
    for (const link of document.querySelectorAll('#diagnostics a')) {
      const [name, ...keys] = pages[link.dataset.page];
      const records = keys.map(k => session.records[k]).filter(Boolean);
      const times = records.map(r => r.time).filter(Boolean);
      const running = records.some(r => r.pending);
      const failed = records.some(r => r.error);
      const old = Date.now() - Math.min(...times) > 60000;
      const state = running ? 'In progress' : failed ? 'Failed' : !times.length ? 'No result' : old ? 'Older than 60 seconds' : 'Within 60 seconds';
      const dot = link.lastChild;
      dot.className = running ? 'spinner-border spinner-border-sm ms-1'
        : failed || times.length ? 'result-dot bg-' + (failed ? 'danger' : old ? 'warning' : 'success') : '';
      link.title = name + ' — ' + state;
      link.setAttribute('aria-label', link.title);
    }
  }

  function href(page, id) {
    return '#/modem/' + (id ? encodeURIComponent(id) + '/' : '') + PAGE_SLUGS[page];
  }

  function open(page, config, id, auto, submission) {
    const form = getElement('modemForm');
    const selectOffset = getElement('modulationOffset');
    const upstream = page === 'modemUsPreEq';
    const [, ...keys] = pages[page];
    const nav = getElement('diagnostics');
    const state = session;
    form.onsubmit = event => {
      event.preventDefault();
      const next = getElement('modemId').value.trim();
      if (!next) return getElement('modemId').focus();
      if (next !== id) {
        history.pushState(null, '', href(page, next));
        renderPage(page, next, true, { offset: Number(selectOffset?.value || 0) });
      } else {
        if (upstream && location.hash.endsWith('?manual')) history.replaceState(null, '', location.hash.split('?')[0]);
        load(true, active());
      }
    };
    if (!id) return;
    for (const [key, [name]] of Object.entries(pages)) {
      const link = dom.el('a', { className: 'btn btn-sm btn-outline-secondary', text: name,
        attrs: { href: href(key, id), 'data-page': key } });
      if (key === page) {
        link.classList.add('active');
        link.setAttribute('aria-current', 'page');
      }
      link.append(dom.el('span', { attrs: { 'aria-hidden': true } }));
      nav.append(link);
    }
    if (selectOffset) {
      state.offset = submission?.offset ?? state.offset;
      selectOffset.value = state.offset;
      selectOffset.onchange = () => { state.offset = Number(selectOffset.value); };
    }
    const copy = dom.el('button', { className: 'btn btn-sm btn-outline-primary ms-auto', text: 'Copy summary' });
    if (!['modemFirmware', 'modemDsSpectrum'].includes(page)) nav.append(copy);
    copy.onclick = () => dom.copyButton(copy, summary(page, state, keys));
    const refresh = getElement('UsPreEqOfdmaRefresh');
    if (upstream) {
      initUsPreEq(state);
      refresh.onclick = () => load(true, ['ofdma']);
    }
    const requests = {
      status: api.getStatus, rf: api.getRfChannel, spectrum: api.getSpectrum,
      atdma: api.getAtdmaPreEq, ofdma: api.getOfdmaPreEq, mer: api.getOfdmMer,
      constellation: (id, signal) => api.getOfdmConst(id, state.offset, signal),
      firmware: api.getAvailableFW,
      cmlog: api.getCmEventLog, bcmlog: api.getBcmEventLog,
    };
    const displayed = [...new Set(['status', ...keys])];
    // Event logs read only the open tab: the BCM log is first requested when its tab is selected.
    const logs = page === 'modemEventLog';
    function active() { return logs ? ['status', state.logTab] : displayed; }
    if (logs) {
      state.logTab ??= 'cmlog';
      initEventLog(state, key => load(false, ['status', key]));
    }
    const rendered = {};
    function paint() {
      if (!form.isConnected) return;
      const lines = getElement('retrievals');
      lines.replaceChildren();
      let redrawUpstream = false;
      for (const key of displayed) {
        const r = state.records[key];
        if (!r) continue;
        const line = dom.el('div');
        if (r.pending) line.append(dom.spinner(key === 'ofdma' ? 'Capturing OFDMA on modem' : 'Retrieving ' + labels[key], r.started));
        else line.append(labels[key]);
        if (r.error) line.append(dom.el('span', { className: 'text-danger', text: ' — ' + r.error }));
        if (r.time) {
          line.append((r.pending || r.error ? ' · Showing previous result from ' : ' · Retrieved ') + dom.clock(r.time));
          if (r.warning && !upstream && !selectOffset) line.append(dom.el('span', { className: 'text-warning-emphasis', text: ' · ' + r.warning }));
        }
        lines.append(line);
        const data = r.data || r.failedRows;
        if (!data || rendered[key] === data) continue;
        rendered[key] = data;
        if (key === 'status') {
          const fields = page === 'modemStatus' || page === 'modemFirmware' ? FIELD_SETS.detailed : FIELD_SETS.basic;
          dom.setTableRows(getElement(config.statusTableId), fields.map(f => [f.label, data[f.key] ?? '—']));
        } else if (upstream) {
          usPreEqState[key] = data;
          setUsPreEqLine(key, usPreEqTypeLine(labels[key], data));
          redrawUpstream = true;
        } else if (key === 'rf') renderRf(data);
        else if (key === 'spectrum') renderSpectrum(data);
        else if (key === 'mer') renderRxMer(data);
        else if (key === 'constellation') renderOfdmConstellationCharts(data);
        else if (key === 'firmware') renderFirmware(data);
        else if (key === 'cmlog' || key === 'bcmlog') renderEventLog(key, data);
      }
      if (redrawUpstream) drawUsPreEq();
      const busy = (logs ? [state.logTab] : keys).some(k => state.records[k]?.pending);
      form.querySelector('[type=submit]').disabled = busy;
      if (selectOffset) selectOffset.disabled = getElement('modemId').disabled = busy;
      if (refresh) refresh.disabled = !state.records.ofdma || !!state.records.ofdma.pending;
      copy.disabled = !displayed.some(k => state.records[k]?.time || state.records[k]?.error);
      indicators();
    }

    function load(force, targets = displayed) {
      // Only a status-page refresh replaces the shared status reading.
      for (const key of targets) measure(key, requests[key], force && keys.includes(key));
      paint();
      for (const key of targets) state.records[key].pending?.then(paint);
    }

    const initial = active().filter(key => state.records[key] || (auto && (!selectOffset || key === 'status')));
    load(!!submission, submission ? active() : initial);
  }

  function summary(page, state, keys) {
    const lines = [pages[page][0] + ' — ' + state.id, '— means unavailable'];
    for (const key of new Set(['status', ...keys])) {
      const r = state.records[key];
      if (!r) continue;
      lines.push(labels[key] + (r.time ? ' retrieved ' + dom.stamp(r.time) : ''));
      if (r.pending) lines.push('Request in progress');
      if (r.error) lines.push('Failed — ' + r.error);
      if (r.warning) lines.push(r.warning);
      if (key === 'mer') for (const { data } of r.data?.channels || []) {
        if (data) lines.push('Channel ' + data.channel_id + ' · mean RxMER ' + preeq.fmt2(data.ofdm_rxmer_mean_db) +
          ' dB · 5th percentile ' + preeq.fmt2(data.ofdm_rxmer_percentile_5_db) + ' dB · ' +
          data.ofdm_rxmer_points.length + '/' + data.ofdm_rxmer_data_length + ' measurable tones');
      }
    }
    for (const table of document.querySelectorAll('#contentSection table')) {
      if (table.closest('[data-detail-for]')) continue;
      if (table.caption) lines.push(table.caption.textContent);
      for (const row of table.rows) {
        if (row.dataset.detailFor) continue;
        const cells = Array.from(row.cells, cell => cell.textContent.trim() || '—');
        if (table.closest('#UsPreEqSummary')) cells.shift();
        lines.push(cells.join('\t'));
      }
    }
    for (const title of document.querySelectorAll('#OfdmConstellationChartContainer .card-header')) lines.push(title.textContent);
    return lines.join('\n');
  }

  window.modemUi = { pages, href, select, measure, open, indicators, ensureCanvas, releaseCharts, releaseTooltips };
})();
