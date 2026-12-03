package store

import (
	"context"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// PGStore persists sessions, messages, queue and CS agents in PostgreSQL.
// ConnID is kept in-process only (connection is ephemeral).
type PGStore struct {
	pool   *pgxpool.Pool
	mu     sync.RWMutex
	connID map[string]string // csID -> connID
}

func NewPGStore(pool *pgxpool.Pool) *PGStore {
	return &PGStore{
		pool:   pool,
		connID: make(map[string]string),
	}
}

func (s *PGStore) ctx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 5*time.Second)
}

func (s *PGStore) ResetRuntimeState() error {
	ctx, cancel := s.ctx()
	defer cancel()
	_, err := s.pool.Exec(ctx, `UPDATE cs_agents SET online=FALSE, load_count=0, last_seen=$1`, time.Now().UnixMilli())
	s.mu.Lock()
	s.connID = make(map[string]string)
	s.mu.Unlock()
	return err
}

func (s *PGStore) UpsertCSAgent(a CSAgent) error {
	ctx, cancel := s.ctx()
	defer cancel()
	if a.MaxLoad <= 0 {
		a.MaxLoad = 5
	}
	if a.LastSeen == 0 {
		a.LastSeen = time.Now().UnixMilli()
	}
	if a.Skill == "" {
		a.Skill = "general"
	}
	a.GroupID = NormalizeGroupID(a.GroupID)
	if a.GroupID == "general" && a.Skill != "" {
		a.GroupID = NormalizeGroupID(a.Skill)
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO cs_agents (id, name, skill, group_id, online, load_count, max_load, last_seen)
		VALUES ($1,$2,$3,$4,FALSE,0,$5,$6)
		ON CONFLICT (id) DO UPDATE SET
			name=EXCLUDED.name,
			skill=EXCLUDED.skill,
			group_id=EXCLUDED.group_id,
			max_load=EXCLUDED.max_load
	`, a.ID, a.Name, a.Skill, a.GroupID, a.MaxLoad, a.LastSeen)
	return err
}

func (s *PGStore) EnsureCSAgent(a CSAgent) error {
	return s.UpsertCSAgent(a)
}

func (s *PGStore) ListGroups() []CSGroup {
	ctx, cancel := s.ctx()
	defer cancel()
	rows, err := s.pool.Query(ctx, `
		SELECT id, name, sort_order, COALESCE(lat,0), COALESCE(lng,0)
		FROM cs_groups ORDER BY sort_order, id
	`)
	if err != nil {
		return []CSGroup{
			{ID: "billing", Name: "账单组", SortOrder: 10, Lat: 39.9042, Lng: 116.4074},
			{ID: "product", Name: "产品组", SortOrder: 20, Lat: 31.2304, Lng: 121.4737},
			{ID: "technical", Name: "技术组", SortOrder: 30, Lat: 22.5431, Lng: 114.0579},
			{ID: "general", Name: "综合组", SortOrder: 40, Lat: 23.1291, Lng: 113.2644},
		}
	}
	defer rows.Close()
	out := make([]CSGroup, 0)
	for rows.Next() {
		var g CSGroup
		if err := rows.Scan(&g.ID, &g.Name, &g.SortOrder, &g.Lat, &g.Lng); err != nil {
			continue
		}
		out = append(out, g)
	}
	return out
}

func (s *PGStore) CreateGroup(id, name string) (*CSGroup, error) {
	return s.CreateGroupGeo(id, name, 0, 0)
}

func (s *PGStore) CreateGroupGeo(id, name string, lat, lng float64) (*CSGroup, error) {
	id = NormalizeGroupID(id)
	name = strings.TrimSpace(name)
	if name == "" {
		name = id
	}
	if id == "" {
		return nil, fmt.Errorf("分组 id 无效")
	}
	ctx, cancel := s.ctx()
	defer cancel()
	now := time.Now().UnixMilli()
	_, err := s.pool.Exec(ctx, `
		INSERT INTO cs_groups (id, name, sort_order, created_at, lat, lng)
		VALUES ($1,$2,100,$3,$4,$5)
		ON CONFLICT (id) DO UPDATE SET name=EXCLUDED.name, lat=EXCLUDED.lat, lng=EXCLUDED.lng
	`, id, name, now, lat, lng)
	if err != nil {
		return nil, err
	}
	return &CSGroup{ID: id, Name: name, SortOrder: 100, Lat: lat, Lng: lng}, nil
}

func (s *PGStore) UpdateGroup(id string, name string, lat, lng float64) (*CSGroup, error) {
	id = NormalizeGroupID(id)
	name = strings.TrimSpace(name)
	ctx, cancel := s.ctx()
	defer cancel()
	tag, err := s.pool.Exec(ctx, `
		UPDATE cs_groups SET
			name = CASE WHEN $2 = '' THEN name ELSE $2 END,
			lat = $3,
			lng = $4
		WHERE id = $1
	`, id, name, lat, lng)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, fmt.Errorf("分组不存在")
	}
	for _, g := range s.ListGroups() {
		if g.ID == id {
			return &g, nil
		}
	}
	return &CSGroup{ID: id, Name: name, Lat: lat, Lng: lng}, nil
}

func (s *PGStore) SeedCS() error {
	now := time.Now().UnixMilli()
	defaults := []CSAgent{
		{ID: "cs-billing-01", Name: "小陈·账单", Skill: "billing", GroupID: "billing", MaxLoad: 5, LastSeen: now},
		{ID: "cs-product-01", Name: "小周·产品", Skill: "product", GroupID: "product", MaxLoad: 5, LastSeen: now},
		{ID: "cs-tech-01", Name: "小李·技术", Skill: "technical", GroupID: "technical", MaxLoad: 5, LastSeen: now},
		{ID: "cs-general-01", Name: "小王·综合", Skill: "general", GroupID: "general", MaxLoad: 8, LastSeen: now},
		{ID: "admin-001", Name: "系统管理员", Skill: "general", GroupID: "general", MaxLoad: 20, LastSeen: now},
	}
	for _, a := range defaults {
		if err := s.UpsertCSAgent(a); err != nil {
			return err
		}
	}
	return s.ResetRuntimeState()
}

func (s *PGStore) UpsertSession(sess *Session) error {
	ctx, cancel := s.ctx()
	defer cancel()
	if sess.Tags == nil {
		sess.Tags = []string{}
	}
	if sess.RouteGroupIDs == nil {
		sess.RouteGroupIDs = []string{}
	}
	if sess.Skill == "" {
		sess.Skill = "general"
	}
	sess.GroupID = NormalizeGroupID(sess.GroupID)
	if sess.GroupID == "general" && sess.Skill != "" {
		sess.GroupID = NormalizeGroupID(sess.Skill)
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO sessions (
			id, user_id, user_name, stage, skill, group_id, cs_id, cs_name, summary, tags,
			created_at, updated_at, closed_at, message_count,
			lead_name, phone, address, client_ip, user_lat, user_lng,
			route_group_ids, route_index, route_offered_at
		) VALUES (
			$1,$2,$3,$4,$5,$6,$7,$8,$9,$10,
			$11,$12,$13,$14,
			$15,$16,$17,$18,$19,$20,
			$21,$22,$23
		)
		ON CONFLICT (id) DO UPDATE SET
			user_id=EXCLUDED.user_id,
			user_name=EXCLUDED.user_name,
			stage=EXCLUDED.stage,
			skill=EXCLUDED.skill,
			group_id=EXCLUDED.group_id,
			cs_id=EXCLUDED.cs_id,
			cs_name=EXCLUDED.cs_name,
			summary=EXCLUDED.summary,
			tags=EXCLUDED.tags,
			updated_at=EXCLUDED.updated_at,
			closed_at=EXCLUDED.closed_at,
			message_count=EXCLUDED.message_count,
			lead_name=EXCLUDED.lead_name,
			phone=EXCLUDED.phone,
			address=EXCLUDED.address,
			client_ip=EXCLUDED.client_ip,
			user_lat=EXCLUDED.user_lat,
			user_lng=EXCLUDED.user_lng,
			route_group_ids=EXCLUDED.route_group_ids,
			route_index=EXCLUDED.route_index,
			route_offered_at=EXCLUDED.route_offered_at
	`, sess.ID, sess.UserID, sess.UserName, sess.Stage, sess.Skill, sess.GroupID, sess.CSID, sess.CSName,
		sess.Summary, sess.Tags, sess.CreatedAt, sess.UpdatedAt, sess.ClosedAt, sess.MessageCount,
		sess.LeadName, sess.Phone, sess.Address, sess.ClientIP, sess.UserLat, sess.UserLng,
		sess.RouteGroupIDs, sess.RouteIndex, sess.RouteOfferedAt)
	return err
}

