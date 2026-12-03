package hub

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/csdesk/im-server/internal/agent"
	"github.com/csdesk/im-server/internal/leadparse"
	"github.com/csdesk/im-server/internal/llm"
	"github.com/csdesk/im-server/internal/protocol"
	"github.com/csdesk/im-server/internal/rag"
	"github.com/csdesk/im-server/internal/redisx"
	"github.com/csdesk/im-server/internal/store"
	"github.com/google/uuid"
)

// Conn is a transport-agnostic connection (gnet WS or HTTP WS).
type Conn interface {
	ID() string
	Send([]byte) error
	Close() error
}

type Client struct {
	Conn     Conn
	UserID   string
	UserName string
	Role     string // user | cs
	CSID     string // when role=cs
	GroupID  string // CS group
	Skill    string
	IsAdmin  bool // account role admin — sees all groups
	ClientIP string
	Sessions map[string]struct{}
}

type Hub struct {
	mu      sync.RWMutex
	clients map[string]*Client // connID -> client
	byUser  map[string]string  // userID -> connID
	byCS    map[string]string  // csID -> connID

	Store    store.Store
	Leads    *store.LeadStore
	RAG      *rag.Engine
	Bot      *agent.Bot
	Bus      *redisx.Bus
	Settings *store.SettingsStore

	// When true, agent replies are processed by remote workers via Redis.
	RemoteAgent bool
}

func New(st store.Store, engine *rag.Engine, llmClient *llm.Client, bus *redisx.Bus) *Hub {
	h := &Hub{
		clients:     make(map[string]*Client),
		byUser:      make(map[string]string),
		byCS:        make(map[string]string),
		Store:       st,
		RAG:         engine,
		Bot:         &agent.Bot{RAG: engine, LLM: llmClient},
		Bus:         bus,
		RemoteAgent: bus != nil,
	}
	return h
}

func (h *Hub) Register(c *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.clients[c.Conn.ID()] = c
	if c.Role == protocol.RoleUser {
		h.byUser[c.UserID] = c.Conn.ID()
	}
	if c.Role == protocol.RoleCS {
		h.byCS[c.CSID] = c.Conn.ID()
		skill := c.Skill
		if skill == "" {
			skill = "general"
		}
		groupID := store.NormalizeGroupID(c.GroupID)
		if groupID == "general" {
			groupID = store.NormalizeGroupID(skill)
		}
		maxLoad := 5
		if existing, ok := h.Store.GetCS(c.CSID); ok && existing.MaxLoad > 0 {
			maxLoad = existing.MaxLoad
		}
		_ = h.Store.EnsureCSAgent(store.CSAgent{
			ID: c.CSID, Name: c.UserName, Skill: skill, GroupID: groupID, MaxLoad: maxLoad,
		})
		if _, ok := h.Store.SetCSOnline(c.CSID, true, c.Conn.ID()); !ok {
			log.Printf("SetCSOnline failed for %s", c.CSID)
		}
	}
	if h.Bus != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if c.Role == protocol.RoleUser {
			_ = h.Bus.SetUserRoute(ctx, c.UserID)
		}
		if c.Role == protocol.RoleCS {
			_ = h.Bus.SetCSRoute(ctx, c.CSID)
		}
	}
}

func (h *Hub) Unregister(connID string) {
	h.mu.Lock()
	c, ok := h.clients[connID]
	if ok {
		delete(h.clients, connID)
		if c.Role == protocol.RoleUser && h.byUser[c.UserID] == connID {
			delete(h.byUser, c.UserID)
		}
		if c.Role == protocol.RoleCS && h.byCS[c.CSID] == connID {
			delete(h.byCS, c.CSID)
			h.Store.SetCSOnline(c.CSID, false, "")
		}
	}
	h.mu.Unlock()
	if ok && h.Bus != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if c.Role == protocol.RoleUser {
			_ = h.Bus.DelUserRoute(ctx, c.UserID)
		}
		if c.Role == protocol.RoleCS {
			_ = h.Bus.DelCSRoute(ctx, c.CSID)
		}
	}
	if ok && c.Role == protocol.RoleCS {
		h.broadcastCSPresence()
	}
}

