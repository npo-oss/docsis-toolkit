// core/charts.js
// Shared helpers around Chart.js: dataset normalization, rendering, and range selection.
// The module attaches the helpers to window.charts so feature modules can stay slim.

(function () {
  // Register the range-selection plugin once Chart.js becomes available.
  function ensureRegistered() {
    if (!window.Chart) return; // Chart.js not loaded yet
    if (ensureRegistered._done) return;
    const plugin = {
      id: 'rangeSelectionHighlight',
      beforeDraw: (chart) => {
        const st = chart.$rangeSelectState;
        if (!st || !st.isSelecting) return;
        const { ctx, chartArea: { top, bottom } } = chart;
        const startX = Math.min(st.startX, st.endX);
        const endX = Math.max(st.startX, st.endX);
        ctx.save();
        ctx.fillStyle = 'rgba(0, 123, 255, 0.3)';
        ctx.fillRect(startX, top, endX - startX, bottom - top);
        ctx.restore();
      }
    };
    window.Chart.register(plugin);
    ensureRegistered._done = true;
  }

  // Attach simple mouse handlers for x-range selection + dblclick reset
  // Provide click+drag selection on the x-axis plus double-click reset.
  function attachRangeSelection(chart, { resetTo = null, snap = null } = {}) {
    ensureRegistered();
    const canvas = chart.canvas;
    const st = (chart.$rangeSelectState = { isSelecting: false, startX: 0, endX: 0 });
    function updateRange() {
      const xScale = chart.scales.x;
      const minFreq = xScale.getValueForPixel(st.startX);
      const maxFreq = xScale.getValueForPixel(st.endX);
      const min = Math.min(minFreq, maxFreq), max = Math.max(minFreq, maxFreq);
      Object.assign(chart.options.scales.x, snap ? snap(min, max) : { min, max }); // snap: optional (min, max) => rounded range
      chart.update();
    }
    canvas.addEventListener('mousedown', (e) => { st.isSelecting = true; st.startX = e.offsetX; st.endX = st.startX; chart.update(); });
    canvas.addEventListener('mousemove', (e) => { if (!st.isSelecting) return; st.endX = e.offsetX; chart.update(); });
    // a click without a real drag would zoom to zero width
    canvas.addEventListener('mouseup', () => { if (!st.isSelecting) return; st.isSelecting = false; if (Math.abs(st.endX - st.startX) < 5) chart.update(); else updateRange(); });
    canvas.addEventListener('dblclick', () => {
      if (resetTo && typeof resetTo.min !== 'undefined' && typeof resetTo.max !== 'undefined') {
        chart.options.scales.x.min = resetTo.min;
        chart.options.scales.x.max = resetTo.max;
      } else {
        chart.options.scales.x.min = null; chart.options.scales.x.max = null;
      }
      chart.update();
    });
  }

  // Accept a canvas element, its context, or an id string and normalize to <canvas>.
  function resolveCanvas(canvasOrId) {
    if (typeof canvasOrId === 'string') {
      return document.getElementById(canvasOrId) || null;
    }
    if (canvasOrId && canvasOrId.canvas) {
      return canvasOrId.canvas;
    }
    if (canvasOrId instanceof HTMLCanvasElement) {
      return canvasOrId;
    }
    if (canvasOrId && typeof canvasOrId.getContext === 'function' && canvasOrId.nodeName === 'CANVAS') {
      return canvasOrId;
    }
    return null;
  }

  // Utility for converting API data structures into Chart.js {x,y} pairs.
  function mapPoints(items, { x = 'x', y = 'y', map } = {}) {
    if (!Array.isArray(items)) return [];
    if (typeof map === 'function') {
      return items.map((item, index) => map(item, index)).filter(Boolean);
    }
    return items.map((item) => ({ x: item ? item[x] : undefined, y: item ? item[y] : undefined }));
  }

  // Normalise dataset options and coerce numeric values for safer chart rendering.
  function lineDataset({ label, points, borderColor = 'rgba(75, 192, 192, 1)', backgroundColor = 'rgba(75, 192, 192, 0.1)', fill = false, tension = 0.4, pointRadius = 0, borderWidth = 1, yAxisID = undefined, spanGaps = false, ...rest }) {
    const normalized = Array.isArray(points) ? points.map((point) => {
      if (!point) return null;
      // null means "no value" (backend sends it for NaN/±Inf); Number(null) would plot it as 0
      const nx = point.x == null ? NaN : Number(point.x);
      if (!Number.isFinite(nx)) return null;
      const ny = point.y == null ? NaN : Number(point.y);
      // keep the position with y null: the line breaks there (spanGaps false) instead of joining neighbours;
      // other point fields (e.g. a tap or sample number for the tooltip) are kept
      return { ...point, x: nx, y: !Number.isFinite(ny) ? null : ny };
    }).filter(Boolean) : [];
    return {
      label,
      data: normalized,
      borderColor,
      backgroundColor,
      fill,
      borderWidth,
      tension,
      pointRadius,
      yAxisID,
      spanGaps,
      // carry through any extra dataset options (e.g., datasetType, hoverRadius)
      ...rest,
    };
  }

  // Merge Chart.js options objects without losing nested plugin/scale sections.
  function mergeOptions(base, override = {}) {
    const merged = { ...base, ...override };
    merged.plugins = { ...(base.plugins || {}), ...(override.plugins || {}) };
    merged.scales = { ...(base.scales || {}), ...(override.scales || {}) };
    return merged;
  }

  // Entry point used by feature pages to render line charts with sane defaults.
  function renderLineChart(canvasOrId, datasets, { options = {}, plugins = [], rangeSelection = null } = {}) {
    const canvas = resolveCanvas(canvasOrId);
    if (!canvas || !window.Chart) return null;
    const ctx = canvas.getContext('2d');
    if (!ctx) return null;

    ensureRegistered();
    const baseOptions = {
      responsive: true,
      maintainAspectRatio: false,
      plugins: { tooltip: { intersect: false, mode: 'index' } },
      parsing: false,
    };

    const chart = new window.Chart(ctx, {
      type: 'line',
      data: { datasets: Array.isArray(datasets) ? datasets : [] },
      options: mergeOptions(baseOptions, options),
      plugins,
    });

    if (rangeSelection) {
      const rsOpts = typeof rangeSelection === 'object' ? rangeSelection : {};
      attachRangeSelection(chart, rsOpts);
    }

    return chart;
  }

  // Helper for generating vertical gradients; callers supply {offset,color} stops.
  function createVerticalGradient(ctx, stops = []) {
    if (!ctx || !ctx.canvas) return null;
    const gradient = ctx.createLinearGradient(0, 0, 0, ctx.canvas.height || 0);
    stops.forEach((stop) => {
      if (!stop) return;
      const offset = typeof stop.offset === 'number' ? stop.offset : 0;
      gradient.addColorStop(offset, stop.color || 'rgba(0,0,0,0)');
    });
    return gradient;
  }

  // Inspect datasets and return min/max for x/y so callers can set reset bounds.
  function findBounds(datasets = []) {
    const result = { x: { min: Infinity, max: -Infinity }, y: { min: Infinity, max: -Infinity } };
    let hasX = false;
    let hasY = false;
    datasets.forEach((ds) => {
      if (!ds || !Array.isArray(ds.data)) return;
      ds.data.forEach((point) => {
        if (!point) return;
        const px = point.x == null ? NaN : Number(point.x); // Number(null) would count as 0
        const py = point.y == null ? NaN : Number(point.y);
        if (Number.isFinite(px)) {
          if (px < result.x.min) result.x.min = px;
          if (px > result.x.max) result.x.max = px;
          hasX = true;
        }
        if (Number.isFinite(py)) {
          if (py < result.y.min) result.y.min = py;
          if (py > result.y.max) result.y.max = py;
          hasY = true;
        }
      });
    });
    if (!hasX) delete result.x;
    if (!hasY) delete result.y;
    return result;
  }

  // Backwards-compatible helper retained for legacy usage
  function createLineChart(ctx, datasets, opts = {}) {
    return renderLineChart(ctx.canvas ? ctx.canvas : ctx, datasets, {
      options: {
        scales: {
          x: { type: 'linear', title: { display: true, text: opts.xLabel || 'Frequency (MHz)' }, ticks: { callback: (v) => `${v} MHz` } },
          y: { title: { display: !!opts.yLabel, text: opts.yLabel || '' } },
        },
      },
    });
  }

  window.charts = {
    ensureRegistered,
    attachRangeSelection,
    createLineChart,
    mapPoints,
    lineDataset,
    renderLineChart,
    createVerticalGradient,
    findBounds,
  };
})();
