package search

// videoDocument 只包含 mapping.json 声明的字段，避免把播放地址、计数等写进严格映射。
type videoDocument struct {
	ID          uint   `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	AISummary   string `json:"aisummary"`
	Username    string `json:"username"`
	CreateTime  int64  `json:"create_time"`
}
