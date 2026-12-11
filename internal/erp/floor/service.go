package floor

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/ppl-amehta/selvedge/internal/graph"
)

type Service struct {
	db *sql.DB
}

func NewService(db *sql.DB) *Service {
	return &Service{db: db}
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }
func round4(v float64) float64 { return math.Round(v*10000) / 10000 }

// ---------------------------------------------------------------------------
// 1. CUTTING MARKER PALLA & CUTTING ENTRIES
// ---------------------------------------------------------------------------

type CuttingMarkerEntry struct {
	ID         string         `json:"id"`
	OrderNo    string         `json:"orderNo"`
	CutterName string         `json:"cutterName"`
	EntryKind  string         `json:"entryKind"` // 'MARKER_PALLA' | 'CUTTING'
	EntryDate  string         `json:"entryDate"`
	SizeQtys   map[string]int `json:"sizeQtys"`
	TotalPcs   int            `json:"totalPcs"`
	WeightKg   float64        `json:"weightKg"`
	PerPcAvg   float64        `json:"perPcAvg"`
	Size       string         `json:"size"`
	QtyCut     int            `json:"qtyCut"`
	Comment    string         `json:"comment"`
	CreatedAt  int64          `json:"createdAt"`
}

func (s *Service) ListCuttingEntries(orderNo string) ([]CuttingMarkerEntry, error) {
	q := `
		SELECT id, order_no, cutter_name, entry_kind, entry_date, size_qtys_json,
		       total_pcs, weight_kg, per_pc_avg, size, qty_cut, comment, created_at
		FROM cutting_marker_entries
	`
	args := []any{}
	if strings.TrimSpace(orderNo) != "" {
		q += " WHERE order_no = ?"
		args = append(args, strings.TrimSpace(orderNo))
	}
	q += " ORDER BY created_at DESC"

	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]CuttingMarkerEntry, 0)
	for rows.Next() {
		var e CuttingMarkerEntry
		var sqStr string
		if err := rows.Scan(
			&e.ID, &e.OrderNo, &e.CutterName, &e.EntryKind, &e.EntryDate, &sqStr,
			&e.TotalPcs, &e.WeightKg, &e.PerPcAvg, &e.Size, &e.QtyCut, &e.Comment, &e.CreatedAt,
		); err == nil {
			_ = json.Unmarshal([]byte(sqStr), &e.SizeQtys)
			if e.SizeQtys == nil {
				e.SizeQtys = map[string]int{}
			}
			out = append(out, e)
		}
	}
	return out, nil
}

