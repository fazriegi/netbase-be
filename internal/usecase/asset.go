package usecase

import (
	"context"
	"encoding/json"
	"log/slog"
	"math"
	"net/http"
	"strings"
	"sync"

	"github.com/fazriegi/netbase-be/internal/domain"
	"github.com/fazriegi/netbase-be/pkg"
	"github.com/fazriegi/netbase-be/pkg/constant"
	"github.com/fazriegi/netbase-be/pkg/validator"
	"github.com/google/uuid"
)

type assetUsecase struct {
	repo          domain.AssetRepository
	yahooProvider domain.YahooProvider
	tx            domain.TransactionManager
}

type AssetUsecase interface {
	ListAsset(ctx context.Context, req *domain.ListAssetRequest) (resp pkg.Response)
	ListAssetCategory(ctx context.Context) (resp pkg.Response)
	GetByID(ctx context.Context, id uuid.UUID) (resp pkg.Response)
	Delete(ctx context.Context, id uuid.UUID) (resp pkg.Response)
	Create(ctx context.Context, req *domain.CreateAsset) (resp pkg.Response)
	Update(ctx context.Context, req *domain.UpdateAsset) (resp pkg.Response)
	UpdateStockPrices(ctx context.Context) error
}

func NewAssetUsecase(repo domain.AssetRepository, yahooProvider domain.YahooProvider, tx domain.TransactionManager) AssetUsecase {
	return &assetUsecase{repo, yahooProvider, tx}
}

func (u *assetUsecase) ListAsset(ctx context.Context, req *domain.ListAssetRequest) (resp pkg.Response) {
	userId, ok := pkg.UserIDFromContext(ctx)
	if !ok {
		return pkg.NewResponse(http.StatusUnauthorized, constant.ErrNotAuthorized, nil, nil)
	}
	req.UserId = userId

	assets, total, err := u.repo.ListAsset(ctx, req)
	if err != nil {
		slog.ErrorContext(ctx, "repo.ListAsset", "error", err)
		return pkg.NewResponse(http.StatusInternalServerError, constant.ErrServer, nil, nil)
	}

	dataResponse := make([]domain.ListAssetResponse, 0)

	if assets != nil {
		for _, asset := range *assets {
			dataResponse = append(dataResponse, domain.ListAssetResponse{
				ID:           asset.ID,
				Category:     asset.Category,
				Name:         asset.Name,
				CurrentValue: asset.CurrentValue,
				IsActive:     asset.IsActive,
			})
		}
	}

	var paginationMeta pkg.PaginationMeta
	if req.Limit != nil && *req.Limit > 0 {
		limit := int(*req.Limit)
		page := 1

		if req.Page != nil && *req.Page > 0 {
			page = int(*req.Page)
		}

		totalPages := int(math.Ceil(float64(total) / float64(limit)))

		if totalPages > 0 && page > totalPages {
			page = totalPages
		}

		paginationMeta = pkg.PaginationMeta{
			Page:       page,
			Limit:      limit,
			Total:      int(total),
			TotalPages: totalPages,
		}
	}

	return pkg.NewResponse(http.StatusOK, "Success", dataResponse, &paginationMeta)
}

func (u *assetUsecase) ListAssetCategory(ctx context.Context) (resp pkg.Response) {
	userId, ok := pkg.UserIDFromContext(ctx)
	if !ok {
		return pkg.NewResponse(http.StatusUnauthorized, constant.ErrNotAuthorized, nil, nil)
	}

	categories, err := u.repo.ListCategory(ctx, userId)
	if err != nil {
		slog.ErrorContext(ctx, "repo.ListCategory", "error", err)
		return pkg.NewResponse(http.StatusInternalServerError, constant.ErrServer, nil, nil)
	}

	return pkg.NewResponse(http.StatusOK, "Success", categories, nil)
}

