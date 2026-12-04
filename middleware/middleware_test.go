package middleware

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"go-microservice/metrics"

	"github.com/gorilla/mux"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

func scrape(t *testing.T, reg *prometheus.Registry) string {
	t.Helper()
	w := httptest.NewRecorder()
	promhttp.HandlerFor(reg, promhttp.HandlerOpts{}).ServeHTTP(w, httptest.NewRequest("GET", "/metrics", nil))
	if w.Code != 200 {
		t.Fatalf("metrics scrape failed: %d %s", w.Code, w.Body)
	}
	return w.Body.String()
}

func TestMetricsStatusAndRouteTemplate(t *testing.T) {
	for _, tt := range []struct {
		name   string
		status int
		handle http.HandlerFunc
	}{
		{"implicit empty", 200, func(http.ResponseWriter, *http.Request) {}},
		{"implicit write", 200, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) }},
		{"created", 201, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(201) }},
		{"deleted", 204, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) }},
		{"bad request", 400, func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "bad", 400) }},
		{"internal error", 500, func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "failed", 500) }},
		{"first status wins", 201, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(201); w.WriteHeader(500) }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			reg := prometheus.NewRegistry()
			r := mux.NewRouter()
			r.Use(Metrics(metrics.New(reg)))
			r.HandleFunc("/api/users/{id}", tt.handle).Methods("GET")
			for _, id := range []string{"1", "2"} {
				w := httptest.NewRecorder()
				r.ServeHTTP(w, httptest.NewRequest("GET", "/api/users/"+id, nil))
				if w.Code != tt.status {
					t.Fatalf("response status = %d; want %d", w.Code, tt.status)
				}
			}
			body := scrape(t, reg)
			for _, want := range []string{
				fmt.Sprintf(`http_requests_total{endpoint="/api/users/{id}",method="GET",status="%d"} 2`, tt.status),
				`http_request_duration_seconds_count{endpoint="/api/users/{id}",method="GET"} 2`,
				`http_request_duration_seconds_bucket{endpoint="/api/users/{id}",method="GET",le="0.01"}`,
			} {
				if !strings.Contains(body, want) {
					t.Errorf("scrape missing %q:\n%s", want, body)
				}
			}
			if strings.Contains(body, `endpoint="/api/users/1"`) {
				t.Fatal("metrics use user IDs instead of route templates")
			}
		})
	}
}

func TestRateLimiterRejectionsAreMeasured(t *testing.T) {
	reg := prometheus.NewRegistry()
	r := mux.NewRouter()
	// A very low rate keeps this deterministic without sleeping for refill.
	r.Use(Metrics(metrics.New(reg)), RateLimiter(0.001, 2))
	calls := 0
	h := func(w http.ResponseWriter, _ *http.Request) { calls++; w.WriteHeader(204) }
	r.HandleFunc("/api/users", h).Methods("GET")
	r.HandleFunc("/api/users/{id}", h).Methods("DELETE")
	for i, tt := range []struct {
		method, path string
		status       int
	}{
		{"GET", "/api/users", 204}, {"DELETE", "/api/users/1", 204},
		{"GET", "/api/users", 429}, {"DELETE", "/api/users/2", 429},
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(tt.method, tt.path, nil))
		if w.Code != tt.status {
			t.Fatalf("request %d: status = %d; want %d", i, w.Code, tt.status)
		}
		if tt.status == 429 && w.Header().Get("Retry-After") != "1" {
			t.Errorf("missing Retry-After on request %d", i)
		}
	}
	if calls != 2 {
		t.Fatalf("handler called %d times; want 2", calls)
	}
	body := scrape(t, reg)
	for _, want := range []string{
		`http_requests_total{endpoint="/api/users",method="GET",status="429"} 1`,
		`http_requests_total{endpoint="/api/users/{id}",method="DELETE",status="429"} 1`,
		`http_request_duration_seconds_count{endpoint="/api/users",method="GET"} 2`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("scrape missing %q:\n%s", want, body)
		}
	}
}

func TestRateLimiterConcurrentBurst(t *testing.T) {
	var accepted, rejected atomic.Int32
	h := RateLimiter(0.001, 10)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		accepted.Add(1)
		w.WriteHeader(204)
	}))
	var wg sync.WaitGroup
	for range 100 {
		wg.Go(func() {
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest("GET", "/api/users", nil))
			if w.Code == 429 {
				rejected.Add(1)
			} else if w.Code != 204 {
				t.Errorf("unexpected status: %d", w.Code)
			}
		})
	}
	wg.Wait()
	if accepted.Load() != 10 || rejected.Load() != 90 {
		t.Fatalf("accepted = %d, rejected = %d; want 10, 90", accepted.Load(), rejected.Load())
	}
}
