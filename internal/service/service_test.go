package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"foodbatch/internal/model"
	"foodbatch/internal/store"
	_ "modernc.org/sqlite" // pure-Go sqlite driver for in-memory tests
	"sync/atomic"
	"testing"
	"time"
)

var fixedNow = func() time.Time { return time.Date(2026, 8, 16, 12, 0, 0, 0, time.UTC) }
var testDBSeq atomic.Int64

func newTestService(t *testing.T) (*Service, *store.Store) {
	t.Helper()
	n := testDBSeq.Add(1)
	db, err := sql.Open("sqlite", fmt.Sprintf("file:mem%d?mode=memory&cache=shared", n))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	db.SetMaxOpenConns(1)
	st := store.NewFromDB(db, "sqlite")
	if err := st.Migrate(context.Background()); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return New(st).WithClock(fixedNow), st
}
func mustNoErr(t *testing.T, what string, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("%s: unexpected error: %v", what, err)
	}
}
func mustErr(t *testing.T, what string, err error) error {
	t.Helper()
	if err == nil {
		t.Fatalf("%s: expected error, got nil", what)
	}
	return err
}
func mustErrCode(t *testing.T, what string, err error, code model.ErrorCode) {
	t.Helper()
	e := mustErr(t, what, err)
	var be *model.BizError
	if !errors.As(e, &be) || be.Code != code {
		t.Fatalf("%s: want code %s, got %v", what, code, err)
	}
}
func seed(t *testing.T, svc *Service) (catID, supID, locID, prodID int64) {
	t.Helper()
	ctx := context.Background()
	cat, err := svc.CreateCategory(ctx, model.CreateCategoryInput{Name: "饮料"}, "tester")
	mustNoErr(t, "create category", err)
	sup, err := svc.CreateSupplier(ctx, model.CreateSupplierInput{Name: "供货商A", Contact: "王经理"}, "tester")
	mustNoErr(t, "create supplier", err)
	loc, err := svc.CreateLocation(ctx, model.CreateLocationInput{Code: "A-01", Name: "A区1架"}, "tester")
	mustNoErr(t, "create location", err)
	prod, err := svc.CreateProduct(ctx, model.CreateProductInput{Code: "MILK001", Name: "牛奶", CategoryID: cat.ID, SupplierID: &sup.ID, Unit: model.UnitBottle, Spec: "250ml"}, "tester")
	mustNoErr(t, "create product", err)
	return cat.ID, sup.ID, loc.ID, prod.ID
}
func inbound(t *testing.T, svc *Service, prodID, locID, supID int64, batchNo, prod, exp string, qty int) *model.Batch {
	t.Helper()
	in := model.InboundInput{ProductID: prodID, BatchNo: batchNo, LocationID: locID, SupplierID: &supID, Quantity: qty, ProductionDate: prod, ExpiryDate: exp, Operator: "alice", Reason: "采购入库"}
	b, err := svc.Inbound(context.Background(), in)
	mustNoErr(t, "inbound "+batchNo, err)
	return b
}
func TestInboundValidation(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	_, supID, locID, prodID := seed(t, svc)
	_, err := svc.Inbound(ctx, model.InboundInput{ProductID: prodID, BatchNo: "X1", LocationID: locID, Quantity: 5, ProductionDate: "2026-09-01", ExpiryDate: "2026-10-01", Operator: "a"})
	mustErrCode(t, "future production", err, model.CodeInvalid)
	_, err = svc.Inbound(ctx, model.InboundInput{ProductID: prodID, BatchNo: "X2", LocationID: locID, Quantity: 5, ProductionDate: "2026-08-01", ExpiryDate: "2026-08-01", Operator: "a"})
	mustErrCode(t, "expiry==production", err, model.CodeInvalid)
	_, err = svc.Inbound(ctx, model.InboundInput{ProductID: prodID, BatchNo: "X3", LocationID: locID, Quantity: 0, ProductionDate: "2026-08-01", ExpiryDate: "2026-09-01", Operator: "a"})
	mustErrCode(t, "zero quantity", err, model.CodeInvalid)
	_, err = svc.Inbound(ctx, model.InboundInput{ProductID: prodID, BatchNo: "X4", LocationID: locID, Quantity: 5, ProductionDate: "2026-08-01", ExpiryDate: "2026-09-01"})
	mustErrCode(t, "missing operator", err, model.CodeInvalid)
	inbound(t, svc, prodID, locID, supID, "DUP", "2026-08-01", "2026-09-01", 10)
	_, err = svc.Inbound(ctx, model.InboundInput{ProductID: prodID, BatchNo: "DUP", LocationID: locID, Quantity: 3, ProductionDate: "2026-08-01", ExpiryDate: "2026-09-01", Operator: "a"})
	mustErrCode(t, "duplicate batch", err, model.CodeConflict)
	b := inbound(t, svc, prodID, locID, supID, "OK", "2026-08-01", "2026-08-20", 10)
	flows, total, err := svc.ListFlows(ctx, model.FlowFilter{BatchID: &b.ID})
	mustNoErr(t, "list flows", err)
	if total != 1 || len(flows) != 1 || flows[0].FlowType != model.FlowInbound || flows[0].Quantity != 10 {
		t.Fatalf("inbound flow mismatch: total=%d flows=%+v", total, flows)
	}
}
func TestCrossBatchFIFOOutbound(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	_, supID, locID, prodID := seed(t, svc)
	b1 := inbound(t, svc, prodID, locID, supID, "B1", "2026-08-01", "2026-08-20", 10)
	b2 := inbound(t, svc, prodID, locID, supID, "B2", "2026-08-02", "2026-08-25", 10)
	res, err := svc.Outbound(ctx, model.OutboundInput{ProductID: prodID, Quantity: 15, Reason: "发货", Operator: "bob"})
	mustNoErr(t, "outbound 15", err)
	if res.TotalQuantity != 15 || len(res.Items) != 2 {
		t.Fatalf("expected 2 items totalling 15, got %+v", res)
	}
	if res.Items[0].BatchID != b1.ID || res.Items[0].Quantity != 10 {
		t.Fatalf("first item should be b1/10, got %+v", res.Items[0])
	}
	if res.Items[1].BatchID != b2.ID || res.Items[1].Quantity != 5 {
		t.Fatalf("second item should be b2/5, got %+v", res.Items[1])
	}
	if b, _ := svc.GetBatch(ctx, b1.ID); b.Quantity != 0 {
		t.Fatalf("b1 should be 0, got %d", b.Quantity)
	}
	if b, _ := svc.GetBatch(ctx, b2.ID); b.Quantity != 5 {
		t.Fatalf("b2 should be 5, got %d", b.Quantity)
	}
	flows, _, err := svc.ListFlows(ctx, model.FlowFilter{RefNo: res.RefNo})
	mustNoErr(t, "list flows by ref", err)
	if len(flows) != 2 || flows[0].RefNo != flows[1].RefNo {
		t.Fatalf("expected 2 flows sharing ref, got %+v", flows)
	}
}
func TestInsufficientStockRollback(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	_, supID, locID, prodID := seed(t, svc)
	b := inbound(t, svc, prodID, locID, supID, "B1", "2026-08-01", "2026-08-25", 10)
	_, err := svc.Outbound(ctx, model.OutboundInput{ProductID: prodID, Quantity: 15, Operator: "bob"})
	mustErrCode(t, "insufficient", err, model.CodeInsufficientStock)
	got, _ := svc.GetBatch(ctx, b.ID)
	if got.Quantity != 10 {
		t.Fatalf("batch should remain 10 after rollback, got %d", got.Quantity)
	}
	flows, total, err := svc.ListFlows(ctx, model.FlowFilter{ProductID: &prodID, FlowType: model.FlowOutbound})
	mustNoErr(t, "list outbound flows", err)
	if total != 0 {
		t.Fatalf("expected 0 outbound flows after rollback, got %d (%+v)", total, flows)
	}
}
func TestExpiredBatchExcludedFromOutbound(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	_, supID, locID, prodID := seed(t, svc)
	b1 := inbound(t, svc, prodID, locID, supID, "EXP", "2026-07-01", "2026-08-10", 10)
	b2 := inbound(t, svc, prodID, locID, supID, "FRESH", "2026-08-01", "2026-08-25", 5)
	_, err := svc.Outbound(ctx, model.OutboundInput{ProductID: prodID, Quantity: 8, Operator: "bob"})
	mustErrCode(t, "expired excluded", err, model.CodeInsufficientStock)
	if got, _ := svc.GetBatch(ctx, b1.ID); got.Quantity != 10 {
		t.Fatalf("expired batch should be untouched (10), got %d", got.Quantity)
	}
	if got, _ := svc.GetBatch(ctx, b2.ID); got.Quantity != 5 {
		t.Fatalf("fresh batch should be rolled back to 5, got %d", got.Quantity)
	}
	res, err := svc.Outbound(ctx, model.OutboundInput{ProductID: prodID, Quantity: 5, Operator: "bob"})
	mustNoErr(t, "outbound 5 from fresh", err)
	if len(res.Items) != 1 || res.Items[0].BatchID != b2.ID {
		t.Fatalf("should consume only b2, got %+v", res.Items)
	}
	if got, _ := svc.GetBatch(ctx, b1.ID); got.Quantity != 10 {
		t.Fatalf("expired b1 still untouched, got %d", got.Quantity)
	}
}
func TestSpoilageOnExpiredBatch(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	_, supID, locID, prodID := seed(t, svc)
	b := inbound(t, svc, prodID, locID, supID, "EXP", "2026-07-01", "2026-08-10", 10) // expired
	f, err := svc.Spoilage(ctx, model.SpoilageInput{BatchID: b.ID, Quantity: 3, Reason: "变质", Operator: "carol"})
	mustNoErr(t, "spoilage on expired", err)
	if f.FlowType != model.FlowSpoilage || f.Quantity != 3 || f.BalanceAfter != 7 {
		t.Fatalf("spoilage flow wrong: %+v", f)
	}
	got, _ := svc.GetBatch(ctx, b.ID)
	if got.Quantity != 7 {
		t.Fatalf("batch should be 7 after spoilage, got %d", got.Quantity)
	}
}
func TestAdjustNotBelowZero(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	_, supID, locID, prodID := seed(t, svc)
	b := inbound(t, svc, prodID, locID, supID, "B1", "2026-08-01", "2026-08-25", 5)
	_, err := svc.Adjust(ctx, model.AdjustInput{BatchID: b.ID, Delta: -10, Reason: "盘点", Operator: "dave"})
	mustErrCode(t, "adjust below zero", err, model.CodeConflict)
	if got, _ := svc.GetBatch(ctx, b.ID); got.Quantity != 5 {
		t.Fatalf("batch should remain 5, got %d", got.Quantity)
	}
	f, err := svc.Adjust(ctx, model.AdjustInput{BatchID: b.ID, Delta: -5, Reason: "盘亏5", Operator: "dave"})
	mustNoErr(t, "adjust -5", err)
	if f.FlowType != model.FlowAdjustOut || f.BalanceAfter != 0 {
		t.Fatalf("adjust_out flow wrong: %+v", f)
	}
	f, err = svc.Adjust(ctx, model.AdjustInput{BatchID: b.ID, Delta: 3, Reason: "盘盈3", Operator: "dave"})
	mustNoErr(t, "adjust +3", err)
	if f.FlowType != model.FlowAdjustIn || f.BalanceAfter != 3 {
		t.Fatalf("adjust_in flow wrong: %+v", f)
	}
}
func TestSoftDeleteProductGuard(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	_, supID, locID, prodID := seed(t, svc)
	inbound(t, svc, prodID, locID, supID, "B1", "2026-08-01", "2026-08-25", 4)
	err := svc.DeleteProduct(ctx, prodID, "tester")
	mustErrCode(t, "delete with stock", err, model.CodeNotEmpty)
	_, err = svc.Outbound(ctx, model.OutboundInput{ProductID: prodID, Quantity: 4, Operator: "bob"})
	mustNoErr(t, "clear stock", err)
	mustNoErr(t, "delete product", svc.DeleteProduct(ctx, prodID, "tester"))
	if _, err := svc.GetProduct(ctx, prodID); err == nil {
		t.Fatal("product should be soft-deleted")
	}
	flows, total, err := svc.ListFlows(ctx, model.FlowFilter{ProductID: &prodID})
	mustNoErr(t, "list flows", err)
	if total == 0 {
		t.Fatalf("flows must be preserved after product delete, got %d", total)
	}
	_ = flows
}
func TestReports(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	_, supID, locID, prodID := seed(t, svc)
	inbound(t, svc, prodID, locID, supID, "SOON", "2026-08-01", "2026-08-20", 6)
	inbound(t, svc, prodID, locID, supID, "EXP", "2026-07-01", "2026-08-10", 7)
	inbound(t, svc, prodID, locID, supID, "NORM", "2026-08-01", "2026-12-31", 8)
	exp, err := svc.ExpiringSoon(ctx, 7)
	mustNoErr(t, "expiring", err)
	if len(exp) != 1 || exp[0].BatchNo != "SOON" {
		t.Fatalf("expected only SOON expiring, got %+v", exp)
	}
	expired, err := svc.ExpiredNonZero(ctx)
	mustNoErr(t, "expired", err)
	if len(expired) != 1 || expired[0].BatchNo != "EXP" {
		t.Fatalf("expected only EXP expired, got %+v", expired)
	}
	cs, err := svc.CategorySummary(ctx)
	mustNoErr(t, "category summary", err)
	if len(cs) != 1 || cs[0].TotalQuantity != 21 || cs[0].ProductCount != 1 {
		t.Fatalf("category summary wrong: %+v", cs)
	}
	rank, err := svc.SupplierRanking(ctx, "", "", 10)
	mustNoErr(t, "supplier ranking", err)
	if len(rank) != 1 || rank[0].InboundQuantity != 21 || rank[0].InboundCount != 3 {
		t.Fatalf("supplier ranking wrong: %+v", rank)
	}
}
func TestBatchListFilterAndStatus(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	_, supID, locID, prodID := seed(t, svc)
	inbound(t, svc, prodID, locID, supID, "EXP", "2026-07-01", "2026-08-10", 5)  // expired
	inbound(t, svc, prodID, locID, supID, "SOON", "2026-08-01", "2026-08-20", 5) // expiring
	bSoon := inbound(t, svc, prodID, locID, supID, "ZERO", "2026-08-01", "2026-08-20", 3)
	_, _ = svc.Spoilage(ctx, model.SpoilageInput{BatchID: bSoon.ID, Quantity: 3, Reason: "x", Operator: "o"})
	items, total, err := svc.ListBatches(ctx, model.BatchFilter{Status: model.StatusExpired})
	mustNoErr(t, "list expired status", err)
	if total != 1 || items[0].BatchNo != "EXP" {
		t.Fatalf("status=expired should return EXP, got total=%d %+v", total, items)
	}
	items, total, err = svc.ListBatches(ctx, model.BatchFilter{Status: model.StatusDepleted})
	mustNoErr(t, "list depleted status", err)
	if total != 1 || items[0].BatchNo != "ZERO" {
		t.Fatalf("status=depleted should return ZERO, got total=%d %+v", total, items)
	}
	items, _, err = svc.ListBatches(ctx, model.BatchFilter{SortBy: "expiry_date", SortDir: "asc"})
	mustNoErr(t, "list sorted", err)
	if len(items) < 2 || items[0].ExpiryDate > items[1].ExpiryDate {
		t.Fatalf("expiry asc sort wrong: %+v", items)
	}
}
func TestAuditLogOnUpdate(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	_, _, _, prodID := seed(t, svc)
	_, err := svc.UpdateProduct(ctx, prodID, model.UpdateProductInput{Name: ptr("鲜牛奶"), Spec: ptr("500ml")}, "auditor")
	mustNoErr(t, "update product", err)
	logs, err := svc.ListAudit(ctx, "product", prodID)
	mustNoErr(t, "list audit", err)
	if len(logs) != 2 {
		t.Fatalf("expected 2 audit rows (name,spec), got %d %+v", len(logs), logs)
	}
}
func TestSupplierReturnLifecycle(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	_, supID, locID, prodID := seed(t, svc)
	batch := inbound(t, svc, prodID, locID, supID, "RET-1", "2026-08-01", "2026-09-01", 10)
	r, err := svc.CreateSupplierReturn(ctx, model.CreateSupplierReturnInput{
		ExternalReturnNo: "EXT-RET-001", SupplierID: supID, BatchID: batch.ID, Quantity: 3,
		Reason: "采购数量错误", Operator: "buyer01",
	}, "")
	mustNoErr(t, "create supplier return", err)
	if r.Status != model.SupplierReturnPending || r.BatchNo != batch.BatchNo {
		t.Fatalf("created return mismatch: %+v", r)
	}
	r, err = svc.UpdateSupplierReturn(ctx, r.ID, model.UpdateSupplierReturnInput{Quantity: intPtr(4), Reason: ptr("质量问题")}, "manager01")
	mustNoErr(t, "update supplier return", err)
	if r.Quantity != 4 || r.Reason != "质量问题" {
		t.Fatalf("updated return mismatch: %+v", r)
	}
	r, err = svc.ConfirmSupplierReturn(ctx, r.ID, "manager01")
	mustNoErr(t, "confirm supplier return", err)
	if r.Status != model.SupplierReturnConfirmed || r.ConfirmedAt == nil {
		t.Fatalf("confirmed return mismatch: %+v", r)
	}
	if got, _ := svc.GetBatch(ctx, batch.ID); got.Quantity != 6 {
		t.Fatalf("batch quantity after return=%d, want 6", got.Quantity)
	}
	flows, total, err := svc.ListFlows(ctx, model.FlowFilter{RefNo: r.ReturnNo})
	mustNoErr(t, "list return flow", err)
	if total != 1 || flows[0].FlowType != model.FlowSupplierReturn || flows[0].Quantity != 4 || flows[0].BalanceAfter != 6 {
		t.Fatalf("return flow mismatch: %+v", flows)
	}
	rank, err := svc.SupplierReturnRanking(ctx, "2026-08-01", "2026-09-01", 10)
	mustNoErr(t, "supplier return ranking", err)
	if len(rank) != 1 || rank[0].SupplierID != supID || rank[0].ReturnQuantity != 4 || rank[0].ReturnCount != 1 {
		t.Fatalf("return ranking mismatch: %+v", rank)
	}
	_, err = svc.UpdateSupplierReturn(ctx, r.ID, model.UpdateSupplierReturnInput{Quantity: intPtr(2)}, "manager01")
	mustErrCode(t, "update confirmed return", err, model.CodeReturnLocked)
	_, err = svc.CancelSupplierReturn(ctx, r.ID, "manager01")
	mustErrCode(t, "cancel confirmed return", err, model.CodeReturnLocked)
	audits, err := svc.ListAudit(ctx, "supplier_return", r.ID)
	mustNoErr(t, "return audits", err)
	if len(audits) < 3 || audits[0].Action != string(model.AuditCreate) || audits[len(audits)-1].Action != string(model.AuditConfirm) {
		t.Fatalf("return audit mismatch: %+v", audits)
	}
}
func TestSupplierReturnValidationAndCancellation(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	_, supID, locID, prodID := seed(t, svc)
	batch := inbound(t, svc, prodID, locID, supID, "RET-EXP", "2026-07-01", "2026-08-10", 5)
	other, err := svc.CreateSupplier(ctx, model.CreateSupplierInput{Name: "供货商B"}, "tester")
	mustNoErr(t, "create other supplier", err)
	base := model.CreateSupplierReturnInput{ExternalReturnNo: "EXT-RET-EXP", SupplierID: supID, BatchID: batch.ID, Quantity: 2, Reason: "过期退回", Operator: "buyer01"}
	_, err = svc.CreateSupplierReturn(ctx, base, "")
	mustErrCode(t, "expired return missing note", err, model.CodeInvalid)
	base.SupplierID = other.ID
	base.ExpiredNote = "供应商同意接收"
	_, err = svc.CreateSupplierReturn(ctx, base, "")
	mustErrCode(t, "supplier mismatch", err, model.CodeConflict)
	base.SupplierID = supID
	base.Quantity = 6
	_, err = svc.CreateSupplierReturn(ctx, base, "")
	mustErrCode(t, "return over stock", err, model.CodeInsufficientStock)
	base.Quantity = 2
	r, err := svc.CreateSupplierReturn(ctx, base, "")
	mustNoErr(t, "create expired return", err)
	_, err = svc.CreateSupplierReturn(ctx, base, "")
	mustErrCode(t, "duplicate external return no", err, model.CodeConflict)
	r, err = svc.CancelSupplierReturn(ctx, r.ID, "manager01")
	mustNoErr(t, "cancel supplier return", err)
	if r.Status != model.SupplierReturnCancelled || r.CancelledAt == nil {
		t.Fatalf("cancelled return mismatch: %+v", r)
	}
	items, total, err := svc.ListSupplierReturns(ctx, model.SupplierReturnFilter{SupplierID: &supID, Status: model.SupplierReturnCancelled})
	mustNoErr(t, "list cancelled returns", err)
	if total != 1 || len(items) != 1 || items[0].ID != r.ID {
		t.Fatalf("supplier return filter mismatch: total=%d items=%+v", total, items)
	}
}
func TestSupplierReturnConfirmInsufficientRollback(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	_, supID, locID, prodID := seed(t, svc)
	batch := inbound(t, svc, prodID, locID, supID, "RET-ROLLBACK", "2026-08-01", "2026-09-01", 8)
	r, err := svc.CreateSupplierReturn(ctx, model.CreateSupplierReturnInput{
		ExternalReturnNo: "EXT-RET-ROLLBACK", SupplierID: supID, BatchID: batch.ID, Quantity: 8, Reason: "采购错误", Operator: "buyer01",
	}, "")
	mustNoErr(t, "create rollback return", err)
	_, err = svc.Adjust(ctx, model.AdjustInput{BatchID: batch.ID, Delta: -3, Reason: "其他出库修正", Operator: "warehouse01"})
	mustNoErr(t, "reduce current stock", err)
	_, err = svc.ConfirmSupplierReturn(ctx, r.ID, "manager01")
	mustErrCode(t, "confirm insufficient return", err, model.CodeInsufficientStock)
	if got, _ := svc.GetBatch(ctx, batch.ID); got.Quantity != 5 {
		t.Fatalf("failed confirm changed stock: %d", got.Quantity)
	}
	got, err := svc.GetSupplierReturn(ctx, r.ID)
	mustNoErr(t, "get failed return", err)
	if got.Status != model.SupplierReturnPending {
		t.Fatalf("failed confirm changed status: %s", got.Status)
	}
	_, total, err := svc.ListFlows(ctx, model.FlowFilter{RefNo: r.ReturnNo})
	mustNoErr(t, "list rolled back flows", err)
	if total != 0 {
		t.Fatalf("failed confirm left %d return flows", total)
	}
}
func TestHealthAndMigration(t *testing.T) {
	svc, st := newTestService(t)
	if err := svc.PingDB(context.Background()); err != nil {
		t.Fatalf("ping should succeed on migrated sqlite: %v", err)
	}
	if st.Driver() != "sqlite" {
		t.Fatalf("expected sqlite driver, got %s", st.Driver())
	}
}
func ptr(s string) *string { return &s }
func intPtr(v int) *int    { return &v }

