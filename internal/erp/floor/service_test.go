package floor_test

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	_ "github.com/mattn/go-sqlite3"
	"github.com/ppl-amehta/selvedge/internal/erp/floor"
)

func setupFloorTestDB(t *testing.T) (*sql.DB, *floor.Service) {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "floor_test.db")
	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		t.Fatalf("failed opening test db: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	raw, err := os.ReadFile("../../../migrations/019_floor_operations_and_costing.sql")
	if err != nil {
		t.Fatalf("failed reading 019 migration: %v", err)
	}
	if _, err := db.Exec(string(raw)); err != nil {
		t.Fatalf("failed running 019 migration: %v", err)
	}
	return db, floor.NewService(db)
}

func TestFloorOperationsAndCostingMath(t *testing.T) {
	_, svc := setupFloorTestDB(t)

	// 1. Cutting Marker Palla
	marker, err := svc.AddCuttingEntry(floor.CuttingMarkerEntry{
		OrderNo:    "12260001",
		CutterName: "FPCC Vishwa",
		EntryKind:  "MARKER_PALLA",
		SizeQtys:   map[string]int{"S": 2, "M": 1, "L": 3},
		WeightKg:   2.1,
	})
	if err != nil || marker.TotalPcs != 6 || marker.PerPcAvg != 0.35 {
		t.Fatalf("unexpected marker calculation: %+v, err=%v", marker, err)
	}

	// 2. Branding Challan & Receipt Debit/Rework
	ch, err := svc.CreateBrandingChallan(floor.BrandingChallan{
		VendorName:   "Magic-Sandeep",
		BrandingType: "Embroidery",
		OrderNo:      "12260001",
		Items: []floor.BrandingChallanItem{
			{Position: "Left Chest", Color: "Navy", Palla: "Front Body", NoOfPalla: 50},
		},
	})
	if err != nil || ch.ChallanNo == "" {
		t.Fatalf("CreateBrandingChallan failed: %v", err)
	}
	if err := svc.ReceiveBrandingChallan(ch.ID, floor.BrandingChallan{
		RejectedQty:       2,
		RejectionReason:   "Thread pull",
		VendorDebitAmount: 500,
	}); err != nil {
		t.Fatalf("ReceiveBrandingChallan failed: %v", err)
	}

	// 3. Finishing Ironed Qty + Packing Carton
	if _, err := svc.AddFinishing(floor.FinishingRecord{
		OrderNo: "12260001", ProcessName: "ironing", Gender: "Men", Size: "M", FinishedQty: 48,
	}); err != nil {
		t.Fatalf("AddFinishing failed: %v", err)
	}
	if got := svc.IronedQtyForOrder("12260001"); got != 48 {
		t.Fatalf("expected IronedQtyForOrder=48, got %d", got)
	}
	ctn, err := svc.SavePackingCarton(floor.PackingCarton{
		OrderNo: "12260001", CartonNo: "CTN-01",
		SizeQtys: []floor.PackingSizeQty{{Gender: "Men", Size: "M", Qty: 24}, {Gender: "Men", Size: "L", Qty: 24}},
	})
	if err != nil || ctn.TotalQty != 48 {
		t.Fatalf("SavePackingCarton failed: %+v, err=%v", ctn, err)
	}

	// 4. Costing Sheet Math (5% rejection, 4x MRP, GST 5% < 2500 / 12% >= 2500)
	cs, err := svc.SaveCostingSheet(floor.CostingSheet{
		ProductName:   "Heritage Polo",
		Fabrics:       []floor.CostingFabricLine{{FabricName: "Pique", Average: 0.35, Rate: 400}}, // 140
		Accessories:   []floor.CostingAccessoryLine{{AccType: "button", Average: 3, Rate: 5}},  // 15
		CuttingCost:   20,
		MachineCost:   80,
		FinishingCost: 30,
		LabelCost:     15,
		Brandings:     []floor.CostingBrandingLine{{Vendor: "Magic", Cost: 50}}, // base=350, +5% = 367.5, 4x=1470 (<2500 => 5% GST)
		CustomerPrice: 650,
		CustomerBrandingCost: 40,
	})
	if err != nil {
		t.Fatalf("SaveCostingSheet failed: %v", err)
	}
	if cs.ProductionCost != 367.5 || cs.SuggestedMRP != 1470 || cs.GstPct != 5.0 {
		t.Fatalf("unexpected costing math: %+v", cs)
	}
	if cs.CustomerProfitRs != 242.5 {
		t.Fatalf("expected customerProfitRs=242.5, got %v", cs.CustomerProfitRs)
	}
}
