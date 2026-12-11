// modemFirmware.js
// Coordinates the firmware UI: loads status, lists eligible versions and, when the
// firmware-update-enabled toggle is on, posts update requests.

function fetchFirmwareAndStatus(modemId) {
    const firmwareDropdown = document.getElementById("firmwareDropdown"); // only rendered when updates are enabled
    const firmwareTable = document.getElementById("firmwareTable");
    const firmwareTableBody = firmwareTable ? firmwareTable.querySelector("tbody") : null;
    const firmwareSection = document.getElementById("firmwareSection");
    if (!firmwareTableBody) return;

    if (firmwareDropdown) firmwareDropdown.innerHTML = "";
    firmwareTableBody.innerHTML = "";
    if (firmwareSection) firmwareSection.style.display = "block";
    modemUi.renderError(firmwareTable, 'Loading available firmware…');

    const statusFields = [
        { key: 'modem_id', label: 'Modem ID' },
        { key: 'cm_mac', label: 'CM MAC' },
        { key: 'sysDescr', label: 'sysDescr' },
        { key: 'cmts_hostname', label: 'CMTS' },
        { key: 'cmts_md_name', label: 'Mac-Domain Interface' },
        { key: 'cmts_us_name', label: 'US Channel' },
        { key: 'model', label: 'CM Model' },
        { key: 'docsDevSerialNumber', label: 'Serial' },
        { key: 'docsDevSwCurrentVers', label: 'Current Firmware' },
        { key: 'docsDevSwAdminStatus', label: 'SW Admin' },
        { key: 'docsDevSwOperStatus', label: 'SW Status' },
    ];

    modemUi.loadStatus(modemId, { tableId: "modemStatusTable", statusSet: statusFields, silent: true })
        .catch(err => {
            if (window.api && window.api.isAbort && window.api.isAbort(err)) return;
            console.error("Error fetching modem status:", err);
        });

    api.getAvailableFW(modemId)
        .then(fwData => {
            const firmwareList = Array.isArray(fwData.available_firmware) ? fwData.available_firmware : [];
            firmwareTableBody.innerHTML = '';

            if (firmwareList.length === 0) {
                modemUi.renderError(firmwareTable, 'No firmware versions available for this modem.');
                return;
            }

            if (firmwareDropdown) {
                firmwareList.forEach(fw => {
                    const option = document.createElement("option");
                    option.value = fw.Version;
                    option.text = fw.Version;
                    firmwareDropdown.appendChild(option);
                });
            }

            firmwareList.forEach(fw => {
                const row = document.createElement("tr");
                row.innerHTML = `
                    <td>${fw.Version}</td>
                    <td>${fw.Filename}</td>
                    <td>${fw.Comment}</td>
                `;
                firmwareTableBody.appendChild(row);
            });
        })
        .catch(err => {
            if (window.api && window.api.isAbort && window.api.isAbort(err)) return;
            console.error("Error fetching firmware:", err);
            modemUi.renderError(firmwareTable, 'Error fetching firmware list. Please try again.', err);
        });
}

// Submit a firmware update request. Only wired up when the firmware-update-enabled toggle is on.
function updateFirmware(event) {
    event.preventDefault();

    const modemId = document.getElementById('modemId').value.trim();
    const dropdown = document.getElementById('firmwareDropdown');
    const selectedVersion = dropdown ? dropdown.value : '';

    if (!modemId || !selectedVersion) {
        window.alert("Please enter a valid Modem ID and select a firmware version.");
        return;
    }

    api.postUpdateFW(modemId, selectedVersion)
        .then(data => {
            window.alert(`Firmware update request sent successfully.\nResponse: ${JSON.stringify(data)}`);
        })
        .catch(error => {
            if (window.api && window.api.isAbort && window.api.isAbort(error)) return;
            console.error("Error updating firmware:", error);
            window.alert(`Error sending firmware update request.\n${error.message}`);
        });
}
