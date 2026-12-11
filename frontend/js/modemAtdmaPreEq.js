// modemAtdmaPreEq.js
// Handles ATDMA upstream pre-equalization charts, tables, and supporting UI.

// --- Metric help (legend popovers) ---
const MetricHelp = {
    "Microreflection Level (dBc)":
        "Echo level relative to carrier (from FR ripple). Good: ≤ −30 dBc; Minor: −25…−30 dBc; Investigate: > −25 dBc. Tip: correlate with Post MTTER and TDR echoes.",
    "Pre MTTER (dB)":
        "Share of total energy before the main tap (10·log10(Pre/TTE)). More negative = less pre energy. Compare with Post MTTER. Tip: Post MTTER − Pre MTTER = PPESR.",
    "Post MTTER (dB)":
        "Share of total energy after the main tap (10·log10(Post/TTE)). More negative = less post energy. Compare with Pre MTTER. Tip: Post − Pre = PPESR.",
    "MTC (dB)":
        "Main Tap Compression: 10·log10(TTE/MTE). ~0–2 dB is clean; 2–6 dB watch; >6 dB indicates significant energy outside the main tap.",
    "MTR (dB)":
        "Main Tap Ratio: 10·log10(MTE/(Pre+Post)). Higher is better. Excellent: >30 dB; Good: 25–30 dB; Caution: 20–25 dB; Poor: <20 dB.",
    "NMTER (dB)":
        "Non-Main-Tap to Total Energy: 10·log10((Pre+Post)/TTE). More negative is better. Good: ≤ −25 dB; Caution: −25…−20 dB; Investigate: > −20 dB.",
    "PPESR (dB)":
        "Pre-Post Energy Symmetry: 10·log10(Post/Pre). ≈0 dB = symmetric; >+3 dB = post-dominant; <−3 dB = pre-dominant. Use with Pre/Post MTTER to infer GD vs MR.",
    "PPTSR (dB)":
        "Adjacency symmetry using main±1 taps. Same meaning as PPESR but more local and faster; can differ when asymmetry is farther from the main tap.",
};
// Additions for slope/ripple & group-delay visuals
Object.assign(MetricHelp, {
    "Amp Slope (dB/MHz)":
        "Linear trend of FR amplitude across the channel. Close to 0 is ideal; |slope| > ~0.2 dB/MHz may indicate tilt.",
    "Amp Ripple p-p (dB)":
        "Peak-to-peak of *detrended* amplitude ripple. Clean: <0.5 dB; Watch: 0.5–1 dB; Investigate: >1 dB.",
    "Amp Ripple RMS (dB)":
        "RMS of *detrended* amplitude ripple. Clean: <0.2 dB; Watch: 0.2–0.4 dB; Investigate: >0.4 dB.",
    "GD Mean (ns)":
        "Mean group delay across the channel. Roughly equals (MainTap−1)/symbolRate. Large changes between channels can indicate plant differences.",
    "GD Slope (ns/MHz)":
        "Linear trend of group delay vs frequency. ~0 is ideal; non-zero slope suggests residual linear phase distortion.",
    "GD Ripple p-p (ns)":
        "Peak-to-peak of *detrended* group delay ripple. Clean: small tens of ns; large values suggest echoes/mismatch.",
    "GD Ripple RMS (ns)":
        "RMS of *detrended* group delay ripple. Smaller is better; track over time.",
});

// --- small utils ---
const num = (v, d = 0) => v ?? d; // keep 0, default only for null/undefined
const numf = (v, d = 0) => +(v ?? d); // number-coerce with nullish default
const fix2 = (v, d = 0) => numf(v, d).toFixed(2);

