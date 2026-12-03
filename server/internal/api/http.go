package api

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/csdesk/im-server/internal/auth"
	"github.com/csdesk/im-server/internal/hub"
	"github.com/csdesk/im-server/internal/llm"
	"github.com/csdesk/im-server/internal/protocol"
	"github.com/csdesk/im-server/internal/rag"
	"github.com/csdesk/im-server/internal/redisx"
	"github.com/csdesk/im-server/internal/store"
)

type Server struct {
	Hub         *hub.Hub
	Store       store.Store
	Users       *store.UserStore
	Roles       *store.RoleStore
	RAG         *rag.Engine
	LLM         *llm.Client
	LLMSettings *llm.SettingsStore
	Bus         *redisx.Bus
	WebDir      string
	WSHandler   http.HandlerFunc
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/health", s.handleHealth)
	mux.HandleFunc("/api/auth/register", s.handleRegister)
	mux.HandleFunc("/api/auth/login", s.handleLogin)
	mux.HandleFunc("/api/auth/me", s.handleMe)
	mux.HandleFunc("/api/users", s.handleUsers)
	mux.HandleFunc("/api/users/", s.handleUserItem)
	mux.HandleFunc("/api/sessions", s.handleSessions)
	mux.HandleFunc("/api/sessions/", s.handleSessionSub)
	mux.HandleFunc("/api/cs", s.handleCS)
	mux.HandleFunc("/api/cs/groups", s.handleCSGroups)
	mux.HandleFunc("/api/roles", s.handleRoles)
	mux.HandleFunc("/api/roles/", s.handleRoleItem)
	mux.HandleFunc("/api/queue", s.handleQueue)
	if s.WSHandler != nil {
		mux.HandleFunc("/ws", s.WSHandler)
	}
	mux.HandleFunc("/api/kb", s.handleKB)
	mux.HandleFunc("/api/kb/", s.handleKBItem)
	mux.HandleFunc("/api/kb/search", s.handleKBSearch)
	mux.HandleFunc("/api/kb/embed-status", s.handleKBEmbedStatus)
	mux.HandleFunc("/api/kb/reindex", s.handleKBReindex)
	mux.HandleFunc("/api/llm/settings", s.handleLLMSettings)
	mux.HandleFunc("/api/llm/test", s.handleLLMTest)
	mux.HandleFunc("/api/stats", s.handleStats)

	if s.WebDir != "" {
		fs := http.FileServer(http.Dir(s.WebDir))
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/api/") {
				http.NotFound(w, r)
				return
			}
			path := filepath.Join(s.WebDir, filepath.Clean(r.URL.Path))
			if r.URL.Path != "/" {
				if st, err := os.Stat(path); err == nil && !st.IsDir() {
					fs.ServeHTTP(w, r)
					return
				}
			}
			http.ServeFile(w, r, filepath.Join(s.WebDir, "index.html"))
		})
	}

	return withCORS(mux)
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func readJSON(r *http.Request, v any) error {
	defer r.Body.Close()
	b, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	out := map[string]any{
		"ok":      true,
		"service": "csdesk-gateway",
		"engine":  "gnet",
		"time":    time.Now().UnixMilli(),
		"mode":    "redis-routing",
	}
	if s.Bus != nil {
		out["gatewayId"] = s.Bus.GatewayID
		out["redis"] = true
	}
	writeJSON(w, 200, out)
}

func (s *Server) handleSessions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, 405, map[string]string{"error": "method not allowed"})
		return
	}
	claims, ok := s.requireAuth(w, r, "admin", "cs")
	if !ok {
		return
	}
	writeJSON(w, 200, s.filterSessionsForViewer(s.Store.ListSessions(), claims))
}

func (s *Server) viewerGroup(claims *auth.Claims) (groupID string, isAdmin bool) {
	isAdmin = claims.Role == "admin"
	user, err := s.Users.GetByID(claims.UserID)
	if err != nil {
		return store.NormalizeGroupID(claims.Skill), isAdmin
	}
	groupID = store.NormalizeGroupID(user.GroupID)
	if groupID == "general" {
		groupID = store.NormalizeGroupID(user.Skill)
	}
	return groupID, isAdmin
}

