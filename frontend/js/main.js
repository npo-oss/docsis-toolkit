// main.js
// Entry point for the SPA-like navigation: renders pages from config and wires shared helpers.

document.addEventListener("DOMContentLoaded", () => {
    migrateSearchToHash();
    initializePageFromUrl();
    Object.entries(NAV_LINKS).forEach(([linkId, pageKey]) => {
        const link = document.getElementById(linkId);
        if (link) {
            link.addEventListener("click", (e) => {
                e.preventDefault();
                navigateToPage(pageKey);
            });
        }
    });
});

// Function to initialize the page based on URL parameters
const DEFAULT_PAGE = "cmtsModemTree";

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
    cmtsModemTreeLink: "cmtsModemTree",
};

// Pretty route slug mapping for human-readable hash paths
const PAGE_SLUGS = {
    modemStatus: 'status',
    modemFirmware: 'firmware',
    modemRfChannel: 'rf-channels',
    modemDsSpectrum: 'ds-spectrum',
    modemOfdmaPreEq: 'ofdma-preeq',
    modemAtdmaPreEq: 'atdma-preeq',
    modemUsPreEq: 'us-preeq',
    modemOfdmConst: 'ofdm-constellation',
    modemOfdmMer: 'ofdm-mer',
    cmtsModemTree: 'cmts-tree',
};

const SLUG_TO_PAGE = Object.fromEntries(Object.entries(PAGE_SLUGS).map(([k,v]) => [v,k]));

