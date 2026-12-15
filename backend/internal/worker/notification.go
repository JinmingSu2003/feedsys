package worker

import (
	"context"
	"encoding/json"
	"errors"
	"feedsys/internal/infra/mq"
	"fmt"
	"log"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Notification struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	EventID     *string   `gorm:"size:64;uniqueIndex" json:"-"`
	RecipientID uint      `gorm:"index;not null" json:"recipient_id"`
	SenderID    uint      `gorm:"not null" json:"sender_id"`
	Type        string    `gorm:"type:varchar(50);not null" json:"type"`
	TargetID    uint      `json:"target_id"`
	Content     string    `gorm:"type:varchar(255)" json:"content"`
	IsRead      bool      `gorm:"default:false" json:"is_read"`
	CreatedAt   time.Time `gorm:"autoCreateTime" json:"created_at"`
}

type NotificationWorker struct {
	ch     *amqp.Channel
	db     *gorm.DB
	queue  string
	ssehub *SSEHub
}

func NewNotificationWorker(ch *amqp.Channel, db *gorm.DB, queue string, ssehub *SSEHub) *NotificationWorker {
	return &NotificationWorker{ch: ch, db: db, queue: queue, ssehub: ssehub}
}

func (w *NotificationWorker) Run(ctx context.Context) error {
	if w == nil || w.ch == nil || w.db == nil {
		return errors.New("notification worker is not initialized")
	}
	if w.queue == "" {
		return errors.New("queue is required")
	}
	deliveries, err := w.ch.Consume(w.queue, "", false, false, false, false, nil)
	if err != nil {
		return err
	}
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case d, ok := <-deliveries:
			if !ok {
				return errors.New("deliveries channel closed")
			}
			w.handleDelivery(ctx, d)
		}
	}
}

func (w *NotificationWorker) handleDelivery(ctx context.Context, d amqp.Delivery) {
	const maxRetries = 3
	for i := 0; i <= maxRetries; i++ {
		select {
		case <-ctx.Done():
			_ = d.Nack(false, true) //multiple = false：只处理当前这条消息 requeue：true放回队列
			return
		default:
		}
		if err := w.process(ctx, d); err != nil {
			if i >= maxRetries {
				log.Printf("notification worker: 重试 %d 次后仍失败, 丢弃: %v", maxRetries, err)
				_ = d.Ack(false)
				return
			}
			wait := time.Duration(1<<uint(i)) * time.Second
			log.Printf("notification worker: 处理失败, %v 后重试 (%d/%d): %v", wait, i+1, maxRetries, err)
			time.Sleep(wait)
			continue
		}
		_ = d.Ack(false)
		return
	}
}

func (w *NotificationWorker) process(ctx context.Context, d amqp.Delivery) error {
	body := d.Body
	if len(body) == 0 {
		return nil
	}
	routingKey := d.RoutingKey

	var notif *Notification

	switch {
	case routingKey == "like.like":
		var evt mq.LikeEvent
		if err := json.Unmarshal(body, &evt); err != nil {
			return nil
		}
		if evt.UserID == 0 || evt.VideoID == 0 {
			return nil
		}
		var authorID uint
		if err := w.db.WithContext(ctx).Model(&struct {
			ID       uint
			AuthorID uint
		}{}).Table("videos").Where("id = ?", evt.VideoID).Select("author_id").Scan(&authorID).Error; err != nil {
			return err
		}
		if authorID == 0 || authorID == evt.UserID {
			return nil
		}
		notif = &Notification{RecipientID: authorID, SenderID: evt.UserID,
			Type: "like", TargetID: evt.VideoID,
			Content: fmt.Sprintf("%d点赞了您的视频", evt.UserID)}
		if evt.EventID != "" {
			notif.EventID = &evt.EventID
		}
	case routingKey == "comment.publish":
		var evt mq.CommentEvent
		if err := json.Unmarshal(body, &evt); err != nil {
			return err
		}
		query := w.db.WithContext(ctx)
		if evt.ParentID == 0 {
			query = query.Table("videos").Where("id = ?", evt.VideoID)
		} else {
			query = query.Table("comments").Where("id = ? AND video_id = ?", evt.ParentID, evt.VideoID)
		}
		var recipientID uint
		if err := query.Select("author_id").Scan(&recipientID).Error; err != nil {
			return err
		}
		if recipientID == 0 {
			return nil
		}

		notif = &Notification{
			RecipientID: recipientID,
			SenderID:    evt.AuthorID,
			Type:        "comment",
			Content:     evt.Content,
			TargetID:    evt.VideoID,
		}

	}
	if notif == nil {
		return nil
	}
	result := w.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(notif)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected > 0 && w.ssehub != nil {
		w.ssehub.Push(notif.RecipientID, notif)
	}

	return nil
}

func GetNotification(ctx context.Context, db *gorm.DB, rmq *mq.RabbitMQ, ssehub *SSEHub) error {
	if err := db.WithContext(ctx).AutoMigrate(&Notification{}); err != nil {
		return fmt.Errorf("initialize notifications table: %w", err)
	}
	go func() {
		for ctx.Err() == nil {
			ch, err := rmq.NewChannel()
			if err == nil {
				w := NewNotificationWorker(ch, db, mq.LikeNotificationQueue, ssehub)
				err = w.Run(ctx)
				_ = ch.Close()
			}
			if err != nil && ctx.Err() == nil {
				log.Printf("notification worker stopped: %v", err)
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(5 * time.Second):
			}
		}
	}()
	go func() {
		for ctx.Err() == nil {
			ch, err := rmq.NewChannel()
			if err == nil {
				w := NewNotificationWorker(ch, db, mq.CommentNotificationQueue, ssehub)
				err = w.Run(ctx)
				_ = ch.Close()
			}
			if err != nil && ctx.Err() == nil {
				log.Printf("notification worker stopped: %v", err)
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(5 * time.Second):
			}
		}
	}()
	return nil
}
