package infrastructure

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AlirezaIzadi6/Taakht/src/services/ad/internal/application"
	"github.com/AlirezaIzadi6/Taakht/src/services/ad/internal/domain"
)

// PostgresAdRepository implements application.AdRepository using pgxpool.
type PostgresAdRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresAdRepository constructs a PostgresAdRepository backed by pool.
func NewPostgresAdRepository(pool *pgxpool.Pool) *PostgresAdRepository {
	return &PostgresAdRepository{pool: pool}
}

// Create inserts the Ad aggregate root and its initial v1 snapshot atomically in one transaction.
func (r *PostgresAdRepository) Create(ctx context.Context, ad domain.Ad) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	var prevState *string
	if ad.PreviousState != nil {
		s := string(*ad.PreviousState)
		prevState = &s
	}

	const insertAd = `
		INSERT INTO ads (id, owner_id, state, previous_state, current_version, locked_by_swap_id, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`
	if _, err := tx.Exec(ctx, insertAd,
		ad.ID,
		ad.OwnerID,
		string(ad.State),
		prevState,
		ad.CurrentVersion,
		ad.LockedBySwapID,
		ad.CreatedAt,
		ad.UpdatedAt,
	); err != nil {
		return fmt.Errorf("insert ad: %w", err)
	}

	v := ad.LatestVersion
	const insertVersion = `
		INSERT INTO ad_versions (
			ad_id, version, category_id, city_id, neighbourhood_id, description,
			photo_urls, target_category_ids, target_neighbourhood_ids, max_distance_km, created_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`
	if _, err := tx.Exec(ctx, insertVersion,
		v.AdID,
		v.Version,
		v.CategoryID,
		v.CityID,
		v.NeighbourhoodID,
		v.Description,
		nonNilSlice(v.PhotoURLs),
		nonNilSlice(v.Criteria.TargetCategoryIDs),
		nonNilSlice(v.Criteria.TargetNeighbourhoodIDs),
		v.Criteria.MaxDistanceKm,
		v.CreatedAt,
	); err != nil {
		return fmt.Errorf("insert ad version: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	return nil
}

// GetByID retrieves the Ad aggregate and its current (latest) version snapshot.
func (r *PostgresAdRepository) GetByID(ctx context.Context, id uuid.UUID) (domain.Ad, error) {
	const query = `
		SELECT
			a.id, a.owner_id, a.state, a.previous_state, a.current_version, a.locked_by_swap_id, a.created_at, a.updated_at,
			v.ad_id, v.version, v.category_id, v.city_id, v.neighbourhood_id, v.description,
			v.photo_urls, v.target_category_ids, v.target_neighbourhood_ids, v.max_distance_km, v.created_at
		FROM ads a
		JOIN ad_versions v
		  ON v.ad_id = a.id AND v.version = a.current_version
		WHERE a.id = $1`

	var (
		ad           domain.Ad
		stateStr     string
		prevStateStr *string
		v            domain.AdVersion
	)

	err := r.pool.QueryRow(ctx, query, id).Scan(
		&ad.ID, &ad.OwnerID, &stateStr, &prevStateStr, &ad.CurrentVersion, &ad.LockedBySwapID, &ad.CreatedAt, &ad.UpdatedAt,
		&v.AdID, &v.Version, &v.CategoryID, &v.CityID, &v.NeighbourhoodID, &v.Description,
		&v.PhotoURLs, &v.Criteria.TargetCategoryIDs, &v.Criteria.TargetNeighbourhoodIDs, &v.Criteria.MaxDistanceKm, &v.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Ad{}, application.ErrAdNotFound
		}
		return domain.Ad{}, fmt.Errorf("get ad by id: %w", err)
	}

	ad.State = domain.AdState(stateStr)
	if prevStateStr != nil {
		ps := domain.AdState(*prevStateStr)
		ad.PreviousState = &ps
	}
	ad.LatestVersion = v
	return ad, nil
}

// GetVersion retrieves a specific immutable historical AdVersion snapshot.
func (r *PostgresAdRepository) GetVersion(ctx context.Context, adID uuid.UUID, version int32) (domain.AdVersion, error) {
	const query = `
		SELECT
			ad_id, version, category_id, city_id, neighbourhood_id, description,
			photo_urls, target_category_ids, target_neighbourhood_ids, max_distance_km, created_at
		FROM ad_versions
		WHERE ad_id = $1 AND version = $2`

	var v domain.AdVersion
	err := r.pool.QueryRow(ctx, query, adID, version).Scan(
		&v.AdID, &v.Version, &v.CategoryID, &v.CityID, &v.NeighbourhoodID, &v.Description,
		&v.PhotoURLs, &v.Criteria.TargetCategoryIDs, &v.Criteria.TargetNeighbourhoodIDs, &v.Criteria.MaxDistanceKm, &v.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.AdVersion{}, application.ErrAdVersionNotFound
		}
		return domain.AdVersion{}, fmt.Errorf("get ad version: %w", err)
	}
	return v, nil
}

// ListByOwner returns all Ads owned by ownerID ordered by created_at DESC, id DESC.
func (r *PostgresAdRepository) ListByOwner(ctx context.Context, ownerID string) ([]application.AdSummary, error) {
	const query = `
		SELECT
			a.id, v.category_id, v.neighbourhood_id, v.description,
			a.state, a.current_version, a.created_at, a.updated_at
		FROM ads a
		JOIN ad_versions v
		  ON v.ad_id = a.id AND v.version = a.current_version
		WHERE a.owner_id = $1
		ORDER BY a.created_at DESC, a.id DESC`

	rows, err := r.pool.Query(ctx, query, ownerID)
	if err != nil {
		return nil, fmt.Errorf("list ads by owner: %w", err)
	}
	defer rows.Close()

	var summaries []application.AdSummary
	for rows.Next() {
		var s application.AdSummary
		if err := rows.Scan(
			&s.ID, &s.CategoryID, &s.NeighbourhoodID, &s.Description,
			&s.State, &s.CurrentVersion, &s.CreatedAt, &s.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan ad summary: %w", err)
		}
		summaries = append(summaries, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate ad summaries: %w", err)
	}
	return summaries, nil
}

func nonNilSlice(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
