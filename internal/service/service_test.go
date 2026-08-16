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

func TestTransferConfirmCreatesTargetAndPairedFlows(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	_, supID, fromID, prodID := seed(t, svc)
	to, err := svc.CreateLocation(ctx, model.CreateLocationInput{Code: "B-01", Name: "B区1架"}, "tester")
	mustNoErr(t, "create target", err)
	source := inbound(t, svc, prodID, fromID, supID, "MOVE", "2026-08-01", "2026-09-01", 10)
	tr, err := svc.CreateTransfer(ctx, model.CreateTransferInput{BatchID: source.ID, ToLocationID: to.ID, Quantity: 4, Reason: "库位整理", Operator: "alice"})
	mustNoErr(t, "create transfer", err)
	confirmed, err := svc.ConfirmTransfer(ctx, tr.ID, "manager")
	mustNoErr(t, "confirm transfer", err)
	if confirmed.Status != model.TransferConfirmed {
		t.Fatalf("status=%s", confirmed.Status)
	}
	if got, _ := svc.GetBatch(ctx, source.ID); got.Quantity != 6 {
		t.Fatalf("source quantity=%d", got.Quantity)
	}
	target, err := svc.store.FindActiveBatch(ctx, prodID, "MOVE", to.ID)
	mustNoErr(t, "find target", err)
	if target.Quantity != 4 || target.SupplierID == nil || *target.SupplierID != supID {
		t.Fatalf("target mismatch: %+v", target)
	}
	flows, total, err := svc.ListFlows(ctx, model.FlowFilter{RefNo: tr.TransferNo})
	mustNoErr(t, "list transfer flows", err)
	if total != 2 || len(flows) != 2 || flows[0].FlowType != model.FlowTransferIn || flows[1].FlowType != model.FlowTransferOut {
		t.Fatalf("paired flows mismatch: %+v", flows)
	}
	audits, err := svc.ListAudit(ctx, "transfer", tr.ID)
	mustNoErr(t, "list transfer audits", err)
	if len(audits) != 2 || audits[0].Action != string(model.AuditCreate) || audits[1].Action != string(model.AuditConfirm) {
		t.Fatalf("audit mismatch: %+v", audits)
	}
}

func TestTransferNumberContinuesAfterServiceRestart(t *testing.T) {
	svc, st := newTestService(t)
	ctx := context.Background()
	_, supID, fromID, prodID := seed(t, svc)
	to, err := svc.CreateLocation(ctx, model.CreateLocationInput{Code: "B-RESTART", Name: "重启测试仓位"}, "tester")
	mustNoErr(t, "create target", err)
	source := inbound(t, svc, prodID, fromID, supID, "RESTART", "2026-08-01", "2026-09-01", 10)
	first, err := svc.CreateTransfer(ctx, model.CreateTransferInput{BatchID: source.ID, ToLocationID: to.ID, Quantity: 1, Reason: "第一次", Operator: "alice"})
	mustNoErr(t, "create first transfer", err)

	restarted := New(st).WithClock(fixedNow)
	second, err := restarted.CreateTransfer(ctx, model.CreateTransferInput{BatchID: source.ID, ToLocationID: to.ID, Quantity: 1, Reason: "重启后", Operator: "alice"})
	mustNoErr(t, "create transfer after restart", err)
	var firstSequence, secondSequence int64
	_, firstScanErr := fmt.Sscanf(first.TransferNo, "TR-2026-08-16-%d", &firstSequence)
	_, secondScanErr := fmt.Sscanf(second.TransferNo, "TR-2026-08-16-%d", &secondSequence)
	if firstScanErr != nil || secondScanErr != nil || secondSequence != firstSequence+1 {
		t.Fatalf("unexpected transfer numbers: first=%s second=%s", first.TransferNo, second.TransferNo)
	}
}

func TestTransferConfirmMergesTargetBatch(t *testing.T) {
	svc, st := newTestService(t)
	ctx := context.Background()
	_, supID, fromID, prodID := seed(t, svc)
	to, err := svc.CreateLocation(ctx, model.CreateLocationInput{Code: "B-02", Name: "B区2架"}, "tester")
	mustNoErr(t, "create target", err)
	source := inbound(t, svc, prodID, fromID, supID, "MERGE", "2026-08-01", "2026-09-01", 8)
	now := svc.nowDT()
	target := &model.Batch{ProductID: prodID, BatchNo: "MERGE", LocationID: to.ID, SupplierID: &supID, Quantity: 3, ProductionDate: "2026-08-01", ExpiryDate: "2026-09-01", CreatedAt: now, UpdatedAt: now}
	mustNoErr(t, "seed target batch", st.CreateBatch(ctx, target))
	tr, err := svc.CreateTransfer(ctx, model.CreateTransferInput{BatchID: source.ID, ToLocationID: to.ID, Quantity: 5, Reason: "合并", Operator: "alice"})
	mustNoErr(t, "create transfer", err)
	_, err = svc.ConfirmTransfer(ctx, tr.ID, "manager")
	mustNoErr(t, "confirm transfer", err)
	merged, err := st.FindActiveBatch(ctx, prodID, "MERGE", to.ID)
	mustNoErr(t, "find merged", err)
	if merged.ID != target.ID || merged.Quantity != 8 {
		t.Fatalf("target not merged: %+v", merged)
	}
}

