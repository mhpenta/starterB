package observability

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

func TestHTTPMetricsRecordsRequests(t *testing.T) {
	metrics, metricsHandler := NewHTTPMetrics()
	handler := metrics.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
	}))

	handler.ServeHTTP(
		httptest.NewRecorder(),
		httptest.NewRequest(http.MethodPost, "/", nil),
	)

	recorder := httptest.NewRecorder()
	metricsHandler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("metrics status = %d, want %d", recorder.Code, http.StatusOK)
	}
	if !strings.Contains(recorder.Body.String(), `http_requests_total{code="201",method="POST"} 1`) {
		t.Fatal("metrics response does not contain the recorded request")
	}
}

func TestHTTPMetricsBoundsMethodLabels(t *testing.T) {
	metrics, metricsHandler := NewHTTPMetrics()
	var receivedMethod string
	handler := metrics.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedMethod = r.Method
		w.WriteHeader(http.StatusMethodNotAllowed)
	}))
	methods := []string{
		http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut,
		http.MethodPatch, http.MethodDelete, http.MethodConnect, http.MethodOptions,
		http.MethodTrace,
	}
	const customMethods = 100
	for i := 0; i < customMethods; i++ {
		methods = append(methods, "CUSTOM"+strconv.Itoa(i))
	}
	for _, method := range methods {
		handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(method, "/", nil))
		if receivedMethod != method {
			t.Fatalf("handler received method %q, want %q", receivedMethod, method)
		}
	}

	recorder := httptest.NewRecorder()
	metricsHandler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	output := recorder.Body.String()
	if strings.Contains(output, "CUSTOM") {
		t.Fatal("custom method leaked into metric labels")
	}
	for _, prefix := range []string{"http_requests_total", "http_request_duration_seconds_count"} {
		if got := strings.Count(output, prefix+"{"); got != 10 {
			t.Fatalf("%s has %d method series, want 10", prefix, got)
		}
		if !strings.Contains(output, prefix+`{code="405",method="OTHER"} 100`) {
			t.Fatalf("%s did not aggregate custom methods", prefix)
		}
		for _, method := range methods[:9] {
			if !strings.Contains(output, prefix+`{code="405",method="`+method+`"} 1`) {
				t.Fatalf("%s missing standard method %s", prefix, method)
			}
		}
	}
}
