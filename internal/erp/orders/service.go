package orders

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	mrand "math/rand"
	"regexp"
	"strings"
	"time"

	"github.com/ppl-amehta/selvedge/internal/graph"
	"github.com/ppl-amehta/selvedge/internal/workflow"
)

var (
	reAlphaOnly   = regexp.MustCompile(`^[A-Za-z\s.'-]+$`)
	reNumericOnly = regexp.MustCompile(`^[0-9]+$`)
)

type Service struct {
	db       *sql.DB
	graph    *graph.Store
	workflow *workflow.Engine
}

func NewService(db *sql.DB, graphStore *graph.Store, wf *workflow.Engine) *Service {
	return &Service{db: db, graph: graphStore, workflow: wf}
}

type CreateOrderPayload struct {
	OrderNo             string                 `json:"orderNo"`
	ProductionOrderNo   string                 `json:"productionOrderNo"`
	FpccOrderNo         string                 `json:"fpccOrderNo"`
	SalesOrderNo        string                 `json:"salesOrderNo"`
	OrderType           string                 `json:"orderType"`
	BookingDate         string                 `json:"bookingDate"`
	Date                string                 `json:"date"`
	ClientID            string                 `json:"clientId"`
	ClientName          string                 `json:"clientName"`
	ClientContactPerson string                 `json:"clientContactPerson"`
	ContactPerson       string                 `json:"contactPerson"`
	Phone               string                 `json:"phone"`
	Email               string                 `json:"email"`
	BillingAddress      string                 `json:"billingAddress"`
	ShippingAddress     string                 `json:"shippingAddress"`
	Gstin               string                 `json:"gstin"`
	GstNo               string                 `json:"gstNo"`
	TaxRate             float64                `json:"taxRate"`
	TaxBilling          string                 `json:"taxBilling"`
	FreightMode         string                 `json:"freightMode"`
	FreightCost         string                 `json:"freightCost"`
	SourceChannel       string                 `json:"sourceChannel"`
	ClientComment       string                 `json:"clientComment"`
	TargetEtd           string                 `json:"targetEtd"`
	Etd                 string                 `json:"etd"`

	// Multi-Product Line Items
	Items []OrderItemPayload `json:"items"`

	// Multi-Shipping Destinations
	ShippingLocations []ShippingDestPayload `json:"shippingLocations"`
	MultipleShipping  any                   `json:"multipleShipping"`

	// Legacy single-item fields (for backward compatibility)
	Category        string                   `json:"category"`
	SubCategory     string                   `json:"subCategory"`
	ProductName     string                   `json:"productName"`
	ColorName       string                   `json:"colorName"`
	FabricName      string                   `json:"fabricName"`
	Gender          string                   `json:"gender"`
	UnitPrice       float64                  `json:"unitPrice"`
	UnitRate        float64                  `json:"unitRate"`
	TotalQty        int                      `json:"totalQty"`
	SizeBreakdown   map[string]int           `json:"sizeBreakdown"`
	Personalization []PersonalizationPayload `json:"personalization"`
	BrandingType    string                   `json:"brandingType"`
	BrandingFileUrl string                   `json:"brandingFileUrl"`
	BrandingFile    string                   `json:"brandingFile"`
	MainLabel       string                   `json:"mainLabel"`
	OtherLabel      string                   `json:"otherLabel"`
	CustPackaging   string                   `json:"custPackaging"`
}

type LabelDetailPayload struct {
	LabelType   string `json:"labelType"`
	Description string `json:"description"`
	Genre       string `json:"genre,omitempty"`
}

type OrderItemPayload struct {
	ID                string                   `json:"id"`
	ItemSequence      int                      `json:"itemSequence"`
	Category          string                   `json:"category"`
	SubCategory       string                   `json:"subCategory"`
	ProductName       string                   `json:"productName"`
	ColorName         string                   `json:"colorName"`
	FabricName        string                   `json:"fabricName"`
	FabricComposition string                   `json:"fabricComposition,omitempty"`
	Size                     string                   `json:"size,omitempty"`
	UnitPrice                float64                  `json:"unitPrice"`
	TaxRate                  float64                  `json:"taxRate"`
	MeasurementChartAccepted bool                     `json:"measurementChartAccepted"`
	MeasurementChartComment  string                   `json:"measurementChartComment"`
	TotalQty                 int                      `json:"totalQty"`
	ClientEtd         string                   `json:"clientEtd"`
	ClientRemarks     string                   `json:"clientRemarks"`
	ProductImageUrl   string                   `json:"productImageUrl"`
	MainLabel         string                   `json:"mainLabel"`
	OtherLabel        string                   `json:"otherLabel"`
	BrandLabel        string                   `json:"brandLabel,omitempty"`
	BrandLabelGenre   string                   `json:"brandLabelGenre,omitempty"`
	BrandLabelDesc    string                   `json:"brandLabelDesc,omitempty"`
	AdditionalLabels  []LabelDetailPayload     `json:"additionalLabels,omitempty"`
	CustPackaging     string                   `json:"custPackaging"`
	Matrix            any                      `json:"matrix"`
	Brandings         []BrandingPayload        `json:"brandings"`
	Personalizations  []PersonalizationPayload `json:"personalizations"`
}

type BrandingPayload struct {
	ID              string `json:"id"`
	BrandingType    string `json:"brandingType"` // 'emb', 'print', 'dtf', 'unik', 'other'
	Position        string `json:"position"`
	Size            string `json:"size"`
	Placement       string `json:"placement"`
	Color           string `json:"color"`
	Comment         string `json:"comment"`
	BrandingFileURL string `json:"brandingFileUrl"`
}

type PersonalizationPayload struct {
	ID      string `json:"id"`
	Gender  string `json:"gender"`
	Size    string `json:"size"`
	Name    string `json:"name"`
	Number  string `json:"number"`
	Remarks string `json:"remarks"`
}

type ShippingDestPayload struct {
	ID                 string `json:"id"`
	OrderItemID        string `json:"orderItemId"`
	DestinationAddress string `json:"destinationAddress"`
	Destination        string `json:"destination"` // legacy fallback
	Quantity           int    `json:"quantity"`
	FreightMode        string `json:"freightMode"`
	Carrier            string `json:"carrier"`
	DocketNo           string `json:"docketNo"`
	TargetEtd          string `json:"targetEtd"`
}

// SuggestNextOrderNo generates format: MMYY0000 (e.g. 11260001 for November 2026)
func (s *Service) SuggestNextOrderNo() (string, error) {
	now := time.Now()
	prefix := now.Format("0106") // MM = 01, YY = 06 -> e.g. "1126" in Nov 2026

	var lastOrderNo string
	// Filter with GLOB 'MMYY[0-9][0-9][0-9][0-9]' so non-numeric suffixes are ignored
	pattern := fmt.Sprintf("%s[0-9][0-9][0-9][0-9]", prefix)
	err := s.db.QueryRow(`
		SELECT production_order_no FROM orders
		WHERE production_order_no GLOB ?
		ORDER BY production_order_no DESC LIMIT 1
	`, pattern).Scan(&lastOrderNo)

	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("database query failed for next order no: %w", err)
	}
	if errors.Is(err, sql.ErrNoRows) || lastOrderNo == "" {
		return fmt.Sprintf("%s0001", prefix), nil
	}

	suffix := strings.TrimPrefix(lastOrderNo, prefix)
	var seq int
	if n, err := fmt.Sscanf(suffix, "%d", &seq); err == nil && n == 1 && seq > 0 {
		return fmt.Sprintf("%s%04d", prefix, seq+1), nil
	}

	return fmt.Sprintf("%s0001", prefix), nil
}

// computeMatrixSum recursively traverses map[string]any or map[string]int to calculate sum
func computeMatrixSum(matrix any) (int, error) {
	if matrix == nil {
		return 0, nil
	}
	total := 0
	switch m := matrix.(type) {
	case json.Number:
		n, err := m.Int64()
		if err != nil {
			return 0, fmt.Errorf("invalid json number %v: %w", m, err)
		}
		if n < 0 {
			return 0, fmt.Errorf("negative quantity not allowed: %d", n)
		}
		return int(n), nil
	case map[string]int:
		for _, v := range m {
			if v < 0 {
				return 0, fmt.Errorf("negative quantity not allowed: %d", v)
			}
			total += v
		}
	case map[string]float64:
		for _, v := range m {
			if v < 0 || float64(int(v)) != v {
				return 0, fmt.Errorf("fractional or negative quantity not allowed: %v", v)
			}
			total += int(v)
		}
	case map[string]any:
		for k, v := range m {
			switch val := v.(type) {
			case json.Number:
				n, err := val.Int64()
				if err != nil || n < 0 {
					return 0, fmt.Errorf("invalid or negative quantity at key %q: %v", k, val)
				}
				total += int(n)
			case float64:
				if val < 0 || float64(int(val)) != val {
					return 0, fmt.Errorf("fractional or negative quantity at key %q: %v", k, val)
				}
				total += int(val)
			case int:
				if val < 0 {
					return 0, fmt.Errorf("negative quantity not allowed at key %q: %d", k, val)
				}
				total += val
			case map[string]any:
				sub, err := computeMatrixSum(val)
				if err != nil {
					return 0, err
				}
				total += sub
			case nil:
				// ignore nil entries
			default:
				return 0, fmt.Errorf("unsupported matrix value type %T at key %q", val, k)
			}
		}
	default:
		return 0, fmt.Errorf("unsupported matrix structure: %T", matrix)
	}
	return total, nil
}

