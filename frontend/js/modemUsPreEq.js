var usPreEqState;

function fetchModemUsPreEq(modemId) {
    const page = document.getElementById('UsPreEqSummary');
    const type = page.dataset.type;
    const st = {
        expanded: [],
        atdmaPending: type !== 'OFDMA', ofdmaPending: false,
        echoFloor: window.preeq.ECHO_FLOOR_DB, echoGroup: true,
    };
    usPreEqState = st;
    const current = () => st === usPreEqState && page.isConnected;
    modemUi.loadStatus(modemId, { tableId: 'UsPreEqStatusTable', isCurrent: current }).catch(() => {});
    window.preeq.bindLevelRefSelect('levelRefSelect', () => { renderUsPreEqSummary(); drawUsPreEqLevel(); });
    const button = document.getElementById('UsPreEqOfdmaRefresh');
    button.onclick = () => load('ofdma');
    button.disabled = false;
    document.getElementById('UsPreEqRawPhase').onchange = drawUsPreEqPhase;

    async function load(kind) {
        const ofdma = kind === 'ofdma';
        const label = kind.toUpperCase();
        if (ofdma) {
            button.disabled = st.ofdmaPending = true;
            st.ofdma = null;
        }
        setUsPreEqLine(kind, { text: label + (ofdma ? ': capturing (writes to modem)…' : ': loading…'), pending: true });
        drawUsPreEq();
        try {
            const data = await (ofdma ? api.getOfdmaPreEq(modemId) : api.getAtdmaPreEq(modemId));
            if (!current()) return;
            st[kind] = data;
            setUsPreEqLine(kind, usPreEqTypeLine(label, data));
        } catch (error) {
            if (current() && !api.isAbort(error)) setUsPreEqLine(kind, { text: label + ': ' + error.message, cls: 'text-danger' });
        } finally {
            if (current()) {
                if (ofdma) button.disabled = st.ofdmaPending = false;
                else st.atdmaPending = false;
                drawUsPreEq();
            }
        }
    }

    if (st.atdmaPending) load('atdma');
    if (type !== 'ATDMA') load('ofdma');
}

function usPreEqChannels(kind, data) {
    const list = data?.[kind === 'ATDMA' ? 'AtdmaPreEqData' : 'OfdmaPreEqData'];
    return Array.isArray(list) ? list : [];
}

function usPreEqTypeLine(kind, data) {
    const chs = usPreEqChannels(kind, data);
    if (!chs.length) {
        return { text: data && data.unavailable ? `${kind}: no pre-EQ (${data.unavailable})` : `${kind}: no channels`, cls: 'text-muted' };
    }
    const failed = chs.filter((c) => c.error);
    const n = chs.length;
    const word = n === 1 ? 'channel' : 'channels';
    if (failed.length === n) {
        return { text: `${kind}: ${n === 1 ? 'the channel' : `all ${n} channels`} failed: ${failed[0].error}`, cls: 'text-danger' };
    }
    return { text: `${kind}: ${n} ${word}${failed.length ? `, ${failed.length} failed` : ''}`, cls: failed.length ? 'text-warning' : '' };
}

function setUsPreEqLine(kind, line) {
    const el = document.getElementById(kind === 'atdma' ? 'UsPreEqAtdmaLine' : 'UsPreEqOfdmaLine');
    if (!el) return; // page left
    el.className = line.cls || '';
    el.textContent = line.text;
    if (line.pending && window.dom && typeof window.dom.spinner === 'function') {
        const sp = window.dom.spinner({ small: true });
        if (sp.classList) sp.classList.add('ms-2');
        el.appendChild(sp);
    }
}

function drawUsPreEq() {
    if (!document.getElementById('UsPreEqChartContainer')) return; // page left
    renderUsPreEqSummary(); // also when nothing can be plotted (failed channels, unknown Tx or centre)
    drawUsPreEqLevel();
    drawUsPreEqIcfr();
    renderUsPreEqTabs();
}

function usPreEqChartIdle(container) {
    const st = usPreEqState;
    if (st.atdmaPending || st.ofdmaPending) { // nothing to draw yet, but no outdated curve either
        container.hidden = false;
        modemUi.showSpinner(container);
        return;
    }
    modemUi.releaseCharts(container);
    container.innerHTML = '';
    container.hidden = true;
}

function drawUsPreEqLevel() {
    const charts = window.charts;
    const box = document.getElementById('UsPreEqChartContainer');
    const offset = window.preeq.levelOffsetDb();
    const datasets = usPreEqSeriesDatasets(({ analysis: a }) => {
        const pairs = window.preeq.ripplePairs(a.freq_mhz, a.level_dbmv_per_1p6mhz);
        return pairs?.map(([x, y]) => [x, y == null ? null : y + offset]);
    });
    if (!datasets.length) return usPreEqChartIdle(box);
    box.hidden = false;
    charts.renderLineChart(modemUi.ensureCanvas(box, 'UsPreEqChart'), datasets, {
        options: usPreEqDetailOptions('Pre-EQ response referenced to reported Tx (' + window.preeq.levelUnit() + ')', 'dBmV', {}),
        rangeSelection: true,
    });
}

function drawUsPreEqIcfr() {
    const box = document.getElementById('UsPreEqIcfrChartContainer');
    const datasets = usPreEqSeriesDatasets(({ analysis: a }) => window.preeq.ripplePairs(a.freq_mhz, a.icfr_db));
    if (!datasets.length) return usPreEqChartIdle(box);
    box.hidden = false;
    window.preeq.renderIcfrChart(modemUi.ensureCanvas(box, 'UsPreEqIcfrChart'), datasets);
}

function usPreEqWarning(box, row) {
    if (!row.warning) return;
    const note = document.createElement('p');
    note.className = 'small text-warning-emphasis mb-0';
    note.textContent = row.label + ' — ' + row.warning;
    box.appendChild(note);
}

