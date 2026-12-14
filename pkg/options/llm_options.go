package options

import (
	"fmt"
	"strings"
	"time"

	"github.com/spf13/pflag"
)

var _ IOptions = (*LLMOptions)(nil)

// LLMOptions defines pure, provider-agnostic LLM and embedding configuration.
// It has zero dependency on any AI/Agent SDK and maps cleanly onto frameworks
// such as github.com/kart-io/goagent/llm.
type LLMOptions struct {
	// Basic settings.
	Provider            string `json:"provider,omitempty" mapstructure:"provider"`
	APIKey              string `json:"api-key,omitempty" mapstructure:"api-key"`
	BaseURL             string `json:"base-url,omitempty" mapstructure:"base-url"`
	Model               string `json:"model,omitempty" mapstructure:"model"`
	EmbeddingModel      string `json:"embedding-model,omitempty" mapstructure:"embedding-model"`
	EmbeddingDimensions int    `json:"embedding-dimensions,omitempty" mapstructure:"embedding-dimensions"`
	EmbeddingRetries    int    `json:"embedding-retries,omitempty" mapstructure:"embedding-retries"`

	// Generation parameters.
	MaxTokens      int     `json:"max-tokens,omitempty" mapstructure:"max-tokens"`
	Temperature    float64 `json:"temperature,omitempty" mapstructure:"temperature"`
	TopP           float64 `json:"top-p,omitempty" mapstructure:"top-p"`
	ResponseFormat string  `json:"response-format,omitempty" mapstructure:"response-format"`
	SystemPrompt   string  `json:"system-prompt,omitempty" mapstructure:"system-prompt"`

	// Network settings.
	Timeout            time.Duration     `json:"timeout,omitempty" mapstructure:"timeout"`
	StreamIdleTimeout  time.Duration     `json:"stream-idle-timeout,omitempty" mapstructure:"stream-idle-timeout"`
	StreamTimeout      time.Duration     `json:"stream-timeout,omitempty" mapstructure:"stream-timeout"`
	DisableStreamUsage bool              `json:"disable-stream-usage,omitempty" mapstructure:"disable-stream-usage"`
	CustomHeaders      map[string]string `json:"custom-headers,omitempty" mapstructure:"custom-headers"`
}

// NewLLMOptions creates an LLMOptions object with default parameters.
func NewLLMOptions() *LLMOptions {
	return &LLMOptions{
		Provider:      "openai",
		Temperature:   0.7,
		TopP:          1.0,
		Timeout:       60 * time.Second,
		CustomHeaders: map[string]string{},
	}
}

// Validate verifies flags passed to LLMOptions.
func (o *LLMOptions) Validate() []error {
	if o == nil {
		return nil
	}

	var errs []error

	if o.MaxTokens < 0 {
		errs = append(errs, fmt.Errorf("max-tokens must be >= 0, got %d", o.MaxTokens))
	}
	if o.Temperature < 0 || o.Temperature > 2.0 {
		errs = append(errs, fmt.Errorf("temperature must be between 0.0 and 2.0, got %v", o.Temperature))
	}
	if o.TopP < 0 || o.TopP > 1.0 {
		errs = append(errs, fmt.Errorf("top-p must be between 0.0 and 1.0, got %v", o.TopP))
	}
	if o.EmbeddingDimensions < 0 {
		errs = append(errs, fmt.Errorf("embedding-dimensions must be >= 0, got %d", o.EmbeddingDimensions))
	}
	if o.EmbeddingRetries < 0 {
		errs = append(errs, fmt.Errorf("embedding-retries must be >= 0, got %d", o.EmbeddingRetries))
	}
	if o.Timeout < 0 {
		errs = append(errs, fmt.Errorf("timeout must be >= 0, got %v", o.Timeout))
	}
	if o.StreamIdleTimeout < 0 {
		errs = append(errs, fmt.Errorf("stream-idle-timeout must be >= 0, got %v", o.StreamIdleTimeout))
	}
	if o.StreamTimeout < 0 {
		errs = append(errs, fmt.Errorf("stream-timeout must be >= 0, got %v", o.StreamTimeout))
	}

	switch strings.TrimSpace(o.ResponseFormat) {
	case "", "text", "json_object":
	default:
		errs = append(errs, fmt.Errorf("invalid response-format %q (must be empty, text, or json_object)", o.ResponseFormat))
	}

	return errs
}

// AddFlags adds command line flags for LLMOptions to the specified FlagSet.
func (o *LLMOptions) AddFlags(fs *pflag.FlagSet, fullPrefix string) {
	fs.StringVar(&o.Provider, fullPrefix+".provider", o.Provider, "LLM provider name (e.g., openai, anthropic, gemini, deepseek, custom).")
	fs.StringVar(&o.APIKey, fullPrefix+".api-key", o.APIKey, "API key for authenticating with the LLM provider.")
	fs.StringVar(&o.BaseURL, fullPrefix+".base-url", o.BaseURL, "Custom base URL for the LLM API endpoint.")
	fs.StringVar(&o.Model, fullPrefix+".model", o.Model, "Default chat/completion model name.")
	fs.StringVar(&o.EmbeddingModel, fullPrefix+".embedding-model", o.EmbeddingModel, "Embedding model name.")
	fs.IntVar(&o.EmbeddingDimensions, fullPrefix+".embedding-dimensions", o.EmbeddingDimensions, "Embedding vector dimensions (0 uses model default).")
	fs.IntVar(&o.EmbeddingRetries, fullPrefix+".embedding-retries", o.EmbeddingRetries, "Number of retries for embedding requests.")
	fs.IntVar(&o.MaxTokens, fullPrefix+".max-tokens", o.MaxTokens, "Maximum tokens to generate (0 uses provider default).")
	fs.Float64Var(&o.Temperature, fullPrefix+".temperature", o.Temperature, "Sampling temperature between 0.0 and 2.0.")
	fs.Float64Var(&o.TopP, fullPrefix+".top-p", o.TopP, "Nucleus sampling top-p between 0.0 and 1.0.")
	fs.StringVar(&o.ResponseFormat, fullPrefix+".response-format", o.ResponseFormat, "Response format (text or json_object).")
	fs.StringVar(&o.SystemPrompt, fullPrefix+".system-prompt", o.SystemPrompt, "Default system prompt.")
	fs.DurationVar(&o.Timeout, fullPrefix+".timeout", o.Timeout, "Request timeout duration (0 means no timeout).")
	fs.DurationVar(&o.StreamIdleTimeout, fullPrefix+".stream-idle-timeout", o.StreamIdleTimeout, "Max idle gap between streaming chunks (0 means no limit).")
	fs.DurationVar(&o.StreamTimeout, fullPrefix+".stream-timeout", o.StreamTimeout, "Total timeout for a streaming request (0 means no limit).")
	fs.BoolVar(&o.DisableStreamUsage, fullPrefix+".disable-stream-usage", o.DisableStreamUsage, "Disable stream_options.include_usage on OpenAI-compatible streams.")
	fs.StringToStringVar(&o.CustomHeaders, fullPrefix+".custom-headers", o.CustomHeaders, "Custom HTTP headers sent with LLM requests (key=value).")
}
