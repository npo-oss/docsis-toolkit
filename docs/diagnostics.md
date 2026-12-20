# Interpreting live diagnostics

## RF and downstream measurements

Read downstream power in dBmV and MER in dB. The corrected and uncorrectable ratios describe codeword counts. A zero is a reading. A dash indicates missing data. Compare upstream transmit power with the CMTS receive delta relative to its configured target. CMTS fields can be missing even when modem measurements are valid.

Spectrum segments report signed hundredths of a dB converted to dBmV. Compare like-for-like span, window, averaging and bin settings. The normalized Rolloff view helps isolate differences in shape between modems at different absolute levels.

RxMER is encoded in quarter-dB steps. An octet of 255 means unmeasurable. Check the measurable tone count when interpreting statistics. The constellation order is the one returned by the modem, which may vary across channels for the same requested offset. A header without usable samples is insufficient for a plot.

The RxMER chart shades each channel's 6 MHz PLC block and the 400 kHz PLC 2.8 MHz above its start (CM-OSSI I27 §F.3.2.3.2.11; 8 subcarriers at 50 kHz, 16 at 25 kHz). Tones are assigned by subcarrier index, lower bound inclusive. PLC mean, minimum, difference to the channel mean and the block mean are calculated in the browser from measurable tones only. The summary table also lists each channel's span (centres of the first and last captured subcarrier) and its mean, minimum and maximum MER.

## Upstream conventions

The protocol references below identify how this toolkit interprets the measurements. The visual guides and fitting choices are local analysis conventions.

| Input | Interpretation |
| --- | --- |
| ATDMA | Complex taps referenced to the main tap. Symbol rate equals channel width divided by 1.25. The 64-bin response covers one symbol-rate interval. Band-edge filtering can inflate group-delay ripple. |
| OFDMA | CableLabs CM-OSSI D.2.13 signed s2.13 I/Q divided by 8192. Tone frequency is the subcarrier-zero frequency plus index times spacing (25 or 50 kHz). An excluded zero tone has no log amplitude or phase. |
| Amplitude | Use `20 log10(abs(H))`. The ICFR plot removes mean dB while retaining tilt. Ripple removes the fitted straight line. The mean is over valid samples. |
| Group delay | Following CM-OSSI D.4, use `−arg(H[k+1] × conj(H[k])) / (2π Δf)` in seconds at the midpoint. An excluded interior tone removes both neighboring differences. Principal phase wraps at ±10 µs for 50 kHz or ±20 µs for 25 kHz. |
| Fit | Ordinary least squares on valid frequency/value pairs. Peak-to-peak is the residual range. RMS uses the number of valid residuals. One point supports a mean only. |

ATDMA power assumes equal average bin weighting. Normalize the tap response by its RMS magnitude. OFDMA uses the reported coefficient magnitude and quarter-dBmV power per 1.6 MHz. Changing the display reference from 1.6 to 6.4 MHz adds `10 log10(4)` or about 6.02 dB. This overlay estimates equalizer response against reported Tx. It is not a direct measurement of received spectrum.

## Impulse, energy and echoes

For OFDMA the toolkit follows the delay and phase alignment approach in CableLabs CM-GL-PNM-3.1 V05 §8.4.2. The central 60% used for the delay fit is a toolkit choice. Without usable adjacent tones or a meaningful average phase reference, the aligned impulse can be unavailable. Exclusions can create apparent echoes and lower MTR. Inspect the mask before inferring a fault.

Compute energy as the sum of squared complex magnitudes. MTR is `10 log10(main / rest)`, NMTER is `10 log10(rest / total)`. ATDMA PPESR compares total pre-main with total post-main energy. PPTSR compares only the immediate neighbors. Both use pre over post in dB. The micro-reflection estimate uses `20 log10((max − min) / (max + min))` on linear FFT magnitudes. A non-finite result is unavailable.

Echo distance assumes a round trip, `delay_seconds × c × velocity_factor / 2`. Set the velocity factor for your cable. The default 0.82 gives about 123 m per microsecond. The cyclic prefix uses a 102.4 MS/s clock. Circular wrap, multiple reflections and cable type can change the interpretation. Compare several nearby modems and corroborate suspected faults independently.

## Display references and limits

- ICFR shading changes at ±1 and ±2 dB. These are visual guides, not CableLabs acceptance thresholds.
- The echo floor defaults to −45 dB relative to the peak. Grouping and floor selection affect displayed candidates.
- The OFDMA Tx overlay accepts positive readings through 80 dBmV per 1.6 MHz as a plausibility check. Only compare modem D.4 values when marked `sampleReady`.
- A mismatched upstream channel identity is rejected. Missing readiness leaves support unknown. Some firmware rejects spectrum configuration or enable requests. Test before deploying a large sweep.

## Field experience

The maintainer has used these devices over SNMPv2c. Model coverage varies by firmware and measurement. These are historical observations, not a feature certification matrix.

**CMTS**
- Cisco uBR10k, PRE4 (MC20x20)
- Harmonic cOS Cloud-Native v3.18+

**Cable modems** (DOCSIS 3.0 to 4.0)

| Vendor | Models |
| --- | --- |
| AVM | FRITZ!Box 6360, 6430, 6490, 6590, 6591, 6660, 6670, 6690, 6690 Pro |
| Arris / CommScope | TG3442S, TG3442DE, TG6441, TG6442, TM822S, TM3402B, CM3500B, TG2492-85 |
| Technicolor / Vantiva | TC4400-EU, CGA4233, CGA4236, CGA437A, CGA2121, TC7200.20, TC7200.U, TC7230, some older Thomson models |
| Sagemcom | F@st 3893e, 3896, 3897, 3994 (DOCSIS 4.0) |
| Compal | CH7465LG, CH7467CE, CH7485e |
| Axing | CMO 1-01 (not tested thoroughly) |
