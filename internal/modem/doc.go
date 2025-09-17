// Package modem contains the HTTP handlers that act on a single cable modem.
// They follow a common pattern: resolve or create an SNMP session, gather data
// from MIBs or trigger bulk captures, then normalise the results for the JSON
// API. The code prefers declarative maps of OIDs so new measurements can be
// added without touching control flow, and long-running capture workflows send
// data through the internal TFTP package to avoid blocking SNMP sessions. By
// isolating modem-specific logic here, the router layer stays thin and the
// collector can reuse parsing helpers when it needs on-demand measurements.
package modem
