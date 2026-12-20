import { test } from 'node:test';
import assert from 'node:assert/strict';

globalThis.window = globalThis;
await import('../../frontend/js/modemEventLog.js');

test('event times sort by the instant the modem reported, invalid dates last', () => {
    const key = text => eventLogTimeKey({ text });
    // RFC 2579 example: 1992-5-26,13:30:15.0,-4:0 is 17:30:15 UTC.
    assert.equal(key('1992-05-26T13:30:15.0-04:00'), Date.UTC(1992, 4, 26, 17, 30, 15));
    assert.equal(key('2026-12-15T10:00:00.3+01:00'), Date.UTC(2026, 11, 15, 9, 0, 0, 300));
    assert.equal(key('2026-12-15T10:00:00.0'), Date.UTC(2026, 11, 15, 10)); // local time, no offset
    assert.equal(key('2026-02-30T10:00:00.0'), null);
    assert.equal(eventLogTimeKey({ text: null, issue: 'Undecodable DateAndTime' }), null);
});
