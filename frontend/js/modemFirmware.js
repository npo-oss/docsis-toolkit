function renderFirmware(data) {
    const table = document.getElementById('firmwareTable');
    const body = table.tBodies[0];
    document.getElementById('firmwareSection').style.display = 'block';
    body.replaceChildren();
    if (!data.available_firmware.length) {
        const cell = body.insertRow().insertCell();
        cell.colSpan = 3;
        cell.textContent = 'No firmware versions available for this modem.';
    }
    for (const fw of data.available_firmware) {
        const row = body.insertRow();
        for (const value of [fw.version, fw.filename, fw.comment]) row.insertCell().textContent = value;
    }
}
