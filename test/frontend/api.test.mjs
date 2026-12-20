import { execFileSync } from 'node:child_process';
import { test } from 'node:test';
import assert from 'node:assert/strict';

globalThis.window = globalThis;
globalThis.location = new URL('https://user:secret@example.org/?token=secret');
await import('../../frontend/js/core/api.js');

test('v1 captures preserve zero options and report device errors', async t => {
    const requests = t.mock.method(globalThis, 'fetch', async () =>
        Response.json({ code: 'device_error', message: 'Capture failed' }, { status: 502 }));
    const capture = api.getOfdmConst('192.0.2.1', 0);
    await assert.rejects(capture, { status: 502, code: 'device_error', message: 'Capture failed' });
    const [url, options] = requests.mock.calls[0].arguments;
    const diagnostic = await capture.catch(api.requestFor);
    assert.deepEqual(diagnostic, { url: location.origin + url, method: options.method, body: options.body });
    assert.equal(url, '/api/v1/modems/192.0.2.1/captures/ofdm-constellation');
    assert.equal(options.method, 'POST');
    assert.equal(options.headers['Content-Type'], 'application/json');
    assert.deepEqual(JSON.parse(options.body), { modulation_order_offset: 0 });
});

await import('../../frontend/js/core/preeq.js');
await import('../../frontend/js/core/modem.js');
globalThis.activity = { start: () => () => {} };
globalThis.document = { querySelectorAll: () => [] };

test('navigation and repeat submits reuse pending OFDMA, failed refresh keeps the last reading', async t => {
    const requests = t.mock.method(globalThis, 'fetch', async () => Response.json({ ofdma_pre_eq_data: [] }));
    modemUi.select('192.0.2.1');
    const capture = () => modemUi.measure('ofdma', api.getOfdmaPreEq, true);
    const first = capture();
    api.bumpScope();
    await capture().pending;
    assert.equal(requests.mock.callCount(), 1);
    assert.equal(requests.mock.calls[0].arguments[1].signal.aborted, false);
    const { data, time } = first;
    requests.mock.mockImplementation(async () => Response.json({ message: 'Modem aborted capture' }, { status: 502 }));
    await capture().pending;
    assert.equal(requests.mock.callCount(), 2);
    assert.equal(first.data, data);
    assert.equal(first.time, time);
    assert.equal(first.error, 'Modem aborted capture');
});

test('a late response cannot replace measurements on a different modem', async () => {
    modemUi.select('192.0.2.2');
    const late = Promise.withResolvers();
    const old = modemUi.measure('status', () => late.promise);
    const current = modemUi.select('192.0.2.3');
    const next = modemUi.measure('status', async id => ({ modem_id: id }));
    await next.pending;
    late.resolve({ modem_id: '192.0.2.2' });
    await old.pending;
    assert.equal(current.records.status.data.modem_id, '192.0.2.3');
});

test('cancelling concurrent reads and captures leaves neither replayable', async t => {
    t.mock.method(globalThis, 'fetch', (_, { signal }) => new Promise((_, reject) =>
        signal.addEventListener('abort', () => reject(signal.reason))));
    const pending = [api.getStatus('192.0.2.1'), api.getOfdmMer('192.0.2.1')];
    api.bumpScope();
    for (const { status, reason } of await Promise.allSettled(pending)) {
        assert.equal(status, 'rejected');
        assert.equal(reason.name, 'AbortError');
        assert.equal(api.requestFor(reason), undefined);
    }
});

test('curl passes quoted JSON literally without credentials or another fetch', async t => {
    const requests = t.mock.method(globalThis, 'fetch', async () => Response.json({}));
    const result = await api.bulkSpectrum(["a'b", '$(id)'], {});
    const command = api.asCurl(api.requestFor(result));
    const shell = 'curl() { printf "%s\\n" "$@"; }\n' + command;
    const args = execFileSync('sh', ['-c', shell], { encoding: 'utf8' }).trim().split('\n');
    const [path, options] = requests.mock.calls[0].arguments;
    assert.equal(args.at(-1), 'https://example.org' + path);
    assert.equal(args[args.indexOf('--data-raw') + 1], options.body);
    assert.doesNotMatch(command, /secret|authorization|cookie/i);
    assert.equal(requests.mock.callCount(), 1);
});
