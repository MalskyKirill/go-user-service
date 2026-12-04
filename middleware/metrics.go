package middleware

import (
	"net/http"
	"strconv"
	"time"

	"go-microservice/metrics"

	"github.com/gorilla/mux"
)

type statusWriter struct {
	http.ResponseWriter
	status int
	wrote  bool
}

func (w *statusWriter) WriteHeader(status int) {
	if w.wrote {
		return
	}

	w.status = status
	w.wrote = true

	w.ResponseWriter.WriteHeader(status)
}

func (w *statusWriter) Write(p []byte) (int, error) {
	if !w.wrote {
		w.WriteHeader(http.StatusOK)
	}

	return w.ResponseWriter.Write(p)
}

func (w *statusWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func Metrics(
	m *metrics.HTTPMetrics,
) func(http.Handler) http.Handler {

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {

				start := time.Now()

				sw := &statusWriter{
					ResponseWriter: w,
					status:         200,
				}

				endpoint := "unmatched"

				if route := mux.CurrentRoute(r); route != nil {
					template, err := route.GetPathTemplate()

					if err == nil {
						endpoint = template
					}
				}

				next.ServeHTTP(sw, r)

				m.Requests.WithLabelValues(
					r.Method,
					endpoint,
					strconv.Itoa(sw.status),
				).Inc()

				m.Duration.WithLabelValues(
					r.Method,
					endpoint,
				).Observe(
					time.Since(start).Seconds(),
				)
			},
		)
	}
}
