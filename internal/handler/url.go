package handler

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	apperrors "url-shortener/internal/errors"
	"url-shortener/internal/model"
	"url-shortener/internal/service"
)

type URLHandler struct {
	svc    *service.URLService
	logger *slog.Logger
}

func NewURLHandler(svc *service.URLService) *URLHandler {
	return &URLHandler{
		svc:    svc,
		logger: slog.Default(),
	}
}

func GetUrlHello(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	fmt.Fprint(w, "hello")
}

func (h *URLHandler) CreateShortURL(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	defer r.Body.Close()

	var req model.ShortenRequest
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&req); err != nil {
		apperrors.WriteError(w, r, h.logger, &apperrors.AppError{
			Code:       "INVALID_JSON",
			ClientMsg:  "invalid json body",
			HTTPStatus: http.StatusBadRequest,
			Err:        err,
		})
		return
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		apperrors.WriteError(w, r, h.logger, &apperrors.AppError{
			Code:       "INVALID_JSON",
			ClientMsg:  "body must contain a single JSON object",
			HTTPStatus: http.StatusBadRequest,
			Err:        err,
		})
		return
	}

	resp, err := h.svc.CreateShortURL(r.Context(), req.LongURL)
	if err != nil {
		apperrors.WriteError(w, r, h.logger, err)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(resp)
}

func (h *URLHandler) GetByShortCode(w http.ResponseWriter, r *http.Request) {
	code := strings.TrimSpace(r.PathValue("short_code"))
	if code == "" {
		apperrors.WriteError(w, r, h.logger, &apperrors.AppError{
			Code:       "MISSING_SHORT_CODE",
			ClientMsg:  "missing short_code",
			HTTPStatus: http.StatusBadRequest,
		})
		return
	}

	item, err := h.svc.ResolveForRedirect(r.Context(), code)
	if err != nil {
		apperrors.WriteError(w, r, h.logger, err)
		return
	}

	http.Redirect(w, r, item.LongURL, http.StatusFound)
}

func (h *URLHandler) GetURLStats(w http.ResponseWriter, r *http.Request) {
	code := strings.TrimSpace(r.PathValue("short_code"))
	if code == "" {
		apperrors.WriteError(w, r, h.logger, &apperrors.AppError{
			Code:       "MISSING_SHORT_CODE",
			ClientMsg:  "missing short_code",
			HTTPStatus: http.StatusBadRequest,
		})
		return
	}

	resp, err := h.svc.GetStats(r.Context(), code)
	if err != nil {
		apperrors.WriteError(w, r, h.logger, err)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(resp)
}
