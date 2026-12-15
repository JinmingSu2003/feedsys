package worker

import (
	"context"
	"encoding/json"
	"errors"
	"feedsys/internal/feed"
	"feedsys/internal/infra/mq"
	"feedsys/internal/infra/redis"
	"feedsys/internal/like"
	"feedsys/internal/video"
	"fmt"
	"log"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	"gorm.io/gorm"
)

type LikeWorker struct {
	ch      *amqp.Channel
	db      *gorm.DB
	popular *feed.PopularityService
	queue   string
	cache   *redis.Client
}

func NewLikeWorker(ch *amqp.Channel, db *gorm.DB, queue string, cache *redis.Client, popular *feed.PopularityService) *LikeWorker {
	return &LikeWorker{ch: ch, db: db, queue: queue, cache: cache, popular: popular}
}

func (w *LikeWorker) Run(ctx context.Context) error {
	if w.ch == nil {
		return errors.New("no channel")
	}
	if w.queue == "" {
		return errors.New("queue is needed")
	}
	deliveries, err := w.ch.ConsumeWithContext(
		ctx,
		w.queue,
		"",
		false,
		false,
		false,
		false,
		nil,
	)
	if err != nil {
		return fmt.Errorf("consume queue %s: %w", w.queue, err)
	}
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case d, ok := <-deliveries:
			if !ok {
				return errors.New("delivery has closed")
			}
			w.handleDelivery(ctx, d)
		}
	}
}

func (w *LikeWorker) handleDelivery(ctx context.Context, d amqp.Delivery) {
	for attempt := 1; attempt <= mq.MaxRetryCount; attempt++ {
		err := w.process(ctx, d.Body)
		if err == nil {
			_ = d.Ack(false)
			return
		}
		if ctx.Err() != nil {
			_ = d.Nack(false, true)
			return
		}
		if attempt == mq.MaxRetryCount {
			log.Printf("like worker: 处理 %d 次后仍失败，转入死信队列: %v", attempt, err)
			_ = d.Nack(false, false)
			return
		}

		wait := time.Duration(1<<uint(attempt-1)) * time.Second
		log.Printf("like worker: 处理失败，%v 后重试 (%d/%d): %v", wait, attempt, mq.MaxRetryCount, err)
		select {
		case <-ctx.Done():
			_ = d.Nack(false, true)
			return
		case <-time.After(wait):
		}
	}
}

func (w *LikeWorker) process(ctx context.Context, body []byte) error {
	var evt mq.LikeEvent
	if err := json.Unmarshal(body, &evt); err != nil {
		return nil
	}
	if evt.UserID == 0 || evt.VideoID == 0 {
		return nil
	}
	if evt.Action != "like" && evt.Action != "unlike" {
		return nil
	}

	err := w.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		videos := video.NewVideoRepository(tx)
		exists, err := videos.IsExist(ctx, evt.VideoID)
		if err != nil || !exists {
			return err
		}

		likes := like.NewLikeRepository(tx)
		if evt.Action == "like" {
			created, err := likes.LikeIgnoreDuplicate(ctx, &like.Like{
				VideoID:   evt.VideoID,
				AccountID: evt.UserID,
				CreatedAt: time.Now(),
			})
			if err != nil || !created {
				return err
			}
			if err := w.popular.ChangePopularity(ctx, 1, evt.VideoID); err != nil {
				return err
			}
			return videos.ChangeLikesCount(ctx, evt.VideoID, 1)
		}

		if err := w.popular.ChangePopularity(ctx, -1, evt.VideoID); err != nil {
			return err
		}

		deleted, err := likes.DeleteByVideoAndAccount(ctx, evt.VideoID, evt.UserID)
		if err != nil || !deleted {
			return err
		}
		return videos.ChangeLikesCount(ctx, evt.VideoID, -1)
	})
	if err != nil || w.cache == nil {
		return err
	}
	//删除redis中video元数据的缓存
	cacheCtx, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
	defer cancel()
	for _, key := range []string{
		w.cache.Key("video:entity:%d", evt.VideoID),
		w.cache.Key("video:detail:id=%d", evt.VideoID),
	} {
		if err := w.cache.Del(cacheCtx, key); err != nil {
			log.Printf("like worker: invalidate %s: %v", key, err)
		}
	}
	return nil
}
