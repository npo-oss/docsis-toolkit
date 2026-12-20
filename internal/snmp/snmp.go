package snmp

import (
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"github.com/gosnmp/gosnmp"
	"github.com/npo-oss/docsis-toolkit/config"
	"github.com/npo-oss/docsis-toolkit/internal/logging"
	"github.com/npo-oss/docsis-toolkit/internal/mib"
)

// NewSNMPClient initializes and returns an SNMP client based on the provided configuration
func NewSNMPClient(ip string, snmpConfig *config.DefaultSNMPConfig, maxRepOverride ...uint32) (*gosnmp.GoSNMP, error) {
	logger := logging.Logger().With(slog.String("target", ip))
	config.LogDebug("Creating SNMP client for target: %s", ip)
	config.LogDebug("Parsed SNMP Version: %s", snmpConfig.SNMPVersion)
	maxRep := uint32(50)
	if len(maxRepOverride) > 0 {
		maxRep = maxRepOverride[0]
	}

	snmp := &gosnmp.GoSNMP{
		Target:             ip,
		Port:               161,
		Timeout:            time.Duration(4) * time.Second,
		Retries:            2,
		ExponentialTimeout: true,
		Community:          snmpConfig.ReadCommunity,
		MaxRepetitions:     maxRep,
	}

	switch snmpConfig.SNMPVersion {
	case "2c":
		snmp.Version = gosnmp.Version2c
	case "3":
		ApplySNMPv3(snmp, snmpConfig)
	default:
		return nil, fmt.Errorf("unsupported SNMP version: %s", snmpConfig.SNMPVersion)
	}

	start := time.Now()
	if err := snmp.Connect(); err != nil {
		logger.Error("snmp connection failed", slog.Any("err", err))
		observeSNMPOperation("connect", err, start)
		return nil, err
	}
	config.LogDebug("Successfully connected to SNMP target: %s", ip)
	observeSNMPOperation("connect", nil, start)
	return snmp, nil
}

// NewSNMPWriteClient is NewSNMPClient for sessions that send SETs: SNMPv1/v2c use
// write_community (falling back to read_community when it is empty).
func NewSNMPWriteClient(ip string, snmpConfig *config.DefaultSNMPConfig) (*gosnmp.GoSNMP, error) {
	client, err := NewSNMPClient(ip, snmpConfig)
	if err == nil && snmpConfig.WriteCommunity != "" {
		client.Community = snmpConfig.WriteCommunity
	}
	return client, err
}

// ApplySNMPv3 configures client for SNMPv3 from snmpConfig. security_level is authPriv
// (default), authNoPriv or noAuthNoPriv; empty auth/priv protocols default to SHA and AES.
func ApplySNMPv3(client *gosnmp.GoSNMP, snmpConfig *config.DefaultSNMPConfig) {
	authProto, privProto := snmpConfig.AuthProtocol, snmpConfig.PrivProtocol
	if authProto == "" {
		authProto = "SHA"
	}
	if privProto == "" {
		privProto = "AES"
	}
	usm := &gosnmp.UsmSecurityParameters{UserName: snmpConfig.Username, AuthenticationProtocol: gosnmp.NoAuth, PrivacyProtocol: gosnmp.NoPriv}
	client.Version = gosnmp.Version3
	client.SecurityModel = gosnmp.UserSecurityModel
	client.SecurityParameters = usm
	switch snmpConfig.SecurityLevel {
	case "noAuthNoPriv":
		client.MsgFlags = gosnmp.NoAuthNoPriv
		return
	case "authNoPriv":
		client.MsgFlags = gosnmp.AuthNoPriv
	default:
		client.MsgFlags = gosnmp.AuthPriv
		usm.PrivacyProtocol = getPrivProtocol(privProto)
		usm.PrivacyPassphrase = snmpConfig.PrivPassword
	}
	usm.AuthenticationProtocol = getAuthProtocol(authProto)
	usm.AuthenticationPassphrase = snmpConfig.AuthPassword
}

// Helper functions for SNMPv3 protocols
func getAuthProtocol(protocol string) gosnmp.SnmpV3AuthProtocol {
	switch protocol {
	case "MD5":
		return gosnmp.MD5
	case "SHA":
		return gosnmp.SHA
	default:
		return gosnmp.NoAuth
	}
}

func getPrivProtocol(protocol string) gosnmp.SnmpV3PrivProtocol {
	switch protocol {
	case "DES":
		return gosnmp.DES
	case "AES":
		return gosnmp.AES
	default:
		return gosnmp.NoPriv
	}
}

