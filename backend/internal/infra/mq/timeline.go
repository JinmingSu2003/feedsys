package mq

import (
	"context"
	"encoding/json"
	"errors"
	"feedsys/internal/video"
	"fmt"
	"strconv"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

// TimelineMQ 的发布通道由单个 Outbox 轮询协程使用，每次只等待一条确认。
type TimelineMQ struct {
	base    *RabbitMQ
	ch      *amqp.Channel
	returns <-chan amqp.Return
}

type TimelineEvent struct {
	EventID    string    `json:"event_id"`
	EventType  string    `json:"event_type"`
	VideoID    uint      `json:"video_id"`
	AuthorID   uint      `json:"author_id"`
	CreateTime int64     `json:"create_time"`
	OccurredAt time.Time `json:"occurred_at"`
}

const (
	timelineExchange   = "video.timeline.events"
	TimelineQueue      = "video.timeline.update.queue"
	timelineBindingKey = "video.timeline.*"
	TimelinePublishRK  = "video.timeline.publish"
	timelineDeleteRK   = "video.timeline.delete"
)

func NewTimelineMQ(base *RabbitMQ) (*TimelineMQ, error) {
	tl := &TimelineMQ{base: base}
	if err := tl.open(); err != nil {
		return nil, err
	}
	return tl, nil
}

func (tl *TimelineMQ) open() error {
	ch, err := tl.base.NewChannel()
	if err != nil {
		return err
	}
	if err := DeclareTopic(ch, timelineExchange, TimelineQueue, timelineBindingKey); err != nil {
		_ = ch.Close()
		return err
	}
	if err := ch.Confirm(false); err != nil {
		_ = ch.Close()
		return err
	}
	tl.ch = ch
	tl.returns = ch.NotifyReturn(make(chan amqp.Return, 1))
	return nil
}

func NewTimelineEvent(msg video.OutboxMsg) TimelineEvent {
	kind := msg.EventType
	if kind == "video_published" { // 兼容升级前的待投递记录
		kind = video.EventPublish
	}
	return TimelineEvent{
		EventID:    strconv.FormatUint(uint64(msg.ID), 10),
		EventType:  kind,
		VideoID:    msg.VideoID,
		AuthorID:   msg.AuthorID,
		CreateTime: msg.CreateTime.UnixMilli(),
		OccurredAt: msg.CreateTime,
	}
}

func (tl *TimelineMQ) PublishVideo(ctx context.Context, event TimelineEvent) error {
	if tl == nil || tl.ch == nil {
		return errors.New("timeline publisher not initialized")
	}
	if tl.ch.IsClosed() {
		if err := tl.open(); err != nil {
			return err
		}
	}
	key := TimelinePublishRK
	if event.EventType == video.EventDelete {
		key = timelineDeleteRK
	}
	body, err := json.Marshal(event)
	if err != nil {
		return err
	}
	confirmation, err := tl.ch.PublishWithDeferredConfirmWithContext(ctx, timelineExchange, key, true, false, amqp.Publishing{
		ContentType: "application/json", DeliveryMode: amqp.Persistent,
		MessageId: event.EventID, Timestamp: time.Now(), Body: body,
	})
	if err != nil {
		return err
	}
	ack, err := confirmation.WaitContext(ctx)
	if err != nil {
		// 超时后不能让迟到的 basic.return 与下一条消息混淆。
		_ = tl.ch.Close()
		return err
	}
	// mandatory 消息无法路由时，RabbitMQ 先发 basic.return，再确认投递。
	select {
	case returned, ok := <-tl.returns:
		if !ok {
			return amqp.ErrClosed
		}
		return fmt.Errorf("timeline event %s returned: %s", event.EventID, returned.ReplyText)
	default:
	}
	if !ack {
		return errors.New("timeline publish not acknowledged")
	}
	return nil
}