const PAGE_CONFIG = {
    modemStatus: createStandardPage({
        title: "Modem Status",
        buttonText: "Fetch Status",
        statusTableId: "modemStatusTable",
        script: "/js/modemStatus.js",
        submitHandler: "fetchModemStatus",
        autoFetchHandler: "fetchModemStatus",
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
        autoFetchHandler: "fetchModemDsSpectrum",
    }),
    modemOfdmaPreEq: createStandardPage({
        title: "OFDMA Pre Eq Analyzer",
        buttonText: "Fetch OFDMA PreEq",
        statusTableId: "OfdmaPreEqStatusTable",
        afterTable: `
        <div class="row mt-5">
            <div class="col-md-6 mb-4">
                <div id="OfdmaPreEqChartContainer" class="w-100 chart-container">
                    <canvas id="OfdmaPreEqChart"></canvas>
                </div>
            </div>
            <div class="col-md-6 mb-4">
                <div id="OfdmaIcfrChartContainer" class="w-100 chart-container">
                    <canvas id="OfdmaIcfrChart"></canvas>
                </div>
            </div>
        </div>
        <div class="row mt-3">
            <div class="col-12">
                <h5>Metrics</h5>
                <div id="OfdmaMetrics" class="table-responsive"></div>
            </div>
        </div>
        <div id="OfdmaTabsWrapper" class="mt-3 d-none">
            <ul class="nav nav-tabs" id="ofdmaTab" role="tablist">
                <li class="nav-item" role="presentation">
                    <a class="nav-link active" id="ofdma-general-tab" data-bs-toggle="tab" href="#ofdma-general" role="tab" aria-controls="ofdma-general" aria-selected="true">General</a>
                </li>
                <li class="nav-item" role="presentation">
                    <a class="nav-link" id="ofdma-iq-tab" data-bs-toggle="tab" href="#ofdma-iq" role="tab" aria-controls="ofdma-iq" aria-selected="false">I-Q</a>
                </li>
            </ul>
            <div class="tab-content" id="ofdmaTabContent">
                <div class="tab-pane fade show active p-2" id="ofdma-general" role="tabpanel" aria-labelledby="ofdma-general-tab">
                    <div id="OfdmaGroupDelayChartContainer" class="w-100 chart-container">
                        <canvas id="OfdmaGroupDelayChart"></canvas>
                    </div>
                    <div id="OfdmaImpulseChartContainer" class="w-100 chart-container mt-3">
                        <canvas id="OfdmaImpulseChart"></canvas>
                    </div>
                    <div id="OfdmaImpulseBarsChartContainer" class="w-100 chart-container mt-3">
                        <canvas id="OfdmaImpulseBarsChart"></canvas>
                    </div>
                </div>
                <div class="tab-pane fade p-2" id="ofdma-iq" role="tabpanel" aria-labelledby="ofdma-iq-tab">
                    <div id="OfdmaIQScatterChartContainer" class="w-100 chart-container">
                        <canvas id="OfdmaIQScatterChart"></canvas>
                    </div>
                    <div id="OfdmaIQFreqChartContainer" class="w-100 chart-container mt-3">
                        <canvas id="OfdmaIQFreqChart"></canvas>
                    </div>
                </div>
            </div>
        </div>
        `,
        script: "/js/modemOfdmaPreEq.js",
        submitHandler: "fetchModemOfdmaPreEq",
        autoFetchHandler: "fetchModemOfdmaPreEq",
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
                    <a class="nav-link active" id="tap-tab" data-bs-toggle="tab" href="#tap-pane" role="tab" aria-controls="tap-pane" aria-selected="true">Tap Values</a>
                </li>
                <li class="nav-item" role="presentation">
                    <a class="nav-link" id="tdr-tab" data-bs-toggle="tab" href="#tdr-pane" role="tab" aria-controls="tdr-pane" aria-selected="false">TDR</a>
                </li>
            </ul>
            <div class="tab-content" id="atdmaTabContent">
                <div class="tab-pane fade show active p-2" id="tap-pane" role="tabpanel" aria-labelledby="tap-tab">
                    <div id="ChannelContainer" class="w-100"></div>
                </div>
                <div class="tab-pane fade p-2" id="tdr-pane" role="tabpanel" aria-labelledby="tdr-tab">
                    <div class="d-flex align-items-center gap-2 my-2">
                        <label for="nvpSelect" class="mb-0">Cable NVP:</label>
                        <select id="nvpSelect" class="form-control form-control-sm" style="max-width: 200px;">
                            <option value="0.83" selected>0.83 (default)</option>
                            <option value="0.88">0.88 (foam PE)</option>
                            <option value="0.78">0.78 (typical RG-6)</option>
                            <option value="0.66">0.66 (solid PE)</option>
                        </select>
                        <small class="text-muted ms-2">Used for TDR distance estimation</small>
                    </div>
                    <div id="TdrContainer" class="w-100"></div>
                </div>
            </div>
        </div>
        `,
        script: "/js/modemAtdmaPreEq.js",
        submitHandler: "fetchModemAtdmaPreEq",
        autoFetchHandler: "fetchModemAtdmaPreEq",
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
        autoFetchHandler: "fetchModemUsPreEq",
    }),
    modemOfdmConst: createStandardPage({
        title: "Downstream OFDM Constellation Analyzer",
        buttonText: "Fetch Constellation Data",
        statusTableId: "OfdmConstellationStatusTable",
        beforeTable: `
        <div id="constellationWarning" class="alert alert-warning d-flex align-items-center w-100" role="alert" style="font-size: 0.9em;">
            <i class="bi bi-exclamation-triangle-fill me-2" aria-hidden="true"></i>
            Some Modems like FB66x0 might not return Constellation Data. This is not necessarily an error.
        </div>
        `,
        afterTable: `
        <div id="OfdmConstellationChartContainer" class="d-flex flex-wrap gap-2"></div>
        `,
        script: "/js/modemOfdmConstellation.js",
        submitHandler: "fetchModemOfdmConstellation",
        autoFetchHandler: "fetchModemOfdmConstellation",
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
        autoFetchHandler: "fetchModemOfdmMer",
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
        autoFetchHandler: "fetchModemRfChannel",
    }),
    modemFirmware: {
        formId: "modemFirmwareForm",
        inputId: "modemId",
        script: "/js/modemFirmware.js",
        submitHandler: "fetchFirmwareAndStatus",
        autoFetchHandler: "fetchFirmwareAndStatus",
        render: () => `
        <h1>Modem Firmware</h1>
        <form id="modemFirmwareForm" class="d-flex flex-wrap align-items-center">
            <div class="input-group mb-3" style="width: 100%;">
                <input type="text" id="modemId" class="form-control" placeholder="Enter modem ID">
                <button type="submit" class="btn btn-primary">Fetch</button>
                <button type="button" id="copyLinkButton" class="btn btn-outline-secondary" title="Copy link">
                    <i class="bi bi-link-45deg" aria-hidden="true"></i>
                    <span class="visually-hidden">Copy link</span>
                </button>
            </div>
        </form>
        <div id="modemStatusSection" class="mt-3">
            <table id="modemStatusTable" class="table table-bordered table-sm">
                <tbody></tbody>
            </table>
        </div>
        <div id="firmwareSection" class="mt-3" style="display: none;">
            <h2>Available Firmware</h2>
            <div class="d-flex flex-wrap align-items-center mb-3">
                <label for="firmwareDropdown" class="me-2">Firmware:</label>
                <div class="input-group" style="width: 100%;">
                    <select id="firmwareDropdown" class="form-control"></select>
                    <button id="updateFirmwareBtn" class="btn btn-success">Update Firmware</button>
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
    cmtsModemTree: {
        script: "/js/cmtsModemTree.js",
        render: () => `
        <div class="d-flex flex-wrap align-items-center justify-content-between mb-2">
            <h1 class="mb-2">CMTS Modem Tree</h1>
            <div class="d-flex align-items-center gap-2 mb-2">
                <span class="form-check form-switch d-inline-flex align-items-center" id="cmtsTreeLiveWrap">
                    <input class="form-check-input" type="checkbox" id="cmts-tree-live-toggle">
                    <label class="form-check-label ms-1" for="cmts-tree-live-toggle">Live status</label>
                </span>
                <button type="button" class="btn btn-sm btn-outline-secondary" id="refreshCmtsModemTree">Refresh</button>
            </div>
        </div>
        <div id="cmtsModemTreeNotice" class="mb-2"></div>
        <div class="table-responsive" id="cmtsModemTreeContainer"></div>
        `,
        afterScript: () => {
            if (window.cmtsModemTree && typeof window.cmtsModemTree.init === "function") {
                window.cmtsModemTree.init({
                    containerId: "cmtsModemTreeContainer",
                    noticeId: "cmtsModemTreeNotice",
                    refreshButtonId: "refreshCmtsModemTree",
                });
            }
            // Live toggle: forward to module
            const toggle = document.getElementById('cmts-tree-live-toggle');
            if (toggle) {
                toggle.addEventListener('change', () => {
                    if (window.cmtsModemTree && typeof window.cmtsModemTree.setLiveMode === 'function') {
                        window.cmtsModemTree.setLiveMode(toggle.checked);
                    }
                });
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
        autoFetchHandler = submitHandler,
    } = options;

    return {
        formId,
        inputId,
        script,
        submitHandler,
        autoFetchHandler,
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
        <form id="${formId}" class="d-flex flex-wrap align-items-center">
            <div class="input-group mb-3" style="width: 100%;">
                <input type="text" id="${inputId}" class="form-control" placeholder="${placeholder}">
                <button type="submit" class="btn btn-primary">${buttonText}</button>
                <button type="button" id="copyLinkButton" class="btn btn-outline-secondary" title="Copy link">
                    <i class="bi bi-link-45deg" aria-hidden="true"></i>
                    <span class="visually-hidden">Copy link</span>
                </button>
            </div>
        </form>
        ${beforeTable}
        ${statusTableMarkup}
        ${afterTable}
    `;
}

function getHashParams() {
    const hash = window.location.hash || '';
    if (hash.startsWith('#?')) return new URLSearchParams(hash.slice(2));
    return null;
}

function setHashParams(params) {
    const p = params instanceof URLSearchParams ? params : new URLSearchParams(params || {});
    const newHash = `#?${p.toString()}`;
    if (window.location.hash === newHash) return;
    window.location.hash = newHash;
}

function migrateSearchToHash() {
    const hash = window.location.hash;
    const search = window.location.search;
    if (!hash && search && search.includes('page=')) {
        const params = new URLSearchParams(search);
        // prefer hash-based navigation; replace URL without reloading
        setHashParams(params);
        const cleanUrl = window.location.pathname + window.location.hash;
        history.replaceState(null, '', cleanUrl);
    }
}

function initializePageFromUrl() {
    const { page, modemID, autoFetch } = parseLocation();
    renderPage(page, modemID, autoFetch);
    setActiveNav(page);
}

function parseLocation() {
    // Prefer pretty hash paths like: #/modem/<id>/<slug> or #/modem/<slug> or #/cmts/tree
    const raw = window.location.hash || '';
    if (raw.startsWith('#/')) {
        const path = raw.slice(2).replace(/^\/+/, '');
        const parts = path.split('/').filter(Boolean);
        // /cmts/tree
        if (parts[0] === 'cmts' && parts[1] === 'tree') {
            return { page: 'cmtsModemTree', modemID: '', autoFetch: false };
        }
        // /modem/<id>/<slug> or /modem/<slug>
        if (parts[0] === 'modem') {
            if (parts.length === 3) {
                const modemID = decodeURIComponent(parts[1] || '');
                const slug = parts[2];
                const page = SLUG_TO_PAGE[slug] || DEFAULT_PAGE;
                return { page, modemID, autoFetch: Boolean(modemID) };
            }
            if (parts.length === 2) {
                const slug = parts[1];
                const page = SLUG_TO_PAGE[slug] || DEFAULT_PAGE;
                return { page, modemID: '', autoFetch: false };
            }
        }
        // Fallback to default when unknown
        return { page: DEFAULT_PAGE, modemID: '', autoFetch: false };
    }
    // Legacy: hash query or real query string
    const hashParams = getHashParams();
    const params = hashParams || new URLSearchParams(window.location.search);
    const page = params.get('page') || DEFAULT_PAGE;
    const modemID = params.get('modemID') || '';
    const autoFetch = parseAutoFetch(params.get('autofetch'));
    return { page, modemID, autoFetch };
}

function renderPage(pageKey, modemID, autoFetch) {
    const config = PAGE_CONFIG[pageKey] || PAGE_CONFIG[DEFAULT_PAGE];
    const contentSection = document.getElementById("contentSection");
    if (!contentSection) return;

    // Cancel all pending requests from previous page and create a fresh scope
    if (window.api && typeof window.api.setScope === 'function') {
        window.api.setScope(`page:${pageKey}`);
    }

    const html = config.render ? config.render() : "";
    contentSection.innerHTML = html;

    const inputId = config.inputId || "modemId";
    if (modemID) {
        const input = document.getElementById(inputId);
        if (input) input.value = modemID;
    }

    const afterLoad = () => {
        attachPageHandlers(config);
        maybeAutoFetch(config, modemID, autoFetch);
    };

    if (config.script) {
        loadScript(config.script, afterLoad);
    } else {
        afterLoad();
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
    // Copy deep link button
    const copyBtn = document.getElementById('copyLinkButton');
    if (copyBtn && window.dom && typeof window.dom.copyToClipboard === 'function') {
        copyBtn.addEventListener('click', () => {
            const url = `${window.location.origin}${window.location.pathname}${window.location.hash}`;
            window.dom.copyToClipboard(url);
        });
    }
    // Autofocus the input when present (no normalization to avoid extra reloads)
    const inputId = config.inputId || 'modemId';
    const input = document.getElementById(inputId);
    if (input) {
        setTimeout(() => { try { input.focus(); } catch (_) {} }, 0);
    }
    if (typeof config.afterScript === "function") {
        config.afterScript();
    }
}

function navigateToPage(page) {
    const slug = PAGE_SLUGS[page] || 'status';
    const current = parseLocation();
    const id = current.modemID ? encodeURIComponent(current.modemID) : '';
    if (page === 'cmtsModemTree') {
        window.location.hash = '#/cmts/tree';
        return;
    }
    if (id) {
        window.location.hash = `#/modem/${id}/${slug}`;
    } else {
        window.location.hash = `#/modem/${slug}`;
    }
}

// Helper function to load a script dynamically
function assetUrl(url) {
    // Map plain app-relative paths to server-resolved hashed assets
    try {
        // Prefer server-injected manifest to avoid an extra redirect
        if (window.ASSETS && Object.prototype.hasOwnProperty.call(window.ASSETS, url)) {
            return window.ASSETS[url] || url;
        }
        const u = new URL(url, window.location.origin);
        // Only rewrite absolute app paths
        if (u.origin === window.location.origin && u.pathname.startsWith('/')) {
            return `/asset${u.pathname}`;
        }
        return url;
    } catch (_) {
        // Fallback for relative paths
        if (url.startsWith('/')) return `/asset${url}`;
        return url;
    }
}

function loadScript(url, callback) {
    const script = document.createElement("script");
    script.src = assetUrl(url);
    script.onload = callback;
    document.body.appendChild(script);
}

function updateUrlWithModemID(modemId) {
    const current = parseLocation();
    const page = current.page || DEFAULT_PAGE;
    const slug = PAGE_SLUGS[page] || 'status';
    if (page === 'cmtsModemTree') {
        window.location.hash = '#/cmts/tree';
        return;
    }
    const id = encodeURIComponent(modemId || '');
    window.location.hash = id ? `#/modem/${id}/${slug}` : `#/modem/${slug}`;
}


// Manage browser back/forward navigation
window.addEventListener("hashchange", () => {
    initializePageFromUrl();
});

function parseAutoFetch(value) {
    if (!value) return false;
    return value === "1" || value === "true";
}

function maybeAutoFetch(config, modemID, autoFetch) {
    if (!autoFetch || !modemID) return;
    const handlerName = config.autoFetchHandler || config.submitHandler;
    if (!handlerName) return;
    const handler = window[handlerName];
    if (typeof handler === "function") {
        handler(modemID);
    } else {
        console.warn(`Auto-fetch handler ${handlerName} not found.`);
    }
}

function navigateToModemPage(pageKey, modemId, { autoFetch = false } = {}) {
    if (!pageKey) return;
    const slug = PAGE_SLUGS[pageKey] || 'status';
    const id = modemId ? encodeURIComponent(modemId) : '';
    if (id) {
        window.location.hash = `#/modem/${id}/${slug}`;
    } else {
        window.location.hash = `#/modem/${slug}`;
    }
}

window.navigateToModemPage = navigateToModemPage;

function setActiveNav(pageKey) {
    const allIds = Object.keys(NAV_LINKS).concat('cmtsModemTreeLink');
    allIds.forEach((id) => {
        const el = document.getElementById(id);
        if (el) el.classList.remove('active');
    });
    const targetId = Object.entries(NAV_LINKS).find(([id, key]) => key === pageKey)?.[0]
        || (pageKey === 'cmtsModemTree' ? 'cmtsModemTreeLink' : null);
    if (targetId) {
        const el = document.getElementById(targetId);
        if (el) el.classList.add('active');
    }
}
