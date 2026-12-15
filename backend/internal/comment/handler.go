package comment

import (
	"feedsys/internal/account"
	apierror "feedsys/internal/errors"
	"feedsys/internal/middleware/jwt"

	"github.com/gin-gonic/gin"
)

type CommentHandler struct {
	service        *CommentService
	accountService *account.AccountService
}

func NewCommentHandler(service *CommentService, accountService *account.AccountService) *CommentHandler {
	return &CommentHandler{service: service, accountService: accountService}
}

func (h *CommentHandler) PublishComment(c *gin.Context) {
	var req PublishCommentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		apierror.Write(c, apierror.InvalidBody(err))
		return
	}
	if req.Content == "" {
		apierror.Write(c, apierror.InvalidArgument("评论内容不能为空。"))
		return
	}
	if req.VideoID <= 0 {
		apierror.Write(c, apierror.InvalidArgument("video_id 必须大于 0。"))
		return
	}
	var topParentID uint
	if req.ParentID != 0 {
		tpID, err := h.service.GetTopParent(c.Request.Context(), req.ParentID, req.VideoID)
		if err == nil {
			topParentID = tpID
		} else {
			apierror.Write(c, err)
			return
		}
	}

	authorId, err := jwt.GetAccountID(c)
	if err != nil {
		apierror.Write(c, err)
		return
	}
	user, err := h.accountService.FindByID(c.Request.Context(), authorId)
	if err != nil {
		apierror.Write(c, err)
		return
	}

	comment := &Comment{
		Username:    user.Username,
		VideoID:     req.VideoID,
		TopParentID: topParentID,
		ParentID:    req.ParentID,
		AuthorID:    authorId,
		Content:     req.Content,
	}
	publish := h.service.Publish
	if req.ReturnID {
		publish = h.service.PublishNow
	}
	if err := publish(c.Request.Context(), comment); err != nil {
		apierror.Write(c, err)
		return
	}
	response := gin.H{"message": "comment published successfully"}
	if req.ReturnID {
		response["comment_id"] = comment.ID
	}
	c.JSON(200, response)
}

func (h *CommentHandler) DeleteComment(c *gin.Context) {
	var req DeleteCommentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		apierror.Write(c, apierror.InvalidBody(err))
		return
	}
	accountID, err := jwt.GetAccountID(c)
	if err != nil {
		apierror.Write(c, err)
		return
	}
	if req.CommentID <= 0 {
		apierror.Write(c, apierror.InvalidArgument("comment_id 必须大于 0。"))
		return
	}
	if err := h.service.Delete(c.Request.Context(), req.CommentID, accountID); err != nil {
		apierror.Write(c, err)
		return
	}

	c.JSON(200, gin.H{"message": "comment deleted successfully"})
}

func (h *CommentHandler) GetAllComments(c *gin.Context) {
	var req GetAllCommentsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		apierror.Write(c, apierror.InvalidBody(err))
		return
	}
	if req.VideoID == 0 {
		apierror.Write(c, apierror.InvalidArgument("video_id 必须大于 0。"))
		return
	}
	comments, err := h.service.GetAllComments(c.Request.Context(), req.VideoID)
	if err != nil {
		apierror.Write(c, err)
		return
	}
	if comments == nil {
		comments = []Comment{}
	}
	c.JSON(200, comments)
}