var ErrSetRejected = errors.New("device rejected SET")

// SetOnce avoids repeating a trigger or stop after a lost response. Clients are private to a capture.
func SetOnce(c *gosnmp.GoSNMP, oid string, value int) error {
	retries := c.Retries
	defer func() { c.Retries = retries }()
	c.Retries = 0
	return SNMPSet(c, oid, value, gosnmp.Integer)
}

// SNMPSet sends an SNMP SET request for a specific OID and value
func SNMPSet(snmp *gosnmp.GoSNMP, oid string, value interface{}, valueType gosnmp.Asn1BER) error {
	pdu := gosnmp.SnmpPDU{
		Name:  oid,
		Type:  valueType,
		Value: value,
	}

	namedOID := mib.NameForOID(oid)
	config.LogDebug("Performing SNMP Set on OID %s with value %v", namedOID, value)

	// Send SNMP SET request
	start := time.Now()
	result, err := snmp.Set([]gosnmp.SnmpPDU{pdu})
	if err == nil && result.Error != gosnmp.NoError {
		err = fmt.Errorf("%w: %s", ErrSetRejected, result.Error)
	} else if err == nil {
		err = checkBindings(result, []string{oid})
	}
	observeSNMPOperation("set", err, start)
	if err != nil {
		err = redact(err)
		logging.Logger().Error("snmp set failed", slog.String("oid", namedOID), slog.Any("err", err))
		return err
	}
	config.LogDebug("SNMP Set successful for OID %s", namedOID)
	return nil
}

// SNMPGet sends an SNMP GET request and returns the response
func SNMPGet(snmp *gosnmp.GoSNMP, oid string) (*gosnmp.SnmpPacket, error) {
	namedOID := mib.NameForOID(oid)
	config.LogDebug("Performing SNMP Get on OID %s", namedOID)
	start := time.Now()
	result, err := snmp.Get([]string{oid})
	if err == nil {
		err = checkBindings(result, []string{oid})
	}
	if err != nil {
		err = redact(err)
		logging.Logger().Error("snmp get failed", slog.String("oid", namedOID), slog.Any("err", err))
		observeSNMPOperation("get", err, start)
		return nil, err
	}
	config.LogDebug("SNMP Get successful for OID %s: %v", namedOID, result.Variables[0].Value)
	observeSNMPOperation("get", nil, start)
	return result, nil
}

// SNMPWalk performs an SNMP WALK operation for a specific base OID
func SNMPWalk(snmp *gosnmp.GoSNMP, baseOID string) ([]gosnmp.SnmpPDU, error) {
	var results []gosnmp.SnmpPDU

	baseName := mib.NameForOID(baseOID)
	config.LogDebug("Performing SNMP Walk on base OID %s", baseName)

	// Walk through all OIDs under the base OID
	start := time.Now()
	err := snmp.BulkWalk(baseOID, func(pdu gosnmp.SnmpPDU) error {
		results = append(results, pdu)
		config.LogDebug("SNMP Walk retrieved OID %s with value %v", mib.NameForOID(pdu.Name), pdu.Value)
		return nil
	})

	if err != nil {
		err = redact(err)
		logging.Logger().Error("snmp walk failed", slog.String("base_oid", baseName), slog.Any("err", err))
		observeSNMPOperation("walk", err, start)
		return nil, err
	}

	config.LogDebug("SNMP Walk completed with %d results", len(results))
	observeSNMPOperation("walk", nil, start)
	return results, nil
}