func (s *Service) AddCuttingEntry(e CuttingMarkerEntry) (CuttingMarkerEntry, error) {
	if strings.TrimSpace(e.OrderNo) == "" {
		return CuttingMarkerEntry{}, fmt.Errorf("orderNo is required")
	}
	e.ID = "cme_" + uuid.New().String()[:10]
	e.CreatedAt = graph.NowMs()
	if e.EntryDate == "" {
		e.EntryDate = time.Now().Format("2006-01-02")
	}
	if e.SizeQtys == nil {
		e.SizeQtys = map[string]int{}
	}
	if e.EntryKind == "MARKER_PALLA" {
		sum := 0
		for _, q := range e.SizeQtys {
			if q > 0 {
				sum += q
			}
		}
		e.TotalPcs = sum
		if e.TotalPcs > 0 && e.WeightKg > 0 {
			e.PerPcAvg = round4(e.WeightKg / float64(e.TotalPcs))
		}
	}
	sqJSON, _ := json.Marshal(e.SizeQtys)
	_, err := s.db.Exec(`
		INSERT INTO cutting_marker_entries (
			id, order_no, cutter_name, entry_kind, entry_date, size_qtys_json,
			total_pcs, weight_kg, per_pc_avg, size, qty_cut, comment, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, e.ID, e.OrderNo, e.CutterName, e.EntryKind, e.EntryDate, string(sqJSON),
		e.TotalPcs, e.WeightKg, e.PerPcAvg, e.Size, e.QtyCut, e.Comment, e.CreatedAt)
	if err != nil {
		return CuttingMarkerEntry{}, err
	}
	return e, nil
}

// ---------------------------------------------------------------------------
// 2. BRANDING CHALLANS & RECEIPT QC / DEBIT / REWORK
// ---------------------------------------------------------------------------

type BrandingChallanItem struct {
	BrandingFileURL string `json:"brandingFileUrl"`
	Position        string `json:"position"`
	Color           string `json:"color"`
	Palla           string `json:"palla"`
	NoOfPalla       int    `json:"noOfPalla"`
	Comment         string `json:"comment"`
}

type BrandingChallan struct {
	ID                string                `json:"id"`
	ChallanNo         string                `json:"challanNo"`
	ChallanDate       string                `json:"challanDate"`
	VendorName        string                `json:"vendorName"`
	BrandingType      string                `json:"brandingType"`
	OrderNo           string                `json:"orderNo"`
	Items             []BrandingChallanItem `json:"items"`
	Comment           string                `json:"comment"`
	QCComment         string                `json:"qcComment"`
	RejectedQty       int                   `json:"rejectedQty"`
	RejectionReason   string                `json:"rejectionReason"`
	VendorDebitAmount float64               `json:"vendorDebitAmount"`
	ReworkQty         int                   `json:"reworkQty"`
	ReworkReason      string                `json:"reworkReason"`
	ReworkPrice       float64               `json:"reworkPrice"`
	Status            string                `json:"status"`
	CreatedAt         int64                 `json:"createdAt"`
	UpdatedAt         int64                 `json:"updatedAt"`
}

func (s *Service) NextBrandingChallanNo() string {
	prefix := "BRN-" + time.Now().Format("0601") + "-"
	var count int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM branding_challans WHERE challan_no LIKE ?`, prefix+"%").Scan(&count)
	return fmt.Sprintf("%s%04d", prefix, count+1)
}

func (s *Service) ListBrandingChallans(orderNo string) ([]BrandingChallan, error) {
	q := `
		SELECT id, challan_no, challan_date, vendor_name, branding_type, order_no, items_json,
		       comment, qc_comment, rejected_qty, rejection_reason, vendor_debit_amount,
		       rework_qty, rework_reason, rework_price, status, created_at, updated_at
		FROM branding_challans
	`
	args := []any{}
	if strings.TrimSpace(orderNo) != "" {
		q += " WHERE order_no = ?"
		args = append(args, strings.TrimSpace(orderNo))
	}
	q += " ORDER BY created_at DESC"

	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]BrandingChallan, 0)
	for rows.Next() {
		var c BrandingChallan
		var itemsStr string
		if err := rows.Scan(
			&c.ID, &c.ChallanNo, &c.ChallanDate, &c.VendorName, &c.BrandingType, &c.OrderNo, &itemsStr,
			&c.Comment, &c.QCComment, &c.RejectedQty, &c.RejectionReason, &c.VendorDebitAmount,
			&c.ReworkQty, &c.ReworkReason, &c.ReworkPrice, &c.Status, &c.CreatedAt, &c.UpdatedAt,
		); err == nil {
			_ = json.Unmarshal([]byte(itemsStr), &c.Items)
			if c.Items == nil {
				c.Items = []BrandingChallanItem{}
			}
			out = append(out, c)
		}
	}
	return out, nil
}

