package ws

import (
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"

	"github.com/csdesk/im-server/internal/hub"
	"github.com/csdesk/im-server/internal/protocol"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
)

func clientIP(r *http.Request) string {
	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		parts := strings.Split(xff, ",")
		return strings.TrimSpace(parts[0])
	}
	if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
		return xri
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

type httpConn struct {
	id   string
	conn *websocket.Conn
	mu   sync.Mutex
}

func (c *httpConn) ID() string { return c.id }

func (c *httpConn) Send(b []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.conn.WriteMessage(websocket.TextMessage, b)
}

func (c *httpConn) Close() error {
	return c.conn.Close()
}

// HTTPHandler upgrades /ws on the HTTP API port so the admin desk works
// behind a single published origin (no separate :3856 requirement).
func HTTPHandler(h *hub.Hub) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			log.Printf("http ws upgrade: %v", err)
			return
		}
		q := r.URL.Query()
		role := q.Get("role")
		if role == "" {
			role = protocol.RoleUser
		}
		userID := q.Get("userId")
		userName := q.Get("userName")
		if userName == "" {
			userName = q.Get("name")
		}
		csID := q.Get("csId")
		groupID := q.Get("groupId")
		skill := q.Get("skill")
		isAdmin := q.Get("isAdmin") == "1" || q.Get("isAdmin") == "true"
		if userID == "" {
			userID = uuid.NewString()
		}
		if userName == "" {
			if role == protocol.RoleCS {
				userName = "客服"
			} else {
				userName = "访客"
			}
		}
		c := &httpConn{id: uuid.NewString(), conn: conn}
		client := &hub.Client{
			Conn:     c,
			UserID:   userID,
			UserName: userName,
			Role:     role,
			CSID:     csID,
			GroupID:  groupID,
			Skill:    skill,
			IsAdmin:  isAdmin,
			ClientIP: clientIP(r),
			Sessions: map[string]struct{}{},
		}
		h.Register(client)
		defer func() {
			h.Unregister(c.ID())
			_ = c.Close()
		}()

		for {
			_, payload, err := conn.ReadMessage()
			if err != nil {
				return
			}
			h.HandleMessage(c.ID(), payload)
		}
	}
}

// Query helpers kept for tests.
func parseHTTPQuery(raw string) url.Values {
	u, err := url.Parse(raw)
	if err != nil {
		return url.Values{}
	}
	return u.Query()
}
