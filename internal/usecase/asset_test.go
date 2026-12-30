package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fazriegi/netbase-be/internal/domain"
	"github.com/fazriegi/netbase-be/pkg"
	"github.com/fazriegi/netbase-be/pkg/constant"
	"github.com/fazriegi/netbase-be/pkg/validator"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type mockAssetRepo struct {
	domain.AssetRepository

	getByIDFn          func(ctx context.Context, id, userId uuid.UUID) (*domain.Asset, error)
	listAssetFn        func(ctx context.Context, req *domain.ListAssetRequest) (*[]domain.Asset, int, error)
	getCategoryByIDFn  func(ctx context.Context, id, userId uuid.UUID) (*domain.Category, error)
	insertFn           func(ctx context.Context, data *domain.AssetDB) error
	updateFn           func(ctx context.Context, data *domain.AssetDB) error
	deleteFn           func(ctx context.Context, id, userId uuid.UUID) error
	listCategoryFn     func(ctx context.Context, userId uuid.UUID) (*[]domain.Category, error)
	getTickersFn       func(ctx context.Context) (*[]string, error)
	lockActiveStocksFn func(ctx context.Context, ticker string) error
	updateStockPriceFn func(ctx context.Context, ticker string, price decimal.Decimal) error

	getByIDCalled          int
	listAssetCalled        int
	getCategoryByIDCalled  int
	insertCalled           int
	updateCalled           int
	deleteCalled           int
	listCategoryCalled     int
	getTickersCalled       atomic.Int32
	lockActiveStocksCalled atomic.Int32
	updateStockPriceCalled atomic.Int32

	gotID                 uuid.UUID
	gotUserID             uuid.UUID
	gotListReq            *domain.ListAssetRequest
	gotCategoryID         uuid.UUID
	gotCategoryUserID     uuid.UUID
	gotInsertData         *domain.AssetDB
	gotUpdateData         *domain.AssetDB
	gotDeleteID           uuid.UUID
	gotDeleteUserID       uuid.UUID
	gotListCategoryUserID uuid.UUID

	mu              sync.Mutex
	updatedPrices   map[string]decimal.Decimal
	callOrders      map[string][]string
	lockUsedTxCtx   map[string]bool
	updateUsedTxCtx map[string]bool
}

func (m *mockAssetRepo) GetByID(ctx context.Context, id, userId uuid.UUID) (*domain.Asset, error) {
	m.getByIDCalled++
	m.gotID = id
	m.gotUserID = userId

	if m.getByIDFn != nil {
		return m.getByIDFn(ctx, id, userId)
	}

	return nil, nil
}

func (m *mockAssetRepo) ListAsset(ctx context.Context, req *domain.ListAssetRequest) (*[]domain.Asset, int, error) {
	m.listAssetCalled++
	m.gotListReq = req

	if m.listAssetFn != nil {
		return m.listAssetFn(ctx, req)
	}

	return nil, 0, nil
}

func (m *mockAssetRepo) GetCategoryByID(ctx context.Context, id, userId uuid.UUID) (*domain.Category, error) {
	m.getCategoryByIDCalled++
	m.gotCategoryID = id
	m.gotCategoryUserID = userId

	if m.getCategoryByIDFn != nil {
		return m.getCategoryByIDFn(ctx, id, userId)
	}

	return nil, nil
}

func (m *mockAssetRepo) Insert(ctx context.Context, data *domain.AssetDB) error {
	m.insertCalled++
	m.gotInsertData = data

	if m.insertFn != nil {
		return m.insertFn(ctx, data)
	}

	return nil
}

func (m *mockAssetRepo) Update(ctx context.Context, data *domain.AssetDB) error {
	m.updateCalled++
	m.gotUpdateData = data

	if m.updateFn != nil {
		return m.updateFn(ctx, data)
	}

	return nil
}

func (m *mockAssetRepo) Delete(ctx context.Context, id, userId uuid.UUID) error {
	m.deleteCalled++
	m.gotDeleteID = id
	m.gotDeleteUserID = userId

	if m.deleteFn != nil {
		return m.deleteFn(ctx, id, userId)
	}

	return nil
}

func (m *mockAssetRepo) ListCategory(ctx context.Context, userId uuid.UUID) (*[]domain.Category, error) {
	m.listCategoryCalled++
	m.gotListCategoryUserID = userId

	if m.listCategoryFn != nil {
		return m.listCategoryFn(ctx, userId)
	}

	return nil, nil
}

func (m *mockAssetRepo) GetTickers(ctx context.Context) (*[]string, error) {
	m.getTickersCalled.Add(1)

	if m.getTickersFn != nil {
		return m.getTickersFn(ctx)
	}

	return nil, nil
}

func (m *mockAssetRepo) LockActiveStocks(ctx context.Context, ticker string) error {
	m.lockActiveStocksCalled.Add(1)

	isTx, _ := ctx.Value(txCtxKey{}).(bool)
	m.mu.Lock()
	if m.callOrders == nil {
		m.callOrders = make(map[string][]string)
	}

	if m.lockUsedTxCtx == nil {
		m.lockUsedTxCtx = make(map[string]bool)
	}

	m.callOrders[ticker] = append(m.callOrders[ticker], "lock")
	m.lockUsedTxCtx[ticker] = isTx
	m.mu.Unlock()

	if m.lockActiveStocksFn != nil {
		return m.lockActiveStocksFn(ctx, ticker)
	}

	return nil
}

func (m *mockAssetRepo) UpdateStockPrice(ctx context.Context, ticker string, price decimal.Decimal) error {
	m.updateStockPriceCalled.Add(1)

	isTx, _ := ctx.Value(txCtxKey{}).(bool)
	m.mu.Lock()
	if m.callOrders == nil {
		m.callOrders = make(map[string][]string)
	}
	if m.updateUsedTxCtx == nil {
		m.updateUsedTxCtx = make(map[string]bool)
	}
	m.callOrders[ticker] = append(m.callOrders[ticker], "update")
	m.updateUsedTxCtx[ticker] = isTx
	m.mu.Unlock()

	if m.updateStockPriceFn != nil {
		if err := m.updateStockPriceFn(ctx, ticker, price); err != nil {
			return err
		}
	}

	m.mu.Lock()
	if m.updatedPrices == nil {
		m.updatedPrices = make(map[string]decimal.Decimal)
	}
	m.updatedPrices[ticker] = price
	m.mu.Unlock()

	return nil
}

