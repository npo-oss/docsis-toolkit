// modemAtdmaPreEq.js
// Handles ATDMA upstream pre-equalization charts, tables, and supporting UI.

// Kick off data fetch, show spinners, and hydrate all ATDMA pre-eq sections.
function fetchModemAtdmaPreEq(modemId) {
    const statusTableId = "AtdmaPreEqStatusTable";
    const chartContainer = document.getElementById("AtdmaPreEqChartContainer");
    const icfrContainer = document.getElementById("InChannelChartContainer");
    const statusTable = document.getElementById(statusTableId);
    if (!statusTable || !chartContainer || !icfrContainer) return;

    const channelContainer = document.getElementById("ChannelContainer");
    const tdrContainer = document.getElementById("TdrContainer");
    const tabsWrapper = document.getElementById("AtdmaTabsWrapper");
    const tabsSpinner = document.getElementById("AtdmaTabsSpinner");

    statusTable.innerHTML = "";
    if (channelContainer) channelContainer.innerHTML = "";
    if (tdrContainer) tdrContainer.innerHTML = "";
    if (tabsWrapper) tabsWrapper.classList.add('d-none');
    if (tabsSpinner) tabsSpinner.innerHTML = '';

    modemUi.loadStatus(modemId, { tableId: statusTableId })
        .then(() => {
            modemUi.showSpinner(chartContainer);
            modemUi.showSpinner(icfrContainer);
            if (tabsSpinner) {
                tabsSpinner.innerHTML = "<div class='text-muted small py-2'>Loading…</div>";
            }

            return api.getAtdmaPreEq(modemId)
                .then((atdmaPreEqData) => {
                    modemUi.ensureCanvas(chartContainer, 'AtdmaPreEqChart');
                    modemUi.ensureCanvas(icfrContainer, 'InChannelChart');
                    createAtdmaChart(atdmaPreEqData);
                    createInChannelChart(atdmaPreEqData);
                    if (window.echarts) {
                        createBarCharts(atdmaPreEqData);
                    } else {
                        ensureEChartsLoaded(() => createBarCharts(atdmaPreEqData));
                    }
                    renderTdrTables(atdmaPreEqData);
                    const nvpSelect = document.getElementById('nvpSelect');
                    if (nvpSelect) {
                        nvpSelect.addEventListener('change', () => updateTdrDistances());
                    }
                    if (tabsSpinner) tabsSpinner.innerHTML = '';
                    if (tabsWrapper) tabsWrapper.classList.remove('d-none');
                })
                .catch((error) => {
                    if (window.api && window.api.isAbort && window.api.isAbort(error)) return;
                    console.error('Error fetching ATDMA PreEq data:', error);
                    modemUi.renderError(chartContainer, 'Error fetching ATDMA PreEq data. Please try again.');
                    modemUi.renderError(icfrContainer, 'Error fetching in-channel frequency response. Please try again.');
                    if (tabsSpinner) tabsSpinner.innerHTML = "<p class='text-danger mb-0'>Failed to load TDR/Tap values.</p>";
                });
        })
        .catch((error) => {
            if (window.api && window.api.isAbort && window.api.isAbort(error)) return;
            console.error('Error fetching modem status:', error);
        });
}

// Lazy-load ECharts before rendering the tap/tdr charts.
function ensureEChartsLoaded(callback) {
    if (window.echarts) { callback(); return; }
    if (typeof loadScript === 'function') {
        loadScript('https://cdn.jsdelivr.net/npm/echarts@5/dist/echarts.min.js', callback);
    } else {
        console.error('loadScript helper not found. Cannot load ECharts.');
    }
}

