package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCORS(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	h := CORS("https://app.example.com", ok)

	for _, tc := range []struct {
		origin, wantAllow string
		wantStatus        int
	}{
		{"https://app.example.com", "https://app.example.com", http.StatusNoContent},
		{"https://evil.example.com", "", http.StatusOK},
	} {
		r := httptest.NewRequest(http.MethodOptions, "/url", nil)
		r.Header.Set("Origin", tc.origin)
		r.Header.Set("Access-Control-Request-Method", "POST")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)

		if got := w.Header().Get("Access-Control-Allow-Origin"); got != tc.wantAllow || w.Code != tc.wantStatus {
			t.Errorf("%s: got (%q, %d), want (%q, %d)", tc.origin, got, w.Code, tc.wantAllow, tc.wantStatus)
		}
	}
}
