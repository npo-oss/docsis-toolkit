package cmts

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/npo-oss/docsis-toolkit/internal/db"
)

// CMTSModemTreeHandler returns all modems grouped by CMTS hostname and mac-domain.
func CMTSModemTreeHandler(w http.ResponseWriter, r *http.Request) {
	database, err := db.OpenReadDB("docsis-toolkit.db")
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to initialize database connection: %v", err), http.StatusInternalServerError)
		return
	}
	defer database.Close()

	queries := db.New(database)
	rows, err := queries.GetCmtsModemTree(r.Context())
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to retrieve modem tree: %v", err), http.StatusInternalServerError)
		return
	}

	response := buildModemTreeResponse(rows)

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(response); err != nil {
		http.Error(w, "Failed to encode response", http.StatusInternalServerError)
	}
}

type cmtsAggregate struct {
	hostname   string
	modemCount int
	domains    map[int64]*domainAggregate
}

type domainAggregate struct {
	node CMTSDomainNode
}

func buildModemTreeResponse(rows []db.GetCmtsModemTreeRow) CMTSModemTreeResponse {
	cmtsMap := make(map[string]*cmtsAggregate)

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

		domain.node.Modems = append(domain.node.Modems, CMTSDomainModem{Mac: strings.ToUpper(row.CmMac)})
		domain.node.ModemCount++
	}

	cmtsList := make([]CMTSTreeNode, 0, len(cmtsMap))
	for _, agg := range cmtsMap {
		domains := make([]CMTSDomainNode, 0, len(agg.domains))
		for _, domain := range agg.domains {
			sort.Slice(domain.node.Modems, func(i, j int) bool {
				return domain.node.Modems[i].Mac < domain.node.Modems[j].Mac
			})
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
	Mac string `json:"mac"`
}
