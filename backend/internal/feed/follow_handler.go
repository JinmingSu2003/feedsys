package feed

import (
	apierror "feedsys/internal/errors"
	"feedsys/internal/middleware/jwt"
	"net/http"

	"github.com/gin-gonic/gin"
)

type FollowFeedHandler struct {
	service *FollowFeedService
}

func NewFollowFeedHandler(service *FollowFeedService) *FollowFeedHandler {
	return &FollowFeedHandler{service: service}
}

func (ffh *FollowFeedHandler) RecallFollowVideos(c *gin.Context) {
	accountID, err := jwt.GetAccountID(c)
	if err != nil || accountID == 0 {
		apierror.Write(c, apierror.ErrUnauthorized)
		return
	}

	var req ListFollowRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		apierror.Write(c, apierror.InvalidBody(err))
		return
	}
	if req.Limit <= 0 || req.Limit > 50 {
		req.Limit = 10
	}
	if req.LatestTime < 0 || (req.LatestTime == 0 && req.LatestID != 0) {
		apierror.Write(c, apierror.InvalidArgument("分页游标无效。"))
		return
	}

	response, err := ffh.service.ListFollow(c.Request.Context(), accountID, req)
	if err != nil {
		apierror.Write(c, err)
		return
	}
	c.JSON(http.StatusOK, response)
}