func TestAssetUsecase_GetByID(t *testing.T) {
	userID := uuid.New()
	assetID := uuid.New()
	categoryID := uuid.New()

	tests := []struct {
		name          string
		ctx           context.Context
		setupMock     func(m *mockAssetRepo)
		wantStatus    int
		wantRepoCalls int
		checkResp     func(t *testing.T, resp pkg.Response)
	}{
		{
			name:          "tanpa user_id di context balas 401 dan tidak panggil repo",
			ctx:           context.Background(),
			setupMock:     nil,
			wantStatus:    http.StatusUnauthorized,
			wantRepoCalls: 0,
		},
		{
			name: "asset tidak ditemukan balas 404",
			ctx:  pkg.WithUserID(context.Background(), userID),
			setupMock: func(m *mockAssetRepo) {
				m.getByIDFn = func(ctx context.Context, id, userId uuid.UUID) (*domain.Asset, error) {
					return nil, errors.New(constant.ErrNotFound)
				}
			},
			wantStatus:    http.StatusNotFound,
			wantRepoCalls: 1,
		},
		{
			name: "error database",
			ctx:  pkg.WithUserID(context.Background(), userID),
			setupMock: func(m *mockAssetRepo) {
				m.getByIDFn = func(ctx context.Context, id, userId uuid.UUID) (*domain.Asset, error) {
					return nil, errors.New(`pq: relation "assets" does not exist`)
				}
			},
			wantStatus:    http.StatusInternalServerError,
			wantRepoCalls: 1,
			checkResp: func(t *testing.T, resp pkg.Response) {
				t.Helper()
				if resp.Status.Message != constant.ErrServer {
					t.Fatalf("expected message %q, got %q", constant.ErrServer, resp.Status.Message)
				}
				if resp.Data != nil {
					t.Fatalf("expected nil data on 500, got %#v", resp.Data)
				}
			},
		},
		{
			name: "sukses dengan Details []byte JSON valid",
			ctx:  pkg.WithUserID(context.Background(), userID),
			setupMock: func(m *mockAssetRepo) {
				m.getByIDFn = func(ctx context.Context, id, userId uuid.UUID) (*domain.Asset, error) {
					return &domain.Asset{
						ID:           assetID,
						UserId:       userID,
						CategoryID:   categoryID,
						Category:     "Saham",
						CategoryType: "investment",
						Name:         "BBCA",
						CurrentValue: decimal.NewFromInt(10000000),
						Details:      []byte(`{"ticker_symbol":"BBCA","quantity":1000}`),
						IsActive:     true,
					}, nil
				}
			},
			wantStatus:    http.StatusOK,
			wantRepoCalls: 1,
			checkResp: func(t *testing.T, resp pkg.Response) {
				t.Helper()
				res, ok := resp.Data.(domain.GetAssetByIDResponse)
				if !ok {
					t.Fatalf("expected domain.GetAssetByIDResponse, got %T", resp.Data)
				}
				if res.Name != "BBCA" || !res.CurrentValue.Equal(decimal.NewFromInt(10000000)) {
					t.Fatalf("unexpected asset data: %+v", res)
				}
				detailsMap, ok := res.Details.(map[string]any)
				if !ok {
					t.Fatalf("expected map[string]any for Details, got %T", res.Details)
				}
				if detailsMap["ticker_symbol"] != "BBCA" {
					t.Fatalf("expected ticker BBCA, got %v", detailsMap["ticker_symbol"])
				}
			},
		},
		{
			name: "sukses dengan Details string JSON valid",
			ctx:  pkg.WithUserID(context.Background(), userID),
			setupMock: func(m *mockAssetRepo) {
				m.getByIDFn = func(ctx context.Context, id, userId uuid.UUID) (*domain.Asset, error) {
					return &domain.Asset{
						ID:           assetID,
						UserId:       userID,
						CategoryID:   categoryID,
						Category:     "Saham",
						CategoryType: "investment",
						Name:         "BBCA",
						CurrentValue: decimal.NewFromInt(10000000),
						Details:      `{"ticker_symbol":"BBCA","quantity":1000}`,
						IsActive:     true,
					}, nil
				}
			},
			wantStatus:    http.StatusOK,
			wantRepoCalls: 1,
			checkResp: func(t *testing.T, resp pkg.Response) {
				t.Helper()
				res, ok := resp.Data.(domain.GetAssetByIDResponse)
				if !ok {
					t.Fatalf("expected domain.GetAssetByIDResponse, got %T", resp.Data)
				}
				if res.Name != "BBCA" || !res.CurrentValue.Equal(decimal.NewFromInt(10000000)) {
					t.Fatalf("unexpected asset data: %+v", res)
				}
				detailsMap, ok := res.Details.(map[string]any)
				if !ok {
					t.Fatalf("expected map[string]any for Details, got %T", res.Details)
				}
				if detailsMap["ticker_symbol"] != "BBCA" {
					t.Fatalf("expected ticker BBCA, got %v", detailsMap["ticker_symbol"])
				}
			},
		},
		{
			name: "sukses dengan Details nil",
			ctx:  pkg.WithUserID(context.Background(), userID),
			setupMock: func(m *mockAssetRepo) {
				m.getByIDFn = func(ctx context.Context, id, userId uuid.UUID) (*domain.Asset, error) {
					return &domain.Asset{
						ID:           assetID,
						UserId:       userID,
						CategoryID:   categoryID,
						Category:     "Saham",
						CategoryType: "investment",
						Name:         "BBCA",
						CurrentValue: decimal.NewFromInt(10000000),
						Details:      nil,
						IsActive:     true,
					}, nil
				}
			},
			wantStatus:    http.StatusOK,
			wantRepoCalls: 1,
			checkResp: func(t *testing.T, resp pkg.Response) {
				t.Helper()
				res, ok := resp.Data.(domain.GetAssetByIDResponse)
				if !ok {
					t.Fatalf("expected domain.GetAssetByIDResponse, got %T", resp.Data)
				}
				if res.Name != "BBCA" || !res.CurrentValue.Equal(decimal.NewFromInt(10000000)) {
					t.Fatalf("unexpected asset data: %+v", res)
				}
				if res.Details != nil {
					t.Fatalf("expected Details to be nil, got %+v", res.Details)
				}
			},
		},
		{
			name: "sukses dengan Details JSON rusak",
			ctx:  pkg.WithUserID(context.Background(), userID),
			setupMock: func(m *mockAssetRepo) {
				m.getByIDFn = func(ctx context.Context, id, userId uuid.UUID) (*domain.Asset, error) {
					return &domain.Asset{
						ID:           assetID,
						UserId:       userID,
						CategoryID:   categoryID,
						Category:     "Saham",
						CategoryType: "investment",
						Name:         "BBCA",
						CurrentValue: decimal.NewFromInt(10000000),
						Details:      []byte(`{invalid}`),
						IsActive:     true,
					}, nil
				}
			},
			wantStatus:    http.StatusOK,
			wantRepoCalls: 1,
			checkResp: func(t *testing.T, resp pkg.Response) {
				t.Helper()
				res, ok := resp.Data.(domain.GetAssetByIDResponse)
				if !ok {
					t.Fatalf("expected domain.GetAssetByIDResponse, got %T", resp.Data)
				}
				if res.Name != "BBCA" || !res.CurrentValue.Equal(decimal.NewFromInt(10000000)) {
					t.Fatalf("unexpected asset data: %+v", res)
				}
				if res.Details != nil {
					t.Fatalf("expected Details to be nil, got %+v", res.Details)
				}
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := &mockAssetRepo{}
			if tc.setupMock != nil {
				tc.setupMock(repo)
			}

			uc := NewAssetUsecase(repo, nil, nil)
			resp := uc.GetByID(tc.ctx, assetID)

			if resp.Status.Code != tc.wantStatus {
				t.Fatalf("expected status %d, got %d", tc.wantStatus, resp.Status.Code)
			}
			if repo.getByIDCalled != tc.wantRepoCalls {
				t.Fatalf("expected repo.GetByID called %d times, got %d calls", tc.wantRepoCalls, repo.getByIDCalled)
			}
			if tc.wantRepoCalls > 0 && (repo.gotID != assetID || repo.gotUserID != userID) {
				t.Fatalf("unexpected args to repo: id=%s, userID=%s", repo.gotID, repo.gotUserID)
			}
			if tc.checkResp != nil {
				tc.checkResp(t, resp)
			}
		})
	}
}

func TestAssetUsecase_ListAsset(t *testing.T) {
	userID := uuid.New()
	attackerID := uuid.New()
	assetID := uuid.New()
	categoryID := uuid.New()

	tests := []struct {
		name          string
		ctx           context.Context
		setupMock     func(m *mockAssetRepo)
		payload       domain.ListAssetRequest
		wantStatus    int
		wantRepoCalls int
		checkResp     func(t *testing.T, resp pkg.Response)
	}{
		{
			name:          "tanpa user_id di context balas 401 dan tidak panggil repo",
			ctx:           context.Background(),
			setupMock:     nil,
			wantStatus:    http.StatusUnauthorized,
			wantRepoCalls: 0,
		},
		{
			name: "error database",
			ctx:  pkg.WithUserID(context.Background(), userID),
			setupMock: func(m *mockAssetRepo) {
				m.listAssetFn = func(ctx context.Context, req *domain.ListAssetRequest) (*[]domain.Asset, int, error) {
					return nil, 0, errors.New(`pq: relation "assets" does not exist`)
				}
			},
			payload: domain.ListAssetRequest{
				UserId: attackerID,
			},
			wantStatus:    http.StatusInternalServerError,
			wantRepoCalls: 1,
			checkResp: func(t *testing.T, resp pkg.Response) {
				t.Helper()
				if resp.Status.Message != constant.ErrServer {
					t.Fatalf("expected message %q, got %q", constant.ErrServer, resp.Status.Message)
				}
				if resp.Data != nil {
					t.Fatalf("expected nil data on 500, got %#v", resp.Data)
				}
			},
		},
		{
			name: "sukses dengan data nil tetap balikin slice kosong bukan nil",
			ctx:  pkg.WithUserID(context.Background(), userID),
			setupMock: func(m *mockAssetRepo) {
				m.listAssetFn = func(ctx context.Context, req *domain.ListAssetRequest) (*[]domain.Asset, int, error) {
					return nil, 0, nil
				}
			},
			payload: domain.ListAssetRequest{
				PaginationRequest: pkg.PaginationRequest{
					Page:  new(1),
					Limit: new(10),
				},
				UserId:   attackerID,
				IsActive: new(true),
			},
			wantStatus:    http.StatusOK,
			wantRepoCalls: 1,
			checkResp: func(t *testing.T, resp pkg.Response) {
				t.Helper()
				list, ok := resp.Data.([]domain.ListAssetResponse)
				if !ok {
					t.Fatalf("expected []domain.ListAssetResponse, got %T", resp.Data)
				}
				if list == nil {
					t.Fatal("expected non-nil empty slice, got nil")
				}
				if len(list) != 0 {
					t.Fatalf("expected 0 assets, got %d", len(list))
				}
				if resp.PaginationMeta == nil {
					t.Fatal("expected non-nil PaginationMeta")
				}
				if resp.PaginationMeta.Page != 1 || resp.PaginationMeta.Limit != 10 || resp.PaginationMeta.Total != 0 || resp.PaginationMeta.TotalPages != 0 {
					t.Fatalf("unexpected pagination meta: %+v", *resp.PaginationMeta)
				}
			},
		},
		{
			name: "sukses dengan data terisi dan mapping field benar",
			ctx:  pkg.WithUserID(context.Background(), userID),
			setupMock: func(m *mockAssetRepo) {
				m.listAssetFn = func(ctx context.Context, req *domain.ListAssetRequest) (*[]domain.Asset, int, error) {
					return &[]domain.Asset{
						{
							ID:           assetID,
							UserId:       userID,
							CategoryID:   categoryID,
							Category:     "Saham",
							CategoryType: "investment",
							Name:         "BBCA",
							CurrentValue: decimal.NewFromInt(10000000),
							Details:      `{"ticker_symbol":"BBCA","quantity":1000}`,
							IsActive:     true,
						},
					}, 1, nil
				}
			},
			payload: domain.ListAssetRequest{
				PaginationRequest: pkg.PaginationRequest{
					Page:  new(1),
					Limit: new(10),
				},
				UserId:   attackerID,
				IsActive: new(true),
			},
			wantStatus:    http.StatusOK,
			wantRepoCalls: 1,
			checkResp: func(t *testing.T, resp pkg.Response) {
				t.Helper()
				list, ok := resp.Data.([]domain.ListAssetResponse)
				if !ok {
					t.Fatalf("expected []domain.ListAssetResponse, got %T", resp.Data)
				}
				if len(list) != 1 {
					t.Fatalf("expected 1 asset, got %d", len(list))
				}
				got := list[0]
				if got.ID != assetID || got.Category != "Saham" || got.Name != "BBCA" || !got.CurrentValue.Equal(decimal.NewFromInt(10000000)) || !got.IsActive {
					t.Fatalf("unexpected mapped asset: %+v", got)
				}
				if resp.PaginationMeta == nil {
					t.Fatal("expected non-nil PaginationMeta")
				}
				if resp.PaginationMeta.Page != 1 || resp.PaginationMeta.Limit != 10 || resp.PaginationMeta.Total != 1 || resp.PaginationMeta.TotalPages != 1 {
					t.Fatalf("unexpected pagination meta: %+v", *resp.PaginationMeta)
				}
			},
		},
		{
			name: "pagination membulatkan totalPages ke atas",
			ctx:  pkg.WithUserID(context.Background(), userID),
			setupMock: func(m *mockAssetRepo) {
				m.listAssetFn = func(ctx context.Context, req *domain.ListAssetRequest) (*[]domain.Asset, int, error) {
					return &[]domain.Asset{}, 25, nil
				}
			},
			payload: domain.ListAssetRequest{
				PaginationRequest: pkg.PaginationRequest{
					Page:  new(2),
					Limit: new(10),
				},
			},
			wantStatus:    http.StatusOK,
			wantRepoCalls: 1,
			checkResp: func(t *testing.T, resp pkg.Response) {
				t.Helper()
				if resp.PaginationMeta == nil {
					t.Fatal("expected non-nil PaginationMeta")
				}
				if resp.PaginationMeta.Page != 2 || resp.PaginationMeta.Limit != 10 || resp.PaginationMeta.Total != 25 || resp.PaginationMeta.TotalPages != 3 {
					t.Fatalf("expected page=2 limit=10 total=25 totalPages=3, got %+v", *resp.PaginationMeta)
				}
			},
		},
		{
			name: "pagination memotong page ke totalPages jika melebihi batas",
			ctx:  pkg.WithUserID(context.Background(), userID),
			setupMock: func(m *mockAssetRepo) {
				m.listAssetFn = func(ctx context.Context, req *domain.ListAssetRequest) (*[]domain.Asset, int, error) {
					return &[]domain.Asset{}, 25, nil
				}
			},
			payload: domain.ListAssetRequest{
				PaginationRequest: pkg.PaginationRequest{
					Page:  new(99),
					Limit: new(10),
				},
			},
			wantStatus:    http.StatusOK,
			wantRepoCalls: 1,
			checkResp: func(t *testing.T, resp pkg.Response) {
				t.Helper()
				if resp.PaginationMeta == nil {
					t.Fatal("expected non-nil PaginationMeta")
				}
				if resp.PaginationMeta.Page != 3 || resp.PaginationMeta.TotalPages != 3 {
					t.Fatalf("expected clamped page=3 totalPages=3, got %+v", *resp.PaginationMeta)
				}
			},
		},
		{
			name: "pagination default ke page 1 jika Page <= 0",
			ctx:  pkg.WithUserID(context.Background(), userID),
			setupMock: func(m *mockAssetRepo) {
				m.listAssetFn = func(ctx context.Context, req *domain.ListAssetRequest) (*[]domain.Asset, int, error) {
					return &[]domain.Asset{}, 15, nil
				}
			},
			payload: domain.ListAssetRequest{
				PaginationRequest: pkg.PaginationRequest{
					Page:  new(0),
					Limit: new(10),
				},
			},
			wantStatus:    http.StatusOK,
			wantRepoCalls: 1,
			checkResp: func(t *testing.T, resp pkg.Response) {
				t.Helper()
				if resp.PaginationMeta == nil {
					t.Fatal("expected non-nil PaginationMeta")
				}
				if resp.PaginationMeta.Page != 1 || resp.PaginationMeta.TotalPages != 2 {
					t.Fatalf("expected default page=1 totalPages=2, got %+v", *resp.PaginationMeta)
				}
			},
		},
		{
			name: "tanpa Limit mengembalikan PaginationMeta zero value",
			ctx:  pkg.WithUserID(context.Background(), userID),
			setupMock: func(m *mockAssetRepo) {
				m.listAssetFn = func(ctx context.Context, req *domain.ListAssetRequest) (*[]domain.Asset, int, error) {
					return &[]domain.Asset{}, 15, nil
				}
			},
			payload: domain.ListAssetRequest{
				PaginationRequest: pkg.PaginationRequest{
					Page:  new(1),
					Limit: nil,
				},
			},
			wantStatus:    http.StatusOK,
			wantRepoCalls: 1,
			checkResp: func(t *testing.T, resp pkg.Response) {
				t.Helper()
				if resp.PaginationMeta == nil {
					t.Fatal("expected non-nil PaginationMeta")
				}
				if resp.PaginationMeta.Page != 0 || resp.PaginationMeta.Limit != 0 || resp.PaginationMeta.Total != 0 || resp.PaginationMeta.TotalPages != 0 {
					t.Fatalf("expected zero PaginationMeta, got %+v", *resp.PaginationMeta)
				}
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := &mockAssetRepo{}
			if tc.setupMock != nil {
				tc.setupMock(repo)
			}

			uc := NewAssetUsecase(repo, nil, nil)
			resp := uc.ListAsset(tc.ctx, &tc.payload)

			if resp.Status.Code != tc.wantStatus {
				t.Fatalf("expected status %d, got %d", tc.wantStatus, resp.Status.Code)
			}
			if repo.listAssetCalled != tc.wantRepoCalls {
				t.Fatalf("expected repo.ListAsset called %d times, got %d calls", tc.wantRepoCalls, repo.listAssetCalled)
			}
			if tc.wantRepoCalls > 0 {
				if repo.gotListReq == nil || repo.gotListReq.UserId != userID {
					t.Fatalf("expected req.UserId overwritten to %s, got %+v", userID, repo.gotListReq)
				}
			}
			if tc.checkResp != nil {
				tc.checkResp(t, resp)
			}
		})
	}
}

