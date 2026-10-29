package observability

import (
	"context"
	"os"
	"strings"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

// InitTracing configures W3C trace propagation for every request and enables
// OTLP/HTTP export when an OTLP endpoint or OTEL_TRACES_EXPORTER=otlp is set.
func InitTracing(
	ctx context.Context,
	serviceName string,
	environment string,
) (shutdown func(context.Context) error, enabled bool, err error) {
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))

	if !tracingEnabled() {
		return func(context.Context) error { return nil }, false, nil
	}

	res, err := resource.New(ctx,
		resource.WithTelemetrySDK(),
		resource.WithAttributes(
			attribute.String("service.name", serviceName),
			attribute.String("deployment.environment.name", environment),
		),
		resource.WithFromEnv(),
	)
	if err != nil {
		return nil, false, err
	}

	exporter, err := otlptracehttp.New(ctx)
	if err != nil {
		return nil, false, err
	}
	opts := []sdktrace.TracerProviderOption{
		sdktrace.WithBatcher(exporter),
		sdktrace.WithResource(res),
	}
	// Keep the starter's 10% default, but let the SDK honor explicit OTEL settings.
	if _, set := os.LookupEnv("OTEL_TRACES_SAMPLER"); !set {
		opts = append(opts, sdktrace.WithSampler(sdktrace.ParentBased(sdktrace.TraceIDRatioBased(0.1))))
	}
	provider := sdktrace.NewTracerProvider(opts...)
	otel.SetTracerProvider(provider)

	return provider.Shutdown, true, nil
}

func tracingEnabled() bool {
	exporter := strings.TrimSpace(os.Getenv("OTEL_TRACES_EXPORTER"))
	if strings.EqualFold(exporter, "none") {
		return false
	}
	return strings.EqualFold(exporter, "otlp") ||
		os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT") != "" ||
		os.Getenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT") != ""
}
