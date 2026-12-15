package like

type LikeVideoRequest struct {
	VideoID uint `json:"video_id"`
}

type CancelVideoRequest struct {
	VideoID uint `json:"video_id"`
}
