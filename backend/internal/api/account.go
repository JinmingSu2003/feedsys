package api

import (
	"feedsys/internal/account"
	rediscache "feedsys/internal/infra/redis"
	"feedsys/internal/middleware/jwt"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func RegisterAccountRoutes(r *gin.Engine, db *gorm.DB, redis *rediscache.Client) {
	repo := account.NewAccountRepository(db)
	service := account.NewAccountService(repo, redis)
	h := account.NewAccountHandler(service)

	group := r.Group("/account")
	group.POST("/create", h.CreateAccount)
	group.POST("/login", h.Login)
	group.GET("/logout", jwt.JWTAuth(repo, redis), h.Logout)
	group.POST("/refresh", h.Refresh)
	profile := profileHandler(db, redis, service)
	group.GET("/profile", jwt.JWTAuth(repo, redis), profile)
	group.GET("/profile/:authorID", profile)
}
