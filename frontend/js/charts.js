// charts.js - handles Chart.js setup and rendering
document.addEventListener("DOMContentLoaded", function () {
    const ctx = document.getElementById("spectrumChart").getContext("2d");
    new Chart(ctx, {
        type: 'line',
        data: {
            labels: [], // Fill with frequency or time data
            datasets: [{
                label: 'Spectrum Data',
                data: [], // Fill with amplitude or spectrum data
                borderColor: 'rgb(75, 192, 192)',
                tension: 0.1
            }]
        },
        options: {
            responsive: true,
            scales: {
                x: { title: { display: true, text: 'Frequency (MHz)' } },
                y: { title: { display: true, text: 'Amplitude (dBmV)' } }
            }
        }
    });
});
