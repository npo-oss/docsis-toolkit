// modemFirmware.js
// Coordinates the firmware recommendation UI: loads status and lists eligible versions.

function fetchFirmwareAndStatus(modemId) {
    const firmwareTable = document.getElementById("firmwareTable");
    const firmwareTableBody = firmwareTable ? firmwareTable.querySelector("tbody") : null;
    const firmwareSection = document.getElementById("firmwareSection");
    if (!firmwareTableBody) return;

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
            modemUi.renderError(firmwareTable, 'Error fetching firmware list. Please try again.');
        });
}
