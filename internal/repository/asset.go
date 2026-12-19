package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"

	"github.com/fazriegi/netbase-be/internal/domain"
	"github.com/fazriegi/netbase-be/pkg"
	"github.com/fazriegi/netbase-be/pkg/constant"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/shopspring/decimal"
)

type assetRepository struct {
	db *sqlx.DB
}

func NewAssetRepository(db *sqlx.DB) domain.AssetRepository {
	return &assetRepository{db: db}
}

func (r *assetRepository) ListAsset(ctx context.Context, req *domain.ListAssetRequest) (*[]domain.Asset, int, error) {
	db := getQueryer(ctx, r.db)
	var assets = make([]domain.Asset, 0)
	var total int
	var defaultSort = "created_at desc"
	query := `
		SELECT assets.id, assets.user_id, ac.name as category, assets.name, assets.current_value, assets.details, assets.is_active,
			assets.created_at
		FROM assets 
		join asset_categories ac on ac.id = assets.category_id and ac.user_id = assets.user_id
		WHERE assets.user_id = :user_id
	`

	if req.Name != "" {
		query += ` AND assets.name ILIKE :name`
	}

	if req.Category != "" {
		query += ` AND ac.name ILIKE :category`
	}

	if req.IsActive != nil {
		query += ` AND assets.is_active = :is_active`
	}

	if req.CategoryID != uuid.Nil {
		query += ` AND ac.id = :category_id`
	}

	if req.Sort == nil {
		req.Sort = &defaultSort
	}

	var wg sync.WaitGroup
	errChan := make(chan error, 2)

	wg.Add(2)

	go func() {
		defer wg.Done()
		resCount, err := db.NamedQueryContext(ctx, fmt.Sprintf("SELECT COUNT(*) FROM (%s) as count_query", query), map[string]interface{}{
			"user_id":     req.UserId,
			"name":        "%" + req.Name + "%",
			"category":    "%" + req.Category + "%",
			"is_active":   req.IsActive,
			"category_id": req.CategoryID,
		})

		if err != nil {
			errChan <- fmt.Errorf("error counting data: %v", err)
			return
		}

		defer resCount.Close()

		if resCount.Next() {
			err = resCount.Scan(&total)
			if err != nil {
				errChan <- fmt.Errorf("error scanning count: %v", err)
				return
			}
		}
	}()

	go func() {
		defer wg.Done()
		res, err := pkg.SelectWithPagination(ctx, db, query, map[string]interface{}{
			"page":        req.Page,
			"limit":       req.Limit,
			"sort":        req.Sort,
			"user_id":     req.UserId,
			"name":        "%" + req.Name + "%",
			"category":    "%" + req.Category + "%",
			"is_active":   req.IsActive,
			"category_id": req.CategoryID,
		})

		if err != nil {
			errChan <- fmt.Errorf("error fetching data: %v", err)
			return
		}

		defer res.Close()

		for res.Next() {
			var asset domain.Asset
			err := res.StructScan(&asset)
			if err != nil {
				errChan <- fmt.Errorf("error scanning data: %v", err)
				return
			}
			assets = append(assets, asset)
		}

	}()

	wg.Wait()
	close(errChan)

	for err := range errChan {
		if err != nil {
			return nil, 0, err
		}
	}

	return &assets, total, nil
}

func (r *assetRepository) ListCategory(ctx context.Context, userId uuid.UUID) (*[]domain.Category, error) {
	db := getQueryer(ctx, r.db)
	var categories = make([]domain.Category, 0)
	query := `SELECT id, name, base_type, supports_ticker FROM asset_categories WHERE user_id = $1 ORDER BY name ASC`
	err := db.SelectContext(ctx, &categories, query, userId)

	return &categories, err
}

func (r *assetRepository) GetCategoryByID(ctx context.Context, id, userId uuid.UUID) (*domain.Category, error) {
	db := getQueryer(ctx, r.db)
	var category domain.Category
	query := `
		SELECT id, name, base_type, supports_ticker
		FROM asset_categories 
		WHERE id = $1 AND user_id = $2`

	err := db.GetContext(ctx, &category, query, id, userId)
	if err == sql.ErrNoRows {
		return nil, errors.New(constant.ErrNotFound)
	}

	return &category, err
}

