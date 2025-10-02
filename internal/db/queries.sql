-- name: InsertOrUpdateModem :exec
INSERT INTO cmts_modems (cm_mac, cmts_hostname, cmts_cm_id, cm_ip, cmts_md_if_index, last_updated)
VALUES (?, ?, ?, ?, ?, strftime('%s', 'now'))
ON CONFLICT(cm_mac) DO UPDATE SET
    cmts_hostname = excluded.cmts_hostname,
    cmts_cm_id = excluded.cmts_cm_id,
    cm_ip = excluded.cm_ip,
    cmts_md_if_index = excluded.cmts_md_if_index,
    last_updated = strftime('%s', 'now');

-- name: GetAllModemsByCMTS :many
SELECT cmts_cm_id, cmts_md_if_index, cm_mac, cm_ip
FROM cmts_modems
WHERE cmts_hostname = ?;

-- name: GetAllModemsByCMTSWithMdName :many
SELECT 
    cm.cmts_hostname,
    cm.cmts_cm_id,
    cm.cm_mac,
    cm.cm_ip,
    cm.cmts_md_if_index,
    it.ifName AS "cmts_md_if_name"
FROM cmts_modems cm
JOIN cmts_if_table it 
    ON cm.cmts_hostname = it.cmts_hostname 
    AND cm.cmts_md_if_index = it.ifIndex
WHERE cm.cmts_hostname = ?;

-- name: GetModemByCMTSAndID :one
SELECT cmts_cm_id, cmts_md_if_index, cm_mac, cm_ip
FROM cmts_modems
WHERE cmts_hostname = ? AND cmts_cm_id = ?;
-- name: GetModemIPByMac :one
SELECT cm_ip
FROM cmts_modems
WHERE cm_mac = ?;
-- name: GetModemMacByIP :one
SELECT cm_mac
FROM cmts_modems
WHERE cm_ip = ?;
-- name: GetModemByCmIpWithMdName :one
SELECT 
    cm.cmts_hostname,
    cm.cmts_cm_id,
    cm.cm_mac,
    cm.cmts_md_if_index,
    it.ifName AS "cmts_md_if_name"
FROM cmts_modems cm
JOIN cmts_if_table it 
    ON cm.cmts_hostname = it.cmts_hostname 
    AND cm.cmts_md_if_index = it.ifIndex
WHERE cm_ip = ?;;
-- name: GetModemCmIdByCmIp :one
SELECT 
    cm.cmts_hostname,
    cm.cmts_cm_id
FROM cmts_modems cm
WHERE cm_ip = ?;

-- name: GetUsDataByCmtsAndIfIndex :one
SELECT 
    us.freq,
    us.mod_prof,
    us.rx_power,
    us.width
FROM cmts_us_ch_table us
WHERE 
    cmts_hostname = ? AND
    ifIndex = ?;

-- name: InsertOrUpdateIfTable :exec
INSERT INTO cmts_if_table (cmts_hostname, ifIndex, ifName, ifAlias, last_updated)
VALUES (?, ?, ?, ?, strftime('%s', 'now'))
ON CONFLICT(cmts_hostname, ifIndex) DO UPDATE SET
    ifName = excluded.ifName,
    ifAlias = excluded.ifAlias,
    last_updated = strftime('%s', 'now');
-- name: InsertOrUpdateDsChannelTable :exec
INSERT INTO cmts_ds_ch_table (cmts_hostname, ifIndex, ch_id, ch_type, freq, width, modulation, last_updated)
VALUES (?, ?, ?, ?, ?, ?, ?, strftime('%s', 'now'))
ON CONFLICT(cmts_hostname, ifIndex) DO UPDATE SET
    ch_type    = excluded.ch_type,
    ch_id    = excluded.ch_id,
    freq       = excluded.freq,
    width      = excluded.width,
    modulation = excluded.modulation,
    last_updated = strftime('%s', 'now');
-- name: InsertOrUpdateUsChannelTable :exec
INSERT INTO cmts_us_ch_table (cmts_hostname, ifIndex, ch_id, ch_type, freq, width, rx_power, mod_prof, last_updated)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, strftime('%s', 'now'))
ON CONFLICT(cmts_hostname, ifIndex) DO UPDATE SET
    ch_type    = excluded.ch_type,
    ch_id    = excluded.ch_id,
    freq       = excluded.freq,
    width      = excluded.width,
    rx_power      = excluded.rx_power,
    mod_prof = excluded.mod_prof,
    last_updated = strftime('%s', 'now');
