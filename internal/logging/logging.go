// Package logging builds the application's slog.Logger and decides between
// human-readable text output for terminals and structured JSON for log
// collectors such as Cloud Logging.
//
// The default format is "auto": text when the process was started with
// `go run` or when stderr is a terminal, JSON otherwise. JSON records use the
// field names Cloud Logging understands (severity, message, time) so a
// container deployed to Cloud Run gets correctly levelled, searchable logs
// without any agent configuration.
package logging

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/lmittmann/tint"
	"go.opentelemetry.io/otel/trace"
)

// Format selects the log encoding.
type Format string

const (
	// FormatAuto picks text for interactive or `go run` sessions and JSON
	// everywhere else.
	FormatAuto = "auto"
	// FormatText writes key=value lines meant for humans.
	FormatText = "text"
	// FormatJSON writes one JSON object per line with Cloud Logging field names.
	FormatJSON = "json"
)

// Options configures New.
type Options struct {
	// Format is auto, text, or json. Empty means auto.
	Format string
	// Level is debug, info, warn, or error. Empty means info.
	Level string
	// Verbose overrides Level to enable debug output.
	Verbose bool
	// Writer receives log output. Nil means os.Stderr.
	Writer io.Writer
	// ColoredLogging uses tint's colored console format for text output.
	ColoredLogging bool
	// LogToFile appends JSON records to LogFileName in addition to the console.
	LogToFile bool
	// LogFileName defaults to app.log when file logging is enabled.
	LogFileName string
	// AddSource records the file and line of each log call.
	AddSource bool
}

// NewGlobalLogger creates the application's logger and installs it as slog's default.
func NewGlobalLogger(opts Options) *slog.Logger {
	logger := New(opts)
	slog.SetDefault(logger)
	return logger
}

// New returns a logger built from opts. Log files are unbuffered and kept open
// for the process lifetime, like stderr; the OS closes them when the process exits.
func New(opts Options) *slog.Logger {
	format, _ := ParseFormat(opts.Format)
	level, _ := ParseLevel(opts.Level)
	if opts.Verbose {
		level = slog.LevelDebug
	}
	writer := opts.Writer
	if writer == nil {
		writer = os.Stderr
	}

	handlerOptions := &slog.HandlerOptions{
		Level:     level,
		AddSource: opts.AddSource,
	}

	var consoleHandler slog.Handler
	switch ResolveFormat(format, writer) {
	case FormatJSON:
		handlerOptions.ReplaceAttr = replaceCloudLoggingAttrs
		consoleHandler = slog.NewJSONHandler(writer, handlerOptions)
	default:
		if opts.ColoredLogging {
			consoleHandler = tint.NewHandler(writer, &tint.Options{
				Level:      level,
				AddSource:  opts.AddSource,
				TimeFormat: time.Kitchen,
			})
		} else {
			consoleHandler = slog.NewTextHandler(writer, handlerOptions)
		}
	}
	if !opts.LogToFile {
		return slog.New(consoleHandler)
	}
	if opts.LogFileName == "" {
		opts.LogFileName = "app.log"
	}
	file, err := os.OpenFile(opts.LogFileName, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		logger := slog.New(consoleHandler)
		logger.Error("Error opening log file", "error", err)
		return logger
	}
	fileHandler := slog.NewJSONHandler(file, &slog.HandlerOptions{
		Level:       level,
		AddSource:   opts.AddSource,
		ReplaceAttr: replaceCloudLoggingAttrs,
	})
	return slog.New(slog.NewMultiHandler(consoleHandler, fileHandler))
}

// ParseFormat converts a configuration string into a Format.
func ParseFormat(value string) (Format, error) {
	switch Format(strings.ToLower(strings.TrimSpace(value))) {
	case "", FormatAuto:
		return FormatAuto, nil
	case FormatText:
		return FormatText, nil
	case FormatJSON:
		return FormatJSON, nil
	default:
		return "", fmt.Errorf("unsupported log format %q (use auto, text, or json)", value)
	}
}

