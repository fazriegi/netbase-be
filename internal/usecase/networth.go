package usecase

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/fazriegi/netbase-be/internal/domain"
	"github.com/fazriegi/netbase-be/pkg"
	"github.com/fazriegi/netbase-be/pkg/constant"
	"github.com/shopspring/decimal"
)

type networthUsecase struct {
	repo domain.NetworthRepository
}

type NetworthUsecase interface {
	GetCurrent(ctx context.Context) (resp pkg.Response)
	CalculateDailyNetworth(ctx context.Context) error
	ExportCSV(ctx context.Context, req *domain.ExportNetworthRequest) ([]byte, string, *pkg.Response)
}

func NewNetworthUsecase(repo domain.NetworthRepository) NetworthUsecase {
	return &networthUsecase{repo}
}

func (u *networthUsecase) GetCurrent(ctx context.Context) (resp pkg.Response) {
	userId, ok := pkg.UserIDFromContext(ctx)
	if !ok {
		return pkg.NewResponse(http.StatusUnauthorized, constant.ErrNotAuthorized, nil, nil)
	}

	networth, err := u.repo.GetCurrent(ctx, userId, nil)
	if err != nil {
		if err.Error() != constant.ErrNotFound {
			slog.ErrorContext(ctx, "repo.GetCurrent", "error", err)
			return pkg.NewResponse(http.StatusInternalServerError, constant.ErrServer, nil, nil)
		}

		return pkg.NewResponse(http.StatusNotFound, constant.ErrNotFound, nil, nil)
	}

	return pkg.NewResponse(http.StatusOK, "Success", networth, nil)
}

func (u *networthUsecase) CalculateDailyNetworth(ctx context.Context) error {
	return u.repo.Calculate(ctx)
}

func (u *networthUsecase) ExportCSV(ctx context.Context, req *domain.ExportNetworthRequest) ([]byte, string, *pkg.Response) {
	userId, ok := pkg.UserIDFromContext(ctx)
	if !ok {
		resp := pkg.NewResponse(http.StatusUnauthorized, constant.ErrNotAuthorized, nil, nil)
		return nil, "", &resp
	}

	asOfDate := time.Now().Format("2006-01-02")
	includeInactive := false
	if req != nil {
		includeInactive = req.IncludeInactive
		if strings.TrimSpace(req.AsOfDate) != "" {
			parsed, err := time.Parse("2006-01-02", strings.TrimSpace(req.AsOfDate))
			if err != nil {
				resp := pkg.NewResponse(http.StatusBadRequest, "Invalid as_of_date format. Expected YYYY-MM-DD", nil, nil)
				return nil, "", &resp
			}
			asOfDate = parsed.Format("2006-01-02")
		}
	}

	items, err := u.repo.GetExportItems(ctx, userId, includeInactive)
	if err != nil {
		slog.ErrorContext(ctx, "repo.GetExportItems", "error", err)
		resp := pkg.NewResponse(http.StatusInternalServerError, constant.ErrServer, nil, nil)
		return nil, "", &resp
	}

	var buf bytes.Buffer
	writer := csv.NewWriter(&buf)

	header := []string{"as_of_date", "type", "category", "name", "cost_basis_idr", "value_idr", "notes"}
	if err := writer.Write(header); err != nil {
		slog.ErrorContext(ctx, "csv.Write header", "error", err)
		resp := pkg.NewResponse(http.StatusInternalServerError, constant.ErrServer, nil, nil)
		return nil, "", &resp
	}

	for _, item := range items {
		var costBasis, notes string
		if item.Type == "ASSET" {
			costBasis, notes = extractAssetCostBasisAndNotes(item)
		} else {
			notes = extractLiabilityNotes(item)
		}

		row := []string{
			asOfDate,
			item.Type,
			normalizeExportCategory(item.Category),
			sanitizeCSVField(item.Name),
			costBasis,
			formatExportDecimal(item.Value),
			sanitizeCSVField(notes),
		}

		if err := writer.Write(row); err != nil {
			slog.ErrorContext(ctx, "csv.Write row", "error", err)
			resp := pkg.NewResponse(http.StatusInternalServerError, constant.ErrServer, nil, nil)
			return nil, "", &resp
		}
	}

	writer.Flush()
	if err := writer.Error(); err != nil {
		slog.ErrorContext(ctx, "csv.Flush", "error", err)
		resp := pkg.NewResponse(http.StatusInternalServerError, constant.ErrServer, nil, nil)
		return nil, "", &resp
	}

	filename := fmt.Sprintf("networth-%s.csv", asOfDate)
	return buf.Bytes(), filename, nil
}

