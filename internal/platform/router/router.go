package router

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/ppl-amehta/selvedge/internal/erp/cutting"
	"github.com/ppl-amehta/selvedge/internal/erp/floor"
	"github.com/ppl-amehta/selvedge/internal/erp/inventory"
	"github.com/ppl-amehta/selvedge/internal/erp/masters"
	"github.com/ppl-amehta/selvedge/internal/erp/media"
	"github.com/ppl-amehta/selvedge/internal/erp/orders"
	"github.com/ppl-amehta/selvedge/internal/erp/planning"
	"github.com/ppl-amehta/selvedge/internal/erp/products"
	"github.com/ppl-amehta/selvedge/internal/graph"
	"github.com/ppl-amehta/selvedge/internal/platform/storage"
	"github.com/ppl-amehta/selvedge/internal/workflow"
)

type AppServices struct {
	DB          *sql.DB
	Graph       *graph.Store
	Workflow    *workflow.Engine
	Masters     *masters.Service
	Orders      *orders.Service
	Inventory   *inventory.Service
	Planning    *planning.Service
	Cutting     *cutting.Service
	Products    *products.Service
	Media       *media.Service
	UploadStore storage.Store
	DBMode      string
	WebFS       fs.FS
	WebDir      string
}

func NewRouter(svc AppServices) http.Handler {
	r := chi.NewRouter()

	uploadStore := svc.UploadStore
	if uploadStore == nil {
		uploadStore = storage.NewFromEnv("./data/uploads")
	}
	mediaSvc := svc.Media
	if mediaSvc == nil && svc.DB != nil {
		mediaSvc = media.NewService(svc.DB)
	}
	var floorSvc *floor.Service
	if svc.DB != nil {
		floorSvc = floor.NewService(svc.DB)
	}
	dbMode := svc.DBMode
	if dbMode == "" {
		if strings.TrimSpace(os.Getenv("TURSO_DATABASE_URL")) != "" {
			dbMode = "turso"
		} else {
			dbMode = "sqlite"
		}
	}

	setupMiddleware(r)

	// 1. Production Health & Readiness Probe
	r.Get("/api/health", func(w http.ResponseWriter, req *http.Request) {
		dbStatus := "ok"
		if svc.DB != nil {
			if err := svc.DB.Ping(); err != nil {
				dbStatus = "unreachable: " + err.Error()
			}
		}

		var m runtime.MemStats
		runtime.ReadMemStats(&m)

		httpStatus := http.StatusOK
		statusText := "healthy"
		if dbStatus != "ok" {
			httpStatus = http.StatusServiceUnavailable
			statusText = "degraded"
		}

		renderJSON(w, httpStatus, map[string]any{
			"status":          statusText,
			"system":          "FPCC Selvedge Enterprise Edge Engine",
			"version":         "1.0.0-production",
			"arch":            "Unified Graph + Bi-Temporal Outbox (Go 1.27)",
			"database":        dbStatus,
			"db_mode":         dbMode,
			"storage":         uploadStore.Mode(),
			"goroutines":      runtime.NumGoroutine(),
			"memory_alloc_mb": float64(m.Alloc) / 1024 / 1024,
			"timestamp":       graph.NowMs(),
		})
	})

	// 2. Masters Endpoints
	r.Route("/api/masters", func(r chi.Router) {
		r.Get("/all", func(w http.ResponseWriter, req *http.Request) {
			data, err := svc.Masters.GetAllMasters()
			if err != nil {
				renderError(w, http.StatusInternalServerError, err.Error())
				return
			}
			renderJSON(w, http.StatusOK, map[string]any{"success": true, "data": data})
		})

		r.Post("/register", func(w http.ResponseWriter, req *http.Request) {
			var body struct {
				Type  string         `json:"type"`
				Value string         `json:"value"`
				Meta  map[string]any `json:"meta"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				renderError(w, http.StatusBadRequest, "Invalid JSON payload")
				return
			}
			res, err := svc.Masters.RegisterMaster(body.Type, body.Value, body.Meta)
			if err != nil {
				renderError(w, http.StatusInternalServerError, err.Error())
				return
			}
			renderJSON(w, http.StatusOK, res)
		})
	})

	resolveSessionRole := func(req *http.Request) (orders.UserRole, bool) {
		if c, err := req.Cookie("selvedge_session"); err == nil && c.Value != "" {
			if role, rErr := svc.Orders.GetSessionRole(c.Value); rErr == nil {
				return role, true
			}
		}
		if auth := req.Header.Get("Authorization"); strings.HasPrefix(auth, "Bearer ") {
			tok := strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
			if role, rErr := svc.Orders.GetSessionRole(tok); rErr == nil {
				return role, true
			}
		}
		return orders.UserRole{}, false
	}

	// 3a. Authentication & Session Endpoints
	r.Route("/api/auth", func(r chi.Router) {
		r.Post("/login", func(w http.ResponseWriter, req *http.Request) {
			var body struct {
				Email    string `json:"email"`
				Password string `json:"password"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				renderError(w, http.StatusBadRequest, "Invalid JSON payload")
				return
			}
			token, role, err := svc.Orders.Authenticate(body.Email, body.Password)
			if err != nil {
				renderError(w, http.StatusUnauthorized, err.Error())
				return
			}
			http.SetCookie(w, &http.Cookie{
				Name:     "selvedge_session",
				Value:    token,
				Path:     "/",
				HttpOnly: true,
				SameSite: http.SameSiteLaxMode,
				MaxAge:   30 * 24 * 60 * 60,
			})
			renderJSON(w, http.StatusOK, map[string]any{"success": true, "user": role})
		})

		r.Post("/logout", func(w http.ResponseWriter, req *http.Request) {
			if c, err := req.Cookie("selvedge_session"); err == nil {
				_ = svc.Orders.Logout(c.Value)
			}
			http.SetCookie(w, &http.Cookie{
				Name:     "selvedge_session",
				Value:    "",
				Path:     "/",
				HttpOnly: true,
				SameSite: http.SameSiteLaxMode,
				MaxAge:   -1,
			})
			renderJSON(w, http.StatusOK, map[string]any{"success": true})
		})

		r.Get("/me", func(w http.ResponseWriter, req *http.Request) {
			role, ok := resolveSessionRole(req)
			if !ok {
				renderError(w, http.StatusUnauthorized, "Not authenticated")
				return
			}
			renderJSON(w, http.StatusOK, map[string]any{"success": true, "data": role})
		})
	})

	// 3. Orders Endpoints
	r.Route("/api/orders", func(r chi.Router) {
		r.Get("/next-order-no", func(w http.ResponseWriter, req *http.Request) {
			no, err := svc.Orders.SuggestNextOrderNo()
			if err != nil {
				renderError(w, http.StatusInternalServerError, err.Error())
				return
			}
			renderJSON(w, http.StatusOK, map[string]any{
				"success":          true,
				"suggestedOrderNo": no,
				"nextOrderNo":      no,
			})
		})

		r.Get("/zoho/fetch", func(w http.ResponseWriter, req *http.Request) {
			soNo := req.URL.Query().Get("salesOrderNo")
			if soNo == "" {
				soNo = req.URL.Query().Get("so")
			}
			if soNo == "" {
				renderError(w, http.StatusBadRequest, "Missing salesOrderNo query parameter")
				return
			}
			data, err := svc.Orders.FetchZohoOrder(soNo)
			if err != nil {
				renderError(w, http.StatusBadRequest, err.Error())
				return
			}
			renderJSON(w, http.StatusOK, map[string]any{"success": true, "data": data})
		})

		r.Post("/", func(w http.ResponseWriter, req *http.Request) {
			if actor, ok := resolveSessionRole(req); ok && !actor.CanOrderEntry {
				renderError(w, http.StatusForbidden, fmt.Sprintf("Role %s (%s) does not have Order Entry permission", actor.Email, actor.RoleName))
				return
			}
			var payload orders.CreateOrderPayload
			if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
				renderError(w, http.StatusBadRequest, "Invalid JSON payload")
				return
			}
			res, err := svc.Orders.CreateOrder(payload)
			if err != nil {
				renderError(w, http.StatusBadRequest, err.Error())
				return
			}
			renderJSON(w, http.StatusOK, res)
		})

		r.Get("/alerts", func(w http.ResponseWriter, req *http.Request) {
			email := ""
			if actor, ok := resolveSessionRole(req); ok {
				email = actor.Email
			}
			if email == "" {
				renderJSON(w, http.StatusOK, map[string]any{"success": true, "data": []any{}})
				return
			}
			alerts, err := svc.Orders.ListPendingAlerts(email)
			if err != nil {
				renderError(w, http.StatusInternalServerError, err.Error())
				return
			}
			renderJSON(w, http.StatusOK, map[string]any{"success": true, "data": alerts})
		})

		r.Post("/alerts/{id}/ack", func(w http.ResponseWriter, req *http.Request) {
			id := chi.URLParam(req, "id")
			actor, ok := resolveSessionRole(req)
			if !ok {
				renderError(w, http.StatusUnauthorized, "Authentication required")
				return
			}
			if err := svc.Orders.AcknowledgeAlert(id, actor.Email); err != nil {
				renderError(w, http.StatusBadRequest, err.Error())
				return
			}
			renderJSON(w, http.StatusOK, map[string]any{"success": true})
		})

		r.Post("/{orderNo}/dispatch", func(w http.ResponseWriter, req *http.Request) {
			orderNo := chi.URLParam(req, "orderNo")
			if err := svc.Orders.MarkOrderDispatched(orderNo); err != nil {
				renderError(w, http.StatusNotFound, err.Error())
				return
			}
			renderJSON(w, http.StatusOK, map[string]any{"success": true})
		})

		r.Put("/{orderNo}", func(w http.ResponseWriter, req *http.Request) {
			orderNo := chi.URLParam(req, "orderNo")
			actor, ok := resolveSessionRole(req)
			if !ok {
				renderError(w, http.StatusUnauthorized, "Sign in required to edit orders")
				return
			}
			if !actor.CanOrderEdit {
				renderError(w, http.StatusForbidden, fmt.Sprintf("Role %s (%s) does not have Order Edit permission", actor.Email, actor.RoleName))
				return
			}
			var payload orders.CreateOrderPayload
			if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
				renderError(w, http.StatusBadRequest, "Invalid JSON payload")
				return
			}
			res, err := svc.Orders.UpdateOrder(orderNo, actor.Email, payload)
			if err != nil {
				status := http.StatusBadRequest
				if strings.Contains(err.Error(), "permission") {
					status = http.StatusForbidden
				}
				renderError(w, status, err.Error())
				return
			}
			renderJSON(w, http.StatusOK, res)
		})

		r.Get("/{orderNo}", func(w http.ResponseWriter, req *http.Request) {
			orderNo := chi.URLParam(req, "orderNo")
			ord, err := svc.Orders.GetOrder(orderNo)
			if err != nil {
				renderError(w, http.StatusNotFound, "Order not found: "+err.Error())
				return
			}
			if actor, ok := resolveSessionRole(req); ok {
				ord = orders.RedactOrderDetailForRole(ord, actor)
			}
			renderJSON(w, http.StatusOK, map[string]any{"success": true, "data": ord})
		})

		r.Get("/", func(w http.ResponseWriter, req *http.Request) {
			list, err := svc.Orders.ListOrders(200, 0)
			if err != nil {
				renderError(w, http.StatusInternalServerError, err.Error())
				return
			}
			if actor, ok := resolveSessionRole(req); ok {
				list = orders.RedactOrderSummaryForRole(list, actor)
			}
			renderJSON(w, http.StatusOK, map[string]any{"success": true, "data": list})
		})
	})

	// 3b. Roles & Rights Endpoints (Session-authenticated Admin Management)
	r.Route("/api/roles", func(r chi.Router) {
		r.Get("/", func(w http.ResponseWriter, req *http.Request) {
			c, err := req.Cookie("selvedge_session")
			if err != nil || c.Value == "" {
				renderError(w, http.StatusUnauthorized, "Authentication required")
				return
			}
			if _, err := svc.Orders.GetSessionRole(c.Value); err != nil {
				renderError(w, http.StatusUnauthorized, "Invalid or expired session")
				return
			}
			roles, err := svc.Orders.ListRoles()
			if err != nil {
				renderError(w, http.StatusInternalServerError, err.Error())
				return
			}
			renderJSON(w, http.StatusOK, map[string]any{"success": true, "data": roles})
		})
		r.Post("/", func(w http.ResponseWriter, req *http.Request) {
			c, err := req.Cookie("selvedge_session")
			if err != nil || c.Value == "" {
				renderError(w, http.StatusUnauthorized, "Authentication required")
				return
			}
			actor, err := svc.Orders.GetSessionRole(c.Value)
			if err != nil {
				renderError(w, http.StatusUnauthorized, "Invalid session")
				return
			}
			var payload orders.UserRolePayload
			if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
				renderError(w, http.StatusBadRequest, "Invalid JSON payload")
				return
			}
			saved, err := svc.Orders.UpsertUserRole(actor, payload)
			if err != nil {
				status := http.StatusBadRequest
				if strings.Contains(err.Error(), "forbidden") {
					status = http.StatusForbidden
				}
				renderError(w, status, err.Error())
				return
			}
			renderJSON(w, http.StatusOK, map[string]any{"success": true, "data": saved})
		})
		r.Delete("/{email}", func(w http.ResponseWriter, req *http.Request) {
			c, err := req.Cookie("selvedge_session")
			if err != nil || c.Value == "" {
				renderError(w, http.StatusUnauthorized, "Authentication required")
				return
			}
			actor, err := svc.Orders.GetSessionRole(c.Value)
			if err != nil {
				renderError(w, http.StatusUnauthorized, "Invalid session")
				return
			}
			target := chi.URLParam(req, "email")
			if err := svc.Orders.DeleteUserRole(actor, target); err != nil {
				status := http.StatusBadRequest
				if strings.Contains(err.Error(), "forbidden") {
					status = http.StatusForbidden
				}
				renderError(w, status, err.Error())
				return
			}
			renderJSON(w, http.StatusOK, map[string]any{"success": true})
		})
	})

	// 4. Inventory Endpoints
	r.Route("/api/inventory", func(r chi.Router) {
		suggestParentCodeHandler := func(w http.ResponseWriter, req *http.Request) {
			code, err := svc.Inventory.SuggestNextParentCode()
			if err != nil {
				renderError(w, http.StatusInternalServerError, err.Error())
				return
			}
			renderJSON(w, http.StatusOK, map[string]any{
				"success":        true,
				"suggestedCode":  code,
				"nextParentCode": code,
			})
		}

		r.Get("/next-parent-code", suggestParentCodeHandler)
		r.Get("/suggest-parent-code", suggestParentCodeHandler)

		// Search & Retrieve Inward Invoices
		r.Get("/invoices", func(w http.ResponseWriter, req *http.Request) {
			q := req.URL.Query().Get("q")
			list, err := svc.Inventory.SearchInvoices(q)
			if err != nil {
				renderError(w, http.StatusInternalServerError, err.Error())
				return
			}
			renderJSON(w, http.StatusOK, map[string]any{"success": true, "data": list})
		})

		r.Get("/invoices/{invoiceNo}", func(w http.ResponseWriter, req *http.Request) {
			invNo := chi.URLParam(req, "invoiceNo")
			inv, err := svc.Inventory.GetInvoice(invNo)
			if err != nil {
				renderError(w, http.StatusInternalServerError, err.Error())
				return
			}
			if inv == nil {
				renderError(w, http.StatusNotFound, "Invoice not found")
				return
			}
			renderJSON(w, http.StatusOK, map[string]any{"success": true, "data": inv})
		})

		r.Post("/inward", func(w http.ResponseWriter, req *http.Request) {
			var payload inventory.InwardParentLotPayload
			if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
				renderError(w, http.StatusBadRequest, "Invalid JSON payload")
				return
			}
			res, err := svc.Inventory.InwardParentLot(payload)
			if err != nil {
				renderError(w, http.StatusBadRequest, err.Error())
				return
			}
			renderJSON(w, http.StatusOK, res)
		})

		// --- 3-Stage Inward Pipeline Endpoints ---

		// Station 1A: Gate Entry & Inward Booking
		r.Post("/gate-inward", func(w http.ResponseWriter, req *http.Request) {
			var payload inventory.GateInwardPayload
			if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
				renderError(w, http.StatusBadRequest, "Invalid JSON payload: "+err.Error())
				return
			}
			res, err := svc.Inventory.GateInward(payload)
			if err != nil {
				renderError(w, http.StatusBadRequest, err.Error())
				return
			}
			renderJSON(w, http.StatusOK, res)
		})

		// Station 1B: Floor Count & Discrepancy Reconciliation
		r.Post("/floor-count", func(w http.ResponseWriter, req *http.Request) {
			var payload inventory.FloorCountPayload
			if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
				renderError(w, http.StatusBadRequest, "Invalid JSON payload: "+err.Error())
				return
			}
			res, err := svc.Inventory.RecordFloorCount(payload)
			if err != nil {
				renderError(w, http.StatusBadRequest, err.Error())
				return
			}
			renderJSON(w, http.StatusOK, res)
		})

		// Station 1C: Bundle QC Inspection & Tagging
		r.Post("/qc-inspect", func(w http.ResponseWriter, req *http.Request) {
			var payload inventory.BundleQCPayload
			if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
				renderError(w, http.StatusBadRequest, "Invalid JSON payload: "+err.Error())
				return
			}
			res, err := svc.Inventory.RecordBundleQC(payload)
			if err != nil {
				renderError(w, http.StatusBadRequest, err.Error())
				return
			}
			renderJSON(w, http.StatusOK, res)
		})

		// Discrepancy Resolution
		r.Post("/resolve-discrepancy", func(w http.ResponseWriter, req *http.Request) {
			var body struct {
				ParentCode string `json:"parentCode"`
				Action     string `json:"action"`
				Remarks    string `json:"remarks"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				renderError(w, http.StatusBadRequest, "Invalid JSON payload: "+err.Error())
				return
			}
			res, err := svc.Inventory.ResolveDiscrepancy(body.ParentCode, body.Action, body.Remarks)
			if err != nil {
				renderError(w, http.StatusBadRequest, err.Error())
				return
			}
			renderJSON(w, http.StatusOK, res)
		})

		// Lots Listing with Stage Filter
		r.Get("/lots", func(w http.ResponseWriter, req *http.Request) {
			stage := req.URL.Query().Get("stage")
			lots, err := svc.Inventory.ListLots(stage)
			if err != nil {
				renderError(w, http.StatusInternalServerError, err.Error())
				return
			}
			renderJSON(w, http.StatusOK, map[string]any{"success": true, "data": lots})
		})

		// Lot Detail & Bundle Breakdown
		r.Get("/lots/{parentCode}", func(w http.ResponseWriter, req *http.Request) {
			parentCode := chi.URLParam(req, "parentCode")
			detail, err := svc.Inventory.GetLot(parentCode)
			if err != nil {
				renderError(w, http.StatusNotFound, err.Error())
				return
			}
			renderJSON(w, http.StatusOK, map[string]any{"success": true, "data": detail})
		})

		r.Post("/return-remnant", func(w http.ResponseWriter, req *http.Request) {
			var body struct {
				BundleCode       string  `json:"bundleCode"`
				ReturnType       string  `json:"returnType"`
				ReturnedWeightKg float64 `json:"returnedWeightKg"`
				ReturnLocation   string  `json:"returnLocation"`
				Remarks          string  `json:"remarks"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				renderError(w, http.StatusBadRequest, "Invalid JSON payload")
				return
			}
			res, err := svc.Inventory.ReturnRemnant(body.BundleCode, body.ReturnType, body.ReturnedWeightKg, body.ReturnLocation, body.Remarks)
			if err != nil {
				renderError(w, http.StatusBadRequest, err.Error())
				return
			}
			renderJSON(w, http.StatusOK, map[string]any{"success": true, "data": res})
		})

		r.Get("/discrepancies", func(w http.ResponseWriter, req *http.Request) {
			list, err := svc.Inventory.ListDiscrepancies()
			if err != nil {
				renderError(w, http.StatusInternalServerError, err.Error())
				return
			}
			renderJSON(w, http.StatusOK, map[string]any{"success": true, "data": list})
		})
	})

	// 5. Order Preparation & Planning Endpoints (Station 2 & 3)
	r.Route("/api/planning", func(r chi.Router) {
		r.Get("/orders", func(w http.ResponseWriter, req *http.Request) {
			list, err := svc.Planning.ListOrdersForPrep()
			if err != nil {
				renderError(w, http.StatusInternalServerError, err.Error())
				return
			}
			renderJSON(w, http.StatusOK, map[string]any{"success": true, "data": list})
		})

		r.Get("/orders/{orderId}", func(w http.ResponseWriter, req *http.Request) {
			orderID := chi.URLParam(req, "orderId")
			data, err := svc.Planning.GetOrderPrepAndPlanning(orderID)
			if err != nil {
				renderError(w, http.StatusNotFound, err.Error())
				return
			}
			renderJSON(w, http.StatusOK, map[string]any{"success": true, "data": data})
		})

		r.Post("/pharma", func(w http.ResponseWriter, req *http.Request) {
			var payload planning.PharmaPayload
			if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
				renderError(w, http.StatusBadRequest, "Invalid JSON payload: "+err.Error())
				return
			}
			res, err := svc.Planning.SavePharma(payload.OrderItemID, payload)
			if err != nil {
				renderError(w, http.StatusBadRequest, err.Error())
				return
			}
			renderJSON(w, http.StatusOK, map[string]any{"success": true, "data": res})
		})

		r.Post("/bom", func(w http.ResponseWriter, req *http.Request) {
			var payload planning.BomLinePayload
			if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
				renderError(w, http.StatusBadRequest, "Invalid JSON payload: "+err.Error())
				return
			}
			res, err := svc.Planning.SaveBomLine(payload.OrderItemID, payload)
			if err != nil {
				renderError(w, http.StatusBadRequest, err.Error())
				return
			}
			renderJSON(w, http.StatusOK, map[string]any{"success": true, "data": res})
		})

		r.Delete("/bom/{lineId}", func(w http.ResponseWriter, req *http.Request) {
			lineID := chi.URLParam(req, "lineId")
			if err := svc.Planning.DeleteBomLine(lineID); err != nil {
				renderError(w, http.StatusInternalServerError, err.Error())
				return
			}
			renderJSON(w, http.StatusOK, map[string]any{"success": true, "deleted": lineID})
		})

		r.Post("/raise-po", func(w http.ResponseWriter, req *http.Request) {
			var payload planning.RaisePOPayload
			if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
				renderError(w, http.StatusBadRequest, "Invalid JSON payload: "+err.Error())
				return
			}
			res, err := svc.Planning.RaiseProcurementRequisition(payload.OrderID, payload)
			if err != nil {
				renderError(w, http.StatusBadRequest, err.Error())
				return
			}
			renderJSON(w, http.StatusOK, map[string]any{"success": true, "data": res})
		})

		r.Post("/routing-steps", func(w http.ResponseWriter, req *http.Request) {
			var body struct {
				OrderID string                    `json:"orderId"`
				Steps   []planning.RoutingStepPayload `json:"steps"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				renderError(w, http.StatusBadRequest, "Invalid JSON payload: "+err.Error())
				return
			}
			res, err := svc.Planning.SaveRoutingSteps(body.OrderID, body.Steps)
			if err != nil {
				renderError(w, http.StatusBadRequest, err.Error())
				return
			}
			renderJSON(w, http.StatusOK, map[string]any{"success": true, "data": res})
		})

		r.Post("/advance-state", func(w http.ResponseWriter, req *http.Request) {
			var body struct {
				OrderID     string `json:"orderId"`
				TargetState string `json:"targetState"`
				Reason      string `json:"reason"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				renderError(w, http.StatusBadRequest, "Invalid JSON payload: "+err.Error())
				return
			}
			res, err := svc.Planning.AdvanceOrderState(body.OrderID, body.TargetState, body.Reason)
			if err != nil {
				renderError(w, http.StatusBadRequest, err.Error())
				return
			}
			renderJSON(w, http.StatusOK, map[string]any{"success": true, "data": res})
		})

		// Simpler Production Planning (Arjav Notes - Planning.csv)
		r.Get("/simple", func(w http.ResponseWriter, req *http.Request) {
			list, err := svc.Planning.ListSimplePlans()
			if err != nil {
				renderError(w, http.StatusInternalServerError, err.Error())
				return
			}
			renderJSON(w, http.StatusOK, map[string]any{"success": true, "data": list})
		})
		r.Post("/simple", func(w http.ResponseWriter, req *http.Request) {
			var p planning.SimplePlan
			if err := json.NewDecoder(req.Body).Decode(&p); err != nil {
				renderError(w, http.StatusBadRequest, "Invalid JSON payload")
				return
			}
			res, err := svc.Planning.UpsertSimplePlan(p)
			if err != nil {
				renderError(w, http.StatusBadRequest, err.Error())
				return
			}
			renderJSON(w, http.StatusOK, map[string]any{"success": true, "data": res})
		})
		r.Delete("/simple/{id}", func(w http.ResponseWriter, req *http.Request) {
			if err := svc.Planning.DeleteSimplePlan(chi.URLParam(req, "id")); err != nil {
				renderError(w, http.StatusInternalServerError, err.Error())
				return
			}
			renderJSON(w, http.StatusOK, map[string]any{"success": true})
		})

		// Daily Plan Calendar Events (Arjav Notes - daily plan .csv)
		r.Get("/daily", func(w http.ResponseWriter, req *http.Request) {
			list, err := svc.Planning.ListDailyPlanEvents()
			if err != nil {
				renderError(w, http.StatusInternalServerError, err.Error())
				return
			}
			renderJSON(w, http.StatusOK, map[string]any{"success": true, "data": list})
		})
		r.Post("/daily", func(w http.ResponseWriter, req *http.Request) {
			var ev planning.DailyPlanEvent
			if err := json.NewDecoder(req.Body).Decode(&ev); err != nil {
				renderError(w, http.StatusBadRequest, "Invalid JSON payload")
				return
			}
			res, err := svc.Planning.AddDailyPlanEvent(ev)
			if err != nil {
				renderError(w, http.StatusBadRequest, err.Error())
				return
			}
			renderJSON(w, http.StatusOK, map[string]any{"success": true, "data": res})
		})
		r.Delete("/daily/{id}", func(w http.ResponseWriter, req *http.Request) {
			if err := svc.Planning.DeleteDailyPlanEvent(chi.URLParam(req, "id")); err != nil {
				renderError(w, http.StatusInternalServerError, err.Error())
				return
			}
			renderJSON(w, http.StatusOK, map[string]any{"success": true})
		})
	})

	// 5b. Floor Modules: Cutting Marker/Entries, Branding Challans, Stitching, Finishing, Packing & Costing
	if floorSvc != nil {
		r.Route("/api/floor", func(r chi.Router) {
			r.Get("/cutting-entries", func(w http.ResponseWriter, req *http.Request) {
				list, err := floorSvc.ListCuttingEntries(req.URL.Query().Get("orderNo"))
				if err != nil {
					renderError(w, http.StatusInternalServerError, err.Error())
					return
				}
				renderJSON(w, http.StatusOK, map[string]any{"success": true, "data": list})
			})
			r.Post("/cutting-entries", func(w http.ResponseWriter, req *http.Request) {
				var e floor.CuttingMarkerEntry
				if err := json.NewDecoder(req.Body).Decode(&e); err != nil {
					renderError(w, http.StatusBadRequest, "Invalid JSON")
					return
				}
				res, err := floorSvc.AddCuttingEntry(e)
				if err != nil {
					renderError(w, http.StatusBadRequest, err.Error())
					return
				}
				renderJSON(w, http.StatusOK, map[string]any{"success": true, "data": res})
			})

			r.Get("/branding", func(w http.ResponseWriter, req *http.Request) {
				list, err := floorSvc.ListBrandingChallans(req.URL.Query().Get("orderNo"))
				if err != nil {
					renderError(w, http.StatusInternalServerError, err.Error())
					return
				}
				renderJSON(w, http.StatusOK, map[string]any{
					"success":       true,
					"nextChallanNo": floorSvc.NextBrandingChallanNo(),
					"data":          list,
				})
			})
			r.Post("/branding", func(w http.ResponseWriter, req *http.Request) {
				var c floor.BrandingChallan
				if err := json.NewDecoder(req.Body).Decode(&c); err != nil {
					renderError(w, http.StatusBadRequest, "Invalid JSON")
					return
				}
				res, err := floorSvc.CreateBrandingChallan(c)
				if err != nil {
					renderError(w, http.StatusBadRequest, err.Error())
					return
				}
				renderJSON(w, http.StatusOK, map[string]any{"success": true, "data": res})
			})
			r.Post("/branding/{id}/receive", func(w http.ResponseWriter, req *http.Request) {
				var qc floor.BrandingChallan
				if err := json.NewDecoder(req.Body).Decode(&qc); err != nil {
					renderError(w, http.StatusBadRequest, "Invalid JSON")
					return
				}
				if err := floorSvc.ReceiveBrandingChallan(chi.URLParam(req, "id"), qc); err != nil {
					renderError(w, http.StatusBadRequest, err.Error())
					return
				}
				renderJSON(w, http.StatusOK, map[string]any{"success": true})
			})

			r.Get("/stitching", func(w http.ResponseWriter, req *http.Request) {
				list, err := floorSvc.ListStitching(req.URL.Query().Get("orderNo"))
				if err != nil {
					renderError(w, http.StatusInternalServerError, err.Error())
					return
				}
				renderJSON(w, http.StatusOK, map[string]any{"success": true, "data": list})
			})
			r.Post("/stitching", func(w http.ResponseWriter, req *http.Request) {
				var st floor.StitchingRecord
				if err := json.NewDecoder(req.Body).Decode(&st); err != nil {
					renderError(w, http.StatusBadRequest, "Invalid JSON")
					return
				}
				res, err := floorSvc.SaveStitching(st)
				if err != nil {
					renderError(w, http.StatusBadRequest, err.Error())
					return
				}
				renderJSON(w, http.StatusOK, map[string]any{"success": true, "data": res})
			})

			r.Get("/finishing", func(w http.ResponseWriter, req *http.Request) {
				orderNo := req.URL.Query().Get("orderNo")
				list, err := floorSvc.ListFinishing(orderNo)
				if err != nil {
					renderError(w, http.StatusInternalServerError, err.Error())
					return
				}
				renderJSON(w, http.StatusOK, map[string]any{
					"success":   true,
					"ironedQty": floorSvc.IronedQtyForOrder(orderNo),
					"data":      list,
				})
			})
			r.Post("/finishing", func(w http.ResponseWriter, req *http.Request) {
				var fn floor.FinishingRecord
				if err := json.NewDecoder(req.Body).Decode(&fn); err != nil {
					renderError(w, http.StatusBadRequest, "Invalid JSON")
					return
				}
				res, err := floorSvc.AddFinishing(fn)
				if err != nil {
					renderError(w, http.StatusBadRequest, err.Error())
					return
				}
				renderJSON(w, http.StatusOK, map[string]any{"success": true, "data": res})
			})

			r.Get("/packing", func(w http.ResponseWriter, req *http.Request) {
				orderNo := req.URL.Query().Get("orderNo")
				list, err := floorSvc.ListPackingCartons(orderNo)
				if err != nil {
					renderError(w, http.StatusInternalServerError, err.Error())
					return
				}
				renderJSON(w, http.StatusOK, map[string]any{
					"success":   true,
					"ironedQty": floorSvc.IronedQtyForOrder(orderNo),
					"data":      list,
				})
			})
			r.Post("/packing", func(w http.ResponseWriter, req *http.Request) {
				var c floor.PackingCarton
				if err := json.NewDecoder(req.Body).Decode(&c); err != nil {
					renderError(w, http.StatusBadRequest, "Invalid JSON")
					return
				}
				res, err := floorSvc.SavePackingCarton(c)
				if err != nil {
					renderError(w, http.StatusBadRequest, err.Error())
					return
				}
				renderJSON(w, http.StatusOK, map[string]any{"success": true, "data": res})
			})

			r.Get("/costing", func(w http.ResponseWriter, req *http.Request) {
				list, err := floorSvc.ListCostingSheets()
				if err != nil {
					renderError(w, http.StatusInternalServerError, err.Error())
					return
				}
				renderJSON(w, http.StatusOK, map[string]any{"success": true, "data": list})
			})
			r.Post("/costing", func(w http.ResponseWriter, req *http.Request) {
				var cs floor.CostingSheet
				if err := json.NewDecoder(req.Body).Decode(&cs); err != nil {
					renderError(w, http.StatusBadRequest, "Invalid JSON")
					return
				}
				res, err := floorSvc.SaveCostingSheet(cs)
				if err != nil {
					renderError(w, http.StatusBadRequest, err.Error())
					return
				}
				renderJSON(w, http.StatusOK, map[string]any{"success": true, "data": res})
			})
		})
	}

	// 6. Floor Cutting Station Endpoints (Station 4)
	r.Route("/api/cutting", func(r chi.Router) {
		r.Get("/orders", func(w http.ResponseWriter, req *http.Request) {
			list, err := svc.Cutting.ListCuttingOrders()
			if err != nil {
				renderError(w, http.StatusInternalServerError, err.Error())
				return
			}
			renderJSON(w, http.StatusOK, map[string]any{"success": true, "data": list})
		})

		r.Get("/job/{idOrOrderNo}", func(w http.ResponseWriter, req *http.Request) {
			idOrOrderNo := chi.URLParam(req, "idOrOrderNo")
			detail, err := svc.Cutting.GetCuttingJob(idOrOrderNo)
			if err != nil {
				renderError(w, http.StatusNotFound, err.Error())
				return
			}
			renderJSON(w, http.StatusOK, map[string]any{"success": true, "data": detail})
		})

		r.Post("/issue-roll", func(w http.ResponseWriter, req *http.Request) {
			var body struct {
				CuttingJobID string `json:"cuttingJobId"`
				RollCode     string `json:"rollCode"`
				OperatorName string `json:"operatorName"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				renderError(w, http.StatusBadRequest, "Invalid JSON payload: "+err.Error())
				return
			}
			res, err := svc.Cutting.IssueRollToJob(body.CuttingJobID, body.RollCode, body.OperatorName)
			if err != nil {
				renderError(w, http.StatusBadRequest, err.Error())
				return
			}
			renderJSON(w, http.StatusOK, res)
		})

		r.Post("/record-lay", func(w http.ResponseWriter, req *http.Request) {
			var payload cutting.RecordLayPayload
			if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
				renderError(w, http.StatusBadRequest, "Invalid JSON payload: "+err.Error())
				return
			}
			res, err := svc.Cutting.RecordCutLay(payload)
			if err != nil {
				renderError(w, http.StatusBadRequest, err.Error())
				return
			}
			renderJSON(w, http.StatusOK, map[string]any{"success": true, "data": res})
		})

		r.Post("/record-remnant", func(w http.ResponseWriter, req *http.Request) {
			var payload cutting.RecordRemnantPayload
			if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
				renderError(w, http.StatusBadRequest, "Invalid JSON payload: "+err.Error())
				return
			}
			res, err := svc.Cutting.RecordRemnant(payload)
			if err != nil {
				renderError(w, http.StatusBadRequest, err.Error())
				return
			}
			renderJSON(w, http.StatusOK, map[string]any{"success": true, "data": res})
		})

		r.Post("/bundle-slip/{bundleId}", func(w http.ResponseWriter, req *http.Request) {
			bundleID := chi.URLParam(req, "bundleId")
			slip, err := svc.Cutting.PrintBundleSlip(bundleID)
			if err != nil {
				renderError(w, http.StatusNotFound, err.Error())
				return
			}
			renderJSON(w, http.StatusOK, map[string]any{"success": true, "data": slip})
		})
	})

	// 7. Unified Graph Query Endpoints
	r.Route("/api/graph", func(r chi.Router) {
		r.Get("/nodes/{nodeId}", func(w http.ResponseWriter, req *http.Request) {
			nodeId := chi.URLParam(req, "nodeId")
			node, err := svc.Graph.GetNode(nodeId)
			if err != nil {
				renderError(w, http.StatusNotFound, "Node not found")
				return
			}
			renderJSON(w, http.StatusOK, map[string]any{"success": true, "data": node})
		})

		r.Get("/traverse", func(w http.ResponseWriter, req *http.Request) {
			startNode := req.URL.Query().Get("start")
			edgeType := req.URL.Query().Get("edge")
			dir := req.URL.Query().Get("direction")
			if dir == "" {
				dir = "OUT"
			}
			nodes, err := svc.Graph.Traverse(startNode, edgeType, dir)
			if err != nil {
				renderError(w, http.StatusInternalServerError, err.Error())
				return
			}
			renderJSON(w, http.StatusOK, map[string]any{"success": true, "data": nodes})
		})

		r.Get("/as-of", func(w http.ResponseWriter, req *http.Request) {
			nodeId := req.URL.Query().Get("nodeId")
			tsStr := req.URL.Query().Get("timestamp")
			ts, _ := strconv.ParseInt(tsStr, 10, 64)
			node, err := svc.Graph.AsOfNode(nodeId, ts)
			if err != nil {
				renderError(w, http.StatusNotFound, "No version found at timestamp")
				return
			}
			renderJSON(w, http.StatusOK, map[string]any{"success": true, "data": node})
		})
	})

	// 6. Sample Development & Product Creation Endpoints
	if svc.Products != nil {
		r.Route("/api/samples", func(r chi.Router) {
			r.Get("/next-development-no", func(w http.ResponseWriter, req *http.Request) {
				no, err := svc.Products.SuggestNextDevelopmentNo()
				if err != nil {
					renderError(w, http.StatusInternalServerError, err.Error())
					return
				}
				renderJSON(w, http.StatusOK, map[string]any{
					"success":                true,
					"suggestedDevelopmentNo": no,
					"nextDevelopmentNo":      no,
				})
			})

			r.Post("/", func(w http.ResponseWriter, req *http.Request) {
				var payload products.SampleDevelopmentPayload
				if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
					renderError(w, http.StatusBadRequest, "Invalid JSON payload: "+err.Error())
					return
				}
				res, err := svc.Products.CreateSampleDevelopment(payload)
				if err != nil {
					renderError(w, http.StatusBadRequest, err.Error())
					return
				}
				renderJSON(w, http.StatusOK, res)
			})

			r.Get("/", func(w http.ResponseWriter, req *http.Request) {
				limit, _ := strconv.Atoi(req.URL.Query().Get("limit"))
				offset, _ := strconv.Atoi(req.URL.Query().Get("offset"))
				list, err := svc.Products.ListSampleDevelopments(limit, offset)
				if err != nil {
					renderError(w, http.StatusInternalServerError, err.Error())
					return
				}
				renderJSON(w, http.StatusOK, map[string]any{"success": true, "data": list})
			})

			r.Get("/{id}", func(w http.ResponseWriter, req *http.Request) {
				id := chi.URLParam(req, "id")
				detail, err := svc.Products.GetSampleDevelopment(id)
				if err != nil {
					renderError(w, http.StatusNotFound, "Sample not found: "+err.Error())
					return
				}
				renderJSON(w, http.StatusOK, map[string]any{"success": true, "data": detail})
			})

			r.Patch("/{id}/status", func(w http.ResponseWriter, req *http.Request) {
				id := chi.URLParam(req, "id")
				var body struct {
					Status      string `json:"status"`
					ReworkNotes string `json:"reworkNotes"`
				}
				if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
					renderError(w, http.StatusBadRequest, "Invalid JSON: "+err.Error())
					return
				}
				if err := svc.Products.UpdateSampleDevelopmentStatus(id, body.Status, body.ReworkNotes); err != nil {
					renderError(w, http.StatusInternalServerError, err.Error())
					return
				}
				renderJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Status updated successfully"})
			})
		})

		r.Route("/api/products", func(r chi.Router) {
			r.Get("/suggest-sku", func(w http.ResponseWriter, req *http.Request) {
				brand := req.URL.Query().Get("brandLabel")
				genre := req.URL.Query().Get("genre")
				name := req.URL.Query().Get("productName")
				sku := svc.Products.SuggestSKU(brand, genre, name)
				renderJSON(w, http.StatusOK, map[string]any{
					"success": true,
					"skuCode": sku,
				})
			})

			r.Post("/", func(w http.ResponseWriter, req *http.Request) {
				var payload products.CreateProductPayload
				if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
					renderError(w, http.StatusBadRequest, "Invalid JSON: "+err.Error())
					return
				}
				res, err := svc.Products.CreateMasterProduct(payload)
				if err != nil {
					renderError(w, http.StatusBadRequest, err.Error())
					return
				}
				renderJSON(w, http.StatusOK, res)
			})

			r.Get("/", func(w http.ResponseWriter, req *http.Request) {
				limit, _ := strconv.Atoi(req.URL.Query().Get("limit"))
				offset, _ := strconv.Atoi(req.URL.Query().Get("offset"))
				list, err := svc.Products.ListMasterProducts(limit, offset)
				if err != nil {
					renderError(w, http.StatusInternalServerError, err.Error())
					return
				}
				renderJSON(w, http.StatusOK, map[string]any{"success": true, "data": list})
			})

			r.Get("/{id}", func(w http.ResponseWriter, req *http.Request) {
				id := chi.URLParam(req, "id")
				prod, err := svc.Products.GetMasterProduct(id)
				if err != nil {
					renderError(w, http.StatusNotFound, "Product not found: "+err.Error())
					return
				}
				renderJSON(w, http.StatusOK, map[string]any{"success": true, "data": prod})
			})
		})

		r.Route("/api/client-pricing", func(r chi.Router) {
			r.Get("/", func(w http.ResponseWriter, req *http.Request) {
				clientID := req.URL.Query().Get("clientId")
				list, err := svc.Products.ListClientProductPricing(clientID)
				if err != nil {
					renderError(w, http.StatusInternalServerError, err.Error())
					return
				}
				renderJSON(w, http.StatusOK, map[string]any{"success": true, "data": list})
			})

			r.Post("/", func(w http.ResponseWriter, req *http.Request) {
				var payload products.ClientPricingPayload
				if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
					renderError(w, http.StatusBadRequest, "Invalid JSON: "+err.Error())
					return
				}
				res, err := svc.Products.SetClientProductPricing(payload)
				if err != nil {
					renderError(w, http.StatusBadRequest, err.Error())
					return
				}
				renderJSON(w, http.StatusOK, res)
			})
		})
	}

	// 7. Workflow Dispatch Endpoint
	r.Post("/api/workflows/dispatch", func(w http.ResponseWriter, req *http.Request) {
		count, err := svc.Workflow.ProcessPendingEvents()
		if err != nil {
			renderError(w, http.StatusInternalServerError, err.Error())
			return
		}
		renderJSON(w, http.StatusOK, map[string]any{"success": true, "dispatchedCount": count})
	})

	// 7. File Upload Endpoint (Images, Artwork, Specs — Local Disk or Vercel Blob)
	r.Post("/api/upload", func(w http.ResponseWriter, req *http.Request) {
		maxBytes := uploadStore.MaxBytes()
		req.Body = http.MaxBytesReader(w, req.Body, maxBytes+(1<<20))
		if err := req.ParseMultipartForm(maxBytes + (1 << 20)); err != nil {
			var maxErr *http.MaxBytesError
			if errors.As(err, &maxErr) {
				renderError(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("File too large (%d MB max per upload)", maxBytes/(1<<20)))
				return
			}
			renderError(w, http.StatusBadRequest, "File too large or invalid multipart form")
			return
		}

		file, handler, err := req.FormFile("file")
		if err != nil {
			renderError(w, http.StatusBadRequest, "Missing 'file' field in multipart form")
			return
		}
		defer file.Close()

		if mediaSvc != nil && uploadStore.Mode() == "cloudflare-r2" {
			if qErr := mediaSvc.CheckFreeTierQuota(handler.Size); qErr != nil {
				status := http.StatusInternalServerError
				if errors.Is(qErr, media.ErrQuotaExceeded) {
					status = http.StatusInsufficientStorage
				}
				renderError(w, status, qErr.Error())
				return
			}
		}

		res, err := uploadStore.Save(req.Context(), handler.Filename, handler.Header.Get("Content-Type"), file, handler.Size)
		if err != nil {
			status := http.StatusInternalServerError
			if errors.Is(err, storage.ErrFileTooLarge) {
				status = http.StatusRequestEntityTooLarge
			}
			renderError(w, status, err.Error())
			return
		}

		renderJSON(w, http.StatusOK, map[string]any{
			"success":     true,
			"url":         res.URL,
			"filename":    res.Filename,
			"size":        res.Size,
			"contentType": res.ContentType,
			"storage":     res.StorageMode,
		})
	})

	// 7b. Frontier Media Pipeline (Presigned Direct-to-R2 Uploads, Asset Dedupe & Product Galleries)
	r.Route("/api/media", func(r chi.Router) {
		r.Post("/presign", func(w http.ResponseWriter, req *http.Request) {
			var body struct {
				Filename    string `json:"filename"`
				ContentType string `json:"contentType"`
				SHA256      string `json:"sha256"`
				SizeBytes   int64  `json:"sizeBytes"`
			}
			_ = json.NewDecoder(req.Body).Decode(&body)

			if mediaSvc != nil && uploadStore.Mode() == "cloudflare-r2" {
				if qErr := mediaSvc.CheckFreeTierQuota(body.SizeBytes); qErr != nil {
					status := http.StatusInternalServerError
					if errors.Is(qErr, media.ErrQuotaExceeded) {
						status = http.StatusInsufficientStorage
					}
					renderError(w, status, qErr.Error())
					return
				}
			}

			presigner, ok := uploadStore.(storage.PresigningStore)
			if !ok {
				renderJSON(w, http.StatusOK, map[string]any{
					"success":        true,
					"direct":         false,
					"uploadEndpoint": "/api/upload",
					"storage":        uploadStore.Mode(),
				})
				return
			}

			ext := path.Ext(path.Base(strings.TrimSpace(body.Filename)))
			if ext == "" || strings.Contains(ext, "/") || strings.Contains(ext, "..") {
				ext = ".webp"
			}
			keyPart := strings.Map(func(r rune) rune {
				if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
					return r
				}
				return -1
			}, strings.TrimSpace(body.SHA256))
			if keyPart == "" {
				keyPart = fmt.Sprintf("%d", time.Now().UnixNano())
			}
			objectKey := fmt.Sprintf("edge/%s%s", keyPart, ext)
			res, err := presigner.PresignPut(req.Context(), objectKey, body.ContentType, 15*time.Minute)
			if err != nil {
				renderError(w, http.StatusInternalServerError, err.Error())
				return
			}
			renderJSON(w, http.StatusOK, map[string]any{
				"success":   true,
				"direct":    true,
				"uploadUrl": res.UploadURL,
				"publicUrl": res.PublicURL,
				"objectKey": res.ObjectKey,
				"method":    res.Method,
				"headers":   res.Headers,
				"expiresAt": res.ExpiresAt,
				"storage":   res.StorageMode,
			})
		})

		if mediaSvc != nil {
			r.Get("/quota", func(w http.ResponseWriter, req *http.Request) {
				q, err := mediaSvc.QuotaStatus()
				if err != nil {
					renderError(w, http.StatusInternalServerError, err.Error())
					return
				}
				renderJSON(w, http.StatusOK, map[string]any{
					"success": true,
					"storage": uploadStore.Mode(),
					"quota":   q,
				})
			})

			r.Post("/register", func(w http.ResponseWriter, req *http.Request) {
				var payload media.RegisterAssetPayload
				if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
					renderError(w, http.StatusBadRequest, "Invalid JSON: "+err.Error())
					return
				}
				res, err := mediaSvc.RegisterAsset(payload)
				if err != nil {
					status := http.StatusBadRequest
					if errors.Is(err, media.ErrQuotaExceeded) {
						status = http.StatusInsufficientStorage
					}
					renderError(w, status, err.Error())
					return
				}
				renderJSON(w, http.StatusOK, res)
			})

			r.Get("/product/{id}", func(w http.ResponseWriter, req *http.Request) {
				id := chi.URLParam(req, "id")
				items, err := mediaSvc.ListProductGallery(id)
				if err != nil {
					renderError(w, http.StatusInternalServerError, err.Error())
					return
				}
				renderJSON(w, http.StatusOK, map[string]any{"success": true, "data": items})
			})
		}
	})

	// Serve Static Uploads only when using local filesystem storage
	if !uploadStore.IsRemote() && uploadStore.LocalDir() != "" {
		_ = os.MkdirAll(uploadStore.LocalDir(), 0755)
		uploadsFS := http.Dir(uploadStore.LocalDir())
		r.Handle("/data/uploads/*", http.StripPrefix("/data/uploads/", http.FileServer(uploadsFS)))
	}

	// 8. Svelte 5 Frontend SPA Serving (Embedded in binary or disk fallback)
	if svc.WebFS != nil {
		indexHTML, _ := fs.ReadFile(svc.WebFS, "index.html")
		fileServer := http.FileServerFS(svc.WebFS)

		r.Handle("/*", http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			p := strings.TrimPrefix(path.Clean(req.URL.Path), "/")
			if p == "" || p == "index.html" {
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				w.Header().Set("Cache-Control", "no-cache")
				http.ServeContent(w, req, "index.html", time.Time{}, bytes.NewReader(indexHTML))
				return
			}
			if _, err := fs.Stat(svc.WebFS, p); err != nil {
				// Unknown route -> SPA fallback
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				w.Header().Set("Cache-Control", "no-cache")
				http.ServeContent(w, req, "index.html", time.Time{}, bytes.NewReader(indexHTML))
				return
			}
			if strings.HasPrefix(p, "assets/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			}
			fileServer.ServeHTTP(w, req)
		}))
	} else if svc.WebDir != "" {
		if _, err := os.Stat(svc.WebDir); err == nil {
			fileServer := http.FileServer(http.Dir(svc.WebDir))
			r.Handle("/*", http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				path := svc.WebDir + req.URL.Path
				if _, err := os.Stat(path); os.IsNotExist(err) {
					http.ServeFile(w, req, svc.WebDir+"/index.html")
					return
				}
				fileServer.ServeHTTP(w, req)
			}))
		}
	}

	return r
}

func setupMiddleware(r *chi.Mux) {
	r.Use(middleware.RequestID)
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   []string{"*"},
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-CSRF-Token"},
		ExposedHeaders:   []string{"Link"},
		AllowCredentials: true,
		MaxAge:           300,
	}))
}

func renderJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func renderError(w http.ResponseWriter, status int, message string) {
	renderJSON(w, status, map[string]any{
		"success": false,
		"error":   message,
	})
}
