// modemStatus.js
// Simple status page: fetch modem details and render the standard information table.

// Function to fetch and display modem status information
function fetchModemStatus(modemId) {
    modemUi.loadStatus(modemId, { tableId: "modemStatusTable", statusSet: 'detailed' })
        .catch(error => {
            console.error('Error fetching modem status:', error);
        });
}
