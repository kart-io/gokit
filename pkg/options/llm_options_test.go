package options

import (
	"testing"
	"time"

	"github.com/spf13/pflag"
)

func TestLLMOptions_DefaultsAndFlags(t *testing.T) {
	opts := NewLLMOptions()
	if errs := opts.Validate(); len(errs) != 0 {
		t.Fatalf("default LLMOptions should be valid, got: %v", errs)
	}

	fs := pflag.NewFlagSet("test", pflag.ContinueOnError)
	opts.AddFlags(fs, "llm")
	if err := fs.Parse([]string{
		"--llm.provider=deepseek",
		"--llm.api-key=sk-test",
		"--llm.base-url=https://api.deepseek.com/v1",
		"--llm.model=deepseek-chat",
		"--llm.embedding-model=text-embedding-3-small",
		"--llm.embedding-dimensions=1536",
		"--llm.max-tokens=4096",
		"--llm.temperature=0.2",
		"--llm.top-p=0.9",
		"--llm.response-format=json_object",
		"--llm.timeout=30s",
		"--llm.stream-idle-timeout=15s",
		"--llm.stream-timeout=2m",
		"--llm.disable-stream-usage=true",
		"--llm.custom-headers=X-Env=prod",
	}); err != nil {
		t.Fatalf("Parse flags failed: %v", err)
	}

	if errs := opts.Validate(); len(errs) != 0 {
		t.Fatalf("parsed LLMOptions should be valid, got: %v", errs)
	}
	if opts.Provider != "deepseek" || opts.Model != "deepseek-chat" || opts.EmbeddingDimensions != 1536 ||
		opts.Timeout != 30*time.Second || !opts.DisableStreamUsage || opts.CustomHeaders["X-Env"] != "prod" {
		t.Fatalf("unexpected parsed LLMOptions: %+v", opts)
	}
}

func TestLLMOptions_ValidateErrors(t *testing.T) {
	opts := NewLLMOptions()
	opts.MaxTokens = -1
	opts.Temperature = 2.5
	opts.TopP = 1.5
	opts.EmbeddingDimensions = -10
	opts.Timeout = -time.Second
	opts.ResponseFormat = "yaml"

	errs := opts.Validate()
	if len(errs) != 6 {
		t.Fatalf("expected 6 validation errors, got %d: %v", len(errs), errs)
	}
}
