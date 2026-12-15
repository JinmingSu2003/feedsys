package follow

import (
	"context"
	apierror "feedsys/internal/errors"
	redis_cache "feedsys/internal/infra/redis"
	"strconv"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type FollowRepo struct {
	db    *gorm.DB
	cache *redis_cache.Client
}

func NewFollowRepo(db *gorm.DB, cache *redis_cache.Client) *FollowRepo {
	return &FollowRepo{db: db, cache: cache}
}

func (fr *FollowRepo) Follow(
	ctx context.Context,
	userID, targetID uint,
) error {
	err := fr.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		err := tx.Clauses(clause.OnConflict{
			DoNothing: true,
		}).Create(&Follow{
			UserID:   userID,
			TargetID: targetID,
		}).Error
		if err != nil {
			return err
		}

		return tx.Clauses(clause.OnConflict{
			DoNothing: true,
		}).Create(&Fan{
			UserID: targetID,
			FanID:  userID,
		}).Error
	})
	if err != nil {
		return err
	}
	return fr.invalidateFollowing(userID)
}

func (fr *FollowRepo) UnFollow(ctx context.Context, userID, targetID uint) error {
	if userID == 0 || targetID == 0 {
		return apierror.InvalidArgument("follower_id 和 user_id 必须大于 0。")
	}
	err := fr.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("user_id = ? AND target_id = ?", userID, targetID).
			Delete(&Follow{}).Error; err != nil {
			return err
		}
		return tx.Where("user_id = ? AND fan_id = ?", targetID, userID).
			Delete(&Fan{}).Error
	})
	if err != nil {
		return err
	}
	return fr.invalidateFollowing(userID)
}

func (fr *FollowRepo) invalidateFollowing(userID uint) error {
	if fr.cache == nil {
		return nil
	}
	cacheKey := fr.cache.Key("follow:%d", userID)
	cacheCtx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	return fr.cache.Del(cacheCtx, cacheKey)
}

func (fr *FollowRepo) GetFollowerCounts(ctx context.Context, userID uint) (uint, error) {
	var count int64
	err := fr.db.WithContext(ctx).Model(&Fan{}).Where("user_id = ?", userID).Count(&count).Error
	return uint(count), err
}

func (fr *FollowRepo) GetFollowingCount(ctx context.Context, userID uint) (uint, error) {
	ids, err := fr.GetMyFollowing(ctx, userID)
	return uint(len(ids)), err
}

func (fr *FollowRepo) GetFans(ctx context.Context, userID uint) ([]Fan, error) {
	var follower []Fan
	if err := fr.db.WithContext(ctx).Table("fans").Where("user_id = ?", userID).Find(&follower).Error; err != nil {
		return []Fan{}, err
	}
	return follower, nil
}

func (fr *FollowRepo) GetMyFollowing(ctx context.Context, userID uint) ([]uint, error) {
	if userID == 0 {
		return nil, apierror.InvalidArgument("user_id 必须大于 0。")
	}
	var key string
	if fr.cache != nil {
		key = fr.cache.Key("follow:%d", userID)
		cacheCtx, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
		members, err := fr.cache.SetGet(cacheCtx, key)
		cancel()
		if err == nil && len(members) > 0 {
			if ids, ok := parseFollowingIDs(members); ok {
				return ids, nil
			}
		}
	}

	ids := make([]uint, 0)
	if err := fr.db.WithContext(ctx).Model(&Follow{}).
		Where("user_id = ?", userID).Pluck("target_id", &ids).Error; err != nil {
		return nil, err
	}
	if fr.cache != nil {
		members := make([]string, len(ids))
		for i, id := range ids {
			members[i] = strconv.FormatUint(uint64(id), 10)
		}
		// Redis 不保留空 Set，用单独的 0 表示已查询且没有关注。
		if len(ids) == 0 {
			members = []string{"0"}
		}
		cacheCtx, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
		defer cancel()
		_ = fr.cache.ReplaceSet(cacheCtx, key, 10*time.Minute, members)
	}
	return ids, nil
}

func parseFollowingIDs(members []string) ([]uint, bool) {
	if len(members) == 1 && members[0] == "0" {
		return []uint{}, true
	}
	ids := make([]uint, len(members))
	for i, member := range members {
		id, err := strconv.ParseUint(member, 10, strconv.IntSize)
		if err != nil || id == 0 {
			return nil, false
		}
		ids[i] = uint(id)
	}
	return ids, true
}
