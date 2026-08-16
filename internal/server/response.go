package server

import (
	"encoding/json"
	"errors"
	"foodbatch/internal/model"
	"io"
	"log/slog"
	"net/http"
	"strconv"
)

type envelope struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
	Details any    `json:"details,omitempty"`
}
type paged struct {
	Items any   `json:"items"`
	Total int64 `json:"total"`
	Page  int   `json:"page"`
	Size  int   `json:"page_size"`
}

func writeOK(w http.ResponseWriter, data any) {
	writeJSON(w, http.StatusOK, envelope{Code: "OK", Message: "success", Data: data})
}
func writeOKCreated(w http.ResponseWriter, data any) {
	writeJSON(w, http.StatusCreated, envelope{Code: "OK", Message: "created", Data: data})
}
func writePaged(w http.ResponseWriter, items any, total int64, page, size int) {
	writeOK(w, paged{Items: items, Total: total, Page: page, Size: size})
}
func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
func writeError(w http.ResponseWriter, logger *slog.Logger, err error) {
	var be *model.BizError
	if errors.As(err, &be) {
		writeJSON(w, httpStatusFor(be.Code), envelope{
			Code:    string(be.Code),
			Message: be.Message,
			Details: be.Details,
		})
		return
	}
	logger.Error("internal error", "err", err)
	writeJSON(w, http.StatusInternalServerError, envelope{
		Code: string(model.CodeInternal), Message: "internal server error",
	})
}
func httpStatusFor(c model.ErrorCode) int {
	switch c {
	case model.CodeInvalid:
		return http.StatusBadRequest
	case model.CodeNotFound:
		return http.StatusNotFound
	case model.CodeConflict, model.CodeInsufficientStock, model.CodeExpiredBatch, model.CodeNotEmpty,
		model.CodeCountLocked, model.CodeCountIncomplete:
		return http.StatusConflict
	default:
		return http.StatusInternalServerError
	}
}
func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	if r.Body == nil || r.ContentLength == 0 {
		return true
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeJSON(w, http.StatusBadRequest, envelope{
			Code: string(model.CodeInvalid), Message: "invalid JSON body", Details: err.Error(),
		})
		return false
	}
	return true
}
func readOptionalJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	if r.Body == nil {
		return true
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		if errors.Is(err, io.EOF) {
			return true
		}
		writeJSON(w, http.StatusBadRequest, envelope{
			Code: string(model.CodeInvalid), Message: "invalid JSON body", Details: err.Error(),
		})
		return false
	}
	return true
}
func parseID(w http.ResponseWriter, r *http.Request, key string) (int64, bool) {
	raw := r.PathValue(key)
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, http.StatusBadRequest, envelope{
			Code: string(model.CodeInvalid), Message: "invalid id: " + raw,
		})
		return 0, false
	}
	return id, true
}
func parsePage(r *http.Request) (int, int) {
	page := queryInt(r, "page", 1)
	size := queryInt(r, "page_size", 20)
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 200 {
		size = 20
	}
	return page, size
}
func queryInt(r *http.Request, key string, def int) int {
	v := r.URL.Query().Get(key)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}
func queryInt64Ptr(r *http.Request, key string) *int64 {
	v := r.URL.Query().Get(key)
	if v == "" {
		return nil
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n <= 0 {
		return nil
	}
	return &n
}
func operator(r *http.Request) string {
	if o := r.Header.Get("X-Operator"); o != "" {
		return o
	}
	return r.URL.Query().Get("operator")
}