type sessionScanner interface {
	Scan(dest ...any) error
}

func scanSession(row sessionScanner) (*Session, error) {
	var sess Session
	var tags []string
	var routeIDs []string
	err := row.Scan(
		&sess.ID, &sess.UserID, &sess.UserName, &sess.Stage, &sess.Skill, &sess.GroupID,
		&sess.CSID, &sess.CSName, &sess.Summary, &tags,
		&sess.CreatedAt, &sess.UpdatedAt, &sess.ClosedAt, &sess.MessageCount,
		&sess.LeadName, &sess.Phone, &sess.Address, &sess.ClientIP, &sess.UserLat, &sess.UserLng,
		&routeIDs, &sess.RouteIndex, &sess.RouteOfferedAt,
	)
	if err != nil {
		return nil, err
	}
	if tags == nil {
		tags = []string{}
	}
	if routeIDs == nil {
		routeIDs = []string{}
	}
	sess.Tags = tags
	sess.RouteGroupIDs = routeIDs
	sess.GroupID = NormalizeGroupID(sess.GroupID)
	if sess.GroupID == "general" && sess.Skill != "" && sess.Skill != "general" {
		sess.GroupID = NormalizeGroupID(sess.Skill)
	}
	return &sess, nil
}

const sessionSelectCols = `
	id, user_id, user_name, stage, skill, COALESCE(group_id, skill, 'general'),
	cs_id, cs_name, summary, tags, created_at, updated_at, closed_at, message_count,
	COALESCE(lead_name,''), COALESCE(phone,''), COALESCE(address,''), COALESCE(client_ip,''),
	COALESCE(user_lat,0), COALESCE(user_lng,0),
	COALESCE(route_group_ids, '{}'), COALESCE(route_index,0), COALESCE(route_offered_at,0)`

