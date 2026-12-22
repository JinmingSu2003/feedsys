package worker

import (
	"context"
	"encoding/json"
	"errors"
	"feedsys/internal/feed"
	"feedsys/internal/follow"
	"feedsys/internal/infra/mq"
	rediscache "feedsys/internal/infra/redis"
	"feedsys/internal/search"
	"feedsys/internal/video"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

type VideoWorker struct {
	db            *gorm.DB
	tmq           *mq.TimelineMQ
	rmq           *mq.RabbitMQ
	cache         *rediscache.Client
	popularity    *feed.PopularityService
	searchService *search.SearchService
	feedPolicy    follow.FeedPolicy
	videoRepo     *video.VideoRepository
	followService *follow.FollowService

	// 可在启动前接入摘要生成器。未配置时保留已有摘要。
	Summarize func(context.Context, *video.Video) (string, error)
}

func NewVideoWorker(db *gorm.DB, tmq *mq.TimelineMQ, broker *mq.RabbitMQ, cache *rediscache.Client,
	policy follow.FeedPolicy, popularity *feed.PopularityService, index *search.SearchService) *VideoWorker {
	return &VideoWorker{
		db: db, tmq: tmq, rmq: broker, cache: cache,
		feedPolicy: policy, popularity: popularity, searchService: index,
		videoRepo:     video.NewVideoRepository(db),
		followService: follow.NewFollowService(follow.NewFollowRepo(db, cache)),
	}
}

func (vw *VideoWorker) StartVideoWorker(ctx context.Context) {
	go func() {
		for ctx.Err() == nil {
			n, err := vw.publishPending(ctx, vw.tmq.PublishVideo)
			if err != nil {
				log.Printf("video outbox: %v", err)
			}
			if err != nil || n == 0 {
				select {
				case <-ctx.Done():
					return
				case <-time.After(time.Second):
				}
			}
		}
	}()
}

func (vw *VideoWorker) publishPending(ctx context.Context, publish func(context.Context, mq.TimelineEvent) error) (int, error) {
	var msgs []video.OutboxMsg
	db := vw.db.WithContext(ctx)
	if err := db.Where("status = ?", video.OutboxPending).Order("id ASC").Limit(100).Find(&msgs).Error; err != nil {
		return 0, err
	}
	for i, msg := range msgs {
		pubCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		err := publish(pubCtx, mq.NewTimelineEvent(msg))
		cancel()
		if err != nil {
			return i, fmt.Errorf("publish event %d: %w", msg.ID, err)
		}
		// 只有收到 RabbitMQ 确认才清理。清理失败时以相同事件 ID 重投。
		if err := db.Delete(&msg).Error; err != nil {
			return i, fmt.Errorf("delete confirmed event %d: %w", msg.ID, err)
		}
	}
	return len(msgs), nil
}

func (vw *VideoWorker) StartVideoConsumerWorker(ctx context.Context) {
	go func() {
		for ctx.Err() == nil {
			err := vw.consume(ctx)
			if ctx.Err() != nil {
				return
			}
			log.Printf("video consumer disconnected: %v", err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(5 * time.Second):
			}
		}
	}()
}

func (vw *VideoWorker) consume(ctx context.Context) error {
	ch, err := vw.rmq.NewChannel()
	if err != nil {
		return err
	}
	defer ch.Close()
	if err := ch.Qos(10, 0, false); err != nil {
		return err
	}
	msgs, err := ch.ConsumeWithContext(ctx, mq.TimelineQueue, "", false, false, false, false, nil)
	if err != nil {
		return err
	}
	for msg := range msgs {
		if err := vw.handleDelivery(ctx, msg); err != nil {
			return err
		}
	}
	return amqp.ErrClosed
}

func (vw *VideoWorker) handleDelivery(ctx context.Context, msg amqp.Delivery) error {
	var event mq.TimelineEvent
	if err := json.Unmarshal(msg.Body, &event); err != nil {
		log.Printf("video consumer: invalid event %s: %v", msg.MessageId, err)
		return msg.Nack(false, false)
	}
	if event.VideoID == 0 || (event.EventType == video.EventDelete && event.AuthorID == 0) {
		log.Printf("video consumer: missing ID in event %s", event.EventID)
		return msg.Nack(false, false)
	}
	// 旧队列只有发布消息，没有 event_type。
	if event.EventType == "" && msg.RoutingKey == mq.TimelinePublishRK {
		event.EventType = video.EventPublish
	}
	for attempt := 1; attempt <= mq.MaxRetryCount; attempt++ {
		if ctx.Err() != nil {
			return msg.Nack(false, true)
		}
		var err error
		switch event.EventType {
		case video.EventPublish:
			err = vw.handlePublish(ctx, event.VideoID)
		case video.EventDelete:
			err = vw.handleDelete(ctx, event.VideoID, event.AuthorID)
		default:
			log.Printf("video consumer: unknown event type %q", event.EventType)
			return msg.Nack(false, false)
		}
		if err == nil {
			return msg.Ack(false)
		}
		log.Printf("video event %s (%s, video %d), attempt %d: %v", event.EventID, event.EventType, event.VideoID, attempt, err)
		if attempt == mq.MaxRetryCount {
			break
		}
		select {
		case <-ctx.Done():
			return msg.Nack(false, true)
		case <-time.After(time.Second << (attempt - 1)):
		}
	}
	return msg.Nack(false, ctx.Err() != nil)
}

func (vw *VideoWorker) handlePublish(ctx context.Context, id uint) error {
	v, err := vw.videoRepo.GetByID(ctx, id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil // 删除后到达的旧发布事件
	}
	if err != nil {
		return err
	}

	if err := vw.publishFeeds(ctx, v); err != nil {
		return err
	}
	if vw.Summarize != nil && v.AiSummary == "" {
		summaryCtx, cancel := context.WithTimeout(ctx, time.Minute)
		summary, err := vw.Summarize(summaryCtx, v)
		cancel()
		if err != nil {
			return err
		}
		if summary = strings.TrimSpace(summary); summary != "" {
			if err := vw.videoRepo.SetSummaryIfEmpty(ctx, id, summary); err != nil {
				return err
			}
			updated, err := vw.videoRepo.GetByID(ctx, id)
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return vw.handleDelete(ctx, id, v.AuthorID)
			}
			if err != nil {
				return err
			}
			v = updated
		}
	}
	if v.AiSummary != "" {
		if err := vw.invalidateVideo(ctx, id); err != nil {
			return err
		}
	}
	if vw.searchService != nil {
		indexCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		if err := vw.searchService.Add_Index(indexCtx, v); err != nil {
			return err
		}
	}

	// 另一消费者可能已在本次写入期间处理了删除事件。
	exists, err := vw.videoRepo.IsExist(ctx, id)
	if err != nil || exists {
		return err
	}
	return vw.handleDelete(ctx, id, v.AuthorID)
}

