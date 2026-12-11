package snmp

import (
	"fmt"
	"log/slog"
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
		err = fmt.Errorf("device rejected SET: %s", result.Error)
	}
	observeSNMPOperation("set", err, start)
	if err != nil {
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
	if err != nil {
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
		logging.Logger().Error("snmp walk failed", slog.String("base_oid", baseName), slog.Any("err", err))
		observeSNMPOperation("walk", err, start)
		return nil, err
	}

	config.LogDebug("SNMP Walk completed with %d results", len(results))
	observeSNMPOperation("walk", nil, start)
	return results, nil
}

// SNMPBulkGet performs an SNMP GETBULK operation for multiple OIDs
func SNMPBulkGet(snmp *gosnmp.GoSNMP, oids []string) ([]gosnmp.SnmpPDU, error) {
	config.LogDebug("Performing SNMP Bulk Get on OIDs: %v", formatOIDs(oids))

	// Execute the SNMP GETBULK request
	start := time.Now()
	result, err := snmp.Get(oids)
	if err != nil {
		logging.Logger().Error(
			"snmp bulk get failed",
			slog.Any("err", err),
			slog.Int("oid_count", len(oids)),
			slog.Any("oids", formatOIDs(oids)),
		)
		observeSNMPOperation("bulk_get", err, start)
		return nil, err
	}

	// Store the retrieved SNMP data
	var results []gosnmp.SnmpPDU
	for _, variable := range result.Variables {
		config.LogDebug("SNMP Bulk Get retrieved OID %s with value %v", mib.NameForOID(variable.Name), variable.Value)
		results = append(results, variable)
	}

	config.LogDebug("SNMP Bulk Get completed with %d results", len(results))
	observeSNMPOperation("bulk_get", nil, start)
	return results, nil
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
