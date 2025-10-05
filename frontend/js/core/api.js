// Lightweight API helper centralized for POST JSON endpoints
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
    const { method = 'POST', headers = {}, body, ...rest } = options;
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
      const text = await res.text().catch(() => '');
      throw new Error(`HTTP ${res.status}${text ? `: ${text}` : ''}`);
    }
    // Some endpoints might return empty
    const ct = res.headers.get('content-type') || '';
    if (!ct.includes('application/json')) return {};
    return res.json();
  }

  // Modem endpoints
  api.getStatus = (id) => request(`/api/modem/${encodeURIComponent(id)}/status`);
  api.getSpectrum = (id) => request(`/api/modem/${encodeURIComponent(id)}/spectrum`);
  api.getSpectrumWithParams = (id, paramsObj = {}) => {
    const params = new URLSearchParams();
    Object.entries(paramsObj || {}).forEach(([k, v]) => {
      if (v === undefined || v === null || v === '') return;
      params.set(k, String(v));
    });
    const qs = params.toString();
    const url = qs ? `/api/modem/${encodeURIComponent(id)}/spectrum?${qs}` : `/api/modem/${encodeURIComponent(id)}/spectrum`;
    return request(url, { method: 'GET' });
  };
  api.getOfdmaPreEq = (id) => request(`/api/modem/${encodeURIComponent(id)}/ofdmapreeq`);
  api.getAtdmaPreEq = (id) => request(`/api/modem/${encodeURIComponent(id)}/atdmapreeq`);
  api.getOfdmConst = (id) => request(`/api/modem/${encodeURIComponent(id)}/ofdmconst`);
  api.getOfdmMer = (id) => request(`/api/modem/${encodeURIComponent(id)}/ofdmdsmer`);
  api.getRfChannel = (id) => request(`/api/modem/${encodeURIComponent(id)}/rfchannel`);
  api.getAvailableFW = (id) => request(`/api/modem/${encodeURIComponent(id)}/avaliableFW`);
  api.postUpdateFW = (id, version) => {
    const params = new URLSearchParams();
    params.set('Version', version);
    return request(`/api/modem/${encodeURIComponent(id)}/updateFW`, {
      headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
      body: params.toString(),
    });
  };

  // CMTS tree APIs
  api.getCmtsModemTreeSummary = () => request('/api/cmts/modem-tree', { method: 'GET' });
  api.getCmtsDomainModems = (hostname, domain) => {
    const params = new URLSearchParams();
    params.set('cmts', hostname);
    params.set('domain', domain);
    return request(`/api/cmts/modem-tree?${params.toString()}`, { method: 'GET' });
  };

  // Generic bulk helper: POST body is an array of subpaths (e.g., "/{id}/spectrum?...")
  // Options: { timeoutSec }
  api.bulk = (paths, opts = {}) => {
    const timeoutSec = Number(opts.timeoutSec || 45);
    return request(`/api/modem/bulk?timeout=${timeoutSec}`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(Array.isArray(paths) ? paths : []),
    });
  };

  // Bulk spectrum by modem IDs. Body is { modems: string[], force_tftp?: bool, setup?: {...}, timeout_ms?, concurrency? }
  // opts: { timeoutSec, forceTFTP, concurrency }
  api.bulkSpectrum = (modems, setup = {}, opts = {}) => {
    const timeoutSec = Number(opts.timeoutSec || 45);
    const body = {
      modems: Array.isArray(modems) ? modems : [],
      force_tftp: !!opts.forceTFTP,
      setup,
    };
    if (opts.concurrency) body.concurrency = Number(opts.concurrency);
    return request(`/api/modem/bulk/spectrum?timeout=${timeoutSec}`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
    });
  };

  window.api = api;
})();