func (vw *VideoWorker) publishFeeds(ctx context.Context, v *video.Video) error {
	key := vw.cache.Key("feed:global_timeline")
	entry := redis.Z{Member: v.ID, Score: float64(v.CreateTime.UnixMilli())}
	if err := vw.cache.ZAdd(ctx, key, entry); err != nil {
		return err
	}
	if err := vw.cache.ZRemRangeByRank(ctx, key, 0, -1001); err != nil {
		return err
	}
	// ZINCRBY 0 只给新成员设初值。重投不能清零已有点赞和评论产生的热度。
	if err := vw.popularity.ChangePopularity(ctx, 0, v.ID); err != nil {
		return err
	}
	push, err := vw.shouldPush(ctx, v.AuthorID)
	if err != nil {
		return err
	}
	if push {
		return vw.updateInboxes(ctx, v.AuthorID, func(key string) error {
			return vw.cache.ZAdd(ctx, key, entry)
		})
	}
	if vw.feedPolicy.Mode == follow.ModeHybrid {
		if err := vw.cache.SetAddWithTTL(ctx, vw.cache.Key("feed:follow:read_author"), 7*24*time.Hour,
			strconv.FormatUint(uint64(v.AuthorID), 10)); err != nil {
			return err
		}
	}
	return vw.cache.ZAdd(ctx, vw.cache.Key("feed:follow:%d:outbox", v.AuthorID), entry)
}

func (vw *VideoWorker) shouldPush(ctx context.Context, authorID uint) (bool, error) {
	return vw.feedPolicy.ShouldPush(func() (uint, error) {
		return vw.followService.GetFollowerCounts(ctx, authorID)
	})
}

func (vw *VideoWorker) updateInboxes(ctx context.Context, authorID uint, update func(string) error) error {
	fans, err := vw.followService.GetFollowers(ctx, authorID)
	if err != nil {
		return err
	}
	for _, fan := range fans {
		if err := update(vw.cache.Key("feed:follow:%d:inbox", fan.FanID)); err != nil {
			return err
		}
	}
	return nil
}

func (vw *VideoWorker) invalidateVideo(ctx context.Context, id uint) error {
	return errors.Join(
		vw.cache.Del(ctx, vw.cache.Key("video:entity:%d", id)),
		vw.cache.Del(ctx, vw.cache.Key("video:detail:id=%d", id)),
	)
}

func (vw *VideoWorker) handleDelete(ctx context.Context, id, authorID uint) error {
	member := strconv.FormatUint(uint64(id), 10)
	err := errors.Join(
		vw.invalidateVideo(ctx, id),
		vw.cache.ZRem(ctx, vw.cache.Key("feed:global_timeline"), member),
		vw.popularity.DeletePopularity(ctx, id),
		vw.cache.ZRem(ctx, vw.cache.Key("feed:follow:%d:outbox", authorID), member),
	)
	if err != nil {
		return err
	}
	push, err := vw.shouldPush(ctx, authorID)
	if err != nil {
		return err
	}
	if push {
		if err := vw.updateInboxes(ctx, authorID, func(key string) error {
			return vw.cache.ZRem(ctx, key, member)
		}); err != nil {
			return err
		}
	}
	if vw.searchService != nil {
		indexCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		return vw.searchService.Delete_Index(indexCtx, id)
	}
	return nil
}