// ParseLevel converts a configuration string such as "debug" or "warn" into
// a slog.Level. An empty string means info.
func ParseLevel(value string) (slog.Level, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return slog.LevelInfo, nil
	}
	var level slog.Level
	if err := level.UnmarshalText([]byte(value)); err != nil {
		return 0, fmt.Errorf("unsupported log level %q (use debug, info, warn, or error)", value)
	}
	return level, nil
}

// ResolveFormat turns FormatAuto into a concrete format based on how the
// process is running. Explicit formats are returned unchanged.
func ResolveFormat(format Format, writer io.Writer) Format {
	if format != "" && format != FormatAuto {
		return format
	}
	if RunningViaGoRun() {
		return FormatText
	}
	if file, ok := writer.(*os.File); ok && IsTerminal(file) {
		return FormatText
	}
	return FormatJSON
}

// RunningViaGoRun reports whether the current executable was built into the
// Go build cache by `go run` or `go test` rather than installed as a binary.
func RunningViaGoRun() bool {
	executable, err := os.Executable()
	if err != nil {
		return false
	}
	return isGoBuildPath(executable)
}

// goBuildDir matches the temporary directories the Go tool creates for
// `go run` and `go test` binaries, such as go-build2934271862.
var goBuildDir = regexp.MustCompile(`^go-build\d+$`)

// isGoBuildPath reports whether an executable path lives inside a temporary
// go-build directory. Both slash styles are checked so the answer does not
// depend on the host operating system.
func isGoBuildPath(executable string) bool {
	for _, segment := range strings.FieldsFunc(executable, func(r rune) bool { return r == '/' || r == '\\' }) {
		if goBuildDir.MatchString(segment) {
			return true
		}
	}
	return false
}

// IsTerminal reports whether the file is attached to a character device
// such as an interactive terminal.
func IsTerminal(file *os.File) bool {
	if file == nil {
		return false
	}
	info, err := file.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}

// TraceAttrs returns log attributes that correlate a record with the active
// OpenTelemetry span. When projectID is set, the Cloud Logging trace fields
// are included so log lines link to Cloud Trace in the Google Cloud console.
// It returns nil when the context carries no valid span.
func TraceAttrs(ctx context.Context, projectID string) []any {
	spanContext := trace.SpanContextFromContext(ctx)
	if !spanContext.IsValid() {
		return nil
	}

	traceID := spanContext.TraceID().String()
	spanID := spanContext.SpanID().String()
	attrs := []any{
		"trace_id", traceID,
		"span_id", spanID,
	}
	if projectID != "" {
		attrs = append(attrs,
			"logging.googleapis.com/trace", "projects/"+projectID+"/traces/"+traceID,
			"logging.googleapis.com/spanId", spanID,
			"logging.googleapis.com/trace_sampled", spanContext.IsSampled(),
		)
	}
	return attrs
}

// replaceCloudLoggingAttrs renames slog's built-in keys to the names Cloud
// Logging parses from JSON payloads and maps levels to its severity names.
func replaceCloudLoggingAttrs(groups []string, attr slog.Attr) slog.Attr {
	if len(groups) > 0 {
		return attr
	}
	switch attr.Key {
	case slog.LevelKey:
		attr.Key = "severity"
		if level, ok := attr.Value.Any().(slog.Level); ok {
			attr.Value = slog.StringValue(cloudLoggingSeverity(level))
		}
	case slog.MessageKey:
		attr.Key = "message"
	case slog.SourceKey:
		attr.Key = "logging.googleapis.com/sourceLocation"
	}
	return attr
}

func cloudLoggingSeverity(level slog.Level) string {
	switch {
	case level < slog.LevelInfo:
		return "DEBUG"
	case level < slog.LevelWarn:
		return "INFO"
	case level < slog.LevelError:
		return "WARNING"
	case level < slog.LevelError+4:
		return "ERROR"
	default:
		return "CRITICAL"
	}
}
