package handler

import (
	"fmt"
	"log/slog"
	"net/http"

	"github.com/fazriegi/netbase-be/internal/delivery/http/middleware"
	"github.com/fazriegi/netbase-be/internal/domain"
	"github.com/fazriegi/netbase-be/internal/usecase"
	"github.com/fazriegi/netbase-be/pkg"
	"github.com/fazriegi/netbase-be/pkg/constant"
)

type NetworthHandler struct {
	usecase usecase.NetworthUsecase
}

func NewNetworthHandler(mux *http.ServeMux, uc usecase.NetworthUsecase) {
	handler := &NetworthHandler{
		usecase: uc,
	}

	mux.Handle("GET /v1/net-worth/current", middleware.MiddlewareAuth(http.HandlerFunc(handler.GetCurrent)))
	mux.Handle("GET /v1/net-worth/export", middleware.MiddlewareAuth(http.HandlerFunc(handler.ExportCSV)))
}

func (h *NetworthHandler) GetCurrent(w http.ResponseWriter, r *http.Request) {
	h.usecase.GetCurrent(r.Context()).HTTP(w)
}

func (h *NetworthHandler) ExportCSV(w http.ResponseWriter, r *http.Request) {
	var req domain.ExportNetworthRequest
	if err := pkg.ParseQueryParam(r, &req); err != nil {
		slog.ErrorContext(r.Context(), "parsing query params", "error", err)
		pkg.NewResponse(http.StatusBadRequest, constant.ErrParseQueryParam, nil, nil).HTTP(w)
		return
	}

	data, filename, errResp := h.usecase.ExportCSV(r.Context(), &req)
	if errResp != nil {
		errResp.HTTP(w)
		return
	}

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}
