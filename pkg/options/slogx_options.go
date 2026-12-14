package options

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	kartslogx "github.com/kart-io/slogx"
	"github.com/spf13/pflag"

	loggerslogx "github.com/kart-io/gokit/pkg/logger/slogx"
)

var _ IOptions = (*SlogxOptions)(nil)

// SlogxOptions contains configuration items related to github.com/kart-io/slogx.
type SlogxOptions struct {
	// Level specifies the minimum log level to output (debug, info, warn, error).
	Level string `json:"level,omitempty" mapstructure:"level"`
	// Format specifies the console log format (json, text).
	Format string `json:"format,omitempty" mapstructure:"format"`
	// AddSource adds short caller source (dir/file.go:line) to log records.
	AddSource bool `json:"add-source,omitempty" mapstructure:"add-source"`
	// Output specifies where to write logs (stdout, stderr, or file path).
	Output string `json:"output,omitempty" mapstructure:"output"`
	// Service identifies the service name attached to logs and OTel resources.
	Service string `json:"service,omitempty" mapstructure:"service"`
	// Version specifies the service version. Empty lets slogx infer it automatically.
	Version string `json:"version,omitempty" mapstructure:"version"`
	// Env specifies the deployment environment. Empty lets slogx infer it automatically.
	Env string `json:"env,omitempty" mapstructure:"env"`
	// OTelEnabled enables OTLP/HTTP log exporting (e.g. VictoriaLogs or OTel Collector).
	OTelEnabled bool `json:"otel-enabled,omitempty" mapstructure:"otel-enabled"`
	// OTelEndpoint specifies the OTLP HTTP endpoint host:port (without scheme).
	OTelEndpoint string `json:"otel-endpoint,omitempty" mapstructure:"otel-endpoint"`
	// OTelInsecure disables TLS verification for the OTLP HTTP exporter.
	OTelInsecure bool `json:"otel-insecure,omitempty" mapstructure:"otel-insecure"`

	mu     sync.Mutex
	logger *kartslogx.Logger
	file   *os.File
}

// NewSlogxOptions creates a SlogxOptions object with default parameters.
func NewSlogxOptions() *SlogxOptions {
	return &SlogxOptions{
		Level:        "info",
		Format:       "json",
		AddSource:    false,
		Output:       "stdout",
		OTelEnabled:  false,
		OTelEndpoint: "localhost:4318",
		OTelInsecure: true,
	}
}

// Validate verifies flags passed to SlogxOptions.
func (o *SlogxOptions) Validate() []error {
	var errs []error

	switch strings.ToLower(strings.TrimSpace(o.Level)) {
	case "", "debug", "info", "warn", "warning", "error":
	default:
		errs = append(errs, fmt.Errorf("invalid log level: %s (must be debug, info, warn, or error)", o.Level))
	}

	switch strings.ToLower(strings.TrimSpace(o.Format)) {
	case "", "json", "text":
	default:
		errs = append(errs, fmt.Errorf("invalid log format: %s (must be json or text)", o.Format))
	}

	if o.Output != "stdout" && o.Output != "stderr" && o.Output != "" {
		if !filepath.IsAbs(o.Output) && !strings.Contains(o.Output, "/") {
			errs = append(errs, fmt.Errorf("invalid output path: %s", o.Output))
		}
	}

	if o.OTelEnabled && strings.TrimSpace(o.OTelEndpoint) == "" {
		errs = append(errs, fmt.Errorf("otel-endpoint must be specified when otel-enabled is true"))
	}

	return errs
}

