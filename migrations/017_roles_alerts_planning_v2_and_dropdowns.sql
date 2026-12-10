-- Migration 017: Roles & Rights, Order Edit Alerts, Simpler Planning & Daily Plan, Product-Level GST, Engraving & Production Vendors

-- 1. Master Dropdown Updates (Engraving + Production Vendors)
INSERT INTO master_items (id, category, code, display_name, meta_json, created_at) VALUES
('mi_branding_engraving', 'branding_type', 'ENGRAVING', 'Engraving', '{"source":"excel_inward_dropdowns"}', strftime('%s','now'))
ON CONFLICT(category, code) DO UPDATE SET display_name = excluded.display_name, meta_json = excluded.meta_json;

INSERT INTO master_items (id, category, code, display_name, meta_json, created_at) VALUES
('mi_pv_cut_vishwa',  'production_vendor', 'CUT_FPCC_VISHWA', 'FPCC Vishwa',    '{"stage":"Cutting","source":"excel_production_vendors"}', strftime('%s','now')),
('mi_pv_cut_fpcc2',   'production_vendor', 'CUT_FPCC_2',      'FPCC-2',         '{"stage":"Cutting","source":"excel_production_vendors"}', strftime('%s','now')),
('mi_pv_cut_nirbhay', 'production_vendor', 'CUT_NIRBHAY',     'Nirbhay',        '{"stage":"Cutting","source":"excel_production_vendors"}', strftime('%s','now')),
('mi_pv_cut_mane',    'production_vendor', 'CUT_MANE',        'Mane',           '{"stage":"Cutting","source":"excel_production_vendors"}', strftime('%s','now')),

('mi_pv_mac_fpcc1',   'production_vendor', 'MAC_FPCC1',       'FPCC1',          '{"stage":"Machine","source":"excel_production_vendors"}', strftime('%s','now')),
('mi_pv_mac_fpcc2',   'production_vendor', 'MAC_FPCC2',       'FPCC2',          '{"stage":"Machine","source":"excel_production_vendors"}', strftime('%s','now')),
('mi_pv_mac_rahul',   'production_vendor', 'MAC_RAHUL',       'Rahul',          '{"stage":"Machine","source":"excel_production_vendors"}', strftime('%s','now')),
('mi_pv_mac_edass',   'production_vendor', 'MAC_EDASS',       'Edass',          '{"stage":"Machine","source":"excel_production_vendors"}', strftime('%s','now')),
('mi_pv_mac_praja',   'production_vendor', 'MAC_PRAJAPATI',   'Prajapati',      '{"stage":"Machine","source":"excel_production_vendors"}', strftime('%s','now')),
('mi_pv_mac_vasai',   'production_vendor', 'MAC_VASAI_VINAY', 'Vasai Vinay',    '{"stage":"Machine","source":"excel_production_vendors"}', strftime('%s','now')),
('mi_pv_mac_anil',    'production_vendor', 'MAC_ANIL_VASI',   'Anil Vasi',      '{"stage":"Machine","source":"excel_production_vendors"}', strftime('%s','now')),
('mi_pv_mac_aditya',  'production_vendor', 'MAC_ADITYA',      'Aditya impex',   '{"stage":"Machine","source":"excel_production_vendors"}', strftime('%s','now')),
('mi_pv_mac_dixit',   'production_vendor', 'MAC_DIXIT',       'Dixit Delhi',    '{"stage":"Machine","source":"excel_production_vendors"}', strftime('%s','now')),

('mi_pv_emb_magic',   'production_vendor', 'EMB_MAGIC',       'Magic-Sandeep',  '{"stage":"Embroidery","source":"excel_production_vendors"}', strftime('%s','now')),
('mi_pv_emb_ruki',    'production_vendor', 'EMB_RUKI',        'Ruki-Somanth',   '{"stage":"Embroidery","source":"excel_production_vendors"}', strftime('%s','now')),

('mi_pv_prt_modgi',   'production_vendor', 'PRT_MODGI',       'Modgi',          '{"stage":"Printing","source":"excel_production_vendors"}', strftime('%s','now')),
('mi_pv_prt_sonali',  'production_vendor', 'PRT_SONALI',      'Sonali Prints',  '{"stage":"Printing","source":"excel_production_vendors"}', strftime('%s','now')),
('mi_pv_prt_yadav',   'production_vendor', 'PRT_YADAV',       'Yadav',          '{"stage":"Printing","source":"excel_production_vendors"}', strftime('%s','now'))
ON CONFLICT(category, code) DO UPDATE SET display_name = excluded.display_name, meta_json = excluded.meta_json;

-- 2. Product-level GST & Measurement Chart Acceptance on Order Items
ALTER TABLE order_items ADD COLUMN tax_rate REAL NOT NULL DEFAULT 0.0;
ALTER TABLE order_items ADD COLUMN measurement_chart_accepted INTEGER NOT NULL DEFAULT 0;
ALTER TABLE order_items ADD COLUMN measurement_chart_comment TEXT NOT NULL DEFAULT '';

-- 3. Explicit Master Product Sheet Fields for Autopopulation
ALTER TABLE master_products ADD COLUMN measurement_chart_no TEXT NOT NULL DEFAULT '';
ALTER TABLE master_products ADD COLUMN fabric_name TEXT NOT NULL DEFAULT '';
ALTER TABLE master_products ADD COLUMN fabric_2 TEXT NOT NULL DEFAULT '';
ALTER TABLE master_products ADD COLUMN gsm TEXT NOT NULL DEFAULT '';
ALTER TABLE master_products ADD COLUMN pharma_no TEXT NOT NULL DEFAULT '';
ALTER TABLE master_products ADD COLUMN color TEXT NOT NULL DEFAULT '';

