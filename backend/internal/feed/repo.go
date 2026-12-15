package feed

import (
	"context"
	"feedsys/internal/video"
	"time"

	"gorm.io/gorm"
)

type FeedRepository struct {
	db *gorm.DB
}

func NewFeedRepository(db *gorm.DB) *FeedRepository {
	return &FeedRepository{db: db}
}

func (repo *FeedRepository) ListLatest(ctx context.Context, limit int, latestBefore time.Time) ([]*video.Video, error) {
	var videos []*video.Video
	query := repo.db.WithContext(ctx).Model(&video.Video{}).
		Order("create_time DESC")
	if !latestBefore.IsZero() {
		query = query.Where("create_time < ?", latestBefore)
	}
	if err := query.Limit(limit).Find(&videos).Error; err != nil {
		return nil, err
	}
	return videos, nil
}

func (repo *FeedRepository) GetByIDs(ctx context.Context, ids ...any) ([]*video.Video, error) {
	var videos []*video.Video
	if len(ids) == 0 {
		return videos, nil
	}
	if err := repo.db.WithContext(ctx).Model(&video.Video{}).
		Where("id IN ?", ids).Find(&videos).Error; err != nil {
		return nil, err
	}
	return videos, nil
}

func (repo *FeedRepository) watchedVideos(ctx context.Context, userID uint, ids []uint) ([]bool, error) {
	var watched []uint
	err := repo.db.WithContext(ctx).Table("userhistories").
		Where("user_id = ? AND video_id IN ?", userID, ids).
		Distinct("video_id").Pluck("video_id", &watched).Error
	if err != nil {
		return nil, err
	}
	seen := make(map[uint]bool, len(watched))
	for _, id := range watched {
		seen[id] = true
	}
	result := make([]bool, len(ids))
	for i, id := range ids {
		result[i] = seen[id]
	}
	return result, nil
}
