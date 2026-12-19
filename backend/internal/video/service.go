package video

import (
	"context"
	"encoding/json"
	"errors"
	apierror "feedsys/internal/errors"
	rediscache "feedsys/internal/infra/redis"
	"strings"
	"time"

	"gorm.io/gorm"
)

type VideoService struct {
	repo     *VideoRepository
	cache    *rediscache.Client
	cacheTTL time.Duration
}

func NewVideoService(repo *VideoRepository, cache *rediscache.Client) *VideoService {
	return &VideoService{repo: repo, cache: cache, cacheTTL: 5 * time.Minute}
}

func (vr *VideoService) Publish(ctx context.Context, video *Video) error {
	if video == nil {
		return apierror.InvalidArgument("请提供视频信息。")
	}
	video.Title = strings.TrimSpace(video.Title)
	video.PlayURL = strings.TrimSpace(video.PlayURL)
	video.CoverURL = strings.TrimSpace(video.CoverURL)

	if video.Title == "" {
		return apierror.InvalidArgument("视频标题不能为空。")
	}
	if video.PlayURL == "" {
		return apierror.InvalidArgument("视频播放地址不能为空。")
	}
	if video.CoverURL == "" {
		return apierror.InvalidArgument("视频封面地址不能为空。")
	}

	err := vr.repo.db.WithContext(ctx).Transaction(
		func(tx *gorm.DB) error {
			if err := tx.Create(video).Error; err != nil {
				return err
			}
			msg := OutboxMsg{
				VideoID:    video.ID,
				EventType:  "video_published",
				Status:     "pending",
				CreateTime: video.CreateTime,
			}
			if err := tx.Create(&msg).Error; err != nil {
				return err
			}
			return nil
		})
	// if err != nil {
	// 	return err
	// }

	// if vr.cache != nil {
	// 	cacheCtx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	// 	defer cancel()

	// 	if err := vr.cache.ZAdd(
	// 		cacheCtx,
	// 		vr.cache.Key("feed:global_timeline"),
	// 		redis.Z{
	// 			Member: strconv.FormatUint(uint64(video.ID), 10),
	// 			Score:  float64(video.CreateTime.UnixMilli()),
	// 		},
	// 	); err != nil {
	// 		log.Printf("failed to update global timeline for video %d: %v", video.ID, err)
	// 	}
	// }

	// return nil
	return err
}

func (vs *VideoService) Delete(ctx context.Context, id uint, authorID uint) error {
	video, err := vs.repo.GetByID(ctx, id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return apierror.ErrVideoNotFound
	}
	if err != nil {
		return err
	}
	if video == nil {
		return apierror.ErrVideoNotFound
	}
	if video.AuthorID != authorID {
		return apierror.ErrDeleteVideo
	}
	if err := vs.repo.DeleteVideo(ctx, id); err != nil {
		return err
	}
	if vs.cache != nil {
		cacheKey := vs.cache.Key("video:entity:%d", id)
		err := vs.cache.Del(context.Background(), cacheKey)
		if err != nil {
			return err
		}
	}
	return nil
}

func (vs *VideoService) ListByAuthorID(ctx context.Context, authorID uint) ([]Video, error) {
	videos, err := vs.repo.ListByAuthorID(ctx, int64(authorID))
	if err != nil {
		return nil, err
	}
	return videos, nil
}

func (vs *VideoService) GetCommentCount(ctx context.Context, id uint) (uint64, error) {
	var result Video
	err := vs.repo.db.WithContext(ctx).Select("comment_counts").First(&result, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, apierror.ErrVideoNotFound
	}
	return result.CommentCounts, err
}

func (vs *VideoService) GetDetail(ctx context.Context, id uint) (*Video, error) {
	cacheKey := vs.cache.Key("video:detail:id=%d", id)

	getCached := func() (*Video, bool) {
		opCtx, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
		defer cancel()

		b, err := vs.cache.GetBytes(opCtx, cacheKey)
		if err != nil {
			return nil, false
		}
		var cached Video
		if err := json.Unmarshal(b, &cached); err != nil {
			return nil, false
		}
		return &cached, true
	}

	setCached := func(video *Video) {
		b, err := json.Marshal(video)
		if err != nil {
			return
		}
		opCtx, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
		defer cancel()
		_ = vs.cache.SetBytes(opCtx, cacheKey, b, vs.cacheTTL)
	}

	if vs.cache != nil {
		if v, ok := getCached(); ok {
			return v, nil
		}

		opCtx, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
		b, err := vs.cache.GetBytes(opCtx, cacheKey)
		cancel()
		if err == nil {
			var cached Video
			if err := json.Unmarshal(b, &cached); err == nil {
				return &cached, nil
			}
		} else if rediscache.IsMiss(err) {
			lockKey := "lock:" + cacheKey

			lockCtx, lockCancel := context.WithTimeout(ctx, 50*time.Millisecond)
			token, locked, lockErr := vs.cache.Lock(lockCtx, lockKey, 2*time.Second)
			lockCancel()

			if lockErr == nil && locked {
				defer func() { _ = vs.cache.Unlock(context.Background(), lockKey, token) }()

				if v, ok := getCached(); ok {
					return v, nil
				}

				video, err := vs.repo.GetByID(ctx, id)
				if err != nil {
					return nil, err
				}
				setCached(video)
				return video, nil
			}

			// 没拿到锁：等待别人回填缓存
			for i := 0; i < 5; i++ {
				select {
				case <-ctx.Done():
					return nil, ctx.Err()
				case <-time.After(20 * time.Millisecond):
				}
				if v, ok := getCached(); ok {
					return v, nil
				}
			}
		}
	}

	video, err := vs.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if vs.cache != nil {
		setCached(video)
	}
	return video, nil
}
