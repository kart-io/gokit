package retry

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestDoValue_SucceedsAfterRetries(t *testing.T) {
	attempts := 0
	val, err := DoValue(context.Background(), Config{
		MaxAttempts: 3,
		BaseDelay:   5 * time.Millisecond,
		MaxDelay:    20 * time.Millisecond,
	}, func(_ context.Context) (string, error) {
		attempts++
		if attempts < 3 {
			return "", errors.New("transient")
		}
		return "ok", nil
	})
	if err != nil || val != "ok" || attempts != 3 {
		t.Fatalf("DoValue = (%q, %v, attempts=%d), want (ok, nil, 3)", val, err, attempts)
	}
}

func TestDo_PermanentShortCircuits(t *testing.T) {
	sentinel := errors.New("bad request")
	attempts := 0
	err := Do(context.Background(), Config{
		MaxAttempts: 5,
		BaseDelay:   5 * time.Millisecond,
	}, func(_ context.Context) error {
		attempts++
		return Permanent(sentinel)
	})
	if !errors.Is(err, sentinel) || attempts != 1 {
		t.Fatalf("Do = (%v, attempts=%d), want (%v, 1)", err, attempts, sentinel)
	}
}

func TestDo_RespectsContextCancellation(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()

	err := Do(ctx, Config{
		MaxAttempts: 5,
		BaseDelay:   50 * time.Millisecond,
	}, func(_ context.Context) error {
		return errors.New("still failing")
	})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected context.DeadlineExceeded, got %v", err)
	}
}