// CreateOrder books an order with multi-product items, runs math lock-up checker,
// writes bi-temporal graph nodes and edges, and registers workflow events.
func (s *Service) CreateOrder(p CreateOrderPayload) (map[string]any, error) {
	orderNo := strings.TrimSpace(p.OrderNo)
	if orderNo == "" {
		orderNo = strings.TrimSpace(p.ProductionOrderNo)
	}
	if orderNo == "" {
		orderNo = strings.TrimSpace(p.FpccOrderNo)
	}
	if orderNo == "" {
		var err error
		orderNo, err = s.SuggestNextOrderNo()
		if err != nil {
			return nil, err
		}
	}

	clientName := strings.TrimSpace(p.ClientName)
	if clientName == "" {
		return nil, fmt.Errorf("clientName is required")
	}

	contactPerson := strings.TrimSpace(p.ContactPerson)
	if contactPerson == "" {
		contactPerson = strings.TrimSpace(p.ClientContactPerson)
	}

	gstin := strings.TrimSpace(p.Gstin)
	if gstin == "" {
		gstin = strings.TrimSpace(p.GstNo)
	}

	targetEtd := p.TargetEtd
	if targetEtd == "" {
		targetEtd = p.Etd
	}

	now := time.Now()
	nowMs := now.UnixNano() / int64(time.Millisecond)
	todayStr := now.Format("2006-01-02")
	bookingDate := p.BookingDate
	if bookingDate == "" {
		bookingDate = p.Date
	}
	if bookingDate == "" {
		bookingDate = todayStr
	}

	// 1. Normalize Items: fallback to legacy fields if items slice is empty
	items := p.Items
	if len(items) == 0 && p.ProductName != "" {
		legacyMatrix := make(map[string]any)
		for k, v := range p.SizeBreakdown {
			legacyMatrix[k] = v
		}
		var legacyBrandings []BrandingPayload
		if p.BrandingType != "" {
			bType := strings.ToLower(strings.TrimSpace(p.BrandingType))
			switch bType {
			case "emb", "print", "dtf", "unik":
				// valid
			default:
				bType = "other"
			}
			legacyBrandings = append(legacyBrandings, BrandingPayload{
				ID:              fmt.Sprintf("bnd_%d_%d", nowMs, mrand.Intn(10000)),
				BrandingType:    bType,
				Placement:       p.BrandingType,
				BrandingFileURL: p.BrandingFileUrl,
			})
		}
		items = append(items, OrderItemPayload{
			ID:               fmt.Sprintf("item_%s_1", orderNo),
			ItemSequence:     1,
			Category:         p.Category,
			SubCategory:      p.SubCategory,
			ProductName:      p.ProductName,
			ColorName:        p.ColorName,
			FabricName:       p.FabricName,
			UnitPrice:        p.UnitPrice,
			TotalQty:         p.TotalQty,
			ClientEtd:        targetEtd,
			ClientRemarks:    p.ClientComment,
			MainLabel:        p.MainLabel,
			OtherLabel:       p.OtherLabel,
			CustPackaging:    p.CustPackaging,
			Matrix:           legacyMatrix,
			Brandings:        legacyBrandings,
			Personalizations: p.Personalization,
		})
	}

	if len(items) == 0 {
		return nil, fmt.Errorf("order must contain at least one product item")
	}

	// 2. Strict Math Checker & Personalization Rule Verification
	totalOrderQty := 0
	totalOrderValue := 0.0

	for i, item := range items {
		if strings.TrimSpace(item.ProductName) == "" {
			return nil, fmt.Errorf("item #%d product name is required", i+1)
		}
		if item.TotalQty <= 0 {
			return nil, fmt.Errorf("item #%d (%s) total quantity must be greater than 0", i+1, item.ProductName)
		}

		// Category discrimination for Non-Apparel
		isNonApparel := strings.EqualFold(strings.TrimSpace(item.Category), "Non Apparel") ||
			strings.EqualFold(strings.TrimSpace(item.Category), "Non-Apparel")

		// If Non-Apparel and single size is provided without a matrix, initialize single-size matrix
		if isNonApparel {
			mSum, err := computeMatrixSum(items[i].Matrix)
			if err != nil {
				return nil, fmt.Errorf("non-apparel item #%d (%s) matrix error: %w", i+1, item.ProductName, err)
			}
			if items[i].Size != "" && (items[i].Matrix == nil || mSum == 0) {
				items[i].Matrix = map[string]any{
					"General": map[string]any{
						items[i].Size: item.TotalQty,
					},
				}
			} else if mSum > 0 && mSum != item.TotalQty {
				return nil, fmt.Errorf("math checker violation on non-apparel item #%d (%s): matrix sum (%d) does not match total quantity (%d). action locked",
					i+1, item.ProductName, mSum, item.TotalQty)
			}
		} else {
			// Math Checker: For Apparel, Matrix sum must strictly equal TotalQty
			matrixSum, err := computeMatrixSum(item.Matrix)
			if err != nil {
				return nil, fmt.Errorf("item #%d (%s) matrix error: %w", i+1, item.ProductName, err)
			}
			if matrixSum > 0 && matrixSum != item.TotalQty {
				return nil, fmt.Errorf("math checker violation on item #%d (%s): matrix sum (%d) does not match total quantity (%d). action locked",
					i+1, item.ProductName, matrixSum, item.TotalQty)
			}
		}

		// Compose Brand Label and Additional Labels into mainLabel/otherLabel if provided
		if item.BrandLabel != "" {
			brandStr := item.BrandLabel
			if item.BrandLabelDesc != "" {
				brandStr = fmt.Sprintf("%s (%s)", item.BrandLabel, item.BrandLabelDesc)
			}
			if items[i].MainLabel != "" && items[i].MainLabel != item.BrandLabel {
				items[i].MainLabel = fmt.Sprintf("%s; %s", items[i].MainLabel, brandStr)
			} else {
				items[i].MainLabel = brandStr
			}
		}
		if len(item.AdditionalLabels) > 0 {
			var labelSummaries []string
			for _, al := range item.AdditionalLabels {
				labelType := strings.TrimSpace(al.LabelType)
				if labelType != "" {
					desc := strings.TrimSpace(al.Description)
					genre := strings.TrimSpace(al.Genre)
					detail := labelType
					if genre != "" && desc != "" {
						detail = fmt.Sprintf("%s [%s]: %s", labelType, genre, desc)
					} else if desc != "" {
						detail = fmt.Sprintf("%s: %s", labelType, desc)
					} else if genre != "" {
						detail = fmt.Sprintf("%s [%s]", labelType, genre)
					}
					labelSummaries = append(labelSummaries, detail)
				}
			}
			if len(labelSummaries) > 0 {
				items[i].OtherLabel = strings.Join(labelSummaries, "; ")
			}
		}

		// Personalization rules: Only 1 alphabetical Name and 1 numerical Number
		for j, pers := range item.Personalizations {
			name := strings.TrimSpace(pers.Name)
			number := strings.TrimSpace(pers.Number)
			if name != "" && !reAlphaOnly.MatchString(name) {
				return nil, fmt.Errorf("item #%d personalization row #%d has invalid name %q: must contain alphabetical characters only",
					i+1, j+1, name)
			}
			if number != "" && !reNumericOnly.MatchString(number) {
				return nil, fmt.Errorf("item #%d personalization row #%d has invalid number %q: must contain numerical digits only",
					i+1, j+1, number)
			}
		}

		// Branding validation: type must be emb, print, dtf, unik, or other
		for j, bnd := range item.Brandings {
			bType := strings.ToLower(strings.TrimSpace(bnd.BrandingType))
			if bType == "" {
				bType = "other"
			}
			switch bType {
			case "emb", "print", "dtf", "unik", "other":
				items[i].Brandings[j].BrandingType = bType
			default:
				items[i].Brandings[j].BrandingType = "other"
			}
		}

		totalOrderQty += item.TotalQty
		totalOrderValue += float64(item.TotalQty) * item.UnitPrice
	}

	// Calculate grand commercial valuation
	grandValuation := totalOrderValue
	if p.TaxBilling == "Extra" {
		grandValuation += totalOrderValue * (p.TaxRate / 100.0)
	}

	sourceChannel := p.SourceChannel
	if sourceChannel == "" {
		sourceChannel = "manual"
	}

	// Transaction: Atomic Write across Projections, Graph Nodes, and Outbox Events
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	// 1. Resolve or Register Client Entity
	var clientID string
	err = tx.QueryRow("SELECT id FROM master_entities WHERE name = ? AND (entity_type = 'client' OR entity_type = 'both') LIMIT 1", clientName).Scan(&clientID)
	if errors.Is(err, sql.ErrNoRows) {
		clientID = fmt.Sprintf("ent_client_%d_%d", nowMs, mrand.Intn(10000))
		_, err = tx.Exec(`
			INSERT INTO master_entities (id, name, entity_type, contact_person, phone, email, gstin, address, created_at)
			VALUES (?, ?, 'client', ?, ?, ?, ?, ?, ?)
		`, clientID, clientName, contactPerson, p.Phone, p.Email, gstin, p.ShippingAddress, nowMs)
		if err != nil {
			return nil, fmt.Errorf("failed to register client entity: %w", err)
		}
	} else if err != nil {
		return nil, fmt.Errorf("failed to query client entity: %w", err)
	}

	// 2. Insert Order Header Projection
	orderID := fmt.Sprintf("ord_%s", orderNo)
	firstItem := items[0]
	displayProductName := firstItem.ProductName
	if len(items) > 1 {
		displayProductName = fmt.Sprintf("%s + %d item(s)", firstItem.ProductName, len(items)-1)
	}

	firstMatrixJSON, err := json.Marshal(firstItem.Matrix)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal first item matrix: %w", err)
	}
	shippingLocsJSON, err := json.Marshal(p.ShippingLocations)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal shipping locations: %w", err)
	}

	orderQuery := `
		INSERT INTO orders (
			id, production_order_no, sales_order_no, order_type, booking_date,
			client_id, client_name, contact_person, phone, email, billing_address, shipping_address, gstin,
			category, sub_category, product_name, color_name, fabric_name, gender,
			unit_price, tax_rate, tax_billing, freight_mode, freight_cost,
			total_qty, size_breakdown_json, multiple_shipping, shipping_locations_json, personalization_json,
			branding_type, branding_file_url, main_label, other_label, cust_packaging,
			client_comment, target_etd, status, source_channel, total_order_value, created_at, updated_at
		) VALUES (
			?, ?, ?, ?, ?,
			?, ?, ?, ?, ?, ?, ?, ?,
			?, ?, ?, ?, ?, ?,
			?, ?, ?, ?, ?,
			?, ?, ?, ?, ?,
			?, ?, ?, ?, ?,
			?, ?, 'BOOKED', ?, ?, ?, ?
		)
	`
	_, err = tx.Exec(orderQuery,
		orderID, orderNo, p.SalesOrderNo, p.OrderType, bookingDate,
		clientID, clientName, contactPerson, p.Phone, p.Email, p.BillingAddress, p.ShippingAddress, gstin,
		firstItem.Category, firstItem.SubCategory, displayProductName, firstItem.ColorName, firstItem.FabricName, "Multi",
		firstItem.UnitPrice, p.TaxRate, p.TaxBilling, p.FreightMode, p.FreightCost,
		totalOrderQty, string(firstMatrixJSON), len(p.ShippingLocations) > 1, string(shippingLocsJSON), "[]",
		firstItem.MainLabel, firstItem.ProductImageUrl, firstItem.MainLabel, firstItem.OtherLabel, firstItem.CustPackaging,
		p.ClientComment, targetEtd, sourceChannel, grandValuation, nowMs, nowMs,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to insert order projection: %w", err)
	}

	// 3. Insert into Unified Graph (ORDER Node)
	orderNodeProps := map[string]any{
		"production_order_no": orderNo,
		"sales_order_no":      p.SalesOrderNo,
		"order_type":          p.OrderType,
		"client_name":         clientName,
		"total_qty":           totalOrderQty,
		"total_order_value":   grandValuation,
		"source_channel":      sourceChannel,
		"item_count":          len(items),
		"status":              "BOOKED",
	}
	_, err = s.graph.InsertNode(tx, graph.TypeOrder, orderNodeProps, orderID)
	if err != nil {
		return nil, fmt.Errorf("failed to insert order graph node: %w", err)
	}

	// Edge: (ORDER) -[:ORDERED_BY]-> (CLIENT)
	_, err = s.graph.InsertEdge(tx, orderID, clientID, graph.EdgeOrderedBy, map[string]any{
		"booking_date": bookingDate,
		"total_qty":    totalOrderQty,
		"total_value":  grandValuation,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to insert graph edge ORDERED_BY: %w", err)
	}

	// 4. Insert Product Line Items, Brandings, and Personalizations
	for idx, item := range items {
		itemID := item.ID
		if itemID == "" {
			itemID = fmt.Sprintf("item_%s_%d_%d", orderNo, idx+1, nowMs%10000)
		}
		itemMatrixJSON, err := json.Marshal(item.Matrix)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal item #%d matrix: %w", idx+1, err)
		}

		brandLabel := strings.TrimSpace(item.BrandLabel)
		if brandLabel == "" {
			brandLabel = item.MainLabel
		}
		mainLabel := strings.TrimSpace(item.MainLabel)
		if mainLabel == "" {
			mainLabel = brandLabel
		}
		addLabels := item.AdditionalLabels
		if addLabels == nil {
			addLabels = []LabelDetailPayload{}
		}
		addLabelsJSON, _ := json.Marshal(addLabels)

		itemQuery := `
			INSERT INTO order_items (
				id, order_id, item_sequence, category, sub_category, product_name,
				color_name, fabric_name, fabric_composition, unit_price, tax_rate,
				measurement_chart_accepted, measurement_chart_comment,
				total_qty, client_etd, client_remarks,
				product_image_url, main_label, other_label, brand_label, brand_label_genre, brand_label_desc,
				additional_labels_json, cust_packaging, matrix_json, created_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`
		_, err = tx.Exec(itemQuery,
			itemID, orderID, idx+1, item.Category, item.SubCategory, item.ProductName,
			item.ColorName, item.FabricName, item.FabricComposition, item.UnitPrice, item.TaxRate,
			item.MeasurementChartAccepted, item.MeasurementChartComment,
			item.TotalQty, item.ClientEtd, item.ClientRemarks,
			item.ProductImageUrl, mainLabel, item.OtherLabel, brandLabel, item.BrandLabelGenre, item.BrandLabelDesc,
			string(addLabelsJSON), item.CustPackaging, string(itemMatrixJSON), nowMs,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to insert order item #%d: %w", idx+1, err)
		}

		// Graph Node: ORDER_ITEM
		itemNodeProps := map[string]any{
			"order_id":          orderID,
			"sequence":          idx + 1,
			"product_name":      item.ProductName,
			"category":          item.Category,
			"sub_category":      item.SubCategory,
			"color_name":        item.ColorName,
			"unit_price":        item.UnitPrice,
			"total_qty":         item.TotalQty,
			"product_image_url": item.ProductImageUrl,
		}
		_, err = s.graph.InsertNode(tx, graph.TypeOrderItem, itemNodeProps, itemID)
		if err != nil {
			return nil, fmt.Errorf("failed to insert graph node for item #%d: %w", idx+1, err)
		}

		// Edge: (ORDER) -[:HAS_ITEM]-> (ORDER_ITEM)
		_, err = s.graph.InsertEdge(tx, orderID, itemID, graph.EdgeHasItem, map[string]any{
			"sequence":  idx + 1,
			"total_qty": item.TotalQty,
		})
		if err != nil {
			return nil, fmt.Errorf("failed to insert edge HAS_ITEM: %w", err)
		}

		// Brandings
		for bIdx, bnd := range item.Brandings {
			bndID := bnd.ID
			if bndID == "" {
				bndID = fmt.Sprintf("bnd_%s_%d_%d_%d", orderNo, idx+1, bIdx+1, nowMs%10000)
			}
			bndQuery := `
				INSERT INTO order_item_brandings (
					id, order_item_id, order_id, branding_type, position, size,
					placement, color, comment, branding_file_url, created_at
				) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			`
			_, err = tx.Exec(bndQuery,
				bndID, itemID, orderID, bnd.BrandingType, bnd.Position, bnd.Size,
				bnd.Placement, bnd.Color, bnd.Comment, bnd.BrandingFileURL, nowMs,
			)
			if err != nil {
				return nil, fmt.Errorf("failed to insert branding #%d on item #%d: %w", bIdx+1, idx+1, err)
			}

			// Graph Node: BRANDING
			bndProps := map[string]any{
				"order_id":      orderID,
				"order_item_id": itemID,
				"branding_type": bnd.BrandingType,
				"position":      bnd.Position,
				"file_url":      bnd.BrandingFileURL,
			}
			_, _ = s.graph.InsertNode(tx, graph.TypeBranding, bndProps, bndID)
			_, _ = s.graph.InsertEdge(tx, itemID, bndID, graph.EdgeHasBranding, map[string]any{
				"branding_type": bnd.BrandingType,
			})
		}

		// Personalizations
		for pIdx, pers := range item.Personalizations {
			if strings.TrimSpace(pers.Name) == "" && strings.TrimSpace(pers.Number) == "" {
				continue
			}
			persID := pers.ID
			if persID == "" {
				persID = fmt.Sprintf("pers_%s_%d_%d_%d", orderNo, idx+1, pIdx+1, nowMs%10000)
			}
			persQuery := `
				INSERT INTO order_personalizations (
					id, order_item_id, order_id, gender, size, name, number, remarks, created_at
				) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
			`
			_, err = tx.Exec(persQuery,
				persID, itemID, orderID, pers.Gender, pers.Size, pers.Name, pers.Number, pers.Remarks, nowMs,
			)
			if err != nil {
				return nil, fmt.Errorf("failed to insert personalization #%d on item #%d: %w", pIdx+1, idx+1, err)
			}

			// Graph Node: PERSONALIZATION
			persProps := map[string]any{
				"gender": pers.Gender,
				"size":   pers.Size,
				"name":   pers.Name,
				"number": pers.Number,
			}
			_, _ = s.graph.InsertNode(tx, graph.TypePersonalization, persProps, persID)
			_, _ = s.graph.InsertEdge(tx, itemID, persID, graph.EdgeHasPersonalization, map[string]any{
				"size": pers.Size,
			})
		}
	}

	// 5. Insert Multi-Shipping Destinations
	for sIdx, dest := range p.ShippingLocations {
		addr := strings.TrimSpace(dest.DestinationAddress)
		if addr == "" {
			addr = strings.TrimSpace(dest.Destination)
		}
		if addr == "" {
			continue
		}
		destID := dest.ID
		if destID == "" {
			destID = fmt.Sprintf("dest_%s_%d_%d", orderNo, sIdx+1, nowMs%10000)
		}
		fMode := dest.FreightMode
		if fMode == "" {
			fMode = p.FreightMode
		}
		destQuery := `
			INSERT INTO order_shipping_destinations (
				id, order_id, order_item_id, destination_address, quantity, freight_mode, carrier, docket_no, target_etd, created_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`
		var itemIDVal *string
		if dest.OrderItemID != "" {
			itemIDVal = &dest.OrderItemID
		}
		_, err = tx.Exec(destQuery, destID, orderID, itemIDVal, addr, dest.Quantity, fMode, dest.Carrier, dest.DocketNo, dest.TargetEtd, nowMs)
		if err != nil {
			return nil, fmt.Errorf("failed to insert shipping destination #%d: %w", sIdx+1, err)
		}

		// Graph Node: SHIPPING_DESTINATION
		destProps := map[string]any{
			"address":  addr,
			"quantity": dest.Quantity,
			"freight":  fMode,
			"carrier":  dest.Carrier,
		}
		_, _ = s.graph.InsertNode(tx, graph.TypeShippingDestination, destProps, destID)
		_, _ = s.graph.InsertEdge(tx, orderID, destID, graph.EdgeShipsTo, map[string]any{
			"quantity": dest.Quantity,
		})
	}

	// 6. Emit Domain Event to Outbox
	_, err = s.workflow.EmitEvent(tx, orderID, "ORDER_BOOKED", map[string]any{
		"order_id":            orderID,
		"production_order_no": orderNo,
		"client_name":         clientName,
		"total_qty":           totalOrderQty,
		"grand_valuation":     grandValuation,
		"item_count":          len(items),
		"source_channel":      sourceChannel,
	}, 0)
	if err != nil {
		return nil, fmt.Errorf("failed to emit ORDER_BOOKED event: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	// Background asynchronous event processing
	go func() {
		_, _ = s.workflow.ProcessPendingEvents()
	}()

	return map[string]any{
		"success":           true,
		"productionOrderNo": orderNo,
		"id":                orderID,
		"totalQty":          totalOrderQty,
		"grandValuation":    grandValuation,
		"itemCount":         len(items),
	}, nil
}

// GetOrder retrieves full order details including line items, embellishments,
// personalizations, and multi-shipping destinations.
func (s *Service) GetOrder(orderNo string) (map[string]any, error) {
	var o struct {
		ID                  string
		OrderNo             string
		SalesOrderNo        sql.NullString
		OrderType           string
		BookingDate         string
		ClientID            string
		ClientName          string
		ContactPerson       sql.NullString
		Phone               sql.NullString
		Email               sql.NullString
		BillingAddress      sql.NullString
		ShippingAddress     sql.NullString
		Gstin               sql.NullString
		Category            string
		SubCategory         string
		ProductName         string
		ColorName           string
		FabricName          sql.NullString
		Gender              string
		UnitPrice           float64
		TaxRate             float64
		TaxBilling          string
		FreightMode         string
		FreightCost         string
		TotalQty            int
		SizeBreakdownStr    sql.NullString
		MultipleShipping    int
		ShippingLocsStr     sql.NullString
		PersonalizationStr  sql.NullString
		BrandingType        sql.NullString
		BrandingFileUrl     sql.NullString
		MainLabel           sql.NullString
		OtherLabel          sql.NullString
		CustPackaging       sql.NullString
		ClientComment       sql.NullString
		TargetEtd           sql.NullString
		Status              string
		SourceChannel       sql.NullString
		TotalOrderValue     sql.NullFloat64
	}

	query := `
		SELECT id, production_order_no, sales_order_no, order_type, booking_date,
		       client_id, client_name, contact_person, phone, email, billing_address, shipping_address, gstin,
		       category, sub_category, product_name, color_name, fabric_name, gender,
		       unit_price, tax_rate, tax_billing, freight_mode, freight_cost,
		       total_qty, size_breakdown_json, multiple_shipping, shipping_locations_json, personalization_json,
		       branding_type, branding_file_url, main_label, other_label, cust_packaging,
		       client_comment, target_etd, status, source_channel, total_order_value
		FROM orders WHERE production_order_no = ?
	`
	err := s.db.QueryRow(query, orderNo).Scan(
		&o.ID, &o.OrderNo, &o.SalesOrderNo, &o.OrderType, &o.BookingDate,
		&o.ClientID, &o.ClientName, &o.ContactPerson, &o.Phone, &o.Email, &o.BillingAddress, &o.ShippingAddress, &o.Gstin,
		&o.Category, &o.SubCategory, &o.ProductName, &o.ColorName, &o.FabricName, &o.Gender,
		&o.UnitPrice, &o.TaxRate, &o.TaxBilling, &o.FreightMode, &o.FreightCost,
		&o.TotalQty, &o.SizeBreakdownStr, &o.MultipleShipping, &o.ShippingLocsStr, &o.PersonalizationStr,
		&o.BrandingType, &o.BrandingFileUrl, &o.MainLabel, &o.OtherLabel, &o.CustPackaging,
		&o.ClientComment, &o.TargetEtd, &o.Status, &o.SourceChannel, &o.TotalOrderValue,
	)
	if err != nil {
		return nil, err
	}

	// 1. Fetch Line Items from order_items
	itemRows, err := s.db.Query(`
		SELECT id, item_sequence, category, sub_category, product_name, color_name,
		       fabric_name, COALESCE(fabric_composition, ''), unit_price,
		       COALESCE(tax_rate, 0.0), COALESCE(measurement_chart_accepted, 0), COALESCE(measurement_chart_comment, ''),
		       total_qty, client_etd, client_remarks,
		       product_image_url, main_label, other_label,
		       COALESCE(brand_label, ''), COALESCE(brand_label_genre, ''), COALESCE(brand_label_desc, ''),
		       COALESCE(additional_labels_json, '[]'),
		       cust_packaging, matrix_json
		FROM order_items WHERE order_id = ? ORDER BY item_sequence ASC
	`, o.ID)

	items := make([]map[string]any, 0)
	if err == nil {
		defer itemRows.Close()
		for itemRows.Next() {
			var itID, itCat, itSub, itProd, itColor string
			var itSeq, itQty, itMcAcc int
			var itPrice, itTaxRate float64
			var itFab, itFabComp, itMcComment, itEtd, itRem, itImg, itMain, itOther, itBrandLbl, itBrandGenre, itBrandDesc, itAddLabels, itPkg, itMatrix sql.NullString

			_ = itemRows.Scan(
				&itID, &itSeq, &itCat, &itSub, &itProd, &itColor,
				&itFab, &itFabComp, &itPrice, &itTaxRate, &itMcAcc, &itMcComment,
				&itQty, &itEtd, &itRem,
				&itImg, &itMain, &itOther, &itBrandLbl, &itBrandGenre, &itBrandDesc,
				&itAddLabels, &itPkg, &itMatrix,
			)

			var matrixObj any
			if itMatrix.Valid && itMatrix.String != "" {
				_ = json.Unmarshal([]byte(itMatrix.String), &matrixObj)
			}

			addLabels := make([]LabelDetailPayload, 0)
			if itAddLabels.Valid && itAddLabels.String != "" {
				_ = json.Unmarshal([]byte(itAddLabels.String), &addLabels)
			}
			brandLbl := itBrandLbl.String
			if brandLbl == "" {
				brandLbl = itMain.String
			}

			// Fetch Brandings for this item (non-nil slice so JSON never returns null)
			brandings := make([]map[string]any, 0)
			bRows, bErr := s.db.Query(`
				SELECT id, branding_type, position, size, placement, color, comment, branding_file_url
				FROM order_item_brandings WHERE order_item_id = ?
			`, itID)
			if bErr == nil {
				for bRows.Next() {
					var bID, bType string
					var bPos, bSize, bPlace, bCol, bComm, bFile sql.NullString
					_ = bRows.Scan(&bID, &bType, &bPos, &bSize, &bPlace, &bCol, &bComm, &bFile)
					brandings = append(brandings, map[string]any{
						"id":              bID,
						"brandingType":    bType,
						"position":        bPos.String,
						"size":            bSize.String,
						"placement":       bPlace.String,
						"color":           bCol.String,
						"comment":         bComm.String,
						"brandingFileUrl": bFile.String,
					})
				}
				bRows.Close()
			}

			// Fetch Personalizations for this item (non-nil slice)
			personalizations := make([]map[string]any, 0)
			pRows, pErr := s.db.Query(`
				SELECT id, gender, size, name, number, remarks
				FROM order_personalizations WHERE order_item_id = ?
			`, itID)
			if pErr == nil {
				for pRows.Next() {
					var pID, pGender, pSize, pName, pNumber string
					var pRemarks sql.NullString
					_ = pRows.Scan(&pID, &pGender, &pSize, &pName, &pNumber, &pRemarks)
					personalizations = append(personalizations, map[string]any{
						"id":      pID,
						"gender":  pGender,
						"size":    pSize,
						"name":    pName,
						"number":  pNumber,
						"remarks": pRemarks.String,
					})
				}
				pRows.Close()
			}

			items = append(items, map[string]any{
				"id":                itID,
				"itemSequence":      itSeq,
				"category":          itCat,
				"subCategory":       itSub,
				"productName":       itProd,
				"colorName":         itColor,
				"fabricName":        itFab.String,
				"fabricComposition":        itFabComp.String,
				"unitPrice":                itPrice,
				"taxRate":                  itTaxRate,
				"measurementChartAccepted": itMcAcc == 1,
				"measurementChartComment":  itMcComment.String,
				"totalQty":                 itQty,
				"clientEtd":         itEtd.String,
				"clientRemarks":     itRem.String,
				"productImageUrl":   itImg.String,
				"mainLabel":         itMain.String,
				"otherLabel":        itOther.String,
				"brandLabel":        brandLbl,
				"brandLabelGenre":   itBrandGenre.String,
				"brandLabelDesc":    itBrandDesc.String,
				"additionalLabels":  addLabels,
				"custPackaging":     itPkg.String,
				"matrix":            matrixObj,
				"brandings":         brandings,
				"personalizations":  personalizations,
			})
		}
	}

	// 2. Fetch Shipping Destinations
	shippingDests := make([]map[string]any, 0)
	sRows, err := s.db.Query(`
		SELECT id, order_item_id, destination_address, quantity, freight_mode, carrier, docket_no, target_etd
		FROM order_shipping_destinations WHERE order_id = ?
	`, o.ID)
	if err == nil {
		defer sRows.Close()
		for sRows.Next() {
			var sID, sAddr, sFMode string
			var sItem sql.NullString
			var sQty int
			var sCarrier, sDocket, sEtd sql.NullString
			_ = sRows.Scan(&sID, &sItem, &sAddr, &sQty, &sFMode, &sCarrier, &sDocket, &sEtd)
			shippingDests = append(shippingDests, map[string]any{
				"id":                 sID,
				"orderItemId":        sItem.String,
				"destinationAddress": sAddr,
				"destination":        sAddr,
				"quantity":           sQty,
				"freightMode":        sFMode,
				"carrier":            sCarrier.String,
				"docketNo":           sDocket.String,
				"targetEtd":          sEtd.String,
			})
		}
	}

	// Fallback to legacy single-item view if items is empty
	if len(items) == 0 {
		var sizeBreakdown map[string]int
		if o.SizeBreakdownStr.Valid {
			_ = json.Unmarshal([]byte(o.SizeBreakdownStr.String), &sizeBreakdown)
		}
		items = append(items, map[string]any{
			"id":                fmt.Sprintf("item_%s_1", o.OrderNo),
			"itemSequence":      1,
			"category":          o.Category,
			"subCategory":       o.SubCategory,
			"productName":       o.ProductName,
			"colorName":         o.ColorName,
			"fabricName":        o.FabricName.String,
			"fabricComposition": "",
			"unitPrice":         o.UnitPrice,
			"totalQty":          o.TotalQty,
			"matrix":            sizeBreakdown,
			"mainLabel":         o.MainLabel.String,
			"otherLabel":        o.OtherLabel.String,
			"brandLabel":        o.MainLabel.String,
			"brandLabelGenre":   "",
			"brandLabelDesc":    "",
			"additionalLabels":  make([]LabelDetailPayload, 0),
			"custPackaging":     o.CustPackaging.String,
			"productImageUrl":   o.BrandingFileUrl.String,
			"brandings":         make([]map[string]any, 0),
			"personalizations":  make([]map[string]any, 0),
		})
	}

	return map[string]any{
		"id":                  o.ID,
		"production_order_no": o.OrderNo,
		"sales_order_no":      o.SalesOrderNo.String,
		"order_type":          o.OrderType,
		"booking_date":        o.BookingDate,
		"client_id":           o.ClientID,
		"client_name":         o.ClientName,
		"contact_person":      o.ContactPerson.String,
		"phone":               o.Phone.String,
		"email":               o.Email.String,
		"billing_address":     o.BillingAddress.String,
		"shipping_address":    o.ShippingAddress.String,
		"gstin":               o.Gstin.String,
		"tax_rate":            o.TaxRate,
		"tax_billing":         o.TaxBilling,
		"freight_mode":        o.FreightMode,
		"freight_cost":        o.FreightCost,
		"total_qty":           o.TotalQty,
		"total_order_value":   o.TotalOrderValue.Float64,
		"source_channel":      o.SourceChannel.String,
		"client_comment":      o.ClientComment.String,
		"target_etd":          o.TargetEtd.String,
		"status":              o.Status,
		"items":               items,
		"shippingLocations":   shippingDests,
		"productionPipeline":  s.ComputeProductionPipeline(o.ID, o.OrderNo, o.TotalQty, o.Status),
	}, nil
}

type ProductionPipeline struct {
	Booked           string `json:"booked"`           // "Done"
	FabricStatus     string `json:"fabricStatus"`     // "inhouse" | "to be ordered"
	AccessoryStatus  string `json:"accessoryStatus"`  // "inhouse" | "to be ordered"
	CutStatus        string `json:"cutStatus"`        // "Done" | "WIP" | "Pending"
	CutQty           int    `json:"cutQty"`
	RFMrStatus       string `json:"rfmrStatus"`       // "Done" | "Pending"
	RFMStatus        string `json:"rfmStatus"`        // "Done" | "WIP" | "Pending"
	BrandingStatus   string `json:"brandingStatus"`   // "done" | "wip" | "pending"
	FinishedStatus   string `json:"finishedStatus"`   // "Done" | "WIP" | "Pending"
	FinishedQty      int    `json:"finishedQty"`
	PackedStatus     string `json:"packedStatus"`     // "Done" | "WIP" | "Pending"
	PackedQty        int    `json:"packedQty"`
	DispatchedStatus string `json:"dispatchedStatus"` // "Done" | "Pending"
	CurrentStage     string `json:"currentStage"`
}

// ComputeProductionPipeline derives live Production Sheet stages from real floor & warehouse events.
func (s *Service) ComputeProductionPipeline(orderID, orderNo string, orderQty int, orderStatus string) ProductionPipeline {
	p := ProductionPipeline{
		Booked:           "Done",
		FabricStatus:     "to be ordered",
		AccessoryStatus:  "to be ordered",
		CutStatus:        "Pending",
		RFMrStatus:       "Pending",
		RFMStatus:        "Pending",
		BrandingStatus:   "pending",
		FinishedStatus:   "Pending",
		PackedStatus:     "Pending",
		DispatchedStatus: "Pending",
		CurrentStage:     "Booked",
	}

	// 1. Fabric & Accessory Status (from stock_ledgers, parent_inward_lots QC'd/counted, or order_bom_lines shortfall)
	var fabIssued, accIssued int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM cutting_jobs WHERE order_id = ? OR production_order_no = ?`, orderID, orderNo).Scan(&fabIssued)
	if fabIssued > 0 {
		p.FabricStatus = "inhouse"
	} else {
		var bomFabShortfall int
		var bomFabCount int
		_ = s.db.QueryRow(`
			SELECT COUNT(*), COALESCE(SUM(CASE WHEN shortfall_qty > 0 THEN 1 ELSE 0 END), 0)
			FROM order_bom_lines WHERE order_id = ? AND lower(line_type) LIKE '%fabric%'
		`, orderID).Scan(&bomFabCount, &bomFabShortfall)
		if bomFabCount > 0 && bomFabShortfall == 0 {
			p.FabricStatus = "inhouse"
		} else {
			var inhouseFab int
			_ = s.db.QueryRow(`SELECT COUNT(*) FROM parent_inward_lots WHERE lower(inward_type) = 'fabric' AND status IN ('COUNTED', 'QC_PASSED')`).Scan(&inhouseFab)
			if inhouseFab > 0 && orderStatus != "BOOKED" {
				p.FabricStatus = "inhouse"
			}
		}
	}

	var bomAccCount, bomAccShortfall int
	_ = s.db.QueryRow(`
		SELECT COUNT(*), COALESCE(SUM(CASE WHEN shortfall_qty > 0 THEN 1 ELSE 0 END), 0)
		FROM order_bom_lines WHERE order_id = ? AND lower(line_type) NOT LIKE '%fabric%'
	`, orderID).Scan(&bomAccCount, &bomAccShortfall)
	if bomAccCount > 0 && bomAccShortfall == 0 {
		p.AccessoryStatus = "inhouse"
	} else {
		_ = s.db.QueryRow(`SELECT COUNT(*) FROM parent_inward_lots WHERE lower(inward_type) IN ('zips','trims','label','packaging') AND status IN ('COUNTED','QC_PASSED')`).Scan(&accIssued)
		if accIssued > 0 && (orderStatus == "PLANNED" || orderStatus == "READY_FOR_EXECUTION" || orderStatus == "IN_PRODUCTION" || orderStatus == "DISPATCHED") {
			p.AccessoryStatus = "inhouse"
		}
	}

	// 2. Cut Status (from cutting_jobs + cutting_marker_entries)
	var cutJobQty, cutEntryQty int
	_ = s.db.QueryRow(`SELECT COALESCE(SUM(total_cut_qty), 0) FROM cutting_jobs WHERE order_id = ? OR production_order_no = ?`, orderID, orderNo).Scan(&cutJobQty)
	_ = s.db.QueryRow(`SELECT COALESCE(SUM(qty_cut), 0) FROM cutting_marker_entries WHERE order_no = ? AND entry_kind = 'CUTTING'`, orderNo).Scan(&cutEntryQty)
	p.CutQty = cutJobQty
	if cutEntryQty > p.CutQty {
		p.CutQty = cutEntryQty
	}
	if p.CutQty > 0 {
		if orderQty > 0 && p.CutQty >= orderQty {
			p.CutStatus = "Done"
		} else {
			p.CutStatus = "WIP"
		}
		p.FabricStatus = "inhouse"
		p.CurrentStage = "Cut"
	}

	// 3. RFM-r & RFM (from stitching_records)
	var stIssued, stReceived int
	_ = s.db.QueryRow(`SELECT COALESCE(SUM(issued_qty), 0), COALESCE(SUM(received_qty), 0) FROM stitching_records WHERE order_no = ?`, orderNo).Scan(&stIssued, &stReceived)
	if stReceived > 0 {
		p.RFMrStatus = "Done"
	}
	if stIssued > 0 {
		if orderQty > 0 && stReceived >= orderQty {
			p.RFMStatus = "Done"
		} else {
			p.RFMStatus = "WIP"
		}
		p.CurrentStage = "RFM"
	}

	// 4. Branding (from branding_challans)
	var brTotal, brDone int
	_ = s.db.QueryRow(`
		SELECT COUNT(*), COALESCE(SUM(CASE WHEN status = 'RECEIVED' THEN 1 ELSE 0 END), 0)
		FROM branding_challans WHERE order_no = ?
	`, orderNo).Scan(&brTotal, &brDone)
	if brTotal > 0 {
		if brDone == brTotal {
			p.BrandingStatus = "done"
		} else {
			p.BrandingStatus = "wip"
		}
		p.CurrentStage = "Branding"
	}

	// 5. Finished (from finishing_records)
	_ = s.db.QueryRow(`SELECT COALESCE(SUM(finished_qty), 0) FROM finishing_records WHERE order_no = ? AND lower(process_name) != 'packing'`, orderNo).Scan(&p.FinishedQty)
	if p.FinishedQty > 0 {
		if orderQty > 0 && p.FinishedQty >= orderQty {
			p.FinishedStatus = "Done"
		} else {
			p.FinishedStatus = "WIP"
		}
		p.CurrentStage = "Finished"
	}

	// 6. Packed (from packing_cartons)
	_ = s.db.QueryRow(`SELECT COALESCE(SUM(total_qty), 0) FROM packing_cartons WHERE order_no = ?`, orderNo).Scan(&p.PackedQty)
	if p.PackedQty > 0 {
		if orderQty > 0 && p.PackedQty >= orderQty {
			p.PackedStatus = "Done"
		} else {
			p.PackedStatus = "WIP"
		}
		p.CurrentStage = "Packed"
	}

	// 7. Dispatched
	var dispEvents int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM daily_plan_events WHERE order_no = ? AND upper(section) = 'DISPATCH'`, orderNo).Scan(&dispEvents)
	if strings.EqualFold(orderStatus, "DISPATCHED") || dispEvents > 0 {
		p.DispatchedStatus = "Done"
		p.CurrentStage = "Dispatched"
	}

	return p
}

