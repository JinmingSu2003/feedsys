package feed

import (
	"context"
	redis_cache "feedsys/internal/infra/redis"
	"feedsys/internal/video"
	"strconv"
	"time"
)

type PopularityService struct {
	db    *FeedRepository
	cache *redis_cache.Client
}

func NewPopularityService(db *FeedRepository, cache *redis_cache.Client) *PopularityService {
	return &PopularityService{db: db, cache: cache}
}

func (ps *PopularityService) ChangePopularity(ctx context.Context, delta int64, videoID uint) error {
	cacheCtx, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancel()
	cacheKey := ps.cache.Key("feed:popularity_line")
	return ps.cache.ZincrBy(cacheCtx, cacheKey, strconv.FormatUint(uint64(videoID), 10), float64(delta))
}

func (ps *PopularityService) DeletePopularity(ctx context.Context, videoID uint) error {
	cacheCtx, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancel()
	cacheKey := ps.cache.Key("feed:popularity_line")
	return ps.cache.ZRem(cacheCtx, cacheKey, strconv.FormatUint(uint64(videoID), 10))
}

const popularityBatchSize = 50

func (ps *PopularityService) ListPopularityVideos(ctx context.Context, userID uint, limit uint) (*ListPopularityResponse, error) {
	return ps.listPopularityVideos(ctx, userID, limit, 0)
}

func (ps *PopularityService) listPopularityVideos(ctx context.Context, userID, limit uint, offset int64) (*ListPopularityResponse, error) {
	resp := &ListPopularityResponse{VideoList: []FeedVideoItem{}}
	if limit == 0 {
		return resp, nil
	}
	const maxBatches = 10
	key := ps.cache.Key("feed:popularity_line")
	exposedKey := ps.cache.Key("feed:recent_exposed:usr%d", userID)
	cursorKey := ps.cache.Key("feed:popular:cursor:%d", userID)
	seen := make(map[uint]bool)
	var cur int64
	if userID == 0 {
		cur = offset
	}
	scannedTail := false
	for batch := 0; batch < maxBatches; batch++ {
		// 每次先看榜首。排名会变化，后续位置只用于减少重复扫描。
		if batch == 1 && userID != 0 {
			scannedTail = true
			cacheCtx, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
			raw, err := ps.cache.GetBytes(cacheCtx, cursorKey)
			cancel()
			if err == nil {
				if start, err := strconv.ParseInt(string(raw), 10, 32); err == nil && start > cur {
					cur = start
				}
			}
		}
		// 游客没有曝光集合，按实际扫描的排名推进，不跳过未下发的候选。
		size := popularityBatchSize
		if userID == 0 {
			size = int(min(uint(size), limit-uint(len(resp.VideoList))))
		}
		ids, end, err := ps.popularCandidates(ctx, key, exposedKey, userID, cur, int64(size), seen)
		if err != nil {
			return nil, err
		}
		for len(ids) > 0 && uint(len(resp.VideoList)) < limit {
			n := min(uint(len(ids)), limit-uint(len(resp.VideoList)))
			items, err := ps.popularItems(ctx, ids[:n], userID, exposedKey)
			if err != nil {
				return nil, err
			}
			resp.VideoList = append(resp.VideoList, items...)
			ids = ids[n:]
		}
		resp.HasMore = !end || len(ids) > 0
		if len(ids) == 0 {
			cur += int64(size)
			if end {
				cur = 0
			}
		}
		if end || uint(len(resp.VideoList)) == limit {
			break
		}
	}
	if userID == 0 && resp.HasMore {
		resp.NextOffset = cur
	}
	if scannedTail {
		cacheCtx, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
		defer cancel()
		_ = ps.cache.SetBytes(cacheCtx, cursorKey, []byte(strconv.FormatInt(cur, 10)), 5*time.Minute)
	}
	return resp, nil
}

func (ps *PopularityService) popularCandidates(ctx context.Context, key, exposedKey string, userID uint, cur, size int64, seen map[uint]bool) ([]uint, bool, error) {
	cacheCtx, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancel()
	members, err := ps.cache.ZRevRange(cacheCtx, key, cur, cur+size)
	if err != nil {
		return nil, false, err
	}
	end := int64(len(members)) <= size
	if !end {
		members = members[:size]
	}
	ids := make([]uint, 0, len(members))
	args := make([]any, 0, len(members))
	for _, member := range members {
		id, err := strconv.ParseUint(member, 10, strconv.IntSize)
		if err != nil || id == 0 || seen[uint(id)] {
			continue
		}
		seen[uint(id)] = true
		ids = append(ids, uint(id))
		args = append(args, uint(id))
	}
	if userID == 0 || len(ids) == 0 {
		return ids, end, nil
	}
	exposed, err := ps.cache.SetMembersExist(cacheCtx, exposedKey, args...)
	if err != nil {
		return nil, false, err
	}
	fresh := ids[:0]
	for i, id := range ids {
		if !exposed[i] {
			fresh = append(fresh, id)
		}
	}
	watched, err := ps.cache.BatchBloomCheck(cacheCtx, userID, fresh)
	if err != nil {
		// 新用户可能尚未创建过滤器，按候选 ID 查询观看记录。
		watched, err = ps.db.watchedVideos(ctx, userID, fresh)
		if err != nil {
			return nil, false, err
		}
	}
	ids = fresh[:0]
	for i, id := range fresh {
		if !watched[i] {
			ids = append(ids, id)
		}
	}
	return ids, end, nil
}

func (ps *PopularityService) popularItems(ctx context.Context, ids []uint, userID uint, exposedKey string) ([]FeedVideoItem, error) {
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	videos, err := ps.db.GetByIDs(ctx, args...)
	if err != nil || len(videos) == 0 {
		return nil, err
	}
	byID := make(map[uint]*video.Video, len(videos))
	for _, v := range videos {
		byID[v.ID] = v
	}
	ordered := BuildOrdered(byID, ids)
	var claimed []int64
	if userID != 0 {
		args = args[:0]
		for _, v := range ordered {
			args = append(args, v.ID)
		}
		cacheCtx, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
		defer cancel()
		claimed, err = ps.cache.ClaimSetMembers(cacheCtx, exposedKey, 30*time.Minute, args...)
		if err != nil {
			return nil, err
		}
	}
	items := make([]FeedVideoItem, 0, len(ordered))
	for i, v := range ordered {
		if userID == 0 || claimed[i] == 1 {
			items = append(items, toFeedVideoItem(v))
		}
	}
	return items, nil
}
