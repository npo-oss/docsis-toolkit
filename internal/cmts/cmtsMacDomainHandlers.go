package cmts

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"time"

	"github.com/npo-oss/docsis-toolkit/config"
	"github.com/npo-oss/docsis-toolkit/internal/db"
)

type MacDomain struct {
	IfIndex int64  `json:"ifIndex"`
	Name    string `json:"name"`
	Alias   string `json:"alias,omitempty"`
	Count   int64  `json:"modem_count"`
}

type MacDomainListResponse struct {
	CMTS       string      `json:"cmts"`
	MacDomains []MacDomain `json:"macdomains"`
}

// CMTSMacDomainListHandler returns mac-domain interfaces for a CMTS gathered from DB
func CMTSMacDomainListHandler(w http.ResponseWriter, r *http.Request, hostname string) {
	start := time.Now()
	config.LogDebug("macdomainlist: cmts=%s starting", hostname)
	database, err := db.OpenReadDB("docsis-toolkit.db")
	if err != nil {
		config.LogDebug("macdomainlist: cmts=%s db open error=%v", hostname, err)
		http.Error(w, fmt.Sprintf("Failed to open DB: %v", err), http.StatusInternalServerError)
		return
	}
	defer database.Close()

	queries := db.New(database)
	rows, err := queries.GetMacDomainsByCMTS(r.Context(), hostname)
	if err != nil {
		config.LogDebug("macdomainlist: cmts=%s query error=%v", hostname, err)
		http.Error(w, fmt.Sprintf("Failed to query mac-domains: %v", err), http.StatusInternalServerError)
		return
	}
	list := make([]MacDomain, 0, len(rows))
	for _, row := range rows {
		name := row.Ifname
		alias := ""
		if row.Ifalias.Valid {
			alias = row.Ifalias.String
		}
		list = append(list, MacDomain{
			IfIndex: row.Ifindex,
			Name:    name,
			Alias:   alias,
			Count:   row.ModemCount,
		})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	config.LogDebug("macdomainlist: cmts=%s domains=%d in %s", hostname, len(list), time.Since(start))

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(MacDomainListResponse{CMTS: hostname, MacDomains: list})
}

// CMTSModemListByDomainHandler returns modems for a specific mac-domain on a CMTS
func CMTSModemListByDomainHandler(w http.ResponseWriter, r *http.Request, hostname, macDomainName string) {
	start := time.Now()
	config.LogDebug("modemlist(domain): cmts=%s domain=%q starting", hostname, macDomainName)
	database, err := db.OpenReadDB("docsis-toolkit.db")
	if err != nil {
		config.LogDebug("modemlist(domain): cmts=%s domain=%q db open error=%v", hostname, macDomainName, err)
		http.Error(w, fmt.Sprintf("Failed to open DB: %v", err), http.StatusInternalServerError)
		return
	}
	defer database.Close()

	queries := db.New(database)
	rows, err := queries.GetModemsByCMTSAndMdName(r.Context(), db.GetModemsByCMTSAndMdNameParams{CmtsHostname: hostname, Ifname: macDomainName})
	if err != nil {
		config.LogDebug("modemlist(domain): cmts=%s domain=%q query error=%v", hostname, macDomainName, err)
		http.Error(w, fmt.Sprintf("Failed to query modems: %v", err), http.StatusInternalServerError)
		return
	}

	type modem struct {
		CMTS_CMID      int64  `json:"cmts_cm_id"`
		MacAddress     string `json:"cm_mac"`
		IpAddress      string `json:"cm_ip"`
		CMTS_MdIfIndex int64  `json:"cmts_md_ifindex"`
		CMTS_MdIfName  string `json:"cmts_md_if_name"`
	}

	var list []modem
	for _, mr := range rows {
		list = append(list, modem{
			CMTS_CMID:      mr.CmtsCmID,
			MacAddress:     mr.CmMac,
			IpAddress:      mr.CmIp,
			CMTS_MdIfIndex: mr.CmtsMdIfIndex,
			CMTS_MdIfName:  mr.CmtsMdIfName,
		})
	}
	config.LogDebug("modemlist(domain): cmts=%s domain=%q modems=%d in %s", hostname, macDomainName, len(list), time.Since(start))

	resp := struct {
		CMTS      string  `json:"cmts"`
		MacDomain string  `json:"macdomain"`
		Modems    []modem `json:"modems"`
	}{CMTS: hostname, MacDomain: macDomainName, Modems: list}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}