// seedSupplierReturn inserts a supplier return row directly through the store
// with an explicit return number, created_at and (optionally) confirmed_at.
// It is used to plant preexisting identifiers and timestamps without going
// through the service counter, so tests can model restart/gap scenarios.
func seedSupplierReturn(t *testing.T, st *store.Store, ctx context.Context, returnNo, extNo string, supID, batchID int64, created, confirmedAt string) *model.SupplierReturn {
	t.Helper()
	r := &model.SupplierReturn{
		ReturnNo:         returnNo,
		ExternalReturnNo: extNo,
		SupplierID:       supID,
		BatchID:          batchID,
		Quantity:         1,
		Reason:           "seed",
		Operator:         "seed",
		Status:           model.SupplierReturnPending,
		CreatedAt:        created,
		UpdatedAt:        created,
	}
	mustNoErr(t, "seed "+returnNo, st.CreateSupplierReturn(ctx, r))
	if confirmedAt != "" {
		mustNoErr(t, "confirm "+returnNo, st.UpdateSupplierReturnStatus(ctx, r.ID, model.SupplierReturnConfirmed, confirmedAt))
	}
	return r
}

// TestSupplierReturnNoSurvivesRestart proves the internal return number does
// not reset to 1 after a same-day process restart. Preexisting numbers carry
// gaps (2,4,5,6 missing) so the next number must be derived from the max
// persisted suffix (7), not from a count or a contiguous assumption.
func TestSupplierReturnNoSurvivesRestart(t *testing.T) {
	svc, st := newTestService(t)
	ctx := context.Background()
	_, supID, locID, prodID := seed(t, svc)
	batch := inbound(t, svc, prodID, locID, supID, "SEED", "2026-08-01", "2026-09-01", 100)

	// Preexisting return numbers for today with non-contiguous suffixes; max is 7.
	for i, rn := range []string{"SRET-2026-08-16-1", "SRET-2026-08-16-3", "SRET-2026-08-16-7"} {
		seedSupplierReturn(t, st, ctx, rn, fmt.Sprintf("EXT-SEED-%d", i+1), supID, batch.ID, "2026-08-16 08:00:00", "")
	}

	// Simulate a same-day restart: a brand-new Service whose in-process counter
	// is zero, sharing the same persisted store.
	restarted := svc.WithClock(fixedNow)
	r, err := restarted.CreateSupplierReturn(ctx, model.CreateSupplierReturnInput{
		ExternalReturnNo: "EXT-NEW-1", SupplierID: supID, BatchID: batch.ID,
		Quantity: 2, Reason: "新增退货", Operator: "buyer01",
	}, "")
	mustNoErr(t, "create return after restart", err)
	want := "SRET-2026-08-16-8"
	if r.ReturnNo != want {
		t.Fatalf("return no after restart=%s, want %s (must continue past max seeded suffix 7)", r.ReturnNo, want)
	}
	// The newly issued number must not duplicate any preexisting one.
	for _, existing := range []string{"SRET-2026-08-16-1", "SRET-2026-08-16-3", "SRET-2026-08-16-7"} {
		if r.ReturnNo == existing {
			t.Fatalf("return no %s collides with a preexisting number", r.ReturnNo)
		}
	}
}

