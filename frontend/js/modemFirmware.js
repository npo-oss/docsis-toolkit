function fetchFirmwareAndStatus(e) {
    e.preventDefault();
    const modemId = document.getElementById("modemId").value.trim();
    if (!modemId) {
        alert("Please enter a valid Modem ID.");
        return;
    }
    updateUrlWithModemID(modemId);
    
    // Clear previous content.
    document.querySelector("#modemStatusTable tbody").innerHTML = "";
    document.querySelector("#firmwareDropdown").innerHTML = "";
    document.querySelector("#firmwareTable tbody").innerHTML = "";
    
    // Fetch modem status.
    const statusUrl = `/api/modem/${modemId}/status`;
    fetch(statusUrl, { method: "POST" })
        .then(response => response.json())
        .then(statusData => {
            function escapeHtml(unsafe) {
                return unsafe.replace(/&/g, "&amp;")
                             .replace(/</g, "&lt;")
                             .replace(/>/g, "&gt;")
                             .replace(/"/g, "&quot;")
                             .replace(/'/g, "&#039;");
            }
            // Build status table rows.
            const tbody = document.querySelector("#modemStatusTable tbody");
            tbody.innerHTML = `
                <tr><th>Modem ID</th><td>${escapeHtml(statusData.modem_id)}</td></tr>
                <tr><th>CM MAC</th><td>${escapeHtml(statusData.cm_mac)}</td></tr>
                <tr><th>sysDescr</th><td>${escapeHtml(statusData.sysDescr)}</td></tr>
                <tr><th>CM Model</th><td>${escapeHtml(statusData.model)}</td></tr>
                <tr><th>Serial</th><td>${escapeHtml(statusData.docsDevSerialNumber)}</td></tr>
                <tr><th>Current Firmware</th><td>${escapeHtml(statusData.docsDevSwCurrentVers)}</td></tr>
                <tr><th>SW Admin</th><td>${escapeHtml(statusData.docsDevSwAdminStatus)}</td></tr>
                <tr><th>SW Status</th><td>${escapeHtml(statusData.docsDevSwOperStatus)}</td></tr>
            `;
        })
        .catch(err => {
            console.error("Error fetching modem status:", err);
        });
    
    // Fetch available firmware.
    const firmwareUrl = `/api/modem/${modemId}/avaliableFW`;
    fetch(firmwareUrl, { method: "POST" })
        .then(response => response.json())
        .then(fwData => {
            // Populate dropdown.
            const dropdown = document.getElementById("firmwareDropdown");
            fwData.available_firmware.forEach(fw => {
                const option = document.createElement("option");
                option.value = fw.Version;
                option.text = fw.Version;
                dropdown.appendChild(option);
            });
            
            // Populate firmware table.
            const tableBody = document.querySelector("#firmwareTable tbody");
            fwData.available_firmware.forEach(fw => {
                const row = document.createElement("tr");
                row.innerHTML = `
                    <td>${fw.Version}</td>
                    <td>${fw.Filename}</td>
                    <td>${fw.Comment}</td>
                `;
                tableBody.appendChild(row);
            });
            
            // Reveal firmware section.
            document.getElementById("firmwareSection").style.display = "block";
        })
        .catch(err => {
            console.error("Error fetching firmware:", err);
        });
}

// Function to send firmware update request.
function updateFirmware(event) {
    event.preventDefault();
    
    const modemId = document.getElementById('modemId').value.trim();
    const selectedVersion = document.getElementById('firmwareDropdown').value;
    
    if (!modemId || !selectedVersion) {
        alert("Please enter a valid Modem ID and select a firmware version.");
        return;
    }
    
    // Build URL-encoded parameters.
    const params = new URLSearchParams();
    params.append("Version", selectedVersion);
    
    const url = `/api/modem/${modemId}/updateFW`;
    
    fetch(url, {
        method: 'POST',
        headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
        body: params.toString()
    })
    .then(response => response.json())
    .then(data => {
        alert("Firmware update request sent successfully.\nResponse: " + JSON.stringify(data));
    })
    .catch(error => {
        console.error("Error updating firmware:", error);
        alert("Error sending firmware update request.");
    });
}
