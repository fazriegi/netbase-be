package handler

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/fazriegi/netbase-be/internal/delivery/http/middleware"
	"github.com/fazriegi/netbase-be/internal/domain"
	"github.com/fazriegi/netbase-be/internal/usecase"
	"github.com/fazriegi/netbase-be/pkg"
	"github.com/fazriegi/netbase-be/pkg/constant"
	"github.com/fazriegi/netbase-be/pkg/validator"
	"github.com/google/uuid"
)

type LiabilityHandler struct {
	usecase usecase.LiabilityUsecase
}

func NewLiabilityHandler(mux *http.ServeMux, uc usecase.LiabilityUsecase) {
	handler := &LiabilityHandler{
		usecase: uc,
	}

	mux.Handle("GET /v1/liabilities/categories", middleware.MiddlewareAuth(http.HandlerFunc(handler.ListCategory)))
	mux.Handle("POST /v1/liabilities", middleware.MiddlewareAuth(http.HandlerFunc(handler.Create)))
	mux.Handle("GET /v1/liabilities", middleware.MiddlewareAuth(http.HandlerFunc(handler.List)))
	mux.Handle("GET /v1/liabilities/{id}", middleware.MiddlewareAuth(http.HandlerFunc(handler.GetByID)))
	mux.Handle("PUT /v1/liabilities/{id}", middleware.MiddlewareAuth(http.HandlerFunc(handler.Update)))
	mux.Handle("DELETE /v1/liabilities/{id}", middleware.MiddlewareAuth(http.HandlerFunc(handler.Delete)))
}

func (h *LiabilityHandler) ListCategory(w http.ResponseWriter, r *http.Request) {
	response := h.usecase.ListCategory(r.Context())
	response.HTTP(w)
}

func (h *LiabilityHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req domain.CreateLiability

	if !decodeJSON(w, r, &req) {
		return
	}

	// validation
	validationErr := validator.ValidateRequest(&req)

	detailValidationErr := h.validateLiabilityDetails(r.Context(), req.CategoryType, req.Details)
	if len(detailValidationErr) > 0 {
		validationErr = append(validationErr, detailValidationErr...)
	}

	if len(validationErr) > 0 {
		errResponse := map[string]any{
			"errors": validationErr,
		}

		pkg.NewResponse(http.StatusUnprocessableEntity, constant.ErrValidation, errResponse, nil).HTTP(w)
		return
	}

	response := h.usecase.Create(r.Context(), &req)
	response.HTTP(w)
}

func (h *LiabilityHandler) List(w http.ResponseWriter, r *http.Request) {
	var req domain.ListLiabilityRequest

	if err := pkg.ParseQueryParam(r, &req); err != nil {
		slog.ErrorContext(r.Context(), "parsing query params", "error", err)
		pkg.NewResponse(http.StatusBadRequest, constant.ErrParseQueryParam, nil, nil).HTTP(w)
		return
	}

	response := h.usecase.List(r.Context(), &req)

	response.HTTP(w)
}

func (h *LiabilityHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	parsedID, err := uuid.Parse(id)
	if err != nil {
		slog.ErrorContext(r.Context(), "uuid.Parse - invalid UUID format", "error", err)
		pkg.NewResponse(http.StatusBadRequest, constant.ErrInvalidParam, nil, nil).HTTP(w)
		return
	}

	h.usecase.GetByID(r.Context(), parsedID).HTTP(w)
}

func (h *LiabilityHandler) Update(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	parsedID, err := uuid.Parse(id)
	if err != nil {
		slog.ErrorContext(r.Context(), "uuid.Parse - invalid UUID format", "error", err)
		pkg.NewResponse(http.StatusBadRequest, constant.ErrInvalidParam, nil, nil).HTTP(w)
		return
	}

	var req domain.CreateLiability

	if !decodeJSON(w, r, &req) {
		return
	}

	// validation
	validationErr := validator.ValidateRequest(&req)

	detailValidationErr := h.validateLiabilityDetails(r.Context(), req.CategoryType, req.Details)
	if len(detailValidationErr) > 0 {
		validationErr = append(validationErr, detailValidationErr...)
	}

	if len(validationErr) > 0 {
		errResponse := map[string]any{
			"errors": validationErr,
		}

		pkg.NewResponse(http.StatusUnprocessableEntity, constant.ErrValidation, errResponse, nil).HTTP(w)
		return
	}

	req.ID = parsedID

	h.usecase.Update(r.Context(), &req).HTTP(w)
}

func (h *LiabilityHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	parsedID, err := uuid.Parse(id)
	if err != nil {
		slog.ErrorContext(r.Context(), "uuid.Parse - invalid UUID format", "error", err)
		pkg.NewResponse(http.StatusBadRequest, constant.ErrInvalidParam, nil, nil).HTTP(w)
		return
	}

	h.usecase.Delete(r.Context(), parsedID).HTTP(w)
}

func (h *LiabilityHandler) validateLiabilityDetails(ctx context.Context, categoryType string, details any) []validator.ValidationErrResponse {
	var detailErrors []validator.ValidationErrResponse

	detailsBytes, err := json.Marshal(details)
	if err != nil {
		slog.ErrorContext(ctx, "json.Marshal - invalid details", "error", err)
		return []validator.ValidationErrResponse{{
			Field:   "details",
			Message: "details has an invalid format",
		}}
	}

	switch categoryType {
	case "short_term":
		var detail domain.ShortTermLiability
		if err := json.Unmarshal(detailsBytes, &detail); err != nil {
			slog.ErrorContext(ctx, "json.Unmarshal - invalid details", "error", err)
			return []validator.ValidationErrResponse{{
				Field:   "details",
				Message: "details has an invalid format",
			}}
		}
		detailErrors = validator.ValidateRequest(&detail)
	case "long_term":
		var detail domain.LongTermLiability
		if err := json.Unmarshal(detailsBytes, &detail); err != nil {
			slog.ErrorContext(ctx, "json.Unmarshal - invalid details", "error", err)
			return []validator.ValidationErrResponse{{
				Field:   "details",
				Message: "details has an invalid format",
			}}
		}
		detailErrors = validator.ValidateRequest(&detail)
	default:
		return []validator.ValidationErrResponse{{
			Field:   "category_type",
			Message: "category_type must be one of: short_term, long_term",
		}}
	}

	for i := range detailErrors {
		detailErrors[i].Field = "details." + detailErrors[i].Field
	}

	return detailErrors
}
