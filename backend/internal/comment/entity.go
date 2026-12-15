package comment

import "time"

type Comment struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	TopParentID uint      `gorm:"index" json:"top_parent_id"`
	ParentID    uint      `gorm:"index" json:"parent_id"` //评论的评论
	Username    string    `gorm:"index" json:"username"`
	VideoID     uint      `gorm:"index" json:"video_id"`
	AuthorID    uint      `gorm:"index" json:"author_id"`
	Content     string    `gorm:"type:text" json:"content"`
	CreatedAt   time.Time `gorm:"autoCreateTime" json:"created_at"`
}

type PublishCommentRequest struct {
	VideoID     uint   `json:"video_id"`
	TopParentID uint   `json:"top_parent_id"`
	ParentID    uint   `json:"parent_id"`
	Content     string `json:"content"`
	ReturnID    bool   `json:"return_id"`
}

type DeleteCommentRequest struct {
	CommentID uint `json:"comment_id"`
}

type GetAllCommentsRequest struct {
	VideoID uint `json:"video_id"`
}
