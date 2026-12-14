package cmts

import (
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json/v2"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/npo-oss/docsis-toolkit/config"
	"github.com/npo-oss/docsis-toolkit/internal/db"
	"github.com/npo-oss/docsis-toolkit/internal/httpjson"
)

// CMTSModemTreeHandler returns modems grouped by CMTS hostname and mac-domain.
//
// Query parameters:
// - cmts (optional): hostname to restrict the tree to a single CMTS.
// - domain (optional): mac-domain interface name (ifName). Requires `cmts`.
//
// Examples:
// - GET /api/v1/cmts/modem-tree
// - GET /api/v1/cmts/modem-tree?cmts=hostname.xyz
// - GET /api/v1/cmts/modem-tree?cmts=hostname.xyz&domain=Md123:123/0.0
func CMTSModemTreeHandler(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		httpjson.Error(w, 400, "Invalid filter")
		return
	}
	for key, vals := range q {
		if len(vals) != 1 || strings.TrimSpace(vals[0]) == "" || (key != "cmts" && key != "domain" && key != "modems") {
			httpjson.Error(w, 400, "Invalid modem-tree filter")
			return
		}
	}
	cmtsHostname := strings.TrimSpace(q.Get("cmts"))
	mdName := strings.TrimSpace(q.Get("domain"))
	includeModems := mdName != ""
	if q.Has("modems") {
		includeModems, err = strconv.ParseBool(q.Get("modems"))
		if err != nil || (!includeModems && mdName != "") {
			httpjson.Error(w, 400, "Invalid modems filter")
			return
		}
	}
	if cmtsHostname == "" && mdName != "" {
		httpjson.Error(w, http.StatusBadRequest, "missing required 'cmts' when 'domain' is provided")
		return
	}
	config.LogDebug("modem-tree: start cmts=%q domain=%q modems=%v", cmtsHostname, mdName, includeModems)

	database, err := db.OpenReadDB("docsis-toolkit.db")
	if err != nil {
		config.LogDebug("modem-tree: db open error=%v", err)
		httpjson.Failure(w, 500, "Failed to initialize database connection", err)
		return
	}
	defer database.Close()

	queries := db.New(database)

	var response CMTSModemTreeResponse
	switch {
	case cmtsHostname == "" && !includeModems:
		// Summary across all CMTS without modem lists
		rows, err := queries.GetCmtsDomainSummaryAll(r.Context())
		if err != nil {
			config.LogDebug("modem-tree: summary-all query error=%v", err)
			httpjson.Failure(w, 500, "Failed to retrieve domain summary", err)
			return
		}
		response = buildSummaryTreeAll(rows)
	case cmtsHostname == "" && includeModems:
		// Full tree (potentially huge)
		rows, err := queries.GetCmtsModemTree(r.Context())
		if err != nil {
			config.LogDebug("modem-tree: query error=%v", err)
			httpjson.Failure(w, 500, "Failed to retrieve modem tree", err)
			return
		}
		response = buildModemTreeResponse(rows, true)
	case cmtsHostname != "" && mdName == "" && !includeModems:
		// Summary for a single CMTS
		rows, err := queries.GetMacDomainsByCMTS(r.Context(), cmtsHostname)
		if err != nil {
			config.LogDebug("modem-tree: cmts=%s summary query error=%v", cmtsHostname, err)
			httpjson.Failure(w, 500, "Failed to retrieve domain summary for CMTS", err)
			return
		}
		response = buildSummaryTreeForCMTS(cmtsHostname, rows)
	case cmtsHostname != "" && mdName == "" && includeModems:
		// Full tree for a single CMTS
		rows, err := queries.GetCmtsModemTreeByCMTS(r.Context(), cmtsHostname)
		if err != nil {
			config.LogDebug("modem-tree: cmts=%s query error=%v", cmtsHostname, err)
			httpjson.Failure(w, 500, "Failed to retrieve modem tree for CMTS", err)
			return
		}
		response = buildModemTreeResponse(convertTreeRows(rows), true)
	default:
		// Filter by CMTS and mac-domain name
		rows, err := queries.GetModemsByCMTSAndMdName(r.Context(), db.GetModemsByCMTSAndMdNameParams{CmtsHostname: cmtsHostname, Ifname: mdName})
		if err != nil {
			config.LogDebug("modem-tree: cmts=%s domain=%q query error=%v", cmtsHostname, mdName, err)
			httpjson.Failure(w, 500, "Failed to retrieve modems for domain", err)
			return
		}
		// Build a minimal tree from the domain-filtered set
		dn := CMTSDomainNode{IfIndex: 0, Name: mdName}
		var mdIfIndex int64
		macs := make([]string, 0, len(rows))
		for _, r := range rows {
			mac := strings.ToUpper(r.CmMac)
			dn.Modems = append(dn.Modems, CMTSDomainModem{Mac: mac})
			dn.ModemCount++
			mdIfIndex = r.CmtsMdIfIndex
			macs = append(macs, mac)
		}
		dn.IfIndex = mdIfIndex

		// Enrich with sysDescr-derived fields via sqlc for this domain
		if len(macs) > 0 {
			if msdRows, err := queries.GetModemSysDescrByMacs(r.Context(), macs); err == nil {
				md := make(map[string]struct{ hw, vendor, sw, model string }, len(msdRows))
				for _, rr := range msdRows {
					var hw, vendor, sw, model string
					if rr.HwRev.Valid {
						hw = rr.HwRev.String
					}
					if rr.Vendor.Valid {
						vendor = rr.Vendor.String
					}
					if rr.SwRev.Valid {
						sw = rr.SwRev.String
					}
					if rr.Model.Valid {
						model = rr.Model.String
					}
					md[strings.ToUpper(rr.CmMac)] = struct{ hw, vendor, sw, model string }{hw: hw, vendor: vendor, sw: sw, model: model}
				}
				for i := range dn.Modems {
					if d, ok := md[dn.Modems[i].Mac]; ok {
						dn.Modems[i].HWRev = d.hw
						dn.Modems[i].Vendor = d.vendor
						dn.Modems[i].SWRev = d.sw
						dn.Modems[i].Model = d.model
					}
				}
			}
		}
		cn := CMTSTreeNode{Hostname: cmtsHostname, ModemCount: dn.ModemCount, Domains: []CMTSDomainNode{dn}}
		response = CMTSModemTreeResponse{CMTS: []CMTSTreeNode{cn}}
	}

	// Summarize
	totalCMTS := len(response.CMTS)
	totalDomains := 0
	totalModems := 0
	for _, n := range response.CMTS {
		totalDomains += len(n.Domains)
		totalModems += n.ModemCount
	}
	config.LogDebug("modem-tree: done cmts=%d domains=%d modems=%d in %s", totalCMTS, totalDomains, totalModems, time.Since(start))

	w.Header().Set("Content-Type", "application/json")
	for _, node := range response.CMTS {
		for _, domain := range node.Domains {
			for i, m := range domain.Modems {
				if b, err := hex.DecodeString(m.Mac); err == nil && len(b) == 6 {
					domain.Modems[i].Mac = strings.ToUpper(net.HardwareAddr(b).String())
				}
			}
		}
	}
	if err := json.MarshalWrite(w, response); err != nil {
		httpjson.Error(w, http.StatusInternalServerError, "Failed to encode response")
	}
}