// TestSupplierReturnListDateToUpperBound proves a date-only date_to includes
// returns created during the final calendar day (not only midnight) while
// excluding records from the next day.
func TestSupplierReturnListDateToUpperBound(t *testing.T) {
	svc, st := newTestService(t)
	ctx := context.Background()
	_, supID, locID, prodID := seed(t, svc)
	batch := inbound(t, svc, prodID, locID, supID, "DT", "2026-08-01", "2026-09-01", 100)

	seedSupplierReturn(t, st, ctx, "SRET-D1", "EXT-D1", supID, batch.ID, "2026-08-30 10:00:00", "")
	seedSupplierReturn(t, st, ctx, "SRET-D2", "EXT-D2", supID, batch.ID, "2026-08-31 14:30:00", "") // final day, daytime
	seedSupplierReturn(t, st, ctx, "SRET-D3", "EXT-D3", supID, batch.ID, "2026-09-01 09:00:00", "") // next day

	items, total, err := svc.ListSupplierReturns(ctx, model.SupplierReturnFilter{DateTo: "2026-08-31"})
	mustNoErr(t, "list returns with date_to", err)
	if total != 2 || len(items) != 2 {
		t.Fatalf("date_to=2026-08-31 should include Aug30 + Aug31 daytime, got total=%d items=%+v", total, items)
	}
	nos := make(map[string]bool, len(items))
	for _, it := range items {
		nos[it.ReturnNo] = true
	}
	if !nos["SRET-D2"] {
		t.Fatalf("Aug 31 daytime return must be included by date_to=2026-08-31, got %v", nos)
	}
	if nos["SRET-D3"] {
		t.Fatalf("Sep 01 return must be excluded by date_to=2026-08-31, got %v", nos)
	}
}

