// Function to fetch and display DS Spectrum status information
function fetchModemDsSpectrum(event) {
    event.preventDefault();

    const modemId = document.getElementById('modemId').value.trim();
    if (!modemId) {
        alert("Please enter a valid Modem ID.");
        return;
    }
    updateUrlWithModemID(modemId);

    // URLs for both status and spectrum data
    const statusUrl = `/api/modem/${modemId}/status`;
    const spectrumUrl = `/api/modem/${modemId}/spectrum`;
    
    const dsSpectrumStatusTable = document.getElementById("dsSpectrumStatusTable");
    const dsSpectrumChartContainer = document.getElementById("dsSpectrumChartContainer");
    dsSpectrumStatusTable.innerHTML = ""; // Clear previous content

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

            dsSpectrumStatusTable.innerHTML = `
                <tr><th>Modem ID</th><td>${escapeHtml(data.modem_id)}</td></tr>
                <tr><th>CM MAC</th><td>${escapeHtml(data.cm_mac)}</td></tr>
                <tr><th>sysDescr</th><td>${escapeHtml(data.sysDescr)}</td></tr>
                <tr><th>CMTS</th><td>${escapeHtml(data.cmts_hostname)}</td></tr>
                <tr><th>Mac-Domain Interface</th><td>${escapeHtml(data.cmts_md_name)}</td></tr>
                <tr><th>US Channel</th><td>${escapeHtml(data.cmts_us_name)}</td></tr>
                <tr><th>Version</th><td>${escapeHtml(data.docsIfDocsisBaseCapability)}</td></tr>
            `;

            // Display a loading spinner while fetching spectrum data
            dsSpectrumChartContainer.innerHTML = "<div class='spinner-border text-primary' role='status'><span class='sr-only'>Loading...</span></div>";

            // Fetch spectrum data and display chart
            fetch(spectrumUrl, { method: 'POST' })
            .then(response => response.json())
            .then(spectrumData => {
                dsSpectrumChartContainer.innerHTML = ""; // Clear spinner
        
                // Combine all spectrum_data arrays into one
                const combinedSpectrumData = [];
                spectrumData.spectrum_analysis_data.forEach(analysis => {
                    if (analysis.spectrum_data) {
                        combinedSpectrumData.push(...analysis.spectrum_data);
                    }
                });
        
                // Create one chart for all combined SpectrumAnalysisData
                const canvas = document.createElement("canvas");
                canvas.id = "dsSpectrumChart";
                dsSpectrumChartContainer.appendChild(canvas);
        
                // Prepare the updated data format for createSpectrumChart
                const updatedSpectrumData = {
                    modem_id: spectrumData.modem_id,
                    spectrum_data: combinedSpectrumData,
                };
        
                // Pass the updated data to the chart creation function
                createSpectrumChart(updatedSpectrumData);
            })
            .catch(error => {
                console.error('Error fetching DS Spectrum data:', error);
                dsSpectrumChartContainer.innerHTML = "<p class='text-danger'>Error fetching DS Spectrum data. Please try again.</p>";
            });
        
        })
        .catch(error => {
            console.error('Error fetching modem status:', error);
            dsSpectrumStatusTable.innerHTML = "<p class='text-danger'>Error fetching modem status. Please try again.</p>";
        });
}

// Function to create and render the DS Spectrum chart with smooth lines, gradient fill, and range selection
function createSpectrumChart(data) {
    const ctx = document.getElementById("dsSpectrumChart").getContext("2d");

    const gradient = ctx.createLinearGradient(0, 0, 0, ctx.canvas.height);
    gradient.addColorStop(0, 'rgba(75, 192, 192, 0.01)');
    gradient.addColorStop(0.5, 'rgba(75, 192, 192, 0.1)');

    const chart = new Chart(ctx, {
        type: 'line',
        data: {
            labels: data.spectrum_data.map(point => point.f),
            datasets: [{
                label: 'Power (dBmV)',
                data: data.spectrum_data.map(point => point.a),
                borderColor: 'rgba(75, 192, 192, 1)',
                backgroundColor: gradient,
                fill: "start",
                borderWidth: 1,
                tension: 0.4,
                pointRadius: 0,
            }]
        },
        options: {
            responsive: true,
            maintainAspectRatio: false,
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
                        callback: function(value) {
                            return `${value} MHz`;
                        }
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
        plugins: [{
            id: 'rangeSelectionHighlight',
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
        }]
    });

    // Range selection logic
    let isSelecting = false;
    let selectionStartX = 0;
    let selectionEndX = 0;

    // Function to update chart with selected range
    function updateChartRange() {
        const xScale = chart.scales.x;
        const minFreq = xScale.getValueForPixel(selectionStartX);
        const maxFreq = xScale.getValueForPixel(selectionEndX);

        chart.options.scales.x.min = Math.min(minFreq, maxFreq);
        chart.options.scales.x.max = Math.max(minFreq, maxFreq);
        chart.update();
    }

    // Mouse event listeners for range selection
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
            updateChartRange(); // Update the chart with selected frequency range
        }
    });

    // Reset chart range with a double-click
    canvas.addEventListener('dblclick', () => {
        chart.options.scales.x.min = 100;
        chart.options.scales.x.max = 1225;
        chart.update();
    });
}





// Initialize the DS Spectrum form submission listener
document.getElementById("modemForm").addEventListener("submit", fetchModemDsSpectrum);
