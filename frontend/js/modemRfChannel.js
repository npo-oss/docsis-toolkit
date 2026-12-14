function renderRf(data) {
    function populate(id, channels, headers, values) {
        const table = document.getElementById(id);
        table.replaceChildren();
        const head = table.createTHead().insertRow();
        for (const label of ['Interface', 'Channel type', 'Frequency (MHz)', ...headers]) {
            head.append(dom.el('th', { text: label }));
        }
        const body = table.createTBody();
        if (!channels.length) {
            const cell = body.insertRow().insertCell();
            cell.colSpan = head.cells.length;
            cell.textContent = 'No channel data available.';
        }
        for (const ch of channels.toSorted((a, b) => a.center_freq_in_mhz - b.center_freq_in_mhz)) {
            const row = body.insertRow();
            for (const value of [ch.ifindex, ch.type, ch.center_freq_in_mhz, ...values(ch)]) {
                row.insertCell().textContent = value ?? '—';
            }
        }
    }
    populate('rfChannelDownstreamTable', data.docs_down_channel,
        ['Power (dBmV)', 'MER (dB)', 'Corrected ratio', 'Uncorrectable ratio'],
        ch => [ch.power_dbmv, ch.mer_db, ch.corrected_ratio?.toExponential(2), ch.uncorrectable_ratio?.toExponential(2)]);
    populate('rfChannelUpstreamTable', data.docs_up_channel,
        ['Width (MHz)', 'Tx power (dBmV)', 'CMTS Rx delta (dB)', 'SNR (dB)', 'T3', 'T4', 'Corr', 'Uncorr', 'Mod', 'Ranging status'],
        ch => [ch.cmts?.width_mhz, ch.power_dbmv, ch.cmts?.rx_delta_db, ch.cmts?.us_snr_db, ch.t3_timeouts,
            ch.t4_timeouts, ch.cmts?.correcteds?.toExponential(2), ch.cmts?.uncorrectables?.toExponential(2),
            ch.cmts?.modulation_profile, ch.ranging_status]);
}
