package search

import (
	"encoding/json"
	"errors"
	"feedsys/internal/video"
)

type SearchRequest struct {
	Keyword string        `json:"keyword" form:"keyword" binding:"required"`
	Limit   int           `json:"limit" form:"limit,default=10" binding:"min=1,max=50"`
	Cursor  *SearchCursor `json:"cursor,omitempty" form:"cursor" binding:"omitempty"`
}

type SearchCursor struct {
	Score      float64 `json:"score" form:"-" binding:"gte=0"`
	CreateTime int64   `json:"create_time" form:"-"`
	ID         uint    `json:"id,string" form:"-" binding:"gt=0,lte=9223372036854775807"`
}

// UnmarshalParam 供 Gin 解析 cursor，区分缺失字段和合法的零值。
func (c *SearchCursor) UnmarshalParam(value string) error {
	var raw struct {
		Score      *float64 `json:"score"`
		CreateTime *int64   `json:"create_time"`
		ID         uint     `json:"id,string"`
	}
	if err := json.Unmarshal([]byte(value), &raw); err != nil {
		return err
	}
	if raw.Score == nil || raw.CreateTime == nil {
		return errors.New("cursor requires score and create_time")
	}
	*c = SearchCursor{Score: *raw.Score, CreateTime: *raw.CreateTime, ID: raw.ID}
	return nil
}

type SearchPage struct {
	VideoIDs   []uint        `json:"video_ids"`
	HasMore    bool          `json:"has_more"`
	NextCursor *SearchCursor `json:"next_cursor,omitempty"`
}

type SearchResult struct {
	Videos     []*video.Video `json:"videos"`
	HasMore    bool           `json:"has_more"`
	NextCursor *SearchCursor  `json:"next_cursor,omitempty"`
}