function renderUsPreEqSummary() {
    const st = usPreEqState;
    const box = document.getElementById('UsPreEqSummary');
    if (!box) return;
    modemUi.releaseTooltips(box);
    box.innerHTML = '';
    const P = window.preeq;
    const rows = P.summaryRows(st.atdma, st.ofdma);
    st.rows = rows;
    if (!rows.length) return;
    const el = (tag, cls, text) => { const e = document.createElement(tag); if (cls) e.className = cls; if (text != null) e.textContent = text; return e; };
    const cols = P.SUMMARY_COLUMNS;
    const table = el('table', 'table table-sm table-bordered small mb-0 align-middle');
    const head = el('tr');
    head.appendChild(el('th', 'fw-normal'));
    cols.forEach((c) => {
        const label = c.key === 'tx' ? `Tx (${window.preeq.levelUnit()})` : c.label;
        head.appendChild(usPreEqHelpHeader(label, c.label, c.help));
    });
    const thead = el('thead');
    thead.appendChild(head);
    table.appendChild(thead);
    const body = el('tbody');
    const cell = (tr, text, title, cls) => {
        const td = el('td', cls || 'text-nowrap', text);
        if (title) td.title = title;
        tr.appendChild(td);
        return td;
    };
    const num = (tr, v) => cell(tr, P.fmt2(v), v == null ? 'Not computed from this capture' : '');
    rows.forEach((r) => {
        const tr = el('tr');
        tr.dataset.key = r.key;
        const detailId = `usPreEqD4-${r.key.replace(/[^A-Za-z0-9]/g, '-')}`;
        const open = st.expanded.includes(r.key);
        const toggleTd = el('td');
        let dr = null; // detail row, always present for an analysed channel (aria-controls target), hidden when collapsed
        if (!r.error) {
            dr = el('tr');
            dr.id = detailId;
            dr.dataset.detailFor = r.key;
            dr.hidden = !open;
            const td = el('td');
            td.colSpan = cols.length + 1;
            td.appendChild(P.d4Block(r.ch, el));
            dr.appendChild(td);
            const btn = el('button', 'btn btn-sm btn-link p-0 text-decoration-none', open ? '▾' : '▸');
            btn.type = 'button';
            btn.setAttribute('aria-expanded', String(open));
            btn.setAttribute('aria-controls', detailId);
            btn.setAttribute('aria-label', `D.4 details of ${r.name}`);
            btn.onclick = () => { // toggled in place: the button keeps focus
                const nowOpen = dr.hidden;
                dr.hidden = !nowOpen;
                btn.setAttribute('aria-expanded', String(nowOpen));
                btn.textContent = nowOpen ? '▾' : '▸';
                st.expanded = nowOpen ? st.expanded.concat(r.key) : st.expanded.filter((k) => k !== r.key);
            };
            toggleTd.appendChild(btn);
        }
        tr.appendChild(toggleTd);
        cell(tr, r.name);
        cell(tr, r.channelId == null ? '—' : String(r.channelId));
        if (r.centerMhz == null) cell(tr, 'unknown', 'Centre frequency unknown: frequency plots omitted');
        else num(tr, r.centerMhz);
        num(tr, r.widthMhz);
        cell(tr, P.fmt2(r.tx), r.tx == null ? 'Tx power unknown' : '');
        if (r.error) {
            const td = cell(tr, r.error, '', 'text-danger');
            td.colSpan = cols.length - 5;
            body.appendChild(tr);
            return;
        }

        const { amplitude, group_delay, energy } = r.ch.analysis;
        [amplitude.slope_db_per_mhz, amplitude.ripple_pp_db, group_delay.ripple_pp_ns,
            energy.mtr_db, energy.nmter_db, r.mrl].forEach((v) => num(tr, v));
        const warn = ['clipped', 'rejected'].includes(r.state);
        cell(tr, r.state, '', warn ? 'table-warning' : '');
        cell(tr, r.ch.cm_reported?.meas_status || '—');
        body.appendChild(tr);
        body.appendChild(dr);
    });
    table.appendChild(body);
    box.appendChild(table);
    for (const row of rows) usPreEqWarning(box, row);
}

// A tab shows while any channel has its data; only the selected one draws (Chart.js needs a visible canvas).
function usPreEqTabs() {
    return [
        { key: 'freq', label: 'Ripple & phase', pane: 'UsPreEqPaneFreq', containers: ['UsPreEqRippleContainer', 'UsPreEqPhaseContainer'],
            eligible: () => usPreEqSeriesAvailable(usPreEqRipplePairs) || usPreEqPhaseAvailable(), draw: drawUsPreEqFreqTab },
        { key: 'gd', label: 'Group delay', pane: 'UsPreEqPaneGd', containers: ['UsPreEqGdContainer', 'UsPreEqGdRippleContainer'],
            eligible: () => usPreEqSeriesAvailable(usPreEqGdPairs) || usPreEqSeriesAvailable(usPreEqGdRipplePairs), draw: drawUsPreEqGdTab },
        { key: 'imp', label: 'Impulse & taps', pane: 'UsPreEqPaneImp', containers: ['UsPreEqImpContainer', 'UsPreEqImpMetrics'],
            eligible: () => usPreEqImpRows().length > 0, draw: drawUsPreEqImpTab },
        { key: 'echo', label: 'Echoes (TDR)', pane: 'UsPreEqPaneEcho', containers: ['UsPreEqEchoTable'],
            eligible: () => usPreEqImpRows().length > 0, draw: drawUsPreEqEchoTab },
        { key: 'iq', label: 'I/Q', pane: 'UsPreEqPaneIq', containers: ['UsPreEqIqScatterContainer', 'UsPreEqIqIContainer', 'UsPreEqIqQContainer'],
            eligible: usPreEqIqAvailable, draw: drawUsPreEqIqTab },
    ];
}

