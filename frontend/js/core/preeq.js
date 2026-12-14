(function () {
  // Pre-EQ level reference bandwidth. The backend sends levels in dBmV per 1.6 MHz; pages show them
  // per 6.4 MHz (default) or 1.6 MHz. The offset is 10·log10(ref / 1.6 MHz); the choice persists.
  const LEVEL_REF_KEY = 'preEqLevelRefMHz';
  let levelRef = 6.4;
  try { if (localStorage.getItem(LEVEL_REF_KEY) === '1.6') levelRef = 1.6; } catch (e) { /* storage blocked: keep default */ }
  const levelOffsetDb = () => 10 * Math.log10(levelRef / 1.6);
  const levelUnit = () => `dBmV/${levelRef} MHz`;
  // Sync a <select> (values "6.4"/"1.6") with the stored choice and redraw on change.
  function bindLevelRefSelect(id, redraw) {
    const sel = document.getElementById(id);
    if (!sel) return;
    sel.value = String(levelRef);
    sel.onchange = () => {
      levelRef = sel.value === '1.6' ? 1.6 : 6.4;
      try { localStorage.setItem(LEVEL_REF_KEY, String(levelRef)); } catch (e) { /* not persisted */ }
      redraw();
    };
  }

  // Cable velocity factor for echo distances. The backend sends each echo's delay; every page turns it
  // into a one-way distance with the same factor: delay × c × VF / 2. Default 0.82; the choice persists.
  const VF_KEY = 'preEqVelocityFactor';
  const VF_DEFAULT = 0.82;
  let velocity = VF_DEFAULT;
  try { const v = Number(localStorage.getItem(VF_KEY)); if (v > 0 && v <= 1) velocity = v; } catch (e) { /* storage blocked: keep default */ }
  const echoDistanceM = (delayNs) => (delayNs == null ? NaN : (Number(delayNs) * 1e-9 * 299792458 * velocity) / 2);
  // Sync a <select> of factors with the stored choice and redraw on change.
  function bindVelocitySelect(id, redraw) {
    const sel = document.getElementById(id);
    if (!sel) return;
    if (![...sel.options].some((o) => Number(o.value) === velocity)) velocity = VF_DEFAULT; // stored value no longer offered
    sel.value = [...sel.options].find((o) => Number(o.value) === velocity).value;
    sel.onchange = () => {
      if (document.getElementById(id) !== sel) return; // a select of a page that was left changes nothing
      velocity = Number(sel.value);
      try { localStorage.setItem(VF_KEY, String(velocity)); } catch (e) { /* not persisted */ }
      redraw();
    };
  }

  const CHANNEL_COLORS = ['#1f4e9c', '#c62828', '#2e7d32', '#6a1b9a', '#795548', '#ad1457', '#00838f', '#455a64', '#b35900', '#827717'];

  const D4_ROWS = [
    ['Amplitude', [['amp_mean_db', 'dB'], ['amp_slope_db_per_mhz', 'dB/MHz'], ['amp_ripple_pp_db', 'dB'], ['amp_ripple_rms_db', 'dB']]],
    ['Group delay', [['gd_mean_ns', 'ns'], ['gd_slope_ns_per_mhz', 'ns/MHz'], ['gd_ripple_pp_ns', 'ns'], ['gd_ripple_rms_ns', 'ns']]],
  ];
  const D4_HEADS = ['Mean', 'Slope', 'Ripple p-p', 'Ripple RMS'];
  function fixed(n, digits) {
    const s = n.toFixed(digits);
    return /^-0(\.0+)?$/.test(s) ? s.slice(1) : s;
  }

  function fmt(v) {
    const n = v == null ? NaN : Number(v);
    return Number.isFinite(n) ? fixed(n, 3) : 'n/a';
  }

  // Two decimals for the summary; a measured 0 shows, unknown is '—'.
  function fmt2(v) {
    const n = v == null ? NaN : Number(v);
    return Number.isFinite(n) ? fixed(n, 2) : '—';
  }

  function oursD4(a) {
    const am = a.amplitude, g = a.group_delay;
    return { amp_mean_db: am.mean_db, amp_slope_db_per_mhz: am.slope_db_per_mhz, amp_ripple_pp_db: am.ripple_pp_db, amp_ripple_rms_db: am.ripple_rms_db,
      gd_mean_ns: g.mean_ns, gd_slope_ns_per_mhz: g.slope_ns_per_mhz, gd_ripple_pp_ns: g.ripple_pp_ns, gd_ripple_rms_ns: g.ripple_rms_ns };
  }

  function d4Block(ch, el) {
    const table = el('table', 'table table-bordered table-sm mb-1 w-auto small');
    const head = table.createTHead().insertRow();
    ['', ...D4_HEADS].forEach((title) => head.appendChild(el('th', '', title)));
    const body = table.createTBody();
    const ours = oursD4(ch.analysis);
    const cm = ch.cm_reported;
    for (const [name, columns] of D4_ROWS) {
      function addRow(label, data) {
        const tr = body.insertRow();
        tr.appendChild(el('th', 'fw-normal', label));
        for (const [key, unit] of columns) tr.insertCell().textContent = fmt(data[key]) + ' ' + unit;
      }
      addRow(name, ours);
      if (cm?.meas_status === 'sampleReady') addRow(name + ' (modem)', cm);
    }
    return table;
  }

  const finite = (v) => Number.isFinite(v) ? v : null;
  function ripplePairs(xs, ys) {
    if (!Array.isArray(xs) || !Array.isArray(ys) || !xs.length || xs.length !== ys.length) return null;
    return xs.map((x, i) => [finite(x), finite(ys[i])]);
  }

  // Columns of the upstream summary table, with the help shown on each header.
  const SUMMARY_COLUMNS = [
    { key: 'name', label: 'Channel', help: 'CMTS-style name: us0… (ATDMA) and oa0… (OFDMA), each type numbered by frequency.' },
    { key: 'channelId', label: 'ID', help: 'Upstream channel ID assigned by the CMTS (1–255).' },
    { key: 'centerMhz', label: 'Centre (MHz)', help: 'ATDMA: channel centre frequency. OFDMA: middle of the encompassed spectrum.' },
    { key: 'widthMhz', label: 'Width (MHz)', help: 'ATDMA: channel width. OFDMA: subcarrier count × spacing, exclusions included.' },
    { key: 'tx', label: 'Tx', help: 'Transmit power reported by the modem, on the reference bandwidth chosen with the level reference selector. ATDMA levels assume equal average power weighting across FFT bins.' },
    { key: 'ampSlope', label: 'Amp slope (dB/MHz)', help: 'Linear trend of the pre-EQ amplitude across the channel (CM-OSSI D.4.3). Close to 0 is ideal; a large slope means tilt.' },
    { key: 'ampRipplePP', label: 'Amp ripple p-p (dB)', help: 'Peak-to-peak of the detrended pre-EQ amplitude across the channel (CM-OSSI D.4.3). Smaller is flatter.' },
    { key: 'gdRipplePP', label: 'GD ripple p-p (ns)', help: 'Peak-to-peak of the detrended group delay (CM-OSSI D.4.4). Large values can indicate echoes or filtering near a band edge.' },
    { key: 'mtr', label: 'MTR (dB)', help: 'Main tap ratio: main tap energy over the energy of all other taps (PNMP §6.3.7). Higher means less energy outside the main tap. On wide OFDMA channels a low or negative MTR can result from energy spread across several samples near the main peak; inspect the impulse response before reading it as reflections.' },
    { key: 'nmter', label: 'NMTER (dB)', help: 'Non-main-tap to total energy (PNMP §6.3.8). More negative means less energy outside the main tap.' },
    { key: 'mrl', label: 'MRL (dBc)', help: 'Micro-reflection level. ATDMA: from the tap response. OFDMA: unavailable.' },
    { key: 'state', label: 'Pre-EQ', help: 'ATDMA: pre-EQ enabled on the upstream (only enabled channels are analysed). OFDMA: result of the last pre-EQ adjustment reported by the modem (applied, clipped, rejected).' },
    { key: 'd4', label: 'Modem D.4', help: 'OFDMA: expand the row for modem values when the measurement is ready.' },
  ];

  function summaryRows(atdma, ofdma) {
    const rows = [];
    const offset = levelOffsetDb();
    function add(type, channels, prefix) {
      // Rank all channels before filtering for each chart. Unknown frequencies sort last.
      const frequency = ch => ch.analysis.start_mhz ?? ch.analysis.center_mhz ?? Infinity;
      const ordered = [...channels].sort((a, b) => frequency(a) - frequency(b));
      ordered.forEach((ch, rank) => {
        const a = ch.analysis;
        const name = prefix + rank;
        const index = rank % CHANNEL_COLORS.length;
        const color = CHANNEL_COLORS.at(type === 'ATDMA' ? index : -1 - index);
        const id = a.channel_id || null;
        const tx = a.tx_dbmv_per_1p6mhz;
        const sortMhz = a.start_mhz ?? a.center_mhz;
        const status = type === 'ATDMA' ? 'Enabled' : ch.cm_reported?.coadj_status;
        const warnings = [];
        if (a.impulse?.mag_db[a.impulse.main_index] < 0) warnings.push('The strongest sample is outside the nominal main tap. Check alignment before interpreting echoes.');
        if (ch.phase_raw_rad?.includes(null)) warnings.push('Excluded tones can lower MTR and create echo peaks even on a flat channel.');
        if (type === 'OFDMA' && !ch.error && !a.impulse.mag_db.length) warnings.push('No reliable delay or main phase reference. Aligned impulse unavailable.');
        if (status === 'clipped') warnings.push('The modem applied only part of the last adjustment.');
        if (status === 'rejected') warnings.push('The modem did not apply the last adjustment.');
        rows.push({
          warning: warnings.join(' '),
          label: id ? name + ' · ID ' + id : name,
          style: { borderColor: color, backgroundColor: color },
          type, name, ch, channelId: id, error: ch.error, sortMhz,
          key: [type, id, sortMhz, name].join('-'),
          centerMhz: a.center_mhz, widthMhz: a.width_mhz, tx: tx == null ? null : tx + offset,
          state: status || '—', mrl: ch.tap_metrics?.microreflection_level_dbc,
        });
      });
    }
    const us = atdma?.atdma_pre_eq_data || [];
    const oa = ofdma?.ofdma_pre_eq_data || [];
    add('ATDMA', us, 'us');
    add('OFDMA', oa, 'oa');
    return rows.sort((a, b) => (a.sortMhz ?? Infinity) - (b.sortMhz ?? Infinity));
  }

  function impulseSeries(ch, type) {
    const a = ch && !ch.error && ch.analysis;
    const im = a && a.impulse;
    if (!im || !Array.isArray(im.mag_db)) return null;
    const n = im.mag_db.length;
    const dt = finite(im.dt_ns);
    const main = im.main_index;
    if (!(dt > 0) || !Number.isInteger(main) || main < 0 || main >= n) return null;
    const ys = im.mag_db.map(finite);
    if (!ys.some((y) => y != null)) return null;
    const ofdma = type === 'OFDMA';
    const points = ys.map((y, i) => {
      if (!ofdma) return { x: (i - main) * dt, y, tap: i + 1 };
      const k = (((i - main) % n) + n) % n;
      return { x: (k <= n / 2 ? k : k - n) * dt, y, sample: i };
    });
    if (ofdma) points.sort((p, q) => p.x - q.x);
    return { points, dt, main, mainTap: main + 1 };
  }

  // OFDMA cyclic prefix in ns: cp_samples counts samples at 102.4 MS/s. Null when missing or not positive.
  const cpNs = (v) => (typeof v === 'number' && Number.isFinite(v) && v > 0 ? (v * 1e9) / 102.4e6 : null);

  // Axis minimum for an impulse: 5 dB steps strictly below the lowest finite value (a bar at the minimum stays
  // visible), at least −5 dB (a main-only impulse).
  function impulseAxisMin(points) {
    let min = 0;
    points.forEach((p) => { if (p && p.y != null && Number.isFinite(p.y)) min = Math.min(min, p.y); });
    return Math.min(-5, 5 * Math.floor((min - 1e-9) / 5));
  }

  const ECHO_FLOOR_DB = -45; // default of the echo floor select
  const ECHO_FLOORS = [-30, -35, -40, -45, -50, -55, -60];
  const ECHO_TOP = 5;
  const ECHO_MIN_SAMPLES = 3;
  const ECHO_GROUP_DIP_DB = 3; // dip between neighbouring OFDMA peaks that separates two groups (dB)

  function echoRows(ch, type, floorDb = ECHO_FLOOR_DB, group = false) {
    const ofdma = type === 'OFDMA';
    let pass = ch.analysis.echoes.filter(e => Number.isFinite(e.level_db) && e.level_db >= floorDb
      && e.delay_ns > 0 && (!ofdma || e.position >= ECHO_MIN_SAMPLES))
      .map(e => ({ delayNs: e.delay_ns, levelDb: e.level_db, position: e.position,
        index: e.index, tap: ofdma ? null : e.index + 1 }));
    if (ofdma && group) pass = echoGroups(pass, ch.analysis.impulse.mag_db);
    pass.sort((a, b) => b.levelDb - a.levelDb || a.delayNs - b.delayNs);
    const rows = pass.slice(0, ECHO_TOP).sort((a, b) => a.delayNs - b.delayNs);
    return { rows, hidden: pass.length - rows.length };
  }

  // Merges neighbouring OFDMA peaks (by delay) unless the impulse between their samples falls at least
  // ECHO_GROUP_DIP_DB below the weaker of the two. A null sample (zero magnitude) or an unusable index is a boundary;
  // adjacent samples merge. A group keeps its strongest peak (earliest on a tie) and adds the span and the count.

  // The backend emits positive-delay candidates in sample order.
  function echoGroups(peaks, mag) {
    const groups = [];
    let last;
    for (const p of peaks) {
      const dip = last && Math.min(last.levelDb, p.levelDb) - ECHO_GROUP_DIP_DB;
      if (!last || mag.slice(last.index + 1, p.index).some(v => v == null || v <= dip)) {
        groups.push({ ...p, fromNs: p.delayNs, toNs: p.delayNs, peaks: 1 });
      } else {
        const group = groups.at(-1);
        if (p.levelDb > group.levelDb) Object.assign(group, p);
        group.toNs = p.delayNs;
        group.peaks++;
      }
      last = p;
    }
    return groups;
  }

  function iqSeries(ch) {
    if (!ch || ch.error || !Array.isArray(ch.fd_i) || !Array.isArray(ch.fd_q) || ch.fd_i.length !== ch.fd_q.length) return null;
    const n = ch.fd_i.length;
    const raw = Array.isArray(ch.phase_raw_rad) && ch.phase_raw_rad.length === n ? ch.phase_raw_rad : null;
    // frequencies only when aligned and complete: a missing one would join its neighbours across the gap
    const fa = ch.analysis && ch.analysis.freq_mhz;
    const f = Array.isArray(fa) && fa.length === n && fa.every((v) => finite(v) != null) ? fa : null;
    const i = [], q = [], points = [];
    ch.fd_i.forEach((v, k) => {
      const x = finite(v), y = finite(ch.fd_q[k]);
      const ok = x != null && y != null && !(x === 0 && y === 0) && !(raw && raw[k] == null);
      i.push(ok ? x : null);
      q.push(ok ? y : null);
      if (ok) points.push({ x, y, index: k, mhz: f ? finite(f[k]) : null });
    });
    return points.length ? { points, i, q, freq: f } : null;
  }

  // I/Q axis limit: the unit circle and every point inside, 0.1 steps, at least 1.2.
  function iqAxisLimit(points) {
    let m = 0;
    points.forEach((p) => { m = Math.max(m, Math.abs(p.x), Math.abs(p.y)); });
    return Math.max(1.2, Math.ceil(Math.round(m * 1e9) / 1e8) / 10);
  }

  // Yellow between ±1 and ±2 dB, red beyond ±2 dB.
  const icfrBands = {
    id: 'icfrBands',
    beforeDraw: (chart) => {
      const yScale = chart.scales.y;
      const ctx = chart.ctx;
      const area = chart.chartArea;
      if (!yScale || !area) return;
      ctx.save();
      const red = 'rgba(255, 0, 0, 0.15)';
      const yellow = 'rgba(255, 255, 0, 0.15)';
      const y2 = yScale.getPixelForValue(2), y1 = yScale.getPixelForValue(1);
      const ym1 = yScale.getPixelForValue(-1), ym2 = yScale.getPixelForValue(-2);
      const w = area.right - area.left;
      ctx.fillStyle = red;
      ctx.fillRect(area.left, area.top, w, y2 - area.top);
      ctx.fillRect(area.left, ym2, w, area.bottom - ym2);
      ctx.fillStyle = yellow;
      ctx.fillRect(area.left, y2, w, y1 - y2);
      ctx.fillRect(area.left, ym1, w, ym2 - ym1);
      ctx.lineWidth = 1.2;
      [[yellow, y1], [yellow, ym1], [red, y2], [red, ym2]].forEach(([c, y]) => {
        ctx.strokeStyle = c;
        ctx.beginPath(); ctx.moveTo(area.left, y); ctx.lineTo(area.right, y); ctx.stroke();
      });
      ctx.restore();
    },
  };

  function renderIcfrChart(canvasOrId, datasets) {
    let span = 3; // at least ±3 dB so small ripple is not magnified
    (datasets || []).forEach((ds) => (ds.data || []).forEach((p) => { if (p && p.y != null && Number.isFinite(p.y)) span = Math.max(span, Math.abs(p.y)); }));
    const lim = Math.ceil(span);
    return window.charts.renderLineChart(canvasOrId, datasets, {
      options: {
        interaction: { mode: 'nearest', intersect: false, axis: 'x' },
        plugins: {
          title: { display: true, text: 'Pre-EQ frequency response (relative dB)', font: { size: 16 } },
          tooltip: {
            mode: 'nearest', intersect: false, axis: 'x',
            callbacks: {
              title: (items) => (items.length ? `${Number(items[0].raw.x).toFixed(2)} MHz` : ''),
              label: (tt) => `${tt.dataset.label}: ${tt.raw.y == null ? '—' : Number(tt.raw.y).toFixed(2)} dB`,
            },
          },
        },
        scales: {
          x: { title: { display: true, text: 'Frequency (MHz)' }, type: 'linear', ticks: { callback: (v) => `${v} MHz` } },
          y: { title: { display: true, text: 'Relative to channel mean (dB)' }, min: -lim, max: lim, ticks: { stepSize: 1 } },
        },
      },
      plugins: [icfrBands],
      rangeSelection: true,
    });
  }

  window.preeq = {
    echoDistanceM, bindVelocitySelect, levelOffsetDb, levelUnit, bindLevelRefSelect, renderIcfrChart,
    SUMMARY_COLUMNS, ECHO_FLOOR_DB, ECHO_FLOORS, ECHO_TOP, ECHO_MIN_SAMPLES, ECHO_GROUP_DIP_DB,
    ripplePairs, impulseSeries, cpNs, impulseAxisMin, echoRows, iqSeries, iqAxisLimit,
    fmt2, d4Block, summaryRows,
  };
})();