func TestAssetUsecase_Create(t *testing.T) {
	userID := uuid.New()
	attackerID := uuid.New()
	categoryID := uuid.New()

	extractValidationErrors := func(t *testing.T, resp pkg.Response) []validator.ValidationErrResponse {
		t.Helper()
		if resp.Status.Message != constant.ErrValidation {
			t.Fatalf("expected message %q, got %q", constant.ErrValidation, resp.Status.Message)
		}
		dataMap, ok := resp.Data.(map[string]any)
		if !ok {
			t.Fatalf("expected resp.Data to be map[string]any, got %T", resp.Data)
		}
		errs, ok := dataMap["errors"].([]validator.ValidationErrResponse)
		if !ok || len(errs) == 0 {
			t.Fatalf("expected non-empty []validator.ValidationErrResponse, got %#v", dataMap["errors"])
		}
		return errs
	}

	tests := []struct {
		name            string
		ctx             context.Context
		payload         domain.CreateAsset
		setupMock       func(m *mockAssetRepo)
		wantStatus      int
		wantGetCatCalls int
		wantInsertCalls int
		checkResp       func(t *testing.T, resp pkg.Response, repo *mockAssetRepo)
	}{
		{
			name:            "tanpa user_id di context balas 401 dan tidak panggil repo",
			ctx:             context.Background(),
			payload:         domain.CreateAsset{CategoryID: categoryID},
			wantStatus:      http.StatusUnauthorized,
			wantGetCatCalls: 0,
			wantInsertCalls: 0,
		},
		{
			name:    "kategori tidak ditemukan atau bukan milik user balas 404",
			ctx:     pkg.WithUserID(context.Background(), userID),
			payload: domain.CreateAsset{CategoryID: categoryID, UserId: attackerID},
			setupMock: func(m *mockAssetRepo) {
				m.getCategoryByIDFn = func(ctx context.Context, id, uid uuid.UUID) (*domain.Category, error) {
					return nil, errors.New(constant.ErrNotFound)
				}
			},
			wantStatus:      http.StatusNotFound,
			wantGetCatCalls: 1,
			wantInsertCalls: 0,
			checkResp: func(t *testing.T, resp pkg.Response, repo *mockAssetRepo) {
				t.Helper()
				if resp.Status.Message != constant.ErrNotFound {
					t.Fatalf("expected message %q, got %q", constant.ErrNotFound, resp.Status.Message)
				}
				if resp.Data != nil {
					t.Fatalf("expected nil data on 404, got %#v", resp.Data)
				}
			},
		},
		{
			name:    "repo.GetCategoryByID error DB mentah balas 500 generik",
			ctx:     pkg.WithUserID(context.Background(), userID),
			payload: domain.CreateAsset{CategoryID: categoryID, UserId: attackerID},
			setupMock: func(m *mockAssetRepo) {
				m.getCategoryByIDFn = func(ctx context.Context, id, uid uuid.UUID) (*domain.Category, error) {
					return nil, errors.New(`pq: relation "asset_categories" does not exist`)
				}
			},
			wantStatus:      http.StatusInternalServerError,
			wantGetCatCalls: 1,
			wantInsertCalls: 0,
			checkResp: func(t *testing.T, resp pkg.Response, repo *mockAssetRepo) {
				t.Helper()
				if resp.Status.Message != constant.ErrServer {
					t.Fatalf("expected message %q, got %q", constant.ErrServer, resp.Status.Message)
				}
				if resp.Data != nil {
					t.Fatalf("expected nil data on 500, got %#v", resp.Data)
				}
			},
		},
		{
			name: "validasi details gagal saat marshal (chan int) balas 422",
			ctx:  pkg.WithUserID(context.Background(), userID),
			payload: domain.CreateAsset{
				CategoryID: categoryID,
				Details:    make(chan int),
				UserId:     attackerID,
			},
			setupMock: func(m *mockAssetRepo) {
				m.getCategoryByIDFn = func(ctx context.Context, id, uid uuid.UUID) (*domain.Category, error) {
					return &domain.Category{Id: categoryID, BaseType: "liquid"}, nil
				}
			},
			wantStatus:      http.StatusUnprocessableEntity,
			wantGetCatCalls: 1,
			wantInsertCalls: 0,
			checkResp: func(t *testing.T, resp pkg.Response, repo *mockAssetRepo) {
				t.Helper()
				errs := extractValidationErrors(t, resp)
				if errs[0].Field != "details" {
					t.Fatalf("expected field %q, got %q", "details", errs[0].Field)
				}
			},
		},
		{
			name: "validasi details gagal saat unmarshal ke struct (string invalid) balas 422",
			ctx:  pkg.WithUserID(context.Background(), userID),
			payload: domain.CreateAsset{
				UserId:     attackerID,
				CategoryID: categoryID,
				Details:    "invalid",
			},
			setupMock: func(m *mockAssetRepo) {
				m.getCategoryByIDFn = func(ctx context.Context, id, uid uuid.UUID) (*domain.Category, error) {
					return &domain.Category{Id: categoryID, BaseType: "liquid"}, nil
				}
			},
			wantStatus:      http.StatusUnprocessableEntity,
			wantGetCatCalls: 1,
			wantInsertCalls: 0,
			checkResp: func(t *testing.T, resp pkg.Response, repo *mockAssetRepo) {
				t.Helper()
				errs := extractValidationErrors(t, resp)
				if errs[0].Field != "details" {
					t.Fatalf("expected field %q, got %q", "details", errs[0].Field)
				}
			},
		},
		{
			name: "validasi details gagal pada BaseType liquid (platform_name kosong) balas 422 dengan prefix details.",
			ctx:  pkg.WithUserID(context.Background(), userID),
			payload: domain.CreateAsset{
				UserId:     attackerID,
				CategoryID: categoryID,
				Details: map[string]any{
					"account_name": "Tabungan Utama",
				},
			},
			setupMock: func(m *mockAssetRepo) {
				m.getCategoryByIDFn = func(ctx context.Context, id, uid uuid.UUID) (*domain.Category, error) {
					return &domain.Category{Id: categoryID, BaseType: "liquid"}, nil
				}
			},
			wantStatus:      http.StatusUnprocessableEntity,
			wantGetCatCalls: 1,
			wantInsertCalls: 0,
			checkResp: func(t *testing.T, resp pkg.Response, repo *mockAssetRepo) {
				t.Helper()
				errs := extractValidationErrors(t, resp)
				foundPlatform := false
				for _, e := range errs {
					if !strings.HasPrefix(e.Field, "details.") {
						t.Fatalf("expected field to have prefix %q, got %q", "details.", e.Field)
					}
					if e.Field == "details.platform_name" {
						foundPlatform = true
					}
				}
				if !foundPlatform {
					t.Fatalf("expected error on details.platform_name, got %+v", errs)
				}
			},
		},
		{
			name: "validasi details gagal pada BaseType physical (model & purchase_year kosong) balas 422 dengan prefix details.",
			ctx:  pkg.WithUserID(context.Background(), userID),
			payload: domain.CreateAsset{
				UserId:     attackerID,
				CategoryID: categoryID,
				Details:    map[string]any{},
			},
			setupMock: func(m *mockAssetRepo) {
				m.getCategoryByIDFn = func(ctx context.Context, id, uid uuid.UUID) (*domain.Category, error) {
					return &domain.Category{Id: categoryID, BaseType: "physical"}, nil
				}
			},
			wantStatus:      http.StatusUnprocessableEntity,
			wantGetCatCalls: 1,
			wantInsertCalls: 0,
			checkResp: func(t *testing.T, resp pkg.Response, repo *mockAssetRepo) {
				t.Helper()
				errs := extractValidationErrors(t, resp)
				for _, e := range errs {
					if !strings.HasPrefix(e.Field, "details.") {
						t.Fatalf("expected field to have prefix %q, got %q", "details.", e.Field)
					}
				}
			},
		},
		{
			name: "validasi details gagal pada investment SupportsTicker true tapi ticker_symbol spasi balas 422",
			ctx:  pkg.WithUserID(context.Background(), userID),
			payload: domain.CreateAsset{
				UserId:     attackerID,
				CategoryID: categoryID,
				Details: map[string]any{
					"platform_name": "Stockbit",
					"ticker_symbol": "   ",
					"average_price": "9500",
					"quantity":      "100",
				},
			},
			setupMock: func(m *mockAssetRepo) {
				m.getCategoryByIDFn = func(ctx context.Context, id, uid uuid.UUID) (*domain.Category, error) {
					return &domain.Category{
						Id:             categoryID,
						BaseType:       "investment",
						SupportsTicker: true,
					}, nil
				}
			},
			wantStatus:      http.StatusUnprocessableEntity,
			wantGetCatCalls: 1,
			wantInsertCalls: 0,
			checkResp: func(t *testing.T, resp pkg.Response, repo *mockAssetRepo) {
				t.Helper()
				errs := extractValidationErrors(t, resp)
				foundTicker := false
				for _, e := range errs {
					if !strings.HasPrefix(e.Field, "details.") {
						t.Fatalf("expected field to have prefix %q, got %q", "details.", e.Field)
					}
					if e.Field == "details.ticker_symbol" {
						foundTicker = true
					}
				}
				if !foundTicker {
					t.Fatalf("expected error on details.ticker_symbol, got %+v", errs)
				}
			},
		},
		{
			name: "repo.Insert error DB mentah balas 500 dengan message generik",
			ctx:  pkg.WithUserID(context.Background(), userID),
			payload: domain.CreateAsset{
				UserId:       attackerID,
				CategoryID:   categoryID,
				Name:         "BCA Tabungan",
				CurrentValue: new(decimal.NewFromInt(5000000)),
				IsActive:     new(true),
				Details: map[string]any{
					"platform_name": "BCA",
				},
			},
			setupMock: func(m *mockAssetRepo) {
				m.getCategoryByIDFn = func(ctx context.Context, id, uid uuid.UUID) (*domain.Category, error) {
					return &domain.Category{Id: categoryID, BaseType: "liquid"}, nil
				}
				m.insertFn = func(ctx context.Context, data *domain.AssetDB) error {
					return errors.New(`pq: duplicate key value violates unique constraint "assets_pkey"`)
				}
			},
			wantStatus:      http.StatusInternalServerError,
			wantGetCatCalls: 1,
			wantInsertCalls: 1,
			checkResp: func(t *testing.T, resp pkg.Response, repo *mockAssetRepo) {
				t.Helper()
				if resp.Status.Message != constant.ErrServer {
					t.Fatalf("expected message %q, got %q", constant.ErrServer, resp.Status.Message)
				}
				if resp.Data != nil {
					t.Fatalf("expected nil data on 500, got %#v", resp.Data)
				}
			},
		},
		{
			name: "sukses create dengan UserId attacker ditimpa userID dari ctx",
			ctx:  pkg.WithUserID(context.Background(), userID),
			payload: domain.CreateAsset{
				UserId:       attackerID,
				CategoryID:   categoryID,
				Name:         "Saham BBCA",
				CurrentValue: new(decimal.NewFromInt(15000000)),
				IsActive:     new(true),
				Details: map[string]any{
					"platform_name": "Stockbit",
					"ticker_symbol": "BBCA",
					"average_price": "9500",
					"quantity":      "100",
				},
			},
			setupMock: func(m *mockAssetRepo) {
				m.getCategoryByIDFn = func(ctx context.Context, id, uid uuid.UUID) (*domain.Category, error) {
					return &domain.Category{
						Id:             categoryID,
						BaseType:       "investment",
						SupportsTicker: true,
					}, nil
				}
				m.insertFn = func(ctx context.Context, data *domain.AssetDB) error {
					return nil
				}
			},
			wantStatus:      http.StatusCreated,
			wantGetCatCalls: 1,
			wantInsertCalls: 1,
			checkResp: func(t *testing.T, resp pkg.Response, repo *mockAssetRepo) {
				t.Helper()
				if resp.Data != nil {
					t.Fatalf("expected nil data on 201, got %#v", resp.Data)
				}
				if repo.gotInsertData == nil {
					t.Fatal("expected non-nil AssetDB passed to Insert")
				}
				got := repo.gotInsertData
				if got.UserId != userID {
					t.Fatalf("expected AssetDB.UserId %s (not attacker %s), got %s", userID, attackerID, got.UserId)
				}
				if got.CategoryID != categoryID {
					t.Fatalf("expected AssetDB.CategoryID %s, got %s", categoryID, got.CategoryID)
				}
				if got.Name != "Saham BBCA" {
					t.Fatalf("expected AssetDB.Name %q, got %q", "Saham BBCA", got.Name)
				}
				if !got.CurrentValue.Equal(decimal.NewFromInt(15000000)) {
					t.Fatalf("expected AssetDB.CurrentValue 15000000, got %s", got.CurrentValue)
				}
				if !got.IsActive {
					t.Fatal("expected AssetDB.IsActive true, got false")
				}

				detailsBytes, ok := got.Details.([]byte)
				if !ok {
					t.Fatalf("expected AssetDB.Details to be []byte, got %T", got.Details)
				}
				var parsed map[string]any
				if err := json.Unmarshal(detailsBytes, &parsed); err != nil {
					t.Fatalf("expected valid JSON in AssetDB.Details, got error: %v", err)
				}
				if parsed["platform_name"] != "Stockbit" || parsed["ticker_symbol"] != "BBCA" {
					t.Fatalf("unexpected parsed Details JSON: %+v", parsed)
				}
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := &mockAssetRepo{}
			if tc.setupMock != nil {
				tc.setupMock(repo)
			}

			uc := NewAssetUsecase(repo, nil, nil)
			resp := uc.Create(tc.ctx, &tc.payload)

			if resp.Status.Code != tc.wantStatus {
				t.Fatalf("expected status %d, got %d", tc.wantStatus, resp.Status.Code)
			}
			if repo.getCategoryByIDCalled != tc.wantGetCatCalls {
				t.Fatalf("expected repo.GetCategoryByID called %d times, got %d", tc.wantGetCatCalls, repo.getCategoryByIDCalled)
			}
			if repo.insertCalled != tc.wantInsertCalls {
				t.Fatalf("expected repo.Insert called %d times, got %d", tc.wantInsertCalls, repo.insertCalled)
			}
			if tc.wantGetCatCalls > 0 {
				if repo.gotCategoryID != categoryID {
					t.Fatalf("expected GetCategoryByID categoryID %s, got %s", categoryID, repo.gotCategoryID)
				}
				if repo.gotCategoryUserID != userID {
					t.Fatalf("expected GetCategoryByID userID %s (not attacker %s), got %s", userID, attackerID, repo.gotCategoryUserID)
				}
			}
			if tc.checkResp != nil {
				tc.checkResp(t, resp, repo)
			}
		})
	}
}