function usPreEqClear(id) {
    const e = document.getElementById(id);
    if (!e) return;
    modemUi.releaseCharts(e);
    modemUi.releaseTooltips(e);
    e.innerHTML = '';
}

function renderUsPreEqTabs() {
    const st = usPreEqState;
    const frame = document.getElementById('UsPreEqDetails');
    const nav = document.getElementById('UsPreEqTabs');
    if (!frame || !nav) return; // page left
    const tabs = usPreEqTabs();
    const ok = tabs.filter((t) => t.eligible());
    if (!ok.some((t) => t.key === st.tab)) st.tab = ok.length ? ok[0].key : null; // keep the selection while it has data
    const select = (t) => { st.tab = t.key; renderUsPreEqTabs(); const b = document.getElementById(`${t.pane}Tab`); if (b && b.focus) b.focus(); };
    const focused = document.activeElement && nav.contains && nav.contains(document.activeElement) ? document.activeElement.id : null;
    nav.innerHTML = '';
    tabs.forEach((t) => {
        const active = t.key === st.tab;
        const pane = document.getElementById(t.pane);
        if (pane) pane.hidden = !active;
        if (!active) t.containers.forEach(usPreEqClear); // nothing drawn in a hidden pane
        if (!ok.includes(t)) return;
        const li = document.createElement('li');
        li.className = 'nav-item';
        li.setAttribute('role', 'presentation');
        const b = document.createElement('button');
        b.id = `${t.pane}Tab`;
        b.className = `nav-link${active ? ' active' : ''}`;
        b.textContent = t.label;
        b.setAttribute('type', 'button');
        b.setAttribute('role', 'tab');
        b.setAttribute('aria-controls', t.pane);
        b.setAttribute('aria-selected', String(active));
        b.setAttribute('tabindex', active ? '0' : '-1');
        const ours = () => document.getElementById(b.id) === b; // a button of a page that was left changes nothing
        b.onclick = () => { if (ours() && st.tab !== t.key) select(t); };
        b.onkeydown = (e) => { // arrow keys move between tabs (ARIA tabs pattern)
            const step = e.key === 'ArrowRight' ? 1 : e.key === 'ArrowLeft' ? -1 : 0;
            if (!step || !ours()) return;
            if (e.preventDefault) e.preventDefault(); // no page scroll
            if (ok.length > 1) select(ok[(ok.indexOf(t) + step + ok.length) % ok.length]);
        };
        li.appendChild(b);
        nav.appendChild(li);
        if (focused === b.id && b.focus) b.focus(); // a response arriving rebuilds the buttons: keep the keyboard focus
    });
    frame.hidden = !st.tab;
    const t = tabs.find((x) => x.key === st.tab);
    if (focused && !document.getElementById(focused) && t) { // the focused tab is gone: the focus goes to the selection
        const b = document.getElementById(`${t.pane}Tab`);
        if (b && b.focus) b.focus();
    }
    if (t) t.draw();
}

// Datasets of one per-channel series, both types, styled and named as in the overlays.
// pairsOf(channel) gives [MHz, value] pairs or null; a channel without any finite value has no curve.
function usPreEqSeriesDatasets(pairsOf, extraOf = () => ({})) {
    const out = [];
    for (const { ch, error, label, style } of usPreEqState.rows) {
        if (error) continue;
        const pairs = pairsOf(ch);
        if (!usPreEqPairsDrawable(pairs)) continue;
        // An isolated sample has no line segment, so it needs a marker.
        const pointRadius = pairs.map(([, y], i) => y != null && pairs[i-1]?.[1] == null && pairs[i+1]?.[1] == null ? 3 : 0);
        out.push(window.charts.lineDataset({ pointRadius, label, points: pairs.map(([x, y]) => ({ x, y })),
            fill: false, tension: 0, ...style, ...extraOf(ch) }));
    }
    return out;
}

function usPreEqPairsDrawable(pairs) {
    return pairs?.some(([x, y]) => x != null && y != null);
}

function usPreEqSeriesAvailable(pairsOf) {
    return usPreEqState.rows.some(r => !r.error && usPreEqPairsDrawable(pairsOf(r.ch)));
}

function usPreEqRipplePairs(ch) {
    return window.preeq.ripplePairs(ch.analysis.freq_mhz, ch.analysis.amplitude && ch.analysis.amplitude.ripple_db);
}

function usPreEqPhasePairs(raw) {
    return (ch) => window.preeq.ripplePairs(ch.analysis.freq_mhz, raw ? ch.phase_raw_rad : ch.analysis.phase_rad);
}

// Group delay minus the backend channel mean (D.4.4): the constant part removed, the slope kept. Null stays null
// (JS would turn it into 0 in the subtraction); no mean, no curve; a mean of 0 is valid.
function usPreEqGdPairs(ch) {
    const g = ch.analysis.group_delay;
    if (!g || g.mean_ns == null || !Number.isFinite(g.mean_ns)) return null;
    const pairs = window.preeq.ripplePairs(g.freq_mhz, g.ns);
    return pairs && pairs.map(([x, y]) => [x, y == null ? null : y - g.mean_ns]);
}

function usPreEqGdRipplePairs(ch) {
    const g = ch.analysis.group_delay;
    return g ? window.preeq.ripplePairs(g.freq_mhz, g.ripple_ns) : null;
}

function usPreEqPhaseAvailable() {
    return usPreEqSeriesAvailable(usPreEqPhasePairs(false)) || usPreEqSeriesAvailable(usPreEqPhasePairs(true));
}

