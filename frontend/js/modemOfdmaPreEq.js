// modemOfdmaPreEq.js
// Displays OFDMA upstream pre-equalization charts: amplitude/phase, impulse magnitude, impulse I/Q, and group delay.

function fetchModemOfdmaPreEq(modemId) {
    const ampPhaseContainer = "OfdmaPreEqChartContainer";
    const impulseContainer = "OfdmaImpulseChartContainer";
    const gdContainer = "OfdmaGroupDelayChartContainer";
    const metricsContainer = document.getElementById('OfdmaMetrics');

    modemUi.loadStatus(modemId, { tableId: "OfdmaPreEqStatusTable" })
        .then(() => {
            modemUi.showSpinner(ampPhaseContainer);
            modemUi.showSpinner(impulseContainer);
            modemUi.showSpinner(gdContainer);
            if (metricsContainer) metricsContainer.innerHTML = '';

            return api.getOfdmaPreEq(modemId)
                .then((ofdmaPreEqData) => {
                    modemUi.ensureCanvas(ampPhaseContainer, "OfdmaPreEqChart");
                    createAmpPhaseChart(ofdmaPreEqData);
                    const rawSwitch = document.getElementById('OfdmaRawPhase');
                    if (rawSwitch) {
                        document.getElementById('OfdmaRawPhaseSwitch').classList.remove('d-none');
                        rawSwitch.onchange = () => {
                            modemUi.ensureCanvas(ampPhaseContainer, "OfdmaPreEqChart");
                            createAmpPhaseChart(ofdmaPreEqData);
                        };
                    }
                    // Right side ICFR
                    modemUi.ensureCanvas('OfdmaIcfrChartContainer', 'OfdmaIcfrChart');
                    createIcfrChart(ofdmaPreEqData);
                    // Metrics below
                    renderMetrics(ofdmaPreEqData);
                    // Tabs
                    const tabsWrapper = document.getElementById('OfdmaTabsWrapper');
                    if (tabsWrapper) tabsWrapper.classList.remove('d-none');
                    // General tab
                    modemUi.ensureCanvas('OfdmaGroupDelayChartContainer', 'OfdmaGroupDelayChart');
                    createGroupDelayChart(ofdmaPreEqData);
                    modemUi.ensureCanvas('OfdmaImpulseChartContainer', 'OfdmaImpulseChart');
                    createImpulseChart(ofdmaPreEqData);
                    modemUi.ensureCanvas('OfdmaImpulseBarsChartContainer', 'OfdmaImpulseBarsChart');
                    createImpulseBarsChart(ofdmaPreEqData);
                    // I-Q tab
                    modemUi.ensureCanvas('OfdmaIQScatterChartContainer', 'OfdmaIQScatterChart');
                    createIqScatterChart(ofdmaPreEqData);
                    modemUi.ensureCanvas('OfdmaIQFreqChartContainer', 'OfdmaIQFreqChart');
                    createIqFreqChart(ofdmaPreEqData);
                })
                .catch((error) => {
                    if (window.api && window.api.isAbort && window.api.isAbort(error)) return;
                    console.error('Error fetching OFDMA PreEq data:', error);
                    modemUi.renderError(ampPhaseContainer, 'Error fetching OFDMA PreEq data. Please try again.', error);
                    modemUi.renderError(impulseContainer, '');
                    modemUi.renderError(gdContainer, '');
                });
        })
        .catch((error) => { if (!(window.api && window.api.isAbort && window.api.isAbort(error))) console.error('Error fetching modem status:', error); });
}

