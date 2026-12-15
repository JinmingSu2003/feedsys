package worker

import (
	"context"
	"encoding/json"
	"feedsys/internal/follow"
	"feedsys/internal/infra/mq"
	rediscache "feedsys/internal/infra/redis"
	"feedsys/internal/video"
	"fmt"
	"log"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

type Publisher struct {
	cache         *rediscache.Client
	followService *follow.FollowService
	feedPolicy    follow.FeedPolicy
	db            *gorm.DB
	tmq           *mq.TimelineMQ
	queueName     string
	rmq           *mq.RabbitMQ
}

func NewPublisher(db *gorm.DB, tmq *mq.TimelineMQ, queueName string, cache *rediscache.Client, rmq *mq.RabbitMQ, policy follow.FeedPolicy) *Publisher {
	return &Publisher{
		cache:         cache,
		followService: follow.NewFollowService(follow.NewFollowRepo(db, cache)),
		feedPolicy:    policy,
		db:            db,
		tmq:           tmq,
		queueName:     queueName,
		rmq:           rmq,
	}
}

func (fp *Publisher) StartMQ() {
	if fp.db == nil || fp.tmq == nil {
		log.Panicln("db mq erro")
		return
	}
	go func() {
		for {
			var msgs []struct {
				video.OutboxMsg
				AuthorID uint
			}
			err := fp.db.Model(&video.OutboxMsg{}).
				Select("outbox_msgs.*, COALESCE(videos.author_id, 0) AS author_id").
				Joins("LEFT JOIN videos ON videos.id = outbox_msgs.video_id").
				Where("outbox_msgs.status = ?", "pending").
				Order("outbox_msgs.create_time ASC").Limit(100).Find(&msgs).Error
			if err != nil || len(msgs) == 0 {
				time.Sleep(1 * time.Second)
				continue
			}
			for _, msg := range msgs {
				err := fp.tmq.PublishVideo(context.Background(), msg.VideoID, msg.AuthorID, msg.CreateTime)
				if err != nil {
					log.Printf("投递MQ失败: VideoID: %d, err: %v", msg.VideoID, err)
				} else {
					delet_err := fp.db.Delete(&msg.OutboxMsg).Error
					if delet_err != nil {
						log.Printf("删除数据库失败: VideoID: %d, err: %v", msg.VideoID, delet_err)
					}
				}

			}

		}
	}()
}

func (fp *Publisher) StartConsumerMQ() {
	go func() {
		for {
			ch, err := fp.rmq.NewChannel()
			if err != nil {
				log.Printf("建立连接失败 5s后重试")
				time.Sleep(5 * time.Second)
				continue
			}
			if err := ch.Qos(10, 0, false); err != nil {
				log.Printf("Timeline consumer: QoS 设置失败: %v", err)
			}
			msgs, err := ch.Consume(fp.queueName, "", false, false, false, false, nil)
			if err != nil {
				log.Printf("Timeline consumer: 注册消费失败: %v, 5秒后重试", err)
				ch.Close()
				time.Sleep(5 * time.Second)
				continue
			}
			for msg := range msgs {
				var event mq.TimelineEvent
				if err := json.Unmarshal(msg.Body, &event); err != nil {
					log.Printf("unmarshal失败")
					msg.Ack(false)
					continue
				}
				ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
				timelineKey := fp.cache.Key("feed:global_timeline")
				err = fp.cache.ZAdd(ctx, timelineKey, redis.Z{
					Score:  float64(event.CreateTime),
					Member: fmt.Sprintf("%d", event.VideoID),
				})
				if err != nil {
					log.Printf("Timeline consumer: 写入Zset失败: %v", err)
					msg.Nack(false, true)
					cancel()
					continue
				}
				if err := fp.cache.ZRemRangeByRank(ctx, timelineKey, 0, -1001); err != nil {
					log.Printf("Timeline consumer: ZRem失败: %v", err)
				}

				cancel()
				if event.AuthorID != 0 {
					if err := fp._process_feed(context.Background(), event.VideoID, event.AuthorID, uint64(event.CreateTime)); err != nil {
						log.Printf("Timeline consumer: 写入关注流失败: VideoID: %d, err: %v", event.VideoID, err)
						msg.Nack(false, true)
						continue
					}
				}
				msg.Ack(false)
			}
			ch.Close()
			log.Printf("Timeline consumer: Channel 断开, 5秒后重连...")
			time.Sleep(5 * time.Second)

		}

	}()

}

func (fp *Publisher) _process_feed(ctx context.Context, video_id uint, video_author uint, t uint64) error {
	push, err := fp.feedPolicy.ShouldPush(func() (uint, error) {
		return fp.followService.GetFollowerCounts(ctx, video_author)
	})
	if err != nil {
		return err
	}
	if push {
		//写扩散
		followers, err := fp.followService.GetFollowers(ctx, video_author)
		if err != nil {
			return err
		}
		for _, follow := range followers {
			if err := fp.WriterPublish(ctx, follow.FanID, video_id, t); err != nil {
				return err
			}
		}
	} else {
		//读扩散
		if err := fp.ReadPublish(ctx, video_author, video_id, t); err != nil {
			return err
		}

	}
	return nil
}

//ReadPublish

func (fp *Publisher) ReadPublish(ctx context.Context, usr_id uint, video_id uint, t uint64) error {
	//usrid是发出视频的
	cacheKey := fp.cache.Key("feed:follow:%d:outbox", usr_id)
	cacheCtx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if fp.feedPolicy.Mode == follow.ModeHybrid {
		if err := fp._read_tag(usr_id); err != nil {
			return err
		}
	}
	return fp.cache.ZAdd(cacheCtx, cacheKey, redis.Z{
		Member: video_id,
		Score:  float64(t),
	})
}

//writerPublish

func (fp *Publisher) WriterPublish(ctx context.Context, usr_id uint, video_id uint, t uint64) error {
	//usrid是接收视频的
	cacheKey := fp.cache.Key("feed:follow:%d:inbox", usr_id)
	cacheCtx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	return fp.cache.ZAdd(cacheCtx, cacheKey, redis.Z{
		Member: video_id,
		Score:  float64(t),
	})
}

func (fp *Publisher) _read_tag(author_id uint) error {
	cacheKey := fp.cache.Key("feed:follow:read_author")
	cacheCtx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	return fp.cache.SetAddWithTTL(cacheCtx, cacheKey, 7*24*time.Hour, strconv.FormatUint(uint64(author_id), 10))
}
