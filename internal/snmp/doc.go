// Package snmp centralises interaction with gosnmp so the rest of the backend
// can speak in DOCSIS terms instead of wire-level SNMP details. Client builders
// respect the configuration model (supporting both v2c and v3) and enforce
// consistent timeouts and retry behaviour, which is important because collectors
// execute in parallel and a hung SNMP dial can block the whole sweep. Wrapping
// GET, SET, WALK, and BULK operations keeps logging consistent across handlers
// and ensures responses are decoded uniformly before higher layers translate the
// data into domain objects.
package snmp