// Line chart options shared by the detail charts: frequency axis, nearest-point tooltips (different grids per channel).
function usPreEqDetailOptions(yTitle, unit, y, { decimals = 2, label = null } = {}) {
    return {
        interaction: { mode: 'nearest', intersect: false, axis: 'x' },
        plugins: {
            tooltip: {
                mode: 'nearest', intersect: false, axis: 'x',
                callbacks: {
                    title: (items) => (items.length ? `${Number(items[0].raw.x).toFixed(2)} MHz` : ''),
                    label: label || ((tt) => `${tt.dataset.label}: ${tt.raw.y == null ? '—' : Number(tt.raw.y).toFixed(decimals)} ${unit}`),
                },
            },
        },
        scales: {
            x: { type: 'linear', title: { display: true, text: 'Frequency (MHz)' }, ticks: { callback: (v) => `${v} MHz` } },
            y: { title: { display: true, text: yTitle }, ...y },
        },
    };
}

// One detail chart: symmetric axis from its own finite values (at least minSpan, rounded up to step; no clamping),
// container hidden when empty (a spinner stays while something is pending).
function drawUsPreEqSeriesChart(id, canvasId, datasets, { yTitle, unit, minSpan, step, decimals, label }) {
    const box = document.getElementById(id);
    if (!box) return;
    if (!datasets.length) {
        usPreEqChartIdle(box);
        box.hidden = !box.innerHTML; // a fixed-height empty container would leave a blank area
        return;
    }
    box.hidden = false;
    let span = minSpan;
    datasets.forEach((d) => d.data.forEach((p) => { if (p && p.y != null) span = Math.max(span, Math.abs(p.y)); }));
    const lim = Math.ceil(span / step) * step;
    window.charts.renderLineChart(modemUi.ensureCanvas(box, canvasId), datasets, {
        options: usPreEqDetailOptions(yTitle, unit, { min: -lim, max: lim }, { decimals, label }),
        rangeSelection: true,
    });
}

function drawUsPreEqFreqTab() {
    // at least ±0.5 dB after rounding, as on the ATDMA page
    drawUsPreEqSeriesChart('UsPreEqRippleContainer', 'UsPreEqRippleChart', usPreEqSeriesDatasets(usPreEqRipplePairs),
        { yTitle: 'Amplitude ripple (dB, linear fit removed)', unit: 'dB', minSpan: 0.3, step: 0.5 });
    drawUsPreEqPhase();
}

function drawUsPreEqGdTab() {
    const f3 = (v) => Number(v).toFixed(3);
    const datasets = usPreEqSeriesDatasets(usPreEqGdPairs, (ch) => ({ gdMean: ch.analysis.group_delay.mean_ns }));
    const label = (tt) => (tt.raw.y == null ? `${tt.dataset.label}: —`
        : `${tt.dataset.label}: ${f3(tt.raw.y)} ns (before centering ${f3(tt.raw.y + tt.dataset.gdMean)} ns, channel mean ${f3(tt.dataset.gdMean)} ns)`);
    // at least ±50 ns in 50 ns steps, as the ATDMA page's GD ripple chart
    drawUsPreEqSeriesChart('UsPreEqGdContainer', 'UsPreEqGdChart', datasets,
        { yTitle: 'Group delay relative to channel mean (ns)', unit: 'ns', minSpan: 50, step: 50, label });
    drawUsPreEqSeriesChart('UsPreEqGdRippleContainer', 'UsPreEqGdRippleChart', usPreEqSeriesDatasets(usPreEqGdRipplePairs),
        { yTitle: 'Group delay ripple (ns, linear fit removed)', unit: 'ns', minSpan: 50, step: 50, decimals: 3 });
}

function drawUsPreEqPhase() {
    const raw = document.getElementById('UsPreEqRawPhase');
    const box = document.getElementById('UsPreEqPhaseContainer');
    if (!box || usPreEqState.tab !== 'freq') return; // its pane is hidden: drawn when the tab is selected
    const controls = document.getElementById('UsPreEqPhaseControls');
    const available = usPreEqPhaseAvailable();
    if (controls) controls.hidden = !available;
    const processed = usPreEqSeriesAvailable(usPreEqPhasePairs(false));
    raw.disabled = !processed;
    if (!processed && available) raw.checked = true;
    const datasets = available ? usPreEqSeriesDatasets(usPreEqPhasePairs(raw.checked)) : [];
    if (!datasets.length) {
        usPreEqClear('UsPreEqPhaseContainer');
        box.hidden = true; // a fixed-height chart container would leave a blank area
        return;
    }
    box.hidden = false;
    // raw phase is wrapped to ±π; processed phase is unwrapped and can go beyond it, so it is auto-scaled
    window.charts.renderLineChart(modemUi.ensureCanvas(box, 'UsPreEqPhaseChart'), datasets, {
        options: usPreEqDetailOptions(raw.checked ? 'Raw phase (rad)' : 'Phase (rad, delay removed, unwrapped)', 'rad',
            raw.checked ? { min: -Math.PI, max: Math.PI, ticks: { stepSize: 1 } } : {}),
        rangeSelection: true,
    });
}

// A column header with its help as a button and Bootstrap tooltip: a plain title shows only on a long mouse hover,
// never on tap or keyboard focus. The caller's container releases the tooltips before it is replaced.
function usPreEqHelpHeader(text, name, help) {
    const el = (tag, cls, t) => { const e = document.createElement(tag); if (cls) e.className = cls; if (t != null) e.textContent = t; return e; };
    const th = el('th', 'fw-normal text-muted text-nowrap', text);
    th.setAttribute('scope', 'col');
    const btn = el('button', 'btn btn-link p-0 align-baseline text-muted ms-1 metric-help');
    btn.setAttribute('type', 'button');
    btn.setAttribute('data-bs-toggle', 'tooltip');
    btn.setAttribute('aria-label', `Info about ${name}`);
    btn.title = help;
    const icon = el('i', 'bi bi-info-circle');
    icon.setAttribute('aria-hidden', 'true');
    btn.appendChild(icon);
    th.appendChild(btn);
    const BS = window.bootstrap;
    if (BS && BS.Tooltip) {
        // no fade: tables are rebuilt on redraws, and disposing mid-transition throws in Bootstrap
        const tip = new BS.Tooltip(btn, { trigger: 'hover focus click', animation: false });
        btn.onkeydown = (e) => { if (e.key === 'Escape') tip.hide(); }; // a click-opened tooltip stays otherwise
    }
    return th;
}

