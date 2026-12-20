// CM (docsDevEventTable, RFC 4639) and Broadcom (bfcEventLogTable) event logs.
// Search, filter and sort work on the loaded rows; only a tab's first selection or a refresh reads the modem.

(function () {
    const SEVERITIES = ['emergency', 'alert', 'critical', 'error', 'warning', 'notice', 'information', 'debug'];
    const BADGES = ['text-bg-danger', 'text-bg-danger', 'text-bg-danger', 'text-bg-danger',
        'text-bg-warning', 'text-bg-info', 'text-bg-secondary', 'text-bg-light border'];
    const BFC_SYSTEM_EVENTS = '1.3.6.1.4.1.4413.2.2.2.1.9.1.3.1.1.';
    const BFC_TYPES = { 1: 'System', 2: 'System reset', 3: 'Transient', 4: 'SNMP SET' };

    // A DateAndTime as text, e.g. 2026-12-15T09:05:07.3+01:00; without an offset it is modem local time.
    const TIME = /^(\d{4})-(\d\d)-(\d\d)T(\d\d):(\d\d):(\d\d)\.(\d)(?:([+-])(\d\d):(\d\d))?$/;
    function timeKey(t) {
        const m = t?.text && TIME.exec(t.text);
        if (!m) return null;
        const [, y, mo, d, h, mi, s, ds, sign, oh, om] = m.map(Number);
        const day = new Date(Date.UTC(y, mo - 1, d));
        if (day.getUTCMonth() !== mo - 1 || day.getUTCDate() !== d || h > 23 || mi > 59) return null; // sort invalid dates last, not as a rolled-over date
        const offset = m[8] ? (m[8] === '-' ? -1 : 1) * (oh * 60 + om) : 0; // local times sort among themselves as if UTC
        return Date.UTC(y, mo - 1, d, h, mi, s, ds * 100) - offset * 60000;
    }
    function timeText(t) {
        if (!t?.text) return '';
        const m = TIME.exec(t.text);
        if (!m) return t.text;
        return t.text.slice(0, 21).replace('T', ' ') + (m[8] ? ' ' + t.text.slice(21) : ' local');
    }
    function timeCell(td, t) {
        td.className = 'text-nowrap';
        td.textContent = timeText(t) || '—';
        if (t?.issue) {
            td.classList.add('text-secondary');
            td.title = t.issue;
            td.append(dom.el('span', { className: 'visually-hidden', text: ' (' + t.issue + ')' }));
        }
    }
    function bcmType(oid) {
        return oid.startsWith(BFC_SYSTEM_EVENTS) ? BFC_TYPES[oid.slice(BFC_SYSTEM_EVENTS.length)] : undefined;
    }

    // Columns: sort key (null sorts last), searchable text and cell content.
    const LOGS = {
        cmlog: {
            sort: 0,
            tiebreak: ev => ev.index,
            columns: [
                // docsDevEvIndex grows with each new entry (RFC 4639): the most reliable order of the log.
                { label: 'Index', key: ev => ev.index, text: ev => String(ev.index) },
                { label: 'Last occurrence', key: ev => timeKey(ev.last_time), text: ev => timeText(ev.last_time), cell: (td, ev) => timeCell(td, ev.last_time) },
                { label: 'First occurrence', key: ev => timeKey(ev.first_time), text: ev => timeText(ev.first_time), cell: (td, ev) => timeCell(td, ev.first_time) },
                { label: 'Count', key: ev => ev.count, text: ev => String(ev.count ?? '') },
                { label: 'Severity', key: ev => ev.level, text: ev => SEVERITIES[ev.level - 1] ?? '', newestFirst: false,
                    cell: (td, ev) => td.append(ev.level ? dom.el('span', { className: 'badge ' + BADGES[ev.level - 1], text: SEVERITIES[ev.level - 1] }) : '—') },
                { label: 'Event ID', key: ev => ev.event_id, text: ev => String(ev.event_id ?? '') },
                { label: 'Text', key: ev => ev.text?.toLowerCase(), text: ev => ev.text ?? '', newestFirst: false },
            ],
        },
        bcmlog: {
            sort: 0,
            tiebreak: ev => ev.occurrence,
            columns: [
                { label: 'Time', key: ev => timeKey(ev.time), text: ev => timeText(ev.time), cell: (td, ev) => timeCell(td, ev.time) },
                { label: 'Event type', key: ev => (bcmType(ev.event_type) ?? ev.event_type).toLowerCase(),
                    text: ev => (bcmType(ev.event_type) ?? '') + ' ' + ev.event_type, newestFirst: false,
                    cell: (td, ev) => {
                        const label = bcmType(ev.event_type);
                        if (!label) return td.append(ev.event_type);
                        td.append(dom.el('span', { text: label, attrs: { tabindex: 0, title: ev.event_type, 'data-bs-toggle': 'tooltip' } }));
                    } },
                // bfcEventIndex orders entries within one event type only.
                { label: '#', key: ev => ev.occurrence, text: ev => String(ev.occurrence) },
                { label: 'Text', key: ev => ev.text?.toLowerCase(), text: ev => ev.text ?? '', newestFirst: false },
            ],
        },
    };
    let views = {};
    const data = {};

    function pane(key) { return document.getElementById('eventLogPane-' + key); }

    function draw(key) {
        const root = pane(key);
        const log = data[key];
        if (!root || !log) return;
        const { columns, tiebreak } = LOGS[key];
        const view = views[key];
        const table = root.querySelector('[data-log-table]');
        const message = root.querySelector('[data-log-message]');
        const query = root.querySelector('[data-log-search]').value.trim().toLowerCase();
        const severity = Number(root.querySelector('[data-log-severity]')?.value || 0);

        const rows = log.events
            .filter(ev => !severity || (ev.level && ev.level <= severity))
            .filter(ev => !query || columns.some(c => c.text(ev).toLowerCase().includes(query)))
            .sort((a, b) => tiebreak(b) - tiebreak(a));
        const column = columns[view.sort];
        const order = (a, b) => (a < b ? -1 : a > b ? 1 : 0);
        rows.sort((a, b) => {
            const x = column.key(a), y = column.key(b);
            if (x == null || y == null) return (x == null) - (y == null);
            return view.desc ? order(y, x) : order(x, y);
        });

        root.querySelector('[data-log-count]').textContent = log.events.length
            ? rows.length + ' of ' + log.events.length + ' entries' : '';
        message.textContent = !log.events.length ? (log.unavailable || 'The log is empty')
            : !rows.length ? 'No entries match the search or filter' : '';
        modemUi.releaseTooltips(table);
        table.replaceChildren();
        table.hidden = !rows.length;
        if (!rows.length) return;

        const head = table.createTHead().insertRow();
        columns.forEach((c, i) => {
            const th = dom.el('th', { attrs: { scope: 'col', 'aria-sort': i === view.sort ? (view.desc ? 'descending' : 'ascending') : 'none' } });
            const button = dom.el('button', { className: 'btn btn-link btn-sm p-0 text-reset fw-bold text-decoration-none text-nowrap',
                text: c.label + (i === view.sort ? (view.desc ? ' ▼' : ' ▲') : ''), attrs: { type: 'button' } });
            button.onclick = () => {
                // Times and numbers start newest or largest first, text alphabetically.
                views[key] = i === view.sort ? { sort: i, desc: !view.desc } : { sort: i, desc: c.newestFirst !== false };
                draw(key);
                pane(key).querySelectorAll('thead button')[i].focus();
            };
            th.append(button);
            head.append(th);
        });
        const body = table.createTBody();
        for (const ev of rows) {
            const tr = body.insertRow();
            for (const c of columns) {
                const td = tr.insertCell();
                if (c.cell) c.cell(td, ev);
                else td.textContent = c.text(ev) || '—';
            }
        }
        if (window.bootstrap?.Tooltip) table.querySelectorAll('[data-bs-toggle="tooltip"]').forEach(e => new bootstrap.Tooltip(e));
    }

    // Wires the tabs for the selected modem; show(key) reads a log unless it is loaded or loading.
    window.initEventLog = (state, show) => {
        views = Object.fromEntries(Object.entries(LOGS).map(([k, l]) => [k, { sort: l.sort, desc: true }]));
        for (const key of Object.keys(LOGS)) {
            delete data[key];
            const root = pane(key);
            root.querySelector('[data-log-search]').oninput = () => draw(key);
            const severity = root.querySelector('[data-log-severity]');
            if (severity) severity.onchange = () => draw(key);
        }
        const tab = key => document.getElementById('eventLogTab-' + key);
        if (state.logTab !== 'cmlog' && window.bootstrap?.Tab) bootstrap.Tab.getOrCreateInstance(tab(state.logTab)).show();
        for (const key of Object.keys(LOGS)) {
            tab(key).addEventListener('shown.bs.tab', () => {
                state.logTab = key;
                show(key);
            });
        }
    };

    window.eventLogTimeKey = timeKey; // for tests

    window.renderEventLog = (key, log) => {
        data[key] = log;
        draw(key);
    };
})();
