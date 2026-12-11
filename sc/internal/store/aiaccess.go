package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// ServerAIAccess returns the AI's access level saved for a server, "" when none was. ErrNotFound when
// the server is not registered.
func (s *Store) ServerAIAccess(ctx context.Context, serverID int64) (string, error) {
	var v sql.NullString
	err := s.db.QueryRowContext(ctx, `SELECT ai_access FROM server WHERE id = ?`, serverID).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("read the AI access level of server %d: %w", serverID, err)
	}
	return v.String, nil
}

// SetServerAIAccess saves the AI's access level for a server. ErrNotFound when the server is not
// registered.
func (s *Store) SetServerAIAccess(ctx context.Context, serverID int64, level string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	res, err := s.db.ExecContext(ctx, `UPDATE server SET ai_access = ? WHERE id = ?`, nullIfEmpty(level), serverID)
	if err != nil {
		return fmt.Errorf("save the AI access level of server %d: %w", serverID, err)
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return ErrNotFound
	}
	return nil
}

// AIStatement is one statement the SQL agent wrote for a server, as the case file keeps it: what was
// asked, whether it ran, and how much came back. Never what came back.
type AIStatement struct {
	At        time.Time
	ServerID  int64
	Database  string
	Statement string
	// Outcome is "ran", "refused" (kakapo or SQL Server's plan said no, and nothing ran) or "failed".
	Outcome string
	Reason  string
	Rows    int
	Millis  int64
}

// LogAIStatement keeps one statement the SQL agent wrote.
func (s *Store) LogAIStatement(ctx context.Context, a AIStatement) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO ai_statement (asked_at, server_id, db_name, statement, outcome, reason, row_count, ms)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		time.Now().UTC().Truncate(time.Second), a.ServerID, nullIfEmpty(a.Database), a.Statement, a.Outcome,
		nullIfEmpty(a.Reason), a.Rows, a.Millis); err != nil {
		return fmt.Errorf("log the agent's statement: %w", err)
	}
	return nil
}

// AIStatements returns the statements the SQL agent wrote, oldest first.
func (s *Store) AIStatements(ctx context.Context) ([]AIStatement, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT asked_at, server_id, coalesce(db_name, ''), statement, outcome, coalesce(reason, ''),
		   coalesce(row_count, 0), coalesce(ms, 0)
		 FROM ai_statement ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("read the agent's statements: %w", err)
	}
	defer rows.Close()
	var out []AIStatement
	for rows.Next() {
		var a AIStatement
		if err := rows.Scan(&a.At, &a.ServerID, &a.Database, &a.Statement, &a.Outcome, &a.Reason, &a.Rows, &a.Millis); err != nil {
			return nil, fmt.Errorf("read the agent's statements: %w", err)
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
