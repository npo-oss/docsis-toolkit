# Technician workflow

1. Open **Modem Status** and enter an IP address, MAC or hostname. From **CMTS → Modem Tree**, expand a host and MAC domain to select a modem. Live status causes additional reads. The action links can open a separate tab.
2. Open **RF channels** and check power, MER, errors and ranging. Missing CMTS enrichment still permits modem-side readings. Compare retrieval times before drawing conclusions from different pages.
3. Open **Upstream Pre-EQ** for ATDMA and OFDMA. A cold visit with a modem ID can initiate OFDMA. Legacy single-technology links wait for submission. Use **Capture OFDMA** to refresh just that upload. Expand a row for detailed metrics and use the arrow keys to change detail tabs.
4. Use **Spectrum** for downstream shape and **RxMER** for modulation quality by tone. Opening a cold link to these pages starts a capture. **Constellation** always requires submission. Offset 0 selects the lowest order in use per channel. Changing the selector leaves existing cards labelled with their captured offset.
5. For a wider comparison open **CMTS → Rolloff Explorer**, select a single domain and check the capture settings before fetching. This can start writes on many modems. Review the counts of offline, busy and timed-out devices before comparing groups.

## Reading freshness

Navigation keeps the latest result and running work for one modem ID in the current tab. Green indicates retrieval within 60 seconds, amber indicates older data and red indicates failure. A spinner marks an operation in progress. No dot means there is no result yet. The combined upstream indicator uses the older successful reading. The timer only updates labels and indicators.

Status is shared across pages. Refresh it from Status. A failed refresh can leave a clearly dated previous reading visible. Partial responses identify failed channels separately. Reloading or selecting another identifier clears measurements. A new tab has its own requests. Closing a tab cannot undo an issued device command.

## Sharing evidence

Use **Copy summary** on Status, RF, upstream pre-EQ, RxMER or constellation to include identity, local retrieval times, units and missing values. Use the link button to share a location. Opening that link can initiate a fresh measurement.

**Activity** retains up to 100 operations across modem switches in this tab. The badge counts unread warnings and failures. Filter and expand entries for details. Copy transfers the filtered list. Clear removes completed entries. Review device identifiers and timestamps before sharing.

[Diagnostic interpretation](diagnostics.md) · [Screenshots](screenshots.md) · [API](api.md)
