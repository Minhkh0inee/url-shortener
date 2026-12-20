package ratelimit

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

const fixedWindowScript = `
local current = redis.call("INCR", KEYS[1])
if current == 1 then
  redis.call("EXPIRE", KEYS[1], tonumber(ARGV[1]))
end
local ttl = redis.call("TTL", KEYS[1])
return {current, ttl}
`

type Result struct {
	Allowed    bool
	Remaining  int
	RetryAfter time.Duration
}

type Limiter interface {
	Allow(ctx context.Context, key string) (Result, error)
}

type RedisFixedWindow struct {
	rdb     *redis.Client
	script  *redis.Script
	limit   int
	window  time.Duration
	timeout time.Duration
}

func NewRedisFixedWindow(rdb *redis.Client, limit int, window, timeout time.Duration) *RedisFixedWindow {
	return &RedisFixedWindow{
		rdb:     rdb,
		script:  redis.NewScript(fixedWindowScript),
		limit:   limit,
		window:  window,
		timeout: timeout,
	}
}

func (l *RedisFixedWindow) Allow(ctx context.Context, key string) (Result, error) {
	if l == nil || l.rdb == nil {
		return Result{Allowed: true}, nil
	}

	opCtx, cancel := context.WithTimeout(ctx, l.timeout)
	defer cancel()

	windowSec := int(l.window.Seconds())
	if windowSec < 1 {
		windowSec = 1
	}

	vals, err := l.script.Run(opCtx, l.rdb, []string{key}, windowSec).Int64Slice()

	if err != nil {
		return Result{}, fmt.Errorf("Run rate limit script %w", err)
	}

	if len(vals) < 2 {
		return Result{}, fmt.Errorf("unexpected rate limit script output: %v", vals)
	}

	current := int(vals[0])
	ttlSec := vals[1]

	retryAfter := time.Duration(ttlSec) * time.Second
	if retryAfter < 0 {
		retryAfter = l.window
	}

	remaining := l.limit - current
	if remaining < 0 {
		remaining = 0
	}

	return Result{
		Allowed:    current <= l.limit,
		Remaining:  remaining,
		RetryAfter: retryAfter,
	}, nil
}
