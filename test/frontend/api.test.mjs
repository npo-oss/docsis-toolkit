import { test } from 'node:test';
import assert from 'node:assert/strict';

globalThis.window = globalThis;
await import('../../frontend/js/core/api.js');

test('v1 captures preserve zero options and report device errors', async t => {
    const requests = t.mock.method(globalThis, 'fetch', async () =>
        Response.json({ code: 'device_error', message: 'Capture failed' }, { status: 502 }));
    await assert.rejects(api.getOfdmConst('192.0.2.1', 0),
        { status: 502, code: 'device_error', message: 'Capture failed' });
    const [url, options] = requests.mock.calls[0].arguments;
    assert.equal(url, '/api/v1/modems/192.0.2.1/captures/ofdm-constellation');
    assert.equal(options.method, 'POST');
    assert.equal(options.headers['Content-Type'], 'application/json');
    assert.deepEqual(JSON.parse(options.body), { modulation_order_offset: 0 });
});
