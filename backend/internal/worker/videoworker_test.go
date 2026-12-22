//go:build cgo

package worker

import (
	"context"
	"encoding/json"
	"errors"
	apierror "feedsys/internal/errors"
	"feedsys/internal/feed"
	"feedsys/internal/follow"
	"feedsys/internal/infra/mq"
	rediscache "feedsys/internal/infra/redis"
	"feedsys/internal/search"
	"feedsys/internal/video"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/elastic/go-elasticsearch/v9"
	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/redis/go-redis/v9"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func videoFixture(t *testing.T) (*VideoWorker, *video.VideoService, *redis.Client) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"))
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { sqlDB.Close() })
	if err := db.AutoMigrate(&video.Video{}, &video.OutboxMsg{}, &follow.Fan{}); err != nil {
		t.Fatal(err)
	}
	rdb := redis.NewClient(&redis.Options{Addr: miniredis.RunT(t).Addr()})
	t.Cleanup(func() { rdb.Close() })
	cache := rediscache.NewClient(rdb, "test:")
	popularity := feed.NewPopularityService(feed.NewFeedRepository(db), cache)
	w := NewVideoWorker(db, nil, nil, cache, follow.FeedPolicy{Mode: follow.ModePush}, popularity, nil)
	return w, video.NewVideoService(w.videoRepo, cache), rdb
}

func sampleVideo() *video.Video {
	return &video.Video{AuthorID: 7, Title: "test", PlayURL: "/v", CoverURL: "/c", CreateTime: time.UnixMilli(1700000000123)}
}

func TestVideoOutboxRollback(t *testing.T) {
	w, service, _ := videoFixture(t)
	ctx := t.Context()
	v := sampleVideo()
	if err := service.Publish(ctx, v); err != nil {
		t.Fatal(err)
	}
	if err := service.Delete(ctx, v.ID, 8); !errors.Is(err, apierror.ErrDeleteVideo) {
		t.Fatalf("unauthorized delete: %v", err)
	}
	if err := w.db.Exec("CREATE TRIGGER fail_event BEFORE INSERT ON outbox_msgs BEGIN SELECT RAISE(ABORT, 'outbox failed'); END").Error; err != nil {
		t.Fatal(err)
	}
	if err := service.Publish(ctx, sampleVideo()); err == nil {
		t.Fatal("publish committed without outbox")
	}
	if err := service.Delete(ctx, v.ID, v.AuthorID); err == nil {
		t.Fatal("delete committed without outbox")
	}
	var videos []video.Video
	var msgs []video.OutboxMsg
	if err := w.db.Find(&videos).Error; err != nil || len(videos) != 1 || videos[0].ID != v.ID {
		t.Fatalf("videos after rollback: %v %v", videos, err)
	}
	if err := w.db.Find(&msgs).Error; err != nil || len(msgs) != 1 || msgs[0].EventType != video.EventPublish {
		t.Fatalf("outbox after rollback: %v %v", msgs, err)
	}
}

type videoAck struct {
	acks, nacks int
	requeue     bool
}

func (a *videoAck) Ack(uint64, bool) error {
	a.acks++
	return nil
}

func (a *videoAck) Nack(_ uint64, _ bool, requeue bool) error {
	a.nacks++
	a.requeue = requeue
	return nil
}

func (a *videoAck) Reject(tag uint64, requeue bool) error {
	return a.Nack(tag, false, requeue)
}

func deliverVideo(t *testing.T, w *VideoWorker, evt mq.TimelineEvent) {
	t.Helper()
	body, err := json.Marshal(evt)
	if err != nil {
		t.Fatal(err)
	}
	ack := &videoAck{}
	if err := w.handleDelivery(t.Context(), amqp.Delivery{Body: body, Acknowledger: ack}); err != nil || ack.acks != 1 || ack.nacks != 0 {
		t.Fatalf("event %v: ack=%+v err=%v", evt, ack, err)
	}
}

