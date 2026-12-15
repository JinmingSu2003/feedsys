package mq

import (
	"context"
	"errors"

	amqp "github.com/rabbitmq/amqp091-go"
)

type AgentMQ struct {
	ch *amqp.Channel
}

const (
	agentExchange   = "agent.events"
	AgentQueue      = "agent.events"
	agentPublishkey = "agent.publish"
)

func NewAgentMQ(ch *amqp.Channel) (*AgentMQ, error) {
	if err := DeclareTopic(ch, agentExchange, AgentQueue, agentPublishkey); err != nil {
		return nil, err
	}
	return &AgentMQ{ch: ch}, nil
}

func (am *AgentMQ) Publish(ctx context.Context, message any) error {
	if am.ch == nil {
		return errors.New("agent mq is not initial")
	}
	if message == nil {
		return errors.New("message is not ready")
	}
	return PublishJSON(ctx, am.ch, agentExchange, agentPublishkey, message)
}