func (s *Service) CreateBrandingChallan(c BrandingChallan) (BrandingChallan, error) {
	if strings.TrimSpace(c.VendorName) == "" || strings.TrimSpace(c.OrderNo) == "" {
		return BrandingChallan{}, fmt.Errorf("vendorName and orderNo are required")
	}
	now := graph.NowMs()
	c.ID = "bch_" + uuid.New().String()[:10]
	if strings.TrimSpace(c.ChallanNo) == "" {
		c.ChallanNo = s.NextBrandingChallanNo()
	}
	if strings.TrimSpace(c.ChallanDate) == "" {
		c.ChallanDate = time.Now().Format("2006-01-02")
	}
	if c.Items == nil {
		c.Items = []BrandingChallanItem{}
	}
	if c.Status == "" {
		c.Status = "OUT"
	}
	c.CreatedAt = now
	c.UpdatedAt = now
	itemsJSON, _ := json.Marshal(c.Items)

	_, err := s.db.Exec(`
		INSERT INTO branding_challans (
			id, challan_no, challan_date, vendor_name, branding_type, order_no, items_json,
			comment, status, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, c.ID, c.ChallanNo, c.ChallanDate, c.VendorName, c.BrandingType, c.OrderNo, string(itemsJSON),
		c.Comment, c.Status, c.CreatedAt, c.UpdatedAt)
	if err != nil {
		return BrandingChallan{}, err
	}
	return c, nil
}

func (s *Service) ReceiveBrandingChallan(id string, qc BrandingChallan) error {
	status := strings.TrimSpace(qc.Status)
	if status == "" {
		if qc.RejectedQty > 0 {
			status = "REJECTED"
		} else if qc.ReworkQty > 0 {
			status = "REWORK"
		} else {
			status = "RECEIVED"
		}
	}
	_, err := s.db.Exec(`
		UPDATE branding_challans SET
			qc_comment = ?, rejected_qty = ?, rejection_reason = ?, vendor_debit_amount = ?,
			rework_qty = ?, rework_reason = ?, rework_price = ?, status = ?, updated_at = ?
		WHERE id = ?
	`, qc.QCComment, qc.RejectedQty, qc.RejectionReason, qc.VendorDebitAmount,
		qc.ReworkQty, qc.ReworkReason, qc.ReworkPrice, status, graph.NowMs(), id)
	return err
}

// ---------------------------------------------------------------------------
// 3. STITCHING (FPCC & JOBWORK)
// ---------------------------------------------------------------------------

type StitchingRecord struct {
	ID          string  `json:"id"`
	OrderNo     string  `json:"orderNo"`
	Mode        string  `json:"mode"` // 'FPCC' | 'JOBWORK_STITCH_TO_FINISH' | 'JOBWORK_CUT_TO_PACK'
	VendorName  string  `json:"vendorName"`
	Gender      string  `json:"gender"`
	Size        string  `json:"size"`
	IssuedQty   int     `json:"issuedQty"`
	ReceivedQty int     `json:"receivedQty"`
	Rate        float64 `json:"rate"`
	OutDate     string  `json:"outDate"`
	InDate      string  `json:"inDate"`
	Notes       string  `json:"notes"`
	CreatedAt   int64   `json:"createdAt"`
	UpdatedAt   int64   `json:"updatedAt"`
}

func (s *Service) ListStitching(orderNo string) ([]StitchingRecord, error) {
	q := `
		SELECT id, order_no, mode, vendor_name, gender, size, issued_qty, received_qty,
		       rate, out_date, in_date, notes, created_at, updated_at
		FROM stitching_records
	`
	args := []any{}
	if strings.TrimSpace(orderNo) != "" {
		q += " WHERE order_no = ?"
		args = append(args, strings.TrimSpace(orderNo))
	}
	q += " ORDER BY created_at DESC"
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]StitchingRecord, 0)
	for rows.Next() {
		var r StitchingRecord
		if err := rows.Scan(
			&r.ID, &r.OrderNo, &r.Mode, &r.VendorName, &r.Gender, &r.Size,
			&r.IssuedQty, &r.ReceivedQty, &r.Rate, &r.OutDate, &r.InDate, &r.Notes, &r.CreatedAt, &r.UpdatedAt,
		); err == nil {
			out = append(out, r)
		}
	}
	return out, nil
}

func (s *Service) SaveStitching(r StitchingRecord) (StitchingRecord, error) {
	if strings.TrimSpace(r.OrderNo) == "" || strings.TrimSpace(r.Mode) == "" {
		return StitchingRecord{}, fmt.Errorf("orderNo and mode are required")
	}
	now := graph.NowMs()
	if strings.TrimSpace(r.ID) == "" {
		r.ID = "st_" + uuid.New().String()[:10]
		r.CreatedAt = now
	}
	r.UpdatedAt = now
	_, err := s.db.Exec(`
		INSERT INTO stitching_records (
			id, order_no, mode, vendor_name, gender, size, issued_qty, received_qty,
			rate, out_date, in_date, notes, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			mode = excluded.mode,
			vendor_name = excluded.vendor_name,
			gender = excluded.gender,
			size = excluded.size,
			issued_qty = excluded.issued_qty,
			received_qty = excluded.received_qty,
			rate = excluded.rate,
			out_date = excluded.out_date,
			in_date = excluded.in_date,
			notes = excluded.notes,
			updated_at = excluded.updated_at
	`, r.ID, r.OrderNo, r.Mode, r.VendorName, r.Gender, r.Size,
		r.IssuedQty, r.ReceivedQty, r.Rate, r.OutDate, r.InDate, r.Notes, r.CreatedAt, r.UpdatedAt)
	if err != nil {
		return StitchingRecord{}, err
	}
	return r, nil
}

// ---------------------------------------------------------------------------
// 4. FINISHING (PER-PROCESS PIECES)
// ---------------------------------------------------------------------------

type FinishingRecord struct {
	ID           string `json:"id"`
	OrderNo      string `json:"orderNo"`
	ProcessName  string `json:"processName"`
	Gender       string `json:"gender"`
	Size         string `json:"size"`
	FinishedQty  int    `json:"finishedQty"`
	OperatorName string `json:"operatorName"`
	RecordedDate string `json:"recordedDate"`
	Notes        string `json:"notes"`
	CreatedAt    int64  `json:"createdAt"`
}

func (s *Service) ListFinishing(orderNo string) ([]FinishingRecord, error) {
	q := `
		SELECT id, order_no, process_name, gender, size, finished_qty, operator_name, recorded_date, notes, created_at
		FROM finishing_records
	`
	args := []any{}
	if strings.TrimSpace(orderNo) != "" {
		q += " WHERE order_no = ?"
		args = append(args, strings.TrimSpace(orderNo))
	}
	q += " ORDER BY created_at DESC"
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]FinishingRecord, 0)
	for rows.Next() {
		var r FinishingRecord
		if err := rows.Scan(&r.ID, &r.OrderNo, &r.ProcessName, &r.Gender, &r.Size, &r.FinishedQty, &r.OperatorName, &r.RecordedDate, &r.Notes, &r.CreatedAt); err == nil {
			out = append(out, r)
		}
	}
	return out, nil
}

func (s *Service) AddFinishing(r FinishingRecord) (FinishingRecord, error) {
	if strings.TrimSpace(r.OrderNo) == "" || strings.TrimSpace(r.ProcessName) == "" || r.FinishedQty <= 0 {
		return FinishingRecord{}, fmt.Errorf("orderNo, processName, and positive finishedQty are required")
	}
	r.ID = "fin_" + uuid.New().String()[:10]
	r.CreatedAt = graph.NowMs()
	if r.RecordedDate == "" {
		r.RecordedDate = time.Now().Format("2006-01-02")
	}
	_, err := s.db.Exec(`
		INSERT INTO finishing_records (
			id, order_no, process_name, gender, size, finished_qty, operator_name, recorded_date, notes, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, r.ID, r.OrderNo, r.ProcessName, r.Gender, r.Size, r.FinishedQty, r.OperatorName, r.RecordedDate, r.Notes, r.CreatedAt)
	if err != nil {
		return FinishingRecord{}, err
	}
	return r, nil
}

func (s *Service) IronedQtyForOrder(orderNo string) int {
	var total int
	_ = s.db.QueryRow(`
		SELECT COALESCE(SUM(finished_qty), 0)
		FROM finishing_records
		WHERE order_no = ? AND lower(process_name) LIKE '%iron%'
	`, strings.TrimSpace(orderNo)).Scan(&total)
	return total
}

// ---------------------------------------------------------------------------
// 5. PACKING (CARTON-WISE SIZE QTY)
// ---------------------------------------------------------------------------

type PackingSizeQty struct {
	Gender string `json:"gender"`
	Size   string `json:"size"`
	Qty    int    `json:"qty"`
}

type PackingCarton struct {
	ID        string           `json:"id"`
	OrderNo   string           `json:"orderNo"`
	CartonNo  string           `json:"cartonNo"`
	SizeQtys  []PackingSizeQty `json:"sizeQtys"`
	TotalQty  int              `json:"totalQty"`
	Notes     string           `json:"notes"`
	CreatedAt int64            `json:"createdAt"`
	UpdatedAt int64            `json:"updatedAt"`
}

func (s *Service) ListPackingCartons(orderNo string) ([]PackingCarton, error) {
	q := `SELECT id, order_no, carton_no, size_qty_json, total_qty, notes, created_at, updated_at FROM packing_cartons`
	args := []any{}
	if strings.TrimSpace(orderNo) != "" {
		q += " WHERE order_no = ?"
		args = append(args, strings.TrimSpace(orderNo))
	}
	q += " ORDER BY created_at DESC"
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]PackingCarton, 0)
	for rows.Next() {
		var c PackingCarton
		var sqStr string
		if err := rows.Scan(&c.ID, &c.OrderNo, &c.CartonNo, &sqStr, &c.TotalQty, &c.Notes, &c.CreatedAt, &c.UpdatedAt); err == nil {
			_ = json.Unmarshal([]byte(sqStr), &c.SizeQtys)
			if c.SizeQtys == nil {
				c.SizeQtys = []PackingSizeQty{}
			}
			out = append(out, c)
		}
	}
	return out, nil
}

