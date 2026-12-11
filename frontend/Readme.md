# Frontend

This folder contains the web-based frontend code for the DOCSIS Toolkit.

## Structure
- `index.html`: The main entry point for the web UI.
- `css/`: Stylesheets for the UI.
- `js/`: JavaScript files, including handlers for interacting with the backend API.

## Building and Running
Serve `frontend/` through the toolkit backend. The backend renders `index.html` as a Go template and provides the hashed URLs for its assets.

## Conventions (Bootstrap 5)
- Stack: Bootstrap 5.3 (CSS + `bootstrap.bundle.min.js`), Bootstrap Icons, vanilla JS (no jQuery).
- Use Bootstrap utilities for layout (`d-flex`, `gap-*`, `row`/`col-*`); avoid legacy BS4 classes.
- Use `data-bs-*` attributes for components (tabs, dropdowns, offcanvas).
- Prefer Bootstrap Icons (`<i class="bi bi-*"></i>`) for glyphs.
- Show loading states via shared helpers in `js/core/modem.js`:
  - `modemUi.loadStatus(...)` renders table skeletons while fetching.
  - `modemUi.showSpinner(container)` shows a placeholder skeleton for `.chart-container`.
- Build page markup with `js/main.js` page config; feature logic sits in `js/*.js` files per page.
- Charts: uPlot is used for interactive plots (e.g., Rolloff Explorer) with a touch‑friendly range selector.
- The ATDMA pre-EQ page lazy-loads ECharts from a pinned jsDelivr URL with Subresource Integrity (`js/modemAtdmaPreEq.js`). Update the version and hash together.

### Updating vendor assets
- Replace `frontend/css/bootstrap.min.css` and `frontend/js/bootstrap.bundle.min.js` with new versions as needed.
- Bootstrap Icons are local (`frontend/css/bootstrap-icons.min.css` + `frontend/fonts/*`). Ensure font URLs in the CSS point to `../fonts/...`.
