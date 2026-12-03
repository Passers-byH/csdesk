package worker

import (
	"context"
	"encoding/json"
	"log"
	"time"

	"github.com/csdesk/im-server/internal/agent"
	"github.com/csdesk/im-server/internal/protocol"
	"github.com/csdesk/im-server/internal/redisx"
	"github.com/csdesk/im-server/internal/store"
	"github.com/google/uuid"
)

type AgentWorker struct {
	Store store.Store
	Leads *store.LeadStore
	Bot   *agent.Bot
	Bus   *redisx.Bus
}

func (w *AgentWorker) Run(ctx context.Context) {
	log.Printf("agent-worker listening on %s", redisx.KeyAgentJobs)
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}
		job, err := w.Bus.PopAgent(ctx, 5*time.Second)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			log.Printf("pop agent job: %v", err)
			time.Sleep(time.Second)
			continue
		}
		if job == nil {
			continue
		}
		if err := w.handle(ctx, job); err != nil {
			log.Printf("agent job %s: %v", job.ID, err)
		}
	}
}

func (w *AgentWorker) handle(ctx context.Context, job *redisx.AgentJob) error {
	reply := w.Bot.Handle(job.Text)
	now := time.Now().UnixMilli()
	msg := store.ChatMessage{
		ID: uuid.NewString(), SessionID: job.SessionID,
		From: "agent-bot", FromRole: protocol.RoleAgent, FromName: "智能助手",
		Content: reply.Content, Ts: now, Source: reply.Source,
	}
	if err := w.Store.AppendMessage(msg); err != nil {
		return err
	}
	if reply.Skill != "" {
		w.Store.UpdateSession(job.SessionID, func(s *store.Session) {
			s.Skill = reply.Skill
		})
	}

	meta := map[string]any{
		"suggestCS":  reply.SuggestCS,
		"skill":      reply.Skill,
		"confidence": reply.Confidence,
		"hits":       reply.Hits,
		"source":     reply.Source,
		"llmReady":   w.Bot.LLMReady(),
		"via":        "redis-worker",
	}
	env := protocol.Envelope{
		ID: msg.ID, Type: protocol.TypeAgentReply, SessionID: job.SessionID,
		From: "agent-bot", FromRole: protocol.RoleAgent, FromName: "智能助手",
		Content: msg.Content, Meta: meta, Ts: now,
	}
	raw, _ := json.Marshal(env)
	if err := w.Bus.PublishOutbox(ctx, job.GatewayID, redisx.OutboxEvent{
		Type: "deliver_user", UserID: job.UserID, Envelope: raw,
	}); err != nil {
		return err
	}
	ack := protocol.Envelope{
		ID: uuid.NewString(), Type: protocol.TypeAck, SessionID: job.SessionID,
		Content: "agent_reply", Meta: map[string]any{"message": msg, "source": reply.Source}, Ts: now,
	}
	_ = w.Bus.BroadcastCS(ctx, ack)

	if reply.SuggestCS && (reply.Source == "system" || agent.IsExplicitEscalate(job.Text)) {
		w.escalate(ctx, job, reply.Skill)
	}
	return nil
}

func (w *AgentWorker) escalate(ctx context.Context, job *redisx.AgentJob, skill string) {
	sess, ok := w.Store.UpdateSession(job.SessionID, func(s *store.Session) {
		if s.Stage == protocol.StageHuman {
			return
		}
		s.Stage = protocol.StageQueued
		if skill != "" {
			s.Skill = skill
		}
		if job.Text != "" {
			s.Summary = agent.Summarize([]string{job.Text})
		}
		store.ApplyGeoOffer(s, w.Store.ListGroups())
	})
	if !ok || sess.Stage != protocol.StageQueued {
		return
	}
	_ = w.Store.Enqueue(job.SessionID)
	sys := store.ChatMessage{
		ID: uuid.NewString(), SessionID: job.SessionID,
		From: "system", FromRole: protocol.RoleSystem, FromName: "系统",
		Content: "已进入人工排队，正在对接最近客服组「" + sess.GroupID + "」…",
		Ts: time.Now().UnixMilli(), Source: "system",
	}
	_ = w.Store.AppendMessage(sys)
	env := protocol.Envelope{
		ID: sys.ID, Type: protocol.TypeSystem, SessionID: job.SessionID,
		From: "system", FromRole: protocol.RoleSystem, FromName: "系统",
		Content: sys.Content, Meta: map[string]any{"stage": protocol.StageQueued, "session": sess},
		Ts: sys.Ts,
	}
	raw, _ := json.Marshal(env)
	_ = w.Bus.PublishOutbox(ctx, job.GatewayID, redisx.OutboxEvent{
		Type: "deliver_user", UserID: job.UserID, Envelope: raw,
	})
	offer := protocol.Envelope{
		ID: uuid.NewString(), Type: protocol.TypeEscalate, SessionID: job.SessionID,
		Content: "new_queue",
		Meta:    map[string]any{"session": sess, "groupId": sess.GroupID},
		Ts:      time.Now().UnixMilli(),
	}
	_ = w.Bus.BroadcastCS(ctx, offer)
	if w.Leads != nil {
		_ = w.Leads.SyncSessionMeta(*sess, true)
	}
}
