package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"url-shortener/internal/model"
	"url-shortener/internal/service"
)

type URLHandler struct {
	svc *service.URLService
}

func NewURLHandler(svc *service.URLService) *URLHandler {
	return &URLHandler{svc: svc}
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
		http.Error(w, "invalid json body", http.StatusBadRequest)
		return
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		http.Error(w, "body must contain a single JSON object", http.StatusBadRequest)
		return
	}

	resp, err := h.svc.CreateShortURL(r.Context(), req.LongURL)
	if err != nil {
		if errors.Is(err, service.ErrInvalidURL) {
			http.Error(w, "invalid long_url", http.StatusBadRequest)
			return
		}
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(resp)
}

func (h *URLHandler) GetByShortCode(w http.ResponseWriter, r *http.Request) {
	code := strings.TrimSpace(r.PathValue("short_code"))
	if code == "" {
		http.Error(w, "missing short_code", http.StatusBadRequest)
		return
	}

	item, err := h.svc.ResolveForRedirect(r.Context(), code)
	if err != nil {
		if errors.Is(err, service.ErrNotFound) {
			http.Error(w, "short_code not found", http.StatusNotFound)
			return
		}
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, item.LongURL, http.StatusFound)
}

func (h *URLHandler) GetURLStats(w http.ResponseWriter, r *http.Request) {
	code := strings.TrimSpace(r.PathValue("short_code"))
	if code == "" {
		http.Error(w, "missing short_code", http.StatusBadRequest)
		return
	}

	resp, err := h.svc.GetStats(r.Context(), code)
	if err != nil {
		if errors.Is(err, service.ErrNotFound) {
			http.Error(w, "short_code not found", http.StatusNotFound)
			return
		}
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(resp)
}