func TestAssetUsecase_Update(t *testing.T) {
	userID := uuid.New()
	attackerID := uuid.New()
	assetID := uuid.New()
	categoryID := uuid.New()

	extractValidationErrors := func(t *testing.T, resp pkg.Response) []validator.ValidationErrResponse {
		t.Helper()
		if resp.Status.Message != constant.ErrValidation {
			t.Fatalf("expected message %q, got %q", constant.ErrValidation, resp.Status.Message)
		}
		dataMap, ok := resp.Data.(map[string]any)
		if !ok {
			t.Fatalf("expected resp.Data to be map[string]any, got %T", resp.Data)
		}
		errs, ok := dataMap["errors"].([]validator.ValidationErrResponse)
		if !ok || len(errs) == 0 {
			t.Fatalf("expected non-empty []validator.ValidationErrResponse, got %#v", dataMap["errors"])
		}
		return errs
	}

	tests := []struct {
		name            string
		ctx             context.Context
		payload         domain.UpdateAsset
		setupMock       func(m *mockAssetRepo)
		wantStatus      int
		wantGetCatCalls int
		wantUpdateCalls int
		checkResp       func(t *testing.T, resp pkg.Response, repo *mockAssetRepo)
	}{
		{
			name:            "tanpa user_id di context balas 401 dan tidak panggil repo",
			ctx:             context.Background(),
			payload:         domain.UpdateAsset{ID: assetID, UserId: attackerID, CategoryID: categoryID},
			wantStatus:      http.StatusUnauthorized,
			wantGetCatCalls: 0,
			wantUpdateCalls: 0,
		},
		{
			name:    "kategori tidak ditemukan atau bukan milik user balas 404",
			ctx:     pkg.WithUserID(context.Background(), userID),
			payload: domain.UpdateAsset{ID: assetID, UserId: attackerID, CategoryID: categoryID},
			setupMock: func(m *mockAssetRepo) {
				m.getCategoryByIDFn = func(ctx context.Context, id, uid uuid.UUID) (*domain.Category, error) {
					return nil, errors.New(constant.ErrNotFound)
				}
			},
			wantStatus:      http.StatusNotFound,
			wantGetCatCalls: 1,
			wantUpdateCalls: 0,
			checkResp: func(t *testing.T, resp pkg.Response, repo *mockAssetRepo) {
				t.Helper()
				if resp.Status.Message != constant.ErrNotFound {
					t.Fatalf("expected message %q, got %q", constant.ErrNotFound, resp.Status.Message)
				}
				if resp.Data != nil {
					t.Fatalf("expected nil data on 404, got %#v", resp.Data)
				}
			},
		},
		{
			name:    "repo.GetCategoryByID error DB mentah balas 500 generik",
			ctx:     pkg.WithUserID(context.Background(), userID),
			payload: domain.UpdateAsset{ID: assetID, UserId: attackerID, CategoryID: categoryID},
			setupMock: func(m *mockAssetRepo) {
				m.getCategoryByIDFn = func(ctx context.Context, id, uid uuid.UUID) (*domain.Category, error) {
					return nil, errors.New(`pq: relation "asset_categories" does not exist`)
				}
			},
			wantStatus:      http.StatusInternalServerError,
			wantGetCatCalls: 1,
			wantUpdateCalls: 0,
			checkResp: func(t *testing.T, resp pkg.Response, repo *mockAssetRepo) {
				t.Helper()
				if resp.Status.Message != constant.ErrServer {
					t.Fatalf("expected message %q, got %q", constant.ErrServer, resp.Status.Message)
				}
				if resp.Data != nil {
					t.Fatalf("expected nil data on 500, got %#v", resp.Data)
				}
			},
		},
		{
			name: "validasi details gagal saat marshal (chan int) balas 422",
			ctx:  pkg.WithUserID(context.Background(), userID),
			payload: domain.UpdateAsset{
				ID:         assetID,
				UserId:     attackerID,
				CategoryID: categoryID,
				Details:    make(chan int),
			},
			setupMock: func(m *mockAssetRepo) {
				m.getCategoryByIDFn = func(ctx context.Context, id, uid uuid.UUID) (*domain.Category, error) {
					return &domain.Category{Id: categoryID, BaseType: "liquid"}, nil
				}
			},
			wantStatus:      http.StatusUnprocessableEntity,
			wantGetCatCalls: 1,
			wantUpdateCalls: 0,
			checkResp: func(t *testing.T, resp pkg.Response, repo *mockAssetRepo) {
				t.Helper()
				errs := extractValidationErrors(t, resp)
				if errs[0].Field != "details" {
					t.Fatalf("expected field %q, got %q", "details", errs[0].Field)
				}
			},
		},
		{
			name: "validasi details gagal saat unmarshal ke struct (string invalid) balas 422",
			ctx:  pkg.WithUserID(context.Background(), userID),
			payload: domain.UpdateAsset{
				ID:         assetID,
				UserId:     attackerID,
				CategoryID: categoryID,
				Details:    "invalid",
			},
			setupMock: func(m *mockAssetRepo) {
				m.getCategoryByIDFn = func(ctx context.Context, id, uid uuid.UUID) (*domain.Category, error) {
					return &domain.Category{Id: categoryID, BaseType: "liquid"}, nil
				}
			},
			wantStatus:      http.StatusUnprocessableEntity,
			wantGetCatCalls: 1,
			wantUpdateCalls: 0,
			checkResp: func(t *testing.T, resp pkg.Response, repo *mockAssetRepo) {
				t.Helper()
				errs := extractValidationErrors(t, resp)
				if errs[0].Field != "details" {
					t.Fatalf("expected field %q, got %q", "details", errs[0].Field)
				}
			},
		},
		{
			name: "validasi details gagal pada BaseType liquid (platform_name kosong) balas 422 dengan prefix details.",
			ctx:  pkg.WithUserID(context.Background(), userID),
			payload: domain.UpdateAsset{
				ID:         assetID,
				UserId:     attackerID,
				CategoryID: categoryID,
				Details: map[string]any{
					"account_name": "Tabungan Utama",
				},
			},
			setupMock: func(m *mockAssetRepo) {
				m.getCategoryByIDFn = func(ctx context.Context, id, uid uuid.UUID) (*domain.Category, error) {
					return &domain.Category{Id: categoryID, BaseType: "liquid"}, nil
				}
			},
			wantStatus:      http.StatusUnprocessableEntity,
			wantGetCatCalls: 1,
			wantUpdateCalls: 0,
			checkResp: func(t *testing.T, resp pkg.Response, repo *mockAssetRepo) {
				t.Helper()
				errs := extractValidationErrors(t, resp)
				foundPlatform := false
				for _, e := range errs {
					if !strings.HasPrefix(e.Field, "details.") {
						t.Fatalf("expected field to have prefix %q, got %q", "details.", e.Field)
					}
					if e.Field == "details.platform_name" {
						foundPlatform = true
					}
				}
				if !foundPlatform {
					t.Fatalf("expected error on details.platform_name, got %+v", errs)
				}
			},
		},
		{
			name: "validasi details gagal pada BaseType physical (model & purchase_year kosong) balas 422 dengan prefix details.",
			ctx:  pkg.WithUserID(context.Background(), userID),
			payload: domain.UpdateAsset{
				ID:         assetID,
				UserId:     attackerID,
				CategoryID: categoryID,
				Details:    map[string]any{},
			},
			setupMock: func(m *mockAssetRepo) {
				m.getCategoryByIDFn = func(ctx context.Context, id, uid uuid.UUID) (*domain.Category, error) {
					return &domain.Category{Id: categoryID, BaseType: "physical"}, nil
				}
			},
			wantStatus:      http.StatusUnprocessableEntity,
			wantGetCatCalls: 1,
			wantUpdateCalls: 0,
			checkResp: func(t *testing.T, resp pkg.Response, repo *mockAssetRepo) {
				t.Helper()
				errs := extractValidationErrors(t, resp)
				for _, e := range errs {
					if !strings.HasPrefix(e.Field, "details.") {
						t.Fatalf("expected field to have prefix %q, got %q", "details.", e.Field)
					}
				}
			},
		},
		{
			name: "validasi details gagal pada investment SupportsTicker true tapi ticker_symbol spasi balas 422",
			ctx:  pkg.WithUserID(context.Background(), userID),
			payload: domain.UpdateAsset{
				ID:         assetID,
				UserId:     attackerID,
				CategoryID: categoryID,
				Details: map[string]any{
					"platform_name": "Stockbit",
					"ticker_symbol": "   ",
					"average_price": "9500",
					"quantity":      "100",
				},
			},
			setupMock: func(m *mockAssetRepo) {
				m.getCategoryByIDFn = func(ctx context.Context, id, uid uuid.UUID) (*domain.Category, error) {
					return &domain.Category{
						Id:             categoryID,
						BaseType:       "investment",
						SupportsTicker: true,
					}, nil
				}
			},
			wantStatus:      http.StatusUnprocessableEntity,
			wantGetCatCalls: 1,
			wantUpdateCalls: 0,
			checkResp: func(t *testing.T, resp pkg.Response, repo *mockAssetRepo) {
				t.Helper()
				errs := extractValidationErrors(t, resp)
				foundTicker := false
				for _, e := range errs {
					if !strings.HasPrefix(e.Field, "details.") {
						t.Fatalf("expected field to have prefix %q, got %q", "details.", e.Field)
					}
					if e.Field == "details.ticker_symbol" {
						foundTicker = true
					}
				}
				if !foundTicker {
					t.Fatalf("expected error on details.ticker_symbol, got %+v", errs)
				}
			},
		},
		{
			name: "repo.Update error DB mentah balas 500 dengan message generik",
			ctx:  pkg.WithUserID(context.Background(), userID),
			payload: domain.UpdateAsset{
				ID:           assetID,
				UserId:       attackerID,
				CategoryID:   categoryID,
				Name:         "BCA Tabungan",
				CurrentValue: new(decimal.NewFromInt(5000000)),
				IsActive:     new(true),
				Details: map[string]any{
					"platform_name": "BCA",
				},
			},
			setupMock: func(m *mockAssetRepo) {
				m.getCategoryByIDFn = func(ctx context.Context, id, uid uuid.UUID) (*domain.Category, error) {
					return &domain.Category{Id: categoryID, BaseType: "liquid"}, nil
				}
				m.updateFn = func(ctx context.Context, data *domain.AssetDB) error {
					return errors.New(`pq: connection reset by peer`)
				}
			},
			wantStatus:      http.StatusInternalServerError,
			wantGetCatCalls: 1,
			wantUpdateCalls: 1,
			checkResp: func(t *testing.T, resp pkg.Response, repo *mockAssetRepo) {
				t.Helper()
				if resp.Status.Message != constant.ErrServer {
					t.Fatalf("expected message %q, got %q", constant.ErrServer, resp.Status.Message)
				}
				if resp.Data != nil {
					t.Fatalf("expected nil data on 500, got %#v", resp.Data)
				}
			},
		},
		{
			name: "sukses update dengan UserId attacker ditimpa userID dari ctx",
			ctx:  pkg.WithUserID(context.Background(), userID),
			payload: domain.UpdateAsset{
				ID:           assetID,
				UserId:       attackerID,
				CategoryID:   categoryID,
				Name:         "Saham BBCA Updated",
				CurrentValue: new(decimal.NewFromInt(20000000)),
				IsActive:     new(false),
				Details: map[string]any{
					"platform_name": "Stockbit",
					"ticker_symbol": "BBCA",
					"average_price": "9800",
					"quantity":      "200",
				},
			},
			setupMock: func(m *mockAssetRepo) {
				m.getCategoryByIDFn = func(ctx context.Context, id, uid uuid.UUID) (*domain.Category, error) {
					return &domain.Category{
						Id:             categoryID,
						BaseType:       "investment",
						SupportsTicker: true,
					}, nil
				}
				m.updateFn = func(ctx context.Context, data *domain.AssetDB) error {
					return nil
				}
			},
			wantStatus:      http.StatusOK,
			wantGetCatCalls: 1,
			wantUpdateCalls: 1,
			checkResp: func(t *testing.T, resp pkg.Response, repo *mockAssetRepo) {
				t.Helper()
				if resp.Data != nil {
					t.Fatalf("expected nil data on 200, got %#v", resp.Data)
				}
				if repo.gotUpdateData == nil {
					t.Fatal("expected non-nil AssetDB passed to Update")
				}
				got := repo.gotUpdateData
				if got.ID != assetID {
					t.Fatalf("expected AssetDB.ID %s, got %s", assetID, got.ID)
				}
				if got.UserId != userID {
					t.Fatalf("expected AssetDB.UserId %s (not attacker %s), got %s", userID, attackerID, got.UserId)
				}
				if got.CategoryID != categoryID {
					t.Fatalf("expected AssetDB.CategoryID %s, got %s", categoryID, got.CategoryID)
				}
				if got.Name != "Saham BBCA Updated" {
					t.Fatalf("expected AssetDB.Name %q, got %q", "Saham BBCA Updated", got.Name)
				}
				if !got.CurrentValue.Equal(decimal.NewFromInt(20000000)) {
					t.Fatalf("expected AssetDB.CurrentValue 20000000, got %s", got.CurrentValue)
				}
				if got.IsActive {
					t.Fatal("expected AssetDB.IsActive false, got true")
				}

				detailsBytes, ok := got.Details.([]byte)
				if !ok {
					t.Fatalf("expected AssetDB.Details to be []byte, got %T", got.Details)
				}
				var parsed map[string]any
				if err := json.Unmarshal(detailsBytes, &parsed); err != nil {
					t.Fatalf("expected valid JSON in AssetDB.Details, got error: %v", err)
				}
				if parsed["platform_name"] != "Stockbit" || parsed["ticker_symbol"] != "BBCA" {
					t.Fatalf("unexpected parsed Details JSON: %+v", parsed)
				}
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := &mockAssetRepo{}
			if tc.setupMock != nil {
				tc.setupMock(repo)
			}

			uc := NewAssetUsecase(repo, nil, nil)
			resp := uc.Update(tc.ctx, &tc.payload)

			if resp.Status.Code != tc.wantStatus {
				t.Fatalf("expected status %d, got %d", tc.wantStatus, resp.Status.Code)
			}
			if repo.getCategoryByIDCalled != tc.wantGetCatCalls {
				t.Fatalf("expected repo.GetCategoryByID called %d times, got %d", tc.wantGetCatCalls, repo.getCategoryByIDCalled)
			}
			if repo.updateCalled != tc.wantUpdateCalls {
				t.Fatalf("expected repo.Update called %d times, got %d", tc.wantUpdateCalls, repo.updateCalled)
			}
			if tc.wantGetCatCalls > 0 {
				if repo.gotCategoryID != categoryID {
					t.Fatalf("expected GetCategoryByID categoryID %s, got %s", categoryID, repo.gotCategoryID)
				}
				if repo.gotCategoryUserID != userID {
					t.Fatalf("expected GetCategoryByID userID %s (not attacker %s), got %s", userID, attackerID, repo.gotCategoryUserID)
				}
			}
			if tc.wantUpdateCalls > 0 {
				if repo.gotUpdateData == nil || repo.gotUpdateData.UserId != userID {
					t.Fatalf("expected Update AssetDB.UserId %s (not attacker %s), got %+v", userID, attackerID, repo.gotUpdateData)
				}
			}
			if tc.checkResp != nil {
				tc.checkResp(t, resp, repo)
			}
		})
	}
}

