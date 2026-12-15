package api

import (
	"feedsys/internal/account"
	"feedsys/internal/history"
	rediscache "feedsys/internal/infra/redis"
	"feedsys/internal/middleware/jwt"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func RegisterHistoryRoutes(r *gin.Engine, db *gorm.DB, cache *rediscache.Client) {
	accountRepo := account.NewAccountRepository(db)
	historyRepo := history.NewHistoryRepo(db)
	service := history.NewHistoryService(historyRepo, cache)
	handler := history.NewHistoryHandler(service)

	group := r.Group("/history", jwt.JWTAuth(accountRepo, cache))
	group.POST("/add", handler.AddVideoHistory)
	group.GET("/getall", handler.GetAllHistory)
}
