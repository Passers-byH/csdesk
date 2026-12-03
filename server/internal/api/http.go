package api

import (
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/csdesk/im-server/internal/auth"
	"github.com/csdesk/im-server/internal/hub"
	"github.com/csdesk/im-server/internal/kbimport"
	"github.com/csdesk/im-server/internal/llm"
	"github.com/csdesk/im-server/internal/protocol"
	"github.com/csdesk/im-server/internal/rag"
	"github.com/csdesk/im-server/internal/redisx"
	"github.com/csdesk/im-server/internal/store"
)

func requestIP(r *http.Request) string {
	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		return strings.TrimSpace(strings.Split(xff, ",")[0])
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

type Server struct {
	Hub         *hub.Hub
	Store       store.Store
	Users       *store.UserStore
	Leads       *store.LeadStore
	Roles       *store.RoleStore
	Settings    *store.SettingsStore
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
	mux.HandleFunc("/api/leads", s.handleLeads)
	mux.HandleFunc("/api/leads/", s.handleLeadItem)
	mux.HandleFunc("/api/cs", s.handleCS)
	mux.HandleFunc("/api/cs/groups", s.handleCSGroups)
	mux.HandleFunc("/api/cs/groups/", s.handleCSGroupItem)
	mux.HandleFunc("/api/roles", s.handleRoles)
	mux.HandleFunc("/api/roles/", s.handleRoleItem)
	mux.HandleFunc("/api/queue", s.handleQueue)
	mux.HandleFunc("/api/settings/cascade", s.handleCascadeSettings)
	if s.WSHandler != nil {
		mux.HandleFunc("/ws", s.WSHandler)
	}
	mux.HandleFunc("/api/kb", s.handleKB)
	mux.HandleFunc("/api/kb/import", s.handleKBImport)
	mux.HandleFunc("/api/kb/search", s.handleKBSearch)
	mux.HandleFunc("/api/kb/embed-status", s.handleKBEmbedStatus)
	mux.HandleFunc("/api/kb/reindex", s.handleKBReindex)
	mux.HandleFunc("/api/kb/", s.handleKBItem)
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

func (s *Server) handleLeads(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, 405, map[string]string{"error": "method not allowed"})
		return
	}
	claims, ok := s.requireAuth(w, r, "admin", "cs")
	if !ok {
		return
	}
	if s.Leads == nil {
		writeJSON(w, 200, store.LeadPage{Items: []store.LeadUser{}, Page: 1, PageSize: 10})
		return
	}
	groupID, isAdmin := s.viewerGroup(claims)
	q := r.URL.Query()
	page := 1
	pageSize := 10
	if v := strings.TrimSpace(q.Get("page")); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			page = n
		}
	}
	if v := strings.TrimSpace(q.Get("pageSize")); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			pageSize = n
		}
	}
	query := store.LeadListQuery{
		Stage:         q.Get("stage"),
		ConvertResult: q.Get("convertResult"),
		Source:        q.Get("source"),
		Q:             q.Get("q"),
		OnlyComplete:  q.Get("onlyComplete") == "1" || strings.EqualFold(q.Get("onlyComplete"), "true"),
		FilterGroup:   q.Get("groupId"),
		CreatedFrom:   q.Get("createdFrom"),
		CreatedTo:     q.Get("createdTo"),
		SignedFrom:    q.Get("signedFrom"),
		SignedTo:      q.Get("signedTo"),
		EndedFrom:     q.Get("endedFrom"),
		EndedTo:       q.Get("endedTo"),
		Page:          page,
		PageSize:      pageSize,
	}
	if !isAdmin {
		query.GroupID = groupID
		query.FilterGroup = ""
	}
	out, err := s.Leads.ListPage(query)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	if out.Items == nil {
		out.Items = []store.LeadUser{}
	}
	writeJSON(w, 200, out)
}