// Impulse tab: channels with a drawable impulse, both types in frequency order (the summary's rows and keys).
function usPreEqImpRows() {
    return usPreEqState.rows.filter((r) => !r.error && r.ch.analysis.impulse.mag_db.length);
}

function drawUsPreEqImpTab() {
    const st = usPreEqState;
    const charts = window.charts;
    const rows = usPreEqImpRows();
    const row = rows.find(r => r.key === st.imp) || rows[0];
    if (row) st.imp = row.key;
    const select = document.getElementById('UsPreEqImpSelect');
    if (select) {
        select.innerHTML = '';
        rows.forEach((r) => { const o = document.createElement('option'); o.value = r.key; o.textContent = r.label; select.appendChild(o); });
        select.value = row ? row.key : '';
        select.onchange = () => { // a selector of a page that was left, or a hidden tab, changes nothing
            if (document.getElementById(select.id) !== select || st.tab !== 'imp') return;
            st.imp = select.value;
            drawUsPreEqImpTab();
        };
    }
    usPreEqClear('UsPreEqImpMetrics');
    const box = document.getElementById('UsPreEqImpContainer');
    if (!box) return;
    if (!row) {
        usPreEqChartIdle(box);
        box.hidden = !box.innerHTML;
        return;
    }
    box.hidden = false;
    const P = window.preeq;
    const s = P.impulseSeries(row.ch, row.type);
    const ofdma = row.type === 'OFDMA';
    const floor = st.echoFloor;
    const yMin = Math.min(P.impulseAxisMin(s.points), floor - 5); // the echo floor line stays inside the axis
    const style = row.style;
    // OFDMA line: a sample without a finite neighbour (e.g. the main alone) has no segment, so it gets a marker
    const has = (i) => i >= 0 && i < s.points.length && s.points[i].y != null;
    const marks = s.points.map((q, i) => (q.y != null && !has(i - 1) && !has(i + 1) ? 3 : 0));
    const dataset = charts.lineDataset({ label: row.label, points: s.points, fill: false, tension: 0, ...style,
        ...(ofdma ? { pointRadius: marks } : { type: 'bar', base: yMin, barPercentage: 0.8, categoryPercentage: 1 }) });
    // the echo tab's candidates of this channel (same rules and floor, so the same rows as its table)
    const cands = P.echoRows(row.ch, row.type, floor, st.echoGroup).rows;
    const marks2 = cands.length ? [charts.lineDataset({ label: 'Echo candidates', points: cands.map((c) => ({ x: c.delayNs, y: c.levelDb, echo: true,
        ...(c.peaks > 1 ? { fromNs: c.fromNs, toNs: c.toNs, peaks: c.peaks } : {}) })),
        type: 'line', showLine: false, fill: false, order: -1, pointStyle: 'triangle', pointRadius: 6, pointHoverRadius: 8, // drawn on top
        borderColor: 'rgb(200, 0, 0)', backgroundColor: 'rgba(200, 0, 0, 0.6)' })] : [];
    const xs = s.points.map((q) => q.x);
    const pad = ofdma ? null : { min: Math.min(...xs) - s.dt / 2, max: Math.max(...xs) + s.dt / 2 }; // room for the outer bars
    const cp = ofdma ? P.cpNs(row.ch.cp_samples) : null;
    const options = usPreEqDetailOptions('Magnitude relative to peak (dB)', 'dB', { min: yMin, max: 0 }, {
        label: (tt) => {
            const q = tt.raw;
            if (q.echo) {
                const g = q.peaks ? ` (group ${Number(q.fromNs).toFixed(1)}–${Number(q.toNs).toFixed(1)} ns, ${q.peaks} peaks)` : '';
                return `echo candidate: ${Number(q.x).toFixed(1)} ns, ${Number(q.y).toFixed(1)} dB rel. peak${g}`;
            }
            const where = ofdma ? `sample ${q.sample}${q.sample === s.main ? ' (main)' : ''}` : `tap ${q.tap}${q.tap === s.mainTap ? ' (main)' : ''}`;
            return `${where}: ${q.y == null ? '—' : Number(q.y).toFixed(2)} dB`;
        },
    });
    options.plugins.tooltip.callbacks.title = (items) => (items.length ? `${Number(items[0].raw.x).toFixed(1)} ns` : '');
    options.scales.x.title.text = ofdma ? 'Time relative to the main sample (ns; negative = wrapped samples)' : 'Time relative to the main tap (ns)';
    options.scales.x.ticks = { callback: (v) => `${v} ns` };
    options.plugins.legend = { onClick: () => {} }; // one channel: hiding its impulse would leave the markers alone
    if (pad) Object.assign(options.scales.x, pad);
    window.charts.renderLineChart(modemUi.ensureCanvas(box, 'UsPreEqImpChart'), [dataset, ...marks2], {
        options,
        plugins: [usPreEqEchoFloorPlugin(floor), ...(cp ? [usPreEqCpPlugin(cp)] : [])],
        rangeSelection: pad ? { resetTo: pad } : true, // reset returns to the first view
    });
    renderUsPreEqImpMetrics(row, s);
}

