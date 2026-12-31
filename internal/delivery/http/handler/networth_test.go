package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/fazriegi/netbase-be/internal/domain"
	"github.com/fazriegi/netbase-be/internal/usecase"
	"github.com/fazriegi/netbase-be/pkg"
)

type mockNetworthUsecase struct {
	usecase.NetworthUsecase

	exportCSVFn func(ctx context.Context, req *domain.ExportNetworthRequest) ([]byte, string, *pkg.Response)

	exportCSVCalled int
	gotReq          *domain.ExportNetworthRequest
}

func (m *mockNetworthUsecase) ExportCSV(ctx context.Context, req *domain.ExportNetworthRequest) ([]byte, string, *pkg.Response) {
	m.exportCSVCalled++
	m.gotReq = req

	if m.exportCSVFn != nil {
		return m.exportCSVFn(ctx, req)
	}

	return nil, "", nil
}

func TestNetworthHandler_ExportCSV(t *testing.T) {
	t.Run("success returns CSV headers and body with parsed query params", func(t *testing.T) {
		csvPayload := []byte("as_of_date,type,category,name,cost_basis_idr,value_idr,notes\n2026-12-31,ASSET,CASH,BCA Tabungan,,12500000,BCA\n")
		uc := &mockNetworthUsecase{
			exportCSVFn: func(ctx context.Context, req *domain.ExportNetworthRequest) ([]byte, string, *pkg.Response) {
				return csvPayload, "networth-2026-12-31.csv", nil
			},
		}

		h := &NetworthHandler{usecase: uc}
		req := httptest.NewRequest(http.MethodGet, "/v1/net-worth/export?as_of_date=2026-12-31&include_inactive=true", nil)
		rec := httptest.NewRecorder()

		h.ExportCSV(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected status 200, got %d", rec.Code)
		}
		if uc.exportCSVCalled != 1 {
			t.Fatalf("expected ExportCSV called 1 time, got %d", uc.exportCSVCalled)
		}
		if uc.gotReq == nil || uc.gotReq.AsOfDate != "2026-12-31" || !uc.gotReq.IncludeInactive {
			t.Fatalf("unexpected parsed request: %+v", uc.gotReq)
		}
		if ct := rec.Header().Get("Content-Type"); ct != "text/csv; charset=utf-8" {
			t.Fatalf("expected Content-Type text/csv; charset=utf-8, got %q", ct)
		}
		if cd := rec.Header().Get("Content-Disposition"); cd != `attachment; filename="networth-2026-12-31.csv"` {
			t.Fatalf("expected Content-Disposition attachment filename, got %q", cd)
		}
		if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
			t.Fatalf("expected Cache-Control no-store, got %q", cc)
		}
		if rec.Body.String() != string(csvPayload) {
			t.Fatalf("expected body %q, got %q", string(csvPayload), rec.Body.String())
		}
	})

	t.Run("error response writes JSON status and message", func(t *testing.T) {
		uc := &mockNetworthUsecase{
			exportCSVFn: func(ctx context.Context, req *domain.ExportNetworthRequest) ([]byte, string, *pkg.Response) {
				resp := pkg.NewResponse(http.StatusBadRequest, "Invalid as_of_date format. Expected YYYY-MM-DD", nil, nil)
				return nil, "", &resp
			},
		}

		h := &NetworthHandler{usecase: uc}
		req := httptest.NewRequest(http.MethodGet, "/v1/net-worth/export?as_of_date=bad-date", nil)
		rec := httptest.NewRecorder()

		h.ExportCSV(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected status 400, got %d", rec.Code)
		}
		var body pkg.Response
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("expected valid JSON error body, got %q: %v", rec.Body.String(), err)
		}
		if body.Status.Code != http.StatusBadRequest || body.Status.Message != "Invalid as_of_date format. Expected YYYY-MM-DD" {
			t.Fatalf("unexpected error response: %+v", body)
		}
	})
}