// AddFlags adds command line flags for the configuration.
func (o *SlogxOptions) AddFlags(fs *pflag.FlagSet, fullPrefix string) {
	fs.StringVar(&o.Level, fullPrefix+".level", o.Level, "Sets the log level. Permitted levels: debug, info, warn, error.")
	fs.StringVar(&o.Format, fullPrefix+".format", o.Format, "Sets the log format. Permitted formats: json, text.")
	fs.BoolVar(&o.AddSource, fullPrefix+".add-source", o.AddSource, "Add source file:line to log records.")
	fs.StringVar(&o.Output, fullPrefix+".output", o.Output, "Log output destination (stdout, stderr, or file path).")
	fs.StringVar(&o.Service, fullPrefix+".service", o.Service, "Service name attached to structured logs.")
	fs.StringVar(&o.Version, fullPrefix+".version", o.Version, "Service version attached to structured logs.")
	fs.StringVar(&o.Env, fullPrefix+".env", o.Env, "Deployment environment (e.g., dev, test, prod).")
	fs.BoolVar(&o.OTelEnabled, fullPrefix+".otel-enabled", o.OTelEnabled, "Enable OpenTelemetry / VictoriaLogs OTLP HTTP log export.")
	fs.StringVar(&o.OTelEndpoint, fullPrefix+".otel-endpoint", o.OTelEndpoint, "OTLP HTTP endpoint (host:port, without scheme).")
	fs.BoolVar(&o.OTelInsecure, fullPrefix+".otel-insecure", o.OTelInsecure, "Disable TLS for OTLP HTTP log export.")
}

// ToConfig converts SlogxOptions to slogx.Config.
func (o *SlogxOptions) ToConfig() kartslogx.Config {
	return kartslogx.Config{
		Level:        o.Level,
		Format:       o.Format,
		AddSource:    o.AddSource,
		Service:      o.Service,
		Version:      o.Version,
		Env:          o.Env,
		OTelEnabled:  o.OTelEnabled,
		OTelEndpoint: o.OTelEndpoint,
		OTelInsecure: o.OTelInsecure,
	}
}

// openWriter returns the configured io.Writer and the opened *os.File (if any).
func (o *SlogxOptions) openWriter() (io.Writer, *os.File, error) {
	switch o.Output {
	case "stdout", "":
		return os.Stdout, nil, nil
	case "stderr":
		return os.Stderr, nil, nil
	default:
		file, err := os.OpenFile(o.Output, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			return nil, nil, fmt.Errorf("failed to open log file %s: %w", o.Output, err)
		}
		return file, file, nil
	}
}

// GetWriter returns the appropriate io.Writer based on output configuration.
func (o *SlogxOptions) GetWriter() (io.Writer, error) {
	w, _, err := o.openWriter()
	return w, err
}

// BuildLogger constructs and returns a configured *slogx.Logger without affecting the global logger.
func (o *SlogxOptions) BuildLogger() (*kartslogx.Logger, error) {
	writer, file, err := o.openWriter()
	if err != nil {
		return nil, err
	}
	l, err := kartslogx.New(writer, o.ToConfig())
	if err != nil {
		if file != nil {
			_ = file.Close()
		}
		return nil, err
	}
	return l, nil
}

// BuildAdapter constructs a *loggerslogx.SlogxAdapter implementing pkg/logger.Logger.
func (o *SlogxOptions) BuildAdapter() (*loggerslogx.SlogxAdapter, error) {
	l, err := o.BuildLogger()
	if err != nil {
		return nil, err
	}
	return loggerslogx.NewSlogxAdapter(l), nil
}

// Apply builds the slogx logger and installs it as the process-wide default for both slogx and slog.
// Call Shutdown(ctx) on exit to flush any OTLP log batches and close opened files.
func (o *SlogxOptions) Apply() error {
	writer, file, err := o.openWriter()
	if err != nil {
		return err
	}

	l, err := kartslogx.New(writer, o.ToConfig())
	if err != nil {
		if file != nil {
			_ = file.Close()
		}
		return err
	}

	kartslogx.SetDefault(l)

	o.mu.Lock()
	o.logger = l
	o.file = file
	o.mu.Unlock()
	return nil
}

// Shutdown gracefully flushes the slogx logger (if initialized via Apply) and closes any opened log file.
// It satisfies pkg/app.Shutdowner.
func (o *SlogxOptions) Shutdown(ctx context.Context) error {
	o.mu.Lock()
	l := o.logger
	f := o.file
	o.logger = nil
	o.file = nil
	o.mu.Unlock()

	var errs []error
	if l != nil {
		if err := l.Shutdown(ctx); err != nil {
			errs = append(errs, err)
		}
	}
	if f != nil {
		if err := f.Close(); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