func TestAssetUsecase_Delete(t *testing.T) {
	userID := uuid.New()
	attackerID := uuid.New()
	assetID := uuid.New()

	tests := []struct {
		name            string
		ctx             context.Context
		assetID         uuid.UUID
		setupMock       func(m *mockAssetRepo)
		wantStatus      int
		wantDeleteCalls int
		wantRepoUserID  uuid.UUID
		checkResp       func(t *testing.T, resp pkg.Response, repo *mockAssetRepo)
	}{
		{
			name:            "tanpa user_id di context balas 401 dan tidak panggil Delete",
			ctx:             context.Background(),
			assetID:         assetID,
			wantStatus:      http.StatusUnauthorized,
			wantDeleteCalls: 0,
		},
		{
			name:    "repo.Delete error DB mentah balas 500 dengan message generik",
			ctx:     pkg.WithUserID(context.Background(), userID),
			assetID: assetID,
			setupMock: func(m *mockAssetRepo) {
				m.deleteFn = func(ctx context.Context, id, uid uuid.UUID) error {
					return errors.New(`pq: update or delete on table "assets" violates foreign key constraint`)
				}
			},
			wantStatus:      http.StatusInternalServerError,
			wantDeleteCalls: 1,
			wantRepoUserID:  userID,
			checkResp: func(t *testing.T, resp pkg.Response, repo *mockAssetRepo) {
				t.Helper()
				if resp.Status.Message != constant.ErrServer {
					t.Fatalf("expected message %q, got %q", constant.ErrServer, resp.Status.Message)
				}
				if resp.Data != nil {
					t.Fatalf("expected nil data on 500, got %#v", resp.Data)
				}
			},
		},
		{
			name:    "sukses delete dengan userID dari context balas 200 dan Data nil",
			ctx:     pkg.WithUserID(context.Background(), userID),
			assetID: assetID,
			setupMock: func(m *mockAssetRepo) {
				m.deleteFn = func(ctx context.Context, id, uid uuid.UUID) error {
					return nil
				}
			},
			wantStatus:      http.StatusOK,
			wantDeleteCalls: 1,
			wantRepoUserID:  userID,
			checkResp: func(t *testing.T, resp pkg.Response, repo *mockAssetRepo) {
				t.Helper()
				if resp.Data != nil {
					t.Fatalf("expected nil data on 200, got %#v", resp.Data)
				}
			},
		},
		{
			name:    "delete asset bukan miliknya (attacker) tetap balas 200 tanpa menghapus data owner",
			ctx:     pkg.WithUserID(context.Background(), attackerID),
			assetID: assetID,
			setupMock: func(m *mockAssetRepo) {
				// Simulasi DELETE FROM assets WHERE id = $1 AND user_id = $2 -> 0 rows affected, err = nil
				ownerAssetDeleted := false
				m.deleteFn = func(ctx context.Context, id, uid uuid.UUID) error {
					if id == assetID && uid == userID {
						ownerAssetDeleted = true
					}
					if ownerAssetDeleted {
						t.Fatal("owner asset must not be deleted by attacker")
					}
					return nil
				}
			},
			wantStatus:      http.StatusOK,
			wantDeleteCalls: 1,
			wantRepoUserID:  attackerID,
			checkResp: func(t *testing.T, resp pkg.Response, repo *mockAssetRepo) {
				t.Helper()
				if resp.Data != nil {
					t.Fatalf("expected nil data on 200, got %#v", resp.Data)
				}
				if repo.gotDeleteUserID == userID {
					t.Fatalf("expected Delete scoped to caller %s, not owner %s", attackerID, userID)
				}
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := &mockAssetRepo{}
			if tc.setupMock != nil {
				tc.setupMock(repo)
			}

			uc := NewAssetUsecase(repo, nil, nil)
			resp := uc.Delete(tc.ctx, tc.assetID)

			if resp.Status.Code != tc.wantStatus {
				t.Fatalf("expected status %d, got %d", tc.wantStatus, resp.Status.Code)
			}
			if repo.deleteCalled != tc.wantDeleteCalls {
				t.Fatalf("expected repo.Delete called %d times, got %d", tc.wantDeleteCalls, repo.deleteCalled)
			}
			if tc.wantDeleteCalls > 0 {
				if repo.gotDeleteID != tc.assetID {
					t.Fatalf("expected Delete assetID %s, got %s", tc.assetID, repo.gotDeleteID)
				}
				if repo.gotDeleteUserID != tc.wantRepoUserID {
					t.Fatalf("expected Delete userID %s, got %s", tc.wantRepoUserID, repo.gotDeleteUserID)
				}
			}
			if tc.checkResp != nil {
				tc.checkResp(t, resp, repo)
			}
		})
	}
}

