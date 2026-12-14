package slogx

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	kartslogx "github.com/kart-io/slogx"
)

func TestSlogxAdapter_CallerAndRedact(t *testing.T) {
	var buf bytes.Buffer
	l, err := New(&buf, kartslogx.Config{
		Service:   "rag-agent",
		Level:     "debug",
		Format:    "json",
		AddSource: true,
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	defer func() {
		if err := l.Shutdown(context.Background()); err != nil {
			t.Errorf("Shutdown() error = %v", err)
		}
	}()

	child := l.With("module", "retriever")
	child.InfoContext(context.Background(), "query executed", "password", "super-secret", "top_k", 5)

	var entry map[string]any
	if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
		t.Fatalf("unmarshal log output: %v\nraw: %s", err, buf.String())
	}

	if got := entry["msg"]; got != "query executed" {
		t.Fatalf("msg = %v, want %q", got, "query executed")
	}
	if got := entry["module"]; got != "retriever" {
		t.Fatalf("module = %v, want %q", got, "retriever")
	}
	if got := entry["password"]; got != "[REDACTED]" {
		t.Fatalf("password = %v, want %q", got, "[REDACTED]")
	}
	caller, _ := entry["caller"].(string)
	if !strings.Contains(caller, "slogx_test.go:") {
		t.Fatalf("caller = %q, want to point to slogx_test.go", caller)
	}
	if strings.Contains(caller, "slogx.go:") {
		t.Fatalf("caller = %q, should not point to adapter", caller)
	}
}

func TestSlogxAdapter_ErrorStacktrace(t *testing.T) {
	var buf bytes.Buffer
	l, err := New(&buf, kartslogx.Config{
		Service: "rag-agent",
		Level:   "info",
		Format:  "json",
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	l.Error("vector store failed", "err", "timeout")

	var entry map[string]any
	if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
		t.Fatalf("unmarshal log output: %v\nraw: %s", err, buf.String())
	}

	caller, _ := entry["caller"].(string)
	if !strings.Contains(caller, "slogx_test.go:") {
		t.Fatalf("caller = %q, want slogx_test.go", caller)
	}
	stack, _ := entry["stacktrace"].(string)
	if stack == "" {
		t.Fatalf("expected non-empty stacktrace on error log")
	}
}
