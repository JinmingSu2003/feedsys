package video

import (
	"crypto/rand"
	"encoding/hex"
	"feedsys/internal/account"
	apierror "feedsys/internal/errors"
	"feedsys/internal/middleware/jwt"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

type VideoHandler struct {
	service        *VideoService
	accountService *account.AccountService
}

func NewVideoHandler(service *VideoService, accountservice *account.AccountService) *VideoHandler {
	return &VideoHandler{service: service, accountService: accountservice}
}

func (vh *VideoHandler) GetCommentCount(c *gin.Context) {
	var req GetDetailRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		apierror.Write(c, apierror.InvalidBody(err))
		return
	}
	if req.ID == 0 {
		apierror.Write(c, apierror.InvalidArgument("id 必须大于 0。"))
		return
	}
	count, err := vh.service.GetCommentCount(c.Request.Context(), req.ID)
	if err != nil {
		apierror.Write(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"comment_counts": count})
}

func (vh *VideoHandler) PublishVideo(c *gin.Context) {
	var req PublishVideoRequest
	if err := c.ShouldBindBodyWithJSON(&req); err != nil {
		apierror.Write(c, apierror.InvalidBody(err))
		return
	}
	authorID, err := jwt.GetAccountID(c)
	if err != nil {
		apierror.Write(c, err)
		return
	}
	username, err := jwt.GetUsername(c)
	if err != nil {
		apierror.Write(c, err)
		return
	}
	video := &Video{
		AuthorID:    authorID,
		Username:    username,
		Title:       req.Title,
		Description: req.Description,
		PlayURL:     req.PlayURL,
		CoverURL:    req.CoverURL,
		CreateTime:  time.Now(),
	}
	err = vh.service.Publish(c.Request.Context(), video)
	if err != nil {
		apierror.Write(c, err)
		return
	}
	c.JSON(http.StatusOK, video)
}

func randHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("rand.Read: %w", err)
	}
	return hex.EncodeToString(b), nil
}

func buildAbsoluteURL(c *gin.Context, p string) string {
	scheme := "http"
	if c.Request.TLS != nil {
		scheme = "https"
	}
	if xf := c.GetHeader("X-Forwarded-Proto"); xf != "" {
		scheme = xf
	}
	return fmt.Sprintf("%s://%s%s", scheme, c.Request.Host, p)
}

func (vh *VideoHandler) DeleteVideo(c *gin.Context) {
	accountID, err := jwt.GetAccountID(c)
	if err != nil {
		c.JSON(400,
			gin.H{
				"error": "no login",
			})
		return
	}
	var req DeleteVideoRequest
	if err := c.ShouldBindBodyWithJSON(&req); err != nil {
		c.JSON(400,
			gin.H{
				"error": err,
			})
		return
	}
	if err := vh.service.Delete(c.Request.Context(), req.ID, accountID); err != nil {
		c.JSON(400,
			gin.H{
				"error": err,
			})
		return
	}
	c.JSON(200, gin.H{
		"message": "successfully deleted!",
	})
}
