package snmp

import (
	"fmt"
	"log"
	"time"

	"github.com/gosnmp/gosnmp"
	"github.com/npo-oss/docsis-toolkit/config"
)

// NewSNMPClient initializes and returns an SNMP client based on the provided configuration
func NewSNMPClient(ip string, snmpConfig *config.DefaultSNMPConfig, maxRepOverride ...uint32) (*gosnmp.GoSNMP, error) {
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
		config.LogDebug("Setting SNMP Version to 2c with community: %s", snmpConfig.ReadCommunity)
	case "3":
		snmp.Version = gosnmp.Version3
		snmp.SecurityModel = gosnmp.UserSecurityModel
		snmp.MsgFlags = gosnmp.AuthPriv
		snmp.SecurityParameters = &gosnmp.UsmSecurityParameters{
			UserName:                 snmpConfig.Username,
			AuthenticationProtocol:   getAuthProtocol(snmpConfig.AuthProtocol),
			PrivacyProtocol:          getPrivProtocol(snmpConfig.PrivProtocol),
			AuthenticationPassphrase: snmpConfig.AuthPassword,
			PrivacyPassphrase:        snmpConfig.PrivPassword,
		}
		config.LogDebug("Setting SNMP Version to 3 with username: %s", snmpConfig.Username)
	default:
		return nil, fmt.Errorf("unsupported SNMP version: %s", snmpConfig.SNMPVersion)
	}

	if err := snmp.Connect(); err != nil {
		log.Printf("Error connecting to SNMP on target %s: %v", ip, err)
		return nil, err
	}
	config.LogDebug("Successfully connected to SNMP target: %s", ip)
	return snmp, nil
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

	config.LogDebug("Performing SNMP Set on OID %s with value %v", oid, value)

	// Send SNMP SET request
	result, err := snmp.Set([]gosnmp.SnmpPDU{pdu})
	if err != nil {
		log.Printf("Error performing SNMP Set for OID %s: %v", oid, err)
		return err
	}

	// Log the response and success
	if result != nil && len(result.Variables) > 0 {
		config.LogDebug("SNMP Set successful for OID %s: %v", oid, result.Variables[0].Value)
	}

	return nil
}

// SNMPGet sends an SNMP GET request and returns the response
func SNMPGet(snmp *gosnmp.GoSNMP, oid string) (*gosnmp.SnmpPacket, error) {
	config.LogDebug("Performing SNMP Get on OID %s", oid)
	result, err := snmp.Get([]string{oid})
	if err != nil {
		log.Printf("Error performing SNMP Get for OID %s: %v", oid, err)
		return nil, err
	}
	config.LogDebug("SNMP Get successful for OID %s: %v", oid, result.Variables[0].Value)
	return result, nil
}

// SNMPWalk performs an SNMP WALK operation for a specific base OID
func SNMPWalk(snmp *gosnmp.GoSNMP, baseOID string) ([]gosnmp.SnmpPDU, error) {
	var results []gosnmp.SnmpPDU

	config.LogDebug("Performing SNMP Walk on base OID %s", baseOID)

	// Walk through all OIDs under the base OID
	err := snmp.BulkWalk(baseOID, func(pdu gosnmp.SnmpPDU) error {
		results = append(results, pdu)
		config.LogDebug("SNMP Walk retrieved OID %s with value %v", pdu.Name, pdu.Value)
		return nil
	})

	if err != nil {
		log.Printf("Error performing SNMP Walk for base OID %s: %v", baseOID, err)
		return nil, err
	}

	config.LogDebug("SNMP Walk completed with %d results", len(results))
	return results, nil
}

// SNMPBulkGet performs an SNMP GETBULK operation for multiple OIDs
func SNMPBulkGet(snmp *gosnmp.GoSNMP, oids []string) ([]gosnmp.SnmpPDU, error) {
	config.LogDebug("Performing SNMP Bulk Get on OIDs: %v", oids)

	// Execute the SNMP GETBULK request
	result, err := snmp.Get(oids)
	if err != nil {
		log.Printf("Error performing SNMP Bulk Get: %v", err)
		return nil, err
	}

	// Store the retrieved SNMP data
	var results []gosnmp.SnmpPDU
	for _, variable := range result.Variables {
		config.LogDebug("SNMP Bulk Get retrieved OID %s with value %v", variable.Name, variable.Value)
		results = append(results, variable)
	}

	config.LogDebug("SNMP Bulk Get completed with %d results", len(results))
	return results, nil
}