func normalizeExportCategory(category string) string {
	trimmed := strings.TrimSpace(category)
	if trimmed == "" {
		return ""
	}
	var b strings.Builder
	prevUnderscore := false
	for _, r := range strings.ToUpper(trimmed) {
		switch {
		case (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
			prevUnderscore = false
		case r == ' ' || r == '-' || r == '_':
			if !prevUnderscore && b.Len() > 0 {
				b.WriteByte('_')
				prevUnderscore = true
			}
		}
	}
	return strings.TrimRight(b.String(), "_")
}

func formatExportDecimal(d decimal.Decimal) string {
	if d.Equal(d.Truncate(0)) {
		return d.Truncate(0).String()
	}
	s := d.String()
	if strings.Contains(s, ".") {
		s = strings.TrimRight(s, "0")
		s = strings.TrimRight(s, ".")
	}
	return s
}

func sanitizeCSVField(s string) string {
	if s == "" {
		return ""
	}
	switch s[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + s
	default:
		return s
	}
}

func detailsToBytes(details any) []byte {
	switch v := details.(type) {
	case []byte:
		return v
	case string:
		return []byte(v)
	default:
		if details == nil {
			return nil
		}
		b, err := json.Marshal(details)
		if err != nil {
			return nil
		}
		return b
	}
}

func extractAssetCostBasisAndNotes(item domain.NetworthExportItem) (string, string) {
	var costBasis string
	var parts []string

	detailsBytes := detailsToBytes(item.Details)
	if len(detailsBytes) > 0 {
		switch item.CategoryType {
		case "liquid":
			var d domain.LiquidAsset
			if err := json.Unmarshal(detailsBytes, &d); err == nil {
				if v := strings.TrimSpace(d.PlatformName); v != "" {
					parts = append(parts, v)
				}
				if v := strings.TrimSpace(d.AccountName); v != "" {
					parts = append(parts, v)
				}
			}
		case "investment":
			var d domain.InvestmentAsset
			if err := json.Unmarshal(detailsBytes, &d); err == nil {
				if d.AveragePrice.GreaterThan(decimal.Zero) && d.Quantity.GreaterThan(decimal.Zero) {
					costBasis = formatExportDecimal(d.AveragePrice.Mul(d.Quantity))
				}
				if v := strings.TrimSpace(d.PlatformName); v != "" {
					parts = append(parts, v)
				}
				if v := strings.TrimSpace(d.TickerSymbol); v != "" {
					parts = append(parts, v)
				}
				if d.Quantity.GreaterThan(decimal.Zero) && d.AveragePrice.GreaterThan(decimal.Zero) {
					parts = append(parts, fmt.Sprintf("qty %s @ %s", formatExportDecimal(d.Quantity), formatExportDecimal(d.AveragePrice)))
				}
			}
		case "physical":
			var d domain.PhysicalAsset
			if err := json.Unmarshal(detailsBytes, &d); err == nil {
				if d.PurchasePrice.GreaterThan(decimal.Zero) {
					costBasis = formatExportDecimal(d.PurchasePrice)
				}
				if v := strings.TrimSpace(d.Model); v != "" {
					if d.PurchaseYear > 0 {
						parts = append(parts, fmt.Sprintf("%s (%d)", v, d.PurchaseYear))
					} else {
						parts = append(parts, v)
					}
				} else if d.PurchaseYear > 0 {
					parts = append(parts, fmt.Sprintf("%d", d.PurchaseYear))
				}
			}
		}
	}

	if !item.IsActive {
		parts = append(parts, "Inactive")
	}

	return costBasis, strings.Join(parts, " - ")
}

func extractLiabilityNotes(item domain.NetworthExportItem) string {
	var parts []string

	detailsBytes := detailsToBytes(item.Details)
	if len(detailsBytes) > 0 {
		switch item.CategoryType {
		case "short_term":
			var d domain.ShortTermLiability
			if err := json.Unmarshal(detailsBytes, &d); err == nil {
				if d.DueDate > 0 {
					parts = append(parts, fmt.Sprintf("Due day %d", d.DueDate))
				}
				if d.CreditLimit.GreaterThan(decimal.Zero) {
					parts = append(parts, fmt.Sprintf("Limit %s", formatExportDecimal(d.CreditLimit)))
				}
			}
		case "long_term":
			var d domain.LongTermLiability
			if err := json.Unmarshal(detailsBytes, &d); err == nil {
				if d.Tenor > 0 {
					parts = append(parts, fmt.Sprintf("Tenor %dm", d.Tenor))
				}
				if d.DueDate > 0 {
					parts = append(parts, fmt.Sprintf("Due day %d", d.DueDate))
				}
			}
		}
	}

	if !item.IsActive {
		parts = append(parts, "Paid off")
	}

	return strings.Join(parts, " - ")
}