func (s *Server) filterSessionsForViewer(all []store.Session, claims *auth.Claims) []store.Session {
	groupID, isAdmin := s.viewerGroup(claims)
	if isAdmin {
		return all
	}
	out := make([]store.Session, 0, len(all))
	for _, sess := range all {
		if store.SessionVisibleToGroup(sess, groupID, claims.UserID) {
			out = append(out, sess)
		}
	}
	return out
}

func (s *Server) handleSessionSub(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api/sessions/")
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		writeJSON(w, 404, map[string]string{"error": "not found"})
		return
	}
	id := parts[0]
	if len(parts) == 1 && r.Method == http.MethodGet {
		claims, ok := s.requireAuth(w, r, "admin", "cs")
		if !ok {
			return
		}
		sess, ok := s.Store.GetSession(id)
		if !ok {
			writeJSON(w, 404, map[string]string{"error": "not found"})
			return
		}
		if claims.Role != "admin" {
			groupID, _ := s.viewerGroup(claims)
			if !store.SessionVisibleToGroup(*sess, groupID, claims.UserID) {
				writeJSON(w, 403, map[string]string{"error": "无权查看其他分组的会话"})
				return
			}
		}
		writeJSON(w, 200, map[string]any{
			"session":  sess,
			"messages": s.Store.ListMessages(id),
		})
		return
	}
	if len(parts) == 1 && r.Method == http.MethodPatch {
		if _, ok := s.requireAuth(w, r, "admin", "cs"); !ok {
			return
		}
		var body struct {
			Summary *string  `json:"summary"`
			Skill   *string  `json:"skill"`
			Tags    []string `json:"tags"`
		}
		if err := readJSON(r, &body); err != nil {
			writeJSON(w, 400, map[string]string{"error": "invalid json"})
			return
		}
		sess, ok := s.Store.UpdateSession(id, func(sess *store.Session) {
			if body.Summary != nil {
				sess.Summary = *body.Summary
			}
			if body.Skill != nil && *body.Skill != "" {
				sess.Skill = *body.Skill
				sess.GroupID = store.NormalizeGroupID(*body.Skill)
			}
			if body.Tags != nil {
				sess.Tags = body.Tags
			}
		})
		if !ok {
			writeJSON(w, 404, map[string]string{"error": "not found"})
			return
		}
		writeJSON(w, 200, sess)
		return
	}
	if len(parts) == 2 && parts[1] == "messages" && r.Method == http.MethodGet {
		writeJSON(w, 200, s.Store.ListMessages(id))
		return
	}
	if len(parts) == 2 && parts[1] == "assign" && r.Method == http.MethodPost {
		claims, ok := s.requireAuth(w, r, "admin", "cs")
		if !ok {
			return
		}
		var body struct {
			CSID string `json:"csId"`
		}
		if err := readJSON(r, &body); err != nil || body.CSID == "" {
			writeJSON(w, 400, map[string]string{"error": "csId required"})
			return
		}
		// Non-admin may only assign/transfer within their own group, and only to same-group seats.
		if claims.Role != "admin" {
			groupID, _ := s.viewerGroup(claims)
			target, ok := s.Store.GetCS(body.CSID)
			if !ok {
				writeJSON(w, 400, map[string]string{"error": "目标坐席不存在"})
				return
			}
			if !store.SameGroup(target.GroupID, groupID) {
				writeJSON(w, 403, map[string]string{"error": "只能转接给同组坐席"})
				return
			}
			if sess, ok := s.Store.GetSession(id); ok {
				if sess.Stage != protocol.StageAgent && !store.SessionVisibleToGroup(*sess, groupID, claims.UserID) {
					writeJSON(w, 403, map[string]string{"error": "无权接待其他分组的会话"})
					return
				}
			}
		}
		var err error
		if claims.Role == "admin" {
			err = s.Hub.ManualAssignAsAdmin(id, body.CSID)
		} else {
			err = s.Hub.ManualAssign(id, body.CSID)
		}
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		sess, _ := s.Store.GetSession(id)
		writeJSON(w, 200, sess)
		return
	}
	if len(parts) == 2 && parts[1] == "messages" && r.Method == http.MethodPost {
		claims, ok := s.requireAuth(w, r, "admin", "cs")
		if !ok {
			return
		}
		var body struct {
			Content string `json:"content"`
		}
		if err := readJSON(r, &body); err != nil || strings.TrimSpace(body.Content) == "" {
			writeJSON(w, 400, map[string]string{"error": "content required"})
			return
		}
		user, err := s.Users.GetByID(claims.UserID)
		if err != nil {
			writeJSON(w, 401, map[string]string{"error": "unauthorized"})
			return
		}
		msg, err := s.Hub.PostCSChat(user.ID, user.DisplayName, id, body.Content)
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, msg)
		return
	}
	if len(parts) == 2 && parts[1] == "close" && r.Method == http.MethodPost {
		if _, ok := s.requireAuth(w, r, "admin", "cs"); !ok {
			return
		}
		sess, ok := s.Hub.CloseSession(id)
		if !ok {
			writeJSON(w, 404, map[string]string{"error": "not found"})
			return
		}
		writeJSON(w, 200, sess)
		return
	}
	writeJSON(w, 404, map[string]string{"error": "not found"})
}

