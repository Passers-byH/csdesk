package redisx

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

const (
	KeyAgentJobs   = "csdesk:agent:jobs"
	KeyEmbedJobs   = "embed:jobs"
	KeyGateways    = "csdesk:gateways"
	KeyRouteUser   = "csdesk:route:user:"
	KeyRouteCS     = "csdesk:route:cs:"
	ChanOutboxPref = "csdesk:outbox:"
)

type Bus struct {
	rdb       *redis.Client
	GatewayID string
}

type AgentJob struct {
	ID        string `json:"id"`
	GatewayID string `json:"gatewayId"`
	SessionID string `json:"sessionId"`
	UserID    string `json:"userId"`
	UserName  string `json:"userName"`
	Text      string `json:"text"`
	Ts        int64  `json:"ts"`
}

type OutboxEvent struct {
	Type      string          `json:"type"` // deliver_user | deliver_cs | broadcast_cs
	UserID    string          `json:"userId,omitempty"`
	CSID      string          `json:"csId,omitempty"`
	Envelope  json.RawMessage `json:"envelope"`
	GatewayID string          `json:"gatewayId,omitempty"`
}

func Open() (*Bus, error) {
	url := strings.TrimSpace(os.Getenv("REDIS_URL"))
	if url == "" {
		url = "redis://127.0.0.1:6379/0"
	}
	opt, err := redis.ParseURL(url)
	if err != nil {
		return nil, err
	}
	rdb := redis.NewClient(opt)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := rdb.Ping(ctx).Err(); err != nil {
		_ = rdb.Close()
		return nil, fmt.Errorf("redis ping: %w", err)
	}
	gid := strings.TrimSpace(os.Getenv("GATEWAY_ID"))
	if gid == "" {
		gid = "gw-" + uuid.NewString()[:8]
	}
	return &Bus{rdb: rdb, GatewayID: gid}, nil
}

func (b *Bus) Close() error {
	if b == nil || b.rdb == nil {
		return nil
	}
	return b.rdb.Close()
}

func (b *Bus) RDB() *redis.Client { return b.rdb }

func (b *Bus) RegisterGateway(ctx context.Context) error {
	pipe := b.rdb.Pipeline()
	pipe.SAdd(ctx, KeyGateways, b.GatewayID)
	pipe.Set(ctx, "csdesk:gateway:"+b.GatewayID+":heartbeat", time.Now().UnixMilli(), 30*time.Second)
	_, err := pipe.Exec(ctx)
	return err
}

func (b *Bus) Heartbeat(ctx context.Context) error {
	return b.rdb.Set(ctx, "csdesk:gateway:"+b.GatewayID+":heartbeat", time.Now().UnixMilli(), 30*time.Second).Err()
}

func (b *Bus) SetUserRoute(ctx context.Context, userID string) error {
	return b.rdb.Set(ctx, KeyRouteUser+userID, b.GatewayID, 24*time.Hour).Err()
}

func (b *Bus) SetCSRoute(ctx context.Context, csID string) error {
	return b.rdb.Set(ctx, KeyRouteCS+csID, b.GatewayID, 24*time.Hour).Err()
}

func (b *Bus) DelUserRoute(ctx context.Context, userID string) error {
	cur, err := b.rdb.Get(ctx, KeyRouteUser+userID).Result()
	if err == redis.Nil {
		return nil
	}
	if err != nil {
		return err
	}
	if cur == b.GatewayID {
		return b.rdb.Del(ctx, KeyRouteUser+userID).Err()
	}
	return nil
}

func (b *Bus) DelCSRoute(ctx context.Context, csID string) error {
	cur, err := b.rdb.Get(ctx, KeyRouteCS+csID).Result()
	if err == redis.Nil {
		return nil
	}
	if err != nil {
		return err
	}
	if cur == b.GatewayID {
		return b.rdb.Del(ctx, KeyRouteCS+csID).Err()
	}
	return nil
}

func (b *Bus) LookupUserGateway(ctx context.Context, userID string) (string, error) {
	return b.rdb.Get(ctx, KeyRouteUser+userID).Result()
}

func (b *Bus) LookupCSGateway(ctx context.Context, csID string) (string, error) {
	return b.rdb.Get(ctx, KeyRouteCS+csID).Result()
}

