package feed

import (
	"context"
	"encoding/json"
	apierror "feedsys/internal/errors"
	rediscache "feedsys/internal/infra/redis"
	"feedsys/internal/video"
	"sync"
	"time"

	"github.com/patrickmn/go-cache"
	"golang.org/x/sync/singleflight"
)

type FeedService struct {
	repo         *FeedRepository
	rediscache   *rediscache.Client
	localcache   *cache.Cache
	cacheTTL     time.Duration
	requestGroup singleflight.Group
}

type CachedFeedData struct {
	PublicVideos []video.Video `json:"public_videos"`
}

func NewFeedService(repo *FeedRepository, rediscache *rediscache.Client) *FeedService {
	return &FeedService{repo: repo, rediscache: rediscache, localcache: cache.New(3*time.Second, 5*time.Second), cacheTTL: 24 * time.Hour}
}

func BuildOrdered(videoMap map[uint]*video.Video, videoIds []uint) []*video.Video {
	videos := make([]*video.Video, 0, len(videoIds))
	for _, id := range videoIds {
		if item := videoMap[id]; item != nil {
			videos = append(videos, item)
		}
	}
	return videos
}

func (f *FeedService) GetVideoByIDs(ctx context.Context, videoIDs []uint) ([]*video.Video, error) {
	if len(videoIDs) == 0 {
		return []*video.Video{}, apierror.InvalidArgument("请至少提供一个视频 ID。")
	}
	videoMap := make(map[uint]*video.Video)
	var missL1 []uint
	for _, v_id := range videoIDs {
		cache_key := f.rediscache.Key("video:entity:%d", v_id)
		if f.localcache != nil {
			if v, found := f.localcache.Get(cache_key); found {
				if data, ok := v.(video.Video); ok {
					videoMap[v_id] = &data
					continue
				}
			}
		}
		missL1 = append(missL1, v_id)
	}

	if len(missL1) == 0 {
		return BuildOrdered(videoMap, videoIDs), nil
	}

	var missL2 []uint
	var cache_keys []string
	for _, v_id := range missL1 {
		cache_keys = append(cache_keys, f.rediscache.Key("video:entity:%d", v_id))
	}
	cacheCtx, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	values, err := f.rediscache.MGet(cacheCtx, cache_keys...)
	cancel()
	if err == nil {
		for i, value := range values {
			if str, ok := value.(string); ok {
				var v video.Video
				err := json.Unmarshal([]byte(str), &v)
				if err == nil {
					videoMap[missL1[i]] = &v
					if f.localcache != nil {
						f.localcache.Set(cache_keys[i], &v, 5*time.Second)
					} //存入L1缓存
					continue
				}
			}
			missL2 = append(missL2, missL1[i])
		}
	} else {
		missL2 = missL1
	}
	if len(missL2) == 0 {
		return BuildOrdered(videoMap, videoIDs), nil
	}

	//L3:MySQL
	var wg sync.WaitGroup
	var mu sync.Mutex

	for _, id := range missL2 {
		wg.Add(1)
		go func(videoID uint) {
			defer wg.Done()
			sdkey := f.rediscache.Key("sf:entity:%d", videoID)
			v, err, _ := f.requestGroup.Do(sdkey, func() (any, error) {
				videoList, err := f.repo.GetByIDs(ctx, videoID)
				if err != nil {
					return nil, err
				}
				if len(videoList) == 0 {
					return nil, nil
				}
				safeCopy := *videoList[0]
				cacheKey := f.rediscache.Key("video:entity:%d", safeCopy.ID)
				if b, err := json.Marshal(safeCopy); err == nil {
					go func(key string, b []byte) {
						setCtx, setCancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
						defer setCancel()
						f.rediscache.SetBytes(setCtx, key, b, time.Hour)
					}(cacheKey, b)
				}
				return videoList[0], nil
			})
			if err == nil && v != nil {
				safeCopy := *(v.(*video.Video))
				mu.Lock()
				videoMap[id] = &safeCopy
				mu.Unlock()
				f.localcache.Set(f.rediscache.Key("video:entity:%d", safeCopy.ID), safeCopy, 5*time.Second)
			}
		}(id)

	}
	wg.Wait()
	return BuildOrdered(videoMap, videoIDs), nil
}

func (f *FeedService) buildFeedVideos(ctx context.Context, videos []*video.Video, viewerAccountID uint) ([]FeedVideoItem, error) {
	feedVideos := make([]FeedVideoItem, 0, len(videos))
	var watched []bool
	if viewerAccountID != 0 {
		ids := make([]uint, len(videos))
		for i, v := range videos {
			ids[i] = v.ID
		}
		var err error
		watched, err = f.rediscache.BatchBloomCheck(ctx, viewerAccountID, ids)
		if err != nil {
			return feedVideos, err
		}
	}
	for i, v := range videos {
		if watched != nil && watched[i] {
			continue
		}
		feedVideos = append(feedVideos, toFeedVideoItem(v))
	}
	return feedVideos, nil
}

func toFeedVideoItem(v *video.Video) FeedVideoItem {
	return FeedVideoItem{
		ID: v.ID,
		Author: FeedAuthor{
			ID:       v.AuthorID,
			Username: v.Username,
		},
		Title:         v.Title,
		Description:   v.Description,
		PlayURL:       v.PlayURL,
		CoverURL:      v.CoverURL,
		CreateTime:    v.CreateTime.UnixMilli(),
		LikeCounts:    v.LikeCounts,
		CommentCounts: v.CommentCounts,
	}
}

func (f *FeedService) buildFeedVideosWithOutFilter(ctx context.Context, videos []*video.Video, viewerAccountID uint) ([]FeedVideoItem, error) {
	feedVideos := make([]FeedVideoItem, 0, len(videos))
	// var watched []bool
	// if viewerAccountID != 0 {
	// 	ids := make([]uint, len(videos))
	// 	for i, v := range videos {
	// 		ids[i] = v.ID
	// 	}
	// 	var err error
	// 	watched, err = f.rediscache.BatchBloomCheck(ctx, viewerAccountID, ids)
	// 	if err != nil {
	// 		return feedVideos, err
	// 	}
	// }
	for _, v := range videos {
		// if watched != nil && watched[i] {
		// 	continue
		// }
		feedVideos = append(feedVideos, toFeedVideoItem(v))
	}
	return feedVideos, nil
}
