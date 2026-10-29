package httphandlers

import (
	"context"
	"errors"
	"github.com/mhpenta/starterB/internal/config"
	"net/http"
	"net/http/httptest"
	"testing"
)

type readinessChecker func(context.Context) error

func (f readinessChecker) PingContext(ctx context.Context) error {
	return f(ctx)
}

func TestHealthHandler(t *testing.T) {
	handlers := New(config.App{}, nil, nil)
	recorder := httptest.NewRecorder()

	handlers.HealthHandler().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/healthz", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}
}

func TestReadinessHandler(t *testing.T) {
	tests := []struct {
		name     string
		check    readinessChecker
		wantCode int
	}{
		{
			name:     "ready",
			check:    func(context.Context) error { return nil },
			wantCode: http.StatusOK,
		},
		{
			name:     "database unavailable",
			check:    func(context.Context) error { return errors.New("unavailable") },
			wantCode: http.StatusServiceUnavailable,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handlers := New(config.App{}, nil, tt.check)
			recorder := httptest.NewRecorder()

			handlers.ReadinessHandler().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/readyz", nil))

			if recorder.Code != tt.wantCode {
				t.Fatalf("status = %d, want %d", recorder.Code, tt.wantCode)
			}
		})
	}
}
