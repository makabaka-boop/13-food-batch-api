package service

import (
	"context"
	"database/sql"
	"fmt"
	"foodbatch/internal/model"
	"foodbatch/internal/store"
	"strings"
	"sync/atomic"
	"time"
)

type Service struct {
	store  *store.Store
	now    func() time.Time
	refSeq atomic.Int64
}

// transferNoAttempts bounds the retry loop that resolves transfer_no UNIQUE
// collisions, which can only happen when concurrent requests compute the same
// next sequence for the same day.
const transferNoAttempts = 8

func New(s *store.Store) *Service { return &Service{store: s, now: time.Now} }
func (s *Service) WithClock(now func() time.Time) *Service {
	return &Service{store: s.store, now: now}
}
func (s *Service) todayStr() string   { return s.now().Format("2006-01-02") }
func (s *Service) todayPlus7() string { return s.now().Add(7 * 24 * time.Hour).Format("2006-01-02") }
func (s *Service) nowDT() string      { return s.now().Format("2006-01-02 15:04:05") }
func (s *Service) newRefNo(prefix string) string {
	return fmt.Sprintf("%s-%s-%d", prefix, s.todayStr(), s.refSeq.Add(1))
}
func (s *Service) CreateCategory(ctx context.Context, in model.CreateCategoryInput, _ string) (*model.Category, error) {
	if in.Name = model.Normalize(in.Name); in.Name == "" {
		return nil, model.ErrInvalid("类别名称不能为空", nil)
	}
	c := &model.Category{Name: in.Name, Description: model.Normalize(in.Description), CreatedAt: s.nowDT(), UpdatedAt: s.nowDT()}
	if err := s.store.CreateCategory(ctx, c); err != nil {
		return nil, err
	}
	return c, nil
}
func (s *Service) GetCategory(ctx context.Context, id int64) (*model.Category, error) {
	return s.store.GetCategory(ctx, id)
}
func (s *Service) ListCategories(ctx context.Context, pq model.PageQuery, keyword string) ([]*model.Category, int64, error) {
	return s.store.ListCategories(ctx, pq, keyword)
}
func (s *Service) UpdateCategory(ctx context.Context, id int64, in model.UpdateCategoryInput, operator string) (*model.Category, error) {
	var updated *model.Category
	err := s.store.InTx(ctx, func(tx *store.Store) error {
		old, err := tx.GetCategory(ctx, id)
		if err != nil {
			return err
		}
		nc := *old
		if in.Name != nil {
			nc.Name = model.Normalize(*in.Name)
		}
		if nc.Name == "" {
			return model.ErrInvalid("类别名称不能为空", nil)
		}
		if in.Description != nil {
			nc.Description = model.Normalize(*in.Description)
		}
		nc.UpdatedAt = s.nowDT()
		if err := tx.UpdateCategory(ctx, &nc); err != nil {
			return err
		}
		updated = &nc
		return s.auditOn(tx, ctx, "category", id, operator, []fieldDiff{{"name", old.Name, nc.Name}, {"description", old.Description, nc.Description}})
	})
	return updated, err
}
func (s *Service) DeleteCategory(ctx context.Context, id int64, _ string) error {
	if _, err := s.store.GetCategory(ctx, id); err != nil {
		return err
	}
	return s.store.SoftDeleteCategory(ctx, id, s.nowDT())
}
func (s *Service) CreateSupplier(ctx context.Context, in model.CreateSupplierInput, _ string) (*model.Supplier, error) {
	if in.Name = model.Normalize(in.Name); in.Name == "" {
		return nil, model.ErrInvalid("供应商名称不能为空", nil)
	}
	su := &model.Supplier{Name: in.Name, Contact: in.Contact, Phone: in.Phone, Address: in.Address, CreatedAt: s.nowDT(), UpdatedAt: s.nowDT()}
	if err := s.store.CreateSupplier(ctx, su); err != nil {
		return nil, err
	}
	return su, nil
}
func (s *Service) GetSupplier(ctx context.Context, id int64) (*model.Supplier, error) {
	return s.store.GetSupplier(ctx, id)
}
func (s *Service) ListSuppliers(ctx context.Context, pq model.PageQuery, keyword string) ([]*model.Supplier, int64, error) {
	return s.store.ListSuppliers(ctx, pq, keyword)
}
func (s *Service) UpdateSupplier(ctx context.Context, id int64, in model.UpdateSupplierInput, operator string) (*model.Supplier, error) {
	var updated *model.Supplier
	err := s.store.InTx(ctx, func(tx *store.Store) error {
		old, err := tx.GetSupplier(ctx, id)
		if err != nil {
			return err
		}
		nc := *old
		if in.Name != nil {
			nc.Name = model.Normalize(*in.Name)
		}
		if nc.Name == "" {
			return model.ErrInvalid("供应商名称不能为空", nil)
		}
		if in.Contact != nil {
			nc.Contact = *in.Contact
		}
		if in.Phone != nil {
			nc.Phone = *in.Phone
		}
		if in.Address != nil {
			nc.Address = *in.Address
		}
		nc.UpdatedAt = s.nowDT()
		if err := tx.UpdateSupplier(ctx, &nc); err != nil {
			return err
		}
		updated = &nc
		return s.auditOn(tx, ctx, "supplier", id, operator, []fieldDiff{{"name", old.Name, nc.Name}, {"contact", old.Contact, nc.Contact}, {"phone", old.Phone, nc.Phone}, {"address", old.Address, nc.Address}})
	})
	return updated, err
}
func (s *Service) DeleteSupplier(ctx context.Context, id int64, _ string) error {
	if _, err := s.store.GetSupplier(ctx, id); err != nil {
		return err
	}
	return s.store.SoftDeleteSupplier(ctx, id, s.nowDT())
}
func (s *Service) CreateLocation(ctx context.Context, in model.CreateLocationInput, _ string) (*model.Location, error) {
	in.Code = model.Normalize(in.Code)
	in.Name = model.Normalize(in.Name)
	if in.Code == "" {
		return nil, model.ErrInvalid("仓位编码不能为空", nil)
	}
	if in.Name == "" {
		return nil, model.ErrInvalid("仓位名称不能为空", nil)
	}
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	quarantine := false
	if in.Quarantine != nil {
		quarantine = *in.Quarantine
	}
	l := &model.Location{Code: in.Code, Name: in.Name, Description: model.Normalize(in.Description), Enabled: enabled, Quarantine: quarantine, CreatedAt: s.nowDT(), UpdatedAt: s.nowDT()}
	err := s.store.InTx(ctx, func(tx *store.Store) error {
		exists, err := tx.LocationCodeExists(ctx, in.Code, 0)
		if err != nil {
			return err
		}
		if exists {
			return model.ErrConflict("仓位编码已存在")
		}
		return tx.CreateLocation(ctx, l)
	})
	if err != nil {
		return nil, err
	}
	return l, nil
}
func (s *Service) GetLocation(ctx context.Context, id int64) (*model.Location, error) {
	return s.store.GetLocation(ctx, id)
}
func (s *Service) ListLocations(ctx context.Context, pq model.PageQuery, keyword string) ([]*model.Location, int64, error) {
	return s.store.ListLocations(ctx, pq, keyword)
}
func (s *Service) UpdateLocation(ctx context.Context, id int64, in model.UpdateLocationInput, operator string) (*model.Location, error) {
	var updated *model.Location
	err := s.store.InTx(ctx, func(tx *store.Store) error {
		old, err := tx.GetLocation(ctx, id)
		if err != nil {
			return err
		}
		nc := *old
		if in.Code != nil {
			nc.Code = model.Normalize(*in.Code)
		}
		if nc.Code == "" {
			return model.ErrInvalid("仓位编码不能为空", nil)
		}
		if in.Name != nil {
			nc.Name = model.Normalize(*in.Name)
		}
		if nc.Name == "" {
			return model.ErrInvalid("仓位名称不能为空", nil)
		}
		if in.Description != nil {
			nc.Description = model.Normalize(*in.Description)
		}
		if in.Enabled != nil {
			nc.Enabled = *in.Enabled
		}
		if in.Quarantine != nil {
			nc.Quarantine = *in.Quarantine
		}
		if nc.Code != old.Code {
			exists, err := tx.LocationCodeExists(ctx, nc.Code, id)
			if err != nil {
				return err
			}
			if exists {
				return model.ErrConflict("仓位编码已存在")
			}
		}
		nc.UpdatedAt = s.nowDT()
		if err := tx.UpdateLocation(ctx, &nc); err != nil {
			return err
		}
		updated = &nc
		return s.auditOn(tx, ctx, "location", id, operator, []fieldDiff{{"code", old.Code, nc.Code}, {"name", old.Name, nc.Name}, {"description", old.Description, nc.Description}, {"enabled", fmt.Sprint(old.Enabled), fmt.Sprint(nc.Enabled)}, {"quarantine", fmt.Sprint(old.Quarantine), fmt.Sprint(nc.Quarantine)}})
	})
	return updated, err
}
func (s *Service) DeleteLocation(ctx context.Context, id int64, _ string) error {
	if _, err := s.store.GetLocation(ctx, id); err != nil {
		return err
	}
	return s.store.SoftDeleteLocation(ctx, id, s.nowDT())
}
func (s *Service) CreateProduct(ctx context.Context, in model.CreateProductInput, _ string) (*model.Product, error) {
	in.Code = model.Normalize(in.Code)
	in.Name = model.Normalize(in.Name)
	if in.Code == "" {
		return nil, model.ErrInvalid("商品编码不能为空", nil)
	}
	if in.Name == "" {
		return nil, model.ErrInvalid("商品名称不能为空", nil)
	}
	if !model.IsValidUnit(in.Unit) {
		return nil, model.ErrInvalid("计量单位无效", map[string]any{"allowed": model.AllowedUnits})
	}
	if err := s.checkRefs(s.store, ctx, in.CategoryID, in.SupplierID); err != nil {
		return nil, err
	}
	p := &model.Product{Code: in.Code, Name: in.Name, CategoryID: in.CategoryID, SupplierID: in.SupplierID, Unit: in.Unit, Spec: model.Normalize(in.Spec), CreatedAt: s.nowDT(), UpdatedAt: s.nowDT()}
	err := s.store.InTx(ctx, func(tx *store.Store) error {
		exists, err := tx.ProductCodeExists(ctx, in.Code, 0)
		if err != nil {
			return err
		}
		if exists {
			return model.ErrConflict("商品编码已存在")
		}
		return tx.CreateProduct(ctx, p)
	})
	if err != nil {
		return nil, err
	}
	return p, nil
}
func (s *Service) GetProduct(ctx context.Context, id int64) (*model.Product, error) {
	return s.store.GetProduct(ctx, id)
}
func (s *Service) ListProducts(ctx context.Context, pq model.PageQuery, keyword string, categoryID, supplierID *int64) ([]*model.Product, int64, error) {
	return s.store.ListProducts(ctx, pq, keyword, categoryID, supplierID)
}
func (s *Service) UpdateProduct(ctx context.Context, id int64, in model.UpdateProductInput, operator string) (*model.Product, error) {
	var updated *model.Product
	err := s.store.InTx(ctx, func(tx *store.Store) error {
		old, err := tx.GetProduct(ctx, id)
		if err != nil {
			return err
		}
		nc := *old
		if in.Code != nil {
			nc.Code = model.Normalize(*in.Code)
		}
		if in.Name != nil {
			nc.Name = model.Normalize(*in.Name)
		}
		if nc.Code == "" {
			return model.ErrInvalid("商品编码不能为空", nil)
		}
		if nc.Name == "" {
			return model.ErrInvalid("商品名称不能为空", nil)
		}
		if in.Unit != nil {
			nc.Unit = *in.Unit
		}
		if !model.IsValidUnit(nc.Unit) {
			return model.ErrInvalid("计量单位无效", map[string]any{"allowed": model.AllowedUnits})
		}
		if in.CategoryID != nil {
			nc.CategoryID = *in.CategoryID
		}
		if in.SupplierID != nil {
			nc.SupplierID = in.SupplierID
		}
		if in.Spec != nil {
			nc.Spec = model.Normalize(*in.Spec)
		}
		if err := s.checkRefs(tx, ctx, nc.CategoryID, nc.SupplierID); err != nil {
			return err
		}
		if nc.Code != old.Code {
			exists, err := tx.ProductCodeExists(ctx, nc.Code, id)
			if err != nil {
				return err
			}
			if exists {
				return model.ErrConflict("商品编码已存在")
			}
		}
		nc.UpdatedAt = s.nowDT()
		if err := tx.UpdateProduct(ctx, &nc); err != nil {
			return err
		}
		updated = &nc
		return s.auditOn(tx, ctx, "product", id, operator, []fieldDiff{
			{"code", old.Code, nc.Code}, {"name", old.Name, nc.Name},
			{"category_id", itoa(old.CategoryID), itoa(nc.CategoryID)},
			{"unit", string(old.Unit), string(nc.Unit)},
			{"supplier_id", ptrStr(old.SupplierID), ptrStr(nc.SupplierID)},
			{"spec", old.Spec, nc.Spec},
		})
	})
	return updated, err
}
func (s *Service) DeleteProduct(ctx context.Context, id int64, _ string) error {
	return s.store.InTx(ctx, func(tx *store.Store) error {
		if _, err := tx.GetProduct(ctx, id); err != nil {
			return err
		}
		has, err := tx.HasAvailableStock(ctx, id)
		if err != nil {
			return err
		}
		if has {
			return model.NewBizError(model.CodeNotEmpty, "商品存在可用库存，不得归档", nil)
		}
		return tx.SoftDeleteProduct(ctx, id, s.nowDT())
	})
}
func (s *Service) checkRefs(st *store.Store, ctx context.Context, categoryID int64, supplierID *int64) error {
	if _, err := st.GetCategory(ctx, categoryID); err != nil {
		if isNotFound(err) {
			return model.ErrNotFound("category", categoryID)
		}
		return err
	}
	if supplierID != nil {
		if _, err := st.GetSupplier(ctx, *supplierID); err != nil {
			if isNotFound(err) {
				return model.ErrNotFound("supplier", *supplierID)
			}
			return err
		}
	}
	return nil
}
func (s *Service) GetBatch(ctx context.Context, id int64) (*model.Batch, error) {
	b, err := s.store.GetBatch(ctx, id)
	if err != nil {
		return nil, err
	}
	b.Status = model.ComputeBatchStatus(b.Quantity, b.ExpiryDate, s.todayStr(), s.todayPlus7())
	return b, nil
}
func (s *Service) ListBatches(ctx context.Context, f model.BatchFilter) ([]*model.BatchDetail, int64, error) {
	f.Today = s.todayStr()
	f.TodayPlus7 = s.todayPlus7()
	return s.store.ListBatches(ctx, f)
}
func (s *Service) UpdateBatch(ctx context.Context, id int64, in model.UpdateBatchInput, operator string) (*model.Batch, error) {
	if err := validateBatchDates(in.ProductionDate, in.ExpiryDate, s.now()); err != nil {
		return nil, err
	}
	var updated *model.Batch
	err := s.store.InTx(ctx, func(tx *store.Store) error {
		old, err := tx.GetBatch(ctx, id)
		if err != nil {
			return err
		}
		nc := *old
		if in.BatchNo != nil {
			nc.BatchNo = model.Normalize(*in.BatchNo)
		}
		if nc.BatchNo == "" {
			return model.ErrInvalid("批次号不能为空", nil)
		}
		if in.LocationID != nil {
			nc.LocationID = *in.LocationID
		}
		if _, err := tx.GetLocation(ctx, nc.LocationID); err != nil {
			if isNotFound(err) {
				return model.ErrNotFound("location", nc.LocationID)
			}
			return err
		}
		if in.SupplierID != nil {
			nc.SupplierID = in.SupplierID
		}
		if nc.SupplierID != nil {
			if _, err := tx.GetSupplier(ctx, *nc.SupplierID); err != nil {
				if isNotFound(err) {
					return model.ErrNotFound("supplier", *nc.SupplierID)
				}
				return err
			}
		}
		if in.ProductionDate != nil {
			nc.ProductionDate = *in.ProductionDate
		}
		if in.ExpiryDate != nil {
			nc.ExpiryDate = *in.ExpiryDate
		}
		if nc.BatchNo != old.BatchNo {
			exists, err := tx.BatchNoExists(ctx, nc.ProductID, nc.BatchNo, id)
			if err != nil {
				return err
			}
			if exists {
				return model.ErrConflict("同一商品与批次号组合已存在")
			}
		}
		nc.UpdatedAt = s.nowDT()
		if err := tx.UpdateBatch(ctx, &nc); err != nil {
			return err
		}
		updated = &nc
		return s.auditOn(tx, ctx, "batch", id, operator, []fieldDiff{
			{"batch_no", old.BatchNo, nc.BatchNo},
			{"location_id", itoa(old.LocationID), itoa(nc.LocationID)},
			{"supplier_id", ptrStr(old.SupplierID), ptrStr(nc.SupplierID)},
			{"production_date", old.ProductionDate, nc.ProductionDate},
			{"expiry_date", old.ExpiryDate, nc.ExpiryDate},
		})
	})
	return updated, err
}
func (s *Service) DeleteBatch(ctx context.Context, id int64, _ string) error {
	return s.store.InTx(ctx, func(tx *store.Store) error {
		b, err := tx.GetBatch(ctx, id)
		if err != nil {
			return err
		}
		if b.Quantity > 0 {
			return model.NewBizError(model.CodeNotEmpty, "批次仍有库存，不得归档", nil)
		}
		return tx.SoftDeleteBatch(ctx, id, s.nowDT())
	})
}
func (s *Service) Inbound(ctx context.Context, in model.InboundInput) (*model.Batch, error) {
	if in.BatchNo = model.Normalize(in.BatchNo); in.BatchNo == "" {
		return nil, model.ErrInvalid("批次号不能为空", nil)
	}
	if in.Quantity <= 0 {
		return nil, model.ErrInvalid("入库数量必须为正", nil)
	}
	if in.Operator == "" {
		return nil, model.ErrInvalid("操作者不能为空", nil)
	}
	if err := validateBatchDates(&in.ProductionDate, &in.ExpiryDate, s.now()); err != nil {
		return nil, err
	}
	if err := s.requireProduct(ctx, in.ProductID); err != nil {
		return nil, err
	}
	if _, err := s.store.GetLocation(ctx, in.LocationID); err != nil {
		if isNotFound(err) {
			return nil, model.ErrNotFound("location", in.LocationID)
		}
		return nil, err
	}
	if in.SupplierID != nil {
		if _, err := s.store.GetSupplier(ctx, *in.SupplierID); err != nil {
			if isNotFound(err) {
				return nil, model.ErrNotFound("supplier", *in.SupplierID)
			}
			return nil, err
		}
	}
	b := &model.Batch{ProductID: in.ProductID, BatchNo: in.BatchNo, LocationID: in.LocationID, SupplierID: in.SupplierID,
		Quantity: in.Quantity, ProductionDate: in.ProductionDate, ExpiryDate: in.ExpiryDate, CreatedAt: s.nowDT(), UpdatedAt: s.nowDT()}
	err := s.store.InTx(ctx, func(tx *store.Store) error {
		exists, err := tx.BatchNoExists(ctx, in.ProductID, in.BatchNo, 0)
		if err != nil {
			return err
		}
		if exists {
			return model.ErrConflict("同一商品与批次号组合已存在")
		}
		if err := tx.CreateBatch(ctx, b); err != nil {
			return err
		}
		return tx.CreateFlow(ctx, &model.Flow{BatchID: b.ID, ProductID: b.ProductID, FlowType: model.FlowInbound,
			Quantity: b.Quantity, BalanceAfter: b.Quantity, Reason: in.Reason, Operator: in.Operator,
			RefNo: s.newRefNo("IN"), CreatedAt: s.nowDT()})
	})
	if err != nil {
		return nil, err
	}
	b.Status = model.ComputeBatchStatus(b.Quantity, b.ExpiryDate, s.todayStr(), s.todayPlus7())
	return b, nil
}
func (s *Service) Outbound(ctx context.Context, in model.OutboundInput) (*model.OutboundResult, error) {
	if in.Quantity <= 0 {
		return nil, model.ErrInvalid("出库数量必须为正", nil)
	}
	if in.Operator == "" {
		return nil, model.ErrInvalid("操作者不能为空", nil)
	}
	if err := s.requireProduct(ctx, in.ProductID); err != nil {
		return nil, err
	}
	var result *model.OutboundResult
	err := s.store.InTx(ctx, func(tx *store.Store) error {
		batches, err := tx.ListAvailableBatches(ctx, in.ProductID, in.LocationID, s.todayStr())
		if err != nil {
			return err
		}
		total := 0
		for _, b := range batches {
			total += b.Quantity
		}
		if total < in.Quantity {
			return model.NewBizError(model.CodeInsufficientStock, "库存不足，无法出库",
				map[string]any{"requested": in.Quantity, "available": total})
		}
		ref := s.newRefNo("OUT")
		remaining := in.Quantity
		items := make([]model.OutboundItem, 0)
		for _, b := range batches {
			if remaining <= 0 {
				break
			}
			take := b.Quantity
			if take > remaining {
				take = remaining
			}
			newQty := b.Quantity - take
			if err := tx.SetBatchQuantity(ctx, b.ID, newQty, s.nowDT()); err != nil {
				return err
			}
			if err := tx.CreateFlow(ctx, &model.Flow{BatchID: b.ID, ProductID: b.ProductID, FlowType: model.FlowOutbound,
				Quantity: take, BalanceAfter: newQty, Reason: in.Reason, Operator: in.Operator, RefNo: ref, CreatedAt: s.nowDT()}); err != nil {
				return err
			}
			items = append(items, model.OutboundItem{BatchID: b.ID, BatchNo: b.BatchNo, Quantity: take, BalanceAfter: newQty, ExpiryDate: b.ExpiryDate})
			remaining -= take
		}
		result = &model.OutboundResult{RefNo: ref, ProductID: in.ProductID, TotalQuantity: in.Quantity, Items: items, Operator: in.Operator}
		return nil
	})
	return result, err
}
func (s *Service) Adjust(ctx context.Context, in model.AdjustInput) (*model.Flow, error) {
	if in.Operator == "" {
		return nil, model.ErrInvalid("操作者不能为空", nil)
	}
	if in.Reason == "" {
		return nil, model.ErrInvalid("库存调整必须填写原因", nil)
	}
	if in.Delta == 0 {
		return nil, model.ErrInvalid("调整数量不能为零", nil)
	}
	var flow *model.Flow
	err := s.store.InTx(ctx, func(tx *store.Store) error {
		b, err := tx.GetBatch(ctx, in.BatchID)
		if err != nil {
			return err
		}
		newQty := b.Quantity + in.Delta
		if newQty < 0 {
			return model.NewBizError(model.CodeConflict, "盘亏后数量不得低于零", map[string]any{"current": b.Quantity, "delta": in.Delta})
		}
		if err := tx.SetBatchQuantity(ctx, b.ID, newQty, s.nowDT()); err != nil {
			return err
		}
		ft, qty := model.FlowAdjustIn, in.Delta
		if in.Delta < 0 {
			ft, qty = model.FlowAdjustOut, -in.Delta
		}
		flow = &model.Flow{BatchID: b.ID, ProductID: b.ProductID, FlowType: ft, Quantity: qty, BalanceAfter: newQty,
			Reason: in.Reason, Operator: in.Operator, RefNo: s.newRefNo("ADJ"), CreatedAt: s.nowDT()}
		return tx.CreateFlow(ctx, flow)
	})
	return flow, err
}
func (s *Service) Spoilage(ctx context.Context, in model.SpoilageInput) (*model.Flow, error) {
	if in.Quantity <= 0 {
		return nil, model.ErrInvalid("报损数量必须为正", nil)
	}
	if in.Operator == "" {
		return nil, model.ErrInvalid("操作者不能为空", nil)
	}
	if in.Reason == "" {
		return nil, model.ErrInvalid("报损必须填写原因", nil)
	}
	var flow *model.Flow
	err := s.store.InTx(ctx, func(tx *store.Store) error {
		b, err := tx.GetBatch(ctx, in.BatchID)
		if err != nil {
			return err
		}
		if in.Quantity > b.Quantity {
			return model.NewBizError(model.CodeInsufficientStock, "报损数量超过批次库存", map[string]any{"current": b.Quantity, "requested": in.Quantity})
		}
		newQty := b.Quantity - in.Quantity
		if err := tx.SetBatchQuantity(ctx, b.ID, newQty, s.nowDT()); err != nil {
			return err
		}
		flow = &model.Flow{BatchID: b.ID, ProductID: b.ProductID, FlowType: model.FlowSpoilage, Quantity: in.Quantity,
			BalanceAfter: newQty, Reason: in.Reason, Operator: in.Operator, RefNo: s.newRefNo("SPOIL"), CreatedAt: s.nowDT()}
		return tx.CreateFlow(ctx, flow)
	})
	return flow, err
}

