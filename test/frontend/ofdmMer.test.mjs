import { test } from 'node:test';
import assert from 'node:assert/strict';

globalThis.window = globalThis;
await import('../../frontend/js/modemOfdmMer.js');

// Subcarrier zero 600 MHz, 50 kHz: a block at 650 MHz is indices 1000-1119, the PLC 1056-1063 (652.8-653.2 MHz).
const channel = (points, plc = 650e6) => ({ channel_id: 193, subcarrier_zero_frequency_mhz: 600, subcarrier_spacing_khz: 50,
    first_active_subcarrier_index: 148, ofdm_rxmer_data_length: 3800,
    plc_block_start_hz: plc, ofdm_rxmer_mean_db: 40, ofdm_rxmer_points: points });
const pts = (from, to, mer) => Array.from({ length: to - from }, (_, i) => ({ index: from + i, mer_db: mer }));

test('PLC statistics use index ranges, keep 0 dB and skip missing tones', () => {
    // First PLC tone 0 dB, 1060 missing, last PLC tone 28 dB; 999 and 1120 are outside the block.
    const points = [...pts(990, 1056, 40), { index: 1056, mer_db: 0 }, ...pts(1057, 1060, 42), ...pts(1061, 1063, 42),
        { index: 1063, mer_db: 28 }, ...pts(1064, 1130, 40)];
    const s = ofdmMer.channelSummary(channel(points));
    assert.deepEqual(s.block, [650, 656]);
    assert.ok(Math.abs(s.plc[0] - 652.8) < 1e-9 && Math.abs(s.plc[1] - 653.2) < 1e-9);
    assert.equal(s.plcMean, 34);       // (0 + 5 × 42 + 28) / 7
    assert.equal(s.plcMin, 0);
    assert.equal(s.delta, -6);
    assert.equal(s.blockMean, (112 * 40 + 0 + 5 * 42 + 28) / 119);
});

test('a known position without measurable PLC tones keeps the band, an unknown one has none', () => {
    const s = ofdmMer.channelSummary(channel([...pts(1000, 1056, 40), ...pts(1064, 1120, 40)]));
    assert.deepEqual(s.block, [650, 656]);
    assert.equal(s.plcMean, null);
    assert.equal(s.delta, null);
    assert.equal(s.blockMean, 40);
    const none = ofdmMer.channelSummary(channel(pts(1000, 1120, 40), null));
    assert.equal(none.block, undefined);
    assert.equal(none.blockMean, null);
});

test('25 kHz spacing puts 16 PLC subcarriers 2.8 MHz above the block start', () => {
    const ch = { ...channel(pts(2000, 2240, 30)), subcarrier_spacing_khz: 25 };
    ch.ofdm_rxmer_points.forEach(p => { if (p.index >= 2112 && p.index < 2128) p.mer_db = p.index === 2127 ? 4 : 20; });
    assert.equal(ofdmMer.channelSummary(ch).plcMean, 19);   // (15 × 20 + 4) / 16; 8 tones would give 20
});

test('channel span runs from the first to the last captured subcarrier centre, extremes keep 0 dB', () => {
    const points = [{ index: 148, mer_db: 0 }, ...pts(150, 160, 38), { index: 3947, mer_db: 45.5 }];
    const s = ofdmMer.channelSummary(channel(points, null));
    assert.equal(s.startMhz, 607.4);   // 600 + 148 × 0.05
    assert.equal(s.endMhz, 797.35);    // 600 + 3947 × 0.05
    assert.equal(s.merMin, 0);
    assert.equal(s.merMax, 45.5);
});

test('a jump in subcarrier index breaks the line', () => {
    const line = ofdmMer.merPoints([{ index: 1, mhz: 1, mer_db: 40 }, { index: 2, mhz: 2, mer_db: 0 }, { index: 5, mhz: 5, mer_db: 41 }]);
    assert.deepEqual(line.map(p => p.y), [40, 0, null, 41]);
});

test('axis range snaps outwards to round MHz', () => {
    assert.deepEqual(ofdmMer.niceRange(607.4, 797.35), { min: 600, max: 800 });    // one channel, 10 MHz steps
    assert.deepEqual(ofdmMer.niceRange(836, 1217.95), { min: 820, max: 1220 });    // two channels, 20 MHz steps
    assert.deepEqual(ofdmMer.niceRange(652.31, 652.97), { min: 652.3, max: 653 }); // 0.05 MHz steps, no float noise
});