func (s *Service) SavePackingCarton(c PackingCarton) (PackingCarton, error) {
	if strings.TrimSpace(c.OrderNo) == "" || strings.TrimSpace(c.CartonNo) == "" {
		return PackingCarton{}, fmt.Errorf("orderNo and cartonNo are required")
	}
	now := graph.NowMs()
	if strings.TrimSpace(c.ID) == "" {
		c.ID = "ctn_" + uuid.New().String()[:10]
		c.CreatedAt = now
	}
	c.UpdatedAt = now
	sum := 0
	for _, sq := range c.SizeQtys {
		if sq.Qty > 0 {
			sum += sq.Qty
		}
	}
	c.TotalQty = sum
	sqJSON, _ := json.Marshal(c.SizeQtys)

	_, err := s.db.Exec(`
		INSERT INTO packing_cartons (id, order_no, carton_no, size_qty_json, total_qty, notes, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			carton_no = excluded.carton_no,
			size_qty_json = excluded.size_qty_json,
			total_qty = excluded.total_qty,
			notes = excluded.notes,
			updated_at = excluded.updated_at
	`, c.ID, c.OrderNo, c.CartonNo, string(sqJSON), c.TotalQty, c.Notes, c.CreatedAt, c.UpdatedAt)
	if err != nil {
		return PackingCarton{}, err
	}
	return c, nil
}

