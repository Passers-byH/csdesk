package store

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
	GetCS(id string) (*CSAgent, bool)
	ListCS() []CSAgent
	PickCS(skill string) (*CSAgent, bool)
	IncCSLoad(id string, delta int) error
	UpdateSession(id string, fn func(*Session)) (*Session, bool)
	ResetRuntimeState() error
	UpsertCSAgent(a CSAgent) error
}
