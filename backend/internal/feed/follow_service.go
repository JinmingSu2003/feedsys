package feed

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"
	"time"

	"feedsys/internal/follow"
	rediscache "feedsys/internal/infra/redis"
	"feedsys/internal/video"
)

type FollowFeedService struct {
	followService *follow.FollowService
	redisClient   *rediscache.Client
	feedService   *FeedService
	policy        follow.FeedPolicy
}

func NewFollowFeedService(followService *follow.FollowService, redisClient *rediscache.Client, feedService *FeedService, policy follow.FeedPolicy) *FollowFeedService {
	return &FollowFeedService{followService: followService, redisClient: redisClient, feedService: feedService, policy: policy}
}

type followCandidate struct {
	id        uint
	timestamp int64
}

func (ffs *FollowFeedService) ListFollow(ctx context.Context, viewerAccountID uint, req ListFollowRequest) (ListFollowResponse, error) {
	response := ListFollowResponse{VideoList: []FeedVideoItem{}}
	if req.Limit <= 0 {
		return response, nil
	}
	followed, err := ffs.followService.GetMyFollowing(ctx, viewerAccountID)
	if err != nil {
		return ListFollowResponse{}, err
	}
	if len(followed) == 0 {
		return response, nil
	}
	keys, err := ffs.followKeys(ctx, viewerAccountID, followed)
	if err != nil {
		return ListFollowResponse{}, err
	}
	followedAuthors := make(map[uint]bool, len(followed))
	for _, authorID := range followed {
		followedAuthors[authorID] = true
	}

	after := followCandidate{id: req.LatestID, timestamp: req.LatestTime}
	pageSize := req.Limit + 1
	seen := make(map[uint]int64)
	for {
		candidates, nextBoundary, err := ffs.readFollowCandidates(ctx, keys, after, pageSize)
		if err != nil {
			return ListFollowResponse{}, err
		}
		for len(candidates) > 0 {
			batchSize := min(len(candidates), pageSize-len(response.VideoList))
			ids := make([]uint, 0, batchSize)
			for _, candidate := range candidates[:batchSize] {
				if _, exists := seen[candidate.id]; !exists {
					seen[candidate.id] = candidate.timestamp
					ids = append(ids, candidate.id)
				}
			}
			candidates = candidates[batchSize:]
			if len(ids) == 0 {
				continue
			}
			videos, err := ffs.feedService.GetVideoByIDs(ctx, ids)
			if err != nil {
				return ListFollowResponse{}, err
			}
			videos = slices.DeleteFunc(videos, func(v *video.Video) bool { return !followedAuthors[v.AuthorID] })
			items, err := ffs.feedService.buildFeedVideosWithOutFilter(ctx, videos, viewerAccountID)
			if err != nil {
				return ListFollowResponse{}, err
			}
			for _, item := range items {
				if len(response.VideoList) == req.Limit {
					response.HasMore = true
					return response, nil
				}
				response.VideoList = append(response.VideoList, item)
				response.NextTime = seen[item.ID]
				response.NextID = item.ID
			}
		}
		if nextBoundary == 0 {
			return response, nil
		}
		after = followCandidate{timestamp: nextBoundary}
	}
}