func TestVideoOutboxLifecycle(t *testing.T) {
	w, service, rdb := videoFixture(t)
	ctx := t.Context()
	v := sampleVideo()
	if err := w.db.Create(&follow.Fan{UserID: v.AuthorID, FanID: 9}).Error; err != nil {
		t.Fatal(err)
	}
	if err := service.Publish(ctx, v); err != nil || v.ID == 0 {
		t.Fatalf("publish id=%d err=%v", v.ID, err)
	}

	var first mq.TimelineEvent
	_, err := w.publishPending(ctx, func(_ context.Context, e mq.TimelineEvent) error {
		first = e
		return errors.New("unconfirmed")
	})
	if err == nil {
		t.Fatal("ignored failed publish")
	}
	var events []mq.TimelineEvent
	collect := func(_ context.Context, e mq.TimelineEvent) error {
		events = append(events, e)
		return nil
	}
	if n, err := w.publishPending(ctx, collect); err != nil || n != 1 {
		t.Fatalf("retry n=%d err=%v", n, err)
	}
	pub := events[0]
	if pub.EventID == "" || pub.EventID != first.EventID || pub.VideoID != v.ID || pub.AuthorID != 7 ||
		pub.EventType != video.EventPublish || pub.CreateTime != v.CreateTime.UnixMilli() {
		t.Fatalf("unexpected publish event %+v", pub)
	}

	calls := 0
	w.Summarize = func(context.Context, *video.Video) (string, error) {
		calls++
		return "摘要", nil
	}
	deliverVideo(t, w, pub)
	if err := w.popularity.ChangePopularity(ctx, 5, v.ID); err != nil {
		t.Fatal(err)
	}
	deliverVideo(t, w, pub)
	stored, err := w.videoRepo.GetByID(ctx, v.ID)
	if err != nil || calls != 1 || stored.AiSummary != "摘要" {
		t.Fatalf("stored=%+v summary calls=%d err=%v", stored, calls, err)
	}

	keys := map[string]float64{
		"test:feed:global_timeline": float64(pub.CreateTime),
		"test:feed:popularity_line": 5,
		"test:feed:follow:9:inbox":  float64(pub.CreateTime),
	}
	for key, score := range keys {
		if got, err := rdb.ZScore(ctx, key, "1").Result(); err != nil || got != score {
			t.Fatalf("%s score=%v want=%v err=%v", key, got, score, err)
		}
		if err := rdb.ZAdd(ctx, key, redis.Z{Member: "other", Score: 4}).Err(); err != nil {
			t.Fatal(err)
		}
	}
	if err := rdb.MSet(ctx, "test:video:entity:1", "old", "test:video:detail:id=1", "old").Err(); err != nil {
		t.Fatal(err)
	}
	if err := service.Delete(ctx, v.ID, v.AuthorID); err != nil {
		t.Fatal(err)
	}
	if err := service.Delete(ctx, v.ID, v.AuthorID); !errors.Is(err, apierror.ErrVideoNotFound) {
		t.Fatalf("second delete: %v", err)
	}
	if n, err := w.publishPending(ctx, collect); err != nil || n != 1 {
		t.Fatalf("delete n=%d err=%v", n, err)
	}
	del := events[1]
	if del.EventType != video.EventDelete || del.AuthorID != 7 || del.VideoID != v.ID || del.CreateTime <= pub.CreateTime {
		t.Fatalf("unexpected delete event %+v", del)
	}
	deliverVideo(t, w, del)
	deliverVideo(t, w, del)
	deliverVideo(t, w, pub)
	if exists, err := w.videoRepo.IsExist(ctx, v.ID); err != nil || exists {
		t.Fatalf("deleted video exists=%v err=%v", exists, err)
	}
	if n, err := rdb.Exists(ctx, "test:video:entity:1", "test:video:detail:id=1").Result(); err != nil || n != 0 {
		t.Fatalf("stale metadata=%v err=%v", n, err)
	}
	for key := range keys {
		if got, err := rdb.ZRange(ctx, key, 0, -1).Result(); err != nil || len(got) != 1 || got[0] != "other" {
			t.Fatalf("%s after deletion: %v err=%v", key, got, err)
		}
	}
	if n, err := w.publishPending(ctx, collect); err != nil || n != 0 {
		t.Fatalf("pending after confirm: %v %v", n, err)
	}
}

func TestVideoInvalidMessages(t *testing.T) {
	w := &VideoWorker{}
	for _, body := range []string{
		"{",
		`{"event_type":"video_publish"}`,
		`{"video_id":1,"event_type":"unknown"}`,
		`{"video_id":1,"event_type":"video_delete"}`,
	} {
		ack := &videoAck{}
		err := w.handleDelivery(t.Context(), amqp.Delivery{Body: []byte(body), Acknowledger: ack})
		if err != nil || ack.acks != 0 || ack.nacks != 1 || ack.requeue {
			t.Fatalf("invalid event %s: ack=%+v err=%v", body, ack, err)
		}
	}
}

func TestVideoLegacyPublishAndSearch(t *testing.T) {
	w, service, rdb := videoFixture(t)
	w.feedPolicy.Mode = follow.ModePull
	ctx := t.Context()
	var puts, deletes atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		rw.Header().Set("X-Elastic-Product", "Elasticsearch")
		rw.Header().Set("Content-Type", "application/json")
		if r.URL.Path != "/videos/_doc/1" {
			t.Errorf("unexpected index path %s", r.URL.Path)
		}
		switch r.Method {
		case "PUT":
			puts.Add(1)
			var doc map[string]any
			if err := json.NewDecoder(r.Body).Decode(&doc); err != nil || doc["aisummary"] != "existing" {
				t.Errorf("index document=%v err=%v", doc, err)
			}
			fmt.Fprint(rw, `{"result":"created"}`)
		case "DELETE":
			deletes.Add(1)
			rw.WriteHeader(http.StatusNotFound)
			fmt.Fprint(rw, `{"result":"not_found"}`)
		default:
			t.Errorf("unexpected method %s", r.Method)
		}
	}))
	defer server.Close()
	client, err := elasticsearch.NewTyped(elasticsearch.WithAddresses(server.URL))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close(ctx)
	w.searchService = search.NewSearchService(client, nil)
	v := sampleVideo()
	v.AiSummary = "existing"
	if err := service.Publish(ctx, v); err != nil {
		t.Fatal(err)
	}
	ack := &videoAck{}
	err = w.handleDelivery(ctx, amqp.Delivery{
		Acknowledger: ack, RoutingKey: mq.TimelinePublishRK,
		Body: []byte(`{"video_id":1,"author_Id":7,"create_time":1000}`),
	})
	if err != nil || ack.acks != 1 || puts.Load() != 1 {
		t.Fatalf("legacy delivery ack=%+v puts=%d err=%v", ack, puts.Load(), err)
	}
	key := "test:feed:follow:7:outbox"
	if score, err := rdb.ZScore(ctx, key, "1").Result(); err != nil || score != float64(v.CreateTime.UnixMilli()) {
		t.Fatalf("pull feed score=%v err=%v", score, err)
	}
	if err := service.Delete(ctx, v.ID, v.AuthorID); err != nil {
		t.Fatal(err)
	}
	deliverVideo(t, w, mq.TimelineEvent{VideoID: v.ID, AuthorID: v.AuthorID, EventType: video.EventDelete})
	if n, err := rdb.ZCard(ctx, key).Result(); err != nil || n != 0 || deletes.Load() != 1 {
		t.Fatalf("outbox entries=%d index deletes=%d err=%v", n, deletes.Load(), err)
	}
}
