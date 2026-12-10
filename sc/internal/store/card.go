package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"sqlmonitor/internal/domain"
)

// KeepCardRead keeps one read of a live card with its findings and check statuses, and returns the id
// of the stored read that holds it and whether a new one was stored
// (docs/architecture-review-2026-12-09.md, 5.4).
//
// A read is stored only when it differs from the last stored read of that card of that database, by
// domain.CardReadFingerprint: the case file keeps one row per change, not one per page view. A read
// that is the same only moves the last read's seen_at to now, so "last seen like this" is still known.
// The compare and the write are one transaction. captured_at is when the content was first read as it
// is, in UTC. No stored read is ever deleted.
func (s *Store) KeepCardRead(ctx context.Context, serverID int64, dbName string, card domain.Card,
	findings []domain.Finding, checks []domain.CheckStatus) (int64, bool, error) {
	fingerprint := domain.CardReadFingerprint(card, findings, checks)
	now := time.Now().UTC()
	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, false, fmt.Errorf("store the %s card of %s: %w", card.ID, dbName, err)
	}
	defer tx.Rollback()

	var lastID int64
	var lastFingerprint sql.NullString
	err = tx.QueryRowContext(ctx, `
		SELECT id, fingerprint FROM card_read WHERE server_id = ? AND db_name = ? AND card = ?
		ORDER BY captured_at DESC, id DESC LIMIT 1`, serverID, dbName, string(card.ID)).Scan(&lastID, &lastFingerprint)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, false, fmt.Errorf("store the %s card of %s: %w", card.ID, dbName, err)
	}
	if err == nil && lastFingerprint.Valid && lastFingerprint.String == fingerprint {
		if _, err := tx.ExecContext(ctx, `UPDATE card_read SET seen_at = ? WHERE id = ?`, now, lastID); err != nil {
			return 0, false, fmt.Errorf("store the %s card of %s: %w", card.ID, dbName, err)
		}
		if err := tx.Commit(); err != nil {
			return 0, false, fmt.Errorf("store the %s card of %s: %w", card.ID, dbName, err)
		}
		return lastID, false, nil
	}

	var id int64
	err = tx.QueryRowContext(ctx, `
		INSERT INTO card_read (server_id, db_name, card, captured_at, status, status_text, verdict, to_do, fingerprint, seen_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		RETURNING id`,
		serverID, dbName, string(card.ID), now, card.Status, card.StatusText, nullIfEmpty(card.Verdict), card.ToDo, fingerprint, now).Scan(&id)
	if err != nil {
		return 0, false, fmt.Errorf("store the %s card of %s: %w", card.ID, dbName, err)
	}
	for _, f := range findings {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO finding (card_read_id, check_id, severity, owner, when_, effort, object, finding, why, do_this, then_check, evidence, clock)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			id, f.CheckID, string(f.Severity), f.Owner, f.When, f.Effort, f.Object, f.Finding, f.Why, f.DoThis, f.ThenCheck, f.Evidence,
			nullIfEmpty(f.Clock)); err != nil {
			return 0, false, fmt.Errorf("store finding %s of %s: %w", f.CheckID, dbName, err)
		}
	}
	for _, c := range checks {
		if _, err := tx.ExecContext(ctx, `INSERT INTO check_status (card_read_id, check_id, status, note) VALUES (?, ?, ?, ?)`,
			id, c.CheckID, c.Status, nullIfEmpty(c.Note)); err != nil {
			return 0, false, fmt.Errorf("store check %s of %s: %w", c.CheckID, dbName, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, false, fmt.Errorf("store the %s card of %s: %w", card.ID, dbName, err)
	}
	return id, true, nil
}

// LastFindings returns the findings of one check in the latest stored read of a card of a database
// (docs/phase5o-contract.md, section 5: the query page reads IDX04 from the Design card's last read,
// never a second read of the server). The latest stored read is what the card last showed: a read that
// found the same is not stored again (KeepCardRead). Empty when the card was never read or the check found nothing.
// Fields the store does not keep (the fix) are left empty.
func (s *Store) LastFindings(ctx context.Context, serverID int64, dbName string, card domain.CardID, checkID string) ([]domain.Finding, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT f.check_id, f.severity, f.owner, f.when_, f.effort, f.object, f.finding, f.why, f.do_this, f.then_check, f.evidence
		FROM finding AS f
		WHERE f.check_id = ? AND f.card_read_id = (
			SELECT id FROM card_read WHERE server_id = ? AND db_name = ? AND card = ? ORDER BY captured_at DESC, id DESC LIMIT 1)`,
		checkID, serverID, dbName, string(card))
	if err != nil {
		return nil, fmt.Errorf("read the last %s findings of %s: %w", checkID, dbName, err)
	}
	defer rows.Close()
	out := []domain.Finding{}
	for rows.Next() {
		var f domain.Finding
		var severity string
		var owner, when, effort, object, finding, why, do, then, evidence sql.NullString
		if err := rows.Scan(&f.CheckID, &severity, &owner, &when, &effort, &object, &finding, &why, &do, &then, &evidence); err != nil {
			return nil, fmt.Errorf("read the last %s findings of %s: %w", checkID, dbName, err)
		}
		f.Severity = domain.Severity(severity)
		f.Owner, f.When, f.Effort, f.Object, f.Finding = owner.String, when.String, effort.String, object.String, finding.String
		f.Why, f.DoThis, f.ThenCheck, f.Evidence = why.String, do.String, then.String, evidence.String
		out = append(out, f)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read the last %s findings of %s: %w", checkID, dbName, err)
	}
	return out, nil
}
