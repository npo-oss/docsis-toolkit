// Lightweight API helper centralized for POST JSON endpoints
// Exposes window.api with small, focused methods

(function () {
  const api = {};

  async function request(url, options = {}) {
    const res = await fetch(url, {
      method: 'POST',
      headers: { 'Accept': 'application/json', ...(options.headers || {}) },
      body: options.body,
    });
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

  window.api = api;
})();

