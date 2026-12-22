package app

import (
	"context"
	"feedsys/internal/infra/mysql"
	"feedsys/internal/like"
	"feedsys/web"
	"fmt"
	"log"
	"os"
	"time"

	agentpb "feedsys/agent/rpc"
	"feedsys/internal/account"
	"feedsys/internal/api"
	"feedsys/internal/comment"
	"feedsys/internal/config"
	"feedsys/internal/feed"
	"feedsys/internal/follow"
	"feedsys/internal/history"
	"feedsys/internal/infra/elasticsearch"
	"feedsys/internal/infra/mq"
	rediscache "feedsys/internal/infra/redis"
	"feedsys/internal/search"
	"feedsys/internal/video"
	"feedsys/internal/worker"

	"github.com/gin-gonic/gin"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func Run(initDB bool) error {
	feedPolicy, err := follow.FeedPolicyFromEnv()
	if err != nil {
		return err
	}
	db, sqlDB, err := mysql.Open()
	if err != nil {
		return err
	}
	defer sqlDB.Close()

	if initDB {
		if err := db.AutoMigrate(&account.Account{}, &video.Video{}, &like.Like{}, &video.OutboxMsg{}, &history.Userhistory{}, &follow.Follow{}, &follow.Fan{}, &comment.Comment{}); err != nil {
			return fmt.Errorf("initialize database tables: %w", err)
		}
	}

	cfg := config.DefaultLocalConfig()
	redisClient, err := rediscache.NewFromEnv(&cfg.Redis)
	if err != nil {
		return fmt.Errorf("initialize Redis client: %w", err)
	}
	defer redisClient.Close()

	brokerURL := os.Getenv("RABBITMQ_URL")
	if brokerURL == "" {
		brokerURL = "amqp://admin:password123@127.0.0.1:5672"
	}
	broker, err := mq.NewRabbitMQ(brokerURL)
	if err != nil {
		return fmt.Errorf("connect to RabbitMQ: %w", err)
	}
	defer broker.Close()

	timelineMQ, err := mq.NewTimelineMQ(broker)
	if err != nil {
		return fmt.Errorf("initialize timeline queue: %w", err)
	}

	likeMQ, err := mq.NewLikeMQ(broker)
	if err != nil {
		return fmt.Errorf("initialize like queue: %w", err)
	}
	likeChannel, err := broker.NewChannel()
	if err != nil {
		return fmt.Errorf("open like consumer channel: %w", err)
	}
	defer likeChannel.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	popularity := feed.NewPopularityService(feed.NewFeedRepository(db), redisClient)
	likeWorker := worker.NewLikeWorker(likeChannel, db, mq.LikeQueue, redisClient, popularity)
	go func() {
		if err := likeWorker.Run(ctx); err != nil && ctx.Err() == nil {
			log.Printf("like worker stopped: %v", err)
		}
	}()

	ssehub := worker.NewSSEHub(db)
	if err := worker.GetNotification(ctx, db, broker, ssehub); err != nil {
		return err
	}
	var searchService *search.SearchService
	es, err := elasticsearch.Open()
	if err == nil {
		defer es.Close(ctx)
		searchService = search.NewSearchService(es, feed.NewFeedService(feed.NewFeedRepository(db), redisClient))
		indexCtx, cancelIndex := context.WithTimeout(ctx, 10*time.Second)
		err = searchService.Ensure_Index(indexCtx)
		cancelIndex()
	}
	if err != nil {
		log.Printf("视频搜索未启用: %v", err)
		searchService = nil
	}
	videoWorker := worker.NewVideoWorker(db, timelineMQ, broker, redisClient, feedPolicy, popularity, searchService)
	videoWorker.StartVideoConsumerWorker(ctx)
	videoWorker.StartVideoWorker(ctx)

	commentChannel, _ := broker.NewChannel()
	commentRepo := comment.NewCommentRepository(db, redisClient)

	commentWorker := worker.NewCommentWorker(commentChannel, commentRepo, "comment.events", popularity)
	commentMQ, _ := mq.NewCommentMQ(broker)
	go commentWorker.Run(ctx)

	agentChannel, err := broker.NewChannel()
	if err != nil {
		return fmt.Errorf("open agent publisher channel: %w", err)
	}
	defer agentChannel.Close()
	agentMQ, err := mq.NewAgentMQ(agentChannel)
	if err != nil {
		return fmt.Errorf("initialize agent queue: %w", err)
	}
	agentConsumerChannel, err := broker.NewChannel()
	if err != nil {
		return fmt.Errorf("open agent consumer channel: %w", err)
	}
	defer agentConsumerChannel.Close()

	commentService := comment.NewCommentService(commentRepo, video.NewVideoRepository(db), commentMQ)

	conn, err := grpc.NewClient(
		"127.0.0.1:50051",
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		return fmt.Errorf("initialize agent gRPC client: %w", err)
	}
	defer conn.Close()

	agentClient := agentpb.NewAgentServiceClient(conn)
	agentWorker := worker.NewAgentWorker(
		agentConsumerChannel,
		mq.AgentQueue,
		commentRepo,
		commentService,
		agentClient,
	)

	// agentWorker := worker.NewAgentWorker(agentConsumerChannel, mq.AgentQueue, commentRepo, commentService)
	go func() {
		if err := agentWorker.Run(ctx); err != nil && ctx.Err() == nil {
			log.Printf("agent worker stopped: %v", err)
		}
	}()

	r := gin.Default()
	api.RegisterAccountRoutes(r, db, redisClient)
	api.RegisterVideoRoutes(r, db, redisClient, likeMQ)
	api.RegisterSearchRoutes(r, searchService)
	api.RegisterFeedRoutes(r, db, redisClient, feedPolicy)
	api.RegisterFollowRoutes(r, db, redisClient)
	api.RegisterHistoryRoutes(r, db, redisClient)
	api.RegisterNotificationRoutes(r, db, redisClient, ssehub)
	api.RegisterCommentRoutes(r, redisClient, db, commentMQ)
	api.RegisterAgentRoutes(r, db, redisClient, agentMQ, agentClient)
	web.Register(r)
	return r.Run(":9090")
}
