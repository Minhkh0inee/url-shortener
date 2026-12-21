package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
	"url-shortener/internal/handler"
	"url-shortener/internal/logger"
	"url-shortener/internal/middleware"
	"url-shortener/internal/ratelimit"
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

	redisClient, err := store.NewRedisClient(ctx, cfg.UpstashRedisURL)
	if err != nil {
		slog.Error("failed to connect to upstash redis", "error", err)
		os.Exit(1)
	}
	defer redisClient.Close()

	cachedStore := store.NewCachedURLStore(pgStore, redisClient, 24*time.Hour)
	urlSvc := service.NewURLService(cachedStore, cfg.BaseURL)
	urlHandler := handler.NewURLHandler(urlSvc)
	healthHandler := handler.NewHealthHandler(pgStore)
	createLimiter := ratelimit.NewRedisFixedWindow(
		redisClient,
		20,
		time.Minute,
		200*time.Millisecond,
	)
	mux := routes.NewRouter(urlHandler, healthHandler, routes.Config{
		CreateLimiter: createLimiter,
		TrustProxy:    cfg.TrustProxy,
	})

	addr := ":" + cfg.Port
	slog.Info("server starting", "addr", addr)

	httpHandler := logger.RequestIDMiddleware(
		logger.LoggingMiddleware(middleware.CORS(cfg.CORSOrigin, mux)),
	)

	signalCtx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	srv := &http.Server{
		Addr:              addr,
		Handler:           httpHandler,
		ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.ListenAndServe()
	}()

	select {
	case <-signalCtx.Done():
		slog.Info("shutdown signal received")
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("server failed", "error", err)
			return
		}
		slog.Info("server stopped")
		return
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Error("graceful shutdown failed", "error", err)
		if closeErr := srv.Close(); closeErr != nil {
			slog.Error("forced server close failed", "error", closeErr)
		}
		return
	}

	slog.Info("server stopped cleanly")
}
