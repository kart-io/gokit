package redis

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func TestStoreUsesCallerClient(t *testing.T) {
	mr := miniredis.RunT(t)
	cli := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer cli.Close()
	ctx := context.Background()

	s := NewStore(cli, "p:")
	if err := s.Set(ctx, "tok", time.Minute); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if !mr.Exists("p:tok") {
		t.Fatal("key not written with prefix")
	}

	tests := []struct {
		name  string
		token string
		want  bool
	}{
		{"已存在", "tok", true},
		{"不存在", "other", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := s.Check(ctx, tt.token)
			if err != nil || got != tt.want {
				t.Fatalf("Check(%q) = %v, %v; want %v", tt.token, got, err, tt.want)
			}
		})
	}

	if ok, err := s.Delete(ctx, "tok"); err != nil || !ok {
		t.Fatalf("Delete = %v, %v", ok, err)
	}

	if err := s.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := cli.Ping(ctx).Err(); err != nil {
		t.Fatalf("Store.Close must not close the caller's client: %v", err)
	}
}
