package modem

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gosnmp/gosnmp"
	"github.com/npo-oss/docsis-toolkit/config"
	"github.com/npo-oss/docsis-toolkit/internal/httpjson"
	"github.com/npo-oss/docsis-toolkit/internal/logging"
	"github.com/npo-oss/docsis-toolkit/internal/mib"
	"github.com/npo-oss/docsis-toolkit/internal/snmp"
	"github.com/npo-oss/docsis-toolkit/internal/tftp"
)

func configureUpload(c *gosnmp.GoSNMP, ip []byte) error {
	settings := []gosnmp.SnmpPDU{
		{Name: mib.DocsPnmBulkDestIpAddrType, Type: gosnmp.Integer, Value: 1},
		{Name: mib.DocsPnmBulkDestIpAddr, Type: gosnmp.OctetString, Value: ip},
		{Name: mib.DocsPnmBulkDestPath, Type: gosnmp.OctetString, Value: []byte{}},
		{Name: mib.DocsPnmBulkUploadControl, Type: gosnmp.Integer, Value: 3},
	}
	// Broadcom modems reject any write to these objects for about 1.5 s after a capture
	// starts, even an unchanged value (#15). Write only what differs; if the read fails, write everything.
	oids := make([]string, len(settings))
	for i, s := range settings {
		oids[i] = s.Name
	}
	current, readErr := snmp.SNMPBulkGet(c, oids)
	for i, setting := range settings {
		// Printed form compares integers and byte strings alike; a missing object never matches.
		if readErr == nil && fmt.Sprint(current[i].Value) == fmt.Sprint(setting.Value) {
			continue
		}
		if err := snmp.SNMPSet(c, setting.Name, setting.Value, setting.Type); err != nil {
			return fmt.Errorf("could not configure %s", mib.NameForOID(setting.Name))
		}
	}
	return nil
}

func uploadChannel(c *gosnmp.GoSNMP, index int, ip []byte, trigger, nameOID, prefix string, offset *int) ([]byte, error) {
	row := func(base string) string { return fmt.Sprintf("%s.%d", base, index) }
	name := prefix + rand.Text()
	if err := configureUpload(c, ip); err != nil {
		return nil, err
	}
	var settings []gosnmp.SnmpPDU
	if offset != nil {
		settings = append(settings,
			gosnmp.SnmpPDU{Name: row(mib.DocsPnmCmDsConstDispNumSampleSymb), Type: gosnmp.Gauge32, Value: uint32(8192)},
			gosnmp.SnmpPDU{Name: row(mib.DocsPnmCmDsConstDispModOrderOffset), Type: gosnmp.Gauge32, Value: uint32(*offset)}) // #nosec G115 -- validated 0..10
	}
	settings = append(settings, gosnmp.SnmpPDU{Name: row(nameOID), Type: gosnmp.OctetString, Value: name})
	for _, s := range settings {
		if err := snmp.SNMPSet(c, s.Name, s.Value, s.Type); err != nil {
			if s.Name == row(mib.DocsPnmCmDsConstDispModOrderOffset) && errors.Is(err, snmp.ErrSetRejected) {
				return nil, errors.New("modem rejected modulation order offset")
			}
			return nil, fmt.Errorf("could not configure %s", mib.NameForOID(s.Name))
		}
	}
	// Allow the modem to apply the capture settings.
	if err := waitForSettings(c.Context, time.Second); err != nil {
		return nil, err
	}
	return captureFile(c, row(trigger), row(nameOID), name)
}

func waitForSettings(ctx context.Context, delay time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(delay):
		return nil
	}
}

