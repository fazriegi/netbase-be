package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/fazriegi/netbase-be/internal/domain"
	"github.com/fazriegi/netbase-be/pkg/constant"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

type networthRepository struct {
	db *sqlx.DB
}

func NewNetworthRepository(db *sqlx.DB) domain.NetworthRepository {
	return &networthRepository{db: db}
}

func (r *networthRepository) Calculate(ctx context.Context) error {
	db := getQueryer(ctx, r.db)
	query := `
		WITH AssetSummary AS (
			SELECT user_id, COALESCE(SUM(current_value), 0) AS total_assets
			FROM assets 
			WHERE is_active = TRUE 
			GROUP BY user_id
		),
		LiabilitySummary AS (
			SELECT user_id, COALESCE(SUM(remaining_balance), 0) AS total_liabilities
			FROM liabilities 
			WHERE remaining_balance > 0 
			GROUP BY user_id
		)
		INSERT INTO net_worth_histories (user_id, total_assets, total_liabilities, recorded_date)
		SELECT 
			U.id, 
			COALESCE(A.total_assets, 0), 
			COALESCE(L.total_liabilities, 0),
			CURRENT_DATE
		FROM users U
		LEFT JOIN AssetSummary A ON U.id = A.user_id
		LEFT JOIN LiabilitySummary L ON U.id = L.user_id
		ON CONFLICT (user_id, recorded_date) 
		DO UPDATE SET 
			total_assets = EXCLUDED.total_assets,
			total_liabilities = EXCLUDED.total_liabilities,
			updated_at = NOW();`

	_, err := db.ExecContext(ctx, query)

	return err
}

func (r *networthRepository) GetCurrent(ctx context.Context, userId uuid.UUID, cycleStartDate *time.Time) (*domain.Networth, error) {
	db := getQueryer(ctx, r.db)
	var networth domain.Networth

	cutoffDate := time.Date(time.Now().Year(), time.Now().Month(), 1, 0, 0, 0, 0, time.UTC)
	if cycleStartDate != nil && !cycleStartDate.IsZero() {
		cutoffDate = *cycleStartDate
	}

	query := `
		WITH realtime_assets AS (
			SELECT COALESCE(SUM(current_value), 0) AS total_assets
			FROM assets
			WHERE user_id = $1 AND is_active = TRUE
		),
		realtime_liabilities AS (
			SELECT COALESCE(SUM(remaining_balance), 0) AS total_liabilities
			FROM liabilities
			WHERE user_id = $1 AND remaining_balance > 0
		),
		last_cycle_snapshot AS (
			SELECT net_worth
			FROM net_worth_histories
			WHERE user_id = $1 
			AND recorded_date < $2
			ORDER BY recorded_date DESC
			LIMIT 1
		)
		SELECT 
			(ra.total_assets - rl.total_liabilities) AS net_worth,
			ra.total_assets,
			rl.total_liabilities,
			CASE 
				WHEN lms.net_worth IS NULL OR lms.net_worth = 0 THEN
					CASE WHEN (ra.total_assets - rl.total_liabilities) > 0 THEN 100 ELSE 0 END
				ELSE (((ra.total_assets - rl.total_liabilities) - lms.net_worth) / ABS(lms.net_worth)) * 100
			END AS growth_percentage
		FROM realtime_assets ra
		CROSS JOIN realtime_liabilities rl
		LEFT JOIN last_cycle_snapshot lms ON TRUE;`
	err := db.GetContext(ctx, &networth, query, userId, cutoffDate)
	if err == sql.ErrNoRows {
		return nil, errors.New(constant.ErrNotFound)
	}

	return &networth, err
}

