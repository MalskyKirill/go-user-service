package main

import (
	"net/http"

	"go-microservice/config"
	"go-microservice/handlers"
	"go-microservice/metrics"
	"go-microservice/middleware"
	"go-microservice/services"

	"github.com/gorilla/mux"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Keep the production HTTP stack testable without starting S3 or a listener.
func newHTTPHandler(cfg config.Config, service *services.UserService) http.Handler {
	reg := prometheus.NewRegistry()
	observe := middleware.Metrics(metrics.New(reg))
	api := mux.NewRouter()
	api.Use(observe, middleware.RateLimiter(cfg.RateLimit, cfg.RateBurst))
	handlers.NewUserHandler(service).Register(api)

	// Mux does not apply router middleware to unmatched paths or methods.
	api.NotFoundHandler = observe(http.NotFoundHandler())
	api.MethodNotAllowedHandler = observe(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusMethodNotAllowed)
	}))

	root := http.NewServeMux()
	root.Handle("/metrics", promhttp.HandlerFor(reg, promhttp.HandlerOpts{}))
	root.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok\n"))
	})
	root.Handle("/", api)
	return root
}
