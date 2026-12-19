package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	apperrors "url-shortener/internal/errors"
)

type DBPinger interface {
	Ping(ctx context.Context) error
}

type HealthHandler struct {
	pinger DBPinger
	logger *slog.Logger
}

func NewHealthHandler(pinger DBPinger) *HealthHandler {
	return &HealthHandler{
		pinger: pinger,
		logger: slog.Default(),
	}
}

func GetHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	fmt.Fprintf(w, "Server is running well")
}

func (h *HealthHandler) PingDB(w http.ResponseWriter, r *http.Request) {
	if err := h.pinger.Ping(r.Context()); err != nil {
		apperrors.WriteError(w, r, h.logger, &apperrors.AppError{
			Code:       "DB_UNAVAILABLE",
			ClientMsg:  "database unavailable",
			HTTPStatus: http.StatusServiceUnavailable,
			Err:        err,
		})
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]string{
		"status":   "ok",
		"database": "connected",
	})
}
