document.addEventListener("DOMContentLoaded", () => {
    initializePageFromUrl();

    document.getElementById("modemStatusLink").addEventListener("click", () => navigateToPage("modemStatus"));
    document.getElementById("modemDsSpectrumLink").addEventListener("click", () => navigateToPage("modemDsSpectrum"));
    document.getElementById("modemOfdmaPreEqLink").addEventListener("click", () => navigateToPage("modemOfdmaPreEq"));
    document.getElementById("modemAtdmaPreEqLink").addEventListener("click", () => navigateToPage("modemAtdmaPreEq"));
    document.getElementById("modemUsPreEqLink").addEventListener("click", () => navigateToPage("modemUsPreEq"));
    document.getElementById("modemOfdmConstLink").addEventListener("click", () => navigateToPage("modemOfdmConst"));
    document.getElementById("modemOfdmMerLink").addEventListener("click", () => navigateToPage("modemOfdmMer"));
    document.getElementById("modemRfChannelLink").addEventListener("click", () => navigateToPage("modemRfChannel"));
    document.getElementById("modemFirmwareLink").addEventListener("click", () => navigateToPage("modemFirmware"));
});

// Function to initialize the page based on URL parameters
function initializePageFromUrl() {
    const params = new URLSearchParams(window.location.search);
    const page = params.get("page") || "modemStatus";
    const modemID = params.get("modemID") || "";

    const pageMap = {
        "modemStatus": loadModemStatus,
        "modemDsSpectrum": loadModemDsSpectrum,
        "modemOfdmaPreEq": loadModemOfdmaPreEq,
        "modemAtdmaPreEq": loadModemAtdmaPreEq,
        "modemUsPreEq": loadModemUsPreEq,
        "modemOfdmConst": loadModemOfdmConstellation,
        "modemOfdmMer": loadModemOfdmMer,
        "modemRfChannel": loadModemRfChannel,
        "modemFirmware": loadModemFirmware
    };

    // Call the loader function if it exists, otherwise default to modemStatus.
    const loader = pageMap[page] || loadModemStatus;
    loader();

    // Auto-fill modem ID in the input field (if it exists)
    const input = document.getElementById("modemId");
    if (input) {
        input.value = modemID;
    }
}


// Function to update the URL and navigate to a specific page
function navigateToPage(page) {
    const params = new URLSearchParams(window.location.search);
    const modemID = params.get("modemID");
    let newUrl = `${window.location.origin}${window.location.pathname}?page=${page}`;
    if (modemID) {
        newUrl += `&modemID=${encodeURIComponent(modemID)}`;
    }
    history.pushState({ page }, "", newUrl);
    initializePageFromUrl();
}

// Function to load the Modem Status page
function loadModemStatus() {
    const contentSection = document.getElementById("contentSection");
    contentSection.innerHTML = `
        <h1>Modem Status</h1>
        <form id="modemForm" class="form-inline">
            <div class="input-group mb-3" style="width: 100%;">
                <input type="text" id="modemId" class="form-control" placeholder="Enter modem ID" style="min-width: 70%;">
                <div class="input-group-append">
                    <button type="submit" class="btn btn-primary">Fetch Status</button>
                </div>
            </div>
        </form>
        <div class="mt-5">
            <table id="modemStatusTable" class="table table-bordered table-sm"></table>
        </div>
    `;

    loadScript("/js/modemStatus.js", () => {
        document.getElementById("modemForm").addEventListener("submit", fetchModemStatus);
    });
}

// Function to load the DS Spectrum Analyzer page
function loadModemDsSpectrum() {
    const contentSection = document.getElementById("contentSection");
    contentSection.innerHTML = `
        <h1>DS Spectrum Analyzer</h1>
        <form id="modemForm" class="form-inline">
            <div class="input-group mb-3" style="width: 100%;">
                <input type="text" id="modemId" class="form-control" placeholder="Enter modem ID" style="min-width: 70%;">
                <div class="input-group-append">
                    <button type="submit" class="btn btn-primary">Fetch Spectrum</button>
                </div>
            </div>
        </form>
        <div class="mt-5">
            <table id="dsSpectrumStatusTable" class="table table-bordered table-sm"></table>
        </div>
        <div class="mt-5" id="dsSpectrumChartContainer" style="height: 400px;">
            <canvas id="dsSpectrumChart"></canvas>
        </div>
    `;

    loadScript("/js/modemDsSpectrum.js", () => {
        document.getElementById("modemForm").addEventListener("submit", fetchModemDsSpectrum);
    });
}

