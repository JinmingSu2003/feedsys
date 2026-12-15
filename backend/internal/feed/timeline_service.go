package feed

import (
	"context"
	"feedsys/internal/video"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

func (f *FeedService) ListLatestfromDB(ctx context.Context, limit int, latestBefore time.Time, viewerAccountID uint) (ListLatestResponse, error) {
	v, err := f.repo.ListLatest(ctx, limit, latestBefore)
	if err != nil {
		return ListLatestResponse{}, err
	}
	feedvideos, err := f.buildFeedVideosWithOutFilter(ctx, v, viewerAccountID)
	if err != nil {
		return ListLatestResponse{}, err
	}
	var nextTime int64
	if len(v) > 0 {
		nextTime = v[len(v)-1].CreateTime.UnixMilli()
	}
	hasMore := len(feedvideos) == limit
	return ListLatestResponse{
		VideoList: feedvideos,
		NextTime:  nextTime,
		HasMore:   hasMore,
	}, nil

}
func (f *FeedService) ListLatest(ctx context.Context, limit int, latestBefore time.Time, viewerAccountID uint) (ListLatestResponse, error) {
	if f.rediscache == nil {
		return f.ListLatestfromDB(ctx, limit, latestBefore, viewerAccountID)
	}
	timelineKey := f.rediscache.Key("feed:global_timeline")
	z, err := f.rediscache.ZRangeWithScores(ctx, timelineKey, 0, 0)
	if err != nil {
		return f.ListLatestfromDB(ctx, limit, latestBefore, viewerAccountID)
	}
	// Older workers wrote Unix seconds, while Feed cursors use Unix milliseconds.
	const minMillisecondScore = 100_000_000_000
	legacyScores := len(z) > 0 && z[0].Score < minMillisecondScore
	if len(z) == 0 || legacyScores {
		sfKey := f.rediscache.Key("sf:fallback:global_timeline_rebuild")

		v, err, _ := f.requestGroup.Do(sfKey, func() (interface{}, error) {
			// 无视游标，直接去 MySQL 捞最新的 1000 条
			dbVideos, err := f.repo.ListLatest(ctx, 1000, time.Time{})
			if err != nil {
				return nil, err
			}
			if len(dbVideos) == 0 {
				return "EMPTY_DB", nil // 防无限递归
			}

			// 重建 ZSET
			bgCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			var zElements []redis.Z
			for _, vid := range dbVideos {
				zElements = append(zElements, redis.Z{
					Score:  float64(vid.CreateTime.UnixMilli()),
					Member: fmt.Sprintf("%d", vid.ID),
				})
			}
			if err := f.rediscache.ZAdd(bgCtx, timelineKey, zElements...); err != nil {
				return nil, err
			}
			if legacyScores {
				maxLegacyScore := fmt.Sprintf("(%d", minMillisecondScore)
				if err := f.rediscache.ZRemRangeByScore(bgCtx, timelineKey, "-inf", maxLegacyScore); err != nil {
					return nil, err
				}
			}
			return "SUCCESS", nil
		})

		if err != nil {
			return f.ListLatestfromDB(ctx, limit, latestBefore, viewerAccountID)
		}
		if v == "EMPTY_DB" {
			return ListLatestResponse{HasMore: false}, nil
		}

		// 让所有被阻塞的请求重新查一遍
		return f.ListLatest(ctx, limit, latestBefore, viewerAccountID)

	}
	watermark := int64(z[0].Score)    //redis中最早时间
	reqTime := time.Now().UnixMilli() //现在时间
	if !latestBefore.IsZero() {
		reqTime = latestBefore.UnixMilli()
	}
	var basevideos []*video.Video
	if reqTime <= watermark {
		//去数据库查询
		sfKey := f.rediscache.Key("sf:cold:listLatest:%d:%d", limit, reqTime)
		v, err, _ := f.requestGroup.Do(sfKey, func() (any, error) {
			return f.repo.ListLatest(ctx, limit, latestBefore)
		})
		if err != nil {
			return ListLatestResponse{}, err
		}
		basevideos = v.([]*video.Video)
	} else {
		// 热数据直接查redis
		maxScore := "+inf"
		if !latestBefore.IsZero() {
			maxScore = fmt.Sprintf("%d", reqTime-1) // 防重复
		}

		videoIDsStr, err := f.rediscache.ZRevRangeByScore(ctx, f.rediscache.Key("feed:global_timeline"), maxScore, "-inf", 0, int64(limit))
		if err != nil {
			return ListLatestResponse{}, err
		}

		var videoIDs []uint
		for _, idStr := range videoIDsStr {
			if id, err := strconv.ParseUint(idStr, 10, 64); err == nil {
				videoIDs = append(videoIDs, uint(id))
			}
		}

		if len(videoIDs) > 0 {
			basevideos, err = f.GetVideoByIDs(ctx, videoIDs)
			if err != nil {
				return ListLatestResponse{}, err
			}
		}

		// 刚好击穿了冷热边界
		if len(basevideos) < limit {
			remainLimit := limit - len(basevideos) // 计算还差几个

			var coldCursor time.Time
			if len(basevideos) > 0 {
				coldCursor = basevideos[len(basevideos)-1].CreateTime
			} else {
				coldCursor = latestBefore
			}

			sfKey := f.rediscache.Key("sf:stitch:listLatest:%d:%d", remainLimit, coldCursor.UnixMilli())
			v, err, _ := f.requestGroup.Do(sfKey, func() (interface{}, error) {
				return f.repo.ListLatest(ctx, remainLimit, coldCursor)
			})

			if err == nil {
				coldVideos := v.([]*video.Video)
				basevideos = append(basevideos, coldVideos...)
			}
		}

	}
	var nextTime int64
	if len(basevideos) > 0 {
		nextTime = int64(basevideos[len(basevideos)-1].CreateTime.UnixMilli())
	}
	hasMore := len(basevideos) == limit
	feedVideos, err := f.buildFeedVideosWithOutFilter(ctx, basevideos, viewerAccountID)
	if err != nil {
		return ListLatestResponse{}, err
	}
	return ListLatestResponse{
		VideoList: feedVideos,
		NextTime:  int64(nextTime),
		HasMore:   hasMore,
	}, nil

}
