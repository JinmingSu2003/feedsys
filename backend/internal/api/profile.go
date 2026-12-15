package api

import (
	"feedsys/internal/account"
	apierror "feedsys/internal/errors"
	"feedsys/internal/follow"
	rediscache "feedsys/internal/infra/redis"
	"feedsys/internal/middleware/jwt"
	"feedsys/internal/video"
	"net/http"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type profileResponse struct {
	Account        account.FindByIDResponse `json:"account"`
	FollowerCount  uint                     `json:"follower_count"`
	FollowingCount uint                     `json:"following_count"`
	Videos         []video.Video            `json:"videos"`
}

func myProfileHandler(db *gorm.DB, cache *rediscache.Client, accounts *account.AccountService) gin.HandlerFunc {
	follows := follow.NewFollowService(follow.NewFollowRepo(db, cache))
	videos := video.NewVideoService(video.NewVideoRepository(db), cache)
	return func(c *gin.Context) {
		accountID, err := jwt.GetAccountID(c)
		if err != nil || accountID == 0 {
			apierror.Write(c, apierror.ErrUnauthorized)
			return
		}
		ctx := c.Request.Context()
		profile, err := accounts.FindByID(ctx, accountID)
		if err != nil {
			apierror.Write(c, err)
			return
		}
		followerCount, err := follows.GetFollowerCounts(ctx, accountID)
		if err != nil {
			apierror.Write(c, err)
			return
		}
		followingCount, err := follows.GetFollowingCount(ctx, accountID)
		if err != nil {
			apierror.Write(c, err)
			return
		}
		works, err := videos.ListByAuthorID(ctx, accountID)
		if err != nil {
			apierror.Write(c, err)
			return
		}
		if works == nil {
			works = []video.Video{}
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, profileResponse{
			Account: account.FindByIDResponse{
				ID: profile.ID, Username: profile.Username, AvatarURL: profile.AvatarURL, Bio: profile.Bio,
			},
			FollowerCount: followerCount, FollowingCount: followingCount, Videos: works,
		})
	}
}