func (s *PGStore) GetSession(id string) (*Session, bool) {
	ctx, cancel := s.ctx()
	defer cancel()
	sess, err := scanSession(s.pool.QueryRow(ctx, `
		SELECT `+sessionSelectCols+`
		FROM sessions WHERE id=$1
	`, id))
	if err != nil {
		return nil, false
	}
	return sess, true
}

func (s *PGStore) ListSessions() []Session {
	ctx, cancel := s.ctx()
	defer cancel()
	rows, err := s.pool.Query(ctx, `
		SELECT `+sessionSelectCols+`
		FROM sessions ORDER BY updated_at DESC
	`)
	if err != nil {
		log.Printf("ListSessions: %v", err)
		return nil
	}
	defer rows.Close()
	out := make([]Session, 0)
	for rows.Next() {
		sess, err := scanSession(rows)
		if err != nil {
			continue
		}
		out = append(out, *sess)
	}
	return out
}

func (s *PGStore) AppendMessage(msg ChatMessage) error {
	ctx, cancel := s.ctx()
	defer cancel()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `
		INSERT INTO messages (id, session_id, from_id, from_role, from_name, content, ts, source)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
		ON CONFLICT (id) DO NOTHING
	`, msg.ID, msg.SessionID, msg.From, msg.FromRole, msg.FromName, msg.Content, msg.Ts, msg.Source); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE sessions SET message_count = message_count + 1, updated_at=$2 WHERE id=$1
	`, msg.SessionID, msg.Ts); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *PGStore) ListMessages(sessionID string) []ChatMessage {
	ctx, cancel := s.ctx()
	defer cancel()
	rows, err := s.pool.Query(ctx, `
		SELECT id, session_id, from_id, from_role, from_name, content, ts, source
		FROM messages WHERE session_id=$1 ORDER BY ts ASC
	`, sessionID)
	if err != nil {
		log.Printf("ListMessages: %v", err)
		return nil
	}
	defer rows.Close()
	out := make([]ChatMessage, 0)
	for rows.Next() {
		var m ChatMessage
		if err := rows.Scan(&m.ID, &m.SessionID, &m.From, &m.FromRole, &m.FromName, &m.Content, &m.Ts, &m.Source); err != nil {
			continue
		}
		out = append(out, m)
	}
	return out
}

func (s *PGStore) Enqueue(sessionID string) error {
	if sessionID == "" {
		return nil
	}
	ctx, cancel := s.ctx()
	defer cancel()
	_, err := s.pool.Exec(ctx, `
		INSERT INTO queue_items (session_id, enqueued_at)
		VALUES ($1, $2)
		ON CONFLICT (session_id) DO NOTHING
	`, sessionID, time.Now().UnixMilli())
	return err
}

func (s *PGStore) DequeueForSkill(skill string) (string, bool) {
	ctx, cancel := s.ctx()
	defer cancel()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", false
	}
	defer tx.Rollback(ctx)

	var id string
	err = tx.QueryRow(ctx, `
		SELECT q.session_id
		FROM queue_items q
		JOIN sessions s ON s.id = q.session_id
		WHERE ($1 = 'general' OR s.skill = '' OR s.skill = $1 OR s.skill = 'general')
		ORDER BY q.pos ASC
		LIMIT 1
		FOR UPDATE OF q SKIP LOCKED
	`, skill).Scan(&id)
	if err != nil {
		// fallback: any
		err = tx.QueryRow(ctx, `
			SELECT session_id FROM queue_items ORDER BY pos ASC LIMIT 1 FOR UPDATE SKIP LOCKED
		`).Scan(&id)
		if err != nil {
			return "", false
		}
	}
	if _, err := tx.Exec(ctx, `DELETE FROM queue_items WHERE session_id=$1`, id); err != nil {
		return "", false
	}
	if err := tx.Commit(ctx); err != nil {
		return "", false
	}
	return id, true
}

func (s *PGStore) RemoveFromQueue(sessionID string) error {
	ctx, cancel := s.ctx()
	defer cancel()
	_, err := s.pool.Exec(ctx, `DELETE FROM queue_items WHERE session_id=$1`, sessionID)
	return err
}

func (s *PGStore) QueueLen() int {
	ctx, cancel := s.ctx()
	defer cancel()
	var n int
	_ = s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM queue_items`).Scan(&n)
	return n
}