func TestTransferValidationAndRollback(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	_, supID, fromID, prodID := seed(t, svc)
	disabled := false
	toDisabled, err := svc.CreateLocation(ctx, model.CreateLocationInput{Code: "OFF", Name: "停用位", Enabled: &disabled}, "tester")
	mustNoErr(t, "create disabled", err)
	quarantine := true
	toQuarantine, err := svc.CreateLocation(ctx, model.CreateLocationInput{Code: "ISO", Name: "隔离位", Quarantine: &quarantine}, "tester")
	mustNoErr(t, "create quarantine", err)
	normal, err := svc.CreateLocation(ctx, model.CreateLocationInput{Code: "NORM", Name: "普通位"}, "tester")
	mustNoErr(t, "create normal", err)
	fresh := inbound(t, svc, prodID, fromID, supID, "FRESH-T", "2026-08-01", "2026-09-01", 5)
	_, err = svc.CreateTransfer(ctx, model.CreateTransferInput{BatchID: fresh.ID, ToLocationID: fromID, Quantity: 1, Reason: "x", Operator: "a"})
	mustErrCode(t, "same location", err, model.CodeInvalid)
	_, err = svc.CreateTransfer(ctx, model.CreateTransferInput{BatchID: fresh.ID, ToLocationID: toDisabled.ID, Quantity: 1, Reason: "x", Operator: "a"})
	mustErrCode(t, "disabled location", err, model.CodeDisabledLocation)
	expired := inbound(t, svc, prodID, fromID, supID, "EXP-T", "2026-07-01", "2026-08-10", 5)
	_, err = svc.CreateTransfer(ctx, model.CreateTransferInput{BatchID: expired.ID, ToLocationID: normal.ID, Quantity: 1, Reason: "x", Operator: "a"})
	mustErrCode(t, "expired to normal", err, model.CodeExpiredBatch)
	tr, err := svc.CreateTransfer(ctx, model.CreateTransferInput{BatchID: expired.ID, ToLocationID: toQuarantine.ID, Quantity: 4, Reason: "隔离", Operator: "a"})
	mustNoErr(t, "expired to quarantine", err)
	_, err = svc.Spoilage(ctx, model.SpoilageInput{BatchID: expired.ID, Quantity: 3, Reason: "复检报损", Operator: "a"})
	mustNoErr(t, "reduce source before confirm", err)
	_, err = svc.ConfirmTransfer(ctx, tr.ID, "manager")
	mustErrCode(t, "confirm insufficient", err, model.CodeInsufficientStock)
	got, _ := svc.GetTransfer(ctx, tr.ID)
	if got.Status != model.TransferPending {
		t.Fatalf("failed confirmation changed status: %s", got.Status)
	}
	flows, total, err := svc.ListFlows(ctx, model.FlowFilter{RefNo: tr.TransferNo})
	mustNoErr(t, "list rolled back flows", err)
	if total != 0 || len(flows) != 0 {
		t.Fatalf("failed confirmation left flows: %+v", flows)
	}
}

func TestConfirmedTransferCannotCancel(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	_, supID, fromID, prodID := seed(t, svc)
	to, _ := svc.CreateLocation(ctx, model.CreateLocationInput{Code: "C-01", Name: "C区"}, "tester")
	b := inbound(t, svc, prodID, fromID, supID, "LOCKED", "2026-08-01", "2026-09-01", 3)
	tr, _ := svc.CreateTransfer(ctx, model.CreateTransferInput{BatchID: b.ID, ToLocationID: to.ID, Quantity: 1, Reason: "x", Operator: "a"})
	_, err := svc.ConfirmTransfer(ctx, tr.ID, "manager")
	mustNoErr(t, "confirm", err)
	_, err = svc.CancelTransfer(ctx, tr.ID, "manager")
	mustErrCode(t, "cancel confirmed", err, model.CodeTransferConfirmed)
	stats, err := svc.TransferStats(ctx)
	mustNoErr(t, "stats", err)
	if stats.Total != 1 || stats.Confirmed != 1 || stats.TotalQuantity != 1 {
		t.Fatalf("stats mismatch: %+v", stats)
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

func TestMigrationAddsLocationFlagsToExistingTable(t *testing.T) {
	db, err := sql.Open("sqlite", fmt.Sprintf("file:legacy-locations-%d?mode=memory&cache=shared", testDBSeq.Add(1)))
	mustNoErr(t, "open sqlite", err)
	t.Cleanup(func() { _ = db.Close() })
	_, err = db.Exec(`CREATE TABLE locations (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		code TEXT NOT NULL,
		name TEXT NOT NULL,
		description TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL,
		deleted_at TEXT
	)`)
	mustNoErr(t, "create legacy locations", err)
	_, err = db.Exec("INSERT INTO locations (code, name, created_at, updated_at) VALUES ('A', 'legacy', '2026-08-16', '2026-08-16')")
	mustNoErr(t, "insert legacy location", err)

	st := store.NewFromDB(db, "sqlite")
	mustNoErr(t, "migrate legacy schema", st.Migrate(context.Background()))
	location, err := st.GetLocation(context.Background(), 1)
	mustNoErr(t, "read migrated location", err)
	if !location.Enabled || location.Quarantine {
		t.Fatalf("unexpected migrated flags: enabled=%v quarantine=%v", location.Enabled, location.Quarantine)
	}
	mustNoErr(t, "repeat migration", st.Migrate(context.Background()))
}
func ptr(s string) *string { return &s }
