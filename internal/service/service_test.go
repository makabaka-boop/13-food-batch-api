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
func TestInventoryCountSnapshotAndSubmit(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	_, supID, locID, prodID := seed(t, svc)
	b := inbound(t, svc, prodID, locID, supID, "COUNT-1", "2026-08-01", "2026-09-01", 10)
	task, err := svc.CreateInventoryCount(ctx, model.CreateInventoryCountInput{LocationID: locID, Operator: "leader"})
	mustNoErr(t, "create count", err)
	if len(task.Items) != 1 || task.Items[0].BookQuantity != 10 {
		t.Fatalf("snapshot mismatch: %+v", task.Items)
	}
	inbound(t, svc, prodID, locID, supID, "COUNT-NEW", "2026-08-02", "2026-09-02", 4)
	task, err = svc.GetInventoryCount(ctx, task.ID)
	mustNoErr(t, "get snapshot", err)
	if len(task.Items) != 1 {
		t.Fatalf("new batch entered old task: %+v", task.Items)
	}
	_, err = svc.SubmitInventoryCount(ctx, task.ID, "leader")
	mustErrCode(t, "submit incomplete", err, model.CodeCountIncomplete)
	_, err = svc.Adjust(ctx, model.AdjustInput{BatchID: b.ID, Delta: -3, Reason: "期间出库修正", Operator: "ops"})
	mustNoErr(t, "change current stock", err)
	task, err = svc.RecordInventoryCount(ctx, task.ID, task.Items[0].ID, model.RecordInventoryCountInput{ActualQuantity: 8, Remark: "复核", Operator: "counter"})
	mustNoErr(t, "record actual", err)
	task, err = svc.SubmitInventoryCount(ctx, task.ID, "leader")
	mustNoErr(t, "submit count", err)
	if task.Status != model.CountSubmitted || task.Items[0].Difference == nil || *task.Items[0].Difference != -2 {
		t.Fatalf("submitted task mismatch: %+v", task)
	}
	if got, _ := svc.GetBatch(ctx, b.ID); got.Quantity != 8 {
		t.Fatalf("batch should reconcile to 8, got %d", got.Quantity)
	}
	flows, total, err := svc.ListFlows(ctx, model.FlowFilter{RefNo: task.TaskNo})
	mustNoErr(t, "list count flows", err)
	if total != 1 || flows[0].FlowType != model.FlowCountIn || flows[0].Quantity != 1 || flows[0].BalanceAfter != 8 {
		t.Fatalf("count flow mismatch: %+v", flows)
	}
	_, err = svc.RecordInventoryCount(ctx, task.ID, task.Items[0].ID, model.RecordInventoryCountInput{ActualQuantity: 9, Operator: "counter"})
	mustErrCode(t, "record submitted", err, model.CodeCountLocked)
	summary, err := svc.InventoryCountDifferenceSummary(ctx, &locID, "2026-08-16", "2026-08-17")
	mustNoErr(t, "count summary", err)
	if len(summary) != 1 || summary[0].LossQuantity != 2 || summary[0].NetDifference != -2 {
		t.Fatalf("summary mismatch: %+v", summary)
	}
}
func TestInventoryCountValidationAndVoid(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	_, supID, locID, prodID := seed(t, svc)
	inbound(t, svc, prodID, locID, supID, "COUNT-V", "2026-08-01", "2026-09-01", 2)
	task, err := svc.CreateInventoryCount(ctx, model.CreateInventoryCountInput{LocationID: locID, Operator: "leader"})
	mustNoErr(t, "create count", err)
	_, err = svc.RecordInventoryCount(ctx, task.ID, task.Items[0].ID, model.RecordInventoryCountInput{ActualQuantity: -1, Operator: "counter"})
	mustErrCode(t, "negative actual", err, model.CodeInvalid)
	voided, err := svc.VoidInventoryCount(ctx, task.ID, "leader")
	mustNoErr(t, "void count", err)
	if voided.Status != model.CountVoided {
		t.Fatalf("status=%s", voided.Status)
	}
	_, err = svc.SubmitInventoryCount(ctx, task.ID, "leader")
	mustErrCode(t, "submit voided", err, model.CodeCountLocked)
	audits, err := svc.ListAudit(ctx, "inventory_count", task.ID)
	mustNoErr(t, "count audits", err)
	if len(audits) != 2 || audits[1].Action != string(model.AuditVoid) {
		t.Fatalf("audit mismatch: %+v", audits)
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

// seedCountTaskRow inserts a preexisting inventory_count_tasks row with a
// caller-chosen task_no, simulating data produced by a prior process run.
func seedCountTaskRow(t *testing.T, st *store.Store, taskNo string, locID int64, status model.CountStatus) {
	t.Helper()
	task := &model.InventoryCountTask{TaskNo: taskNo, LocationID: locID, SnapshotAt: "2026-08-16 09:00:00",
		Operator: "prev", Status: status, CreatedAt: "2026-08-16 09:00:00", UpdatedAt: "2026-08-16 09:00:00"}
	mustNoErr(t, "seed count task "+taskNo, st.CreateCountTask(context.Background(), task))
}

// seedFlowRow inserts a preexisting flows row with a caller-chosen ref_no,
// simulating flow numbers that share the global sequence counter with count
// task numbers from a prior process run.
func seedFlowRow(t *testing.T, st *store.Store, refNo string, batchID, prodID int64, ft model.FlowType) {
	t.Helper()
	f := &model.Flow{BatchID: batchID, ProductID: prodID, FlowType: ft, Quantity: 1, BalanceAfter: 1,
		Reason: "prior run", Operator: "prev", RefNo: refNo, CreatedAt: "2026-08-16 09:00:00"}
	mustNoErr(t, "seed flow "+refNo, st.CreateFlow(context.Background(), f))
}

// TestCreateInventoryCountSurvivesRestart reproduces the restart collision:
// the task number is generated from an in-process counter that resets to zero
// on restart, so a freshly started service collides with task numbers already
// persisted by the previous run and fails with an internal error. The fix must
// derive the next suffix from the database, tolerating gaps and suffixes shared
// with other entity types (flow ref numbers).
func TestCreateInventoryCountSurvivesRestart(t *testing.T) {
	svc, st := newTestService(t)
	ctx := context.Background()
	_, supID, locID, prodID := seed(t, svc)
	b := inbound(t, svc, prodID, locID, supID, "PREEXIST", "2026-08-01", "2026-09-01", 7)

	// Preexisting identifiers from a prior run: count task suffixes 1 and 3
	// (gap at 2), plus flow ref suffixes 2 and 5 sharing the global counter.
	seedCountTaskRow(t, st, "COUNT-2026-08-16-1", locID, model.CountSubmitted)
	seedCountTaskRow(t, st, "COUNT-2026-08-16-3", locID, model.CountSubmitted)
	seedFlowRow(t, st, "IN-2026-08-16-2", b.ID, prodID, model.FlowInbound)
	seedFlowRow(t, st, "OUT-2026-08-16-5", b.ID, prodID, model.FlowOutbound)

	// Simulate a process restart: a fresh Service whose in-process sequence
	// counter is reset to zero, pointing at the same persisted data.
	restarted := New(st).WithClock(fixedNow)
	task, err := restarted.CreateInventoryCount(ctx, model.CreateInventoryCountInput{LocationID: locID, Operator: "leader"})
	mustNoErr(t, "create count after restart", err)
	// Next suffix must be max(existing count suffixes)+1 = 4, not 1 (collision).
	if task.TaskNo != "COUNT-2026-08-16-4" {
		t.Fatalf("expected COUNT-2026-08-16-4 (max+1, skipping gap 2 and ignoring shared flow suffixes), got %s", task.TaskNo)
	}
	detail, err := restarted.GetInventoryCount(ctx, task.ID)
	mustNoErr(t, "fetch new task", err)
	if detail.Status != model.CountPending || len(detail.Items) != 1 || detail.Items[0].BookQuantity != 7 {
		t.Fatalf("new task not persisted correctly: %+v", detail)
	}
}
