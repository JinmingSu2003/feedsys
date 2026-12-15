package mq

import (
	"context"
	"errors"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

type TimelineMQ struct {
	ch *amqp.Channel
}

type TimelineEvent struct {
	EventID    string    `json:"event_id"`
	VideoID    uint      `json:"video_id"`
	AuthorID   uint      `json:"author_Id"`
	CreateTime int64     `json:"create_time"`
	OccurredAt time.Time `json:"occurred_at"`
}

const (
	timelineExchange   = "video.timeline.events"
	TimelineQueue      = "video.timeline.update.queue"
	timelineBindingKey = "video.timeline.*"
	timelinePublishRK  = "video.timeline.publish"
)

func NewTimelineMQ(base *RabbitMQ) (*TimelineMQ, error) {
	ch, err := base.NewChannel()
	if err != nil {
		return nil, err
	}
	if err := DeclareTopic(ch, timelineExchange, TimelineQueue, timelineBindingKey); err != nil {
		_ = ch.Close()
		return nil, err
	}
	return &TimelineMQ{ch: ch}, nil
}
func (tl *TimelineMQ) PublishVideo(ctx context.Context, videoID, authorID uint, createTime time.Time) error {
	if tl.ch == nil {
		return errors.New("timeline mq initial failed")
	}
	if videoID == 0 {
		return errors.New("need video id")
	}
	eventID, _ := newEventID(16)
	event := TimelineEvent{
		EventID:    eventID,
		VideoID:    videoID,
		AuthorID:   authorID,
		CreateTime: createTime.UnixMilli(),
		OccurredAt: time.Now(),
	}
	return PublishJSON(ctx, tl.ch, timelineExchange, timelinePublishRK, event)
}