// Render the primary ATDMA amplitude chart with range selection.
function createAtdmaChart(data) {
    const canvas = document.getElementById("AtdmaPreEqChart");
    if (!canvas || !window.charts) return;

    const datasets = [];

    (data.AtdmaPreEqData || []).forEach((channel, index) => {
        if (!channel || !channel.pre_eq_measurements) {
            console.warn(`Skipping invalid or missing channel data at index ${index}`);
            return;
        }

        const channelName = `atdma${index}`;
        const measurements = channel.pre_eq_measurements[0];
        const fftValues = measurements.fft_values || [];
        const points = window.charts.mapPoints(fftValues, { x: 'freq_in_MHz', y: 'amplitude' });

        datasets.push(window.charts.lineDataset({
            label: `Amplitude (dBmV) - ${channelName}`,
            points,
            borderColor: 'rgba(75, 192, 192, 1)',
            backgroundColor: 'rgba(75, 192, 192, 0.1)',
            fill: false,
            yAxisID: 'yAmplitude'
        }));
    });

    const bounds = window.charts.findBounds(datasets);

    window.charts.renderLineChart(canvas, datasets, {
        options: {
            plugins: {
                title: {
                    display: true,
                    text: 'Pre Eq Amplitude',
                    font: { size: 18, weight: 'bold' },
                    padding: { top: 10, bottom: 10 }
                },
                tooltip: {
                    callbacks: {
                        label: function(tooltipItem) {
                            const value = tooltipItem.raw.y.toFixed(2);
                            const label = tooltipItem.dataset.label;
                            return `${label}: ${value} dBmV`;
                        }
                    }
                }
            },
            scales: {
                x: {
                    title: { display: true, text: 'Frequency (MHz)' },
                    type: 'linear',
                    ticks: { callback: value => `${value} MHz`, count: 10, precision: 0 }
                },
                yAmplitude: {
                    position: 'left',
                    title: { display: true, text: 'Amplitude (dBmV)' },
                    min: 20,
                    max: 60
                }
            }
        },
        rangeSelection: bounds.x ? { resetTo: bounds.x } : true
    });
}

// Render the ICFR chart (delta to transmit power) with warning overlays.
function createInChannelChart(data) {
    const canvas = document.getElementById("InChannelChart");
    if (!canvas || !window.charts) return;
    const datasets = [];
    let overallMin = -3;
    let overallMax = 3;

    (data.AtdmaPreEqData || []).forEach((channel, index) => {
        if (!channel || !channel.pre_eq_measurements) {
            console.warn(`Skipping invalid or missing channel data at index ${index}`);
            return;
        }

        const channelName = `inChannel${index}`;
        const measurements = channel.pre_eq_measurements[0];
        const fftValues = measurements.fft_values || [];
        const inChannelResponse = fftValues.map(point => (point.amplitude || 0) - (channel.tx_power_dBmV || 0));

        if (inChannelResponse.length) {
            const localMin = Math.min(...inChannelResponse);
            const localMax = Math.max(...inChannelResponse);
            if (localMin < overallMin) overallMin = localMin;
            if (localMax > overallMax) overallMax = localMax;
        }

        const points = window.charts.mapPoints(fftValues, {
            map: (point, i) => ({ x: point.freq_in_MHz, y: inChannelResponse[i] })
        });

        datasets.push(window.charts.lineDataset({
            label: `ICFR - ${channelName}`,
            points,
            borderColor: 'rgba(255, 99, 132, 1)',
            backgroundColor: 'rgba(255, 99, 132, 0.1)',
            fill: false,
        }));
    });

    if (overallMin > -3) overallMin = -3;
    if (overallMax < 3) overallMax = 3;

    window.charts.renderLineChart(canvas, datasets, {
        options: {
            plugins: {
                title: {
                    display: true,
                    text: 'Pre Eq ICFR - In Channel Frequency Response',
                    font: { size: 18, weight: 'bold' },
                    padding: { top: 10, bottom: 10 }
                },
                tooltip: {
                    callbacks: {
                        label: function(tooltipItem) {
                            const value = tooltipItem.raw.y.toFixed(2);
                            const label = tooltipItem.dataset.label;
                            return `${label}: ${value} dB`;
                        }
                    }
                }
            },
            scales: {
                x: {
                    title: { display: true, text: 'Frequency (MHz)' },
                    type: 'linear',
                    ticks: { callback: value => `${value} MHz` }
                },
                y: {
                    position: 'left',
                    title: { display: true, text: 'Pre Eq ICFR (dB)' },
                    min: overallMin,
                    max: overallMax,
                    ticks: { stepSize: 1 }
                }
            },
        },
        plugins: [{
            id: 'horizontalLines',
            beforeDraw: (chart) => {
                const yScale = chart.scales.y;
                const ctx = chart.ctx;
                const chartArea = chart.chartArea;

                ctx.save();

                const yellowFill = 'rgba(255, 255, 0, 0.2)';
                const redFill = 'rgba(255, 0, 0, 0.2)';
                const yellowLineColor = 'rgba(255, 255, 0, 0.2)';
                const redLineColor = 'rgba(255, 0, 0, 0.2)';

                const yValue3 = yScale.getPixelForValue(3);
                const yValue2 = yScale.getPixelForValue(2);
                const yValue1 = yScale.getPixelForValue(1);
                const yValueMinus1 = yScale.getPixelForValue(-1);
                const yValueMinus2 = yScale.getPixelForValue(-2);
                const yValueMinus3 = yScale.getPixelForValue(-3);

                ctx.fillStyle = redFill;
                ctx.fillRect(chartArea.left, chartArea.top, chartArea.right - chartArea.left, yValue2 - chartArea.top);
                ctx.fillRect(chartArea.left, yValueMinus2, chartArea.right - chartArea.left, chartArea.bottom - yValueMinus2);

                ctx.fillStyle = yellowFill;
                ctx.fillRect(chartArea.left, yValue2, chartArea.right - chartArea.left, yValue1 - yValue2);
                ctx.fillRect(chartArea.left, yValueMinus1, chartArea.right - chartArea.left, yValueMinus2 - yValueMinus1);

                ctx.strokeStyle = yellowLineColor;
                ctx.lineWidth = 1.5;
                ctx.beginPath();
                ctx.moveTo(chartArea.left, yValue1);
                ctx.lineTo(chartArea.right, yValue1);
                ctx.stroke();
                ctx.beginPath();
                ctx.moveTo(chartArea.left, yValueMinus1);
                ctx.lineTo(chartArea.right, yValueMinus1);
                ctx.stroke();

                ctx.strokeStyle = redLineColor;
                ctx.lineWidth = 1.5;
                ctx.beginPath();
                ctx.moveTo(chartArea.left, yValue2);
                ctx.lineTo(chartArea.right, yValue2);
                ctx.stroke();
                ctx.beginPath();
                ctx.moveTo(chartArea.left, yValueMinus2);
                ctx.lineTo(chartArea.right, yValueMinus2);
                ctx.stroke();

                ctx.restore();
            }
        }],
        rangeSelection: true
    });
}

