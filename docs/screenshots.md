# DOCSIS Toolkit in Chromium

These screenshots use synthetic responses for an example network. The readings illustrate the controls and do not establish operating limits.

## From inventory to an individual modem

Expand a domain and choose a diagnostic from a modem’s menu.

![Modem tree](screenshots/modem-tree.png)

Compare modem readings with CMTS-side values. The timestamps show when each response arrived.

![RF channels](screenshots/rf-channel.png)

## Upstream

Review the per-channel table before interpreting the overlays. The OFDMA refresh button leaves the ATDMA measurements in place.

![Upstream pre-EQ](screenshots/us-pre-eq.png)

## Downstream

The spectrum shows absolute level. RxMER locates a quality drop by frequency. Constellation cards identify the returned modulation on each channel.

![Spectrum](screenshots/ds-spectrum.png)
![RxMER](screenshots/ofdm-mer.png)
![Constellation](screenshots/constellation.png)

## Comparing a domain

Use the overview to select a band. The two plots compare absolute levels and normalized shape.

![Rolloff Explorer](screenshots/rolloff-explorer.png)
