package store

import (
	"context"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const DefaultCascadeTimeoutSec = 30

type SettingsStore struct {
	pool *pgxpool.Pool
}

func NewSettingsStore(pool *pgxpool.Pool) *SettingsStore {
	return &SettingsStore{pool: pool}
}

func (s *SettingsStore) ctx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 5*time.Second)
}

func (s *SettingsStore) Get(key string) (string, error) {
	ctx, cancel := s.ctx()
	defer cancel()
	var v string
	err := s.pool.QueryRow(ctx, `SELECT value FROM app_settings WHERE key=$1`, key).Scan(&v)
	if err != nil {
		return "", err
	}
	return v, nil
}

func (s *SettingsStore) Set(key, value string) error {
	ctx, cancel := s.ctx()
	defer cancel()
	_, err := s.pool.Exec(ctx, `
		INSERT INTO app_settings (key, value, updated_at) VALUES ($1,$2,$3)
		ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value, updated_at=EXCLUDED.updated_at
	`, key, value, time.Now().UnixMilli())
	return err
}

func (s *SettingsStore) CascadeTimeoutSec() int {
	v, err := s.Get("cascade_timeout_sec")
	if err != nil || v == "" {
		return DefaultCascadeTimeoutSec
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 5 {
		return DefaultCascadeTimeoutSec
	}
	if n > 600 {
		return 600
	}
	return n
}

func (s *SettingsStore) SetCascadeTimeoutSec(sec int) error {
	if sec < 5 {
		sec = 5
	}
	if sec > 600 {
		sec = 600
	}
	return s.Set("cascade_timeout_sec", strconv.Itoa(sec))
}
