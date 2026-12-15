package feed

type FeedAuthor struct {
	ID       uint   `json:"id"`
	Username string `json:"username"`
}

type FeedVideoItem struct {
	ID            uint       `json:"id"`
	Author        FeedAuthor `json:"author"`
	Title         string     `json:"title"`
	Description   string     `json:"description,omitempty"`
	PlayURL       string     `json:"play_url"`
	CoverURL      string     `json:"cover_url"`
	CreateTime    int64      `json:"create_time"`
	LikeCounts    uint64     `json:"like_counts"`
	CommentCounts uint64     `json:"comment_counts"`
}
