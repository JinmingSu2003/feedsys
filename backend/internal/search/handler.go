package search

import (
	"net/http"

	apierror "feedsys/internal/errors"

	"github.com/gin-gonic/gin"
)

type SearchHandler struct {
	service *SearchService
}

func NewSearchHandler(service *SearchService) *SearchHandler {
	return &SearchHandler{service: service}
}

func (h *SearchHandler) SearchKeyword(c *gin.Context) {
	var req SearchRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		apierror.Write(c, apierror.InvalidArgument("keyword 不能为空，limit 应为 1 到 50 的整数，翻页时请将上页的 next_cursor 作为 cursor。"))
		return
	}
	page, err := h.service.Search_Videos(c.Request.Context(), &req)
	if err != nil {
		apierror.Write(c, err)
		return
	}
	c.JSON(http.StatusOK, page)
}
