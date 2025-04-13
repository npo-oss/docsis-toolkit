// Function to fetch and display ATDMA PreEq status and data
function fetchModemAtdmaPreEq(event) {
    event.preventDefault();

    const modemId = document.getElementById('modemId').value.trim();
    if (!modemId) {
        alert("Please enter a valid Modem ID.");
        return;
    }
    updateUrlWithModemID(modemId);

    const statusUrl = `/api/modem/${modemId}/status`;
    const atdmaPreEqUrl = `/api/modem/${modemId}/atdmapreeq`;

    // Clear previous content
    const AtdmaPreEqStatusTable = document.getElementById("AtdmaPreEqStatusTable");
    const AtdmaPreEqChartContainer = document.getElementById("AtdmaPreEqChartContainer");
    const InChannelChartContainer = document.getElementById("InChannelChartContainer");
    const BarChartContainer = document.getElementById("ChannelContainer");
    AtdmaPreEqStatusTable.innerHTML = "";
    ChannelContainer.innerHTML = "";

    // Fetch and populate modem status table
    fetch(statusUrl, { method: 'POST' })
        .then(response => response.json())
        .then(data => {
            // Escape HTML to prevent XSS attacks
            function escapeHtml(unsafe) {
                return unsafe.replace(/&/g, "&amp;")
                             .replace(/</g, "&lt;")
                             .replace(/>/g, "&gt;")
                             .replace(/"/g, "&quot;")
                             .replace(/'/g, "&#039;");
            }

            // Populate status table with modem information
            AtdmaPreEqStatusTable.innerHTML = `
                <tr><th>Modem ID</th><td>${escapeHtml(data.modem_id)}</td></tr>
                <tr><th>CM MAC</th><td>${escapeHtml(data.cm_mac)}</td></tr>
                <tr><th>sysDescr</th><td>${escapeHtml(data.sysDescr)}</td></tr>
                <tr><th>CMTS</th><td>${escapeHtml(data.cmts_hostname)}</td></tr>
                <tr><th>Mac-Domain Interface</th><td>${escapeHtml(data.cmts_md_name)}</td></tr>
                <tr><th>US Channel</th><td>${escapeHtml(data.cmts_us_name)}</td></tr>
                <tr><th>Version</th><td>${escapeHtml(data.docsIfDocsisBaseCapability)}</td></tr>
            `;

            // Show loading spinners while fetching data
            AtdmaPreEqChartContainer.innerHTML = "<div class='spinner-border text-primary' role='status'><span class='sr-only'>Loading...</span></div>";
            InChannelChartContainer.innerHTML = "<div class='spinner-border text-primary' role='status'><span class='sr-only'>Loading...</span></div>";

            // Fetch ATDMA PreEq data and display charts
            fetch(atdmaPreEqUrl, { method: 'POST' })
                .then(response => response.json())
                .then(atdmaPreEqData => {
                    // Replace spinners with canvas elements for the charts
                    AtdmaPreEqChartContainer.innerHTML = '<canvas id="AtdmaPreEqChart"></canvas>';
                    InChannelChartContainer.innerHTML = '<canvas id="InChannelChart"></canvas>';
                    // create charts
                    createAtdmaChart(atdmaPreEqData);
                    createInChannelChart(atdmaPreEqData);
                    createBarCharts(atdmaPreEqData);
                })
                .catch(error => {
                    console.error('Error fetching ATDMA PreEq data:', error);
                    AtdmaPreEqChartContainer.innerHTML = "<p class='text-danger'>Error fetching ATDMA PreEq data. Please try again.</p>";
                    InChannelChartContainer.innerHTML = "<p class='text-danger'>Error fetching in-channel frequency response. Please try again.</p>";
                });
        })
        .catch(error => {
            console.error('Error fetching modem status:', error);
            AtdmaPreEqStatusTable.innerHTML = "<p class='text-danger'>Error fetching modem status. Please try again.</p>";
        });
}

function createAtdmaChart(data) {
    const ctx = document.getElementById("AtdmaPreEqChart").getContext("2d");
    const datasets = [];

    data.AtdmaPreEqData.forEach((channel, index) => {
        if (!channel || !channel.pre_eq_measurements) {
            console.warn(`Skipping invalid or missing channel data at index ${index}`);
            return;
        }

        const channelName = `atdma${index}`;
        const measurements = channel.pre_eq_measurements[0];
        const fftValues = measurements.fft_values;
        const frequencies = fftValues.map(point => point.freq_in_MHz);
        const amplitudes = fftValues.map(point => point.amplitude);

        datasets.push({
            label: `Amplitude (dBmV) - ${channelName}`,
            data: frequencies.map((f, i) => ({ x: f, y: amplitudes[i] })),
            borderColor: 'rgba(75, 192, 192, 1)',
            backgroundColor: 'rgba(75, 192, 192, 0.1)',
            fill: false,
            borderWidth: 1,
            tension: 0.4,
            pointRadius: 0,
            yAxisID: 'yAmplitude'
        });
    });

    // Variables for range selection
    let isSelecting = false;
    let selectionStartX = 0;
    let selectionEndX = 0;

    // Create the chart with titles and range selection
    const chart = new Chart(ctx, {
        type: 'line',
        data: { datasets },
        options: {
            responsive: true,
            maintainAspectRatio: false,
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
        }
    });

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
            const xScale = chart.scales.x;
            const minFreq = xScale.getValueForPixel(selectionStartX);
            const maxFreq = xScale.getValueForPixel(selectionEndX);
            chart.options.scales.x.min = Math.min(minFreq, maxFreq);
            chart.options.scales.x.max = Math.max(minFreq, maxFreq);
            chart.update();
        }
    });

    // Double-click to reset the zoom
    canvas.addEventListener('dblclick', () => {
        chart.options.scales.x.min = null;
        chart.options.scales.x.max = null;
        chart.update();
    });
}

