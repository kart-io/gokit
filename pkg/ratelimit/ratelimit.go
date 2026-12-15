// Package ratelimit provides a concurrency-safe token-bucket Gin middleware
// backed by golang.org/x/time/rate with automatic idle-entry eviction.
package ratelimit

import (
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/time/rate"
)

const (
	defaultEntryTTL = 5 * time.Minute
	maxEntriesSweep = 1024
	requestIDHeader = "X-Request-ID"
)

// KeyFunc derives the rate-limit bucket key from a Gin request (defaults to ClientIP).
type KeyFunc func(c *gin.Context) string

// Config configures the token-bucket rate limiter middleware.
type Config struct {
	// RequestsPerSecond is the sustained refill rate per key (must be > 0).
	RequestsPerSecond float64
	// Burst is the maximum burst size per key (defaults to ceil(RequestsPerSecond)).
	Burst int
	// KeyFunc extracts the bucket key (defaults to c.ClientIP()).
	KeyFunc KeyFunc
	// EntryTTL evicts idle bucket entries older than this duration (defaults to 5m).
	EntryTTL time.Duration
}

type bucketEntry struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

// Limiter manages per-key token buckets safely across goroutines.
type Limiter struct {
	mu       sync.Mutex
	entries  map[string]*bucketEntry
	limit    rate.Limit
	burst    int
	ttl      time.Duration
	keyFunc  KeyFunc
	lastTrim time.Time
}

// New creates a Limiter ready to be mounted via Middleware().
func New(cfg Config) *Limiter {
	rps := cfg.RequestsPerSecond
	if rps <= 0 {
		rps = 10
	}
	burst := cfg.Burst
	if burst <= 0 {
		burst = max(int(math.Ceil(rps)), 1)
	}
	ttl := cfg.EntryTTL
	if ttl <= 0 {
		ttl = defaultEntryTTL
	}
	kf := cfg.KeyFunc
	if kf == nil {
		kf = func(c *gin.Context) string { return c.ClientIP() }
	}
	return &Limiter{
		entries:  make(map[string]*bucketEntry),
		limit:    rate.Limit(rps),
		burst:    burst,
		ttl:      ttl,
		keyFunc:  kf,
		lastTrim: time.Now(),
	}
}

// Allow reports whether key is permitted a token right now and returns the suggested retry delay.
func (l *Limiter) Allow(key string) (bool, time.Duration) {
	now := time.Now()
	l.mu.Lock()
	if len(l.entries) > maxEntriesSweep || now.Sub(l.lastTrim) >= l.ttl {
		for k, e := range l.entries {
			if now.Sub(e.lastSeen) > l.ttl {
				delete(l.entries, k)
			}
		}
		l.lastTrim = now
	}
	entry, ok := l.entries[key]
	if !ok {
		entry = &bucketEntry{limiter: rate.NewLimiter(l.limit, l.burst)}
		l.entries[key] = entry
	}
	entry.lastSeen = now
	lim := entry.limiter
	l.mu.Unlock()

	if lim.AllowN(now, 1) {
		return true, 0
	}
	retryAfter := time.Second
	if l.limit > 0 {
		if d := time.Duration(float64(time.Second) / float64(l.limit)); d > retryAfter {
			retryAfter = d
		}
	}
	return false, retryAfter
}

// Middleware returns a Gin middleware enforcing this Limiter.
func (l *Limiter) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		key := l.keyFunc(c)
		allowed, retryAfter := l.Allow(key)
		if !allowed {
			secs := max(int(math.Ceil(retryAfter.Seconds())), 1)
			c.Header("Retry-After", strconv.Itoa(secs))
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
				"reason":     "TooManyRequests",
				"message":    "Too many requests. Please try again later.",
				"request_id": extractRequestID(c),
			})
			return
		}
		c.Next()
	}
}

func extractRequestID(c *gin.Context) string {
	if rid := c.Writer.Header().Get(requestIDHeader); rid != "" {
		return rid
	}
	return c.GetHeader(requestIDHeader)
}
