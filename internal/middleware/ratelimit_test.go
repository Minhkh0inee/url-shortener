package middleware

import (
	"net/http/httptest"
	"testing"
)

func TestClientIP(t *testing.T) {
	r := httptest.NewRequest("POST", "/url", nil)
	r.RemoteAddr = "10.0.0.5:1234"
	r.Header.Set("X-Real-IP", "1.1.1.1")
	r.Header.Set("X-Forwarded-For", "9.9.9.9")
	r.Header.Set("CF-Connecting-IP", "8.8.8.8")

	if got := clientIP(r, true); got != "1.1.1.1" {
		t.Errorf("trusted: got %q, want X-Real-IP", got)
	}
	if got := clientIP(r, false); got != "10.0.0.5" {
		t.Errorf("untrusted: got %q, want RemoteAddr", got)
	}
	r.Header.Del("X-Real-IP")
	if got := clientIP(r, true); got != "10.0.0.5" {
		t.Errorf("no X-Real-IP: got %q, want RemoteAddr", got)
	}
}
