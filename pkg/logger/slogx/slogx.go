package slogx

import (
	"context"
	"io"
	"log/slog"
	"runtime"
	"time"

	kartslogx "github.com/kart-io/slogx"

	"github.com/kart-io/gokit/pkg/logger"
)

// Ensure SlogxAdapter implements the Logger interface at compile time.
var _ logger.Logger = (*SlogxAdapter)(nil)

// SlogxAdapter wraps *slogx.Logger to implement the unified logger.Logger interface,
// while preserving accurate caller source attribution for slogx's callerHandler.
type SlogxAdapter struct {
	inner *kartslogx.Logger
}

// Default returns a Logger backed by slogx.Default().
func Default() logger.Logger {
	return &SlogxAdapter{inner: kartslogx.Default()}
}

// NewSlogxAdapter creates a SlogxAdapter backed by the provided *slogx.Logger.
// If l is nil, it falls back to slogx.Default().
func NewSlogxAdapter(l *kartslogx.Logger) *SlogxAdapter {
	if l == nil {
		l = kartslogx.Default()
	}
	return &SlogxAdapter{inner: l}
}

// New constructs a SlogxAdapter using slogx.New(out, cfg).
func New(out io.Writer, cfg kartslogx.Config) (*SlogxAdapter, error) {
	l, err := kartslogx.New(out, cfg)
	if err != nil {
		return nil, err
	}
	return &SlogxAdapter{inner: l}, nil
}

// Init initializes the global default logger via slogx.Init(out, cfg) and returns
// the SlogxAdapter along with its cleanup function.
func Init(out io.Writer, cfg kartslogx.Config) (*SlogxAdapter, func(), error) {
	l, cleanup, err := kartslogx.Init(out, cfg)
	if err != nil {
		return nil, cleanup, err
	}
	return &SlogxAdapter{inner: l}, cleanup, nil
}

// Unwrap returns the underlying *slogx.Logger.
func (s *SlogxAdapter) Unwrap() *kartslogx.Logger {
	return s.inner
}

// Shutdown flushes and shuts down the underlying slogx.Logger (e.g., OTLP batch processor).
func (s *SlogxAdapter) Shutdown(ctx context.Context) error {
	if s == nil || s.inner == nil {
		return nil
	}
	return s.inner.Shutdown(ctx)
}

//go:noinline
func (s *SlogxAdapter) log(ctx context.Context, level slog.Level, msg string, args ...any) {
	if ctx == nil {
		ctx = context.Background()
	}
	if !s.inner.Enabled(ctx, level) {
		return
	}

	// Skip runtime.Callers, this helper, and the exported Logger method.
	var pcs [1]uintptr
	runtime.Callers(3, pcs[:])

	rec := slog.NewRecord(time.Now(), level, msg, pcs[0])
	rec.Add(args...)
	_ = s.inner.Handler().Handle(ctx, rec)
}

// Debug logs a message at the Debug level.
//
//go:noinline
func (s *SlogxAdapter) Debug(msg string, args ...any) {
	s.log(context.Background(), slog.LevelDebug, msg, args...)
}

// Info logs a message at the Info level.
//
//go:noinline
func (s *SlogxAdapter) Info(msg string, args ...any) {
	s.log(context.Background(), slog.LevelInfo, msg, args...)
}

// Warn logs a message at the Warn level.
//
//go:noinline
func (s *SlogxAdapter) Warn(msg string, args ...any) {
	s.log(context.Background(), slog.LevelWarn, msg, args...)
}

// Error logs a message at the Error level.
//
//go:noinline
func (s *SlogxAdapter) Error(msg string, args ...any) {
	s.log(context.Background(), slog.LevelError, msg, args...)
}

// DebugContext logs a message at the Debug level with the given context.
//
//go:noinline
func (s *SlogxAdapter) DebugContext(ctx context.Context, msg string, args ...any) {
	s.log(ctx, slog.LevelDebug, msg, args...)
}

// InfoContext logs a message at the Info level with the given context.
//
//go:noinline
func (s *SlogxAdapter) InfoContext(ctx context.Context, msg string, args ...any) {
	s.log(ctx, slog.LevelInfo, msg, args...)
}

// WarnContext logs a message at the Warn level with the given context.
//
//go:noinline
func (s *SlogxAdapter) WarnContext(ctx context.Context, msg string, args ...any) {
	s.log(ctx, slog.LevelWarn, msg, args...)
}

// ErrorContext logs a message at the Error level with the given context.
//
//go:noinline
func (s *SlogxAdapter) ErrorContext(ctx context.Context, msg string, args ...any) {
	s.log(ctx, slog.LevelError, msg, args...)
}

// With returns a new Logger with the provided attributes pre-assigned.
func (s *SlogxAdapter) With(args ...any) logger.Logger {
	return &SlogxAdapter{
		inner: s.inner.With(args...),
	}
}

// WithGroup returns a new SlogxAdapter with the given attribute group.
func (s *SlogxAdapter) WithGroup(name string) *SlogxAdapter {
	return &SlogxAdapter{
		inner: s.inner.WithGroup(name),
	}
}
