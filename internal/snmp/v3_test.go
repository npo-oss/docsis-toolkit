package snmp

import (
	"testing"

	"github.com/gosnmp/gosnmp"
	"github.com/npo-oss/docsis-toolkit/config"
)

func TestApplySNMPv3(t *testing.T) {
	for _, tc := range []struct {
		level, auth, priv string
		flags             gosnmp.SnmpV3MsgFlags
		wantAuth          gosnmp.SnmpV3AuthProtocol
		wantPriv          gosnmp.SnmpV3PrivProtocol
	}{
		{"", "", "", gosnmp.AuthPriv, gosnmp.SHA, gosnmp.AES}, // empty level keeps the old authPriv default
		{"authPriv", "MD5", "DES", gosnmp.AuthPriv, gosnmp.MD5, gosnmp.DES},
		{"authNoPriv", "MD5", "DES", gosnmp.AuthNoPriv, gosnmp.MD5, gosnmp.NoPriv},
		{"noAuthNoPriv", "MD5", "DES", gosnmp.NoAuthNoPriv, gosnmp.NoAuth, gosnmp.NoPriv},
	} {
		var c gosnmp.GoSNMP
		ApplySNMPv3(&c, &config.DefaultSNMPConfig{SecurityLevel: tc.level, AuthProtocol: tc.auth, PrivProtocol: tc.priv, Username: "u"})
		usm := c.SecurityParameters.(*gosnmp.UsmSecurityParameters)
		if c.Version != gosnmp.Version3 || c.MsgFlags != tc.flags || usm.AuthenticationProtocol != tc.wantAuth || usm.PrivacyProtocol != tc.wantPriv || usm.UserName != "u" {
			t.Errorf("level %q: flags %v auth %v priv %v", tc.level, c.MsgFlags, usm.AuthenticationProtocol, usm.PrivacyProtocol)
		}
	}
}
