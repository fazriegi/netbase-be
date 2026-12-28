package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/fazriegi/netbase-be/internal/domain"
	"github.com/fazriegi/netbase-be/pkg"
	"github.com/fazriegi/netbase-be/pkg/constant"
	"github.com/fazriegi/netbase-be/pkg/validator"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type mockAssetRepo struct {
	domain.AssetRepository

	getByIDFn         func(ctx context.Context, id, userId uuid.UUID) (*domain.Asset, error)
	listAssetFn       func(ctx context.Context, req *domain.ListAssetRequest) (*[]domain.Asset, int, error)
	getCategoryByIDFn func(ctx context.Context, id, userId uuid.UUID) (*domain.Category, error)
	insertFn          func(ctx context.Context, data *domain.AssetDB) error
	updateFn          func(ctx context.Context, data *domain.AssetDB) error
	deleteFn          func(ctx context.Context, id, userId uuid.UUID) error
	listCategoryFn    func(ctx context.Context, userId uuid.UUID) (*[]domain.Category, error)

	getByIDCalled         int
	listAssetCalled       int
	getCategoryByIDCalled int
	insertCalled          int
	updateCalled          int
	deleteCalled          int
	listCategoryCalled    int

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
					"ticker_symbol": "BBCA.JK",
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
				if parsed["platform_name"] != "Stockbit" || parsed["ticker_symbol"] != "BBCA.JK" {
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
					"ticker_symbol": "BBCA.JK",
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
				if parsed["platform_name"] != "Stockbit" || parsed["ticker_symbol"] != "BBCA.JK" {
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