func (s *Service) CreateTransfer(ctx context.Context, in model.CreateTransferInput) (*model.Transfer, error) {
	in.Reason = model.Normalize(in.Reason)
	in.Operator = model.Normalize(in.Operator)
	if in.Quantity <= 0 {
		return nil, model.ErrInvalid("调拨数量必须为正", nil)
	}
	if in.Reason == "" || in.Operator == "" {
		return nil, model.ErrInvalid("调拨原因和操作人不能为空", nil)
	}
	b, err := s.store.GetBatch(ctx, in.BatchID)
	if err != nil {
		return nil, translateNotFound(err, "batch", in.BatchID)
	}
	to, err := s.store.GetLocation(ctx, in.ToLocationID)
	if err != nil {
		return nil, translateNotFound(err, "location", in.ToLocationID)
	}
	if err := validateTransfer(b, to, in.Quantity, s.todayStr()); err != nil {
		return nil, err
	}
	now := s.nowDT()
	t := &model.Transfer{BatchID: b.ID, ProductID: b.ProductID,
		FromLocationID: b.LocationID, ToLocationID: to.ID, Quantity: in.Quantity, Reason: in.Reason,
		Operator: in.Operator, Status: model.TransferPending, CreatedAt: now, UpdatedAt: now}
	// Derive the transfer number from the highest persisted sequence for today
	// instead of an in-process counter, so a same-day restart no longer reissues
	// an existing number. A bounded retry covers the rare concurrent race where
	// two transactions compute the same next sequence.
	date := s.todayStr()
	var lastErr error
	for attempt := 0; attempt < transferNoAttempts; attempt++ {
		err = s.store.InTx(ctx, func(tx *store.Store) error {
			seq, err := tx.MaxTransferNoSeq(ctx, date)
			if err != nil {
				return err
			}
			t.TransferNo = fmt.Sprintf("TR-%s-%d", date, seq+1)
			if err := tx.CreateTransfer(ctx, t); err != nil {
				return err
			}
			return s.createAudit(tx, ctx, "transfer", t.ID, string(model.AuditCreate), "status", "", string(t.Status), in.Operator)
		})
		if err == nil {
			return t, nil
		}
		lastErr = err
		if !isUniqueViolation(err) {
			return nil, err
		}
	}
	return nil, lastErr
}

