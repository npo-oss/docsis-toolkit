// modemOfdmaPreEq.js
// Displays OFDMA upstream pre-equalization status and dual-axis charts.

// Fetch modem status, then retrieve OFDMA pre-eq data and render charts.
function fetchModemOfdmaPreEq(modemId) {
    const chartContainerId = "OfdmaPreEqChartContainer";
    modemUi.loadStatus(modemId, { tableId: "OfdmaPreEqStatusTable" })
        .then(() => {
            modemUi.showSpinner(chartContainerId);
            return api.getOfdmaPreEq(modemId)
                .then((ofdmaPreEqData) => {
                    modemUi.ensureCanvas(chartContainerId, "OfdmaPreEqChart");
                    createSpectrumChart(ofdmaPreEqData);
                })
                .catch((error) => {
                    console.error('Error fetching OFDMA PreEq data:', error);
                    modemUi.renderError(chartContainerId, 'Error fetching OFDMA PreEq data. Please try again.');
                });
        })
        .catch((error) => {
            console.error('Error fetching modem status:', error);
        });
}

// Render both amplitude and phase lines for all OFDMA channels.
function createSpectrumChart(data) {
    const canvas = document.getElementById("OfdmaPreEqChart");
    if (!canvas || !window.charts) return;

    if (!data.OfdmaPreEqData || !Array.isArray(data.OfdmaPreEqData)) {
        console.error("Invalid data structure: OfdmaPreEqData is not an array.");
        return;
    }

    const datasets = [];
    const allMeasurements = [];

    data.OfdmaPreEqData.forEach((channel, index) => {
        if (!channel || !channel.measurements) {
            console.warn(`Skipping invalid or missing channel data at index ${index}`);
            return;
        }

        const channelName = `ofdma${index}`;
        const measurements = channel.measurements;
        allMeasurements.push(measurements);

        const amplitudePoints = window.charts.mapPoints(measurements, { x: 'f', y: 'a' });
        const phasePoints = window.charts.mapPoints(measurements, { x: 'f', y: 'p' });

        datasets.push(window.charts.lineDataset({
            label: `Amplitude (dBmV) - ${channelName}`,
            points: amplitudePoints,
            borderColor: 'rgba(75, 192, 192, 1)',
            backgroundColor: 'rgba(75, 192, 192, 0.1)',
            fill: false,
            yAxisID: 'yAmplitude'
        }));

        datasets.push(window.charts.lineDataset({
            label: `Phase (radians) - ${channelName}`,
            points: phasePoints,
            borderColor: 'rgba(255, 99, 132, 1)',
            backgroundColor: 'rgba(255, 99, 132, 0.1)',
            fill: false,
            yAxisID: 'yPhase'
        }));
    });

    const bounds = window.charts.findBounds(datasets);

    window.charts.renderLineChart(canvas, datasets, {
        options: {
            plugins: {
                tooltip: {
                    callbacks: {
                        label: function(tooltipItem) {
                            const datasetIndex = tooltipItem.datasetIndex;
                            const dataIndex = tooltipItem.dataIndex;
                            const channelIndex = Math.floor(datasetIndex / 2);
                            const measurements = allMeasurements[channelIndex];

                            if (!measurements) return "Data not available";

                            const subcarrierIndex = measurements[dataIndex].i;
                            const value = tooltipItem.raw.y.toFixed(2);
                            const label = tooltipItem.dataset.label;
                            return [
                                `Frequency: ${tooltipItem.raw.x.toFixed(2)} MHz`,
                                `${label}: ${value}`,
                                `Subcarrier Index: ${subcarrierIndex}`
                            ];
                        }
                    }
                },
            },
            scales: {
                x: {
                    title: {
                        display: true,
                        text: 'Frequency (MHz)'
                    },
                    type: 'linear',
                    ticks: {
                        callback: value => `${value} MHz`,
                        count: 10,
                        precision: 0
                    }
                },
                yAmplitude: {
                    position: 'left',
                    title: {
                        display: true,
                        text: 'Amplitude (dBmV)'
                    }
                },
                yPhase: {
                    position: 'right',
                    title: {
                        display: true,
                        text: 'Phase (radians)'
                    },
                    min: -Math.PI,
                    max: Math.PI,
                    ticks: {
                        stepSize: 1
                    }
                }
            }
        },
        rangeSelection: bounds.x ? { resetTo: bounds.x } : true
    });
}






// Listener is attached from main.js after page load
