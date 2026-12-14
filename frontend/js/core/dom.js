// core/dom.js
// Small DOM utilities used throughout the frontend (query helpers, spinner, table builder).

(function () {
  // Short-hand query helpers used by various feature scripts.
  function qs(sel, root = document) { return root.querySelector(sel); }
  function qsa(sel, root = document) { return Array.from(root.querySelectorAll(sel)); }

  // Remove every child from a node (used before repopulating containers).
  function clear(node) { while (node && node.firstChild) node.removeChild(node.firstChild); }

  // Create an element with optional properties in one call.
  function el(tag, opts = {}) {
    const node = document.createElement(tag);
    if (opts.className) node.className = opts.className;
    if (opts.attrs) for (const [k,v] of Object.entries(opts.attrs)) node.setAttribute(k, v);
    if (opts.text) node.textContent = opts.text;
    if (opts.html) node.innerHTML = opts.html; // use sparingly
    if (opts.children) opts.children.forEach(c => node.appendChild(c));
    return node;
  }
  const clock = time => new Date(time).toLocaleTimeString('en-GB', { hour12: false });
  const stamp = time => new Date(time).toLocaleString('en-GB', { hour12: false, timeZoneName: 'short' });
  function spinner(label, started = Date.now()) {
    const node = el('span', { className: 'd-inline-flex align-items-center gap-2', attrs: { role: 'status' } });
    node.append(el('span', { className: 'spinner-border spinner-border-sm text-primary', attrs: { 'aria-hidden': true } }),
      label, el('span', { attrs: { 'data-elapsed': started } }));
    return node;
  }
  setInterval(() => {
    for (const el of document.querySelectorAll('[data-elapsed]')) {
      const seconds = Math.floor((Date.now() - Number(el.dataset.elapsed)) / 1000);
      if (seconds >= 5) el.textContent = seconds + ' s';
    }
  }, 1000);
  async function copyButton(button, text) {
    const label = button.textContent;
    button.disabled = true;
    try {
      await dom.copyToClipboard(text);
      button.textContent = 'Copied';
    } catch {
      button.textContent = 'Copy failed';
    }
    setTimeout(() => { button.textContent = label; button.disabled = false; }, 1600);
  }
  function alert(kind, text, opts = {}) {
    const { dismissible = false } = opts;
    if (!dismissible) {
      return el('div', { className: `alert alert-${kind}`, text });
    }
    const wrapper = el('div', { className: `alert alert-${kind} alert-dismissible fade show`, attrs: { role: 'alert' } });
    wrapper.appendChild(el('span', { text }));
    const closeBtn = el('button', { className: 'btn-close', attrs: { type: 'button', 'data-bs-dismiss': 'alert', 'aria-label': 'Close' } });
    wrapper.appendChild(closeBtn);
    return wrapper;
  }
  // Populate a <table> with key/value rows; values are stringified via textContent.
  function setTableRows(tableEl, rows) {
    if (!tableEl) return;
    const tbody = tableEl.tBodies[0] || tableEl.appendChild(document.createElement('tbody'));
    tbody.innerHTML = '';
    rows.forEach(([k, v]) => {
      const tr = document.createElement('tr');
      const th = document.createElement('th'); th.textContent = k;
      const td = document.createElement('td'); td.textContent = v == null ? '' : String(v);
      tr.appendChild(th); tr.appendChild(td); tbody.appendChild(tr);
    });
  }

  window.dom = { qs, qsa, clear, el, spinner, clock, stamp, copyButton, alert, setTableRows };
})();

// Clipboard helper (best-effort fallback)
(function () {
  function copyToClipboard(text) {
    if (!text) return Promise.resolve();
    if (navigator.clipboard && navigator.clipboard.writeText) {
      return navigator.clipboard.writeText(String(text));
    }
    return new Promise((resolve, reject) => {
      const ta = document.createElement('textarea');
      ta.value = String(text);
      ta.style.position = 'fixed';
      ta.style.opacity = '0';
      document.body.appendChild(ta);
      ta.focus();
      ta.select();
      try { if (!document.execCommand('copy')) reject(new Error('Copy denied')); } finally { ta.remove(); }
      resolve();
    });
  }
  window.dom = Object.assign({}, window.dom, { copyToClipboard });
})();