func (s *Server) handleLeadItem(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/api/leads/")
	id = strings.Trim(id, "/")
	if id == "" || strings.Contains(id, "/") {
		writeJSON(w, 404, map[string]string{"error": "not found"})
		return
	}
	claims, ok := s.requireAuth(w, r, "admin", "cs")
	if !ok {
		return
	}
	if s.Leads == nil {
		writeJSON(w, 503, map[string]string{"error": "leads store unavailable"})
		return
	}
	lead, err := s.Leads.Get(id)
	if err != nil {
		writeJSON(w, 404, map[string]string{"error": "not found"})
		return
	}
	groupID, isAdmin := s.viewerGroup(claims)
	if !isAdmin && !store.LeadVisibleToGroup(*lead, groupID) {
		writeJSON(w, 403, map[string]string{"error": "无权查看其他分组的留资"})
		return
	}
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, 200, lead)
	case http.MethodPut, http.MethodPatch:
		var body struct {
			Name          string  `json:"name"`
			Phone         string  `json:"phone"`
			Address       string  `json:"address"`
			GroupID       string  `json:"groupId"`
			ConvertResult string  `json:"convertResult"`
			ConvertNote   string  `json:"convertNote"`
			SignedAt      int64   `json:"signedAt"`
			EndedAt       int64   `json:"endedAt"`
			PeriodAmount  float64 `json:"periodAmount"`
			Deposit       float64 `json:"deposit"`
			Confirm       bool    `json:"confirm"`
		}
		if err := readJSON(r, &body); err != nil {
			writeJSON(w, 400, map[string]string{"error": "invalid json"})
			return
		}
		opName := claims.Username
		if user, err := s.Users.GetByID(claims.UserID); err == nil && user != nil {
			if user.DisplayName != "" {
				opName = user.DisplayName
			} else if user.Username != "" {
				opName = user.Username
			}
		}
		updated, err := s.Leads.UpdateStaff(id, store.LeadStaffPatch{
			Name:          body.Name,
			Phone:         body.Phone,
			Address:       body.Address,
			GroupID:       body.GroupID,
			ConvertResult: body.ConvertResult,
			ConvertNote:   body.ConvertNote,
			SignedAt:      body.SignedAt,
			EndedAt:       body.EndedAt,
			PeriodAmount:  body.PeriodAmount,
			Deposit:       body.Deposit,
			Confirm:       body.Confirm,
			OperatorID:    claims.UserID,
			OperatorName:  opName,
		}, isAdmin)
		if err != nil {
			code := 400
			if errors.Is(err, store.ErrLeadConfirmRequired) {
				code = 409
			}
			writeJSON(w, code, map[string]string{"error": err.Error()})
			return
		}
		// 留资联系信息只读，后台仅更新转化字段，不再回写 session 姓名/手机/地址。
		writeJSON(w, 200, updated)
	default:
		writeJSON(w, 405, map[string]string{"error": "method not allowed"})
	}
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
	if len(parts) == 2 && parts[1] == "lead" && r.Method == http.MethodPost {
		// Visitor lead capture (phone / name / address / geo). Session owner or staff.
		var body struct {
			LeadName string  `json:"leadName"`
			Phone    string  `json:"phone"`
			Address  string  `json:"address"`
			UserLat  float64 `json:"userLat"`
			UserLng  float64 `json:"userLng"`
			UserID   string  `json:"userId"`
			Source   string  `json:"source"` // ads | chat | staff
		}
		if err := readJSON(r, &body); err != nil {
			writeJSON(w, 400, map[string]string{"error": "invalid json"})
			return
		}
		sess, ok := s.Store.GetSession(id)
		if !ok {
			writeJSON(w, 404, map[string]string{"error": "not found"})
			return
		}
		source := store.LeadSourceChat
		if claims, err := s.claimsFromRequest(r); err == nil {
			if claims.Role == "admin" || claims.Role == "cs" {
				source = store.LeadSourceStaff
				if v := strings.TrimSpace(body.Source); v != "" {
					source = store.NormalizeLeadSource(v)
				}
			} else if claims.UserID != "" && claims.UserID != sess.UserID {
				writeJSON(w, 403, map[string]string{"error": "forbidden"})
				return
			} else {
				source = store.NormalizeLeadSource(body.Source)
			}
		} else if body.UserID == "" || body.UserID != sess.UserID {
			writeJSON(w, 401, map[string]string{"error": "unauthorized"})
			return
		} else {
			source = store.NormalizeLeadSource(body.Source)
		}
		ip := requestIP(r)
		out, err := s.Hub.UpdateLead(id, store.Session{
			LeadName: body.LeadName,
			Phone:    body.Phone,
			Address:  body.Address,
			UserLat:  body.UserLat,
			UserLng:  body.UserLng,
			ClientIP: ip,
		}, source)
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, out)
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
			ID   string  `json:"id"`
			Name string  `json:"name"`
			Lat  float64 `json:"lat"`
			Lng  float64 `json:"lng"`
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
		if body.Lat != 0 || body.Lng != 0 {
			if updated, err := s.Store.UpdateGroup(g.ID, body.Name, body.Lat, body.Lng); err == nil {
				g = updated
			}
		}
		writeJSON(w, 200, g)
	default:
		writeJSON(w, 405, map[string]string{"error": "method not allowed"})
	}
}

