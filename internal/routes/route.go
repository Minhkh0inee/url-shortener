package routes

import (
	"net/http"
	"url-shortener/internal/handler"
	"url-shortener/internal/middleware"
	"url-shortener/internal/ratelimit"
)

type Config struct {
	CreateLimiter ratelimit.Limiter
	TrustProxy    bool
}

func NewRouter(urlHandler *handler.URLHandler, healthHandler *handler.HealthHandler, cfg Config) *http.ServeMux {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", handler.GetHealth)
	mux.HandleFunc("GET /health/db", healthHandler.PingDB)
	mux.HandleFunc("GET /url", handler.GetUrlHello)

	rateLimitCreate := middleware.RateLimit(cfg.CreateLimiter, "create_url", cfg.TrustProxy)
	mux.Handle("POST /url", rateLimitCreate(http.HandlerFunc(urlHandler.CreateShortURL)))
	mux.HandleFunc("GET /url/{short_code}", urlHandler.GetByShortCode)
	mux.HandleFunc("GET /url/{short_code}/stats", urlHandler.GetURLStats)

	return mux
}
