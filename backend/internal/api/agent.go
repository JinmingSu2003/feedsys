package api

import (
	"feedsys/internal/account"
	"feedsys/internal/ai"
	"feedsys/internal/infra/mq"
	"feedsys/internal/infra/redis"
	"feedsys/internal/middleware/jwt"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func RegisterAgentRoutes(r *gin.Engine, db *gorm.DB, cache *redis.Client, agentMQ *mq.AgentMQ) {
	accRepo := account.NewAccountRepository(db)
	handler := ai.NewAgentHandler(agentMQ)
	group := r.Group("/agent")
	group.POST("/chat", jwt.JWTAuth(accRepo, cache), handler.Chat)
}