func (s *Service) MarkOrderDispatched(orderNo string) error {
	res, err := s.db.Exec(`UPDATE orders SET status = 'DISPATCHED', updated_at = ? WHERE production_order_no = ?`, graph.NowMs(), orderNo)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("order %s not found", orderNo)
	}
	return nil
}

// ListOrders returns recent orders with summary totals
func (s *Service) ListOrders(limit, offset int) ([]map[string]any, error) {
	if limit <= 0 {
		limit = 200
	}
	rows, err := s.db.Query(`
		SELECT id, production_order_no, COALESCE(sales_order_no, ''), COALESCE(order_type, 'Bulk'), COALESCE(booking_date, ''),
		       client_name, product_name, color_name, fabric_name,
		       total_qty, unit_price, status, target_etd, COALESCE(total_order_value, 0.0), COALESCE(source_channel, 'manual'),
		       created_at, updated_at
		FROM orders ORDER BY created_at DESC LIMIT ? OFFSET ?
	`, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]map[string]any, 0)
	for rows.Next() {
		var id, ordNo, soNo, ordType, bookDate, client, prod, col, status string
		var fab, etd, source sql.NullString
		var qty int
		var price, totalVal float64
		var createdAt, updatedAt int64
		_ = rows.Scan(&id, &ordNo, &soNo, &ordType, &bookDate, &client, &prod, &col, &fab, &qty, &price, &status, &etd, &totalVal, &source, &createdAt, &updatedAt)
		list = append(list, map[string]any{
			"id":                  id,
			"production_order_no": ordNo,
			"sales_order_no":      soNo,
			"order_type":          ordType,
			"booking_date":        bookDate,
			"client_name":         client,
			"product_name":        prod,
			"color_name":          col,
			"fabric_name":         fab.String,
			"total_qty":           qty,
			"unit_price":          price,
			"total_order_value":   totalVal,
			"source_channel":      source.String,
			"status":              status,
			"target_etd":          etd.String,
			"created_at":          createdAt,
			"updated_at":          updatedAt,
			"productionPipeline":  s.ComputeProductionPipeline(id, ordNo, qty, status),
		})
	}
	return list, nil
}