func (s *PGStore) ListQueue() []string {
	ctx, cancel := s.ctx()
	defer cancel()
	rows, err := s.pool.Query(ctx, `SELECT session_id FROM queue_items ORDER BY pos ASC`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	out := make([]string, 0)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err == nil {
			out = append(out, id)
		}
	}
	return out
}

func (s *PGStore) SetCSOnline(id string, online bool, connID string) (*CSAgent, bool) {
	ctx, cancel := s.ctx()
	defer cancel()
	now := time.Now().UnixMilli()
	load := 0
	if online {
		var cur int
		err := s.pool.QueryRow(ctx, `SELECT load_count FROM cs_agents WHERE id=$1`, id).Scan(&cur)
		if err != nil {
			// Missing roster row — create a stub so desk assign/send can work.
			_ = s.UpsertCSAgent(CSAgent{ID: id, Name: id, Skill: "general", GroupID: "general", MaxLoad: 5})
		} else {
			load = cur
		}
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE cs_agents
		SET online=$2, load_count=$3, last_seen=$4
		WHERE id=$1
	`, id, online, load, now)
	if err != nil || tag.RowsAffected() == 0 {
		return nil, false
	}
	s.mu.Lock()
	if online {
		s.connID[id] = connID
	} else {
		delete(s.connID, id)
	}
	s.mu.Unlock()
	return s.GetCS(id)
}

func (s *PGStore) GetCS(id string) (*CSAgent, bool) {
	ctx, cancel := s.ctx()
	defer cancel()
	var a CSAgent
	err := s.pool.QueryRow(ctx, `
		SELECT id, name, skill, COALESCE(group_id, skill, 'general'), online, load_count, max_load, last_seen
		FROM cs_agents WHERE id=$1
	`, id).Scan(&a.ID, &a.Name, &a.Skill, &a.GroupID, &a.Online, &a.Load, &a.MaxLoad, &a.LastSeen)
	if err != nil {
		return nil, false
	}
	a.GroupID = NormalizeGroupID(a.GroupID)
	s.mu.RLock()
	a.ConnID = s.connID[id]
	s.mu.RUnlock()
	return &a, true
}

func (s *PGStore) ListCS() []CSAgent {
	ctx, cancel := s.ctx()
	defer cancel()
	rows, err := s.pool.Query(ctx, `
		SELECT id, name, skill, COALESCE(group_id, skill, 'general'), online, load_count, max_load, last_seen
		FROM cs_agents ORDER BY group_id, skill, name
	`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]CSAgent, 0)
	for rows.Next() {
		var a CSAgent
		if err := rows.Scan(&a.ID, &a.Name, &a.Skill, &a.GroupID, &a.Online, &a.Load, &a.MaxLoad, &a.LastSeen); err != nil {
			continue
		}
		a.GroupID = NormalizeGroupID(a.GroupID)
		a.ConnID = s.connID[a.ID]
		out = append(out, a)
	}
	return out
}

func (s *PGStore) ListCSByGroup(groupID string) []CSAgent {
	groupID = NormalizeGroupID(groupID)
	all := s.ListCS()
	out := make([]CSAgent, 0, len(all))
	for _, a := range all {
		if SameGroup(a.GroupID, groupID) {
			out = append(out, a)
		}
	}
	return out
}

func (s *PGStore) PickCS(skill string) (*CSAgent, bool) {
	groupID := NormalizeGroupID(skill)
	agents := s.ListCS()
	var best *CSAgent
	for i := range agents {
		a := agents[i]
		if !a.Online || a.Load >= a.MaxLoad {
			continue
		}
		if !SameGroup(a.GroupID, groupID) {
			continue
		}
		if best == nil || a.Load < best.Load {
			cp := a
			best = &cp
		}
	}
	if best != nil {
		return best, true
	}
	return nil, false
}

func (s *PGStore) IncCSLoad(id string, delta int) error {
	ctx, cancel := s.ctx()
	defer cancel()
	_, err := s.pool.Exec(ctx, `
		UPDATE cs_agents
		SET load_count = GREATEST(0, load_count + $2), last_seen=$3
		WHERE id=$1
	`, id, delta, time.Now().UnixMilli())
	return err
}

func (s *PGStore) UpdateSession(id string, fn func(*Session)) (*Session, bool) {
	ctx, cancel := s.ctx()
	defer cancel()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, false
	}
	defer tx.Rollback(ctx)

	row := tx.QueryRow(ctx, `
		SELECT `+sessionSelectCols+`
		FROM sessions WHERE id=$1 FOR UPDATE
	`, id)
	sess, err := scanSession(row)
	if err != nil {
		return nil, false
	}
	fn(sess)
	sess.UpdatedAt = time.Now().UnixMilli()
	if sess.Tags == nil {
		sess.Tags = []string{}
	}
	if sess.RouteGroupIDs == nil {
		sess.RouteGroupIDs = []string{}
	}
	if sess.Skill == "" {
		sess.Skill = "general"
	}
	sess.GroupID = NormalizeGroupID(sess.GroupID)
	if sess.GroupID == "general" || sess.GroupID == "" {
		sess.GroupID = NormalizeGroupID(sess.Skill)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE sessions SET
			user_id=$2, user_name=$3, stage=$4, skill=$5, group_id=$6, cs_id=$7, cs_name=$8,
			summary=$9, tags=$10, updated_at=$11, closed_at=$12, message_count=$13,
			lead_name=$14, phone=$15, address=$16, client_ip=$17, user_lat=$18, user_lng=$19,
			route_group_ids=$20, route_index=$21, route_offered_at=$22
		WHERE id=$1
	`, sess.ID, sess.UserID, sess.UserName, sess.Stage, sess.Skill, sess.GroupID, sess.CSID, sess.CSName,
		sess.Summary, sess.Tags, sess.UpdatedAt, sess.ClosedAt, sess.MessageCount,
		sess.LeadName, sess.Phone, sess.Address, sess.ClientIP, sess.UserLat, sess.UserLng,
		sess.RouteGroupIDs, sess.RouteIndex, sess.RouteOfferedAt); err != nil {
		return nil, false
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, false
	}
	cp := *sess
	return &cp, true
}
