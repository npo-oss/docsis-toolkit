# DOCSIS Toolkit in Chromium

These screenshots use synthetic signals for an example network, processed by the toolkit’s own parsers and analysis. The readings illustrate the controls and do not establish operating limits.

## From inventory to an individual modem

Expand a domain and choose a diagnostic from a modem’s menu.

![Modem tree](screenshots/modem-tree.png)

Compare modem readings with CMTS-side values. The timestamps show when each response arrived.

![RF channels](screenshots/rf-channel.png)

## Upstream

Review the per-channel table before interpreting the overlays. The OFDMA refresh button leaves the ATDMA measurements in place.

![Upstream pre-EQ](screenshots/us-pre-eq.png)

## Downstream

The spectrum shows absolute level. RxMER locates a quality drop by frequency, here simulated LTE ingress between 791 and 821 MHz and several narrow interferers. Constellation cards identify the returned modulation on each channel.

![Spectrum](screenshots/ds-spectrum.png)
![RxMER](screenshots/ofdm-mer.png)
![Constellation](screenshots/constellation.png)

## Comparing a domain

Use the overview to select a band. The two plots compare absolute levels and normalized shape. Here the lower plot separates three groups of modems by their rolloff above 850 MHz.

![Rolloff Explorer](screenshots/rolloff-explorer.png)
