// Package idempotency provides an HTTP Idempotency-Key Gin middleware and a
// pluggable Store contract (with an in-memory default) to prevent duplicate
// execution of non-idempotent write endpoints.
package idempotency

import (
	"bytes"
	"context"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

const (
	// HeaderKey is the HTTP request header carrying the client-generated idempotency token.
	HeaderKey = "Idempotency-Key"
	// HeaderReplayed is set to "true" when a cached response is replayed.
	HeaderReplayed = "Idempotency-Replayed"

	defaultTTL      = 24 * time.Hour
	requestIDHeader = "X-Request-ID"
)

// Record holds the cached HTTP response for a completed idempotent request.
type Record struct {
	StatusCode  int
	ContentType string
	Body        []byte
}

// Store persists in-flight locks and completed responses for idempotency keys.
// Implementations can be backed by in-memory maps, Redis, or relational databases.
type Store interface {
	Acquire(ctx context.Context, key string, ttl time.Duration) (cached *Record, inProgress bool, err error)
	Complete(ctx context.Context, key string, rec Record, ttl time.Duration) error
	Release(ctx context.Context, key string) error
}

type memEntry struct {
	done      bool
	record    Record
	expiresAt time.Time
}

// MemoryStore is a concurrency-safe in-memory Store suitable for single-replica services and tests.
type MemoryStore struct {
	mu      sync.Mutex
	entries map[string]memEntry
}

var _ Store = (*MemoryStore)(nil)

// NewMemoryStore creates an empty MemoryStore.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{entries: make(map[string]memEntry)}
}

func (s *MemoryStore) Acquire(_ context.Context, key string, ttl time.Duration) (*Record, bool, error) {
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()

	if e, ok := s.entries[key]; ok && now.Before(e.expiresAt) {
		if e.done {
			cp := e.record
			cp.Body = append([]byte(nil), e.record.Body...)
			return &cp, false, nil
		}
		return nil, true, nil
	}

	s.entries[key] = memEntry{
		done:      false,
		expiresAt: now.Add(ttl),
	}
	return nil, false, nil
}

func (s *MemoryStore) Complete(_ context.Context, key string, rec Record, ttl time.Duration) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	rec.Body = append([]byte(nil), rec.Body...)
	s.entries[key] = memEntry{
		done:      true,
		record:    rec,
		expiresAt: time.Now().Add(ttl),
	}
	return nil
}

func (s *MemoryStore) Release(_ context.Context, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.entries, key)
	return nil
}

// Config configures the idempotency Gin middleware.
type Config struct {
	Store Store
	TTL   time.Duration
	// Required rejects write requests missing Idempotency-Key with 400 when true.
	Required bool
}

type bodyCaptureWriter struct {
	gin.ResponseWriter
	buf bytes.Buffer
}

func (w *bodyCaptureWriter) Write(b []byte) (int, error) {
	_, _ = w.buf.Write(b)
	return w.ResponseWriter.Write(b)
}

func (w *bodyCaptureWriter) WriteString(s string) (int, error) {
	_, _ = w.buf.WriteString(s)
	return w.ResponseWriter.WriteString(s)
}

// Middleware enforces Idempotency-Key deduplication on mutating HTTP methods (POST/PUT/PATCH/DELETE).
// Responses with 5xx status codes release the key so callers can safely retry.
func Middleware(cfg Config) gin.HandlerFunc {
	store := cfg.Store
	if store == nil {
		store = NewMemoryStore()
	}
	ttl := cfg.TTL
	if ttl <= 0 {
		ttl = defaultTTL
	}

	return func(c *gin.Context) {
		if !isMutatingMethod(c.Request.Method) {
			c.Next()
			return
		}

		rawKey := strings.TrimSpace(c.GetHeader(HeaderKey))
		if rawKey == "" {
			if cfg.Required {
				c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{
					"reason":     "IdempotentMissingToken",
					"message":    "Missing idempotency token.",
					"request_id": extractRequestID(c),
				})
				return
			}
			c.Next()
			return
		}

		scopedKey := c.Request.Method + ":" + c.FullPath() + ":" + rawKey
		cached, inProgress, err := store.Acquire(c.Request.Context(), scopedKey, ttl)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
				"reason":     "InternalError",
				"message":    "Failed to check idempotency state.",
				"request_id": extractRequestID(c),
			})
			return
		}
		if cached != nil {
			if cached.ContentType != "" {
				c.Header("Content-Type", cached.ContentType)
			}
			c.Header(HeaderReplayed, "true")
			c.Data(cached.StatusCode, cached.ContentType, cached.Body)
			c.Abort()
			return
		}
		if inProgress {
			c.AbortWithStatusJSON(http.StatusConflict, gin.H{
				"reason":     "OperationFailed",
				"message":    "A request with the same Idempotency-Key is already in progress.",
				"request_id": extractRequestID(c),
			})
			return
		}

		cw := &bodyCaptureWriter{ResponseWriter: c.Writer}
		c.Writer = cw

		completed := false
		defer func() {
			if !completed {
				_ = store.Release(c.Request.Context(), scopedKey)
			}
		}()

		c.Next()

		status := cw.Status()
		if status >= http.StatusInternalServerError {
			return
		}
		_ = store.Complete(c.Request.Context(), scopedKey, Record{
			StatusCode:  status,
			ContentType: cw.Header().Get("Content-Type"),
			Body:        cw.buf.Bytes(),
		}, ttl)
		completed = true
	}
}

func isMutatingMethod(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}

func extractRequestID(c *gin.Context) string {
	if rid := c.Writer.Header().Get(requestIDHeader); rid != "" {
		return rid
	}
	return c.GetHeader(requestIDHeader)
}
