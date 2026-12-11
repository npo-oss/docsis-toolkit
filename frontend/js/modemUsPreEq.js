// modemUsPreEq.js
// Combines OFDMA + ATDMA upstream pre-equalization data into a shared chart.

// Fetch both OFDMA + ATDMA upstream data and render the combined chart.
function fetchModemUsPreEq(modemId) {
    const chartContainerId = "UsPreEqChartContainer";
    modemUi.loadStatus(modemId, { tableId: "UsPreEqStatusTable" })
        .then(() => {
            modemUi.showSpinner(chartContainerId);
            return Promise.all([
                api.getOfdmaPreEq(modemId),
                api.getAtdmaPreEq(modemId)
            ])
                .then(([ofdmaData, atdmaData]) => {
                    modemUi.ensureCanvas(chartContainerId, "UsPreEqChart");
                    createUsPreEqChart(ofdmaData, atdmaData);
                })
                .catch((error) => {
                    if (window.api && window.api.isAbort && window.api.isAbort(error)) return;
                    console.error('Error fetching Upstream PreEq data:', error);
                    modemUi.renderError(chartContainerId, 'Error fetching Upstream PreEq data. Please try again.', error);
                });
        })
        .catch((error) => {
            if (window.api && window.api.isAbort && window.api.isAbort(error)) return;
            console.error('Error fetching modem status:', error);
        });
}

// Create and render a combined Upstream PreEq chart with range selection.
function createUsPreEqChart(ofdmaData, atdmaData) {
    const canvas = document.getElementById("UsPreEqChart");
    if (!canvas || !window.charts) return;

    const datasets = [];

    // Add OFDMA data to the datasets
    if (ofdmaData.OfdmaPreEqData && Array.isArray(ofdmaData.OfdmaPreEqData)) {
        ofdmaData.OfdmaPreEqData.forEach((channel, index) => {
            const measurements = channel.measurements || [];
            const points = window.charts.mapPoints(measurements, {
                map: (point) => ({ x: point.f, y: (point.a || 0) + 6 })
            });

            datasets.push(window.charts.lineDataset({
                label: `OFDMA Amplitude (dBmV) - Channel ${index}`,
                points,
                borderColor: 'rgba(75, 192, 192, 1)',
                backgroundColor: 'rgba(75, 192, 192, 0.1)',
                fill: false,
                yAxisID: 'yAmplitude'
            }));
        });
    }

    // Add ATDMA data to the datasets
    if (atdmaData.AtdmaPreEqData && Array.isArray(atdmaData.AtdmaPreEqData)) {
        atdmaData.AtdmaPreEqData.forEach((channel, index) => {
            const measurements = (channel.pre_eq_measurements && channel.pre_eq_measurements[0] && channel.pre_eq_measurements[0].fft_values) || [];
            const points = window.charts.mapPoints(measurements, { x: 'freq_in_MHz', y: 'amplitude' });

            datasets.push(window.charts.lineDataset({
                label: `ATDMA Amplitude (dBmV) - Channel ${index}`,
                points,
                borderColor: 'rgba(255, 99, 132, 1)',
                backgroundColor: 'rgba(255, 99, 132, 0.1)',
                fill: false,
                yAxisID: 'yAmplitude'
            }));
        });
    }

    const bounds = window.charts.findBounds(datasets);

    window.charts.renderLineChart(canvas, datasets, {
        options: {
            scales: {
                x: {
                    type: 'linear',
                    title: {
                        display: true,
                        text: 'Frequency (MHz)'
                    },
                    ticks: {
                        callback: value => `${value} MHz`
                    }
                },
                yAmplitude: {
                    position: 'left',
                    title: {
                        display: true,
                        text: 'Amplitude (dBmV)'
                    }
                }
            },
            plugins: {
                tooltip: {
                    callbacks: {
                        label: function(tooltipItem) {
                            const value = tooltipItem.raw.y.toFixed(2);
                            const label = tooltipItem.dataset.label;
                            return `${label}: ${value} dBmV`;
                        }
                    }
                }
            }
        },
        rangeSelection: bounds.x ? { resetTo: bounds.x } : true
    });
}

// Listener is attached from main.js after page load
