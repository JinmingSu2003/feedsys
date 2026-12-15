package redis

import (
	"context"
	"errors"
	"math/rand/v2"
	"time"

	"github.com/redis/go-redis/v9"
)

func (c *Client) BloomReserve(ctx context.Context, user_id uint, errorRate float64, capacity int64) error {
	_, monthNow, _ := time.Now().Date()
	for i := range []int{0, 1, 2, 3, 4} {
		m := (int(monthNow)-1-i%12+12)%12 + 1
		key := c.Key("account:historybloom:%d:%d", user_id, m)
		exist, err := c.Exists(ctx, key)
		if err != nil {
			return err
		}
		if exist {
			continue
		} else {
			if err := c.rdb.BFReserve(ctx, key, errorRate, capacity).Err(); err != nil {
				return err
			}
			ttl := 93*24*time.Hour + time.Duration(rand.IntN(24))*time.Hour
			if err := c.Expire(ctx, key, ttl); err != nil {
				return err
			}
		}
	}
	return nil
}

func (c *Client) BloomAdd(ctx context.Context, user_id uint, video_id uint) (bool, error) {
	_, monthNow, _ := time.Now().Date()
	key := c.Key("account:historybloom:%d:%d", user_id, int(monthNow))
	exist, err := c.Exists(ctx, key)
	if err != nil {
		return false, err
	}
	if !exist {
		return false, errors.New("no bloomfilter")
	}
	return c.rdb.BFAdd(ctx, key, video_id).Result()
}

func (c *Client) BloomCheck(ctx context.Context, user_id uint, video_id uint) (bool, error) {
	_, monthNow, _ := time.Now().Date()
	for i := range []int{0, 1, 2, 3} {
		m := (int(monthNow)-1-i%12+12)%12 + 1
		key := c.Key("account:historybloom:%d:%d", user_id, m)
		exist, err := c.Exists(ctx, key)
		if err != nil {
			return false, err
		}
		if !exist {
			return false, errors.New("no bloomfilter")
		}
		ok, err := c.rdb.BFExists(ctx, key, video_id).Result()
		if err != nil {
			return ok, err
		}
		if ok == true {
			return true, nil
		}
	}
	return false, nil
}

// BatchBloomCheck 按输入顺序返回结果。任意一个月命中，就视为看过。
func (c *Client) BatchBloomCheck(ctx context.Context, userID uint, videoIDs []uint) ([]bool, error) {
	watched := make([]bool, len(videoIDs))
	if len(videoIDs) == 0 {
		return watched, nil
	}

	items := make([]any, len(videoIDs))
	for i, id := range videoIDs {
		items[i] = id
	}

	// 每个月一个过滤器，四个月的命令合并为一次网络往返。
	const months = 4
	var exists [months]*redis.IntCmd
	var checks [months]*redis.BoolSliceCmd
	month := int(time.Now().Month())
	pipe := c.rdb.Pipeline()
	for i := range months {
		m := (month-1-i+12)%12 + 1
		key := c.Key("account:historybloom:%d:%d", userID, m)
		exists[i] = pipe.Exists(ctx, key)
		checks[i] = pipe.BFMExists(ctx, key, items...)
	}
	if _, err := pipe.Exec(ctx); err != nil {
		return nil, err
	}

	remaining := len(videoIDs)
	for i := range months {
		if exists[i].Val() == 0 {
			return nil, errors.New("no bloomfilter")
		}
		for j, hit := range checks[i].Val() {
			if hit && !watched[j] {
				watched[j] = true
				remaining--
			}
		}
		// 所有视频都已命中时，更早月份的过滤器缺失也不影响结果。
		if remaining == 0 {
			break
		}
	}
	return watched, nil
}
