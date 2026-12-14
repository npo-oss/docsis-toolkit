import { test } from 'node:test';
import assert from 'node:assert/strict';

globalThis.window = globalThis;
await import('../../frontend/js/core/charts.js');
await import('../../frontend/js/core/preeq.js');

test('zero is a measurement, a missing value breaks the line', () => {
    const points = [{ x: 1, y: 0 }, { x: 2, y: null }, { x: 3, y: -2 }];
    const ds = charts.lineDataset({ points });
    assert.deepEqual(ds.data, points);
    assert.equal(ds.spanGaps, false);
    assert.equal(preeq.fmt2(0), '0.00');
    assert.equal(preeq.fmt2(null), '—');
});

test('failed channels keep their identity without inventing power', () => {
    const good = { analysis: { channel_id: 23, center_mhz: 35, tx_dbmv_per_1p6mhz: 40, impulse: { main_index: 0, mag_db: [-6, 0] } } };
    const failed = { analysis: { channel_id: 21, center_mhz: 29 }, error: 'disabled' };
    const [first, second] = preeq.summaryRows({ atdma_pre_eq_data: [good, failed] });
    assert.equal(first.name, 'us0');
    assert.equal(first.error, 'disabled');
    assert.equal(first.tx, null);
    assert.equal(second.channelId, 23);
    assert.match(second.warning, /alignment/);
    assert.ok(Math.abs(second.tx - 46.0206) < 0.0001);
});

test('excluded tones leave gaps in I/Q and do not enter the scatter', () => {
    const series = preeq.iqSeries({ analysis: { freq_mhz: [10, 11, 12] },
        fd_i: [0, 0, 1], fd_q: [1, 0, 0], phase_raw_rad: [Math.PI / 2, null, 0] });
    assert.deepEqual(series.i, [0, null, 1]);
    assert.deepEqual(series.points.map(p => p.mhz), [10, 12]);
});

test('circular impulse wraps before zero and broad echoes group at the strongest peak', () => {
    const ch = { analysis: {
        impulse: { dt_ns: 10, main_index: 0, mag_db: [0, -30, -40, -20, -21, -19, null, null, null, null, null, -25] },
        echoes: [3, 5].map(index => ({ index, position: index, delay_ns: 10 * index, level_db: index === 3 ? -20 : -19 })),
    } };
    const points = preeq.impulseSeries(ch, 'OFDMA').points;
    assert.equal(points.find(p => p.sample === 11).x, -10);
    const grouped = preeq.echoRows(ch, 'OFDMA', -45, true).rows;
    assert.equal(grouped.length, 1);
    assert.equal(grouped[0].delayNs, 50);
    assert.equal(preeq.echoRows(ch, 'OFDMA', -45, false).rows.length, 2);
    assert.equal(preeq.cpNs(128), 1250);
});

test('resubmitting reuses an in-flight OFDMA capture, a later refresh starts a new one', async t => {
    await import('../../frontend/js/core/api.js');
    const requests = t.mock.method(globalThis, 'fetch', async () => Response.json({ ofdma_pre_eq_data: [] }));
    const first = api.getOfdmaPreEq('modem');
    api.bumpScope();
    await Promise.all([first, api.getOfdmaPreEq('modem')]);
    assert.equal(requests.mock.callCount(), 1);
    assert.equal(requests.mock.calls[0].arguments[1].signal.aborted, false);
    await api.getOfdmaPreEq('modem');
    assert.equal(requests.mock.callCount(), 2);
});

test('a changed hash delegates fetching to navigation, submitting the same ID fetches once', async () => {
    await import('../../frontend/js/core/modem.js');
    globalThis.location = { hash: '' };
    globalThis.document = { getElementById: () => ({ value: '192.0.2.1' }) };
    globalThis.updateUrlWithModemID = id => { location.hash = '#/modem/' + id + '/us-preeq'; };
    const calls = [];
    const submit = modemUi.createSubmitHandler(id => calls.push(id));
    submit();
    assert.deepEqual(calls, []);
    submit();
    assert.deepEqual(calls, ['192.0.2.1']);
});

test('OFDMA warns about mask-induced echoes even with a valid impulse', () => {
    const ch = { phase_raw_rad: [0, null, 0], analysis: { impulse: { mag_db: [0, -6, -6] } } };
    const [row] = preeq.summaryRows(null, { ofdma_pre_eq_data: [ch] });
    assert.match(row.warning, /Excluded tones/);
    assert.doesNotMatch(row.warning, /unavailable/);
});
