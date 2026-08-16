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

func TestTransferAPIWorkflow(t *testing.T) {
	db, err := sql.Open("sqlite", "file:transfer-api?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	st := store.NewFromDB(db, "sqlite")
	if err := st.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	fixed := func() time.Time { return time.Date(2026, 8, 16, 12, 0, 0, 0, time.UTC) }
	svc := service.New(st).WithClock(fixed)
	ctx := context.Background()
	cat, _ := svc.CreateCategory(ctx, model.CreateCategoryInput{Name: "食品"}, "seed")
	sup, _ := svc.CreateSupplier(ctx, model.CreateSupplierInput{Name: "供应商"}, "seed")
	from, _ := svc.CreateLocation(ctx, model.CreateLocationInput{Code: "A", Name: "源仓位"}, "seed")
	to, _ := svc.CreateLocation(ctx, model.CreateLocationInput{Code: "B", Name: "目标仓位"}, "seed")
	product, _ := svc.CreateProduct(ctx, model.CreateProductInput{Code: "P1", Name: "饼干", CategoryID: cat.ID, SupplierID: &sup.ID, Unit: model.UnitBox}, "seed")
	batch, err := svc.Inbound(ctx, model.InboundInput{ProductID: product.ID, BatchNo: "B001", LocationID: from.ID, SupplierID: &sup.ID, Quantity: 9, ProductionDate: "2026-08-01", ExpiryDate: "2026-09-01", Operator: "seed"})
	if err != nil {
		t.Fatal(err)
	}
	router := NewRouter(svc, slog.New(slog.NewTextHandler(io.Discard, nil)))

	created := performJSON(t, router, http.MethodPost, "/api/transfers", map[string]any{
		"batch_id": batch.ID, "to_location_id": to.ID, "quantity": 4, "reason": "整理", "operator": "alice",
	}, "", http.StatusCreated)
	var tr model.Transfer
	decodeData(t, created, &tr)
	if tr.ID == 0 || tr.Status != model.TransferPending {
		t.Fatalf("unexpected create response: %+v", tr)
	}

	listed := performJSON(t, router, http.MethodGet, "/api/transfers?status=pending&page=1&page_size=10", nil, "", http.StatusOK)
	var page struct {
		Items []model.TransferDetail `json:"items"`
		Total int64                  `json:"total"`
	}
	decodeData(t, listed, &page)
	if page.Total != 1 || len(page.Items) != 1 || page.Items[0].ID != tr.ID {
		t.Fatalf("unexpected list response: %+v", page)
	}

	confirmed := performJSON(t, router, http.MethodPost, fmt.Sprintf("/api/transfers/%d/confirm", tr.ID), nil, "manager", http.StatusOK)
	var detail model.TransferDetail
	decodeData(t, confirmed, &detail)
	if detail.Status != model.TransferConfirmed {
		t.Fatalf("unexpected confirm response: %+v", detail)
	}
	stats := performJSON(t, router, http.MethodGet, "/api/reports/transfer-stats", nil, "", http.StatusOK)
	var summary model.TransferStats
	decodeData(t, stats, &summary)
	if summary.Confirmed != 1 || summary.TotalQuantity != 4 {
		t.Fatalf("unexpected stats: %+v", summary)
	}
}

type testEnvelope struct {
	Code string          `json:"code"`
	Data json.RawMessage `json:"data"`
}

func performJSON(t *testing.T, h http.Handler, method, path string, body any, operator string, wantStatus int) testEnvelope {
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
	if rr.Code != wantStatus {
		t.Fatalf("%s %s: status=%d body=%s", method, path, rr.Code, rr.Body.String())
	}
	var env testEnvelope
	if err := json.Unmarshal(rr.Body.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	return env
}

func decodeData(t *testing.T, env testEnvelope, out any) {
	t.Helper()
	if env.Code != "OK" {
		t.Fatalf("unexpected code %s", env.Code)
	}
	if err := json.Unmarshal(env.Data, out); err != nil {
		t.Fatal(err)
	}
}
