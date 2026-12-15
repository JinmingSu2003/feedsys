package ai

import (
	"feedsys/internal/infra/mq"
	"feedsys/internal/middleware/jwt"

	"github.com/gin-gonic/gin"
)

type AgentHandler struct {
	mq *mq.AgentMQ
}

func NewAgentHandler(mq *mq.AgentMQ) *AgentHandler {
	return &AgentHandler{mq: mq}
}

func (ah *AgentHandler) Chat(c *gin.Context) {
	accountID, err := jwt.GetAccountID(c)
	if err != nil {
		c.JSON(404, gin.H{
			"error": "no this account",
		})
		return
	}
	var req ChatRequest
	if err := c.ShouldBindBodyWithJSON(&req); err != nil {
		c.JSON(404, gin.H{
			"error": "no this account",
		})
		return
	}
	areq := AgentChatRequest{
		ParentID: req.ParentID,
		UserID:   accountID,
		Message:  req.Message,
		VideoID:  req.VideoID,
	}
	err = ah.mq.Publish(c.Request.Context(), areq)
	if err != nil {
		c.JSON(404, gin.H{
			"error": "no this account",
		})
		return
	}

}
