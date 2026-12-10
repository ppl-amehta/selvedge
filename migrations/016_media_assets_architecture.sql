-- Migration 016: Frontier Media Asset Registry & Product Gallery Links
-- Supports content-addressed deduplication (SHA-256), multi-resolution WebP variants (orig, 1200w, 240w),
-- Google Drive ingestion provenance (drive_file_id), and structured gender/color/angle linking.

CREATE TABLE IF NOT EXISTS media_assets (
    id TEXT PRIMARY KEY,
    sha256 TEXT UNIQUE NOT NULL,
    drive_file_id TEXT UNIQUE,
    drive_path TEXT DEFAULT '',
    mime_type TEXT NOT NULL DEFAULT 'image/webp',
    width INTEGER DEFAULT 0,
    height INTEGER DEFAULT 0,
    size_bytes INTEGER DEFAULT 0,
    url_orig TEXT NOT NULL DEFAULT '',
    url_1200 TEXT NOT NULL DEFAULT '',
    url_240 TEXT NOT NULL DEFAULT '',
    storage_mode TEXT NOT NULL DEFAULT 'cloudflare-r2',
    created_at INTEGER NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_media_assets_drive ON media_assets(drive_file_id);

CREATE TABLE IF NOT EXISTS product_media_links (
    id TEXT PRIMARY KEY,
    media_asset_id TEXT NOT NULL REFERENCES media_assets(id) ON DELETE CASCADE,
    product_id TEXT NOT NULL DEFAULT '',
    master_item_id TEXT NOT NULL DEFAULT '',
    gender TEXT NOT NULL DEFAULT '',
    color_name TEXT NOT NULL DEFAULT '',
    angle TEXT NOT NULL DEFAULT 'hero', -- 'hero', 'front', 'back', 'side_1', 'side_2', 'detail'
    sort_order INTEGER NOT NULL DEFAULT 0,
    created_at INTEGER NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_pml_product_gender_color ON product_media_links(product_id, gender, color_name);
CREATE INDEX IF NOT EXISTS idx_pml_master_item ON product_media_links(master_item_id);
CREATE INDEX IF NOT EXISTS idx_pml_asset ON product_media_links(media_asset_id);
