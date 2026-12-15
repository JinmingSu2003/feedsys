package follow

import (
	"fmt"
	"os"
	"strconv"
)

type FeedMode string

const (
	ModePush   FeedMode = "push"
	ModePull   FeedMode = "pull"
	ModeHybrid FeedMode = "hybrid"
)

// FeedPolicy is shared by the timeline consumer and the follow feed reader.
type FeedPolicy struct {
	Mode    FeedMode
	PushMax uint
}

func FeedPolicyFromEnv() (FeedPolicy, error) {
	p := FeedPolicy{Mode: ModeHybrid, PushMax: 50_000}
	if mode := FeedMode(os.Getenv("FOLLOW_FEED_MODE")); mode != "" {
		switch mode {
		case ModePush, ModePull, ModeHybrid:
			p.Mode = mode
		default:
			return FeedPolicy{}, fmt.Errorf("FOLLOW_FEED_MODE must be push, pull or hybrid, got %q", mode)
		}
	}
	if raw := os.Getenv("FOLLOW_FEED_PUSH_MAX"); raw != "" {
		n, err := strconv.ParseUint(raw, 10, strconv.IntSize)
		if err != nil || n == 0 {
			return FeedPolicy{}, fmt.Errorf("FOLLOW_FEED_PUSH_MAX must be a positive integer, got %q", raw)
		}
		p.PushMax = uint(n)
	}
	return p, nil
}

// ShouldPush only needs a database count for hybrid fanout.
func (p FeedPolicy) ShouldPush(countFollowers func() (uint, error)) (bool, error) {
	if p.Mode != ModeHybrid {
		return p.Mode == ModePush, nil
	}
	n, err := countFollowers()
	return err == nil && n <= p.PushMax, err
}