func (u *assetUsecase) GetByID(ctx context.Context, id uuid.UUID) (resp pkg.Response) {
	userId, ok := pkg.UserIDFromContext(ctx)
	if !ok {
		return pkg.NewResponse(http.StatusUnauthorized, constant.ErrNotAuthorized, nil, nil)
	}

	asset, err := u.repo.GetByID(ctx, id, userId)
	if err != nil {
		if err.Error() != constant.ErrNotFound {
			slog.ErrorContext(ctx, "repo.GetByID", "error", err)
			return pkg.NewResponse(http.StatusInternalServerError, constant.ErrServer, nil, nil)
		}

		return pkg.NewResponse(http.StatusNotFound, constant.ErrNotFound, nil, nil)
	}

	dataResponse := domain.GetAssetByIDResponse{
		ID:             asset.ID,
		CategoryID:     asset.CategoryID,
		Category:       asset.Category,
		CategoryType:   asset.CategoryType,
		Name:           asset.Name,
		IsActive:       asset.IsActive,
		CurrentValue:   asset.CurrentValue,
		SupportsTicker: asset.SupportsTicker,
	}

	if asset.Details != nil {
		var detailsBytes []byte
		switch v := asset.Details.(type) {
		case []byte:
			detailsBytes = v
		case string:
			detailsBytes = []byte(v)
		}

		if len(detailsBytes) > 0 {
			var parsedDetails any
			if err := json.Unmarshal(detailsBytes, &parsedDetails); err == nil {
				dataResponse.Details = parsedDetails
			}
		}
	}

	return pkg.NewResponse(http.StatusOK, "Success", dataResponse, nil)
}

func (u *assetUsecase) Delete(ctx context.Context, id uuid.UUID) (resp pkg.Response) {
	userId, ok := pkg.UserIDFromContext(ctx)
	if !ok {
		return pkg.NewResponse(http.StatusUnauthorized, constant.ErrNotAuthorized, nil, nil)
	}

	err := u.repo.Delete(ctx, id, userId)
	if err != nil {
		slog.ErrorContext(ctx, "repo.Delete", "error", err)
		return pkg.NewResponse(http.StatusInternalServerError, constant.ErrServer, nil, nil)
	}

	return pkg.NewResponse(http.StatusOK, "Success", nil, nil)
}

func (u *assetUsecase) Create(ctx context.Context, req *domain.CreateAsset) (resp pkg.Response) {
	userId, ok := pkg.UserIDFromContext(ctx)
	if !ok {
		return pkg.NewResponse(http.StatusUnauthorized, constant.ErrNotAuthorized, nil, nil)
	}
	req.UserId = userId

	category, err := u.repo.GetCategoryByID(ctx, req.CategoryID, req.UserId)
	if err != nil {
		if err.Error() == constant.ErrNotFound {
			return pkg.NewResponse(http.StatusNotFound, constant.ErrNotFound, nil, nil)
		}

		slog.ErrorContext(ctx, "repo.GetCategoryByID", "error", err)
		return pkg.NewResponse(http.StatusInternalServerError, constant.ErrServer, nil, nil)
	}

	detailErrors := validateAssetDetails(category, req.Details)
	if len(detailErrors) > 0 {
		return pkg.NewResponse(
			http.StatusUnprocessableEntity,
			constant.ErrValidation,
			map[string]any{"errors": detailErrors},
			nil,
		)
	}

	var detailsDB any
	if req.Details != nil {
		b, _ := json.Marshal(req.Details)
		detailsDB = b
	}

	assetDB := &domain.AssetDB{
		UserId:       userId,
		CategoryID:   req.CategoryID,
		Name:         req.Name,
		CurrentValue: *req.CurrentValue,
		Details:      detailsDB,
		IsActive:     *req.IsActive,
	}

	err = u.repo.Insert(ctx, assetDB)
	if err != nil {
		slog.ErrorContext(ctx, "repo.Insert", "error", err)
		return pkg.NewResponse(http.StatusInternalServerError, constant.ErrServer, nil, nil)
	}

	return pkg.NewResponse(http.StatusCreated, "Success", nil, nil)
}

