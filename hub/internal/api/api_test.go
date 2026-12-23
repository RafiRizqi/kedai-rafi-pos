package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"pos/hub/internal/db"
)

func setupTestServer(t *testing.T) *Server {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "test.sqlite")
	pools, err := db.Open(dbPath)
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { _ = pools.Close() })

	seedPath := filepath.Join("..", "..", "seed", "m0_seed.json")
	seeded, err := db.SeedIfEmpty(context.Background(), pools, seedPath)
	if err != nil {
		t.Fatalf("db.SeedIfEmpty: %v", err)
	}
	if !seeded {
		t.Fatalf("expected database to be seeded")
	}
	return NewServer(pools)
}

func TestMenuAndOrderIdempotencyFlow(t *testing.T) {
	srv := setupTestServer(t)

	// 1. GET /api/menu returns Kedai Rafi seed data.
	req := httptest.NewRequest(http.MethodGet, "/api/menu", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/menu status %d: %s", rec.Code, rec.Body.String())
	}
	var menu MenuResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &menu); err != nil {
		t.Fatalf("unmarshal menu: %v", err)
	}
	if menu.OutletSettings.Nama != "Kedai Rafi" {
		t.Fatalf("unexpected outlet name: %s", menu.OutletSettings.Nama)
	}
	if len(menu.Products) < 8 || menu.ActiveDay.Date == "" || menu.ActiveShift.ID == "" {
		t.Fatalf("incomplete seed menu/day/shift")
	}

	// 2. Missing Idempotency-Key -> 400.
	orderPayload := map[string]any{
		"service_type":  "dine_in",
		"table_id":      "0195f140-0000-7000-8000-000000000001",
		"queue_tag":     nil,
		"member_id":     nil,
		"redeem_points": 0,
		"items": []map[string]any{
			{
				"product_id":   "0195f130-0000-7000-8000-000000000001",
				"variant_id":   "0195f131-0000-7000-8000-000000000002",
				"modifier_ids": []string{"0195f121-0000-7000-8000-000000000004"},
				"qty":          2,
				"note":         "Less ice",
			},
			{
				"product_id":   "0195f130-0000-7000-8000-000000000008",
				"variant_id":   nil,
				"modifier_ids": []string{},
				"qty":          1,
				"note":         "Dihangatkan",
			},
		},
		"order_discount": map[string]any{
			"type":   "percent",
			"value":  1000,
			"reason": "Test Blueprint",
		},
		"payment": map[string]any{
			"method":   "cash",
			"tendered": 100000,
		},
	}
	bodyBytes, _ := json.Marshal(orderPayload)

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/orders", bytes.NewReader(bodyBytes))
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 without Idempotency-Key, got %d", rec.Code)
	}

	// 3. Valid POST /api/orders -> 201 A001 matching Blueprint Section 5 exact numbers.
	idemKey := "9b1deb4d-3b7d-4bad-9bdd-2b0d7b3dcb6d"
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/orders", bytes.NewReader(bodyBytes))
	req.Header.Set("Idempotency-Key", idemKey)
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /api/orders status %d: %s", rec.Code, rec.Body.String())
	}
	var order1 OrderResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &order1); err != nil {
		t.Fatalf("unmarshal order1: %v", err)
	}
	if order1.Number != "A001" || order1.Subtotal != 91000 || order1.OrderDiscount != 9100 ||
		order1.ServiceAmount != 4095 || order1.TaxAmount != 8600 || order1.Rounding != 5 ||
		order1.Total != 94600 || order1.PointsEarned != 8 {
		t.Fatalf("unexpected order1 calculation: %+v", order1)
	}
	if order1.Payment.Change == nil || *order1.Payment.Change != 5400 {
		t.Fatalf("unexpected change: %+v", order1.Payment.Change)
	}

	// 4. Retry same Idempotency-Key + same payload -> exact same A001.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/orders", bytes.NewReader(bodyBytes))
	req.Header.Set("Idempotency-Key", idemKey)
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("retry status %d: %s", rec.Code, rec.Body.String())
	}
	var orderReplay OrderResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &orderReplay)
	if orderReplay.ID != order1.ID || orderReplay.Number != "A001" {
		t.Fatalf("expected replay A001 (%s), got %s (%s)", order1.ID, orderReplay.Number, orderReplay.ID)
	}

	// 5. Same Idempotency-Key + different payload -> 422.
	diffPayload := map[string]any{
		"service_type": "takeaway",
		"items": []map[string]any{
			{"product_id": "0195f130-0000-7000-8000-000000000008", "qty": 1},
		},
		"payment": map[string]any{"method": "cash", "tendered": 50000},
	}
	diffBytes, _ := json.Marshal(diffPayload)
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/orders", bytes.NewReader(diffBytes))
	req.Header.Set("Idempotency-Key", idemKey)
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 on conflicting payload, got %d: %s", rec.Code, rec.Body.String())
	}

	// 6. Insufficient cash -> 400.
	lowCashPayload := map[string]any{
		"service_type": "takeaway",
		"items": []map[string]any{
			{"product_id": "0195f130-0000-7000-8000-000000000008", "qty": 1},
		},
		"payment": map[string]any{"method": "cash", "tendered": 1000},
	}
	lowBytes, _ := json.Marshal(lowCashPayload)
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/orders", bytes.NewReader(lowBytes))
	req.Header.Set("Idempotency-Key", "11111111-2222-4333-8444-555555555555")
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on insufficient cash, got %d: %s", rec.Code, rec.Body.String())
	}

	// 7. GET /api/orders returns only 1 order (A001) with snapshot items & modifiers.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/orders", nil)
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/orders status %d: %s", rec.Code, rec.Body.String())
	}
	var orders []OrderResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &orders); err != nil {
		t.Fatalf("unmarshal orders: %v", err)
	}
	if len(orders) != 1 {
		t.Fatalf("expected 1 order in history, got %d", len(orders))
	}
	if len(orders[0].Items) != 2 {
		t.Fatalf("expected 2 items in A001, got %d", len(orders[0].Items))
	}
	if orders[0].TableLabel == nil || *orders[0].TableLabel != "M01" {
		t.Fatalf("expected table label M01, got %+v", orders[0].TableLabel)
	}
}
