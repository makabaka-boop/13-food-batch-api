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
	l := &model.Location{Code: in.Code, Name: in.Name, Description: model.Normalize(in.Description), CreatedAt: s.nowDT(), UpdatedAt: s.nowDT()}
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
		return s.auditOn(tx, ctx, "location", id, operator, []fieldDiff{{"code", old.Code, nc.Code}, {"name", old.Name, nc.Name}, {"description", old.Description, nc.Description}})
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
func (s *Service) CreateInventoryCount(ctx context.Context, in model.CreateInventoryCountInput) (*model.InventoryCountDetail, error) {
	in.Operator = model.Normalize(in.Operator)
	if in.LocationID <= 0 || in.Operator == "" {
		return nil, model.ErrInvalid("仓位和操作人不能为空", nil)
	}
	if _, err := s.store.GetLocation(ctx, in.LocationID); err != nil {
		return nil, countNotFound(err, "location", in.LocationID)
	}
	now := s.nowDT()
	task := &model.InventoryCountTask{LocationID: in.LocationID, SnapshotAt: now,
		Operator: in.Operator, Status: model.CountPending, CreatedAt: now, UpdatedAt: now}
	err := s.inTxWithRetry(ctx, func(tx *store.Store) error {
		seq, err := tx.NextCountTaskSeq(ctx, s.todayStr())
		if err != nil {
			return err
		}
		task.TaskNo = fmt.Sprintf("COUNT-%s-%d", s.todayStr(), seq)
		batches, err := tx.ListLocationBatches(ctx, in.LocationID)
		if err != nil {
			return err
		}
		if err := tx.CreateCountTask(ctx, task); err != nil {
			return err
		}
		for _, b := range batches {
			item := &model.InventoryCountItem{TaskID: task.ID, BatchID: b.ID, ProductID: b.ProductID,
				BatchNo: b.BatchNo, BookQuantity: b.Quantity, CreatedAt: now, UpdatedAt: now}
			if err := tx.CreateCountItem(ctx, item); err != nil {
				return err
			}
		}
		return s.countAudit(tx, ctx, task.ID, string(model.AuditCreate), "status", "", string(model.CountPending), in.Operator)
	})
	if err != nil {
		return nil, err
	}
	return s.GetInventoryCount(ctx, task.ID)
}

// inTxWithRetry runs fn in a transaction, retrying the whole transaction when
// the failure is a unique-constraint violation (e.g. two concurrent count task
// creations racing on the derived task number). Each retry runs in a fresh
// transaction so the sequence re-derivation observes committed inserts.
func (s *Service) inTxWithRetry(ctx context.Context, fn func(*store.Store) error) error {
	const maxAttempts = 5
	var err error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		err = s.store.InTx(ctx, fn)
		if err == nil || !isUniqueViolation(err) {
			return err
		}
	}
	return err
}