// convertTreeRows adapts the CMTS-only query rows to the generic tree row type
func convertTreeRows(rows []db.GetCmtsModemTreeByCMTSRow) []db.GetCmtsModemTreeRow {
	out := make([]db.GetCmtsModemTreeRow, 0, len(rows))
	for _, r := range rows {
		// Direct type conversion: structs have identical fields
		out = append(out, db.GetCmtsModemTreeRow(r))
	}
	return out
}

// buildSummaryTreeAll constructs a tree from aggregated domain rows across all CMTS
func buildSummaryTreeAll(rows []db.GetCmtsDomainSummaryAllRow) CMTSModemTreeResponse {
	byCMTS := map[string]*cmtsAggregate{}
	for _, r := range rows {
		agg := byCMTS[r.CmtsHostname]
		if agg == nil {
			agg = &cmtsAggregate{hostname: r.CmtsHostname, domains: make(map[int64]*domainAggregate)}
			byCMTS[r.CmtsHostname] = agg
		}
		d := agg.domains[r.Ifindex]
		if d == nil {
			// wrap ifName into sql.NullString for reuse
			ns := sql.NullString{String: r.Ifname, Valid: r.Ifname != ""}
			name := normalizeInterfaceName(r.Ifindex, ns)
			alias := ""
			if r.Ifalias.Valid {
				alias = strings.TrimSpace(r.Ifalias.String)
			}
			d = &domainAggregate{node: CMTSDomainNode{IfIndex: r.Ifindex, Name: name, Alias: alias}}
			agg.domains[r.Ifindex] = d
		}
		d.node.ModemCount = int(r.ModemCount)
		agg.modemCount += int(r.ModemCount)
	}
	out := make([]CMTSTreeNode, 0, len(byCMTS))
	for _, agg := range byCMTS {
		domains := make([]CMTSDomainNode, 0, len(agg.domains))
		for _, d := range agg.domains {
			domains = append(domains, d.node)
		}
		sort.Slice(domains, func(i, j int) bool {
			if domains[i].Name == domains[j].Name {
				return domains[i].IfIndex < domains[j].IfIndex
			}
			return domains[i].Name < domains[j].Name
		})
		out = append(out, CMTSTreeNode{Hostname: agg.hostname, ModemCount: agg.modemCount, Domains: domains})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Hostname < out[j].Hostname })
	return CMTSModemTreeResponse{CMTS: out}
}

