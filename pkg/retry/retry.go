// Package retry provides lightweight, context-aware exponential backoff retry
// helpers with optional jitter and permanent-error short-circuiting.
package retry

import (
	"context"
	"errors"
	"math/rand/v2"
	"time"
)

const (
	defaultMaxAttempts = 3
	defaultBaseDelay   = 100 * time.Millisecond
	defaultMaxDelay    = 5 * time.Second
	defaultJitter      = 0.2
)

// Config controls retry attempts and exponential backoff timing.
type Config struct {
	MaxAttempts int
	BaseDelay   time.Duration
	MaxDelay    time.Duration
	// Jitter is the fractional randomization factor in [0, 1] applied to each delay.
	Jitter float64
}

type permanentError struct {
	err error
}

func (p *permanentError) Error() string { return p.err.Error() }
func (p *permanentError) Unwrap() error { return p.err }

// Permanent wraps err so Do / DoValue stop retrying immediately and return the underlying error.
func Permanent(err error) error {
	if err == nil {
		return nil
	}
	return &permanentError{err: err}
}

// IsPermanent reports whether err was marked as non-retryable via Permanent.
func IsPermanent(err error) bool {
	var pe *permanentError
	return errors.As(err, &pe)
}

// Do invokes fn up to cfg.MaxAttempts times until it succeeds, returns a Permanent error,
// or ctx is canceled.
func Do(ctx context.Context, cfg Config, fn func(context.Context) error) error {
	_, err := DoValue(ctx, cfg, func(c context.Context) (struct{}, error) {
		return struct{}{}, fn(c)
	})
	return err
}

// DoValue invokes fn up to cfg.MaxAttempts times and returns its value on success.
func DoValue[T any](ctx context.Context, cfg Config, fn func(context.Context) (T, error)) (T, error) {
	cfg = normalize(cfg)

	var (
		zero    T
		lastErr error
	)
	for attempt := range cfg.MaxAttempts {
		if ctx.Err() != nil {
			return zero, ctx.Err()
		}

		val, err := fn(ctx)
		if err == nil {
			return val, nil
		}
		var pe *permanentError
		if errors.As(err, &pe) {
			return zero, pe.err
		}
		lastErr = err

		if attempt == cfg.MaxAttempts-1 {
			break
		}

		delay := calcDelay(cfg, attempt)
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return zero, ctx.Err()
		case <-timer.C:
		}
	}
	return zero, lastErr
}

func normalize(cfg Config) Config {
	if cfg.MaxAttempts <= 0 {
		cfg.MaxAttempts = defaultMaxAttempts
	}
	if cfg.BaseDelay <= 0 {
		cfg.BaseDelay = defaultBaseDelay
	}
	if cfg.MaxDelay <= 0 {
		cfg.MaxDelay = defaultMaxDelay
	}
	if cfg.MaxDelay < cfg.BaseDelay {
		cfg.MaxDelay = cfg.BaseDelay
	}
	if cfg.Jitter < 0 {
		cfg.Jitter = 0
	} else if cfg.Jitter == 0 {
		cfg.Jitter = defaultJitter
	} else if cfg.Jitter > 1 {
		cfg.Jitter = 1
	}
	return cfg
}

func calcDelay(cfg Config, attempt int) time.Duration {
	delay := cfg.BaseDelay
	for range attempt {
		if delay >= cfg.MaxDelay/2 {
			delay = cfg.MaxDelay
			break
		}
		delay *= 2
	}
	if delay > cfg.MaxDelay {
		delay = cfg.MaxDelay
	}
	if cfg.Jitter > 0 {
		factor := 1 + (rand.Float64()*2-1)*cfg.Jitter
		delay = time.Duration(float64(delay) * factor)
		if delay < 0 {
			delay = 0
		}
	}
	return delay
}
