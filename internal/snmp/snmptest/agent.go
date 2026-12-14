// Package snmptest is a fake SNMP agent on localhost for tests.
package snmptest

import (
	"net"
	"testing"
	"time"

	"github.com/gosnmp/gosnmp"
)

// New starts an agent and returns a connected SNMPv2c client (1 s timeout, no retries) for it.
func New(t *testing.T, respond func(req *gosnmp.SnmpPacket) *gosnmp.SnmpPacket) *gosnmp.GoSNMP {
	t.Helper()
	return NewWritable(t, func(req *gosnmp.SnmpPacket) *gosnmp.SnmpPacket {
		if req.PDUType == gosnmp.SetRequest {
			t.Error("unexpected SNMP write")
		}
		return respond(req)
	})
}

// NewWritable permits SETs for tests of capture controls.
func NewWritable(t *testing.T, respond func(*gosnmp.SnmpPacket) *gosnmp.SnmpPacket) *gosnmp.GoSNMP {
	t.Helper()
	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	t.Cleanup(func() { _ = conn.Close(); <-done })

	go func() {
		defer close(done)
		buf := make([]byte, 65535)
		for {
			n, from, err := conn.ReadFromUDP(buf)
			if err != nil {
				return
			}
			req, err := (&gosnmp.GoSNMP{}).SnmpDecodePacket(append([]byte(nil), buf[:n]...)) // decoded values alias the input; buf is reused
			if err != nil {
				continue
			}
			resp := respond(req)
			if resp == nil {
				continue
			}
			resp.Version, resp.Community, resp.PDUType, resp.RequestID = gosnmp.Version2c, req.Community, gosnmp.GetResponse, req.RequestID
			if out, err := resp.MarshalMsg(); err == nil {
				_, _ = conn.WriteToUDP(out, from) // a lost answer is a timeout for the client
			}
		}
	}()
	addr := conn.LocalAddr().(*net.UDPAddr)
	client := &gosnmp.GoSNMP{Target: "127.0.0.1", Port: uint16(addr.Port), // #nosec G115 -- a UDP port fits in uint16
		Community: "public",
		Version:   gosnmp.Version2c, Timeout: time.Second, MaxOids: gosnmp.MaxOids, MaxRepetitions: 10}
	if err := client.Connect(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Conn.Close() })
	return client
}
