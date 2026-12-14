async function fetchModemOfdmConstellation(modemId) {
    const container = document.getElementById('OfdmConstellationChartContainer');
    const select = document.getElementById('modulationOffset');
    if (!container || select.disabled) return;
    const offset = Number(select.value);
    const controls = [select, ...document.querySelectorAll('#modemForm input, #modemForm button[type=submit]')];
    controls.forEach(el => { el.disabled = true; });
    history.replaceState(null, '', `#/modem/${encodeURIComponent(modemId)}/ofdm-constellation`);
    modemUi.showSpinner(container);
    try {
        await modemUi.loadStatus(modemId, { tableId: 'OfdmConstellationStatusTable' });
        if (!container.isConnected) return;
        const result = await api.getOfdmConst(modemId, offset);
        if (!container.isConnected) return;
        container.replaceChildren();
        renderOfdmConstellationCharts(container, result);
    } catch (error) {
        if (!api.isAbort(error)) modemUi.renderError(container, 'Constellation capture failed.', error);
    } finally {
        controls.forEach(el => { el.disabled = false; });
    }
}

function renderOfdmConstellationCharts(container, result) {
    if (!result.channels.length) {
        container.textContent = result.unavailable || 'No eligible OFDM channel.';
        return;
    }
    // DOCS-IF31-MIB DsOfdmModulationType, as reported in the capture file.
    const names = [null, 'Other', 'Zero valued', 'QPSK', '16-QAM', '64-QAM', '128-QAM',
        '256-QAM', '512-QAM', '1024-QAM', '2048-QAM', '4096-QAM', '8192-QAM', '16384-QAM'];
    result.channels.forEach(({ ifindex, data, error }) => {
        const card = document.createElement('section');
        card.className = 'card col-md-4';
        const title = document.createElement('h6');
        title.className = 'card-header';
        title.textContent = `Offset ${result.modulation_order_offset} · Interface ${ifindex}`;
        card.append(title);
        container.append(card);
        if (error) {
            const message = document.createElement('p');
            message.className = 'text-danger p-2';
            message.textContent = error;
            card.append(message);
            return;
        }
        const order = names[data.modulation_order] || `Unknown order (${data.modulation_order})`;
        title.textContent += ` · Channel ${data.ds_channel_id} · ${order}`;
        const canvas = document.createElement('canvas');
        card.append(canvas);
        renderConstellationChart(canvas, data.constellation_points.map(p => ({ x: p.real, y: p.imag })));
    });
}

function renderConstellationChart(canvas, points) {
    const ctx = canvas.getContext("2d");
    new Chart(ctx, {
        type: "scatter",
        data: {
            datasets: [{
                label: "Constellation Points",
                data: points,
                pointBackgroundColor: "rgba(255, 255, 0, 0.5)", // Yellow points with slight transparency
                pointRadius: 2,
                pointBorderWidth: 0,
                showLine: false
            }]
        },
        options: {
            responsive: true,
            maintainAspectRatio: true,
            aspectRatio: 1, // Force square chart
            plugins: {
                legend: { display: false },
                tooltip: { enabled: false } // Disable tooltips
            },
            scales: {
                x: {
                    display: false // No axis text
                },
                y: {
                    display: false // No axis text
                }
            },
            layout: {
                padding: 0 // No extra padding
            },
            backgroundColor: "black" // Set chart background to black
        },
        plugins: [{
            id: "customBackgroundColor",
            beforeDraw: (chart) => {
                const { ctx, chartArea } = chart;
                ctx.save();
                ctx.fillStyle = "black"; // Black background
                ctx.fillRect(chartArea.left, chartArea.top, chartArea.width, chartArea.height);
                ctx.restore();
            }
        }]
    });
}
