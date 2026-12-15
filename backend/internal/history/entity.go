package history

import "time"

type Userhistory struct {
	HistoryID uint      `gorm:"primaryKey"`
	UserID    uint      `gorm:"not null;index:idx_user_history_video_watch_time"`
	VideoID   uint      `gorm:"not null;index:idx_user_history_video_watch_time"`
	WatchTime time.Time `gorm:"not null;autoCreateTime;index:idx_user_history_video_watch_time"`
}

type VideoWatch struct {
	VideoID   uint      `json:"video_id"`
	WatchTime time.Time `json:"watch_time"`
}

type AddVideoHistoryRequest struct {
	Watches []VideoWatch `json:"watches"`
}