func (s *Service) GetTransfer(ctx context.Context, id int64) (*model.TransferDetail, error) {
	t, err := s.store.GetTransfer(ctx, id)
	return t, translateNotFound(err, "transfer", id)
}

func (s *Service) ListTransfers(ctx context.Context, f model.TransferFilter) ([]*model.TransferDetail, int64, error) {
	return s.store.ListTransfers(ctx, f)
}

func (s *Service) CancelTransfer(ctx context.Context, id int64, operator string) (*model.TransferDetail, error) {
	operator = model.Normalize(operator)
	if operator == "" {
		return nil, model.ErrInvalid("操作人不能为空", nil)
	}
	err := s.store.InTx(ctx, func(tx *store.Store) error {
		t, err := tx.GetTransferForUpdate(ctx, id)
		if err != nil {
			return translateNotFound(err, "transfer", id)
		}
		if t.Status == model.TransferConfirmed {
			return model.NewBizError(model.CodeTransferConfirmed, "已确认调拨不可取消", nil)
		}
		if t.Status != model.TransferPending {
			return model.ErrConflict("调拨单已取消")
		}
		if err := tx.UpdateTransferStatus(ctx, id, model.TransferCancelled, s.nowDT()); err != nil {
			return err
		}
		return s.createAudit(tx, ctx, "transfer", id, string(model.AuditCancel), "status", string(t.Status), string(model.TransferCancelled), operator)
	})
	if err != nil {
		return nil, err
	}
	return s.GetTransfer(ctx, id)
}