// StartOutboxConsumer delivers cross-gateway messages for this gateway instance.
func (h *Hub) StartOutboxConsumer(ctx context.Context) {
	if h.Bus == nil {
		return
	}
	go func() {
		_ = h.Bus.SubscribeOutbox(ctx, func(ev redisx.OutboxEvent) {
			var env protocol.Envelope
			if err := json.Unmarshal(ev.Envelope, &env); err != nil {
				return
			}
			switch ev.Type {
			case "deliver_user":
				h.sendToUser(ev.UserID, env)
			case "deliver_cs":
				h.sendToCS(ev.CSID, env)
			case "broadcast_cs":
				h.broadcastToCS(env)
			}
		})
	}()
	go func() {
		t := time.NewTicker(10 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				_ = h.Bus.Heartbeat(context.Background())
			}
		}
	}()
}

func (h *Hub) sendToConn(connID string, env protocol.Envelope) {
	h.mu.RLock()
	c, ok := h.clients[connID]
	h.mu.RUnlock()
	if !ok {
		return
	}
	if env.ID == "" {
		env.ID = uuid.NewString()
	}
	if env.Ts == 0 {
		env.Ts = time.Now().UnixMilli()
	}
	b, err := json.Marshal(env)
	if err != nil {
		return
	}
	if err := c.Conn.Send(b); err != nil {
		log.Printf("send error to %s: %v", connID, err)
	}
}

func (h *Hub) sendToUser(userID string, env protocol.Envelope) {
	h.mu.RLock()
	connID, ok := h.byUser[userID]
	h.mu.RUnlock()
	if ok {
		h.sendToConn(connID, env)
	}
}

func (h *Hub) sendToCS(csID string, env protocol.Envelope) {
	h.mu.RLock()
	connID, ok := h.byCS[csID]
	h.mu.RUnlock()
	if ok {
		h.sendToConn(connID, env)
	}
}

func (h *Hub) broadcastToCS(env protocol.Envelope) {
	h.mu.RLock()
	ids := make([]string, 0, len(h.byCS))
	for _, connID := range h.byCS {
		ids = append(ids, connID)
	}
	h.mu.RUnlock()
	for _, id := range ids {
		h.sendToConn(id, env)
	}
}

func (h *Hub) localHasUser(userID string) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	_, ok := h.byUser[userID]
	return ok
}

func (h *Hub) localHasCS(csID string) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	_, ok := h.byCS[csID]
	return ok
}