// ---------------------------------------------------------------------------
// 6. COSTING SHEET
// ---------------------------------------------------------------------------

type CostingFabricLine struct {
	Vendor     string  `json:"vendor"`
	FabricName string  `json:"fabricName"`
	Average    float64 `json:"average"`
	Rate       float64 `json:"rate"`
	Amount     float64 `json:"amount"`
}

type CostingAccessoryLine struct {
	AccType string  `json:"accType"`
	Vendor  string  `json:"vendor"`
	Rate    float64 `json:"rate"`
	Average float64 `json:"average"`
	Amount  float64 `json:"amount"`
}

type CostingBrandingLine struct {
	Vendor string  `json:"vendor"`
	Cost   float64 `json:"cost"`
}

type CostingSheet struct {
	ID                   string                 `json:"id"`
	CostingDate          string                 `json:"costingDate"`
	SampleNo             string                 `json:"sampleNo"`
	ClientName           string                 `json:"clientName"`
	ProductName          string                 `json:"productName"`
	ProductDescription   string                 `json:"productDescription"`
	Fabrics              []CostingFabricLine    `json:"fabrics"`
	Accessories          []CostingAccessoryLine `json:"accessories"`
	CuttingCost          float64                `json:"cuttingCost"`
	MachineCost          float64                `json:"machineCost"`
	FinishingCost        float64                `json:"finishingCost"`
	LabelCost            float64                `json:"labelCost"`
	Brandings            []CostingBrandingLine  `json:"brandings"`
	RejectionPct         float64                `json:"rejectionPct"`
	ProductionCost       float64                `json:"productionCost"`
	SuggestedMRP         float64                `json:"suggestedMrp"`
	FinalMRP             float64                `json:"finalMrp"`
	GstPct               float64                `json:"gstPct"`
	SellingPrice         float64                `json:"sellingPrice"`
	ProfitRs             float64                `json:"profitRs"`
	ProfitPct            float64                `json:"profitPct"`
	CustomerPrice        float64                `json:"customerPrice"`
	CustomerBrandingCost float64                `json:"customerBrandingCost"`
	CustomerProfitRs     float64                `json:"customerProfitRs"`
	CustomerProfitPct    float64                `json:"customerProfitPct"`
	CreatedAt            int64                  `json:"createdAt"`
	UpdatedAt            int64                  `json:"updatedAt"`
}

