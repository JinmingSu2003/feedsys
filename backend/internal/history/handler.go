package history

import (
	"encoding/json"
	apierror "feedsys/internal/errors"
	"feedsys/internal/middleware/jwt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

type HistoryHandler struct {
	service *HistoryService
}

func NewHistoryHandler(service *HistoryService) *HistoryHandler {
	return &HistoryHandler{service: service}
}

func (hh *HistoryHandler) GetAllHistory(c *gin.Context) {
	accountID, err := jwt.GetAccountID(c)
	if err != nil || accountID == 0 {
		apierror.Write(c, apierror.ErrUnauthorized)
		return
	}

	c.Header("Cache-Control", "no-store")
	if c.Query("include") == "videos" {
		videos, err := hh.service.ListWatchedVideos(c.Request.Context(), accountID)
		if err != nil {
			apierror.Write(c, err)
			return
		}
		c.JSON(http.StatusOK, videos)
		return
	}

	videoIDs, ok := hh.service.GetAllHistory(c.Request.Context(), accountID)
	if !ok {
		apierror.Write(c, apierror.ErrInternal)
		return
	}
	if len(videoIDs) == 0 {
		c.JSON(200, gin.H{
			"message": "您还没有观看过视频！",
		})
		return
	}
	c.JSON(200, videoIDs)
}

func (hh *HistoryHandler) AddVideoHistory(c *gin.Context) {
	accountID, err := jwt.GetAccountID(c)
	if err != nil || accountID == 0 {
		apierror.Write(c, apierror.ErrUnauthorized)
		return
	}
	var body json.RawMessage
	if err := c.ShouldBindJSON(&body); err != nil {
		apierror.Write(c, apierror.InvalidBody(err))
		return
	}
	watches, err := decodeVideoWatches(body)
	if err != nil {
		apierror.Write(c, apierror.InvalidBody(err))
		return
	}
	if len(watches) == 0 {
		apierror.Write(c, apierror.InvalidArgument("请至少提供一条观看记录。"))
		return
	}
	for _, watch := range watches {
		if watch.VideoID == 0 {
			apierror.Write(c, apierror.InvalidArgument("video_id 必须大于 0。"))
			return
		}
		if watch.WatchTime.IsZero() {
			apierror.Write(c, apierror.InvalidArgument("watch_time 不能为空。"))
			return
		}
	}
	if err := hh.service.AddVideosHistory(c.Request.Context(), accountID, watches); err != nil {
		apierror.Write(c, err)
		return
	}
	c.JSON(200, gin.H{
		"message": "ok",
	})
}

func decodeVideoWatches(body json.RawMessage) ([]VideoWatch, error) {
	if len(body) > 0 && body[0] == '[' {
		var ids []uint
		if err := json.Unmarshal(body, &ids); err != nil {
			return nil, err
		}
		now := time.Now()
		watches := make([]VideoWatch, len(ids))
		for i, id := range ids {
			watches[i] = VideoWatch{VideoID: id, WatchTime: now}
		}
		return watches, nil
	}
	var req AddVideoHistoryRequest
	err := json.Unmarshal(body, &req)
	return req.Watches, err
}
