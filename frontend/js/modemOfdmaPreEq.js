// Function to dynamically load Chart.js
function loadChartJs(callback) {
    const script = document.createElement('script');
    script.src = "https://cdn.jsdelivr.net/npm/chart.js";
    script.onload = callback;
    document.head.appendChild(script);
}

// Function to fetch and display OFDMA PreEq status and spectrum data
function fetchModemOfdmaPreEq(event) {
    event.preventDefault();

    const modemId = document.getElementById('modemId').value.trim();
    if (!modemId) {
        alert("Please enter a valid Modem ID.");
        return;
    }

    const statusUrl = `/api/modem/${modemId}/status`;
    const ofdmaPreEqUrl = `/api/modem/${modemId}/ofdmapreeq`;

    const OfdmaPreEqStatusTable = document.getElementById("OfdmaPreEqStatusTable");
    const OfdmaPreEqChartContainer = document.getElementById("OfdmaPreEqChartContainer");
    OfdmaPreEqStatusTable.innerHTML = ""; // Clear previous content

    // Fetch and populate modem status table
    fetch(statusUrl, { method: 'POST' })
        .then(response => response.json())
        .then(data => {
            function escapeHtml(unsafe) {
                return unsafe.replace(/&/g, "&amp;")
                             .replace(/</g, "&lt;")
                             .replace(/>/g, "&gt;")
                             .replace(/"/g, "&quot;")
                             .replace(/'/g, "&#039;");
            }

            OfdmaPreEqStatusTable.innerHTML = `
                <tr><th>Modem ID</th><td>${escapeHtml(data.modem_id)}</td></tr>
                <tr><th>CM MAC</th><td>${escapeHtml(data.cm_mac)}</td></tr>
                <tr><th>sysDescr</th><td>${escapeHtml(data.sysDescr)}</td></tr>
                <tr><th>mac-domain</th><td>${escapeHtml(data['mac-domain'])}</td></tr>
                <tr><th>Version</th><td>${escapeHtml(data.docsIfDocsisBaseCapability)}</td></tr>
            `;

            // Display a loading spinner while fetching spectrum data
            OfdmaPreEqChartContainer.innerHTML = "<div class='spinner-border text-primary' role='status'><span class='sr-only'>Loading...</span></div>";

            // Fetch OFDMA PreEq data and display chart
            fetch(ofdmaPreEqUrl, { method: 'POST' })
                .then(response => response.json())
                .then(ofdmaPreEqData => {
                    // Remove spinner and display chart
                    OfdmaPreEqChartContainer.innerHTML = '<canvas id="OfdmaPreEqChart"></canvas>';
                    loadChartJs(() => createSpectrumChart(ofdmaPreEqData));
                })
                .catch(error => {
                    console.error('Error fetching OFDMA PreEq data:', error);
                    OfdmaPreEqChartContainer.innerHTML = "<p class='text-danger'>Error fetching OFDMA PreEq data. Please try again.</p>";
                });
        })
        .catch(error => {
            console.error('Error fetching modem status:', error);
            OfdmaPreEqStatusTable.innerHTML = "<p class='text-danger'>Error fetching modem status. Please try again.</p>";
        });
}

function createSpectrumChart(data) {
    const ctx = document.getElementById("OfdmaPreEqChart").getContext("2d");

    // Prepare datasets for all channels
    const datasets = [];

    // Loop through each OFDMA channel in the response and add datasets for Amplitude and Phase
    if (!data.OfdmaPreEqData || !Array.isArray(data.OfdmaPreEqData)) {
        console.error("Invalid data structure: OfdmaPreEqData is not an array.");
        return;
    }

    const allMeasurements = [];

    data.OfdmaPreEqData.forEach((channel, index) => {
        if (!channel || !channel.measurements) {
            console.warn(`Skipping invalid or missing channel data at index ${index}`);
            return;
        }

        const channelName = `ofdma${index}`;
        const measurements = channel.measurements;
        allMeasurements.push(measurements);

        const frequencies = measurements.map(point => point.f);
        const amplitudes = measurements.map(point => point.a);
        const phases = measurements.map(point => point.p);

        // Add Amplitude dataset for this channel
        datasets.push({
            label: `Amplitude (dBmV) - ${channelName}`,
            data: frequencies.map((f, i) => ({ x: f, y: amplitudes[i] })), // Frequency as x-axis
            borderColor: 'rgba(75, 192, 192, 1)',
            backgroundColor: 'rgba(75, 192, 192, 0.1)',
            fill: false,
            borderWidth: 1,
            tension: 0.4,
            pointRadius: 0,
            yAxisID: 'yAmplitude'
        });

        // Add Phase dataset for this channel
        datasets.push({
            label: `Phase (radians) - ${channelName}`,
            data: frequencies.map((f, i) => ({ x: f, y: phases[i] })), // Frequency as x-axis
            borderColor: 'rgba(255, 99, 132, 1)',
            backgroundColor: 'rgba(255, 99, 132, 0.1)',
            fill: false,
            borderWidth: 1,
            tension: 0.4,
            pointRadius: 0,
            yAxisID: 'yPhase'
        });
    });

    // Variables for range selection
    let isSelecting = false;
    let selectionStartX = 0;
    let selectionEndX = 0;

    // Create the chart with combined datasets
    const chart = new Chart(ctx, {
        type: 'line',
        data: {
            datasets: datasets
        },
        options: {
            responsive: true,
            maintainAspectRatio: false,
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
                rangeSelectionHighlight: {
                    beforeDraw: (chart) => {
                        const { ctx, chartArea: { top, bottom } } = chart;
                        if (isSelecting) {
                            const startX = Math.min(selectionStartX, selectionEndX);
                            const endX = Math.max(selectionStartX, selectionEndX);
                            ctx.save();
                            ctx.fillStyle = 'rgba(0, 123, 255, 0.3)';
                            ctx.fillRect(startX, top, endX - startX, bottom - top);
                            ctx.restore();
                        }
                    }
                }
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
        }
    });

    // Function to update chart with the selected range
    function updateChartRange() {
        const xScale = chart.scales.x;
        const minFreq = xScale.getValueForPixel(selectionStartX);
        const maxFreq = xScale.getValueForPixel(selectionEndX);

        chart.options.scales.x.min = Math.min(minFreq, maxFreq);
        chart.options.scales.x.max = Math.max(minFreq, maxFreq);
        chart.update();
    }

    // Range selection event listeners
    const canvas = chart.canvas;

    canvas.addEventListener('mousedown', (event) => {
        isSelecting = true;
        selectionStartX = event.offsetX;
        selectionEndX = selectionStartX;
        chart.update();
    });

    canvas.addEventListener('mousemove', (event) => {
        if (isSelecting) {
            selectionEndX = event.offsetX;
            chart.update();
        }
    });

    canvas.addEventListener('mouseup', () => {
        if (isSelecting) {
            isSelecting = false;
            updateChartRange();
        }
    });

    // Double-click to reset the zoom
    canvas.addEventListener('dblclick', () => {
        chart.options.scales.x.min = Math.min(...datasets.flatMap(d => d.data.map(p => p.x)));
        chart.options.scales.x.max = Math.max(...datasets.flatMap(d => d.data.map(p => p.x)));
        chart.update();
    });
}






// Initialize the form submission listener
document.getElementById("modemForm").addEventListener("submit", fetchModemOfdmaPreEq);
