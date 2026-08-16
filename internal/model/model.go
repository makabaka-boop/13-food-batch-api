package model

import "strings"

type Unit string

const (
	UnitPiece  Unit = "个"
	UnitBox    Unit = "箱"
	UnitBottle Unit = "瓶"
	UnitBag    Unit = "袋"
	UnitPack   Unit = "盒"
	UnitKg     Unit = "千克"
	UnitGram   Unit = "克"
	UnitLiter  Unit = "升"
)

var AllowedUnits = []Unit{UnitPiece, UnitBox, UnitBottle, UnitBag, UnitPack, UnitKg, UnitGram, UnitLiter}

func IsValidUnit(u Unit) bool {
	for _, a := range AllowedUnits {
		if a == u {
			return true
		}
	}
	return false
}

type FlowType string

const (
	FlowInbound        FlowType = "inbound"    // 入库
	FlowOutbound       FlowType = "outbound"   // 出库
	FlowSpoilage       FlowType = "spoilage"   // 报损
	FlowAdjustIn       FlowType = "adjust_in"  // 盘盈
	FlowAdjustOut      FlowType = "adjust_out" // 盘亏
	FlowSupplierReturn FlowType = "supplier_return"
)

func (f FlowType) IsOutflow() bool {
	return f == FlowOutbound || f == FlowSpoilage || f == FlowAdjustOut || f == FlowSupplierReturn
}

type BatchStatus string

const (
	StatusNormal   BatchStatus = "normal"   // 有库存且未临期
	StatusExpiring BatchStatus = "expiring" // 有库存且7日内到期
	StatusExpired  BatchStatus = "expired"  // 有库存且已过期
	StatusDepleted BatchStatus = "depleted" // 已清空
)

type AuditAction string

const (
	AuditCreate  AuditAction = "create"
	AuditUpdate  AuditAction = "update"
	AuditDelete  AuditAction = "delete"
	AuditConfirm AuditAction = "confirm"
	AuditCancel  AuditAction = "cancel"
)

type Category struct {
	ID          int64   `json:"id"`
	Name        string  `json:"name"`
	Description string  `json:"description"`
	CreatedAt   string  `json:"created_at"`
	UpdatedAt   string  `json:"updated_at"`
	DeletedAt   *string `json:"deleted_at,omitempty"`
}
type Supplier struct {
	ID        int64   `json:"id"`
	Name      string  `json:"name"`
	Contact   string  `json:"contact"`
	Phone     string  `json:"phone"`
	Address   string  `json:"address"`
	CreatedAt string  `json:"created_at"`
	UpdatedAt string  `json:"updated_at"`
	DeletedAt *string `json:"deleted_at,omitempty"`
}
type Location struct {
	ID          int64   `json:"id"`
	Code        string  `json:"code"`
	Name        string  `json:"name"`
	Description string  `json:"description"`
	CreatedAt   string  `json:"created_at"`
	UpdatedAt   string  `json:"updated_at"`
	DeletedAt   *string `json:"deleted_at,omitempty"`
}
type Product struct {
	ID         int64   `json:"id"`
	Code       string  `json:"code"`
	Name       string  `json:"name"`
	CategoryID int64   `json:"category_id"`
	SupplierID *int64  `json:"supplier_id,omitempty"`
	Unit       Unit    `json:"unit"`
	Spec       string  `json:"spec"`
	CreatedAt  string  `json:"created_at"`
	UpdatedAt  string  `json:"updated_at"`
	DeletedAt  *string `json:"deleted_at,omitempty"`
}
type Batch struct {
	ID             int64       `json:"id"`
	ProductID      int64       `json:"product_id"`
	BatchNo        string      `json:"batch_no"`
	LocationID     int64       `json:"location_id"`
	SupplierID     *int64      `json:"supplier_id,omitempty"`
	Quantity       int         `json:"quantity"`
	ProductionDate string      `json:"production_date"`
	ExpiryDate     string      `json:"expiry_date"`
	Status         BatchStatus `json:"status"`
	CreatedAt      string      `json:"created_at"`
	UpdatedAt      string      `json:"updated_at"`
	DeletedAt      *string     `json:"deleted_at,omitempty"`
}
type Flow struct {
	ID           int64    `json:"id"`
	BatchID      int64    `json:"batch_id"`
	ProductID    int64    `json:"product_id"`
	FlowType     FlowType `json:"flow_type"`
	Quantity     int      `json:"quantity"`
	BalanceAfter int      `json:"balance_after"`
	Reason       string   `json:"reason"`
	Operator     string   `json:"operator"`
	RefNo        string   `json:"ref_no"`
	CreatedAt    string   `json:"created_at"`
}
type AuditLog struct {
	ID         int64  `json:"id"`
	EntityType string `json:"entity_type"`
	EntityID   int64  `json:"entity_id"`
	Action     string `json:"action"`
	Field      string `json:"field"`
	OldValue   string `json:"old_value"`
	NewValue   string `json:"new_value"`
	Operator   string `json:"operator"`
	CreatedAt  string `json:"created_at"`
}
type BatchDetail struct {
	Batch
	ProductCode  string `json:"product_code"`
	ProductName  string `json:"product_name"`
	CategoryName string `json:"category_name"`
	LocationName string `json:"location_name"`
	SupplierName string `json:"supplier_name,omitempty"`
}
type CategorySummary struct {
	CategoryID    int64  `json:"category_id"`
	CategoryName  string `json:"category_name"`
	ProductCount  int64  `json:"product_count"`
	BatchCount    int64  `json:"batch_count"`
	TotalQuantity int64  `json:"total_quantity"`
}
type SupplierRank struct {
	SupplierID      int64  `json:"supplier_id"`
	SupplierName    string `json:"supplier_name"`
	InboundQuantity int64  `json:"inbound_quantity"`
	InboundCount    int64  `json:"inbound_count"`
}
type SupplierReturnStatus string

