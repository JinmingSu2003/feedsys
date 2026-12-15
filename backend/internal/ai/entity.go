package ai

type ChatRequest struct {
	ParentID uint   `json:"parent_id"`
	VideoID  uint   `json:"video_id"`
	Message  string `json:"message"`
}

type AgentChatRequest struct {
	ParentID uint   `json:"parent_id"`
	UserID   uint   `json:"user_id"`
	Message  string `json:"message"`
	VideoID  uint   `json:"video_id,omitempty"`
}
