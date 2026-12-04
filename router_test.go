package main

import (
	"net/http/httptest"
	"strings"
	"testing"

	"go-microservice/config"
	"go-microservice/services"
	"go-microservice/storage"
)

func TestHTTPStackMetricsAndHealthBypassRateLimit(t *testing.T) {
	h := newHTTPHandler(config.Config{RateLimit: 0.001, RateBurst: 1},
		services.NewUserService(storage.NewUserStorage(), nil))
	for _, tt := range []struct {
		method, path string
		status       int
	}{
		{"GET", "/api/users", 200},
		{"GET", "/api/users", 429},
		{"GET", "/healthz", 200},
		{"GET", "/healthz", 200},
		{"GET", "/missing", 404},
		{"PATCH", "/api/users", 405},
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(tt.method, tt.path, nil))
		if w.Code != tt.status {
			t.Fatalf("%s %s: status = %d; want %d", tt.method, tt.path, w.Code, tt.status)
		}
		if tt.path == "/healthz" && w.Body.String() != "ok\n" {
			t.Fatalf("health response = %q", w.Body)
		}
	}
	for range 2 {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/metrics", nil))
		if w.Code != 200 {
			t.Fatalf("rate limiter blocked metrics: %d", w.Code)
		}
		for _, want := range []string{
			`http_requests_total{endpoint="/api/users",method="GET",status="200"} 1`,
			`http_requests_total{endpoint="/api/users",method="GET",status="429"} 1`,
			`http_requests_total{endpoint="unmatched",method="GET",status="404"} 1`,
			`http_requests_total{endpoint="unmatched",method="PATCH",status="405"} 1`,
			`http_request_duration_seconds_count{endpoint="/api/users",method="GET"} 2`,
		} {
			if !strings.Contains(w.Body.String(), want) {
				t.Errorf("metrics missing %q:\n%s", want, w.Body)
			}
		}
		if strings.Contains(w.Body.String(), `endpoint="/healthz"`) || strings.Contains(w.Body.String(), `endpoint="/metrics"`) {
			t.Fatal("health checks or metrics scrapes affected API request metrics")
		}
	}
}
