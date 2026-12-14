// modemOfdmMer.js
// Renders downstream OFDM MER charts alongside modem status details.

// Load modem status, fetch MER data, and render the combined chart view.
function fetchModemOfdmMer(modemId) {
    const chartContainerId = "ofdmMerChartContainer";
    modemUi.showSpinner(chartContainerId);
    modemUi.loadStatus(modemId, { tableId: "ofdmMerStatusTable" })
        .then(() => {
            return api.getOfdmMer(modemId)
                .then((ofdmMerData) => {
                    const rows = ofdmMerData.channels;
                    const errors = rows.filter(r => r.error).map(r => `Interface ${r.ifindex}: ${r.error}`);
                    if (ofdmMerData.unavailable) errors.push(ofdmMerData.unavailable);
                    const channels = rows.filter(r => r.data).map(r => r.data);
                    if (!channels.length) {
                        modemUi.renderError(chartContainerId, errors.join(' · '));
                        return;
                    }
                    modemUi.ensureCanvas(chartContainerId, 'ofdmMerChart');
                    createOfdmMerChart('ofdmMerChart', channels);
                    if (errors.length) document.getElementById(chartContainerId).prepend(errors.join(' · '));
                })
                .catch((error) => {
                    if (window.api && window.api.isAbort && window.api.isAbort(error)) return;
                    console.error('Error fetching OFDM MER data:', error);
                    modemUi.renderError(chartContainerId, 'Error fetching OFDM MER data. Please try again.', error);
                });
        })
        .catch((error) => {
            if (window.api && window.api.isAbort && window.api.isAbort(error)) return;
            modemUi.renderError(chartContainerId, 'Could not read modem status.', error);
        });
}

// Create a single OFDM MER chart with all channels represented.
function createOfdmMerChart(chartId, ofdmMerData) {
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
        points: window.charts.mapPoints(channel.ofdm_rxmer_points || [], { x: 'mhz', y: 'mer_db' }),
        borderColor: "rgba(75, 192, 192, 1)",
        backgroundColor: gradient || "rgba(75, 192, 192, 0.1)",
        fill: "start",
    }));

    const bounds = window.charts.findBounds(datasets);

    window.charts.renderLineChart(canvas, datasets, {
        options: {
            plugins: {
                tooltip: {
                    callbacks: {
                        label: function (tooltipItem) {
                            return `Frequency: ${tooltipItem.raw.x.toFixed(2)} MHz, MER: ${tooltipItem.raw.y.toFixed(2)} dB`;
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
                    title: { display: true, text: "Frequency (MHz)" },
                    precision: 0,
                    ticks: {
                        stepSize: 10,
                        callback: value => `${value} MHz`
                    }
                },
                y: {
                    title: { display: true, text: "MER (dB)" },
                    suggestedMin: 40,
                    suggestedMax: 46,
                    max: 50
                },
            },
        },
        rangeSelection: bounds.x ? { resetTo: bounds.x } : true
    });
}

// Listener is attached from main.js after page load
