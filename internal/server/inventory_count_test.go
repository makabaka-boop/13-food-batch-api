package server

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"foodbatch/internal/model"
	"foodbatch/internal/service"
	"foodbatch/internal/store"
	_ "modernc.org/sqlite"
)

func TestInventoryCountAPIWorkflow(t *testing.T) {
	db, err := sql.Open("sqlite", "file:count-api?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	st := store.NewFromDB(db, "sqlite")
	if err := st.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	svc := service.New(st).WithClock(func() time.Time { return time.Date(2026, 8, 16, 12, 0, 0, 0, time.UTC) })
	ctx := context.Background()
	cat, _ := svc.CreateCategory(ctx, model.CreateCategoryInput{Name: "食品"}, "seed")
	sup, _ := svc.CreateSupplier(ctx, model.CreateSupplierInput{Name: "供应商"}, "seed")
	loc, _ := svc.CreateLocation(ctx, model.CreateLocationInput{Code: "A", Name: "A仓位"}, "seed")
	product, _ := svc.CreateProduct(ctx, model.CreateProductInput{Code: "P1", Name: "面包", CategoryID: cat.ID, SupplierID: &sup.ID, Unit: model.UnitPack}, "seed")
	_, err = svc.Inbound(ctx, model.InboundInput{ProductID: product.ID, BatchNo: "B1", LocationID: loc.ID, SupplierID: &sup.ID, Quantity: 5, ProductionDate: "2026-08-01", ExpiryDate: "2026-09-01", Operator: "seed"})
	if err != nil {
		t.Fatal(err)
	}
	router := NewRouter(svc, slog.New(slog.NewTextHandler(io.Discard, nil)))

	created := countRequest(t, router, http.MethodPost, "/api/inventory-counts", map[string]any{"location_id": loc.ID, "operator": "leader"}, "", http.StatusCreated)
	var task model.InventoryCountDetail
	countDecode(t, created, &task)
	if task.Status != model.CountPending || len(task.Items) != 1 {
		t.Fatalf("create mismatch: %+v", task)
	}
	path := "/api/inventory-counts/" + itoaTest(task.ID) + "/items/" + itoaTest(task.Items[0].ID)
	countRequest(t, router, http.MethodPut, path, map[string]any{"actual_quantity": 6, "remark": "多一件"}, "counter", http.StatusOK)
	submitted := countRequest(t, router, http.MethodPost, "/api/inventory-counts/"+itoaTest(task.ID)+"/submit", nil, "leader", http.StatusOK)
	countDecode(t, submitted, &task)
	if task.Status != model.CountSubmitted || task.Items[0].Difference == nil || *task.Items[0].Difference != 1 {
		t.Fatalf("submit mismatch: %+v", task)
	}
	listed := countRequest(t, router, http.MethodGet, "/api/inventory-counts?status=submitted", nil, "", http.StatusOK)
	var page struct {
		Items []model.InventoryCountDetail `json:"items"`
		Total int64                        `json:"total"`
	}
	countDecode(t, listed, &page)
	if page.Total != 1 {
		t.Fatalf("list mismatch: %+v", page)
	}
	stats := countRequest(t, router, http.MethodGet, "/api/reports/inventory-count-differences?location_id="+itoaTest(loc.ID), nil, "", http.StatusOK)
	var summary []model.InventoryCountDifferenceSummary
	countDecode(t, stats, &summary)
	if len(summary) != 1 || summary[0].GainQuantity != 1 {
		t.Fatalf("summary mismatch: %+v", summary)
	}
}

type countEnvelope struct {
	Code string          `json:"code"`
	Data json.RawMessage `json:"data"`
}

func countRequest(t *testing.T, h http.Handler, method, path string, body any, operator string, status int) countEnvelope {
	t.Helper()
	var raw []byte
	if body != nil {
		raw, _ = json.Marshal(body)
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(raw))
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if operator != "" {
		req.Header.Set("X-Operator", operator)
	}
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != status {
		t.Fatalf("%s %s status=%d body=%s", method, path, rr.Code, rr.Body.String())
	}
	var env countEnvelope
	if err := json.Unmarshal(rr.Body.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	return env
}
func countDecode(t *testing.T, env countEnvelope, out any) {
	t.Helper()
	if env.Code != "OK" {
		t.Fatalf("code=%s", env.Code)
	}
	if err := json.Unmarshal(env.Data, out); err != nil {
		t.Fatal(err)
	}
}
func itoaTest(v int64) string { return fmt.Sprintf("%d", v) }

// emptyReader is an io.Reader whose length is unknown to net/http (it is not a
// *bytes.Buffer/*bytes.Reader/*strings.Reader), so the resulting request has
// ContentLength == -1. Reading it yields EOF immediately. This mimics a POST
// with no body sent via chunked transfer encoding, or a client that sets
// req.Body directly to an empty reader.
type emptyReader struct{}

func (emptyReader) Read(p []byte) (int, error) { return 0, io.EOF }

// TestSubmitInventoryCountOperatorHeaderOnly reproduces the submit failure when
// the caller passes the operator only via the X-Operator header and sends no
// request body. With an empty body of unknown length the handler forced JSON
// decoding and returned a parameter error (EOF), blocking submission.
func TestSubmitInventoryCountOperatorHeaderOnly(t *testing.T) {
	db, err := sql.Open("sqlite", "file:count-submit?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	st := store.NewFromDB(db, "sqlite")
	if err := st.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	svc := service.New(st).WithClock(func() time.Time { return time.Date(2026, 8, 16, 12, 0, 0, 0, time.UTC) })
	ctx := context.Background()
	cat, _ := svc.CreateCategory(ctx, model.CreateCategoryInput{Name: "食品"}, "seed")
	sup, _ := svc.CreateSupplier(ctx, model.CreateSupplierInput{Name: "供应商"}, "seed")
	loc, _ := svc.CreateLocation(ctx, model.CreateLocationInput{Code: "A", Name: "A仓位"}, "seed")
	product, _ := svc.CreateProduct(ctx, model.CreateProductInput{Code: "P1", Name: "面包", CategoryID: cat.ID, SupplierID: &sup.ID, Unit: model.UnitPack}, "seed")
	_, err = svc.Inbound(ctx, model.InboundInput{ProductID: product.ID, BatchNo: "B1", LocationID: loc.ID, SupplierID: &sup.ID, Quantity: 5, ProductionDate: "2026-08-01", ExpiryDate: "2026-09-01", Operator: "seed"})
	if err != nil {
		t.Fatal(err)
	}
	router := NewRouter(svc, slog.New(slog.NewTextHandler(io.Discard, nil)))

	created := countRequest(t, router, http.MethodPost, "/api/inventory-counts", map[string]any{"location_id": loc.ID, "operator": "leader"}, "", http.StatusCreated)
	var task model.InventoryCountDetail
	countDecode(t, created, &task)
	path := "/api/inventory-counts/" + itoaTest(task.ID) + "/items/" + itoaTest(task.Items[0].ID)
	countRequest(t, router, http.MethodPut, path, map[string]any{"actual_quantity": 5}, "counter", http.StatusOK)

	// Submit with no request body (unknown length) and only the X-Operator header.
	req := httptest.NewRequest(http.MethodPost, "/api/inventory-counts/"+itoaTest(task.ID)+"/submit", emptyReader{})
	req.Header.Set("X-Operator", "leader")
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("submit with X-Operator header and no body should succeed, got status=%d body=%s", rr.Code, rr.Body.String())
	}
	var env countEnvelope
	if err := json.Unmarshal(rr.Body.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	var submitted model.InventoryCountDetail
	countDecode(t, env, &submitted)
	if submitted.Status != model.CountSubmitted {
		t.Fatalf("expected submitted status, got %s", submitted.Status)
	}
}
