// Function to dynamically load Chart.js
function loadChartJs(callback) {
    const script = document.createElement('script');
    script.src = "https://cdn.jsdelivr.net/npm/chart.js";
    script.onload = callback;
    document.head.appendChild(script);
}

// Function to fetch and display combined Upstream PreEq status and spectrum data
function fetchModemUsPreEq(event) {
    event.preventDefault();

    const modemId = document.getElementById('modemId').value.trim();
    if (!modemId) {
        alert("Please enter a valid Modem ID.");
        return;
    }
    updateUrlWithModemID(modemId);

    const statusUrl = `/api/modem/${modemId}/status`;
    const ofdmaPreEqUrl = `/api/modem/${modemId}/ofdmapreeq`;
    const atdmaPreEqUrl = `/api/modem/${modemId}/atdmapreeq`;

    const UsPreEqStatusTable = document.getElementById("UsPreEqStatusTable");
    const UsPreEqChartContainer = document.getElementById("UsPreEqChartContainer");
    UsPreEqStatusTable.innerHTML = ""; // Clear previous content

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

            UsPreEqStatusTable.innerHTML = `
                <tr><th>Modem ID</th><td>${escapeHtml(data.modem_id)}</td></tr>
                <tr><th>CM MAC</th><td>${escapeHtml(data.cm_mac)}</td></tr>
                <tr><th>sysDescr</th><td>${escapeHtml(data.sysDescr)}</td></tr>
                <tr><th>CMTS</th><td>${escapeHtml(data.cmts_hostname)}</td></tr>
                <tr><th>Mac-Domain Interface</th><td>${escapeHtml(data.cmts_md_name)}</td></tr>
                <tr><th>US Channel</th><td>${escapeHtml(data.cmts_us_name)}</td></tr>
                <tr><th>Version</th><td>${escapeHtml(data.docsIfDocsisBaseCapability)}</td></tr>
            `;

            // Display a loading spinner while fetching spectrum data
            UsPreEqChartContainer.innerHTML = "<div class='spinner-border text-primary' role='status'><span class='sr-only'>Loading...</span></div>";

            // Fetch both OFDMA and ATDMA PreEq data and display chart
            Promise.all([
                fetch(ofdmaPreEqUrl, { method: 'POST' }).then(response => response.json()),
                fetch(atdmaPreEqUrl, { method: 'POST' }).then(response => response.json())
            ])
                .then(([ofdmaData, atdmaData]) => {
                    // Remove spinner and display chart
                    UsPreEqChartContainer.innerHTML = '<canvas id="UsPreEqChart"></canvas>';
                    loadChartJs(() => createUsPreEqChart(ofdmaData, atdmaData));
                })
                .catch(error => {
                    console.error('Error fetching Upstream PreEq data:', error);
                    UsPreEqChartContainer.innerHTML = "<p class='text-danger'>Error fetching Upstream PreEq data. Please try again.</p>";
                });
        })
        .catch(error => {
            console.error('Error fetching modem status:', error);
            UsPreEqStatusTable.innerHTML = "<p class='text-danger'>Error fetching modem status. Please try again.</p>";
        });
}

// Function to create and render a combined Upstream PreEq chart with range selection
function createUsPreEqChart(ofdmaData, atdmaData) {
    const ctx = document.getElementById("UsPreEqChart").getContext("2d");
    const datasets = [];

    // Add OFDMA data to the datasets
    if (ofdmaData.OfdmaPreEqData && Array.isArray(ofdmaData.OfdmaPreEqData)) {
        ofdmaData.OfdmaPreEqData.forEach((channel, index) => {
            const measurements = channel.measurements || [];
            const frequencies = measurements.map(point => point.f);
            const amplitudes = measurements.map(point => point.a);

            datasets.push({
                label: `OFDMA Amplitude (dBmV) - Channel ${index}`,
                data: frequencies.map((f, i) => ({ x: f, y: amplitudes[i] + 6 })),
                borderColor: 'rgba(75, 192, 192, 1)',
                backgroundColor: 'rgba(75, 192, 192, 0.1)',
                fill: false,
                borderWidth: 1,
                tension: 0.4,
                pointRadius: 0,
                yAxisID: 'yAmplitude'
            });
        });
    }

    // Add ATDMA data to the datasets
    if (atdmaData.AtdmaPreEqData && Array.isArray(atdmaData.AtdmaPreEqData)) {
        atdmaData.AtdmaPreEqData.forEach((channel, index) => {
            const measurements = channel.pre_eq_measurements[0].fft_values || [];
            const frequencies = measurements.map(point => point.freq_in_MHz);
            const amplitudes = measurements.map(point => point.amplitude);

            datasets.push({
                label: `ATDMA Amplitude (dBmV) - Channel ${index}`,
                data: frequencies.map((f, i) => ({ x: f, y: amplitudes[i] })),
                borderColor: 'rgba(255, 99, 132, 1)',
                backgroundColor: 'rgba(255, 99, 132, 0.1)',
                fill: false,
                borderWidth: 1,
                tension: 0.4,
                pointRadius: 0,
                yAxisID: 'yAmplitude'
            });
        });
    }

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
document.getElementById("modemForm").addEventListener("submit", fetchModemUsPreEq);
