package ai

import (
	"context"
	agentpb "feedsys/agent/rpc"
	apierror "feedsys/internal/errors"
	"feedsys/internal/infra/mq"
	"feedsys/internal/middleware/jwt"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type AgentHandler struct {
	mq     *mq.AgentMQ
	client agentpb.AgentServiceClient
}

func NewAgentHandler(mq *mq.AgentMQ, client agentpb.AgentServiceClient) *AgentHandler {
	return &AgentHandler{mq: mq, client: client}
}

func (ah *AgentHandler) Chat(c *gin.Context) {
	accountID, err := jwt.GetAccountID(c)
	if err != nil || accountID == 0 {
		apierror.Write(c, apierror.ErrUnauthorized)
		return
	}
	var req ChatRequest
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 128<<10)
	if err := c.ShouldBindJSON(&req); err != nil {
		apierror.Write(c, apierror.InvalidBody(err))
		return
	}
	req.Message = strings.TrimSpace(req.Message)
	if req.Message == "" {
		apierror.Write(c, apierror.InvalidArgument("请输入问题。"))
		return
	}
	// Search turns return directly to the caller and never enter the comment queue.
	if req.Search != nil {
		ah.searchChat(c, accountID, req)
		return
	}
	if req.ParentID == 0 {
		apierror.Write(c, apierror.InvalidArgument("请指定要回复的评论。"))
		return
	}
	err = ah.mq.Publish(c.Request.Context(), AgentChatRequest{
		ParentID: req.ParentID,
		UserID:   accountID,
		Message:  req.Message,
		VideoID:  req.VideoID,
	})
	if err != nil {
		apierror.Write(c, apierror.ErrChatUnavailable)
	}
}

var sessionID = regexp.MustCompile("^[a-zA-Z0-9_-]{1,64}$")

func (ah *AgentHandler) searchChat(c *gin.Context, accountID uint, req ChatRequest) {
	search := req.Search
	search.Keyword = strings.TrimSpace(search.Keyword)
	if req.ParentID != 0 || req.VideoID != 0 || !sessionID.MatchString(search.SessionId) ||
		search.Keyword == "" || utf8.RuneCountInString(search.Keyword) > 512 ||
		utf8.RuneCountInString(req.Message) > 2000 || len(search.Videos) > 20 {
		apierror.Write(c, apierror.InvalidArgument("搜索对话参数有误，请检查关键词、问题长度和视频数量。"))
		return
	}
	for _, v := range search.Videos {
		if v == nil || utf8.RuneCountInString(v.Title) > 255 || utf8.RuneCountInString(v.Author) > 255 ||
			utf8.RuneCountInString(v.Description) > 255 || utf8.RuneCountInString(v.Summary) > 255 {
			apierror.Write(c, apierror.InvalidArgument("搜索视频信息有误。"))
			return
		}
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Minute)
	defer cancel()
	reply, err := ah.client.Chat(ctx, &agentpb.ChatRequest{
		UserId: uint64(accountID), Message: req.Message, Search: search,
	})
	switch status.Code(err) {
	case codes.OK:
		if content := strings.TrimSpace(reply.GetContent()); content != "" {
			c.JSON(http.StatusOK, gin.H{"content": content})
			return
		}
	case codes.Unavailable:
		apierror.Write(c, apierror.ErrChatUnavailable)
		return
	case codes.DeadlineExceeded:
		apierror.Write(c, apierror.ErrChatTimeout)
		return
	}
	apierror.Write(c, apierror.ErrChatUpstream)
}
