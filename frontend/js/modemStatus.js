// Function to fetch and display modem status information
function fetchModemStatus(event) {
    event.preventDefault();

    const modemId = document.getElementById('modemId').value.trim();
    if (!modemId) {
        alert("Please enter a valid Modem ID.");
        return;
    }
    updateUrlWithModemID(modemId);

    const url = `/api/modem/${modemId}/status`;
    const modemStatusTable = document.getElementById("modemStatusTable");
    modemStatusTable.innerHTML = ""; // Clear previous content

    fetch(url, { method: 'POST' })
        .then(response => response.json())
        .then(data => {
            function escapeHtml(unsafe) {
                return unsafe.replace(/&/g, "&amp;")
                             .replace(/</g, "&lt;")
                             .replace(/>/g, "&gt;")
                             .replace(/"/g, "&quot;")
                             .replace(/'/g, "&#039;");
            }

            modemStatusTable.innerHTML = `
                <tr><th>Modem ID</th><td>${escapeHtml(data.modem_id)}</td></tr>
                <tr><th>CM MAC</th><td>${escapeHtml(data.cm_mac)}</td></tr>
                <tr><th>sysDescr</th><td>${escapeHtml(data.sysDescr)}</td></tr>
                <tr><th>docsDevSerialNumber</th><td>${escapeHtml(data.docsDevSerialNumber)}</td></tr>
                <tr><th>docsDevMaxCpe</th><td>${data.docsDevMaxCpe}</td></tr>
                <tr><th>docsDevSwAdminStatus</th><td>${escapeHtml(data.docsDevSwAdminStatus)}</td></tr>
                <tr><th>docsDevSwCurrentVers</th><td>${escapeHtml(data.docsDevSwCurrentVers)}</td></tr>
                <tr><th>docsDevSwFilename</th><td>${escapeHtml(data.docsDevSwFilename)}</td></tr>
                <tr><th>docsDevSwOperStatus</th><td>${escapeHtml(data.docsDevSwOperStatus)}</td></tr>
                <tr><th>docsIfCmStatusValue</th><td>${escapeHtml(data.docsIfCmStatusValue)}</td></tr>
                <tr><th>docsIfDocsisBaseCapability</th><td>${escapeHtml(data.docsIfDocsisBaseCapability)}</td></tr>
                <tr><th>CMTS</th><td>${escapeHtml(data.cmts_hostname)}</td></tr>
                <tr><th>Mac-Domain Interface</th><td>${escapeHtml(data.cmts_md_name)}</td></tr>
                <tr><th>US Channel</th><td>${escapeHtml(data.cmts_us_name)}</td></tr>
            `;
        })
        .catch(error => {
            console.error('Error fetching modem status:', error);
            modemStatusTable.innerHTML = "<p class='text-danger'>Error fetching modem status. Please try again.</p>";
        });
}
