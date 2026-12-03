package redisx

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"
)

func TestRouteDeliverSkipsLocalAndHitsRemote(t *testing.T) {
	if os.Getenv("REDIS_URL") == "" {
		_ = os.Setenv("REDIS_URL", "redis://127.0.0.1:6379/0")
	}
	_ = os.Setenv("GATEWAY_ID", "gw-test-a")
	bus, err := Open()
	if err != nil {
		t.Skip("redis unavailable:", err)
	}
	defer bus.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_ = bus.rdb.Del(ctx, KeyRouteUser+"u-route-test", KeyRouteCS+"cs-route-test")
	_ = bus.rdb.SAdd(ctx, KeyGateways, "gw-test-a", "gw-test-b")
	_ = bus.rdb.Set(ctx, KeyRouteUser+"u-route-test", "gw-test-b", time.Minute)
	_ = bus.rdb.Set(ctx, KeyRouteCS+"cs-route-test", "gw-test-b", time.Minute)

	sub := bus.rdb.Subscribe(ctx, ChanOutboxPref+"gw-test-b")
	defer sub.Close()
	// ensure subscription is ready
	if _, err := sub.Receive(ctx); err != nil {
		t.Fatal(err)
	}
	ch := sub.Channel()

	env := map[string]any{"type": "chat", "content": "hello-cross-gw"}
	if err := bus.RouteDeliver(ctx, "u-route-test", "cs-route-test", env, false, "gw-test-a"); err != nil {
		t.Fatal(err)
	}

	gotUser, gotCS := false, false
	deadline := time.After(3 * time.Second)
	for !gotUser || !gotCS {
		select {
		case msg := <-ch:
			var ev OutboxEvent
			if err := json.Unmarshal([]byte(msg.Payload), &ev); err != nil {
				t.Fatal(err)
			}
			switch ev.Type {
			case "deliver_user":
				gotUser = ev.UserID == "u-route-test"
			case "deliver_cs":
				gotCS = ev.CSID == "cs-route-test"
			}
		case <-deadline:
			t.Fatalf("timeout waiting outbox user=%v cs=%v", gotUser, gotCS)
		}
	}
}