// Function to load the OFDMA PreEq Analyzer page
function loadModemOfdmaPreEq() {
    const contentSection = document.getElementById("contentSection");
    contentSection.innerHTML = `
        <h1>OFDMA Pre Eq Analyzer</h1>
        <form id="modemForm" class="form-inline">
            <div class="input-group mb-3" style="width: 100%;">
                <input type="text" id="modemId" class="form-control" placeholder="Enter modem ID" style="min-width: 70%;">
                <div class="input-group-append">
                    <button type="submit" class="btn btn-primary">Fetch OFDMA PreEq</button>
                </div>
            </div>
        </form>
        <div class="mt-5">
            <table id="OfdmaPreEqStatusTable" class="table table-bordered table-sm"></table>
        </div>
        <div class="mt-5" id="OfdmaPreEqChartContainer" style="height: 400px;">
            <canvas id="OfdmaPreEqChart"></canvas>
        </div>
    `;

    loadScript("/js/modemOfdmaPreEq.js", () => {
        document.getElementById("modemForm").addEventListener("submit", fetchModemOfdmaPreEq);
    });
}

// Function to load the ATDMA PreEq Analyzer page
function loadModemAtdmaPreEq() {
    const contentSection = document.getElementById("contentSection");
    contentSection.innerHTML = `
        <h1>ATDMA Pre Eq Analyzer</h1>
        <form id="modemForm" class="form-inline">
            <div class="input-group mb-3 w-100">
                <input type="text" id="modemId" class="form-control" placeholder="Enter modem ID" style="min-width: 70%;">
                <div class="input-group-append">
                    <button type="submit" class="btn btn-primary">Fetch ATDMA PreEq</button>
                </div>
            </div>
        </form>
        <div class="mt-5">
            <table id="AtdmaPreEqStatusTable" class="table table-bordered table-sm"></table>
        </div>
        <div class="row mt-5">
            <div class="col-md-6 mb-4">
                <div id="AtdmaPreEqChartContainer" class="w-100" style="height: 400px;">
                    <canvas id="AtdmaPreEqChart"></canvas>
                </div>
            </div>
            <div class="col-md-6 mb-4">
                <div id="InChannelChartContainer" class="w-100" style="height: 400px;">
                    <canvas id="InChannelChart"></canvas>
                </div>
            </div>
        </div>
        <div class="row mt-5">
                <div id="ChannelContainer" class="w-100" style="height: 400px;">
                </div>
        </div>
    `;

    loadScript("/js/modemAtdmaPreEq.js", () => {
        document.getElementById("modemForm").addEventListener("submit", fetchModemAtdmaPreEq);
    });
}

// Function to load the Upstream PreEq Analyzer page
function loadModemUsPreEq() {
    const contentSection = document.getElementById("contentSection");
    contentSection.innerHTML = `
        <h1>Upstream Pre Eq Analyzer</h1>
        <form id="modemForm" class="form-inline">
            <div class="input-group mb-3" style="width: 100%;">
                <input type="text" id="modemId" class="form-control" placeholder="Enter modem ID" style="min-width: 70%;">
                <div class="input-group-append">
                    <button type="submit" class="btn btn-primary">Fetch Upstream PreEq</button>
                </div>
            </div>
        </form>
        <div class="mt-5">
            <table id="UsPreEqStatusTable" class="table table-bordered table-sm"></table>
        </div>
        <div class="mt-5" id="UsPreEqChartContainer" style="height: 400px;">
            <canvas id="UsPreEqChart"></canvas>
        </div>
    `;

    loadScript("/js/modemUsPreEq.js", () => {
        document.getElementById("modemForm").addEventListener("submit", fetchModemUsPreEq);
    });
}
// Function to load the OFDM Constellation Analyzer page
function loadModemOfdmConstellation() {
    const contentSection = document.getElementById("contentSection");
    contentSection.innerHTML = `
        <h1>Downstream OFDM Constellation Analyzer</h1>
        <form id="modemForm" class="form-inline">
            <div class="input-group mb-3" style="width: 100%;">
                <input type="text" id="modemId" class="form-control" placeholder="Enter modem ID" style="min-width: 70%;">
                <div class="input-group-append">
                    <button type="submit" class="btn btn-primary">Fetch Constellation Data</button>
                </div>
            </div>
        </form>
        <div id="constellationWarning" class="alert alert-warning d-flex align-items-center w-100" role="alert" style="font-size: 0.9em;">
            <span class="me-2" style="font-size: 1.5em;">⚠️</span> 
            Some Modems like FB66x0 might not return Constellation Data. This is not necessarily an error.
        </div>
        <div class="mt-5">
            <table id="OfdmConstellationStatusTable" class="table table-bordered table-sm"></table>
        </div>
        <div id="OfdmConstellationChartContainer" class="d-flex flex-wrap gap-2"></div>
    `;

    loadScript("/js/modemOfdmConstellation.js", () => {
        document.getElementById("modemForm").addEventListener("submit", fetchModemOfdmConstellation);
    });
}
// Function to load the OFDM MER Analyzer page
function loadModemOfdmMer() {
    const contentSection = document.getElementById("contentSection");
    contentSection.innerHTML = `
        <h1>OFDM MER Analyzer</h1>
        <form id="modemForm" class="form-inline">
            <div class="input-group mb-3" style="width: 100%;">
                <input type="text" id="modemId" class="form-control" placeholder="Enter modem ID" style="min-width: 70%;">
                <div class="input-group-append">
                    <button type="submit" class="btn btn-primary">Fetch MER Data</button>
                </div>
            </div>
        </form>
        <div class="mt-5">
            <table id="ofdmMerStatusTable" class="table table-bordered table-sm"></table>
        </div>
        <div class="mt-5" id="ofdmMerChartContainer" style="height: 400px;">
            <!-- Charts for each OFDM channel will be dynamically added here -->
        </div>
    `;

    loadScript("/js/modemOfdmMer.js", () => {
        document.getElementById("modemForm").addEventListener("submit", fetchModemOfdmMer);
    });
}
function loadModemRfChannel() {
    const contentSection = document.getElementById("contentSection");
    contentSection.innerHTML = `
        <h1>RF Channel Viewer</h1>
        <form id="modemForm" class="form-inline">
            <div class="input-group mb-3" style="width: 100%;">
                <input type="text" id="modemId" class="form-control" placeholder="Enter modem ID" style="min-width: 70%;">
                <div class="input-group-append">
                    <button type="submit" class="btn btn-primary">Fetch RF Channels</button>
                </div>
            </div>
        </form>
        <div class="mt-3">
            <table id="rfChannelStatusTable" class="table table-bordered table-sm"></table>
        </div>
        <div class="row mt-3">
            <div class="col-md-6">
                <h2>Downstream RF Channels</h2>
                <div class="table-responsive">
                    <table id="rfChannelDownstreamTable" class="table table-bordered table-striped table-sm"></table>
                </div>
            </div>
            <div class="col-md-6">
                <h2>Upstream RF Channels</h2>
                <div class="table-responsive">
                    <table id="rfChannelUpstreamTable" class="table table-bordered table-striped table-sm"></table>
                </div>
            </div>
        </div>
    `;

    loadScript("/js/modemRfChannel.js", () => {
        document.getElementById("modemForm").addEventListener("submit", fetchModemRfChannel);
    });
}

