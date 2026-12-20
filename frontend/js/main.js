// main.js
// Entry point for the SPA-like navigation: renders pages from config and wires shared helpers.

document.addEventListener("DOMContentLoaded", () => {
    migrateSearchToHash();
    initializePageFromUrl();
    watchStartupStatus();
    setInterval(modemUi.indicators, 5000);
});

function showBuild({ version, commit, platform, go_version }) {
    const repo = 'https://github.com/npo-oss/docsis-toolkit';
    document.getElementById('buildVersion').textContent = version;
    dom.setTableRows(document.getElementById('buildInfo'), [
        ['Version', version], ['Commit', commit], ['Platform', platform], ['Go', go_version],
    ]);
    if (/^[a-f0-9]{40}$/.test(commit)) {
        document.getElementById('sourceLink').href = repo + '/tree/' + commit;
        document.getElementById('licenseLink').href = repo + '/blob/' + commit + '/LICENSE';
    }
    const tag = version.startsWith('v') ? version : version === commit.slice(0, 8) ? 'rolling-main' : '';
    document.getElementById('releaseLink').href = repo + '/releases' + (tag ? '/tag/' + tag : '');
}

// Show a banner while the backend's first collection pass runs. When it finishes,
// hide the banner and refresh the modem tree if it is open.
function watchStartupStatus() {
    const banner = document.getElementById("startupBanner");
    if (!banner) return;
    let wasStarting = false;
    const poll = () => {
        fetch("/api/v1/status", { headers: { Accept: "application/json" } })
            .then((res) => (res.ok ? res.json() : Promise.reject(new Error(`HTTP ${res.status}`))))
            .then((status) => {
                if (status.build) showBuild(status.build);
                if (status.state === "starting") {
                    if (!wasStarting) banner.replaceChildren(dom.spinner('Collecting initial CMTS inventory. The modem tree may be incomplete.'));
                    wasStarting = true;
                    banner.classList.remove("d-none");
                    setTimeout(poll, 3000);
                    return;
                }
                banner.classList.add("d-none");
                const refresh = document.getElementById("refreshCmtsModemTree");
                if (wasStarting && refresh && !refresh.disabled) refresh.click();
            })
            .catch(() => banner.classList.add("d-none"));
    };
    poll();
}

// Function to initialize the page based on URL parameters
const DEFAULT_PAGE = "cmtsModemTree";

// Pretty route slug mapping for human-readable hash paths
const PAGE_SLUGS = {
    modemStatus: 'status',
    modemFirmware: 'firmware',
    modemEventLog: 'event-logs',
    modemRfChannel: 'rf-channels',
    modemDsSpectrum: 'ds-spectrum',
    modemUsPreEq: 'us-preeq',
    modemOfdmConst: 'ofdm-constellation',
    modemOfdmMer: 'ofdm-mer',
    cmtsModemTree: 'cmts-tree',
    cmtsRolloffExplorer: 'cmts-rolloff',
};

const SLUG_TO_PAGE = Object.fromEntries(Object.entries(PAGE_SLUGS).map(([k,v]) => [v,k]));

