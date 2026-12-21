package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"url-shortener/internal/model"
	"url-shortener/internal/service"
)

type stubRepo struct {
	getByCodeFn       func(ctx context.Context, code string) (model.URL, bool, error)
	getByLongURLFn    func(ctx context.Context, longURL string) (model.URL, bool, error)
	incrementClicksFn func(ctx context.Context, code string) (model.URL, bool, error)
}

func (s *stubRepo) Create(ctx context.Context, item model.URL) error {
	return nil
}

func (s *stubRepo) GetByCode(ctx context.Context, code string) (model.URL, bool, error) {
	if s.getByCodeFn != nil {
		return s.getByCodeFn(ctx, code)
	}
	return model.URL{}, false, nil
}

func (s *stubRepo) GetByLongURL(ctx context.Context, longURL string) (model.URL, bool, error) {
	if s.getByLongURLFn != nil {
		return s.getByLongURLFn(ctx, longURL)
	}
	return model.URL{}, false, nil
}

func (s *stubRepo) IncrementClicks(ctx context.Context, code string) (model.URL, bool, error) {
	if s.incrementClicksFn != nil {
		return s.incrementClicksFn(ctx, code)
	}
	return model.URL{}, false, nil
}

func TestGetUrlHello(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/url", nil)
	rec := httptest.NewRecorder()

	GetUrlHello(rec, req)

	if rec.Code != http.StatusOK || rec.Body.String() != "hello" {
		t.Fatalf("got (%d, %q), want (200, \"hello\")", rec.Code, rec.Body.String())
	}
}

func TestCreateShortURL_InvalidJSON(t *testing.T) {
	h := NewURLHandler(service.NewURLService(&stubRepo{}, "http://localhost:8080"))

	oversized := `{"long_url":"https://example.com/` + strings.Repeat("a", 1<<20) + `"}`
	cases := []string{
		``,
		`{invalid`,
		`{"long_url":"https://example.com"}{"extra":1}`,
		`{}`,
		`{"long_url":null}`,
		`{"long_url":"undefined"}`,
		`{"long_url":"javascript:alert(1)"}`,
		`{"long_url":"http://169.254.169.254/latest/meta-data/"}`,
		`{"long_url":"http://127.0.0.1:8080/admin"}`,
		oversized,
	}
	for _, body := range cases {
		req := httptest.NewRequest(http.MethodPost, "/url", strings.NewReader(body))
		rec := httptest.NewRecorder()

		h.CreateShortURL(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Errorf("for body (len=%d) got status %d, want 400", len(body), rec.Code)
		}
	}
}

func TestGetByShortCode(t *testing.T) {
	t.Run("redirect 302", func(t *testing.T) {
		repo := &stubRepo{
			incrementClicksFn: func(ctx context.Context, code string) (model.URL, bool, error) {
				return model.URL{ShortCode: code, LongURL: "https://example.com", Clicks: 1}, true, nil
			},
		}
		h := NewURLHandler(service.NewURLService(repo, "http://localhost:8080"))

		req := httptest.NewRequest(http.MethodGet, "/url/abc1234", nil)
		req.SetPathValue("short_code", "abc1234")
		rec := httptest.NewRecorder()

		h.GetByShortCode(rec, req)

		if rec.Code != http.StatusFound {
			t.Fatalf("got status %d, want 302", rec.Code)
		}
		if loc := rec.Header().Get("Location"); loc != "https://example.com" {
			t.Errorf("got Location %q, want https://example.com", loc)
		}
	})

	t.Run("not found 404", func(t *testing.T) {
		h := NewURLHandler(service.NewURLService(&stubRepo{}, "http://localhost:8080"))

		req := httptest.NewRequest(http.MethodGet, "/url/missing", nil)
		req.SetPathValue("short_code", "missing")
		rec := httptest.NewRecorder()

		h.GetByShortCode(rec, req)

		if rec.Code != http.StatusNotFound {
			t.Fatalf("got status %d, want 404", rec.Code)
		}
	})
}

func TestGetURLStats(t *testing.T) {
	repo := &stubRepo{
		getByCodeFn: func(ctx context.Context, code string) (model.URL, bool, error) {
			return model.URL{ShortCode: code, LongURL: "https://example.com", Clicks: 7}, true, nil
		},
	}
	h := NewURLHandler(service.NewURLService(repo, "http://localhost:8080"))

	req := httptest.NewRequest(http.MethodGet, "/url/abc1234/stats", nil)
	req.SetPathValue("short_code", "abc1234")
	rec := httptest.NewRecorder()

	h.GetURLStats(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("got status %d, want 200", rec.Code)
	}
	var resp model.URLStatsResponse
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if resp.Clicks != 7 || resp.ShortCode != "abc1234" {
		t.Errorf("unexpected response: %+v", resp)
	}
}
