package api

import (
	"feedsys/internal/search"
	"net/http"

	"github.com/gin-gonic/gin"
)

func RegisterSearchRoutes(r *gin.Engine, service *search.SearchService) {
	if service == nil {
		r.GET("/video/search", func(c *gin.Context) {
			c.JSON(http.StatusServiceUnavailable, gin.H{"code": "SEARCH_UNAVAILABLE", "error": "视频搜索暂不可用，请稍后再试。"})
		})
		return
	}
	h := search.NewSearchHandler(service)
	r.GET("/video/search", h.SearchKeyword)
}