func (s *Server) handleCSGroupItem(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAuth(w, r, "admin"); !ok {
		return
	}
	id := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/cs/groups/"), "/")
	if id == "" {
		writeJSON(w, 404, map[string]string{"error": "not found"})
		return
	}
	if r.Method != http.MethodPut && r.Method != http.MethodPatch {
		writeJSON(w, 405, map[string]string{"error": "method not allowed"})
		return
	}
	var body struct {
		Name *string  `json:"name"`
		Lat  *float64 `json:"lat"`
		Lng  *float64 `json:"lng"`
	}
	if err := readJSON(r, &body); err != nil {
		writeJSON(w, 400, map[string]string{"error": "invalid json"})
		return
	}
	var cur *store.CSGroup
	for _, g := range s.Store.ListGroups() {
		if g.ID == id {
			cp := g
			cur = &cp
			break
		}
	}
	if cur == nil {
		writeJSON(w, 404, map[string]string{"error": "not found"})
		return
	}
	name := cur.Name
	lat, lng := cur.Lat, cur.Lng
	if body.Name != nil {
		name = *body.Name
	}
	if body.Lat != nil {
		lat = *body.Lat
	}
	if body.Lng != nil {
		lng = *body.Lng
	}
	g, err := s.Store.UpdateGroup(id, name, lat, lng)
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, g)
}

func (s *Server) handleCascadeSettings(w http.ResponseWriter, r *http.Request) {
	if s.Settings == nil {
		writeJSON(w, 500, map[string]string{"error": "settings unavailable"})
		return
	}
	switch r.Method {
	case http.MethodGet:
		if _, ok := s.requireAuth(w, r, "admin", "cs"); !ok {
			return
		}
		writeJSON(w, 200, map[string]any{
			"cascadeTimeoutSec": s.Settings.CascadeTimeoutSec(),
		})
	case http.MethodPut, http.MethodPatch:
		if _, ok := s.requireAuth(w, r, "admin"); !ok {
			return
		}
		var body struct {
			CascadeTimeoutSec int `json:"cascadeTimeoutSec"`
		}
		if err := readJSON(r, &body); err != nil {
			writeJSON(w, 400, map[string]string{"error": "invalid json"})
			return
		}
		if err := s.Settings.SetCascadeTimeoutSec(body.CascadeTimeoutSec); err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"cascadeTimeoutSec": s.Settings.CascadeTimeoutSec()})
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

func (s *Server) handleKBImport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "method not allowed"})
		return
	}
	claims, ok := s.requireAuth(w, r, "admin", "cs")
	if !ok {
		return
	}
	if err := r.ParseMultipartForm(14 << 20); err != nil {
		writeJSON(w, 400, map[string]string{"error": "请上传有效文件（PDF / Word / Markdown）"})
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": "缺少上传文件 field=file"})
		return
	}
	defer file.Close()

	titleHint := strings.TrimSpace(r.FormValue("title"))
	category := strings.TrimSpace(r.FormValue("category"))
	if category == "" {
		category = "general"
	}
	tagsRaw := strings.TrimSpace(r.FormValue("tags"))
	visibility := strings.TrimSpace(r.FormValue("visibility"))
	groupID := strings.TrimSpace(r.FormValue("groupId"))

	parsedTitle, content, err := kbimport.ExtractText(header.Filename, file)
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	title := titleHint
	if title == "" {
		title = parsedTitle
	}

	tags := []string{}
	for _, part := range strings.FieldsFunc(tagsRaw, func(r rune) bool {
		return r == ',' || r == '，' || r == ';' || r == '；'
	}) {
		part = strings.TrimSpace(part)
		if part != "" {
			tags = append(tags, part)
		}
	}
	ext := strings.ToLower(filepath.Ext(header.Filename))
	if ext != "" {
		tags = append(tags, "import"+ext)
	}

	doc := store.KnowledgeDoc{
		Title:      title,
		Category:   category,
		Content:    content,
		Tags:       tags,
		Enabled:    true,
		Visibility: visibility,
		GroupID:    groupID,
	}
	prepared, err := s.prepareKBDoc(claims, doc)
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	out := s.RAG.Upsert(prepared)
	writeJSON(w, 200, out)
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