// routeToUser delivers to the gateway that owns the user WebSocket.
// Outbox consumer must keep using sendToUser (local only) to avoid loops.
func (h *Hub) routeToUser(userID string, env protocol.Envelope) {
	if userID == "" {
		return
	}
	if h.Bus == nil || h.localHasUser(userID) {
		h.sendToUser(userID, env)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	gw, err := h.Bus.LookupUserGateway(ctx, userID)
	if err != nil || gw == "" || gw == h.Bus.GatewayID {
		h.sendToUser(userID, env)
		return
	}
	raw, err := json.Marshal(env)
	if err != nil {
		return
	}
	_ = h.Bus.PublishOutbox(ctx, gw, redisx.OutboxEvent{
		Type: "deliver_user", UserID: userID, Envelope: raw,
	})
}

// routeToCS delivers to the gateway that owns the CS WebSocket.
func (h *Hub) routeToCS(csID string, env protocol.Envelope) {
	if csID == "" {
		return
	}
	if h.Bus == nil || h.localHasCS(csID) {
		h.sendToCS(csID, env)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	gw, err := h.Bus.LookupCSGateway(ctx, csID)
	if err != nil || gw == "" || gw == h.Bus.GatewayID {
		h.sendToCS(csID, env)
		return
	}
	raw, err := json.Marshal(env)
	if err != nil {
		return
	}
	_ = h.Bus.PublishOutbox(ctx, gw, redisx.OutboxEvent{
		Type: "deliver_cs", CSID: csID, Envelope: raw,
	})
}

// routeBroadcastCS fans out to local CS connections and every other gateway.
func (h *Hub) routeBroadcastCS(env protocol.Envelope) {
	h.broadcastToCS(env)
	if h.Bus == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = h.Bus.RouteDeliver(ctx, "", "", env, true, h.Bus.GatewayID)
}

func (h *Hub) HandleMessage(connID string, raw []byte) {
	var env protocol.Envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		h.sendToConn(connID, protocol.New(protocol.TypeError, "invalid json"))
		return
	}
	h.mu.RLock()
	client, ok := h.clients[connID]
	h.mu.RUnlock()
	if !ok {
		return
	}

	switch env.Type {
	case protocol.TypeJoin:
		h.handleJoin(client, env)
	case protocol.TypeChat:
		h.handleChat(client, env)
	case protocol.TypeEscalate:
		h.handleEscalate(client, env)
	case protocol.TypeAssign:
		h.handleAssign(client, env)
	case protocol.TypeTyping:
		h.handleTyping(client, env)
	default:
		h.sendToConn(connID, protocol.New(protocol.TypeError, "unknown type: "+env.Type))
	}
}

func (h *Hub) handleJoin(c *Client, env protocol.Envelope) {
	if c.Role == protocol.RoleUser {
		sessID := env.SessionID
		var sess *store.Session
		if sessID != "" {
			if existing, ok := h.Store.GetSession(sessID); ok {
				sess = existing
			}
		}
		if sess == nil {
			now := time.Now().UnixMilli()
			sess = &store.Session{
				ID:        uuid.NewString(),
				UserID:    c.UserID,
				UserName:  c.UserName,
				Stage:     protocol.StageAgent,
				Skill:     "general",
				GroupID:   "general",
				ClientIP:  c.ClientIP,
				CreatedAt: now,
				UpdatedAt: now,
				Tags:      []string{},
			}
			if err := h.Store.UpsertSession(sess); err != nil {
				log.Printf("UpsertSession: %v", err)
			}
			welcome := store.ChatMessage{
				ID: uuid.NewString(), SessionID: sess.ID,
				From: "agent-bot", FromRole: protocol.RoleAgent, FromName: "智能助手",
				Content: h.Bot.Welcome(),
				Ts: now, Source: "system",
			}
			if err := h.Store.AppendMessage(welcome); err != nil {
				log.Printf("AppendMessage: %v", err)
			}
		} else if c.ClientIP != "" && sess.ClientIP == "" {
			if updated, ok := h.Store.UpdateSession(sess.ID, func(s *store.Session) {
				s.ClientIP = c.ClientIP
			}); ok {
				sess = updated
			}
		}
		h.mu.Lock()
		if c.Sessions == nil {
			c.Sessions = map[string]struct{}{}
		}
		c.Sessions[sess.ID] = struct{}{}
		h.mu.Unlock()

		msgs := h.Store.ListMessages(sess.ID)
		h.sendToConn(c.Conn.ID(), protocol.Envelope{
			ID: uuid.NewString(), Type: protocol.TypeSession,
			SessionID: sess.ID, Content: "joined",
			Meta: map[string]any{
				"session":  sess,
				"messages": msgs,
			},
			Ts: time.Now().UnixMilli(),
		})
		return
	}

	if c.Role == protocol.RoleCS {
		h.broadcastCSPresence()
		sessions, queue, agents := h.deskSnapshotFor(c)
		h.sendToConn(c.Conn.ID(), protocol.Envelope{
			ID: uuid.NewString(), Type: protocol.TypeSession,
			Content: "cs_online",
			Meta: map[string]any{
				"queue":    queue,
				"sessions": sessions,
				"agents":   agents,
			},
			Ts: time.Now().UnixMilli(),
		})
		// Drain compatible queued sessions now that a seat is online.
		for _, q := range queue {
			h.tryAutoAssign(q.ID)
		}
	}
}

// deskSnapshotFor scopes sessions/queue/agents: admin sees all, CS only own group.
func (h *Hub) deskSnapshotFor(c *Client) (sessions, queue []store.Session, agents []store.CSAgent) {
	groupID := store.NormalizeGroupID(c.GroupID)
	if groupID == "general" && c.Skill != "" {
		groupID = store.NormalizeGroupID(c.Skill)
	}
	allSessions := h.Store.ListSessions()
	allAgents := h.Store.ListCS()
	if c.IsAdmin {
		return allSessions, h.queueSnapshot(), allAgents
	}
	sessions = make([]store.Session, 0)
	for _, s := range allSessions {
		if store.SessionVisibleToGroup(s, groupID, c.CSID) {
			sessions = append(sessions, s)
		}
	}
	queue = make([]store.Session, 0)
	for _, s := range h.queueSnapshot() {
		if store.SessionVisibleToGroup(s, groupID, c.CSID) {
			queue = append(queue, s)
		}
	}
	agents = h.Store.ListCSByGroup(groupID)
	return sessions, queue, agents
}

// PostCSChat lets the HTTP API send a seat reply without a live WS frame.
func (h *Hub) PostCSChat(csID, csName, sessionID, content string) (*store.ChatMessage, error) {
	content = strings.TrimSpace(content)
	if content == "" || sessionID == "" || csID == "" {
		return nil, fmt.Errorf("参数不完整")
	}
	sess, ok := h.Store.GetSession(sessionID)
	if !ok {
		return nil, fmt.Errorf("会话不存在")
	}
	if sess.Stage != protocol.StageHuman {
		return nil, fmt.Errorf("请先接入会话后再回复")
	}
	if sess.CSID != csID {
		return nil, fmt.Errorf("仅当前接待坐席可回复该会话")
	}
	now := time.Now().UnixMilli()
	msg := store.ChatMessage{
		ID: uuid.NewString(), SessionID: sessionID,
		From: csID, FromRole: protocol.RoleCS, FromName: csName,
		Content: content, Ts: now, Source: "human",
	}
	if err := h.Store.AppendMessage(msg); err != nil {
		return nil, err
	}
	out := protocol.Envelope{
		ID: msg.ID, Type: protocol.TypeChat, SessionID: sess.ID,
		From: msg.From, FromRole: msg.FromRole, FromName: msg.FromName,
		Content: msg.Content, Ts: msg.Ts,
	}
	h.routeToUser(sess.UserID, out)
	h.routeToCS(sess.CSID, out)
	h.routeBroadcastCS(protocol.Envelope{
		ID: uuid.NewString(), Type: protocol.TypeAck, SessionID: sess.ID,
		Content: "message", Meta: map[string]any{"message": msg, "session": sess}, Ts: now,
	})
	return &msg, nil
}

func (h *Hub) handleChat(c *Client, env protocol.Envelope) {
	if env.Content == "" || env.SessionID == "" {
		return
	}
	sess, ok := h.Store.GetSession(env.SessionID)
	if !ok {
		h.sendToConn(c.Conn.ID(), protocol.New(protocol.TypeError, "session not found"))
		return
	}

	now := time.Now().UnixMilli()
	msg := store.ChatMessage{
		ID: uuid.NewString(), SessionID: sess.ID,
		From: c.UserID, FromRole: c.Role, FromName: c.UserName,
		Content: env.Content, Ts: now, Source: "human",
	}
	if c.Role == protocol.RoleUser {
		msg.FromRole = protocol.RoleUser
	}
	if c.Role == protocol.RoleCS {
		if sess.Stage != protocol.StageHuman {
			h.sendToConn(c.Conn.ID(), protocol.New(protocol.TypeError, "请先接入会话后再回复"))
			return
		}
		if sess.CSID != "" && sess.CSID != c.CSID {
			h.sendToConn(c.Conn.ID(), protocol.New(protocol.TypeError, "仅当前接待坐席可回复该会话"))
			return
		}
		msg.From = c.CSID
		msg.FromRole = protocol.RoleCS
		msg.FromName = c.UserName
	}
	if err := h.Store.AppendMessage(msg); err != nil {
		log.Printf("AppendMessage: %v", err)
	}

	// Auto-create / enrich 留资用户 when the visitor types phone / name / address.
	if c.Role == protocol.RoleUser {
		if fields, ok := leadparse.Extract(env.Content); ok {
			patch := store.Session{
				LeadName: fields.Name,
				Phone:    fields.Phone,
				Address:  fields.Address,
			}
			if updated, err := h.UpdateLead(sess.ID, patch, store.LeadSourceChat); err == nil && updated != nil {
				sess = updated
			} else if err != nil {
				log.Printf("auto lead from chat: %v", err)
			}
		}
	}

	out := protocol.Envelope{
		ID: msg.ID, Type: protocol.TypeChat, SessionID: sess.ID,
		From: msg.From, FromRole: msg.FromRole, FromName: msg.FromName,
		Content: msg.Content, Ts: msg.Ts,
	}

	// fanout across gateways when user / CS sit on different instances
	h.routeToUser(sess.UserID, out)
	if sess.CSID != "" {
		h.routeToCS(sess.CSID, out)
	}
	h.routeBroadcastCS(protocol.Envelope{
		ID: uuid.NewString(), Type: protocol.TypeAck, SessionID: sess.ID,
		Content: "message", Meta: map[string]any{"message": msg, "session": sess}, Ts: now,
	})
	if c.Role == protocol.RoleUser && (sess.Phone != "" || sess.LeadName != "" || sess.Address != "") {
		h.routeToUser(sess.UserID, protocol.Envelope{
			ID: uuid.NewString(), Type: protocol.TypeSession, SessionID: sess.ID,
			Meta: map[string]any{"session": sess}, Ts: now,
		})
	}

	// AI triage only while in agent stage and message from user
	if c.Role == protocol.RoleUser && sess.Stage == protocol.StageAgent {
		h.replyAsAgent(sess, env.Content)
	}
}

func (h *Hub) replyAsAgent(sess *store.Session, userText string) {
	// Show typing while the model / RAG runs so the guest sees progress.
	h.routeToUser(sess.UserID, protocol.Envelope{
		ID: uuid.NewString(), Type: protocol.TypeTyping, SessionID: sess.ID,
		From: "agent-bot", FromRole: protocol.RoleAgent, FromName: "智能助手",
		Ts: time.Now().UnixMilli(),
	})

	if h.RemoteAgent && h.Bus != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := h.Bus.EnqueueAgent(ctx, redisx.AgentJob{
			GatewayID: h.Bus.GatewayID,
			SessionID: sess.ID,
			UserID:    sess.UserID,
			UserName:  sess.UserName,
			Text:      userText,
		}); err != nil {
			log.Printf("enqueue agent job: %v", err)
			// fall through to local handling
		} else {
			return
		}
	}

	h.ApplyAgentReply(sess.ID, sess.UserID, userText, h.Bot.Handle(userText))
}

