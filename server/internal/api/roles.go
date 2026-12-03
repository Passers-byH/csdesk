package api

import (
	"net/http"
	"strings"

	"github.com/csdesk/im-server/internal/store"
)

func (s *Server) handleRoles(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		if _, ok := s.requireAuth(w, r, "admin", "cs"); !ok {
			return
		}
		list, err := s.Roles.List()
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, list)
	case http.MethodPost:
		if _, ok := s.requireAuth(w, r, "admin"); !ok {
			return
		}
		var body store.AppRole
		if err := readJSON(r, &body); err != nil {
			writeJSON(w, 400, map[string]string{"error": "invalid json"})
			return
		}
		out, err := s.Roles.Create(body)
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, out)
	default:
		writeJSON(w, 405, map[string]string{"error": "method not allowed"})
	}
}

func (s *Server) handleRoleItem(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAuth(w, r, "admin"); !ok {
		return
	}
	id := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/roles/"), "/")
	if id == "" {
		writeJSON(w, 404, map[string]string{"error": "not found"})
		return
	}
	switch r.Method {
	case http.MethodPut, http.MethodPatch:
		var body struct {
			Code     *string `json:"code"`
			Name     *string `json:"name"`
			BaseRole *string `json:"baseRole"`
			GroupID  *string `json:"groupId"`
			Enabled  *bool   `json:"enabled"`
		}
		if err := readJSON(r, &body); err != nil {
			writeJSON(w, 400, map[string]string{"error": "invalid json"})
			return
		}
		out, err := s.Roles.Update(id, func(role *store.AppRole) {
			if body.Code != nil {
				role.Code = strings.TrimSpace(*body.Code)
			}
			if body.Name != nil {
				role.Name = strings.TrimSpace(*body.Name)
			}
			if body.BaseRole != nil {
				role.BaseRole = strings.TrimSpace(*body.BaseRole)
			}
			if body.GroupID != nil {
				role.GroupID = store.NormalizeGroupID(*body.GroupID)
			}
			if body.Enabled != nil {
				role.Enabled = *body.Enabled
			}
		})
		if err == store.ErrUserNotFound {
			writeJSON(w, 404, map[string]string{"error": "not found"})
			return
		}
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, out)
	case http.MethodDelete:
		if err := s.Roles.Delete(id); err == store.ErrUserNotFound {
			writeJSON(w, 404, map[string]string{"error": "not found"})
			return
		} else if err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	default:
		writeJSON(w, 405, map[string]string{"error": "method not allowed"})
	}
}