-- 4. Roles & Rights (Arjav Notes - Roles and rights .csv)
CREATE TABLE IF NOT EXISTS user_roles (
    email TEXT PRIMARY KEY,
    role_name TEXT NOT NULL DEFAULT 'staff',
    order_view TEXT NOT NULL DEFAULT 'all fields',
    can_order_entry INTEGER NOT NULL DEFAULT 0,
    can_order_edit INTEGER NOT NULL DEFAULT 0,
    receives_edit_message INTEGER NOT NULL DEFAULT 1,
    is_master INTEGER NOT NULL DEFAULT 0
);

INSERT INTO user_roles (email, role_name, order_view, can_order_entry, can_order_edit, receives_edit_message, is_master) VALUES
('rimpy@firstpromotional.com',        'Admin / Management', 'all fields',               1, 1, 1, 0),
('sohail@firstpromotional.com',       'Admin / Management', 'all fields',               1, 1, 1, 0),
('kanwal@firstpromotional.com',       'Sales Lead',         'all fields',               1, 0, 1, 0),
('gm@firstpromotional.com',           'General Manager',    'all fields',               1, 1, 1, 0),
('gm@firstprmotional.com',            'General Manager',    'all fields',               1, 1, 1, 0),
('quality@firstpromotional.com',      'Quality',            'no price and client info', 0, 0, 1, 0),
('merchandiser@firstpromotional.com', 'Merchandiser',       'no price and client info', 1, 1, 1, 0),
('production@firstpromotional.com',   'Production',         'no price and client info', 0, 0, 1, 0),
('sales@firstpromotional.com',        'Sales',              'all fields',               1, 1, 1, 0),
('accounts@firstpromotional.com',     'Accounts',           'all fields',               0, 0, 1, 0),
('logistic@firstpromotional.com',     'Logistics',          'all fields',               0, 0, 1, 0),
('master@firstpromotional.com',       'Pattern Master',     'no price and client info', 0, 0, 1, 1)
ON CONFLICT(email) DO UPDATE SET
    role_name = excluded.role_name,
    order_view = excluded.order_view,
    can_order_entry = excluded.can_order_entry,
    can_order_edit = excluded.can_order_edit,
    receives_edit_message = excluded.receives_edit_message,
    is_master = excluded.is_master;

-- 5. Order Edit Alerts & Blocking Acknowledgements
CREATE TABLE IF NOT EXISTS order_edit_alerts (
    id TEXT PRIMARY KEY,
    order_id TEXT NOT NULL,
    order_no TEXT NOT NULL DEFAULT '',
    edited_by TEXT NOT NULL DEFAULT '',
    summary TEXT NOT NULL DEFAULT '',
    changes_json TEXT NOT NULL DEFAULT '[]',
    created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_order_edit_alerts_created ON order_edit_alerts(created_at DESC);

CREATE TABLE IF NOT EXISTS order_edit_acknowledgements (
    alert_id TEXT NOT NULL REFERENCES order_edit_alerts(id) ON DELETE CASCADE,
    user_email TEXT NOT NULL,
    acknowledged_at INTEGER NOT NULL,
    PRIMARY KEY (alert_id, user_email)
);

-- 6. Simpler Production Planning (Arjav Notes - Planning.csv)
CREATE TABLE IF NOT EXISTS production_plans (
    id TEXT PRIMARY KEY,
    order_id TEXT NOT NULL DEFAULT '',
    order_no TEXT NOT NULL DEFAULT '',
    booked_date TEXT NOT NULL DEFAULT '',
    client_name TEXT NOT NULL DEFAULT '',
    product_id TEXT NOT NULL DEFAULT '',
    product_name TEXT NOT NULL DEFAULT '',
    color TEXT NOT NULL DEFAULT '',
    disp_date TEXT NOT NULL DEFAULT '',
    order_qty INTEGER NOT NULL DEFAULT 0,
    bal_disp_qty INTEGER NOT NULL DEFAULT 0,
    pattern_nos_json TEXT NOT NULL DEFAULT '[]',
    pharma_nos_json TEXT NOT NULL DEFAULT '[]',
    measurement_chart_no TEXT NOT NULL DEFAULT '',
    measurement_chart_json TEXT NOT NULL DEFAULT '[]',
    cutting_vendor TEXT NOT NULL DEFAULT '',
    cutting_out TEXT NOT NULL DEFAULT '',
    cutting_in TEXT NOT NULL DEFAULT '',
    branding_vendor TEXT NOT NULL DEFAULT '',
    branding_out TEXT NOT NULL DEFAULT '',
    branding_in TEXT NOT NULL DEFAULT '',
    machine_vendor TEXT NOT NULL DEFAULT '',
    machine_out TEXT NOT NULL DEFAULT '',
    machine_in TEXT NOT NULL DEFAULT '',
    washing_vendor TEXT NOT NULL DEFAULT '',
    washing_out TEXT NOT NULL DEFAULT '',
    washing_in TEXT NOT NULL DEFAULT '',
    finishing_out TEXT NOT NULL DEFAULT '',
    finishing_in TEXT NOT NULL DEFAULT '',
    notes TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_production_plans_order ON production_plans(order_no);

-- 7. Daily Plan Calendar Events (Arjav Notes - daily plan .csv)
CREATE TABLE IF NOT EXISTS daily_plan_events (
    id TEXT PRIMARY KEY,
    event_date TEXT NOT NULL,
    section TEXT NOT NULL,
    assignee TEXT NOT NULL DEFAULT '',
    plan_id TEXT NOT NULL DEFAULT '',
    order_no TEXT NOT NULL DEFAULT '',
    summary TEXT NOT NULL DEFAULT '',
    qty INTEGER NOT NULL DEFAULT 0,
    direction TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_daily_plan_date ON daily_plan_events(event_date, section);
