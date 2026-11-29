package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// EnsureServerState inserts a default value once and returns the persisted value.
func (s *Store) EnsureServerState(ctx context.Context, key, value string) (string, error) {
	if s == nil || strings.TrimSpace(key) == "" || value == "" {
		return "", errors.New("database store, state key, and default value are required")
	}
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO server_state(key,value) VALUES (?,?) ON CONFLICT(key) DO NOTHING`, key, value)
		return err
	}); err != nil {
		return "", fmt.Errorf("initialize server state %q: %w", key, err)
	}
	var persisted string
	if err := s.Read().QueryRowContext(ctx, `SELECT value FROM server_state WHERE key=?`, key).Scan(&persisted); err != nil {
		return "", fmt.Errorf("read server state %q: %w", key, err)
	}
	return persisted, nil
}

// ServerState reads a persistent state value without creating or changing it.
func (s *Store) ServerState(ctx context.Context, key string) (string, error) {
	if s == nil || strings.TrimSpace(key) == "" {
		return "", errors.New("database store and state key are required")
	}
	var value string
	if err := s.Read().QueryRowContext(ctx, `SELECT value FROM server_state WHERE key=?`, key).Scan(&value); err != nil {
		return "", err
	}
	return value, nil
}