// ApplyAgentReply persists and fans out an agent reply (local or from worker).
func (h *Hub) ApplyAgentReply(sessionID, userID, userText string, reply agent.Reply) {
	now := time.Now().UnixMilli()
	content := reply.Content
	if sess, ok := h.Store.GetSession(sessionID); ok {
		if tip := h.leadPrompt(sess); tip != "" && !agent.IsExplicitEscalate(userText) {
			content = content + "\n\n" + tip
		}
	}
	msg := store.ChatMessage{
		ID: uuid.NewString(), SessionID: sessionID,
		From: "agent-bot", FromRole: protocol.RoleAgent, FromName: "智能助手",
		Content: content, Ts: now, Source: reply.Source,
	}
	if err := h.Store.AppendMessage(msg); err != nil {
		log.Printf("AppendMessage: %v", err)
	}

	meta := map[string]any{
		"suggestCS":  reply.SuggestCS,
		"skill":      reply.Skill,
		"confidence": reply.Confidence,
		"hits":       reply.Hits,
		"source":     reply.Source,
		"llmReady":   h.Bot.LLMReady(),
	}
	env := protocol.Envelope{
		ID: msg.ID, Type: protocol.TypeAgentReply, SessionID: sessionID,
		From: "agent-bot", FromRole: protocol.RoleAgent, FromName: "智能助手",
		Content: msg.Content, Meta: meta, Ts: now,
	}
	h.routeToUser(userID, env)
	h.routeBroadcastCS(protocol.Envelope{
		ID: uuid.NewString(), Type: protocol.TypeAck, SessionID: sessionID,
		Content: "agent_reply", Meta: map[string]any{"message": msg, "source": reply.Source}, Ts: now,
	})

	if reply.SuggestCS && (reply.Source == "system" || agent.IsExplicitEscalate(userText)) {
		h.escalateSession(sessionID, reply.Skill, userText)
	} else if reply.Skill != "" {
		h.Store.UpdateSession(sessionID, func(s *store.Session) {
			s.Skill = reply.Skill
		})
	}
}

