package store

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
	"foodbatch/internal/model"
	_ "github.com/go-sql-driver/mysql" // mysql driver (production)
	_ "modernc.org/sqlite"
	"strconv"
	"strings"
)

//go:embed schema_mysql.sql
var schemaMySQL string

//go:embed schema_sqlite.sql
var schemaSQLite string

type DBTX interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}
type Store struct {
	db     *sql.DB
	q      DBTX
	driver string
}

func New(ctx context.Context, driver, dsn string, maxOpen, maxIdle int) (*Store, error) {
	st, err := Open(driver, dsn, maxOpen, maxIdle)
	if err != nil {
		return nil, err
	}
	if err := st.db.PingContext(ctx); err != nil {
		st.db.Close()
		return nil, fmt.Errorf("ping %s: %w", driver, err)
	}
	return st, nil
}
func Open(driver, dsn string, maxOpen, maxIdle int) (*Store, error) {
	db, err := sql.Open(driver, dsn)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", driver, err)
	}
	if maxOpen > 0 {
		db.SetMaxOpenConns(maxOpen)
	}
	if maxIdle > 0 {
		db.SetMaxIdleConns(maxIdle)
	}
	return &Store{db: db, q: db, driver: driver}, nil
}
func NewFromDB(db *sql.DB, driver string) *Store {
	return &Store{db: db, q: db, driver: driver}
}
func (s *Store) Close() error                   { return s.db.Close() }
func (s *Store) Driver() string                 { return s.driver }
func (s *Store) Ping(ctx context.Context) error { return s.db.PingContext(ctx) }
func (s *Store) Migrate(ctx context.Context) error {
	schema := schemaMySQL
	if s.driver == "sqlite" {
		schema = schemaSQLite
	}
	for _, stmt := range splitSQL(schema) {
		if _, err := s.db.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("migrate: %w", err)
		}
	}
	return nil
}
func splitSQL(s string) []string {
	var out []string
	for _, line := range strings.Split(s, "\n") {
		if i := strings.Index(line, "--"); i >= 0 {
			line = line[:i]
		}
		out = append(out, line)
	}
	cleaned := strings.Join(out, "\n")
	var stmts []string
	for _, stmt := range strings.Split(cleaned, ";") {
		if t := strings.TrimSpace(stmt); t != "" {
			stmts = append(stmts, t)
		}
	}
	return stmts
}
func (s *Store) InTx(ctx context.Context, fn func(*Store) error) (err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()
	if err = fn(&Store{db: s.db, q: tx, driver: s.driver}); err != nil {
		return err
	}
	return tx.Commit()
}
func (s *Store) lockSuffix() string {
	if s.driver == "mysql" {
		return " FOR UPDATE"
	}
	return ""
}
func paginated[T any](ctx context.Context, q DBTX, cols, from, where string, args []any, pq model.PageQuery, scanOne func(func(...any) error) (T, error)) ([]T, int64, error) {
	pq = normalizePage(pq)
	var total int64
	if err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+from+" WHERE "+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	dataArgs := append(append([]any{}, args...), pq.PageSize, pq.Offset())
	rows, err := q.QueryContext(ctx, "SELECT "+cols+" FROM "+from+" WHERE "+where+" ORDER BY id DESC LIMIT ? OFFSET ?", dataArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]T, 0)
	for rows.Next() {
		v, err := scanOne(rows.Scan)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, v)
	}
	return out, total, rows.Err()
}
func scanCategory(sc func(...any) error) (*model.Category, error) {
	var c model.Category
	var da sql.NullString
	if err := sc(&c.ID, &c.Name, &c.Description, &c.CreatedAt, &c.UpdatedAt, &da); err != nil {
		return nil, err
	}
	if da.Valid {
		c.DeletedAt = &da.String
	}
	return &c, nil
}
func scanSupplier(sc func(...any) error) (*model.Supplier, error) {
	var su model.Supplier
	var da sql.NullString
	if err := sc(&su.ID, &su.Name, &su.Contact, &su.Phone, &su.Address, &su.CreatedAt, &su.UpdatedAt, &da); err != nil {
		return nil, err
	}
	if da.Valid {
		su.DeletedAt = &da.String
	}
	return &su, nil
}
func scanLocation(sc func(...any) error) (*model.Location, error) {
	var l model.Location
	var da sql.NullString
	if err := sc(&l.ID, &l.Code, &l.Name, &l.Description, &l.CreatedAt, &l.UpdatedAt, &da); err != nil {
		return nil, err
	}
	if da.Valid {
		l.DeletedAt = &da.String
	}
	return &l, nil
}
func scanProduct(sc func(...any) error) (*model.Product, error) {
	var p model.Product
	var sid sql.NullInt64
	var da sql.NullString
	if err := sc(&p.ID, &p.Code, &p.Name, &p.CategoryID, &sid, &p.Unit, &p.Spec, &p.CreatedAt, &p.UpdatedAt, &da); err != nil {
		return nil, err
	}
	if sid.Valid {
		v := sid.Int64
		p.SupplierID = &v
	}
	if da.Valid {
		p.DeletedAt = &da.String
	}
	return &p, nil
}
func scanBatch(sc func(...any) error) (*model.Batch, error) {
	var b model.Batch
	var sid sql.NullInt64
	var da sql.NullString
	if err := sc(&b.ID, &b.ProductID, &b.BatchNo, &b.LocationID, &sid, &b.Quantity, &b.ProductionDate, &b.ExpiryDate, &b.CreatedAt, &b.UpdatedAt, &da); err != nil {
		return nil, err
	}
	if sid.Valid {
		v := sid.Int64
		b.SupplierID = &v
	}
	if da.Valid {
		b.DeletedAt = &da.String
	}
	return &b, nil
}

