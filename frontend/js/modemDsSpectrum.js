// modemDsSpectrum.js
// Fetches modem downstream spectrum data and renders the status table plus chart.

// Fetch modem status, load spectrum data, and render the downstream chart.
function fetchModemDsSpectrum(modemId) {
    const chartContainerId = "dsSpectrumChartContainer";
    modemUi.showSpinner(chartContainerId);
    modemUi.loadStatus(modemId, { tableId: "dsSpectrumStatusTable" })
        .then(() => {
            return api.getSpectrum(modemId)
                .then((spectrumData) => {
                    const combinedSpectrumData = [];
                    (spectrumData.spectrum_analysis_data || []).forEach((analysis) => {
                        if (Array.isArray(analysis.spectrum_data)) {
                            combinedSpectrumData.push(...analysis.spectrum_data);
                        }
                    });
                    modemUi.ensureCanvas(chartContainerId, "dsSpectrumChart");
                    createSpectrumChart({
                        modem_id: spectrumData.modem_id,
                        spectrum_data: combinedSpectrumData,
                    });
                })
                .catch((error) => {
                    if (window.api && window.api.isAbort && window.api.isAbort(error)) return;
                    console.error('Error fetching DS Spectrum data:', error);
                    modemUi.renderError(chartContainerId, 'Error fetching DS Spectrum data. Please try again.', error);
                });
        })
        .catch((error) => {
            if (window.api && window.api.isAbort && window.api.isAbort(error)) return;
            modemUi.renderError(chartContainerId, 'Could not read modem status.', error);
        });
}

// Draw the DS spectrum chart using the shared chart helpers.
function createSpectrumChart(data) {
    const canvas = document.getElementById("dsSpectrumChart");
    if (!canvas || !window.charts) return;

    const ctx = canvas.getContext("2d");
    if (!ctx) return;

    const points = (data.spectrum_data || []).map(point => ({ x: point.mhz, y: point.dbmv }));
    const gradient = window.charts.createVerticalGradient(ctx, [
        { offset: 0, color: 'rgba(75, 192, 192, 0.01)' },
        { offset: 0.5, color: 'rgba(75, 192, 192, 0.1)' },
    ]);

    const dataset = window.charts.lineDataset({
        label: 'Power (dBmV)',
        points,
        borderColor: 'rgba(75, 192, 192, 1)',
        backgroundColor: gradient || 'rgba(75, 192, 192, 0.1)',
        fill: 'start',
    });

    window.charts.renderLineChart(canvas, [dataset], {
        options: {
            plugins: {
                tooltip: {
                    enabled: true,
                    mode: 'index',
                    intersect: false
                }
            },
            scales: {
                x: {
                    title: {
                        display: true,
                        text: 'Frequency (MHz)'
                    },
                    type: 'linear',
                    min: 100,
                    max: 1225,
                    precision: 0,
                    ticks: {
                        stepSize: 100,
                        callback: value => `${value} MHz`
                    }
                },
                y: {
                    title: {
                        display: true,
                        text: 'Power (dBmV)'
                    },
                    suggestedMin: -30,
                    suggestedMax: 10
                }
            }
        },
        rangeSelection: { resetTo: { min: 100, max: 1225 } }
    });
}





// Listener is attached from main.js after page load