function drawUsPreEqEchoTab() {
    const st = usPreEqState;
    const P = window.preeq;
    window.preeq.bindVelocitySelect('velocitySelect', () => { if (st.tab === 'echo') drawUsPreEqEchoTab(); });
    const floor = document.getElementById('UsPreEqEchoFloor');
    if (!floor.options.length) {
        for (const db of P.ECHO_FLOORS) floor.add(new Option(db + ' dB', db));
    }
    floor.value = String(st.echoFloor);
    floor.onchange = () => { st.echoFloor = Number(floor.value); drawUsPreEqEchoTab(); };
    const grouping = document.getElementById('UsPreEqEchoGroup');
    grouping.checked = st.echoGroup;
    grouping.onchange = () => { st.echoGroup = grouping.checked; drawUsPreEqEchoTab(); };
    const group = st.echoGroup;
    usPreEqClear('UsPreEqEchoTable');
    const box = document.getElementById('UsPreEqEchoTable');
    if (!box) return;
    const add = (tag, cls, text, parent = box) => { const e = document.createElement(tag); if (cls) e.className = cls; if (text != null) e.textContent = text; parent.appendChild(e); return e; };
    add('p', 'small text-muted mb-2', 'Virtual TDR: possible reflections read from the pre-EQ coefficients; no pulse is sent. '
        + `Shown: peaks after the main tap at or above ${String(st.echoFloor).replace('-', '−')} dB relative to the impulse peak, the ${P.ECHO_TOP} strongest per channel${group ? ' (OFDMA: groups)' : ''}; `
        + `OFDMA peaks less than ${P.ECHO_MIN_SAMPLES} samples after the main sample are excluded because they may be part of the spread main response.`
        + (group ? ` Neighbouring OFDMA peaks are grouped unless the impulse falls at least ${P.ECHO_GROUP_DIP_DB} dB below the weaker one between them; a group is listed at its strongest peak.` : ''));
    const items = [];
    const cut = [];
    usPreEqImpRows().forEach((r, order) => {
        usPreEqWarning(box, r);
        const e = P.echoRows(r.ch, r.type, st.echoFloor, group);
        const label = r.label;
        if (e.hidden) cut.push(`${label}: ${e.hidden} more ${group && r.type === 'OFDMA' ? 'groups' : 'peaks'}`);
        const style = r.style;
        e.rows.forEach((x) => items.push({ ...x, order, label, type: r.type, color: style.borderColor }));
    });
    items.sort((a, b) => a.delayNs - b.delayNs || a.order - b.order);
    const fix = (v, d) => (Number.isFinite(v) ? v.toFixed(d) : '—');
    if (!items.length) {
        add('p', 'small mb-2', 'No echo candidates meet the display criteria.');
    } else {
        const wrap = add('div', 'table-responsive');
        const table = add('table', 'table table-sm table-bordered small mb-0 align-middle', null, wrap);
        const head = add('tr', null, null, add('thead', null, null, table));
        [
            ['Channel', 'Upstream channel (name · channel ID), coloured as in the charts.'],
            ['Type', 'ATDMA (equalizer taps) or OFDMA (impulse from the coefficients).'],
            ['Delay (ns)', 'Round-trip delay of the peak after the main tap.'],
            ...(group ? [['Range (ns)', `Grouped OFDMA peaks: delays of the first and the last peak in the group. Neighbouring peaks are grouped unless the impulse falls at least ${P.ECHO_GROUP_DIP_DB} dB below the weaker one between them. Delay, echo length, level and position are those of the strongest peak.`]] : []),
            ['Echo length (m)', 'Estimated cable length between the two mismatches that form the echo, assuming a round-trip reflection: delay × speed of light × velocity factor / 2. This does not locate the fault relative to the modem.'],
            ['Level (dB rel. peak)', 'Peak level relative to the strongest sample of the impulse response (not dBc).'],
            ['Position', 'ATDMA: the tap (one-based, as in the coefficient header); the delay uses the refined position between taps. OFDMA: refined offset in samples after the main sample. Half the nominal tap or sample spacing gives a sense of scale; it is not a measured accuracy.'],
        ].forEach(([name, help]) => head.appendChild(usPreEqHelpHeader(name, name, help)));
        const body = add('tbody', null, null, table);
        items.forEach((x, i) => {
            const tr = add('tr', null, null, body);
            tr.dataset.echo = String(i);
            const c = add('td', 'text-nowrap', null, tr);
            const sw = add('span', 'd-inline-block me-1 align-middle', null, c); // decorative: the label names the channel
            sw.setAttribute('aria-hidden', 'true');
            Object.assign(sw.style, { width: '0.8em', height: '0.8em', background: x.color });
            add('span', null, x.label, c);
            add('td', null, x.type, tr);
            add('td', null, fix(x.delayNs, 1), tr);
            if (group) add('td', 'text-nowrap', x.peaks > 1 ? `${fix(x.fromNs, 1)}–${fix(x.toNs, 1)} (${x.peaks} peaks)` : '—', tr);
            add('td', null, fix(window.preeq.echoDistanceM(x.delayNs), 2), tr);
            add('td', null, fix(x.levelDb, 1), tr);
            add('td', 'text-nowrap', x.tap != null ? `tap ${x.tap}` : `+${fix(x.position, 2)} samples`, tr);
        });
    }
    const notes = [];
    if (cut.length) notes.push(`Only the ${P.ECHO_TOP} strongest per channel are listed (${cut.join('; ')}).`);
    if (items.some((x) => x.peaks > 1)) notes.push('Grouped peaks span a range of delays and may represent distributed energy or multiple reflections.');
    if (st.atdmaPending) notes.push('ATDMA pre-EQ is still loading.');
    if (st.ofdmaPending) notes.push('OFDMA pre-EQ is still loading.');
    notes.push('Near-main OFDMA peaks can be a spread main response (dispersion) rather than a reflection.');
    notes.forEach((t) => add('p', 'small text-muted mt-2 mb-0', t));
}

