package media_test

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"

	_ "github.com/mattn/go-sqlite3"
	"github.com/ppl-amehta/selvedge/internal/erp/media"
)

func setupMediaTestDB(t *testing.T) (*sql.DB, *media.Service) {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "media_test.db")
	db, err := sql.Open("sqlite3", dbPath+"?_foreign_keys=ON")
	if err != nil {
		t.Fatalf("failed to open db: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	for _, sf := range []string{
		"../../../migrations/001_initial_graph.sql",
		"../../../migrations/003_multi_product_orders.sql",
		"../../../migrations/004_three_stage_inward_pipeline.sql",
		"../../../migrations/007_invoices_and_multi_fabric_lots.sql",
		"../../../migrations/010_sample_development_and_product_creation.sql",
		"../../../migrations/013_enrich_attributes_and_schema.sql",
		"../../../migrations/016_media_assets_architecture.sql",
	} {
		raw, err := os.ReadFile(sf)
		if err != nil {
			t.Fatalf("failed to read %s: %v", sf, err)
		}
		if _, err := db.Exec(string(raw)); err != nil {
			t.Fatalf("failed to exec %s: %v", sf, err)
		}
	}
	return db, media.NewService(db)
}

func TestRegisterAssetDedupeAndGallerySync(t *testing.T) {
	db, svc := setupMediaTestDB(t)

	_, err := db.Exec(`
		INSERT INTO master_products (id, product_name, genre, sku_code, created_at, updated_at)
		VALUES ('prod_polo_1', 'Heritage Polo', 'Polo', 'ET_PO_HERITA', 1, 1);
		INSERT INTO master_product_genders (id, product_id, gender, sequence)
		VALUES ('mpg_1', 'prod_polo_1', 'Men', 0);
	`)
	if err != nil {
		t.Fatalf("seed failed: %v", err)
	}

	res1, err := svc.RegisterAsset(media.RegisterAssetPayload{
		SHA256:      "abc123deadbeef",
		DriveFileID: "drv_1",
		DrivePath:   "Polos/Men/Heritage Polo/Heritage Polo - Navy Front",
		MimeType:    "image/webp",
		Width:       1200,
		Height:      1500,
		SizeBytes:   84200,
		URLOrig:     "https://media.example.com/orig/abc123.jpg",
		URL1200:     "https://media.example.com/1200/abc123.webp",
		URL240:      "https://media.example.com/240/abc123.webp",
		ProductID:   "prod_polo_1",
		Gender:      "Men",
		ColorName:   "Navy",
		Angle:       "front",
		SortOrder:   1,
	})
	if err != nil {
		t.Fatalf("RegisterAsset 1 failed: %v", err)
	}

	// Register same SHA256 again on another product/angle -> must reuse assetId
	res2, err := svc.RegisterAsset(media.RegisterAssetPayload{
		SHA256:    "abc123deadbeef",
		URL1200:   "https://media.example.com/1200/abc123.webp",
		ProductID: "prod_polo_1",
		Gender:    "Men",
		ColorName: "Navy",
		Angle:     "back",
		SortOrder: 2,
	})
	if err != nil {
		t.Fatalf("RegisterAsset 2 failed: %v", err)
	}
	if res1["assetId"] != res2["assetId"] {
		t.Errorf("Expected SHA256 dedupe to reuse assetId (%v vs %v)", res1["assetId"], res2["assetId"])
	}

	gallery, err := svc.ListProductGallery("prod_polo_1")
	if err != nil {
		t.Fatalf("ListProductGallery failed: %v", err)
	}
	if len(gallery) != 2 {
		t.Fatalf("Expected 2 gallery items, got %d", len(gallery))
	}

	var colorJSON string
	if err := db.QueryRow("SELECT color_images_json FROM master_product_genders WHERE id = 'mpg_1'").Scan(&colorJSON); err != nil {
		t.Fatalf("failed to query gender color_images_json: %v", err)
	}
	if colorJSON == "[]" || colorJSON == "" {
		t.Errorf("Expected synced color_images_json, got %s", colorJSON)
	}
}

func TestFreeTierQuotaCircuitBreaker(t *testing.T) {
	_, svc := setupMediaTestDB(t)
	t.Setenv("R2_MAX_STORAGE_BYTES", "1000")
	t.Setenv("R2_MAX_MONTHLY_WRITES", "2")

	if err := svc.CheckFreeTierQuota(600); err != nil {
		t.Fatalf("expected 600B within 1000B limit, got: %v", err)
	}
	if err := svc.CheckFreeTierQuota(1200); !errors.Is(err, media.ErrQuotaExceeded) {
		t.Fatalf("expected ErrQuotaExceeded for 1200B, got: %v", err)
	}

	_, err := svc.RegisterAsset(media.RegisterAssetPayload{
		SHA256:    "sha_quota_1",
		URL1200:   "https://media.example.com/1200/q1.webp",
		SizeBytes: 700,
	})
	if err != nil {
		t.Fatalf("first RegisterAsset failed: %v", err)
	}

	// Second distinct asset pushes total to 1100B > 1000B -> must block
	_, err = svc.RegisterAsset(media.RegisterAssetPayload{
		SHA256:    "sha_quota_2",
		URL1200:   "https://media.example.com/1200/q2.webp",
		SizeBytes: 400,
	})
	if !errors.Is(err, media.ErrQuotaExceeded) {
		t.Fatalf("expected ErrQuotaExceeded on second asset, got: %v", err)
	}

	// Dedupe reuse of existing SHA256 must still succeed without consuming quota
	_, err = svc.RegisterAsset(media.RegisterAssetPayload{
		SHA256:  "sha_quota_1",
		URL1200: "https://media.example.com/1200/q1.webp",
	})
	if err != nil {
		t.Fatalf("dedupe RegisterAsset should bypass quota check, got: %v", err)
	}

	q, err := svc.QuotaStatus()
	if err != nil {
		t.Fatalf("QuotaStatus failed: %v", err)
	}
	if q.UsedBytes != 700 || q.MonthlyWrites != 1 || !q.FreeTierSafe {
		t.Fatalf("unexpected QuotaStatus: %+v", q)
	}
}