func (s *Service) ConfirmTransfer(ctx context.Context, id int64, operator string) (*model.TransferDetail, error) {
	operator = model.Normalize(operator)
	if operator == "" {
		return nil, model.ErrInvalid("操作人不能为空", nil)
	}
	err := s.store.InTx(ctx, func(tx *store.Store) error {
		t, err := tx.GetTransferForUpdate(ctx, id)
		if err != nil {
			return translateNotFound(err, "transfer", id)
		}
		if t.Status == model.TransferConfirmed {
			return model.NewBizError(model.CodeTransferConfirmed, "调拨单已确认", nil)
		}
		if t.Status != model.TransferPending {
			return model.ErrConflict("已取消调拨不可确认")
		}
		source, err := tx.GetBatchForUpdate(ctx, t.BatchID)
		if err != nil {
			return translateNotFound(err, "batch", t.BatchID)
		}
		to, err := tx.GetLocation(ctx, t.ToLocationID)
		if err != nil {
			return translateNotFound(err, "location", t.ToLocationID)
		}
		if err := validateTransfer(source, to, t.Quantity, s.todayStr()); err != nil {
			return err
		}
		now := s.nowDT()
		sourceQty := source.Quantity - t.Quantity
		if err := tx.SetBatchQuantity(ctx, source.ID, sourceQty, now); err != nil {
			return err
		}
		target, err := tx.FindActiveBatchForUpdate(ctx, source.ProductID, source.BatchNo, to.ID)
		if err != nil && err != sql.ErrNoRows {
			return err
		}
		if err == sql.ErrNoRows {
			target = &model.Batch{ProductID: source.ProductID, BatchNo: source.BatchNo, LocationID: to.ID,
				SupplierID: source.SupplierID, Quantity: t.Quantity, ProductionDate: source.ProductionDate,
				ExpiryDate: source.ExpiryDate, CreatedAt: now, UpdatedAt: now}
			if err := tx.CreateBatch(ctx, target); err != nil {
				return err
			}
		} else {
			target.Quantity += t.Quantity
			if err := tx.SetBatchQuantity(ctx, target.ID, target.Quantity, now); err != nil {
				return err
			}
		}
		for _, flow := range []*model.Flow{
			{BatchID: source.ID, ProductID: source.ProductID, FlowType: model.FlowTransferOut, Quantity: t.Quantity, BalanceAfter: sourceQty, Reason: t.Reason, Operator: operator, RefNo: t.TransferNo, CreatedAt: now},
			{BatchID: target.ID, ProductID: target.ProductID, FlowType: model.FlowTransferIn, Quantity: t.Quantity, BalanceAfter: target.Quantity, Reason: t.Reason, Operator: operator, RefNo: t.TransferNo, CreatedAt: now},
		} {
			if err := tx.CreateFlow(ctx, flow); err != nil {
				return err
			}
		}
		if err := tx.UpdateTransferStatus(ctx, id, model.TransferConfirmed, now); err != nil {
			return err
		}
		return s.createAudit(tx, ctx, "transfer", id, string(model.AuditConfirm), "status", string(t.Status), string(model.TransferConfirmed), operator)
	})
	if err != nil {
		return nil, err
	}
	return s.GetTransfer(ctx, id)
}

