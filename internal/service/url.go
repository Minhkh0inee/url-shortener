package service

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"time"
	apperror "url-shortener/internal/errors"
	"url-shortener/internal/model"
)

const base62Chars = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"

type URLRepository interface {
	Create(ctx context.Context, item model.URL) error
	GetByCode(ctx context.Context, code string) (model.URL, bool, error)
	GetByLongURL(ctx context.Context, longURL string) (model.URL, bool, error)
	IncrementClicks(ctx context.Context, code string) (model.URL, bool, error)
}

type URLService struct {
	repo       URLRepository
	baseURL    string
	httpClient *http.Client
}

func NewURLService(repo URLRepository, baseURL string) *URLService {
	return &URLService{
		repo:       repo,
		baseURL:    strings.TrimRight(baseURL, "/"),
		httpClient: NewSafeHTTPClient(5*time.Second, 5),
	}
}

func (s *URLService) CreateShortURL(ctx context.Context, rawURL string) (model.ShortenResponse, error) {
	cleaned := strings.TrimSpace(rawURL)

	parsed, err := url.ParseRequestURI(cleaned)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return model.ShortenResponse{}, &apperror.AppError{
			Code:       "INVALID_URL",
			ClientMsg:  "invalid format",
			HTTPStatus: http.StatusBadRequest,
			Err:        err,
		}
	}

	existing, ok, err := s.repo.GetByLongURL(ctx, cleaned)
	if err != nil {
		return model.ShortenResponse{}, &apperror.AppError{
			Code:       "INTERNAL_ERROR",
			ClientMsg:  "internal server error",
			HTTPStatus: http.StatusInternalServerError,
			Err:        err,
		}
	}
	if ok {
		return model.ShortenResponse{
			ShortCode: existing.ShortCode,
			ShortURL:  fmt.Sprintf("%s/url/%s", s.baseURL, existing.ShortCode),
		}, nil
	}

	if _, err := SafeGet(ctx, s.httpClient, cleaned, 1024); err != nil {
		return model.ShortenResponse{}, &apperror.AppError{
			Code:       "INVALID_URL",
			ClientMsg:  "invalid or blocked long_url",
			HTTPStatus: http.StatusBadRequest,
			Err:        err,
		}
	}

	const maxRetries = 5
	for i := 0; i < maxRetries; i++ {
		code, err := generateBase62Code(7)
		if err != nil {
			return model.ShortenResponse{}, &apperror.AppError{
				Code:       "INTERNAL_ERROR",
				ClientMsg:  "internal server error",
				HTTPStatus: http.StatusInternalServerError,
				Err:        err,
			}
		}

		record := model.URL{
			ShortCode: code,
			LongURL:   cleaned,
			Clicks:    0,
			CreatedAt: time.Now().UTC(),
		}

		err = s.repo.Create(ctx, record)
		if err == nil {
			return model.ShortenResponse{
				ShortCode: code,
				ShortURL:  fmt.Sprintf("%s/url/%s", s.baseURL, code),
			}, nil
		}

		if !errors.Is(err, apperror.ErrCodeTaken) {
			return model.ShortenResponse{}, &apperror.AppError{
				Code:       "INTERNAL_ERROR",
				ClientMsg:  "internal server error",
				HTTPStatus: http.StatusInternalServerError,
				Err:        err,
			}
		}
	}

	return model.ShortenResponse{}, &apperror.AppError{
		Code:       "INTERNAL_ERROR",
		ClientMsg:  "internal server error",
		HTTPStatus: http.StatusInternalServerError,
		Err:        fmt.Errorf("failed to generate unique short code after %d attempts", maxRetries),
	}
}

func (s *URLService) ResolveForRedirect(ctx context.Context, code string) (model.URL, error) {
	item, ok, err := s.repo.IncrementClicks(ctx, code)
	if err != nil {
		return model.URL{}, &apperror.AppError{
			Code:       "INTERNAL_ERROR",
			ClientMsg:  "internal server error",
			HTTPStatus: http.StatusInternalServerError,
			Err:        err,
		}
	}
	if !ok {
		return model.URL{}, &apperror.AppError{
			Code:       "NOT_FOUND",
			ClientMsg:  "short_code not found",
			HTTPStatus: http.StatusNotFound,
			Err:        apperror.ErrNotFound,
		}
	}
	return item, nil
}

func (s *URLService) Get(ctx context.Context, longURL string) (model.URLStatsResponse, error) {
	item, ok, err := s.repo.GetByLongURL(ctx, longURL)
	if err != nil {
		return model.URLStatsResponse{}, &apperror.AppError{
			Code:       "INTERNAL_ERROR",
			ClientMsg:  "internal server error",
			HTTPStatus: http.StatusInternalServerError,
			Err:        err,
		}
	}

	if !ok {
		return model.URLStatsResponse{}, &apperror.AppError{
			Code:       "NOT_FOUND",
			ClientMsg:  "short_code not found",
			HTTPStatus: http.StatusNotFound,
			Err:        apperror.ErrNotFound,
		}
	}

	return model.URLStatsResponse{
		ShortCode: item.ShortCode,
		LongURL:   item.LongURL,
	}, nil

}

func (s *URLService) GetStats(ctx context.Context, code string) (model.URLStatsResponse, error) {
	item, ok, err := s.repo.GetByCode(ctx, code)
	if err != nil {
		return model.URLStatsResponse{}, &apperror.AppError{
			Code:       "INTERNAL_ERROR",
			ClientMsg:  "internal server error",
			HTTPStatus: http.StatusInternalServerError,
			Err:        err,
		}
	}
	if !ok {
		return model.URLStatsResponse{}, &apperror.AppError{
			Code:       "NOT_FOUND",
			ClientMsg:  "short_code not found",
			HTTPStatus: http.StatusNotFound,
			Err:        apperror.ErrNotFound,
		}
	}

	return model.URLStatsResponse{
		ShortCode: item.ShortCode,
		LongURL:   item.LongURL,
		Clicks:    item.Clicks,
	}, nil
}

func generateBase62Code(length int) (string, error) {
	var b strings.Builder
	b.Grow(length)
	max := big.NewInt(int64(len(base62Chars)))

	for i := 0; i < length; i++ {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		b.WriteByte(base62Chars[n.Int64()])
	}

	return b.String(), nil
}
