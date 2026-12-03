package store

import "strings"

type User struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Role string `json:"role"` // user | cs | agent
}

type CSGroup struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	SortOrder int     `json:"sortOrder"`
	Lat       float64 `json:"lat"`
	Lng       float64 `json:"lng"`
}

type CSAgent struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Skill    string `json:"skill"` // billing | product | general | technical
	GroupID  string `json:"groupId"`
	Online   bool   `json:"online"`
	Load     int    `json:"load"`
	MaxLoad  int    `json:"maxLoad"`
	ConnID   string `json:"-"`
	LastSeen int64  `json:"lastSeen"`
}

type Session struct {
	ID             string   `json:"id"`
	UserID         string   `json:"userId"`
	UserName       string   `json:"userName"`
	Stage          string   `json:"stage"`
	Skill          string   `json:"skill"`
	GroupID        string   `json:"groupId"`
	CSID           string   `json:"csId,omitempty"`
	CSName         string   `json:"csName,omitempty"`
	Summary        string   `json:"summary"`
	Tags           []string `json:"tags"`
	CreatedAt      int64    `json:"createdAt"`
	UpdatedAt      int64    `json:"updatedAt"`
	ClosedAt       int64    `json:"closedAt,omitempty"`
	MessageCount   int      `json:"messageCount"`
	LeadName       string   `json:"leadName,omitempty"`
	Phone          string   `json:"phone,omitempty"`
	Address        string   `json:"address,omitempty"`
	ClientIP       string   `json:"clientIp,omitempty"`
	UserLat        float64  `json:"userLat,omitempty"`
	UserLng        float64  `json:"userLng,omitempty"`
	RouteGroupIDs  []string `json:"routeGroupIds,omitempty"`
	RouteIndex     int      `json:"routeIndex,omitempty"`
	RouteOfferedAt int64    `json:"routeOfferedAt,omitempty"`
}

// LeadComplete reports whether phone + name + address were collected.
func (s Session) LeadComplete() bool {
	return strings.TrimSpace(s.Phone) != "" &&
		strings.TrimSpace(s.LeadName) != "" &&
		strings.TrimSpace(s.Address) != ""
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
	ID         string   `json:"id"`
	Title      string   `json:"title"`
	Category   string   `json:"category"`
	Content    string   `json:"content"`
	Tags       []string `json:"tags"`
	UpdatedAt  int64    `json:"updatedAt"`
	Enabled    bool     `json:"enabled"`
	Visibility string   `json:"visibility"` // public | private
	GroupID    string   `json:"groupId"`    // required when private
}

// NormalizeKBVisibility returns public or private.
func NormalizeKBVisibility(v string) string {
	if strings.EqualFold(strings.TrimSpace(v), "private") {
		return "private"
	}
	return "public"
}

// KBVisibleTo reports whether a knowledge doc may be used by the viewer.
// Public docs are visible to everyone. Private docs are only for the owning
// group (or admins when allowAdmin is true).
func KBVisibleTo(doc KnowledgeDoc, viewerGroup string, allowAdmin bool) bool {
	vis := NormalizeKBVisibility(doc.Visibility)
	if vis == "public" {
		return true
	}
	if allowAdmin {
		return true
	}
	return SameGroup(doc.GroupID, viewerGroup)
}

// Store is the persistence API used by Hub and REST handlers.
type Store interface {
	SeedCS() error
	UpsertSession(sess *Session) error
	GetSession(id string) (*Session, bool)
	ListSessions() []Session
	AppendMessage(msg ChatMessage) error
	ListMessages(sessionID string) []ChatMessage
	Enqueue(sessionID string) error
	DequeueForSkill(skill string) (string, bool)
	RemoveFromQueue(sessionID string) error
	QueueLen() int
	ListQueue() []string
	SetCSOnline(id string, online bool, connID string) (*CSAgent, bool)
	EnsureCSAgent(a CSAgent) error
	GetCS(id string) (*CSAgent, bool)
	ListCS() []CSAgent
	ListCSByGroup(groupID string) []CSAgent
	ListGroups() []CSGroup
	CreateGroup(id, name string) (*CSGroup, error)
	UpdateGroup(id string, name string, lat, lng float64) (*CSGroup, error)
	PickCS(skill string) (*CSAgent, bool)
	IncCSLoad(id string, delta int) error
	UpdateSession(id string, fn func(*Session)) (*Session, bool)
	ResetRuntimeState() error
	UpsertCSAgent(a CSAgent) error
}

// NormalizeGroupID maps empty / unknown values to general.
func NormalizeGroupID(id string) string {
	id = strings.TrimSpace(id)
	if id == "" {
		return "general"
	}
	return id
}

// SameGroup reports whether two group ids match after normalize.
func SameGroup(a, b string) bool {
	return NormalizeGroupID(a) == NormalizeGroupID(b)
}

// SessionVisibleToGroup is true when a CS in groupID may view the session.
func SessionVisibleToGroup(sess Session, groupID, csID string) bool {
	if sess.CSID != "" && sess.CSID == csID {
		return true
	}
	return SameGroup(sess.GroupID, groupID) || SameGroup(sess.Skill, groupID)
}
