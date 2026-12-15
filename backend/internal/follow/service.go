package follow

import (
	"context"
)

type FollowService struct {
	followRepo *FollowRepo
}

func NewFollowService(repo *FollowRepo) *FollowService {
	return &FollowService{followRepo: repo}
}

func (fs *FollowService) Follow(ctx context.Context, followerID, followedID uint) error {
	return fs.followRepo.Follow(ctx, followerID, followedID)
}

func (fs *FollowService) UnFollow(ctx context.Context, followerID, followedID uint) error {
	return fs.followRepo.UnFollow(ctx, followerID, followedID)
}

func (fs *FollowService) GetFollowerCounts(ctx context.Context, userID uint) (uint, error) {
	return fs.followRepo.GetFollowerCounts(ctx, userID)
}

func (fs *FollowService) GetFollowingCount(ctx context.Context, userID uint) (uint, error) {
	return fs.followRepo.GetFollowingCount(ctx, userID)
}

func (fs *FollowService) GetFollowers(ctx context.Context, userID uint) ([]Fan, error) {
	return fs.followRepo.GetFans(ctx, userID)
}

func (fs *FollowService) GetMyFollowing(ctx context.Context, userID uint) ([]uint, error) {
	return fs.followRepo.GetMyFollowing(ctx, userID)
}