func TestAssetUsecase_ListAssetCategory(t *testing.T) {
	userID := uuid.New()
	catID1 := uuid.New()
	catID2 := uuid.New()

	tests := []struct {
		name          string
		ctx           context.Context
		setupMock     func(m *mockAssetRepo)
		wantStatus    int
		wantRepoCalls int
		checkResp     func(t *testing.T, resp pkg.Response, repo *mockAssetRepo)
	}{
		{
			name:          "tanpa user_id di context balas 401 dan tidak panggil ListCategory",
			ctx:           context.Background(),
			wantStatus:    http.StatusUnauthorized,
			wantRepoCalls: 0,
		},
		{
			name: "repo.ListCategory error DB mentah balas 500 dengan message generik",
			ctx:  pkg.WithUserID(context.Background(), userID),
			setupMock: func(m *mockAssetRepo) {
				m.listCategoryFn = func(ctx context.Context, uid uuid.UUID) (*[]domain.Category, error) {
					return nil, errors.New(`pq: relation "asset_categories" does not exist`)
				}
			},
			wantStatus:    http.StatusInternalServerError,
			wantRepoCalls: 1,
			checkResp: func(t *testing.T, resp pkg.Response, repo *mockAssetRepo) {
				t.Helper()
				if resp.Status.Message != constant.ErrServer {
					t.Fatalf("expected message %q, got %q", constant.ErrServer, resp.Status.Message)
				}
				if resp.Data != nil {
					t.Fatalf("expected nil data on 500, got %#v", resp.Data)
				}
			},
		},
		{
			name: "sukses ListAssetCategory balas 200 dengan daftar kategori milik user",
			ctx:  pkg.WithUserID(context.Background(), userID),
			setupMock: func(m *mockAssetRepo) {
				m.listCategoryFn = func(ctx context.Context, uid uuid.UUID) (*[]domain.Category, error) {
					return &[]domain.Category{
						{Id: catID1, UserID: userID, Name: "Cash", BaseType: "liquid", SupportsTicker: false},
						{Id: catID2, UserID: userID, Name: "Stock", BaseType: "investment", SupportsTicker: true},
					}, nil
				}
			},
			wantStatus:    http.StatusOK,
			wantRepoCalls: 1,
			checkResp: func(t *testing.T, resp pkg.Response, repo *mockAssetRepo) {
				t.Helper()
				cats, ok := resp.Data.(*[]domain.Category)
				if !ok || cats == nil {
					t.Fatalf("expected non-nil *[]domain.Category, got %T", resp.Data)
				}
				if len(*cats) != 2 {
					t.Fatalf("expected 2 categories, got %d", len(*cats))
				}
				if (*cats)[0].Id != catID1 || (*cats)[0].Name != "Cash" || (*cats)[0].BaseType != "liquid" {
					t.Fatalf("unexpected first category: %+v", (*cats)[0])
				}
				if (*cats)[1].Id != catID2 || (*cats)[1].Name != "Stock" || !(*cats)[1].SupportsTicker {
					t.Fatalf("unexpected second category: %+v", (*cats)[1])
				}
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := &mockAssetRepo{}
			if tc.setupMock != nil {
				tc.setupMock(repo)
			}

			uc := NewAssetUsecase(repo, nil, nil)
			resp := uc.ListAssetCategory(tc.ctx)

			if resp.Status.Code != tc.wantStatus {
				t.Fatalf("expected status %d, got %d", tc.wantStatus, resp.Status.Code)
			}
			if repo.listCategoryCalled != tc.wantRepoCalls {
				t.Fatalf("expected repo.ListCategory called %d times, got %d", tc.wantRepoCalls, repo.listCategoryCalled)
			}
			if tc.wantRepoCalls > 0 {
				if repo.gotListCategoryUserID != userID {
					t.Fatalf("expected ListCategory userID %s, got %s", userID, repo.gotListCategoryUserID)
				}
			}
			if tc.checkResp != nil {
				tc.checkResp(t, resp, repo)
			}
		})
	}
}

