package store

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type AppRole struct {
	ID        string `json:"id"`
	Code      string `json:"code"`
	Name      string `json:"name"`
	BaseRole  string `json:"baseRole"` // user | cs | admin
	GroupID   string `json:"groupId"`
	Enabled   bool   `json:"enabled"`
	CreatedAt int64  `json:"createdAt"`
}

type RoleStore struct {
	pool *pgxpool.Pool
}

func NewRoleStore(pool *pgxpool.Pool) *RoleStore {
	return &RoleStore{pool: pool}
}

func (r *RoleStore) ctx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 5*time.Second)
}

func (r *RoleStore) List() ([]AppRole, error) {
	ctx, cancel := r.ctx()
	defer cancel()
	rows, err := r.pool.Query(ctx, `
		SELECT id, code, name, base_role, group_id, enabled, created_at
		FROM app_roles ORDER BY base_role, name
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]AppRole, 0)
	for rows.Next() {
		var role AppRole
		if err := rows.Scan(&role.ID, &role.Code, &role.Name, &role.BaseRole, &role.GroupID, &role.Enabled, &role.CreatedAt); err != nil {
			continue
		}
		role.GroupID = NormalizeGroupID(role.GroupID)
		out = append(out, role)
	}
	return out, nil
}

func (r *RoleStore) Get(id string) (*AppRole, error) {
	ctx, cancel := r.ctx()
	defer cancel()
	var role AppRole
	err := r.pool.QueryRow(ctx, `
		SELECT id, code, name, base_role, group_id, enabled, created_at
		FROM app_roles WHERE id=$1
	`, id).Scan(&role.ID, &role.Code, &role.Name, &role.BaseRole, &role.GroupID, &role.Enabled, &role.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrUserNotFound
	}
	if err != nil {
		return nil, err
	}
	role.GroupID = NormalizeGroupID(role.GroupID)
	return &role, nil
}

func (r *RoleStore) Create(in AppRole) (*AppRole, error) {
	ctx, cancel := r.ctx()
	defer cancel()
	if in.ID == "" {
		in.ID = "role-" + uuid.NewString()[:8]
	}
	in.Code = strings.TrimSpace(in.Code)
	in.Name = strings.TrimSpace(in.Name)
	if in.Code == "" || in.Name == "" {
		return nil, errors.New("code and name required")
	}
	if in.BaseRole != "user" && in.BaseRole != "cs" && in.BaseRole != "admin" {
		in.BaseRole = "cs"
	}
	in.GroupID = NormalizeGroupID(in.GroupID)
	in.CreatedAt = time.Now().UnixMilli()
	in.Enabled = true
	_, err := r.pool.Exec(ctx, `
		INSERT INTO app_roles (id, code, name, base_role, group_id, enabled, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7)
	`, in.ID, in.Code, in.Name, in.BaseRole, in.GroupID, in.Enabled, in.CreatedAt)
	if err != nil {
		return nil, err
	}
	// Ensure matching CS group exists for cs roles.
	if in.BaseRole == "cs" || in.BaseRole == "admin" {
		_, _ = r.pool.Exec(ctx, `
			INSERT INTO cs_groups (id, name, sort_order, created_at)
			VALUES ($1,$2,100,$3)
			ON CONFLICT (id) DO NOTHING
		`, in.GroupID, in.Name, in.CreatedAt)
	}
	return &in, nil
}

func (r *RoleStore) Update(id string, fn func(*AppRole)) (*AppRole, error) {
	role, err := r.Get(id)
	if err != nil {
		return nil, err
	}
	fn(role)
	role.Code = strings.TrimSpace(role.Code)
	role.Name = strings.TrimSpace(role.Name)
	role.GroupID = NormalizeGroupID(role.GroupID)
	if role.BaseRole != "user" && role.BaseRole != "cs" && role.BaseRole != "admin" {
		role.BaseRole = "cs"
	}
	ctx, cancel := r.ctx()
	defer cancel()
	_, err = r.pool.Exec(ctx, `
		UPDATE app_roles SET code=$2, name=$3, base_role=$4, group_id=$5, enabled=$6
		WHERE id=$1
	`, role.ID, role.Code, role.Name, role.BaseRole, role.GroupID, role.Enabled)
	if err != nil {
		return nil, err
	}
	return role, nil
}

func (r *RoleStore) Delete(id string) error {
	if id == "role-admin" || id == "role-cs" || id == "role-user" {
		return errors.New("系统内置角色不可删除")
	}
	ctx, cancel := r.ctx()
	defer cancel()
	tag, err := r.pool.Exec(ctx, `DELETE FROM app_roles WHERE id=$1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrUserNotFound
	}
	return nil
}
