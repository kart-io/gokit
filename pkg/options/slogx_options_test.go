package options

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	kartslogx "github.com/kart-io/slogx"
	"github.com/spf13/pflag"
)

func TestSlogxOptions_ValidateAndFlags(t *testing.T) {
	opts := NewSlogxOptions()
	if errs := opts.Validate(); len(errs) != 0 {
		t.Fatalf("default SlogxOptions should be valid, got: %v", errs)
	}

	fs := pflag.NewFlagSet("test", pflag.ContinueOnError)
	opts.AddFlags(fs, "log")
	if err := fs.Parse([]string{
		"--log.level=debug",
		"--log.format=text",
		"--log.add-source=true",
		"--log.service=rag-agent",
		"--log.otel-enabled=true",
		"--log.otel-endpoint=127.0.0.1:4318",
	}); err != nil {
		t.Fatalf("Parse flags failed: %v", err)
	}

	if errs := opts.Validate(); len(errs) != 0 {
		t.Fatalf("parsed SlogxOptions should be valid, got: %v", errs)
	}

	cfg := opts.ToConfig()
	if cfg.Level != "debug" || cfg.Format != "text" || !cfg.AddSource || cfg.Service != "rag-agent" || !cfg.OTelEnabled {
		t.Fatalf("unexpected ToConfig(): %+v", cfg)
	}

	bad := NewSlogxOptions()
	bad.Level = "trace"
	bad.Format = "xml"
	bad.OTelEnabled = true
	bad.OTelEndpoint = ""
	if errs := bad.Validate(); len(errs) != 3 {
		t.Fatalf("expected 3 validation errors, got %d: %v", len(errs), errs)
	}
}

func TestSlogxOptions_ApplyAndShutdown(t *testing.T) {
	logFile := filepath.Join(t.TempDir(), "app.log")
	opts := NewSlogxOptions()
	opts.Output = logFile
	opts.Service = "rag-agent"
	opts.Format = "json"

	prev := kartslogx.Default()
	defer kartslogx.SetDefault(prev)

	if err := opts.Apply(); err != nil {
		t.Fatalf("Apply() error = %v", err)
	}

	kartslogx.Info("hello slogx", "password", "secret123")

	if err := opts.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown() error = %v", err)
	}

	data, err := os.ReadFile(logFile)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	content := string(data)
	if !strings.Contains(content, "hello slogx") || !strings.Contains(content, "[REDACTED]") {
		t.Fatalf("unexpected log file content: %s", content)
	}
}
