package server

import (
	"foodbatch/internal/model"
	"foodbatch/internal/service"
	"log/slog"
	"net/http"
	"time"
)

var logger *slog.Logger

func NewRouter(svc *service.Service, log *slog.Logger) http.Handler {
	logger = log
	h := NewHandler(svc)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", h.Health)
	mux.HandleFunc("GET /api/health", h.Health)
	mux.HandleFunc("POST /api/categories", createHandler[model.CreateCategoryInput, *model.Category](h.svc.CreateCategory))
	mux.HandleFunc("GET /api/categories", listSimple[*model.Category](h.svc.ListCategories))
	mux.HandleFunc("GET /api/categories/{id}", getHandler[*model.Category](h.svc.GetCategory))
	mux.HandleFunc("PUT /api/categories/{id}", updateHandler[model.UpdateCategoryInput, *model.Category](h.svc.UpdateCategory))
	mux.HandleFunc("DELETE /api/categories/{id}", deleteHandler(h.svc.DeleteCategory))
	mux.HandleFunc("POST /api/suppliers", createHandler[model.CreateSupplierInput, *model.Supplier](h.svc.CreateSupplier))
	mux.HandleFunc("GET /api/suppliers", listSimple[*model.Supplier](h.svc.ListSuppliers))
	mux.HandleFunc("GET /api/suppliers/{id}", getHandler[*model.Supplier](h.svc.GetSupplier))
	mux.HandleFunc("PUT /api/suppliers/{id}", updateHandler[model.UpdateSupplierInput, *model.Supplier](h.svc.UpdateSupplier))
	mux.HandleFunc("DELETE /api/suppliers/{id}", deleteHandler(h.svc.DeleteSupplier))
	mux.HandleFunc("POST /api/locations", createHandler[model.CreateLocationInput, *model.Location](h.svc.CreateLocation))
	mux.HandleFunc("GET /api/locations", listSimple[*model.Location](h.svc.ListLocations))
	mux.HandleFunc("GET /api/locations/{id}", getHandler[*model.Location](h.svc.GetLocation))
	mux.HandleFunc("PUT /api/locations/{id}", updateHandler[model.UpdateLocationInput, *model.Location](h.svc.UpdateLocation))
	mux.HandleFunc("DELETE /api/locations/{id}", deleteHandler(h.svc.DeleteLocation))
	mux.HandleFunc("POST /api/products", createHandler[model.CreateProductInput, *model.Product](h.svc.CreateProduct))
	mux.HandleFunc("GET /api/products", h.ListProducts)
	mux.HandleFunc("GET /api/products/{id}", getHandler[*model.Product](h.svc.GetProduct))
	mux.HandleFunc("PUT /api/products/{id}", updateHandler[model.UpdateProductInput, *model.Product](h.svc.UpdateProduct))
	mux.HandleFunc("DELETE /api/products/{id}", deleteHandler(h.svc.DeleteProduct))
	mux.HandleFunc("GET /api/batches", h.ListBatches)
	mux.HandleFunc("GET /api/batches/{id}", getHandler[*model.Batch](h.svc.GetBatch))
	mux.HandleFunc("PUT /api/batches/{id}", updateHandler[model.UpdateBatchInput, *model.Batch](h.svc.UpdateBatch))
	mux.HandleFunc("DELETE /api/batches/{id}", deleteHandler(h.svc.DeleteBatch))
	mux.HandleFunc("POST /api/inventory/inbound", h.Inbound)
	mux.HandleFunc("POST /api/inventory/outbound", h.Outbound)
	mux.HandleFunc("POST /api/inventory/adjust", h.Adjust)
	mux.HandleFunc("POST /api/inventory/spoilage", h.Spoilage)
	mux.HandleFunc("GET /api/inventory/flows", h.ListFlows)
	mux.HandleFunc("POST /api/supplier-returns", createHandler[model.CreateSupplierReturnInput, *model.SupplierReturnDetail](h.svc.CreateSupplierReturn))
	mux.HandleFunc("GET /api/supplier-returns", h.ListSupplierReturns)
	mux.HandleFunc("GET /api/supplier-returns/{id}", getHandler[*model.SupplierReturnDetail](h.svc.GetSupplierReturn))
	mux.HandleFunc("PUT /api/supplier-returns/{id}", updateHandler[model.UpdateSupplierReturnInput, *model.SupplierReturnDetail](h.svc.UpdateSupplierReturn))
	mux.HandleFunc("POST /api/supplier-returns/{id}/confirm", h.ConfirmSupplierReturn)
	mux.HandleFunc("POST /api/supplier-returns/{id}/cancel", h.CancelSupplierReturn)
	mux.HandleFunc("GET /api/audit-logs", h.ListAudit)
	mux.HandleFunc("GET /api/reports/expiring", h.ReportExpiring)
	mux.HandleFunc("GET /api/reports/expired", h.ReportExpired)
	mux.HandleFunc("GET /api/reports/category-summary", h.ReportCategorySummary)
	mux.HandleFunc("GET /api/reports/supplier-ranking", h.ReportSupplierRanking)
	mux.HandleFunc("GET /api/reports/supplier-return-ranking", h.ReportSupplierReturnRanking)
	return loggingMiddleware(mux, log)
}
func loggingMiddleware(next http.Handler, log *slog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rw := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rw, r)
		log.Info("http", "method", r.Method, "path", r.URL.Path, "status", rw.status, "duration_ms", time.Since(start).Milliseconds(), "remote", r.RemoteAddr)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}
