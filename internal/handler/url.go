package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"url-shortener/internal/model"
	"url-shortener/internal/store"
)

type URLHandler struct {
	store *store.PostgresURLStore
}

func NewURLHandler(s *store.PostgresURLStore) *URLHandler {
	return &URLHandler{store: s}
}

func GetUrlHello(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	fmt.Fprintf(w, "hello")
}

func (h *URLHandler) GetByShortCode(w http.ResponseWriter, r *http.Request) {
	code := strings.TrimSpace(r.PathValue("short_code"))

	if code == "" {
		http.Error(w, "missing short_code", http.StatusBadRequest)
		return
	}

	item, ok, err := h.store.IncrementClicks(r.Context(), code)
	if err != nil {
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	if !ok {
		http.Error(w, "short_code not found", http.StatusNotFound)
		return
	}

	http.Redirect(w, r, item.LongURL, http.StatusFound)

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	fmt.Fprintf(w, "code: %s", code)
}

func (h *URLHandler) GetURLStats(w http.ResponseWriter, r *http.Request) {
	code := strings.TrimSpace(r.PathValue("short_code"))
	if code == "" {
		http.Error(w, "missing short_code", http.StatusBadRequest)
		return
	}

	item, ok, err := h.store.GetByCode(r.Context(), code)
	if err != nil {
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	if !ok {
		http.Error(w, "short_code not found", http.StatusNotFound)
		return
	}

	resp := model.URLStatsResponse{
		ShortCode: item.ShortCode,
		LongURL:   item.LongURL,
		Clicks:    item.Clicks,
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(resp)
}
