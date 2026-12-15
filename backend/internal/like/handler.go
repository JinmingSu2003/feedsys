package like

import (
	apierror "feedsys/internal/errors"
	"feedsys/internal/middleware/jwt"
	"feedsys/internal/video"

	"github.com/gin-gonic/gin"
)

type LikeHandler struct {
	service *LikeService
}

func NewLikeHandler(service *LikeService) *LikeHandler {
	return &LikeHandler{service: service}
}

func (lh *LikeHandler) Like(ctx *gin.Context) {
	var req LikeVideoRequest
	if err := ctx.ShouldBindBodyWithJSON(&req); err != nil {
		apierror.Write(ctx, apierror.InvalidBody(err))
		return
	}
	if req.VideoID <= 0 {
		apierror.Write(ctx, apierror.InvalidArgument("video_id 必须大于 0。"))
		return
	}
	accountID, err := jwt.GetAccountID(ctx)
	if err != nil {
		apierror.Write(ctx, err)
		return
	}
	like := &Like{
		VideoID:   req.VideoID,
		AccountID: accountID,
	}
	if err := lh.service.Like(ctx, like); err != nil {
		apierror.Write(ctx, err)
		return
	}
	ctx.JSON(200, gin.H{
		"message": "like success",
	})
}

func (lh *LikeHandler) Unlike(c *gin.Context) {
	var req LikeVideoRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		apierror.Write(c, apierror.InvalidBody(err))
		return
	}
	if req.VideoID <= 0 {
		apierror.Write(c, apierror.InvalidArgument("video_id 必须大于 0。"))
		return
	}

	accountID, err := jwt.GetAccountID(c)
	if err != nil {
		apierror.Write(c, err)
		return
	}

	like := &Like{
		VideoID:   req.VideoID,
		AccountID: accountID,
	}
	if err := lh.service.Unlike(c.Request.Context(), like); err != nil {
		apierror.Write(c, err)
		return
	}
	c.JSON(200, gin.H{"message": "unlike success"})
}

func (lh *LikeHandler) IsLiked(c *gin.Context) {
	var req LikeVideoRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		apierror.Write(c, apierror.InvalidBody(err))
		return
	}
	if req.VideoID <= 0 {
		apierror.Write(c, apierror.InvalidArgument("video_id 必须大于 0。"))
		return
	}

	accountID, err := jwt.GetAccountID(c)
	if err != nil {
		apierror.Write(c, err)
		return
	}
	isLiked, err := lh.service.IsLiked(c.Request.Context(), req.VideoID, accountID)
	if err != nil {
		apierror.Write(c, err)
		return
	}
	c.JSON(200, gin.H{"is_liked": isLiked})
}

func (lh *LikeHandler) ListMyLikedVideos(c *gin.Context) {
	accountID, err := jwt.GetAccountID(c)
	if err != nil {
		apierror.Write(c, err)
		return
	}

	videos, err := lh.service.ListLikedVideos(c.Request.Context(), accountID)
	if err != nil {
		apierror.Write(c, err)
		return
	}
	if videos == nil {
		videos = []video.Video{}
	}
	c.JSON(200, videos)
}
