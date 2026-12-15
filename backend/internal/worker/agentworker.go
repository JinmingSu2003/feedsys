package worker

import (
	"context"
	"encoding/json"
	"errors"
	agentpb "feedsys/agent/rpc"
	"feedsys/internal/ai"
	"feedsys/internal/comment"
	"strings"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

type Agentworker struct {
	ch             *amqp.Channel
	queue          string
	commentDb      *comment.CommentRepository
	commentService *comment.CommentService
	agentClient    agentpb.AgentServiceClient
}

type Reply struct {
	Content string `json:"content"`
}

type AgentRequest struct {
	UserID  uint   `json:"user_id"`
	Message string `json:"message"`
	VideoID uint   `json:"video_id,omitempty"`
}

func NewAgentWorker(ch *amqp.Channel, queue string, commentRepo *comment.CommentRepository, commentService *comment.CommentService, agentclient agentpb.AgentServiceClient) *Agentworker {
	return &Agentworker{
		ch:             ch,
		queue:          queue,
		commentDb:      commentRepo,
		commentService: commentService,
		agentClient:    agentclient,
	}
}

func (aw *Agentworker) Run(ctx context.Context) error {
	if aw.ch == nil {
		return errors.New("no channel")
	}
	if aw.commentDb == nil || aw.commentService == nil {
		return errors.New("agent worker requires a comment repository and service")
	}
	deliveries, err := aw.ch.ConsumeWithContext(ctx, aw.queue, "", false, false, false, false, nil)
	if err != nil {
		return err
	}
	for {
		select {
		case <-ctx.Done():
			return errors.New("quit")
		case d, ok := <-deliveries:
			if !ok {
				return errors.New("delivery has closed")
			}
			err := aw.handleDelivery(ctx, d)
			if err != nil {
				d.Nack(false, false)
			}
			d.Ack(false)
		}

	}
}

func (aw *Agentworker) handleDelivery(ctx context.Context, d amqp.Delivery) error {
	dBody := d.Body
	var req ai.AgentChatRequest
	if err := json.Unmarshal(dBody, &req); err != nil {
		return err
	}

	chatReq := &agentpb.ChatRequest{
		UserId:  uint64(req.UserID),
		Message: req.Message,
	}
	if req.VideoID != 0 {
		videoID := uint64(req.VideoID)
		chatReq.VideoId = &videoID
	}

	rpcCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()

	reply, err := aw.agentClient.Chat(rpcCtx, chatReq)

	if err != nil {
		reply = &agentpb.ChatResponse{Content: "当前不可用哦"}
	}
	var replyComment *comment.Comment

	parent, err := aw.commentDb.GetByID(ctx, req.ParentID)
	if err != nil {
		return err
	}
	if parent == nil {
		return errors.New("no parents")
	}
	topParentID := parent.TopParentID
	if parent.ParentID == 0 {
		topParentID = parent.ID
	}
	req.VideoID = parent.VideoID
	replyComment = &comment.Comment{
		Content:     strings.TrimSpace(reply.Content),
		Username:    "AI",
		AuthorID:    req.UserID,
		VideoID:     parent.VideoID,
		ParentID:    parent.ID,
		TopParentID: topParentID,
	}
	err = aw.commentService.Publish(ctx, replyComment)
	if err != nil {
		return err
	}
	return nil
}