// Convert channel tap metrics to ECharts bar charts + stats tables.
function createBarCharts(data) {
    const channelContainer = document.getElementById("ChannelContainer");
    if (!channelContainer) return;
    channelContainer.innerHTML = ""; // Clear previous content

    // Dispose previous instances if any (defensive)
    try {
        if (window._echartsBarInstances && Array.isArray(window._echartsBarInstances)) {
            window._echartsBarInstances.forEach(inst => {
                try { echarts.dispose(inst); } catch (e) { /* ignore */ }
            });
        }
    } catch (e) { /* ignore */ }
    window._echartsBarInstances = [];

    // Sort channels by frequency (safe default if AtdmaPreEqData missing)
    const sortedChannels = (data && data.AtdmaPreEqData ? data.AtdmaPreEqData.slice() : []).sort((a, b) => (a.frequency_hz || 0) - (b.frequency_hz || 0));

    // Create a single table for all channel stats
    const statsTable = document.createElement("table");
    statsTable.className = "table table-bordered table-striped table-sm mt-4";
    statsTable.innerHTML = `
        <thead>
            <tr>
                <th>Channel ID</th>
                <th>Frequency (MHz)</th>
                <th>Width (MHz)</th>
                <th>Tx Power (dBmV)</th>
                <th>Microreflection Level (dB)</th>
                <th>Pre MTTER (dB)</th>
                <th>Post MTTER (dB)</th>
                <th>MTC (dB)</th>
                <th>MTR (dB)</th>
                <th>NMTER (dB)</th>
            </tr>
        </thead>
        <tbody>
        </tbody>
    `;

    const tableBody = statsTable.querySelector("tbody");

    // Iterate over sorted channels to populate stats and create bar charts
    sortedChannels.forEach((channel, index) => {
        if (!channel || !channel.pre_eq_measurements || channel.pre_eq_measurements.length === 0) {
            console.warn(`Skipping invalid channel data at index ${index}`);
            return;
        }

        const measurements = channel.pre_eq_measurements[0];
        const tapAbsDb = Array.isArray(measurements.tap_abs_db) ? measurements.tap_abs_db.slice() : [];
        if (!tapAbsDb.length) return;

        // Stats row
        const row = document.createElement("tr");
        row.innerHTML = `
            <td>${channel.channel_id}</td>
            <td>${(channel.frequency_hz / 1e6).toFixed(2)}</td>
            <td>${(channel.width_hz / 1e6).toFixed(2)}</td>
            <td>${channel.tx_power_dBmV}</td>
            <td>${(measurements.microreflection_level_db || 0).toFixed(2)}</td>
            <td>${(measurements.pre_mtter_db || 0).toFixed(2)}</td>
            <td>${(measurements.post_mtter_db || 0).toFixed(2)}</td>
            <td>${(measurements.mtc_db || 0).toFixed(2)}</td>
            <td>${(measurements.mtr_db || 0).toFixed(2)}</td>
            <td>${(measurements.nmter_db || 0).toFixed(2)}</td>
        `;
        tableBody.appendChild(row);

        // Chart wrapper
        const chartDiv = document.createElement("div");
        chartDiv.className = "mb-5 w-100";
        chartDiv.innerHTML = `
            <h5 class="mt-3">PreEq Tap Values for Channel: ${channel.channel_id} ${(channel.frequency_hz / 1e6).toFixed(2)} MHz (${(channel.width_hz / 1e6).toFixed(2)})</h5>
            <div class="w-100 chart-container"><div id="BarChart-${index}" class="barchart-inner"></div></div>
        `;
        channelContainer.appendChild(chartDiv);

        const el = document.getElementById(`BarChart-${index}`);

        // Ensure the inner element has non-zero height derived from the ancestor .chart-container
        let containerEl = el;
        // find the nearest .chart-container ancestor (should exist)
        while (containerEl && !containerEl.classList.contains('chart-container')) {
            containerEl = containerEl.parentElement;
        }
        // If found, use its clientHeight; otherwise use a sensible fallback
        const computedHeight = (containerEl && containerEl.clientHeight) ? containerEl.clientHeight : 400;
        if (computedHeight === 0) {
            // fallback - sometimes transient during layout, give a reasonable height
            el.style.height = '320px';
        } else {
            el.style.height = `${computedHeight}px`;
        }
        el.style.width = '100%';

        // Dispose any existing instance bound to this DOM
        try {
            const old = echarts.getInstanceByDom(el);
            if (old) echarts.dispose(old);
        } catch (e) { /* ignore */ }

        const bar = echarts.init(el);

        // Prepare data (preserve your original transformations and colors)
        const clamped = tapAbsDb.map(v => Math.max(-70, Math.min(0, v)));
        const adjusted = clamped.map(v => v + 70); // 0 -> 70 (longest), -70 -> 0 (shortest)
        bar.setOption({
            tooltip: {
                trigger: 'axis',
                axisPointer: { type: 'shadow' },
                formatter: (params) => {
                    const p = params[0];
                    const original = clamped[p.dataIndex];
                    return `${p.axisValue}<br/>Value: ${original.toFixed(2)} dB`;
                }
            },
            grid: { left: 60, right: 20, top: 30, bottom: 60 },
            xAxis: { type: 'category', data: tapAbsDb.map((_, i) => `Tap ${i+1}`), name: 'Tap', axisTick: { alignWithLabel: true }, axisLabel: { rotate: 0 } },
            yAxis: { type: 'value', name: 'Amplitude (dB)', min: 0, max: 70, interval: 10, inverse: false, axisLabel: { formatter: (v) => `${v === 70 ? 0 : '-' + (70 - v)}` } },
            series: [{ name: `TAP ABS (Channel ${channel.channel_id})`, type: 'bar', barCategoryGap: '30%', data: adjusted, itemStyle: { color: 'rgba(75,192,192,0.6)' } }]
        });

        // Force immediate resize after a short tick to allow layout to settle
        setTimeout(() => {
            try { bar.resize(); } catch (e) { /* ignore */ }
        }, 30);

        // Track instance and its DOM so we can globally resize/cleanup
        window._echartsBarInstances.push(bar);
    });

    // Insert the stats table at the beginning
    if (channelContainer.firstChild) {
        channelContainer.insertBefore(statsTable, channelContainer.firstChild);
    } else {
        channelContainer.appendChild(statsTable);
    }

    // Single global resize handler (created only once)
    if (!window._echartsBarGlobalResizeHandler) {
        window._echartsBarGlobalResizeHandler = () => {
            if (!Array.isArray(window._echartsBarInstances)) return;
            window._echartsBarInstances.forEach(inst => {
                try {
                    // keep the DOM height consistent with its ancestor .chart-container
                    const dom = inst.getDom && inst.getDom();
                    if (dom) {
                        let parentChart = dom.parentElement;
                        while (parentChart && !parentChart.classList.contains('chart-container')) {
                            parentChart = parentChart.parentElement;
                        }
                        if (parentChart && parentChart.clientHeight) {
                            dom.style.height = `${parentChart.clientHeight}px`;
                        }
                    }
                    inst.resize();
                } catch (e) { /* ignore individual errors */ }
            });
        };
        window.addEventListener('resize', window._echartsBarGlobalResizeHandler);
    }
}