// SNMPWalkChecked walks the subtree under baseOID with GETBULK and, unlike gosnmp's Walk/BulkWalk
// (which end silently on an error status and look like an empty table), fails on an error status, an
// empty response or an agent that does not advance. It stops at the first OID outside the subtree or at
// endOfMibView; an empty result means the agent has no rows there.
func SNMPWalkChecked(snmp *gosnmp.GoSNMP, baseOID string) ([]gosnmp.SnmpPDU, error) {
	baseName := mib.NameForOID(baseOID)
	prefix := strings.TrimPrefix(baseOID, ".") + "."
	reps := snmp.MaxRepetitions
	if reps == 0 {
		reps = 10
	}
	start := time.Now()
	var results []gosnmp.SnmpPDU
	err := func() error {
		cur := baseOID
		for range 1000 { // bound: every request must advance; 1000 covers long event logs
			resp, err := snmp.GetBulk([]string{cur}, 0, reps)
			if err != nil {
				return err
			}
			if resp.Error != gosnmp.NoError {
				return fmt.Errorf("error status %s (index %d)", resp.Error, resp.ErrorIndex)
			}
			if len(resp.Variables) == 0 {
				return fmt.Errorf("empty response")
			}
			for _, v := range resp.Variables {
				name := strings.TrimPrefix(v.Name, ".")
				if v.Type == gosnmp.EndOfMibView {
					return nil
				}
				if !oidAfter(name, strings.TrimPrefix(cur, ".")) { // RFC 3416 §4.2.3: always a successor, also past the subtree
					return fmt.Errorf("OID %s not increasing after %s", v.Name, cur)
				}
				if !strings.HasPrefix(name, prefix) {
					return nil
				}
				results = append(results, v)
				cur = v.Name
			}
		}
		return fmt.Errorf("more than 1000 requests")
	}()
	if err != nil {
		err = redact(err)
		logging.Logger().Error("snmp walk failed", slog.String("base_oid", baseName), slog.Any("err", err))
		observeSNMPOperation("walk", err, start)
		return nil, err
	}
	observeSNMPOperation("walk", nil, start)
	return results, nil
}

// oidAfter reports whether dotted OID a sorts after b, numerically.
func oidAfter(a, b string) bool {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(pa) && i < len(pb); i++ {
		if pa[i] != pb[i] {
			if len(pa[i]) != len(pb[i]) {
				return len(pa[i]) > len(pb[i])
			}
			return pa[i] > pb[i]
		}
	}
	return len(pa) > len(pb)
}

// SNMPBulkGet sends one SNMP GET for several OIDs (not GETBULK) and returns one binding per OID,
// in request order. An error status (e.g. tooBig, genErr), a missing binding or a binding for another
// OID fails the whole request; a missing instance (NoSuchObject/NoSuchInstance) is a binding the
// caller checks.
func SNMPBulkGet(snmp *gosnmp.GoSNMP, oids []string) ([]gosnmp.SnmpPDU, error) {
	config.LogDebug("Performing SNMP Get on OIDs: %v", formatOIDs(oids))
	start := time.Now()
	result, err := snmp.Get(oids)
	if err == nil {
		err = checkBindings(result, oids)
	}
	if err != nil {
		err = redact(err)
		logging.Logger().Error(
			"snmp multi get failed",
			slog.Any("err", err),
			slog.Int("oid_count", len(oids)),
			slog.Any("oids", formatOIDs(oids)),
		)
		observeSNMPOperation("bulk_get", err, start)
		return nil, err
	}
	for _, variable := range result.Variables {
		config.LogDebug("SNMP Get retrieved OID %s with value %v", mib.NameForOID(variable.Name), variable.Value)
	}
	observeSNMPOperation("bulk_get", nil, start)
	return result.Variables, nil
}

func checkBindings(result *gosnmp.SnmpPacket, oids []string) error {
	if result.Error != gosnmp.NoError {
		return fmt.Errorf("error status %s (index %d)", result.Error, result.ErrorIndex)
	}
	if len(result.Variables) != len(oids) {
		return fmt.Errorf("%d bindings for %d OIDs", len(result.Variables), len(oids))
	}
	for i, oid := range oids {
		name := result.Variables[i].Name
		if strings.TrimPrefix(name, ".") != strings.TrimPrefix(oid, ".") {
			return fmt.Errorf("binding %d is %s, requested %s", i+1, name, oid)
		}
	}
	return nil
}

// formatOIDs returns a copy of the OID slice with numeric values replaced by symbolic names.
func formatOIDs(oids []string) []string {
	if len(oids) == 0 {
		return oids
	}
	formatted := make([]string, len(oids))
	for i, oid := range oids {
		formatted[i] = mib.NameForOID(oid)
	}
	return formatted
}

// gosnmp puts raw packet bytes into decode errors ("bytes: 48 65 6c ..."). They can carry device
// text such as event messages, so errors are logged and returned without them.
var packetBytes = regexp.MustCompile(`(?i)\b[0-9a-f]{2}(?: [0-9a-f]{2}){3,}\b|\b[0-9a-f]{16,}\b`)

type redactedError struct{ error }

func (e redactedError) Error() string {
	return packetBytes.ReplaceAllString(e.error.Error(), "<bytes>")
}
func (e redactedError) Unwrap() error { return e.error }

func redact(err error) error { return redactedError{err} }