// buildSummaryTreeForCMTS constructs a single-CMTS tree from aggregated domain rows
func buildSummaryTreeForCMTS(hostname string, rows []db.GetMacDomainsByCMTSRow) CMTSModemTreeResponse {
	domains := make([]CMTSDomainNode, 0, len(rows))
	total := 0
	for _, r := range rows {
		alias := ""
		if r.Ifalias.Valid {
			alias = strings.TrimSpace(r.Ifalias.String)
		}
		domains = append(domains, CMTSDomainNode{
			IfIndex:    r.Ifindex,
			Name:       r.Ifname,
			Alias:      alias,
			ModemCount: int(r.ModemCount),
		})
		total += int(r.ModemCount)
	}
	sort.Slice(domains, func(i, j int) bool {
		if domains[i].Name == domains[j].Name {
			return domains[i].IfIndex < domains[j].IfIndex
		}
		return domains[i].Name < domains[j].Name
	})
	return CMTSModemTreeResponse{CMTS: []CMTSTreeNode{{Hostname: hostname, ModemCount: total, Domains: domains}}}
}

type cmtsAggregate struct {
	hostname   string
	modemCount int
	domains    map[int64]*domainAggregate
}

type domainAggregate struct {
	node CMTSDomainNode
}

func buildModemTreeResponse(rows []db.GetCmtsModemTreeRow, includeModems bool) CMTSModemTreeResponse {
	cmtsMap := make(map[string]*cmtsAggregate)
	// collect macs for enrichment
	macs := make([]string, 0, len(rows))

	for _, row := range rows {
		agg := cmtsMap[row.CmtsHostname]
		if agg == nil {
			agg = &cmtsAggregate{
				hostname: row.CmtsHostname,
				domains:  make(map[int64]*domainAggregate),
			}
			cmtsMap[row.CmtsHostname] = agg
		}
		agg.modemCount++

		domain := agg.domains[row.CmtsMdIfIndex]
		if domain == nil {
			domain = &domainAggregate{
				node: CMTSDomainNode{
					IfIndex: row.CmtsMdIfIndex,
					Name:    normalizeInterfaceName(row.CmtsMdIfIndex, row.Ifname),
				},
			}
			if row.Ifalias.Valid {
				alias := strings.TrimSpace(row.Ifalias.String)
				if alias != "" {
					domain.node.Alias = alias
				}
			}
			agg.domains[row.CmtsMdIfIndex] = domain
		}

		if includeModems {
			macUpper := strings.ToUpper(row.CmMac)
			domain.node.Modems = append(domain.node.Modems, CMTSDomainModem{Mac: macUpper})
			macs = append(macs, macUpper)
		}
		domain.node.ModemCount++
	}

	// Enrich with sysDescr-derived fields if requested via sqlc
	if includeModems && len(macs) > 0 {
		if database, err := db.OpenReadDB("docsis-toolkit.db"); err == nil {
			defer database.Close()
			queries := db.New(database)
			msdRows, err := queries.GetModemSysDescrByMacs(context.Background(), macs)
			if err == nil {
				md := make(map[string]struct{ hw, vendor, sw, model string }, len(msdRows))
				for _, r := range msdRows {
					var hw, vendor, sw, model string
					if r.HwRev.Valid {
						hw = r.HwRev.String
					}
					if r.Vendor.Valid {
						vendor = r.Vendor.String
					}
					if r.SwRev.Valid {
						sw = r.SwRev.String
					}
					if r.Model.Valid {
						model = r.Model.String
					}
					md[strings.ToUpper(r.CmMac)] = struct{ hw, vendor, sw, model string }{hw: hw, vendor: vendor, sw: sw, model: model}
				}
				for _, agg := range cmtsMap {
					for _, dn := range agg.domains {
						for i := range dn.node.Modems {
							if d, ok := md[dn.node.Modems[i].Mac]; ok {
								dn.node.Modems[i].HWRev = d.hw
								dn.node.Modems[i].Vendor = d.vendor
								dn.node.Modems[i].SWRev = d.sw
								dn.node.Modems[i].Model = d.model
							}
						}
					}
				}
			}
		}
	}

	cmtsList := make([]CMTSTreeNode, 0, len(cmtsMap))
	for _, agg := range cmtsMap {
		domains := make([]CMTSDomainNode, 0, len(agg.domains))
		for _, domain := range agg.domains {
			if includeModems {
				sort.Slice(domain.node.Modems, func(i, j int) bool {
					return domain.node.Modems[i].Mac < domain.node.Modems[j].Mac
				})
			}
			domains = append(domains, domain.node)
		}
		sort.Slice(domains, func(i, j int) bool {
			if domains[i].Name == domains[j].Name {
				return domains[i].IfIndex < domains[j].IfIndex
			}
			return domains[i].Name < domains[j].Name
		})

		cmtsList = append(cmtsList, CMTSTreeNode{
			Hostname:   agg.hostname,
			ModemCount: agg.modemCount,
			Domains:    domains,
		})
	}

	sort.Slice(cmtsList, func(i, j int) bool {
		return cmtsList[i].Hostname < cmtsList[j].Hostname
	})

	return CMTSModemTreeResponse{CMTS: cmtsList}
}

