// main.js
// Entry point for the SPA-like navigation: renders pages from config and wires shared helpers.

document.addEventListener("DOMContentLoaded", () => {
    initializePageFromUrl();
    Object.entries(NAV_LINKS).forEach(([linkId, pageKey]) => {
        const link = document.getElementById(linkId);
        if (link) {
            link.addEventListener("click", () => navigateToPage(pageKey));
        }
    });
});

// Function to initialize the page based on URL parameters
const DEFAULT_PAGE = "modemStatus";

const NAV_LINKS = {
    modemStatusLink: "modemStatus",
    modemDsSpectrumLink: "modemDsSpectrum",
    modemOfdmaPreEqLink: "modemOfdmaPreEq",
    modemAtdmaPreEqLink: "modemAtdmaPreEq",
    modemUsPreEqLink: "modemUsPreEq",
    modemOfdmConstLink: "modemOfdmConst",
    modemOfdmMerLink: "modemOfdmMer",
    modemRfChannelLink: "modemRfChannel",
    modemFirmwareLink: "modemFirmware",
};

const PAGE_CONFIG = {
    modemStatus: createStandardPage({
        title: "Modem Status",
        buttonText: "Fetch Status",
        statusTableId: "modemStatusTable",
        script: "/js/modemStatus.js",
        submitHandler: "fetchModemStatus",
        formId: "modemForm",
    }),
    modemDsSpectrum: createStandardPage({
        title: "DS Spectrum Analyzer",
        buttonText: "Fetch Spectrum",
        statusTableId: "dsSpectrumStatusTable",
        afterTable: `
        <div class="mt-5 chart-container" id="dsSpectrumChartContainer">
            <canvas id="dsSpectrumChart"></canvas>
        </div>
        `,
        script: "/js/modemDsSpectrum.js",
        submitHandler: "fetchModemDsSpectrum",
    }),
    modemOfdmaPreEq: createStandardPage({
        title: "OFDMA Pre Eq Analyzer",
        buttonText: "Fetch OFDMA PreEq",
        statusTableId: "OfdmaPreEqStatusTable",
        afterTable: `
        <div class="mt-5 chart-container" id="OfdmaPreEqChartContainer">
            <canvas id="OfdmaPreEqChart"></canvas>
        </div>
        `,
        script: "/js/modemOfdmaPreEq.js",
        submitHandler: "fetchModemOfdmaPreEq",
    }),
    modemAtdmaPreEq: createStandardPage({
        title: "ATDMA Pre Eq Analyzer",
        buttonText: "Fetch ATDMA PreEq",
        statusTableId: "AtdmaPreEqStatusTable",
        afterTable: `
        <div class="row mt-5">
            <div class="col-md-6 mb-4">
                <div id="AtdmaPreEqChartContainer" class="w-100 chart-container">
                    <canvas id="AtdmaPreEqChart"></canvas>
                </div>
            </div>
            <div class="col-md-6 mb-4">
                <div id="InChannelChartContainer" class="w-100 chart-container">
                    <canvas id="InChannelChart"></canvas>
                </div>
            </div>
        </div>
        <div id="AtdmaTabsSpinner" class="my-3"></div>
        <div id="AtdmaTabsWrapper" class="d-none">
            <ul class="nav nav-tabs" id="atdmaTab" role="tablist">
                <li class="nav-item" role="presentation">
                    <a class="nav-link active" id="tap-tab" data-toggle="tab" href="#tap-pane" role="tab" aria-controls="tap-pane" aria-selected="true">Tap Values</a>
                </li>
                <li class="nav-item" role="presentation">
                    <a class="nav-link" id="tdr-tab" data-toggle="tab" href="#tdr-pane" role="tab" aria-controls="tdr-pane" aria-selected="false">TDR</a>
                </li>
            </ul>
            <div class="tab-content" id="atdmaTabContent">
                <div class="tab-pane fade show active p-2" id="tap-pane" role="tabpanel" aria-labelledby="tap-tab">
                    <div id="ChannelContainer" class="w-100"></div>
                </div>
                <div class="tab-pane fade p-2" id="tdr-pane" role="tabpanel" aria-labelledby="tdr-tab">
                    <div class="d-flex align-items-center inline-controls my-2">
                        <label for="nvpSelect" class="mb-0">Cable NVP:</label>
                        <select id="nvpSelect" class="form-control form-control-sm" style="max-width: 200px;">
                            <option value="0.83" selected>0.83 (default)</option>
                            <option value="0.88">0.88 (foam PE)</option>
                            <option value="0.78">0.78 (typical RG-6)</option>
                            <option value="0.66">0.66 (solid PE)</option>
                        </select>
                        <small class="text-muted ml-2">Used for TDR distance estimation</small>
                    </div>
                    <div id="TdrContainer" class="w-100"></div>
                </div>
            </div>
        </div>
        `,
        script: "/js/modemAtdmaPreEq.js",
        submitHandler: "fetchModemAtdmaPreEq",
    }),
    modemUsPreEq: createStandardPage({
        title: "Upstream Pre Eq Analyzer",
        buttonText: "Fetch Upstream PreEq",
        statusTableId: "UsPreEqStatusTable",
        afterTable: `
        <div class="mt-5 chart-container" id="UsPreEqChartContainer">
            <canvas id="UsPreEqChart"></canvas>
        </div>
        `,
        script: "/js/modemUsPreEq.js",
        submitHandler: "fetchModemUsPreEq",
    }),
    modemOfdmConst: createStandardPage({
        title: "Downstream OFDM Constellation Analyzer",
        buttonText: "Fetch Constellation Data",
        statusTableId: "OfdmConstellationStatusTable",
        beforeTable: `
        <div id="constellationWarning" class="alert alert-warning d-flex align-items-center w-100" role="alert" style="font-size: 0.9em;">
            <span class="me-2" style="font-size: 1.5em;">⚠️</span>
            Some Modems like FB66x0 might not return Constellation Data. This is not necessarily an error.
        </div>
        `,
        afterTable: `
        <div id="OfdmConstellationChartContainer" class="d-flex flex-wrap gap-2"></div>
        `,
        script: "/js/modemOfdmConstellation.js",
        submitHandler: "fetchModemOfdmConstellation",
    }),
    modemOfdmMer: createStandardPage({
        title: "OFDM MER Analyzer",
        buttonText: "Fetch MER Data",
        statusTableId: "ofdmMerStatusTable",
        afterTable: `
        <div class="mt-5 chart-container" id="ofdmMerChartContainer"></div>
        `,
        script: "/js/modemOfdmMer.js",
        submitHandler: "fetchModemOfdmMer",
    }),
    modemRfChannel: createStandardPage({
        title: "RF Channel Viewer",
        buttonText: "Fetch RF Channels",
        statusTableId: "rfChannelStatusTable",
        afterTable: `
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
        `,
        script: "/js/modemRfChannel.js",
        submitHandler: "fetchModemRfChannel",
    }),
    modemFirmware: {
        formId: "modemFirmwareForm",
        inputId: "modemId",
        script: "/js/modemFirmware.js",
        submitHandler: "fetchFirmwareAndStatus",
        render: () => `
        <h1>Modem Firmware</h1>
        <form id="modemFirmwareForm" class="form-inline">
            <div class="input-group mb-3" style="width: 100%;">
                <input type="text" id="modemId" class="form-control" placeholder="Enter modem ID">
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
                    <select id="firmwareDropdown" class="form-control"></select>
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
        `,
        afterScript: () => {
            const btn = document.getElementById("updateFirmwareBtn");
            if (btn && typeof window.updateFirmware === "function") {
                btn.addEventListener("click", window.updateFirmware);
            }
        },
    },
};