func (s *Service) TransferStats(ctx context.Context) (*model.TransferStats, error) {
	return s.store.TransferStats(ctx)
}

func validateTransfer(source *model.Batch, target *model.Location, quantity int, today string) error {
	if quantity <= 0 {
		return model.ErrInvalid("调拨数量必须为正", nil)
	}
	if source.LocationID == target.ID {
		return model.ErrInvalid("源仓位与目标仓位不能相同", nil)
	}
	if !target.Enabled {
		return model.NewBizError(model.CodeDisabledLocation, "目标仓位未启用", map[string]any{"location_id": target.ID})
	}
	if quantity > source.Quantity {
		return model.NewBizError(model.CodeInsufficientStock, "调拨数量超过源批次可用库存", map[string]any{"requested": quantity, "available": source.Quantity})
	}
	if source.ExpiryDate < today && !target.Quarantine {
		return model.NewBizError(model.CodeExpiredBatch, "过期批次只能调入隔离仓位", map[string]any{"location_id": target.ID})
	}
	return nil
}
func (s *Service) ExpiringSoon(ctx context.Context, days int) ([]*model.BatchDetail, error) {
	if days <= 0 {
		days = 7
	}
	return s.store.ExpiringSoon(ctx, s.todayStr(), s.now().Add(time.Duration(days)*24*time.Hour).Format("2006-01-02"))
}
func (s *Service) ExpiredNonZero(ctx context.Context) ([]*model.BatchDetail, error) {
	return s.store.ExpiredNonZero(ctx, s.todayStr())
}
func (s *Service) CategorySummary(ctx context.Context) ([]*model.CategorySummary, error) {
	return s.store.CategorySummary(ctx)
}
func (s *Service) SupplierRanking(ctx context.Context, from, to string, limit int) ([]*model.SupplierRank, error) {
	if limit <= 0 {
		limit = 10
	}
	return s.store.SupplierRanking(ctx, from, to, limit)
}
func (s *Service) ListFlows(ctx context.Context, f model.FlowFilter) ([]*model.Flow, int64, error) {
	return s.store.ListFlows(ctx, f)
}
func (s *Service) ListAudit(ctx context.Context, entityType string, entityID int64) ([]*model.AuditLog, error) {
	return s.store.ListAudit(ctx, entityType, entityID)
}
func (s *Service) PingDB(ctx context.Context) error { return s.store.Ping(ctx) }

