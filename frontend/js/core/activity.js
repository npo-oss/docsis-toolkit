// Keep requests and diagnostic messages, never responses. Responses can contain thousands of samples.
window.activity = (() => {
  const panel = dom.qs('#activityPanel');
  const list = dom.qs('#activityList');
  const badge = dom.qs('#unread');
  const filter = dom.qs('#activityFilter');
  const requestDebug = dom.qs('#requestDebug');
  try { requestDebug.checked = localStorage.getItem('requestDebug') === 'true'; } catch { /* storage blocked */ }
  requestDebug.onchange = () => {
    try { localStorage.setItem('requestDebug', String(requestDebug.checked)); } catch { /* session only */ }
    render();
  };
  const entries = [];
  const visible = () => entries.filter(e => !filter.value || filter.value === e.state);
  const title = e => [e.name, e.target].filter(Boolean).join(' · ');
  const timing = e => dom.stamp(e.started) + (e.end ? ' · ' + ((e.end - e.started) / 1000).toFixed(1) + ' s' : '');

  function render() {
    list.replaceChildren();
    dom.qs('#requestDebugNotice').hidden = !requestDebug.checked;
    dom.qs('#copyActivity').disabled = !visible().length;
    for (const e of visible()) {
      const item = dom.el('div', { className: 'border-top py-2 text-break' });
      const color = { Failed: 'danger', Warning: 'warning-emphasis', Success: 'success' }[e.state];
      item.append(e.end ? dom.el('strong', { text: e.state, className: 'text-' + color }) : dom.spinner('Running', e.started),
        ' · ' + title(e), dom.el('div', { text: timing(e), className: 'small text-muted' }));
      if (requestDebug.checked && e.diagnostic) {
        const button = dom.el('button', { className: 'btn btn-sm btn-outline-secondary', text: 'Copy Request as curl command',
          attrs: { type: 'button', 'aria-live': 'polite' } });
        button.onclick = () => dom.copyButton(button, api.asCurl(e.diagnostic));
        const { method, url, body } = e.diagnostic;
        item.append(dom.el('div', { className: 'small font-monospace my-1', text: method + ' ' + url }));
        if (body && body !== '{}') {
          const pre = dom.el('pre', { className: 'mb-1' });
          const details = dom.el('details', { className: 'small mb-1', children: [dom.el('summary', { text: 'Request body' }), pre] });
          details.open = !!e.bodyOpen;
          details.ontoggle = () => {
            e.bodyOpen = details.open;
            if (details.open) pre.textContent = JSON.stringify(JSON.parse(body), null, 2);
          };
          item.append(details);
        }
        item.append(button);
      }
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

  function start(name, target, allowDebug = true) {
    const entry = { name, target, started: Date.now(), state: 'Running', details: [] };
    entries.unshift(entry);
    if (entries.length > 100) {
      const oldest = entries.findLastIndex(e => e.end);
      entries.splice(oldest < 0 ? -1 : oldest, 1);
    }
    if (panel.classList.contains('show')) render();
    return (state, details = [], result) => {
      if (!entries.includes(entry)) return;
      entry.end = Date.now();
      entry.state = state;
      entry.details = [...details];
      if (allowDebug) entry.diagnostic = api.requestFor(result);
      if (result instanceof Error && result.status) entry.details.unshift(['HTTP ' + result.status, result.code, result.field].filter(Boolean).join(' · '));
      if (panel.classList.contains('show')) render();
      else if (state !== 'Success') badge.textContent = Number(badge.textContent) + 1;
    };
  }

  async function track(name, target, run) {
    const finish = start(name, target);
    try {
      const result = await run();
      finish('Success', [], result);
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