// exported helper used above - add to agent package
func init() {}

func (h *Hub) handleEscalate(c *Client, env protocol.Envelope) {
	if c.Role != protocol.RoleUser {
		return
	}
	sessID := env.SessionID
	skill := "general"
	if env.Meta != nil {
		if s, ok := env.Meta["skill"].(string); ok && s != "" {
			skill = s
		}
	}
	h.escalateSession(sessID, skill, env.Content)
}

func (h *Hub) escalateSession(sessionID, skill, note string) {
	sess, ok := h.Store.UpdateSession(sessionID, func(s *store.Session) {
		if s.Stage == protocol.StageHuman {
			return
		}
		s.Stage = protocol.StageQueued
		if skill != "" {
			s.Skill = skill
		}
		if note != "" {
			s.Summary = agent.Summarize([]string{note})
		}
		// Nearest-group cascade; only the current offered group is notified.
		h.prepareGeoRoute(s)
	})
	if !ok {
		return
	}
	if sess.Stage != protocol.StageQueued {
		return
	}
	if err := h.Store.Enqueue(sessionID); err != nil {
		log.Printf("Enqueue: %v", err)
	}

	sys := store.ChatMessage{
		ID: uuid.NewString(), SessionID: sessionID,
		From: "system", FromRole: protocol.RoleSystem, FromName: "系统",
		Content: fmt.Sprintf("已进入人工队列，正在为您对接最近的客服组（%s）…", sess.GroupID),
		Ts: time.Now().UnixMilli(), Source: "system",
	}
	if err := h.Store.AppendMessage(sys); err != nil {
		log.Printf("AppendMessage: %v", err)
	}
	h.routeToUser(sess.UserID, protocol.Envelope{
		ID: sys.ID, Type: protocol.TypeSystem, SessionID: sessionID,
		FromRole: protocol.RoleSystem, Content: sys.Content, Ts: sys.Ts,
		Meta: map[string]any{"stage": protocol.StageQueued, "queueLen": h.Store.QueueLen(), "session": sess},
	})

	h.notifyGroupOffer(sess, "new_queue")
	h.syncLeadFromSession(sess, true)
	h.tryAutoAssign(sessionID)
}

