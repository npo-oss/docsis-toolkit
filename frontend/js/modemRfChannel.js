// Function to fetch and display modem status and RF channel information
function fetchModemRfChannel(event) {
    event.preventDefault();

    const modemId = document.getElementById('modemId').value.trim();
    if (!modemId) {
        alert("Please enter a valid Modem ID.");
        return;
    }
    updateUrlWithModemID(modemId);

    const statusUrl = `/api/modem/${modemId}/status`;
    const rfChannelUrl = `/api/modem/${modemId}/rfchannel`;

    const rfChannelStatusTable = document.getElementById("rfChannelStatusTable");
    const rfChannelDownstreamTable = document.getElementById("rfChannelDownstreamTable");
    const rfChannelUpstreamTable = document.getElementById("rfChannelUpstreamTable");

    rfChannelStatusTable.innerHTML = ""; // Clear previous content
    rfChannelDownstreamTable.innerHTML = "";  // Clear previous content
    rfChannelUpstreamTable.innerHTML = "";  // Clear previous content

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

            rfChannelStatusTable.innerHTML = `
                <tr><th>Modem ID</th><td>${escapeHtml(data.modem_id)}</td></tr>
                <tr><th>CM MAC</th><td>${escapeHtml(data.cm_mac)}</td></tr>
                <tr><th>sysDescr</th><td>${escapeHtml(data.sysDescr)}</td></tr>
                <tr><th>CMTS</th><td>${escapeHtml(data.cmts_hostname)}</td></tr>
                <tr><th>Mac-Domain Interface</th><td>${escapeHtml(data.cmts_md_name)}</td></tr>
                <tr><th>US Channel</th><td>${escapeHtml(data.cmts_us_name)}</td></tr>
                <tr><th>Version</th><td>${escapeHtml(data.docsIfDocsisBaseCapability)}</td></tr>
            `;

            // Fetch RF channel data and populate tables
            return fetch(rfChannelUrl, { method: 'POST' });
        })
        .then(response => response.json())
        .then(data => {
            const downstreamChannels = data.DocsDownChannel;
            const upstreamChannels = data.DocsUpChannel;

            // Populate downstream table
            if (!downstreamChannels || downstreamChannels.length === 0) {
                rfChannelDownstreamTable.innerHTML = "<tr><td colspan='12' class='text-center'>No downstream RF channel data available.</td></tr>";
            } else {
                // Sort channels by frequency
                downstreamChannels.sort((a, b) => a.center_freq_in_mhz - b.center_freq_in_mhz);

                let downstreamTableContent = `
                    <tr>
                        <th>ID</th>
                        <th>Channel Type</th>
                        <th>Frequency (MHz)</th>
                        <th>Width (MHz)</th>
                        <th>Power (dBmV)</th>
                        <th>MER (dB)</th>
                        <th>BER Corrected</th>
                        <th>BER Uncorrectable</th>
                    </tr>
                `;

                downstreamChannels.forEach(channel => {
                    downstreamTableContent += `
                        <tr>
                            <td>${channel.id}</td>
                            <td>${channel.type}</td>
                            <td>${channel.center_freq_in_mhz || '-'}</td>
                            <td>${channel.width || '-'}</td>
                            <td>${channel.power || '-'}</td>
                            <td>${channel.mer || '-'}</td>
                            <td>${channel.ber_corrected !== undefined ? channel.ber_corrected.toExponential(2) : '-'}</td>
                            <td>${channel.ber_uncorrectable !== undefined ? channel.ber_uncorrectable.toExponential(2) : '-'}</td>
                        </tr>
                    `;
                });

                rfChannelDownstreamTable.innerHTML = downstreamTableContent;
            }

            // Populate upstream table
            if (!upstreamChannels || upstreamChannels.length === 0) {
                rfChannelUpstreamTable.innerHTML = "<tr><td colspan='8' class='text-center'>No upstream RF channel data available.</td></tr>";
            } else {
                // Sort channels by frequency
                upstreamChannels.sort((a, b) => a.center_freq_in_mhz - b.center_freq_in_mhz);

                let upstreamTableContent = `
                    <tr>
                        <th>ID</th>
                        <th>Channel Type</th>
                        <th>Frequency (MHz)</th>
                        <th>Width (MHz)</th>
                        <th>Tx Power (dBmV)</th>
                        <th>CMTS Rx Delta (dBmV)</th>
                        <th>SNR</th>
                        <th>T3</th>
                        <th>T4</th>
                        <th>Corr</th>
                        <th>Uncorr</th>
                        <th>Mod</th>
                        <th>Ranging Status</th>
                    </tr>
                `;

                upstreamChannels.forEach(channel => {
                    upstreamTableContent += `
                        <tr>
                            <td>${channel.id}</td>
                            <td>${channel.type}</td>
                            <td>${channel.center_freq_in_mhz || '-'}</td>
                            <td>${channel.width || '-'}</td>
                            <td>${channel.power || '-'}</td>
                            <td>${channel.rx_power !== undefined ? channel.rx_power : '-'}</td>
                            <td>${channel.us_snr || '-'}</td>
                            <td>${channel.t3_timeouts || '-'}</td>
                            <td>${channel.t4_timeouts || '-'}</td>
                            <td>${channel.correcteds !== undefined ? channel.correcteds.toExponential(2) : '-'}</td>
                            <td>${channel.uncorrectables !== undefined ? channel.uncorrectables.toExponential(2) : '-'}</td>
                            <td>${channel.mod_prof || '-'}</td>
                            <td>${channel.ranging_status || '-'}</td>
                        </tr>
                    `;
                });

                rfChannelUpstreamTable.innerHTML = upstreamTableContent;
            }
        })
        .catch(error => {
            console.error('Error fetching RF channel data:', error);
            rfChannelDownstreamTable.innerHTML = "<tr><td colspan='12' class='text-danger text-center'>Error fetching downstream RF channel data. Please try again.</td></tr>";
            rfChannelUpstreamTable.innerHTML = "<tr><td colspan='8' class='text-danger text-center'>Error fetching upstream RF channel data. Please try again.</td></tr>";
        });
}

// Initialize the RF Channel form submission listener
document.getElementById("modemForm").addEventListener("submit", fetchModemRfChannel);
