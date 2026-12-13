import { test } from 'node:test';
import assert from 'node:assert/strict';

globalThis.window = globalThis;
test('resubmitting reuses an in-flight OFDMA capture, a later refresh starts a new one', async t => {
    await import('../../frontend/js/core/api.js');
    const requests = t.mock.method(globalThis, 'fetch', async () => Response.json({ OfdmaPreEqData: [] }));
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
