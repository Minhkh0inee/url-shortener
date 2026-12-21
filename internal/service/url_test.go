package service

import (
	"context"
	"errors"
	"net"
	"net/http"
	"testing"
	"time"
	apperror "url-shortener/internal/errors"
	"url-shortener/internal/model"
)

type mockURLRepo struct {
	createFn       func(ctx context.Context, item model.URL) error
	getByCodeFn    func(ctx context.Context, code string) (model.URL, bool, error)
	getByLongURLFn func(ctx context.Context, code string) (model.URL, bool, error)

	incrementClicksFn func(ctx context.Context, code string) (model.URL, bool, error)
}

func (m *mockURLRepo) Create(ctx context.Context, item model.URL) error {
	if m.createFn != nil {
		return m.createFn(ctx, item)
	}
	return nil
}

func (m *mockURLRepo) GetByLongURL(ctx context.Context, longURL string) (model.URL, bool, error) {
	if m.getByLongURLFn != nil {
		return m.getByLongURLFn(ctx, longURL)
	}
	return model.URL{}, false, nil
}

func (m *mockURLRepo) GetByCode(ctx context.Context, code string) (model.URL, bool, error) {
	if m.getByCodeFn != nil {
		return m.getByCodeFn(ctx, code)
	}
	return model.URL{}, false, nil
}

func (m *mockURLRepo) IncrementClicks(ctx context.Context, code string) (model.URL, bool, error) {
	if m.incrementClicksFn != nil {
		return m.incrementClicksFn(ctx, code)
	}
	return model.URL{}, false, nil
}

func TestIsSafeIP(t *testing.T) {
	cases := []struct {
		ip   string
		safe bool
	}{
		{"127.0.0.1", false},
		{"10.0.0.1", false},
		{"172.16.0.1", false},
		{"192.168.1.1", false},
		{"100.64.0.1", false},
		{"169.254.169.254", false},
		{"8.8.8.8", true},
		{"1.1.1.1", true},
	}

	for _, tc := range cases {
		ip := net.ParseIP(tc.ip)
		if got := IsSafeIP(ip); got != tc.safe {
			t.Errorf("IsSafeIP(%s) = %v, want %v", tc.ip, got, tc.safe)
		}
	}
}

func TestCreateShortURL_InvalidFormat(t *testing.T) {
	svc := NewURLService(&mockURLRepo{}, "http://localhost:8080")

	invalidURLs := []string{
		"",
		"   ",
		"undefined",
		"null",
		"not-a-url",
		"http://",
		"https://",
		"ftp://example.com",
		"javascript:alert(1)",
		"data:text/html,<script>alert(1)</script>",
		"file:///etc/passwd",
		"gopher://127.0.0.1:6379/_INFO",
		"https://example.com\r\nSet-Cookie: evil=1",
		"http://127.0.0.1/admin",
		"http://169.254.169.254/latest/meta-data/",
		"http://10.0.0.1:8080",
		"http://[::1]/",
		"http://0.0.0.0/",
	}
	for _, raw := range invalidURLs {
		_, err := svc.CreateShortURL(context.Background(), raw)
		var appErr *apperror.AppError
		if !errors.As(err, &appErr) {
			t.Fatalf("expected AppError for %q, got %v", raw, err)
		}
		if appErr.HTTPStatus != http.StatusBadRequest || appErr.Code != "INVALID_URL" {
			t.Errorf("for %q got (%d, %s), want (400, INVALID_URL)", raw, appErr.HTTPStatus, appErr.Code)
		}
	}
}

func TestResolveForRedirect(t *testing.T) {
	t.Run("found", func(t *testing.T) {
		repo := &mockURLRepo{
			incrementClicksFn: func(ctx context.Context, code string) (model.URL, bool, error) {
				return model.URL{ShortCode: code, LongURL: "https://example.com", Clicks: 1}, true, nil
			},
		}
		svc := NewURLService(repo, "http://localhost:8080")
		item, err := svc.ResolveForRedirect(context.Background(), "abc1234")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if item.LongURL != "https://example.com" || item.Clicks != 1 {
			t.Errorf("unexpected item: %+v", item)
		}
	})

	t.Run("not found", func(t *testing.T) {
		repo := &mockURLRepo{
			incrementClicksFn: func(ctx context.Context, code string) (model.URL, bool, error) {
				return model.URL{}, false, nil
			},
		}
		svc := NewURLService(repo, "http://localhost:8080")
		_, err := svc.ResolveForRedirect(context.Background(), "missing")
		var appErr *apperror.AppError
		if !errors.As(err, &appErr) || appErr.HTTPStatus != http.StatusNotFound {
			t.Fatalf("expected 404 AppError, got %v", err)
		}
	})

	t.Run("db error", func(t *testing.T) {
		repo := &mockURLRepo{
			incrementClicksFn: func(ctx context.Context, code string) (model.URL, bool, error) {
				return model.URL{}, false, errors.New("db down")
			},
		}
		svc := NewURLService(repo, "http://localhost:8080")
		_, err := svc.ResolveForRedirect(context.Background(), "abc1234")
		var appErr *apperror.AppError
		if !errors.As(err, &appErr) || appErr.HTTPStatus != http.StatusInternalServerError {
			t.Fatalf("expected 500 AppError, got %v", err)
		}
	})
}

func TestGetStats(t *testing.T) {
	t.Run("found", func(t *testing.T) {
		repo := &mockURLRepo{
			getByCodeFn: func(ctx context.Context, code string) (model.URL, bool, error) {
				return model.URL{
					ShortCode: code,
					LongURL:   "https://example.com",
					Clicks:    42,
					CreatedAt: time.Now(),
				}, true, nil
			},
		}
		svc := NewURLService(repo, "http://localhost:8080")
		stats, err := svc.GetStats(context.Background(), "abc1234")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if stats.Clicks != 42 || stats.ShortCode != "abc1234" {
			t.Errorf("unexpected stats: %+v", stats)
		}
	})

	t.Run("not found", func(t *testing.T) {
		repo := &mockURLRepo{}
		svc := NewURLService(repo, "http://localhost:8080")
		_, err := svc.GetStats(context.Background(), "missing")
		var appErr *apperror.AppError
		if !errors.As(err, &appErr) || appErr.HTTPStatus != http.StatusNotFound {
			t.Fatalf("expected 404 AppError, got %v", err)
		}
	})
}

func TestCreateShortURL_ReturnsExistingCode(t *testing.T) {
	repo := &mockURLRepo{
		getByLongURLFn: func(ctx context.Context, longURL string) (model.URL, bool, error) {
			return model.URL{ShortCode: "abc1234", LongURL: longURL}, true, nil
		},
		createFn: func(ctx context.Context, item model.URL) error {
			t.Errorf("Create called for an existing long URL")
			return nil
		},
	}
	svc := NewURLService(repo, "http://localhost:8080")

	resp, err := svc.CreateShortURL(context.Background(), "https://example.com/landing")
	if err != nil {
		t.Fatalf("CreateShortURL: %v", err)
	}
	if resp.ShortCode != "abc1234" || resp.ShortURL != "http://localhost:8080/url/abc1234" {
		t.Fatalf("got (%q, %q), want existing short code", resp.ShortCode, resp.ShortURL)
	}
}