function preEqPage() {
    return createStandardPage({
        title: `Upstream Pre-EQ Analyzer`,
        buttonText: `Fetch ATDMA & capture OFDMA`,
        statusTableId: "UsPreEqStatusTable",
        afterTable: `
        <div class="mt-4 small">
            <div id="UsPreEqAtdmaLine"></div>
            <div class="d-flex align-items-center gap-2 mt-1">
                <div id="UsPreEqOfdmaLine"></div>
                <button type="button" id="UsPreEqOfdmaRefresh" class="btn btn-sm btn-outline-secondary" disabled
                    title="Capture OFDMA pre-EQ again (writes to the modem and waits for the upload)">Capture OFDMA</button>
            </div>
        </div>
        <div id="UsPreEqSummary" class="table-responsive mt-3"></div>
        <div class="d-flex justify-content-end align-items-center gap-2 mt-3">
            <label for="levelRefSelect" class="small text-muted mb-0">Level reference</label>
            <select id="levelRefSelect" class="form-select form-select-sm w-auto">
                <option value="6.4">dBmV / 6.4 MHz</option>
                <option value="1.6">dBmV / 1.6 MHz</option>
            </select>
        </div>
        <div class="mt-2 chart-container" id="UsPreEqChartContainer" hidden>
            <canvas id="UsPreEqChart"></canvas>
        </div>
        <div class="mt-3 chart-container" id="UsPreEqIcfrChartContainer" hidden
            title="Pre-equalizer frequency response of every channel relative to its own mean dB (often called ICFR); tilt is kept. Independent of the level reference.">
            <canvas id="UsPreEqIcfrChart"></canvas>
        </div>
        <div id="UsPreEqDetails" class="mt-4" hidden>
            <ul class="nav nav-tabs" id="UsPreEqTabs" role="tablist" aria-label="Upstream pre-EQ details"></ul>
            <div id="UsPreEqPanes">
            <div id="UsPreEqPaneFreq" class="pt-3" role="tabpanel" aria-labelledby="UsPreEqPaneFreqTab" tabindex="0" hidden>
                <div class="chart-container" id="UsPreEqRippleContainer"
                    title="Amplitude ripple of every channel: the pre-EQ amplitude in dB with its linear fit (mean and slope) removed. Independent of the level reference."></div>
                <div id="UsPreEqPhaseControls" class="mt-3" hidden>
                    <div class="form-check form-switch">
                        <input class="form-check-input" type="checkbox" id="UsPreEqRawPhase" />
                        <label class="form-check-label" for="UsPreEqRawPhase">Raw OFDMA phase (before de-rotation)</label>
                    </div>
                </div>
                <div class="chart-container mt-2" id="UsPreEqPhaseContainer" hidden
                    title="OFDMA pre-EQ phase. Processed: the constant delay removed and unwrapped separately across each run of valid subcarriers. Raw: as reported, wrapped to ±π. Group delay is the more readable form of the phase."></div>
            </div>
            <div id="UsPreEqPaneGd" class="pt-3" role="tabpanel" aria-labelledby="UsPreEqPaneGdTab" tabindex="0" hidden>
                <p class="small text-muted mb-2">ATDMA band-edge filtering can increase group delay ripple even without reflections.</p>
                <p class="small text-muted mb-2">OFDMA delay wraps at ±10 µs for 50 kHz spacing and ±20 µs for 25 kHz spacing. For example, at 50 kHz a 15 µs delay appears as −5 µs.</p>
                <div class="chart-container" id="UsPreEqGdContainer" hidden
                    title="Group delay at the midpoint between adjacent bins, relative to each channel’s mean (CM-OSSI D.4.4). The tooltip also shows the delay before subtracting the mean."></div>
                <div class="chart-container mt-3" id="UsPreEqGdRippleContainer" hidden
                    title="Group delay ripple of every channel: the group delay with its linear fit (mean and slope) removed (CM-OSSI D.4.4)."></div>
            </div>
            <div id="UsPreEqPaneImp" class="pt-3" role="tabpanel" aria-labelledby="UsPreEqPaneImpTab" tabindex="0" hidden>
                <div class="d-flex align-items-center gap-2 mb-2">
                    <label for="UsPreEqImpSelect" class="small text-muted mb-0">Channel</label>
                    <select id="UsPreEqImpSelect" class="form-select form-select-sm w-auto"></select>
                </div>
                <div class="chart-container" id="UsPreEqImpContainer" hidden
                    title="Pre-EQ impulse response of the selected channel on a time axis relative to the main tap; magnitudes in dB relative to the strongest sample. ATDMA: the equalizer taps. OFDMA: the IFFT of the coefficients, which is circular: samples past half the length are shown at negative time."></div>
                <div id="UsPreEqImpMetrics" class="table-responsive mt-2"></div>
            </div>
            <div id="UsPreEqPaneEcho" class="pt-3" role="tabpanel" aria-labelledby="UsPreEqPaneEchoTab" tabindex="0" hidden>
                <div class="d-flex align-items-center gap-2 mb-2">
                        <label for="velocitySelect" class="small text-muted mb-0">Cable velocity factor</label>
                        <select id="velocitySelect" class="form-select form-select-sm w-auto">
                            <option value="0.88">0.88 (foam PE)</option>
                            <option value="0.87">0.87 (hardline, trunk/feeder)</option>
                            <option value="0.85">0.85 (foam drop/feeder)</option>
                            <option value="0.83">0.83</option>
                            <option value="0.82">0.82 (drop cable, default)</option>
                            <option value="0.78">0.78 (typical RG-6)</option>
                            <option value="0.66">0.66 (solid PE)</option>
                        </select>
                        <small class="text-muted">Used for echo distances</small>
                    </div>
                <div class="d-flex align-items-center gap-2 mb-2">
                    <label for="UsPreEqEchoFloor" class="small text-muted mb-0">Echo floor (dB rel. peak)</label>
                    <select id="UsPreEqEchoFloor" class="form-select form-select-sm w-auto"></select>
                    <div class="form-check form-switch mb-0 ms-3">
                        <input class="form-check-input" type="checkbox" role="switch" id="UsPreEqEchoGroup">
                        <label class="form-check-label small" for="UsPreEqEchoGroup">Group neighbouring OFDMA peaks</label>
                    </div>
                </div>
                <div id="UsPreEqEchoTable"></div>
            </div>
            <div id="UsPreEqPaneIq" class="pt-3" role="tabpanel" aria-labelledby="UsPreEqPaneIqTab" tabindex="0" hidden>
                <p class="small text-muted mb-2">OFDMA pre-EQ coefficients as complex numbers (dimensionless). Each point is a valid subcarrier after linear delay removal and common phase rotation. The grey circle marks unity magnitude. Radial spread shows magnitude variation, angular spread residual phase variation. A ring can occur on wide channels. Patterns may suggest reflections but do not establish their cause.</p>
                <div id="UsPreEqIqScatterContainer" style="position: relative; max-width: 480px;" hidden></div>
                <div class="chart-container mt-3" id="UsPreEqIqIContainer" hidden
                    title="In-phase part (I) of the coefficients over frequency, every OFDMA channel."></div>
                <div class="chart-container mt-3" id="UsPreEqIqQContainer" hidden
                    title="Quadrature part (Q) of the coefficients over frequency, every OFDMA channel."></div>
            </div>
            </div>
        </div>
        `,
        script: "/js/modemUsPreEq.js",
    });
}

