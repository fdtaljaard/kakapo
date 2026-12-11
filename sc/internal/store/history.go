package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"sqlmonitor/internal/domain"
)

// CardReads returns the stored reads of one card of one database, newest first, at most limit of them,
// each with its findings in the order they were stored, and how many reads of that card the case file
// holds in all (ROADMAP, the AI, item 5). The database name is compared exactly, as the read stored it:
// no other database's reads are read.
func (s *Store) CardReads(ctx context.Context, serverID int64, dbName string, card domain.CardID, limit int) ([]domain.StoredCardRead, int, error) {
	var total int
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM card_read WHERE server_id = ? AND db_name = ? AND card = ?`,
		serverID, dbName, string(card)).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("read the stored %s reads of %s: %w", card, dbName, err)
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, captured_at, seen_at, status, coalesce(status_text, ''), coalesce(verdict, ''), coalesce(to_do, 0)
		FROM card_read WHERE server_id = ? AND db_name = ? AND card = ?
		ORDER BY captured_at DESC, id DESC LIMIT ?`, serverID, dbName, string(card), limit)
	if err != nil {
		return nil, 0, fmt.Errorf("read the stored %s reads of %s: %w", card, dbName, err)
	}
	out := []domain.StoredCardRead{}
	ids := []any{}
	for rows.Next() {
		var id int64
		var r domain.StoredCardRead
		var seen sql.NullTime
		if err := rows.Scan(&id, &r.CapturedAt, &seen, &r.Card.Status, &r.Card.StatusText, &r.Card.Verdict, &r.Card.ToDo); err != nil {
			rows.Close()
			return nil, 0, fmt.Errorf("read the stored %s reads of %s: %w", card, dbName, err)
		}
		r.Card.ID, r.CapturedAt = card, asUTC(r.CapturedAt)
		if seen.Valid {
			r.SeenAt = asUTC(seen.Time)
		}
		r.Findings = []domain.Finding{}
		out = append(out, r)
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("read the stored %s reads of %s: %w", card, dbName, err)
	}
	if len(ids) == 0 {
		return out, total, nil
	}
	at := map[int64]int{}
	for i, id := range ids {
		at[id.(int64)] = i
	}
	marks := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	frows, err := s.db.QueryContext(ctx, `
		SELECT card_read_id, check_id, severity, owner, when_, effort, object, finding, why, do_this, then_check, evidence, clock
		FROM finding WHERE card_read_id IN (`+marks+`) ORDER BY card_read_id, rowid`, ids...)
	if err != nil {
		return nil, 0, fmt.Errorf("read the stored %s findings of %s: %w", card, dbName, err)
	}
	defer frows.Close()
	for frows.Next() {
		var id int64
		var f domain.Finding
		var severity string
		var owner, when, effort, object, finding, why, do, then, evidence, clock sql.NullString
		if err := frows.Scan(&id, &f.CheckID, &severity, &owner, &when, &effort, &object, &finding, &why, &do, &then, &evidence, &clock); err != nil {
			return nil, 0, fmt.Errorf("read the stored %s findings of %s: %w", card, dbName, err)
		}
		f.Severity = domain.Severity(severity)
		f.Owner, f.When, f.Effort, f.Object, f.Finding = owner.String, when.String, effort.String, object.String, finding.String
		f.Why, f.DoThis, f.ThenCheck, f.Evidence, f.Clock = why.String, do.String, then.String, evidence.String, clock.String
		i := at[id]
		out[i].Findings = append(out[i].Findings, f)
	}
	return out, total, frows.Err()
}
