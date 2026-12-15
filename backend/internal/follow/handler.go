package follow

import (
	"context"
	apierror "feedsys/internal/errors"
	"feedsys/internal/middleware/jwt"
	"net/http"

	"github.com/gin-gonic/gin"
)

type FollowHandler struct {
	service *FollowService
}

func NewFollowHandler(service *FollowService) *FollowHandler {
	return &FollowHandler{service: service}
}

func (fh *FollowHandler) Follow(c *gin.Context) {
	fh.updateFollow(c, fh.service.Follow)
}

func (fh *FollowHandler) UnFollow(c *gin.Context) {
	fh.updateFollow(c, fh.service.UnFollow)
}

func (fh *FollowHandler) updateFollow(c *gin.Context, update func(context.Context, uint, uint) error) {
	accountID, err := jwt.GetAccountID(c)
	if err != nil || accountID == 0 {
		apierror.Write(c, apierror.ErrUnauthorized)
		return
	}

	var req FollowRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		apierror.Write(c, apierror.InvalidBody(err))
		return
	}
	if req.UserID == 0 {
		apierror.Write(c, apierror.InvalidArgument("user_id 必须大于 0。"))
		return
	}
	if err := update(c.Request.Context(), accountID, req.UserID); err != nil {
		apierror.Write(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "ok"})
}

func (fh *FollowHandler) GetFollowerCounts(c *gin.Context) {
	userID, ok := bindFollowQuery(c)
	if !ok {
		return
	}
	count, err := fh.service.GetFollowerCounts(c.Request.Context(), userID)
	if err != nil {
		apierror.Write(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"count": count})
}

func (fh *FollowHandler) GetFollowers(c *gin.Context) {
	userID, ok := bindFollowQuery(c)
	if !ok {
		return
	}
	followers, err := fh.service.GetFollowers(c.Request.Context(), userID)
	if err != nil {
		apierror.Write(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"followers": followers})
}

func (fh *FollowHandler) GetMyFollowing(c *gin.Context) {
	accountID, err := jwt.GetAccountID(c)
	if err != nil || accountID == 0 {
		apierror.Write(c, apierror.ErrUnauthorized)
		return
	}
	following, err := fh.service.GetMyFollowing(c.Request.Context(), accountID)
	if err != nil {
		apierror.Write(c, err)
		return
	}
	items := make([]FollowRequest, len(following))
	for i, id := range following {
		items[i].UserID = id
	}
	c.JSON(http.StatusOK, gin.H{"following": items})
}

func bindFollowQuery(c *gin.Context) (uint, bool) {
	var req FollowRequest
	if err := c.ShouldBindQuery(&req); err != nil || req.UserID == 0 {
		apierror.Write(c, apierror.InvalidArgument("user_id 必须是大于 0 的整数。"))
		return 0, false
	}
	return req.UserID, true
}