function escapeHtml(str) {
    return String(str)
        .replace(/&/g, "&amp;")
        .replace(/</g, "&lt;")
        .replace(/>/g, "&gt;")
        .replace(/"/g, "&quot;")
        .replace(/'/g, "&#039;");
}

function thWithInfo(label) {
    const help =
        MetricHelp && MetricHelp[label]
            ? `<button type="button"
         class="btn btn-link p-0 align-baseline text-muted ms-1 metric-help"
         data-help-key="${escapeHtml(label)}"
         data-bs-toggle="tooltip"
         data-bs-placement="top"
         data-bs-trigger="hover focus click"
         data-bs-html="false"
         aria-label="Info about ${escapeHtml(label)}"
         title="${escapeHtml(MetricHelp[label])}">
        <i class="bi bi-info-circle" aria-hidden="true"></i>
      </button>`
            : "";
    return `${label} ${help}`;
}

function initMetricTooltips(root) {
    const scope = root || document;
    const els = scope.querySelectorAll('[data-bs-toggle="tooltip"]');
    els.forEach((el) => {
        try {
            new window.bootstrap.Tooltip(el);
        } catch (e) { }
    });
}

// Lazy-load ECharts from a pinned CDN version (verified with Subresource Integrity).
const ECHARTS_URL = "https://cdn.jsdelivr.net/npm/echarts@5.6.0/dist/echarts.min.js";
const ECHARTS_SRI = "sha384-pPi0zxBAoDu6+JXW/C68UZLvBUUtU+7zonhif43rqj7pxsGyqyqzcian2Rj37Rss";
function ensureEChartsLoaded(callback) {
    if (window.echarts) {
        callback();
        return;
    }
    const s = document.createElement("script");
    s.src = ECHARTS_URL;
    s.integrity = ECHARTS_SRI;
    s.crossOrigin = "anonymous";
    s.async = true;
    s.onload = callback;
    s.onerror = () => console.error("Failed to load ECharts");
    document.head.appendChild(s);
}

// Resize charts when tab becomes visible
document.addEventListener("shown.bs.tab", () => {
    try {
        window.charts?.resizeAll?.();
    } catch { }
    try {
        (window._echartsBarInstances || []).forEach((inst) => {
            try {
                inst.resize();
            } catch { }
        });
        if (window._echartsGroupedTapInstance) {
            try {
                window._echartsGroupedTapInstance.resize();
            } catch { }
        }
        (window._echartsExtraInstances || []).forEach((inst) => {
            try {
                inst.resize();
            } catch { }
        });
    } catch { }
});

function setChartSize(el) {
    let parent = el.parentElement;
    while (parent && !parent.classList.contains("chart-container"))
        parent = parent.parentElement;
    const h = parent && parent.clientHeight ? parent.clientHeight : 320;
    el.style.height = `${h}px`;
    el.style.width = "100%";
}

// Downsampler used in amplitude chart
function decimate(points, max = 800) {
    if (!Array.isArray(points) || points.length <= max) return points;
    const step = Math.ceil(points.length / max);
    const out = [];
    for (let i = 0; i < points.length; i += step) out.push(points[i]);
    return out;
}

// Kick off data fetch, show spinners, and hydrate all ATDMA pre-eq sections.
function fetchModemAtdmaPreEq(modemId) {
    const statusTableId = "AtdmaPreEqStatusTable";
    const chartContainer = document.getElementById("AtdmaPreEqChartContainer");
    const icfrContainer = document.getElementById("InChannelChartContainer");
    const statusTable = document.getElementById(statusTableId);
    if (!statusTable || !chartContainer || !icfrContainer) return;

    const channelContainer = document.getElementById("ChannelContainer");
    const slopeContainer = document.getElementById("SlopeContainer");
    const tdrContainer = document.getElementById("TdrContainer");
    const tabsWrapper = document.getElementById("AtdmaTabsWrapper");
    const tabsSpinner = document.getElementById("AtdmaTabsSpinner");

    statusTable.innerHTML = "";
    if (channelContainer) channelContainer.innerHTML = "";
    if (tdrContainer) tdrContainer.innerHTML = "";
    if (slopeContainer) slopeContainer.innerHTML = "";
    if (tabsWrapper) tabsWrapper.classList.add("d-none");
    if (tabsSpinner) tabsSpinner.innerHTML = "";

    modemUi
        .loadStatus(modemId, { tableId: statusTableId })
        .then(() => {
            modemUi.showSpinner(chartContainer);
            modemUi.showSpinner(icfrContainer);
            if (tabsSpinner)
                tabsSpinner.innerHTML =
                    "<div class='text-muted small py-2'>Loading…</div>";

            return api
                .getAtdmaPreEq(modemId)
                .then((atdmaPreEqData) => {
                    modemUi.ensureCanvas(chartContainer, "AtdmaPreEqChart");
                    modemUi.ensureCanvas(icfrContainer, "InChannelChart");
                    createAtdmaChart(atdmaPreEqData);
                    createInChannelChart(atdmaPreEqData);

                    ensureEChartsLoaded(() => {
                        createBarCharts(atdmaPreEqData); // per-channel metrics table
                        createGroupedTapChart(atdmaPreEqData); // grouped taps chart
                        createSlopeRippleSection(atdmaPreEqData); // slope & ripple + GD visuals
                        renderTdrTables(atdmaPreEqData); // TDR echoes
                    });

                    const nvpSelect = document.getElementById("nvpSelect");
                    if (nvpSelect)
                        nvpSelect.addEventListener("change", () => updateTdrDistances());
                    if (tabsSpinner) tabsSpinner.innerHTML = "";
                    if (tabsWrapper) tabsWrapper.classList.remove("d-none");
                })
                .catch((error) => {
                    if (window.api?.isAbort?.(error)) return;
                    console.error("Error fetching ATDMA PreEq data:", error);
                    modemUi.renderError(
                        chartContainer,
                        "Error fetching ATDMA PreEq data. Please try again.",
                        error
                    );
                    modemUi.renderError(
                        icfrContainer,
                        "Error fetching in-channel frequency response. Please try again."
                    );
                    if (tabsSpinner)
                        tabsSpinner.innerHTML =
                            "<p class='text-danger mb-0'>Failed to load TDR/Tap values.</p>";
                });
        })
        .catch((error) => {
            if (window.api?.isAbort?.(error)) return;
            console.error("Error fetching modem status:", error);
        });
}

// Render the primary ATDMA amplitude chart with range selection.
function createAtdmaChart(data) {
    const canvas = document.getElementById("AtdmaPreEqChart");
    if (!canvas || !window.charts) return;

    const datasets = [];
    (data.AtdmaPreEqData || []).forEach((channel) => {
        if (!channel?.pre_eq_measurements?.[0]) return;

        const label = `US ${channel.channel_id} @ ${fix2(
            channel.frequency_hz / 1e6
        )} MHz`;
        const fftValues = channel.pre_eq_measurements[0].fft_values || [];
        const ptsRaw = window.charts.mapPoints(fftValues, {
            x: "freq_in_MHz",
            y: "amplitude",
        });
        const points = decimate(ptsRaw, 800);

        datasets.push(
            window.charts.lineDataset({
                label: `Amplitude (dBmV) - ${label}`,
                points,
                borderColor: "rgba(75, 192, 192, 1)",
                backgroundColor: "rgba(75, 192, 192, 0.1)",
                fill: false,
                yAxisID: "yAmplitude",
            })
        );
    });

    const bounds = window.charts.findBounds(datasets);

    window.charts.renderLineChart(canvas, datasets, {
        options: {
            plugins: {
                title: {
                    display: true,
                    text: "Pre Eq Amplitude",
                    font: { size: 18, weight: "bold" },
                    padding: { top: 10, bottom: 10 },
                },
                tooltip: {
                    callbacks: {
                        label: (tt) => `${tt.dataset.label}: ${tt.raw.y.toFixed(2)} dBmV`,
                    },
                },
            },
            scales: {
                x: {
                    title: { display: true, text: "Frequency (MHz)" },
                    type: "linear",
                    ticks: { callback: (v) => `${v} MHz`, precision: 2, count: 10 },
                },
                yAmplitude: {
                    position: "left",
                    title: { display: true, text: "Amplitude (dBmV)" },
                    min: 20,
                    max: 60,
                },
            },
        },
        rangeSelection: bounds.x ? { resetTo: bounds.x } : true,
    });
}

// Render the ICFR chart (delta to transmit power) with warning overlays.
function createInChannelChart(data) {
    const canvas = document.getElementById("InChannelChart");
    if (!canvas || !window.charts) return;

    const datasets = [];
    let overallMin = +Infinity,
        overallMax = -Infinity;

    (data.AtdmaPreEqData || []).forEach((channel) => {
        if (!channel?.pre_eq_measurements?.[0]) return;

        const label = `US ${channel.channel_id} @ ${fix2(
            channel.frequency_hz / 1e6
        )} MHz`;
        const meas = channel.pre_eq_measurements[0];
        const fftValues = meas.fft_values || [];
        const inChannelResponse = fftValues.map(
            (p) => numf(p.amplitude) - numf(channel.tx_power_dBmV)
        );

        if (inChannelResponse.length) {
            const localMin = Math.min(...inChannelResponse);
            const localMax = Math.max(...inChannelResponse);
            overallMin = Math.min(overallMin, localMin);
            overallMax = Math.max(overallMax, localMax);
        }

        const points = window.charts.mapPoints(fftValues, {
            map: (p, i) => ({ x: p.freq_in_MHz, y: inChannelResponse[i] }),
        });

        datasets.push(
            window.charts.lineDataset({
                label: `ICFR - ${label}`,
                points,
                borderColor: "rgba(255, 99, 132, 1)",
                backgroundColor: "rgba(255, 99, 132, 0.1)",
                fill: false,
            })
        );
    });

    const span = Math.max(Math.abs(overallMin), Math.abs(overallMax), 3);
    const yMin = -Math.ceil(span),
        yMax = Math.ceil(span);

    window.charts.renderLineChart(canvas, datasets, {
        options: {
            plugins: {
                title: {
                    display: true,
                    text: "Pre Eq ICFR - In Channel Frequency Response",
                    font: { size: 18, weight: "bold" },
                    padding: { top: 10, bottom: 10 },
                },
                tooltip: {
                    callbacks: {
                        label: (tt) => `${tt.dataset.label}: ${tt.raw.y.toFixed(2)} dB`,
                    },
                },
            },
            scales: {
                x: {
                    title: { display: true, text: "Frequency (MHz)" },
                    type: "linear",
                    ticks: { callback: (v) => `${v} MHz` },
                },
                y: {
                    position: "left",
                    title: { display: true, text: "Pre Eq ICFR (dB)" },
                    min: yMin,
                    max: yMax,
                    ticks: { stepSize: 1 },
                },
            },
        },
        plugins: [
            {
                id: "horizontalLines",
                beforeDraw: (chart) => {
                    const yScale = chart.scales.y,
                        ctx = chart.ctx,
                        area = chart.chartArea;
                    ctx.save();
                    const y2 = yScale.getPixelForValue(2),
                        y1 = yScale.getPixelForValue(1);
                    const ym1 = yScale.getPixelForValue(-1),
                        ym2 = yScale.getPixelForValue(-2);
                    ctx.fillStyle = "rgba(255, 0, 0, 0.2)";
                    ctx.fillRect(
                        area.left,
                        area.top,
                        area.right - area.left,
                        y2 - area.top
                    );
                    ctx.fillRect(
                        area.left,
                        ym2,
                        area.right - area.left,
                        area.bottom - ym2
                    );
                    ctx.fillStyle = "rgba(255, 255, 0, 0.2)";
                    ctx.fillRect(area.left, y2, area.right - area.left, y1 - y2);
                    ctx.fillRect(area.left, ym1, area.right - area.left, ym2 - ym1);
                    ctx.strokeStyle = "rgba(255, 255, 0, 0.2)";
                    ctx.lineWidth = 1.5;
                    ctx.beginPath();
                    ctx.moveTo(area.left, y1);
                    ctx.lineTo(area.right, y1);
                    ctx.stroke();
                    ctx.beginPath();
                    ctx.moveTo(area.left, ym1);
                    ctx.lineTo(area.right, ym1);
                    ctx.stroke();
                    ctx.strokeStyle = "rgba(255, 0, 0, 0.2)";
                    ctx.beginPath();
                    ctx.moveTo(area.left, y2);
                    ctx.lineTo(area.right, y2);
                    ctx.stroke();
                    ctx.beginPath();
                    ctx.moveTo(area.left, ym2);
                    ctx.lineTo(area.right, ym2);
                    ctx.stroke();
                    ctx.restore();
                },
            },
        ],
        rangeSelection: true,
    });
}

// --- Stats table (per-channel metrics) ---
function createBarCharts(data) {
    const channelContainer = document.getElementById("ChannelContainer");
    if (!channelContainer) return;
    channelContainer.innerHTML = "";

    const channels = (
        data?.AtdmaPreEqData ? data.AtdmaPreEqData.slice() : []
    ).sort((a, b) => (a.frequency_hz || 0) - (b.frequency_hz || 0));

    const statsTable = document.createElement("table");
    statsTable.className = "table table-bordered table-striped table-sm mb-2";
    statsTable.style.minWidth = "1100px";
    statsTable.innerHTML = `
    <thead>
      <tr>
        <th>Channel ID</th>
        <th>Frequency (MHz)</th>
        <th>Width (MHz)</th>
        <th>Tx Power (dBmV)</th>
        <th>${thWithInfo("Microreflection Level (dBc)")}</th>
        <th>${thWithInfo("Pre MTTER (dB)")}</th>
        <th>${thWithInfo("Post MTTER (dB)")}</th>
        <th>${thWithInfo("MTC (dB)")}</th>
        <th>${thWithInfo("MTR (dB)")}</th>
        <th>${thWithInfo("NMTER (dB)")}</th>
        <th>${thWithInfo("PPESR (dB)")}</th>
        <th>${thWithInfo("PPTSR (dB)")}</th>
      </tr>
    </thead>
    <tbody></tbody>
  `;

    const tbody = statsTable.querySelector("tbody");
    const frag = document.createDocumentFragment();

    channels.forEach((ch) => {
        const m = ch?.pre_eq_measurements?.[0];
        if (!m) return;
        const row = document.createElement("tr");
        row.innerHTML = `
      <td>${ch.channel_id}</td>
      <td>${(ch.frequency_hz / 1e6).toFixed(2)}</td>
      <td>${(ch.width_hz / 1e6).toFixed(2)}</td>
      <td>${ch.tx_power_dBmV ?? ""}</td>
      <td>${(m.microreflection_level_dbc ?? 0).toFixed(2)}</td>
      <td>${(m.pre_mtter_db ?? 0).toFixed(2)}</td>
      <td>${(m.post_mtter_db ?? 0).toFixed(2)}</td>
      <td>${(m.mtc_db ?? 0).toFixed(2)}</td>
      <td>${(m.mtr_db ?? 0).toFixed(2)}</td>
      <td>${(m.nmter_db ?? 0).toFixed(2)}</td>
      <td>${(m.ppesr_db ?? 0).toFixed(2)}</td>
      <td>${(m.pptsr_db ?? 0).toFixed(2)}</td>
    `;
        frag.appendChild(row);
    });
    tbody.appendChild(frag);

    const tableWrap = document.createElement("div");
    tableWrap.className = "table-scroll w-100";
    tableWrap.appendChild(statsTable);

    channelContainer.appendChild(tableWrap);
    initMetricTooltips(statsTable);
}

// Grouped bar chart of tap magnitudes (one chart, bars per tap, series per channel)
function createGroupedTapChart(data) {
    const channelContainer = document.getElementById("ChannelContainer");
    if (!channelContainer) return;

    const wrapper = document.createElement("div");
    wrapper.className = "mb-3";
    wrapper.innerHTML = `
    <h5 class="mt-3">PreEq Tap Values (Grouped by Tap, Channels sorted by Frequency)</h5>
    <div class="w-100 chart-container"><div id="GroupedTapChart" class="barchart-inner"></div></div>
  `;
    channelContainer.appendChild(wrapper);

    const el = document.getElementById("GroupedTapChart");
    setChartSize(el);

    try {
        const old = echarts.getInstanceByDom(el);
        if (old) echarts.dispose(old);
    } catch { }
    const grouped = echarts.init(el);

    const channels = (data?.AtdmaPreEqData ? data.AtdmaPreEqData.slice() : [])
        .sort((a, b) => (a.frequency_hz || 0) - (b.frequency_hz || 0))
        .slice(0, 8);

    let maxTaps = 0;
    channels.forEach((ch) => {
        const taps = ch?.pre_eq_measurements?.[0]?.tap_abs_db || [];
        maxTaps = Math.max(maxTaps, taps.length);
    });

    const categories = Array.from({ length: maxTaps }, (_, i) => `Tap ${i + 1}`);
    const palette = [
        "#4e79a7",
        "#f28e2b",
        "#e15759",
        "#76b7b2",
        "#59a14f",
        "#edc948",
        "#b07aa1",
        "#ff9da7",
    ];

    const series = channels.map((ch, idx) => {
        const taps = (ch?.pre_eq_measurements?.[0]?.tap_abs_db || []).slice();
        const clamped = Array.from({ length: maxTaps }, (_, i) => {
            const v = taps[i];
            if (v == null) return null;
            const c = Math.max(-70, Math.min(0, +v));
            return c + 70;
        });
        const label = `US ${ch.channel_id} @ ${(ch.frequency_hz / 1e6).toFixed(
            2
        )} MHz`;
        return {
            name: label,
            type: "bar",
            data: clamped,
            barGap: 0,
            emphasis: { focus: "series" },
            itemStyle: { color: palette[idx % palette.length] },
        };
    });

    const shortTapLabels = el.clientWidth < 700 || maxTaps > 24;

    grouped.setOption({
        tooltip: {
            trigger: "axis",
            axisPointer: { type: "shadow" },
            formatter: (params) => {
                const tapLabel = params?.[0]?.axisValue || "";
                const lines = [tapLabel];
                params.forEach((p) => {
                    const original = +p.data - 70;
                    lines.push(`${p.seriesName}: ${original.toFixed(2)} dB`);
                });
                return lines.join("<br/>");
            },
        },
        legend: { top: 0, type: "scroll", orient: "horizontal" },
        grid: { left: 0, right: 0, top: 60, bottom: 60, containLabel: true },
        xAxis: {
            type: "category",
            data: categories,
            name: "Tap",
            axisTick: { alignWithLabel: true },
            axisLabel: {
                interval: 0,
                rotate: 0,
                margin: 10,
                formatter: (_v, i) => (shortTapLabels ? `T${i + 1}` : `Tap ${i + 1}`),
            },
        },
        yAxis: {
            type: "value",
            name: "          Amplitude (dB)",
            min: 0,
            max: 70,
            interval: 10,
            axisLabel: { formatter: (v) => (v === 70 ? "0" : "-" + (70 - v)) },
        },
        series,
    });

    window._echartsGroupedTapInstance = grouped;
    requestAnimationFrame(() => {
        try {
            grouped.resize();
        } catch { }
    });
    setTimeout(() => {
        try {
            grouped.resize();
        } catch { }
    }, 60);
    if (window.ResizeObserver) {
        const ro = new ResizeObserver(() => {
            try {
                grouped.resize();
            } catch { }
        });
        ro.observe(el.parentElement);
    }
}

// NEW: Slope & Ripple (table + 2 detrended charts) — uses backend detrended arrays
function createSlopeRippleSection(data) {
    const target = document.getElementById("SlopeContainer");
    if (!target) return;

    const section = document.createElement("div");
    section.className = "mt-4";
    section.innerHTML = `<h5 class="mt-3">Slope &amp; Ripple (Amplitude / Group Delay)</h5>`;
    target.appendChild(section);

    // -------- summary table (backend numbers) --------
    const tbl = document.createElement("table");
    tbl.className = "table table-bordered table-striped table-sm mb-2";
    tbl.style.minWidth = "1250px";
    tbl.innerHTML = `
    <thead>
      <tr>
        <th>Channel ID</th>
        <th>Frequency (MHz)</th>
        <th>Width (MHz)</th>
        <th>${thWithInfo("Amp Slope (dB/MHz)")}</th>
        <th>${thWithInfo("Amp Ripple p-p (dB)")}</th>
        <th>${thWithInfo("Amp Ripple RMS (dB)")}</th>
        <th>${thWithInfo("GD Mean (ns)")}</th>
        <th>${thWithInfo("GD Slope (ns/MHz)")}</th>
        <th>${thWithInfo("GD Ripple p-p (ns)")}</th>
        <th>${thWithInfo("GD Ripple RMS (ns)")}</th>
      </tr>
    </thead>
    <tbody></tbody>
  `;
    const tbody = tbl.querySelector("tbody");
    const frag = document.createDocumentFragment();

    const channels = (
        data?.AtdmaPreEqData ? data.AtdmaPreEqData.slice() : []
    ).sort((a, b) => (a.frequency_hz || 0) - (b.frequency_hz || 0));

    channels.forEach((ch) => {
        const m = ch?.pre_eq_measurements?.[0];
        if (!m) return;
        const tr = document.createElement("tr");
        tr.innerHTML = `
      <td>${ch.channel_id}</td>
      <td>${fix2(ch.frequency_hz / 1e6)}</td>
      <td>${fix2(ch.width_hz / 1e6)}</td>
      <td>${fix2(m.amp_slope_db_per_mhz)}</td>
      <td>${fix2(m.amp_ripple_pp_db)}</td>
      <td>${fix2(m.amp_ripple_rms_db)}</td>
      <td>${fix2(m.gd_mean_ns)}</td>
      <td>${fix2(m.gd_slope_ns_per_mhz)}</td>
      <td>${fix2(m.gd_ripple_pp_ns)}</td>
      <td>${fix2(m.gd_ripple_rms_ns)}</td>
    `;
        frag.appendChild(tr);
    });
    tbody.appendChild(frag);

    const tableWrap = document.createElement("div");
    tableWrap.className = "table-scroll w-100";
    tableWrap.appendChild(tbl);
    section.appendChild(tableWrap);
    initMetricTooltips(tbl);

    // -------- charts (robust re-detrend on the client) --------
    const chartsWrap = document.createElement("div");
    chartsWrap.className = "row g-3 mt-2";
    chartsWrap.innerHTML = `
    <div class="col-12 col-lg-6">
      <div class="w-100 chart-container">
        <h6 class="mb-2">Detrended Amplitude Ripple (dB)</h6>
        <div id="AmpRippleChart" class="barchart-inner"></div>
      </div>
    </div>
    <div class="col-12 col-lg-6">
      <div class="w-100 chart-container">
        <h6 class="mb-2">Detrended Group Delay Ripple (ns)</h6>
        <div id="GdRippleChart" class="barchart-inner"></div>
      </div>
    </div>
  `;
    section.appendChild(chartsWrap);

    const ampEl = document.getElementById("AmpRippleChart");
    const gdEl = document.getElementById("GdRippleChart");
    setChartSize(ampEl);
    setChartSize(gdEl);
    try {
        const old = echarts.getInstanceByDom(ampEl);
        if (old) echarts.dispose(old);
    } catch { }
    try {
        const old2 = echarts.getInstanceByDom(gdEl);
        if (old2) echarts.dispose(old2);
    } catch { }

    const ampChart = echarts.init(ampEl);
    const gdChart = echarts.init(gdEl);

    const palette = [
        "#4e79a7",
        "#f28e2b",
        "#e15759",
        "#76b7b2",
        "#59a14f",
        "#edc948",
        "#b07aa1",
        "#ff9da7",
    ];
    const ampSeries = [],
        gdSeries = [];
    let ampMin = +Infinity,
        ampMax = -Infinity,
        gdMin = +Infinity,
        gdMax = -Infinity;

    channels.forEach((ch, idx) => {
        const m = ch?.pre_eq_measurements?.[0];
        if (!m) return;
        const label = `US ${ch.channel_id} @ ${(ch.frequency_hz / 1e6).toFixed(
            2
        )} MHz`;
        const color = palette[idx % palette.length];

        // Prefer backend detrended arrays if present, but STILL re-detrend robustly
        let fx = Array.isArray(m.ripple_freq_mhz)
            ? m.ripple_freq_mhz.map(Number)
            : null;
        let ay = Array.isArray(m.amp_ripple_detrended_db)
            ? m.amp_ripple_detrended_db.map(Number)
            : null;
        let gy = Array.isArray(m.gd_ripple_detrended_ns)
            ? m.gd_ripple_detrended_ns.map(Number)
            : null;
        const goodBackend =
            fx &&
            ay &&
            gy &&
            fx.length >= 3 &&
            fx.length === ay.length &&
            fx.length === gy.length;

        if (!goodBackend) {
            const pts = Array.isArray(m.fft_values) ? m.fft_values : [];
            if (pts.length < 3) return;
            fx = pts.map((p) => +p.freq_in_MHz);
            const amp = pts.map((p) => +p.amplitude);
            const ph = pts.map((p) => +p.phase);
            ay = _redetrend(fx, amp);
            const tau = _gdFromFFT(fx, ph);
            gy = _redetrend(fx, tau);
        } else {
            ay = _redetrend(fx, ay);
            gy = _redetrend(fx, gy);
        }

        // Clamp grotesque edge outliers so axes remain sane
        const clampA = _iqrClamp(ay),
            clampG = _iqrClamp(gy);
        ay = ay.map((v) => Math.min(Math.max(v, clampA.low), clampA.high));
        gy = gy.map((v) => Math.min(Math.max(v, clampG.low), clampG.high));

        ay.forEach((v) => {
            if (isFinite(v)) {
                ampMin = Math.min(ampMin, v);
                ampMax = Math.max(ampMax, v);
            }
        });
        gy.forEach((v) => {
            if (isFinite(v)) {
                gdMin = Math.min(gdMin, v);
                gdMax = Math.max(gdMax, v);
            }
        });

        ampSeries.push({
            name: label,
            type: "line",
            showSymbol: false,
            data: fx.map((x, i) => [x, ay[i]]),
            lineStyle: { width: 1.5 },
            itemStyle: { color },
        });
        gdSeries.push({
            name: label,
            type: "line",
            showSymbol: false,
            data: fx.map((x, i) => [x, gy[i]]),
            lineStyle: { width: 1.5 },
            itemStyle: { color },
        });
    });

    if (!isFinite(ampMin)) {
        ampMin = -0.5;
        ampMax = 0.5;
    }
    if (!isFinite(gdMin)) {
        gdMin = -50;
        gdMax = 50;
    }
    const ampSpan = Math.max(Math.abs(ampMin), Math.abs(ampMax), 0.3);
    const gdSpan = Math.max(Math.abs(gdMin), Math.abs(gdMax), 50);

    ampChart.setOption({
        legend: { top: 0, type: "scroll" },
        grid: { left: 0, right: 0, top: 40, bottom: 40, containLabel: true },
        tooltip: {
            trigger: "axis",
            valueFormatter: (v) => (v != null ? v.toFixed(2) + " dB" : ""),
        },
        xAxis: { type: "value", name: "Frequency (MHz)" },
        yAxis: {
            type: "value",
            name: "Ripple (dB)",
            min: -Math.ceil(ampSpan * 2) / 2,
            max: Math.ceil(ampSpan * 2) / 2,
        },
        series: ampSeries,
    });

    gdChart.setOption({
        legend: { top: 0, type: "scroll" },
        grid: { left: 0, right: 0, top: 40, bottom: 40, containLabel: true },
        tooltip: {
            trigger: "axis",
            valueFormatter: (v) => (v != null ? v.toFixed(1) + " ns" : ""),
        },
        xAxis: { type: "value", name: "Frequency (MHz)" },
        yAxis: {
            type: "value",
            name: "Ripple (ns)",
            min: -Math.ceil(gdSpan / 50) * 50,
            max: Math.ceil(gdSpan / 50) * 50,
        },
        series: gdSeries,
    });

    window._echartsExtraInstances = window._echartsExtraInstances || [];
    window._echartsExtraInstances.push(ampChart, gdChart);

    requestAnimationFrame(() => {
        try {
            ampChart.resize();
            gdChart.resize();
        } catch { }
    });
    setTimeout(() => {
        try {
            ampChart.resize();
            gdChart.resize();
        } catch { }
    }, 60);
    if (window.ResizeObserver) {
        const ro1 = new ResizeObserver(() => {
            try {
                ampChart.resize();
            } catch { }
        });
        const ro2 = new ResizeObserver(() => {
            try {
                gdChart.resize();
            } catch { }
        });
        ro1.observe(ampEl.parentElement);
        ro2.observe(gdEl.parentElement);
    }
}

function _lf(x, y) {
    // linear fit y = a*x + b
    const n = x.length;
    if (n !== y.length || n < 2) return { a: 0, b: 0 };
    let sx = 0,
        sy = 0,
        sxx = 0,
        sxy = 0;
    for (let i = 0; i < n; i++) {
        const xi = x[i],
            yi = y[i];
        sx += xi;
        sy += yi;
        sxx += xi * xi;
        sxy += xi * yi;
    }
    const den = n * sxx - sx * sx;
    if (den === 0) return { a: 0, b: sy / n };
    const a = (n * sxy - sx * sy) / den,
        b = (sy - a * sx) / n;
    return { a, b };
}
function _median(arr) {
    const a = arr
        .slice()
        .filter(Number.isFinite)
        .sort((p, q) => p - q);
    const n = a.length;
    return n ? (n % 2 ? a[(n - 1) / 2] : (a[n / 2 - 1] + a[n / 2]) / 2) : 0;
}
function _iqrClamp(arr) {
    // clamp outliers to ±5*IQR around median
    const a = arr
        .slice()
        .filter(Number.isFinite)
        .sort((p, q) => p - q);
    const n = a.length;
    if (!n) return { low: -Infinity, high: Infinity };
    const q1 = a[Math.floor((n - 1) * 0.25)],
        q3 = a[Math.floor((n - 1) * 0.75)],
        iqr = q3 - q1 || 1;
    const med = _median(a),
        k = 5;
    return { low: med - k * iqr, high: med + k * iqr };
}
function _redetrend(x, y) {
    // remove linear trend and DC (median), robust to outliers
    const { a, b } = _lf(x, y);
    const n = y.length,
        r = new Array(n);
    for (let i = 0; i < n; i++) r[i] = y[i] - (a * x[i] + b);
    const med = _median(r);
    for (let i = 0; i < n; i++) r[i] -= med;
    return r;
}
function _gdFromFFT(freqMHz, phaseRad) {
    // τ = -(1/2π) dφ/df (Hz) → ns
    const fHz = freqMHz.map((f) => +f * 1e6);
    const phi = unwrapPhase(phaseRad.map((p) => +p));
    const d = derivative(fHz, phi);
    const twoPi = 2 * Math.PI,
        out = new Array(d.length);
    for (let i = 0; i < d.length; i++) out[i] = -(1 / twoPi) * d[i] * 1e9; // seconds → ns
    return out;
}
// --- TDR tables ---
function getSymbolRate(widthHz) {
    switch (Math.round(widthHz)) {
        case 6400000:
            return 5.12;
        case 3200000:
            return 2.56;
        case 1600000:
            return 1.28;
        default:
            return (widthHz / 1e6) * 0.8;
    }
}

function computeDistanceMeters(distanceTaps, widthHz, nvp) {
    const c = 299792458.0;
    const symrate = getSymbolRate(widthHz); // Msym/s
    return ((c * nvp) / symrate / 1e6 / 2.0) * distanceTaps;
}

function renderTdrTables(data) {
    const tdrContainer = document.getElementById("TdrContainer");
    if (!tdrContainer) return;
    tdrContainer.innerHTML = "";

    const nvp = parseFloat(
        (document.getElementById("nvpSelect") || { value: "0.83" }).value
    );
    const channels = (data.AtdmaPreEqData || [])
        .slice()
        .sort((a, b) => (a.frequency_hz || 0) - (b.frequency_hz || 0));

    channels.forEach((channel) => {
        if (!channel?.pre_eq_measurements?.[0]) return;
        const m = channel.pre_eq_measurements[0];
        const tdr = Array.isArray(m.tdr) ? m.tdr.slice() : [];
        if (!tdr.length) return;

        tdr.sort((a, b) => numf(b.amplitude_in_db) - numf(a.amplitude_in_db));

        const wrapper = document.createElement("div");
        wrapper.className = "mb-4";
        const title = document.createElement("h5");
        title.textContent = `TDR Echoes – Channel ${channel.channel_id} ${fix2(
            channel.frequency_hz / 1e6
        )} MHz`;
        wrapper.appendChild(title);

        const tbl = document.createElement("table");
        tbl.className = "table table-bordered table-striped table-sm tdr-table";
        const thead = document.createElement("thead");
        thead.innerHTML = `
      <tr>
        <th>#</th>
        <th>Echo Tap</th>
        <th>Distance (taps)</th>
        <th>Distance (m)</th>
        <th>Amplitude (dB)</th>
      </tr>`;
        tbl.appendChild(thead);
        const tbody = document.createElement("tbody");

        tdr.forEach((e, i) => {
            const tr = document.createElement("tr");
            const distanceTaps = e.distance_taps ?? e.TapDistanceToMain ?? 0;
            tr.dataset.distanceTaps = distanceTaps;
            tr.dataset.widthHz = channel.width_hz;
            const distanceM = computeDistanceMeters(
                numf(distanceTaps),
                numf(channel.width_hz),
                nvp
            );
            const echoTap = e.echo_tap_id ?? e.EchoTapId;
            const amp = e.amplitude_in_db ?? e.RefinedAmplitude;

            tr.innerHTML = `
        <td>${i + 1}</td>
        <td>${echoTap}</td>
        <td class="tdr-taps">${fix2(distanceTaps)}</td>
        <td class="tdr-meters">${fix2(distanceM)}</td>
        <td>${fix2(amp)}</td>
      `;
            tbody.appendChild(tr);
        });

        tbl.appendChild(tbody);
        wrapper.appendChild(tbl);
        tdrContainer.appendChild(wrapper);
    });
}

function updateTdrDistances() {
    const nvp = parseFloat(
        (document.getElementById("nvpSelect") || { value: "0.83" }).value
    );
    document
        .querySelectorAll("#TdrContainer table.tdr-table tbody tr")
        .forEach((tr) => {
            const distanceTaps = parseFloat(tr.dataset.distanceTaps || "0");
            const widthHz = parseFloat(tr.dataset.widthHz || "0");
            const newMeters = computeDistanceMeters(distanceTaps, widthHz, nvp);
            const metersCell = tr.querySelector(".tdr-meters");
            if (metersCell) metersCell.textContent = newMeters.toFixed(2);
        });
}

// Listener is attached from main.js after page load
