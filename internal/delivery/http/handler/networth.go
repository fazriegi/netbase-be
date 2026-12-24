package handler

import (
	"net/http"

	"github.com/fazriegi/netbase-be/internal/delivery/http/middleware"
	"github.com/fazriegi/netbase-be/internal/usecase"
)

type NetworthHandler struct {
	usecase usecase.NetworthUsecase
}

func NewNetworthHandler(mux *http.ServeMux, uc usecase.NetworthUsecase) {
	handler := &NetworthHandler{
		usecase: uc,
	}

	mux.Handle("GET /v1/net-worth/current", middleware.MiddlewareAuth(http.HandlerFunc(handler.GetCurrent)))
}

func (h *NetworthHandler) GetCurrent(w http.ResponseWriter, r *http.Request) {
	h.usecase.GetCurrent(r.Context()).HTTP(w)
}
