package web

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mhpenta/starterB/internal/config"
)

type readinessChecker func(context.Context) error

func (f readinessChecker) PingContext(ctx context.Context) error {
	return f(ctx)
}

func TestHealth(t *testing.T) {
	h := New(config.App{}, nil, nil)
	recorder := httptest.NewRecorder()

	h.Health().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/healthz", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}
}

func TestReadiness(t *testing.T) {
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
			h := New(config.App{}, nil, tt.check)
			recorder := httptest.NewRecorder()

			h.Readiness().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/readyz", nil))

			if recorder.Code != tt.wantCode {
				t.Fatalf("status = %d, want %d", recorder.Code, tt.wantCode)
			}
		})
	}
}