func (r *assetRepository) GetByID(ctx context.Context, id, userId uuid.UUID) (*domain.Asset, error) {
	db := getQueryer(ctx, r.db)
	var asset domain.Asset
	query := `
		SELECT assets.id, assets.user_id, assets.category_id, assets.name, assets.current_value, assets.details, assets.is_active, ac."name" as category, 
			ac.base_type as category_type, ac.supports_ticker
		FROM assets 
		JOIN asset_categories ac ON assets.user_id = ac.user_id AND assets.category_id = ac.id
		WHERE assets.id = $1 AND assets.user_id = $2`
	if isTransaction(ctx) {
		query += ` FOR UPDATE OF assets`
	}
	err := db.GetContext(ctx, &asset, query, id, userId)
	if err == sql.ErrNoRows {
		return nil, errors.New(constant.ErrNotFound)
	}

	return &asset, err
}

func (r *assetRepository) Delete(ctx context.Context, id, userId uuid.UUID) error {
	db := getQueryer(ctx, r.db)
	query := `DELETE FROM assets WHERE id = $1 AND user_id = $2`
	_, err := db.ExecContext(ctx, query, id, userId)

	return err
}

func (r *assetRepository) Insert(ctx context.Context, data *domain.AssetDB) error {
	db := getQueryer(ctx, r.db)
	query := `INSERT INTO assets (user_id, category_id, name, current_value, details, is_active) VALUES (:user_id, :category_id, :name, :current_value, :details, :is_active)`
	_, err := db.NamedExecContext(ctx, query, data)

	return err
}

func (r *assetRepository) Update(ctx context.Context, data *domain.AssetDB) error {
	db := getQueryer(ctx, r.db)
	query := `UPDATE assets SET name = :name, category_id = :category_id, current_value = :current_value, details = :details, is_active = :is_active, updated_at = now() WHERE id = :id AND user_id = :user_id`
	_, err := db.NamedExecContext(ctx, query, data)

	return err
}

func (r *assetRepository) GetTickers(ctx context.Context) (*[]string, error) {
	db := getQueryer(ctx, r.db)
	var tickers = make([]string, 0)
	query := `
		SELECT distinct assets.details->>'ticker_symbol' AS ticker_symbol
		FROM assets 
		JOIN asset_categories ac ON assets.user_id = ac.user_id AND assets.category_id = ac.id
		WHERE ac.base_type = 'investment'
			AND ac.supports_ticker = true
			AND assets.is_active = true
	`
	err := db.SelectContext(ctx, &tickers, query)

	return &tickers, err
}

func (r *assetRepository) LockActiveStocks(ctx context.Context, ticker string) error {
	db := getQueryer(ctx, r.db)

	query := `
		SELECT 1
		FROM assets
		JOIN asset_categories ac ON assets.category_id = ac.id AND assets.user_id = ac.user_id
		WHERE assets.is_active = true
			AND ac.base_type = 'investment'
			AND ac.supports_ticker = true
			AND assets.details->>'ticker_symbol' = $1
		ORDER BY assets.id
		FOR UPDATE OF assets;
	`

	_, err := db.ExecContext(ctx, query, ticker)

	return err
}

func (r *assetRepository) UpdateStockPrice(ctx context.Context, ticker string, price decimal.Decimal) error {
	db := getQueryer(ctx, r.db)
	query := `
		UPDATE assets 
		SET current_value = COALESCE(NULLIF(assets.details->>'quantity', ''), '0')::decimal * $1, updated_at = now() 
		FROM asset_categories ac
		WHERE assets.category_id = ac.id
			AND assets.user_id = ac.user_id
			AND ac.base_type = 'investment'
			AND ac.supports_ticker = true
			AND assets.is_active = true
			AND assets.details->>'ticker_symbol' = $2
	`
	_, err := db.ExecContext(ctx, query, price, ticker)

	return err
}