function createStandardPage(options) {
    const {
        title,
        buttonText,
        placeholder = "Enter modem ID",
        statusTableId,
        beforeTable = "",
        afterTable = options.extraContent || "",
        formId = "modemForm",
        inputId = "modemId",
        script,
        submitHandler,
    } = options;

    return {
        formId,
        inputId,
        script,
        submitHandler,
        render: () => standardPageMarkup({
            title,
            buttonText,
            placeholder,
            statusTableId,
            beforeTable,
            afterTable,
            formId,
            inputId,
        }),
    };
}

function standardPageMarkup({ title, buttonText, placeholder, statusTableId, beforeTable, afterTable, formId, inputId }) {
    const statusTableMarkup = statusTableId ? `
        <div class="mt-5">
            <table id="${statusTableId}" class="table table-bordered table-sm"></table>
        </div>
    ` : "";

    return `
        <h1>${title}</h1>
        <form id="${formId}" class="form-inline">
            <div class="input-group mb-3" style="width: 100%;">
                <input type="text" id="${inputId}" class="form-control" placeholder="${placeholder}">
                <div class="input-group-append">
                    <button type="submit" class="btn btn-primary">${buttonText}</button>
                </div>
            </div>
        </form>
        ${beforeTable}
        ${statusTableMarkup}
        ${afterTable}
    `;
}

function initializePageFromUrl() {
    const params = new URLSearchParams(window.location.search);
    const page = params.get("page") || DEFAULT_PAGE;
    const modemID = params.get("modemID") || "";
    renderPage(page, modemID);
}

function renderPage(pageKey, modemID) {
    const config = PAGE_CONFIG[pageKey] || PAGE_CONFIG[DEFAULT_PAGE];
    const contentSection = document.getElementById("contentSection");
    if (!contentSection) return;

    const html = config.render ? config.render() : "";
    contentSection.innerHTML = html;

    const inputId = config.inputId || "modemId";
    if (modemID) {
        const input = document.getElementById(inputId);
        if (input) input.value = modemID;
    }

    if (config.script) {
        loadScript(config.script, () => {
            attachPageHandlers(config);
        });
    } else {
        attachPageHandlers(config);
    }
}

function attachPageHandlers(config) {
    if (config.submitHandler && window.modemUi) {
        const handler = window[config.submitHandler];
        if (typeof handler === "function") {
            window.modemUi.attachForm(
                config.formId || "modemForm",
                handler,
                { inputId: config.inputId || "modemId" }
            );
        } else {
            console.warn(`Handler ${config.submitHandler} not found.`);
        }
    }
    if (typeof config.afterScript === "function") {
        config.afterScript();
    }
}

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

// Helper function to load a script dynamically
function loadScript(url, callback) {
    const script = document.createElement("script");
    script.src = url;
    script.onload = callback;
    document.body.appendChild(script);
}

function updateUrlWithModemID(modemId) {
    const params = new URLSearchParams(window.location.search);
    const statePage = window.history.state && window.history.state.page;
    const page = statePage || params.get("page") || DEFAULT_PAGE;
    params.set("page", page);
    params.set("modemID", modemId);
    const newUrl = `${window.location.pathname}?${params.toString()}`;
    history.pushState({ page }, "", newUrl);
}


// Manage browser back/forward navigation
window.addEventListener("popstate", (event) => {
    if (event.state) {
        initializePageFromUrl();
    }
});
