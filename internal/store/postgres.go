package store

import (
	"context"
	"errors"
	"time"
	"url-shortener/internal/model"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	apperror "url-shortener/internal/errors"
)

type PostgresURLStore struct {
	pool *pgxpool.Pool
}

func NewPostgresURLStore(ctx context.Context, connString string) (*PostgresURLStore, error) {
	pool, err := pgxpool.New(ctx, connString)
	if err != nil {
		return nil, err
	}

	// shortcut: Neon compute cold start takes ~7s from this network, 15s covers it, lower if it wakes faster
	pingCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, err
	}

	return &PostgresURLStore{pool: pool}, nil
}

func (s *PostgresURLStore) Close() {
	s.pool.Close()
}

func (s *PostgresURLStore) GetByLongURL(ctx context.Context, longURL string) (model.URL, bool, error) {
	const q = `
                  SELECT short_code, long_url, clicks, created_at
                  FROM urls
                  WHERE long_url = $1
                  LIMIT 1
          `

	var item model.URL
	err := s.pool.QueryRow(ctx, q, longURL).Scan(
		&item.ShortCode,
		&item.LongURL,
		&item.Clicks,
		&item.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return model.URL{}, false, nil
		}
		return model.URL{}, false, err
	}

	return item, true, nil
}

func (s *PostgresURLStore) Ping(ctx context.Context) error {
	// 10s so a Neon cold start (~7s) does not report the database as down
	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return s.pool.Ping(pingCtx)
}

func (s *PostgresURLStore) GetByCode(ctx context.Context, code string) (model.URL, bool, error) {
	const q = `
		SELECT short_code, long_url, clicks, created_at
		FROM urls
		WHERE short_code = $1
	`

	var item model.URL
	err := s.pool.QueryRow(ctx, q, code).Scan(
		&item.ShortCode,
		&item.LongURL,
		&item.Clicks,
		&item.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return model.URL{}, false, apperror.ErrNotFound
		}
		return model.URL{}, false, err
	}

	return item, true, nil
}

func (s *PostgresURLStore) IncrementClicks(ctx context.Context, code string) (model.URL, bool, error) {
	const q = `
		UPDATE urls
		SET clicks = clicks + 1
		WHERE short_code = $1
		RETURNING short_code, long_url, clicks, created_at
	`

	var item model.URL
	err := s.pool.QueryRow(ctx, q, code).Scan(
		&item.ShortCode,
		&item.LongURL,
		&item.Clicks,
		&item.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return model.URL{}, false, apperror.ErrNotFound
		}
		return model.URL{}, false, err
	}

	return item, true, nil
}

func (s *PostgresURLStore) Create(ctx context.Context, item model.URL) error {
	const q = `
		INSERT INTO urls (short_code, long_url, clicks, created_at)
		VALUES ($1, $2, $3, $4)
	`

	_, err := s.pool.Exec(ctx, q, item.ShortCode, item.LongURL, item.Clicks, item.CreatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return apperror.ErrConflict
		}
		return err
	}

	return nil
}
