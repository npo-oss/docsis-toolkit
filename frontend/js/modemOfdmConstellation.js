// modemOfdmConstellation.js
// Builds the constellation analysis view — status fetch plus per-channel scatter plots.

// Fetch status then hydrate the constellation card grid for each channel.
function fetchModemOfdmConstellation(modemId) {
    const chartContainer = document.getElementById("OfdmConstellationChartContainer");
    if (!chartContainer) return;

    modemUi.loadStatus(modemId, { tableId: "OfdmConstellationStatusTable" })
        .then(() => {
            modemUi.showSpinner(chartContainer);
            return api.getOfdmConst(modemId)
                .then((data) => {
                    chartContainer.innerHTML = "";
                    renderOfdmConstellationCharts(data);
                })
                .catch((error) => {
                    if (window.api && window.api.isAbort && window.api.isAbort(error)) return;
                    console.error("Error fetching OFDM Constellation Data:", error);
                    modemUi.renderError(chartContainer, 'Error fetching OFDM Constellation Data. Please try again.', error);
                });
        })
        .catch((error) => {
            if (window.api && window.api.isAbort && window.api.isAbort(error)) return;
            console.error('Error fetching modem status:', error);
        });
}

// Render charts for all OFDM Constellation Data
function renderOfdmConstellationCharts(data) {
    const container = document.getElementById("OfdmConstellationChartContainer");
    container.classList.add("row", "g-3"); // Add Bootstrap row styling for grid

    if (!data.OfdmConstellationData || !Array.isArray(data.OfdmConstellationData)) {
        console.error("Invalid data structure: OfdmConstellationData is not an array.");
        container.innerHTML = "<p class='text-danger'>Invalid OFDM Constellation Data received.</p>";
        return;
    }

    data.OfdmConstellationData.forEach((channelData, index) => {
        const chartId = `OfdmConstChart${index}`;
        const subcarrierFrequency = (channelData.subcarrier_zero_frequency_hz / 1e6).toFixed(2);

        // Create a column for each chart
        const col = document.createElement("div");
        col.className = "col-md-4"; // Each chart takes 1/3 of the row width

        col.innerHTML = `
            <div class="card h-100">
                <div class="card-header">
                    <h6>Channel ID: ${channelData.ds_channel_id} | Frequency: ${subcarrierFrequency} MHz | Modulation: ${channelData.modulation_order}</h6>
                </div>
                <div class="card-body p-2">
                    <canvas id="${chartId}" style="max-width: 100%; height: 200px;"></canvas>
                </div>
            </div>
        `;
        container.appendChild(col);

        // Prepare the dataset for the constellation points
        const points = channelData.constellation_points.map(point => ({
            x: point.real,
            y: point.imag
        }));

        // Render the chart
        renderConstellationChart(chartId, points);
    });
}

// Render a single constellation chart
function renderConstellationChart(chartId, points) {
    const ctx = document.getElementById(chartId).getContext("2d");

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



// Listener is attached from main.js after page load
