// Retain only the operation and diagnostic messages. Responses can contain thousands of samples.
window.activity = (() => {
  const panel = dom.qs('#activityPanel');
  const list = dom.qs('#activityList');
  const badge = dom.qs('#unread');
  const filter = dom.qs('#activityFilter');
  const entries = [];
  const visible = () => entries.filter(e => !filter.value || filter.value === e.state);
  const title = e => [e.name, e.target].filter(Boolean).join(' · ');
  const timing = e => dom.stamp(e.started) + (e.end ? ' · ' + ((e.end - e.started) / 1000).toFixed(1) + ' s' : '');

  function render() {
    list.replaceChildren();
    dom.qs('#copyActivity').disabled = !visible().length;
    for (const e of visible()) {
      const item = dom.el('div', { className: 'border-top py-2 text-break' });
      const color = { Failed: 'danger', Warning: 'warning-emphasis', Success: 'success' }[e.state];
      item.append(e.end ? dom.el('strong', { text: e.state, className: 'text-' + color }) : dom.spinner('Running', e.started),
        ' · ' + title(e), dom.el('div', { text: timing(e), className: 'small text-muted' }));
      if (e.details.length) {
        const details = dom.el('details', { className: 'small', children: [dom.el('summary', { text: 'Details' })] });
        details.open = !!e.open;
        details.ontoggle = () => { e.open = details.open; };
        for (const text of e.details) details.append(dom.el('div', { text }));
        item.append(details);
      }
      list.append(item);
    }
    if (!list.childElementCount) list.textContent = 'No matching operations.';
  }

  function start(name, target) {
    const entry = { name, target, started: Date.now(), state: 'Running', details: [] };
    entries.unshift(entry);
    if (entries.length > 100) {
      const oldest = entries.findLastIndex(e => e.end);
      entries.splice(oldest < 0 ? -1 : oldest, 1);
    }
    if (panel.classList.contains('show')) render();
    return (state, details = [], error) => {
      if (!entries.includes(entry)) return;
      entry.end = Date.now();
      entry.state = state;
      entry.details = [...details];
      if (error?.status) entry.details.unshift(['HTTP ' + error.status, error.code, error.field].filter(Boolean).join(' · '));
      if (panel.classList.contains('show')) render();
      else if (state !== 'Success') badge.textContent = Number(badge.textContent) + 1;
    };
  }

  async function track(name, target, run) {
    const finish = start(name, target);
    try {
      const result = await run();
      finish('Success');
      return result;
    } catch (err) {
      finish(api.isAbort(err) ? 'Warning' : 'Failed', [err.message], err);
      throw err;
    }
  }

  panel.addEventListener('shown.bs.offcanvas', () => { badge.textContent = ''; render(); });
  filter.onchange = render;
  dom.qs('#clearActivity').onclick = () => {
    for (let i = entries.length - 1; i >= 0; i--) if (entries[i].end) entries.splice(i, 1);
    render();
  };
  dom.qs('#copyActivity').onclick = event => dom.copyButton(event.currentTarget,
    visible().map(e => [e.state, title(e), timing(e), ...e.details].join(' · ')).join('\n'));
  return { start, track };
})();
