package follow

type FollowRequest struct {
	UserID uint `json:"user_id" form:"user_id"`
}

type UnFollowRequest struct {
	UserID uint `json:"user_id" form:"user_id"`
}
