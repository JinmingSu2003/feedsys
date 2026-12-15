package follow

import (
	"errors"
	"testing"
)

func TestFeedPolicyFromEnv(t *testing.T) {
	for _, tc := range []struct {
		mode, limit string
		want        FeedPolicy
	}{
		{"", "", FeedPolicy{ModeHybrid, 50_000}},
		{"push", "", FeedPolicy{ModePush, 50_000}},
		{"pull", "7", FeedPolicy{ModePull, 7}},
		{"hybrid", "2", FeedPolicy{ModeHybrid, 2}},
	} {
		t.Setenv("FOLLOW_FEED_MODE", tc.mode)
		t.Setenv("FOLLOW_FEED_PUSH_MAX", tc.limit)
		if got, err := FeedPolicyFromEnv(); err != nil || got != tc.want {
			t.Errorf("mode=%q max=%q: got %+v, %v, want %+v", tc.mode, tc.limit, got, err, tc.want)
		}
	}
	for _, tc := range []struct{ mode, limit string }{
		{"mixed", ""}, {"hybrid", "0"}, {"push", "-1"}, {"pull", "1.5"}, {"", "18446744073709551616"},
	} {
		t.Setenv("FOLLOW_FEED_MODE", tc.mode)
		t.Setenv("FOLLOW_FEED_PUSH_MAX", tc.limit)
		if _, err := FeedPolicyFromEnv(); err == nil {
			t.Errorf("accepted mode=%q max=%q", tc.mode, tc.limit)
		}
	}
}

func TestShouldPush(t *testing.T) {
	for _, tc := range []struct {
		mode       FeedMode
		count      uint
		wantPush   bool
		wantCounts int
	}{
		{ModePush, 10, true, 0},
		{ModePull, 1, false, 0},
		{ModeHybrid, 2, true, 1},
		{ModeHybrid, 3, false, 1},
	} {
		calls := 0
		push, err := (FeedPolicy{tc.mode, 2}).ShouldPush(func() (uint, error) {
			calls++
			return tc.count, nil
		})
		if err != nil || push != tc.wantPush || calls != tc.wantCounts {
			t.Errorf("mode=%s fans=%d: push=%t count queries=%d err=%v", tc.mode, tc.count, push, calls, err)
		}
	}

	wantErr := errors.New("count failed")
	_, err := (FeedPolicy{ModeHybrid, 2}).ShouldPush(func() (uint, error) { return 0, wantErr })
	if !errors.Is(err, wantErr) {
		t.Fatalf("expected count error, got %v", err)
	}
}
