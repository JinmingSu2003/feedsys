package redis

import (
	"context"
	"errors"
	"time"

	redis "github.com/redis/go-redis/v9"
)

// SetAdd adds members to the set at key.
func (c *Client) SetAdd(ctx context.Context, key string, members ...any) error {
	if c == nil || c.rdb == nil {
		return errors.New("redis client not initialized")
	}
	return c.rdb.SAdd(ctx, key, members...).Err()
}

func (c *Client) SetAddWithTTL(ctx context.Context, key string, ttl time.Duration, members ...string) error {
	if c == nil || c.rdb == nil {
		return errors.New("redis client not initialized")
	}
	if len(members) == 0 {
		return nil
	}
	if ttl < time.Millisecond {
		return errors.New("ttl must be at least one millisecond")
	}

	return c.rdb.SAddEXWithArgs(ctx, key, &redis.SAddEXOptions{
		ExpirationType: redis.SAddEXExpirationPX,
		ExpirationVal:  ttl.Milliseconds(),
	}, members...).Err()
}

// IsExist reports whether member belongs to the set at key.
func (c *Client) IsExist(ctx context.Context, key string, member any) (bool, error) {
	if c == nil || c.rdb == nil {
		return false, errors.New("redis client not initialized")
	}
	return c.rdb.SIsMember(ctx, key, member).Result()
}

// SetMembersExist checks set membership in the order of members.
func (c *Client) SetMembersExist(ctx context.Context, key string, members ...any) ([]bool, error) {
	if c == nil || c.rdb == nil {
		return nil, errors.New("redis client not initialized")
	}
	if len(members) == 0 {
		return nil, nil
	}
	return c.rdb.SMIsMember(ctx, key, members...).Result()
}

// Delete removes members from the set at key.
func (c *Client) Delete(ctx context.Context, key string, members ...any) error {
	if c == nil || c.rdb == nil {
		return errors.New("redis client not initialized")
	}
	return c.rdb.SRem(ctx, key, members...).Err()
}

// Get returns all members of the set at key in no particular order.
func (c *Client) SetGet(ctx context.Context, key string) ([]string, error) {
	if c == nil || c.rdb == nil {
		return nil, errors.New("redis client not initialized")
	}
	return c.rdb.SMembers(ctx, key).Result()
}

// ReplaceSet atomically replaces a cached set and its expiration.
func (c *Client) ReplaceSet(ctx context.Context, key string, ttl time.Duration, members []string) error {
	if c == nil || c.rdb == nil {
		return errors.New("redis client not initialized")
	}
	_, err := c.rdb.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		pipe.Del(ctx, key)
		if len(members) > 0 {
			pipe.SAdd(ctx, key, members)
			pipe.Expire(ctx, key, ttl)
		}
		return nil
	})
	return err
}

// ClaimSetMembers 按输入顺序返回 SADD 的结果。只在首次写入时设置过期时间。
func (c *Client) ClaimSetMembers(ctx context.Context, key string, ttl time.Duration, members ...any) ([]int64, error) {
	const script = `
local added = {}
for i = 2, #ARGV do
    added[i-1] = redis.call('SADD', KEYS[1], ARGV[i])
end
if redis.call('PTTL', KEYS[1]) == -1 then
    redis.call('PEXPIRE', KEYS[1], ARGV[1])
end
return added`
	return c.rdb.Eval(ctx, script, []string{key}, append([]any{ttl.Milliseconds()}, members...)...).Int64Slice()
}
