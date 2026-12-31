// Package prefs stores per-user preferences in SQLite. Preferences are server
// state, not vault content: deleting the database only resets defaults.
package prefs

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// ThemeKey is the per-user appearance preference.
const ThemeKey = "theme"

// DefaultTheme follows the operating system until the user picks a theme.
const DefaultTheme = "system"

// ValidTheme reports whether value can be stored as the theme preference.
func ValidTheme(value string) bool {
	switch value {
	case "system", "light", "dark", "solarized-light", "solarized-dark", "paper":
		return true
	default:
		return false
	}
}

// Store owns the SQL for the preferences table.
type Store struct {
	db *sql.DB
}

// NewStore shares the index's single database pool.
func NewStore(db *sql.DB) *Store { return &Store{db: db} }

// All returns every preference for a user.
func (s *Store) All(ctx context.Context, userID string) (map[string]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT key, value FROM preferences WHERE user_id = ?`, userID)
	if err != nil {
		return nil, fmt.Errorf("read preferences: %w", err)
	}
	defer rows.Close()

	values := make(map[string]string)
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return nil, fmt.Errorf("scan preference: %w", err)
		}
		values[key] = value
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read preferences: %w", err)
	}
	return values, nil
}

// Set upserts one preference.
func (s *Store) Set(ctx context.Context, userID, key, value string, at time.Time) error {
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO preferences (user_id, key, value, updated_at) VALUES (?, ?, ?, ?)
		ON CONFLICT(user_id, key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`,
		userID, key, value, at.UTC().Unix()); err != nil {
		return fmt.Errorf("write preference %s: %w", key, err)
	}
	return nil
}
