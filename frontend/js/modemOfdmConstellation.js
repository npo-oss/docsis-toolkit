// Function to dynamically load Chart.js
function loadChartJs(callback) {
    const script = document.createElement('script');
    script.src = "https://cdn.jsdelivr.net/npm/chart.js";
    script.onload = callback;
    document.head.appendChild(script);
}

// Function to fetch and display OFDM Constellation status and data
function fetchModemOfdmConstellation(event) {
    event.preventDefault();

    const modemId = document.getElementById('modemId').value.trim();
    if (!modemId) {
        alert("Please enter a valid Modem ID.");
        return;
    }

    const statusUrl = `/api/modem/${modemId}/status`;
    const ofdmConstUrl = `/api/modem/${modemId}/ofdmconst`;

    const OfdmConstellationStatusTable = document.getElementById("OfdmConstellationStatusTable");
    const OfdmConstellationChartContainer = document.getElementById("OfdmConstellationChartContainer");

    OfdmConstellationStatusTable.innerHTML = ""; // Clear previous status content
    OfdmConstellationChartContainer.innerHTML = "<div class='spinner-border text-primary' role='status'><span class='sr-only'>Loading...</span></div>"; // Show loading spinner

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

            OfdmConstellationStatusTable.innerHTML = `
                <tr><th>Modem ID</th><td>${escapeHtml(data.modem_id)}</td></tr>
                <tr><th>CM MAC</th><td>${escapeHtml(data.cm_mac)}</td></tr>
                <tr><th>sysDescr</th><td>${escapeHtml(data.sysDescr)}</td></tr>
                <tr><th>mac-domain</th><td>${escapeHtml(data['mac-domain'])}</td></tr>
                <tr><th>Version</th><td>${escapeHtml(data.docsIfDocsisBaseCapability)}</td></tr>
            `;

            // Fetch OFDM Constellation data
            return fetch(ofdmConstUrl, { method: 'POST' });
        })
        .then(response => response.json())
        .then(data => {
            OfdmConstellationChartContainer.innerHTML = ""; // Clear spinner
            renderOfdmConstellationCharts(data); // Render charts for all OFDM channels
        })
        .catch(error => {
            console.error("Error fetching OFDM Constellation Data:", error);
            OfdmConstellationChartContainer.innerHTML = "<p class='text-danger'>Error fetching OFDM Constellation Data. Please try again.</p>";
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

// Function to render a single constellation chart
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



// Initialize the form submission listener
document.getElementById("modemForm").addEventListener("submit", fetchModemOfdmConstellation);
