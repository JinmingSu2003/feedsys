package feed

import (
	apierror "feedsys/internal/errors"
	"feedsys/internal/middleware/jwt"
	"net/http"

	"github.com/gin-gonic/gin"
)

type PopularityHandler struct {
	service *PopularityService
}

func NewPopularityHandler(service *PopularityService) *PopularityHandler {
	return &PopularityHandler{service: service}
}

func (h *PopularityHandler) ListPopularityVideos(c *gin.Context) {
	var req ListPopularityRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		apierror.Write(c, apierror.InvalidBody(err))
		return
	}
	if req.Limit <= 0 || req.Limit > 50 {
		req.Limit = 10
	}
	if req.Offset < 0 || req.Offset > 1<<53-1-500 {
		apierror.Write(c, apierror.InvalidArgument("分页位置无效。"))
		return
	}
	userID, _ := jwt.GetAccountID(c)
	resp, err := h.service.listPopularityVideos(c.Request.Context(), userID, uint(req.Limit), req.Offset)
	if err != nil {
		apierror.Write(c, err)
		return
	}
	c.JSON(http.StatusOK, resp)
}
