package worker

import (
	"context"
	"encoding/json"
	"errors"
	apierror "feedsys/internal/errors"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type SSEHub struct {
	mu      sync.Mutex
	clients map[uint][]chan *Notification
	db      *gorm.DB
}

type NotificationHub interface {
	Push(userID uint, n *Notification)
}

func NewSSEHub(db *gorm.DB) *SSEHub {
	return &SSEHub{clients: make(map[uint][]chan *Notification), db: db}
}

func (h *SSEHub) Push(userID uint, n *Notification) { //接收者是usrid
	h.mu.Lock()
	defer h.mu.Unlock()
	chs, ok := h.clients[userID] //当前user所拥有的所有chan
	if !ok {
		return
	}
	for _, ch := range chs {
		select {
		case ch <- n:
		default:
		}
	}
}

func (h *SSEHub) Subscribe(userID uint) chan *Notification {
	ch := make(chan *Notification, 20)
	h.mu.Lock()
	defer h.mu.Unlock()
	h.clients[userID] = append(h.clients[userID], ch)
	return ch
}

func (h *SSEHub) Unsubscribe(userID uint, ch chan *Notification) {
	h.mu.Lock()
	defer h.mu.Unlock()
	chs := h.clients[userID]
	for i, c := range chs {
		if c == ch {
			chs = append(chs[:i], chs[i+1:]...)
			if len(chs) == 0 {
				delete(h.clients, userID)
			} else {
				h.clients[userID] = chs
			}
			// 关闭时持有写锁，避免 Push 在关闭期间向这个 channel 发送通知。
			close(c)
			return
		}
	}
}

func sseAccountID(c *gin.Context) (uint, bool) {
	accountID, ok := c.Get("accountID")
	if !ok {
		return 0, false
	}
	userID, ok := accountID.(uint)
	return userID, ok && userID != 0
}

func (h *SSEHub) SSEHandler(c *gin.Context) {
	accountID, ok := sseAccountID(c)
	if !ok {
		apierror.Write(c, apierror.ErrUnauthorized)
		return
	}
	ch := h.Subscribe(accountID)
	defer h.Unsubscribe(accountID, ch)

	ctx := c.Request.Context()
	if expiresAt := c.GetTime("tokenExpiresAt"); !expiresAt.IsZero() {
		var cancel context.CancelFunc
		ctx, cancel = context.WithDeadline(ctx, expiresAt)
		defer cancel()
	}
	if ctx.Err() != nil {
		return
	}
	c.Writer.Header().Set("Content-Type", "text/event-stream")
	c.Writer.Header().Set("Cache-Control", "no-cache")
	c.Writer.Flush()

	heartbeat := time.NewTicker(30 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case n, ok := <-ch:
			if !ok {
				return
			}
			b, err := json.Marshal(n)
			if err != nil {
				continue
			}
			if _, err := fmt.Fprintf(c.Writer, "data: %s\n\n", b); err != nil {
				return
			}
			c.Writer.Flush()
		case <-heartbeat.C:
			if _, err := fmt.Fprint(c.Writer, ":keep-alive\n\n"); err != nil {
				return
			}
			c.Writer.Flush()
		}
	}

}

func (h *SSEHub) ListHandler(c *gin.Context) {
	userID, ok := sseAccountID(c)
	if !ok {
		apierror.Write(c, apierror.ErrUnauthorized)
		return
	}
	var notifications []Notification
	if err := h.db.WithContext(c.Request.Context()).
		Where("recipient_id = ?", userID).
		Order("created_at desc").
		Limit(50).
		Find(&notifications).Error; err != nil {
		apierror.Write(c, err)
		return
	}
	if notifications == nil {
		notifications = []Notification{}
	}
	c.JSON(200, gin.H{"notifications": notifications})

}

// MarkReadHandler 将当前账号的通知标为已读。提供 ID 时更新单条，省略时更新全部。
func (h *SSEHub) MarkReadHandler(c *gin.Context) {
	userID, ok := sseAccountID(c)
	if !ok {
		apierror.Write(c, apierror.ErrUnauthorized)
		return
	}

	var req struct {
		ID *uint `json:"id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		apierror.Write(c, apierror.InvalidBody(err))
		return
	}

	var err error
	if req.ID != nil {
		err = h.db.WithContext(c.Request.Context()).Model(&Notification{}).Where("id = ? AND recipient_id = ?", *req.ID, userID).Update("is_read", true).Error
	} else {
		err = h.db.WithContext(c.Request.Context()).Model(&Notification{}).Where("recipient_id = ?", userID).Update("is_read", true).Error
	}
	if err != nil {
		apierror.Write(c, err)
		return
	}
	c.JSON(200, gin.H{"message": "ok"})
}

// UnreadCountHandler 统计当前账号在数据库中的未读通知数量。
func (h *SSEHub) UnreadCountHandler(c *gin.Context) {
	userID, ok := sseAccountID(c)
	if !ok {
		apierror.Write(c, apierror.ErrUnauthorized)
		return
	}
	if c.Request.Context().Err() != nil { // 客户端已走，没必要再查库
		return
	}

	var count int64
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := h.db.WithContext(ctx).Model(&Notification{}).
		Where("recipient_id = ? AND is_read = ?", userID, false).Count(&count).Error; err != nil {
		apierror.Write(c, err)
		return
	}
	c.JSON(200, gin.H{"count": count})
}

func (h *SSEHub) RegisterRoutes(r *gin.Engine, group *gin.RouterGroup) {
	group.GET("/stream", h.SSEHandler)
	group.POST("/list", h.ListHandler)
	group.POST("/markRead", h.MarkReadHandler)
	group.POST("/unreadCount", h.UnreadCountHandler)
}

// 编译时检查 SSEHub 是否实现通知 Worker 使用的接口。
var _ NotificationHub = (*SSEHub)(nil)