// Amplitude (dBmV) and de-rotated Phase (rad) vs Frequency (MHz)
function createAmpPhaseChart(data, mode = document.getElementById('OfdmaRawPhase')?.checked ? 'raw' : 'processed') {
    const canvas = document.getElementById("OfdmaPreEqChart");
    if (!canvas || !window.charts) return;
    const datasets = [];
    const allMeasurements = [];

    (data.OfdmaPreEqData || []).forEach((channel, index) => {
        const m = channel && channel.measurements;
        if (!m || !m.length) return;
        allMeasurements.push(m);
        const chName = `ofdma${index}`;
        const ampPts = window.charts.mapPoints(m, { x: 'f', y: 'a' });
        const phaseKey = (mode === 'raw') ? 'p_raw' : 'p';
        const phPts = window.charts.mapPoints(m, { x: 'f', y: phaseKey });
        datasets.push(window.charts.lineDataset({ label: `Amplitude (dBmV) - ${chName}`, points: ampPts, borderColor: 'rgba(75,192,192,1)', backgroundColor: 'rgba(75,192,192,0.1)', fill: false, yAxisID: 'yAmplitude' }));
        const phaseLabel = (mode === 'raw') ? `Phase raw (rad) - ${chName}` : `Phase (rad) - ${chName}`;
        datasets.push(window.charts.lineDataset({ label: phaseLabel, points: phPts, borderColor: 'rgba(255,99,132,1)', backgroundColor: 'rgba(255,99,132,0.1)', fill: false, yAxisID: 'yPhase' }));
    });

    const bounds = window.charts.findBounds(datasets);

    window.charts.renderLineChart(canvas, datasets, {
        options: {
            plugins: { tooltip: { callbacks: { label: (tt) => `${tt.dataset.label}: ${Number(tt.raw.y).toFixed(2)}` } } },
            scales: {
                x: { title: { display: true, text: 'Frequency (MHz)' }, type: 'linear', ticks: { callback: v => `${v} MHz`, count: 10, precision: 0 } },
                yAmplitude: { position: 'left', title: { display: true, text: 'Amplitude (dBmV)' } },
                yPhase: { position: 'right', title: { display: true, text: 'Phase (radians)' }, min: -Math.PI, max: Math.PI, ticks: { stepSize: 1 } },
            }
        },
        rangeSelection: bounds.x ? { resetTo: bounds.x } : true
    });
}

// Impulse response (normalized dB) vs time (µs). Adds CP marker if available.
function createImpulseChart(data) {
    const canvas = document.getElementById("OfdmaImpulseChart");
    if (!canvas || !window.charts) return;

    const datasets = [];
    let globalMin = 0;
    (data.OfdmaPreEqData || []).forEach((channel, index) => {
        const arr = (channel && channel.impulse_abs_db) || [];
        const dtNs = channel && typeof channel.dt_ns === 'number' ? channel.dt_ns : 0;
        if (!arr.length || !dtNs) return;
        const chName = `ofdma${index}`;
        const pts = arr.map((y, i) => ({ x: (i * dtNs) / 1000.0, y })); // µs
        const min = Math.min(...arr);
        if (min < globalMin) globalMin = min;
        datasets.push(window.charts.lineDataset({ label: `Impulse (dB) - ${chName}`, points: pts, borderColor: 'rgba(54,162,235,1)', backgroundColor: 'rgba(54,162,235,0.1)', fill: false }));

        // CP vertical guideline (convert samples @102.4Msps to µs)
        if (channel.cp_samples && channel.cp_samples > 0) {
            const cpUs = (channel.cp_samples / 102400000) * 1e6;
            datasets.push(window.charts.lineDataset({
                label: `CP (µs) - ${chName}`,
                points: [{ x: cpUs, y: globalMin - 5 }, { x: cpUs, y: 1 }],
                borderColor: 'rgba(0,200,0,0.8)',
                backgroundColor: 'rgba(0,200,0,0.0)',
                fill: false,
                borderWidth: 1,
                tension: 0,
                pointRadius: 0,
                spanGaps: true,
                yAxisID: 'y',
            }));
        }
    });

    // Autoscale: min to globalMin (rounded), max to 0, about 10 ticks
    const minY = Math.floor(globalMin / 5) * 5; // nice bound
    const step = Math.abs(minY) / 10 || 5;

    window.charts.renderLineChart(canvas, datasets, {
        options: {
            plugins: { title: { display: true, text: 'Impulse Response (normalized dB)', font: { size: 16 } } },
            scales: {
                x: { title: { display: true, text: 'Time (µs)' }, type: 'linear', ticks: { callback: v => `${Number(v).toFixed(2)} µs` } },
                y: { title: { display: true, text: 'Magnitude (dB)' }, min: minY, max: 0, ticks: { stepSize: step } },
            }
        }
    });
    const impContainer = document.getElementById('OfdmaImpulseChartContainer');
    if (impContainer) impContainer.title = 'Time-domain impulse response via IFFT after delay removal and DC de-rotation. Autoscaled line plot with ~10 dB steps; CP guideline marks guard interval length.';
}

