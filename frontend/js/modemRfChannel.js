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
            const downstreamChannels = data.docs_down_channel;
            const upstreamChannels = data.docs_up_channel;

            if (!downstreamChannels || downstreamChannels.length === 0) {
                rfChannelDownstreamTable.innerHTML = "<tr><td colspan='12' class='text-center'>No downstream RF channel data available.</td></tr>";
            } else {
                downstreamChannels.sort((a, b) => a.center_freq_in_mhz - b.center_freq_in_mhz);
                let downstreamTableContent = `
                    <tr>
                        <th>Interface</th>
                        <th>Channel Type</th>
                        <th>Frequency (MHz)</th>
                        <th>Power (dBmV)</th>
                        <th>MER (dB)</th>
                        <th>Corrected ratio</th>
                        <th>Uncorrectable ratio</th>
                    </tr>
                `;
                downstreamChannels.forEach(channel => {
                    downstreamTableContent += `
                        <tr>
                            <td>${channel.ifindex}</td>
                            <td>${channel.type}</td>
                            <td>${channel.center_freq_in_mhz || '-'}</td>
                            <td>${channel.power_dbmv ?? '-'}</td>
                            <td>${channel.mer_db ?? '-'}</td>
                            <td>${channel.corrected_ratio != null ? channel.corrected_ratio.toExponential(2) : '-'}</td>
                            <td>${channel.uncorrectable_ratio != null ? channel.uncorrectable_ratio.toExponential(2) : '-'}</td>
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
                        <th>Interface</th>
                        <th>Channel Type</th>
                        <th>Frequency (MHz)</th>
                        <th>Width (MHz)</th>
                        <th>Tx Power (dBmV)</th>
                        <th>CMTS Rx Delta (dB)</th>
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
                            <td>${channel.ifindex}</td>
                            <td>${channel.type}</td>
                            <td>${channel.center_freq_in_mhz || '-'}</td>
                            <td>${channel.cmts?.width_mhz ?? '-'}</td>
                            <td>${channel.power_dbmv ?? '-'}</td>
                            <td>${channel.cmts?.rx_delta_db ?? '-'}</td>
                            <td>${channel.cmts?.us_snr_db ?? '-'}</td>
                            <td>${channel.t3_timeouts ?? '-'}</td>
                            <td>${channel.t4_timeouts ?? '-'}</td>
                            <td>${channel.cmts?.correcteds != null ? channel.cmts?.correcteds.toExponential(2) : '-'}</td>
                            <td>${channel.cmts?.uncorrectables != null ? channel.cmts?.uncorrectables.toExponential(2) : '-'}</td>
                            <td>${channel.cmts?.modulation_profile ?? '-'}</td>
                            <td>${channel.ranging_status ?? '-'}</td>
                        </tr>
                    `;
                });
                rfChannelUpstreamTable.innerHTML = upstreamTableContent;
                if (data.warning) rfChannelUpstreamTable.createCaption().textContent = data.warning;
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