const (
	SupplierReturnPending   SupplierReturnStatus = "pending"
	SupplierReturnConfirmed SupplierReturnStatus = "confirmed"
	SupplierReturnCancelled SupplierReturnStatus = "cancelled"
)

type SupplierReturn struct {
	ID               int64                `json:"id"`
	ReturnNo         string               `json:"return_no"`
	ExternalReturnNo string               `json:"external_return_no"`
	SupplierID       int64                `json:"supplier_id"`
	BatchID          int64                `json:"batch_id"`
	Quantity         int                  `json:"quantity"`
	Reason           string               `json:"reason"`
	ExpiredNote      string               `json:"expired_note"`
	Operator         string               `json:"operator"`
	Status           SupplierReturnStatus `json:"status"`
	CreatedAt        string               `json:"created_at"`
	UpdatedAt        string               `json:"updated_at"`
	ConfirmedAt      *string              `json:"confirmed_at,omitempty"`
	CancelledAt      *string              `json:"cancelled_at,omitempty"`
}
type SupplierReturnDetail struct {
	SupplierReturn
	SupplierName string `json:"supplier_name"`
	BatchNo      string `json:"batch_no"`
	ProductID    int64  `json:"product_id"`
	ProductCode  string `json:"product_code"`
	ProductName  string `json:"product_name"`
}
type CreateSupplierReturnInput struct {
	ExternalReturnNo string `json:"external_return_no"`
	SupplierID       int64  `json:"supplier_id"`
	BatchID          int64  `json:"batch_id"`
	Quantity         int    `json:"quantity"`
	Reason           string `json:"reason"`
	ExpiredNote      string `json:"expired_note"`
	Operator         string `json:"operator"`
}
type UpdateSupplierReturnInput struct {
	ExternalReturnNo *string `json:"external_return_no,omitempty"`
	SupplierID       *int64  `json:"supplier_id,omitempty"`
	BatchID          *int64  `json:"batch_id,omitempty"`
	Quantity         *int    `json:"quantity,omitempty"`
	Reason           *string `json:"reason,omitempty"`
	ExpiredNote      *string `json:"expired_note,omitempty"`
	Operator         *string `json:"operator,omitempty"`
}
type SupplierReturnFilter struct {
	PageQuery
	Keyword    string
	SupplierID *int64
	BatchID    *int64
	Status     SupplierReturnStatus
	DateFrom   string
	DateTo     string
}
type SupplierReturnRank struct {
	SupplierID     int64  `json:"supplier_id"`
	SupplierName   string `json:"supplier_name"`
	ReturnQuantity int64  `json:"return_quantity"`
	ReturnCount    int64  `json:"return_count"`
}

func ComputeBatchStatus(qty int, expiry, today, todayPlus7 string) BatchStatus {
	switch {
	case qty <= 0:
		return StatusDepleted
	case expiry < today:
		return StatusExpired
	case expiry <= todayPlus7:
		return StatusExpiring
	default:
		return StatusNormal
	}
}

