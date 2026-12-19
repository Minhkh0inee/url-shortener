package routes

import (
	"net/http"
	"url-shortener/internal/handler"
)

func NewRouter(urlHandler *handler.URLHandler, healthHandler *handler.HealthHandler) *http.ServeMux {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", handler.GetHealth)
	mux.HandleFunc("GET /health/db", healthHandler.PingDB)
	mux.HandleFunc("GET /url", handler.GetUrlHello)
	mux.HandleFunc("POST /url", urlHandler.CreateShortURL)
	mux.HandleFunc("GET /url/{short_code}", urlHandler.GetByShortCode)
	mux.HandleFunc("GET /url/{short_code}/stats", urlHandler.GetURLStats)

	return mux
}