func (b *Bus) ListGateways(ctx context.Context) ([]string, error) {
	return b.rdb.SMembers(ctx, KeyGateways).Result()
}

func (b *Bus) EnqueueAgent(ctx context.Context, job AgentJob) error {
	if job.ID == "" {
		job.ID = uuid.NewString()
	}
	if job.GatewayID == "" {
		job.GatewayID = b.GatewayID
	}
	if job.Ts == 0 {
		job.Ts = time.Now().UnixMilli()
	}
	raw, err := json.Marshal(job)
	if err != nil {
		return err
	}
	return b.rdb.LPush(ctx, KeyAgentJobs, raw).Err()
}

func (b *Bus) PopAgent(ctx context.Context, timeout time.Duration) (*AgentJob, error) {
	res, err := b.rdb.BRPop(ctx, timeout, KeyAgentJobs).Result()
	if err == redis.Nil {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if len(res) < 2 {
		return nil, nil
	}
	var job AgentJob
	if err := json.Unmarshal([]byte(res[1]), &job); err != nil {
		return nil, err
	}
	return &job, nil
}

func (b *Bus) EnqueueEmbed(ctx context.Context, payload any) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return b.rdb.LPush(ctx, KeyEmbedJobs, raw).Err()
}

func (b *Bus) PublishOutbox(ctx context.Context, gatewayID string, ev OutboxEvent) error {
	if gatewayID == "" {
		gatewayID = b.GatewayID
	}
	ev.GatewayID = gatewayID
	raw, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	return b.rdb.Publish(ctx, ChanOutboxPref+gatewayID, raw).Err()
}

func (b *Bus) SubscribeOutbox(ctx context.Context, handler func(OutboxEvent)) error {
	sub := b.rdb.Subscribe(ctx, ChanOutboxPref+b.GatewayID)
	ch := sub.Channel()
	go func() {
		<-ctx.Done()
		_ = sub.Close()
	}()
	for msg := range ch {
		var ev OutboxEvent
		if err := json.Unmarshal([]byte(msg.Payload), &ev); err != nil {
			continue
		}
		handler(ev)
	}
	return nil
}

// RouteDeliver publishes an envelope to the gateway(s) that own the target
// connections. skipGateway (usually the caller's own id) is omitted so the
// caller can deliver locally without a duplicate outbox hop.
func (b *Bus) RouteDeliver(ctx context.Context, userID, csID string, envelope any, broadcastCS bool, skipGateway string) error {
	raw, err := json.Marshal(envelope)
	if err != nil {
		return err
	}
	if userID != "" {
		gw, err := b.rdb.Get(ctx, KeyRouteUser+userID).Result()
		if err == nil && gw != "" && gw != skipGateway {
			_ = b.PublishOutbox(ctx, gw, OutboxEvent{Type: "deliver_user", UserID: userID, Envelope: raw})
		}
	}
	if csID != "" {
		gw, err := b.rdb.Get(ctx, KeyRouteCS+csID).Result()
		if err == nil && gw != "" && gw != skipGateway {
			_ = b.PublishOutbox(ctx, gw, OutboxEvent{Type: "deliver_cs", CSID: csID, Envelope: raw})
		}
	}
	if broadcastCS {
		members, err := b.rdb.SMembers(ctx, KeyGateways).Result()
		if err != nil {
			return err
		}
		for _, gw := range members {
			if gw == skipGateway {
				continue
			}
			_ = b.PublishOutbox(ctx, gw, OutboxEvent{Type: "broadcast_cs", Envelope: raw})
		}
	}
	return nil
}

// BroadcastCS publishes to every registered gateway (including the caller).
// Used by workers that have no local WebSocket connections.
func (b *Bus) BroadcastCS(ctx context.Context, envelope any) error {
	raw, err := json.Marshal(envelope)
	if err != nil {
		return err
	}
	members, err := b.rdb.SMembers(ctx, KeyGateways).Result()
	if err != nil {
		return err
	}
	for _, gw := range members {
		_ = b.PublishOutbox(ctx, gw, OutboxEvent{Type: "broadcast_cs", Envelope: raw})
	}
	return nil
}
