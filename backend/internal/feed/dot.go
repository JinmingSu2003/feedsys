package feed

type ListLatestRequest struct {
	Limit      int   `json:"limit"`
	LatestTime int64 `json:"latest_time"`
}

type ListLatestResponse struct {
	VideoList []FeedVideoItem `json:"video_list"`
	NextTime  int64           `json:"next_time"`
	HasMore   bool            `json:"has_more"`
}

type ListFollowRequest struct {
	Limit      int   `json:"limit"`
	LatestTime int64 `json:"latest_time"`
	LatestID   uint  `json:"latest_id"`
}

type ListFollowResponse struct {
	VideoList []FeedVideoItem `json:"video_list"`
	NextTime  int64           `json:"next_time"`
	NextID    uint            `json:"next_id"`
	HasMore   bool            `json:"has_more"`
}

type ListPopularityRequest struct {
	Offset int64 `json:"offset"`
	Limit  int   `json:"limit"`
}

type ListPopularityResponse struct {
	HasMore    bool            `json:"has_more"`
	NextOffset int64           `json:"next_offset,omitempty"`
	VideoList  []FeedVideoItem `json:"video_list"`
}
