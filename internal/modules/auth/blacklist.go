package auth

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
)

const blacklistTimeout = 2 * time.Second

// RedisBlacklist stores revoked access token IDs until the tokens would have expired anyway.
type RedisBlacklist struct {
	rc *redis.Client
	ns string
}

func NewRedisBlacklist(rc *redis.Client, namespace string) *RedisBlacklist {
	return &RedisBlacklist{rc: rc, ns: namespace}
}

func (b *RedisBlacklist) Add(jti string, ttl time.Duration) error {
	if ttl <= 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), blacklistTimeout)
	defer cancel()
	return b.rc.Set(ctx, b.ns+jti, "1", ttl).Err()
}

// Has reports true when Redis cannot be reached, so a revoked token is never accepted by mistake.
func (b *RedisBlacklist) Has(jti string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), blacklistTimeout)
	defer cancel()
	n, err := b.rc.Exists(ctx, b.ns+jti).Result()
	return err != nil || n > 0
}
