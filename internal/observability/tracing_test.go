package observability

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

func initTestTracing(t *testing.T, name string) {
	t.Helper()
	collector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "application/x-protobuf")
	}))
	t.Cleanup(collector.Close)
	t.Setenv("OTEL_TRACES_EXPORTER", "otlp")
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", collector.URL+"/v1/traces")
	previousProvider, previousPropagator := otel.GetTracerProvider(), otel.GetTextMapPropagator()
	t.Cleanup(func() {
		otel.SetTracerProvider(previousProvider)
		otel.SetTextMapPropagator(previousPropagator)
	})
	shutdown, enabled, err := InitTracing(context.Background(), name, "dev")
	if err != nil || !enabled {
		t.Fatalf("InitTracing: enabled=%v, error=%v", enabled, err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if err := shutdown(ctx); err != nil {
			t.Errorf("shutdown tracing: %v", err)
		}
	})
}

func TestTracingResourceOverrides(t *testing.T) {
	for _, tc := range []struct{ name, serviceEnv, attributes, wantService, wantEnvironment string }{
		{"app defaults", "", "", "custom-app", "dev"},
		{"resource attributes", "", "service.name=resource-service,deployment.environment.name=staging", "resource-service", "staging"},
		{"service variable wins", "env-service", "service.name=resource-service", "env-service", "dev"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("OTEL_SERVICE_NAME", tc.serviceEnv)
			t.Setenv("OTEL_RESOURCE_ATTRIBUTES", tc.attributes)
			t.Setenv("OTEL_TRACES_SAMPLER", "always_on")
			initTestTracing(t, "custom-app")
			_, span := otel.Tracer("test").Start(context.Background(), "resource")
			defer span.End()
			res := span.(sdktrace.ReadOnlySpan).Resource()
			for key, want := range map[attribute.Key]string{"service.name": tc.wantService, "deployment.environment.name": tc.wantEnvironment} {
				got, _ := res.Set().Value(key)
				if got.AsString() != want {
					t.Errorf("%s = %q, want %q", key, got.AsString(), want)
				}
			}
		})
	}
}

func TestTracingHonorsSamplerEnvironment(t *testing.T) {
	for _, tc := range []struct {
		sampler, arg string
		sampled      bool
	}{
		{"always_on", "", true}, {"always_off", "", false},
		{"parentbased_traceidratio", "0", false}, {"parentbased_traceidratio", "1", true},
	} {
		t.Run(tc.sampler+tc.arg, func(t *testing.T) {
			t.Setenv("OTEL_SERVICE_NAME", "")
			t.Setenv("OTEL_RESOURCE_ATTRIBUTES", "")
			t.Setenv("OTEL_TRACES_SAMPLER", tc.sampler)
			t.Setenv("OTEL_TRACES_SAMPLER_ARG", tc.arg)
			initTestTracing(t, "test-app")
			for i := 0; i < 32; i++ {
				_, span := otel.Tracer("test").Start(context.Background(), "sampling")
				got := span.SpanContext().IsSampled()
				span.End()
				if got != tc.sampled {
					t.Fatalf("sampled=%v, want %v", got, tc.sampled)
				}
			}
		})
	}
}
