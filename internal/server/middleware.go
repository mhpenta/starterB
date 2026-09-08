package server

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/mhpenta/starterB/internal/logging"

	"github.com/go-chi/chi/v5/middleware"
)

// requestLogger logs each request through the application's structured
// logger. When traceProjectID is set the record also carries the Cloud
// Logging trace fields so it links to Cloud Trace.
func requestLogger(logger *slog.Logger, traceProjectID string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)

			next.ServeHTTP(ww, r)

			attributes := []any{
				"method", r.Method,
				"path", r.URL.Path,
				"status", ww.Status(),
				"bytes", ww.BytesWritten(),
				"duration", time.Since(start),
				"remote", r.RemoteAddr,
				"request_id", middleware.GetReqID(r.Context()),
			}
			attributes = append(attributes, logging.TraceAttrs(r.Context(), traceProjectID)...)
			logger.Info("request", attributes...)
		})
	}
}
