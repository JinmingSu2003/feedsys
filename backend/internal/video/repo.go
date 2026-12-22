package video

import (
	"context"
	"errors"
	apierror "feedsys/internal/errors"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type VideoRepository struct {
	db *gorm.DB
}

func NewVideoRepository(db *gorm.DB) *VideoRepository {
	return &VideoRepository{db: db}
}

func (vr *VideoRepository) CreateVideo(ctx context.Context, v *Video) error {
	return vr.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(v).Error; err != nil {
			return err
		}
		return tx.Create(&OutboxMsg{
			VideoID: v.ID, AuthorID: v.AuthorID, EventType: EventPublish,
			Status: OutboxPending, CreateTime: v.CreateTime,
		}).Error
	})
}

func (vr *VideoRepository) DeleteVideo(ctx context.Context, id, authorID uint) error {
	return vr.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var v Video
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Select("id", "author_id").First(&v, id).Error; err != nil {
			return err
		}
		if v.AuthorID != authorID {
			return apierror.ErrDeleteVideo
		}
		if err := tx.Delete(&v).Error; err != nil {
			return err
		}
		// 让 GORM 写入删除时间，不能复用视频的发布时间。
		return tx.Create(&OutboxMsg{
			VideoID: v.ID, AuthorID: v.AuthorID, EventType: EventDelete,
			Status: OutboxPending,
		}).Error
	})
}

// 消息重投或摘要计算期间视频被删除时，不覆盖现有摘要，也不重新创建视频。
func (vr *VideoRepository) SetSummaryIfEmpty(ctx context.Context, id uint, summary string) error {
	return vr.db.WithContext(ctx).Model(&Video{}).
		Where("id = ? AND (ai_summary IS NULL OR ai_summary = '')", id).
		UpdateColumn("ai_summary", summary).Error
}

type AuthorWorks struct {
	Videos     []Video `gorm:"-" json:"videos"`
	VideoCount int64   `json:"video_count"`
	TotalLikes uint64  `json:"total_likes"`
}

func (vr *VideoRepository) ListByAuthorID(ctx context.Context, authorID uint) (AuthorWorks, error) {
	var works AuthorWorks
	query := vr.db.WithContext(ctx).Model(&Video{}).Where("author_id = ?", authorID).Session(&gorm.Session{})
	// Profile totals include older videos outside the displayed list.
	if err := query.Select("COUNT(*) AS video_count, COALESCE(SUM(like_counts), 0) AS total_likes").Scan(&works).Error; err != nil {
		return AuthorWorks{}, err
	}
	err := query.Order("create_time desc, id desc").Limit(200).Find(&works.Videos).Error
	return works, err
}

func (vr *VideoRepository) GetByID(ctx context.Context, id uint) (*Video, error) {
	var video Video
	if err := vr.db.WithContext(ctx).First(&video, id).Error; err != nil {
		return (*Video)(nil), err
	}
	return &video, nil
}

func (vr *VideoRepository) IsExist(ctx context.Context, id uint) (bool, error) {
	var video Video
	if err := vr.db.WithContext(ctx).First(&video, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func (vr *VideoRepository) CountByAuthor(ctx context.Context, authorID uint) (int64, error) {
	var count int64
	if err := vr.db.WithContext(ctx).Model(&Video{}).Where("author_id = ?", authorID).Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}

func (vr *VideoRepository) ChangeLikesCount(ctx context.Context, id uint, change int64) error {

	if err := vr.db.WithContext(ctx).Model(&Video{}).
		Where("id = ?", id).
		UpdateColumn("like_counts", gorm.Expr("GREATEST(CAST(like_counts AS DECIMAL(20, 0)) + ?, 0)", change)).Error; err != nil {
		return err
	}
	return nil
}