func normalizeInterfaceName(ifIndex int64, name sql.NullString) string {
	if name.Valid {
		trimmed := strings.TrimSpace(name.String)
		if trimmed != "" {
			return trimmed
		}
	}
	return fmt.Sprintf("Mac-Domain %s", strconv.FormatInt(ifIndex, 10))
}

// CMTSModemTreeResponse describes the JSON payload returned to the frontend.
type CMTSModemTreeResponse struct {
	CMTS []CMTSTreeNode `json:"cmts"`
}

// CMTSTreeNode groups mac-domains for a single CMTS host.
type CMTSTreeNode struct {
	Hostname   string           `json:"hostname"`
	ModemCount int              `json:"modem_count"`
	Domains    []CMTSDomainNode `json:"domains"`
}

// CMTSDomainNode summarises one mac-domain interface and its modems.
type CMTSDomainNode struct {
	IfIndex    int64             `json:"ifindex"`
	Name       string            `json:"name"`
	Alias      string            `json:"alias,omitempty"`
	ModemCount int               `json:"modem_count"`
	Modems     []CMTSDomainModem `json:"modems"`
}

// CMTSDomainModem represents a single modem entry within a mac-domain.
type CMTSDomainModem struct {
	Mac    string `json:"mac"`
	HWRev  string `json:"hw_rev,omitempty"`
	Vendor string `json:"vendor,omitempty"`
	SWRev  string `json:"docs_dev_sw_current_vers,omitempty"`
	Model  string `json:"model,omitempty"`
}
