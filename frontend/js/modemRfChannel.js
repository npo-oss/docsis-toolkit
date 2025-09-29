// modemRfChannel.js
// Builds the RF channel viewer: status panel plus downstream/upstream channel tables.

// Fetch modem status and populate the downstream/upstream RF channel tables.
function fetchModemRfChannel(modemId) {
    const statusTableId = "rfChannelStatusTable";
    const rfChannelDownstreamTable = document.getElementById("rfChannelDownstreamTable");
    const rfChannelUpstreamTable = document.getElementById("rfChannelUpstreamTable");
    if (!rfChannelDownstreamTable || !rfChannelUpstreamTable) return;

    rfChannelDownstreamTable.innerHTML = "";
    rfChannelUpstreamTable.innerHTML = "";

    modemUi.loadStatus(modemId, { tableId: statusTableId })
        .then(() => api.getRfChannel(modemId))
        .then(data => {
            const downstreamChannels = data.DocsDownChannel;
            const upstreamChannels = data.DocsUpChannel;

            if (!downstreamChannels || downstreamChannels.length === 0) {
                rfChannelDownstreamTable.innerHTML = "<tr><td colspan='12' class='text-center'>No downstream RF channel data available.</td></tr>";
            } else {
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

            if (!upstreamChannels || upstreamChannels.length === 0) {
                rfChannelUpstreamTable.innerHTML = "<tr><td colspan='8' class='text-center'>No upstream RF channel data available.</td></tr>";
            } else {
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
            if (window.api && window.api.isAbort && window.api.isAbort(error)) return;
            console.error('Error fetching RF channel data:', error);
            rfChannelDownstreamTable.innerHTML = "<tr><td colspan='12' class='text-danger text-center'>Error fetching downstream RF channel data. Please try again.</td></tr>";
            rfChannelUpstreamTable.innerHTML = "<tr><td colspan='8' class='text-danger text-center'>Error fetching upstream RF channel data. Please try again.</td></tr>";
        });
}

// Listener is attached from main.js after page load
