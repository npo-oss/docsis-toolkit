// Function to fetch and display OFDM MER data
function fetchModemOfdmMer(event) {
    event.preventDefault();

    const modemId = document.getElementById("modemId").value.trim();
    if (!modemId) {
        alert("Please enter a valid Modem ID.");
        return;
    }
    updateUrlWithModemID(modemId);

    const statusUrl = `/api/modem/${modemId}/status`;
    const ofdmMerUrl = `/api/modem/${modemId}/ofdmdsmer`;

    const ofdmMerStatusTable = document.getElementById("ofdmMerStatusTable");
    const ofdmMerChartContainer = document.getElementById("ofdmMerChartContainer");
    ofdmMerStatusTable.innerHTML = ""; // Clear previous content
    ofdmMerChartContainer.innerHTML = "<div class='spinner-border text-primary' role='status'><span class='sr-only'>Loading...</span></div>";

    // Fetch and populate modem status table
    fetch(statusUrl, { method: "POST" })
        .then((response) => response.json())
        .then((data) => {
            function escapeHtml(unsafe) {
                return unsafe
                    .replace(/&/g, "&amp;")
                    .replace(/</g, "&lt;")
                    .replace(/>/g, "&gt;")
                    .replace(/"/g, "&quot;")
                    .replace(/'/g, "&#039;");
            }

            ofdmMerStatusTable.innerHTML = `
                <tr><th>Modem ID</th><td>${escapeHtml(data.modem_id)}</td></tr>
                <tr><th>CM MAC</th><td>${escapeHtml(data.cm_mac)}</td></tr>
                <tr><th>sysDescr</th><td>${escapeHtml(data.sysDescr)}</td></tr>
                <tr><th>CMTS</th><td>${escapeHtml(data.cmts_hostname)}</td></tr>
                <tr><th>Mac-Domain Interface</th><td>${escapeHtml(data.cmts_md_name)}</td></tr>
                <tr><th>US Channel</th><td>${escapeHtml(data.cmts_us_name)}</td></tr>
                <tr><th>Version</th><td>${escapeHtml(data.docsIfDocsisBaseCapability)}</td></tr>
            `;

            // Fetch OFDM MER data and display chart
            fetch(ofdmMerUrl, { method: "POST" })
                .then((response) => response.json())
                .then((ofdmMerData) => {
                    ofdmMerChartContainer.innerHTML = "<canvas id='ofdmMerChart'></canvas>";
                    createOfdmMerChart("ofdmMerChart", ofdmMerData.OfdmMerData);
                })
                .catch((error) => {
                    console.error("Error fetching OFDM MER data:", error);
                    ofdmMerChartContainer.innerHTML = "<p class='text-danger'>Error fetching OFDM MER data. Please try again.</p>";
                });
        })
        .catch((error) => {
            console.error("Error fetching modem status:", error);
            ofdmMerStatusTable.innerHTML = "<p class='text-danger'>Error fetching modem status. Please try again.</p>";
        });
}

// Function to create a single OFDM MER chart with all channels
function createOfdmMerChart(chartId, ofdmMerData) {
    const ctx = document.getElementById(chartId).getContext("2d");

    // Prepare datasets for all OFDM channels
    const gradient = ctx.createLinearGradient(0, 0, 0, ctx.canvas.height);
    gradient.addColorStop(0, "rgba(75, 192, 192, 0.01)");
    gradient.addColorStop(0.5, "rgba(75, 192, 192, 0.1)");

    const datasets = ofdmMerData.map((channel) => {
        const subcarrierFrequencies = channel.ofdm_rxmer_points.map((point) => point.f);
        const merValues = channel.ofdm_rxmer_points.map((point) => point.m);

        return {
            label: `Channel ${channel.channel_id} (${channel.subcarrier_zero_frequency_MHz} MHz)`,
            data: subcarrierFrequencies.map((f, i) => ({ x: f, y: merValues[i] })),
            borderColor: "rgba(75, 192, 192, 1)",
            backgroundColor: gradient,
            fill: "start",
            borderWidth: 1,
            tension: 0.4,
            pointRadius: 0,
        };
    });

    let isSelecting = false;
    let selectionStartX = 0;
    let selectionEndX = 0;

    const chart = new Chart(ctx, {
        type: "line",
        data: { datasets },
        options: {
            responsive: true,
            maintainAspectRatio: false,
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
                        callback: function(value) {
                            return `${value} MHz`;
                        }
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
        plugins: [
            {
                id: "rangeSelectionHighlight",
                beforeDraw: (chart) => {
                    const { ctx, chartArea: { top, bottom } } = chart;
                    if (isSelecting) {
                        const startX = Math.min(selectionStartX, selectionEndX);
                        const endX = Math.max(selectionStartX, selectionEndX);
                        ctx.save();
                        ctx.fillStyle = "rgba(0, 123, 255, 0.3)";
                        ctx.fillRect(startX, top, endX - startX, bottom - top);
                        ctx.restore();
                    }
                },
            },
        ],
    });

    // Event listeners for range selection
    const canvas = chart.canvas;
    canvas.addEventListener("mousedown", (event) => {
        isSelecting = true;
        selectionStartX = event.offsetX;
        selectionEndX = selectionStartX;
        chart.update();
    });

    canvas.addEventListener("mousemove", (event) => {
        if (isSelecting) {
            selectionEndX = event.offsetX;
            chart.update();
        }
    });

    canvas.addEventListener("mouseup", () => {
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

    // Reset chart range on double-click
    canvas.addEventListener("dblclick", () => {
        chart.options.scales.x.min = null;
        chart.options.scales.x.max = null;
        chart.update();
    });
}

// Initialize the OFDM MER form submission listener
document.getElementById("modemForm").addEventListener("submit", fetchModemOfdmMer);
