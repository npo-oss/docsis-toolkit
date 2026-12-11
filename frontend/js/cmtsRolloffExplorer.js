(function () {
  const els = {};
  const state = { populateSeq: 0, fulfilled: [], lastConfig: null };
  // Keep references to active uPlot instances && last selection
  let uMainRef = null;   // combined/main chart
  let uRangerRef = null; // overview ranger
  let uNormRef = null;   // normalized chart
  let lastXSel = null;   // {min,max} last applied x-range
  let mainResizeHandler = null;
  let normResizeHandler = null;

  function $(id) { return document.getElementById(id); }

  // Colorblind-safe palette (Okabe–Ito)
  const PALETTE = [
    '#000000', // black
    '#E69F00', // orange
    '#56B4E9', // sky blue
    '#009E73', // bluish green
    '#F0E442', // yellow
    '#0072B2', // blue
    '#D55E00', // vermillion
    '#CC79A7', // reddish purple
  ];

  function readSetupInputs() {
    return {
      force_tftp: $("force_tftp")?.checked ? 'true' : 'false',
      inactivity_timeout: $("inactivity_timeout")?.value || '60',
      first_segment_center_frequency_hz: $("first_segment_center_frequency_hz")?.value || '500000000',
      last_segment_center_frequency_hz: $("last_segment_center_frequency_hz")?.value || '1000000000',
      segment_frequency_span_hz: $("segment_frequency_span_hz")?.value || '20000000',
      num_bins_per_segment: $("num_bins_per_segment")?.value || '16',
      window_function: $("window_function")?.value || '1',
      number_of_averages: $("number_of_averages")?.value || '4',
      bin_width_mhz: $("bin_width_mhz")?.value || '2',
      group_count: $("group_count")?.value || '2',
      smooth_window_bins: $("smooth_window_bins")?.value || '3',
      norm_bins: $("norm_bins")?.value || '30',
      show_group_avg: $("show_group_avg")?.checked ? 'true' : 'false',
      show_group_envelope: $("show_group_envelope")?.checked ? 'true' : 'false',
      show_raw_samples: $("show_raw_samples")?.checked ? 'true' : 'false',
      raw_blue: $("raw_blue")?.checked ? 'true' : 'false',
      raw_mode: $("raw_mode")?.value || 'raw',
      show_percentiles: $("show_percentiles")?.checked ? 'true' : 'false',
      percentiles: $("percentiles")?.value || '0.01,0.5,0.99',
      accessible_colors: $("accessible_colors")?.checked ? 'true' : 'false',
    };
  }

  // URL hash query helpers for this page (#/cmts/rolloff?param=value)
  function parsePageQuery() {
    const h = window.location.hash || '';
    const qIndex = h.indexOf('?');
    const params = new URLSearchParams(qIndex >= 0 ? h.slice(qIndex + 1) : '');
    const out = {};
    params.forEach((v, k) => { out[k] = v; });
    return out;
  }
  function setPageQuery(obj) {
    const h = window.location.hash || '#/cmts/rolloff';
    const base = h.split('?')[0];
    const p = new URLSearchParams();
    Object.entries(obj || {}).forEach(([k, v]) => {
      if (v === undefined || v === null || v === '') return;
      p.set(k, String(v));
    });
    const newHash = `${base}?${p.toString()}`;
    if (window.location.hash !== newHash) {
      const newUrl = `${window.location.pathname}${newHash}`;
      // Replace without firing hashchange / adding history entries
      try { history.replaceState(null, '', newUrl); } catch (_) { window.location.hash = newHash; }
    }
  }
  function syncQueryFromInputs() {
    const setup = readSetupInputs();
    if (els.cmtsSel && els.cmtsSel.value) setup.cmts = els.cmtsSel.value;
    if (els.domainSel && els.domainSel.value) setup.domain = els.domainSel.value;
    setPageQuery(setup);
  }

  function setSummary(text) {
    const el = $('rolloffSummary');
    if (el) el.textContent = text || '';
  }

  function setLoading(containerId, isLoading, message) {
    const container = $(containerId);
    if (!container) return;
    if (isLoading) {
      if (window.modemUi && typeof window.modemUi.showSpinner === 'function') {
        window.modemUi.showSpinner(containerId, message);
      } else {
        container.innerHTML = `<div class="text-center py-3">${message || 'Loading…'}</div>`;
      }
    }
  }

  function clearChart(containerId) {
    const container = $(containerId);
    if (!container) return;
    container.innerHTML = '';
  }

  function hsl(i, a = 1) {
    const hue = (i * 47) % 360; // step to spread hues
    return `hsla(${hue}, 70%, 50%, ${a})`;
  }
  // Ensure uPlot JS + CSS are loaded before rendering
  function ensureUPlot() {
    if (window.uPlot) return Promise.resolve();
    if (ensureUPlot._p) return ensureUPlot._p;
    ensureUPlot._p = new Promise((resolve, reject) => {
      try {
        if (!document.querySelector('link[data-uplot-css]')) {
          const link = document.createElement('link');
          link.rel = 'stylesheet';
          link.href = (typeof assetUrl === 'function') ? assetUrl('/css/uPlot.min.css') : '/asset/css/uPlot.min.css';
          link.setAttribute('data-uplot-css', '1');
          document.head.appendChild(link);
        }
        const script = document.createElement('script');
        script.src = (typeof assetUrl === 'function') ? assetUrl('/js/uPlot.iife.min.js') : '/asset/js/uPlot.iife.min.js';
        script.onload = () => resolve();
        script.onerror = (e) => reject(e);
        document.body.appendChild(script);
      } catch (e) {
        reject(e);
      }
    });
    return ensureUPlot._p;
  }
  // Helpers introduced during refactor
  function isFiniteNum(v) { return typeof v === 'number' && Number.isFinite(v); }
  function smoothArray(arr, windowBins) {
    const w = Math.max(1, Math.floor(windowBins || 1));
    const n = arr.length;
    if (w <= 1) return arr.slice();
    const out = new Array(n).fill(NaN);
    const half = Math.floor(w / 2);
    for (let i = 0; i < n; i++) {
      let s = 0, c = 0;
      for (let j = i - half; j <= i + half; j++) {
        if (j < 0 || j >= n) continue;
        const v = arr[j]; if (isFiniteNum(v)) { s += v; c++; }
      }
      out[i] = c ? (s / c) : NaN;
    }
    return out;
  }
  function slidingMin(arr, windowBins) {
    const w = Math.max(1, Math.floor(windowBins || 1));
    const n = arr.length;
    if (w <= 1) return arr.slice();
    const out = new Array(n).fill(NaN);
    const half = Math.floor(w / 2);
    for (let i = 0; i < n; i++) {
      let m = Infinity; let seen = false;
      for (let j = i - half; j <= i + half; j++) {
        if (j < 0 || j >= n) continue;
        const v = arr[j]; if (isFiniteNum(v)) { if (v < m) m = v; seen = true; }
      }
      out[i] = seen ? m : NaN;
    }
    return out;
  }
  function slidingMax(arr, windowBins) {
    const w = Math.max(1, Math.floor(windowBins || 1));
    const n = arr.length;
    if (w <= 1) return arr.slice();
    const out = new Array(n).fill(NaN);
    const half = Math.floor(w / 2);
    for (let i = 0; i < n; i++) {
      let m = -Infinity; let seen = false;
      for (let j = i - half; j <= i + half; j++) {
        if (j < 0 || j >= n) continue;
        const v = arr[j]; if (isFiniteNum(v)) { if (v > m) m = v; seen = true; }
      }
      out[i] = seen ? m : NaN;
    }
    return out;
  }

  function buildDatasetForModem(modemId, spectrumResponse, index) {
    const analyses = Array.isArray(spectrumResponse?.spectrum_analysis_data) ? spectrumResponse.spectrum_analysis_data : [];
    const points = [];
    analyses.forEach((a) => {
      if (Array.isArray(a.spectrum_data)) {
        a.spectrum_data.forEach((p) => { if (p && typeof p.f === 'number' && typeof p.a === 'number') points.push({ x: p.f, y: p.a }); });
      }
    });
    const color = hsl(index, 1);
    return window.charts.lineDataset({
      label: modemId,
      points,
      borderColor: color,
      backgroundColor: hsl(index, 0.15),
      fill: false,
      tension: 0,
      borderWidth: 1,
      pointRadius: 0,
      spanGaps: true,
    });
  }

  // Convert datasets (Chart.js-format) into uPlot data arrays
  function toUplotData(datasets) {
    const xSet = new Set();
    const seriesMaps = [];
    const meta = [];
    (datasets || []).forEach((ds) => {
      const m = new Map();
      (ds?.data || []).forEach((pt) => {
        if (!pt) return;
        const x = Number(pt.x); const y = Number(pt.y);
        if (!Number.isNaN(x) && !Number.isNaN(y)) { xSet.add(x); m.set(x, y); }
      });
      seriesMaps.push(m);
      meta.push(ds || {});
    });
    const xs = Array.from(xSet).sort((a, b) => a - b);
    const series = [xs];
    seriesMaps.forEach((m) => {
      const ys = xs.map((x) => (m.has(x) ? m.get(x) : NaN));
      series.push(ys);
    });
    return { xs, series, meta };
  }

  // Inline legend under the nearest .chart-container (non-raw series only)
  function attachLegend(u, meta, { valueUnit = 'dB', xUnit = 'MHz' } = {}) {
    const legend = document.createElement('div');
    legend.className = 'uplot-legend-inline';
    Object.assign(legend.style, { fontSize: '12px', marginTop: '4px', marginBottom: '6px', lineHeight: '1.25' });
    // Find closest chart-container
    let chartCont = u.root.parentNode;
    while (chartCont && chartCont !== document.body && !(chartCont.classList && chartCont.classList.contains('chart-container'))) {
      chartCont = chartCont.parentNode;
    }
    const parent = chartCont && chartCont.parentNode ? chartCont.parentNode : (u.root.parentNode || document.body);
    // Remove any previous legend for this container
    if (chartCont && chartCont._legendEl && chartCont._legendEl.parentNode) {
      chartCont._legendEl.parentNode.removeChild(chartCont._legendEl);
    }
    // Insert legend after the chart container, not inside it
    if (chartCont && chartCont.nextSibling) {
      parent.insertBefore(legend, chartCont.nextSibling);
    } else {
      parent.appendChild(legend);
    }
    if (chartCont) chartCont._legendEl = legend;

    function update() {
      const idx = u.cursor?.idx ?? -1;
      const x = idx >= 0 ? u.data[0]?.[idx] : null;
      const yCur = u.posToVal(u.cursor?.top ?? 0, 'y');
      const header = (typeof x === 'number' && Number.isFinite(x))
        ? `<strong>${x.toFixed(2)} ${xUnit}</strong> · Y: ${Number.isFinite(yCur) ? yCur.toFixed(2) : '--'} ${valueUnit}`
        : `Y: ${Number.isFinite(yCur) ? yCur.toFixed(2) : '--'} ${valueUnit}`;

      const items = [];
      for (let si = 1; si < u.series.length; si++) {
        const dsMeta = meta[si - 1] || {};
        if (dsMeta.datasetType === 'raw') continue;
        const stroke = typeof u.series[si].stroke === 'function' ? u.series[si].stroke(si) : (u.series[si].stroke || dsMeta.borderColor || '#999');
        const label = dsMeta.label || `S${si}`;
        const val = (idx >= 0 && Array.isArray(u.data[si])) ? u.data[si][idx] : null;
        const valStr = (typeof val === 'number' && Number.isFinite(val)) ? val.toFixed(2) : '--';
        items.push(`<span style=\"margin-right:10px;\"><span style=\"display:inline-block;width:10px;height:10px;background:${stroke};margin-right:6px\"></span>${label}: ${valStr} ${valueUnit}</span>`);
      }
      legend.innerHTML = `<div>${header}</div><div style=\"margin-top:4px;\">${items.join(' ')}</div>`;
    }

    (u.hooks.setCursor = u.hooks.setCursor || []).push(update);
    update();
  }


  function renderCombinedChart(datasets) {
    const mainCont = $('rolloffChartContainer');
    const rangerCont = $('rolloffRangerContainer');
    if (!mainCont || !rangerCont || !window.uPlot) return;
    clearChart('rolloffChartContainer');
    clearChart('rolloffRangerContainer');

    const { series, xs, meta } = toUplotData(datasets);
    if (!xs.length) { mainCont.innerHTML = '<div class="text-muted">No data.</div>'; return; }

    const width = mainCont.clientWidth || 800;
    const xMin = xs[0];
    const xMax = xs[xs.length - 1];

    const useAcc = readSetupInputs().accessible_colors;
    let groupIdx = 0;
    const baseSeries = [{}, ...meta.map((ds, i) => {
      const t = ds.datasetType;
      const width = t === 'group_avg' ? 3 : (t === 'percentile' || t === 'group_min' || t === 'group_max' ? 1 : 1.2);
      let stroke = '#007bff';
      if (t === 'group_avg') {
        stroke = useAcc === 'true' ? PALETTE[groupIdx % PALETTE.length] : hsl(groupIdx, 1);
        groupIdx++;
      } else if (t === 'percentile') {
        stroke = '#777777';
      } else if (t === 'group_min' || t === 'group_max') {
        stroke = '#888888';
      } else if (t === 'raw') {
        stroke = ds.borderColor || 'rgba(0,123,255,0.12)';
      } else if (ds.borderColor) {
        stroke = ds.borderColor;
      }
      return ({
        label: ds.label || `S${i+1}`,
        width,
        stroke,
        points: { show: false },
        spanGaps: ds.datasetType === 'raw' ? true : false,
      });
    })];

    // Zoomed chart with resilient y-range (fallback when viewport empty)
    let lastYRange = null;
    const uZoomed = new uPlot({
      width,
      height: 300,
      legend: { show: false },
      cursor: { focus: { prox: 0 }, points: { show: false } },
      scales: {
        x: { time: false, min: xMin, max: xMax },
        y: { range: (u, min, max) => {
          const ok = Number.isFinite(min) && Number.isFinite(max);
          if (ok) { lastYRange = [min, max]; return [min, max]; }
          return lastYRange || [-80, 20];
        } }
      },
      axes: [
        { label: 'Frequency (MHz)' },
        { label: 'Power (dB)' },
      ],
      series: baseSeries,
      select: { over: false },
    }, series, mainCont);
    attachLegend(uZoomed, meta, { valueUnit: "dB", xUnit: "MHz" });

    // Ranger with grips controlling zoomed x-range
    const uRanger = new uPlot({
      width,
      height: 100,
      legend: { show: false },
      cursor: {
        x: false,
        y: false,
        points: { show: false },
        drag: { setScale: false, setSelect: true, x: true, y: false },
      },
      scales: { x: { time: false } },
      axes: [
        { show: false },
        { show: false },
      ],
      series: baseSeries,
      hooks: {
        ready: [u => {
          // initial select: full range
          const left = Math.round(u.valToPos(xMin, 'x'));
          const widthSel = Math.round(u.valToPos(xMax, 'x')) - left;
          const height = u.bbox.height / devicePixelRatio;
          u.setSelect({ left, width: widthSel, height }, false);

          const sel = u.root.querySelector('.u-select');
          if (!sel) return;

          // helpers
          const doc = document;
          let x0, lft0, wid0;
          const debounce = (fn) => {
            let raf; return (...args) => { if (raf) return; raf = requestAnimationFrame(() => { fn(...args); raf = null; }); };
          };
          const on = (ev, el, fn) => el.addEventListener(ev, fn);
          const off = (ev, el, fn) => el.removeEventListener(ev, fn);
          const select = (newLft, newWid) => { u.setSelect({ left: newLft, width: newWid, height }, false); };
          const getClientX = (ev) => {
            if (!ev) return 0;
            if (ev.touches && ev.touches[0]) return ev.touches[0].clientX;
            if (ev.changedTouches && ev.changedTouches[0]) return ev.changedTouches[0].clientX;
            return ev.clientX || 0;
          };

          function snapRange(min, max) {
            // snap to nearest sample bounds && ensure at least 2 x points
            let lo = 0, hi = xs.length;
            while (lo < hi) { const mid = (lo + hi) >> 1; if (xs[mid] < min) lo = mid + 1; else hi = mid; }
            let i = lo;
            lo = 0; hi = xs.length;
            while (lo < hi) { const mid = (lo + hi) >> 1; if (xs[mid] <= max) lo = mid + 1; else hi = mid; }
            let j = lo;
            if (j - i < 2) {
              if (i <= 0) { i = 0; j = Math.min(xs.length, 2); }
              else if (j >= xs.length) { j = xs.length; i = Math.max(0, j - 2); }
              else { i = Math.max(0, i - 1); j = Math.min(xs.length, i + 2); }
            }
            return [xs[i], xs[j - 1]];
          }
          const applyRange = (min, max) => {
            const [sMin, sMax] = snapRange(min, max);
            if (uZoomed) uZoomed.setScale('x', { min: sMin, max: sMax });
            if (uNormRef) uNormRef.setScale('x', { min: sMin, max: sMax });
            lastXSel = { min: sMin, max: sMax };
          };
          
          const zoom = (newLft, newWid) => {
            const min = u.posToVal(newLft, 'x');
            const max = u.posToVal(newLft + newWid, 'x');
            applyRange(min, max);
          };
          const update = (newLft, newWid) => {
            const newRgt = newLft + newWid;
            const maxRgt = u.bbox.width / devicePixelRatio;
            if (newLft >= 0 && newRgt <= maxRgt) { select(newLft, newWid); zoom(newLft, newWid); }
          };
          const bindMove = (e, onMove) => {
            x0 = getClientX(e); lft0 = u.select.left; wid0 = u.select.width;
            const _onMove = debounce((ev) => onMove(ev));
            on('mousemove', doc, _onMove);
            on('touchmove', doc, _onMove);
            const _onUp = () => { off('mouseup', doc, _onUp); off('mousemove', doc, _onMove); off('touchend', doc, _onUp); off('touchcancel', doc, _onUp); off('touchmove', doc, _onMove); };
            on('mouseup', doc, _onUp);
            on('touchend', doc, _onUp);
            on('touchcancel', doc, _onUp);
            if (e.preventDefault) e.preventDefault();
            e.stopPropagation();
          };

          on('mousedown', sel, e => { bindMove(e, ev => update(lft0 + (getClientX(ev) - x0), wid0)); });
          on('touchstart', sel, e => { bindMove(e, ev => update(lft0 + (getClientX(ev) - x0), wid0)); });
          const gripL = document.createElement('div'); gripL.className = 'u-grip-l'; sel.appendChild(gripL);
          const gripR = document.createElement('div'); gripR.className = 'u-grip-r'; sel.appendChild(gripR);
          on('mousedown', gripL, e => { bindMove(e, ev => update(lft0 + (getClientX(ev) - x0), wid0 - (getClientX(ev) - x0))); });
          on('mousedown', gripR, e => { bindMove(e, ev => update(lft0, wid0 + (getClientX(ev) - x0))); });
          on('touchstart', gripL, e => { bindMove(e, ev => update(lft0 + (getClientX(ev) - x0), wid0 - (getClientX(ev) - x0))); });
          on('touchstart', gripR, e => { bindMove(e, ev => update(lft0, wid0 + (getClientX(ev) - x0))); });
        }],
        setSelect: [u => {
          const s = u.select; if (!s) return;
          const min = u.posToVal(s.left, 'x');
          const max = u.posToVal(s.left + s.width, 'x');
          const [sMin, sMax] = snapRange(min, max);
          if (uZoomed) uZoomed.setScale('x', { min: sMin, max: sMax });
          if (uNormRef) uNormRef.setScale('x', { min: sMin, max: sMax });
          lastXSel = { min: sMin, max: sMax };
        }],
      },
    }, series, rangerCont);

    // Resize h&&ling
    // detach any previous handler to avoid stacking
    if (mainResizeHandler) {
      try { window.removeEventListener('resize', mainResizeHandler); } catch (_) {}
    }
    const onResize = () => {
      const wMain = mainCont.clientWidth || width;
      const wRng = rangerCont.clientWidth || width;
      uZoomed.setSize({ width: wMain, height: 300 });
      uRanger.setSize({ width: wRng, height: 100 });
    };
    window.addEventListener('resize', onResize);
    mainResizeHandler = onResize;
    // Save refs for cross-plot sync
    uMainRef = uZoomed;
    uRangerRef = uRanger;
    // Ensure container heights are correct and independent
    try { mainCont.style.height = '300px'; } catch (_) {}
    try { rangerCont.style.height = '100px'; } catch (_) {}
  }

  function renderNormalizedChart(datasets) {
    const container = $('rolloffChart2Container');
    if (!container || !window.uPlot) return;
    try { container.classList.remove('mt-3'); } catch (_) {}
    container.style.marginTop = '8px';
    // normalized plot is single 300px chart; override container height to prevent extra whitespace
    try { container.style.height = '300px'; } catch (_) {}
    clearChart('rolloffChart2Container');
    const { series, xs, meta } = toUplotData(datasets);
    if (!xs.length) { container.innerHTML = '<div class="text-muted">No data.</div>'; return; }
    const width = container.clientWidth || 800;
    const useAccN = readSetupInputs().accessible_colors;
    let nGroupIdx = 0;
    const baseSeries = [{}, ...meta.map((ds, i) => {
      const t = ds.datasetType;
      const width = t === 'group_avg' ? 3 : (t === 'percentile' || t === 'group_min' || t === 'group_max' ? 1 : 1.2);
      let stroke = '#198754';
      if (t === 'group_avg') {
        stroke = useAccN === 'true' ? PALETTE[nGroupIdx % PALETTE.length] : hsl(nGroupIdx, 1);
        nGroupIdx++;
      } else if (t === 'percentile') {
        stroke = '#777777';
      } else if (t === 'group_min' || t === 'group_max') {
        stroke = '#888888';
      } else if (t === 'raw') {
        stroke = ds.borderColor || 'rgba(0,123,255,0.12)';
      } else if (ds.borderColor) {
        stroke = ds.borderColor;
      }
      return ({
        label: ds.label || `S${i+1}`,
        width,
        stroke,
        points: { show: false },
        spanGaps: ds.datasetType === 'raw' ? true : false,
      });
    })];
    const u = new uPlot({
      width,
      height: 300,
      legend: { show: false },
      cursor: { focus: { prox: 0 }, points: { show: false } },
      scales: { x: { time: false } },
      axes: [ { label: 'Frequency (MHz)' }, { label: 'Δ Power (dB)' } ],
      series: baseSeries,
    }, series, container);
    attachLegend(u, meta, { valueUnit: "dB", xUnit: "MHz" });
    uNormRef = u;
    // attach resize for normalized chart; remove previous handler first
    if (normResizeHandler) {
      try { window.removeEventListener('resize', normResizeHandler); } catch (_) {}
    }
    const normOnResize = () => {
      const w = container.clientWidth || width;
      u.setSize({ width: w, height: 300 });
    };
    window.addEventListener('resize', normOnResize);
    normResizeHandler = normOnResize;
    if (lastXSel) {
      try { u.setScale('x', { min: lastXSel.min, max: lastXSel.max }); } catch (_) {}
    }
  }

  // Consolidation helpers
  function consolidateResponses(responses, { binWidthMHz = 5, groupCount = 2, smoothWindowBins = 3 } = {}) {
    // Extract all points per modem
    const modemSeries = [];
    responses.forEach(({ id, resp }) => {
      const analyses = Array.isArray(resp?.spectrum_analysis_data) ? resp.spectrum_analysis_data : [];
      const pts = [];
      analyses.forEach((a) => {
        if (Array.isArray(a.spectrum_data)) a.spectrum_data.forEach((p) => { if (p && typeof p.f === 'number' && typeof p.a === 'number') pts.push({ f: p.f, a: p.a }); });
      });
      if (pts.length) modemSeries.push({ id, pts });
    });
    if (!modemSeries.length) return { datasets: [], centers: [], binned: [] };

    // Determine global min/max frequency
    let minF = Infinity, maxF = -Infinity;
    modemSeries.forEach(({ pts }) => {
      pts.forEach(({ f }) => { if (f < minF) minF = f; if (f > maxF) maxF = f; });
    });
    const bw = Math.max(1, Number(binWidthMHz) || 5);
    const start = Math.floor(minF / bw) * bw;
    const end = Math.ceil(maxF / bw) * bw;
    const binCount = Math.max(1, Math.floor((end - start) / bw) + 1);
    const centers = Array.from({ length: binCount }, (_, i) => start + i * bw);

    // Bin each modem series
    const binned = modemSeries.map(({ id, pts }) => {
      const avg = (function(){
        const sums = new Float64Array(binCount);
        const counts = new Uint32Array(binCount);
        pts.forEach(({ f, a }) => {
          const idx = Math.floor((f - start) / bw);
          if (idx >= 0 && idx < binCount) { sums[idx] += a; counts[idx]++; }
        });
        const out = new Array(binCount);
        for (let i = 0; i < binCount; i++) out[i] = counts[i] ? (sums[i] / counts[i]) : NaN;
        return out;
      })();
      const mean = avg.reduce((acc, v) => acc + (isFiniteNum(v) ? v : 0), 0) / avg.reduce((c, v) => c + (isFiniteNum(v) ? 1 : 0), 0);
      return { id, avg, mean };
    });

    // Grouping by overall mean using simple 1D k-means (k groups)
    const k = Math.max(1, Math.floor(Number(groupCount) || 1));
    const values = binned.map(b => b.mean);
    let centroids = [];
    if (k === 1) {
      centroids = [values.reduce((a, v) => a + v, 0) / values.length];
    } else {
      const minV = Math.min(...values);
      const maxV = Math.max(...values);
      centroids = Array.from({ length: k }, (_, i) => minV + (i * (maxV - minV) / Math.max(1, k - 1)));
      for (let iter = 0; iter < 20; iter++) {
        const groups = Array.from({ length: k }, () => []);
        values.forEach((v, idx) => {
          let best = 0, bestD = Infinity;
          centroids.forEach((c, gi) => { const d = Math.abs(v - c); if (d < bestD) { bestD = d; best = gi; } });
          groups[best].push(idx);
        });
        const newC = centroids.slice();
        groups.forEach((idxs, gi) => {
          if (idxs.length) {
            let s = 0; idxs.forEach(ii => { s += values[ii]; });
            newC[gi] = s / idxs.length;
          }
        });
        let changed = newC.some((c, i) => Math.abs(c - centroids[i]) > 1e-6);
        centroids = newC;
        if (!changed) break;
      }
    }

    const groupsOut = Array.from({ length: k }, () => ({ members: [], avg: new Array(binCount).fill(NaN), min: new Array(binCount).fill(NaN), max: new Array(binCount).fill(NaN) }));
    // Assign modems to nearest centroid
    binned.forEach((b, idx) => {
      let best = 0, bestD = Infinity;
      centroids.forEach((c, gi) => { const d = Math.abs(b.mean - c); if (d < bestD) { bestD = d; best = gi; } });
      groupsOut[best].members.push(idx);
    });

    // For each group, compute per-bin mean/min/max across members
    groupsOut.forEach((g) => {
      const sums = new Float64Array(binCount);
      const counts = new Uint32Array(binCount);
      const mins = new Array(binCount).fill(Infinity);
      const maxs = new Array(binCount).fill(-Infinity);
      g.members.forEach((mi) => {
        const arr = binned[mi].avg;
        for (let i = 0; i < binCount; i++) {
          const v = arr[i];
          if (Number.isFinite(v)) {
            sums[i] += v; counts[i]++;
            if (v < mins[i]) mins[i] = v;
            if (v > maxs[i]) maxs[i] = v;
          }
        }
      });
      const avg = new Array(binCount);
      const outMin = new Array(binCount);
      const outMax = new Array(binCount);
      for (let i = 0; i < binCount; i++) {
        avg[i] = counts[i] ? (sums[i] / counts[i]) : NaN;
        outMin[i] = counts[i] ? mins[i] : NaN;
        outMax[i] = counts[i] ? maxs[i] : NaN;
      }
      g.avg = avg; g.min = outMin; g.max = outMax;
    });

    // Smoothing helpers
    const w = Math.max(1, Math.floor(Number(smoothWindowBins) || 1));
    groupsOut.forEach((g) => {
      g.avg = smoothArray(g.avg, w);
      g.min = slidingMin(g.min, w);
      g.max = slidingMax(g.max, w);
    });

    // Build average datasets && expose group envelopes
    const datasets = [];
    groupsOut.forEach((g, gi) => {
      const avgPts = [];
      for (let i = 0; i < binCount; i++) { const v = g.avg[i]; if (Number.isFinite(v)) avgPts.push({ x: centers[i], y: v }); }
      const color = hsl(gi, 1);
      datasets.push(window.charts.lineDataset({
        label: `Group ${gi + 1} (n=${g.members.length})`,
        points: avgPts,
        borderColor: color,
        backgroundColor: hsl(gi, 0.12),
        fill: false,
        tension: 0,
        pointRadius: 0,
        borderWidth: 2,
        datasetType: 'group_avg',
        nMembers: g.members.length,
      }));
    });

    return { datasets, centers, binned: binned.map(b => b.avg), groups: groupsOut };
  }

  function percentileDatasets(centers, binnedSeries, percentiles, smoothWindowBins = 1) {
    // percentiles: array of numbers in [0,1]
    const binCount = centers.length;
    const ps = percentiles.filter(p => typeof p === 'number' && p >= 0 && p <= 1);
    const datasets = [];
    if (!ps.length || !binCount) return datasets;

    // Collect per-bin arrays && compute percentile
    function percentile(arr, p) {
      if (!arr.length) return NaN;
      const a = arr.slice().sort((x, y) => x - y);
      const idx = (a.length - 1) * p;
      const lo = Math.floor(idx), hi = Math.ceil(idx);
      if (lo === hi) return a[lo];
      const h = idx - lo; return a[lo] * (1 - h) + a[hi] * h;
    }

    const nMembers = binnedSeries.length;
    ps.forEach((p, i) => {
      const vals = new Array(binCount).fill(NaN);
      for (let b = 0; b < binCount; b++) {
        const col = [];
        binnedSeries.forEach(series => { const v = series[b]; if (Number.isFinite(v)) col.push(v); });
        vals[b] = percentile(col, p);
      }
      // Smooth
      const w = Math.max(1, Math.floor(Number(smoothWindowBins) || 1));
      const sm = smoothArray(vals, smoothWindowBins);
      const pts = [];
      for (let b = 0; b < binCount; b++) { const v = sm[b]; if (Number.isFinite(v)) pts.push({ x: centers[b], y: v }); }
      datasets.push(window.charts.lineDataset({
        label: `P${Math.round(p * 100)}`,
        points: pts,
        borderColor: 'rgba(50,50,50,0.9)',
        backgroundColor: 'rgba(50,50,50,0.05)',
        fill: false,
        tension: 0,
        pointRadius: 0,
        borderWidth: 1,
        datasetType: 'percentile',
        nMembers,
      }));
    });
    return datasets;
  }

  function buildNormalizedDatasets(consolidated, fulfilled, smoothWindowBins, binWidthMHz) {
    const centers = consolidated.centers || [];
    const binCount = centers.length;
    if (!binCount) return [];
    const w = Math.max(1, Math.floor(smoothWindowBins));
    const half = Math.floor(w / 2);
    const normBins = Math.max(1, Math.floor(Number((document.getElementById('norm_bins')||{}).value) || 1));
    function smoothAvg(arr) {
      if (w <= 1) return arr.slice();
      const out = new Array(binCount).fill(NaN);
      for (let i = 0; i < binCount; i++) {
        let s = 0, c = 0;
        for (let j = i - half; j <= i + half; j++) {
          if (j < 0 || j >= binCount) continue;
          const v = arr[j]; if (Number.isFinite(v)) { s += v; c++; }
        }
        out[i] = c ? s / c : NaN;
      }
      return out;
    }

    // Build per-modem smoothed, normalized arrays
    const series = [];
    fulfilled.forEach((entry) => {
      const sums = new Float64Array(binCount);
      const counts = new Uint32Array(binCount);
      const analyses = Array.isArray(entry.resp?.spectrum_analysis_data) ? entry.resp.spectrum_analysis_data : [];
      analyses.forEach((a) => {
        if (!Array.isArray(a.spectrum_data)) return;
        a.spectrum_data.forEach((p) => {
          if (!p || typeof p.f !== 'number' || typeof p.a !== 'number') return;
          const idx = Math.floor((p.f - centers[0]) / binWidthMHz);
          if (idx >= 0 && idx < binCount) { sums[idx] += p.a; counts[idx]++; }
        });
      });
      const avg = new Array(binCount);
      for (let i = 0; i < binCount; i++) avg[i] = counts[i] ? (sums[i] / counts[i]) : NaN;
      const sm = smoothArray(avg, w);
      // Normalize using the average of the first N finite bins
      let s0 = 0, c0 = 0;
      for (let i = 0; i < Math.min(normBins, binCount); i++) { const v = sm[i]; if (Number.isFinite(v)) { s0 += v; c0++; } }
      const base = c0 ? (s0 / c0) : null;
      if (base === null) return;
      const norm = sm.map((v) => Number.isFinite(v) ? (v - base) : NaN);
      series.push(norm);
    });

    if (!series.length) return [];

    // Build group averages/min/max over normalized series using the same grouping (by overall mean of original binned)
    // For simplicity, compute overall mean per series on the normalized data (equivalent up to a constant shift)
    const means = series.map(arr => {
      let s = 0, c = 0; arr.forEach(v => { if (Number.isFinite(v)) { s += v; c++; } });
      return c ? (s / c) : 0;
    });
    const k = Math.max(1, Math.floor(Number((document.getElementById('group_count')||{}).value) || 1));
    let centroids = [];
    if (k === 1) {
      centroids = [means.reduce((a, v) => a + v, 0) / means.length];
    } else {
      const minV = Math.min(...means); const maxV = Math.max(...means);
      centroids = Array.from({ length: k }, (_, i) => minV + (i * (maxV - minV) / Math.max(1, k - 1)));
      for (let iter = 0; iter < 20; iter++) {
        const groups = Array.from({ length: k }, () => []);
        means.forEach((v, idx) => {
          let best = 0, bestD = Infinity;
          centroids.forEach((c, gi) => { const d = Math.abs(v - c); if (d < bestD) { bestD = d; best = gi; } });
          groups[best].push(idx);
        });
        const newC = centroids.slice();
        groups.forEach((idxs, gi) => { if (idxs.length) { let s = 0; idxs.forEach(ii => { s += means[ii]; }); newC[gi] = s / idxs.length; } });
        let changed = newC.some((c, i) => Math.abs(c - centroids[i]) > 1e-6);
        centroids = newC; if (!changed) break;
      }
    }

    const groups = Array.from({ length: k }, () => ({ members: [], avg: new Array(binCount).fill(NaN) }));
    series.forEach((arr, idx) => {
      let best = 0, bestD = Infinity;
      centroids.forEach((c, gi) => { const d = Math.abs(means[idx] - c); if (d < bestD) { bestD = d; best = gi; } });
      groups[best].members.push(idx);
    });
    groups.forEach((g) => {
      const sums = new Float64Array(binCount);
      const counts = new Uint32Array(binCount);
      g.members.forEach((mi) => {
        const arr = series[mi];
        for (let i = 0; i < binCount; i++) { const v = arr[i]; if (Number.isFinite(v)) { sums[i] += v; counts[i]++; } }
      });
      for (let i = 0; i < binCount; i++) g.avg[i] = counts[i] ? (sums[i] / counts[i]) : NaN;
    });

    const datasets = [];
    const cfg = readSetupInputs();
    const showGroupAvg = cfg.show_group_avg === 'true';
    // Build group datasets but append them last so they render on top
    const groupDs = [];
    groups.forEach((g, gi) => {
      const pts = [];
      for (let i = 0; i < binCount; i++) { const v = g.avg[i]; if (Number.isFinite(v)) pts.push({ x: centers[i], y: v }); }
      if (showGroupAvg) {
        groupDs.push(window.charts.lineDataset({
          label: `Group ${gi + 1} Δ (n=${g.members.length})`,
          points: pts,
          borderColor: hsl(gi, 1),
          backgroundColor: hsl(gi, 0.12),
          fill: false,
          tension: 0,
          pointRadius: 0,
          borderWidth: 3,
          datasetType: 'group_avg',
          nMembers: g.members.length,
        }));
      }
    });

    // Optional smoothed raw normalized overlays
    if (cfg.show_raw_samples === 'true') {
      const rawBlue = cfg.raw_blue === 'true';
      fulfilled.forEach((entry, idx) => {
        const sums = new Float64Array(binCount); const counts = new Uint32Array(binCount);
        const analyses = Array.isArray(entry.resp?.spectrum_analysis_data) ? entry.resp.spectrum_analysis_data : [];
        analyses.forEach((a) => {
          if (!Array.isArray(a.spectrum_data)) return;
          a.spectrum_data.forEach((p) => {
            if (!p || typeof p.f !== 'number' || typeof p.a !== 'number') return;
            const bi = Math.floor((p.f - centers[0]) / binWidthMHz);
            if (bi >= 0 && bi < binCount) { sums[bi] += p.a; counts[bi]++; }
          });
        });
        const avg = new Array(binCount); for (let i = 0; i < binCount; i++) avg[i] = counts[i] ? (sums[i] / counts[i]) : NaN;
        const sm = smoothArray(avg, w);
        let s0 = 0, c0 = 0; for (let i = 0; i < Math.min(normBins, binCount); i++) { const vv = sm[i]; if (Number.isFinite(vv)) { s0 += vv; c0++; } }
        if (!c0) return;
        const base = s0 / c0;
        const norm = sm.map((v) => Number.isFinite(v) ? (v - base) : NaN);
        const pts = []; for (let i = 0; i < binCount; i++) { const v = norm[i]; if (Number.isFinite(v)) pts.push({ x: centers[i], y: v }); }
        if (pts.length) datasets.push(window.charts.lineDataset({
          label: entry.id,
          points: pts,
          borderColor: rawBlue ? 'rgba(0,123,255,0.12)' : hsl(idx, 0.12), backgroundColor: 'rgba(0,0,0,0)', fill: false,
          tension: 0, pointRadius: 0, hoverRadius: 0, hitRadius: 0, borderWidth: 1, spanGaps: true,
          datasetType: 'raw',
        }));
      });
    }

    // Percentiles over normalized series
    if (cfg.show_percentiles === 'true') {
      const pctList = String(cfg.percentiles || '').split(',').map(s => parseFloat(s.trim())).filter(n => !Number.isNaN(n) && n >= 0 && n <= 1);
      // Reuse percentileDatasets with normalized series
      const pctDs = percentileDatasets(centers, series, pctList, smoothWindowBins);
      datasets.push(...pctDs);
    }
    // Append group averages last so they render above raw/percentiles
    if (groupDs.length) datasets.push(...groupDs);

    return datasets;
  }

  function buildDatasetsFromFulfilled(fulfilled) {
    const cfg = readSetupInputs();
    const binWidthMHz = Number(cfg.bin_width_mhz) || 5;
    const groupCount = Number(cfg.group_count) || 2;
    const smoothWindowBins = Number(cfg.smooth_window_bins) || 1;
    const consolidated = consolidateResponses(fulfilled, { binWidthMHz, groupCount, smoothWindowBins });
    if (!consolidated.datasets.length) {
      return { main: [], normalized: [], message: 'No consolidated data to display.' };
    }
    let finalDatasets = [];
    // Optional raw overlays
    const showRaw = cfg.show_raw_samples === 'true';
    if (showRaw) {
      const rawBlue = cfg.raw_blue === 'true';
      const centers = consolidated.centers || [];
      const binCount = centers.length;
      const w = Math.max(1, Math.floor(smoothWindowBins));
      const half = Math.floor(w / 2);
      function smoothAvg(arr) {
        if (w <= 1) return arr.slice();
        const out = new Array(binCount).fill(NaN);
        for (let i = 0; i < binCount; i++) {
          let s = 0, c = 0;
          for (let j = i - half; j <= i + half; j++) {
            if (j < 0 || j >= binCount) continue;
            const v = arr[j]; if (Number.isFinite(v)) { s += v; c++; }
          }
          out[i] = c ? s / c : NaN;
        }
        return out;
      }
      fulfilled.forEach((entry, idx) => {
        const analyses = Array.isArray(entry.resp?.spectrum_analysis_data) ? entry.resp.spectrum_analysis_data : [];
        if (cfg.raw_mode === 'smoothed' && binCount > 0) {
          // Bin this modem's data onto global centers, then smooth
          const sums = new Float64Array(binCount);
          const counts = new Uint32Array(binCount);
          analyses.forEach((a) => {
            if (!Array.isArray(a.spectrum_data)) return;
            a.spectrum_data.forEach((p) => {
              if (!p || typeof p.f !== 'number' || typeof p.a !== 'number') return;
              const idxb = Math.floor((p.f - centers[0]) / binWidthMHz);
              if (idxb >= 0 && idxb < binCount) { sums[idxb] += p.a; counts[idxb]++; }
            });
          });
          const avg = new Array(binCount);
          for (let i = 0; i < binCount; i++) avg[i] = counts[i] ? (sums[i] / counts[i]) : NaN;
        const sm = smoothArray(avg, w);
          const pts = [];
          for (let i = 0; i < binCount; i++) { const v = sm[i]; if (Number.isFinite(v)) pts.push({ x: centers[i], y: v }); }
          if (pts.length) {
            finalDatasets.push(window.charts.lineDataset({
              label: entry.id,
              points: pts,
              borderColor: rawBlue ? 'rgba(0,123,255,0.12)' : hsl(idx, 0.12),
              backgroundColor: 'rgba(0,0,0,0)',
              fill: false,
              tension: 0,
              pointRadius: 0,
              hoverRadius: 0,
              hitRadius: 0,
              borderWidth: 1,
              spanGaps: true,
              datasetType: 'raw',
            }));
          }
        } else {
          // Original raw (unsmoothed)
          const pts = [];
          analyses.forEach((a) => { if (Array.isArray(a.spectrum_data)) a.spectrum_data.forEach((p) => { if (p && typeof p.f === 'number' && typeof p.a === 'number') pts.push({ x: p.f, y: p.a }); }); });
          if (pts.length) {
            finalDatasets.push(window.charts.lineDataset({
              label: entry.id,
              points: pts,
              borderColor: rawBlue ? 'rgba(0,123,255,0.12)' : hsl(idx, 0.12),
              backgroundColor: 'rgba(0,0,0,0)',
              fill: false,
              tension: 0,
              pointRadius: 0,
              hoverRadius: 0,
              hitRadius: 0,
              borderWidth: 1,
              spanGaps: true,
              datasetType: 'raw',
            }));
          }
        }
      });
    }
    // Group envelope (min/max)
    const showGroupAvg = cfg.show_group_avg === 'true';
    const showEnvelope = cfg.show_group_envelope === 'true';
    if (showEnvelope && Array.isArray(consolidated.groups)) {
      consolidated.groups.forEach((g, gi) => {
        const color = 'rgba(50,50,50,0.7)';
        const minPts = []; const maxPts = [];
        const centers = consolidated.centers || [];
        for (let i = 0; i < centers.length; i++) {
          const vmin = g.min[i]; const vmax = g.max[i];
          if (Number.isFinite(vmin)) minPts.push({ x: centers[i], y: vmin });
          if (Number.isFinite(vmax)) maxPts.push({ x: centers[i], y: vmax });
        }
        if (minPts.length) {
          finalDatasets.push(window.charts.lineDataset({
            label: `Group ${gi + 1} min`,
            points: minPts,
            borderColor: color,
            backgroundColor: 'rgba(0,0,0,0)',
            borderDash: [6, 4],
            fill: false,
            tension: 0,
            pointRadius: 0,
            borderWidth: 1,
            datasetType: 'group_min',
          }));
        }
        if (maxPts.length) {
          finalDatasets.push(window.charts.lineDataset({
            label: `Group ${gi + 1} max`,
            points: maxPts,
            borderColor: color,
            backgroundColor: 'rgba(0,0,0,0)',
            borderDash: [6, 4],
            fill: false,
            tension: 0,
            pointRadius: 0,
            borderWidth: 1,
            datasetType: 'group_max',
          }));
        }
      });
    }
    // Percentiles (light lines behind group averages)
    const showPct = cfg.show_percentiles === 'true';
    if (showPct) {
      const pctList = String(cfg.percentiles || '').split(',').map(s => parseFloat(s.trim())).filter(n => !Number.isNaN(n) && n >= 0 && n <= 1);
      const pctDs = percentileDatasets(consolidated.centers, consolidated.binned, pctList, smoothWindowBins);
      finalDatasets = finalDatasets.concat(pctDs);
    }
    // Append group averages last so they render on top
    if (showGroupAvg) {
      finalDatasets = finalDatasets.concat(consolidated.datasets);
    }
      // Build normalized datasets as well
      const normalized = buildNormalizedDatasets(consolidated, fulfilled, smoothWindowBins, binWidthMHz);
      return { main: finalDatasets, normalized };
  }

  function renderFromState() {
    if (!state.fulfilled || state.fulfilled.length === 0) return; // nothing fetched yet
    clearChart('rolloffChartContainer');
    clearChart('rolloffChart2Container');
    const built = buildDatasetsFromFulfilled(state.fulfilled);
    if (!built.main.length) {
      $("rolloffChartContainer").innerHTML = `<div class="text-danger">${built.message || 'No data'}</div>`;
    } else {
      ensureUPlot().then(() => renderCombinedChart(built.main)).catch(() => {});
    }
    if (!built.normalized || !built.normalized.length) {
      $("rolloffChart2Container").innerHTML = '<div class="text-muted">No normalized data.</div>';
    } else {
      ensureUPlot().then(() => renderNormalizedChart(built.normalized)).catch(() => {});
    }
  }

  async function populateSelectors() {
    els.cmtsSel = $("rolloffCmtsSelect");
    els.domainSel = $("rolloffDomainSelect");
    if (!els.cmtsSel || !els.domainSel) return;
    const seq = ++state.populateSeq;
    els.cmtsSel.innerHTML = '';
    els.domainSel.innerHTML = '';
    const data = await window.api.getCmtsModemTreeSummary();
    if (seq !== state.populateSeq) return; // a newer population started; discard
    const list = Array.isArray(data?.cmts) ? data.cmts : [];
    list.forEach((cmts, i) => {
      const opt = document.createElement('option');
      opt.value = cmts.hostname;
      opt.textContent = cmts.hostname;
      els.cmtsSel.appendChild(opt);
    });
    function setDomainsFor(hostname) {
      els.domainSel.innerHTML = '';
      const cmts = list.find(c => c.hostname === hostname);
      const domains = cmts && Array.isArray(cmts.domains) ? cmts.domains : [];
      domains.forEach((d) => {
        const opt = document.createElement('option');
        const name = d.name || (Object.prototype.hasOwnProperty.call(d, 'ifindex') ? `Mac-Domain ${d.ifindex}` : 'domain');
        const alias = (typeof d.alias === 'string' && d.alias.trim().length) ? d.alias.trim() : '';
        opt.value = name; // value remains the key we pass to API
        opt.textContent = alias ? `${name} - ${alias}` : name;
        els.domainSel.appendChild(opt);
      });
    }
    if (list.length) {
      // preserve existing selection if present
      const prev = els.cmtsSel.value;
      if (prev && list.some(c => c.hostname === prev)) {
        setDomainsFor(prev);
      } else {
        els.cmtsSel.value = list[0].hostname;
        setDomainsFor(list[0].hostname);
      }
    }
    // remove previous handler if any to avoid duplicates
    if (els._cmtsChange) {
      els.cmtsSel.removeEventListener('change', els._cmtsChange);
    }
    els._cmtsChange = () => setDomainsFor(els.cmtsSel.value);
    els.cmtsSel.addEventListener('change', els._cmtsChange);
  }

  async function fetchSpectraForDomain() {
    setSummary('');
    if (window.api && typeof window.api.bumpScope === 'function') window.api.bumpScope();
    const hostname = $("rolloffCmtsSelect")?.value || '';
    const domain = $("rolloffDomainSelect")?.value || '';
    if (!hostname || !domain) return;
    const setup = readSetupInputs();
    clearChart('rolloffRangerContainer');
    clearChart('rolloffChartContainer');
    clearChart('rolloffChart2Container');
    // preset container heights so skeletons match final layout
    try { $('rolloffRangerContainer').style.height = '100px'; } catch (_) {}
    try { $('rolloffChartContainer').style.height = '300px'; } catch (_) {}
    try { $('rolloffChart2Container').style.height = '300px'; } catch (_) {}
    // show loading skeletons/spinners in all three containers
    if (window.modemUi && typeof window.modemUi.showSpinner === 'function') {
      window.modemUi.showSpinner('rolloffRangerContainer');
      window.modemUi.showSpinner('rolloffChartContainer');
      window.modemUi.showSpinner('rolloffChart2Container');
    } else {
      setLoading('rolloffChartContainer', true, 'Collecting spectra…');
    }

    try {
      try { await ensureUPlot(); } catch (_) {}
      const tree = await window.api.getCmtsDomainModems(hostname, domain);
      const cmts = Array.isArray(tree?.cmts) ? tree.cmts[0] : null;
      const dom = cmts && Array.isArray(cmts.domains) ? cmts.domains[0] : null;
      const modems = dom && Array.isArray(dom.modems) ? dom.modems : [];
      if (!modems.length) {
        $("rolloffChartContainer").innerHTML = '<div class="text-muted">No modems in selected domain.</div>';
        return;
      }

      // Build a unique list of modem identifiers (case-insensitive) to avoid duplicate requests
      const idMap = new Map();
      modems.forEach((m) => {
        const id = m?.mac || m?.ip || m?.hostname;
        if (!id) return;
        const key = String(id).toLowerCase();
        if (!idMap.has(key)) idMap.set(key, id);
      });
      const ids = Array.from(idMap.values());

      // Use bulk spectrum IDs endpoint to bypass browser connection limits
      const s = {
        inactivity_timeout: Number(setup.inactivity_timeout || 60),
        first_segment_center_frequency_hz: Number(setup.first_segment_center_frequency_hz || 500000000),
        last_segment_center_frequency_hz: Number(setup.last_segment_center_frequency_hz || 1100000000),
        segment_frequency_span_hz: Number(setup.segment_frequency_span_hz || 25000000),
        num_bins_per_segment: Number(setup.num_bins_per_segment || 16),
        window_function: Number(setup.window_function || 1),
        number_of_averages: Number(setup.number_of_averages || 4),
      };
      const forceTFTP = setup.force_tftp === 'true';
      // Batch IDs into chunks to avoid single huge request payloads
      const batchSize = 50;
      const idBatches = [];
      for (let i = 0; i < ids.length; i += batchSize) {
        idBatches.push(ids.slice(i, i + batchSize));
      }
      // Run up to 60 batches in parallel; each batch has its own timeout
      const workerLimit = Math.min(60, idBatches.length);
      const batchResponses = new Array(idBatches.length);
      let nextIndex = 0;
      async function batchWorker() {
        while (true) {
          const idx = nextIndex++;
          if (idx >= idBatches.length) break;
          try {
            batchResponses[idx] = await window.api.bulkSpectrum(idBatches[idx], s, { timeoutSec: 30, forceTFTP });
          } catch (e) {
            batchResponses[idx] = null;
          }
        }
      }
      await Promise.all(Array.from({ length: workerLimit }, () => batchWorker()));
      const fulfilled = [];
      const items = batchResponses.flatMap((res) => {
        if (!res) return [];
        if (Array.isArray(res)) return res;
        if (Array.isArray(res.results)) return res.results;
        return [];
      });
      items.forEach((item) => {
        if (item && !item.error && item.modem_id && Array.isArray(item.spectrum_analysis_data)) {
          fulfilled.push({ id: item.modem_id, resp: item });
        }
      });
      // Summary: every requested modem is either captured or listed in errors with a reason.
      const reasons = {};
      batchResponses.forEach((res, idx) => {
        if (!res) { // whole batch failed (network/HTTP error)
          reasons.failed = (reasons.failed || 0) + idBatches[idx].length;
          return;
        }
        (Array.isArray(res.errors) ? res.errors : []).forEach((e) => {
          const r = e && e.reason ? e.reason : 'failed';
          reasons[r] = (reasons[r] || 0) + 1;
        });
      });
      const summary = [`${fulfilled.length} of ${ids.length} modems captured`];
      ['offline', 'unresolved', 'timeout', 'failed'].forEach((r) => {
        if (reasons[r]) summary.push(`${reasons[r]} ${r === 'timeout' ? 'timed out' : r}`);
      });
      setSummary(summary.join(' · '));
      clearChart('rolloffChartContainer');
      clearChart('rolloffChart2Container');
      if (!fulfilled.length) {
        $("rolloffChartContainer").innerHTML = '<div class="text-danger">No spectra retrieved.</div>';
        $("rolloffChart2Container").innerHTML = '<div class="text-muted">No normalized data.</div>';
        return;
      }
      // Consolidate into groups with binning && smoothing
      // Save && render
      state.fulfilled = fulfilled;
      renderFromState();
    } catch (err) {
      console.error('rolloff fetch failed', err);
      $("rolloffChartContainer").innerHTML = '<div class="text-danger">Failed to fetch data.</div>';
    }
  }

  function init() {
    const refresh = $("rolloffRefresh");
    const fetchBtn = $("rolloffFetch");
    const redrawBtn = $("rolloffRedraw");
    if (refresh) {
      if (els._refreshClick) refresh.removeEventListener('click', els._refreshClick);
      els._refreshClick = () => { if (window.api && window.api.bumpScope) window.api.bumpScope(); populateSelectors().catch(console.error); };
      refresh.addEventListener('click', els._refreshClick);
    }
    if (fetchBtn) {
      if (els._fetchClick) fetchBtn.removeEventListener('click', els._fetchClick);
      els._fetchClick = () => fetchSpectraForDomain().catch(console.error);
      fetchBtn.addEventListener('click', els._fetchClick);
    }
    if (redrawBtn) {
      if (els._redrawClick) redrawBtn.removeEventListener('click', els._redrawClick);
      els._redrawClick = async () => {
        try { await ensureUPlot(); } catch (_) {}
        // reset zoom selection to full range on redraw
        lastXSel = null;
        renderFromState();
      };
      redrawBtn.addEventListener('click', els._redrawClick);
    }
    // Populate fields from URL (if present)
    const q = parsePageQuery();
    // Assign consolidation + SNMP params
    const assignIf = (id, key) => { const el = $(id); if (el && q[key] !== undefined) { if (el.type === 'checkbox') el.checked = (q[key] === 'true'); else el.value = q[key]; } };
    assignIf('inactivity_timeout', 'inactivity_timeout');
    assignIf('first_segment_center_frequency_hz', 'first_segment_center_frequency_hz');
    assignIf('last_segment_center_frequency_hz', 'last_segment_center_frequency_hz');
    assignIf('segment_frequency_span_hz', 'segment_frequency_span_hz');
    assignIf('num_bins_per_segment', 'num_bins_per_segment');
    assignIf('window_function', 'window_function');
    assignIf('number_of_averages', 'number_of_averages');
    assignIf('force_tftp', 'force_tftp');
    assignIf('bin_width_mhz', 'bin_width_mhz');
    assignIf('group_count', 'group_count');
    assignIf('smooth_window_bins', 'smooth_window_bins');
    assignIf('norm_bins', 'norm_bins');
    assignIf('show_group_avg', 'show_group_avg');
    assignIf('show_group_envelope', 'show_group_envelope');
    assignIf('raw_blue', 'raw_blue');
    assignIf('raw_mode', 'raw_mode');
    assignIf('accessible_colors', 'accessible_colors');

    // Populate CMTS/Domain selectors && apply saved selection if present
    state.desiredCmts = q.cmts || '';
    state.desiredDomain = q.domain || '';
    populateSelectors().then(() => {
      // After population, set selected values if available
      if (state.desiredCmts && els.cmtsSel && [...els.cmtsSel.options].some(o => o.value === state.desiredCmts)) {
        els.cmtsSel.value = state.desiredCmts;
        // Trigger domain fill for selected CMTS
        const ev = new Event('change');
        els.cmtsSel.dispatchEvent(ev);
      }
      if (state.desiredDomain && els.domainSel && [...els.domainSel.options].some(o => o.value === state.desiredDomain)) {
        els.domainSel.value = state.desiredDomain;
      }
    }).catch(console.error);

    // Wire change listeners to persist settings in URL
    const selectorIds = ['rolloffCmtsSelect','rolloffDomainSelect'];
    const configIds = ['inactivity_timeout','first_segment_center_frequency_hz','last_segment_center_frequency_hz','segment_frequency_span_hz','num_bins_per_segment','window_function','number_of_averages','force_tftp','bin_width_mhz','group_count','smooth_window_bins','norm_bins','show_group_avg','show_group_envelope','show_raw_samples','raw_blue','raw_mode','show_percentiles','percentiles','accessible_colors'];
    selectorIds.forEach((id) => { const el = $(id); if (el) el.addEventListener('change', syncQueryFromInputs); });
    configIds.forEach((id) => { const el = $(id); if (!el) return; el.addEventListener('change', () => { syncQueryFromInputs(); renderFromState(); }); });
  }

  // Expose init for main.js to call after page render
  window.cmtsRolloffExplorerInit = init;
})();