-- name: InsertOrUpdateChannelMappingTable :exec
INSERT INTO cmts_us_ds_md_mapping (cmts_hostname, us_ifIndex, ds_ifIndex, md_ifIndex, last_updated)
VALUES (?, ?, ?, ?, strftime('%s', 'now'))
ON CONFLICT(cmts_hostname, us_ifIndex, ds_ifIndex, md_ifIndex) DO UPDATE SET
    last_updated = strftime('%s', 'now');

-- name: GetCmtsModemTree :many
SELECT
    cm.cmts_hostname,
    cm.cmts_md_if_index,
    cm.cm_mac,
    it.ifName,
    it.ifAlias
FROM cmts_modems cm
LEFT JOIN cmts_if_table it
    ON cm.cmts_hostname = it.cmts_hostname
    AND cm.cmts_md_if_index = it.ifIndex
ORDER BY cm.cmts_hostname, cm.cmts_md_if_index, cm.cm_mac;

-- name: GetCmtsModemTreeByCMTS :many
SELECT
    cm.cmts_hostname,
    cm.cmts_md_if_index,
    cm.cm_mac,
    it.ifName,
    it.ifAlias
FROM cmts_modems cm
LEFT JOIN cmts_if_table it
    ON cm.cmts_hostname = it.cmts_hostname
    AND cm.cmts_md_if_index = it.ifIndex
WHERE cm.cmts_hostname = ?
ORDER BY cm.cmts_hostname, cm.cmts_md_if_index, cm.cm_mac;

-- name: GetMacDomainsByCMTS :many
SELECT
    it.ifIndex,
    it.ifName,
    it.ifAlias,
    COUNT(cm.cm_mac) AS modem_count
FROM cmts_if_table it
JOIN cmts_modems cm
    ON cm.cmts_hostname = it.cmts_hostname
    AND cm.cmts_md_if_index = it.ifIndex
WHERE it.cmts_hostname = ?
GROUP BY it.ifIndex, it.ifName, it.ifAlias
ORDER BY it.ifName;

-- name: GetModemsByCMTSAndMdName :many
SELECT
    cm.cmts_cm_id,
    cm.cm_mac,
    cm.cm_ip,
    cm.cmts_md_if_index,
    it.ifName AS "cmts_md_if_name"
FROM cmts_modems cm
JOIN cmts_if_table it
  ON cm.cmts_hostname = it.cmts_hostname
  AND cm.cmts_md_if_index = it.ifIndex
WHERE cm.cmts_hostname = ? AND it.ifName = ?
ORDER BY cm.cm_mac;
-- Aggregated domain summary across all CMTS
-- name: GetCmtsDomainSummaryAll :many
SELECT
    cm.cmts_hostname,
    it.ifIndex,
    it.ifName,
    it.ifAlias,
    COUNT(cm.cm_mac) AS modem_count
FROM cmts_modems cm
JOIN cmts_if_table it
  ON cm.cmts_hostname = it.cmts_hostname
  AND cm.cmts_md_if_index = it.ifIndex
GROUP BY cm.cmts_hostname, it.ifIndex, it.ifName, it.ifAlias
ORDER BY cm.cmts_hostname, it.ifName, it.ifIndex;

-- name: DeleteStaleIfEntries :exec
DELETE FROM cmts_if_table WHERE last_updated < ?;

-- name: DeleteStaleModems :exec
DELETE FROM cmts_modems WHERE last_updated < ?;

-- name: DeleteOrphanedModemSysDescr :exec
DELETE FROM modem_sysdescr
WHERE cm_mac NOT IN (SELECT cm_mac FROM cmts_modems);

-- name: InsertOrUpdateModemSysDescr :exec
INSERT INTO modem_sysdescr (cm_mac, sysdescr, vendor, model, hw_rev, sw_rev, last_updated)
VALUES (?, ?, ?, ?, ?, ?, strftime('%s','now'))
ON CONFLICT(cm_mac) DO UPDATE SET
  sysdescr = excluded.sysdescr,
  vendor = excluded.vendor,
  model = excluded.model,
  hw_rev = excluded.hw_rev,
  sw_rev = excluded.sw_rev,
  last_updated = strftime('%s','now');

-- name: GetAllModemsMacAndIP :many
SELECT cm_mac, cm_ip FROM cmts_modems;

-- name: GetModemSysDescrByMacs :many
SELECT cm_mac, vendor, model, hw_rev, sw_rev
FROM modem_sysdescr
WHERE cm_mac IN (sqlc.slice('macs'));