// --- TDR tables ---
function getSymbolRate(widthHz) {
    switch (Math.round(widthHz)) {
        case 6400000: return 5.12; // Msym/s
        case 3200000: return 2.56;
        case 1600000: return 1.28;
        default:
            // Fallback: proportional (DOCSIS ATDMA ~0.8 of width)
            return (widthHz / 1e6) * 0.8;
    }
}

function computeDistanceMeters(distanceTaps, widthHz, nvp) {
    const c = 299792458.0;
    const symrate = getSymbolRate(widthHz); // Msym/s
    return (c * nvp / symrate / 1e6 / 2.0) * distanceTaps;
}

function renderTdrTables(data) {
    const tdrContainer = document.getElementById('TdrContainer');
    if (!tdrContainer) return;
    tdrContainer.innerHTML = '';

    const nvp = parseFloat((document.getElementById('nvpSelect') || { value: '0.83' }).value);

    // Sort by channel frequency asc
    const channels = (data.AtdmaPreEqData || []).slice().sort((a, b) => a.frequency_hz - b.frequency_hz);

    channels.forEach((channel) => {
        if (!channel || !channel.pre_eq_measurements || channel.pre_eq_measurements.length === 0) return;
        const m = channel.pre_eq_measurements[0];
        const tdr = Array.isArray(m.tdr) ? m.tdr.slice() : [];
        if (tdr.length === 0) return;

        // Sort echoes by descending amplitude (strongest first)
        tdr.sort((a, b) => (b.amplitude_in_db || 0) - (a.amplitude_in_db || 0));

        const wrapper = document.createElement('div');
        wrapper.className = 'mb-4';
        const title = document.createElement('h5');
        title.textContent = `TDR Echoes – Channel ${channel.channel_id} ${(channel.frequency_hz/1e6).toFixed(2)} MHz`;
        wrapper.appendChild(title);

        const tbl = document.createElement('table');
        tbl.className = 'table table-bordered table-striped table-sm tdr-table';
        const thead = document.createElement('thead');
        thead.innerHTML = `
            <tr>
                <th>#</th>
                <th>Echo Tap</th>
                <th>Distance (taps)</th>
                <th>Distance (m)</th>
                <th>Amplitude (dB)</th>
            </tr>`;
        tbl.appendChild(thead);
        const tbody = document.createElement('tbody');

        tdr.forEach((e, i) => {
            const tr = document.createElement('tr');
            // Store raw values to recalc later
            const distanceTaps = (typeof e.distance_taps !== 'undefined') ? e.distance_taps : (typeof e.TapDistanceToMain !== 'undefined' ? e.TapDistanceToMain : 0);
            tr.dataset.distanceTaps = distanceTaps;
            tr.dataset.widthHz = channel.width_hz;
            const distanceM = computeDistanceMeters(distanceTaps, channel.width_hz, nvp);
            const echoTap = (typeof e.echo_tap_id !== 'undefined') ? e.echo_tap_id : e.EchoTapId;
            const amp = (typeof e.amplitude_in_db !== 'undefined') ? e.amplitude_in_db : e.RefinedAmplitude;
            tr.innerHTML = `
                <td>${i+1}</td>
                <td>${echoTap}</td>
                <td class="tdr-taps">${Number(distanceTaps).toFixed(2)}</td>
                <td class="tdr-meters">${distanceM.toFixed(2)}</td>
                <td>${Number(amp).toFixed(2)}</td>
            `;
            tbody.appendChild(tr);
        });
        tbl.appendChild(tbody);
        wrapper.appendChild(tbl);
        tdrContainer.appendChild(wrapper);
    });
}

function updateTdrDistances() {
    const nvp = parseFloat((document.getElementById('nvpSelect') || { value: '0.83' }).value);
    document.querySelectorAll('#TdrContainer table.tdr-table tbody tr').forEach(tr => {
        const distanceTaps = parseFloat(tr.dataset.distanceTaps || '0');
        const widthHz = parseFloat(tr.dataset.widthHz || '0');
        const newMeters = computeDistanceMeters(distanceTaps, widthHz, nvp);
        const metersCell = tr.querySelector('.tdr-meters');
        if (metersCell) metersCell.textContent = newMeters.toFixed(2);
    });
}

// Listener is attached from main.js after page load
