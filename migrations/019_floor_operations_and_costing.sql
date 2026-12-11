-- Migration 019: Floor Operations (Cutting Marker/Entries, Branding Challans, Stitching, Finishing, Packing) & Costing Sheets

CREATE TABLE IF NOT EXISTS cutting_marker_entries (
    id TEXT PRIMARY KEY,
    order_no TEXT NOT NULL,
    cutter_name TEXT NOT NULL DEFAULT '',
    entry_kind TEXT NOT NULL DEFAULT 'CUTTING', -- 'MARKER_PALLA' | 'CUTTING'
    entry_date TEXT NOT NULL DEFAULT '',
    size_qtys_json TEXT NOT NULL DEFAULT '{}',
    total_pcs INTEGER NOT NULL DEFAULT 0,
    weight_kg REAL NOT NULL DEFAULT 0.0,
    per_pc_avg REAL NOT NULL DEFAULT 0.0,
    size TEXT NOT NULL DEFAULT '',
    qty_cut INTEGER NOT NULL DEFAULT 0,
    comment TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_cutting_marker_order ON cutting_marker_entries(order_no, created_at DESC);

CREATE TABLE IF NOT EXISTS branding_challans (
    id TEXT PRIMARY KEY,
    challan_no TEXT UNIQUE NOT NULL,
    challan_date TEXT NOT NULL,
    vendor_name TEXT NOT NULL,
    branding_type TEXT NOT NULL,
    order_no TEXT NOT NULL,
    items_json TEXT NOT NULL DEFAULT '[]',
    comment TEXT NOT NULL DEFAULT '',
    qc_comment TEXT NOT NULL DEFAULT '',
    rejected_qty INTEGER NOT NULL DEFAULT 0,
    rejection_reason TEXT NOT NULL DEFAULT '',
    vendor_debit_amount REAL NOT NULL DEFAULT 0.0,
    rework_qty INTEGER NOT NULL DEFAULT 0,
    rework_reason TEXT NOT NULL DEFAULT '',
    rework_price REAL NOT NULL DEFAULT 0.0,
    status TEXT NOT NULL DEFAULT 'OUT',
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_branding_challans_order ON branding_challans(order_no, created_at DESC);

CREATE TABLE IF NOT EXISTS stitching_records (
    id TEXT PRIMARY KEY,
    order_no TEXT NOT NULL,
    mode TEXT NOT NULL, -- 'FPCC' | 'JOBWORK_STITCH_TO_FINISH' | 'JOBWORK_CUT_TO_PACK'
    vendor_name TEXT NOT NULL DEFAULT '',
    gender TEXT NOT NULL DEFAULT '',
    size TEXT NOT NULL DEFAULT '',
    issued_qty INTEGER NOT NULL DEFAULT 0,
    received_qty INTEGER NOT NULL DEFAULT 0,
    rate REAL NOT NULL DEFAULT 0.0,
    out_date TEXT NOT NULL DEFAULT '',
    in_date TEXT NOT NULL DEFAULT '',
    notes TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_stitching_order ON stitching_records(order_no, created_at DESC);

CREATE TABLE IF NOT EXISTS finishing_records (
    id TEXT PRIMARY KEY,
    order_no TEXT NOT NULL,
    process_name TEXT NOT NULL,
    gender TEXT NOT NULL DEFAULT '',
    size TEXT NOT NULL DEFAULT '',
    finished_qty INTEGER NOT NULL DEFAULT 0,
    operator_name TEXT NOT NULL DEFAULT '',
    recorded_date TEXT NOT NULL DEFAULT '',
    notes TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_finishing_order ON finishing_records(order_no, created_at DESC);

CREATE TABLE IF NOT EXISTS packing_cartons (
    id TEXT PRIMARY KEY,
    order_no TEXT NOT NULL,
    carton_no TEXT NOT NULL,
    size_qty_json TEXT NOT NULL DEFAULT '[]',
    total_qty INTEGER NOT NULL DEFAULT 0,
    notes TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_packing_order ON packing_cartons(order_no, created_at DESC);

CREATE TABLE IF NOT EXISTS costing_sheets (
    id TEXT PRIMARY KEY,
    costing_date TEXT NOT NULL,
    sample_no TEXT NOT NULL DEFAULT '',
    client_name TEXT NOT NULL DEFAULT '',
    product_name TEXT NOT NULL DEFAULT '',
    product_description TEXT NOT NULL DEFAULT '',
    fabrics_json TEXT NOT NULL DEFAULT '[]',
    accessories_json TEXT NOT NULL DEFAULT '[]',
    cutting_cost REAL NOT NULL DEFAULT 0.0,
    machine_cost REAL NOT NULL DEFAULT 0.0,
    finishing_cost REAL NOT NULL DEFAULT 0.0,
    label_cost REAL NOT NULL DEFAULT 0.0,
    brandings_json TEXT NOT NULL DEFAULT '[]',
    rejection_pct REAL NOT NULL DEFAULT 5.0,
    production_cost REAL NOT NULL DEFAULT 0.0,
    suggested_mrp REAL NOT NULL DEFAULT 0.0,
    final_mrp REAL NOT NULL DEFAULT 0.0,
    gst_pct REAL NOT NULL DEFAULT 5.0,
    selling_price REAL NOT NULL DEFAULT 0.0,
    profit_rs REAL NOT NULL DEFAULT 0.0,
    profit_pct REAL NOT NULL DEFAULT 0.0,
    customer_price REAL NOT NULL DEFAULT 0.0,
    customer_branding_cost REAL NOT NULL DEFAULT 0.0,
    customer_profit_rs REAL NOT NULL DEFAULT 0.0,
    customer_profit_pct REAL NOT NULL DEFAULT 0.0,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_costing_updated ON costing_sheets(updated_at DESC);