func (h *Hub) tryAutoAssign(sessionID string) {
	sess, ok := h.Store.GetSession(sessionID)
	if !ok || sess.Stage != protocol.StageQueued {
		return
	}
	group := sess.GroupID
	if group == "" {
		group = sess.Skill
	}
	cs, ok := h.Store.PickCS(group)
	if !ok {
		return
	}
	if err := h.assignToCS(sessionID, cs.ID); err != nil {
		log.Printf("auto-assign %s: %v", sessionID, err)
	}
}

func (h *Hub) handleAssign(c *Client, env protocol.Envelope) {
	if c.Role != protocol.RoleCS {
		return
	}
	sessionID := env.SessionID
	csID := c.CSID
	if env.Meta != nil {
		if id, ok := env.Meta["csId"].(string); ok && id != "" {
			csID = id
		}
	}
	if err := h.assignToCS(sessionID, csID); err != nil {
		h.sendToConn(c.Conn.ID(), protocol.Envelope{
			ID: uuid.NewString(), Type: protocol.TypeError, SessionID: sessionID,
			Content: err.Error(), Ts: time.Now().UnixMilli(),
		})
	}
}

func (h *Hub) assignToCS(sessionID, csID string) error {
	return h.assignToCSOpts(sessionID, csID, assignOpts{})
}

