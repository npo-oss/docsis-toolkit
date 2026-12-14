package cmts

import (
	"encoding/json"
	"net/http"
	"sort"
	"time"

	"github.com/npo-oss/docsis-toolkit/config"
	"github.com/npo-oss/docsis-toolkit/internal/db"
	"github.com/npo-oss/docsis-toolkit/internal/httpjson"
)

type MacDomain struct {
	IfIndex int64  `json:"ifindex"`
	Name    string `json:"name"`
	Alias   string `json:"alias,omitempty"`
	Count   int64  `json:"modem_count"`
}

type MacDomainListResponse struct {
	CMTS       string      `json:"cmts"`
	MacDomains []MacDomain `json:"mac_domains"`
}

// CMTSMacDomainListHandler returns mac-domain interfaces for a CMTS gathered from DB
func CMTSMacDomainListHandler(w http.ResponseWriter, r *http.Request, hostname string) {
	start := time.Now()
	config.LogDebug("macdomainlist: cmts=%s starting", hostname)
	database, err := db.OpenReadDB("docsis-toolkit.db")
	if err != nil {
		config.LogDebug("macdomainlist: cmts=%s db open error=%v", hostname, err)
		httpjson.Failure(w, 500, "Failed to open DB", err)
		return
	}
	defer database.Close()

	queries := db.New(database)
	rows, err := queries.GetMacDomainsByCMTS(r.Context(), hostname)
	if err != nil {
		config.LogDebug("macdomainlist: cmts=%s query error=%v", hostname, err)
		httpjson.Failure(w, 500, "Failed to query mac-domains", err)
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