type fieldDiff struct{ Field, Old, New string }

func (s *Service) auditOn(st *store.Store, ctx context.Context, entityType string, entityID int64, operator string, diffs []fieldDiff) error {
	for _, d := range diffs {
		if d.Old == d.New {
			continue
		}
		a := &model.AuditLog{EntityType: entityType, EntityID: entityID, Action: string(model.AuditUpdate),
			Field: d.Field, OldValue: d.Old, NewValue: d.New, Operator: operator, CreatedAt: s.nowDT()}
		if err := st.CreateAudit(ctx, a); err != nil {
			return err
		}
	}
	return nil
}
func (s *Service) createAudit(st *store.Store, ctx context.Context, entityType string, entityID int64, action, field, oldValue, newValue, operator string) error {
	return st.CreateAudit(ctx, &model.AuditLog{EntityType: entityType, EntityID: entityID, Action: action,
		Field: field, OldValue: oldValue, NewValue: newValue, Operator: operator, CreatedAt: s.nowDT()})
}
func (s *Service) requireProduct(ctx context.Context, id int64) error {
	if _, err := s.store.GetProduct(ctx, id); err != nil {
		if isNotFound(err) {
			return model.ErrNotFound("product", id)
		}
		return err
	}
	return nil
}
func validateBatchDates(prod, exp *string, now time.Time) error {
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	if prod != nil {
		p, err := time.Parse("2006-01-02", *prod)
		if err != nil {
			return model.ErrInvalid("生产日期格式无效", map[string]any{"value": *prod})
		}
		if p.After(today) {
			return model.ErrInvalid("生产日期不晚于当天", map[string]any{"production_date": *prod, "today": today.Format("2006-01-02")})
		}
	}
	if exp != nil {
		e, err := time.Parse("2006-01-02", *exp)
		if err != nil {
			return model.ErrInvalid("到期日期格式无效", map[string]any{"value": *exp})
		}
		if prod != nil {
			p, _ := time.Parse("2006-01-02", *prod)
			if !e.After(p) {
				return model.ErrInvalid("到期日期必须晚于生产日期", map[string]any{"production_date": *prod, "expiry_date": *exp})
			}
		}
	}
	return nil
}
func isNotFound(err error) bool {
	var be *model.BizError
	if err == nil {
		return false
	}
	if b, ok := err.(*model.BizError); ok {
		be = b
	}
	return be != nil && be.Code == model.CodeNotFound
}

// isUniqueViolation reports whether err is a UNIQUE-constraint violation,
// matching the error text produced by both the MySQL and SQLite drivers.
func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "unique constraint") || strings.Contains(msg, "duplicate entry")
}
func translateNotFound(err error, entity string, id int64) error {
	if err == sql.ErrNoRows {
		return model.ErrNotFound(entity, id)
	}
	return err
}
func itoa(v int64) string { return fmt.Sprintf("%d", v) }
func ptrStr(p *int64) string {
	if p == nil {
		return ""
	}
	return itoa(*p)
}