type assignOpts struct {
	requireOnline bool
	skipGroup     bool // admin may take any group
}

func (h *Hub) assignToCSOpts(sessionID, csID string, opts assignOpts) error {
	cs, ok := h.Store.GetCS(csID)
	if !ok {
		return fmt.Errorf("坐席不存在，请重新登录后再接入")
	}
	if opts.requireOnline && !cs.Online {
		return fmt.Errorf("坐席未在线，请确认接待台 WebSocket 已连接")
	}
	prev, _ := h.Store.GetSession(sessionID)
	if prev == nil {
		return fmt.Errorf("会话不存在")
	}
	prevCSID := prev.CSID
	// Transfer / assign must stay inside the same CS group (unless admin bypass).
	sessGroup := store.NormalizeGroupID(prev.GroupID)
	if sessGroup == "general" {
		sessGroup = store.NormalizeGroupID(prev.Skill)
	}
	if !opts.skipGroup {
		if prevCSID != "" && prevCSID != csID {
			if from, ok := h.Store.GetCS(prevCSID); ok && !store.SameGroup(from.GroupID, cs.GroupID) {
				return fmt.Errorf("只能转接给同组坐席")
			}
		}
		if prev.Stage == protocol.StageQueued || prev.Stage == protocol.StageAgent || prev.Stage == protocol.StageHuman {
			if !store.SameGroup(cs.GroupID, sessGroup) && prev.Stage != protocol.StageAgent {
				// Allow taking queued/human only within group; brand-new agent-stage take adopts CS group.
				if prev.Stage == protocol.StageQueued || prev.Stage == protocol.StageHuman {
					return fmt.Errorf("只能接待本分组（%s）的会话", cs.GroupID)
				}
			}
		}
	}
	sess, ok := h.Store.UpdateSession(sessionID, func(s *store.Session) {
		s.Stage = protocol.StageHuman
		s.CSID = csID
		s.CSName = cs.Name
		if prev.Stage == protocol.StageAgent || s.GroupID == "" {
			s.GroupID = store.NormalizeGroupID(cs.GroupID)
			if s.Skill == "" || s.Skill == "general" {
				s.Skill = s.GroupID
			}
		} else {
			s.GroupID = store.NormalizeGroupID(s.GroupID)
		}
	})
	if !ok {
		return fmt.Errorf("更新会话失败")
	}
	if err := h.Store.RemoveFromQueue(sessionID); err != nil {
		log.Printf("RemoveFromQueue: %v", err)
	}
	if prevCSID != "" && prevCSID != csID {
		if err := h.Store.IncCSLoad(prevCSID, -1); err != nil {
			log.Printf("IncCSLoad prev: %v", err)
		}
	}
	if prevCSID != csID {
		if err := h.Store.IncCSLoad(csID, 1); err != nil {
			log.Printf("IncCSLoad: %v", err)
		}
	}

	action := "已为您接入客服「" + cs.Name + "」，请描述具体需求。"
	if prevCSID != "" && prevCSID != csID {
		action = "会话已转接至客服「" + cs.Name + "」。"
	}
	sys := store.ChatMessage{
		ID: uuid.NewString(), SessionID: sessionID,
		From: "system", FromRole: protocol.RoleSystem, FromName: "系统",
		Content: action,
		Ts: time.Now().UnixMilli(), Source: "system",
	}
	if err := h.Store.AppendMessage(sys); err != nil {
		log.Printf("AppendMessage: %v", err)
	}

	payload := protocol.Envelope{
		ID: uuid.NewString(), Type: protocol.TypeAssign, SessionID: sessionID,
		Content: "assigned",
		Meta: map[string]any{
			"session": sess,
			"cs":      cs,
			"message": sys,
		},
		Ts: time.Now().UnixMilli(),
	}
	h.routeToUser(sess.UserID, payload)
	h.routeToCS(csID, payload)
	h.routeBroadcastCS(protocol.Envelope{
		ID: uuid.NewString(), Type: protocol.TypeAssign, SessionID: sessionID,
		Content: "assigned_broadcast",
		Meta:    map[string]any{"session": sess, "queue": h.queueSnapshot()},
		Ts:      time.Now().UnixMilli(),
	})
	// Lead ownership follows the receiving CS group.
	h.syncLeadFromSession(sess, true)
	return nil
}

