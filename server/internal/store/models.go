package store

import (
	"sync"
	"time"
)

type User struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Role string `json:"role"` // user | cs | agent
}

type CSAgent struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Skill    string `json:"skill"` // billing | product | general | technical
	Online   bool   `json:"online"`
	Load     int    `json:"load"`
	MaxLoad  int    `json:"maxLoad"`
	ConnID   string `json:"-"`
	LastSeen int64  `json:"lastSeen"`
}

type Session struct {
	ID           string   `json:"id"`
	UserID       string   `json:"userId"`
	UserName     string   `json:"userName"`
	Stage        string   `json:"stage"`
	Skill        string   `json:"skill"`
	CSID         string   `json:"csId,omitempty"`
	CSName       string   `json:"csName,omitempty"`
	Summary      string   `json:"summary"`
	Tags         []string `json:"tags"`
	CreatedAt    int64    `json:"createdAt"`
	UpdatedAt    int64    `json:"updatedAt"`
	ClosedAt     int64    `json:"closedAt,omitempty"`
	MessageCount int      `json:"messageCount"`
}

type ChatMessage struct {
	ID        string `json:"id"`
	SessionID string `json:"sessionId"`
	From      string `json:"from"`
	FromRole  string `json:"fromRole"`
	FromName  string `json:"fromName"`
	Content   string `json:"content"`
	Ts        int64  `json:"ts"`
	Source    string `json:"source,omitempty"` // rag | llm | human | system
}

type KnowledgeDoc struct {
	ID        string   `json:"id"`
	Title     string   `json:"title"`
	Category  string   `json:"category"`
	Content   string   `json:"content"`
	Tags      []string `json:"tags"`
	UpdatedAt int64    `json:"updatedAt"`
	Enabled   bool     `json:"enabled"`
}

type MemoryStore struct {
	mu       sync.RWMutex
	sessions map[string]*Session
	messages map[string][]ChatMessage // sessionID -> msgs
	csAgents map[string]*CSAgent
	queue    []string // session IDs waiting for CS
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		sessions: make(map[string]*Session),
		messages: make(map[string][]ChatMessage),
		csAgents: make(map[string]*CSAgent),
		queue:    make([]string, 0),
	}
}

func (s *MemoryStore) SeedCS() {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UnixMilli()
	defaults := []*CSAgent{
		{ID: "cs-billing-01", Name: "小陈·账单", Skill: "billing", MaxLoad: 5, LastSeen: now},
		{ID: "cs-product-01", Name: "小周·产品", Skill: "product", MaxLoad: 5, LastSeen: now},
		{ID: "cs-tech-01", Name: "小李·技术", Skill: "technical", MaxLoad: 5, LastSeen: now},
		{ID: "cs-general-01", Name: "小王·综合", Skill: "general", MaxLoad: 8, LastSeen: now},
	}
	for _, a := range defaults {
		s.csAgents[a.ID] = a
	}
}

func (s *MemoryStore) UpsertSession(sess *Session) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessions[sess.ID] = sess
}

func (s *MemoryStore) GetSession(id string) (*Session, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	sess, ok := s.sessions[id]
	if !ok {
		return nil, false
	}
	cp := *sess
	return &cp, true
}

func (s *MemoryStore) ListSessions() []Session {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Session, 0, len(s.sessions))
	for _, sess := range s.sessions {
		out = append(out, *sess)
	}
	return out
}

func (s *MemoryStore) AppendMessage(msg ChatMessage) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.messages[msg.SessionID] = append(s.messages[msg.SessionID], msg)
	if sess, ok := s.sessions[msg.SessionID]; ok {
		sess.MessageCount++
		sess.UpdatedAt = msg.Ts
	}
}

func (s *MemoryStore) ListMessages(sessionID string) []ChatMessage {
	s.mu.RLock()
	defer s.mu.RUnlock()
	src := s.messages[sessionID]
	out := make([]ChatMessage, len(src))
	copy(out, src)
	return out
}

func (s *MemoryStore) Enqueue(sessionID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, id := range s.queue {
		if id == sessionID {
			return
		}
	}
	s.queue = append(s.queue, sessionID)
}

func (s *MemoryStore) DequeueForSkill(skill string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, id := range s.queue {
		sess, ok := s.sessions[id]
		if !ok {
			continue
		}
		if skill == "general" || sess.Skill == "" || sess.Skill == skill || sess.Skill == "general" {
			s.queue = append(s.queue[:i], s.queue[i+1:]...)
			return id, true
		}
	}
	// fallback: any
	if len(s.queue) == 0 {
		return "", false
	}
	id := s.queue[0]
	s.queue = s.queue[1:]
	return id, true
}

func (s *MemoryStore) RemoveFromQueue(sessionID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.queue[:0]
	for _, id := range s.queue {
		if id != sessionID {
			out = append(out, id)
		}
	}
	s.queue = out
}

func (s *MemoryStore) QueueLen() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.queue)
}

func (s *MemoryStore) ListQueue() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]string, len(s.queue))
	copy(out, s.queue)
	return out
}

func (s *MemoryStore) SetCSOnline(id string, online bool, connID string) (*CSAgent, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.csAgents[id]
	if !ok {
		return nil, false
	}
	a.Online = online
	a.ConnID = connID
	a.LastSeen = time.Now().UnixMilli()
	if !online {
		a.Load = 0
		a.ConnID = ""
	}
	cp := *a
	return &cp, true
}

func (s *MemoryStore) GetCS(id string) (*CSAgent, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	a, ok := s.csAgents[id]
	if !ok {
		return nil, false
	}
	cp := *a
	return &cp, true
}

func (s *MemoryStore) ListCS() []CSAgent {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]CSAgent, 0, len(s.csAgents))
	for _, a := range s.csAgents {
		out = append(out, *a)
	}
	return out
}

func (s *MemoryStore) PickCS(skill string) (*CSAgent, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var best *CSAgent
	for _, a := range s.csAgents {
		if !a.Online || a.Load >= a.MaxLoad {
			continue
		}
		if skill != "" && skill != "general" && a.Skill != skill && a.Skill != "general" {
			continue
		}
		if best == nil || a.Load < best.Load {
			cp := *a
			best = &cp
		}
	}
	if best == nil {
		// any online
		for _, a := range s.csAgents {
			if a.Online && a.Load < a.MaxLoad {
				cp := *a
				return &cp, true
			}
		}
		return nil, false
	}
	return best, true
}

func (s *MemoryStore) IncCSLoad(id string, delta int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if a, ok := s.csAgents[id]; ok {
		a.Load += delta
		if a.Load < 0 {
			a.Load = 0
		}
	}
}

func (s *MemoryStore) UpdateSession(id string, fn func(*Session)) (*Session, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.sessions[id]
	if !ok {
		return nil, false
	}
	fn(sess)
	sess.UpdatedAt = time.Now().UnixMilli()
	cp := *sess
	return &cp, true
}
