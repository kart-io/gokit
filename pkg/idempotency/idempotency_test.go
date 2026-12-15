package idempotency

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestMiddleware_ReplayRequiredAnd5xxRelease(t *testing.T) {
	gin.SetMode(gin.TestMode)

	var calls atomic.Int32
	r := gin.New()
	r.Use(Middleware(Config{
		Store:    NewMemoryStore(),
		TTL:      time.Minute,
		Required: true,
	}))
	r.POST("/orders", func(c *gin.Context) {
		n := calls.Add(1)
		if c.Query("fail") == "1" {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "boom"})
			return
		}
		c.JSON(http.StatusCreated, gin.H{"order_seq": n})
	})

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/orders", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("missing key status = %d, want 400", rec.Code)
	}

	rec1 := httptest.NewRecorder()
	req1 := httptest.NewRequest(http.MethodPost, "/orders", nil)
	req1.Header.Set(HeaderKey, "idem-1")
	r.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusCreated || calls.Load() != 1 {
		t.Fatalf("first call = (%d, calls=%d), want (201, 1)", rec1.Code, calls.Load())
	}

	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodPost, "/orders", nil)
	req2.Header.Set(HeaderKey, "idem-1")
	r.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusCreated || calls.Load() != 1 || rec2.Header().Get(HeaderReplayed) != "true" {
		t.Fatalf("replayed call = (status=%d, calls=%d, replayed=%q)", rec2.Code, calls.Load(), rec2.Header().Get(HeaderReplayed))
	}
	if rec2.Body.String() != rec1.Body.String() {
		t.Fatalf("replayed body %q != original %q", rec2.Body.String(), rec1.Body.String())
	}

	recFail := httptest.NewRecorder()
	reqFail := httptest.NewRequest(http.MethodPost, "/orders?fail=1", nil)
	reqFail.Header.Set(HeaderKey, "idem-retry")
	r.ServeHTTP(recFail, reqFail)
	if recFail.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", recFail.Code)
	}

	recRetry := httptest.NewRecorder()
	reqRetry := httptest.NewRequest(http.MethodPost, "/orders", nil)
	reqRetry.Header.Set(HeaderKey, "idem-retry")
	r.ServeHTTP(recRetry, reqRetry)
	if recRetry.Code != http.StatusCreated {
		t.Fatalf("retry after 5xx status = %d, want 201", recRetry.Code)
	}
}