func (s *Server) handleCS(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, 405, map[string]string{"error": "method not allowed"})
		return
	}
	claims, ok := s.requireAuth(w, r, "admin", "cs")
	if !ok {
		return
	}
	if claims.Role == "admin" {
		writeJSON(w, 200, s.Store.ListCS())
		return
	}
	groupID, _ := s.viewerGroup(claims)
	writeJSON(w, 200, s.Store.ListCSByGroup(groupID))
}

func (s *Server) handleCSGroups(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		if _, ok := s.requireAuth(w, r, "admin", "cs"); !ok {
			return
		}
		writeJSON(w, 200, s.Store.ListGroups())
	case http.MethodPost:
		if _, ok := s.requireAuth(w, r, "admin"); !ok {
			return
		}
		var body struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		}
		if err := readJSON(r, &body); err != nil {
			writeJSON(w, 400, map[string]string{"error": "invalid json"})
			return
		}
		g, err := s.Store.CreateGroup(body.ID, body.Name)
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, g)
	default:
		writeJSON(w, 405, map[string]string{"error": "method not allowed"})
	}
}

func (s *Server) handleQueue(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, 405, map[string]string{"error": "method not allowed"})
		return
	}
	claims, ok := s.requireAuth(w, r, "admin", "cs")
	if !ok {
		return
	}
	ids := s.Store.ListQueue()
	out := make([]store.Session, 0, len(ids))
	for _, id := range ids {
		if sess, ok := s.Store.GetSession(id); ok {
			out = append(out, *sess)
		}
	}
	writeJSON(w, 200, s.filterSessionsForViewer(out, claims))
}

func (s *Server) kbAccess(claims *auth.Claims) rag.Access {
	groupID, isAdmin := s.viewerGroup(claims)
	return rag.Access{GroupID: groupID, AllowAdmin: isAdmin}
}

func (s *Server) prepareKBDoc(claims *auth.Claims, doc store.KnowledgeDoc) (store.KnowledgeDoc, error) {
	groupID, isAdmin := s.viewerGroup(claims)
	doc.Visibility = store.NormalizeKBVisibility(doc.Visibility)
	if !isAdmin {
		// CS may only maintain private docs for their own group.
		doc.Visibility = "private"
		doc.GroupID = groupID
	} else if doc.Visibility == "private" {
		doc.GroupID = store.NormalizeGroupID(doc.GroupID)
		if doc.GroupID == "" {
			return doc, errBadRequest("private knowledge requires groupId")
		}
	} else {
		doc.GroupID = ""
	}
	return doc, nil
}

func (s *Server) canManageKB(claims *auth.Claims, doc store.KnowledgeDoc) bool {
	_, isAdmin := s.viewerGroup(claims)
	if isAdmin {
		return true
	}
	groupID, _ := s.viewerGroup(claims)
	return store.NormalizeKBVisibility(doc.Visibility) == "private" && store.SameGroup(doc.GroupID, groupID)
}

