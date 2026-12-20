function renderRxMer(data) {
    const channels = data.channels.filter(row => row.data).map(row => row.data);
    if (!channels.length) return;
    modemUi.ensureCanvas('ofdmMerChartContainer', 'ofdmMerChart');
    const plc = channels.map(channelSummary);
    createOfdmMerChart('ofdmMerChart', channels, plc);
    renderSummaryTable(plc);
}

// Channel span (centres of the first and last captured subcarrier), MER extremes over measurable tones, and the
// PLC block and statistics from plc_block_start_hz, the centre of the lowest subcarrier of the 6 MHz block
// (CM-OSSI I27 F.3.2.3.2.11). The 400 kHz PLC starts 2.8 MHz above it. Points are placed by subcarrier index,
// ranges include the lower and exclude the upper bound. Missing tones are absent from the points; 0 dB counts.
function channelSummary(ch) {
    const sp = ch.subcarrier_spacing_khz * 1000;
    const zero = Math.round(ch.subcarrier_zero_frequency_mhz * 1e6);
    const first = ch.first_active_subcarrier_index;
    const mers = (ch.ofdm_rxmer_points || []).map(p => p.mer_db);
    const out = { channelId: ch.channel_id, startMhz: (zero + first * sp) / 1e6,
        endMhz: (zero + (first + ch.ofdm_rxmer_data_length - 1) * sp) / 1e6, merMean: ch.ofdm_rxmer_mean_db ?? null,
        merMin: mers.length ? mers.reduce((a, b) => Math.min(a, b)) : null,
        merMax: mers.length ? mers.reduce((a, b) => Math.max(a, b)) : null,
        plcMean: null, plcMin: null, delta: null, blockMean: null };
    if (ch.plc_block_start_hz == null) return out;
    const k0 = Math.round((ch.plc_block_start_hz - zero) / sp);
    const p0 = k0 + 2.8e6 / sp, p1 = p0 + 400e3 / sp, b1 = k0 + 6e6 / sp;
    const block = [], plc = [];
    (ch.ofdm_rxmer_points || []).forEach(({ index, mer_db }) => {
        if (index < k0 || index >= b1) return;
        block.push(mer_db);
        if (index >= p0 && index < p1) plc.push(mer_db);
    });
    const mean = v => v.length ? v.reduce((a, b) => a + b, 0) / v.length : null;
    const mhz = ch.plc_block_start_hz / 1e6;
    Object.assign(out, { block: [mhz, mhz + 6], plc: [mhz + 2.8, mhz + 3.2], plcMean: mean(plc),
        plcMin: plc.length ? Math.min(...plc) : null, blockMean: mean(block) });
    if (out.plcMean != null && out.merMean != null) out.delta = out.plcMean - out.merMean;
    return out;
}

// function declarations: the page loads this script again on every visit, a second const would throw
function fmtDb(v) { return v == null ? '—' : v.toFixed(2); }
function plcRange(s) { return `${s.plc[0].toFixed(1)}–${s.plc[1].toFixed(1)} MHz`; }

// Widens [min, max] outwards to multiples of a 1-2-5 step (about 20 steps across, a few MHz of padding), so the axis ends on round MHz.
function niceRange(min, max) {
    if (!(max > min)) return { min, max };
    const raw = (max - min) / 20, mag = 10 ** Math.floor(Math.log10(raw));
    const step = [1, 2, 5, 10].find(m => m * mag >= raw) * mag;
    const snap = (v, round) => +(round(v / step) * step).toFixed(6); // toFixed drops float noise such as 652.2000000001
    return { min: snap(min, Math.floor), max: snap(max, Math.ceil) };
}

// Breaks the line where the subcarrier index jumps, so excluded and unmeasurable tones stay gaps.
function merPoints(points) {
    const out = [];
    points.forEach((p, i) => {
        if (i && p.index !== points[i - 1].index + 1) out.push({ x: p.mhz, y: null });
        out.push({ x: p.mhz, y: p.mer_db });
    });
    return out;
}

function plcLines(s) {
    return [`PLC ${plcRange(s)}`, `Mean PLC MER: ${fmtDb(s.plcMean)} dB`, `Minimum PLC MER: ${fmtDb(s.plcMin)} dB`,
        `PLC vs channel: ${fmtDb(s.delta)} dB`, `Mean 6 MHz MER: ${fmtDb(s.blockMean)} dB`];
}

