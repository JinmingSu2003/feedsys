package errors

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// Error contains the stable code and the reason that may be shown to API clients.
type Error struct {
	status  int
	code    string
	message string
}

func (e *Error) Error() string { return e.message }

var (
	ErrValidation   = &Error{http.StatusBadRequest, "INVALID_ARGUMENT", "请求参数有误，请检查必填字段和字段类型。"}
	ErrInvalidBody  = &Error{http.StatusBadRequest, "INVALID_REQUEST_BODY", "请求体格式有误，请检查 JSON、必填字段和字段类型。"}
	ErrUnauthorized = &Error{http.StatusUnauthorized, "AUTH_REQUIRED", "请先登录。"}
	ErrNotFound     = &Error{http.StatusNotFound, "RESOURCE_NOT_FOUND", "请求的资源不存在。"}
	ErrInternal     = &Error{http.StatusInternalServerError, "INTERNAL_ERROR", "服务处理请求失败，请稍后重试。"}

	ErrAuthHeader         = &Error{http.StatusUnauthorized, "INVALID_AUTH_HEADER", "Authorization 请求头格式有误，请使用 Bearer 令牌。"}
	ErrInvalidToken       = &Error{http.StatusUnauthorized, "INVALID_ACCESS_TOKEN", "登录凭证无效或已过期，请重新登录。"}
	ErrRevokedToken       = &Error{http.StatusUnauthorized, "ACCESS_TOKEN_REVOKED", "登录凭证已失效，请重新登录。"}
	ErrInvalidCredentials = &Error{http.StatusUnauthorized, "INVALID_CREDENTIALS", "用户名或密码错误。"}
	ErrInvalidRefresh     = &Error{http.StatusUnauthorized, "INVALID_REFRESH_TOKEN", "刷新凭证无效，请重新登录。"}
	ErrUsernameTaken      = &Error{http.StatusConflict, "USERNAME_TAKEN", "用户名已被使用。"}

	ErrVideoNotFound   = &Error{http.StatusNotFound, "VIDEO_NOT_FOUND", "视频不存在。"}
	ErrCommentNotFound = &Error{http.StatusNotFound, "COMMENT_NOT_FOUND", "评论不存在。"}
	ErrParentNotFound  = &Error{http.StatusNotFound, "PARENT_COMMENT_NOT_FOUND", "当前视频下找不到该父评论。"}
	ErrDeleteComment   = &Error{http.StatusForbidden, "COMMENT_DELETE_FORBIDDEN", "只能删除自己发布的评论。"}
	ErrDeleteVideo     = &Error{http.StatusForbidden, "VIDEO_DELETE_FORBIDDEN", "只能删除自己发布的视频。"}
	ErrAlreadyLiked    = &Error{http.StatusConflict, "ALREADY_LIKED", "你已经给这个视频点过赞。"}
	ErrNotLiked        = &Error{http.StatusConflict, "NOT_LIKED", "你还没有给这个视频点赞。"}

	ErrUploadUnavailable = &Error{http.StatusServiceUnavailable, "UPLOAD_UNAVAILABLE", "上传服务暂时不可用，请稍后重试。"}
	ErrUploadNotFound    = &Error{http.StatusNotFound, "UPLOAD_SESSION_NOT_FOUND", "上传会话不存在或已过期，请重新上传。"}
	ErrUploadForbidden   = &Error{http.StatusForbidden, "UPLOAD_FORBIDDEN", "无权操作此上传会话。"}
	ErrFileTooLarge      = &Error{http.StatusRequestEntityTooLarge, "FILE_TOO_LARGE", "上传文件不能超过 200 MiB。"}
	ErrChunkHash         = &Error{http.StatusBadRequest, "CHUNK_HASH_MISMATCH", "分片校验失败，请重新上传该分片。"}
	ErrUploadIncomplete  = &Error{http.StatusConflict, "UPLOAD_INCOMPLETE", "仍有分片未上传，请补齐后再合并。"}

	ErrChatUpstream    = &Error{http.StatusBadGateway, "CHAT_UPSTREAM_ERROR", "聊天服务未能返回有效回复，请稍后重试。"}
	ErrChatUnavailable = &Error{http.StatusServiceUnavailable, "CHAT_UNAVAILABLE", "聊天服务暂时不可用，请稍后重试。"}
	ErrChatTimeout     = &Error{http.StatusGatewayTimeout, "CHAT_TIMEOUT", "聊天服务响应超时，请稍后重试。"}
)

// InvalidArgument identifies the field or constraint that the caller can correct.
func InvalidArgument(message string) *Error {
	return &Error{ErrValidation.status, ErrValidation.code, message}
}

func InvalidBody(err error) *Error {
	var fieldType *json.UnmarshalTypeError
	switch {
	case errors.Is(err, io.EOF):
		return &Error{ErrInvalidBody.status, ErrInvalidBody.code, "请求体不能为空。"}
	case errors.As(err, &fieldType) && fieldType.Field != "":
		return &Error{ErrInvalidBody.status, ErrInvalidBody.code, fieldType.Field + " 的字段类型不正确。"}
	default:
		return ErrInvalidBody
	}
}

func classify(err error) *Error {
	var public *Error
	if errors.As(err, &public) {
		return public
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrNotFound
	}
	return ErrInternal
}

func ClassifyHTTPStatus(err error) int {
	if err == nil {
		return http.StatusOK
	}
	return classify(err).status
}

func Write(c *gin.Context, err error) {
	WriteDetails(c, err, nil)
}

// WriteDetails preserves endpoint-specific fields such as upload progress.
func WriteDetails(c *gin.Context, err error, details gin.H) {
	public := classify(err)
	if public.status >= http.StatusInternalServerError {
		_ = c.Error(err)
	}
	if details == nil {
		details = gin.H{}
	}
	details["code"] = public.code
	details["error"] = public.message
	c.AbortWithStatusJSON(public.status, details)
}
