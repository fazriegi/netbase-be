package usecase

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/fazriegi/netbase-be/internal/domain"
	"github.com/fazriegi/netbase-be/pkg"
	"github.com/fazriegi/netbase-be/pkg/constant"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type mockNetworthRepo struct {
	domain.NetworthRepository

	getExportItemsFn func(ctx context.Context, userId uuid.UUID, includeInactive bool) ([]domain.NetworthExportItem, error)

	getExportItemsCalled int
	gotUserID            uuid.UUID
	gotIncludeInactive   bool
}

func (m *mockNetworthRepo) GetExportItems(ctx context.Context, userId uuid.UUID, includeInactive bool) ([]domain.NetworthExportItem, error) {
	m.getExportItemsCalled++
	m.gotUserID = userId
	m.gotIncludeInactive = includeInactive

	if m.getExportItemsFn != nil {
		return m.getExportItemsFn(ctx, userId, includeInactive)
	}

	return nil, nil
}

func TestNetworthUsecase_ExportCSV(t *testing.T) {
	userID := uuid.New()
	today := time.Now().Format("2006-01-02")

	tests := []struct {
		name         string
		ctx          context.Context
		req          *domain.ExportNetworthRequest
		setupMock    func(m *mockNetworthRepo)
		wantErrCode  int
		wantCalls    int
		wantFilename string
		check        func(t *testing.T, data []byte, filename string, errResp *pkg.Response, repo *mockNetworthRepo)
	}{
		{
			name:        "without user_id in context returns 401 and skips repo",
			ctx:         context.Background(),
			req:         &domain.ExportNetworthRequest{},
			wantErrCode: http.StatusUnauthorized,
			wantCalls:   0,
		},
		{
			name:        "invalid as_of_date returns 400 and skips repo",
			ctx:         pkg.WithUserID(context.Background(), userID),
			req:         &domain.ExportNetworthRequest{AsOfDate: "31-12-2026"},
			wantErrCode: http.StatusBadRequest,
			wantCalls:   0,
		},
		{
			name: "repo error returns 500 with generic message",
			ctx:  pkg.WithUserID(context.Background(), userID),
			req:  &domain.ExportNetworthRequest{},
			setupMock: func(m *mockNetworthRepo) {
				m.getExportItemsFn = func(ctx context.Context, uid uuid.UUID, includeInactive bool) ([]domain.NetworthExportItem, error) {
					return nil, errors.New(`pq: relation "assets" does not exist`)
				}
			},
			wantErrCode: http.StatusInternalServerError,
			wantCalls:   1,
			check: func(t *testing.T, data []byte, filename string, errResp *pkg.Response, repo *mockNetworthRepo) {
				t.Helper()
				if errResp == nil || errResp.Status.Message != constant.ErrServer {
					t.Fatalf("expected generic server error, got %+v", errResp)
				}
				if data != nil {
					t.Fatalf("expected nil CSV data on error, got %q", string(data))
				}
			},
		},
		{
			name: "empty portfolio returns header-only CSV with today's date",
			ctx:  pkg.WithUserID(context.Background(), userID),
			req:  nil,
			setupMock: func(m *mockNetworthRepo) {
				m.getExportItemsFn = func(ctx context.Context, uid uuid.UUID, includeInactive bool) ([]domain.NetworthExportItem, error) {
					return []domain.NetworthExportItem{}, nil
				}
			},
			wantCalls:    1,
			wantFilename: "networth-" + today + ".csv",
			check: func(t *testing.T, data []byte, filename string, errResp *pkg.Response, repo *mockNetworthRepo) {
				t.Helper()
				records, err := csv.NewReader(bytes.NewReader(data)).ReadAll()
				if err != nil {
					t.Fatalf("failed to parse CSV: %v", err)
				}
				if len(records) != 1 {
					t.Fatalf("expected 1 row (header only), got %d", len(records))
				}
				wantHeader := []string{"as_of_date", "type", "category", "name", "cost_basis_idr", "value_idr", "notes"}
				for i, col := range wantHeader {
					if records[0][i] != col {
						t.Fatalf("header[%d]: expected %q, got %q", i, col, records[0][i])
					}
				}
			},
		},
		{
			name: "full export maps assets, liabilities, cost basis, notes, and sanitizes formulas",
			ctx:  pkg.WithUserID(context.Background(), userID),
			req: &domain.ExportNetworthRequest{
				AsOfDate:        "2026-12-31",
				IncludeInactive: true,
			},
			setupMock: func(m *mockNetworthRepo) {
				m.getExportItemsFn = func(ctx context.Context, uid uuid.UUID, includeInactive bool) ([]domain.NetworthExportItem, error) {
					return []domain.NetworthExportItem{
						{
							Type:         "ASSET",
							Category:     "Cash",
							CategoryType: "liquid",
							Name:         "BCA Tabungan",
							Value:        decimal.RequireFromString("12500000.00"),
							Details:      []byte(`{"platform_name":"BCA","account_name":"Main account"}`),
							IsActive:     true,
						},
						{
							Type:         "ASSET",
							Category:     "E-Wallet",
							CategoryType: "liquid",
							Name:         "=GoPay",
							Value:        decimal.RequireFromString("350000.50"),
							Details:      []byte(`{"platform_name":"GoPay"}`),
							IsActive:     true,
						},
						{
							Type:         "ASSET",
							Category:     "Stock",
							CategoryType: "investment",
							Name:         "SSIA",
							Value:        decimal.RequireFromString("5100000.00"),
							Details:      []byte(`{"platform_name":"IPOT","ticker_symbol":"SSIA.JK","average_price":"4500","quantity":"1000"}`),
							IsActive:     true,
						},
						{
							Type:         "ASSET",
							Category:     "Vehicle",
							CategoryType: "physical",
							Name:         "Honda Vario 150 (2022)",
							Value:        decimal.RequireFromString("21000000.00"),
							Details:      []byte(`{"model":"Red K59J","purchase_year":2022,"purchase_price":"26000000"}`),
							IsActive:     true,
						},
						{
							Type:         "ASSET",
							Category:     "Cash",
							CategoryType: "liquid",
							Name:         "Jago Pocket (Old)",
							Value:        decimal.Zero,
							Details:      nil,
							IsActive:     false,
						},
						{
							Type:            "LIABILITY",
							Category:        "Credit Card",
							CategoryType:    "short_term",
							Name:            "Kartu Kredit",
							Value:           decimal.RequireFromString("1200000.00"),
							PrincipalAmount: decimal.RequireFromString("1200000.00"),
							Details:         []byte(`{"due_date":15,"credit_limit":"10000000"}`),
							IsActive:        true,
						},
					}, nil
				}
			},
			wantCalls:    1,
			wantFilename: "networth-2026-12-31.csv",
			check: func(t *testing.T, data []byte, filename string, errResp *pkg.Response, repo *mockNetworthRepo) {
				t.Helper()
				if !repo.gotIncludeInactive {
					t.Fatal("expected includeInactive=true forwarded to repo")
				}
				records, err := csv.NewReader(bytes.NewReader(data)).ReadAll()
				if err != nil {
					t.Fatalf("failed to parse CSV: %v", err)
				}
				wantRows := [][]string{
					{"as_of_date", "type", "category", "name", "cost_basis_idr", "value_idr", "notes"},
					{"2026-12-31", "ASSET", "CASH", "BCA Tabungan", "", "12500000", "BCA - Main account"},
					{"2026-12-31", "ASSET", "E_WALLET", "'=GoPay", "", "350000.5", "GoPay"},
					{"2026-12-31", "ASSET", "STOCK", "SSIA", "4500000", "5100000", "IPOT - SSIA.JK - qty 1000 @ 4500"},
					{"2026-12-31", "ASSET", "VEHICLE", "Honda Vario 150 (2022)", "26000000", "21000000", "Red K59J (2022)"},
					{"2026-12-31", "ASSET", "CASH", "Jago Pocket (Old)", "", "0", "Inactive"},
					{"2026-12-31", "LIABILITY", "CREDIT_CARD", "Kartu Kredit", "", "1200000", "Due day 15 - Limit 10000000"},
				}
				if len(records) != len(wantRows) {
					t.Fatalf("expected %d rows, got %d:\n%s", len(wantRows), len(records), string(data))
				}
				for rIdx, wantRow := range wantRows {
					for cIdx, wantVal := range wantRow {
						if records[rIdx][cIdx] != wantVal {
							t.Fatalf("row %d col %d: expected %q, got %q", rIdx, cIdx, wantVal, records[rIdx][cIdx])
						}
					}
				}
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := &mockNetworthRepo{}
			if tc.setupMock != nil {
				tc.setupMock(repo)
			}

			uc := NewNetworthUsecase(repo)
			data, filename, errResp := uc.ExportCSV(tc.ctx, tc.req)

			if repo.getExportItemsCalled != tc.wantCalls {
				t.Fatalf("expected GetExportItems called %d times, got %d", tc.wantCalls, repo.getExportItemsCalled)
			}
			if tc.wantCalls > 0 && repo.gotUserID != userID {
				t.Fatalf("expected repo userID %s, got %s", userID, repo.gotUserID)
			}

			if tc.wantErrCode != 0 {
				if errResp == nil {
					t.Fatalf("expected error response %d, got nil", tc.wantErrCode)
				}
				if errResp.Status.Code != tc.wantErrCode {
					t.Fatalf("expected error status %d, got %d", tc.wantErrCode, errResp.Status.Code)
				}
			} else {
				if errResp != nil {
					t.Fatalf("expected nil errResp, got %+v", errResp)
				}
				if tc.wantFilename != "" && filename != tc.wantFilename {
					t.Fatalf("expected filename %q, got %q", tc.wantFilename, filename)
				}
			}

			if tc.check != nil {
				tc.check(t, data, filename, errResp, repo)
			}
		})
	}
}