// Function to create the Pre Eq ICFR In-Channel Frequency Response chart
function createInChannelChart(data) {
    const ctx = document.getElementById("InChannelChart").getContext("2d");
    const datasets = [];
    let overallMin = -3;
    let overallMax = 3;

    // Variables for range selection
    let isSelecting = false;
    let selectionStartX = 0;
    let selectionEndX = 0;

    data.AtdmaPreEqData.forEach((channel, index) => {
        if (!channel || !channel.pre_eq_measurements) {
            console.warn(`Skipping invalid or missing channel data at index ${index}`);
            return;
        }

        const channelName = `inChannel${index}`;
        const measurements = channel.pre_eq_measurements[0];
        const fftValues = measurements.fft_values;
        const frequencies = fftValues.map(point => point.freq_in_MHz);
        const inChannelResponse = fftValues.map(point => point.amplitude - channel.tx_power_dBmV);

        const localMin = Math.min(...inChannelResponse);
        const localMax = Math.max(...inChannelResponse);
        if (localMin < overallMin) overallMin = localMin;
        if (localMax > overallMax) overallMax = localMax;

        datasets.push({
            label: `ICFR - ${channelName}`,
            data: frequencies.map((f, i) => ({ x: f, y: inChannelResponse[i] })),
            borderColor: 'rgba(255, 99, 132, 1)',
            backgroundColor: 'rgba(255, 99, 132, 0.1)',
            fill: false,
            borderWidth: 1,
            tension: 0.4,
            pointRadius: 0
        });
    });

    // Ensure the y-axis values are at least within the [-3, 3] range or dynamically adjust
    if (overallMin > -3) overallMin = -3;
    if (overallMax < 3) overallMax = 3;

    // Create the chart with horizontal lines and range selection
    const chart = new Chart(ctx, {
        type: 'line',
        data: { datasets },
        options: {
            responsive: true,
            maintainAspectRatio: false,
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
            // Custom plugin to draw shaded regions and horizontal lines
            id: 'horizontalLines',
            beforeDraw: (chart) => {
                const yScale = chart.scales.y;
                const ctx = chart.ctx;
                const chartArea = chart.chartArea;

                ctx.save();

                // Define colors and positions
                const yellowFill = 'rgba(255, 255, 0, 0.2)'; // Faded yellow fill for the area between -1 and +1
                const redFill = 'rgba(255, 0, 0, 0.2)'; // Faded red fill for the areas below -2 and above +2
                const yellowLineColor = 'rgba(255, 255, 0, 0.2)'; // Yellow line color
                const redLineColor = 'rgba(255, 0, 0, 0.2)'; // Red line color

                // Get y-pixel positions for the lines
                const yValue3 = yScale.getPixelForValue(3);
                const yValue2 = yScale.getPixelForValue(2);
                const yValue1 = yScale.getPixelForValue(1);
                const yValueMinus1 = yScale.getPixelForValue(-1);
                const yValueMinus2 = yScale.getPixelForValue(-2);
                const yValueMinus3 = yScale.getPixelForValue(-3);

                // Draw red shaded areas
                ctx.fillStyle = redFill;
                ctx.fillRect(chartArea.left, chartArea.top, chartArea.right - chartArea.left, yValue2 - chartArea.top);
                ctx.fillRect(chartArea.left, yValueMinus2, chartArea.right - chartArea.left, chartArea.bottom - yValueMinus2);

                // Draw yellow shaded area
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
        }]
    });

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
            const xScale = chart.scales.x;
            const minFreq = xScale.getValueForPixel(selectionStartX);
            const maxFreq = xScale.getValueForPixel(selectionEndX);
            chart.options.scales.x.min = Math.min(minFreq, maxFreq);
            chart.options.scales.x.max = Math.max(minFreq, maxFreq);
            chart.update();
        }
    });

    // Double-click to reset the zoom
    canvas.addEventListener('dblclick', () => {
        chart.options.scales.x.min = null;
        chart.options.scales.x.max = null;
        chart.update();
    });
}

