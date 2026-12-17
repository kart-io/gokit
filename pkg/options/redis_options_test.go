package options

import (
	"bytes"
	"testing"
	"time"

	"github.com/spf13/pflag"
	"github.com/spf13/viper"
)

// 配置文件键、flag 名都应是 pool-timeout（此前 tag 写成 pool-time，配置文件里的 pool-timeout 不生效）.
func TestRedisOptionsPoolTimeoutKey(t *testing.T) {
	v := viper.New()
	v.SetConfigType("yaml")
	if err := v.ReadConfig(bytes.NewBufferString("redis:\n  pool-timeout: 7s\n")); err != nil {
		t.Fatalf("read config: %v", err)
	}
	var cfg struct {
		Redis *RedisOptions `mapstructure:"redis"`
	}
	cfg.Redis = NewRedisOptions()
	if err := v.Unmarshal(&cfg); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if cfg.Redis.PoolTimeout != 7*time.Second {
		t.Fatalf("PoolTimeout = %v, want 7s", cfg.Redis.PoolTimeout)
	}

	fs := pflag.NewFlagSet("test", pflag.ContinueOnError)
	NewRedisOptions().AddFlags(fs, "redis")
	if _, err := fs.GetDuration("redis.pool-timeout"); err != nil {
		t.Fatalf("redis.pool-timeout flag not registered: %v", err)
	}
}
