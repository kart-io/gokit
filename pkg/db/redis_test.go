package db

import (
	"errors"
	"net"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
)

// 地址不可达时 go-redis 会按 MaxRetries 重试拨号；启动探活应在一次拨号加一次读的时长内失败。
func TestNewRedisStartupPingIsBounded(t *testing.T) {
	opts := &RedisOptions{
		Addr:        "10.255.255.1:6379", // 不可路由，拨号只能超时
		MaxRetries:  3,
		DialTimeout: 300 * time.Millisecond,
		ReadTimeout: 300 * time.Millisecond,
	}
	start := time.Now()
	cli, err := NewRedis(opts)
	elapsed := time.Since(start)
	if err == nil {
		_ = cli.Close()
		t.Fatal("NewRedis must fail for an unreachable address")
	}
	var ne net.Error
	if !errors.As(err, &ne) || !ne.Timeout() {
		t.Skipf("dial did not time out in this network (%v); cannot exercise retries", err)
	}
	if elapsed > time.Second {
		t.Fatalf("startup ping took %v, want <= dial+read timeout (600ms) plus slack", elapsed)
	}
}

// 超时配成不限（go-redis 的 -1/-2）时探活不设上限，不能因预算为 0 立即失败。
func TestNewRedisStartupPingWithDisabledTimeouts(t *testing.T) {
	mr := miniredis.RunT(t)
	tests := []struct {
		name       string
		dial, read time.Duration
	}{
		{"defaults", 0, 0},
		{"both disabled", -1, -1},
		{"read disabled", 5 * time.Second, -1},
		{"read disabled no deadline", 5 * time.Second, -2},
		{"dial disabled", -1, 3 * time.Second},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cli, err := NewRedis(&RedisOptions{Addr: mr.Addr(), DialTimeout: tt.dial, ReadTimeout: tt.read})
			if err != nil {
				t.Fatalf("NewRedis: %v", err)
			}
			_ = cli.Close()
		})
	}
}
