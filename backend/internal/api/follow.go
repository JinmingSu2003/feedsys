package api

import (
	"feedsys/internal/account"
	"feedsys/internal/follow"
	rediscache "feedsys/internal/infra/redis"
	"feedsys/internal/middleware/jwt"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func RegisterFollowRoutes(r *gin.Engine, db *gorm.DB, cache *rediscache.Client) {
	accountRepo := account.NewAccountRepository(db)
	followRepo := follow.NewFollowRepo(db, cache)
	service := follow.NewFollowService(followRepo)
	handler := follow.NewFollowHandler(service)

	group := r.Group("/follow", jwt.JWTAuth(accountRepo, cache))
	group.POST("/follow", handler.Follow)
	group.POST("/unfollow", handler.UnFollow)
	group.GET("/follower-count", handler.GetFollowerCounts)
	group.GET("/followers", handler.GetFollowers)
	group.GET("/my-following", handler.GetMyFollowing)
}