function loadModemFirmware() {
    const contentSection = document.getElementById("contentSection");
    contentSection.innerHTML = `
        <h1>Modem Firmware</h1>
        <form id="modemFirmwareForm" class="form-inline">
            <div class="input-group mb-3" style="width: 100%;">
                <input type="text" id="modemId" class="form-control" placeholder="Enter modem ID" style="min-width: 70%;">
                <div class="input-group-append">
                    <button type="submit" class="btn btn-primary">Fetch</button>
                </div>
            </div>
        </form>
        <div id="modemStatusSection" class="mt-3">
            <table id="modemStatusTable" class="table table-bordered table-sm">
                <tbody></tbody>
            </table>
        </div>
        <div id="firmwareSection" class="mt-3" style="display: none;">
            <h2>Available Firmware</h2>
            <div class="form-inline mb-3">
                <label for="firmwareDropdown" class="mr-2">Firmware:</label>
                <div class="input-group" style="width: 100%;">
                    <select id="firmwareDropdown" class="form-control" style="min-width: 70%;"></select>
                    <div class="input-group-append">
                        <button id="updateFirmwareBtn" class="btn btn-success">Update Firmware</button>
                    </div>
                </div>
            </div>
            <table id="firmwareTable" class="table table-bordered table-sm">
                <thead>
                    <tr>
                        <th>Version</th>
                        <th>Filename</th>
                        <th>Comment</th>
                    </tr>
                </thead>
                <tbody></tbody>
            </table>
        </div>
    `;

    loadScript("/js/modemFirmware.js", () => {
        document.getElementById("modemFirmwareForm").addEventListener("submit", fetchFirmwareAndStatus);
        document.getElementById("updateFirmwareBtn").addEventListener("click", updateFirmware);
    });
}




// Helper function to load a script dynamically
function loadScript(url, callback) {
    const script = document.createElement("script");
    script.src = url;
    script.onload = callback;
    document.body.appendChild(script);
}

function updateUrlWithModemID(modemId) {
    const params = new URLSearchParams(window.location.search);
    params.set("modemID", modemId);
    // Keep the current page parameter (or default to "modemStatus")
    const page = params.get("page") || "modemStatus";
    const newUrl = `${window.location.pathname}?page=${page}&modemID=${encodeURIComponent(modemId)}`;
    history.pushState({ page }, "", newUrl);
}


// Manage browser back/forward navigation
window.addEventListener("popstate", (event) => {
    if (event.state) {
        initializePageFromUrl();
    }
});