// S11-like panel (ICFR): amplitude ripple around mean, fixed y-scale and warning bands similar to ATDMA InChannel
function createIcfrChart(data) {
    const canvas = document.getElementById('OfdmaIcfrChart');
    if (!canvas || !window.charts) return;
    const datasets = [];
    let overallMin = -3, overallMax = 3;

    (data.OfdmaPreEqData || []).forEach((channel, index) => {
        const m = channel && channel.measurements;
        if (!m || !m.length) return;
        const chName = `ofdma${index}`;
        // Compute mean amplitude in dBmV and subtract to get ripple
        const amps = m.map(p => Number(p.a) || 0);
        const mean = amps.reduce((a,b)=>a+b,0)/amps.length;
        const ripple = amps.map(v => v - mean);
        const points = m.map((p, i) => ({ x: p.f, y: ripple[i] }));
        const localMin = Math.min(...ripple), localMax = Math.max(...ripple);
        overallMin = Math.min(overallMin, localMin);
        overallMax = Math.max(overallMax, localMax);
        datasets.push(window.charts.lineDataset({ label: `ICFR - ${chName}` , points, borderColor: 'rgba(255,99,132,1)', backgroundColor: 'rgba(255,99,132,0.1)', fill: false }));
    });

    // Clamp to [-3, 3] like ATDMA ICFR view
    if (overallMin > -3) overallMin = -3;
    if (overallMax < 3) overallMax = 3;

    window.charts.renderLineChart(canvas, datasets, {
        options: {
            plugins: {
                title: { display: true, text: 'ICFR', font: { size: 16 } },
                tooltip: { callbacks: { label: (tt) => `${tt.dataset.label}: ${Number(tt.raw.y).toFixed(2)} dB` } }
            },
            scales: {
                x: { title: { display: true, text: 'Frequency (MHz)' }, type: 'linear', ticks: { callback: v => `${v} MHz` } },
                y: { title: { display: true, text: 'Amplitude (dB)' }, min: overallMin, max: overallMax, ticks: { stepSize: 1 } }
            }
        },
        plugins: [{
            id: 'ofdmaIcfrBands',
            beforeDraw: (chart) => {
                const yScale = chart.scales.y;
                const ctx = chart.ctx;
                const area = chart.chartArea;
                if (!yScale || !area) return;
                ctx.save();
                const red = 'rgba(255,0,0,0.15)';
                const yellow = 'rgba(255,255,0,0.15)';
                const y3 = yScale.getPixelForValue(3), y2 = yScale.getPixelForValue(2), y1 = yScale.getPixelForValue(1);
                const ym1 = yScale.getPixelForValue(-1), ym2 = yScale.getPixelForValue(-2), ym3 = yScale.getPixelForValue(-3);
                // Red zones
                ctx.fillStyle = red;
                ctx.fillRect(area.left, area.top, area.right-area.left, y2-area.top);
                ctx.fillRect(area.left, ym2, area.right-area.left, area.bottom-ym2);
                // Yellow zones
                ctx.fillStyle = yellow;
                ctx.fillRect(area.left, y2, area.right-area.left, y1-y2);
                ctx.fillRect(area.left, ym1, area.right-area.left, ym2-ym1);
                // Lines
                ctx.strokeStyle = yellow; ctx.lineWidth = 1.2; ctx.beginPath(); ctx.moveTo(area.left, y1); ctx.lineTo(area.right, y1); ctx.stroke();
                ctx.beginPath(); ctx.moveTo(area.left, ym1); ctx.lineTo(area.right, ym1); ctx.stroke();
                ctx.strokeStyle = red; ctx.beginPath(); ctx.moveTo(area.left, y2); ctx.lineTo(area.right, y2); ctx.stroke();
                ctx.beginPath(); ctx.moveTo(area.left, ym2); ctx.lineTo(area.right, ym2); ctx.stroke();
                ctx.restore();
            }
        }],
        rangeSelection: true
    });
    // Hover help on container
    const icfrContainer = document.getElementById('OfdmaIcfrChartContainer');
    if (icfrContainer) icfrContainer.title = 'In-Channel Frequency Response: amplitude ripple relative to the mean across subcarriers (dB). Indicates passband flatness;';
}

