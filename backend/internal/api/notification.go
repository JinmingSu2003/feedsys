package api

import (
	"feedsys/internal/account"
	rediscache "feedsys/internal/infra/redis"
	"feedsys/internal/middleware/jwt"
	"feedsys/internal/worker"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func RegisterNotificationRoutes(r *gin.Engine, db *gorm.DB, cache *rediscache.Client, ssehub *worker.SSEHub) {
	group := r.Group("/notification", jwt.JWTAuth(account.NewAccountRepository(db), cache))
	ssehub.RegisterRoutes(r, group)
}
