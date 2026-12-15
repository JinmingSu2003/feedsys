package api

import (
	"feedsys/internal/account"
	"feedsys/internal/feed"
	"feedsys/internal/follow"
	rediscache "feedsys/internal/infra/redis"
	"feedsys/internal/middleware/jwt"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func RegisterFeedRoutes(r *gin.Engine, db *gorm.DB, redis *rediscache.Client, policy follow.FeedPolicy) {
	feedRepo := feed.NewFeedRepository(db)
	accountRepo := account.NewAccountRepository(db)
	service := feed.NewFeedService(feedRepo, redis)
	handler := feed.NewFeedHandler(service)
	popularity := feed.NewPopularityHandler(feed.NewPopularityService(feedRepo, redis))
	followService := follow.NewFollowService(follow.NewFollowRepo(db, redis))
	followHandler := feed.NewFollowFeedHandler(feed.NewFollowFeedService(followService, redis, service, policy))

	group := r.Group("/feed")
	group.POST("/latest", jwt.SoftJWTAuth(accountRepo, redis), handler.ListLatest)
	group.POST("/popularity", jwt.SoftJWTAuth(accountRepo, redis), popularity.ListPopularityVideos)
	group.POST("/follow", jwt.JWTAuth(accountRepo, redis), followHandler.RecallFollowVideos)
}