func (s *Server) handleKB(w http.ResponseWriter, r *http.Request) {
	claims, ok := s.requireAuth(w, r, "admin", "cs")
	if !ok {
		return
	}
	access := s.kbAccess(claims)
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, 200, s.RAG.ListFor(access))
	case http.MethodPost:
		var doc store.KnowledgeDoc
		if err := readJSON(r, &doc); err != nil {
			writeJSON(w, 400, map[string]string{"error": "invalid json"})
			return
		}
		if doc.Title == "" || doc.Content == "" {
			writeJSON(w, 400, map[string]string{"error": "title and content required"})
			return
		}
		prepared, err := s.prepareKBDoc(claims, doc)
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		prepared.Enabled = true
		writeJSON(w, 200, s.RAG.Upsert(prepared))
	default:
		writeJSON(w, 405, map[string]string{"error": "method not allowed"})
	}
}

func (s *Server) handleKBItem(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/api/kb/")
	id = strings.Trim(id, "/")
	if id == "" {
		writeJSON(w, 404, map[string]string{"error": "not found"})
		return
	}
	switch id {
	case "search":
		s.handleKBSearch(w, r)
		return
	case "embed-status":
		s.handleKBEmbedStatus(w, r)
		return
	case "reindex":
		s.handleKBReindex(w, r)
		return
	}
	claims, ok := s.requireAuth(w, r, "admin", "cs")
	if !ok {
		return
	}
	access := s.kbAccess(claims)
	switch r.Method {
	case http.MethodGet:
		doc, found := s.RAG.Get(id)
		if !found || !store.KBVisibleTo(*doc, access.GroupID, access.AllowAdmin) {
			writeJSON(w, 404, map[string]string{"error": "not found"})
			return
		}
		writeJSON(w, 200, doc)
	case http.MethodPut:
		existing, found := s.RAG.Get(id)
		if !found {
			writeJSON(w, 404, map[string]string{"error": "not found"})
			return
		}
		if !s.canManageKB(claims, *existing) {
			writeJSON(w, 403, map[string]string{"error": "只能管理本组私有知识库"})
			return
		}
		var doc store.KnowledgeDoc
		if err := readJSON(r, &doc); err != nil {
			writeJSON(w, 400, map[string]string{"error": "invalid json"})
			return
		}
		doc.ID = id
		prepared, err := s.prepareKBDoc(claims, doc)
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, s.RAG.Upsert(prepared))
	case http.MethodDelete:
		existing, found := s.RAG.Get(id)
		if !found {
			writeJSON(w, 404, map[string]string{"error": "not found"})
			return
		}
		if !s.canManageKB(claims, *existing) {
			writeJSON(w, 403, map[string]string{"error": "只能管理本组私有知识库"})
			return
		}
		if !s.RAG.Delete(id) {
			writeJSON(w, 404, map[string]string{"error": "not found"})
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	default:
		writeJSON(w, 405, map[string]string{"error": "method not allowed"})
	}
}

func (s *Server) handleKBSearch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, 405, map[string]string{"error": "method not allowed"})
		return
	}
	claims, ok := s.requireAuth(w, r, "admin", "cs")
	if !ok {
		return
	}
	q := r.URL.Query().Get("q")
	writeJSON(w, 200, s.RAG.RetrieveFor(q, 5, s.kbAccess(claims)))
}

func (s *Server) handleStats(w http.ResponseWriter, r *http.Request) {
	sessions := s.Store.ListSessions()
	var agentN, queuedN, humanN, closedN int
	for _, sess := range sessions {
		switch sess.Stage {
		case "agent":
			agentN++
		case "queued":
			queuedN++
		case "human":
			humanN++
		case "closed":
			closedN++
		}
	}
	online := 0
	for _, a := range s.Store.ListCS() {
		if a.Online {
			online++
		}
	}
	llmReady := s.LLM != nil && s.LLM.Ready()
	embed := s.RAG.EmbedStatus()
	writeJSON(w, 200, map[string]any{
		"sessions":      len(sessions),
		"stageAgent":    agentN,
		"stageQueued":   queuedN,
		"stageHuman":    humanN,
		"stageClosed":   closedN,
		"queueLen":      s.Store.QueueLen(),
		"csOnline":      online,
		"knowledgeDocs": len(s.RAG.ListFor(rag.Access{AllowAdmin: true})),
		"llmReady":      llmReady,
		"kbEmbedded":    embed.Embedded,
		"kbPending":     embed.Pending,
	})
}