type mockYahooProvider struct {
	fetchPriceFn func(ctx context.Context, ticker string) (decimal.Decimal, error)

	mu            sync.Mutex
	calledTickers map[string]int

	called      atomic.Int32
	activeCalls atomic.Int32
	maxActive   atomic.Int32
}

func (m *mockYahooProvider) FetchPrice(ctx context.Context, ticker string) (decimal.Decimal, error) {
	m.called.Add(1)
	cur := m.activeCalls.Add(1)
	for {
		maxVal := m.maxActive.Load()
		if cur <= maxVal || m.maxActive.CompareAndSwap(maxVal, cur) {
			break
		}
	}
	defer m.activeCalls.Add(-1)

	m.mu.Lock()
	if m.calledTickers == nil {
		m.calledTickers = make(map[string]int)
	}

	m.calledTickers[ticker]++
	m.mu.Unlock()

	if m.fetchPriceFn != nil {
		return m.fetchPriceFn(ctx, ticker)
	}

	return decimal.Zero, nil
}

type txCtxKey struct{}

type mockTxManager struct {
	withTransactionFn func(ctx context.Context, fn func(ctx context.Context) error) error
	called            atomic.Int32
}

func (m *mockTxManager) WithTransaction(ctx context.Context, fn func(ctx context.Context) error) error {
	m.called.Add(1)

	if m.withTransactionFn != nil {
		return m.withTransactionFn(ctx, fn)
	}

	txCtx := context.WithValue(ctx, txCtxKey{}, true)
	return fn(txCtx)
}