func (ffs *FollowFeedService) readFollowCandidates(ctx context.Context, keys []string, after followCandidate, count int) ([]followCandidate, int64, error) {
	cacheCtx, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancel()
	maxScore := "+inf"
	if after.timestamp > 0 {
		maxScore = strconv.FormatInt(after.timestamp, 10)
		if after.id == 0 {
			maxScore = "(" + maxScore
		}
	}
	ranges, err := ffs.redisClient.BatchZRevRangeByScoreWithScores(cacheCtx, keys, maxScore, "-inf", int64(count))
	if err != nil {
		return nil, 0, err
	}

	// A full range may have omitted equal-score members. Complete the highest such
	// timestamp before sorting by numeric ID, and defer any older entries.
	var boundary int64
	for _, entries := range ranges {
		if len(entries) == count {
			boundary = max(boundary, int64(entries[len(entries)-1].Score))
		}
	}
	if boundary > 0 {
		var boundaryKeys []string
		var boundaryIndexes []int
		for i, entries := range ranges {
			if len(entries) == count && int64(entries[len(entries)-1].Score) == boundary {
				boundaryKeys = append(boundaryKeys, keys[i])
				boundaryIndexes = append(boundaryIndexes, i)
			}
		}
		boundaryScore := strconv.FormatInt(boundary, 10)
		ties, err := ffs.redisClient.BatchZRevRangeByScoreWithScores(cacheCtx, boundaryKeys, boundaryScore, boundaryScore, 0)
		if err != nil {
			return nil, 0, err
		}
		for i, index := range boundaryIndexes {
			entries := ranges[index]
			firstTie := len(entries) - 1
			for firstTie > 0 && int64(entries[firstTie-1].Score) == boundary {
				firstTie--
			}
			ranges[index] = append(entries[:firstTie], ties[i]...)
		}
	}

	var candidates []followCandidate
	for i, entries := range ranges {
		for _, entry := range entries {
			timestamp := int64(entry.Score)
			if timestamp < boundary {
				break
			}
			member, ok := entry.Member.(string)
			if !ok {
				return nil, 0, fmt.Errorf("%s 的视频 ID 类型异常：%T", keys[i], entry.Member)
			}
			id, err := strconv.ParseUint(member, 10, strconv.IntSize)
			if err != nil {
				return nil, 0, fmt.Errorf("解析 %s 的视频 ID %q：%w", keys[i], member, err)
			}
			if timestamp == after.timestamp && uint(id) >= after.id {
				continue
			}
			candidates = append(candidates, followCandidate{id: uint(id), timestamp: timestamp})
		}
	}
	slices.SortFunc(candidates, func(a, b followCandidate) int {
		return cmp.Or(cmp.Compare(b.timestamp, a.timestamp), cmp.Compare(b.id, a.id))
	})
	return candidates, boundary, nil
}

func (ffs *FollowFeedService) RecallFromInbox(ctx context.Context, viewerAccountID uint, limit uint, start, stop int64) (ListFollowResponse, error) {
	if ffs.policy.Mode == follow.ModePull {
		return ListFollowResponse{VideoList: []FeedVideoItem{}}, nil
	}
	cacheKey := ffs.redisClient.Key("feed:follow:%d:inbox", viewerAccountID)
	cacheCtx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	entries, err := ffs.redisClient.ZRangeWithScores(cacheCtx, cacheKey, start, stop)
	if err != nil {
		return ListFollowResponse{}, err
	}
	if len(entries) == 0 {
		return ListFollowResponse{VideoList: []FeedVideoItem{}}, nil
	}

	videoIDs := make([]uint, 0, len(entries))

	for _, entry := range entries {
		member, ok := entry.Member.(string)
		if !ok {
			return ListFollowResponse{}, fmt.Errorf("视频 ID 类型异常：%T", entry.Member)
		}

		id, err := strconv.ParseUint(member, 10, strconv.IntSize)
		if err != nil {
			return ListFollowResponse{}, fmt.Errorf("解析视频 ID %q：%w", member, err)
		}

		videoIDs = append(videoIDs, uint(id))
	}
	videos, err := ffs.feedService.GetVideoByIDs(ctx, videoIDs)
	if err != nil {
		return ListFollowResponse{}, err
	}
	feedvideos, err := ffs.feedService.buildFeedVideosWithOutFilter(ctx, videos, viewerAccountID)
	if err != nil {
		return ListFollowResponse{}, err
	}
	response := ListFollowResponse{VideoList: feedvideos, HasMore: uint(len(feedvideos)) > limit}
	if len(feedvideos) > 0 {
		last := feedvideos[len(feedvideos)-1]
		response.NextTime, response.NextID = last.CreateTime, last.ID
	}
	return response, nil
}