const batchDetailCols = "b.id, b.product_id, b.batch_no, b.location_id, b.supplier_id, b.quantity, " +
	"b.production_date, b.expiry_date, b.created_at, b.updated_at, b.deleted_at, " +
	"p.code, p.name, c.name, l.name, su.name"

func scanBatchDetail(sc func(...any) error) (*model.BatchDetail, error) {
	var d model.BatchDetail
	var sid sql.NullInt64
	var bda, sname sql.NullString
	if err := sc(&d.ID, &d.ProductID, &d.BatchNo, &d.LocationID, &sid, &d.Quantity,
		&d.ProductionDate, &d.ExpiryDate, &d.CreatedAt, &d.UpdatedAt, &bda,
		&d.ProductCode, &d.ProductName, &d.CategoryName, &d.LocationName, &sname); err != nil {
		return nil, err
	}
	if sid.Valid {
		v := sid.Int64
		d.SupplierID = &v
	}
	if bda.Valid {
		d.DeletedAt = &bda.String
	}
	if sname.Valid {
		d.SupplierName = sname.String
	}
	return &d, nil
}
func scanFlow(sc func(...any) error) (*model.Flow, error) {
	var f model.Flow
	return &f, sc(&f.ID, &f.BatchID, &f.ProductID, &f.FlowType, &f.Quantity, &f.BalanceAfter, &f.Reason, &f.Operator, &f.RefNo, &f.CreatedAt)
}
func scanAudit(sc func(...any) error) (*model.AuditLog, error) {
	var a model.AuditLog
	return &a, sc(&a.ID, &a.EntityType, &a.EntityID, &a.Action, &a.Field, &a.OldValue, &a.NewValue, &a.Operator, &a.CreatedAt)
}
func scanCountTask(sc func(...any) error) (*model.InventoryCountTask, error) {
	var t model.InventoryCountTask
	var submitted, voided sql.NullString
	if err := sc(&t.ID, &t.TaskNo, &t.LocationID, &t.SnapshotAt, &t.Operator, &t.Status,
		&t.CreatedAt, &t.UpdatedAt, &submitted, &voided); err != nil {
		return nil, err
	}
	if submitted.Valid {
		t.SubmittedAt = &submitted.String
	}
	if voided.Valid {
		t.VoidedAt = &voided.String
	}
	return &t, nil
}
func scanCountItem(sc func(...any) error) (*model.InventoryCountItem, error) {
	var item model.InventoryCountItem
	var actual, difference sql.NullInt64
	if err := sc(&item.ID, &item.TaskID, &item.BatchID, &item.ProductID, &item.BatchNo,
		&item.BookQuantity, &actual, &difference, &item.Remark, &item.CreatedAt, &item.UpdatedAt); err != nil {
		return nil, err
	}
	if actual.Valid {
		v := int(actual.Int64)
		item.ActualQuantity = &v
	}
	if difference.Valid {
		v := int(difference.Int64)
		item.Difference = &v
	}
	return &item, nil
}

const batchFrom = "batches b " +
	"LEFT JOIN products p ON p.id=b.product_id " +
	"LEFT JOIN categories c ON c.id=p.category_id " +
	"LEFT JOIN locations l ON l.id=b.location_id " +
	"LEFT JOIN suppliers su ON su.id=b.supplier_id"

