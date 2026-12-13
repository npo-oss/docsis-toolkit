package modem

import (
	"errors"
	"net"
	"sync"
)

// pnmCaptures holds the modems with a PNM capture (pre-EQ, constellation, RxMER, spectrum) running in
// this process. DOCS-PNM-MIB runs one test at a time and all captures share the bulk-upload settings,
// so a second capture would disturb the first. External PNM managers are outside this guard.
var pnmCaptures sync.Map

var errPnmCaptureBusy = errors.New("another PNM capture is running on this modem, try again when it has finished")

// acquirePnmCapture claims the modem for one capture; ok is false while another capture holds it.
// Call release (usually via defer) when the capture has ended, including its TFTP wait.
// shortcut: keyed by address, so the IPv4 and IPv6 address of one modem are two keys; key by MAC if both are used.
func acquirePnmCapture(modem string) (release func(), ok bool) {
	key := modem
	if ip := net.ParseIP(modem); ip != nil {
		key = ip.String()
	}
	if _, busy := pnmCaptures.LoadOrStore(key, struct{}{}); busy {
		return nil, false
	}
	return func() { pnmCaptures.Delete(key) }, true
}
