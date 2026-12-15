package feed

import (
	"context"
	"slices"
	"testing"

	"feedsys/internal/follow"
	rediscache "feedsys/internal/infra/redis"

	"github.com/redis/go-redis/v9"
)

type readAuthorHook struct {
	t     *testing.T
	calls int
}

func (h *readAuthorHook) DialHook(next redis.DialHook) redis.DialHook { return next }
func (h *readAuthorHook) ProcessPipelineHook(next redis.ProcessPipelineHook) redis.ProcessPipelineHook {
	return next
}
func (h *readAuthorHook) ProcessHook(redis.ProcessHook) redis.ProcessHook {
	return func(_ context.Context, cmd redis.Cmder) error {
		if !slices.Equal(cmd.Args(), []any{"smismember", "v1:feed:follow:read_author", "5", "6"}) {
			h.t.Fatalf("unexpected Redis query %v", cmd.Args())
		}
		h.calls++
		cmd.(*redis.BoolSliceCmd).SetVal([]bool{false, true})
		return nil
	}
}

func TestFollowKeys(t *testing.T) {
	const inbox = "v1:feed:follow:9:inbox"
	const out5 = "v1:feed:follow:5:outbox"
	const out6 = "v1:feed:follow:6:outbox"
	for _, tc := range []struct {
		mode    follow.FeedMode
		keys    []string
		lookups int
	}{
		{follow.ModePush, []string{inbox}, 0},
		{follow.ModePull, []string{out5, out6}, 0},
		{follow.ModeHybrid, []string{inbox, out6}, 1},
	} {
		t.Run(string(tc.mode), func(t *testing.T) {
			rdb := redis.NewClient(&redis.Options{})
			defer rdb.Close()
			hook := &readAuthorHook{t: t}
			rdb.AddHook(hook)
			cache := rediscache.NewClient(rdb, "v1:")
			service := NewFollowFeedService(nil, cache, nil, follow.FeedPolicy{Mode: tc.mode})
			got, err := service.followKeys(t.Context(), 9, []uint{5, 6})
			if err != nil || !slices.Equal(got, tc.keys) || hook.calls != tc.lookups {
				t.Fatalf("got keys=%v lookups=%d err=%v, want keys=%v lookups=%d", got, hook.calls, err, tc.keys, tc.lookups)
			}
		})
	}
}