func (s *Service) ListCostingSheets() ([]CostingSheet, error) {
	rows, err := s.db.Query(`
		SELECT id, costing_date, sample_no, client_name, product_name, product_description,
		       fabrics_json, accessories_json, cutting_cost, machine_cost, finishing_cost, label_cost,
		       brandings_json, rejection_pct, production_cost, suggested_mrp, final_mrp, gst_pct,
		       selling_price, profit_rs, profit_pct, customer_price, customer_branding_cost,
		       customer_profit_rs, customer_profit_pct, created_at, updated_at
		FROM costing_sheets ORDER BY updated_at DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]CostingSheet, 0)
	for rows.Next() {
		var c CostingSheet
		var fStr, aStr, bStr string
		if err := rows.Scan(
			&c.ID, &c.CostingDate, &c.SampleNo, &c.ClientName, &c.ProductName, &c.ProductDescription,
			&fStr, &aStr, &c.CuttingCost, &c.MachineCost, &c.FinishingCost, &c.LabelCost,
			&bStr, &c.RejectionPct, &c.ProductionCost, &c.SuggestedMRP, &c.FinalMRP, &c.GstPct,
			&c.SellingPrice, &c.ProfitRs, &c.ProfitPct, &c.CustomerPrice, &c.CustomerBrandingCost,
			&c.CustomerProfitRs, &c.CustomerProfitPct, &c.CreatedAt, &c.UpdatedAt,
		); err == nil {
			_ = json.Unmarshal([]byte(fStr), &c.Fabrics)
			_ = json.Unmarshal([]byte(aStr), &c.Accessories)
			_ = json.Unmarshal([]byte(bStr), &c.Brandings)
			out = append(out, c)
		}
	}
	return out, nil
}

func (s *Service) SaveCostingSheet(c CostingSheet) (CostingSheet, error) {
	now := graph.NowMs()
	if strings.TrimSpace(c.ID) == "" {
		c.ID = "cst_" + uuid.New().String()[:10]
		c.CreatedAt = now
	}
	c.UpdatedAt = now
	if c.CostingDate == "" {
		c.CostingDate = time.Now().Format("2006-01-02")
	}

	var baseCost float64
	for i := range c.Fabrics {
		c.Fabrics[i].Amount = round2(c.Fabrics[i].Average * c.Fabrics[i].Rate)
		baseCost += c.Fabrics[i].Amount
	}
	for i := range c.Accessories {
		c.Accessories[i].Amount = round2(c.Accessories[i].Average * c.Accessories[i].Rate)
		baseCost += c.Accessories[i].Amount
	}
	for _, b := range c.Brandings {
		baseCost += b.Cost
	}
	baseCost += c.CuttingCost + c.MachineCost + c.FinishingCost + c.LabelCost

	if c.RejectionPct <= 0 {
		c.RejectionPct = 5.0
	}
	c.ProductionCost = round2(baseCost * (1.0 + c.RejectionPct/100.0))
	c.SuggestedMRP = round2(c.ProductionCost * 4.0)
	if c.FinalMRP <= 0 {
		c.FinalMRP = c.SuggestedMRP
	}
	// GST rule per costing sheet: 5% below Rs 2500, 12% >= Rs 2500
	if c.FinalMRP < 2500 {
		c.GstPct = 5.0
	} else {
		c.GstPct = 12.0
	}
	c.SellingPrice = round2(c.FinalMRP / (1.0 + c.GstPct/100.0))
	c.ProfitRs = round2(c.SellingPrice - c.ProductionCost)
	if c.SellingPrice > 0 {
		c.ProfitPct = round2((c.ProfitRs / c.SellingPrice) * 100.0)
	}

	if c.CustomerPrice > 0 {
		c.CustomerProfitRs = round2(c.CustomerPrice - c.ProductionCost - c.CustomerBrandingCost)
		c.CustomerProfitPct = round2((c.CustomerProfitRs / c.CustomerPrice) * 100.0)
	} else {
		c.CustomerProfitRs = 0
		c.CustomerProfitPct = 0
	}

	fJSON, _ := json.Marshal(c.Fabrics)
	aJSON, _ := json.Marshal(c.Accessories)
	bJSON, _ := json.Marshal(c.Brandings)

	_, err := s.db.Exec(`
		INSERT INTO costing_sheets (
			id, costing_date, sample_no, client_name, product_name, product_description,
			fabrics_json, accessories_json, cutting_cost, machine_cost, finishing_cost, label_cost,
			brandings_json, rejection_pct, production_cost, suggested_mrp, final_mrp, gst_pct,
			selling_price, profit_rs, profit_pct, customer_price, customer_branding_cost,
			customer_profit_rs, customer_profit_pct, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			costing_date = excluded.costing_date,
			sample_no = excluded.sample_no,
			client_name = excluded.client_name,
			product_name = excluded.product_name,
			product_description = excluded.product_description,
			fabrics_json = excluded.fabrics_json,
			accessories_json = excluded.accessories_json,
			cutting_cost = excluded.cutting_cost,
			machine_cost = excluded.machine_cost,
			finishing_cost = excluded.finishing_cost,
			label_cost = excluded.label_cost,
			brandings_json = excluded.brandings_json,
			rejection_pct = excluded.rejection_pct,
			production_cost = excluded.production_cost,
			suggested_mrp = excluded.suggested_mrp,
			final_mrp = excluded.final_mrp,
			gst_pct = excluded.gst_pct,
			selling_price = excluded.selling_price,
			profit_rs = excluded.profit_rs,
			profit_pct = excluded.profit_pct,
			customer_price = excluded.customer_price,
			customer_branding_cost = excluded.customer_branding_cost,
			customer_profit_rs = excluded.customer_profit_rs,
			customer_profit_pct = excluded.customer_profit_pct,
			updated_at = excluded.updated_at
	`, c.ID, c.CostingDate, c.SampleNo, c.ClientName, c.ProductName, c.ProductDescription,
		string(fJSON), string(aJSON), c.CuttingCost, c.MachineCost, c.FinishingCost, c.LabelCost,
		string(bJSON), c.RejectionPct, c.ProductionCost, c.SuggestedMRP, c.FinalMRP, c.GstPct,
		c.SellingPrice, c.ProfitRs, c.ProfitPct, c.CustomerPrice, c.CustomerBrandingCost,
		c.CustomerProfitRs, c.CustomerProfitPct, c.CreatedAt, c.UpdatedAt)
	if err != nil {
		return CostingSheet{}, err
	}
	return c, nil
}
