package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"url-shortener/internal/handler"
	"url-shortener/internal/logger"
	"url-shortener/internal/routes"
	"url-shortener/internal/store"
)

func main() {
	logger.InitLogger()
	dbURL := os.Getenv("DATABASE_URL")

	if dbURL == "" {
		slog.Error("DATABASE_URL is required")
		os.Exit(1)
	}
	ctx := context.Background()
	pgStore, err := store.NewPostgresURLStore(ctx, dbURL)
	if err != nil {
		slog.Error("failed to connect to neon postgres", "error", err)
		os.Exit(1)
	}
	defer pgStore.Close()
	slog.Info("connected to neon postgres")
	urlHandler := handler.NewURLHandler(pgStore)
	mux := routes.NewRouter(urlHandler)

	addr := ":8080"
	slog.Info("server starting", "addr", addr)

	if err := http.ListenAndServe(addr, logger.LoggingMiddleware(mux)); err != nil {
		slog.Error("server failed to start", "error", err)
		os.Exit(1)
	}
}
