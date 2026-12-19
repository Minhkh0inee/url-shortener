package errors

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	loggerCustom "url-shortener/internal/logger"
)

var (
	ErrNotFound     = errors.New("Resource not found")
	ErrUnauthorized = errors.New("Unauthorized")
	ErrConflict     = errors.New("Resource conflict")
	ErrInvalidURL   = errors.New("invalid url")
	ErrCodeTaken    = errors.New("short code already exists")
)

type AppError struct {
	Code       string
	ClientMsg  string
	HTTPStatus int
	Err        error
}

type errorResponse struct {
	Code  string `json:"code"`
	Error string `json:"error"`
}

func (e *AppError) Error() string {
	if e == nil {
		return ""
	}
	if e.Err != nil {
		return e.Err.Error()
	}
	if e.ClientMsg != "" {
		return e.ClientMsg
	}
	return e.Code
}

func (e *AppError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

func WriteError(w http.ResponseWriter, r *http.Request, logger *slog.Logger, err error) {
	status := http.StatusInternalServerError
	code := "INTERNAL_ERROR"
	clientMsg := "internal server error"
	var cause error = err

	var appErr *AppError
	if errors.As(err, &appErr) {
		if appErr.HTTPStatus != 0 {
			status = appErr.HTTPStatus
		}
		if appErr.Code != "" {
			code = appErr.Code
		}
		if appErr.ClientMsg != "" {
			clientMsg = appErr.ClientMsg
		}
		cause = appErr.Err
	}

	if logger != nil {
		attrs := []any{
			"request_id", loggerCustom.RequestIDFromContext(r.Context()),
			"code", code,
			"status", status,
			"method", r.Method,
			"path", r.URL.Path,
		}
		if cause != nil {
			attrs = append(attrs, "err", cause)
		}

		if status >= http.StatusInternalServerError {
			logger.ErrorContext(r.Context(), "request failed", attrs...)
		} else {
			logger.WarnContext(r.Context(), "client request error", attrs...)
		}
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(errorResponse{
		Code:  code,
		Error: clientMsg,
	})

}
