package comment

import (
	"context"
	apierror "feedsys/internal/errors"
	"feedsys/internal/infra/redis"
	"feedsys/internal/video"
	"log"
	"slices"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type CommentRepository struct {
	db    *gorm.DB
	cache *redis.Client
}

func NewCommentRepository(db *gorm.DB, cache *redis.Client) *CommentRepository {
	return &CommentRepository{db: db, cache: cache}
}

//	func (r *CommentRepository) CreateComment(ctx context.Context, comment *Comment) error {
//		if comment.ParentID != 0 {
//			is_exist, err := r.IsExist(ctx, comment.ParentID)
//			if err != nil {
//				return err
//			}
//			if !is_exist {
//				return errors.New("no this comment")
//			}
//		}
//		return r.db.WithContext(ctx).Create(comment).Error
//	}
func (r *CommentRepository) CreateComment(ctx context.Context, comment *Comment) error {
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 修改视频行与写入评论使用同一事务，视频行也用于串行化同一视频的评论写操作。
		updated := tx.Model(&video.Video{}).Where("id = ?", comment.VideoID).
			UpdateColumn("comment_counts", gorm.Expr("comment_counts + 1"))
		if updated.Error != nil {
			return updated.Error
		}
		if updated.RowsAffected == 0 {
			return apierror.ErrVideoNotFound
		}
		if comment.ParentID == 0 {
			return tx.Create(comment).Error
		}

		var root Comment
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND video_id = ? AND parent_id = 0",
				comment.TopParentID, comment.VideoID).
			Take(&root).Error; err != nil {
			return err
		}

		// 直接回复顶级评论时，上面的查询已经确认父评论存在。
		if comment.ParentID != root.ID {
			var parent Comment
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
				Where("id = ? AND video_id = ? AND top_parent_id = ?",
					comment.ParentID, comment.VideoID, root.ID).
				Take(&parent).Error; err != nil {
				return err
			}
		}

		return tx.Create(comment).Error
	})
	if err == nil {
		r.invalidateVideoCache(comment.VideoID)
	}
	return err
}

// func (r *CommentRepository) DeleteComment(ctx context.Context, comment *Comment) error {
// 	return r.db.WithContext(ctx).Delete(comment).Error
// }

func (r *CommentRepository) GetAllComments(ctx context.Context, videoID uint) ([]Comment, error) {
	var comments []Comment
	err := r.db.WithContext(ctx).
		Where("video_id = ?", videoID).
		Order("created_at desc, id desc").
		Limit(200).
		Find(&comments).Error
	slices.Reverse(comments)
	return comments, err
}

func (r *CommentRepository) IsExist(ctx context.Context, id uint) (bool, error) {
	var comment Comment
	if err := r.db.WithContext(ctx).First(&comment, id).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func (r *CommentRepository) GetByID(ctx context.Context, id uint) (*Comment, error) {
	var comment Comment
	if err := r.db.WithContext(ctx).First(&comment, id).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &comment, nil
}

func (r *CommentRepository) GetTopParent(ctx context.Context, id, videoID uint) (uint, error) {
	var parent Comment
	err := r.db.WithContext(ctx).
		Select("id", "top_parent_id").
		Where("id = ? AND video_id = ?", id, videoID).
		Take(&parent).Error
	if err != nil {
		return 0, err
	}

	if parent.TopParentID == 0 {
		return parent.ID, nil
	}
	return parent.TopParentID, nil
}

func (r *CommentRepository) DeleteComment(ctx context.Context, requested *Comment) error {
	if requested == nil || requested.ID == 0 {
		return gorm.ErrMissingWhereClause
	}

	target, err := r.GetByID(ctx, requested.ID)
	if err != nil {
		return err
	}
	if target == nil {
		return nil // 已删除，重复消费时可以直接确认
	}
	err = r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var lockedVideo video.Video
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").
			Where("id = ?", target.VideoID).Find(&lockedVideo).Error; err != nil {
			return err
		}

		query := tx.Where("video_id = ?", target.VideoID)
		if target.ParentID == 0 {
			query = query.Where("(id = ? OR top_parent_id = ?)", target.ID, target.ID)
		} else {
			query = query.Where("id = ?", target.ID)
		}
		deleted := query.Delete(&Comment{})
		if deleted.Error != nil || deleted.RowsAffected == 0 || lockedVideo.ID == 0 {
			return deleted.Error
		}
		return tx.Model(&video.Video{}).Where("id = ?", target.VideoID).
			UpdateColumn("comment_counts", gorm.Expr(
				"CASE WHEN comment_counts >= ? THEN comment_counts - ? ELSE 0 END",
				deleted.RowsAffected, deleted.RowsAffected,
			)).Error
	})
	if err == nil {
		r.invalidateVideoCache(target.VideoID)
	}
	return err
}

func (r *CommentRepository) invalidateVideoCache(videoID uint) {
	if r.cache == nil {
		return
	}
	cacheCtx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	for _, key := range []string{r.cache.Key("video:entity:%d", videoID), r.cache.Key("video:detail:id=%d", videoID)} {
		if err := r.cache.Del(cacheCtx, key); err != nil {
			log.Printf("invalidate video comment count cache for video %d: %v", videoID, err)
		}
	}
}