func captureFile(c *gosnmp.GoSNMP, trigger, nameOID, name string) ([]byte, error) {
	defer tftp.ExpectPNMFile(name)()
	err := snmp.SetOnce(c, trigger, 1)
	if errors.Is(err, snmp.ErrSetRejected) {
		return nil, errors.New("modem rejected capture trigger")
	}
	// DOCS-PNM-MIB defines false as stop for constellation, RxMER and spectrum file captures.
	// Upstream pre-EQ FileEnable has no corresponding stop operation.
	canStop := trigger == mib.DocsIf3CmSpectrumAnalysisCtrlCmdFileEnable ||
		strings.HasPrefix(trigger, mib.DocsPnmCmDsConstDispTrigEnable+".") ||
		strings.HasPrefix(trigger, mib.DocsPnmCmDsOfdmRxMerFileEnable+".")
	stage := errors.New("capture start unconfirmed")
	if err == nil {
		ctx := c.Context
		// Keep the modem slot while an upload without a stop operation is pending.
		if !canStop {
			ctx = context.WithoutCancel(ctx)
		}
		data, fetchErr := tftp.FetchPNMFile(ctx, name)
		if fetchErr == nil {
			return data, nil
		}
		if ctx.Err() == nil {
			logging.Logger().Warn("capture upload failed", slog.Any("err", fetchErr))
		}
		stage = errors.New("capture file unavailable")
		if errors.Is(fetchErr, tftp.ErrTimeout) {
			stage = tftp.ErrTimeout
		}
	}
	if canStop {
		stopOwnedCapture(c, trigger, nameOID, name)
	}
	return nil, stage
}

func stopOwnedCapture(c *gosnmp.GoSNMP, trigger, nameOID, name string) {
	// A caller timeout must not prevent bounded cleanup of a capture already started.
	previous := c.Context
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	c.Context = ctx
	defer func() { c.Context = previous }()
	vars, err := snmp.SNMPBulkGet(c, []string{trigger, nameOID})
	if err != nil {
		return
	}
	running, _ := vars[0].Value.(int)
	current, _ := vars[1].Value.([]byte)
	if running != 1 || string(current) != name {
		return
	}
	err = snmp.SetOnce(c, trigger, 2)
	logging.Logger().Info("PNM stop attempted", slog.String("trigger", trigger), slog.String("filename", name), slog.Any("err", err))
}

type downstreamRow[T any] struct {
	IfIndex int    `json:"ifindex"`
	Error   string `json:"error,omitempty"`
	Data    *T     `json:"data"`
}

func downstreamCapture[T any](w http.ResponseWriter, r *http.Request, id, trigger, nameOID, prefix string, offset *int, parse func([]byte) (T, error)) {
	release, ok := acquirePnmCapture(id)
	if !ok {
		httpjson.Error(w, 503, errPnmCaptureBusy.Error())
		return
	}
	defer release()
	c, err := snmp.NewSNMPWriteClient(id, &config.Config.Default)
	if err != nil {
		httpjson.Failure(w, 502, "SNMP connection failed", err)
		return
	}
	defer c.Conn.Close()
	c.Context = r.Context()
	d, ready := pnmReady(c)
	if ready {
		d = discoverChannels(c, trigger, 2, "OFDM downstream")
	}
	if d.code != 200 {
		httpjson.Error(w, d.code, d.reason)
		return
	}
	rows := make([]downstreamRow[T], 0, len(d.ifIndexes))
	if len(d.ifIndexes) > 0 {
		ip, err := encodeIPv4Address(config.Config.DocsisToolkit.TFTPServer)
		if err != nil {
			httpjson.Failure(w, 500, "Invalid upload destination", err)
			return
		}
		for _, idx := range d.ifIndexes {
			if r.Context().Err() != nil {
				return
			}
			row := downstreamRow[T]{IfIndex: idx}
			if len(rows) > 0 && rows[len(rows)-1].Error != "" {
				if status, ok := pnmReady(c); !ok {
					row.Error = status.reason
					rows = append(rows, row)
					continue
				}
			}
			raw, err := uploadChannel(c, idx, ip, trigger, nameOID, prefix, offset)
			if err != nil {
				row.Error = err.Error()
			} else if data, err := parse(raw); err != nil {
				row.Error = "No usable capture: " + err.Error()
			} else {
				if m, ok := any(&data).(*OfdmRxMERData); ok {
					m.PlcBlockStartHz = plcBlockStart(c, idx, m)
				}
				row.Data = &data
			}
			rows = append(rows, row)
		}
	}
	response := map[string]any{"modem_id": id, "channels": rows}
	if d.reason != "" {
		response["unavailable"] = d.reason
	}
	if offset != nil {
		response["modulation_order_offset"] = *offset
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(response)
}
