package api

import (
	"net/http"
	"strings"

	"github.com/csdesk/im-server/internal/auth"
	"github.com/csdesk/im-server/internal/store"
	"github.com/google/uuid"
)

func (s *Server) handleUsers(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAuth(w, r, "admin"); !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		list, err := s.Users.List()
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		out := make([]publicUser, 0, len(list))
		for i := range list {
			out = append(out, toPublic(&list[i]))
		}
		writeJSON(w, 200, out)
	case http.MethodPost:
		var body struct {
			Username    string `json:"username"`
			Password    string `json:"password"`
			DisplayName string `json:"displayName"`
			Role        string `json:"role"`
			Skill       string `json:"skill"`
			Phone       string `json:"phone"`
			Enabled     *bool  `json:"enabled"`
		}
		if err := readJSON(r, &body); err != nil {
			writeJSON(w, 400, map[string]string{"error": "invalid json"})
			return
		}
		body.Username = strings.TrimSpace(body.Username)
		if body.Username == "" || len(body.Password) < 6 {
			writeJSON(w, 400, map[string]string{"error": "username required and password min 6 chars"})
			return
		}
		role := body.Role
		if role == "" {
			role = "user"
		}
		if role != "user" && role != "cs" && role != "admin" {
			writeJSON(w, 400, map[string]string{"error": "invalid role"})
			return
		}
		hash, err := auth.HashPassword(body.Password)
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": "hash failed"})
			return
		}
		enabled := true
		if body.Enabled != nil {
			enabled = *body.Enabled
		}
		name := strings.TrimSpace(body.DisplayName)
		if name == "" {
			name = body.Username
		}
		id := uuid.NewString()
		if role == "cs" && body.Skill != "" {
			// keep readable ids for seeded-like agents optional
		}
		user, err := s.Users.Create(store.AppUser{
			ID: id, Username: body.Username, PasswordHash: hash,
			DisplayName: name, Role: role, Skill: defaultSkill(body.Skill),
			Phone: strings.TrimSpace(body.Phone), Enabled: enabled,
		})
		if err == store.ErrUserExists {
			writeJSON(w, 409, map[string]string{"error": "username already exists"})
			return
		}
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		_ = s.syncCSAgent(user)
		writeJSON(w, 200, toPublic(user))
	default:
		writeJSON(w, 405, map[string]string{"error": "method not allowed"})
	}
}

func (s *Server) handleUserItem(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAuth(w, r, "admin"); !ok {
		return
	}
	id := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/users/"), "/")
	if id == "" {
		writeJSON(w, 404, map[string]string{"error": "not found"})
		return
	}
	switch r.Method {
	case http.MethodGet:
		user, err := s.Users.GetByID(id)
		if err != nil {
			writeJSON(w, 404, map[string]string{"error": "not found"})
			return
		}
		writeJSON(w, 200, toPublic(user))
	case http.MethodPut, http.MethodPatch:
		var body struct {
			DisplayName *string `json:"displayName"`
			Role        *string `json:"role"`
			Skill       *string `json:"skill"`
			Phone       *string `json:"phone"`
			Enabled     *bool   `json:"enabled"`
			Password    *string `json:"password"`
		}
		if err := readJSON(r, &body); err != nil {
			writeJSON(w, 400, map[string]string{"error": "invalid json"})
			return
		}
		user, err := s.Users.Update(id, func(u *store.AppUser) {
			if body.DisplayName != nil {
				u.DisplayName = strings.TrimSpace(*body.DisplayName)
			}
			if body.Role != nil {
				role := *body.Role
				if role == "user" || role == "cs" || role == "admin" {
					u.Role = role
				}
			}
			if body.Skill != nil {
				u.Skill = defaultSkill(*body.Skill)
			}
			if body.Phone != nil {
				u.Phone = strings.TrimSpace(*body.Phone)
			}
			if body.Enabled != nil {
				u.Enabled = *body.Enabled
			}
			if body.Password != nil && len(*body.Password) >= 6 {
				if hash, err := auth.HashPassword(*body.Password); err == nil {
					u.PasswordHash = hash
				}
			}
		})
		if err == store.ErrUserNotFound {
			writeJSON(w, 404, map[string]string{"error": "not found"})
			return
		}
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		_ = s.syncCSAgent(user)
		writeJSON(w, 200, toPublic(user))
	case http.MethodDelete:
		if err := s.Users.Delete(id); err == store.ErrUserNotFound {
			writeJSON(w, 404, map[string]string{"error": "not found"})
			return
		} else if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	default:
		writeJSON(w, 405, map[string]string{"error": "method not allowed"})
	}
}

func defaultSkill(skill string) string {
	skill = strings.TrimSpace(skill)
	if skill == "" {
		return "general"
	}
	return skill
}

func (s *Server) syncCSAgent(user *store.AppUser) error {
	if user.Role != "cs" && user.Role != "admin" {
		return nil
	}
	skill := user.Skill
	if skill == "" {
		skill = "general"
	}
	maxLoad := 5
	if user.Role == "admin" {
		maxLoad = 20
	}
	// Ensure CS roster entry exists for desk routing / presence.
	return s.Store.UpsertCSAgent(store.CSAgent{
		ID: user.ID, Name: user.DisplayName, Skill: skill, MaxLoad: maxLoad,
	})
}