// Group delay (µs) vs frequency (MHz)
function createGroupDelayChart(data) {
    const canvas = document.getElementById("OfdmaGroupDelayChart");
    if (!canvas || !window.charts) return;
    const datasets = [];

    (data.OfdmaPreEqData || []).forEach((channel, index) => {
        const gd = (channel && channel.group_delay_us) || [];
        const meas = channel && channel.measurements;
        if (!gd.length || !meas || !meas.length) return;
        const n = Math.min(gd.length, meas.length);
        const pts = [];
        for (let i = 0; i < n; i++) pts.push({ x: meas[i].f, y: gd[i] });
        datasets.push(window.charts.lineDataset({ label: `GD (µs) - ofdma${index}`, points: pts, borderColor: 'rgba(255,159,64,1)', backgroundColor: 'rgba(255,159,64,0.1)', fill: false }));
    });

    const bounds = window.charts.findBounds(datasets);

    window.charts.renderLineChart(canvas, datasets, {
        options: {
            plugins: { title: { display: true, text: 'Group Delay (−dφ/df)', font: { size: 16 } } },
            scales: {
                x: { title: { display: true, text: 'Frequency (MHz)' }, type: 'linear', ticks: { callback: v => `${v} MHz` } },
                y: { title: { display: true, text: 'Group Delay (µs)' } },
            }
        },
        rangeSelection: bounds.x ? { resetTo: bounds.x } : true
    });
}

function renderMetrics(data) {
    const container = document.getElementById('OfdmaMetrics');
    if (!container) return;
    const rows = (data.OfdmaPreEqData || []).map((ch, idx) => ([
        `Channel ${idx}`,
        `MTR: ${fmt(ch.mtr_db)} dB`,
        `NMTER: ${fmt(ch.nmter_db)} dB`,
        `dt: ${fmt(ch.dt_ns)} ns`,
        ch.cp_samples ? `CP: ${(ch.cp_samples/102.4).toFixed(2)} ns` : 'CP: n/a',
    ]));
    const tbl = document.createElement('table');
    tbl.className = 'table table-bordered table-sm';
    const tbody = tbl.createTBody();
    rows.forEach((cells) => {
        const tr = document.createElement('tr');
        cells.forEach((cell) => { const td = document.createElement('td'); td.textContent = cell; tr.appendChild(td); });
        tbody.appendChild(tr);
    });
    container.innerHTML = '';
    container.appendChild(tbl);
}

