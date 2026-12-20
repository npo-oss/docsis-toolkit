// Lightweight API helper centralized for JSON endpoints
// Exposes window.api with small, focused methods


(function () {
  const api = {};

  let currentScopeId = 'global';
  let currentController = new AbortController();

  function newController() {
    currentController = new AbortController();
    return currentController;
  }

  api.setScope = function setScope(id) {
    if (id && id !== currentScopeId) {
      try { currentController.abort(); } catch (_) {}
      currentScopeId = id;
      newController();
    } else if (!id) {
      // no change but ensure controller exists
      if (!currentController) newController();
    }
    return currentScopeId;
  };

  api.bumpScope = function bumpScope() {
    // Abort all pending requests within the same logical scope and create a fresh signal
    try { currentController.abort(); } catch (_) {}
    newController();
  };

  api.isAbort = function isAbort(err) {
    return err?.name === 'AbortError';
  };

  // Only the diagnostic path and JSON payload are replayable. Never copy request headers.
  api.asCurl = ({ url, method, body }) => {
    const quote = value => "'" + value.replaceAll("'", "'\\''") + "'";
    const json = method === 'POST' ? " -H 'Content-Type: application/json' --data-raw " + quote(body) : '';
    return "curl -q -sS -H 'Accept: application/json'" + json + ' ' + quote(url);
  };

  // Associate each result with its request without retaining responses in Activity.
  const requests = new WeakMap();
  api.requestFor = result => requests.get(result);

  async function request(url, options = {}) {
    const { method = 'GET', headers = {}, body, ...rest } = options;
    const fetchOptions = {
      method,
      headers: { 'Accept': 'application/json', ...headers },
      ...rest,
    };
    // Provide an AbortSignal by default bound to the current scope unless caller supplied one
    if (!fetchOptions.signal) fetchOptions.signal = currentController.signal;
    if (body !== undefined && method !== 'GET' && method !== 'HEAD') {
      fetchOptions.body = body;
    }
    const diagnostic = { url: location.origin + url, method, body: fetchOptions.body };
    try {
      const result = await readResponse(await fetch(url, fetchOptions));
      if (result && typeof result === 'object') requests.set(result, diagnostic);
      return result;
    } catch (error) {
      if (error instanceof Error && !api.isAbort(error)) requests.set(error, diagnostic);
      throw error;
    }
  }

  async function readResponse(res) {
    if (!res.ok) {
      const issue = await res.json().catch(() => null);
      const error = new Error(issue?.message || `HTTP ${res.status}`);
      error.status = res.status;
      error.code = issue?.code;
      error.field = issue?.field;
      throw error;
    }
    // Some endpoints might return empty
    const ct = res.headers.get('content-type') || '';
    if (!ct.includes('application/json')) return {};
    return res.json();
  }

  const modem = (id, path) => `/api/v1/modems/${encodeURIComponent(id)}/${path}`;
  function capture(id, kind, options = {}, signal) {
    return request(modem(id, 'captures/' + kind), {
      method: 'POST', signal,
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(options),
    });
  }

  api.getStatus = (id, signal) => request(modem(id, 'status'), { signal });
  api.getSpectrum = (id, signal) => capture(id, 'spectrum', {}, signal);
  api.getAtdmaPreEq = (id, signal) => request(modem(id, 'atdma-preeq'), { signal });
  api.getOfdmaPreEq = (id, signal) => capture(id, 'ofdma-preeq', {}, signal);
  api.getOfdmConst = (id, offset, signal) => capture(id, 'ofdm-constellation', { modulation_order_offset: offset }, signal);
  api.getOfdmMer = (id, signal) => capture(id, 'ofdm-rxmer', {}, signal);
  api.getRfChannel = (id, signal) => request(modem(id, 'rf-channels'), { signal });
  api.getAvailableFW = (id, signal) => request(modem(id, 'firmware'), { signal });
  api.getCmEventLog = (id, signal) => request(modem(id, 'cm-event-log'), { signal });
  api.getBcmEventLog = (id, signal) => request(modem(id, 'bcm-event-log'), { signal });

  api.getCmtsModemTreeSummary = () => request('/api/v1/cmts/modem-tree');
  api.getCmtsDomainModems = (cmts, domain) =>
    request('/api/v1/cmts/modem-tree?' + new URLSearchParams({ cmts, domain }));

  api.bulkSpectrum = (modems, setup, opts = {}) => capture('bulk', 'spectrum', {
    modems, setup, force_tftp: opts.forceTFTP,
    timeout_s: opts.timeoutSec, concurrency: opts.concurrency,
  });

  window.api = api;
})();
