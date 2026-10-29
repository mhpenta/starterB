package logging

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.opentelemetry.io/otel/trace"
)

func TestJSONFormatUsesCloudLoggingFieldNames(t *testing.T) {
	var buffer bytes.Buffer
	logger := New(Options{Format: FormatJSON, Writer: &buffer, Level: "debug"})

	logger.Warn("disk almost full", "percent", 91)

	var record map[string]any
	if err := json.Unmarshal(buffer.Bytes(), &record); err != nil {
		t.Fatalf("decode log line %q: %v", buffer.String(), err)
	}
	if record["severity"] != "WARNING" {
		t.Fatalf("severity = %v, want WARNING", record["severity"])
	}
	if record["message"] != "disk almost full" {
		t.Fatalf("message = %v, want disk almost full", record["message"])
	}
	if _, ok := record["time"]; !ok {
		t.Fatal("time field missing")
	}
	if _, ok := record["level"]; ok {
		t.Fatal("level should be renamed to severity")
	}
	if record["percent"] != float64(91) {
		t.Fatalf("percent = %v, want 91", record["percent"])
	}
}

func TestTextFormatIsHumanReadable(t *testing.T) {
	var buffer bytes.Buffer
	logger := New(Options{Format: FormatText, Writer: &buffer})

	logger.Info("started", "port", "8080")

	line := buffer.String()
	if !strings.Contains(line, "level=INFO") || !strings.Contains(line, `msg=started`) {
		t.Fatalf("unexpected text line %q", line)
	}
}

func TestConsoleAndFileLogging(t *testing.T) {
	for _, format := range []string{FormatText, FormatJSON} {
		t.Run(string(format), func(t *testing.T) {
			var console bytes.Buffer
			path := filepath.Join(t.TempDir(), "test.log")
			logger := New(Options{
				Format: format, Level: "debug", ColoredLogging: true,
				Writer: &console, LogToFile: true, LogFileName: path,
			}).With("service", "starter").WithGroup("request").With("method", "GET")
			logger.Debug("request handled", "status", 200)
			file := bytes.NewBuffer(readLogFile(t, path))

			if !strings.Contains(console.String(), "request handled") {
				t.Fatalf("console missing record: %q", console.String())
			}
			if gotColor := strings.Contains(console.String(), "\x1b["); gotColor != (format == FormatText) {
				t.Fatalf("console color = %v for format %s", gotColor, format)
			}
			for name, output := range map[string]*bytes.Buffer{"console": &console, "file": file} {
				if name == "console" && format == FormatText {
					continue
				}
				var record map[string]any
				if err := json.Unmarshal(output.Bytes(), &record); err != nil {
					t.Fatalf("decode %s: %v; output: %q", name, err, output.String())
				}
				if record["severity"] != "DEBUG" || record["message"] != "request handled" || record["service"] != "starter" {
					t.Fatalf("unexpected %s record: %v", name, record)
				}
				request, ok := record["request"].(map[string]any)
				if !ok || request["method"] != "GET" || request["status"] != float64(200) {
					t.Fatalf("%s lost grouped attributes: %v", name, record)
				}
			}
		})
	}
}

func TestConsoleAndFileShareMinimumLevel(t *testing.T) {
	var console bytes.Buffer
	path := filepath.Join(t.TempDir(), "test.log")
	logger := New(Options{
		Format: FormatText, Level: "warn", Writer: &console, LogToFile: true, LogFileName: path,
	})
	logger.Info("filtered")
	if console.Len() != 0 || len(readLogFile(t, path)) != 0 {
		t.Fatal("below-threshold record reached a log output")
	}
	logger.Warn("visible")
	if !strings.Contains(console.String(), "visible") || !strings.Contains(string(readLogFile(t, path)), "visible") {
		t.Fatal("warning did not reach both outputs")
	}
}

func TestGlobalLoggerAppendsAndHonorsVerbose(t *testing.T) {
	previous := slog.Default()
	t.Cleanup(func() { slog.SetDefault(previous) })
	var console bytes.Buffer
	path := filepath.Join(t.TempDir(), "app.log")
	for range 2 {
		NewGlobalLogger(Options{Level: "error", Verbose: true, Writer: &console, LogToFile: true, LogFileName: path})
		slog.Debug("appended")
	}
	lines := strings.Split(strings.TrimSpace(string(readLogFile(t, path))), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected two appended records, got %v", lines)
	}
	for _, line := range lines {
		var record map[string]any
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			t.Fatal(err)
		}
		if record["severity"] != "DEBUG" || record["message"] != "appended" {
			t.Fatalf("unexpected record: %v", record)
		}
	}
}