// The echo floor as a thin solid line with its value, clipped to the chart area; skipped when outside (zoomed).
function usPreEqEchoFloorPlugin(floorDb) {
    return {
        id: 'usPreEqEchoFloor',
        floorDb,
        afterDatasetsDraw(chart) {
            const { ctx, chartArea: a, scales: { y } } = chart;
            if (!a || !y) return;
            const py = y.getPixelForValue(floorDb);
            if (!(py >= a.top && py <= a.bottom)) return;
            ctx.save();
            ctx.beginPath();
            ctx.rect(a.left, a.top, a.right - a.left, a.bottom - a.top);
            ctx.clip();
            ctx.strokeStyle = 'rgba(200, 0, 0, 0.7)';
            ctx.fillStyle = 'rgba(200, 0, 0, 0.9)';
            ctx.lineWidth = 1;
            ctx.beginPath(); ctx.moveTo(a.left, py); ctx.lineTo(a.right, py); ctx.stroke();
            ctx.fillText(`echo floor ${String(floorDb).replace('-', '−')} dB`, a.left + 4, py - 4);
            ctx.restore();
        },
    };
}

// ±CP as duration guides (not a guard-interval or echo threshold), clipped to the chart area.
function usPreEqCpPlugin(cpNs) {
    return {
        id: 'usPreEqCp',
        cpNs,
        afterDatasetsDraw(chart) {
            const { ctx, chartArea: a, scales: { x } } = chart;
            if (!a || !x) return;
            ctx.save();
            ctx.beginPath();
            ctx.rect(a.left, a.top, a.right - a.left, a.bottom - a.top);
            ctx.clip();
            ctx.strokeStyle = 'rgba(0, 128, 0, 0.8)';
            ctx.fillStyle = 'rgba(0, 128, 0, 0.9)';
            ctx.lineWidth = 1;
            [-cpNs, cpNs].forEach((v) => {
                const px = x.getPixelForValue(v);
                if (px < a.left || px > a.right) return;
                ctx.beginPath(); ctx.moveTo(px, a.top); ctx.lineTo(px, a.bottom); ctx.stroke();
                ctx.fillText(v < 0 ? '−CP' : 'CP', px + 3, a.top + 12);
            });
            ctx.restore();
        },
    };
}

// Metrics of the selected channel: definitions as header help, no grading.
function renderUsPreEqImpMetrics(row, s) {
    const box = document.getElementById('UsPreEqImpMetrics');
    if (!box) return;
    const P = window.preeq;
    const ch = row.ch;
    const e = ch.analysis.energy || {};
    const f2 = (v) => P.fmt2(v);
    const lin = (v) => (typeof v === 'number' && Number.isFinite(v) ? v.toPrecision(4) : '—');
    const cols = [
        ['MTR (dB)', 'Main tap ratio: 10·log10(main tap energy / energy of all other taps).' + (row.type === 'OFDMA'
            ? ' On wide OFDMA channels a low or negative MTR can result from energy spread across several samples near the main peak; inspect the impulse response before reading it as reflections.' : ''), f2(e.mtr_db)],
        ['NMTER (dB)', 'Non-main tap to total energy ratio: 10·log10(energy of all other taps / total energy).', f2(e.nmter_db)],
    ];
    if (row.type === 'ATDMA') {
        const t = ch.tap_metrics || {};
        cols.push(
            ['MTC (dB)', 'Main tap compression: 10·log10(total energy / main tap energy).', f2(t.mtc_db)],
            ['Pre-MTTER (dB)', 'Pre-main tap to total energy ratio: 10·log10(energy of the taps before the main tap / total energy).', f2(t.pre_mtter_db)],
            ['Post-MTTER (dB)', 'Post-main tap to total energy ratio: 10·log10(energy of the taps after the main tap / total energy).', f2(t.post_mtter_db)],
            ['PPESR (dB)', 'Pre-post energy symmetry ratio: 10·log10(pre-main energy / post-main energy).', f2(t.ppesr_db)],
            ['PPTSR (dB)', 'Pre-post tap symmetry ratio: as PPESR, with only the two taps next to the main tap.', f2(t.pptsr_db)],
            ['MRL (dBc)', 'Micro-reflection level from the tap response.', f2(row.mrl)],
            ['Tx total (dBmV)', 'Transmit power of the whole channel as reported by the modem (not per 1.6 MHz).', f2(ch.tx_power_dBmV)],
            ['Main tap', 'Position of the main tap (one-based, as in the DOCSIS coefficient header) and the number of taps.', `${s.mainTap} of ${s.points.length}`],
            ['Tap spacing', 'Time between taps: one symbol interval (1 / symbol rate).', `${s.dt.toFixed(3)} ns`],
        );
    } else {
        const cp = P.cpNs(ch.cp_samples);
        cols.push(
            ['MTE', 'Main tap energy: energy of sample 0 of the impulse response (linear). MTR and NMTER count all other samples, including the wrapped ones shown at negative time.', lin(ch.mte)],
            ['TTE', 'Total tap energy: energy of the whole impulse response (linear).', lin(ch.tte)],
            ['CP', 'Cyclic prefix length of the channel, in samples at 102.4 MS/s and in ns; drawn as ±CP duration guides.', cp == null ? '—' : `${ch.cp_samples} samples (${Math.round(cp * 1000) / 1000} ns)`],
            ['Sample spacing', 'Time between impulse samples: 1 / (number of coefficients × subcarrier spacing).', `${s.dt.toFixed(3)} ns`],
        );
    }
    const table = document.createElement('table');
    table.className = 'table table-sm table-bordered small mb-0 align-middle';
    const head = document.createElement('tr');
    const vals = document.createElement('tr');
    cols.forEach(([name, help, v]) => {
        head.appendChild(usPreEqHelpHeader(name, name, help));
        const td = document.createElement('td');
        td.textContent = v;
        vals.appendChild(td);
    });
    const thead = document.createElement('thead');
    thead.appendChild(head);
    const tbody = document.createElement('tbody');
    tbody.appendChild(vals);
    table.appendChild(thead);
    table.appendChild(tbody);
    box.appendChild(table);
    usPreEqWarning(box, row);
}