// ---------------------------------------------------------------------------
// ROLES & ORDER EDIT ALERTS (Blocking Acknowledgement Gate)
// ---------------------------------------------------------------------------

type UserRole struct {
	Email               string `json:"email"`
	RoleName            string `json:"roleName"`
	OrderView           string `json:"orderView"`
	CanOrderEntry       bool   `json:"canOrderEntry"`
	CanOrderEdit        bool   `json:"canOrderEdit"`
	ReceivesEditMessage bool   `json:"receivesEditMessage"`
	IsMaster            bool   `json:"isMaster"`
	IsAdmin             bool   `json:"isAdmin"`
	IsActive            bool   `json:"isActive"`
}

type UserRolePayload struct {
	Email               string `json:"email"`
	RoleName            string `json:"roleName"`
	OrderView           string `json:"orderView"`
	CanOrderEntry       bool   `json:"canOrderEntry"`
	CanOrderEdit        bool   `json:"canOrderEdit"`
	ReceivesEditMessage bool   `json:"receivesEditMessage"`
	IsMaster            bool   `json:"isMaster"`
	IsAdmin             bool   `json:"isAdmin"`
	IsActive            bool   `json:"isActive"`
	Password            string `json:"password,omitempty"`
}

func hashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	digest := deriveHash(password, salt)
	return "v1$" + hex.EncodeToString(salt) + "$" + hex.EncodeToString(digest), nil
}

