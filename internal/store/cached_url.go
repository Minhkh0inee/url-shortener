package store

import (
	"context"
	"log/slog"
	"time"
	"url-shortener/internal/model"
	"url-shortener/internal/service"

	"github.com/redis/go-redis/v9"
)

type CachedURLStore struct {
	primary service.URLRepository
	rdb     *redis.Client
	ttl     time.Duration
}

func NewCachedURLStore(primary service.URLRepository, rdb *redis.Client, ttl time.Duration) *CachedURLStore {
	return &CachedURLStore{
		primary: primary,
		rdb:     rdb,
		ttl:     ttl,
	}
}

func cacheKey(code string) string {
	return "url:" + code
}

func (s *CachedURLStore) Create(ctx context.Context, item model.URL) error {
	if err := s.primary.Create(ctx, item); err != nil {
		return err
	}

	if s.rdb != nil {
		if err := s.rdb.Set(ctx, cacheKey(item.ShortCode), item.LongURL, s.ttl).Err(); err != nil {
			slog.Warn("failed to warm redis cache", "short_code", item.ShortCode, "error", err)
		}
	}

	return nil
}

func (s *CachedURLStore) GetByCode(ctx context.Context, code string) (model.URL, bool, error) {
	return s.primary.GetByCode(ctx, code)
}

func (s *CachedURLStore) IncrementClicks(ctx context.Context, code string) (model.URL, bool, error) {
	if s.rdb != nil {
		longURL, err := s.rdb.Get(ctx, cacheKey(code)).Result()
		if err == nil && longURL != "" {
			go func() {
				bgCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				defer cancel()
				if _, _, err := s.primary.IncrementClicks(bgCtx, code); err != nil {
					slog.Warn("failed to increment clicks in postgres", "short_code", code, "error", err)
				}
			}()

			return model.URL{
				ShortCode: code,
				LongURL:   longURL,
			}, true, nil
		}
	}

	item, ok, err := s.primary.IncrementClicks(ctx, code)
	if err != nil || !ok {
		return item, ok, err
	}

	if s.rdb != nil {
		if err := s.rdb.Set(ctx, cacheKey(code), item.LongURL, s.ttl).Err(); err != nil {
			slog.Warn("failed to populate redis cache", "short_code", code, "error", err)
		}
	}

	return item, true, nil
}
