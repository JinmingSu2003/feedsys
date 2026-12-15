package video

import "time"

type Video struct {
	ID            uint      `gorm:"primaryKey" json:"id"`
	AuthorID      uint      `gorm:"index;not null" json:"author_id"`
	Username      string    `gorm:"type:varchar(255);not null" json:"username"`
	Title         string    `gorm:"type:varchar(255);not null" json:"title"`
	Description   string    `gorm:"type:varchar(255);" json:"description,omitempty"`
	AiSummary     string    `gorm:"type:varchar(255);" json:"aisummary,omitempty"`
	PlayURL       string    `gorm:"type:varchar(255);not null" json:"play_url"`
	CoverURL      string    `gorm:"type:varchar(255);not null" json:"cover_url"`
	CreateTime    time.Time `gorm:"autoCreateTime;index:idx_videos_create_time,sort:desc;index:idx_videos_popularity_time_id,priority:2,sort:desc" json:"create_time"`
	LikeCounts    uint64    `gorm:"not null;default:0" json:"like_counts"`
	CommentCounts uint64    `gorm:"not null;default:0" json:"comment_counts"`
}