func (h *Hub) handleTyping(c *Client, env protocol.Envelope) {
	sess, ok := h.Store.GetSession(env.SessionID)
	if !ok {
		return
	}
	out := protocol.Envelope{
		ID: uuid.NewString(), Type: protocol.TypeTyping, SessionID: sess.ID,
		From: c.UserID, FromRole: c.Role, FromName: c.UserName, Ts: time.Now().UnixMilli(),
	}
	if c.Role == protocol.RoleUser && sess.CSID != "" {
		h.routeToCS(sess.CSID, out)
	}
	if c.Role == protocol.RoleCS {
		h.routeToUser(sess.UserID, out)
	}
}

func (h *Hub) queueSnapshot() []store.Session {
	ids := h.Store.ListQueue()
	out := make([]store.Session, 0, len(ids))
	for _, id := range ids {
		if s, ok := h.Store.GetSession(id); ok {
			out = append(out, *s)
		}
	}
	return out
}

func (h *Hub) broadcastCSPresence() {
	h.routeBroadcastCS(protocol.Envelope{
		ID: uuid.NewString(), Type: protocol.TypePresence,
		Content: "cs_update",
		Meta:    map[string]any{"agents": h.Store.ListCS(), "queue": h.queueSnapshot()},
		Ts:      time.Now().UnixMilli(),
	})
}

// ManualAssign is used by REST API. Online WS is not required so desk reply/assign works over HTTP.
func (h *Hub) ManualAssign(sessionID, csID string) error {
	if _, ok := h.Store.SetCSOnline(csID, true, "http-assign"); !ok {
		// seat row may still be missing; assignToCSOpts will surface a clear error
	}
	return h.assignToCSOpts(sessionID, csID, assignOpts{})
}

// ManualAssignAsAdmin skips group walls (admin may take any seat's session).
func (h *Hub) ManualAssignAsAdmin(sessionID, csID string) error {
	if _, ok := h.Store.SetCSOnline(csID, true, "http-assign"); !ok {
	}
	return h.assignToCSOpts(sessionID, csID, assignOpts{skipGroup: true})
}

// CloseSession closes a session.
func (h *Hub) CloseSession(sessionID string) (*store.Session, bool) {
	sess, ok := h.Store.UpdateSession(sessionID, func(s *store.Session) {
		if s.CSID != "" {
			if err := h.Store.IncCSLoad(s.CSID, -1); err != nil {
				log.Printf("IncCSLoad: %v", err)
			}
		}
		s.Stage = protocol.StageClosed
		s.ClosedAt = time.Now().UnixMilli()
	})
	if !ok {
		return nil, false
	}
	sys := store.ChatMessage{
		ID: uuid.NewString(), SessionID: sessionID,
		From: "system", FromRole: protocol.RoleSystem, FromName: "系统",
		Content: "会话已结束，感谢您的咨询。",
		Ts: time.Now().UnixMilli(), Source: "system",
	}
	if err := h.Store.AppendMessage(sys); err != nil {
		log.Printf("AppendMessage: %v", err)
	}
	env := protocol.Envelope{
		ID: sys.ID, Type: protocol.TypeSystem, SessionID: sessionID,
		Content: sys.Content, Meta: map[string]any{"stage": protocol.StageClosed}, Ts: sys.Ts,
	}
	h.routeToUser(sess.UserID, env)
	if sess.CSID != "" {
		h.routeToCS(sess.CSID, env)
	}
	return sess, true
}
