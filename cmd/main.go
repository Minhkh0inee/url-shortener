package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"url-shortener/internal/handler"
	"url-shortener/internal/logger"
	"url-shortener/internal/routes"
	"url-shortener/internal/service"
	"url-shortener/internal/store"
	"url-shortener/pkg/config"
)

func main() {
	logger.InitLogger()

	cfg, err := config.Load()
	if err != nil {
		slog.Error("failed to load config", "error", err)
		os.Exit(1)
	}

	ctx := context.Background()
	pgStore, err := store.NewPostgresURLStore(ctx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("failed to connect to neon postgres", "error", err)
		os.Exit(1)
	}
	defer pgStore.Close()

	urlSvc := service.NewURLService(pgStore, cfg.BaseURL)
	urlHandler := handler.NewURLHandler(urlSvc)
	mux := routes.NewRouter(urlHandler)

	addr := ":" + cfg.Port
	slog.Info("server starting", "addr", addr)

	httpHandler := logger.RequestIDMiddleware(
		logger.LoggingMiddleware(mux),
	)

	if err := http.ListenAndServe(addr, httpHandler); err != nil {
		slog.Error("server failed to start", "error", err)
		os.Exit(1)
	}
}