// Impulse I and Q versus time (µs)
function createImpulseIQChart(data) {
    const canvas = document.getElementById('OfdmaImpulseIQChart');
    if (!canvas || !window.charts) return;
    const datasets = [];

    (data.OfdmaPreEqData || []).forEach((ch, idx) => {
        const impI = (ch && ch.impulse_i) || [];
        const impQ = (ch && ch.impulse_q) || [];
        const dtNs = ch && typeof ch.dt_ns === 'number' ? ch.dt_ns : 0;
        if (!impI.length || !impQ.length || !dtNs) return;
        const ptsI = impI.map((y, i) => ({ x: (i * dtNs) / 1000.0, y }));
        const ptsQ = impQ.map((y, i) => ({ x: (i * dtNs) / 1000.0, y }));
        datasets.push(window.charts.lineDataset({ label: `I - ofdma${idx}`, points: ptsI, borderColor: 'rgba(0,150,136,1)', backgroundColor: 'rgba(0,150,136,0.1)', fill: false }));
        datasets.push(window.charts.lineDataset({ label: `Q - ofdma${idx}`, points: ptsQ, borderColor: 'rgba(233,30,99,1)', backgroundColor: 'rgba(233,30,99,0.1)', fill: false }));
    });

    window.charts.renderLineChart(canvas, datasets, {
        options: {
            plugins: { title: { display: true, text: 'Impulse I/Q (time domain)', font: { size: 16 } } },
            scales: { x: { title: { display: true, text: 'Time (µs)' }, type: 'linear' }, y: { title: { display: true, text: 'Amplitude (linear)' } } }
        }
    });
}

