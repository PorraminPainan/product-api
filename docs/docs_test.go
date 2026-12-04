package docs

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRoutes(t *testing.T) {
	mux := http.NewServeMux()
	Register(mux)

	tests := []struct {
		path     string
		wantCode int
		contains string
	}{
		{"/", http.StatusFound, ""},
		{"/docs", http.StatusOK, "SwaggerUIBundle"},
		{"/openapi.yaml", http.StatusOK, "openapi: 3.0.3"},
	}
	for _, tc := range tests {
		t.Run(tc.path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest("GET", tc.path, nil))
			if rec.Code != tc.wantCode || !strings.Contains(rec.Body.String(), tc.contains) {
				t.Fatalf("status = %d, body = %.80s", rec.Code, rec.Body)
			}
		})
	}
}
