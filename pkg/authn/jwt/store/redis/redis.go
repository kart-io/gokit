package redis

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// Store redis storage.
type Store struct {
	cli    redis.UniversalClient
	prefix string
}

// NewStore create an *Store instance to handle token storage, deletion, and checking.
// The client is owned by the caller, so that one connection pool (and its pool,
// timeout and tracing settings) can be shared across a service.
func NewStore(cli redis.UniversalClient, keyPrefix string) *Store {
	return &Store{cli: cli, prefix: keyPrefix}
}

// wrapperKey is used to build the key name in Redis.
func (s *Store) wrapperKey(key string) string {
	return fmt.Sprintf("%s%s", s.prefix, key)
}

// Set call the Redis client to set a key-value pair with an
// expiration time, where the key name format is <prefix><accessToken>.
func (s *Store) Set(ctx context.Context, accessToken string, expiration time.Duration) error {
	cmd := s.cli.Set(ctx, s.wrapperKey(accessToken), "1", expiration)
	return cmd.Err()
}

// Delete delete the specified JWT Token in Redis.
func (s *Store) Delete(ctx context.Context, accessToken string) (bool, error) {
	cmd := s.cli.Del(ctx, s.wrapperKey(accessToken))
	if err := cmd.Err(); err != nil {
		return false, err
	}
	return cmd.Val() > 0, nil
}

// Check check if the specified JWT Token exists in Redis.
func (s *Store) Check(ctx context.Context, accessToken string) (bool, error) {
	cmd := s.cli.Exists(ctx, s.wrapperKey(accessToken))
	if err := cmd.Err(); err != nil {
		return false, err
	}
	return cmd.Val() > 0, nil
}

// Close is a no-op: the caller owns the client and closes it.
func (s *Store) Close() error {
	return nil
}