// isUniqueViolation reports whether err is a unique/primary-key constraint
// violation across the supported drivers (SQLite and MySQL).
func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "UNIQUE constraint failed") || strings.Contains(msg, "Duplicate entry")
}
func (s *Service) GetInventoryCount(ctx context.Context, id int64) (*model.InventoryCountDetail, error) {
	d, err := s.store.GetCountDetail(ctx, id)
	return d, countNotFound(err, "inventory_count_task", id)
}
func (s *Service) ListInventoryCounts(ctx context.Context, f model.InventoryCountFilter) ([]*model.InventoryCountDetail, int64, error) {
	return s.store.ListCountTasks(ctx, f)
}
func (s *Service) RecordInventoryCount(ctx context.Context, taskID, itemID int64, in model.RecordInventoryCountInput) (*model.InventoryCountDetail, error) {
	in.Operator = model.Normalize(in.Operator)
	in.Remark = model.Normalize(in.Remark)
	if in.ActualQuantity < 0 {
		return nil, model.ErrInvalid("实际数量不得为负", nil)
	}
	if in.Operator == "" {
		return nil, model.ErrInvalid("操作人不能为空", nil)
	}
	err := s.store.InTx(ctx, func(tx *store.Store) error {
		task, err := tx.GetCountTaskForUpdate(ctx, taskID)
		if err != nil {
			return countNotFound(err, "inventory_count_task", taskID)
		}
		if task.Status != model.CountPending {
			return model.NewBizError(model.CodeCountLocked, "已提交或作废任务不得录入", nil)
		}
		item, err := tx.GetCountItem(ctx, taskID, itemID)
		if err != nil {
			return countNotFound(err, "inventory_count_item", itemID)
		}
		old := ""
		if item.ActualQuantity != nil {
			old = fmt.Sprint(*item.ActualQuantity)
		}
		if err := tx.SetCountItemActual(ctx, taskID, itemID, in.ActualQuantity, in.Remark, s.nowDT()); err != nil {
			return err
		}
		return s.countAudit(tx, ctx, taskID, string(model.AuditUpdate), "item."+itoa(itemID)+".actual_quantity", old, fmt.Sprint(in.ActualQuantity), in.Operator)
	})
	if err != nil {
		return nil, err
	}
	return s.GetInventoryCount(ctx, taskID)
}
func (s *Service) SubmitInventoryCount(ctx context.Context, id int64, operator string) (*model.InventoryCountDetail, error) {
	operator = model.Normalize(operator)
	if operator == "" {
		return nil, model.ErrInvalid("操作人不能为空", nil)
	}
	err := s.store.InTx(ctx, func(tx *store.Store) error {
		task, err := tx.GetCountTaskForUpdate(ctx, id)
		if err != nil {
			return countNotFound(err, "inventory_count_task", id)
		}
		if task.Status != model.CountPending {
			return model.NewBizError(model.CodeCountLocked, "盘点任务已提交或作废", nil)
		}
		items, err := tx.ListCountItems(ctx, id)
		if err != nil {
			return err
		}
		for _, item := range items {
			if item.ActualQuantity == nil {
				return model.NewBizError(model.CodeCountIncomplete, "全部盘点明细录入后方可提交", map[string]any{"item_id": item.ID})
			}
		}
		now := s.nowDT()
		for _, item := range items {
			batch, err := tx.GetBatchForUpdate(ctx, item.BatchID)
			if err != nil {
				return countNotFound(err, "batch", item.BatchID)
			}
			actual := *item.ActualQuantity
			difference := actual - item.BookQuantity
			if err := tx.SetCountItemDifference(ctx, item.ID, difference, now); err != nil {
				return err
			}
			if actual != batch.Quantity {
				flowType, qty := model.FlowCountIn, actual-batch.Quantity
				if qty < 0 {
					flowType, qty = model.FlowCountOut, -qty
				}
				if err := tx.SetBatchQuantity(ctx, batch.ID, actual, now); err != nil {
					return err
				}
				if err := tx.CreateFlow(ctx, &model.Flow{BatchID: batch.ID, ProductID: batch.ProductID, FlowType: flowType,
					Quantity: qty, BalanceAfter: actual, Reason: "库存盘点调整", Operator: operator, RefNo: task.TaskNo, CreatedAt: now}); err != nil {
					return err
				}
			}
		}
		if err := tx.UpdateCountTaskStatus(ctx, id, model.CountSubmitted, now); err != nil {
			return err
		}
		return s.countAudit(tx, ctx, id, string(model.AuditSubmit), "status", string(model.CountPending), string(model.CountSubmitted), operator)
	})
	if err != nil {
		return nil, err
	}
	return s.GetInventoryCount(ctx, id)
}
func (s *Service) VoidInventoryCount(ctx context.Context, id int64, operator string) (*model.InventoryCountDetail, error) {
	operator = model.Normalize(operator)
	if operator == "" {
		return nil, model.ErrInvalid("操作人不能为空", nil)
	}
	err := s.store.InTx(ctx, func(tx *store.Store) error {
		task, err := tx.GetCountTaskForUpdate(ctx, id)
		if err != nil {
			return countNotFound(err, "inventory_count_task", id)
		}
		if task.Status != model.CountPending {
			return model.NewBizError(model.CodeCountLocked, "已提交或作废任务不可再次作废", nil)
		}
		if err := tx.UpdateCountTaskStatus(ctx, id, model.CountVoided, s.nowDT()); err != nil {
			return err
		}
		return s.countAudit(tx, ctx, id, string(model.AuditVoid), "status", string(model.CountPending), string(model.CountVoided), operator)
	})
	if err != nil {
		return nil, err
	}
	return s.GetInventoryCount(ctx, id)
}
func (s *Service) InventoryCountDifferenceSummary(ctx context.Context, locationID *int64, from, to string) ([]*model.InventoryCountDifferenceSummary, error) {
	return s.store.CountDifferenceSummary(ctx, locationID, from, to)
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
func (s *Service) countAudit(st *store.Store, ctx context.Context, entityID int64, action, field, oldValue, newValue, operator string) error {
	return st.CreateAudit(ctx, &model.AuditLog{EntityType: "inventory_count", EntityID: entityID, Action: action,
		Field: field, OldValue: oldValue, NewValue: newValue, Operator: operator, CreatedAt: s.nowDT()})
}
func countNotFound(err error, entity string, id int64) error {
	if err == sql.ErrNoRows {
		return model.ErrNotFound(entity, id)
	}
	return err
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
func itoa(v int64) string { return fmt.Sprintf("%d", v) }
func ptrStr(p *int64) string {
	if p == nil {
		return ""
	}
	return itoa(*p)
}