// Figure-like Impulse Bars (log scale) vs impairment distance (meters)
function createImpulseBarsChart(data) {
    const canvas = document.getElementById('OfdmaImpulseBarsChart');
    if (!canvas || !window.Chart) return;

    const channels = Array.isArray(data.OfdmaPreEqData) ? data.OfdmaPreEqData : [];
    const nvp = 0.85; // per article example for Series 6 (gives ~1.245 m/tap)
    const c = 299792458.0; // m/s
    const palette = [
        'rgba(54,162,235,0.65)',
        'rgba(255,99,132,0.65)',
        'rgba(75,192,192,0.65)',
        'rgba(255,159,64,0.65)',
        'rgba(153,102,255,0.65)',
        'rgba(201,203,207,0.65)'
    ];

    const prepared = [];
    let globalMin = Infinity;
    let globalMax = -Infinity;

    channels.forEach((channel, index) => {
        if (!channel || !Array.isArray(channel.impulse_abs_db) || !channel.impulse_abs_db.length || typeof channel.dt_ns !== 'number') {
            return;
        }

        const dt = channel.dt_ns * 1e-9;
        if (dt <= 0) return;

        const arr = channel.impulse_abs_db.map((val) => Number(val));
        let maxTap = arr.length - 1;
        if (channel.cp_samples && channel.cp_samples > 0) {
            const cpSeconds = channel.cp_samples / 102400000.0;
            const cpTaps = Math.floor(cpSeconds / dt);
            if (cpTaps > 1) maxTap = Math.min(maxTap, cpTaps);
        }

        let localMin = Infinity;
        let localMax = -Infinity;
        const bars = [];
        for (let i = 1; i <= maxTap; i++) {
            const sampleDb = arr[i];
            if (!Number.isFinite(sampleDb)) continue;
            if (sampleDb < localMin) localMin = sampleDb;
            if (sampleDb > localMax) localMax = sampleDb;
            const distanceMeters = (c * nvp * i * dt) / 2.0;
            bars.push({ distance: distanceMeters, db: sampleDb });
        }

        if (!bars.length) return;
        if (!Number.isFinite(localMin)) localMin = 0;
        if (!Number.isFinite(localMax)) localMax = 0;

        globalMin = Math.min(globalMin, localMin, 0);
        globalMax = Math.max(globalMax, localMax, 0);

        // Determine most prominent echo for annotation information
        let peakIdx = 0;
        let peakDb = bars[0].db;
        for (let i = 1; i < bars.length; i++) {
            if (bars[i].db > peakDb) { peakDb = bars[i].db; peakIdx = i; }
        }
        const FsMHz = 102.4; // Msamples/s
        const taps = peakIdx + 1;
        const metersPerTapAtFs = (c * nvp) / (FsMHz * 1e6) / 2.0; // ≈ 1.245 m per tap
        let spacingMHz = 0;
        if (channel.spacing) spacingMHz = Number(channel.spacing) / 1000.0;
        if (!spacingMHz && channel.measurements && channel.measurements.length > 1) {
            const f0 = Number(channel.measurements[0].f);
            const f1 = Number(channel.measurements[1].f);
            if (Number.isFinite(f0) && Number.isFinite(f1)) spacingMHz = Math.abs(f1 - f0);
        }
        const N = channel.length_of_equ ? Number(channel.length_of_equ) : arr.length;
        const bwMHz = spacingMHz * N;
        const fsOverBw = bwMHz > 0 ? (FsMHz / bwMHz) : (1.0 / (N * dt * 1e-6));

        prepared.push({
            index,
            label: `ofdma${index}`,
            bars,
            peakMeters: bars[peakIdx] ? bars[peakIdx].distance : 0,
            peakDb,
            taps,
            metersPerTapAtFs,
            fsOverBw,
        });
    });

    if (!prepared.length) return;

    if (!Number.isFinite(globalMin)) globalMin = -60;
    if (!Number.isFinite(globalMax)) globalMax = 0;

    const minTick = Math.floor(globalMin / 10) * 10;
    let maxTick = Math.max(0, Math.ceil(globalMax / 10) * 10);
    if (maxTick <= minTick) maxTick = minTick + 10;
    const axisRange = maxTick - minTick;

    const datasets = prepared.map((entry, idx) => ({
        label: `Impulse (dB) - ${entry.label}`,
        data: entry.bars.map((point) => ({ x: point.distance, y: point.db - minTick, actual: point.db })),
        backgroundColor: palette[idx % palette.length],
        borderWidth: 0,
        borderSkipped: false,
        barThickness: 2,
    }));

    // Pick the strongest echo across all channels for the annotation call-out
    let strongest = prepared[0];
    for (let i = 1; i < prepared.length; i++) {
        if (prepared[i].peakDb > strongest.peakDb) strongest = prepared[i];
    }
    const annotationText = `${strongest.metersPerTapAtFs.toFixed(3)} m × ${strongest.taps} taps × ${(strongest.fsOverBw).toFixed(2)} = ${strongest.peakMeters.toFixed(2)} m`;
    const annotationY = Math.max(0, Math.min(strongest.peakDb - minTick, axisRange > 5 ? axisRange - 5 : axisRange * 0.5));

    const ctx = canvas.getContext('2d');
    new window.Chart(ctx, {
        type: 'bar',
        data: { datasets },
        options: {
            parsing: false,
            responsive: true,
            maintainAspectRatio: false,
            plugins: {
                title: { display: true, text: 'Impulse response (log scale)', font: { size: 16 } },
                tooltip: { callbacks: { label: (tt) => `${tt.raw.x.toFixed(2)} m, ${tt.raw.actual.toFixed(1)} dB` } },
                annotation: {
                    annotations: {
                        strongestEcho: {
                            type: 'label',
                            xValue: strongest.peakMeters,
                            yValue: annotationY,
                            backgroundColor: 'rgba(0,0,0,0.75)',
                            color: '#fff',
                            padding: 8,
                            content: [annotationText],
                        }
                    }
                }
            },
            scales: {
                x: { type: 'linear', title: { display: true, text: 'Impairment distance (m)' } },
                y: {
                    title: { display: true, text: 'Amplitude (dB)' },
                    min: 0,
                    max: axisRange,
                    ticks: {
                        stepSize: 10,
                        callback: (value) => {
                            const numeric = Number(value);
                            if (!Number.isFinite(numeric)) return `${value} dB`;
                            return `${(numeric + minTick).toFixed(0)} dB`;
                        },
                    }
                }
            }
        }
    });

    const container = document.getElementById('OfdmaImpulseBarsChartContainer');
    if (container) container.title = 'Impulse response in dB vs impairment distance (meters). Each channel is colour-coded; distance computed using v = NVP·c and a round-trip divide-by-two.';
}