func deriveHash(password string, salt []byte) []byte {
	cur := append([]byte{}, salt...)
	cur = append(cur, []byte(password)...)
	sum := sha256.Sum256(cur)
	for i := 0; i < 4096; i++ {
		next := make([]byte, 0, len(salt)+len(sum))
		next = append(next, salt...)
		next = append(next, sum[:]...)
		sum = sha256.Sum256(next)
	}
	return sum[:]
}

func verifyPassword(password, stored string) bool {
	if stored == "" {
		// Initial bootstrap PIN for seeded accounts before first password change
		return subtle.ConstantTimeCompare([]byte(password), []byte("fpcc2026")) == 1
	}
	parts := strings.Split(stored, "$")
	if len(parts) != 3 || parts[0] != "v1" {
		return false
	}
	salt, err := hex.DecodeString(parts[1])
	if err != nil {
		return false
	}
	want, err := hex.DecodeString(parts[2])
	if err != nil {
		return false
	}
	got := deriveHash(password, salt)
	return subtle.ConstantTimeCompare(got, want) == 1
}

func (s *Service) ListRoles() ([]UserRole, error) {
	rows, err := s.db.Query(`
		SELECT email, role_name, order_view, can_order_entry, can_order_edit, receives_edit_message, is_master,
		       COALESCE(is_admin, 0), COALESCE(is_active, 1)
		FROM user_roles ORDER BY email ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]UserRole, 0)
	for rows.Next() {
		var r UserRole
		var e, ed, em, im, ia, act int
		if err := rows.Scan(&r.Email, &r.RoleName, &r.OrderView, &e, &ed, &em, &im, &ia, &act); err == nil {
			r.CanOrderEntry = e == 1
			r.CanOrderEdit = ed == 1
			r.ReceivesEditMessage = em == 1
			r.IsMaster = im == 1
			r.IsAdmin = ia == 1
			r.IsActive = act == 1
			out = append(out, r)
		}
	}
	return out, nil
}

func (s *Service) GetRole(email string) (UserRole, error) {
	em := strings.ToLower(strings.TrimSpace(email))
	if em == "" {
		return UserRole{}, fmt.Errorf("email is required")
	}
	var r UserRole
	var e, ed, msg, im, ia, act int
	err := s.db.QueryRow(`
		SELECT email, role_name, order_view, can_order_entry, can_order_edit, receives_edit_message, is_master,
		       COALESCE(is_admin, 0), COALESCE(is_active, 1)
		FROM user_roles WHERE lower(email) = ? LIMIT 1
	`, em).Scan(&r.Email, &r.RoleName, &r.OrderView, &e, &ed, &msg, &im, &ia, &act)
	if err != nil {
		return UserRole{}, err
	}
	r.CanOrderEntry = e == 1
	r.CanOrderEdit = ed == 1
	r.ReceivesEditMessage = msg == 1
	r.IsMaster = im == 1
	r.IsAdmin = ia == 1
	r.IsActive = act == 1
	return r, nil
}

func (s *Service) Authenticate(email, password string) (string, UserRole, error) {
	em := strings.ToLower(strings.TrimSpace(email))
	if em == "" || password == "" {
		return "", UserRole{}, fmt.Errorf("email and password are required")
	}
	var r UserRole
	var passHash string
	var e, ed, msg, im, ia, act int
	err := s.db.QueryRow(`
		SELECT email, role_name, order_view, can_order_entry, can_order_edit, receives_edit_message, is_master,
		       COALESCE(is_admin, 0), COALESCE(is_active, 1), COALESCE(password_hash, '')
		FROM user_roles WHERE lower(email) = ? LIMIT 1
	`, em).Scan(&r.Email, &r.RoleName, &r.OrderView, &e, &ed, &msg, &im, &ia, &act, &passHash)
	if err != nil {
		return "", UserRole{}, fmt.Errorf("invalid email or password")
	}
	if act == 0 {
		return "", UserRole{}, fmt.Errorf("account is deactivated; contact an administrator")
	}
	if !verifyPassword(password, passHash) {
		return "", UserRole{}, fmt.Errorf("invalid email or password")
	}

	// Upgrade blank bootstrap hash cleanly on first login
	if passHash == "" {
		if hashed, hErr := hashPassword(password); hErr == nil {
			_, _ = s.db.Exec(`UPDATE user_roles SET password_hash = ?, updated_at = ? WHERE lower(email) = ?`, hashed, graph.NowMs(), em)
		}
	}

	tokBytes := make([]byte, 32)
	if _, err := rand.Read(tokBytes); err != nil {
		return "", UserRole{}, err
	}
	token := hex.EncodeToString(tokBytes)
	now := graph.NowMs()
	exp := now + (30 * 24 * 60 * 60 * 1000) // 30 days
	_, err = s.db.Exec(`
		INSERT INTO user_sessions (token, user_email, created_at, expires_at)
		VALUES (?, ?, ?, ?)
	`, token, r.Email, now, exp)
	if err != nil {
		return "", UserRole{}, fmt.Errorf("failed creating session: %w", err)
	}

	r.CanOrderEntry = e == 1
	r.CanOrderEdit = ed == 1
	r.ReceivesEditMessage = msg == 1
	r.IsMaster = im == 1
	r.IsAdmin = ia == 1
	r.IsActive = act == 1
	return token, r, nil
}

func (s *Service) GetSessionRole(token string) (UserRole, error) {
	t := strings.TrimSpace(token)
	if t == "" {
		return UserRole{}, fmt.Errorf("missing session token")
	}
	var email string
	var exp int64
	err := s.db.QueryRow(`SELECT user_email, expires_at FROM user_sessions WHERE token = ? LIMIT 1`, t).Scan(&email, &exp)
	if err != nil {
		return UserRole{}, fmt.Errorf("invalid session")
	}
	if graph.NowMs() > exp {
		_, _ = s.db.Exec(`DELETE FROM user_sessions WHERE token = ?`, t)
		return UserRole{}, fmt.Errorf("session expired")
	}
	role, err := s.GetRole(email)
	if err != nil || !role.IsActive {
		return UserRole{}, fmt.Errorf("account inactive")
	}
	return role, nil
}

func (s *Service) Logout(token string) error {
	if strings.TrimSpace(token) == "" {
		return nil
	}
	_, err := s.db.Exec(`DELETE FROM user_sessions WHERE token = ?`, strings.TrimSpace(token))
	return err
}

func (s *Service) UpsertUserRole(actor UserRole, p UserRolePayload) (UserRole, error) {
	if !actor.IsAdmin {
		return UserRole{}, fmt.Errorf("forbidden: admin privileges required")
	}
	em := strings.ToLower(strings.TrimSpace(p.Email))
	if em == "" || !strings.Contains(em, "@") {
		return UserRole{}, fmt.Errorf("valid email is required")
	}
	orderView := strings.TrimSpace(p.OrderView)
	if orderView != "no price and client info" {
		orderView = "all fields"
	}
	roleName := strings.TrimSpace(p.RoleName)
	if roleName == "" {
		roleName = "Staff"
	}
	now := graph.NowMs()

	var existingHash string
	_ = s.db.QueryRow(`SELECT COALESCE(password_hash, '') FROM user_roles WHERE lower(email) = ?`, em).Scan(&existingHash)
	passHash := existingHash
	if strings.TrimSpace(p.Password) != "" {
		hashed, err := hashPassword(strings.TrimSpace(p.Password))
		if err != nil {
			return UserRole{}, err
		}
		passHash = hashed
	} else if passHash == "" {
		hashed, err := hashPassword("fpcc2026")
		if err == nil {
			passHash = hashed
		}
	}

	b2i := func(b bool) int {
		if b {
			return 1
		}
		return 0
	}

	_, err := s.db.Exec(`
		INSERT INTO user_roles (
			email, role_name, order_view, can_order_entry, can_order_edit,
			receives_edit_message, is_master, is_admin, is_active, password_hash, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(email) DO UPDATE SET
			role_name = excluded.role_name,
			order_view = excluded.order_view,
			can_order_entry = excluded.can_order_entry,
			can_order_edit = excluded.can_order_edit,
			receives_edit_message = excluded.receives_edit_message,
			is_master = excluded.is_master,
			is_admin = excluded.is_admin,
			is_active = excluded.is_active,
			password_hash = excluded.password_hash,
			updated_at = excluded.updated_at
	`, em, roleName, orderView, b2i(p.CanOrderEntry), b2i(p.CanOrderEdit),
		b2i(p.ReceivesEditMessage), b2i(p.IsMaster), b2i(p.IsAdmin), b2i(p.IsActive), passHash, now)
	if err != nil {
		return UserRole{}, err
	}
	if !p.IsActive {
		_, _ = s.db.Exec(`DELETE FROM user_sessions WHERE lower(user_email) = ?`, em)
	}
	return s.GetRole(em)
}

func (s *Service) DeleteUserRole(actor UserRole, targetEmail string) error {
	if !actor.IsAdmin {
		return fmt.Errorf("forbidden: admin privileges required")
	}
	em := strings.ToLower(strings.TrimSpace(targetEmail))
	if em == strings.ToLower(actor.Email) {
		return fmt.Errorf("cannot delete your own active admin account")
	}
	_, err := s.db.Exec(`DELETE FROM user_roles WHERE lower(email) = ?`, em)
	return err
}

func RedactOrderSummaryForRole(list []map[string]any, role UserRole) []map[string]any {
	if role.OrderView != "no price and client info" {
		return list
	}
	out := make([]map[string]any, 0, len(list))
	for _, row := range list {
		c := make(map[string]any, len(row))
		for k, v := range row {
			c[k] = v
		}
		c["client_name"] = "Restricted (Client Hidden)"
		c["unit_price"] = nil
		c["total_order_value"] = nil
		out = append(out, c)
	}
	return out
}

func RedactOrderDetailForRole(ord map[string]any, role UserRole) map[string]any {
	if role.OrderView != "no price and client info" || ord == nil {
		return ord
	}
	ord["client_name"] = "Restricted (Client Hidden)"
	ord["contact_person"] = ""
	ord["phone"] = ""
	ord["email"] = ""
	ord["billing_address"] = ""
	ord["shipping_address"] = ""
	ord["gstin"] = ""
	ord["unit_price"] = nil
	ord["tax_rate"] = nil
	ord["total_order_value"] = nil
	if items, ok := ord["items"].([]map[string]any); ok {
		for _, it := range items {
			it["unitPrice"] = nil
			it["taxRate"] = nil
		}
	}
	return ord
}

type OrderEditChange struct {
	Field  string `json:"field"`
	Label  string `json:"label"`
	Before any    `json:"before"`
	After  any    `json:"after"`
}

func (s *Service) UpdateOrder(orderNo, editedBy string, p CreateOrderPayload) (map[string]any, error) {
	if editedBy != "" {
		role, err := s.GetRole(editedBy)
		if err == nil && !role.CanOrderEdit {
			return nil, fmt.Errorf("role %s (%s) does not have Order Edit permission", role.Email, role.RoleName)
		}
	}

	existing, err := s.GetOrder(orderNo)
	if err != nil {
		return nil, fmt.Errorf("order %s not found: %w", orderNo, err)
	}
	orderID, _ := existing["id"].(string)

	changes := make([]OrderEditChange, 0)
	addDiff := func(field, label string, before, after any) {
		if fmt.Sprintf("%v", before) != fmt.Sprintf("%v", after) {
			changes = append(changes, OrderEditChange{Field: field, Label: label, Before: before, After: after})
		}
	}
	addDiff("orderType", "Order Type", existing["order_type"], p.OrderType)
	addDiff("clientName", "Client Name", existing["client_name"], p.ClientName)
	addDiff("targetEtd", "Target ETD", existing["target_etd"], p.TargetEtd)
	addDiff("freightMode", "Freight Mode", existing["freight_mode"], p.FreightMode)
	addDiff("freightCost", "Freight Cost", existing["freight_cost"], p.FreightCost)
	addDiff("clientComment", "Client Comment", existing["client_comment"], p.ClientComment)

	items := p.Items
	if len(items) == 0 && p.ProductName != "" {
		items = []OrderItemPayload{{
			Category:      p.Category,
			SubCategory:   p.SubCategory,
			ProductName:   p.ProductName,
			ColorName:     p.ColorName,
			FabricName:    p.FabricName,
			UnitPrice:     p.UnitPrice,
			TaxRate:       p.TaxRate,
			TotalQty:      p.TotalQty,
			MainLabel:     p.MainLabel,
			OtherLabel:    p.OtherLabel,
			CustPackaging: p.CustPackaging,
			Matrix:        p.SizeBreakdown,
		}}
	}
	if len(items) == 0 {
		return nil, fmt.Errorf("at least one product line item is required")
	}

	totalOrderQty := 0
	grandValuation := 0.0
	for i := range items {
		totalOrderQty += items[i].TotalQty
		lineTax := items[i].TaxRate
		grandValuation += float64(items[i].TotalQty) * items[i].UnitPrice * (1.0 + lineTax/100.0)
	}
	addDiff("totalQty", "Total Order Qty", existing["total_qty"], totalOrderQty)
	addDiff("totalOrderValue", "Total Order Value", existing["total_order_value"], grandValuation)

	first := items[0]
	displayProd := first.ProductName
	if len(items) > 1 {
		displayProd = fmt.Sprintf("%s + %d item(s)", first.ProductName, len(items)-1)
	}
	addDiff("productName", "Products", existing["product_name"], displayProd)

	nowMs := graph.NowMs()
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	targetEtd := p.TargetEtd
	if targetEtd == "" {
		targetEtd = p.Etd
	}
	bookDate := p.BookingDate
	if bookDate == "" {
		bookDate = p.Date
	}
	shipJSON, _ := json.Marshal(p.ShippingLocations)

	_, err = tx.Exec(`
		UPDATE orders SET
			sales_order_no = ?, order_type = ?, booking_date = ?, client_name = ?,
			contact_person = ?, phone = ?, email = ?, billing_address = ?, shipping_address = ?, gstin = ?,
			category = ?, sub_category = ?, product_name = ?, color_name = ?, fabric_name = ?,
			unit_price = ?, freight_mode = ?, freight_cost = ?, total_qty = ?,
			shipping_locations_json = ?, client_comment = ?, target_etd = ?,
			total_order_value = ?, updated_at = ?
		WHERE id = ?
	`, p.SalesOrderNo, p.OrderType, bookDate, p.ClientName,
		p.ClientContactPerson, p.Phone, p.Email, p.BillingAddress, p.ShippingAddress, p.Gstin,
		first.Category, first.SubCategory, displayProd, first.ColorName, first.FabricName,
		first.UnitPrice, p.FreightMode, p.FreightCost, totalOrderQty,
		string(shipJSON), p.ClientComment, targetEtd, grandValuation, nowMs, orderID)
	if err != nil {
		return nil, fmt.Errorf("failed updating order: %w", err)
	}

	// Replace line items cleanly
	_, _ = tx.Exec(`DELETE FROM order_items WHERE order_id = ?`, orderID)
	for idx, it := range items {
		itID := it.ID
		if itID == "" {
			itID = fmt.Sprintf("item_%s_%d_%d", orderNo, idx+1, nowMs%10000)
		}
		matJSON, _ := json.Marshal(it.Matrix)
		addLblJSON, _ := json.Marshal(it.AdditionalLabels)
		brandLbl := strings.TrimSpace(it.BrandLabel)
		if brandLbl == "" {
			brandLbl = it.MainLabel
		}
		_, err = tx.Exec(`
			INSERT INTO order_items (
				id, order_id, item_sequence, category, sub_category, product_name,
				color_name, fabric_name, fabric_composition, unit_price, tax_rate,
				measurement_chart_accepted, measurement_chart_comment,
				total_qty, client_etd, client_remarks, product_image_url,
				main_label, other_label, brand_label, brand_label_genre, brand_label_desc,
				additional_labels_json, cust_packaging, matrix_json, created_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`, itID, orderID, idx+1, it.Category, it.SubCategory, it.ProductName,
			it.ColorName, it.FabricName, it.FabricComposition, it.UnitPrice, it.TaxRate,
			it.MeasurementChartAccepted, it.MeasurementChartComment,
			it.TotalQty, it.ClientEtd, it.ClientRemarks, it.ProductImageUrl,
			it.MainLabel, it.OtherLabel, brandLbl, it.BrandLabelGenre, it.BrandLabelDesc,
			string(addLblJSON), it.CustPackaging, string(matJSON), nowMs)
		if err != nil {
			return nil, fmt.Errorf("failed updating order item #%d: %w", idx+1, err)
		}
	}

	if len(changes) == 0 {
		changes = append(changes, OrderEditChange{Field: "items", Label: "Line Items / Specs", Before: "Previous", After: "Updated"})
	}
	changesJSON, _ := json.Marshal(changes)
	alertID := fmt.Sprintf("oalert_%d_%04d", nowMs, mrand.Intn(10000))
	editor := editedBy
	if editor == "" {
		editor = "system"
	}
	summary := fmt.Sprintf("Order %s edited by %s (%d field(s) updated)", orderNo, editor, len(changes))
	if _, err := tx.Exec(`
		INSERT INTO order_edit_alerts (id, order_id, order_no, edited_by, summary, changes_json, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`, alertID, orderID, orderNo, editor, summary, string(changesJSON), nowMs); err != nil {
		return nil, fmt.Errorf("failed recording edit alert: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return map[string]any{
		"success":  true,
		"orderNo":  orderNo,
		"alertId":  alertID,
		"changes":  changes,
	}, nil
}

func (s *Service) ListPendingAlerts(userEmail string) ([]map[string]any, error) {
	em := strings.ToLower(strings.TrimSpace(userEmail))
	if em == "" {
		em = "default"
	}
	role, err := s.GetRole(em)
	if err == nil && !role.ReceivesEditMessage {
		return []map[string]any{}, nil
	}
	rows, err := s.db.Query(`
		SELECT a.id, a.order_id, a.order_no, a.edited_by, a.summary, a.changes_json, a.created_at
		FROM order_edit_alerts a
		WHERE NOT EXISTS (
			SELECT 1 FROM order_edit_acknowledgements k
			WHERE k.alert_id = a.id AND lower(k.user_email) = ?
		)
		ORDER BY a.created_at DESC
		LIMIT 20
	`, em)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var id, oid, ono, ed, sum, ch string
		var ts int64
		if err := rows.Scan(&id, &oid, &ono, &ed, &sum, &ch, &ts); err == nil {
			var parsed []OrderEditChange
			_ = json.Unmarshal([]byte(ch), &parsed)
			out = append(out, map[string]any{
				"id":        id,
				"orderId":   oid,
				"orderNo":   ono,
				"editedBy":  ed,
				"summary":   sum,
				"changes":   parsed,
				"createdAt": ts,
			})
		}
	}
	return out, nil
}

func (s *Service) AcknowledgeAlert(alertID, userEmail string) error {
	em := strings.ToLower(strings.TrimSpace(userEmail))
	if em == "" {
		em = "default"
	}
	_, err := s.db.Exec(`
		INSERT INTO order_edit_acknowledgements (alert_id, user_email, acknowledged_at)
		VALUES (?, ?, ?)
		ON CONFLICT(alert_id, user_email) DO UPDATE SET acknowledged_at = excluded.acknowledged_at
	`, alertID, em, graph.NowMs())
	return err
}
