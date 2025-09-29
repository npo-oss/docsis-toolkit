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
  // Bootstrap spinner wrapper; `small` keeps loaders unobtrusive.
  function spinner({ small = true } = {}) {
    const className = ['spinner-border', 'text-primary'];
    if (small) className.push('spinner-border-sm');
    const s = el('div', { className: className.join(' '), attrs: { role: 'status' } });
    s.appendChild(el('span', { className: 'visually-hidden', text: 'Loading...' }));
    return s;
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

  window.dom = { qs, qsa, clear, el, spinner, alert, setTableRows };
})();

// Clipboard helper (best-effort fallback)
(function () {
  function copyToClipboard(text) {
    if (!text) return Promise.resolve();
    if (navigator.clipboard && navigator.clipboard.writeText) {
      return navigator.clipboard.writeText(String(text));
    }
    return new Promise((resolve) => {
      const ta = document.createElement('textarea');
      ta.value = String(text);
      ta.style.position = 'fixed';
      ta.style.opacity = '0';
      document.body.appendChild(ta);
      ta.focus();
      ta.select();
      try { document.execCommand('copy'); } catch (e) {}
      document.body.removeChild(ta);
      resolve();
    });
  }
  window.dom = Object.assign({}, window.dom, { copyToClipboard });
})();