func TestAssetUsecase_UpdateStockPrices(t *testing.T) {
	errGetTickers := errors.New(`pq: relation "assets" does not exist`)
	errFetch := errors.New("yahoo api timeout")
	errBeginTx := errors.New("failed to begin tx")
	errLock := errors.New("deadlock detected")
	errUpdate := errors.New("failed to update stock price")

	twelveTickers := make([]string, 12)
	twelvePrices := make(map[string]decimal.Decimal, 12)
	for i := range twelveTickers {
		tk := fmt.Sprintf("STK%02d", i+1)
		twelveTickers[i] = tk
		twelvePrices[tk] = decimal.NewFromInt(int64((i + 1) * 1000))
	}

	tests := []struct {
		name                   string
		ctx                    context.Context
		setupAssetMock         func(m *mockAssetRepo)
		setupMockYahooProvider func(m *mockYahooProvider)
		setupMockTxManager     func(m *mockTxManager)
		wantErr                error
		check                  func(t *testing.T, err error, repo *mockAssetRepo, yahoo *mockYahooProvider, tx *mockTxManager)
	}{
		{
			name: "GetTickers error mengembalikan error dan tidak memanggil dependensi lain",
			ctx:  context.Background(),
			setupAssetMock: func(m *mockAssetRepo) {
				m.getTickersFn = func(ctx context.Context) (*[]string, error) {
					return nil, errGetTickers
				}
			},
			wantErr: errGetTickers,
			check: func(t *testing.T, err error, repo *mockAssetRepo, yahoo *mockYahooProvider, tx *mockTxManager) {
				t.Helper()
				if yahoo.called.Load() != 0 {
					t.Fatalf("expected FetchPrice not called, got %d", yahoo.called.Load())
				}
				if tx.called.Load() != 0 {
					t.Fatalf("expected WithTransaction not called, got %d", tx.called.Load())
				}
				if repo.lockActiveStocksCalled.Load() != 0 || repo.updateStockPriceCalled.Load() != 0 {
					t.Fatalf("expected LockActiveStocks and UpdateStockPrice not called, got lock=%d update=%d",
						repo.lockActiveStocksCalled.Load(), repo.updateStockPriceCalled.Load())
				}
			},
		},
		{
			name: "GetTickers return (nil, nil) mengembalikan nil tanpa panic",
			ctx:  context.Background(),
			setupAssetMock: func(m *mockAssetRepo) {
				m.getTickersFn = func(ctx context.Context) (*[]string, error) {
					return nil, nil
				}
			},
			wantErr: nil,
			check: func(t *testing.T, err error, repo *mockAssetRepo, yahoo *mockYahooProvider, tx *mockTxManager) {
				t.Helper()
				if yahoo.called.Load() != 0 || tx.called.Load() != 0 ||
					repo.lockActiveStocksCalled.Load() != 0 || repo.updateStockPriceCalled.Load() != 0 {
					t.Fatalf("expected no other dependencies called, got yahoo=%d tx=%d lock=%d update=%d",
						yahoo.called.Load(), tx.called.Load(), repo.lockActiveStocksCalled.Load(), repo.updateStockPriceCalled.Load())
				}
			},
		},
		{
			name: "GetTickers return slice kosong mengembalikan nil",
			ctx:  context.Background(),
			setupAssetMock: func(m *mockAssetRepo) {
				m.getTickersFn = func(ctx context.Context) (*[]string, error) {
					return &[]string{}, nil
				}
			},
			wantErr: nil,
			check: func(t *testing.T, err error, repo *mockAssetRepo, yahoo *mockYahooProvider, tx *mockTxManager) {
				t.Helper()
				if yahoo.called.Load() != 0 || tx.called.Load() != 0 ||
					repo.lockActiveStocksCalled.Load() != 0 || repo.updateStockPriceCalled.Load() != 0 {
					t.Fatalf("expected no other dependencies called, got yahoo=%d tx=%d lock=%d update=%d",
						yahoo.called.Load(), tx.called.Load(), repo.lockActiveStocksCalled.Load(), repo.updateStockPriceCalled.Load())
				}
			},
		},
		{
			name: "FetchPrice error mengembalikan error dan tidak memanggil WithTransaction/Lock/Update",
			ctx:  context.Background(),
			setupAssetMock: func(m *mockAssetRepo) {
				m.getTickersFn = func(ctx context.Context) (*[]string, error) {
					return &[]string{"BBCA"}, nil
				}
			},
			setupMockYahooProvider: func(m *mockYahooProvider) {
				m.fetchPriceFn = func(ctx context.Context, ticker string) (decimal.Decimal, error) {
					return decimal.Zero, errFetch
				}
			},
			wantErr: errFetch,
			check: func(t *testing.T, err error, repo *mockAssetRepo, yahoo *mockYahooProvider, tx *mockTxManager) {
				t.Helper()
				if yahoo.called.Load() != 1 {
					t.Fatalf("expected FetchPrice called 1 time, got %d", yahoo.called.Load())
				}
				if tx.called.Load() != 0 {
					t.Fatalf("expected WithTransaction not called, got %d", tx.called.Load())
				}
				if repo.lockActiveStocksCalled.Load() != 0 || repo.updateStockPriceCalled.Load() != 0 {
					t.Fatalf("expected LockActiveStocks and UpdateStockPrice not called, got lock=%d update=%d",
						repo.lockActiveStocksCalled.Load(), repo.updateStockPriceCalled.Load())
				}
			},
		},
		{
			name: "WithTransaction error (gagal BEGIN) tidak memanggil LockActiveStocks & UpdateStockPrice",
			ctx:  context.Background(),
			setupAssetMock: func(m *mockAssetRepo) {
				m.getTickersFn = func(ctx context.Context) (*[]string, error) {
					return &[]string{"BBCA"}, nil
				}
			},
			setupMockYahooProvider: func(m *mockYahooProvider) {
				m.fetchPriceFn = func(ctx context.Context, ticker string) (decimal.Decimal, error) {
					return decimal.NewFromInt(9500), nil
				}
			},
			setupMockTxManager: func(m *mockTxManager) {
				m.withTransactionFn = func(ctx context.Context, fn func(ctx context.Context) error) error {
					return errBeginTx
				}
			},
			wantErr: errBeginTx,
			check: func(t *testing.T, err error, repo *mockAssetRepo, yahoo *mockYahooProvider, tx *mockTxManager) {
				t.Helper()
				if tx.called.Load() != 1 {
					t.Fatalf("expected WithTransaction called 1 time, got %d", tx.called.Load())
				}
				if repo.lockActiveStocksCalled.Load() != 0 || repo.updateStockPriceCalled.Load() != 0 {
					t.Fatalf("expected LockActiveStocks and UpdateStockPrice not called, got lock=%d update=%d",
						repo.lockActiveStocksCalled.Load(), repo.updateStockPriceCalled.Load())
				}
			},
		},
		{
			name: "LockActiveStocks error tidak memanggil UpdateStockPrice",
			ctx:  context.Background(),
			setupAssetMock: func(m *mockAssetRepo) {
				m.getTickersFn = func(ctx context.Context) (*[]string, error) {
					return &[]string{"BBCA"}, nil
				}
				m.lockActiveStocksFn = func(ctx context.Context, ticker string) error {
					return errLock
				}
			},
			setupMockYahooProvider: func(m *mockYahooProvider) {
				m.fetchPriceFn = func(ctx context.Context, ticker string) (decimal.Decimal, error) {
					return decimal.NewFromInt(9500), nil
				}
			},
			wantErr: errLock,
			check: func(t *testing.T, err error, repo *mockAssetRepo, yahoo *mockYahooProvider, tx *mockTxManager) {
				t.Helper()
				if repo.lockActiveStocksCalled.Load() != 1 {
					t.Fatalf("expected LockActiveStocks called 1 time, got %d", repo.lockActiveStocksCalled.Load())
				}
				if !repo.lockUsedTxCtx["BBCA"] {
					t.Fatal("expected LockActiveStocks to be called with txCtx")
				}
				if repo.updateStockPriceCalled.Load() != 0 {
					t.Fatalf("expected UpdateStockPrice not called, got %d", repo.updateStockPriceCalled.Load())
				}
			},
		},
		{
			name: "UpdateStockPrice error mengembalikan error setelah LockActiveStocks dengan txCtx",
			ctx:  context.Background(),
			setupAssetMock: func(m *mockAssetRepo) {
				m.getTickersFn = func(ctx context.Context) (*[]string, error) {
					return &[]string{"BBCA"}, nil
				}
				m.updateStockPriceFn = func(ctx context.Context, ticker string, price decimal.Decimal) error {
					return errUpdate
				}
			},
			setupMockYahooProvider: func(m *mockYahooProvider) {
				m.fetchPriceFn = func(ctx context.Context, ticker string) (decimal.Decimal, error) {
					return decimal.NewFromInt(9500), nil
				}
			},
			wantErr: errUpdate,
			check: func(t *testing.T, err error, repo *mockAssetRepo, yahoo *mockYahooProvider, tx *mockTxManager) {
				t.Helper()
				if repo.lockActiveStocksCalled.Load() != 1 || repo.updateStockPriceCalled.Load() != 1 {
					t.Fatalf("expected lock=1 update=1, got lock=%d update=%d",
						repo.lockActiveStocksCalled.Load(), repo.updateStockPriceCalled.Load())
				}
				if !repo.lockUsedTxCtx["BBCA"] || !repo.updateUsedTxCtx["BBCA"] {
					t.Fatal("expected LockActiveStocks and UpdateStockPrice to use txCtx")
				}
				order := repo.callOrders["BBCA"]
				if len(order) != 2 || order[0] != "lock" || order[1] != "update" {
					t.Fatalf("expected call order [lock update], got %v", order)
				}
			},
		},
		{
			name: "partial failure (3 ticker, 1 gagal di FetchPrice) 2 ticker lain tetap ter-update",
			ctx:  context.Background(),
			setupAssetMock: func(m *mockAssetRepo) {
				m.getTickersFn = func(ctx context.Context) (*[]string, error) {
					return &[]string{"BBCA", "BBRI", "TLKM"}, nil
				}
			},
			setupMockYahooProvider: func(m *mockYahooProvider) {
				m.fetchPriceFn = func(ctx context.Context, ticker string) (decimal.Decimal, error) {
					switch ticker {
					case "BBCA":
						return decimal.NewFromInt(9500), nil
					case "BBRI":
						return decimal.Zero, errFetch
					case "TLKM":
						return decimal.NewFromInt(3200), nil
					default:
						return decimal.Zero, nil
					}
				}
			},
			wantErr: errFetch,
			check: func(t *testing.T, err error, repo *mockAssetRepo, yahoo *mockYahooProvider, tx *mockTxManager) {
				t.Helper()
				if len(repo.updatedPrices) != 2 {
					t.Fatalf("expected 2 updated prices, got %d (%+v)", len(repo.updatedPrices), repo.updatedPrices)
				}
				if !repo.updatedPrices["BBCA"].Equal(decimal.NewFromInt(9500)) {
					t.Fatalf("expected BBCA price 9500, got %s", repo.updatedPrices["BBCA"])
				}
				if !repo.updatedPrices["TLKM"].Equal(decimal.NewFromInt(3200)) {
					t.Fatalf("expected TLKM price 3200, got %s", repo.updatedPrices["TLKM"])
				}
				if _, exists := repo.updatedPrices["BBRI"]; exists {
					t.Fatal("expected failed ticker BBRI not to be updated")
				}
			},
		},
		{
			name: "partial failure (3 ticker, 1 gagal di LockActiveStocks) 2 ticker lain tetap ter-update",
			ctx:  context.Background(),
			setupAssetMock: func(m *mockAssetRepo) {
				m.getTickersFn = func(ctx context.Context) (*[]string, error) {
					return &[]string{"BBCA", "BBRI", "TLKM"}, nil
				}
				m.lockActiveStocksFn = func(ctx context.Context, ticker string) error {
					if ticker == "BBRI" {
						return errLock
					}
					return nil
				}
			},
			setupMockYahooProvider: func(m *mockYahooProvider) {
				m.fetchPriceFn = func(ctx context.Context, ticker string) (decimal.Decimal, error) {
					switch ticker {
					case "BBCA":
						return decimal.NewFromInt(9500), nil
					case "BBRI":
						return decimal.NewFromInt(4800), nil
					case "TLKM":
						return decimal.NewFromInt(3200), nil
					default:
						return decimal.Zero, nil
					}
				}
			},
			wantErr: errLock,
			check: func(t *testing.T, err error, repo *mockAssetRepo, yahoo *mockYahooProvider, tx *mockTxManager) {
				t.Helper()
				if len(repo.updatedPrices) != 2 {
					t.Fatalf("expected 2 updated prices, got %d (%+v)", len(repo.updatedPrices), repo.updatedPrices)
				}
				if !repo.updatedPrices["BBCA"].Equal(decimal.NewFromInt(9500)) {
					t.Fatalf("expected BBCA price 9500, got %s", repo.updatedPrices["BBCA"])
				}
				if !repo.updatedPrices["TLKM"].Equal(decimal.NewFromInt(3200)) {
					t.Fatalf("expected TLKM price 3200, got %s", repo.updatedPrices["TLKM"])
				}
				if _, exists := repo.updatedPrices["BBRI"]; exists {
					t.Fatal("expected failed ticker BBRI not to be updated")
				}
			},
		},
		{
			name: "happy path + uji semaphore (12 ticker delay 15ms di FetchPrice)",
			ctx:  context.Background(),
			setupAssetMock: func(m *mockAssetRepo) {
				m.getTickersFn = func(ctx context.Context) (*[]string, error) {
					return &twelveTickers, nil
				}
			},
			setupMockYahooProvider: func(m *mockYahooProvider) {
				m.fetchPriceFn = func(ctx context.Context, ticker string) (decimal.Decimal, error) {
					time.Sleep(15 * time.Millisecond)
					return twelvePrices[ticker], nil
				}
			},
			wantErr: nil,
			check: func(t *testing.T, err error, repo *mockAssetRepo, yahoo *mockYahooProvider, tx *mockTxManager) {
				t.Helper()
				if yahoo.called.Load() != 12 {
					t.Fatalf("expected FetchPrice called 12 times, got %d", yahoo.called.Load())
				}
				if tx.called.Load() != 12 {
					t.Fatalf("expected WithTransaction called 12 times, got %d", tx.called.Load())
				}
				if len(repo.updatedPrices) != 12 {
					t.Fatalf("expected 12 updated prices, got %d", len(repo.updatedPrices))
				}

				for _, tk := range twelveTickers {
					gotPrice, ok := repo.updatedPrices[tk]
					if !ok {
						t.Fatalf("expected ticker %s to be updated", tk)
					}
					if yahoo.calledTickers[tk] != 1 {
						t.Fatalf("expected ticker %s to be called 1 time, got %d", tk, yahoo.calledTickers[tk])
					}
					if !gotPrice.Equal(twelvePrices[tk]) {
						t.Fatalf("ticker %s: expected price %s, got %s", tk, twelvePrices[tk], gotPrice)
					}
					if !repo.lockUsedTxCtx[tk] || !repo.updateUsedTxCtx[tk] {
						t.Fatalf("ticker %s: expected both lock and update to use txCtx", tk)
					}
					order := repo.callOrders[tk]
					if len(order) != 2 || order[0] != "lock" || order[1] != "update" {
						t.Fatalf("ticker %s: expected call order [lock update], got %v", tk, order)
					}
				}

				maxActive := yahoo.maxActive.Load()
				if maxActive <= 1 || maxActive > 5 {
					t.Fatalf("expected 1 < maxActive <= 5, got %d", maxActive)
				}
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := &mockAssetRepo{}
			yahoo := &mockYahooProvider{}
			tx := &mockTxManager{}

			if tc.setupAssetMock != nil {
				tc.setupAssetMock(repo)
			}
			if tc.setupMockYahooProvider != nil {
				tc.setupMockYahooProvider(yahoo)
			}
			if tc.setupMockTxManager != nil {
				tc.setupMockTxManager(tx)
			}

			uc := NewAssetUsecase(repo, yahoo, tx)
			err := uc.UpdateStockPrices(tc.ctx)

			if repo.getTickersCalled.Load() != 1 {
				t.Fatalf("expected GetTickers called 1 time, got %d", repo.getTickersCalled.Load())
			}

			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("expected error %v, got %v", tc.wantErr, err)
				}
			} else if err != nil {
				t.Fatalf("expected nil error, got %v", err)
			}

			if tc.check != nil {
				tc.check(t, err, repo, yahoo, tx)
			}
		})
	}
}