// RecallFromOutbox reads ranks start through stop from each eligible author's outbox.
func (ffs *FollowFeedService) RecallFromOutbox(ctx context.Context, viewerAccountID uint, limit uint, start, stop int64) (ListFollowResponse, error) {
	response := ListFollowResponse{VideoList: []FeedVideoItem{}}
	if limit == 0 || ffs.policy.Mode == follow.ModePush {
		return response, nil
	}

	followed, err := ffs.followService.GetMyFollowing(ctx, viewerAccountID)
	if err != nil {
		return ListFollowResponse{}, err
	}
	outboxKeys, err := ffs.followOutboxKeys(ctx, followed)
	if err != nil {
		return ListFollowResponse{}, err
	}
	if len(outboxKeys) == 0 {
		return response, nil
	}
	cacheCtx, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancel()
	outboxes, err := ffs.redisClient.BatchZRange(cacheCtx, outboxKeys, start, stop)
	if err != nil {
		return ListFollowResponse{}, err
	}

	var videoIDs []uint
	seen := make(map[uint]struct{})
	for i, outbox := range outboxes {
		for _, member := range outbox {
			id, err := strconv.ParseUint(member, 10, strconv.IntSize)
			if err != nil {
				return ListFollowResponse{}, fmt.Errorf("解析 %s 的视频 ID %q：%w", outboxKeys[i], member, err)
			}
			videoID := uint(id)
			if _, exists := seen[videoID]; !exists {
				seen[videoID] = struct{}{}
				videoIDs = append(videoIDs, videoID)
			}
		}
	}
	if len(videoIDs) == 0 {
		return response, nil
	}

	videos, err := ffs.feedService.GetVideoByIDs(ctx, videoIDs)
	if err != nil {
		return ListFollowResponse{}, err
	}
	items, err := ffs.feedService.buildFeedVideosWithOutFilter(ctx, videos, viewerAccountID)
	if err != nil {
		return ListFollowResponse{}, err
	}

	slices.SortFunc(items, func(a, b FeedVideoItem) int {
		return cmp.Or(cmp.Compare(b.CreateTime, a.CreateTime), cmp.Compare(b.ID, a.ID))
	})
	if uint(len(items)) > limit {
		response.HasMore = true
		items = items[:limit]
	}
	if len(items) > 0 {
		last := items[len(items)-1]
		response.NextTime, response.NextID = last.CreateTime, last.ID
	}
	response.VideoList = items
	return response, nil
}

func (ffs *FollowFeedService) followKeys(ctx context.Context, viewerID uint, followed []uint) ([]string, error) {
	outboxes, err := ffs.followOutboxKeys(ctx, followed)
	if err != nil || ffs.policy.Mode == follow.ModePull {
		return outboxes, err
	}
	inbox := ffs.redisClient.Key("feed:follow:%d:inbox", viewerID)
	return append([]string{inbox}, outboxes...), nil
}

func (ffs *FollowFeedService) followOutboxKeys(ctx context.Context, followed []uint) ([]string, error) {
	if len(followed) == 0 || ffs.policy.Mode == follow.ModePush {
		return nil, nil
	}
	if ffs.policy.Mode == follow.ModePull {
		keys := make([]string, len(followed))
		for i, authorID := range followed {
			keys[i] = ffs.redisClient.Key("feed:follow:%d:outbox", authorID)
		}
		return keys, nil
	}
	authorIDs := make([]any, len(followed))
	for i, authorID := range followed {
		authorIDs[i] = strconv.FormatUint(uint64(authorID), 10)
	}
	cacheCtx, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancel()
	readAuthorKey := ffs.redisClient.Key("feed:follow:read_author")
	readAuthors, err := ffs.redisClient.SetMembersExist(cacheCtx, readAuthorKey, authorIDs...)
	if err != nil {
		return nil, err
	}
	var outboxKeys []string
	for i, exists := range readAuthors {
		if exists {
			outboxKeys = append(outboxKeys, ffs.redisClient.Key("feed:follow:%d:outbox", followed[i]))
		}
	}
	return outboxKeys, nil
}