// I vs Q scatter (FD, after delay removal & DC de-rotation)
function createIqScatterChart(data) {
    const canvas = document.getElementById('OfdmaIQScatterChart');
    if (!canvas || !window.charts) return;
    // Try to keep the plot square visually
    try { const parent = canvas.parentElement; if (parent && parent.clientWidth) { canvas.style.height = `${parent.clientWidth}px`; } } catch(e){}

    const datasets = [];
    let maxAbs = 0;
    (data.OfdmaPreEqData || []).forEach((ch, idx) => {
        const I = (ch && ch.fd_i) || [];
        const Q = (ch && ch.fd_q) || [];
        if (!I.length || I.length !== Q.length) return;
        const pts = I.map((re, i) => { const qi = Q[i]; const a = Math.max(Math.abs(re), Math.abs(qi)); if (a > maxAbs) maxAbs = a; return { x: re, y: qi }; });
        const ds = window.charts.lineDataset({ label: `I vs Q - ofdma${idx}`, points: pts, borderColor: 'rgba(99,132,255,1)', backgroundColor: 'rgba(99,132,255,0.2)', fill: false, pointRadius: 0.1 });
        ds.showLine = false; // scatter look
        datasets.push(ds);
    });
    const lim = (maxAbs <= 1.05) ? 1 : 2;
    window.charts.renderLineChart(canvas, datasets, {
        options: {
            maintainAspectRatio: true,
            aspectRatio: 1, // Force square chart
            plugins: { title: { display: true, text: 'I vs Q (FD scatter)', font: { size: 16 } } },
            scales: { x: { title: { display: true, text: 'I volts' }, type: 'linear', min: -lim, max: lim }, y: { title: { display: true, text: 'Q volts' }, min: -lim, max: lim } }
        }
    });
    const iqScatter = document.getElementById('OfdmaIQScatterChartContainer');
    if (iqScatter) iqScatter.title = 'Frequency-domain complex coefficients after linear delay removal and DC re-rotation, displayed as I vs Q (volts).';
}

// I and Q vs Frequency (MHz)
function createIqFreqChart(data) {
    const canvas = document.getElementById('OfdmaIQFreqChart');
    if (!canvas || !window.charts) return;
    const datasets = [];
    (data.OfdmaPreEqData || []).forEach((ch, idx) => {
        const I = (ch && ch.fd_i) || [];
        const Q = (ch && ch.fd_q) || [];
        const meas = ch && ch.measurements;
        if (!I.length || !meas || meas.length !== I.length) return;
        const ptsI = meas.map((m, i) => ({ x: m.f, y: I[i] }));
        const ptsQ = meas.map((m, i) => ({ x: m.f, y: Q[i] }));
        datasets.push(window.charts.lineDataset({ label: `I vs Freq - ofdma${idx}`, points: ptsI, borderColor: 'rgba(0,150,136,1)', backgroundColor: 'rgba(0,150,136,0.1)', fill: false }));
        datasets.push(window.charts.lineDataset({ label: `Q vs Freq - ofdma${idx}`, points: ptsQ, borderColor: 'rgba(233,30,99,1)', backgroundColor: 'rgba(233,30,99,0.1)', fill: false }));
    });
    const bounds = window.charts.findBounds(datasets);
    window.charts.renderLineChart(canvas, datasets, {
        options: {
            plugins: { title: { display: true, text: 'I and Q vs. Freq', font: { size: 16 } } },
            scales: { x: { title: { display: true, text: 'Frequency (MHz)' }, type: 'linear', ticks: { callback: v => `${v} MHz` } }, y: { title: { display: true, text: 'Amplitude (linear)' }, min: -2, max: 2 } }
        },
        rangeSelection: bounds.x ? { resetTo: bounds.x } : true
    });
    const iqFreq = document.getElementById('OfdmaIQFreqChartContainer');
    if (iqFreq) iqFreq.title = 'Real (I) and imaginary (Q) parts of the de-rotated FD coefficients vs frequency. Useful for identifying residual rotation or band-edge effects.';
}

function fmt(v) {
    const n = Number(v);
    return Number.isFinite(n) ? n.toFixed(3) : 'n/a';
}

// Listener attached from main.js