func (u *assetUsecase) Update(ctx context.Context, req *domain.UpdateAsset) (resp pkg.Response) {
	userId, ok := pkg.UserIDFromContext(ctx)
	if !ok {
		return pkg.NewResponse(http.StatusUnauthorized, constant.ErrNotAuthorized, nil, nil)
	}
	req.UserId = userId

	category, err := u.repo.GetCategoryByID(ctx, req.CategoryID, req.UserId)
	if err != nil {
		if err.Error() == constant.ErrNotFound {
			return pkg.NewResponse(http.StatusNotFound, constant.ErrNotFound, nil, nil)
		}

		slog.ErrorContext(ctx, "repo.GetCategoryByID", "error", err)
		return pkg.NewResponse(http.StatusInternalServerError, constant.ErrServer, nil, nil)
	}

	detailErrors := validateAssetDetails(category, req.Details)
	if len(detailErrors) > 0 {
		return pkg.NewResponse(
			http.StatusUnprocessableEntity,
			constant.ErrValidation,
			map[string]any{"errors": detailErrors},
			nil,
		)
	}

	var detailsDB any
	if req.Details != nil {
		b, _ := json.Marshal(req.Details)
		detailsDB = b
	}

	assetDB := &domain.AssetDB{
		ID:           req.ID,
		UserId:       userId,
		CategoryID:   req.CategoryID,
		Name:         req.Name,
		CurrentValue: *req.CurrentValue,
		Details:      detailsDB,
		IsActive:     *req.IsActive,
	}

	err = u.repo.Update(ctx, assetDB)
	if err != nil {
		slog.ErrorContext(ctx, "repo.Update", "error", err)
		return pkg.NewResponse(http.StatusInternalServerError, constant.ErrServer, nil, nil)
	}

	return pkg.NewResponse(http.StatusOK, "Success", nil, nil)
}

func (u *assetUsecase) UpdateStockPrices(ctx context.Context) error {
	tickers, err := u.repo.GetTickers(ctx)
	if err != nil {
		return err
	}

	if tickers == nil || len(*tickers) == 0 {
		return nil
	}

	var wg sync.WaitGroup
	errChan := make(chan error, len(*tickers))
	sem := make(chan struct{}, 5)

	for _, ticker := range *tickers {
		wg.Add(1)
		go func(t string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			price, err := u.yahooProvider.FetchPrice(ctx, t)
			if err != nil {
				slog.ErrorContext(ctx, "Failed to fetch stock price", "ticker", t, "error", err)
				errChan <- err
				return
			}

			err = u.tx.WithTransaction(ctx, func(txCtx context.Context) error {
				err = u.repo.LockActiveStocks(txCtx, t)
				if err != nil {
					slog.ErrorContext(ctx, "Failed to lock stock price", "ticker", t, "error", err)
					return err
				}

				err = u.repo.UpdateStockPrice(txCtx, t, price)
				if err != nil {
					slog.ErrorContext(ctx, "Failed to update stock price", "ticker", t, "error", err)
					return err
				}

				return nil
			})

			if err != nil {
				errChan <- err
				return
			}
		}(ticker)
	}

	wg.Wait()
	close(errChan)

	var lastErr error
	for err := range errChan {
		if err != nil {
			lastErr = err
		}
	}

	return lastErr
}

func validateAssetDetails(cat *domain.Category, details any) []validator.ValidationErrResponse {
	var detailErrors []validator.ValidationErrResponse

	detailsBytes, err := json.Marshal(details)
	if err != nil {
		return []validator.ValidationErrResponse{{
			Field:   "details",
			Message: "details has an invalid format",
		}}
	}

	switch cat.BaseType {
	case "liquid":
		var detail domain.LiquidAsset
		if err := json.Unmarshal(detailsBytes, &detail); err != nil {
			return []validator.ValidationErrResponse{{Field: "details", Message: "details has an invalid format"}}
		}
		detailErrors = validator.ValidateRequest(&detail)

	case "investment":
		var detail domain.InvestmentAsset
		if err := json.Unmarshal(detailsBytes, &detail); err != nil {
			return []validator.ValidationErrResponse{{Field: "details", Message: "details has an invalid format"}}
		}
		detailErrors = validator.ValidateRequest(&detail)

		if cat.SupportsTicker && strings.TrimSpace(detail.TickerSymbol) == "" {
			detailErrors = append(detailErrors, validator.ValidationErrResponse{
				Field:   "ticker_symbol",
				Message: "ticker_symbol is required",
			})
		}

	case "physical":
		var detail domain.PhysicalAsset
		if err := json.Unmarshal(detailsBytes, &detail); err != nil {
			return []validator.ValidationErrResponse{{Field: "details", Message: "details has an invalid format"}}
		}
		detailErrors = validator.ValidateRequest(&detail)
	}

	for i := range detailErrors {
		detailErrors[i].Field = "details." + detailErrors[i].Field
	}

	return detailErrors
}
