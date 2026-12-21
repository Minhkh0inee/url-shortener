package store

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/redis/go-redis/v9"
)

func NewRedisClient(ctx context.Context, redisUrl string) (*redis.Client, error) {
	opt, err := redis.ParseURL(redisUrl)
	if err != nil {
		return nil, fmt.Errorf("parse redis url: %w", err)
	}

	opt.DialTimeout = 3 * time.Second
	opt.ReadTimeout = 2 * time.Second
	opt.WriteTimeout = 2 * time.Second

	rdb := redis.NewClient(opt)

	const attempts = 3
	for i := 1; ; i++ {
		pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		err = rdb.Ping(pingCtx).Err()
		cancel()

		if err == nil {
			return rdb, nil
		}
		if i == attempts {
			_ = rdb.Close()
			return nil, fmt.Errorf("ping redis after %d attempts: %w", attempts, err)
		}
		slog.Warn("redis ping failed, retrying", "attempt", i, "error", err)
		time.Sleep(2 * time.Second)
	}
}