function usPreEqIqAvailable() {
    return usPreEqState.rows.some(r => r.ch.fd_i?.length);
}

function drawUsPreEqIqTab() {
    const st = usPreEqState;
    const P = window.preeq;
    const charts = window.charts;
    const f3 = (v) => Number(v).toFixed(3);
    // scatter: own loop, the points keep their subcarrier frequency for the tooltip
    const all = [];
    const scatter = [];
    const seriesByChannel = new Map();
    for (const { ch, label, style } of st.rows) {
        const series = P.iqSeries(ch);
        if (!series) continue;
        seriesByChannel.set(ch, series);
        all.push(...series.points);
        scatter.push(charts.lineDataset({ label, points: series.points, ...style,
            showLine: false, fill: false, parsing: true, pointRadius: 1.5, pointHoverRadius: 4, pointHitRadius: 4 }));
    }
    const box = document.getElementById('UsPreEqIqScatterContainer');
    if (box) {
        if (!scatter.length) {
            usPreEqChartIdle(box);
            box.hidden = !box.innerHTML;
        } else {
            box.hidden = false;
            const lim = P.iqAxisLimit(all);
            // fixed one-decimal ticks: label widths, and with them the chart area, hardly change with the range
            const axis = (text) => ({ type: 'linear', min: -lim, max: lim, title: { display: true, text }, ticks: { callback: (v) => Number(v).toFixed(1) } });
            window.charts.renderLineChart(modemUi.ensureCanvas(box, 'UsPreEqIqScatterChart'), scatter, {
                options: {
                    maintainAspectRatio: true,
                    aspectRatio: 1,
                    interaction: { mode: 'nearest', intersect: true, axis: 'xy' },
                    plugins: {
                        tooltip: {
                            mode: 'nearest', intersect: true, axis: 'xy',
                            callbacks: {
                                title: () => '',
                                label: (tt) => {
                                    const q = tt.raw;
                                    const deg = (Math.atan2(q.y, q.x) * 180) / Math.PI;
                                    return `${tt.dataset.label}: I ${f3(q.x)}, Q ${f3(q.y)} (|H| ${f3(Math.hypot(q.x, q.y))}, ${deg.toFixed(1)}°)`
                                        + (q.mhz != null ? ` at ${f3(q.mhz)} MHz` : '');
                                },
                            },
                        },
                    },
                    scales: { x: axis('I (in-phase)'), y: axis('Q (quadrature)') },
                },
                plugins: [usPreEqUnitCirclePlugin(), usPreEqSquarePlugin(lim)],
            });
        }
    }
    const series = (part) => usPreEqSeriesDatasets((ch) => { const s = seriesByChannel.get(ch); return s && s.freq ? P.ripplePairs(s.freq, s[part]) : null; });
    const label = (tt) => `${tt.dataset.label}: ${tt.raw.y == null ? '—' : f3(tt.raw.y)}`;
    drawUsPreEqSeriesChart('UsPreEqIqIContainer', 'UsPreEqIqIChart', series('i'), { yTitle: 'I (in-phase)', unit: '', minSpan: 0.2, step: 0.1, decimals: 3, label });
    drawUsPreEqSeriesChart('UsPreEqIqQContainer', 'UsPreEqIqQChart', series('q'), { yTitle: 'Q (quadrature)', unit: '', minSpan: 0.2, step: 0.1, decimals: 3, label });
}

// The unit circle (|H| = 1) through both scales, so it stays a circle in data units whatever the pixel aspect;
// thin solid grey, behind the points, clipped to the chart area.
function usPreEqUnitCirclePlugin() {
    return {
        id: 'usPreEqUnitCircle',
        beforeDatasetsDraw(chart) {
            const { ctx, chartArea: a, scales: { x, y } } = chart;
            if (!a || !x || !y) return;
            const cx = x.getPixelForValue(0), cy = y.getPixelForValue(0);
            ctx.save();
            ctx.beginPath();
            ctx.rect(a.left, a.top, a.right - a.left, a.bottom - a.top);
            ctx.clip();
            ctx.strokeStyle = 'rgba(128, 128, 128, 0.8)';
            ctx.lineWidth = 1;
            ctx.beginPath();
            ctx.ellipse(cx, cy, Math.abs(x.getPixelForValue(1) - cx), Math.abs(y.getPixelForValue(1) - cy), 0, 0, 2 * Math.PI);
            ctx.stroke();
            ctx.restore();
        },
    };
}

// Equal pixels per unit on both axes: after layout the longer side of the chart area gets the wider range
// (±limit on the shorter one), then one more layout. Tick labels can change the area with the range, so the
// correction is bounded (at most two passes per outside update, 1 % tolerance) instead of chasing it.
function usPreEqSquarePlugin(limit) {
    let passes = 0;
    let ours = false;
    return {
        id: 'usPreEqSquare',
        beforeUpdate() { if (!ours) passes = 0; },
        afterLayout(chart) {
            const a = chart.chartArea;
            const sc = chart.options && chart.options.scales;
            if (!a || !sc || !sc.x || !sc.y) return;
            const w = a.right - a.left, h = a.bottom - a.top;
            if (!(w > 0 && h > 0)) return;
            const r = (v) => Math.round(v * 1e9) / 1e9;
            const xr = r(w >= h ? (limit * w) / h : limit), yr = r(h > w ? (limit * h) / w : limit);
            const near = (a2, b) => Math.abs(a2 - b) <= 0.01 * b;
            if ((near(sc.x.max, xr) && near(sc.y.max, yr)) || passes >= 2) return;
            passes++;
            Object.assign(sc.x, { min: -xr, max: xr });
            Object.assign(sc.y, { min: -yr, max: yr });
            ours = true;
            try { chart.update('none'); } finally { ours = false; }
        },
    };
}
