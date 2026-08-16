package server

import (
	"context"
	"foodbatch/internal/model"
	"foodbatch/internal/service"
	"net/http"
)

type Handler struct {
	svc *service.Service
}

func NewHandler(svc *service.Service) *Handler { return &Handler{svc: svc} }
func createHandler[In any, Out any](fn func(context.Context, In, string) (Out, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in In
		if !readJSON(w, r, &in) {
			return
		}
		out, err := fn(r.Context(), in, operator(r))
		if err != nil {
			writeError(w, logger, err)
			return
		}
		writeOKCreated(w, out)
	}
}
func getHandler[Out any](fn func(context.Context, int64) (Out, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseID(w, r, "id")
		if !ok {
			return
		}
		out, err := fn(r.Context(), id)
		if err != nil {
			writeError(w, logger, err)
			return
		}
		writeOK(w, out)
	}
}
func updateHandler[In any, Out any](fn func(context.Context, int64, In, string) (Out, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseID(w, r, "id")
		if !ok {
			return
		}
		var in In
		if !readJSON(w, r, &in) {
			return
		}
		out, err := fn(r.Context(), id, in, operator(r))
		if err != nil {
			writeError(w, logger, err)
			return
		}
		writeOK(w, out)
	}
}
func deleteHandler(fn func(context.Context, int64, string) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseID(w, r, "id")
		if !ok {
			return
		}
		if err := fn(r.Context(), id, operator(r)); err != nil {
			writeError(w, logger, err)
			return
		}
		writeOK(w, map[string]any{"deleted": true, "id": id})
	}
}
func listSimple[Out any](fn func(context.Context, model.PageQuery, string) ([]Out, int64, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		page, size := parsePage(r)
		items, total, err := fn(r.Context(), model.PageQuery{Page: page, PageSize: size}, r.URL.Query().Get("keyword"))
		if err != nil {
			writeError(w, logger, err)
			return
		}
		writePaged(w, items, total, page, size)
	}
}
func (h *Handler) ListProducts(w http.ResponseWriter, r *http.Request) {
	page, size := parsePage(r)
	items, total, err := h.svc.ListProducts(r.Context(),
		model.PageQuery{Page: page, PageSize: size},
		r.URL.Query().Get("keyword"),
		queryInt64Ptr(r, "category_id"),
		queryInt64Ptr(r, "supplier_id"))
	if err != nil {
		writeError(w, logger, err)
		return
	}
	writePaged(w, items, total, page, size)
}
func (h *Handler) ListBatches(w http.ResponseWriter, r *http.Request) {
	page, size := parsePage(r)
	q := r.URL.Query()
	f := model.BatchFilter{
		PageQuery:  model.PageQuery{Page: page, PageSize: size},
		Keyword:    q.Get("keyword"),
		CategoryID: queryInt64Ptr(r, "category_id"),
		SupplierID: queryInt64Ptr(r, "supplier_id"),
		LocationID: queryInt64Ptr(r, "location_id"),
		Status:     model.BatchStatus(q.Get("status")),
		ProdFrom:   q.Get("prod_from"),
		ProdTo:     q.Get("prod_to"),
		ExpiryFrom: q.Get("expiry_from"),
		ExpiryTo:   q.Get("expiry_to"),
		SortBy:     q.Get("sort_by"),
		SortDir:    q.Get("sort_dir"),
	}
	items, total, err := h.svc.ListBatches(r.Context(), f)
	if err != nil {
		writeError(w, logger, err)
		return
	}
	writePaged(w, items, total, page, size)
}
func (h *Handler) Inbound(w http.ResponseWriter, r *http.Request) {
	var in model.InboundInput
	if !readJSON(w, r, &in) {
		return
	}
	b, err := h.svc.Inbound(r.Context(), in)
	if err != nil {
		writeError(w, logger, err)
		return
	}
	writeOKCreated(w, b)
}
func (h *Handler) Outbound(w http.ResponseWriter, r *http.Request) {
	var in model.OutboundInput
	if !readJSON(w, r, &in) {
		return
	}
	res, err := h.svc.Outbound(r.Context(), in)
	if err != nil {
		writeError(w, logger, err)
		return
	}
	writeOK(w, res)
}
func (h *Handler) Adjust(w http.ResponseWriter, r *http.Request) {
	var in model.AdjustInput
	if !readJSON(w, r, &in) {
		return
	}
	f, err := h.svc.Adjust(r.Context(), in)
	if err != nil {
		writeError(w, logger, err)
		return
	}
	writeOK(w, f)
}
func (h *Handler) Spoilage(w http.ResponseWriter, r *http.Request) {
	var in model.SpoilageInput
	if !readJSON(w, r, &in) {
		return
	}
	f, err := h.svc.Spoilage(r.Context(), in)
	if err != nil {
		writeError(w, logger, err)
		return
	}
	writeOK(w, f)
}
func (h *Handler) ListFlows(w http.ResponseWriter, r *http.Request) {
	page, size := parsePage(r)
	q := r.URL.Query()
	f := model.FlowFilter{
		PageQuery: model.PageQuery{Page: page, PageSize: size},
		BatchID:   queryInt64Ptr(r, "batch_id"),
		ProductID: queryInt64Ptr(r, "product_id"),
		FlowType:  model.FlowType(q.Get("flow_type")),
		RefNo:     q.Get("ref_no"),
		DateFrom:  q.Get("date_from"),
		DateTo:    q.Get("date_to"),
	}
	items, total, err := h.svc.ListFlows(r.Context(), f)
	if err != nil {
		writeError(w, logger, err)
		return
	}
	writePaged(w, items, total, page, size)
}
func (h *Handler) CreateInventoryCount(w http.ResponseWriter, r *http.Request) {
	var in model.CreateInventoryCountInput
	if !readJSON(w, r, &in) {
		return
	}
	if in.Operator == "" {
		in.Operator = operator(r)
	}
	task, err := h.svc.CreateInventoryCount(r.Context(), in)
	if err != nil {
		writeError(w, logger, err)
		return
	}
	writeOKCreated(w, task)
}
func (h *Handler) GetInventoryCount(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r, "id")
	if !ok {
		return
	}
	task, err := h.svc.GetInventoryCount(r.Context(), id)
	if err != nil {
		writeError(w, logger, err)
		return
	}
	writeOK(w, task)
}
func (h *Handler) ListInventoryCounts(w http.ResponseWriter, r *http.Request) {
	page, size := parsePage(r)
	q := r.URL.Query()
	items, total, err := h.svc.ListInventoryCounts(r.Context(), model.InventoryCountFilter{
		PageQuery: model.PageQuery{Page: page, PageSize: size}, LocationID: queryInt64Ptr(r, "location_id"),
		Status: model.CountStatus(q.Get("status")), DateFrom: q.Get("date_from"), DateTo: q.Get("date_to"),
	})
	if err != nil {
		writeError(w, logger, err)
		return
	}
	writePaged(w, items, total, page, size)
}
func (h *Handler) RecordInventoryCount(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r, "id")
	if !ok {
		return
	}
	itemID, ok := parseID(w, r, "item_id")
	if !ok {
		return
	}
	var in model.RecordInventoryCountInput
	if !readJSON(w, r, &in) {
		return
	}
	if in.Operator == "" {
		in.Operator = operator(r)
	}
	task, err := h.svc.RecordInventoryCount(r.Context(), id, itemID, in)
	if err != nil {
		writeError(w, logger, err)
		return
	}
	writeOK(w, task)
}
func (h *Handler) SubmitInventoryCount(w http.ResponseWriter, r *http.Request) {
	h.inventoryCountAction(w, r, h.svc.SubmitInventoryCount)
}
func (h *Handler) VoidInventoryCount(w http.ResponseWriter, r *http.Request) {
	h.inventoryCountAction(w, r, h.svc.VoidInventoryCount)
}
func (h *Handler) inventoryCountAction(w http.ResponseWriter, r *http.Request, fn func(context.Context, int64, string) (*model.InventoryCountDetail, error)) {
	id, ok := parseID(w, r, "id")
	if !ok {
		return
	}
	var body struct {
		Operator string `json:"operator"`
	}
	if !readOptionalJSON(w, r, &body) {
		return
	}
	if body.Operator == "" {
		body.Operator = operator(r)
	}
	task, err := fn(r.Context(), id, body.Operator)
	if err != nil {
		writeError(w, logger, err)
		return
	}
	writeOK(w, task)
}
func (h *Handler) ListAudit(w http.ResponseWriter, r *http.Request) {
	entityType := r.URL.Query().Get("entity_type")
	entityID := queryInt64Ptr(r, "entity_id")
	if entityType == "" || entityID == nil {
		writeJSON(w, http.StatusBadRequest, envelope{Code: string(model.CodeInvalid), Message: "entity_type and entity_id are required"})
		return
	}
	items, err := h.svc.ListAudit(r.Context(), entityType, *entityID)
	if err != nil {
		writeError(w, logger, err)
		return
	}
	writeOK(w, items)
}
func (h *Handler) Health(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.PingDB(r.Context()); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, envelope{Code: "DEGRADED", Message: "database unavailable", Data: map[string]string{"status": "degraded"}})
		return
	}
	writeOK(w, map[string]string{"status": "ok"})
}
func (h *Handler) ReportExpiring(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.ExpiringSoon(r.Context(), queryInt(r, "days", 7))
	if err != nil {
		writeError(w, logger, err)
		return
	}
	writeOK(w, items)
}
func (h *Handler) ReportExpired(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.ExpiredNonZero(r.Context())
	if err != nil {
		writeError(w, logger, err)
		return
	}
	writeOK(w, items)
}
func (h *Handler) ReportCategorySummary(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.CategorySummary(r.Context())
	if err != nil {
		writeError(w, logger, err)
		return
	}
	writeOK(w, items)
}
func (h *Handler) ReportSupplierRanking(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.SupplierRanking(r.Context(), r.URL.Query().Get("from"), r.URL.Query().Get("to"), queryInt(r, "limit", 10))
	if err != nil {
		writeError(w, logger, err)
		return
	}
	writeOK(w, items)
}
func (h *Handler) ReportInventoryCountDifferences(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.InventoryCountDifferenceSummary(r.Context(), queryInt64Ptr(r, "location_id"), r.URL.Query().Get("date_from"), r.URL.Query().Get("date_to"))
	if err != nil {
		writeError(w, logger, err)
		return
	}
	writeOK(w, items)
}
