package hub

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/csdesk/im-server/internal/protocol"
	"github.com/csdesk/im-server/internal/store"
	"github.com/google/uuid"
)

// StartCascadeWatcher advances geo offers when the current group does not accept in time.
func (h *Hub) StartCascadeWatcher(ctx context.Context) {
	go func() {
		t := time.NewTicker(2 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				h.tickCascade()
			}
		}
	}()
}

func (h *Hub) cascadeTimeout() time.Duration {
	sec := store.DefaultCascadeTimeoutSec
	if h.Settings != nil {
		sec = h.Settings.CascadeTimeoutSec()
	}
	return time.Duration(sec) * time.Second
}

func (h *Hub) tickCascade() {
	timeoutMs := h.cascadeTimeout().Milliseconds()
	now := time.Now().UnixMilli()
	for _, sess := range h.Store.ListSessions() {
		if sess.Stage != protocol.StageQueued {
			continue
		}
		if len(sess.RouteGroupIDs) == 0 || sess.RouteOfferedAt == 0 {
			continue
		}
		if now-sess.RouteOfferedAt < timeoutMs {
			continue
		}
		h.advanceCascade(sess.ID)
	}
}

func (h *Hub) advanceCascade(sessionID string) {
	var nextGroup string
	sess, ok := h.Store.UpdateSession(sessionID, func(s *store.Session) {
		if s.Stage != protocol.StageQueued {
			return
		}
		if s.RouteIndex+1 >= len(s.RouteGroupIDs) {
			// Stay on last group; refresh offer clock.
			s.RouteOfferedAt = time.Now().UnixMilli()
			nextGroup = s.GroupID
			return
		}
		s.RouteIndex++
		s.GroupID = store.NormalizeGroupID(s.RouteGroupIDs[s.RouteIndex])
		s.Skill = s.GroupID
		s.RouteOfferedAt = time.Now().UnixMilli()
		nextGroup = s.GroupID
	})
	if !ok || sess.Stage != protocol.StageQueued || nextGroup == "" {
		return
	}

	sys := store.ChatMessage{
		ID: uuid.NewString(), SessionID: sessionID,
		From: "system", FromRole: protocol.RoleSystem, FromName: "系统",
		Content: fmt.Sprintf("附近门店暂未接通，正在为您转接下一近邻客服组（%s）…", nextGroup),
		Ts: time.Now().UnixMilli(), Source: "system",
	}
	_ = h.Store.AppendMessage(sys)
	h.routeToUser(sess.UserID, protocol.Envelope{
		ID: sys.ID, Type: protocol.TypeSystem, SessionID: sessionID,
		FromRole: protocol.RoleSystem, Content: sys.Content, Ts: sys.Ts,
		Meta: map[string]any{"stage": protocol.StageQueued, "session": sess},
	})

	h.notifyGroupOffer(sess, "cascade_offer")
	// Cascade moves session offer; keep lead ownership on original group (forceGroup=false).
	h.syncLeadFromSession(sess, false)
	h.tryAutoAssign(sessionID)
}

func (h *Hub) prepareGeoRoute(s *store.Session) {
	store.ApplyGeoOffer(s, h.Store.ListGroups())
}

func (h *Hub) notifyGroupOffer(sess *store.Session, content string) {
	env := protocol.Envelope{
		ID: uuid.NewString(), Type: protocol.TypeEscalate, SessionID: sess.ID,
		Content: content,
		Meta: map[string]any{
			"session": sess,
			"queue":   h.queueSnapshot(),
			"groupId": sess.GroupID,
		},
		Ts: time.Now().UnixMilli(),
	}
	h.notifyGroupCS(sess.GroupID, env)
	h.notifyAdminCS(env)
}

func (h *Hub) notifyGroupCS(groupID string, env protocol.Envelope) {
	groupID = store.NormalizeGroupID(groupID)
	for _, a := range h.Store.ListCSByGroup(groupID) {
		if a.Online {
			h.routeToCS(a.ID, env)
		}
	}
	raw, err := json.Marshal(env)
	if err != nil {
		return
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, c := range h.clients {
		if c.Role != protocol.RoleCS || c.IsAdmin {
			continue
		}
		gid := store.NormalizeGroupID(c.GroupID)
		if gid == "general" && c.Skill != "" {
			gid = store.NormalizeGroupID(c.Skill)
		}
		if !store.SameGroup(gid, groupID) {
			continue
		}
		_ = c.Conn.Send(raw)
	}
}

func (h *Hub) notifyAdminCS(env protocol.Envelope) {
	raw, err := json.Marshal(env)
	if err != nil {
		return
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, c := range h.clients {
		if c.Role == protocol.RoleCS && c.IsAdmin {
			_ = c.Conn.Send(raw)
		}
	}
}

// UpdateLead merges visitor lead fields into the session and upserts 留资用户.
// source: ads（广告页）/ chat（聊天）/ staff（坐席）.
func (h *Hub) UpdateLead(sessionID string, lead store.Session, source string) (*store.Session, error) {
	sess, ok := h.Store.UpdateSession(sessionID, func(s *store.Session) {
		if v := strings.TrimSpace(lead.LeadName); v != "" {
			s.LeadName = v
			if s.UserName == "" || s.UserName == "访客" {
				s.UserName = v
			}
		}
		if v := strings.TrimSpace(lead.Phone); v != "" {
			s.Phone = v
		}
		if v := strings.TrimSpace(lead.Address); v != "" {
			s.Address = v
		}
		if v := strings.TrimSpace(lead.ClientIP); v != "" {
			s.ClientIP = v
		}
		if lead.UserLat != 0 || lead.UserLng != 0 {
			s.UserLat = lead.UserLat
			s.UserLng = lead.UserLng
		}
	})
	if !ok {
		return nil, fmt.Errorf("会话不存在")
	}
	if h.Leads != nil {
		if _, err := h.Leads.UpsertFromSession(*sess, h.Store.ListGroups(), source); err != nil {
			return nil, fmt.Errorf("写入留资用户失败: %w", err)
		}
	}
	return sess, nil
}

// syncLeadFromSession refreshes the linked 留资用户 row after routing/assign.
func (h *Hub) syncLeadFromSession(sess *store.Session, forceGroup bool) {
	if h.Leads == nil || sess == nil {
		return
	}
	_ = h.Leads.SyncSessionMeta(*sess, forceGroup)
}

func (h *Hub) leadPrompt(sess *store.Session) string {
	missing := make([]string, 0, 3)
	if strings.TrimSpace(sess.Phone) == "" {
		missing = append(missing, "手机号")
	}
	if strings.TrimSpace(sess.LeadName) == "" {
		missing = append(missing, "姓名")
	}
	if strings.TrimSpace(sess.Address) == "" {
		missing = append(missing, "当前地址")
	}
	if len(missing) == 0 {
		return ""
	}
	return "为便于就近安排顾问，请补充您的" + strings.Join(missing, "、") + "（也可在页面留资卡片中填写）。"
}