func (s *Store) CreateCategory(ctx context.Context, c *model.Category) error {
	res, err := s.q.ExecContext(ctx, "INSERT INTO categories (name, description, created_at, updated_at, deleted_at) VALUES (?,?,?,?,NULL)", c.Name, c.Description, c.CreatedAt, c.UpdatedAt)
	return setID(res, err, &c.ID)
}
func (s *Store) GetCategory(ctx context.Context, id int64) (*model.Category, error) {
	return scanCategory(s.q.QueryRowContext(ctx, "SELECT id, name, description, created_at, updated_at, deleted_at FROM categories WHERE id=? AND deleted_at IS NULL", id).Scan)
}
func (s *Store) ListCategories(ctx context.Context, pq model.PageQuery, keyword string) ([]*model.Category, int64, error) {
	where, args := softWhere("name", keyword)
	return paginated(ctx, s.q, "id, name, description, created_at, updated_at, deleted_at", "categories", where, args, pq, scanCategory)
}
func (s *Store) UpdateCategory(ctx context.Context, c *model.Category) error {
	res, err := s.q.ExecContext(ctx, "UPDATE categories SET name=?, description=?, updated_at=? WHERE id=? AND deleted_at IS NULL", c.Name, c.Description, c.UpdatedAt, c.ID)
	return assertOne(res, err, "category")
}
func (s *Store) SoftDeleteCategory(ctx context.Context, id int64, ts string) error {
	res, err := s.q.ExecContext(ctx, "UPDATE categories SET deleted_at=?, updated_at=? WHERE id=? AND deleted_at IS NULL", ts, ts, id)
	return assertOne(res, err, "category")
}
func (s *Store) CreateSupplier(ctx context.Context, su *model.Supplier) error {
	res, err := s.q.ExecContext(ctx, "INSERT INTO suppliers (name, contact, phone, address, created_at, updated_at, deleted_at) VALUES (?,?,?,?,?,?,NULL)", su.Name, su.Contact, su.Phone, su.Address, su.CreatedAt, su.UpdatedAt)
	return setID(res, err, &su.ID)
}
func (s *Store) GetSupplier(ctx context.Context, id int64) (*model.Supplier, error) {
	return scanSupplier(s.q.QueryRowContext(ctx, "SELECT id, name, contact, phone, address, created_at, updated_at, deleted_at FROM suppliers WHERE id=? AND deleted_at IS NULL", id).Scan)
}
func (s *Store) ListSuppliers(ctx context.Context, pq model.PageQuery, keyword string) ([]*model.Supplier, int64, error) {
	where, args := softWhere("name", keyword)
	return paginated(ctx, s.q, "id, name, contact, phone, address, created_at, updated_at, deleted_at", "suppliers", where, args, pq, scanSupplier)
}
func (s *Store) UpdateSupplier(ctx context.Context, su *model.Supplier) error {
	res, err := s.q.ExecContext(ctx, "UPDATE suppliers SET name=?, contact=?, phone=?, address=?, updated_at=? WHERE id=? AND deleted_at IS NULL", su.Name, su.Contact, su.Phone, su.Address, su.UpdatedAt, su.ID)
	return assertOne(res, err, "supplier")
}
func (s *Store) SoftDeleteSupplier(ctx context.Context, id int64, ts string) error {
	res, err := s.q.ExecContext(ctx, "UPDATE suppliers SET deleted_at=?, updated_at=? WHERE id=? AND deleted_at IS NULL", ts, ts, id)
	return assertOne(res, err, "supplier")
}
func (s *Store) CreateLocation(ctx context.Context, l *model.Location) error {
	res, err := s.q.ExecContext(ctx, "INSERT INTO locations (code, name, description, created_at, updated_at, deleted_at) VALUES (?,?,?,?,?,NULL)", l.Code, l.Name, l.Description, l.CreatedAt, l.UpdatedAt)
	return setID(res, err, &l.ID)
}
func (s *Store) GetLocation(ctx context.Context, id int64) (*model.Location, error) {
	return scanLocation(s.q.QueryRowContext(ctx, "SELECT id, code, name, description, created_at, updated_at, deleted_at FROM locations WHERE id=? AND deleted_at IS NULL", id).Scan)
}
func (s *Store) LocationCodeExists(ctx context.Context, code string, excludeID int64) (bool, error) {
	return existsCount(s.q.QueryRowContext(ctx, "SELECT COUNT(*) FROM locations WHERE code=? AND deleted_at IS NULL AND id<>?", code, excludeID).Scan)
}
func (s *Store) ListLocations(ctx context.Context, pq model.PageQuery, keyword string) ([]*model.Location, int64, error) {
	where, args := softWhere2("code", "name", keyword)
	return paginated(ctx, s.q, "id, code, name, description, created_at, updated_at, deleted_at", "locations", where, args, pq, scanLocation)
}
func (s *Store) UpdateLocation(ctx context.Context, l *model.Location) error {
	res, err := s.q.ExecContext(ctx, "UPDATE locations SET code=?, name=?, description=?, updated_at=? WHERE id=? AND deleted_at IS NULL", l.Code, l.Name, l.Description, l.UpdatedAt, l.ID)
	return assertOne(res, err, "location")
}
func (s *Store) SoftDeleteLocation(ctx context.Context, id int64, ts string) error {
	res, err := s.q.ExecContext(ctx, "UPDATE locations SET deleted_at=?, updated_at=? WHERE id=? AND deleted_at IS NULL", ts, ts, id)
	return assertOne(res, err, "location")
}
func (s *Store) CreateProduct(ctx context.Context, p *model.Product) error {
	res, err := s.q.ExecContext(ctx, "INSERT INTO products (code, name, category_id, supplier_id, unit, spec, created_at, updated_at, deleted_at) VALUES (?,?,?,?,?,?,?,?,NULL)",
		p.Code, p.Name, p.CategoryID, nullableInt64(p.SupplierID), p.Unit, p.Spec, p.CreatedAt, p.UpdatedAt)
	return setID(res, err, &p.ID)
}
func (s *Store) GetProduct(ctx context.Context, id int64) (*model.Product, error) {
	return scanProduct(s.q.QueryRowContext(ctx, "SELECT id, code, name, category_id, supplier_id, unit, spec, created_at, updated_at, deleted_at FROM products WHERE id=? AND deleted_at IS NULL", id).Scan)
}
func (s *Store) ProductCodeExists(ctx context.Context, code string, excludeID int64) (bool, error) {
	return existsCount(s.q.QueryRowContext(ctx, "SELECT COUNT(*) FROM products WHERE code=? AND deleted_at IS NULL AND id<>?", code, excludeID).Scan)
}
func (s *Store) ListProducts(ctx context.Context, pq model.PageQuery, keyword string, categoryID, supplierID *int64) ([]*model.Product, int64, error) {
	where, args := softWhere2("code", "name", keyword)
	if categoryID != nil {
		where += " AND category_id=?"
		args = append(args, *categoryID)
	}
	if supplierID != nil {
		where += " AND supplier_id=?"
		args = append(args, *supplierID)
	}
	return paginated(ctx, s.q, "id, code, name, category_id, supplier_id, unit, spec, created_at, updated_at, deleted_at", "products", where, args, pq, scanProduct)
}
func (s *Store) UpdateProduct(ctx context.Context, p *model.Product) error {
	res, err := s.q.ExecContext(ctx, "UPDATE products SET code=?, name=?, category_id=?, supplier_id=?, unit=?, spec=?, updated_at=? WHERE id=? AND deleted_at IS NULL",
		p.Code, p.Name, p.CategoryID, nullableInt64(p.SupplierID), p.Unit, p.Spec, p.UpdatedAt, p.ID)
	return assertOne(res, err, "product")
}
func (s *Store) SoftDeleteProduct(ctx context.Context, id int64, ts string) error {
	res, err := s.q.ExecContext(ctx, "UPDATE products SET deleted_at=?, updated_at=? WHERE id=? AND deleted_at IS NULL", ts, ts, id)
	return assertOne(res, err, "product")
}
func (s *Store) HasAvailableStock(ctx context.Context, productID int64) (bool, error) {
	return existsCount(s.q.QueryRowContext(ctx, "SELECT COUNT(*) FROM batches WHERE product_id=? AND quantity>0 AND deleted_at IS NULL", productID).Scan)
}
func (s *Store) CreateBatch(ctx context.Context, b *model.Batch) error {
	res, err := s.q.ExecContext(ctx, "INSERT INTO batches (product_id, batch_no, location_id, supplier_id, quantity, production_date, expiry_date, created_at, updated_at) VALUES (?,?,?,?,?,?,?,?,?)",
		b.ProductID, b.BatchNo, b.LocationID, nullableInt64(b.SupplierID), b.Quantity, b.ProductionDate, b.ExpiryDate, b.CreatedAt, b.UpdatedAt)
	return setID(res, err, &b.ID)
}
func (s *Store) GetBatch(ctx context.Context, id int64) (*model.Batch, error) {
	return scanBatch(s.q.QueryRowContext(ctx, "SELECT id, product_id, batch_no, location_id, supplier_id, quantity, production_date, expiry_date, created_at, updated_at, deleted_at FROM batches WHERE id=? AND deleted_at IS NULL", id).Scan)
}
func (s *Store) GetBatchForUpdate(ctx context.Context, id int64) (*model.Batch, error) {
	return scanBatch(s.q.QueryRowContext(ctx, "SELECT id, product_id, batch_no, location_id, supplier_id, quantity, production_date, expiry_date, created_at, updated_at, deleted_at FROM batches WHERE id=? AND deleted_at IS NULL"+s.lockSuffix(), id).Scan)
}
func (s *Store) BatchNoExists(ctx context.Context, productID int64, batchNo string, excludeID int64) (bool, error) {
	return existsCount(s.q.QueryRowContext(ctx, "SELECT COUNT(*) FROM batches WHERE product_id=? AND batch_no=? AND deleted_at IS NULL AND id<>?", productID, batchNo, excludeID).Scan)
}
func (s *Store) ListBatches(ctx context.Context, f model.BatchFilter) ([]*model.BatchDetail, int64, error) {
	f.PageQuery = normalizePage(f.PageQuery)
	where, args := "b.deleted_at IS NULL", []any{}
	if kw := strings.TrimSpace(f.Keyword); kw != "" {
		where += " AND (p.code LIKE ? OR p.name LIKE ?)"
		args = append(args, "%"+kw+"%", "%"+kw+"%")
	}
	if f.CategoryID != nil {
		where += " AND p.category_id=?"
		args = append(args, *f.CategoryID)
	}
	if f.SupplierID != nil {
		where += " AND b.supplier_id=?"
		args = append(args, *f.SupplierID)
	}
	if f.LocationID != nil {
		where += " AND b.location_id=?"
		args = append(args, *f.LocationID)
	}
	if f.ProdFrom != "" {
		where += " AND b.production_date>=?"
		args = append(args, f.ProdFrom)
	}
	if f.ProdTo != "" {
		where += " AND b.production_date<=?"
		args = append(args, f.ProdTo)
	}
	if f.ExpiryFrom != "" {
		where += " AND b.expiry_date>=?"
		args = append(args, f.ExpiryFrom)
	}
	if f.ExpiryTo != "" {
		where += " AND b.expiry_date<=?"
		args = append(args, f.ExpiryTo)
	}
	where += applyStatusFilter(f.Status, f.Today, f.TodayPlus7, &args)
	var total int64
	if err := s.q.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+batchFrom+" WHERE "+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	sortCol := "b.expiry_date"
	if f.SortBy == "quantity" {
		sortCol = "b.quantity"
	}
	dir := "ASC"
	if strings.EqualFold(f.SortDir, "desc") {
		dir = "DESC"
	}
	dataArgs := append(append([]any{}, args...), f.PageSize, f.Offset())
	rows, err := s.q.QueryContext(ctx, "SELECT "+batchDetailCols+" FROM "+batchFrom+" WHERE "+where+" ORDER BY "+sortCol+" "+dir+", b.id ASC LIMIT ? OFFSET ?", dataArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]*model.BatchDetail, 0)
	for rows.Next() {
		d, err := scanBatchDetail(rows.Scan)
		if err != nil {
			return nil, 0, err
		}
		d.Status = model.ComputeBatchStatus(d.Quantity, d.ExpiryDate, f.Today, f.TodayPlus7)
		out = append(out, d)
	}
	return out, total, rows.Err()
}
func applyStatusFilter(st model.BatchStatus, today, todayPlus7 string, args *[]any) string {
	switch st {
	case model.StatusNormal:
		*args = append(*args, todayPlus7)
		return " AND b.quantity>0 AND b.expiry_date>?"
	case model.StatusExpiring:
		*args = append(*args, today, todayPlus7)
		return " AND b.quantity>0 AND b.expiry_date>=? AND b.expiry_date<=?"
	case model.StatusExpired:
		*args = append(*args, today)
		return " AND b.quantity>0 AND b.expiry_date<?"
	case model.StatusDepleted:
		return " AND b.quantity<=0"
	default:
		return ""
	}
}
func (s *Store) ListAvailableBatches(ctx context.Context, productID int64, locationID *int64, today string) ([]*model.Batch, error) {
	q := "SELECT id, product_id, batch_no, location_id, supplier_id, quantity, production_date, expiry_date, created_at, updated_at, deleted_at FROM batches WHERE product_id=? AND quantity>0 AND deleted_at IS NULL AND expiry_date>=?"
	args := []any{productID, today}
	if locationID != nil {
		q += " AND location_id=?"
		args = append(args, *locationID)
	}
	q += " ORDER BY expiry_date ASC, production_date ASC, id ASC" + s.lockSuffix()
	rows, err := s.q.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]*model.Batch, 0)
	for rows.Next() {
		b, err := scanBatch(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}
func (s *Store) SetBatchQuantity(ctx context.Context, id int64, qty int, updated string) error {
	res, err := s.q.ExecContext(ctx, "UPDATE batches SET quantity=?, updated_at=? WHERE id=? AND deleted_at IS NULL", qty, updated, id)
	return assertOne(res, err, "batch")
}
func (s *Store) UpdateBatch(ctx context.Context, b *model.Batch) error {
	res, err := s.q.ExecContext(ctx, "UPDATE batches SET batch_no=?, location_id=?, supplier_id=?, production_date=?, expiry_date=?, updated_at=? WHERE id=? AND deleted_at IS NULL",
		b.BatchNo, b.LocationID, nullableInt64(b.SupplierID), b.ProductionDate, b.ExpiryDate, b.UpdatedAt, b.ID)
	return assertOne(res, err, "batch")
}
func (s *Store) SoftDeleteBatch(ctx context.Context, id int64, ts string) error {
	res, err := s.q.ExecContext(ctx, "UPDATE batches SET deleted_at=?, updated_at=? WHERE id=? AND deleted_at IS NULL AND quantity<=0", ts, ts, id)
	return assertOne(res, err, "batch")
}
func (s *Store) CreateFlow(ctx context.Context, f *model.Flow) error {
	res, err := s.q.ExecContext(ctx, "INSERT INTO flows (batch_id, product_id, flow_type, quantity, balance_after, reason, operator, ref_no, created_at) VALUES (?,?,?,?,?,?,?,?,?)",
		f.BatchID, f.ProductID, f.FlowType, f.Quantity, f.BalanceAfter, f.Reason, f.Operator, f.RefNo, f.CreatedAt)
	return setID(res, err, &f.ID)
}
func (s *Store) ListFlows(ctx context.Context, f model.FlowFilter) ([]*model.Flow, int64, error) {
	f.PageQuery = normalizePage(f.PageQuery)
	where, args := "1=1", []any{}
	if f.BatchID != nil {
		where += " AND batch_id=?"
		args = append(args, *f.BatchID)
	}
	if f.ProductID != nil {
		where += " AND product_id=?"
		args = append(args, *f.ProductID)
	}
	if f.FlowType != "" {
		where += " AND flow_type=?"
		args = append(args, f.FlowType)
	}
	if f.RefNo != "" {
		where += " AND ref_no=?"
		args = append(args, f.RefNo)
	}
	if f.DateFrom != "" {
		where += " AND created_at>=?"
		args = append(args, f.DateFrom)
	}
	if f.DateTo != "" {
		where += " AND created_at<=?"
		args = append(args, f.DateTo)
	}
	var total int64
	if err := s.q.QueryRowContext(ctx, "SELECT COUNT(*) FROM flows WHERE "+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	dataArgs := append(append([]any{}, args...), f.PageSize, f.Offset())
	rows, err := s.q.QueryContext(ctx, "SELECT id, batch_id, product_id, flow_type, quantity, balance_after, reason, operator, ref_no, created_at FROM flows WHERE "+where+" ORDER BY id DESC LIMIT ? OFFSET ?", dataArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]*model.Flow, 0)
	for rows.Next() {
		fl, err := scanFlow(rows.Scan)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, fl)
	}
	return out, total, rows.Err()
}
func (s *Store) CreateAudit(ctx context.Context, a *model.AuditLog) error {
	res, err := s.q.ExecContext(ctx, "INSERT INTO audit_logs (entity_type, entity_id, action, field, old_value, new_value, operator, created_at) VALUES (?,?,?,?,?,?,?,?)",
		a.EntityType, a.EntityID, a.Action, a.Field, a.OldValue, a.NewValue, a.Operator, a.CreatedAt)
	return setID(res, err, &a.ID)
}
func (s *Store) ListAudit(ctx context.Context, entityType string, entityID int64) ([]*model.AuditLog, error) {
	rows, err := s.q.QueryContext(ctx, "SELECT id, entity_type, entity_id, action, field, old_value, new_value, operator, created_at FROM audit_logs WHERE entity_type=? AND entity_id=? ORDER BY id ASC", entityType, entityID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]*model.AuditLog, 0)
	for rows.Next() {
		a, err := scanAudit(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

const countTaskCols = "id, task_no, location_id, snapshot_at, operator, status, created_at, updated_at, submitted_at, voided_at"
const countItemCols = "id, task_id, batch_id, product_id, batch_no, book_quantity, actual_quantity, difference, remark, created_at, updated_at"

func (s *Store) ListLocationBatches(ctx context.Context, locationID int64) ([]*model.Batch, error) {
	rows, err := s.q.QueryContext(ctx, "SELECT id, product_id, batch_no, location_id, supplier_id, quantity, production_date, expiry_date, created_at, updated_at, deleted_at FROM batches WHERE location_id=? AND deleted_at IS NULL ORDER BY id", locationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]*model.Batch, 0)
	for rows.Next() {
		b, err := scanBatch(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}
func (s *Store) CreateCountTask(ctx context.Context, task *model.InventoryCountTask) error {
	res, err := s.q.ExecContext(ctx, "INSERT INTO inventory_count_tasks (task_no, location_id, snapshot_at, operator, status, created_at, updated_at) VALUES (?,?,?,?,?,?,?)",
		task.TaskNo, task.LocationID, task.SnapshotAt, task.Operator, task.Status, task.CreatedAt, task.UpdatedAt)
	return setID(res, err, &task.ID)
}

// NextCountTaskSeq returns the next sequence number for a count task created on
// the given date, derived from the highest existing count task suffix for that
// date so the task number survives process restarts. Existing suffixes may have
// gaps or reflect a counter shared with flow ref numbers (which live in a
// separate table and are not consulted here); malformed suffixes are ignored.
func (s *Store) NextCountTaskSeq(ctx context.Context, date string) (int64, error) {
	prefix := "COUNT-" + date + "-"
	rows, err := s.q.QueryContext(ctx, "SELECT task_no FROM inventory_count_tasks WHERE task_no LIKE ?", prefix+"%")
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	var maxSeq int64
	for rows.Next() {
		var no string
		if err := rows.Scan(&no); err != nil {
			return 0, err
		}
		n, perr := strconv.ParseInt(strings.TrimPrefix(no, prefix), 10, 64)
		if perr != nil {
			continue
		}
		if n > maxSeq {
			maxSeq = n
		}
	}
	return maxSeq + 1, rows.Err()
}
func (s *Store) CreateCountItem(ctx context.Context, item *model.InventoryCountItem) error {
	res, err := s.q.ExecContext(ctx, "INSERT INTO inventory_count_items (task_id, batch_id, product_id, batch_no, book_quantity, actual_quantity, difference, remark, created_at, updated_at) VALUES (?,?,?,?,?,NULL,NULL,?,?,?)",
		item.TaskID, item.BatchID, item.ProductID, item.BatchNo, item.BookQuantity, item.Remark, item.CreatedAt, item.UpdatedAt)
	return setID(res, err, &item.ID)
}
func (s *Store) GetCountTask(ctx context.Context, id int64) (*model.InventoryCountTask, error) {
	return scanCountTask(s.q.QueryRowContext(ctx, "SELECT "+countTaskCols+" FROM inventory_count_tasks WHERE id=?", id).Scan)
}
func (s *Store) GetCountTaskForUpdate(ctx context.Context, id int64) (*model.InventoryCountTask, error) {
	return scanCountTask(s.q.QueryRowContext(ctx, "SELECT "+countTaskCols+" FROM inventory_count_tasks WHERE id=?"+s.lockSuffix(), id).Scan)
}
func (s *Store) ListCountItems(ctx context.Context, taskID int64) ([]*model.InventoryCountItem, error) {
	rows, err := s.q.QueryContext(ctx, "SELECT "+countItemCols+" FROM inventory_count_items WHERE task_id=? ORDER BY id", taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]*model.InventoryCountItem, 0)
	for rows.Next() {
		item, err := scanCountItem(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}
func (s *Store) GetCountItem(ctx context.Context, taskID, itemID int64) (*model.InventoryCountItem, error) {
	return scanCountItem(s.q.QueryRowContext(ctx, "SELECT "+countItemCols+" FROM inventory_count_items WHERE id=? AND task_id=?", itemID, taskID).Scan)
}
func (s *Store) SetCountItemActual(ctx context.Context, taskID, itemID int64, actual int, remark, updated string) error {
	res, err := s.q.ExecContext(ctx, "UPDATE inventory_count_items SET actual_quantity=?, remark=?, updated_at=? WHERE id=? AND task_id=?", actual, remark, updated, itemID, taskID)
	return assertOne(res, err, "inventory_count_item")
}
func (s *Store) SetCountItemDifference(ctx context.Context, itemID int64, difference int, updated string) error {
	res, err := s.q.ExecContext(ctx, "UPDATE inventory_count_items SET difference=?, updated_at=? WHERE id=?", difference, updated, itemID)
	return assertOne(res, err, "inventory_count_item")
}
func (s *Store) UpdateCountTaskStatus(ctx context.Context, id int64, status model.CountStatus, ts string) error {
	column := "submitted_at"
	if status == model.CountVoided {
		column = "voided_at"
	} else if status != model.CountSubmitted {
		return model.ErrConflict("invalid count task status")
	}
	res, err := s.q.ExecContext(ctx, "UPDATE inventory_count_tasks SET status=?, "+column+"=?, updated_at=? WHERE id=? AND status=?", status, ts, ts, id, model.CountPending)
	return assertOne(res, err, "inventory_count_task")
}
func (s *Store) GetCountDetail(ctx context.Context, id int64) (*model.InventoryCountDetail, error) {
	var d model.InventoryCountDetail
	var submitted, voided sql.NullString
	err := s.q.QueryRowContext(ctx, "SELECT t."+strings.ReplaceAll(countTaskCols, ", ", ", t.")+", l.code, l.name FROM inventory_count_tasks t LEFT JOIN locations l ON l.id=t.location_id WHERE t.id=?", id).Scan(
		&d.ID, &d.TaskNo, &d.LocationID, &d.SnapshotAt, &d.Operator, &d.Status, &d.CreatedAt, &d.UpdatedAt, &submitted, &voided, &d.LocationCode, &d.LocationName)
	if err != nil {
		return nil, err
	}
	if submitted.Valid {
		d.SubmittedAt = &submitted.String
	}
	if voided.Valid {
		d.VoidedAt = &voided.String
	}
	d.Items, err = s.ListCountItems(ctx, id)
	return &d, err
}
func (s *Store) ListCountTasks(ctx context.Context, f model.InventoryCountFilter) ([]*model.InventoryCountDetail, int64, error) {
	f.PageQuery = normalizePage(f.PageQuery)
	where, args := "1=1", []any{}
	if f.LocationID != nil {
		where += " AND t.location_id=?"
		args = append(args, *f.LocationID)
	}
	if f.Status != "" {
		where += " AND t.status=?"
		args = append(args, f.Status)
	}
	if f.DateFrom != "" {
		where += " AND t.snapshot_at>=?"
		args = append(args, f.DateFrom)
	}
	if f.DateTo != "" {
		where += " AND t.snapshot_at<=?"
		args = append(args, f.DateTo)
	}
	var total int64
	if err := s.q.QueryRowContext(ctx, "SELECT COUNT(*) FROM inventory_count_tasks t WHERE "+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	dataArgs := append(append([]any{}, args...), f.PageSize, f.Offset())
	rows, err := s.q.QueryContext(ctx, "SELECT t."+strings.ReplaceAll(countTaskCols, ", ", ", t.")+", l.code, l.name FROM inventory_count_tasks t LEFT JOIN locations l ON l.id=t.location_id WHERE "+where+" ORDER BY t.id DESC LIMIT ? OFFSET ?", dataArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]*model.InventoryCountDetail, 0)
	for rows.Next() {
		var d model.InventoryCountDetail
		var submitted, voided sql.NullString
		if err := rows.Scan(&d.ID, &d.TaskNo, &d.LocationID, &d.SnapshotAt, &d.Operator, &d.Status, &d.CreatedAt, &d.UpdatedAt, &submitted, &voided, &d.LocationCode, &d.LocationName); err != nil {
			return nil, 0, err
		}
		if submitted.Valid {
			d.SubmittedAt = &submitted.String
		}
		if voided.Valid {
			d.VoidedAt = &voided.String
		}
		out = append(out, &d)
	}
	return out, total, rows.Err()
}
func (s *Store) CountDifferenceSummary(ctx context.Context, locationID *int64, from, to string) ([]*model.InventoryCountDifferenceSummary, error) {
	dateExpr := "date(t.snapshot_at)"
	if s.driver == "mysql" {
		dateExpr = "DATE(t.snapshot_at)"
	}
	where, args := "t.status=?", []any{model.CountSubmitted}
	if locationID != nil {
		where += " AND t.location_id=?"
		args = append(args, *locationID)
	}
	if from != "" {
		where += " AND t.snapshot_at>=?"
		args = append(args, from)
	}
	if to != "" {
		where += " AND t.snapshot_at<=?"
		args = append(args, to)
	}
	q := "SELECT t.location_id,l.code,l.name," + dateExpr + ",COUNT(DISTINCT t.id)," +
		"COALESCE(SUM(CASE WHEN i.difference>0 THEN i.difference ELSE 0 END),0)," +
		"COALESCE(SUM(CASE WHEN i.difference<0 THEN -i.difference ELSE 0 END),0),COALESCE(SUM(i.difference),0) " +
		"FROM inventory_count_tasks t JOIN inventory_count_items i ON i.task_id=t.id LEFT JOIN locations l ON l.id=t.location_id WHERE " + where +
		" GROUP BY t.location_id,l.code,l.name," + dateExpr + " ORDER BY " + dateExpr + " DESC,t.location_id"
	rows, err := s.q.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]*model.InventoryCountDifferenceSummary, 0)
	for rows.Next() {
		var v model.InventoryCountDifferenceSummary
		if err := rows.Scan(&v.LocationID, &v.LocationCode, &v.LocationName, &v.CountDate, &v.TaskCount, &v.GainQuantity, &v.LossQuantity, &v.NetDifference); err != nil {
			return nil, err
		}
		out = append(out, &v)
	}
	return out, rows.Err()
}
func (s *Store) ExpiringSoon(ctx context.Context, today, upto string) ([]*model.BatchDetail, error) {
	return s.reportBatches(ctx, "b.deleted_at IS NULL AND b.quantity>0 AND b.expiry_date>=? AND b.expiry_date<=? ORDER BY b.expiry_date ASC, b.id ASC", today, upto, today, upto)
}
func (s *Store) ExpiredNonZero(ctx context.Context, today string) ([]*model.BatchDetail, error) {
	return s.reportBatches(ctx, "b.deleted_at IS NULL AND b.quantity>0 AND b.expiry_date<? ORDER BY b.expiry_date ASC, b.id ASC", today, today, today)
}
func (s *Store) reportBatches(ctx context.Context, where string, args ...any) ([]*model.BatchDetail, error) {
	rows, err := s.q.QueryContext(ctx, "SELECT "+batchDetailCols+" FROM "+batchFrom+" WHERE "+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]*model.BatchDetail, 0)
	for rows.Next() {
		d, err := scanBatchDetail(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}
func (s *Store) CategorySummary(ctx context.Context) ([]*model.CategorySummary, error) {
	q := "SELECT c.id, c.name, COUNT(DISTINCT p.id), COUNT(b.id), COALESCE(SUM(b.quantity),0) " +
		"FROM categories c " +
		"LEFT JOIN products p ON p.category_id=c.id AND p.deleted_at IS NULL " +
		"LEFT JOIN batches b ON b.product_id=p.id AND b.deleted_at IS NULL " +
		"WHERE c.deleted_at IS NULL GROUP BY c.id, c.name ORDER BY c.id ASC"
	rows, err := s.q.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]*model.CategorySummary, 0)
	for rows.Next() {
		var r model.CategorySummary
		if err := rows.Scan(&r.CategoryID, &r.CategoryName, &r.ProductCount, &r.BatchCount, &r.TotalQuantity); err != nil {
			return nil, err
		}
		out = append(out, &r)
	}
	return out, rows.Err()
}
func (s *Store) SupplierRanking(ctx context.Context, from, to string, limit int) ([]*model.SupplierRank, error) {
	q := "SELECT su.id, su.name, COALESCE(SUM(f.quantity),0), COUNT(f.id) " +
		"FROM suppliers su " +
		"LEFT JOIN batches b ON b.supplier_id=su.id " +
		"LEFT JOIN flows f ON f.batch_id=b.id AND f.flow_type='inbound'"
	args := []any{}
	if from != "" {
		q += " AND f.created_at>=?"
		args = append(args, from)
	}
	if to != "" {
		q += " AND f.created_at<=?"
		args = append(args, to)
	}
	q += " WHERE su.deleted_at IS NULL GROUP BY su.id, su.name ORDER BY COALESCE(SUM(f.quantity),0) DESC, su.id ASC"
	if limit > 0 {
		q += " LIMIT ?"
		args = append(args, limit)
	}
	rows, err := s.q.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]*model.SupplierRank, 0)
	for rows.Next() {
		var r model.SupplierRank
		if err := rows.Scan(&r.SupplierID, &r.SupplierName, &r.InboundQuantity, &r.InboundCount); err != nil {
			return nil, err
		}
		out = append(out, &r)
	}
	return out, rows.Err()
}
func softWhere(col, keyword string) (string, []any) {
	where, args := "deleted_at IS NULL", []any{}
	if kw := strings.TrimSpace(keyword); kw != "" {
		where += " AND " + col + " LIKE ?"
		args = append(args, "%"+kw+"%")
	}
	return where, args
}
func softWhere2(col1, col2, keyword string) (string, []any) {
	where, args := "deleted_at IS NULL", []any{}
	if kw := strings.TrimSpace(keyword); kw != "" {
		where += " AND (" + col1 + " LIKE ? OR " + col2 + " LIKE ?)"
		args = append(args, "%"+kw+"%", "%"+kw+"%")
	}
	return where, args
}
func nullableInt64(p *int64) any {
	if p == nil {
		return nil
	}
	return *p
}
func normalizePage(pq model.PageQuery) model.PageQuery {
	if pq.Page < 1 {
		pq.Page = 1
	}
	if pq.PageSize < 1 || pq.PageSize > 500 {
		pq.PageSize = 20
	}
	return pq
}
func setID(res sql.Result, err error, id *int64) error {
	if err != nil {
		return err
	}
	n, err := res.LastInsertId()
	if err != nil {
		return err
	}
	*id = n
	return nil
}
func assertOne(res sql.Result, err error, entity string) error {
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return model.ErrNotFound(entity, 0)
	}
	return nil
}
func existsCount(scan func(...any) error) (bool, error) {
	var n int64
	if err := scan(&n); err != nil {
		return false, err
	}
	return n > 0, nil
}
