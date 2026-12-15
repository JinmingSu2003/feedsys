package api

import (
	"feedsys/internal/account"
	"feedsys/internal/comment"
	"feedsys/internal/infra/mq"
	"feedsys/internal/infra/redis"
	"feedsys/internal/middleware/jwt"
	"feedsys/internal/video"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func RegisterCommentRoutes(r *gin.Engine, cache *redis.Client, db *gorm.DB, commentMQ *mq.CommentMQ) {
	accountRepo := account.NewAccountRepository(db)
	accountService := account.NewAccountService(accountRepo, cache)
	commentRepo := comment.NewCommentRepository(db, cache)
	videoRepo := video.NewVideoRepository(db)
	commentService := comment.NewCommentService(commentRepo, videoRepo, commentMQ)
	commentHandler := comment.NewCommentHandler(commentService, accountService)

	group := r.Group("/comment")
	group.POST("getall", commentHandler.GetAllComments)
	group.POST("publish", jwt.JWTAuth(accountRepo, cache), commentHandler.PublishComment)
	group.POST("delete", jwt.JWTAuth(accountRepo, cache), commentHandler.DeleteComment)
}