function renderSummaryTable(plc) {
    const box = document.getElementById('ofdmMerPlcSummary');
    if (!box) return;
    box.innerHTML = '';
    const el = (tag, text, attrs = {}) => dom.el(tag, { text, attrs });
    const table = dom.el('table', { className: 'table table-sm table-bordered small align-middle' });
    const head = el('tr');
    ['Channel ID', 'Frequency range', 'Mean MER (dB)', 'Minimum MER (dB)', 'Maximum MER (dB)', 'PLC range', 'Mean PLC MER (dB)', 'Minimum PLC MER (dB)', 'PLC vs channel (dB)', 'Mean 6 MHz MER (dB)']
        .forEach(h => head.appendChild(el('th', h, { scope: 'col' })));
    table.appendChild(el('thead')).appendChild(head);
    const body = table.appendChild(el('tbody'));
    plc.forEach(s => {
        const tr = body.appendChild(el('tr'));
        tr.appendChild(el('th', String(s.channelId), { scope: 'row' }));
        [`${s.startMhz.toFixed(3)}–${s.endMhz.toFixed(3)} MHz`, fmtDb(s.merMean), fmtDb(s.merMin), fmtDb(s.merMax)]
            .forEach(v => tr.appendChild(el('td', v)));
        if (!s.block) {
            tr.appendChild(el('td', 'PLC position unavailable', { colspan: '5' }));
            return;
        }
        [plcRange(s), fmtDb(s.plcMean), fmtDb(s.plcMin), fmtDb(s.delta), fmtDb(s.blockMean)]
            .forEach(v => tr.appendChild(el('td', v)));
    });
    box.appendChild(table);
}

// Shades each channel's 6 MHz PLC block and the PLC itself behind the curves, in data coordinates so zoom keeps them aligned.
function plcBandsPlugin(plc) {
    return {
        id: 'plcBands',
        // the cursor, not the nearest point, decides the band: a block may have no measurable tone
        beforeEvent: (chart, { event }) => { chart.$plcMhz = event.type === 'mouseout' ? null : chart.scales.x?.getValueForPixel(event.x); },
        beforeDatasetsDraw: (chart) => {
            const { ctx, chartArea: a, scales: { x } } = chart;
            if (!a || !x) return;
            ctx.save();
            ctx.beginPath();
            ctx.rect(a.left, a.top, a.right - a.left, a.bottom - a.top);
            ctx.clip();
            plc.filter(s => s.block).forEach(s => {
                const [b0, b1, p0, p1] = [...s.block, ...s.plc].map(v => x.getPixelForValue(v));
                ctx.fillStyle = 'rgba(255, 193, 7, 0.15)';
                ctx.fillRect(b0, a.top, b1 - b0, a.bottom - a.top);
                ctx.fillStyle = 'rgba(255, 152, 0, 0.45)';
                ctx.fillRect(p0, a.top, p1 - p0, a.bottom - a.top);
                ctx.fillStyle = 'rgba(120, 70, 0, 0.9)';
                ctx.font = 'bold 11px sans-serif';
                ctx.textAlign = 'center';
                ctx.fillText('PLC', (p0 + p1) / 2, a.top + 12);
            });
            ctx.restore();
        },
    };
}

// Create a single OFDM MER chart with all channels represented.
function createOfdmMerChart(chartId, ofdmMerData, plc) {
    const canvas = document.getElementById(chartId);
    if (!canvas || !window.charts) return;
    const ctx = canvas.getContext("2d");
    if (!ctx) return;

    const gradient = window.charts.createVerticalGradient(ctx, [
        { offset: 0, color: "rgba(75, 192, 192, 0.01)" },
        { offset: 0.5, color: "rgba(75, 192, 192, 0.1)" },
    ]);

    const datasets = (ofdmMerData || []).map((channel) => window.charts.lineDataset({
        label: `Channel ${channel.channel_id} (${channel.subcarrier_zero_frequency_mhz} MHz)`,
        points: merPoints(channel.ofdm_rxmer_points || []),
        borderColor: "rgba(75, 192, 192, 1)",
        backgroundColor: gradient || "rgba(75, 192, 192, 0.1)",
        fill: "start",
    }));

    const span = niceRange(Math.min(...plc.map(s => s.startMhz)), Math.max(...plc.map(s => s.endMhz)));

    window.charts.renderLineChart(canvas, datasets, {
        options: {
            plugins: {
                tooltip: {
                    // nearest, not index: channels differ in length, so index mode pairs unrelated frequencies
                    mode: 'nearest', intersect: false, axis: 'x',
                    callbacks: {
                        label: function (tooltipItem) {
                            return `Frequency: ${tooltipItem.raw.x.toFixed(2)} MHz, MER: ${fmtDb(tooltipItem.raw.y)} dB`;
                        },
                        afterBody: (items) => {
                            const f = items[0]?.chart.$plcMhz;
                            const s = plc.find(p => p.block && f >= p.block[0] && f < p.block[1]);
                            return s ? [`Channel ${s.channelId}`, ...plcLines(s)] : [];
                        },
                    },
                },
                title: {
                    display: true,
                    text: "OFDM Downstream MER",
                    font: { size: 18, weight: "bold" },
                },
            },
            scales: {
                x: {
                    type: "linear",
                    min: span.min,
                    max: span.max,
                    title: { display: true, text: "Frequency (MHz)" },
                    ticks: { includeBounds: false, callback: value => `${value} MHz` } // no extra label at an edge off the tick spacing
                },
                y: {
                    title: { display: true, text: "MER (dB)" },
                    suggestedMin: 40,
                    suggestedMax: 46,
                    max: 50
                },
            },
        },
        plugins: [plcBandsPlugin(plc)],
        rangeSelection: { resetTo: span, snap: niceRange }
    });
}

// Listener is attached from main.js after page load

window.ofdmMer = { channelSummary, merPoints, niceRange };
