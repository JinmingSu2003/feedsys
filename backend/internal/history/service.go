package history

import (
	"context"
	rediscache "feedsys/internal/infra/redis"
	"feedsys/internal/video"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	historyCacheKey     = "video:history:%d"
	historyCacheLimit   = 200
	historyCacheTimeout = 50 * time.Millisecond
	historyCacheTTL     = 5 * time.Minute
)

type HistoryService struct {
	repo  *HistoryRepo
	cache *rediscache.Client
}

func NewHistoryService(repo *HistoryRepo, cache *rediscache.Client) *HistoryService {
	return &HistoryService{repo: repo, cache: cache}
}

func (hs *HistoryService) AddVideosHistory(ctx context.Context, userID uint, watches []VideoWatch) error {
	if err := hs.repo.AddVideosHistory(ctx, userID, watches); err != nil {
		return err
	}
	if hs.cache == nil || len(watches) == 0 {
		return nil
	}

	//创建布隆过滤器 并加入到过滤器
	if err := hs.cache.BloomReserve(ctx, userID, 0.01, 100_000); err != nil {
		return err
	}
	for _, v := range watches {
		_, err := hs.cache.BloomAdd(ctx, userID, v.VideoID)
		if err != nil {
			return err
		}
	}

	// MySQL already committed. Refresh a complete recent window even on a cold cache.
	cacheKey := hs.cache.Key(historyCacheKey, userID)
	cacheCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), historyCacheTimeout)
	histories, err := hs.repo.listLatestHistory(cacheCtx, userID, historyCacheLimit)
	if err == nil {
		err = hs.cacheHistory(cacheCtx, cacheKey, histories)
	}
	cancel()
	if err != nil {
		invalidateCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), historyCacheTimeout)
		defer cancel()
		_ = hs.cache.Del(invalidateCtx, cacheKey)
	}
	return nil
}

func (hs *HistoryService) GetAllHistory(ctx context.Context, userID uint) ([]uint, bool) {
	if userID == 0 {
		return nil, false
	}

	var cacheKey string
	var cacheMiss bool
	if hs.cache != nil {
		cacheKey = hs.cache.Key(historyCacheKey, userID)
		cacheCtx, cancel := context.WithTimeout(ctx, historyCacheTimeout)
		members, err := hs.cache.ZRevRange(cacheCtx, cacheKey, 0, historyCacheLimit-1)
		cancel()
		cacheMiss = err == nil && len(members) == 0
		if err == nil && len(members) > 0 && len(members) < historyCacheLimit {
			videoIDs := make([]uint, 0, len(members))
			for _, member := range members {
				videoID, err := strconv.ParseUint(member, 10, strconv.IntSize)
				if err != nil || videoID == 0 {
					break
				}
				videoIDs = append(videoIDs, uint(videoID))
			}
			if len(videoIDs) == len(members) {
				return videoIDs, true
			}
		}
	}

	histories, err := hs.repo.listLatestHistory(ctx, userID, 0)
	if err != nil {
		return nil, false
	}
	if cacheMiss {
		cacheCtx, cancel := context.WithTimeout(ctx, historyCacheTimeout)
		defer cancel()
		_ = hs.cacheHistory(cacheCtx, cacheKey, histories[:min(len(histories), historyCacheLimit)])
	}
	videoIDs := make([]uint, len(histories))
	for i, history := range histories {
		videoIDs[i] = history.VideoID
	}
	return videoIDs, true
}

func (hs *HistoryService) ListWatchedVideos(ctx context.Context, userID uint) ([]video.Video, error) {
	return hs.repo.listWatchedVideos(ctx, userID)
}

func (hs *HistoryService) cacheHistory(ctx context.Context, key string, histories []Userhistory) error {
	members := make([]redis.Z, len(histories))
	for i, history := range histories {
		members[i] = redis.Z{
			Score:  float64(history.WatchTime.UnixMicro()),
			Member: fmt.Sprintf("%020d", history.VideoID), // Match MySQL's numeric order when watch times tie.
		}
	}
	return hs.cache.ZAddAndTrim(ctx, key, historyCacheLimit, historyCacheTTL, members...)
}
