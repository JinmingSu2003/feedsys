package worker

import (
	"context"
	"encoding/json"
	"errors"
	"feedsys/internal/comment"
	"feedsys/internal/feed"
	"feedsys/internal/infra/mq"

	amqp "github.com/rabbitmq/amqp091-go"
)

type CommentWorker struct {
	ch      *amqp.Channel
	db      *comment.CommentRepository
	popular *feed.PopularityService
	queue   string
}

func NewCommentWorker(ch *amqp.Channel, db *comment.CommentRepository, queue string, popular *feed.PopularityService) *CommentWorker {
	return &CommentWorker{ch: ch, db: db, queue: queue, popular: popular}
}

func (cw *CommentWorker) Run(ctx context.Context) error {
	if cw.ch == nil {
		return errors.New("need ch")
	}
	if cw.queue == "" {
		return errors.New("need queue name")
	}
	if cw.db == nil {
		return errors.New("need db")
	}
	deliveries, err := cw.ch.ConsumeWithContext(ctx, cw.queue, "", false, false, false, false, nil)
	if err != nil {
		return err
	}
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case d, ok := <-deliveries:
			if !ok {
				return errors.New("delivery has closed")
			}
			cw.handleDelivery(ctx, d)
		}

	}
}

func (cw *CommentWorker) handleDelivery(ctx context.Context, d amqp.Delivery) {
	dBody := d.Body
	var commentEvent mq.CommentEvent
	if err := json.Unmarshal(dBody, &commentEvent); err != nil {
		_ = d.Nack(false, true)
		return
	}
	comment := comment.Comment{
		ID:          commentEvent.CommentID,
		TopParentID: commentEvent.TopParentID,
		ParentID:    commentEvent.ParentID,
		Username:    commentEvent.Username,
		VideoID:     commentEvent.VideoID,
		AuthorID:    commentEvent.AuthorID,
		Content:     commentEvent.Content,
		CreatedAt:   commentEvent.OccurredAt,
	}
	maxTries := 3
	for i := 0; i < maxTries; i++ {
		if i >= maxTries {
			_ = d.Nack(false, false)
			return
		}
		switch {
		case commentEvent.Action == "publish":
			if err := cw.popular.ChangePopularity(ctx, 2, comment.VideoID); err != nil {
				return
			}
			if err := cw.db.CreateComment(ctx, &comment); err == nil {
				d.Ack(false)
				return
			}
		case commentEvent.Action == "delete":
			if err := cw.popular.ChangePopularity(ctx, -2, comment.VideoID); err != nil {
				return
			}
			if err := cw.db.DeleteComment(ctx, &comment); err == nil {
				d.Ack(false)
				return
			}
		}
	}

}
