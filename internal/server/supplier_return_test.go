package server

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"foodbatch/internal/model"
	"foodbatch/internal/service"
	"foodbatch/internal/store"
	_ "modernc.org/sqlite"
)

func TestSupplierReturnHTTPWorkflow(t *testing.T) {
	db, err := sql.Open("sqlite", "file:server_supplier_return?mode=memory&cache=shared")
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
	category, err := svc.CreateCategory(ctx, model.CreateCategoryInput{Name: "饮料"}, "test")
	if err != nil {
		t.Fatal(err)
	}
	supplier, err := svc.CreateSupplier(ctx, model.CreateSupplierInput{Name: "供应商A"}, "test")
	if err != nil {
		t.Fatal(err)
	}
	location, err := svc.CreateLocation(ctx, model.CreateLocationInput{Code: "A-01", Name: "A区"}, "test")
	if err != nil {
		t.Fatal(err)
	}
	product, err := svc.CreateProduct(ctx, model.CreateProductInput{Code: "P001", Name: "牛奶", CategoryID: category.ID, SupplierID: &supplier.ID, Unit: model.UnitBottle}, "test")
	if err != nil {
		t.Fatal(err)
	}
	batch, err := svc.Inbound(ctx, model.InboundInput{ProductID: product.ID, BatchNo: "B001", LocationID: location.ID, SupplierID: &supplier.ID,
		Quantity: 10, ProductionDate: "2026-08-01", ExpiryDate: "2026-09-01", Operator: "warehouse01"})
	if err != nil {
		t.Fatal(err)
	}
	router := NewRouter(svc, slog.New(slog.NewTextHandler(io.Discard, nil)))

	body := `{"external_return_no":"EXT-HTTP-001","supplier_id":` + strconv.FormatInt(supplier.ID, 10) + `,"batch_id":` + strconv.FormatInt(batch.ID, 10) + `,"quantity":3,"reason":"质量问题","operator":"buyer01"}`
	created := performRequest(router, http.MethodPost, "/api/supplier-returns", body, "")
	if created.Code != http.StatusCreated {
		t.Fatalf("create status=%d body=%s", created.Code, created.Body.String())
	}
	var createResponse struct {
		Data model.SupplierReturnDetail `json:"data"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &createResponse); err != nil {
		t.Fatal(err)
	}
	returnID := createResponse.Data.ID

	listed := performRequest(router, http.MethodGet, "/api/supplier-returns?status=pending&supplier_id="+strconv.FormatInt(supplier.ID, 10), "", "")
	if listed.Code != http.StatusOK {
		t.Fatalf("list status=%d body=%s", listed.Code, listed.Body.String())
	}
	confirmed := performRequest(router, http.MethodPost, "/api/supplier-returns/"+strconv.FormatInt(returnID, 10)+"/confirm", "", "manager01")
	if confirmed.Code != http.StatusOK {
		t.Fatalf("confirm status=%d body=%s", confirmed.Code, confirmed.Body.String())
	}
	locked := performRequest(router, http.MethodPut, "/api/supplier-returns/"+strconv.FormatInt(returnID, 10), `{"quantity":2}`, "manager01")
	if locked.Code != http.StatusConflict {
		t.Fatalf("update confirmed status=%d body=%s", locked.Code, locked.Body.String())
	}
	ranking := performRequest(router, http.MethodGet, "/api/reports/supplier-return-ranking?limit=10", "", "")
	if ranking.Code != http.StatusOK {
		t.Fatalf("ranking status=%d body=%s", ranking.Code, ranking.Body.String())
	}
}

func performRequest(handler http.Handler, method, target, body, operator string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, bytes.NewBufferString(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if operator != "" {
		req.Header.Set("X-Operator", operator)
	}
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)
	return rr
}
