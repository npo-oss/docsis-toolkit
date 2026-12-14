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
    return err && (err.name === 'AbortError' || String(err.message || '').toLowerCase().includes('abort'));
  };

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
    const res = await fetch(url, fetchOptions);
    if (!res.ok) {
      const issue = await res.json().catch(() => null);
      const error = new Error(issue?.message || `HTTP ${res.status}`);
      error.status = res.status;
      error.code = issue?.code;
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

  api.getStatus = id => request(modem(id, 'status'));
  api.getSpectrum = (id, options) => capture(id, 'spectrum', options);
  api.getAtdmaPreEq = id => request(modem(id, 'atdma-preeq'));
  api.getOfdmConst = (id, offset) => capture(id, 'ofdm-constellation', { modulation_order_offset: offset });
  api.getOfdmMer = id => capture(id, 'ofdm-rxmer');
  api.getRfChannel = id => request(modem(id, 'rf-channels'));
  api.getAvailableFW = id => request(modem(id, 'firmware'));

  // A page change cannot cancel an upload on the modem. Reuse its request
  // on resubmit and release it as soon as the capture settles.
  const captures = new Map();
  api.getOfdmaPreEq = (id) => {
    if (!captures.has(id)) {
      const signal = new AbortController().signal;
      captures.set(id, capture(id, 'ofdma-preeq', {}, signal)
        .finally(() => captures.delete(id)));
    }
    return captures.get(id);
  };

  api.getCmtsModemTreeSummary = () => request('/api/v1/cmts/modem-tree');
  api.getCmtsDomainModems = (cmts, domain) =>
    request('/api/v1/cmts/modem-tree?' + new URLSearchParams({ cmts, domain }));

  api.bulkSpectrum = (modems, setup, opts = {}) => capture('bulk', 'spectrum', {
    modems, setup, force_tftp: opts.forceTFTP,
    timeout_s: opts.timeoutSec, concurrency: opts.concurrency,
  });

  window.api = api;
})();