func (r *networthRepository) GetNetworthHistory(ctx context.Context, req *domain.ListNetworthHistoryRequest) (*[]domain.Networth, error) {
	db := getQueryer(ctx, r.db)

	var networths = make([]domain.Networth, 0)
	args := []interface{}{req.UserID}

	var query string

	if req.Timeframe == "ALL" {
		query = `
			SELECT DISTINCT ON (DATE_TRUNC('month', recorded_date)) 
				id, user_id, total_assets, total_liabilities, net_worth, recorded_date
			FROM net_worth_histories
			WHERE user_id = $1
			ORDER BY DATE_TRUNC('month', recorded_date) ASC, recorded_date DESC
		`
	} else {
		query = `
			SELECT id, user_id, total_assets, total_liabilities, net_worth, recorded_date
			FROM net_worth_histories
			WHERE user_id = $1
		`

		switch req.Timeframe {
		case "1M":
			query += fmt.Sprintf(` AND recorded_date BETWEEN $%d AND $%d`, len(args)+1, len(args)+2)
			args = append(args, time.Now().AddDate(0, -1, 0), time.Now())
		case "3M":
			query += fmt.Sprintf(` AND recorded_date BETWEEN $%d AND $%d`, len(args)+1, len(args)+2)
			args = append(args, time.Now().AddDate(0, -3, 0), time.Now())
		case "6M":
			query += fmt.Sprintf(` AND recorded_date BETWEEN $%d AND $%d`, len(args)+1, len(args)+2)
			args = append(args, time.Now().AddDate(0, -6, 0), time.Now())
		case "YTD":
			query += fmt.Sprintf(` AND recorded_date BETWEEN $%d AND $%d`, len(args)+1, len(args)+2)
			args = append(args, time.Date(time.Now().Year(), time.January, 1, 0, 0, 0, 0, time.UTC), time.Now())
		case "1Y":
			query += fmt.Sprintf(` AND recorded_date BETWEEN $%d AND $%d`, len(args)+1, len(args)+2)
			args = append(args, time.Now().AddDate(-1, 0, 0), time.Now())
		case "range":
			if req.StartDate != "" && req.EndDate != "" {
				query += fmt.Sprintf(` AND recorded_date BETWEEN $%d AND $%d`, len(args)+1, len(args)+2)
				args = append(args, req.StartDate, req.EndDate)
			}
		}

		query += ` ORDER BY recorded_date ASC`
	}

	err := db.SelectContext(ctx, &networths, query, args...)
	if err != nil {
		return nil, err
	}
	return &networths, nil
}

func (r *networthRepository) GetExportItems(ctx context.Context, userId uuid.UUID, includeInactive bool) ([]domain.NetworthExportItem, error) {
	db := getQueryer(ctx, r.db)
	items := make([]domain.NetworthExportItem, 0)

	assetFilter := "AND a.is_active = TRUE"
	liabilityFilter := "AND l.remaining_balance > 0"
	if includeInactive {
		assetFilter = ""
		liabilityFilter = ""
	}

	query := fmt.Sprintf(`
		SELECT
			type,
			category,
			category_type,
			name,
			value,
			principal_amount,
			details,
			is_active
		FROM (
			SELECT
				'ASSET' AS type,
				ac.name AS category,
				ac.base_type::text AS category_type,
				a.name AS name,
				a.current_value AS value,
				0::numeric(20,2) AS principal_amount,
				a.details AS details,
				a.is_active AS is_active,
				0 AS type_order
			FROM assets a
			JOIN asset_categories ac ON ac.id = a.category_id AND ac.user_id = a.user_id
			WHERE a.user_id = $1 %s

			UNION ALL

			SELECT
				'LIABILITY' AS type,
				lc.name AS category,
				lc.base_type::text AS category_type,
				l.name AS name,
				l.remaining_balance AS value,
				l.principal_amount AS principal_amount,
				l.details AS details,
				(l.remaining_balance > 0) AS is_active,
				1 AS type_order
			FROM liabilities l
			JOIN liability_categories lc ON lc.id = l.category_id AND lc.user_id = l.user_id
			WHERE l.user_id = $1 %s
		) AS combined
		ORDER BY type_order ASC, is_active DESC, category ASC, name ASC
	`, assetFilter, liabilityFilter)

	if err := db.SelectContext(ctx, &items, query, userId); err != nil {
		return nil, err
	}

	return items, nil
}
