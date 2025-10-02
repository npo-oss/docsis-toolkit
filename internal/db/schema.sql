-- Enable WAL mode for better performance
PRAGMA journal_mode=WAL;

-- Table for storing modem data
CREATE TABLE IF NOT EXISTS cmts_modems (
    cmts_hostname TEXT NOT NULL,
    cmts_cm_id INTEGER NOT NULL,
    cm_mac CHARACTER(12) PRIMARY KEY,
    cm_ip TEXT NOT NULL,
    cmts_md_if_index INTEGER NOT NULL,
    last_updated INTEGER NOT NULL
);
-- Table for storing interface indices from cmts
CREATE TABLE IF NOT EXISTS cmts_if_table (
    cmts_hostname TEXT NOT NULL,
    ifIndex INTEGER NOT NULL,
    ifName TEXT NOT NULL,
    ifAlias TEXT,
    last_updated INTEGER NOT NULL,
    PRIMARY KEY (cmts_hostname, ifIndex)
);
-- Table for storing downstream channel config from cmts
CREATE TABLE IF NOT EXISTS cmts_ds_ch_table (
    cmts_hostname TEXT NOT NULL,
    ifIndex INTEGER NOT NULL,
    ch_type INTEGER NOT NULL,
    ch_id INTEGER NOT NULL,
    freq INTEGER NOT NULL,
    width INTEGER NOT NULL,
    modulation INTEGER NOT NULL,
    last_updated INTEGER NOT NULL,
    PRIMARY KEY (cmts_hostname, ifIndex)
);
-- Table for storing downstream channel config from cmts
CREATE TABLE IF NOT EXISTS cmts_us_ch_table (
    cmts_hostname TEXT NOT NULL,
    ifIndex INTEGER NOT NULL,
    ch_type INTEGER NOT NULL,
    ch_id INTEGER NOT NULL,
    freq INTEGER NOT NULL,
    width INTEGER NOT NULL,
    rx_power INTEGER NOT NULL,
    mod_prof INTEGER NOT NULL,
    last_updated INTEGER NOT NULL,
    PRIMARY KEY (cmts_hostname, ifIndex)
);
-- Table for storing interface indices from cmts
CREATE TABLE IF NOT EXISTS cmts_us_ds_md_mapping (
    cmts_hostname TEXT NOT NULL,
    us_ifIndex INTEGER NOT NULL,
    ds_ifIndex INTEGER NOT NULL,
    md_ifIndex INTEGER NOT NULL,
    last_updated INTEGER NOT NULL,
    PRIMARY KEY (cmts_hostname, us_ifIndex, ds_ifIndex, md_ifIndex)
);

-- Table for storing modem sysDescr-derived fields (persisted metadata)
CREATE TABLE IF NOT EXISTS modem_sysdescr (
    cm_mac CHARACTER(12) PRIMARY KEY,
    sysdescr TEXT,
    vendor TEXT,
    model TEXT,
    hw_rev TEXT,
    sw_rev TEXT,
    last_updated INTEGER NOT NULL
);
