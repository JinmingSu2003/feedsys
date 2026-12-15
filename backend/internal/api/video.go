package api

import (
	"feedsys/internal/account"
	"feedsys/internal/infra/mq"
	"feedsys/internal/infra/redis"
	"feedsys/internal/like"
	"feedsys/internal/video"

	"feedsys/internal/middleware/jwt"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func RegisterVideoRoutes(r *gin.Engine, db *gorm.DB, redis *redis.Client, likeMQ *mq.LikeMQ) {
	videogroup := r.Group("/video")
	videoRepo := video.NewVideoRepository(db)
	accountRepo := account.NewAccountRepository(db)

	videoService := video.NewVideoService(videoRepo, redis)
	accountService := account.NewAccountService(accountRepo, redis)
	chunkhandler := video.NewChunkUploadHandler(redis)

	likerepo := like.NewLikeRepository(db)
	likeservice := like.NewLikeService(likerepo, videoRepo, likeMQ, redis)
	likehandler := like.NewLikeHandler(likeservice)

	h := video.NewVideoHandler(videoService, accountService)
	videogroup.POST("comment-count", h.GetCommentCount)
	videogroup.POST("publish", jwt.JWTAuth(accountRepo, redis), h.PublishVideo)
	videogroup.POST("init-upload", jwt.JWTAuth(accountRepo, redis), chunkhandler.InitChunkUpload)
	videogroup.POST("upload-chunk", jwt.JWTAuth(accountRepo, redis), chunkhandler.UploadChunk)
	videogroup.POST("complete-upload", jwt.JWTAuth(accountRepo, redis), chunkhandler.CompleteChunkUpload)
	videogroup.POST("upload-status", jwt.JWTAuth(accountRepo, redis), chunkhandler.ChunkStatus)
	videogroup.POST("like", jwt.JWTAuth(accountRepo, redis), likehandler.Like)
	videogroup.POST("unlike", jwt.JWTAuth(accountRepo, redis), likehandler.Unlike)
	videogroup.POST("list-my-like", jwt.JWTAuth(accountRepo, redis), likehandler.ListMyLikedVideos)
	videogroup.POST("delete", jwt.JWTAuth(accountRepo, redis), h.DeleteVideo)
}