type CreateCategoryInput struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}
type UpdateCategoryInput struct {
	Name        *string `json:"name,omitempty"`
	Description *string `json:"description,omitempty"`
}
type CreateSupplierInput struct {
	Name    string `json:"name"`
	Contact string `json:"contact"`
	Phone   string `json:"phone"`
	Address string `json:"address"`
}
type UpdateSupplierInput struct {
	Name    *string `json:"name,omitempty"`
	Contact *string `json:"contact,omitempty"`
	Phone   *string `json:"phone,omitempty"`
	Address *string `json:"address,omitempty"`
}
type CreateLocationInput struct {
	Code        string `json:"code"`
	Name        string `json:"name"`
	Description string `json:"description"`
}
type UpdateLocationInput struct {
	Code        *string `json:"code,omitempty"`
	Name        *string `json:"name,omitempty"`
	Description *string `json:"description,omitempty"`
}
type CreateProductInput struct {
	Code       string `json:"code"`
	Name       string `json:"name"`
	CategoryID int64  `json:"category_id"`
	SupplierID *int64 `json:"supplier_id,omitempty"`
	Unit       Unit   `json:"unit"`
	Spec       string `json:"spec"`
}
type UpdateProductInput struct {
	Code       *string `json:"code,omitempty"`
	Name       *string `json:"name,omitempty"`
	CategoryID *int64  `json:"category_id,omitempty"`
	SupplierID *int64  `json:"supplier_id,omitempty"`
	Unit       *Unit   `json:"unit,omitempty"`
	Spec       *string `json:"spec,omitempty"`
}
type UpdateBatchInput struct {
	BatchNo        *string `json:"batch_no,omitempty"`
	LocationID     *int64  `json:"location_id,omitempty"`
	SupplierID     *int64  `json:"supplier_id,omitempty"`
	ProductionDate *string `json:"production_date,omitempty"`
	ExpiryDate     *string `json:"expiry_date,omitempty"`
}
type InboundInput struct {
	ProductID      int64  `json:"product_id"`
	BatchNo        string `json:"batch_no"`
	LocationID     int64  `json:"location_id"`
	SupplierID     *int64 `json:"supplier_id,omitempty"`
	Quantity       int    `json:"quantity"`
	ProductionDate string `json:"production_date"`
	ExpiryDate     string `json:"expiry_date"`
	Operator       string `json:"operator"`
	Reason         string `json:"reason"`
}
type OutboundInput struct {
	ProductID  int64  `json:"product_id"`
	LocationID *int64 `json:"location_id,omitempty"`
	Quantity   int    `json:"quantity"`
	Reason     string `json:"reason"`
	Operator   string `json:"operator"`
}
type AdjustInput struct {
	BatchID  int64  `json:"batch_id"`
	Delta    int    `json:"delta"` // positive = 盘盈, negative = 盘亏
	Reason   string `json:"reason"`
	Operator string `json:"operator"`
}
type SpoilageInput struct {
	BatchID  int64  `json:"batch_id"`
	Quantity int    `json:"quantity"`
	Reason   string `json:"reason"`
	Operator string `json:"operator"`
}
type OutboundItem struct {
	BatchID      int64  `json:"batch_id"`
	BatchNo      string `json:"batch_no"`
	Quantity     int    `json:"quantity"`
	BalanceAfter int    `json:"balance_after"`
	ExpiryDate   string `json:"expiry_date"`
}
type OutboundResult struct {
	RefNo         string         `json:"ref_no"`
	ProductID     int64          `json:"product_id"`
	TotalQuantity int            `json:"total_quantity"`
	Items         []OutboundItem `json:"items"`
	Operator      string         `json:"operator"`
}
type PageQuery struct {
	Page     int // 1-based
	PageSize int
}

func (p PageQuery) Offset() int {
	if p.Page < 1 {
		p.Page = 1
	}
	return (p.Page - 1) * p.PageSize
}

type ListResult[T any] struct {
	Items []T   `json:"items"`
	Total int64 `json:"total"`
	Page  int   `json:"page"`
	Size  int   `json:"page_size"`
}
type BatchFilter struct {
	PageQuery
	Keyword    string // product name/code keyword
	CategoryID *int64
	SupplierID *int64
	LocationID *int64
	Status     BatchStatus // "" = all
	ProdFrom   string      // production_date >=
	ProdTo     string      // production_date <=
	ExpiryFrom string      // expiry_date >=
	ExpiryTo   string      // expiry_date <=
	SortBy     string      // expiry_date | quantity
	SortDir    string      // asc | desc
	Today      string
	TodayPlus7 string
}
type FlowFilter struct {
	PageQuery
	BatchID   *int64
	ProductID *int64
	FlowType  FlowType
	RefNo     string
	DateFrom  string
	DateTo    string
}
type ErrorCode string

const (
	CodeInvalid           ErrorCode = "INVALID_INPUT"          // 400
	CodeNotFound          ErrorCode = "NOT_FOUND"              // 404
	CodeConflict          ErrorCode = "CONFLICT"               // 409
	CodeInsufficientStock ErrorCode = "INSUFFICIENT_STOCK"     // 409
	CodeExpiredBatch      ErrorCode = "EXPIRED_BATCH"          // 409
	CodeNotEmpty          ErrorCode = "NOT_EMPTY"              // 409
	CodeReturnLocked      ErrorCode = "SUPPLIER_RETURN_LOCKED" // 409
	CodeInternal          ErrorCode = "INTERNAL_ERROR"         // 500
)

type BizError struct {
	Code    ErrorCode
	Message string
	Details map[string]any
}

func (e *BizError) Error() string { return e.Message }
func NewBizError(code ErrorCode, msg string, details map[string]any) *BizError {
	return &BizError{Code: code, Message: msg, Details: details}
}
func ErrInvalid(msg string, details map[string]any) *BizError {
	return NewBizError(CodeInvalid, msg, details)
}
func ErrNotFound(entity string, id int64) *BizError {
	return NewBizError(CodeNotFound, entity+" not found", map[string]any{"id": id})
}
func ErrConflict(msg string) *BizError {
	return NewBizError(CodeConflict, msg, nil)
}
func Normalize(s string) string { return strings.TrimSpace(s) }