const PAGE_CONFIG = {
    modemStatus: createStandardPage({
        title: "Modem Status",
        buttonText: "Fetch Status",
        statusTableId: "modemStatusTable",
    }),
    modemDsSpectrum: createStandardPage({
        title: "DS Spectrum Analyzer",
        buttonText: "Fetch Spectrum",
        statusTableId: "dsSpectrumStatusTable",
        afterTable: `
        <div class="mt-3 chart-container" id="dsSpectrumChartContainer" hidden></div>
        `,
        script: "/js/modemDsSpectrum.js",
    }),
    modemUsPreEq: preEqPage(),
    modemOfdmConst: createStandardPage({
        title: "Downstream OFDM Constellation Analyzer",
        buttonText: "Capture constellation",
        statusTableId: "OfdmConstellationStatusTable",
        beforeTable: `
        <label for="modulationOffset" class="form-label mt-2">Modulation order offset</label>
        <select id="modulationOffset" class="form-select w-auto">
            ${Array.from({ length: 11 }, (_, n) => `<option value="${n}">${n}</option>`).join('')}
        </select>
        <p class="form-text">0 selects the lowest order in use on each channel. Changing the offset does not start a capture.</p>
        `,
        afterTable: `
        <div id="OfdmConstellationChartContainer" class="d-flex flex-wrap gap-2"></div>
        `,
        script: "/js/modemOfdmConstellation.js",
    }),
    modemOfdmMer: createStandardPage({
        title: "OFDM MER Analyzer",
        buttonText: "Fetch MER Data",
        statusTableId: "ofdmMerStatusTable",
        afterTable: `
        <div class="mt-5 chart-container" id="ofdmMerChartContainer" hidden></div>
        <div class="table-responsive" id="ofdmMerPlcSummary"></div>
        `,
        script: "/js/modemOfdmMer.js",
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
    }),
    cmtsRolloffExplorer: {
        script: "/js/cmtsRolloffExplorer.js",
        render: () => `
        <div class="d-flex flex-wrap align-items-center justify-content-between mb-2">
            <h1 class="mb-2">Rolloff Explorer</h1>
            <div class="d-flex align-items-center gap-2 mb-2">
                <button type="button" class="btn btn-sm btn-outline-secondary" id="rolloffRefresh">Refresh CMTS/Domain</button>
                <button type="button" class="btn btn-sm btn-primary" id="rolloffFetch">Fetch Spectra</button>
            </div>
        </div>
        <div class="row g-3">
          <div class="col-md-4">
            <label for="rolloffCmtsSelect" class="form-label">CMTS</label>
            <select id="rolloffCmtsSelect" class="form-select form-select-sm"></select>
          </div>
          <div class="col-md-4">
            <label for="rolloffDomainSelect" class="form-label">Mac-Domain</label>
            <select id="rolloffDomainSelect" class="form-select form-select-sm"></select>
          </div>
        </div>
        <hr class="my-3"/>
        <div class="d-flex flex-wrap align-items-center gap-2 mb-2">
          <button class="btn btn-sm btn-outline-secondary" type="button" data-bs-toggle="collapse" data-bs-target="#captureOptions" aria-expanded="false" aria-controls="captureOptions">Capture Options</button>
          <button class="btn btn-sm btn-outline-secondary" type="button" data-bs-toggle="collapse" data-bs-target="#visualOptions" aria-expanded="false" aria-controls="visualOptions">Visualisation Options</button>
        </div>
        <div id="captureOptions" class="collapse">
        <div class="row g-2">
          <div class="col-md-2">
            <label class="form-label">Inactivity Timeout</label>
            <input id="inactivity_timeout" type="number" class="form-control form-control-sm" value="60" min="1" />
          </div>
          <div class="col-md-3">
            <label class="form-label">First Center Freq (Hz)</label>
            <input id="first_segment_center_frequency_hz" type="number" class="form-control form-control-sm" value="500000000" min="1" />
          </div>
          <div class="col-md-3">
            <label class="form-label">Last Center Freq (Hz)</label>
            <input id="last_segment_center_frequency_hz" type="number" class="form-control form-control-sm" value="1000000000" min="1" />
          </div>
          <div class="col-md-2">
            <label class="form-label">Span (Hz)</label>
            <input id="segment_frequency_span_hz" type="number" class="form-control form-control-sm" value="20000000" min="1" />
          </div>
          <div class="col-md-2">
            <label class="form-label">Bins/Segment</label>
            <input id="num_bins_per_segment" type="number" class="form-control form-control-sm" value="16" min="1" />
          </div>
          <div class="col-md-2">
            <label class="form-label">Window Function</label>
            <input id="window_function" type="number" class="form-control form-control-sm" value="1" min="0" />
          </div>
          <div class="col-md-2">
            <label class="form-label">Averages</label>
            <input id="number_of_averages" type="number" class="form-control form-control-sm" value="4" min="1" />
          </div>
          <div class="col-md-2 d-flex align-items-end">
            <div class="form-check">
              <input class="form-check-input" type="checkbox" id="force_tftp" />
              <label class="form-check-label" for="force_tftp">Force TFTP</label>
            </div>
          </div>
        </div>
        </div>
        <div id="visualOptions" class="collapse mt-2">
        <div class="row g-2">
          <div class="col-md-2">
            <label class="form-label">Bin Width (MHz)</label>
            <input id="bin_width_mhz" type="number" class="form-control form-control-sm" value="2" min="1" />
          </div>
          <div class="col-md-2">
            <label class="form-label">Groups</label>
            <input id="group_count" type="number" class="form-control form-control-sm" value="2" min="1" />
          </div>
          <div class="col-md-2">
            <label class="form-label">Smooth Window (bins)</label>
            <input id="smooth_window_bins" type="number" class="form-control form-control-sm" value="1" min="1" />
          </div>
          <div class="col-md-2">
            <label class="form-label">Norm Window (bins)</label>
            <input id="norm_bins" type="number" class="form-control form-control-sm" value="30" min="1" />
          </div>
          <div class="col-md-2 d-flex align-items-end">
            <div class="form-check">
              <input class="form-check-input" type="checkbox" id="show_group_avg" checked />
              <label class="form-check-label" for="show_group_avg">Show Group Avg</label>
            </div>
          </div>
          <div class="col-md-2 d-flex align-items-end">
            <div class="form-check">
              <input class="form-check-input" type="checkbox" id="show_group_envelope" />
              <label class="form-check-label" for="show_group_envelope">Show Min/Max</label>
            </div>
          </div>
          <div class="col-md-2 d-flex align-items-end">
            <div class="form-check">
              <input class="form-check-input" type="checkbox" id="show_raw_samples" checked/>
              <label class="form-check-label" for="show_raw_samples">Show Raw</label>
            </div>
          </div>
          <div class="col-md-3">
            <label class="form-label">Raw Mode</label>
            <select id="raw_mode" class="form-select form-select-sm">
              <option value="raw" selected>Raw</option>
              <option value="smoothed">Raw (smoothed)</option>
            </select>
          </div>
          <div class="col-md-2 d-flex align-items-end">
            <div class="form-check">
              <input class="form-check-input" type="checkbox" id="raw_blue" checked />
              <label class="form-check-label" for="raw_blue">Raw in Blue</label>
            </div>
          </div>
          <div class="col-md-2 d-flex align-items-end">
            <div class="form-check">
              <input class="form-check-input" type="checkbox" id="show_percentiles" checked />
              <label class="form-check-label" for="show_percentiles">Show Percentiles</label>
            </div>
          </div>
          <div class="col-md-2 d-flex align-items-end">
            <div class="form-check">
              <input class="form-check-input" type="checkbox" id="accessible_colors" />
              <label class="form-check-label" for="accessible_colors">Accessible Colors</label>
            </div>
          </div>
          <div class="col-md-3">
            <label class="form-label">Percentiles (0-1, comma)</label>
            <input id="percentiles" type="text" class="form-control form-control-sm" value="0.01,0.5,0.99" />
          </div>
        </div>
        </div>
        <div class="d-flex justify-content-end align-items-center mt-2 mb-2">
            <button type="button" class="btn btn-sm btn-outline-primary" id="rolloffRedraw">Redraw Graph</button>
        </div>
        <div class="small text-muted mt-1" id="rolloffSummary" role="status"></div>
        <div class="chart-container" id="rolloffRangerContainer"></div>
        <div class="mt-2 chart-container" id="rolloffChartContainer">
            <canvas id="rolloffChart"></canvas>
        </div>
        <div class="mt-2 chart-container" id="rolloffChart2Container">
            <canvas id="rolloffChart2"></canvas>
        </div>
        `,
        afterScript: () => {
            if (typeof window.cmtsRolloffExplorerInit === 'function') {
                try { window.cmtsRolloffExplorerInit(); } catch (e) { console.error('rolloff init failed', e); }
            }
        },
    },
    modemFirmware: createStandardPage({
        title: "Modem Firmware",
        buttonText: "Fetch firmware catalogue",
        statusTableId: "modemStatusTable",
        script: "/js/modemFirmware.js",
        afterTable: `
        <div id="firmwareSection" class="mt-3" style="display: none;">
            <h2>Available Firmware</h2>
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
    }),
    modemEventLog: createStandardPage({
        title: "Event Logs",
        buttonText: "Fetch log",
        statusTableId: "eventLogStatusTable",
        script: "/js/modemEventLog.js",
        afterTable: `
        <ul class="nav nav-tabs mt-3" role="tablist" aria-label="Event logs">
            ${eventLogTab('cmlog', 'CM Log', true)}
            ${eventLogTab('bcmlog', 'BCM Log', false)}
        </ul>
        <div class="tab-content">
            ${eventLogPane('cmlog', 'CM log', true, `
                <select class="form-select form-select-sm w-auto" data-log-severity aria-label="Minimum severity">
                    <option value="">All severities</option>
                    ${['emergency', 'alert', 'critical', 'error', 'warning', 'notice', 'information'].map((name, i) =>
                        `<option value="${i + 1}">${i ? name + ' or more severe' : name}</option>`).join('')}
                </select>`)}
            ${eventLogPane('bcmlog', 'BCM log', false, '')}
        </div>
        `,
    }),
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

function eventLogTab(key, label, active) {
    return `<li class="nav-item" role="presentation">
        <button class="nav-link${active ? ' active' : ''}" id="eventLogTab-${key}" data-log-tab="${key}" data-bs-toggle="tab" data-bs-target="#eventLogPane-${key}"
            type="button" role="tab" aria-controls="eventLogPane-${key}" aria-selected="${active}"${active ? '' : ' tabindex="-1"'}>${label}</button>
    </li>`;
}

function eventLogPane(key, label, active, filters) {
    return `<div class="tab-pane pt-2${active ? ' active show' : ''}" id="eventLogPane-${key}" role="tabpanel" aria-labelledby="eventLogTab-${key}" tabindex="0">
        <div class="d-flex flex-wrap align-items-center gap-2 mb-2">
            <input type="search" class="form-control form-control-sm w-auto" data-log-search placeholder="Search" aria-label="Search ${label}">
            ${filters}
            <span class="small text-muted" data-log-count aria-live="polite"></span>
        </div>
        <p class="text-muted" data-log-message></p>
        <div class="table-responsive"><table class="table table-bordered table-striped table-sm" data-log-table hidden></table></div>
    </div>`;
}

function createStandardPage(options) {
    return {
        ...options,
        render: () => standardPageMarkup(options),
    };
}

function standardPageMarkup({ title, buttonText, statusTableId, beforeTable = "", afterTable = "" }) {
    const statusTableMarkup = statusTableId ? `
        <div class="mt-3">
            <table id="${statusTableId}" class="table table-bordered table-sm"></table>
        </div>
    ` : "";

    return `
        <h1>${title}</h1>
        <form id="modemForm" class="d-flex flex-wrap align-items-center">
            <div class="input-group mb-3" style="width: 100%;">
                <input type="text" id="modemId" class="form-control" placeholder="Enter modem ID" aria-label="Modem ID">
                <button type="submit" class="btn btn-primary">${buttonText}</button>
                <button type="button" id="copyLinkButton" class="btn btn-outline-secondary" title="Copy link">
                    <i class="bi bi-link-45deg" aria-hidden="true"></i>
                    <span class="visually-hidden">Copy link</span>
                </button>
            </div>
        </form>
        <nav id="diagnostics" class="d-flex flex-wrap gap-1" aria-label="Modem diagnostics"></nav>
        <div id="retrievals" class="small mt-2" aria-live="polite"></div>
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

function migrateSearchToHash() {
    const hash = window.location.hash;
    const search = window.location.search;
    if (!hash && search && search.includes('page=')) {
        // replaceState only: setting location.hash would fire a hashchange and initialize the page a second time
        const params = new URLSearchParams(search);
        history.replaceState(null, '', `${window.location.pathname}#?${params.toString()}`);
    }
}

function initializePageFromUrl() {
    const { page, modemID, autoFetch } = parseLocation();
    if (['modemAtdmaPreEq', 'modemOfdmaPreEq', 'atdma-preeq', 'ofdma-preeq'].includes(page)) {
        const prefix = modemID ? encodeURIComponent(modemID) + '/' : '';
        history.replaceState(null, '', '#/modem/' + prefix + 'us-preeq?manual');
        renderPage('modemUsPreEq', modemID, false);
        return;
    }
    renderPage(page, modemID, autoFetch);
}

function parseLocation() {
    // Prefer pretty hash paths like: #/modem/<id>/<slug> or #/modem/<slug> or #/cmts/tree
    const raw = window.location.hash || '';
    if (raw.startsWith('#/')) {
        const body = raw.slice(2);
        const pathOnly = body.split('?')[0]; // strip query from hash path
        const path = pathOnly.replace(/^\/+/, '');
        const parts = path.split('/').filter(Boolean);
        // /cmts/tree
        if (parts[0] === 'cmts' && parts[1] === 'tree') {
            return { page: 'cmtsModemTree', modemID: '', autoFetch: false };
        }
        if (parts[0] === 'cmts' && parts[1] === 'rolloff') {
            return { page: 'cmtsRolloffExplorer', modemID: '', autoFetch: false };
        }
        // /modem/<id>/<slug> or /modem/<slug>
        if (parts[0] === 'modem') {
            if (parts.length === 3) {
                let modemID;
                try { modemID = decodeURIComponent(parts[1]); }
                catch { modemID = ''; }
                const slug = parts[2];
                const page = SLUG_TO_PAGE[slug] || slug;
                return { page, modemID, autoFetch: !!modemID && !raw.endsWith('?manual') };
            }
            if (parts.length === 2) {
                const slug = parts[1];
                const page = SLUG_TO_PAGE[slug] || slug;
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

let renderGeneration = 0;

function renderPage(pageKey, modemID, autoFetch, submission) {
    window.disconnectPreEq?.();
    window.disconnectPreEq = null;
    window.cmtsRolloffDispose?.();
    if (modemID) modemUi.select(modemID);
    const generation = ++renderGeneration;
    if (!Object.hasOwn(PAGE_CONFIG, pageKey)) pageKey = DEFAULT_PAGE;
    const config = PAGE_CONFIG[pageKey];
    const contentSection = document.getElementById("contentSection");
    if (!contentSection) return;

    // CMTS requests belong to the page. Modem requests belong to the selected modem.
    if (window.api && typeof window.api.setScope === 'function') {
        window.api.setScope(`page:${generation}`);
    }

    const html = config.render ? config.render() : "";
    if (window.modemUi) {
        window.modemUi.releaseCharts(contentSection);
        window.modemUi.releaseTooltips(contentSection);
    }
    contentSection.innerHTML = html;
    for (const key of Object.keys(PAGE_CONFIG)) {
        const link = document.getElementById(key + 'Link');
        link.classList.toggle('active', key === pageKey);
        if (key.startsWith('modem')) link.href = modemUi.href(key, modemID);
    }

    if (modemID) {
        const input = document.getElementById("modemId");
        if (input) input.value = modemID;
    }

    const afterLoad = () => {
        if (generation !== renderGeneration) return; // the script arrived after the user moved on
        attachPageHandlers(config);
        if (config.statusTableId) modemUi.open(pageKey, config, modemID, autoFetch, submission);
    };

    if (config.script) {
        loadScript(config.script, afterLoad);
    } else {
        afterLoad();
    }
}

function attachPageHandlers(config) {
    // Copy deep link button
    const copyBtn = document.getElementById('copyLinkButton');
    if (copyBtn && window.dom && typeof window.dom.copyToClipboard === 'function') {
        copyBtn.addEventListener('click', () => {
            const url = `${window.location.origin}${window.location.pathname}${window.location.hash}`;
            window.dom.copyToClipboard(url).catch(() => { copyBtn.title = 'Copy failed'; });
        });
    }
    // Autofocus the input when present (no normalization to avoid extra reloads)
    const input = document.getElementById('modemId');
    if (input) {
        input.focus();
    }
    if (typeof config.afterScript === "function") {
        config.afterScript();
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
    script.onload = () => { script.remove(); callback(); };
    document.body.appendChild(script);
}

// Manage browser back/forward navigation
window.addEventListener("hashchange", () => {
    initializePageFromUrl();
});

function parseAutoFetch(value) {
    if (!value) return false;
    return value === "1" || value === "true";
}
