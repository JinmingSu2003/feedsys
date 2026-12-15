package history

import (
	"context"
	apierror "feedsys/internal/errors"
	"feedsys/internal/video"

	"gorm.io/gorm"
)

type HistoryRepo struct {
	db *gorm.DB
}

func NewHistoryRepo(db *gorm.DB) *HistoryRepo {
	return &HistoryRepo{db: db}
}

func (hr *HistoryRepo) AddVideoHistory(ctx context.Context, user_id uint, video_id uint) error {
	if user_id <= 0 || video_id <= 0 {
		return apierror.InvalidArgument("user_id 和 video_id 必须大于 0。")
	}
	err := hr.db.WithContext(ctx).Create(&Userhistory{UserID: user_id, VideoID: video_id}).Error
	if err != nil {
		return err
	}
	return nil
}

func (hr *HistoryRepo) AddVideosHistory(ctx context.Context, userID uint, watches []VideoWatch) error {
	if userID == 0 {
		return apierror.InvalidArgument("user_id 必须大于 0。")
	}
	if len(watches) == 0 {
		return nil
	}

	histories := make([]Userhistory, len(watches))
	for i, watch := range watches {
		if watch.VideoID == 0 || watch.WatchTime.IsZero() {
			return apierror.InvalidArgument("请提供有效的 video_id 和 watch_time。")
		}
		histories[i] = Userhistory{UserID: userID, VideoID: watch.VideoID, WatchTime: watch.WatchTime}
	}

	return hr.db.WithContext(ctx).CreateInBatches(&histories, 1000).Error
}

func (hr *HistoryRepo) GetAllHistory(ctx context.Context, user_id uint) []Userhistory {
	var history []Userhistory
	err := hr.db.WithContext(ctx).Where("user_id=?", user_id).Find(&history).Error
	if err != nil {
		return []Userhistory{}
	}
	return history
}

func (hr *HistoryRepo) latestWatchTimes(ctx context.Context, userID uint) *gorm.DB {
	return hr.db.WithContext(ctx).Model(&Userhistory{}).
		Select("video_id, MAX(watch_time) AS watch_time").
		Where("user_id = ?", userID).
		Group("video_id")
}

// listLatestHistory returns one row per video, ordered by its latest watch time.
func (hr *HistoryRepo) listLatestHistory(ctx context.Context, userID uint, limit int) ([]Userhistory, error) {
	var histories []Userhistory
	query := hr.db.WithContext(ctx).Table("(?) AS recent_history", hr.latestWatchTimes(ctx, userID)).
		Order("watch_time DESC, video_id DESC")
	if limit > 0 {
		query = query.Limit(limit)
	}
	err := query.Find(&histories).Error
	return histories, err
}

func (hr *HistoryRepo) listWatchedVideos(ctx context.Context, userID uint) ([]video.Video, error) {
	videos := make([]video.Video, 0)
	err := hr.db.WithContext(ctx).Model(&video.Video{}).
		Select("videos.*").
		Joins("JOIN (?) AS recent_history ON recent_history.video_id = videos.id", hr.latestWatchTimes(ctx, userID)).
		Order("recent_history.watch_time DESC, recent_history.video_id DESC").
		Find(&videos).Error
	return videos, err
}