// Function to create bar charts for tap_abs_db values
function createBarCharts(data) {
    const channelContainer = document.getElementById("ChannelContainer");
    channelContainer.innerHTML = ""; // Clear previous content

    // Sort channels by frequency
    const sortedChannels = data.AtdmaPreEqData.sort((a, b) => a.frequency_hz - b.frequency_hz);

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

        // Extract the tap_abs_db values
        const tapAbsDb = channel.pre_eq_measurements[0].tap_abs_db;
        const minValue = Math.min(...tapAbsDb);

        // Adjust values for bar heights
        const adjustedTaps = tapAbsDb.map(value => value - minValue);
        const measurements = channel.pre_eq_measurements[0];

        // Add stats for this channel to the table
        const row = document.createElement("tr");
        row.innerHTML = `
            <td>${channel.channel_id}</td>
            <td>${(channel.frequency_hz / 1e6).toFixed(2)}</td>
            <td>${(channel.width_hz / 1e6).toFixed(2)}</td>
            <td>${channel.tx_power_dBmV}</td>
            <td>${measurements.microreflection_level_db.toFixed(2)}</td>
            <td>${measurements.pre_mtter_db.toFixed(2)}</td>
            <td>${measurements.post_mtter_db.toFixed(2)}</td>
            <td>${measurements.mtc_db.toFixed(2)}</td>
            <td>${measurements.mtr_db.toFixed(2)}</td>
            <td>${measurements.nmter_db.toFixed(2)}</td>
        `;
        tableBody.appendChild(row);

        // Create a div for the bar chart
        const chartDiv = document.createElement("div");
        chartDiv.className = "mb-5 w-100";
        chartDiv.innerHTML = `
            <h5 class="mt-3">PreEq Tap Values for Channel: ${channel.channel_id} ${(channel.frequency_hz / 1e6).toFixed(2)} MHz (${(channel.width_hz / 1e6).toFixed(2)})</h5>
            <div class="w-100" style="height: 400px;">
                <canvas id="BarChart-${index}"></canvas>
            </div>
        `;
        channelContainer.appendChild(chartDiv);

        // Create the bar chart
        const ctx = document.getElementById(`BarChart-${index}`).getContext("2d");
        new Chart(ctx, {
            type: "bar",
            data: {
                labels: tapAbsDb.map((_, i) => `Tap ${i}`),
                datasets: [{
                    label: `TAP ABS (Channel ${channel.channel_id})`,
                    data: adjustedTaps,
                    backgroundColor: "rgba(75, 192, 192, 0.6)",
                    borderColor: "rgba(75, 192, 192, 1)",
                    borderWidth: 1,
                }]
            },
            options: {
                responsive: true,
                maintainAspectRatio: false,
                plugins: {
                    title: {
                        display: true,
                        text: `PreEq Tap Values for Channel ${channel.channel_id}`,
                        font: { size: 16 }
                    },
                    tooltip: {
                        callbacks: {
                            label: function(tooltipItem) {
                                const originalValue = tapAbsDb[tooltipItem.dataIndex];
                                return `Original: ${originalValue.toFixed(2)} dB`;
                            }
                        }
                    }
                },
                scales: {
                    x: {
                        title: { display: true, text: "Tap" }
                    },
                    y: {
                        title: { display: true, text: "Amplitude (dB)" },
                        ticks: {
                            stepSize: 10,
                            callback: function(value) {
                                return (value + minValue).toFixed(0);
                            }
                        },
                        beginAtZero: false
                    }
                }
            }
        });
    });

    // Insert the stats table at the beginning of the container
    channelContainer.insertBefore(statsTable, channelContainer.firstChild);
}








// Initialize the form submission listener
document.getElementById("modemForm").addEventListener("submit", fetchModemAtdmaPreEq);
