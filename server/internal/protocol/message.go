package protocol

import "time"

const (
	TypeChat       = "chat"
	TypeSystem     = "system"
	TypeTyping     = "typing"
	TypeJoin       = "join"
	TypeLeave      = "leave"
	TypeAssign     = "assign"
	TypeEscalate   = "escalate"
	TypeAgentReply = "agent_reply"
	TypeSession    = "session"
	TypeError      = "error"
	TypeAck        = "ack"
	TypePresence   = "presence"
)

const (
	RoleUser   = "user"
	RoleAgent  = "agent"  // AI triage bot
	RoleCS     = "cs"     // human customer service
	RoleSystem = "system"
)

const (
	StageAgent   = "agent"   // talking to AI agent
	StageQueued  = "queued"  // waiting for human CS
	StageHuman   = "human"   // connected to human CS
	StageClosed  = "closed"
)

// Envelope is the wire format for WebSocket / gnet frames.
type Envelope struct {
	ID        string         `json:"id"`
	Type      string         `json:"type"`
	SessionID string         `json:"sessionId,omitempty"`
	From      string         `json:"from,omitempty"`
	FromRole  string         `json:"fromRole,omitempty"`
	FromName  string         `json:"fromName,omitempty"`
	To        string         `json:"to,omitempty"`
	Content   string         `json:"content,omitempty"`
	Meta      map[string]any `json:"meta,omitempty"`
	Ts        int64          `json:"ts"`
}

func New(msgType, content string) Envelope {
	return Envelope{
		Type:    msgType,
		Content: content,
		Ts:      time.Now().UnixMilli(),
		Meta:    map[string]any{},
	}
}