func TestFileFailureKeepsConsoleLogging(t *testing.T) {
	var console bytes.Buffer
	logger := New(Options{Writer: &console, LogToFile: true, LogFileName: t.TempDir()})
	logger.Info("still logging")
	for _, message := range []string{"Error opening log file", "still logging"} {
		if !strings.Contains(console.String(), message) {
			t.Fatalf("console missing %q: %s", message, console.String())
		}
	}
}

func readLogFile(t *testing.T, path string) []byte {
	t.Helper()
	contents, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return contents
}

func TestResolveFormatDefaultsToJSONForNonTerminalWriters(t *testing.T) {
	// Tests always run from a go-build directory, so auto detection would
	// pick text here. Make sure explicit formats win and that a plain buffer
	// without go-build detection resolves to JSON.
	if got := ResolveFormat(FormatJSON, &bytes.Buffer{}); got != FormatJSON {
		t.Fatalf("explicit json resolved to %q", got)
	}
	if got := ResolveFormat(FormatText, &bytes.Buffer{}); got != FormatText {
		t.Fatalf("explicit text resolved to %q", got)
	}
	if !RunningViaGoRun() {
		if got := ResolveFormat(FormatAuto, &bytes.Buffer{}); got != FormatJSON {
			t.Fatalf("auto with buffer resolved to %q, want json", got)
		}
	}
}

func TestIsGoBuildPath(t *testing.T) {
	cases := map[string]bool{
		"/var/folders/xy/T/go-build2934/b001/exe/cmd":                  true,
		`C:\Users\me\AppData\Local\Temp\go-build123\b001\exe\main.exe`: true,
		"/usr/local/bin/starter-b":                                     false,
		"/app/starter-b":                                               false,
		"/home/me/go-builds/starter-b":                                 false,
	}
	for path, want := range cases {
		if got := isGoBuildPath(path); got != want {
			t.Errorf("isGoBuildPath(%q) = %v, want %v", path, got, want)
		}
	}
}

func TestParseFormatAndLevel(t *testing.T) {
	for input, want := range map[string]Format{"": FormatAuto, "AUTO": FormatAuto, "text": FormatText, " json ": FormatJSON} {
		got, err := ParseFormat(input)
		if err != nil || got != want {
			t.Fatalf("ParseFormat(%q) = %q, %v; want %q", input, got, err, want)
		}
	}
	if _, err := ParseFormat("xml"); err == nil {
		t.Fatal("expected error for unsupported format")
	}

	for input, want := range map[string]slog.Level{"": slog.LevelInfo, "debug": slog.LevelDebug, "WARN": slog.LevelWarn, "error": slog.LevelError} {
		got, err := ParseLevel(input)
		if err != nil || got != want {
			t.Fatalf("ParseLevel(%q) = %v, %v; want %v", input, got, err, want)
		}
	}
	if _, err := ParseLevel("loud"); err == nil {
		t.Fatal("expected error for unsupported level")
	}
}

func TestTraceAttrs(t *testing.T) {
	if attrs := TraceAttrs(context.Background(), "my-project"); attrs != nil {
		t.Fatalf("expected nil attrs without a span, got %v", attrs)
	}

	traceID, _ := trace.TraceIDFromHex("4bf92f3577b34da6a3ce929d0e0e4736")
	spanID, _ := trace.SpanIDFromHex("00f067aa0ba902b7")
	ctx := trace.ContextWithSpanContext(context.Background(), trace.NewSpanContext(trace.SpanContextConfig{
		TraceID:    traceID,
		SpanID:     spanID,
		TraceFlags: trace.FlagsSampled,
	}))

	attrs := TraceAttrs(ctx, "")
	if len(attrs) != 4 {
		t.Fatalf("attrs without project = %v, want trace_id and span_id only", attrs)
	}

	attrs = TraceAttrs(ctx, "my-project")
	joined := attrsToMap(t, attrs)
	if joined["logging.googleapis.com/trace"] != "projects/my-project/traces/4bf92f3577b34da6a3ce929d0e0e4736" {
		t.Fatalf("trace field = %v", joined["logging.googleapis.com/trace"])
	}
	if joined["logging.googleapis.com/spanId"] != "00f067aa0ba902b7" {
		t.Fatalf("spanId field = %v", joined["logging.googleapis.com/spanId"])
	}
	if joined["logging.googleapis.com/trace_sampled"] != true {
		t.Fatalf("trace_sampled = %v, want true", joined["logging.googleapis.com/trace_sampled"])
	}
}

func attrsToMap(t *testing.T, attrs []any) map[string]any {
	t.Helper()
	if len(attrs)%2 != 0 {
		t.Fatalf("attrs must be key/value pairs, got %d items", len(attrs))
	}
	result := make(map[string]any, len(attrs)/2)
	for i := 0; i < len(attrs); i += 2 {
		key, ok := attrs[i].(string)
		if !ok {
			t.Fatalf("attr key %v is not a string", attrs[i])
		}
		result[key] = attrs[i+1]
	}
	return result
}
