package store

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrUserExists   = errors.New("username already exists")
	ErrUserNotFound = errors.New("user not found")
)

type AppUser struct {
	ID           string `json:"id"`
	Username     string `json:"username"`
	PasswordHash string `json:"-"`
	DisplayName  string `json:"displayName"`
	Role         string `json:"role"`
	RoleID       string `json:"roleId"`
	Skill        string `json:"skill"`
	GroupID      string `json:"groupId"`
	Phone        string `json:"phone"`
	Enabled      bool   `json:"enabled"`
	CreatedAt    int64  `json:"createdAt"`
	UpdatedAt    int64  `json:"updatedAt"`
}

type UserStore struct {
	pool *pgxpool.Pool
}

func NewUserStore(pool *pgxpool.Pool) *UserStore {
	return &UserStore{pool: pool}
}

func (u *UserStore) ctx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 5*time.Second)
}

func scanUser(row interface{ Scan(dest ...any) error }) (*AppUser, error) {
	var user AppUser
	err := row.Scan(
		&user.ID, &user.Username, &user.PasswordHash, &user.DisplayName,
		&user.Role, &user.RoleID, &user.Skill, &user.GroupID, &user.Phone, &user.Enabled, &user.CreatedAt, &user.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	user.GroupID = NormalizeGroupID(user.GroupID)
	if user.GroupID == "general" && user.Skill != "" {
		user.GroupID = NormalizeGroupID(user.Skill)
	}
	return &user, nil
}

const userSelectCols = `
	id, username, password_hash, display_name, role,
	COALESCE(NULLIF(role_id,''), ''),
	skill,
	COALESCE(NULLIF(group_id,''), NULLIF(skill,''), 'general'),
	phone, enabled, created_at, updated_at`

func (u *UserStore) Create(user AppUser) (*AppUser, error) {
	ctx, cancel := u.ctx()
	defer cancel()
	if user.ID == "" {
		user.ID = uuid.NewString()
	}
	now := time.Now().UnixMilli()
	user.CreatedAt = now
	user.UpdatedAt = now
	if user.Role == "" {
		user.Role = "user"
	}
	if user.Skill == "" {
		user.Skill = "general"
	}
	user.GroupID = NormalizeGroupID(user.GroupID)
	if user.GroupID == "general" {
		user.GroupID = NormalizeGroupID(user.Skill)
	}
	_, err := u.pool.Exec(ctx, `
		INSERT INTO users (id, username, password_hash, display_name, role, role_id, skill, group_id, phone, enabled, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
	`, user.ID, user.Username, user.PasswordHash, user.DisplayName, user.Role, user.RoleID, user.Skill, user.GroupID, user.Phone, user.Enabled, user.CreatedAt, user.UpdatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, ErrUserExists
		}
		return nil, err
	}
	return &user, nil
}

func (u *UserStore) GetByUsername(username string) (*AppUser, error) {
	ctx, cancel := u.ctx()
	defer cancel()
	row := u.pool.QueryRow(ctx, `
		SELECT `+userSelectCols+`
		FROM users WHERE username=$1
	`, username)
	user, err := scanUser(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrUserNotFound
	}
	return user, err
}

func (u *UserStore) GetByID(id string) (*AppUser, error) {
	ctx, cancel := u.ctx()
	defer cancel()
	row := u.pool.QueryRow(ctx, `
		SELECT `+userSelectCols+`
		FROM users WHERE id=$1
	`, id)
	user, err := scanUser(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrUserNotFound
	}
	return user, err
}

func (u *UserStore) List() ([]AppUser, error) {
	ctx, cancel := u.ctx()
	defer cancel()
	rows, err := u.pool.Query(ctx, `
		SELECT `+userSelectCols+`
		FROM users ORDER BY created_at DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]AppUser, 0)
	for rows.Next() {
		user, err := scanUser(rows)
		if err != nil {
			continue
		}
		out = append(out, *user)
	}
	return out, nil
}

func (u *UserStore) Update(id string, fn func(*AppUser)) (*AppUser, error) {
	ctx, cancel := u.ctx()
	defer cancel()
	tx, err := u.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	row := tx.QueryRow(ctx, `
		SELECT `+userSelectCols+`
		FROM users WHERE id=$1 FOR UPDATE
	`, id)
	user, err := scanUser(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrUserNotFound
	}
	if err != nil {
		return nil, err
	}
	fn(user)
	user.UpdatedAt = time.Now().UnixMilli()
	if user.Skill == "" {
		user.Skill = "general"
	}
	user.GroupID = NormalizeGroupID(user.GroupID)
	if user.GroupID == "general" {
		user.GroupID = NormalizeGroupID(user.Skill)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE users SET
			password_hash=$2, display_name=$3, role=$4, role_id=$5, skill=$6, group_id=$7, phone=$8, enabled=$9, updated_at=$10
		WHERE id=$1
	`, user.ID, user.PasswordHash, user.DisplayName, user.Role, user.RoleID, user.Skill, user.GroupID, user.Phone, user.Enabled, user.UpdatedAt); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return user, nil
}

func (u *UserStore) Delete(id string) error {
	ctx, cancel := u.ctx()
	defer cancel()
	tag, err := u.pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrUserNotFound
	}
	return nil
}

func (u *UserStore) Count() (int, error) {
	ctx, cancel := u.ctx()
	defer cancel()
	var n int
	err := u.pool.QueryRow(ctx, `SELECT COUNT(*) FROM users`).Scan(&n)
	return n, err
}