// TestSupplierReturnRankingDateToUpperBound proves the ranking's date-only `to`
// bound counts returns confirmed during the final calendar day while excluding
// those confirmed on the next day.
func TestSupplierReturnRankingDateToUpperBound(t *testing.T) {
	svc, st := newTestService(t)
	ctx := context.Background()
	_, supID, locID, prodID := seed(t, svc)
	batch := inbound(t, svc, prodID, locID, supID, "RK", "2026-08-01", "2026-09-01", 100)

	seedSupplierReturn(t, st, ctx, "SRET-R1", "EXT-R1", supID, batch.ID, "2026-08-30 10:00:00", "2026-08-30 10:00:00")
	seedSupplierReturn(t, st, ctx, "SRET-R2", "EXT-R2", supID, batch.ID, "2026-08-31 14:30:00", "2026-08-31 14:30:00") // final day, daytime
	seedSupplierReturn(t, st, ctx, "SRET-R3", "EXT-R3", supID, batch.ID, "2026-09-01 09:00:00", "2026-09-01 09:00:00") // next day

	rank, err := svc.SupplierReturnRanking(ctx, "", "2026-08-31", 10)
	mustNoErr(t, "ranking with to=2026-08-31", err)
	if len(rank) != 1 || rank[0].SupplierID != supID {
		t.Fatalf("expected the seeded supplier in ranking, got %+v", rank)
	}
	if rank[0].ReturnQuantity != 2 || rank[0].ReturnCount != 2 {
		t.Fatalf("to=2026-08-31 should count Aug30 + Aug31 daytime (qty 2, count 2), got %+v", rank[0])
	}

	// Sanity: without the upper bound all three confirmed returns are counted.
	rank, err = svc.SupplierReturnRanking(ctx, "", "", 10)
	mustNoErr(t, "ranking without bound", err)
	if rank[0].ReturnQuantity != 3 || rank[0].ReturnCount != 3 {
		t.Fatalf("no bound should count all 3 confirmed returns, got %+v", rank[0])
	}
}
