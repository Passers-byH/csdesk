package api

import (
	"net/http"
	"strings"

	"github.com/csdesk/im-server/internal/auth"
	"github.com/csdesk/im-server/internal/store"
	"github.com/google/uuid"
)

type publicUser struct {
	ID          string `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
	Role        string `json:"role"`
	RoleID      string `json:"roleId"`
	Skill       string `json:"skill"`
	GroupID     string `json:"groupId"`
	Phone       string `json:"phone"`
	Enabled     bool   `json:"enabled"`
	CreatedAt   int64  `json:"createdAt"`
	UpdatedAt   int64  `json:"updatedAt"`
}

func toPublic(u *store.AppUser) publicUser {
	groupID := store.NormalizeGroupID(u.GroupID)
	if groupID == "general" && u.Skill != "" {
		groupID = store.NormalizeGroupID(u.Skill)
	}
	return publicUser{
		ID: u.ID, Username: u.Username, DisplayName: u.DisplayName,
		Role: u.Role, RoleID: u.RoleID, Skill: u.Skill, GroupID: groupID, Phone: u.Phone, Enabled: u.Enabled,
		CreatedAt: u.CreatedAt, UpdatedAt: u.UpdatedAt,
	}
}

func (s *Server) claimsFromRequest(r *http.Request) (*auth.Claims, error) {
	raw := auth.BearerToken(r.Header.Get("Authorization"))
	if raw == "" {
		raw = r.URL.Query().Get("token")
	}
	if raw == "" {
		return nil, errUnauthorized
	}
	return auth.ParseToken(raw)
}

func (s *Server) requireAuth(w http.ResponseWriter, r *http.Request, roles ...string) (*auth.Claims, bool) {
	c, err := s.claimsFromRequest(r)
	if err != nil {
		writeJSON(w, 401, map[string]string{"error": "unauthorized"})
		return nil, false
	}
	user, err := s.Users.GetByID(c.UserID)
	if err != nil || !user.Enabled {
		writeJSON(w, 401, map[string]string{"error": "unauthorized"})
		return nil, false
	}
	if len(roles) > 0 {
		ok := false
		for _, role := range roles {
			if user.Role == role {
				ok = true
				break
			}
		}
		if !ok {
			writeJSON(w, 403, map[string]string{"error": "forbidden"})
			return nil, false
		}
	}
	c.Role = user.Role
	c.Name = user.DisplayName
	c.Skill = user.Skill
	c.Username = user.Username
	return c, true
}

func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "method not allowed"})
		return
	}
	var body struct {
		Username    string `json:"username"`
		Password    string `json:"password"`
		DisplayName string `json:"displayName"`
		Phone       string `json:"phone"`
	}
	if err := readJSON(r, &body); err != nil {
		writeJSON(w, 400, map[string]string{"error": "invalid json"})
		return
	}
	body.Username = strings.TrimSpace(body.Username)
	body.DisplayName = strings.TrimSpace(body.DisplayName)
	if body.Username == "" || len(body.Password) < 6 {
		writeJSON(w, 400, map[string]string{"error": "username required and password min 6 chars"})
		return
	}
	if body.DisplayName == "" {
		body.DisplayName = body.Username
	}
	hash, err := auth.HashPassword(body.Password)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "hash failed"})
		return
	}
	user, err := s.Users.Create(store.AppUser{
		ID: uuid.NewString(), Username: body.Username, PasswordHash: hash,
		DisplayName: body.DisplayName, Role: "user", Skill: "general",
		Phone: strings.TrimSpace(body.Phone), Enabled: true,
	})
	if err == store.ErrUserExists {
		writeJSON(w, 409, map[string]string{"error": "username already exists"})
		return
	}
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	token, err := auth.IssueToken(auth.Claims{
		UserID: user.ID, Username: user.Username, Name: user.DisplayName,
		Role: user.Role, Skill: user.Skill,
	})
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "token failed"})
		return
	}
	writeJSON(w, 200, map[string]any{"token": token, "user": toPublic(user)})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "method not allowed"})
		return
	}
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := readJSON(r, &body); err != nil {
		writeJSON(w, 400, map[string]string{"error": "invalid json"})
		return
	}
	user, err := s.Users.GetByUsername(strings.TrimSpace(body.Username))
	if err != nil || !auth.CheckPassword(user.PasswordHash, body.Password) {
		writeJSON(w, 401, map[string]string{"error": "invalid username or password"})
		return
	}
	if !user.Enabled {
		writeJSON(w, 403, map[string]string{"error": "account disabled"})
		return
	}
	_ = s.syncCSAgent(user)
	token, err := auth.IssueToken(auth.Claims{
		UserID: user.ID, Username: user.Username, Name: user.DisplayName,
		Role: user.Role, Skill: user.Skill,
	})
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "token failed"})
		return
	}
	writeJSON(w, 200, map[string]any{"token": token, "user": toPublic(user)})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, 405, map[string]string{"error": "method not allowed"})
		return
	}
	c, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	user, err := s.Users.GetByID(c.UserID)
	if err != nil {
		writeJSON(w, 401, map[string]string{"error": "unauthorized"})
		return
	}
	_ = s.syncCSAgent(user)
	writeJSON(w, 200, toPublic(user))
}
