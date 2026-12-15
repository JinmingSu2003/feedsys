package like

import (
	"errors"
	apierror "feedsys/internal/errors"
	"feedsys/internal/infra/mq"
	"feedsys/internal/infra/redis"
	"feedsys/internal/video"
	"time"

	"context"

	"github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
)

type LikeService struct {
	repo       *LikeRepository
	video_repo *video.VideoRepository
	likeMQ     *mq.LikeMQ
	cache      *redis.Client
}

func NewLikeService(repo *LikeRepository,
	video_repo *video.VideoRepository,
	likeMQ *mq.LikeMQ,
	cache *redis.Client) *LikeService {
	return &LikeService{repo: repo,
		video_repo: video_repo, likeMQ: likeMQ, cache: cache}
}

func isDupKey(err error) bool {
	var me *mysql.MySQLError
	return errors.Is(err, gorm.ErrDuplicatedKey) || (errors.As(err, &me) && me.Number == 1062)
}

func (s *LikeService) Like(ctx context.Context, like *Like) error {
	if like == nil {
		return apierror.InvalidArgument("请提供点赞信息。")
	}
	if like.AccountID == 0 || like.VideoID == 0 {
		return apierror.InvalidArgument("video_id 和 account_id 必须大于 0。")
	}
	if s.video_repo != nil {
		ok, err := s.video_repo.IsExist(ctx, like.VideoID)
		if err != nil {
			return err
		}
		if !ok {
			return apierror.ErrVideoNotFound
		}
	} else {
		return errors.New("video repository is not initialized")
	}
	like.CreatedAt = time.Now()

	mysqlenqueued := false
	// redisenqueued := false
	if s.likeMQ != nil {
		if err := s.likeMQ.Like(ctx, like.AccountID, like.VideoID); err == nil {
			mysqlenqueued = true
		}
	}
	if mysqlenqueued {
		return nil
	}
	if !mysqlenqueued {
		err := s.repo.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if err := tx.Select("id").First(&video.Video{}, like.VideoID).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return apierror.ErrVideoNotFound
				}
				return err
			}
			if err := tx.Create(like).Error; err != nil {
				if isDupKey(err) {
					return apierror.ErrAlreadyLiked
				}
				return err
			}
			return video.NewVideoRepository(tx).ChangeLikesCount(ctx, like.VideoID, 1)
		})
		if err != nil {
			return err
		}
	}
	return nil

}

func (s *LikeService) Unlike(ctx context.Context, like *Like) error {
	if like == nil {
		return apierror.InvalidArgument("请提供点赞信息。")
	}
	if like.VideoID == 0 || like.AccountID == 0 {
		return apierror.InvalidArgument("video_id 和 account_id 必须大于 0。")
	}

	if s.video_repo != nil {
		ok, err := s.video_repo.IsExist(ctx, like.VideoID)
		if err != nil {
			return err
		}
		if !ok {
			return apierror.ErrVideoNotFound
		}
	}

	mysqlEnqueued := false
	if s.likeMQ != nil {
		if err := s.likeMQ.Unlike(ctx, like.AccountID, like.VideoID); err == nil {
			mysqlEnqueued = true
		}
	}

	if mysqlEnqueued {
		return nil
	}

	// Fallback: direct MySQL write when like MQ publish fails.
	if !mysqlEnqueued {
		err := s.repo.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			del := tx.Where("video_id = ? AND account_id = ?", like.VideoID, like.AccountID).Delete(&Like{})
			if del.Error != nil {
				return del.Error
			}
			if del.RowsAffected == 0 {
				return apierror.ErrNotLiked
			}

			return video.NewVideoRepository(tx).ChangeLikesCount(ctx, like.VideoID, -1)
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *LikeService) IsLiked(ctx context.Context, videoID, accountID uint) (bool, error) {
	return s.repo.IsLiked(ctx, videoID, accountID)
}

func (s *LikeService) ListLikedVideos(ctx context.Context, accountID uint) ([]video.Video, error) {
	return s.repo.ListLikedVideos(ctx, accountID)
}
